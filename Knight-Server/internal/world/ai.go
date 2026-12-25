package world

import (
	"math"
	"math/rand/v2"

	knight "knight-server/protogen"
)

// 怪物与 Boss 逻辑识别 config_id 常量（数值全部源自 Luban tbenemyconfig.json）。
const (
	EnemyConfigMelee        uint32 = 1  // 近战追击
	EnemyConfigRanged       uint32 = 2  // 远程射手
	EnemyConfigElite        uint32 = 3  // 精英近战卫士
	EnemyConfigSniper       uint32 = 4  // 远程狙击手（高速长射程单发）
	EnemyConfigTurret       uint32 = 5  // 散射炮台（低速固定多发扇形）
	EnemyConfigKamikaze     uint32 = 6  // 自爆冲锋怪（高速接近触发 AOE 自爆）
	EnemyConfigPriest       uint32 = 7  // 召唤/治疗祭司（友军回血或限时限量召唤小怪）
	EnemyConfigShieldbearer uint32 = 8  // 重盾卫兵（正面 130° 重盾减伤挡普通直射弹）
	EnemyConfigLinkTotem    uint32 = 9  // 护盾图腾师（连线保护最近友军 50% 减伤）
	EnemyConfigSplitter     uint32 = 10 // 分裂史莱姆（死亡分裂 2 只小史莱姆）
	EnemyConfigAreaDenial   uint32 = 11 // 熔岩/毒液投掷手（0.7s 预警后落 4s 危险区）
	EnemyConfigCharger      uint32 = 12 // 冲锋红线怪（0.8s 红线后高速直冲，撞墙 2s 眩晕易伤）

	BossConfigLord           uint32 = 101 // 地牢领主 Boss
	BossConfigVoidArchmage   uint32 = 102 // 虚空大法师 Boss
	EnemyConfigBossTwinFlame uint32 = 103 // 烈焰双子 Boss
	EnemyConfigBossTwinFrost uint32 = 104 // 寒霜双子 Boss
	EnemyConfigBossColossus  uint32 = 105 // 重甲巨像 Boss
	EnemyConfigBossVoidHive  uint32 = 106 // 虚空母巢 Boss

	// Boss 配置兼容别名
	BossConfigTwinFlame uint32 = EnemyConfigBossTwinFlame
	BossConfigTwinFrost uint32 = EnemyConfigBossTwinFrost
	BossConfigColossus  uint32 = EnemyConfigBossColossus
	BossConfigVoidHive  uint32 = EnemyConfigBossVoidHive
)

// EnemyAIState 有限状态机状态。
type EnemyAIState uint8

const (
	AIStateIdle EnemyAIState = iota
	AIStateChase
	AIStateKeepDistance
	AIStateAttack
	AIStateBossCharge
)

// EnemyConfig 怪物/Boss 权威数值与 AI 参数配置（由 Luban tbenemyconfig.json 驱动）。
type EnemyConfig struct {
	ConfigID     uint32
	CodeName     string
	DisplayName  string
	IsBoss       bool
	MaxHP        int32
	Radius       float32
	MoveSpeed    float32
	Damage       int32
	AttackCD     float32
	AttackRange  float32
	ProjConfigID uint32
	SpecialStats map[EnemyStatType]int32
}

// StatInt32 读取整型计数/数值类特殊参数（原值 ×1）。
func (c EnemyConfig) StatInt32(key EnemyStatType, defaultVal int32) int32 {
	if c.SpecialStats == nil {
		return defaultVal
	}
	if v, ok := c.SpecialStats[key]; ok {
		return v
	}
	return defaultVal
}

// StatInt 读取整型计数类特殊参数（原值 ×1）。
func (c EnemyConfig) StatInt(key EnemyStatType, defaultVal int) int {
	return int(c.StatInt32(key, int32(defaultVal)))
}

// StatFixed 读取定点连续量特殊参数（存储值 / 1000.0）。
func (c EnemyConfig) StatFixed(key EnemyStatType, defaultVal float32) float32 {
	if c.SpecialStats == nil {
		return defaultVal
	}
	if v, ok := c.SpecialStats[key]; ok {
		return float32(v) / EnemyStatFixedScale
	}
	return defaultVal
}

func projectileSpecFor(projCfgID uint32) ProjectileConfig {
	if pc, ok := projectileConfigs[projCfgID]; ok {
		return pc
	}
	return projectileConfigs[ProjConfigEnemy]
}

func getEnemyConfig(cfgID uint32, isBoss bool) EnemyConfig {
	if defaultConfigRegistry != nil {
		if snap := defaultConfigRegistry.Current(); snap != nil {
			return snap.enemySpecOrDefault(cfgID, isBoss)
		}
	}
	if c, ok := enemyConfigs[cfgID]; ok {
		return c
	}
	if isBoss {
		return enemyConfigs[BossConfigLord]
	}
	return enemyConfigs[EnemyConfigMelee]
}

func (r *Room) enemyConfig(cfgID uint32, isBoss bool) EnemyConfig {
	if r != nil && r.cfgSnap != nil {
		return r.cfgSnap.enemySpecOrDefault(cfgID, isBoss)
	}
	return getEnemyConfig(cfgID, isBoss)
}

func projectileRadiusFor(projCfgID uint32) float32 {
	if pc, ok := projectileConfigs[projCfgID]; ok {
		return pc.ColliderRadius
	}
	return projectileConfigs[ProjConfigEnemy].ColliderRadius
}

// SelectBossConfigID 根据房间种子确定性选择 5 种 Boss 原型（seed % 5）：
//   0=地牢领主(101)、1=虚空大法师(102)、2=冰火双子(103+104)、3=重甲巨像(105)、4=虚空母巢(106)。
func SelectBossConfigID(seed uint64) uint32 {
	switch seed % 5 {
	case 1:
		return BossConfigVoidArchmage
	case 2:
		return EnemyConfigBossTwinFlame
	case 3:
		return EnemyConfigBossColossus
	case 4:
		return EnemyConfigBossVoidHive
	default:
		return BossConfigLord
	}
}

// SelectBossConfigIDForStage 从 5 种 Boss 池（101 / 102 / 103+104 / 105 / 106）按种子确定性无放回排列抽取 majorStage 对应的 Boss，
// 保证同一局 3 大关内 Boss 互不重复，且 majorStage==1 与 SelectBossConfigID(seed) 完全一致。
func SelectBossConfigIDForStage(seed uint64, majorStage uint32) uint32 {
	pool := []uint32{
		BossConfigLord,
		BossConfigVoidArchmage,
		EnemyConfigBossTwinFlame,
		EnemyConfigBossColossus,
		EnemyConfigBossVoidHive,
	}
	firstIdx := int(seed % uint64(len(pool)))
	pool[0], pool[firstIdx] = pool[firstIdx], pool[0]

	s1 := splitMix64(seed ^ 0x517cc1b727220a95)
	s2 := splitMix64(seed + 0x9e3779b97f4a7c15)
	rng := rand.New(rand.NewPCG(s1, s2))
	shuffleSlice(rng, pool[1:])

	if majorStage == 0 {
		majorStage = 1
	}
	return pool[int(majorStage-1)%len(pool)]
}

// EnemyEntity 房间内运行时的怪物或 Boss 实体。
type EnemyEntity struct {
	EntityID     uint32
	ConfigID     uint32
	IsBoss       bool
	IsElite      bool
	Pos          Vec2
	Facing       float32
	AnimState    knight.EntityAnimState
	HP           int32
	MaxHP        int32
	Radius       float32
	MoveSpeed    float32
	Damage       int32
	AttackCD     float32
	AttackTimer  float32
	DamagedTimer float32
	ShieldTimer  float32
	Alive        bool

	// FSM 与 Boss / 祭司状态
	AIState      EnemyAIState
	Phase2       bool
	PatternIndex int
	ChargeDir    Vec2
	ChargeTimer  float32
	SpiralAngle  float32
	SummonCount  int

	// 共享协作标记（游侠弱点信标 / 刺客暗影裂痕）
	BeaconTimer        float32
	BeaconOwnerID      uint32
	BeaconOwnerUID     uint64
	BeaconHits         uint32
	ShadowMarkTimer    float32
	ShadowMarkOwnerID  uint32
	ShadowMarkOwnerUID uint64

	// 结构化元素异常与战术标记容器（Burn / Freeze / Shock / Poison / Stun / FlareMark）
	EnemyStatusState

	// D3 分工小怪、前摇预警与协作 Boss 运行时状态
	LinkedTargetID          uint32
	BossMechFlags           uint32
	InvulnActive            bool
	IsSplitChild            bool
	VulnerableTimer         float32
	VulnerableMult          float64
	HardStunOverride        bool
	Enraged                 bool
	TwinComboThrottle       float32
	WasTwinLinked           bool
	TelegraphKind           knight.TelegraphKind
	TelegraphTimer          float32
	TelegraphDir            float32
	TelegraphTargetPos      Vec2
	ChargerDashTimer        float32
	ChargerDashDir          Vec2
	ChargerHitUIDs          map[uint64]struct{}
	ColossusBouldersSpawned bool
	ColossusLaserCD         float32
	HiveCrystalPhaseActive  bool
	HiveCrystalTimer        float32
	HiveCrystalCooldown     float32
	HiveCrystalIDs          []uint32
}

func (e *EnemyEntity) entityType() knight.EntityType {
	if e.IsBoss {
		return knight.EntityType_ENTITY_BOSS
	}
	return knight.EntityType_ENTITY_ENEMY
}

func (e *EnemyEntity) statusFlags() uint32 {
	var flags uint32
	if e.InvulnActive {
		flags |= StatusFlagInvuln
	}
	if e.ShieldTimer > 0 {
		flags |= StatusFlagShield
	}
	if e.IsBoss && e.Phase2 {
		flags |= StatusFlagBossPhase2
	}
	if e.IsElite {
		flags |= StatusFlagElite
	}
	return flags
}

func (e *EnemyEntity) toProto() *knight.EntityState {
	state := e.AnimState
	if !e.Alive {
		state = knight.EntityAnimState_ANIM_DEAD
	} else if e.DamagedTimer > 0 {
		state = knight.EntityAnimState_ANIM_DAMAGED
	}
	var markMask, markStacks uint32
	if e.BeaconTimer > 0 {
		markMask |= MarkMaskWeaknessBeacon
		markStacks = e.BeaconHits
	}
	if e.ShadowMarkTimer > 0 {
		markMask |= MarkMaskShadowMark
	}
	if e.FlareMarkTimer > 0 {
		markMask |= MarkMaskFlareTarget
	}
	return &knight.EntityState{
		EntityId:          e.EntityID,
		Type:              e.entityType(),
		PosX:              e.Pos.X,
		PosY:              e.Pos.Y,
		Facing:            e.Facing,
		State:             state,
		Hp:                e.HP,
		MaxHp:             e.MaxHP,
		ConfigId:          e.ConfigID,
		StatusFlags:       e.statusFlags(),
		MarkMask:          markMask,
		MarkStacks:        markStacks,
		ElementStatusMask: e.ElementStatusMask(),
		LinkedTargetId:    e.LinkedTargetID,
		BossMechFlags:     e.BossMechFlags,
	}
}

func (r *Room) spawnEnemy(spec EnemySpawnSpec) *EnemyEntity {
	cfgID := spec.ConfigID
	if spec.IsBoss && cfgID == 0 {
		majorStage, _ := r.stageNumbers()
		cfgID = SelectBossConfigIDForStage(r.seed, majorStage)
	}
	cfg := r.enemyConfig(cfgID, spec.IsBoss)
	maxHP := cfg.MaxHP
	damage := cfg.Damage
	isElite := spec.IsElite && !cfg.IsBoss
	hpScale := r.enemyHPMultiplier(cfg.IsBoss)
	if isElite {
		hpScale *= globalCfg.EliteHPMultiplier
		damage = int32(math.Round(float64(damage) * globalCfg.EliteDamageMultiplier))
	}
	if hpScale != 1.0 {
		maxHP = int32(math.Round(float64(maxHP) * hpScale))
		if maxHP < 1 {
			maxHP = 1
		}
	}

	pos := resolveCollisions(spec.Pos, cfg.Radius, r.geom)
	e := &EnemyEntity{
		EntityID:    r.allocEntityID(),
		ConfigID:    cfg.ConfigID,
		IsBoss:      cfg.IsBoss,
		IsElite:     isElite,
		Pos:         pos,
		Facing:      180,
		AnimState:   knight.EntityAnimState_ANIM_IDLE,
		HP:          maxHP,
		MaxHP:       maxHP,
		Radius:      cfg.Radius,
		MoveSpeed:   cfg.MoveSpeed,
		Damage:      damage,
		AttackCD:    cfg.AttackCD,
		AttackTimer: globalCfg.EnemySpawnGraceSec, // 进房短暂前摇，避免瞬秒
		Alive:       true,
		AIState:     AIStateChase,
	}
	initEnemyD3Defaults(e)
	r.enemies = append(r.enemies, e)
	return e
}

func (r *Room) tickEnemies(dtSec float32) {
	if len(r.enemies) == 0 {
		return
	}
	r.refreshD3LinksAndMechFlags()
	// 快照当前切片长度，避免遍历中召唤新怪导致并发修改/重复 tick
	n := len(r.enemies)
	for i := 0; i < n; i++ {
		if r.phase == phaseClosed {
			break
		}
		e := r.enemies[i]
		if !e.Alive {
			continue
		}
		if e.DamagedTimer > 0 {
			e.DamagedTimer -= dtSec
		}
		if e.ShieldTimer > 0 {
			e.ShieldTimer -= dtSec
			if e.ShieldTimer < 0 {
				e.ShieldTimer = 0
			}
		}
		r.tickEnemyMarks(e, dtSec)
		r.tickEnemyStatusEffects(e, dtSec)
		if r.phase == phaseClosed {
			break
		}
		if !e.Alive {
			continue
		}
		r.tickEnemyD3Timers(e, dtSec)
		// 眩晕硬控（普通/精英，以及虚空母巢拆水晶 4s 机制瘫痪）：完全停止移动与攻击并打断前摇/冲锋
		if e.IsHardStunned() {
			e.clearTelegraph()
			e.ChargerDashTimer = 0
			e.ChargerHitUIDs = nil
			e.AIState = AIStateIdle
			e.AnimState = knight.EntityAnimState_ANIM_IDLE
			continue
		}
		if e.AttackTimer > 0 {
			e.AttackTimer -= dtSec * e.AttackCooldownRate()
		}

		target := r.nearestAlivePlayer(e.Pos)
		if target == nil {
			e.AIState = AIStateIdle
			e.AnimState = knight.EntityAnimState_ANIM_IDLE
			continue
		}

		if e.IsBoss {
			r.tickBossAI(e, target, dtSec)
			continue
		}

		switch e.ConfigID {
		case EnemyConfigRanged, EnemyConfigLinkTotem:
			r.tickRangedAI(e, target, dtSec)
		case EnemyConfigSniper:
			r.tickSniperAI(e, target, dtSec)
		case EnemyConfigTurret:
			r.tickTurretAI(e, target, dtSec)
		case EnemyConfigKamikaze:
			r.tickKamikazeAI(e, target, dtSec)
		case EnemyConfigPriest:
			r.tickPriestAI(e, target, dtSec)
		case EnemyConfigAreaDenial:
			r.tickAreaDenialAI(e, target, dtSec)
		case EnemyConfigCharger:
			r.tickChargerAI(e, target, dtSec)
		default:
			r.tickMeleeAI(e, target, dtSec)
		}
	}

	if r.phase == phaseClosed {
		return
	}

	kept := r.enemies[:0]
	for _, e := range r.enemies {
		if e.Alive {
			kept = append(kept, e)
		}
	}
	clear(r.enemies[len(kept):])
	r.enemies = kept
	r.refreshD3LinksAndMechFlags()
}

func (r *Room) nearestAlivePlayer(from Vec2) *PlayerEntity {
	var best *PlayerEntity
	bestD2 := float32(math.MaxFloat32)
	for _, p := range r.players {
		if !p.Alive || p.Downed {
			continue
		}
		d2 := distSq(from, p.Pos)
		if d2 < bestD2 {
			bestD2 = d2
			best = p
		}
	}
	return best
}

func (r *Room) moveEnemyToward(e *EnemyEntity, dir Vec2, speed, dtSec float32) {
	effectiveSpeed := speed * e.MoveSpeedScale()
	next := Vec2{
		X: e.Pos.X + dir.X*effectiveSpeed*dtSec,
		Y: e.Pos.Y + dir.Y*effectiveSpeed*dtSec,
	}
	e.Pos = resolveCollisions(next, e.Radius, r.geom)
	e.AnimState = knight.EntityAnimState_ANIM_MOVING
}

func (r *Room) tickMeleeAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	cfg := r.enemyConfig(e.ConfigID, false)
	e.Facing = angleDeg(e.Pos, target.Pos)
	d := float32(math.Sqrt(float64(distSq(e.Pos, target.Pos))))

	if d <= cfg.AttackRange {
		e.AIState = AIStateAttack
		if e.AttackTimer <= 0 {
			e.AttackTimer = e.AttackCD
			e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
			r.damagePlayer(e.EntityID, target, e.Damage, target.Pos)
		} else {
			e.AnimState = knight.EntityAnimState_ANIM_IDLE
		}
		return
	}

	e.AIState = AIStateChase
	dir := Vec2{X: (target.Pos.X - e.Pos.X) / d, Y: (target.Pos.Y - e.Pos.Y) / d}
	r.moveEnemyToward(e, dir, e.MoveSpeed, dtSec)
}

func (r *Room) tickRangedAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	cfg := r.enemyConfig(e.ConfigID, false)
	e.Facing = angleDeg(e.Pos, target.Pos)
	d := float32(math.Sqrt(float64(distSq(e.Pos, target.Pos))))
	minDist := cfg.StatFixed(EnemyStatPreferredMinDist, 0)
	maxDist := cfg.StatFixed(EnemyStatPreferredMaxDist, 0)
	kiteMult := cfg.StatFixed(EnemyStatKiteSpeedMult, 1.0)

	if d > maxDist {
		e.AIState = AIStateChase
		dir := Vec2{X: (target.Pos.X - e.Pos.X) / d, Y: (target.Pos.Y - e.Pos.Y) / d}
		r.moveEnemyToward(e, dir, e.MoveSpeed, dtSec)
	} else if d < minDist && d > 0.01 {
		e.AIState = AIStateKeepDistance
		dir := Vec2{X: (e.Pos.X - target.Pos.X) / d, Y: (e.Pos.Y - target.Pos.Y) / d}
		r.moveEnemyToward(e, dir, e.MoveSpeed*kiteMult, dtSec)
	} else {
		e.AnimState = knight.EntityAnimState_ANIM_IDLE
	}

	if d <= cfg.AttackRange && e.AttackTimer <= 0 {
		e.AIState = AIStateAttack
		e.AttackTimer = e.AttackCD
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		count := cfg.StatInt(EnemyStatBurstCount, 1)
		spread := cfg.StatFixed(EnemyStatBurstSpreadDeg, 0)
		if e.IsElite {
			count = cfg.StatInt(EnemyStatEliteBurstCount, count)
			spread = cfg.StatFixed(EnemyStatEliteBurstSpreadDeg, spread)
		}
		if count < 1 {
			count = 1
		}
		projSpec := projectileSpecFor(cfg.ProjConfigID)
		spawned := make([]*knight.EntityState, 0, count)
		for i := 0; i < count; i++ {
			offset := float32(0)
			if count > 1 {
				offset = -spread/2 + spread*float32(i)/float32(count-1)
			}
			proj := r.createProjectile(e.EntityID, 0, false, cfg.ProjConfigID, e.Pos, e.Facing+offset, projSpec.Speed, projSpec.Range, projSpec.ColliderRadius, e.Damage, 0)
			spawned = append(spawned, proj.toProto())
		}
		r.broadcastEntitySpawn(spawned)
	}
}

// tickSniperAI 远程狙击手（4）：委托至 D3 0.8s 红色激光瞄准线前摇实现。
func (r *Room) tickSniperAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	r.tickSniperWithTelegraphAI(e, target, dtSec)
}

// tickTurretAI 散射炮台（5）：极低速/固定阵地，周期性发射扇形弹幕。
func (r *Room) tickTurretAI(e *EnemyEntity, target *PlayerEntity, _ float32) {
	cfg := r.enemyConfig(e.ConfigID, false)
	e.Facing = angleDeg(e.Pos, target.Pos)
	d := float32(math.Sqrt(float64(distSq(e.Pos, target.Pos))))

	if d <= cfg.AttackRange && e.AttackTimer <= 0 {
		e.AIState = AIStateAttack
		e.AttackTimer = e.AttackCD
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		count := cfg.StatInt(EnemyStatBurstCount, 1)
		spread := cfg.StatFixed(EnemyStatBurstSpreadDeg, 0)
		if e.IsElite {
			count = cfg.StatInt(EnemyStatEliteBurstCount, count)
			spread = cfg.StatFixed(EnemyStatEliteBurstSpreadDeg, spread)
		}
		if count < 1 {
			count = 1
		}
		projSpec := projectileSpecFor(cfg.ProjConfigID)
		spawned := make([]*knight.EntityState, 0, count)
		for i := 0; i < count; i++ {
			offset := float32(0)
			if count > 1 {
				offset = -spread/2 + spread*float32(i)/float32(count-1)
			}
			proj := r.createProjectile(e.EntityID, 0, false, cfg.ProjConfigID, e.Pos, e.Facing+offset, projSpec.Speed, projSpec.Range, projSpec.ColliderRadius, e.Damage, 0)
			spawned = append(spawned, proj.toProto())
		}
		r.broadcastEntitySpawn(spawned)
		return
	}
	e.AIState = AIStateIdle
	e.AnimState = knight.EntityAnimState_ANIM_IDLE
}

// tickKamikazeAI 自爆冲锋怪（6）：委托至 D3 0.6s 膨胀爆炸预警实现。
func (r *Room) tickKamikazeAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	r.tickKamikazeWithTelegraphAI(e, target, dtSec)
}

// tickPriestAI 召唤/治疗祭司（7）：保持安全距离，优先治疗受伤友军，否则限量召唤近战小怪。
func (r *Room) tickPriestAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	cfg := r.enemyConfig(e.ConfigID, false)
	e.Facing = angleDeg(e.Pos, target.Pos)
	d := float32(math.Sqrt(float64(distSq(e.Pos, target.Pos))))
	minDist := cfg.StatFixed(EnemyStatPreferredMinDist, 0)
	maxDist := cfg.StatFixed(EnemyStatPreferredMaxDist, 0)

	if d < minDist && d > 0.01 {
		e.AIState = AIStateKeepDistance
		dir := Vec2{X: (e.Pos.X - target.Pos.X) / d, Y: (e.Pos.Y - target.Pos.Y) / d}
		r.moveEnemyToward(e, dir, e.MoveSpeed, dtSec)
	} else if d > maxDist {
		e.AIState = AIStateChase
		dir := Vec2{X: (target.Pos.X - e.Pos.X) / d, Y: (target.Pos.Y - e.Pos.Y) / d}
		r.moveEnemyToward(e, dir, e.MoveSpeed, dtSec)
	} else {
		e.AnimState = knight.EntityAnimState_ANIM_IDLE
	}

	if e.AttackTimer > 0 {
		return
	}
	e.AttackTimer = e.AttackCD
	e.AIState = AIStateAttack
	e.AnimState = knight.EntityAnimState_ANIM_ATTACKING

	// 1. 优先治疗范围内生命值最低的受伤友军
	healRadius := cfg.StatFixed(EnemyStatHealRadius, 0)
	healRadiusSq := healRadius * healRadius
	healAmount := cfg.StatInt32(EnemyStatHealAmount, 0)
	var wounded *EnemyEntity
	for _, ally := range r.enemies {
		if !ally.Alive || ally.EntityID == e.EntityID || ally.HP >= ally.MaxHP {
			continue
		}
		if distSq(e.Pos, ally.Pos) <= healRadiusSq {
			if wounded == nil || ally.HP < wounded.HP {
				wounded = ally
			}
		}
	}
	if wounded != nil {
		wounded.HP += healAmount
		if wounded.HP > wounded.MaxHP {
			wounded.HP = wounded.MaxHP
		}
		return
	}

	// 2. 限量召唤近战小怪
	summonMax := cfg.StatInt(EnemyStatSummonMaxCount, 0)
	if e.SummonCount < summonMax && len(r.enemies) < maxRoomEnemiesCap {
		e.SummonCount++
		minionPos := Vec2{X: e.Pos.X - 1.2, Y: e.Pos.Y + float32(e.SummonCount)*0.8 - 1.2}
		minion := r.spawnEnemy(EnemySpawnSpec{Pos: minionPos, ConfigID: EnemyConfigMelee})
		r.broadcastEntitySpawn([]*knight.EntityState{minion.toProto()})
		return
	}

	// 3. 兜底发射单发远程弹
	if d <= cfg.AttackRange {
		projSpec := projectileSpecFor(cfg.ProjConfigID)
		proj := r.createProjectile(e.EntityID, 0, false, cfg.ProjConfigID, e.Pos, e.Facing, projSpec.Speed, projSpec.Range, projSpec.ColliderRadius, e.Damage, 0)
		r.broadcastEntitySpawn([]*knight.EntityState{proj.toProto()})
	}
}

// tickBossAI 按 Boss ConfigID 分发至 5 组 Boss 状态机（101/102/103/104/105/106）。
func (r *Room) tickBossAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	switch e.ConfigID {
	case BossConfigVoidArchmage:
		r.tickVoidArchmageAI(e, target, dtSec)
	case EnemyConfigBossTwinFlame:
		r.tickBossTwinFlameAI(e, target, dtSec)
	case EnemyConfigBossTwinFrost:
		r.tickBossTwinFrostAI(e, target, dtSec)
	case EnemyConfigBossColossus:
		r.tickBossColossusAI(e, target, dtSec)
	case EnemyConfigBossVoidHive:
		r.tickBossVoidHiveAI(e, target, dtSec)
	default:
		r.tickBossLordAI(e, target, dtSec)
	}
}

// tickBossLordAI 地牢领主（101）：扇形弹幕 + 冲锋扑击 + 二阶段环形弹幕（参数源自 Luban 表）。
func (r *Room) tickBossLordAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	cfg := r.enemyConfig(BossConfigLord, true)
	speed := e.MoveSpeed
	cdScale := float32(1.0)
	if e.Phase2 {
		speed *= cfg.StatFixed(EnemyStatPhase2SpeedMult, 1.0)
		cdScale = cfg.StatFixed(EnemyStatPhase2CooldownScale, 1.0)
	}

	// 正在冲锋状态
	if e.AIState == AIStateBossCharge {
		e.ChargeTimer -= dtSec
		chargeMult := cfg.StatFixed(EnemyStatBossChargeSpeedMult, 1.0)
		r.moveEnemyToward(e, e.ChargeDir, speed*chargeMult, dtSec)
		for _, p := range r.players {
			if p.Alive && !p.Downed && p.InvulnTimer <= 0 && circlesOverlap(e.Pos, e.Radius, p.Pos, r.playerRadius+0.25) {
				r.damagePlayer(e.EntityID, p, e.Damage, p.Pos)
				e.ChargeTimer = 0
				break
			}
		}
		if e.ChargeTimer <= 0 {
			e.AIState = AIStateChase
			e.AttackTimer = cfg.AttackCD * cdScale
		}
		return
	}

	e.Facing = angleDeg(e.Pos, target.Pos)
	d := float32(math.Sqrt(float64(distSq(e.Pos, target.Pos))))

	if d > cfg.StatFixed(EnemyStatPreferredMinDist, 0) {
		dir := Vec2{X: (target.Pos.X - e.Pos.X) / d, Y: (target.Pos.Y - e.Pos.Y) / d}
		r.moveEnemyToward(e, dir, speed, dtSec)
	} else {
		e.AnimState = knight.EntityAnimState_ANIM_IDLE
	}

	if e.AttackTimer > 0 {
		return
	}

	modeCount := 2
	if e.Phase2 {
		modeCount = 3
	}
	pattern := e.PatternIndex % modeCount
	e.PatternIndex++
	projSpec := projectileSpecFor(cfg.ProjConfigID)

	switch pattern {
	case 0: // 扇形弹幕
		e.AIState = AIStateAttack
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		e.AttackTimer = cfg.AttackCD * cdScale
		count := cfg.StatInt(EnemyStatBurstCount, 1)
		spread := cfg.StatFixed(EnemyStatBurstSpreadDeg, 0)
		if e.Phase2 {
			count = cfg.StatInt(EnemyStatPhase2BurstCount, count)
			spread = cfg.StatFixed(EnemyStatPhase2BurstSpreadDeg, spread)
		}
		if count < 1 {
			count = 1
		}
		spawned := make([]*knight.EntityState, 0, count)
		for i := 0; i < count; i++ {
			offset := float32(0)
			if count > 1 {
				offset = -spread/2 + spread*float32(i)/float32(count-1)
			}
			proj := r.createProjectile(e.EntityID, 0, false, cfg.ProjConfigID, e.Pos, e.Facing+offset, projSpec.Speed, projSpec.Range, projSpec.ColliderRadius, e.Damage, 0)
			spawned = append(spawned, proj.toProto())
		}
		r.broadcastEntitySpawn(spawned)

	case 1: // 冲锋扑击
		e.AIState = AIStateBossCharge
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		e.ChargeDir = degToDir(e.Facing)
		e.ChargeTimer = cfg.StatFixed(EnemyStatBossChargeDurationMs, 0.65)

	case 2: // 二阶段专属：环形弹幕
		e.AIState = AIStateAttack
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		e.AttackTimer = cfg.AttackCD * cdScale
		ringCount := cfg.StatInt(EnemyStatBossRingShotCount, 8)
		spawned := make([]*knight.EntityState, 0, ringCount)
		for i := 0; i < ringCount; i++ {
			ang := float32(i) * (360.0 / float32(ringCount))
			proj := r.createProjectile(e.EntityID, 0, false, cfg.ProjConfigID, e.Pos, ang, projSpec.Speed*0.9, projSpec.Range, projSpec.ColliderRadius, e.Damage, 0)
			spawned = append(spawned, proj.toProto())
		}
		r.broadcastEntitySpawn(spawned)
	}
}

// voidArchmageAnchorsFor 按房间实际尺寸动态计算虚空大法师的 4 个对称瞬移锚点（调用方再经 resolveCollisions 防卡墙）。
func voidArchmageAnchorsFor(m MapDef) [4]Vec2 {
	cx, cy := m.Width/2, m.Height/2
	dx, dy := m.Width*0.25, m.Height*0.30
	return [4]Vec2{
		{X: cx + dx, Y: cy},
		{X: cx, Y: cy + dy},
		{X: cx, Y: cy - dy},
		{X: cx - dx, Y: cy},
	}
}

// tickVoidArchmageAI 虚空大法师（102）：瞬移换位 + 十字/螺旋弹幕 + 召唤小怪护卫（参数源自 Luban 表）。
func (r *Room) tickVoidArchmageAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	cfg := r.enemyConfig(BossConfigVoidArchmage, true)
	cdScale := float32(1.0)
	if e.Phase2 {
		cdScale = cfg.StatFixed(EnemyStatPhase2CooldownScale, 1.0)
	}

	e.Facing = angleDeg(e.Pos, target.Pos)
	d := float32(math.Sqrt(float64(distSq(e.Pos, target.Pos))))
	if d < cfg.StatFixed(EnemyStatPreferredMinDist, 0) && d > 0.01 {
		dir := Vec2{X: (e.Pos.X - target.Pos.X) / d, Y: (e.Pos.Y - target.Pos.Y) / d}
		r.moveEnemyToward(e, dir, e.MoveSpeed, dtSec)
	} else {
		e.AnimState = knight.EntityAnimState_ANIM_IDLE
	}

	if e.AttackTimer > 0 {
		return
	}

	pattern := e.PatternIndex % 3
	e.PatternIndex++
	e.AIState = AIStateAttack
	e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
	e.AttackTimer = cfg.AttackCD * cdScale
	projSpec := projectileSpecFor(cfg.ProjConfigID)

	switch pattern {
	case 0: // 瞬移换位 + 射线弹幕
		anchors := voidArchmageAnchorsFor(r.mapDef)
		anchor := anchors[e.PatternIndex%len(anchors)]
		e.Pos = resolveCollisions(anchor, e.Radius, r.geom)
		rays := cfg.StatInt(EnemyStatBurstCount, 4)
		if e.Phase2 {
			rays = cfg.StatInt(EnemyStatPhase2BurstCount, rays)
		}
		spawned := make([]*knight.EntityState, 0, rays)
		for i := 0; i < rays; i++ {
			ang := float32(i) * (360.0 / float32(rays))
			proj := r.createProjectile(e.EntityID, 0, false, cfg.ProjConfigID, e.Pos, ang, projSpec.Speed, projSpec.Range, projSpec.ColliderRadius, e.Damage, 0)
			spawned = append(spawned, proj.toProto())
		}
		r.broadcastEntitySpawn(spawned)

	case 1: // 螺旋弹幕
		e.SpiralAngle += cfg.StatFixed(EnemyStatBossSpiralStepDeg, 22.5)
		count := cfg.StatInt(EnemyStatBossSpiralP1Count, 6)
		if e.Phase2 {
			count = cfg.StatInt(EnemyStatBossSpiralP2Count, 10)
		}
		spawned := make([]*knight.EntityState, 0, count)
		for i := 0; i < count; i++ {
			ang := e.SpiralAngle + float32(i)*(360.0/float32(count))
			spd := projSpec.Speed * 0.9
			if e.Phase2 && i%2 == 1 {
				ang = -e.SpiralAngle + float32(i)*(360.0/float32(count))
				spd = projSpec.Speed * 1.1
			}
			proj := r.createProjectile(e.EntityID, 0, false, cfg.ProjConfigID, e.Pos, ang, spd, projSpec.Range, projSpec.ColliderRadius, e.Damage, 0)
			spawned = append(spawned, proj.toProto())
		}
		r.broadcastEntitySpawn(spawned)

	case 2: // 召唤护卫小怪（上限控场，满员时改为追踪 3 发弹幕）
		nonBossAlive := 0
		for _, other := range r.enemies {
			if other.Alive && !other.IsBoss {
				nonBossAlive++
			}
		}
		summonMax := cfg.StatInt(EnemyStatSummonMaxCount, 0)
		if nonBossAlive < summonMax && len(r.enemies) < maxRoomEnemiesCap {
			toSpawn := 2
			if nonBossAlive+toSpawn > summonMax {
				toSpawn = summonMax - nonBossAlive
			}
			spawned := make([]*knight.EntityState, 0, toSpawn)
			for i := 0; i < toSpawn; i++ {
				offsetY := float32(-1.6 + float32(i)*3.2)
				minion := r.spawnEnemy(EnemySpawnSpec{
					Pos:      Vec2{X: e.Pos.X - 1.5, Y: e.Pos.Y + offsetY},
					ConfigID: EnemyConfigMelee,
				})
				spawned = append(spawned, minion.toProto())
			}
			r.broadcastEntitySpawn(spawned)
		} else {
			spawned := make([]*knight.EntityState, 0, 3)
			for i := -1; i <= 1; i++ {
				proj := r.createProjectile(e.EntityID, 0, false, cfg.ProjConfigID, e.Pos, e.Facing+float32(i)*18, projSpec.Speed, projSpec.Range, projSpec.ColliderRadius, e.Damage, 0)
				spawned = append(spawned, proj.toProto())
			}
			r.broadcastEntitySpawn(spawned)
		}
	}
}
