package world

import (
	"errors"
	"fmt"
	"log"
	"math"
	"math/rand/v2"
	"time"

	"knight-server/internal/event"
	"knight-server/internal/kcp2k"
	"knight-server/internal/protocol"

	knight "knight-server/protogen"
)

// 权威模拟与协议常量（对齐 Docs/protocol.md §5.5 / §8 / §9）。
const (
	MaxInputBatchSize        = 120
	DefaultTickRate          = 30
	DefaultSnapshotRate      = 15
	DefaultRoomLoadedTimeout = 3 * time.Second

	DefaultMoveSpeed      float32 = 5.0        // 世界单位/秒（对齐骑士默认速度）
	DefaultPlayerRadius   float32 = 5.0 / 32.0 // 0.15625 世界单位（匹配 Player.tscn CircleShape2D radius=5）
	DefaultPlayerHP       int32   = 120        // 对齐骑士 Lv1 基础生命
	DefaultPlayerConfigID uint32  = CharacterConfigKnight
	DefaultPlayerWeaponID uint32  = WeaponConfigRifle
	DefaultPlayerSkillID  uint32  = SkillConfigDashSlash

	maxInputsPerTick = 4                // 允许吸收短暂网络抖动突发，同时防止单 tick 加速作弊
	maxInputBudget   = maxInputsPerTick // 令牌桶上限：每 tick 补 1，最多攒 4 个额度吸收抖动
)

// UIDSender 按 uid 定向发送（session.Manager 满足）。
type UIDSender interface {
	SendToUID(uid uint64, data []byte, channel kcp2k.Channel) bool
}

// Rejecter 协议违规拒绝并断开连接（session.Manager 满足）。
type Rejecter interface {
	Reject(connID string, code knight.ErrorCode, message string)
}

type roomPhase uint8

const (
	phaseLoading roomPhase = iota
	phaseActive
	phaseClosed
)

// MatchPlayerStat 对局结算时单个玩家的统计与配置快照。
type MatchPlayerStat struct {
	UID              uint64
	CharacterID      uint32
	WeaponID         uint32
	Kills            uint32
	NormalKills      uint32
	EliteKills       uint32
	BossKills        uint32
	DamageDealt      int32
	DamageTaken      int32
	Alive            bool
	GoldRemaining    uint32
	CoinsEarned      uint32
	CoinsProgress    uint32
	CoinsKills       uint32
	CoinsGoldConvert uint32
	CoinsBonus       uint32
}

// MatchFinishReport 对局结束报告，交给 Manager 持久化并下发 GameResult。
type MatchFinishReport struct {
	RoomID       uint32
	Outcome      knight.GameOutcome
	DurationSec  uint32
	Seed         uint64
	Players      []MatchPlayerStat
	RecipientUID []uint64 // 当前仍在房间内需要接收 GameResult 的玩家
}

// PlayerEntity 战斗房间内的玩家运行时实体。
type PlayerEntity struct {
	EntityID      uint32
	UID           uint64
	ConfigID          uint32
	Level             uint32
	WeaponID          uint32
	SecondaryWeaponID uint32
	SkillID           uint32
	Gold              uint32 // 局内金币（仅存内存，绝不直接落库）
	MoveSpeed     float32
	DamageScale   float64
	Pos           Vec2
	Facing        float32
	AnimState     knight.EntityAnimState
	HP                       int32
	MaxHP                    int32
	Shield                   int32
	MaxShield                int32
	Energy                   int32
	MaxEnergy                int32
	ShieldRegenDelay         float32
	ShieldRegenInterval      float32
	ShieldRegenAmount        int32
	ShieldOverflowProtection bool
	ShieldRegenDelayTimer    float32
	ShieldRegenTickTimer     float32
	Alive                    bool
	Loaded        bool
	LastInputSeq  uint32
	InputBudget   int
	PendingInputs []*knight.InputCmd
	PrevButtons   uint32

	// 武器与连发冷却
	WeaponCD       float32
	BurstRemaining int
	BurstTimer     float32

	// 主动技能冷却
	SkillCD      float32
	SkillCDTotal float32

	// 增益/状态计时器
	InvulnTimer  float32
	ShieldTimer  float32
	AtkBuffTimer float32
	DamagedTimer float32

	// 结算统计
	Kills       uint32
	NormalKills uint32
	EliteKills  uint32
	BossKills   uint32
	DamageDealt int32
	DamageTaken int32
}

func (p *PlayerEntity) statusFlags() uint32 {
	var flags uint32
	if p.InvulnTimer > 0 {
		flags |= StatusFlagInvuln
	}
	if p.ShieldTimer > 0 {
		flags |= StatusFlagShield
	}
	if p.AtkBuffTimer > 0 {
		flags |= StatusFlagAtkBuff
	}
	return flags
}

// RestoreHP 权威恢复生命值，钳制在 [0, MaxHP] 并返回实际恢复量。
func (p *PlayerEntity) RestoreHP(amount int32) int32 {
	if amount <= 0 || p.MaxHP <= 0 || p.HP >= p.MaxHP {
		return 0
	}
	before := p.HP
	p.HP += amount
	if p.HP > p.MaxHP {
		p.HP = p.MaxHP
	}
	if p.HP < 0 {
		p.HP = 0
	}
	return p.HP - before
}

// RestoreShield 权威恢复护盾值，钳制在 [0, MaxShield] 并返回实际恢复量。
func (p *PlayerEntity) RestoreShield(amount int32) int32 {
	if amount <= 0 || p.MaxShield <= 0 || p.Shield >= p.MaxShield {
		return 0
	}
	before := p.Shield
	p.Shield += amount
	if p.Shield > p.MaxShield {
		p.Shield = p.MaxShield
	}
	if p.Shield < 0 {
		p.Shield = 0
	}
	return p.Shield - before
}

// RestoreEnergy 权威恢复能量值，钳制在 [0, MaxEnergy] 并返回实际恢复量。
func (p *PlayerEntity) RestoreEnergy(amount int32) int32 {
	if amount <= 0 || p.MaxEnergy <= 0 || p.Energy >= p.MaxEnergy {
		return 0
	}
	before := p.Energy
	p.Energy += amount
	if p.Energy > p.MaxEnergy {
		p.Energy = p.MaxEnergy
	}
	if p.Energy < 0 {
		p.Energy = 0
	}
	return p.Energy - before
}

// AddGold 权威增加局内金币（仅内存态，防 uint32 溢出）。
func (p *PlayerEntity) AddGold(amount uint32) {
	if amount == 0 {
		return
	}
	if math.MaxUint32-p.Gold < amount {
		p.Gold = math.MaxUint32
		return
	}
	p.Gold += amount
}

// SpendGold 权威扣除局内金币（防下溢，余额不足返回 false 且不修改余额）。
func (p *PlayerEntity) SpendGold(amount uint32) bool {
	if p.Gold < amount {
		return false
	}
	p.Gold -= amount
	return true
}

func (p *PlayerEntity) toProto() *knight.EntityState {
	state := p.AnimState
	if !p.Alive {
		state = knight.EntityAnimState_ANIM_DEAD
	} else if p.DamagedTimer > 0 {
		state = knight.EntityAnimState_ANIM_DAMAGED
	}
	cdRem := p.SkillCD
	if cdRem < 0 {
		cdRem = 0
	}
	return &knight.EntityState{
		EntityId:          p.EntityID,
		Type:              knight.EntityType_ENTITY_PLAYER,
		PosX:              p.Pos.X,
		PosY:              p.Pos.Y,
		Facing:            p.Facing,
		State:             state,
		Hp:                p.HP,
		MaxHp:             p.MaxHP,
		PlayerUid:         p.UID,
		ConfigId:          p.ConfigID,
		SkillCdRemaining:  cdRem,
		SkillCdTotal:      p.SkillCDTotal,
		StatusFlags:       p.statusFlags(),
		WeaponId:          p.WeaponID,
		SecondaryWeaponId: p.SecondaryWeaponID,
		Shield:            p.Shield,
		MaxShield:         p.MaxShield,
		Energy:            p.Energy,
		MaxEnergy:         p.MaxEnergy,
		Gold:              p.Gold,
	}
}

// Room 单局战斗房间实例，实现 tick.Tickable。
// 构造后交给 tick.Runner 驱动，内部状态仅在模拟 goroutine 上读写。
type Room struct {
	id         uint32
	seed       uint64
	mapIDs     []uint32
	currentIdx int
	mapDef     MapDef

	// 3.1~3.2 大关-小关 2D 网格地牢状态
	gridMode           bool
	floor              *FloorInstance
	totalMinorStages   uint32
	entryDir           uint32
	transitionSeq      uint32
	sharedResourceDrop bool

	startedAt time.Time
	rng       *rand.Rand

	phase              roomPhase
	loadingTicks       int
	loadedTimeoutTicks int
	doorOpen           bool
	roomHadBoss        bool
	currentRoomCleared bool
	roomsCleared       uint32

	tickNum             uint32
	snapshotEveryTicks  int
	snapshotTickCounter int

	moveSpeed    float32
	playerRadius float32

	nextEntityID uint32
	players      []*PlayerEntity
	byUID        map[uint64]*PlayerEntity
	leftPlayers  []MatchPlayerStat

	enemies       []*EnemyEntity
	projectiles   []*ProjectileEntity
	pickups       []*PickupEntity
	shopStands    []*ShopStandEntity
	destructibles []*DestructibleEntity

	uidSender     UIDSender
	onMatchFinish func(report MatchFinishReport)
}

type roomConfig struct {
	roomID             uint32
	seed               uint64
	mapIDs             []uint32
	useGridDungeon     bool
	totalMinorStages   uint32
	sharedResourceDrop *bool
	playerUIDs         []uint64
	playerLoadouts     []event.PlayerLoadout
	loadedTimeoutTicks int
	snapshotEveryTicks int
	moveSpeed          float32
	playerRadius       float32
	playerHP           int32
	uidSender          UIDSender
	onMatchFinish      func(report MatchFinishReport)
}

func newRoom(cfg roomConfig) (*Room, []*knight.SpawnAssignment) {
	seed := cfg.seed
	if seed == 0 {
		seed = uint64(time.Now().UnixNano())
	}

	sharedDrop := true
	if cfg.sharedResourceDrop != nil {
		sharedDrop = *cfg.sharedResourceDrop
	}

	var floor *FloorInstance
	var mapIDs []uint32
	var mapDef MapDef
	var spawnPoints []Vec2

	if cfg.useGridDungeon {
		totalMinor := cfg.totalMinorStages
		if totalMinor == 0 {
			totalMinor = DefaultTotalMinorStages
		}
		floor = GenerateFloorGraph(seed, DefaultMajorStage, 1, totalMinor)
		startNode := floor.CurrentNode()
		var ok bool
		mapDef, ok = GetMap(startNode.MapID)
		if !ok {
			mapDef = map1Def
		}
		mapIDs = floor.MapIDs()
		spawnPoints = EntrySpawnsForDir(DoorNone)
	} else {
		mapIDs = append([]uint32(nil), cfg.mapIDs...)
		if len(mapIDs) == 0 {
			mapIDs = []uint32{Map1ID}
		}
		var ok bool
		mapDef, ok = GetMap(mapIDs[0])
		if !ok {
			mapDef = map1Def
		}
		spawnPoints = mapDef.Spawns
	}

	r := &Room{
		id:                 cfg.roomID,
		seed:               seed,
		mapIDs:             mapIDs,
		currentIdx:         0,
		mapDef:             mapDef,
		gridMode:           cfg.useGridDungeon,
		floor:              floor,
		totalMinorStages:   cfg.totalMinorStages,
		entryDir:           DoorNone,
		transitionSeq:      1,
		sharedResourceDrop: sharedDrop,
		startedAt:          time.Now(),
		rng:                rand.New(rand.NewPCG(seed, seed^0xa5a5a5a5a5a5a5a5)),
		phase:              phaseLoading,
		loadedTimeoutTicks: cfg.loadedTimeoutTicks,
		snapshotEveryTicks: cfg.snapshotEveryTicks,
		moveSpeed:          cfg.moveSpeed,
		playerRadius:       cfg.playerRadius,
		nextEntityID:       1,
		players:            make([]*PlayerEntity, 0, len(cfg.playerUIDs)),
		byUID:              make(map[uint64]*PlayerEntity, len(cfg.playerUIDs)),
		uidSender:          cfg.uidSender,
		onMatchFinish:      cfg.onMatchFinish,
	}

	loadoutByUID := make(map[uint64]event.PlayerLoadout, len(cfg.playerLoadouts))
	for _, lo := range cfg.playerLoadouts {
		loadoutByUID[lo.UID] = lo
	}

	spawns := make([]*knight.SpawnAssignment, 0, len(cfg.playerUIDs))
	for i, uid := range cfg.playerUIDs {
		spawn := resolveCollisions(spawnPoints[i%len(spawnPoints)], cfg.playerRadius, mapDef)
		charID := DefaultPlayerConfigID
		weaponID := DefaultPlayerWeaponID
		level := uint32(1)
		skillID := DefaultPlayerSkillID
		maxHP := cfg.playerHP
		moveSpeed := cfg.moveSpeed
		if lo, hasLO := loadoutByUID[uid]; hasLO {
			if IsValidCharacterID(lo.CharacterID) {
				charID = lo.CharacterID
			}
			if IsValidWeaponID(lo.WeaponID) {
				weaponID = lo.WeaponID
			}
			level = ClampCharacterLevel(lo.CharacterLevel)
			if charCfg, ok := GetCharacterConfig(charID); ok {
				maxHP = CharacterMaxHP(charCfg, level)
				moveSpeed = charCfg.Speed
				skillID = charCfg.SkillID
			}
		}
		var maxShield, maxEnergy, shieldRegenAmount int32
		var shieldRegenDelay, shieldRegenInterval float32
		var shieldOverflowProtection bool
		if charCfg, ok := GetCharacterConfig(charID); ok {
			maxShield = charCfg.BaseShield
			maxEnergy = charCfg.BaseEnergy
			shieldRegenDelay = charCfg.ShieldRegenDelay
			shieldRegenInterval = charCfg.ShieldRegenInterval
			shieldRegenAmount = charCfg.ShieldRegenAmount
			shieldOverflowProtection = charCfg.ShieldOverflowProtection
		}
		if maxHP <= 0 {
			maxHP = DefaultPlayerHP
		}
		if moveSpeed <= 0 {
			moveSpeed = DefaultMoveSpeed
		}
		skillCD := GetSkillStrategy(skillID).Cooldown()
		p := &PlayerEntity{
			EntityID:                 r.allocEntityID(),
			UID:                      uid,
			ConfigID:                 charID,
			Level:                    level,
			WeaponID:                 weaponID,
			SkillID:                  skillID,
			MoveSpeed:                moveSpeed,
			DamageScale:              CharacterDamageScale(level),
			Pos:                      spawn,
			Facing:                   0,
			AnimState:                knight.EntityAnimState_ANIM_IDLE,
			HP:                       maxHP,
			MaxHP:                    maxHP,
			Shield:                   maxShield,
			MaxShield:                maxShield,
			Energy:                   maxEnergy,
			MaxEnergy:                maxEnergy,
			ShieldRegenDelay:         shieldRegenDelay,
			ShieldRegenInterval:      shieldRegenInterval,
			ShieldRegenAmount:        shieldRegenAmount,
			ShieldOverflowProtection: shieldOverflowProtection,
			Alive:                    true,
			SkillCDTotal:             skillCD,
		}
		r.players = append(r.players, p)
		r.byUID[uid] = p
		spawns = append(spawns, &knight.SpawnAssignment{
			Uid:  uid,
			PosX: spawn.X,
			PosY: spawn.Y,
		})
	}
	return r, spawns
}

func (r *Room) allocEntityID() uint32 {
	id := r.nextEntityID
	r.nextEntityID++
	return id
}

// Tick 实现 tick.Tickable：按固定步长推进房间状态（加载超时 / 30Hz 战斗模拟 / 15Hz 快照单播）。
func (r *Room) Tick(dt time.Duration) {
	switch r.phase {
	case phaseClosed:
		return
	case phaseLoading:
		r.loadingTicks++
		if r.loadingTicks >= r.loadedTimeoutTicks {
			log.Printf("[world] room %d map %d load timeout (%d ticks), activating", r.id, r.mapDef.ID, r.loadedTimeoutTicks)
			r.activate()
		}
		return
	case phaseActive:
		r.tickActive(dt)
	}
}

func (r *Room) tickActive(dt time.Duration) {
	r.tickNum++
	stepSec := float32(dt.Seconds())

	// 1. 玩家计时器更新与输入消费
	for _, p := range r.players {
		if !p.Alive {
			p.AnimState = knight.EntityAnimState_ANIM_DEAD
			continue
		}
		tickTimer(&p.WeaponCD, stepSec)
		tickTimer(&p.SkillCD, stepSec)
		tickTimer(&p.InvulnTimer, stepSec)
		tickTimer(&p.ShieldTimer, stepSec)
		tickTimer(&p.AtkBuffTimer, stepSec)
		tickTimer(&p.DamagedTimer, stepSec)
		r.tickPlayerShieldRegen(p, stepSec)

		r.tickPlayerBurst(p, stepSec)

		// 令牌桶补充：每 30Hz tick 补充 1 个输入额度，上限 maxInputBudget 以吸收网络抖动，
		// 长期平均速率严格锁定为 1 输入/tick，防止高频输入加速作弊。
		if p.InputBudget < maxInputBudget {
			p.InputBudget++
		}
		if len(p.PendingInputs) == 0 {
			p.AnimState = knight.EntityAnimState_ANIM_IDLE
			continue
		}

		count := len(p.PendingInputs)
		if count > p.InputBudget {
			count = p.InputBudget
		}
		if count > maxInputsPerTick {
			count = maxInputsPerTick
		}
		if count == 0 {
			continue
		}
		for i := 0; i < count; i++ {
			r.applyInput(p, p.PendingInputs[i], stepSec)
		}
		p.InputBudget -= count

		// 将剩余输入前移并清零尾部指针，避免滞留 *knight.InputCmd 指针与底层数组持续扩容。
		rem := copy(p.PendingInputs, p.PendingInputs[count:])
		clear(p.PendingInputs[rem:])
		p.PendingInputs = p.PendingInputs[:rem]
	}

	// 2. 弹道推进与命中伤害判定
	r.tickProjectiles(stepSec)

	// 3. 怪物与 Boss AI，及矿石受击计时器
	r.tickEnemies(stepSec)
	r.tickDestructibles(stepSec)

	// 4. 自动吸附资源掉落（金币 / 能量球）推进与结算
	r.stepPickups(stepSec)

	// 5. 胜负判定
	if r.roomHadBoss && !r.hasAliveBoss() {
		if r.gridMode && r.floor != nil {
			if cur := r.floor.CurrentNode(); cur != nil && !cur.Cleared {
				cur.Cleared = true
				r.currentRoomCleared = true
				r.roomsCleared++
				r.broadcastFloorLayout()
			}
		} else if !r.currentRoomCleared {
			r.currentRoomCleared = true
			r.roomsCleared++
		}
		r.finishMatch(knight.GameOutcome_OUTCOME_VICTORY)
		return
	}
	if r.alivePlayerCount() == 0 {
		r.finishMatch(knight.GameOutcome_OUTCOME_DEFEAT)
		return
	}

	// 6. 清怪解锁出口
	if !r.doorOpen && !r.roomHadBoss && r.aliveEnemyCount() == 0 {
		r.doorOpen = true
		if r.gridMode && r.floor != nil {
			if cur := r.floor.CurrentNode(); cur != nil && !cur.Cleared {
				cur.Cleared = true
				r.currentRoomCleared = true
				r.roomsCleared++
			}
			r.broadcastDoorState(knight.DoorStateValue_DOOR_OPEN)
			r.broadcastFloorLayout()
		} else {
			if !r.currentRoomCleared {
				r.currentRoomCleared = true
				r.roomsCleared++
			}
			r.broadcastDoorState(knight.DoorStateValue_DOOR_OPEN)
		}
	}

	// 7. 全员存活玩家进入出口或传送门 → 切房 / 切下一小关
	if r.doorOpen {
		if r.gridMode && r.floor != nil {
			if cur := r.floor.CurrentNode(); cur != nil {
				// 7a. 传送门房中央传送门触发 → 切下一小关
				if cur.Role == RolePortal && r.floor.MinorStage < r.floor.TotalMinorStages && r.allAlivePlayersInRect(PortalTriggerZone) {
					r.advanceToNextMinorStage()
					return
				}
				// 7b. 四向动态门触发 → 切到对应邻接节点（支持探索与回溯）
				for _, dir := range AllDoorDirs {
					if cur.DoorsMask&dir == 0 {
						continue
					}
					zone, ok := DoorTriggerZone(dir)
					if !ok || !r.allAlivePlayersInRect(zone) {
						continue
					}
					if nextID, exists := cur.Neighbors[dir]; exists {
						r.transitionToGridNode(nextID, dir)
						return
					}
				}
			}
		} else if r.currentIdx+1 < len(r.mapIDs) && r.allAlivePlayersInExit() {
			r.transitionToNextRoom()
			return
		}
	}

	// 8. 15Hz 快照单播
	r.snapshotTickCounter++
	if r.snapshotTickCounter >= r.snapshotEveryTicks {
		r.snapshotTickCounter = 0
		r.broadcastSnapshots()
	}
}

func tickTimer(t *float32, dt float32) {
	if *t > 0 {
		*t -= dt
		if *t < 0 {
			*t = 0
		}
	}
}

// tickPlayerShieldRegen 脱战自动回盾：脱离受击 ShieldRegenDelay 后，每 ShieldRegenInterval 回复 ShieldRegenAmount。
func (r *Room) tickPlayerShieldRegen(p *PlayerEntity, dtSec float32) {
	if !p.Alive || p.MaxShield <= 0 || p.ShieldRegenAmount <= 0 || p.ShieldRegenInterval <= 0 {
		return
	}
	if p.Shield >= p.MaxShield {
		tickTimer(&p.ShieldRegenDelayTimer, dtSec)
		p.ShieldRegenTickTimer = 0
		return
	}
	if p.ShieldRegenDelayTimer > 0 {
		p.ShieldRegenDelayTimer -= dtSec
		if p.ShieldRegenDelayTimer > 0 {
			return
		}
		excess := -p.ShieldRegenDelayTimer
		p.ShieldRegenDelayTimer = 0
		p.ShieldRegenTickTimer += excess
	} else {
		p.ShieldRegenTickTimer += dtSec
	}
	for p.ShieldRegenTickTimer >= p.ShieldRegenInterval && p.Shield < p.MaxShield {
		p.ShieldRegenTickTimer -= p.ShieldRegenInterval
		p.RestoreShield(p.ShieldRegenAmount)
	}
	if p.Shield >= p.MaxShield {
		p.ShieldRegenTickTimer = 0
	}
}

func (r *Room) applyInput(p *PlayerEntity, cmd *knight.InputCmd, stepSec float32) {
	mx, my := sanitizeMove(cmd.MoveX, cmd.MoveY)

	if aim := float64(cmd.AimAngle); !math.IsNaN(aim) && !math.IsInf(aim, 0) {
		p.Facing = cmd.AimAngle
	}

	if mx != 0 || my != 0 {
		spd := p.MoveSpeed
		if spd <= 0 {
			spd = r.moveSpeed
		}
		next := Vec2{
			X: p.Pos.X + mx*spd*stepSec,
			Y: p.Pos.Y + my*spd*stepSec,
		}
		p.Pos = resolveCollisions(next, r.playerRadius, r.mapDef)
		p.AnimState = knight.EntityAnimState_ANIM_MOVING
	} else {
		p.AnimState = knight.EntityAnimState_ANIM_IDLE
	}

	// 按钮解析：BTN_ATTACK(bit0) 持续；BTN_INTERACT(bit1) 边沿；BTN_SKILL(bit2) 冷却就绪触发；BTN_SWAP_WEAPON(bit3) 边沿切枪
	btns := cmd.Buttons
	if (btns&uint32(knight.InputButtons_BTN_SWAP_WEAPON) != 0) && (p.PrevButtons&uint32(knight.InputButtons_BTN_SWAP_WEAPON) == 0) {
		r.trySwapWeapon(p)
	}
	if btns&uint32(knight.InputButtons_BTN_SKILL) != 0 {
		r.triggerPlayerSkill(p, cmd)
	}
	if btns&uint32(knight.InputButtons_BTN_ATTACK) != 0 {
		r.tryFireWeapon(p)
	}
	if (btns&uint32(knight.InputButtons_BTN_INTERACT) != 0) && (p.PrevButtons&uint32(knight.InputButtons_BTN_INTERACT) == 0) {
		r.tryPickupInteract(p)
	}
	p.PrevButtons = btns
	p.LastInputSeq = cmd.Seq
}

// sanitizeMove 过滤 NaN/Inf 并将模长 > 1 的移动向量钳制到单位圆内（protocol.md §5.4）。
func sanitizeMove(x, y float32) (float32, float32) {
	fx, fy := float64(x), float64(y)
	if math.IsNaN(fx) || math.IsInf(fx, 0) {
		fx = 0
	}
	if math.IsNaN(fy) || math.IsInf(fy, 0) {
		fy = 0
	}
	mag := math.Hypot(fx, fy)
	if mag < 1e-6 {
		return 0, 0
	}
	if mag > 1.0 {
		fx /= mag
		fy /= mag
	}
	return float32(fx), float32(fy)
}

// handleRoomLoaded 处理客户端加载确认（兼容旧单测：transition_seq=0 时按 map_id 匹配）。
func (r *Room) handleRoomLoaded(uid uint64, mapID uint32) {
	r.handleRoomLoadedWithSeq(uid, mapID, 0)
}

// handleRoomLoadedWithSeq 处理客户端加载确认（protocol.md §6.2 + PROTO_VERSION=10）：
// 当 transitionSeq > 0 时优先按 transition_seq 匹配，解决回溯同 map_id 时的去重与防错配。
// 若房间已因 3s 超时进入 phaseActive 且在场玩家发来匹配当前房间的迟到 RoomLoaded，
// 向该玩家单播补发当前 DoorState（及网格模式下的 FloorLayout），避免客户端卡红门。
func (r *Room) handleRoomLoadedWithSeq(uid uint64, mapID uint32, transitionSeq uint32) {
	if r.phase == phaseClosed {
		return
	}
	if r.phase == phaseActive {
		matches := (transitionSeq > 0 && transitionSeq == r.transitionSeq) ||
			(!r.gridMode && transitionSeq == 0 && mapID == r.mapDef.ID)
		if !matches {
			return
		}
		p, ok := r.byUID[uid]
		if !ok || p.Loaded {
			return
		}
		p.Loaded = true
		if r.gridMode && r.floor != nil {
			r.sendReliableTo(uid, &knight.Envelope{Payload: &knight.Envelope_FloorLayout{
				FloorLayout: r.floor.ToProto(),
			}})
		}
		doorVal := knight.DoorStateValue_DOOR_LOCKED
		if r.doorOpen {
			doorVal = knight.DoorStateValue_DOOR_OPEN
		}
		r.sendReliableTo(uid, &knight.Envelope{Payload: &knight.Envelope_DoorState{
			DoorState: &knight.DoorState{State: doorVal},
		}})
		return
	}
	if r.phase != phaseLoading {
		return
	}
	if transitionSeq > 0 {
		if transitionSeq != r.transitionSeq {
			return
		}
	} else if mapID != r.mapDef.ID {
		return
	}
	p, ok := r.byUID[uid]
	if !ok || p.Loaded {
		return
	}
	p.Loaded = true
	if r.allLoaded() {
		r.activate()
	}
}

func (r *Room) allLoaded() bool {
	if len(r.players) == 0 {
		return false
	}
	for _, p := range r.players {
		if !p.Loaded {
			return false
		}
	}
	return true
}

// activate 从加载阶段切换到活跃模拟：生成房间怪物与道具，广播 DoorState 与首帧全量快照。
func (r *Room) activate() {
	if r.phase != phaseLoading {
		return
	}
	r.phase = phaseActive
	r.loadingTicks = 0
	r.snapshotTickCounter = 0

	r.spawnRoomContents()
	log.Printf("[world] room %d map %d (%s) active (%d players, %d enemies, %d pickups, %d shops, %d ores)",
		r.id, r.mapDef.ID, r.mapDef.Name, len(r.players), len(r.enemies), len(r.pickups), len(r.shopStands), len(r.destructibles))
	r.broadcastSnapshots()
}

func (r *Room) spawnRoomContents() {
	r.projectiles = r.projectiles[:0]

	if r.gridMode && r.floor != nil {
		r.spawnGridNodeContents(r.floor.CurrentNode())
		return
	}

	r.enemies = r.enemies[:0]
	r.pickups = r.pickups[:0]
	r.shopStands = r.shopStands[:0]
	r.destructibles = r.destructibles[:0]
	r.roomHadBoss = false
	r.currentRoomCleared = false

	var spawned []*knight.EntityState
	for _, spec := range r.mapDef.EnemySpawns {
		e := r.spawnEnemy(spec)
		if e.IsBoss {
			r.roomHadBoss = true
		}
		spawned = append(spawned, e.toProto())
	}
	for _, spec := range r.mapDef.PickupSpawns {
		pk := &PickupEntity{
			EntityID: r.allocEntityID(),
			ConfigID: spec.ConfigID,
			Pos:      resolveCollisions(spec.Pos, 0.35, r.mapDef),
		}
		r.pickups = append(r.pickups, pk)
		spawned = append(spawned, pk.toProto())
	}
	if r.mapDef.Role == RoleShop {
		r.shopStands = r.generateShopStands(1, 1, uint32(r.currentIdx+1))
		for _, stand := range r.shopStands {
			spawned = append(spawned, stand.toProto())
		}
	}
	if r.mapDef.Role == RoleOre {
		r.destructibles = r.generateOreEntities()
		for _, ore := range r.destructibles {
			spawned = append(spawned, ore.toProto())
		}
	}

	if len(spawned) > 0 {
		r.broadcastEntitySpawn(spawned)
	}

	if len(r.enemies) == 0 {
		r.doorOpen = true
		if !r.currentRoomCleared {
			r.currentRoomCleared = true
			r.roomsCleared++
		}
		r.broadcastDoorState(knight.DoorStateValue_DOOR_OPEN)
	} else {
		r.doorOpen = false
		r.broadcastDoorState(knight.DoorStateValue_DOOR_LOCKED)
	}
}

func (r *Room) spawnGridNodeContents(node *FloorNodeState) {
	if node == nil {
		return
	}
	r.enemies = nil
	r.pickups = nil
	r.shopStands = nil
	r.destructibles = nil
	r.roomHadBoss = false
	r.currentRoomCleared = node.Cleared

	var spawned []*knight.EntityState
	layoutChanged := false

	if node.Initialized {
		// 回溯已访问房间：原样恢复存活怪物/未拾取掉落/未售展台/剩余矿石，绝不重复刷怪
		r.enemies = node.Enemies
		r.pickups = node.Pickups
		r.shopStands = node.ShopStands
		r.destructibles = node.Destructibles
		for _, e := range r.enemies {
			if e.Alive {
				if e.IsBoss {
					r.roomHadBoss = true
				}
				spawned = append(spawned, e.toProto())
			}
		}
		for _, pk := range r.pickups {
			spawned = append(spawned, pk.toProto())
		}
		for _, stand := range r.shopStands {
			if !stand.Sold {
				spawned = append(spawned, stand.toProto())
			}
		}
		for _, ore := range r.destructibles {
			if ore.Alive {
				spawned = append(spawned, ore.toProto())
			}
		}
	} else {
		node.Initialized = true
		switch node.Role {
		case RoleStart, RolePortal:
			// 非战斗安全房与传送门房：0 怪，进房门即开
			if !node.Cleared {
				node.Cleared = true
				r.currentRoomCleared = true
				layoutChanged = true
			}
		case RoleShop:
			r.shopStands = r.generateShopStands(r.floor.MajorStage, r.floor.MinorStage, node.NodeID)
			for _, stand := range r.shopStands {
				spawned = append(spawned, stand.toProto())
			}
			if !node.Cleared {
				node.Cleared = true
				r.currentRoomCleared = true
				layoutChanged = true
			}
		case RoleOre:
			r.destructibles = r.generateOreEntities()
			for _, ore := range r.destructibles {
				spawned = append(spawned, ore.toProto())
			}
			if !node.Cleared {
				node.Cleared = true
				r.currentRoomCleared = true
				layoutChanged = true
			}
		case RoleSupply:
			for _, spec := range r.mapDef.PickupSpawns {
				pk := &PickupEntity{
					EntityID: r.allocEntityID(),
					ConfigID: spec.ConfigID,
					Pos:      resolveCollisions(spec.Pos, 0.35, r.mapDef),
				}
				r.pickups = append(r.pickups, pk)
				spawned = append(spawned, pk.toProto())
			}
			if !node.Cleared {
				node.Cleared = true
				r.currentRoomCleared = true
				r.roomsCleared++
				layoutChanged = true
			}
		default: // RoleNormal, RoleElite, RoleBoss
			for _, spec := range r.mapDef.EnemySpawns {
				adjusted := spec
				cfgID := spec.ConfigID
				if spec.IsBoss && cfgID == 0 {
					cfgID = SelectBossConfigID(r.seed)
				}
				cfg := getEnemyConfig(cfgID, spec.IsBoss)
				adjusted.Pos = safeEnemySpawnPos(spec.Pos, cfg.Radius, r.entryDir, r.mapDef)
				e := r.spawnEnemy(adjusted)
				if e.IsBoss {
					r.roomHadBoss = true
				}
				spawned = append(spawned, e.toProto())
			}
			for _, spec := range r.mapDef.PickupSpawns {
				pk := &PickupEntity{
					EntityID: r.allocEntityID(),
					ConfigID: spec.ConfigID,
					Pos:      resolveCollisions(spec.Pos, 0.35, r.mapDef),
				}
				r.pickups = append(r.pickups, pk)
				spawned = append(spawned, pk.toProto())
			}
			if len(r.enemies) == 0 && !r.roomHadBoss && !node.Cleared {
				node.Cleared = true
				r.currentRoomCleared = true
				r.roomsCleared++
				layoutChanged = true
			}
		}
	}

	if len(spawned) > 0 {
		r.broadcastEntitySpawn(spawned)
	}

	if node.Cleared || (r.aliveEnemyCount() == 0 && !r.roomHadBoss) {
		r.doorOpen = true
		r.broadcastDoorState(knight.DoorStateValue_DOOR_OPEN)
	} else {
		r.doorOpen = false
		r.broadcastDoorState(knight.DoorStateValue_DOOR_LOCKED)
	}
	if layoutChanged {
		r.broadcastFloorLayout()
	}
}

func (r *Room) saveCurrentNodeState() {
	if !r.gridMode || r.floor == nil {
		return
	}
	cur := r.floor.CurrentNode()
	if cur == nil {
		return
	}
	var aliveEnemies []*EnemyEntity
	for _, e := range r.enemies {
		if e.Alive {
			aliveEnemies = append(aliveEnemies, e)
		}
	}
	var unsoldStands []*ShopStandEntity
	for _, s := range r.shopStands {
		if !s.Sold {
			unsoldStands = append(unsoldStands, s)
		}
	}
	var aliveOres []*DestructibleEntity
	for _, d := range r.destructibles {
		if d.Alive {
			aliveOres = append(aliveOres, d)
		}
	}
	cur.Enemies = aliveEnemies
	cur.Pickups = append([]*PickupEntity(nil), r.pickups...)
	cur.ShopStands = unsoldStands
	cur.Destructibles = aliveOres
}

func (r *Room) cleanupRoomEntities() {
	var cleanupIDs []uint32
	for _, e := range r.enemies {
		if e.Alive {
			cleanupIDs = append(cleanupIDs, e.EntityID)
		}
	}
	for _, proj := range r.projectiles {
		cleanupIDs = append(cleanupIDs, proj.EntityID)
	}
	for _, pk := range r.pickups {
		cleanupIDs = append(cleanupIDs, pk.EntityID)
	}
	for _, stand := range r.shopStands {
		if !stand.Sold {
			cleanupIDs = append(cleanupIDs, stand.EntityID)
		}
	}
	for _, ore := range r.destructibles {
		if ore.Alive {
			cleanupIDs = append(cleanupIDs, ore.EntityID)
		}
	}
	if len(cleanupIDs) > 0 {
		r.broadcastEntityDespawn(cleanupIDs, knight.DespawnReason_DESPAWN_ROOM_CLEANUP)
	}
	r.enemies = nil
	r.projectiles = nil
	r.pickups = nil
	r.shopStands = nil
	r.destructibles = nil
}

func (r *Room) transitionToGridNode(targetNodeID uint32, exitDir uint32) {
	if r.floor == nil {
		return
	}
	target, ok := r.floor.ByID[targetNodeID]
	if !ok {
		return
	}
	r.saveCurrentNodeState()
	r.cleanupRoomEntities()

	r.floor.CurrentNodeID = target.NodeID
	target.Visited = true

	nextMap, ok := GetMap(target.MapID)
	if !ok {
		nextMap = map1Def
	}
	r.mapDef = nextMap
	r.entryDir = OppositeDoor(exitDir)
	r.transitionSeq++
	r.phase = phaseLoading
	r.loadingTicks = 0
	r.doorOpen = false
	r.roomHadBoss = false
	r.currentRoomCleared = target.Cleared

	spawnPoints := EntrySpawnsForDir(r.entryDir)
	spawns := r.resetPlayersForTransition(spawnPoints, nextMap)

	log.Printf("[world] room %d stage %d-%d transitioning to node=%d map=%d (%s) entry_dir=%d seq=%d",
		r.id, r.floor.MajorStage, r.floor.MinorStage, target.NodeID, nextMap.ID, nextMap.Name, r.entryDir, r.transitionSeq)
	r.broadcastFloorLayout()
	r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_RoomTransition{
		RoomTransition: r.buildRoomTransition(spawns),
	}})
}

func (r *Room) advanceToNextMinorStage() {
	if r.floor == nil {
		return
	}
	r.cleanupRoomEntities()

	nextMinor := r.floor.MinorStage + 1
	r.floor = GenerateFloorGraph(r.seed, r.floor.MajorStage, nextMinor, r.floor.TotalMinorStages)
	startNode := r.floor.CurrentNode()
	nextMap, ok := GetMap(startNode.MapID)
	if !ok {
		nextMap = map1Def
	}
	r.mapIDs = r.floor.MapIDs()
	r.mapDef = nextMap
	r.entryDir = DoorNone
	r.transitionSeq++
	r.phase = phaseLoading
	r.loadingTicks = 0
	r.doorOpen = false
	r.roomHadBoss = false
	r.currentRoomCleared = false

	spawns := r.resetPlayersForTransition(EntrySpawnsForDir(DoorNone), nextMap)

	log.Printf("[world] room %d advancing to stage %d-%d/%d (%d nodes, seq=%d)",
		r.id, r.floor.MajorStage, r.floor.MinorStage, r.floor.TotalMinorStages, len(r.floor.Nodes), r.transitionSeq)
	r.broadcastFloorLayout()
	r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_RoomTransition{
		RoomTransition: r.buildRoomTransition(spawns),
	}})
}

func (r *Room) resetPlayersForTransition(spawnPoints []Vec2, nextMap MapDef) []*knight.SpawnAssignment {
	spawns := make([]*knight.SpawnAssignment, 0, len(r.players))
	for i, p := range r.players {
		sp := resolveCollisions(spawnPoints[i%len(spawnPoints)], r.playerRadius, nextMap)
		p.Pos = sp
		p.Loaded = false
		clear(p.PendingInputs)
		p.PendingInputs = p.PendingInputs[:0]
		p.PrevButtons = 0
		p.BurstRemaining = 0
		p.BurstTimer = 0
		if p.Alive && p.InvulnTimer < 0.8 {
			p.InvulnTimer = 0.8
		}
		spawns = append(spawns, &knight.SpawnAssignment{
			Uid:  p.UID,
			PosX: sp.X,
			PosY: sp.Y,
		})
	}
	return spawns
}

const (
	enemyMinSafeEntryDist float64 = 5.0
	enemyPushAwayDist     float64 = 6.0
	enemySafeClampMinX    float32 = 2.0
	enemySafeClampMaxX    float32 = 28.0
	enemySafeClampMinY    float32 = 2.0
	enemySafeClampMaxY    float32 = 18.0
)

func minDistToSpawns(pos Vec2, spawns []Vec2) float64 {
	if len(spawns) == 0 {
		return math.Inf(1)
	}
	best := math.Inf(1)
	for _, sp := range spawns {
		d := math.Hypot(float64(pos.X-sp.X), float64(pos.Y-sp.Y))
		if d < best {
			best = d
		}
	}
	return best
}

// safeEnemySpawnPos 保障四向进房时敌怪/Boss 出生点与当前入口玩家出生组保持安全距离且不卡墙：
//   - 若原始坐标到入口出生组最小欧氏距离 < 5.0u，优先沿房间中心镜像翻转；
//   - 若镜像后仍 < 5.0u，则沿远离入口中心方向推离至 >= 6.0u（钳制在 [2,28]×[2,18] 内）；
//   - 最终始终经 resolveCollisions 确保绝不卡墙。
func safeEnemySpawnPos(pos Vec2, radius float32, entryDir uint32, m MapDef) Vec2 {
	spawns := EntrySpawnsForDir(entryDir)
	resolved := resolveCollisions(pos, radius, m)
	if minDistToSpawns(resolved, spawns) >= enemyMinSafeEntryDist {
		return resolved
	}

	mirrored := Vec2{X: m.Width - pos.X, Y: m.Height - pos.Y}
	mirroredResolved := resolveCollisions(mirrored, radius, m)
	if minDistToSpawns(mirroredResolved, spawns) >= enemyMinSafeEntryDist {
		return mirroredResolved
	}

	var cx, cy float64
	for _, sp := range spawns {
		cx += float64(sp.X)
		cy += float64(sp.Y)
	}
	cx /= float64(len(spawns))
	cy /= float64(len(spawns))

	dx := float64(pos.X) - cx
	dy := float64(pos.Y) - cy
	dist := math.Hypot(dx, dy)
	if dist < 1e-4 {
		dx = float64(m.Width)/2.0 - cx
		dy = float64(m.Height)/2.0 - cy
		dist = math.Hypot(dx, dy)
		if dist < 1e-4 {
			dx, dy, dist = 1, 0, 1
		}
	}
	ux, uy := dx/dist, dy/dist

	pushed := Vec2{
		X: clampF32(float32(cx+ux*enemyPushAwayDist), enemySafeClampMinX, enemySafeClampMaxX),
		Y: clampF32(float32(cy+uy*enemyPushAwayDist), enemySafeClampMinY, enemySafeClampMaxY),
	}
	return resolveCollisions(pushed, radius, m)
}

func (r *Room) buildRoomTransition(spawns []*knight.SpawnAssignment) *knight.RoomTransition {
	if r.gridMode && r.floor != nil {
		cur := r.floor.CurrentNode()
		var nodeID, doorsMask, roomRole uint32
		if cur != nil {
			nodeID = cur.NodeID
			doorsMask = cur.DoorsMask
			roomRole = uint32(cur.Role)
		}
		var roomIdx uint32
		if nodeID > 0 {
			roomIdx = nodeID - 1
		}
		return &knight.RoomTransition{
			MapId:         r.mapDef.ID,
			Spawns:        spawns,
			RoomIndex:     roomIdx,
			TotalRooms:    uint32(len(r.floor.Nodes)),
			NodeId:        nodeID,
			DoorsMask:     doorsMask,
			EntryDir:      r.entryDir,
			MajorStage:    r.floor.MajorStage,
			MinorStage:    r.floor.MinorStage,
			RoomRole:      roomRole,
			TransitionSeq: r.transitionSeq,
		}
	}
	doorsMask := DoorEast
	if r.currentIdx+1 >= len(r.mapIDs) || r.mapDef.Role == RoleBoss {
		doorsMask = DoorNone
	}
	return &knight.RoomTransition{
		MapId:         r.mapDef.ID,
		Spawns:        spawns,
		RoomIndex:     uint32(r.currentIdx),
		TotalRooms:    uint32(len(r.mapIDs)),
		DoorsMask:     doorsMask,
		EntryDir:      DoorNone,
		MajorStage:    DefaultMajorStage,
		MinorStage:    1,
		RoomRole:      uint32(r.mapDef.Role),
		TransitionSeq: r.transitionSeq,
	}
}

func (r *Room) broadcastFloorLayout() {
	if !r.gridMode || r.floor == nil {
		return
	}
	r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_FloorLayout{
		FloorLayout: r.floor.ToProto(),
	}})
}

func (r *Room) transitionToNextRoom() {
	r.cleanupRoomEntities()

	r.currentIdx++
	nextID := r.mapIDs[r.currentIdx]
	nextMap, ok := GetMap(nextID)
	if !ok {
		nextMap = map1Def
	}
	r.mapDef = nextMap
	r.transitionSeq++
	r.phase = phaseLoading
	r.loadingTicks = 0
	r.doorOpen = false
	r.roomHadBoss = false
	r.currentRoomCleared = false

	spawns := r.resetPlayersForTransition(nextMap.Spawns, nextMap)

	log.Printf("[world] room %d transitioning to idx=%d/%d map=%d (%s)",
		r.id, r.currentIdx+1, len(r.mapIDs), nextMap.ID, nextMap.Name)
	r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_RoomTransition{
		RoomTransition: r.buildRoomTransition(spawns),
	}})
}

func (r *Room) aliveEnemyCount() int {
	n := 0
	for _, e := range r.enemies {
		if e.Alive {
			n++
		}
	}
	return n
}

func (r *Room) hasAliveBoss() bool {
	for _, e := range r.enemies {
		if e.Alive && e.IsBoss {
			return true
		}
	}
	return false
}

func (r *Room) alivePlayerCount() int {
	n := 0
	for _, p := range r.players {
		if p.Alive {
			n++
		}
	}
	return n
}

func (r *Room) allAlivePlayersInExit() bool {
	return r.allAlivePlayersInRect(r.mapDef.ExitZone)
}

func (r *Room) allAlivePlayersInRect(zone Rect) bool {
	aliveCount := 0
	for _, p := range r.players {
		if !p.Alive {
			continue
		}
		aliveCount++
		if !pointInRect(p.Pos, zone) {
			return false
		}
	}
	return aliveCount > 0
}

func (r *Room) finishMatch(outcome knight.GameOutcome) {
	if r.phase == phaseClosed {
		return
	}
	r.phase = phaseClosed

	dur := uint32(math.Round(time.Since(r.startedAt).Seconds()))
	if dur == 0 {
		dur = 1
	}

	stats := make([]MatchPlayerStat, 0, len(r.players)+len(r.leftPlayers))
	recipients := make([]uint64, 0, len(r.players))
	for _, p := range r.players {
		recipients = append(recipients, p.UID)
		bd := CalcMatchCoinsBreakdown(outcome, r.roomsCleared, p.NormalKills, p.EliteKills, p.BossKills, p.Gold, p.Alive, dur)
		stats = append(stats, MatchPlayerStat{
			UID:              p.UID,
			CharacterID:      p.ConfigID,
			WeaponID:         p.WeaponID,
			Kills:            p.Kills,
			NormalKills:      p.NormalKills,
			EliteKills:       p.EliteKills,
			BossKills:        p.BossKills,
			DamageDealt:      p.DamageDealt,
			DamageTaken:      p.DamageTaken,
			Alive:            p.Alive,
			GoldRemaining:    p.Gold,
			CoinsEarned:      bd.Total,
			CoinsProgress:    bd.Progress,
			CoinsKills:       bd.Kills,
			CoinsGoldConvert: bd.GoldConvert,
			CoinsBonus:       bd.Bonus,
		})
	}
	for _, lp := range r.leftPlayers {
		bd := CalcMatchCoinsBreakdown(outcome, r.roomsCleared, lp.NormalKills, lp.EliteKills, lp.BossKills, lp.GoldRemaining, false, dur)
		lp.CoinsEarned = bd.Total
		lp.CoinsProgress = bd.Progress
		lp.CoinsKills = bd.Kills
		lp.CoinsGoldConvert = bd.GoldConvert
		lp.CoinsBonus = bd.Bonus
		stats = append(stats, lp)
	}

	report := MatchFinishReport{
		RoomID:       r.id,
		Outcome:      outcome,
		DurationSec:  dur,
		Seed:         r.seed,
		Players:      stats,
		RecipientUID: recipients,
	}

	if r.onMatchFinish != nil {
		r.onMatchFinish(report)
	}
}

// enqueueInputBatch 将已通过协议校验的 InputBatch 中尚未处理的新输入入队。
func (r *Room) enqueueInputBatch(uid uint64, batch *knight.InputBatch) {
	if r.phase != phaseActive {
		return
	}
	p, ok := r.byUID[uid]
	if !ok || !p.Alive {
		return
	}
	cutoff := p.LastInputSeq
	if n := len(p.PendingInputs); n > 0 {
		cutoff = p.PendingInputs[n-1].Seq
	}
	for _, cmd := range batch.Inputs {
		if cmd.Seq <= cutoff {
			continue
		}
		if len(p.PendingInputs) >= MaxInputBatchSize {
			break
		}
		p.PendingInputs = append(p.PendingInputs, cmd)
		cutoff = cmd.Seq
	}
}

// removePlayer 对局中移除断线/离开玩家：向剩余玩家广播 EntityDespawn + PlayerLeft。
// 返回 true 表示房间已空并关闭。
func (r *Room) removePlayer(uid uint64, reason string) bool {
	p, ok := r.byUID[uid]
	if !ok {
		return len(r.players) == 0
	}
	// 记录断线玩家统计（结算中 alive=false，protocol.md §5.6）
	r.leftPlayers = append(r.leftPlayers, MatchPlayerStat{
		UID:           p.UID,
		CharacterID:   p.ConfigID,
		WeaponID:      p.WeaponID,
		Kills:         p.Kills,
		NormalKills:   p.NormalKills,
		EliteKills:    p.EliteKills,
		BossKills:     p.BossKills,
		DamageDealt:   p.DamageDealt,
		DamageTaken:   p.DamageTaken,
		Alive:         false,
		GoldRemaining: p.Gold,
	})

	clear(p.PendingInputs)
	p.PendingInputs = nil
	delete(r.byUID, uid)
	for i, cur := range r.players {
		if cur.UID == uid {
			r.players = append(r.players[:i], r.players[i+1:]...)
			break
		}
	}

	log.Printf("[world] room %d player uid=%d left (reason=%s, remaining=%d)", r.id, uid, reason, len(r.players))
	if len(r.players) == 0 {
		r.phase = phaseClosed
		log.Printf("[world] room %d closed (empty)", r.id)
		return true
	}

	r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_EntityDespawn{
		EntityDespawn: &knight.EntityDespawn{
			EntityIds: []uint32{p.EntityID},
			Reason:    knight.DespawnReason_DESPAWN_KILLED,
		},
	}})
	r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_PlayerLeft{
		PlayerLeft: &knight.PlayerLeft{
			Uid:    uid,
			Reason: leftReasonProto(reason),
		},
	}})

	if r.phase == phaseActive && r.alivePlayerCount() == 0 {
		r.finishMatch(knight.GameOutcome_OUTCOME_DEFEAT)
		return false
	}
	if r.phase == phaseLoading && r.allLoaded() {
		r.activate()
	}
	return false
}

// leftReasonProto 将事件层离场原因映射为协议 LeftReason。
func leftReasonProto(reason string) knight.LeftReason {
	switch reason {
	case event.LeaveActive, event.LeaveDisconnect:
		return knight.LeftReason_LEFT_DISCONNECT
	default:
		return knight.LeftReason_LEFT_DISCONNECT
	}
}

// broadcastSnapshots 按客户端单播全量快照（各自携带自己的 last_input_seq）。
// 已阵亡玩家（!p.Alive）在死亡时已广播 EntityDespawn，不再写入快照实体列表，
// 避免客户端兜底重建死亡实体（阵亡玩家本身仍继续接收快照观战队友）。
func (r *Room) broadcastSnapshots() {
	total := len(r.players) + len(r.enemies) + len(r.projectiles) + len(r.pickups) + len(r.shopStands) + len(r.destructibles)
	entities := make([]*knight.EntityState, 0, total)
	for _, p := range r.players {
		if !p.Alive {
			continue
		}
		entities = append(entities, p.toProto())
	}
	for _, e := range r.enemies {
		if e.Alive {
			entities = append(entities, e.toProto())
		}
	}
	for _, proj := range r.projectiles {
		entities = append(entities, proj.toProto())
	}
	for _, pk := range r.pickups {
		entities = append(entities, pk.toProto())
	}
	for _, stand := range r.shopStands {
		if !stand.Sold {
			entities = append(entities, stand.toProto())
		}
	}
	for _, ore := range r.destructibles {
		if ore.Alive {
			entities = append(entities, ore.toProto())
		}
	}

	for _, p := range r.players {
		data, err := protocol.Encode(&knight.Envelope{Payload: &knight.Envelope_Snapshot{
			Snapshot: &knight.Snapshot{
				Tick:         r.tickNum,
				LastInputSeq: p.LastInputSeq,
				BaselineSeq:  0,
				Entities:     entities,
			},
		}})
		if err != nil {
			log.Printf("[world] encode snapshot failed: %v", err)
			return
		}
		r.uidSender.SendToUID(p.UID, data, kcp2k.ChannelReliable)
	}
}

func (r *Room) broadcastEntitySpawn(entities []*knight.EntityState) {
	if len(entities) == 0 {
		return
	}
	r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_EntitySpawn{
		EntitySpawn: &knight.EntitySpawn{Entities: entities},
	}})
}

func (r *Room) broadcastEntityDespawn(ids []uint32, reason knight.DespawnReason) {
	if len(ids) == 0 {
		return
	}
	r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_EntityDespawn{
		EntityDespawn: &knight.EntityDespawn{
			EntityIds: ids,
			Reason:    reason,
		},
	}})
}

func (r *Room) broadcastDoorState(val knight.DoorStateValue) {
	r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_DoorState{
		DoorState: &knight.DoorState{State: val},
	}})
}

func (r *Room) sendReliableTo(uid uint64, env *knight.Envelope) {
	data, err := protocol.Encode(env)
	if err != nil {
		log.Printf("[world] encode event failed: %v", err)
		return
	}
	r.uidSender.SendToUID(uid, data, kcp2k.ChannelReliable)
}

func (r *Room) broadcastReliable(env *knight.Envelope) {
	data, err := protocol.Encode(env)
	if err != nil {
		log.Printf("[world] encode event failed: %v", err)
		return
	}
	for _, p := range r.players {
		r.uidSender.SendToUID(p.UID, data, kcp2k.ChannelReliable)
	}
}

// validateInputBatch 校验 InputBatch 协议契约（knight.proto / protocol.md §5.5）：
// 最多 120 条、seq 从 1 起严格单调递增、first_seq == inputs[0].seq。
func validateInputBatch(batch *knight.InputBatch) error {
	if batch == nil {
		return errors.New("nil input batch")
	}
	if len(batch.Inputs) > MaxInputBatchSize {
		return fmt.Errorf("input batch too large: %d > %d", len(batch.Inputs), MaxInputBatchSize)
	}
	if len(batch.Inputs) == 0 {
		return nil
	}
	first := batch.Inputs[0]
	if first == nil || first.Seq == 0 {
		return errors.New("input seq must be >= 1")
	}
	if batch.FirstSeq != first.Seq {
		return fmt.Errorf("first_seq %d != inputs[0].seq %d", batch.FirstSeq, first.Seq)
	}
	for i := 1; i < len(batch.Inputs); i++ {
		cur := batch.Inputs[i]
		if cur == nil || cur.Seq <= batch.Inputs[i-1].Seq {
			return errors.New("input seq must be strictly increasing")
		}
	}
	return nil
}
