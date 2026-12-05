package world

import (
	"math"

	knight "knight-server/protogen"
)

// EntityState.status_flags 位掩码（对齐 M3/M4 跨端契约）。
const (
	StatusFlagInvuln     uint32 = 1 << 0 // 无敌/冲刺帧
	StatusFlagShield     uint32 = 1 << 1 // 护盾减伤（50%）
	StatusFlagAtkBuff    uint32 = 1 << 2 // 攻击增益（+50% 伤害）
	StatusFlagBossPhase2 uint32 = 1 << 3 // Boss 二阶段狂暴
	StatusFlagElite      uint32 = 1 << 4 // 精英词条强化（16）
)

// 实体 config_id 常量（按 EntityType 分域，非 0）。
const (
	ProjConfigRifle   uint32 = 1
	ProjConfigShotgun uint32 = 2
	ProjConfigBurst   uint32 = 3
	ProjConfigGrenade uint32 = 4
	ProjConfigSniper  uint32 = 5
	ProjConfigSMG     uint32 = 6
	ProjConfigPlasma  uint32 = 7
	ProjConfigEnemy       uint32 = 11
	ProjConfigBoss        uint32 = 12
	ProjConfigEnemySniper uint32 = 13

	PickupConfigHealth    uint32 = 1  // 回血药水 +35 HP
	PickupConfigAtkBuff   uint32 = 2  // 攻击增益 +50% / 15s
	PickupConfigShield    uint32 = 3  // 护盾核心 50%减伤 / 5s
	PickupConfigSmallGold uint32 = 11 // 小金币 +5 Gold（自动吸附）
	PickupConfigLargeGold uint32 = 12 // 大金币 +15 Gold（自动吸附）
	PickupConfigEnergyOrb uint32 = 13 // 能量球 +12 Energy（自动吸附）

	PickupInteractRadius  float32 = 2.2
	PickupHealthAmount    int32   = 35
	PickupAtkBuffSec      float32 = 15.0
	PickupShieldSec       float32 = 5.0
	PickupSmallGoldAmount uint32  = 5
	PickupLargeGoldAmount uint32  = 15
	PickupEnergyOrbAmount int32   = 12

	ResourceMagnetRadius  float32 = 3.5
	ResourceMagnetSpeed   float32 = 12.0
	ResourceCollectRadius float32 = 0.6
)

// IsAutoMagnetPickup 判断 config_id 是否为自动吸附资源掉落（小金币 11 / 大金币 12 / 能量球 13）。
func IsAutoMagnetPickup(configID uint32) bool {
	switch configID {
	case PickupConfigSmallGold, PickupConfigLargeGold, PickupConfigEnergyOrb:
		return true
	default:
		return false
	}
}

// FireMode 武器弹道模式。
type FireMode uint8

const (
	FireSingle FireMode = iota
	FireSpread
	FireBurst
	FireAOE
)

// WeaponConfig 权威武器数值配置（兼作 /api/v1/catalog JSON 契约）。
type WeaponConfig struct {
	ID            uint32   `json:"id"`
	Name          string   `json:"name"`
	DisplayName   string   `json:"display_name"`
	Description   string   `json:"description"`
	Mode          FireMode `json:"-"`
	CooldownSec   float32  `json:"cooldown_sec"`
	Damage        int32    `json:"damage"`
	ProjSpeed     float32  `json:"projectile_speed"`
	Range         float32  `json:"range"`
	ProjRadius    float32  `json:"-"`
	ProjConfigID  uint32   `json:"-"`
	PelletCount   int      `json:"pellets"`       // 散射/连发弹丸数
	SpreadDeg     float32  `json:"spread_deg"`    // 散射总夹角（度）
	BurstCount    int      `json:"-"`             // 连发弹数
	BurstInterval float32  `json:"-"`             // 连发间隔（秒）
	PierceCount   int      `json:"pierce_count"`  // 可穿透目标数（默认 1）
	SplashRadius  float32  `json:"splash_radius"` // 爆炸/溅射半径（>0 时命中/终点触发范围伤害）
	EnergyCost    int32    `json:"energy_cost"`   // 单次开火消耗能量（0 表示无耗蓝）
}

var weaponOrder = []uint32{
	WeaponConfigRifle,
	WeaponConfigShotgun,
	WeaponConfigBurst,
	WeaponConfigGrenade,
	WeaponConfigSniper,
	WeaponConfigSMG,
	WeaponConfigPlasma,
}

var builtinWeapons = map[uint32]WeaponConfig{
	WeaponConfigRifle: {
		ID:           WeaponConfigRifle,
		Name:         "Rifle",
		DisplayName:  "突击步枪",
		Description:  "全能制式步枪，射速与伤害均衡。",
		Mode:         FireSingle,
		CooldownSec:  0.25,
		Damage:       20,
		ProjSpeed:    18.0,
		Range:        16.0,
		ProjRadius:   0.25,
		ProjConfigID: ProjConfigRifle,
		PelletCount:  1,
		PierceCount:  1,
		EnergyCost:   0,
	},
	WeaponConfigShotgun: {
		ID:           WeaponConfigShotgun,
		Name:         "Shotgun",
		DisplayName:  "战术霰弹枪",
		Description:  "近距离扇形 5 发弹丸齐射，爆发力强。",
		Mode:         FireSpread,
		CooldownSec:  0.60,
		Damage:       12,
		ProjSpeed:    15.0,
		Range:        10.0,
		ProjRadius:   0.22,
		ProjConfigID: ProjConfigShotgun,
		PelletCount:  5,
		SpreadDeg:    30.0,
		PierceCount:  1,
		EnergyCost:   3,
	},
	WeaponConfigBurst: {
		ID:            WeaponConfigBurst,
		Name:          "Burst",
		DisplayName:   "脉冲连发枪",
		Description:   "单次扣动扳机高速点射 3 发脉冲弹。",
		Mode:          FireBurst,
		CooldownSec:   0.40,
		Damage:        14,
		ProjSpeed:     20.0,
		Range:         16.0,
		ProjRadius:    0.22,
		ProjConfigID:  ProjConfigBurst,
		PelletCount:   3,
		SpreadDeg:     6.0,
		BurstCount:    3,
		BurstInterval: 0.07,
		PierceCount:   1,
		EnergyCost:    2,
	},
	WeaponConfigGrenade: {
		ID:           WeaponConfigGrenade,
		Name:         "Grenade",
		DisplayName:  "榴弹发射器",
		Description:  "发射高爆榴弹，撞击或到达终点产生大范围爆炸。",
		Mode:         FireAOE,
		CooldownSec:  0.80,
		Damage:       35,
		ProjSpeed:    12.0,
		Range:        14.0,
		ProjRadius:   0.30,
		ProjConfigID: ProjConfigGrenade,
		PelletCount:  1,
		PierceCount:  1,
		SplashRadius: 2.5,
		EnergyCost:   4,
	},
	WeaponConfigSniper: {
		ID:           WeaponConfigSniper,
		Name:         "Sniper",
		DisplayName:  "穿透狙击枪",
		Description:  "超高速长射程狙击弹，可连续穿透 3 名敌人。",
		Mode:         FireSingle,
		CooldownSec:  0.85,
		Damage:       45,
		ProjSpeed:    30.0,
		Range:        24.0,
		ProjRadius:   0.20,
		ProjConfigID: ProjConfigSniper,
		PelletCount:  1,
		PierceCount:  3,
		EnergyCost:   4,
	},
	WeaponConfigSMG: {
		ID:           WeaponConfigSMG,
		Name:         "SMG",
		DisplayName:  "高速冲锋枪",
		Description:  "极高射速近中程压制武器，略带散射。",
		Mode:         FireSingle,
		CooldownSec:  0.11,
		Damage:       11,
		ProjSpeed:    19.0,
		Range:        13.0,
		ProjRadius:   0.20,
		ProjConfigID: ProjConfigSMG,
		PelletCount:  1,
		SpreadDeg:    8.0,
		PierceCount:  1,
		EnergyCost:   1,
	},
	WeaponConfigPlasma: {
		ID:           WeaponConfigPlasma,
		Name:         "Plasma",
		DisplayName:  "等离子激光炮",
		Description:  "高能等离子束，可穿透 2 名敌人并附带小范围溅射伤害。",
		Mode:         FireSingle,
		CooldownSec:  0.55,
		Damage:       28,
		ProjSpeed:    24.0,
		Range:        18.0,
		ProjRadius:   0.26,
		ProjConfigID: ProjConfigPlasma,
		PelletCount:  1,
		PierceCount:  2,
		SplashRadius: 1.5,
		EnergyCost:   3,
	},
}

// GetWeaponConfig 按 weapon_id 查找武器配置，未知时回退默认步枪。
func GetWeaponConfig(id uint32) WeaponConfig {
	if w, ok := builtinWeapons[id]; ok {
		return w
	}
	return builtinWeapons[WeaponConfigRifle]
}

// IsValidWeaponID 判断武器 ID 是否在 1..7 有效范围内。
func IsValidWeaponID(id uint32) bool {
	_, ok := builtinWeapons[id]
	return ok
}

// AllWeapons 按 ID 升序返回全部内置武器配置。
func AllWeapons() []WeaponConfig {
	out := make([]WeaponConfig, 0, len(weaponOrder))
	for _, id := range weaponOrder {
		out = append(out, builtinWeapons[id])
	}
	return out
}

// ProjectileEntity 飞行中的弹道实体。
type ProjectileEntity struct {
	EntityID      uint32
	OwnerID       uint32
	OwnerUID      uint64 // 非 0 表示玩家发射，用于击杀/伤害归因
	FromPlayer    bool
	ConfigID      uint32
	Pos           Vec2
	Vel           Vec2
	Facing        float32
	Damage        int32
	Radius        float32
	RemainingDist float32
	AOERadius     float32
	PierceLeft    int                 // 剩余可穿透次数（<=1 表示命中即销毁）
	HitEntities   map[uint32]struct{} // 已命中的实体集合，防止穿透弹同一目标多次判定
}

// PickupEntity 地面可拾取道具实体。
type PickupEntity struct {
	EntityID uint32
	ConfigID uint32
	Pos      Vec2
}

func (p *ProjectileEntity) toProto() *knight.EntityState {
	return &knight.EntityState{
		EntityId: p.EntityID,
		Type:     knight.EntityType_ENTITY_PROJECTILE,
		PosX:     p.Pos.X,
		PosY:     p.Pos.Y,
		Facing:   p.Facing,
		State:    knight.EntityAnimState_ANIM_MOVING,
		Hp:       1,
		MaxHp:    1,
		ConfigId: p.ConfigID,
	}
}

func (pk *PickupEntity) toProto() *knight.EntityState {
	return &knight.EntityState{
		EntityId: pk.EntityID,
		Type:     knight.EntityType_ENTITY_PICKUP,
		PosX:     pk.Pos.X,
		PosY:     pk.Pos.Y,
		Facing:   0,
		State:    knight.EntityAnimState_ANIM_IDLE,
		Hp:       1,
		MaxHp:    1,
		ConfigId: pk.ConfigID,
	}
}

func (r *Room) calcPlayerDamage(p *PlayerEntity, base int32) int32 {
	dmg := ScaleDamage(base, p.DamageScale)
	if p.AtkBuffTimer > 0 {
		dmg = dmg * 3 / 2
	}
	return dmg
}

// tryFireWeapon 玩家按住 BTN_ATTACK 时校验冷却与能量，并按武器模式发射弹道。
func (r *Room) tryFireWeapon(p *PlayerEntity) {
	if !p.Alive || p.WeaponCD > 0 {
		return
	}
	w := GetWeaponConfig(p.WeaponID)
	if w.EnergyCost > 0 {
		if p.Energy < w.EnergyCost {
			return
		}
		p.Energy -= w.EnergyCost
	}
	p.WeaponCD = w.CooldownSec
	p.AnimState = knight.EntityAnimState_ANIM_ATTACKING
	dmg := r.calcPlayerDamage(p, w.Damage)
	pierce := w.PierceCount
	if pierce < 1 {
		pierce = 1
	}

	switch w.Mode {
	case FireSpread:
		count := w.PelletCount
		if count < 1 {
			count = 1
		}
		var spawned []*knight.EntityState
		for i := 0; i < count; i++ {
			offset := float32(0)
			if count > 1 {
				offset = -w.SpreadDeg/2 + w.SpreadDeg*float32(i)/float32(count-1)
			}
			proj := r.createProjectileWithPierce(p.EntityID, p.UID, true, w.ProjConfigID, p.Pos, p.Facing+offset, w.ProjSpeed, w.Range, w.ProjRadius, dmg, w.SplashRadius, pierce)
			spawned = append(spawned, proj.toProto())
		}
		r.broadcastEntitySpawn(spawned)

	case FireBurst:
		// 立即发射第 1 发，剩余连发入队按间隔发射
		proj := r.createProjectileWithPierce(p.EntityID, p.UID, true, w.ProjConfigID, p.Pos, p.Facing, w.ProjSpeed, w.Range, w.ProjRadius, dmg, w.SplashRadius, pierce)
		r.broadcastEntitySpawn([]*knight.EntityState{proj.toProto()})
		if w.BurstCount > 1 {
			p.BurstRemaining = w.BurstCount - 1
			p.BurstTimer = w.BurstInterval
		}

	case FireAOE:
		proj := r.createProjectileWithPierce(p.EntityID, p.UID, true, w.ProjConfigID, p.Pos, p.Facing, w.ProjSpeed, w.Range, w.ProjRadius, dmg, w.SplashRadius, pierce)
		r.broadcastEntitySpawn([]*knight.EntityState{proj.toProto()})

	default: // FireSingle（支持狙击穿透、SMG 微散射、等离子穿透+溅射）
		angle := p.Facing
		if w.SpreadDeg > 0 && r.rng != nil {
			angle += (r.rng.Float32() - 0.5) * w.SpreadDeg
		}
		proj := r.createProjectileWithPierce(p.EntityID, p.UID, true, w.ProjConfigID, p.Pos, angle, w.ProjSpeed, w.Range, w.ProjRadius, dmg, w.SplashRadius, pierce)
		r.broadcastEntitySpawn([]*knight.EntityState{proj.toProto()})
	}
}

func (r *Room) tickPlayerBurst(p *PlayerEntity, dtSec float32) {
	if !p.Alive || p.BurstRemaining <= 0 {
		p.BurstRemaining = 0
		return
	}
	p.BurstTimer -= dtSec
	if p.BurstTimer > 0 {
		return
	}
	w := GetWeaponConfig(p.WeaponID)
	dmg := r.calcPlayerDamage(p, w.Damage)
	pierce := w.PierceCount
	if pierce < 1 {
		pierce = 1
	}
	angle := p.Facing
	if w.SpreadDeg > 0 && r.rng != nil {
		angle += (r.rng.Float32() - 0.5) * w.SpreadDeg
	}
	proj := r.createProjectileWithPierce(p.EntityID, p.UID, true, w.ProjConfigID, p.Pos, angle, w.ProjSpeed, w.Range, w.ProjRadius, dmg, w.SplashRadius, pierce)
	r.broadcastEntitySpawn([]*knight.EntityState{proj.toProto()})
	p.BurstRemaining--
	p.BurstTimer = w.BurstInterval
}

func (r *Room) createProjectile(ownerID uint32, ownerUID uint64, fromPlayer bool, cfgID uint32, origin Vec2, angle float32, speed, maxDist, radius float32, damage int32, aoeRadius float32) *ProjectileEntity {
	return r.createProjectileWithPierce(ownerID, ownerUID, fromPlayer, cfgID, origin, angle, speed, maxDist, radius, damage, aoeRadius, 1)
}

func (r *Room) createProjectileWithPierce(ownerID uint32, ownerUID uint64, fromPlayer bool, cfgID uint32, origin Vec2, angle float32, speed, maxDist, radius float32, damage int32, aoeRadius float32, pierce int) *ProjectileEntity {
	if pierce < 1 {
		pierce = 1
	}
	dir := degToDir(angle)
	spawnPos := Vec2{
		X: origin.X + dir.X*(radius+0.25),
		Y: origin.Y + dir.Y*(radius+0.25),
	}
	var hitSet map[uint32]struct{}
	if pierce > 1 {
		hitSet = make(map[uint32]struct{}, pierce)
	}
	proj := &ProjectileEntity{
		EntityID:      r.allocEntityID(),
		OwnerID:       ownerID,
		OwnerUID:      ownerUID,
		FromPlayer:    fromPlayer,
		ConfigID:      cfgID,
		Pos:           spawnPos,
		Vel:           Vec2{X: dir.X * speed, Y: dir.Y * speed},
		Facing:        angle,
		Damage:        damage,
		Radius:        radius,
		RemainingDist: maxDist,
		AOERadius:     aoeRadius,
		PierceLeft:    pierce,
		HitEntities:   hitSet,
	}
	r.projectiles = append(r.projectiles, proj)
	return proj
}

func (r *Room) tickProjectiles(dtSec float32) {
	if len(r.projectiles) == 0 {
		return
	}
	var despawnLifetime []uint32
	var despawnKilled []uint32

	kept := r.projectiles[:0]
	for _, proj := range r.projectiles {
		stepX := proj.Vel.X * dtSec
		stepY := proj.Vel.Y * dtSec
		proj.Pos.X += stepX
		proj.Pos.Y += stepY
		proj.RemainingDist -= float32(hypot(stepX, stepY))

		// 1. 碰墙检测
		if circleHitsAnyWall(proj.Pos, proj.Radius, r.mapDef) {
			if proj.AOERadius > 0 {
				r.triggerAOE(proj.OwnerID, proj.OwnerUID, proj.FromPlayer, proj.Pos, proj.AOERadius, proj.Damage)
			}
			despawnLifetime = append(despawnLifetime, proj.EntityID)
			continue
		}

		// 2. 命中实体检测（支持穿透）
		consumed := false
		if proj.FromPlayer {
			for _, e := range r.enemies {
				if !e.Alive {
					continue
				}
				if proj.HitEntities != nil {
					if _, already := proj.HitEntities[e.EntityID]; already {
						continue
					}
				}
				if circlesOverlap(proj.Pos, proj.Radius, e.Pos, e.Radius) {
					if proj.HitEntities != nil {
						proj.HitEntities[e.EntityID] = struct{}{}
					}
					if proj.AOERadius > 0 {
						r.triggerAOE(proj.OwnerID, proj.OwnerUID, true, proj.Pos, proj.AOERadius, proj.Damage)
					} else {
						r.damageEnemy(proj.OwnerID, proj.OwnerUID, e, proj.Damage, proj.Pos)
					}
					proj.PierceLeft--
					if proj.PierceLeft <= 0 {
						consumed = true
						break
					}
				}
			}
			if !consumed {
				for _, d := range r.destructibles {
					if !d.Alive {
						continue
					}
					if proj.HitEntities != nil {
						if _, already := proj.HitEntities[d.EntityID]; already {
							continue
						}
					}
					if circlesOverlap(proj.Pos, proj.Radius, d.Pos, d.Radius) {
						if proj.HitEntities != nil {
							proj.HitEntities[d.EntityID] = struct{}{}
						}
						if proj.AOERadius > 0 {
							r.triggerAOE(proj.OwnerID, proj.OwnerUID, true, proj.Pos, proj.AOERadius, proj.Damage)
						} else {
							r.damageDestructible(proj.OwnerID, d, proj.Damage, proj.Pos)
						}
						proj.PierceLeft--
						if proj.PierceLeft <= 0 {
							consumed = true
							break
						}
					}
				}
			}
		} else {
			for _, p := range r.players {
				if !p.Alive || p.InvulnTimer > 0 {
					continue
				}
				if circlesOverlap(proj.Pos, proj.Radius, p.Pos, r.playerRadius) {
					consumed = true
					r.damagePlayer(proj.OwnerID, p, proj.Damage, proj.Pos)
					break
				}
			}
		}

		if consumed {
			despawnKilled = append(despawnKilled, proj.EntityID)
			continue
		}

		// 3. 射程到期
		if proj.RemainingDist <= 0 {
			if proj.AOERadius > 0 {
				r.triggerAOE(proj.OwnerID, proj.OwnerUID, proj.FromPlayer, proj.Pos, proj.AOERadius, proj.Damage)
			}
			despawnLifetime = append(despawnLifetime, proj.EntityID)
			continue
		}

		kept = append(kept, proj)
	}
	clear(r.projectiles[len(kept):])
	r.projectiles = kept

	if len(despawnKilled) > 0 {
		r.broadcastEntityDespawn(despawnKilled, knight.DespawnReason_DESPAWN_KILLED)
	}
	if len(despawnLifetime) > 0 {
		r.broadcastEntityDespawn(despawnLifetime, knight.DespawnReason_DESPAWN_LIFETIME_END)
	}
}

func (r *Room) triggerAOE(attackerID uint32, attackerUID uint64, fromPlayer bool, center Vec2, radius float32, damage int32) {
	if fromPlayer {
		for _, e := range r.enemies {
			if !e.Alive {
				continue
			}
			if circlesOverlap(center, radius, e.Pos, e.Radius) {
				r.damageEnemy(attackerID, attackerUID, e, damage, e.Pos)
			}
		}
		for _, d := range r.destructibles {
			if !d.Alive {
				continue
			}
			if circlesOverlap(center, radius, d.Pos, d.Radius) {
				r.damageDestructible(attackerID, d, damage, d.Pos)
			}
		}
		return
	}
	for _, p := range r.players {
		if !p.Alive || p.InvulnTimer > 0 {
			continue
		}
		if circlesOverlap(center, radius, p.Pos, r.playerRadius) {
			r.damagePlayer(attackerID, p, damage, p.Pos)
		}
	}
}

func (r *Room) damageEnemy(attackerID uint32, attackerUID uint64, e *EnemyEntity, rawDamage int32, hitPos Vec2) {
	if !e.Alive || rawDamage <= 0 {
		return
	}
	dmg := rawDamage
	if e.ShieldTimer > 0 {
		dmg = (dmg + 1) / 2 // Boss 二阶段狂暴护盾 50% 减伤
	}
	actual := dmg
	if actual > e.HP {
		actual = e.HP
	}
	e.HP -= actual
	e.DamagedTimer = 0.15

	if attackerUID != 0 {
		if p, ok := r.byUID[attackerUID]; ok {
			p.DamageDealt += actual
		}
	}

	r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_DamageEvent{
		DamageEvent: &knight.DamageEvent{
			AttackerId: attackerID,
			TargetId:   e.EntityID,
			PosX:       hitPos.X,
			PosY:       hitPos.Y,
			NewHp:      e.HP,
			Damage:     actual,
		},
	}})

	if e.IsBoss && !e.Phase2 && e.HP > 0 && e.HP*2 <= e.MaxHP {
		e.Phase2 = true
		if e.ConfigID == BossConfigVoidArchmage {
			e.ShieldTimer = 3.0 // 虚空大法师半血触发二阶段狂暴护盾
		}
	}

	if e.HP <= 0 {
		e.HP = 0
		e.Alive = false
		if e.IsBoss {
			if attackerUID != 0 {
				if p, ok := r.byUID[attackerUID]; ok {
					p.Kills++
				}
			}
			for _, pl := range r.players {
				if pl.Alive {
					pl.BossKills++
				}
			}
		} else if attackerUID != 0 {
			if p, ok := r.byUID[attackerUID]; ok {
				p.Kills++
				if e.IsElite || e.ConfigID == EnemyConfigElite {
					p.EliteKills++
				} else {
					p.NormalKills++
				}
			}
		}
		r.broadcastEntityDespawn([]uint32{e.EntityID}, knight.DespawnReason_DESPAWN_KILLED)
		if !e.IsBoss {
			r.dropResourcesForEnemy(e)
			r.maybeDropPickup(e.Pos, e.IsElite)
		}
	}
}

func (r *Room) damagePlayer(attackerID uint32, p *PlayerEntity, rawDamage int32, hitPos Vec2) {
	if !p.Alive || p.InvulnTimer > 0 || rawDamage <= 0 {
		return
	}
	dmg := rawDamage
	if p.ShieldTimer > 0 {
		dmg = (dmg + 1) / 2 // 50% 减伤（向上取整，至少 1）
	}

	// 任何有效受击重置脱战回盾计时器
	p.ShieldRegenDelayTimer = p.ShieldRegenDelay
	p.ShieldRegenTickTimer = 0

	var shieldAbsorbed int32
	var hpDmg int32
	if p.Shield > 0 {
		if dmg <= p.Shield {
			shieldAbsorbed = dmg
			p.Shield -= dmg
		} else {
			shieldAbsorbed = p.Shield
			overflow := dmg - p.Shield
			p.Shield = 0
			if !p.ShieldOverflowProtection {
				hpDmg = overflow
			}
		}
	} else {
		hpDmg = dmg
	}

	actualHP := hpDmg
	if actualHP > p.HP {
		actualHP = p.HP
	}
	p.HP -= actualHP
	p.DamageTaken += shieldAbsorbed + actualHP
	p.DamagedTimer = 0.2

	r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_DamageEvent{
		DamageEvent: &knight.DamageEvent{
			AttackerId:     attackerID,
			TargetId:       p.EntityID,
			PosX:           hitPos.X,
			PosY:           hitPos.Y,
			NewHp:          p.HP,
			Damage:         actualHP,
			IsCrit:         false,
			ShieldAbsorbed: shieldAbsorbed,
		},
	}})

	if p.HP <= 0 {
		p.HP = 0
		p.Alive = false
		p.AnimState = knight.EntityAnimState_ANIM_DEAD
		p.BurstRemaining = 0
		r.broadcastEntityDespawn([]uint32{p.EntityID}, knight.DespawnReason_DESPAWN_KILLED)
	}
}

func (r *Room) maybeDropPickup(pos Vec2, fromElite bool) {
	if r.rng == nil {
		return
	}
	dropChance := 0.40
	if r.mapDef.Role == RoleElite || fromElite {
		dropChance = 0.75
	}
	if r.rng.Float64() > dropChance {
		return
	}
	var cfgID uint32
	if (r.mapDef.Role == RoleElite || fromElite) && r.rng.IntN(10) < 4 {
		// 精英怪/精英房 40% 概率掉落武器箱（101..107）
		weaponID := weaponOrder[r.rng.IntN(len(weaponOrder))]
		cfgID = PickupConfigWeaponBase + weaponID
	} else {
		cfgID = PickupConfigHealth
		roll := r.rng.IntN(10)
		if roll >= 8 {
			cfgID = PickupConfigAtkBuff
		} else if roll >= 6 {
			cfgID = PickupConfigShield
		}
	}
	pk := &PickupEntity{
		EntityID: r.allocEntityID(),
		ConfigID: cfgID,
		Pos:      resolveCollisions(pos, 0.35, r.mapDef),
	}
	r.pickups = append(r.pickups, pk)
	r.broadcastEntitySpawn([]*knight.EntityState{pk.toProto()})
}

func (r *Room) dropResourcesForEnemy(e *EnemyEntity) {
	if e == nil || e.IsBoss {
		return
	}
	var cfgIDs []uint32
	scatterRadius := float32(0.55)
	switch {
	case e.IsElite || e.ConfigID == EnemyConfigElite:
		cfgIDs = []uint32{
			PickupConfigLargeGold,
			PickupConfigEnergyOrb, PickupConfigEnergyOrb,
		}
		scatterRadius = 0.65
	default:
		cfgIDs = []uint32{
			PickupConfigSmallGold,
			PickupConfigEnergyOrb,
		}
	}

	baseAngle := 0.0
	if r.rng != nil {
		baseAngle = r.rng.Float64() * 2 * math.Pi
	}
	spawned := make([]*knight.EntityState, 0, len(cfgIDs))
	n := len(cfgIDs)
	for i, cfgID := range cfgIDs {
		angle := baseAngle + 2*math.Pi*float64(i)/float64(n)
		dist := scatterRadius
		if r.rng != nil {
			dist *= 0.8 + 0.4*r.rng.Float32()
		}
		pos := Vec2{
			X: e.Pos.X + float32(math.Cos(angle))*dist,
			Y: e.Pos.Y + float32(math.Sin(angle))*dist,
		}
		pk := &PickupEntity{
			EntityID: r.allocEntityID(),
			ConfigID: cfgID,
			Pos:      resolveCollisions(pos, 0.35, r.mapDef),
		}
		r.pickups = append(r.pickups, pk)
		spawned = append(spawned, pk.toProto())
	}
	r.broadcastEntitySpawn(spawned)
}

// stepPickups 每 Tick 驱动自动吸附资源（11=小金币 / 12=大金币 / 13=能量球）：
// 寻找 <= ResourceMagnetRadius 内最近存活玩家并以 ResourceMagnetSpeed 飞向该玩家；
// 距离 <= ResourceCollectRadius 时立即结算入账、广播 ItemPicked 与 EntityDespawn(DESPAWN_CONSUMED)。
func (r *Room) stepPickups(dtSec float32) {
	if len(r.pickups) == 0 {
		return
	}
	magnetRadiusSq := ResourceMagnetRadius * ResourceMagnetRadius
	var consumedIDs []uint32

	kept := r.pickups[:0]
	for _, pk := range r.pickups {
		if !IsAutoMagnetPickup(pk.ConfigID) {
			kept = append(kept, pk)
			continue
		}

		var target *PlayerEntity
		bestD2 := magnetRadiusSq
		for _, p := range r.players {
			if !p.Alive {
				continue
			}
			if pk.ConfigID == PickupConfigEnergyOrb && p.Energy >= p.MaxEnergy {
				continue
			}
			d2 := distSq(pk.Pos, p.Pos)
			if d2 <= bestD2 {
				bestD2 = d2
				target = p
			}
		}
		if target == nil {
			kept = append(kept, pk)
			continue
		}

		d := float32(math.Sqrt(float64(bestD2)))
		if d > ResourceCollectRadius {
			step := ResourceMagnetSpeed * dtSec
			if step >= d {
				pk.Pos = target.Pos
				d = 0
			} else {
				pk.Pos.X += (target.Pos.X - pk.Pos.X) / d * step
				pk.Pos.Y += (target.Pos.Y - pk.Pos.Y) / d * step
				d -= step
			}
		}

		if d <= ResourceCollectRadius {
			var goldGained uint32
			var restoredEnergy int32
			switch pk.ConfigID {
			case PickupConfigSmallGold:
				goldGained = PickupSmallGoldAmount
				if r.sharedResourceDrop {
					for _, pl := range r.players {
						if pl.Alive {
							pl.AddGold(goldGained)
						}
					}
				} else {
					target.AddGold(goldGained)
				}
			case PickupConfigLargeGold:
				goldGained = PickupLargeGoldAmount
				if r.sharedResourceDrop {
					for _, pl := range r.players {
						if pl.Alive {
							pl.AddGold(goldGained)
						}
					}
				} else {
					target.AddGold(goldGained)
				}
			case PickupConfigEnergyOrb:
				restoredEnergy = target.RestoreEnergy(PickupEnergyOrbAmount)
			}
			r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_ItemPicked{
				ItemPicked: &knight.ItemPicked{
					ItemEntityId:   pk.EntityID,
					Uid:            target.UID,
					ItemConfigId:   pk.ConfigID,
					RestoredEnergy: restoredEnergy,
					GoldGained:     goldGained,
				},
			}})
			consumedIDs = append(consumedIDs, pk.EntityID)
			continue
		}

		kept = append(kept, pk)
	}
	clear(r.pickups[len(kept):])
	r.pickups = kept

	if len(consumedIDs) > 0 {
		r.broadcastEntityDespawn(consumedIDs, knight.DespawnReason_DESPAWN_CONSUMED)
	}
}

// trySwapWeapon 处理 BTN_SWAP_WEAPON 上升沿：副槽非空时互换主/副武器并清空连发状态。
func (r *Room) trySwapWeapon(p *PlayerEntity) {
	if !p.Alive || p.SecondaryWeaponID == 0 {
		return
	}
	p.WeaponID, p.SecondaryWeaponID = p.SecondaryWeaponID, p.WeaponID
	p.BurstRemaining = 0
	p.BurstTimer = 0
}

// canPlayerConsumePickup 判断玩家当前是否可以手动消费指定地面道具：
// 跳过自动吸附资源(11/12/13)、满血生命药水、满蓝能量药水，以及与当前主/副槽相同的武器箱。
func canPlayerConsumePickup(p *PlayerEntity, pk *PickupEntity) bool {
	if pk == nil {
		return false
	}
	return canPlayerApplyItem(p, pk.ConfigID)
}

// tryPickupInteract 玩家触发 BTN_INTERACT 边沿时，在半径 <= PickupInteractRadius 内
// 综合查找最近的合法地面手动道具或可购买商店展台（先买先得、跳过满血/满蓝浪费与金币不足展台）。
func (r *Room) tryPickupInteract(p *PlayerEntity) {
	if !p.Alive || (len(r.pickups) == 0 && len(r.shopStands) == 0) {
		return
	}
	bestPickupIdx := -1
	bestShopIdx := -1
	bestDistSq := PickupInteractRadius * PickupInteractRadius

	for i, pk := range r.pickups {
		if !canPlayerConsumePickup(p, pk) {
			continue
		}
		d2 := distSq(p.Pos, pk.Pos)
		if d2 <= bestDistSq {
			bestDistSq = d2
			bestPickupIdx = i
			bestShopIdx = -1
		}
	}
	for i, stand := range r.shopStands {
		if !canPlayerBuyShopStand(p, stand) {
			continue
		}
		d2 := distSq(p.Pos, stand.Pos)
		if d2 <= bestDistSq {
			bestDistSq = d2
			bestShopIdx = i
			bestPickupIdx = -1
		}
	}

	if bestShopIdx >= 0 {
		stand := r.shopStands[bestShopIdx]
		if !p.SpendGold(stand.Price) {
			return
		}
		stand.Sold = true
		copy(r.shopStands[bestShopIdx:], r.shopStands[bestShopIdx+1:])
		r.shopStands[len(r.shopStands)-1] = nil
		r.shopStands = r.shopStands[:len(r.shopStands)-1]

		healed, restoredEnergy, newWeaponID, droppedWeaponID := applyItemEffect(p, stand.ItemConfigID)
		r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_ItemPicked{
			ItemPicked: &knight.ItemPicked{
				ItemEntityId:   stand.EntityID,
				Uid:            p.UID,
				HealedHp:       healed,
				ItemConfigId:   stand.ItemConfigID,
				NewWeaponId:    newWeaponID,
				RestoredEnergy: restoredEnergy,
			},
		}})
		r.broadcastEntityDespawn([]uint32{stand.EntityID}, knight.DespawnReason_DESPAWN_CONSUMED)

		if droppedWeaponID != 0 && IsValidWeaponID(droppedWeaponID) {
			dropped := &PickupEntity{
				EntityID: r.allocEntityID(),
				ConfigID: PickupConfigWeaponBase + droppedWeaponID,
				Pos:      resolveCollisions(p.Pos, 0.35, r.mapDef),
			}
			r.pickups = append(r.pickups, dropped)
			r.broadcastEntitySpawn([]*knight.EntityState{dropped.toProto()})
		}
		return
	}

	if bestPickupIdx < 0 {
		return
	}
	pk := r.pickups[bestPickupIdx]
	copy(r.pickups[bestPickupIdx:], r.pickups[bestPickupIdx+1:])
	r.pickups[len(r.pickups)-1] = nil
	r.pickups = r.pickups[:len(r.pickups)-1]

	healed, restoredEnergy, newWeaponID, droppedWeaponID := applyItemEffect(p, pk.ConfigID)

	r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_ItemPicked{
		ItemPicked: &knight.ItemPicked{
			ItemEntityId:   pk.EntityID,
			Uid:            p.UID,
			HealedHp:       healed,
			ItemConfigId:   pk.ConfigID,
			NewWeaponId:    newWeaponID,
			RestoredEnergy: restoredEnergy,
		},
	}})
	r.broadcastEntityDespawn([]uint32{pk.EntityID}, knight.DespawnReason_DESPAWN_CONSUMED)

	if droppedWeaponID != 0 && IsValidWeaponID(droppedWeaponID) {
		dropped := &PickupEntity{
			EntityID: r.allocEntityID(),
			ConfigID: PickupConfigWeaponBase + droppedWeaponID,
			Pos:      resolveCollisions(p.Pos, 0.35, r.mapDef),
		}
		r.pickups = append(r.pickups, dropped)
		r.broadcastEntitySpawn([]*knight.EntityState{dropped.toProto()})
	}
}

func hypot(x, y float32) float64 {
	return math.Hypot(float64(x), float64(y))
}
