package world

import (
	"errors"
	"fmt"
	"log"
	"math"
	"math/rand/v2"
	"sync/atomic"
	"time"

	"knight-server/internal/event"
	"knight-server/internal/kcp2k"
	"knight-server/internal/protocol"

	knight "knight-server/protogen"
)

// 权威模拟与协议常量已全部迁移至 Luban TbGlobalConfig（见 luban_tables.go）。

// 濒死倒地与团队救援权威常量（对齐 玩法内容扩充设计文档 §3.3）。
const (
	downedDurationSec   float32 = 18.0
	downedMoveSpeedMult float32 = 0.35
	reviveRadius        float32 = 2.0
	reviveDurationSec   float32 = 2.5
	reviveDecayRate     float32 = 0.5
	reviveHPRatio       float64 = 0.30
	reviveInvulnSec     float32 = 2.0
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
	phaseTalentSelect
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

// MatchMeta 对局扩展元数据（关卡进度、清房数、遭遇的 Boss ID）。
type MatchMeta struct {
	ReachedStage string
	RoomsCleared uint32
	BossID       uint32
}

// MatchFinishReport 对局结束报告，交给 Manager 持久化并下发 GameResult。
type MatchFinishReport struct {
	RoomID       uint32
	Outcome      knight.GameOutcome
	DurationSec  uint32
	Seed         uint64
	ReachedStage string
	RoomsCleared uint32
	BossID       uint32
	Players      []MatchPlayerStat
	RecipientUID []uint64 // 当前仍在房间内需要接收 GameResult 的玩家
}

// BattlePlayerSummary 战斗房间内单个玩家的只读摘要（供管理后台展示）。
type BattlePlayerSummary struct {
	UID         uint64 `json:"uid,string"`
	CharacterID uint32 `json:"character_id"`
	WeaponID    uint32 `json:"weapon_id"`
	HP          int32  `json:"hp"`
	MaxHP       int32  `json:"max_hp"`
	Shield      int32  `json:"shield"`
	MaxShield   int32  `json:"max_shield"`
	Energy      int32  `json:"energy"`
	MaxEnergy   int32  `json:"max_energy"`
	Gold        uint32 `json:"gold"`
	Kills       uint32 `json:"kills"`
	Alive       bool   `json:"alive"`
}

// BattleRoomSummary 活跃战斗房间的只读摘要（供管理后台展示）。
type BattleRoomSummary struct {
	RoomID       uint32                `json:"room_id"`
	Stage        string                `json:"stage"`
	ElapsedSec   uint32                `json:"elapsed_sec"`
	Seed         uint64                `json:"seed,string"`
	AlivePlayers int                   `json:"alive_players"`
	TotalPlayers int                   `json:"total_players"`
	RoomRole     string                `json:"room_role"`
	RoomsCleared uint32                `json:"rooms_cleared"`
	MapID        uint32                `json:"map_id"`
	StartedAt    time.Time             `json:"started_at"`
	Players      []BattlePlayerSummary `json:"players"`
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
	BaseCrit      float32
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
	Downed                   bool
	DownedTimer              float32
	DownedMaxTimer           float32
	ReviveProgress           float32
	AuraPulseDedupTimer      float32
	Loaded                   bool
	LastInputSeq  uint32
	InputBudget   int
	PendingInputs []*knight.InputCmd
	PrevButtons   uint32

	// 武器与连发/蓄力冷却
	WeaponCD       float32
	BurstRemaining int
	BurstTimer     float32
	ChargeTime     float32
	ChargeMaxSec   float32

	// 主动技能冷却
	SkillCD      float32
	SkillCDTotal float32

	// 增益/状态计时器
	InvulnTimer          float32
	ShieldTimer          float32
	DamagedTimer         float32
	HasteBuffTimer       float32
	ShadowBoostTimer     float32
	PlayerBurnTimer      float32
	PlayerBurnTickTimer  float32
	PlayerBurnAttackerID uint32
	PlayerFreezeTimer    float32

	// 专属被动天赋（Lv >= 6 生效）
	PassiveID       uint32
	PassiveUnlocked bool

	// D4 局内构筑天赋（ID 1..18）与触发节流/冷却计时器
	Talents                 map[uint32]bool
	OwnedTalents            []uint32
	ElementCycleIdx         uint32
	TalentCritEnergyCD      float32
	TalentShieldShockwaveCD float32
	TalentFieldSynergyCD    float32
	TalentAssistShieldCD    float32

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
	if p.HasteBuffTimer > 0 {
		flags |= StatusFlagHasteBuff
	}
	if p.ShadowBoostTimer > 0 {
		flags |= StatusFlagShadowBoost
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

func (p *PlayerEntity) clearCharge() {
	p.ChargeTime = 0
	p.ChargeMaxSec = 0
}

func (p *PlayerEntity) chargeRatio() float32 {
	if !p.Alive || p.Downed || p.ChargeTime <= 0 || p.ChargeMaxSec <= 0 {
		return 0
	}
	return clampF32(p.ChargeTime/p.ChargeMaxSec, 0, 1)
}

func (p *PlayerEntity) elementStatusMask() uint32 {
	if !p.Alive || p.Downed {
		return 0
	}
	var mask uint32
	if p.PlayerBurnTimer > 0 {
		mask |= uint32(knight.ElementStatusFlag_ELEMENT_STATUS_BURN)
	}
	if p.PlayerFreezeTimer > 0 {
		mask |= uint32(knight.ElementStatusFlag_ELEMENT_STATUS_FREEZE)
	}
	return mask
}

func (p *PlayerEntity) toProto() *knight.EntityState {
	state := p.AnimState
	var downedRatio, reviveRatio float32
	if !p.Alive {
		state = knight.EntityAnimState_ANIM_DEAD
	} else if p.Downed {
		state = knight.EntityAnimState_ANIM_DOWNED
		if p.DownedMaxTimer > 0 {
			downedRatio = clampF32(p.DownedTimer/p.DownedMaxTimer, 0, 1)
		}
		if reviveDurationSec > 0 {
			reviveRatio = clampF32(p.ReviveProgress/reviveDurationSec, 0, 1)
		}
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
		DownedRatio:       downedRatio,
		ReviveRatio:       reviveRatio,
		ChargeRatio:       p.chargeRatio(),
		ElementStatusMask: p.elementStatusMask(),
	}
}

// Room 单局战斗房间实例，实现 tick.Tickable。
// 构造后交给 tick.Runner 驱动，内部状态仅在模拟 goroutine 上读写。
type Room struct {
	id     uint32
	seed   uint64
	mapDef MapDef
	// geom 当前生效碰撞几何（静态墙 + 生效门挡板，契约 §4）；切房 / 门状态变化时经 refreshGeom 重算。
	geom CollisionGeom

	// 3.1~3.2 大关-小关 2D 网格地牢状态
	floor              *FloorInstance
	totalMajorStages   uint32
	totalMinorStages   uint32
	entryDir           uint32
	transitionSeq      uint32
	sharedResourceDrop bool

	// D4 多人同步三选一局内天赋阶段状态
	talentOfferSeq       uint32
	talentStageMajor     uint32
	talentStageMinor     uint32
	talentNextMajor      uint32
	talentNextMinor      uint32
	talentTimer          float32
	talentBroadcastTimer float32
	talentOptionsByUID   map[uint64][]uint32
	talentChosenByUID    map[uint64]uint32
	talentVoterOrder     []uint64

	startedAt time.Time
	rng       *rand.Rand

	phase              roomPhase
	loadingTicks       int
	loadedTimeoutTicks int
	doorOpen           bool
	roomHadBoss        bool
	bossID             uint32
	currentRoomCleared bool
	roomsCleared       uint32
	initialPlayerCount int
	coinMultiplier     float64
	cfgSnap            *GameConfigSnapshot
	summarySnap        atomic.Pointer[BattleRoomSummary]

	// 多波次战斗房运行时状态（Normal / Elite 房启用 2 波次）
	waveIndex         uint32
	waveTotal         uint32
	pendingWaves      [][]EnemySpawnSpec
	waveWarningActive bool
	waveWarningTimer  float32
	waveWarningSpecs  []EnemySpawnSpec

	tickNum             uint32
	snapshotEveryTicks  int
	snapshotTickCounter int

	moveSpeed    float32
	playerRadius float32

	nextEntityID uint32
	players      []*PlayerEntity
	byUID        map[uint64]*PlayerEntity
	leftPlayers  []MatchPlayerStat

	enemies              []*EnemyEntity
	projectiles          []*ProjectileEntity
	iteratingProjectiles bool
	inElementReaction    bool
	pendingProjectiles   []*ProjectileEntity
	pickups              []*PickupEntity
	shopStands           []*ShopStandEntity
	destructibles        []*DestructibleEntity
	fields               []*FieldEntity

	uidSender     UIDSender
	onMatchFinish func(report MatchFinishReport)
}

type roomConfig struct {
	roomID             uint32
	seed               uint64
	totalMajorStages   uint32
	totalMinorStages   uint32
	sharedResourceDrop *bool
	playerUIDs         []uint64
	playerLoadouts     []event.PlayerLoadout
	loadedTimeoutTicks int
	snapshotEveryTicks int
	moveSpeed          float32
	playerRadius       float32
	playerHP           int32
	coinMultiplier     float64
	cfgSnap            *GameConfigSnapshot
	uidSender          UIDSender
	onMatchFinish      func(report MatchFinishReport)
}

func newRoom(cfg roomConfig) (*Room, []*knight.SpawnAssignment) {
	seed := cfg.seed
	if seed == 0 {
		seed = uint64(time.Now().UnixNano())
	}

	sharedDrop := globalCfg.SharedGoldDropDefault
	if cfg.sharedResourceDrop != nil {
		sharedDrop = *cfg.sharedResourceDrop
	}

	totalMajor := cfg.totalMajorStages
	if totalMajor == 0 {
		totalMajor = DefaultTotalMajorStages
	}
	totalMinor := cfg.totalMinorStages
	if totalMinor == 0 {
		totalMinor = DefaultTotalMinorStages
	}
	floor := GenerateFloorGraph(seed, DefaultMajorStage, 1, totalMinor)
	mapDef := mapOrStart(floor.CurrentNode().MapID)
	spawnPoints := mapDef.EntrySpawnsFor(DoorNone)

	cfgSnap := cfg.cfgSnap
	if cfgSnap == nil && defaultConfigRegistry != nil {
		cfgSnap = defaultConfigRegistry.Current()
	}

	coinMult := cfg.coinMultiplier
	if coinMult <= 0 || math.IsNaN(coinMult) || math.IsInf(coinMult, 0) {
		if cfgSnap != nil && cfgSnap.CoinMultiplier > 0 && !math.IsNaN(cfgSnap.CoinMultiplier) && !math.IsInf(cfgSnap.CoinMultiplier, 0) {
			coinMult = cfgSnap.CoinMultiplier
		} else {
			coinMult = 1.0
		}
	}
	initPlayers := len(cfg.playerUIDs)
	if initPlayers < 1 {
		initPlayers = 1
	}
	r := &Room{
		id:                 cfg.roomID,
		seed:               seed,
		mapDef:             mapDef,
		floor:              floor,
		totalMajorStages:   totalMajor,
		totalMinorStages:   totalMinor,
		entryDir:           DoorNone,
		transitionSeq:      1,
		sharedResourceDrop: sharedDrop,
		startedAt:          time.Now(),
		rng:                rand.New(rand.NewPCG(seed, seed^0xa5a5a5a5a5a5a5a5)),
		phase:              phaseLoading,
		loadedTimeoutTicks: cfg.loadedTimeoutTicks,
		snapshotEveryTicks: cfg.snapshotEveryTicks,
		initialPlayerCount: initPlayers,
		coinMultiplier:     coinMult,
		cfgSnap:            cfgSnap,
		moveSpeed:          cfg.moveSpeed,
		playerRadius:       cfg.playerRadius,
		nextEntityID:       1,
		players:            make([]*PlayerEntity, 0, len(cfg.playerUIDs)),
		byUID:              make(map[uint64]*PlayerEntity, len(cfg.playerUIDs)),
		uidSender:          cfg.uidSender,
		onMatchFinish:      cfg.onMatchFinish,
	}
	r.refreshGeom()

	loadoutByUID := make(map[uint64]event.PlayerLoadout, len(cfg.playerLoadouts))
	for _, lo := range cfg.playerLoadouts {
		loadoutByUID[lo.UID] = lo
	}

	spawns := make([]*knight.SpawnAssignment, 0, len(cfg.playerUIDs))
	for i, uid := range cfg.playerUIDs {
		spawn := resolveCollisions(spawnPoints[i%len(spawnPoints)], cfg.playerRadius, r.geom)
		charID := DefaultPlayerConfigID
		weaponID := DefaultPlayerWeaponID
		level := uint32(1)
		skillID := DefaultPlayerSkillID
		maxHP := cfg.playerHP
		moveSpeed := cfg.moveSpeed
		if lo, hasLO := loadoutByUID[uid]; hasLO {
			if r.hasCharacter(lo.CharacterID) {
				charID = lo.CharacterID
			}
			if r.hasWeapon(lo.WeaponID) {
				weaponID = lo.WeaponID
			}
			level = ClampCharacterLevel(lo.CharacterLevel)
			if charCfg, ok := r.characterConfig(charID); ok {
				maxHP = CharacterMaxHP(charCfg, level)
				moveSpeed = charCfg.Speed
				skillID = charCfg.SkillID
			}
		}
		var maxShield, maxEnergy, shieldRegenAmount int32
		var shieldRegenDelay, shieldRegenInterval, baseCrit float32
		var shieldOverflowProtection bool
		var passiveID uint32
		passiveUnlocked := CharacterPassiveUnlocked(level)
		if charCfg, ok := r.characterConfig(charID); ok {
			maxShield = CharacterMaxShield(charCfg, level)
			maxEnergy = CharacterMaxEnergy(charCfg, level)
			shieldRegenDelay = charCfg.ShieldRegenDelay
			shieldRegenInterval = charCfg.ShieldRegenInterval
			shieldRegenAmount = charCfg.ShieldRegenAmount
			shieldOverflowProtection = charCfg.ShieldOverflowProtection
			baseCrit = CharacterBaseCrit(charCfg, level)
			passiveID = charCfg.PassiveID
			if passiveUnlocked && passiveID == PassivePaladinFastRegen {
				if fastDelay := passiveStatFixed(passiveID, PassiveStatShieldRegenDelayMs, 0); fastDelay > 0 && shieldRegenDelay > fastDelay {
					shieldRegenDelay = fastDelay
				}
			}
		}
		if maxHP <= 0 {
			maxHP = DefaultPlayerHP
		}
		if moveSpeed <= 0 {
			moveSpeed = DefaultMoveSpeed
		}
		skillCD := skillCooldownForLevel(skillID, level)
		p := &PlayerEntity{
			EntityID:                 r.allocEntityID(),
			UID:                      uid,
			ConfigID:                 charID,
			Level:                    level,
			WeaponID:                 weaponID,
			SkillID:                  skillID,
			MoveSpeed:                moveSpeed,
			DamageScale:              CharacterDamageScale(level),
			BaseCrit:                 baseCrit,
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
			PassiveID:                passiveID,
			PassiveUnlocked:          passiveUnlocked,
			Talents:                  make(map[uint32]bool, 5),
		}
		r.players = append(r.players, p)
		r.byUID[uid] = p
		spawns = append(spawns, &knight.SpawnAssignment{
			Uid:  uid,
			PosX: spawn.X,
			PosY: spawn.Y,
		})
	}
	r.refreshSummary()
	return r, spawns
}

func (r *Room) characterConfig(id uint32) (CharacterConfig, bool) {
	if r != nil && r.cfgSnap != nil {
		return r.cfgSnap.Character(id)
	}
	return GetCharacterConfig(id)
}

func (r *Room) hasCharacter(id uint32) bool {
	if r != nil && r.cfgSnap != nil {
		return r.cfgSnap.HasCharacter(id)
	}
	return IsValidCharacterID(id)
}

func (r *Room) weaponConfig(id uint32) WeaponConfig {
	if r != nil && r.cfgSnap != nil {
		return r.cfgSnap.WeaponOrDefault(id)
	}
	return GetWeaponConfig(id)
}

func (r *Room) weaponConfigLookup(id uint32) (WeaponConfig, bool) {
	if r != nil && r.cfgSnap != nil {
		return r.cfgSnap.Weapon(id)
	}
	w, ok := builtinWeapons[id]
	return w, ok
}

func (r *Room) hasWeapon(id uint32) bool {
	if r != nil && r.cfgSnap != nil {
		return r.cfgSnap.HasWeapon(id)
	}
	return IsValidWeaponID(id)
}

func (r *Room) itemConfig(id uint32) (ItemConfig, bool) {
	if r != nil && r.cfgSnap != nil {
		return r.cfgSnap.ItemSpec(id)
	}
	return GetItemConfig(id)
}

func (r *Room) shopPriceForItem(itemConfigID uint32) uint32 {
	if r != nil && r.cfgSnap != nil {
		return r.cfgSnap.ShopPriceForItem(itemConfigID)
	}
	return ShopPriceForItem(itemConfigID)
}

// refreshSummary 在模拟 goroutine 上构建不可变只读摘要快照并原子发布，供管理后台无锁读取。
func (r *Room) refreshSummary() {
	stage := ""
	role := r.mapDef.Role.String()
	if r.floor != nil {
		stage = fmt.Sprintf("%d-%d", r.floor.MajorStage, r.floor.MinorStage)
		if cur := r.floor.CurrentNode(); cur != nil {
			role = cur.Role.String()
		}
	}
	players := make([]BattlePlayerSummary, 0, len(r.players))
	alive := 0
	for _, p := range r.players {
		if p.Alive {
			alive++
		}
		players = append(players, BattlePlayerSummary{
			UID:         p.UID,
			CharacterID: p.ConfigID,
			WeaponID:    p.WeaponID,
			HP:          p.HP,
			MaxHP:       p.MaxHP,
			Shield:      p.Shield,
			MaxShield:   p.MaxShield,
			Energy:      p.Energy,
			MaxEnergy:   p.MaxEnergy,
			Gold:        p.Gold,
			Kills:       p.Kills,
			Alive:       p.Alive,
		})
	}
	snap := &BattleRoomSummary{
		RoomID:       r.id,
		Stage:        stage,
		Seed:         r.seed,
		AlivePlayers: alive,
		TotalPlayers: len(r.players),
		RoomRole:     role,
		RoomsCleared: r.roomsCleared,
		MapID:        r.mapDef.ID,
		StartedAt:    r.startedAt,
		Players:      players,
	}
	r.summarySnap.Store(snap)
}

// currentDoorsMask 返回当前网格节点的四向门掩码。
func (r *Room) currentDoorsMask() uint32 {
	if r.floor != nil {
		if cur := r.floor.CurrentNode(); cur != nil {
			return cur.DoorsMask
		}
	}
	return DoorNone
}

// refreshGeom 按当前房间模板、门掩码与门状态重算生效碰撞几何（契约 §4）。
func (r *Room) refreshGeom() {
	r.geom = r.mapDef.Geom(r.currentDoorsMask(), r.doorOpen)
}

// setDoorOpen 更新门状态并同步重算碰撞几何（门挡板随之生效 / 失效）。
func (r *Room) setDoorOpen(open bool) {
	r.doorOpen = open
	r.refreshGeom()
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
	case phaseTalentSelect:
		r.tickTalentSelect(dt)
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
		cdStep := stepSec
		if p.HasteBuffTimer > 0 {
			cdStep = stepSec * hasteBuffCooldownRate
		}
		tickTimer(&p.WeaponCD, cdStep)
		tickTimer(&p.SkillCD, stepSec)
		tickTimer(&p.InvulnTimer, stepSec)
		tickTimer(&p.ShieldTimer, stepSec)
		tickTimer(&p.DamagedTimer, stepSec)
		tickTimer(&p.HasteBuffTimer, stepSec)
		tickTimer(&p.ShadowBoostTimer, stepSec)
		tickTimer(&p.TalentCritEnergyCD, stepSec)
		tickTimer(&p.TalentShieldShockwaveCD, stepSec)
		tickTimer(&p.TalentFieldSynergyCD, stepSec)
		tickTimer(&p.TalentAssistShieldCD, stepSec)
		if !p.Downed {
			r.tickPlayerShieldRegen(p, stepSec)
			r.tickPlayerBurst(p, stepSec)
			r.tickPlayerElementStatuses(p, stepSec)
			if r.phase == phaseClosed {
				return
			}
		}

		// 令牌桶补充：每 30Hz tick 补充 1 个输入额度，上限 maxInputBudget 以吸收网络抖动，
		// 长期平均速率严格锁定为 1 输入/tick，防止高频输入加速作弊。
		if p.InputBudget < maxInputBudget {
			p.InputBudget++
		}
		if len(p.PendingInputs) == 0 {
			if p.Downed {
				p.AnimState = knight.EntityAnimState_ANIM_DOWNED
			} else {
				p.AnimState = knight.EntityAnimState_ANIM_IDLE
			}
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
	if r.phase == phaseClosed {
		return
	}

	// 2b. 战场交互物（圣光阵脉冲/暗影残像延时复刻与到期新星）
	r.tickFields(stepSec)
	if r.phase == phaseClosed {
		return
	}

	// 2c. 濒死倒地流血倒计时与团队救援推进
	r.tickDownedPlayers(stepSec)
	if r.phase == phaseClosed {
		return
	}

	// 3. 怪物与 Boss AI、多波次落雷预警刷怪及矿石受击计时器
	r.tickEnemies(stepSec)
	if r.phase == phaseClosed {
		return
	}
	r.tickWaveWarning(stepSec)
	r.tickDestructibles(stepSec)

	// 4. 自动吸附资源掉落（金币 / 能量球）推进与结算
	r.stepPickups(stepSec)

	// 5. 胜负判定（终局 Boss 房击杀即胜利；非终局 Boss 房 1-5/2-5 清房解锁门并生成跨大关传送门）
	portalSpawnedThisTick := false
	if r.roomHadBoss && !r.hasAliveBoss() {
		r.reviveAllDownedPlayers()
		justCleared := false
		if cur := r.floor.CurrentNode(); cur != nil && !cur.Cleared {
			cur.Cleared = true
			r.currentRoomCleared = true
			r.roomsCleared++
			justCleared = true
		}
		if r.isFinalMajorStage() {
			if justCleared {
				r.broadcastFloorLayout()
			}
			r.finishMatch(knight.GameOutcome_OUTCOME_VICTORY)
			return
		}
		r.roomHadBoss = false
		if justCleared {
			r.applyTeamVitalAura()
		}
		r.setDoorOpen(true)
		r.broadcastDoorState(knight.DoorStateValue_DOOR_OPEN)
		r.broadcastFloorLayout()
		r.spawnStagePortal()
		portalSpawnedThisTick = true
	}
	if r.standingPlayerCount() == 0 {
		r.finishMatch(knight.GameOutcome_OUTCOME_DEFEAT)
		return
	}

	// 6. 清怪推进下一波或解锁出口
	if !r.doorOpen && !r.roomHadBoss && r.aliveEnemyCount() == 0 {
		if r.waveWarningActive {
			// 等待 1.2s 落雷预警倒计时结束后刷出下一波
		} else if len(r.pendingWaves) > 0 {
			r.startNextWaveWarning()
		} else {
			r.unlockClearedRoom()
		}
	}

	// 7. 全员存活玩家进入出口或传送门 → 切房 / 切下一小关 / 跨大关
	if r.doorOpen {
		if cur := r.floor.CurrentNode(); cur != nil {
			// 7a. 传送门房中央传送门触发 → 切下一小关（或进入三选一天赋阶段）
			if cur.Role == RolePortal && r.mapDef.PortalZone != nil && r.floor.MinorStage < r.floor.TotalMinorStages &&
				r.allAlivePlayersInRect(*r.mapDef.PortalZone) {
				r.tryAdvanceStage(r.floor.MajorStage, r.floor.MinorStage+1)
				return
			}
			// 7a-bis. 非终局 Boss 房跨大关传送门（1-5 / 2-5）→ 预热完毕且非本帧刚生成时，全员进入 <= 2.2u 触发跨大关推进
			if !portalSpawnedThisTick {
				if portal := r.activeStagePortal(); portal != nil && portal.DelayedActionTimer <= 0 && !r.isFinalMajorStage() &&
					r.allAlivePlayersInCircle(portal.Pos, stagePortalTriggerRadius) {
					r.tryAdvanceStage(r.floor.MajorStage+1, 1)
					return
				}
			}
			// 7b. 四向动态门触发（门开 + 该方向有邻居 + 全员圆心落入门洞 trigger）→ 切到对应邻接节点
			for _, dir := range AllDoorDirs {
				if cur.DoorsMask&dir == 0 {
					continue
				}
				zone, ok := r.mapDef.DoorTrigger(dir)
				if !ok || !r.allAlivePlayersInRect(zone) {
					continue
				}
				if nextID, exists := cur.Neighbors[dir]; exists {
					r.transitionToGridNode(nextID, dir)
					return
				}
			}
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
	if !p.Alive || p.Downed || p.MaxShield <= 0 || p.ShieldRegenAmount <= 0 || p.ShieldRegenInterval <= 0 {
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

	if p.Downed {
		p.clearCharge()
		if mx != 0 || my != 0 {
			spd := p.MoveSpeed
			if spd <= 0 {
				spd = r.moveSpeed
			}
			spd *= downedMoveSpeedMult
			next := Vec2{
				X: p.Pos.X + mx*spd*stepSec,
				Y: p.Pos.Y + my*spd*stepSec,
			}
			p.Pos = resolveCollisions(next, r.playerRadius, r.geom)
		}
		p.AnimState = knight.EntityAnimState_ANIM_DOWNED
		p.PrevButtons = cmd.Buttons
		p.LastInputSeq = cmd.Seq
		return
	}

	if mx != 0 || my != 0 {
		spd := p.MoveSpeed
		if spd <= 0 {
			spd = r.moveSpeed
		}
		if p.ShadowBoostTimer > 0 {
			spd *= shadowBoostMoveMult
		}
		if p.PlayerFreezeTimer > 0 {
			spd *= twinPlayerFreezeSpeedMult
		}
		next := Vec2{
			X: p.Pos.X + mx*spd*stepSec,
			Y: p.Pos.Y + my*spd*stepSec,
		}
		p.Pos = resolveCollisions(next, r.playerRadius, r.geom)
		p.AnimState = knight.EntityAnimState_ANIM_MOVING
	} else {
		p.AnimState = knight.EntityAnimState_ANIM_IDLE
	}

	// 按钮解析：BTN_ATTACK(bit0) 持续（蓄力武器按住累加、松手边沿发射）；BTN_INTERACT(bit1) 边沿；BTN_SKILL(bit2) 冷却就绪触发；BTN_SWAP_WEAPON(bit3) 边沿切枪
	btns := cmd.Buttons
	if (btns&uint32(knight.InputButtons_BTN_SWAP_WEAPON) != 0) && (p.PrevButtons&uint32(knight.InputButtons_BTN_SWAP_WEAPON) == 0) {
		r.trySwapWeapon(p)
	}
	if btns&uint32(knight.InputButtons_BTN_SKILL) != 0 {
		r.triggerPlayerSkill(p, cmd)
	}
	w := r.weaponConfig(p.WeaponID)
	attackHeld := btns&uint32(knight.InputButtons_BTN_ATTACK) != 0
	if w.Mode == FireCharge {
		hasEnergy := w.EnergyCost <= 0 || p.Energy >= w.EnergyCost
		if attackHeld {
			if !hasEnergy {
				p.clearCharge()
			} else if p.ChargeTime > 0 || p.WeaponCD <= 0 {
				maxSec := w.ChargeMaxSec
				if maxSec <= 0 {
					maxSec = 0.9
				}
				p.ChargeMaxSec = maxSec
				p.ChargeTime += stepSec
				if p.ChargeTime > maxSec {
					p.ChargeTime = maxSec
				}
			}
		} else if p.ChargeTime > 0 {
			r.releaseChargeWeapon(p, w)
		}
	} else {
		p.clearCharge()
		if attackHeld {
			r.tryFireWeapon(p)
		}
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
		if transitionSeq == 0 || transitionSeq != r.transitionSeq {
			return
		}
		p, ok := r.byUID[uid]
		if !ok || p.Loaded {
			return
		}
		p.Loaded = true
		if r.floor != nil {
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
	r.refreshSummary()
	r.broadcastSnapshots()
}

func (r *Room) spawnRoomContents() {
	r.projectiles = r.projectiles[:0]
	r.spawnGridNodeContents(r.floor.CurrentNode())
}

func (r *Room) spawnGridNodeContents(node *FloorNodeState) {
	if node == nil {
		return
	}
	r.clearAllFields()
	r.resetWaveState()
	r.enemies = nil
	r.pickups = nil
	r.shopStands = nil
	r.destructibles = nil
	r.roomHadBoss = false
	r.currentRoomCleared = node.Cleared

	var spawned []*knight.EntityState
	layoutChanged := false

	if node.Initialized {
		// 回溯已访问房间：原样恢复存活怪物/未拾取掉落/未售展台/剩余矿石，绝不重复刷怪；
		// 立即清空 node 切片引用以移交所有权，避免活跃态原地复用切片（clear 写尾部 nil）污染节点持久化状态。
		r.enemies = node.Enemies
		r.pickups = node.Pickups
		r.shopStands = node.ShopStands
		r.destructibles = node.Destructibles
		if !node.Cleared {
			r.waveIndex = node.WaveIndex
			r.waveTotal = node.WaveTotal
			r.pendingWaves = node.PendingWaves
		}
		node.Enemies = nil
		node.Pickups = nil
		node.ShopStands = nil
		node.Destructibles = nil
		node.PendingWaves = nil
		for _, e := range r.enemies {
			if e.Alive {
				if e.IsBoss {
					r.roomHadBoss = true
					bossID := e.ConfigID
					if bossID == EnemyConfigBossTwinFrost {
						bossID = EnemyConfigBossTwinFlame
					}
					r.bossID = bossID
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
					Pos:      resolveCollisions(spec.Pos, globalCfg.PickupPlacementRadius, r.geom),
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
			waves := r.buildCombatWaves(r.mapDef.EnemySpawns, node.Role)
			if len(waves) > 0 {
				r.waveIndex = 1
				r.waveTotal = uint32(len(waves))
				for _, spec := range waves[0] {
					if spec.IsBoss {
						for _, e := range r.spawnBossSpec(spec, true) {
							spawned = append(spawned, e.toProto())
						}
						continue
					}
					adjusted := spec
					cfg := r.enemyConfig(spec.ConfigID, false)
					adjusted.Pos = safeEnemySpawnPos(spec.Pos, cfg.Radius, r.entryDir, r.mapDef, r.geom)
					e := r.spawnEnemy(adjusted)
					spawned = append(spawned, e.toProto())
				}
				r.refreshD3LinksAndMechFlags()
				// 刷新已生成实体的初始快照状态（包含图腾连线/双子共鸣/正盾标志）
				spawned = spawned[:0]
				for _, e := range r.enemies {
					if e.Alive {
						spawned = append(spawned, e.toProto())
					}
				}
				if len(waves) > 1 {
					r.pendingWaves = waves[1:]
				}
			}
			for _, spec := range r.mapDef.PickupSpawns {
				pk := &PickupEntity{
					EntityID: r.allocEntityID(),
					ConfigID: spec.ConfigID,
					Pos:      resolveCollisions(spec.Pos, globalCfg.PickupPlacementRadius, r.geom),
				}
				r.pickups = append(r.pickups, pk)
				spawned = append(spawned, pk.toProto())
			}
			if len(r.enemies) == 0 && !r.roomHadBoss && len(r.pendingWaves) == 0 && !node.Cleared {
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

	if node.Cleared && node.Role == RoleBoss && !r.isFinalMajorStage() {
		r.spawnStagePortal()
	}

	if node.Cleared || (r.aliveEnemyCount() == 0 && !r.roomHadBoss && len(r.pendingWaves) == 0 && !r.waveWarningActive) {
		r.setDoorOpen(true)
		r.broadcastDoorState(knight.DoorStateValue_DOOR_OPEN)
	} else {
		r.setDoorOpen(false)
		r.broadcastDoorState(knight.DoorStateValue_DOOR_LOCKED)
	}
	if layoutChanged {
		r.broadcastFloorLayout()
	}
}

func (r *Room) saveCurrentNodeState() {
	if r.floor == nil {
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
	for _, pk := range r.pickups {
		pk.Magnetizing = false
		pk.MagnetSpeed = 0
		pk.SpawnTick = 0
	}
	cur.Pickups = append([]*PickupEntity(nil), r.pickups...)
	cur.ShopStands = unsoldStands
	cur.Destructibles = aliveOres
	if cur.Cleared {
		cur.WaveIndex = 0
		cur.WaveTotal = 0
		cur.PendingWaves = nil
	} else {
		cur.WaveIndex = r.waveIndex
		cur.WaveTotal = r.waveTotal
		var savedWaves [][]EnemySpawnSpec
		if r.waveWarningActive && len(r.waveWarningSpecs) > 0 {
			savedWaves = append(savedWaves, r.waveWarningSpecs)
		}
		if len(r.pendingWaves) > 0 {
			savedWaves = append(savedWaves, r.pendingWaves...)
		}
		cur.PendingWaves = savedWaves
	}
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
	for _, f := range r.fields {
		cleanupIDs = append(cleanupIDs, f.EntityID)
	}
	if len(cleanupIDs) > 0 {
		r.broadcastEntityDespawn(cleanupIDs, knight.DespawnReason_DESPAWN_ROOM_CLEANUP)
	}
	r.enemies = nil
	r.projectiles = nil
	r.iteratingProjectiles = false
	r.pendingProjectiles = nil
	r.pickups = nil
	r.shopStands = nil
	r.destructibles = nil
	r.fields = nil
	r.resetWaveState()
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

	nextMap := mapOrStart(target.MapID)
	r.mapDef = nextMap
	r.entryDir = OppositeDoor(exitDir)
	r.transitionSeq++
	r.phase = phaseLoading
	r.loadingTicks = 0
	r.setDoorOpen(false)
	r.roomHadBoss = false
	r.currentRoomCleared = target.Cleared

	spawns := r.resetPlayersForTransition(nextMap.EntrySpawnsFor(r.entryDir))

	log.Printf("[world] room %d stage %d-%d transitioning to node=%d map=%d (%s) entry_dir=%d seq=%d",
		r.id, r.floor.MajorStage, r.floor.MinorStage, target.NodeID, nextMap.ID, nextMap.Name, r.entryDir, r.transitionSeq)
	r.refreshSummary()
	r.broadcastFloorLayout()
	r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_RoomTransition{
		RoomTransition: r.buildRoomTransition(spawns),
	}})
}

func (r *Room) isFinalMajorStage() bool {
	if r.floor == nil {
		return true
	}
	totalMajor := r.totalMajorStages
	if totalMajor == 0 {
		totalMajor = DefaultTotalMajorStages
	}
	return r.floor.MajorStage >= totalMajor
}

func (r *Room) tryAdvanceStage(nextMajor, nextMinor uint32) {
	if r.floor == nil {
		return
	}
	completedMajor, completedMinor := r.floor.MajorStage, r.floor.MinorStage
	if ShouldOfferTalent(completedMajor, completedMinor) {
		r.enterTalentSelect(completedMajor, completedMinor, nextMajor, nextMinor)
		return
	}
	r.advanceToStage(nextMajor, nextMinor)
}

func (r *Room) advanceToNextMinorStage() {
	if r.floor == nil {
		return
	}
	r.advanceToStage(r.floor.MajorStage, r.floor.MinorStage+1)
}

func (r *Room) advanceToStage(nextMajor, nextMinor uint32) {
	if r.floor == nil {
		return
	}
	r.cleanupRoomEntities()

	totalMinor := r.floor.TotalMinorStages
	if totalMinor == 0 {
		totalMinor = r.totalMinorStages
	}
	if totalMinor == 0 {
		totalMinor = DefaultTotalMinorStages
	}
	r.floor = GenerateFloorGraph(r.seed, nextMajor, nextMinor, totalMinor)
	startNode := r.floor.CurrentNode()
	nextMap := mapOrStart(startNode.MapID)
	r.mapDef = nextMap
	r.entryDir = DoorNone
	r.transitionSeq++
	r.phase = phaseLoading
	r.loadingTicks = 0
	r.setDoorOpen(false)
	r.roomHadBoss = false
	r.currentRoomCleared = false

	spawns := r.resetPlayersForTransition(nextMap.EntrySpawnsFor(DoorNone))
	r.applyTeamVitalAura()

	log.Printf("[world] room %d advancing to stage %d-%d/%d (%d nodes, seq=%d)",
		r.id, r.floor.MajorStage, r.floor.MinorStage, r.floor.TotalMinorStages, len(r.floor.Nodes), r.transitionSeq)
	r.refreshSummary()
	r.broadcastFloorLayout()
	r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_RoomTransition{
		RoomTransition: r.buildRoomTransition(spawns),
	}})
}

// resetPlayersForTransition 将玩家放到新房间入口出生点（调用前须已切换 mapDef 并 refreshGeom）。
// 切房或跨小关前兜底拉起所有未流血致死的倒地玩家，防止带倒地态进入 0 怪安全房继续流血致死。
func (r *Room) resetPlayersForTransition(spawnPoints []Vec2) []*knight.SpawnAssignment {
	r.reviveAllDownedPlayers()
	spawns := make([]*knight.SpawnAssignment, 0, len(r.players))
	for i, p := range r.players {
		sp := resolveCollisions(spawnPoints[i%len(spawnPoints)], r.playerRadius, r.geom)
		p.Pos = sp
		p.Loaded = false
		clear(p.PendingInputs)
		p.PendingInputs = p.PendingInputs[:0]
		p.PrevButtons = 0
		p.BurstRemaining = 0
		p.BurstTimer = 0
		p.clearCharge()
		p.PlayerBurnTimer = 0
		p.PlayerBurnTickTimer = 0
		p.PlayerBurnAttackerID = 0
		p.PlayerFreezeTimer = 0
		if p.Alive && p.InvulnTimer < globalCfg.RoomTransitionInvulnSec {
			p.InvulnTimer = globalCfg.RoomTransitionInvulnSec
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
	enemySafeClampMargin  float32 = 2.0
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
//   - 若镜像后仍 < 5.0u，则沿远离入口中心方向推离至 >= 6.0u（钳制在 [2,W-2]×[2,H-2] 内）；
//   - 最终始终经 resolveCollisions 确保绝不卡墙。
func safeEnemySpawnPos(pos Vec2, radius float32, entryDir uint32, m MapDef, g CollisionGeom) Vec2 {
	spawns := m.EntrySpawnsFor(entryDir)
	resolved := resolveCollisions(pos, radius, g)
	if minDistToSpawns(resolved, spawns) >= enemyMinSafeEntryDist {
		return resolved
	}

	mirrored := Vec2{X: m.Width - pos.X, Y: m.Height - pos.Y}
	mirroredResolved := resolveCollisions(mirrored, radius, g)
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

	minX, maxX := enemySafeClampMargin, m.Width-enemySafeClampMargin
	if maxX < minX {
		minX, maxX = m.Width/2, m.Width/2
	}
	minY, maxY := enemySafeClampMargin, m.Height-enemySafeClampMargin
	if maxY < minY {
		minY, maxY = m.Height/2, m.Height/2
	}
	pushed := Vec2{
		X: clampF32(float32(cx+ux*enemyPushAwayDist), minX, maxX),
		Y: clampF32(float32(cy+uy*enemyPushAwayDist), minY, maxY),
	}
	return resolveCollisions(pushed, radius, g)
}

func (r *Room) buildRoomTransition(spawns []*knight.SpawnAssignment) *knight.RoomTransition {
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

func (r *Room) broadcastFloorLayout() {
	if r.floor == nil {
		return
	}
	r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_FloorLayout{
		FloorLayout: r.floor.ToProto(),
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

// unlockClearedRoom 在非 Boss 战斗房全部敌怪清空后执行复活倒地队友、解锁房门、标记节点已通关与生成奖励宝箱。
func (r *Room) unlockClearedRoom() {
	r.reviveAllDownedPlayers()
	r.setDoorOpen(true)
	justCleared := false
	if r.floor != nil {
		if cur := r.floor.CurrentNode(); cur != nil && !cur.Cleared {
			cur.Cleared = true
			r.currentRoomCleared = true
			r.roomsCleared++
			justCleared = true
		}
	}
	r.broadcastDoorState(knight.DoorStateValue_DOOR_OPEN)
	r.broadcastFloorLayout()
	if justCleared && (r.mapDef.Role == RoleNormal || r.mapDef.Role == RoleElite) {
		r.applyTeamVitalAura()
		r.spawnRoomClearRewardChest()
	}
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

func (r *Room) standingPlayerCount() int {
	n := 0
	for _, p := range r.players {
		if p.Alive && !p.Downed {
			n++
		}
	}
	return n
}

func (r *Room) hasOtherStandingPlayer(exclude *PlayerEntity) bool {
	for _, p := range r.players {
		if p != exclude && p.Alive && !p.Downed {
			return true
		}
	}
	return false
}

// revivePlayer 将倒地玩家拉起：恢复 30% HP（向上取整，至少 1）+ 满盾 + 2.0s 无敌，并广播 COMBO_TEAM_REVIVE。
func (r *Room) revivePlayer(p *PlayerEntity, rescuerEntityID uint32) {
	if p == nil || !p.Alive || !p.Downed {
		return
	}
	p.Downed = false
	p.DownedTimer = 0
	p.DownedMaxTimer = 0
	p.ReviveProgress = 0
	hp := int32(math.Ceil(float64(p.MaxHP) * reviveHPRatio))
	if hp < 1 {
		hp = 1
	}
	if p.MaxHP > 0 && hp > p.MaxHP {
		hp = p.MaxHP
	}
	p.HP = hp
	p.Shield = p.MaxShield
	p.ShieldRegenDelayTimer = 0
	p.ShieldRegenTickTimer = 0
	p.PlayerBurnTimer = 0
	p.PlayerBurnTickTimer = 0
	p.PlayerBurnAttackerID = 0
	p.PlayerFreezeTimer = 0
	if p.InvulnTimer < reviveInvulnSec {
		p.InvulnTimer = reviveInvulnSec
	}
	p.AnimState = knight.EntityAnimState_ANIM_IDLE
	r.applyReviveFury(p, rescuerEntityID)
	r.broadcastComboEvent(knight.ComboEventKind_COMBO_TEAM_REVIVE, p.Pos, reviveRadius, rescuerEntityID, p.EntityID)
}

func (r *Room) reviveAllDownedPlayers() {
	for _, p := range r.players {
		if p.Alive && p.Downed {
			r.revivePlayer(p, 0)
		}
	}
}

// tickDownedPlayers 推进濒死倒地玩家的流血倒计时与团队救援进度（共鸣圣光阵内 2.0/s 翻倍加速）。
func (r *Room) tickDownedPlayers(dtSec float32) {
	reviveR2 := reviveRadius * reviveRadius
	for _, p := range r.players {
		if !p.Alive || !p.Downed {
			continue
		}
		var rescuer *PlayerEntity
		bestD2 := reviveR2
		inAura := r.isPosInsideResonanceAura(p.Pos)
		for _, other := range r.players {
			if other == p || !other.Alive || other.Downed {
				continue
			}
			d2 := distSq(p.Pos, other.Pos)
			if d2 <= reviveR2 {
				if r.isPosInsideResonanceAura(other.Pos) {
					inAura = true
				}
				if rescuer == nil || d2 < bestD2 {
					bestD2 = d2
					rescuer = other
				}
			}
		}

		if rescuer != nil {
			rate := float32(1.0)
			if inAura {
				rate = 2.0
			}
			p.ReviveProgress += rate * dtSec
			if p.ReviveProgress >= reviveDurationSec {
				r.revivePlayer(p, rescuer.EntityID)
			}
			continue
		}

		if p.ReviveProgress > 0 {
			p.ReviveProgress -= reviveDecayRate * dtSec
			if p.ReviveProgress < 0 {
				p.ReviveProgress = 0
			}
		}
		p.DownedTimer -= dtSec
		if p.DownedTimer <= 0 {
			p.Downed = false
			p.DownedTimer = 0
			p.DownedMaxTimer = 0
			p.ReviveProgress = 0
			p.HP = 0
			p.Shield = 0
			p.Alive = false
			p.AnimState = knight.EntityAnimState_ANIM_DEAD
			p.BurstRemaining = 0
			p.clearCharge()
			r.broadcastEntityDespawn([]uint32{p.EntityID}, knight.DespawnReason_DESPAWN_KILLED)
		}
	}
	if r.phase == phaseActive && r.standingPlayerCount() == 0 {
		r.finishMatch(knight.GameOutcome_OUTCOME_DEFEAT)
	}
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
		aliveForStats := p.Alive && !p.Downed
		bd := applyCoinMultiplier(CalcMatchCoinsBreakdown(outcome, r.roomsCleared, p.NormalKills, p.EliteKills, p.BossKills, p.Gold, aliveForStats, dur), r.coinMultiplier)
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
			Alive:            aliveForStats,
			GoldRemaining:    p.Gold,
			CoinsEarned:      bd.Total,
			CoinsProgress:    bd.Progress,
			CoinsKills:       bd.Kills,
			CoinsGoldConvert: bd.GoldConvert,
			CoinsBonus:       bd.Bonus,
		})
	}
	for _, lp := range r.leftPlayers {
		bd := applyCoinMultiplier(CalcMatchCoinsBreakdown(outcome, r.roomsCleared, lp.NormalKills, lp.EliteKills, lp.BossKills, lp.GoldRemaining, false, dur), r.coinMultiplier)
		lp.CoinsEarned = bd.Total
		lp.CoinsProgress = bd.Progress
		lp.CoinsKills = bd.Kills
		lp.CoinsGoldConvert = bd.GoldConvert
		lp.CoinsBonus = bd.Bonus
		stats = append(stats, lp)
	}

	reachedStage := ""
	if r.floor != nil {
		reachedStage = fmt.Sprintf("%d-%d", r.floor.MajorStage, r.floor.MinorStage)
	}
	report := MatchFinishReport{
		RoomID:       r.id,
		Outcome:      outcome,
		DurationSec:  dur,
		Seed:         r.seed,
		ReachedStage: reachedStage,
		RoomsCleared: r.roomsCleared,
		BossID:       r.bossID,
		Players:      stats,
		RecipientUID: recipients,
	}

	if r.onMatchFinish != nil {
		r.onMatchFinish(report)
	}
}

func applyCoinMultiplier(bd MatchCoinsBreakdown, mult float64) MatchCoinsBreakdown {
	if mult <= 0 || mult == 1.0 || math.IsNaN(mult) || math.IsInf(mult, 0) {
		return bd
	}
	scale := func(v uint32) uint32 {
		return uint32(math.Round(float64(v) * mult))
	}
	bd.Progress = scale(bd.Progress)
	bd.Kills = scale(bd.Kills)
	bd.GoldConvert = scale(bd.GoldConvert)
	bd.Bonus = scale(bd.Bonus)
	bd.Total = bd.Progress + bd.Kills + bd.GoldConvert + bd.Bonus
	return bd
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
	r.refreshSummary()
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

	if r.phase == phaseTalentSelect {
		r.onPlayerRemovedDuringTalentSelect(uid)
		return false
	}
	if r.phase == phaseActive && r.standingPlayerCount() == 0 {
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
	r.refreshSummary()
	total := len(r.players) + len(r.enemies) + len(r.projectiles) + len(r.pickups) + len(r.shopStands) + len(r.destructibles) + len(r.fields)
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
	for _, f := range r.fields {
		if f.Duration > 0 {
			entities = append(entities, f.toProto())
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

func (r *Room) broadcastComboEvent(kind knight.ComboEventKind, pos Vec2, radius float32, actorID, targetID uint32) {
	r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_ComboEvent{
		ComboEvent: &knight.ComboEvent{
			Kind:     kind,
			PosX:     pos.X,
			PosY:     pos.Y,
			Radius:   radius,
			ActorId:  actorID,
			TargetId: targetID,
		},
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
