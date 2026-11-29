package world

import (
	"math"

	knight "knight-server/protogen"
)

// 怪物与 Boss config_id 常量。
const (
	EnemyConfigMelee    uint32 = 1 // 近战追击
	EnemyConfigRanged   uint32 = 2 // 远程射手
	EnemyConfigElite    uint32 = 3 // 精英近战卫士
	EnemyConfigSniper   uint32 = 4 // 远程狙击手（高速长射程单发）
	EnemyConfigTurret   uint32 = 5 // 散射炮台（低速固定多发扇形）
	EnemyConfigKamikaze uint32 = 6 // 自爆冲锋怪（高速接近触发 AOE 自爆）
	EnemyConfigPriest   uint32 = 7 // 召唤/治疗祭司（友军回血或限时限量召唤小怪）

	BossConfigLord         uint32 = 101 // 地牢领主 Boss
	BossConfigVoidArchmage uint32 = 102 // 虚空大法师 Boss

	maxRoomEnemiesCap = 12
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

// EnemyConfig 怪物/Boss 基础数值配置。
type EnemyConfig struct {
	ConfigID     uint32
	IsBoss       bool
	MaxHP        int32
	Radius       float32
	MoveSpeed    float32
	Damage       int32
	AttackCD     float32
	AttackRange  float32
	ProjSpeed    float32
	ProjRange    float32
	ProjConfigID uint32
}

var builtinEnemies = map[uint32]EnemyConfig{
	EnemyConfigMelee: {
		ConfigID:    EnemyConfigMelee,
		MaxHP:       60,
		Radius:      0.45,
		MoveSpeed:   2.2,
		Damage:      12,
		AttackCD:    1.0,
		AttackRange: 1.15,
	},
	EnemyConfigRanged: {
		ConfigID:     EnemyConfigRanged,
		MaxHP:        50,
		Radius:       0.45,
		MoveSpeed:    1.6,
		Damage:       10,
		AttackCD:     1.6,
		AttackRange:  12.0,
		ProjSpeed:    9.5,
		ProjRange:    16.0,
		ProjConfigID: ProjConfigEnemy,
	},
	EnemyConfigElite: {
		ConfigID:    EnemyConfigElite,
		MaxHP:       110,
		Radius:      0.55,
		MoveSpeed:   2.5,
		Damage:      18,
		AttackCD:    0.9,
		AttackRange: 1.35,
	},
	EnemyConfigSniper: {
		ConfigID:     EnemyConfigSniper,
		MaxHP:        48,
		Radius:       0.42,
		MoveSpeed:    1.4,
		Damage:       22,
		AttackCD:     2.4,
		AttackRange:  18.0,
		ProjSpeed:    22.0,
		ProjRange:    24.0,
		ProjConfigID: ProjConfigEnemySniper,
	},
	EnemyConfigTurret: {
		ConfigID:     EnemyConfigTurret,
		MaxHP:        85,
		Radius:       0.55,
		MoveSpeed:    0.4,
		Damage:       10,
		AttackCD:     2.0,
		AttackRange:  13.0,
		ProjSpeed:    8.5,
		ProjRange:    15.0,
		ProjConfigID: ProjConfigEnemy,
	},
	EnemyConfigKamikaze: {
		ConfigID:    EnemyConfigKamikaze,
		MaxHP:       42,
		Radius:      0.42,
		MoveSpeed:   4.2,
		Damage:      30,
		AttackCD:    0.5,
		AttackRange: 1.5,
	},
	EnemyConfigPriest: {
		ConfigID:     EnemyConfigPriest,
		MaxHP:        70,
		Radius:       0.46,
		MoveSpeed:    1.5,
		Damage:       9,
		AttackCD:     2.8,
		AttackRange:  11.0,
		ProjSpeed:    8.5,
		ProjRange:    14.0,
		ProjConfigID: ProjConfigEnemy,
	},
}

var bossLordConfig = EnemyConfig{
	ConfigID:     BossConfigLord,
	IsBoss:       true,
	MaxHP:        450,
	Radius:       1.0,
	MoveSpeed:    1.8,
	Damage:       20,
	AttackCD:     1.8,
	AttackRange:  14.0,
	ProjSpeed:    8.5,
	ProjRange:    20.0,
	ProjConfigID: ProjConfigBoss,
}

var bossVoidArchmageConfig = EnemyConfig{
	ConfigID:     BossConfigVoidArchmage,
	IsBoss:       true,
	MaxHP:        500,
	Radius:       0.95,
	MoveSpeed:    1.6,
	Damage:       18,
	AttackCD:     1.6,
	AttackRange:  16.0,
	ProjSpeed:    9.0,
	ProjRange:    22.0,
	ProjConfigID: ProjConfigBoss,
}

func getEnemyConfig(cfgID uint32, isBoss bool) EnemyConfig {
	if isBoss {
		if cfgID == BossConfigVoidArchmage {
			return bossVoidArchmageConfig
		}
		return bossLordConfig
	}
	if c, ok := builtinEnemies[cfgID]; ok {
		return c
	}
	return builtinEnemies[EnemyConfigMelee]
}

// SelectBossConfigID 根据房间种子确定性选择 Boss（seed % 2: 0=地牢领主 101, 1=虚空大法师 102）。
func SelectBossConfigID(seed uint64) uint32 {
	if seed%2 == 1 {
		return BossConfigVoidArchmage
	}
	return BossConfigLord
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
}

func (e *EnemyEntity) entityType() knight.EntityType {
	if e.IsBoss {
		return knight.EntityType_ENTITY_BOSS
	}
	return knight.EntityType_ENTITY_ENEMY
}

func (e *EnemyEntity) statusFlags() uint32 {
	var flags uint32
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
	return &knight.EntityState{
		EntityId:    e.EntityID,
		Type:        e.entityType(),
		PosX:        e.Pos.X,
		PosY:        e.Pos.Y,
		Facing:      e.Facing,
		State:       state,
		Hp:          e.HP,
		MaxHp:       e.MaxHP,
		ConfigId:    e.ConfigID,
		StatusFlags: e.statusFlags(),
	}
}

func (r *Room) spawnEnemy(spec EnemySpawnSpec) *EnemyEntity {
	cfgID := spec.ConfigID
	if spec.IsBoss && cfgID == 0 {
		cfgID = SelectBossConfigID(r.seed)
	}
	cfg := getEnemyConfig(cfgID, spec.IsBoss)
	maxHP := cfg.MaxHP
	damage := cfg.Damage
	isElite := spec.IsElite && !cfg.IsBoss
	if isElite {
		maxHP = int32(math.Round(float64(maxHP) * 1.6))
		damage = int32(math.Round(float64(damage) * 1.35))
	}

	pos := resolveCollisions(spec.Pos, cfg.Radius, r.mapDef)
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
		AttackTimer: 0.6, // 进房短暂前摇，避免瞬秒
		Alive:       true,
		AIState:     AIStateChase,
	}
	r.enemies = append(r.enemies, e)
	return e
}

func (r *Room) tickEnemies(dtSec float32) {
	if len(r.enemies) == 0 {
		return
	}
	// 快照当前切片长度，避免遍历中召唤新怪导致并发修改/重复 tick
	n := len(r.enemies)
	for i := 0; i < n; i++ {
		e := r.enemies[i]
		if !e.Alive {
			continue
		}
		if e.DamagedTimer > 0 {
			e.DamagedTimer -= dtSec
		}
		if e.AttackTimer > 0 {
			e.AttackTimer -= dtSec
		}
		if e.ShieldTimer > 0 {
			e.ShieldTimer -= dtSec
			if e.ShieldTimer < 0 {
				e.ShieldTimer = 0
			}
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
		case EnemyConfigRanged:
			r.tickRangedAI(e, target, dtSec)
		case EnemyConfigSniper:
			r.tickSniperAI(e, target, dtSec)
		case EnemyConfigTurret:
			r.tickTurretAI(e, target, dtSec)
		case EnemyConfigKamikaze:
			r.tickKamikazeAI(e, target, dtSec)
		case EnemyConfigPriest:
			r.tickPriestAI(e, target, dtSec)
		default:
			r.tickMeleeAI(e, target, dtSec)
		}
	}

	kept := r.enemies[:0]
	for _, e := range r.enemies {
		if e.Alive {
			kept = append(kept, e)
		}
	}
	clear(r.enemies[len(kept):])
	r.enemies = kept
}

func (r *Room) nearestAlivePlayer(from Vec2) *PlayerEntity {
	var best *PlayerEntity
	bestD2 := float32(math.MaxFloat32)
	for _, p := range r.players {
		if !p.Alive {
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
	next := Vec2{
		X: e.Pos.X + dir.X*speed*dtSec,
		Y: e.Pos.Y + dir.Y*speed*dtSec,
	}
	e.Pos = resolveCollisions(next, e.Radius, r.mapDef)
	e.AnimState = knight.EntityAnimState_ANIM_MOVING
}

func (r *Room) tickMeleeAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	cfg := getEnemyConfig(e.ConfigID, false)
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
	cfg := getEnemyConfig(e.ConfigID, false)
	e.Facing = angleDeg(e.Pos, target.Pos)
	d := float32(math.Sqrt(float64(distSq(e.Pos, target.Pos))))

	const preferredMin float32 = 4.5
	const preferredMax float32 = 9.5

	if d > preferredMax {
		e.AIState = AIStateChase
		dir := Vec2{X: (target.Pos.X - e.Pos.X) / d, Y: (target.Pos.Y - e.Pos.Y) / d}
		r.moveEnemyToward(e, dir, e.MoveSpeed, dtSec)
	} else if d < preferredMin && d > 0.01 {
		e.AIState = AIStateKeepDistance
		dir := Vec2{X: (e.Pos.X - target.Pos.X) / d, Y: (e.Pos.Y - target.Pos.Y) / d}
		r.moveEnemyToward(e, dir, e.MoveSpeed*0.85, dtSec)
	} else {
		e.AnimState = knight.EntityAnimState_ANIM_IDLE
	}

	if d <= cfg.AttackRange && e.AttackTimer <= 0 {
		e.AIState = AIStateAttack
		e.AttackTimer = e.AttackCD
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		count := 1
		spread := float32(0)
		if e.IsElite {
			count = 3
			spread = 24.0
		}
		spawned := make([]*knight.EntityState, 0, count)
		for i := 0; i < count; i++ {
			offset := float32(0)
			if count > 1 {
				offset = -spread/2 + spread*float32(i)/float32(count-1)
			}
			proj := r.createProjectile(e.EntityID, 0, false, cfg.ProjConfigID, e.Pos, e.Facing+offset, cfg.ProjSpeed, cfg.ProjRange, 0.25, e.Damage, 0)
			spawned = append(spawned, proj.toProto())
		}
		r.broadcastEntitySpawn(spawned)
	}
}

// tickSniperAI 远程狙击手（4）：远距保持站位，高速长射程高伤单发狙击。
func (r *Room) tickSniperAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	cfg := getEnemyConfig(e.ConfigID, false)
	e.Facing = angleDeg(e.Pos, target.Pos)
	d := float32(math.Sqrt(float64(distSq(e.Pos, target.Pos))))

	const preferredMin float32 = 8.0
	const preferredMax float32 = 16.0

	if d > preferredMax {
		e.AIState = AIStateChase
		dir := Vec2{X: (target.Pos.X - e.Pos.X) / d, Y: (target.Pos.Y - e.Pos.Y) / d}
		r.moveEnemyToward(e, dir, e.MoveSpeed, dtSec)
	} else if d < preferredMin && d > 0.01 {
		e.AIState = AIStateKeepDistance
		dir := Vec2{X: (e.Pos.X - target.Pos.X) / d, Y: (e.Pos.Y - target.Pos.Y) / d}
		r.moveEnemyToward(e, dir, e.MoveSpeed, dtSec)
	} else {
		e.AnimState = knight.EntityAnimState_ANIM_IDLE
	}

	if d <= cfg.AttackRange && e.AttackTimer <= 0 {
		e.AIState = AIStateAttack
		e.AttackTimer = e.AttackCD
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		proj := r.createProjectile(e.EntityID, 0, false, cfg.ProjConfigID, e.Pos, e.Facing, cfg.ProjSpeed, cfg.ProjRange, 0.20, e.Damage, 0)
		r.broadcastEntitySpawn([]*knight.EntityState{proj.toProto()})
	}
}

// tickTurretAI 散射炮台（5）：极低速/固定阵地，周期性发射 5 发（精英 7 发）扇形弹幕。
func (r *Room) tickTurretAI(e *EnemyEntity, target *PlayerEntity, _ float32) {
	cfg := getEnemyConfig(e.ConfigID, false)
	e.Facing = angleDeg(e.Pos, target.Pos)
	d := float32(math.Sqrt(float64(distSq(e.Pos, target.Pos))))

	if d <= cfg.AttackRange && e.AttackTimer <= 0 {
		e.AIState = AIStateAttack
		e.AttackTimer = e.AttackCD
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		count := 5
		spread := float32(60.0)
		if e.IsElite {
			count = 7
			spread = 80.0
		}
		spawned := make([]*knight.EntityState, 0, count)
		for i := 0; i < count; i++ {
			offset := -spread/2 + spread*float32(i)/float32(count-1)
			proj := r.createProjectile(e.EntityID, 0, false, cfg.ProjConfigID, e.Pos, e.Facing+offset, cfg.ProjSpeed, cfg.ProjRange, 0.24, e.Damage, 0)
			spawned = append(spawned, proj.toProto())
		}
		r.broadcastEntitySpawn(spawned)
		return
	}
	e.AIState = AIStateIdle
	e.AnimState = knight.EntityAnimState_ANIM_IDLE
}

// tickKamikazeAI 自爆冲锋怪（6）：高速直冲玩家，进入爆炸半径触发 AOE 自爆并销毁自身。
func (r *Room) tickKamikazeAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	cfg := getEnemyConfig(e.ConfigID, false)
	e.Facing = angleDeg(e.Pos, target.Pos)
	d := float32(math.Sqrt(float64(distSq(e.Pos, target.Pos))))

	if d <= cfg.AttackRange {
		e.AIState = AIStateAttack
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		r.triggerAOE(e.EntityID, 0, false, e.Pos, 2.8, e.Damage)
		e.HP = 0
		e.Alive = false
		r.broadcastEntityDespawn([]uint32{e.EntityID}, knight.DespawnReason_DESPAWN_KILLED)
		return
	}

	e.AIState = AIStateChase
	dir := Vec2{X: (target.Pos.X - e.Pos.X) / d, Y: (target.Pos.Y - e.Pos.Y) / d}
	r.moveEnemyToward(e, dir, e.MoveSpeed, dtSec)
}

// tickPriestAI 召唤/治疗祭司（7）：保持安全距离，优先治疗受伤友军，否则限量召唤近战小怪（上限 2 只）。
func (r *Room) tickPriestAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	cfg := getEnemyConfig(e.ConfigID, false)
	e.Facing = angleDeg(e.Pos, target.Pos)
	d := float32(math.Sqrt(float64(distSq(e.Pos, target.Pos))))

	const preferredMin float32 = 6.0
	const preferredMax float32 = 11.0
	if d < preferredMin && d > 0.01 {
		e.AIState = AIStateKeepDistance
		dir := Vec2{X: (e.Pos.X - target.Pos.X) / d, Y: (e.Pos.Y - target.Pos.Y) / d}
		r.moveEnemyToward(e, dir, e.MoveSpeed, dtSec)
	} else if d > preferredMax {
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
	var wounded *EnemyEntity
	for _, ally := range r.enemies {
		if !ally.Alive || ally.EntityID == e.EntityID || ally.HP >= ally.MaxHP {
			continue
		}
		if distSq(e.Pos, ally.Pos) <= 10.0*10.0 {
			if wounded == nil || ally.HP < wounded.HP {
				wounded = ally
			}
		}
	}
	if wounded != nil {
		wounded.HP += 25
		if wounded.HP > wounded.MaxHP {
			wounded.HP = wounded.MaxHP
		}
		return
	}

	// 2. 限量召唤近战小怪（每祭司最多 2 只，且全房怪物总数不超过上限）
	if e.SummonCount < 2 && len(r.enemies) < maxRoomEnemiesCap {
		e.SummonCount++
		minionPos := Vec2{X: e.Pos.X - 1.2, Y: e.Pos.Y + float32(e.SummonCount)*0.8 - 1.2}
		minion := r.spawnEnemy(EnemySpawnSpec{Pos: minionPos, ConfigID: EnemyConfigMelee})
		r.broadcastEntitySpawn([]*knight.EntityState{minion.toProto()})
		return
	}

	// 3. 兜底发射单发远程弹
	if d <= cfg.AttackRange {
		proj := r.createProjectile(e.EntityID, 0, false, cfg.ProjConfigID, e.Pos, e.Facing, cfg.ProjSpeed, cfg.ProjRange, 0.24, e.Damage, 0)
		r.broadcastEntitySpawn([]*knight.EntityState{proj.toProto()})
	}
}

// tickBossAI 按 Boss ConfigID 分发至地牢领主（101）或虚空大法师（102）状态机。
func (r *Room) tickBossAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	if e.ConfigID == BossConfigVoidArchmage {
		r.tickVoidArchmageAI(e, target, dtSec)
		return
	}
	r.tickBossLordAI(e, target, dtSec)
}

// tickBossLordAI 地牢领主（101）：扇形弹幕 + 冲锋扑击 + 二阶段 8 方向环形弹幕。
func (r *Room) tickBossLordAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	cfg := bossLordConfig
	speed := e.MoveSpeed
	cdScale := float32(1.0)
	if e.Phase2 {
		speed *= 1.3
		cdScale = 0.75
	}

	// 正在冲锋状态
	if e.AIState == AIStateBossCharge {
		e.ChargeTimer -= dtSec
		r.moveEnemyToward(e, e.ChargeDir, speed*2.6, dtSec)
		// 冲锋接触伤害
		for _, p := range r.players {
			if p.Alive && p.InvulnTimer <= 0 && circlesOverlap(e.Pos, e.Radius, p.Pos, r.playerRadius+0.25) {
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

	if d > 5.0 {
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

	switch pattern {
	case 0: // 扇形弹幕
		e.AIState = AIStateAttack
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		e.AttackTimer = cfg.AttackCD * cdScale
		count := 3
		spread := float32(30.0)
		if e.Phase2 {
			count = 5
			spread = 50.0
		}
		spawned := make([]*knight.EntityState, 0, count)
		for i := 0; i < count; i++ {
			offset := -spread/2 + spread*float32(i)/float32(count-1)
			proj := r.createProjectile(e.EntityID, 0, false, cfg.ProjConfigID, e.Pos, e.Facing+offset, cfg.ProjSpeed, cfg.ProjRange, 0.30, e.Damage, 0)
			spawned = append(spawned, proj.toProto())
		}
		r.broadcastEntitySpawn(spawned)

	case 1: // 冲锋扑击
		e.AIState = AIStateBossCharge
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		e.ChargeDir = degToDir(e.Facing)
		e.ChargeTimer = 0.65

	case 2: // 二阶段专属：8 方向环形弹幕
		e.AIState = AIStateAttack
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		e.AttackTimer = cfg.AttackCD * cdScale
		const ringCount = 8
		spawned := make([]*knight.EntityState, 0, ringCount)
		for i := 0; i < ringCount; i++ {
			ang := float32(i) * (360.0 / ringCount)
			proj := r.createProjectile(e.EntityID, 0, false, cfg.ProjConfigID, e.Pos, ang, cfg.ProjSpeed*0.9, cfg.ProjRange, 0.30, e.Damage, 0)
			spawned = append(spawned, proj.toProto())
		}
		r.broadcastEntitySpawn(spawned)
	}
}

// 虚空大法师瞬移锚点（避开 Map 9 四根立柱）。
var voidArchmageAnchors = []Vec2{
	{X: 24, Y: 10},
	{X: 16, Y: 16},
	{X: 16, Y: 4},
	{X: 8, Y: 10},
}

// tickVoidArchmageAI 虚空大法师（102）：瞬移换位 + 十字/螺旋弹幕 + 召唤小怪护卫 + 半血二阶段狂暴护盾与双螺旋弹幕。
func (r *Room) tickVoidArchmageAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	cfg := bossVoidArchmageConfig
	cdScale := float32(1.0)
	if e.Phase2 {
		cdScale = 0.72
	}

	e.Facing = angleDeg(e.Pos, target.Pos)
	d := float32(math.Sqrt(float64(distSq(e.Pos, target.Pos))))
	if d < 5.0 && d > 0.01 {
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

	switch pattern {
	case 0: // 瞬移换位 + 十字弹幕（二阶段 8 方向米字弹幕）
		anchor := voidArchmageAnchors[e.PatternIndex%len(voidArchmageAnchors)]
		e.Pos = resolveCollisions(anchor, e.Radius, r.mapDef)
		rays := 4
		if e.Phase2 {
			rays = 8
		}
		spawned := make([]*knight.EntityState, 0, rays)
		for i := 0; i < rays; i++ {
			ang := float32(i) * (360.0 / float32(rays))
			proj := r.createProjectile(e.EntityID, 0, false, cfg.ProjConfigID, e.Pos, ang, cfg.ProjSpeed, cfg.ProjRange, 0.28, e.Damage, 0)
			spawned = append(spawned, proj.toProto())
		}
		r.broadcastEntitySpawn(spawned)

	case 1: // 螺旋弹幕（二阶段双螺旋 10 发）
		e.SpiralAngle += 22.5
		count := 6
		if e.Phase2 {
			count = 10
		}
		spawned := make([]*knight.EntityState, 0, count)
		for i := 0; i < count; i++ {
			ang := e.SpiralAngle + float32(i)*(360.0/float32(count))
			spd := cfg.ProjSpeed * 0.9
			if e.Phase2 && i%2 == 1 {
				ang = -e.SpiralAngle + float32(i)*(360.0/float32(count))
				spd = cfg.ProjSpeed * 1.1
			}
			proj := r.createProjectile(e.EntityID, 0, false, cfg.ProjConfigID, e.Pos, ang, spd, cfg.ProjRange, 0.28, e.Damage, 0)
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
		if nonBossAlive < 4 && len(r.enemies) < maxRoomEnemiesCap {
			toSpawn := 2
			if nonBossAlive+toSpawn > 4 {
				toSpawn = 4 - nonBossAlive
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
				proj := r.createProjectile(e.EntityID, 0, false, cfg.ProjConfigID, e.Pos, e.Facing+float32(i)*18, cfg.ProjSpeed, cfg.ProjRange, 0.28, e.Damage, 0)
				spawned = append(spawned, proj.toProto())
			}
			r.broadcastEntitySpawn(spawned)
		}
	}
}
