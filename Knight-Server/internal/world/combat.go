package world

import (
	"math"

	knight "knight-server/protogen"
)

// EntityState.status_flags 位掩码（对齐 M3/M4 跨端契约）。
const (
	StatusFlagInvuln     uint32 = 1 << 0 // 无敌/冲刺帧
	StatusFlagShield     uint32 = 1 << 1 // 护盾减伤（50%）
	StatusFlagAtkBuff    uint32 = 1 << 2 // 保留位（原攻击增益道具已移除）
	StatusFlagBossPhase2 uint32 = 1 << 3 // Boss 二阶段狂暴
	StatusFlagElite      uint32 = 1 << 4 // 精英词条强化（16）
)

// 实体逻辑识别 config_id 常量（按 EntityType 分域，仅作查表主键，数值全部来自 Luban 表）。
const (
	ProjConfigRifle       uint32 = 1
	ProjConfigShotgun     uint32 = 2
	ProjConfigBurst       uint32 = 3
	ProjConfigGrenade     uint32 = 4
	ProjConfigSniper      uint32 = 5
	ProjConfigSMG         uint32 = 6
	ProjConfigPlasma      uint32 = 7
	ProjConfigEnemy       uint32 = 11
	ProjConfigBoss        uint32 = 12
	ProjConfigEnemySniper uint32 = 13

	PickupConfigSmallHealth   uint32 = 1  // 小生命药水（+30 HP）
	PickupConfigHealth        uint32 = 1  // 兼容别名（同 SmallHealth）
	PickupConfigLargeHealth   uint32 = 2  // 大生命药水（+70 HP）
	PickupConfigSmallEnergy   uint32 = 3  // 小能量药水（+60 能量）
	PickupConfigLargeEnergy   uint32 = 4  // 大能量药水（+150 能量）
	PickupConfigRestorePotion uint32 = 5  // 复原药水（+40 HP & +80 能量）
	PickupConfigSmallGold     uint32 = 11 // 小金币（自动吸附）
	PickupConfigLargeGold     uint32 = 12 // 大金币（自动吸附）
	PickupConfigEnergyOrb     uint32 = 13 // 能量球（自动吸附）
	PickupConfigRewardChest   uint32 = 31 // 奖励宝箱（清怪生成，交互开启）
	PickupConfigWeaponChest   uint32 = 32 // 武器宝箱（宝箱房生成，交互必出随机武器）
)

// IsAutoMagnetPickup 依据当前生效配置快照判断是否为自动吸附资源掉落。
func IsAutoMagnetPickup(configID uint32) bool {
	if defaultConfigRegistry != nil {
		if snap := defaultConfigRegistry.Current(); snap != nil {
			return snap.IsAutoMagnetPickup(configID)
		}
	}
	item, ok := itemConfigs[configID]
	return ok && item.AutoMagnet
}

// FireMode 武器弹道模式。
type FireMode uint8

const (
	FireSingle FireMode = iota
	FireSpread
	FireBurst
	FireAOE
)

// WeaponConfig 权威武器数值配置（由 Luban tbweaponconfig.json 驱动，兼作 /api/v1/catalog JSON 契约）。
type WeaponConfig struct {
	ID                uint32   `json:"id"`
	Name              string   `json:"name"`
	DisplayName       string   `json:"display_name"`
	Description       string   `json:"description"`
	Mode              FireMode `json:"-"`
	Rarity            int32    `json:"rarity"`
	ShopPrice         uint32   `json:"shop_price"`
	CooldownSec       float32  `json:"cooldown_sec"`
	Damage            int32    `json:"damage"`
	ProjSpeed         float32  `json:"projectile_speed"`
	Range             float32  `json:"range"`
	ProjRadius        float32  `json:"-"`
	ProjConfigID      uint32   `json:"-"`
	PelletCount       int      `json:"pellets"`       // 散射/连发弹丸数
	SpreadDeg         float32  `json:"spread_deg"`    // 散射总夹角（度）
	BurstCount        int      `json:"-"`             // 连发弹数
	BurstInterval     float32  `json:"-"`             // 连发间隔（秒）
	PierceCount       int      `json:"pierce_count"`  // 可穿透目标数（默认 1）
	SplashRadius      float32  `json:"splash_radius"` // 爆炸/溅射半径（>0 时命中/终点触发范围伤害）
	EnergyCost        int32    `json:"energy_cost"`   // 单次开火消耗能量（0 表示无耗蓝）
	MuzzleOffsetTiles float32  `json:"-"`             // 枪口额外生成偏移（世界单位）
}

// GetWeaponConfig 按 weapon_id 查找武器配置（读取当前生效配置快照），未知时回退全局默认武器。
func GetWeaponConfig(id uint32) WeaponConfig {
	if defaultConfigRegistry != nil {
		if snap := defaultConfigRegistry.Current(); snap != nil {
			return snap.WeaponOrDefault(id)
		}
	}
	if w, ok := builtinWeapons[id]; ok {
		return w
	}
	return builtinWeapons[globalCfg.DefaultWeaponID]
}

// IsValidWeaponID 判断武器 ID 是否在当前配置有效范围内。
func IsValidWeaponID(id uint32) bool {
	if defaultConfigRegistry != nil {
		if snap := defaultConfigRegistry.Current(); snap != nil {
			return snap.HasWeapon(id)
		}
	}
	_, ok := builtinWeapons[id]
	return ok
}

// AllWeapons 按 ID 升序返回全部内置武器配置（读取当前生效配置快照）。
func AllWeapons() []WeaponConfig {
	if defaultConfigRegistry != nil {
		if snap := defaultConfigRegistry.Current(); snap != nil {
			return snap.AllWeapons()
		}
	}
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
	EntityID    uint32
	ConfigID    uint32
	Pos         Vec2
	MagnetSpeed float32
	Magnetizing bool
	SpawnTick   uint32 // 动态生成该拾取物的服务端 tickNum（0 表示房间初始/回溯恢复道具）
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
	state := knight.EntityAnimState_ANIM_IDLE
	if pk.Magnetizing {
		state = knight.EntityAnimState_ANIM_MOVING
	}
	return &knight.EntityState{
		EntityId: pk.EntityID,
		Type:     knight.EntityType_ENTITY_PICKUP,
		PosX:     pk.Pos.X,
		PosY:     pk.Pos.Y,
		Facing:   0,
		State:    state,
		Hp:       1,
		MaxHp:    1,
		ConfigId: pk.ConfigID,
	}
}

func (r *Room) calcPlayerDamage(p *PlayerEntity, base int32) int32 {
	return ScaleDamage(base, p.DamageScale)
}

// tryFireWeapon 玩家按住 BTN_ATTACK 时校验冷却与能量，并按武器模式发射弹道。
func (r *Room) tryFireWeapon(p *PlayerEntity) {
	if !p.Alive || p.WeaponCD > 0 {
		return
	}
	w := r.weaponConfig(p.WeaponID)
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
	w := r.weaponConfig(p.WeaponID)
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

// projectileWallRadiusMax 子弹碰墙判定使用的紧凑半径上限（约 2px），
// 与敌人/可破坏物命中判定（完整 proj.Radius，利于手感）解耦，避免子弹视觉上尚未触墙就提前被墙吞噬。
const projectileWallRadiusMax float32 = 0.06

func projectileWallRadius(projRadius float32) float32 {
	if projRadius <= 0 {
		return 0
	}
	if projRadius > projectileWallRadiusMax {
		return projectileWallRadiusMax
	}
	return projRadius
}

func (r *Room) createProjectileWithPierce(ownerID uint32, ownerUID uint64, fromPlayer bool, cfgID uint32, origin Vec2, angle float32, speed, maxDist, radius float32, damage int32, aoeRadius float32, pierce int) *ProjectileEntity {
	if pierce < 1 {
		pierce = 1
	}
	dir := degToDir(angle)
	muzzleExtra := r.weaponConfig(globalCfg.DefaultWeaponID).MuzzleOffsetTiles
	if w, ok := r.weaponConfigLookup(cfgID); ok && w.MuzzleOffsetTiles > 0 {
		muzzleExtra = w.MuzzleOffsetTiles
	}
	spawnPos := Vec2{
		X: origin.X + dir.X*(radius+muzzleExtra),
		Y: origin.Y + dir.Y*(radius+muzzleExtra),
	}
	// 贴墙开火时将生成点限制在墙体表面，避免枪口直接穿进薄墙背面。
	if wallHitPos, hitWall := sweepCircleAgainstWalls(origin, spawnPos, projectileWallRadius(radius), r.geom); hitWall {
		spawnPos = wallHitPos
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
		prevPos := proj.Pos
		stepX := proj.Vel.X * dtSec
		stepY := proj.Vel.Y * dtSec
		nextPos := Vec2{X: prevPos.X + stepX, Y: prevPos.Y + stepY}
		proj.RemainingDist -= float32(hypot(stepX, stepY))

		// 1. 扫掠碰墙检测（紧凑半径 + 线段求交，防止高速弹穿墙与提前碰墙）
		wallR := projectileWallRadius(proj.Radius)
		if wallHitPos, hitWall := sweepCircleAgainstWalls(prevPos, nextPos, wallR, r.geom); hitWall {
			proj.Pos = wallHitPos
			if proj.AOERadius > 0 {
				r.triggerAOE(proj.OwnerID, proj.OwnerUID, proj.FromPlayer, proj.Pos, proj.AOERadius, proj.Damage)
			}
			despawnLifetime = append(despawnLifetime, proj.EntityID)
			continue
		}
		proj.Pos = nextPos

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

func applyShieldReduction(rawDamage int32) int32 {
	remain := 1.0 - float64(globalCfg.ShieldDamageReduction)
	if remain < 0 {
		remain = 0
	}
	dmg := int32(math.Ceil(float64(rawDamage) * remain))
	if dmg < 1 && rawDamage > 0 {
		dmg = 1
	}
	return dmg
}

func (r *Room) damageEnemy(attackerID uint32, attackerUID uint64, e *EnemyEntity, rawDamage int32, hitPos Vec2) {
	if !e.Alive || rawDamage <= 0 {
		return
	}
	dmg := rawDamage
	if e.ShieldTimer > 0 {
		dmg = applyShieldReduction(dmg)
	}
	actual := dmg
	if actual > e.HP {
		actual = e.HP
	}
	e.HP -= actual
	e.DamagedTimer = globalCfg.EnemyHitFlashSec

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

	if e.IsBoss && !e.Phase2 && e.HP > 0 {
		cfg := r.enemyConfig(e.ConfigID, true)
		if cfg.Phase2HPRatio > 0 && float32(e.HP) <= float32(e.MaxHP)*cfg.Phase2HPRatio {
			e.Phase2 = true
			if cfg.Phase2ShieldDurationSec > 0 {
				e.ShieldTimer = cfg.Phase2ShieldDurationSec
			}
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
		if e.IsBoss {
			r.dropLootForBoss(e)
		} else {
			r.dropResourcesForEnemy(e)
		}
	}
}

func (r *Room) damagePlayer(attackerID uint32, p *PlayerEntity, rawDamage int32, hitPos Vec2) {
	if !p.Alive || p.InvulnTimer > 0 || rawDamage <= 0 {
		return
	}
	dmg := rawDamage
	if p.ShieldTimer > 0 {
		dmg = applyShieldReduction(dmg)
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
	p.DamagedTimer = globalCfg.PlayerHitFlashSec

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

func (r *Room) rollIntRange(minVal, maxVal int) int {
	if maxVal <= minVal || r.rng == nil {
		return minVal
	}
	return minVal + r.rng.IntN(maxVal-minVal+1)
}

func (r *Room) rollHealthOrEnergy(healthID, energyID uint32) uint32 {
	g := globalCfg
	totalWeight := g.PickupWeightHealth + g.PickupWeightEnergy
	if totalWeight <= 0 || r.rng == nil {
		return healthID
	}
	if r.rng.IntN(totalWeight) < g.PickupWeightHealth {
		return healthID
	}
	return energyID
}

func (r *Room) spawnScatteredPickups(origin Vec2, cfgIDs []uint32, scatterRadius float32) {
	if len(cfgIDs) == 0 {
		return
	}
	g := globalCfg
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
			X: origin.X + float32(math.Cos(angle))*dist,
			Y: origin.Y + float32(math.Sin(angle))*dist,
		}
		pk := &PickupEntity{
			EntityID:  r.allocEntityID(),
			ConfigID:  cfgID,
			Pos:       resolveCollisions(pos, g.PickupPlacementRadius, r.geom),
			SpawnTick: r.tickNum,
		}
		r.pickups = append(r.pickups, pk)
		spawned = append(spawned, pk.toProto())
	}
	r.broadcastEntitySpawn(spawned)
}

// dropResourcesForEnemy 怪物击杀独立低概率掉能量球/金币（不再直掉药水或武器）。
func (r *Room) dropResourcesForEnemy(e *EnemyEntity) {
	if e == nil || e.IsBoss || r.rng == nil {
		return
	}
	g := globalCfg
	var cfgIDs []uint32
	scatterRadius := g.EnemyDropScatterNormal
	if e.IsElite || e.ConfigID == EnemyConfigElite {
		if r.rng.Float64() < g.EliteEnemyEnergyDropChance {
			orbCount := r.rollIntRange(g.EliteEnemyEnergyOrbMin, g.EliteEnemyEnergyOrbMax)
			for i := 0; i < orbCount; i++ {
				cfgIDs = append(cfgIDs, PickupConfigEnergyOrb)
			}
		}
		if r.rng.Float64() < g.EliteEnemyGoldDropChance {
			cfgIDs = append(cfgIDs, PickupConfigLargeGold)
		}
		scatterRadius = g.EnemyDropScatterElite
	} else {
		if r.rng.Float64() < g.NormalEnemyEnergyDropChance {
			orbCount := r.rollIntRange(g.NormalEnemyEnergyOrbMin, g.NormalEnemyEnergyOrbMax)
			for i := 0; i < orbCount; i++ {
				cfgIDs = append(cfgIDs, PickupConfigEnergyOrb)
			}
		}
		if r.rng.Float64() < g.NormalEnemyGoldDropChance {
			cfgIDs = append(cfgIDs, PickupConfigSmallGold)
		}
	}
	if len(cfgIDs) == 0 {
		return
	}
	r.spawnScatteredPickups(e.Pos, cfgIDs, scatterRadius)
}

// safeChestSpawnPos 为清房奖励宝箱挑选不与生效墙体重叠的安全中心坐标（布局未指定 reward_chest 时的兜底）。
func safeChestSpawnPos(m CollisionGeom) Vec2 {
	cx, cy := m.Width/2, m.Height/2
	r := globalCfg.PickupPlacementRadius
	clearRadius := r + 0.25
	candidates := []Vec2{
		{X: cx, Y: cy},
		{X: cx, Y: cy + 2.2},
		{X: cx, Y: cy - 2.2},
		{X: cx - 2.5, Y: cy},
		{X: cx + 2.5, Y: cy},
		{X: cx - 2.5, Y: cy + 2.2},
		{X: cx + 2.5, Y: cy - 2.2},
	}
	for _, c := range candidates {
		if !circleHitsAnyWall(c, clearRadius, m) {
			return resolveCollisions(c, r, m)
		}
	}
	for _, c := range candidates {
		if !circleHitsAnyWall(c, r, m) {
			return resolveCollisions(c, r, m)
		}
	}
	return resolveCollisions(Vec2{X: cx, Y: cy}, r, m)
}

// rewardChestSpawnPos 清房宝箱坐标：优先布局 reward_chest 点位，缺省走 safeChestSpawnPos 兜底。
func (r *Room) rewardChestSpawnPos() Vec2 {
	if r.mapDef.RewardChest != nil {
		return resolveCollisions(*r.mapDef.RewardChest, globalCfg.PickupPlacementRadius, r.geom)
	}
	return safeChestSpawnPos(r.geom)
}

// spawnRoomClearRewardChest 战斗房首次清怪后在安全坐标生成 1 个奖励宝箱（31）并广播 EntitySpawn。
func (r *Room) spawnRoomClearRewardChest() *PickupEntity {
	pk := &PickupEntity{
		EntityID: r.allocEntityID(),
		ConfigID: PickupConfigRewardChest,
		Pos:      r.rewardChestSpawnPos(),
	}
	r.pickups = append(r.pickups, pk)
	r.broadcastEntitySpawn([]*knight.EntityState{pk.toProto()})
	return pk
}

// spawnChestLoot 在宝箱开启位置以 ChestLootScatterRadius 四散生成对应战利品。
func (r *Room) spawnChestLoot(origin Vec2, effectType int32) {
	g := globalCfg
	var cfgIDs []uint32
	switch effectType {
	case ItemEffectWeaponChest:
		wID := r.pickRandomUnownedWeaponID(r.rng)
		cfgIDs = append(cfgIDs, PickupConfigWeaponBase+wID)
	case ItemEffectRewardChest:
		totalWeight := g.RewardChestWeightResource + g.RewardChestWeightPotion + g.RewardChestWeightWeapon
		roll := 0
		if totalWeight > 0 && r.rng != nil {
			roll = r.rng.IntN(totalWeight)
		}
		isEliteRoom := r.mapDef.Role == RoleElite
		switch {
		case roll < g.RewardChestWeightResource:
			energyCount := r.rollIntRange(g.RewardChestEnergyMin, g.RewardChestEnergyMax)
			for i := 0; i < energyCount; i++ {
				cfgIDs = append(cfgIDs, PickupConfigEnergyOrb)
			}
			goldCount := r.rollIntRange(g.RewardChestGoldMin, g.RewardChestGoldMax)
			for i := 0; i < goldCount; i++ {
				cfgIDs = append(cfgIDs, PickupConfigSmallGold)
			}
			if isEliteRoom {
				cfgIDs = append(cfgIDs, PickupConfigLargeGold)
			}
		case roll < g.RewardChestWeightResource+g.RewardChestWeightPotion:
			if isEliteRoom {
				cfgIDs = append(cfgIDs, r.rollHealthOrEnergy(PickupConfigLargeHealth, PickupConfigLargeEnergy))
			} else {
				cfgIDs = append(cfgIDs, r.rollHealthOrEnergy(PickupConfigSmallHealth, PickupConfigSmallEnergy))
			}
			cfgIDs = append(cfgIDs, PickupConfigEnergyOrb, PickupConfigEnergyOrb, PickupConfigSmallGold)
		default:
			wID := r.pickRandomUnownedWeaponID(r.rng)
			cfgIDs = append(cfgIDs, PickupConfigWeaponBase+wID, PickupConfigEnergyOrb, PickupConfigEnergyOrb)
		}
	default:
		return
	}
	r.spawnScatteredPickups(origin, cfgIDs, g.ChestLootScatterRadius)
}

// dropLootForBoss Boss 击杀必掉：大金币 + 能量球 + 1 瓶大药水/复原药水 + 1 个武器箱。
func (r *Room) dropLootForBoss(e *EnemyEntity) {
	if e == nil || !e.IsBoss {
		return
	}
	g := globalCfg
	cfgIDs := make([]uint32, 0, g.BossLargeGoldCount+g.BossEnergyOrbCount+2)
	for i := 0; i < g.BossLargeGoldCount; i++ {
		cfgIDs = append(cfgIDs, PickupConfigLargeGold)
	}
	for i := 0; i < g.BossEnergyOrbCount; i++ {
		cfgIDs = append(cfgIDs, PickupConfigEnergyOrb)
	}
	var potionID uint32
	if r.rng != nil && r.rng.Float64() < g.BossRestorePotionChance {
		potionID = PickupConfigRestorePotion
	} else {
		potionID = r.rollHealthOrEnergy(PickupConfigLargeHealth, PickupConfigLargeEnergy)
	}
	cfgIDs = append(cfgIDs, potionID)

	wOrder := weaponOrder
	if r.cfgSnap != nil && len(r.cfgSnap.WeaponOrder) > 0 {
		wOrder = r.cfgSnap.WeaponOrder
	}
	if len(wOrder) > 0 {
		weaponID := wOrder[0]
		if r.rng != nil {
			weaponID = wOrder[r.rng.IntN(len(wOrder))]
		}
		cfgIDs = append(cfgIDs, PickupConfigWeaponBase+weaponID)
	}
	r.spawnScatteredPickups(e.Pos, cfgIDs, g.EnemyDropScatterElite)
}

// stepPickups 每 Tick 驱动自动吸附资源（11=小金币 / 12=大金币 / 13=能量球）：
// 寻找 <= ResourceMagnetRadius 内最近存活玩家（能量球跳过满蓝玩家），
// 以 ResourceMagnetStartSpeed 起步按 ResourceMagnetAccel 加速至上限 ResourceMagnetSpeed 飞向目标；
// 距离 <= ResourceCollectRadius 时立即结算入账、广播 ItemPicked 与 EntityDespawn(DESPAWN_CONSUMED)。
func (r *Room) stepPickups(dtSec float32) {
	if len(r.pickups) == 0 {
		return
	}
	magnetRadiusSq := ResourceMagnetRadius * ResourceMagnetRadius
	var consumedIDs []uint32

	kept := r.pickups[:0]
	for _, pk := range r.pickups {
		if pk == nil {
			continue
		}
		item, ok := r.itemConfig(pk.ConfigID)
		if !ok || !item.AutoMagnet {
			kept = append(kept, pk)
			continue
		}

		var target *PlayerEntity
		bestD2 := magnetRadiusSq
		for _, p := range r.players {
			if !p.Alive {
				continue
			}
			if item.EffectType == ItemEffectEnergy && p.Energy >= p.MaxEnergy {
				continue
			}
			d2 := distSq(pk.Pos, p.Pos)
			if d2 <= bestD2 {
				bestD2 = d2
				target = p
			}
		}
		if target == nil {
			pk.Magnetizing = false
			pk.MagnetSpeed = 0
			kept = append(kept, pk)
			continue
		}

		if !pk.Magnetizing {
			pk.MagnetSpeed = globalCfg.ResourceMagnetStartSpeed
			pk.Magnetizing = true
		} else {
			pk.MagnetSpeed += globalCfg.ResourceMagnetAccel * dtSec
			if pk.MagnetSpeed > ResourceMagnetSpeed {
				pk.MagnetSpeed = ResourceMagnetSpeed
			}
		}

		d := float32(math.Sqrt(float64(bestD2)))
		if d > ResourceCollectRadius {
			step := pk.MagnetSpeed * dtSec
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
			switch item.EffectType {
			case ItemEffectGold:
				goldGained = uint32(item.EffectValue)
				if r.sharedResourceDrop {
					for _, pl := range r.players {
						if pl.Alive {
							pl.AddGold(goldGained)
						}
					}
				} else {
					target.AddGold(goldGained)
				}
			case ItemEffectEnergy:
				restoredEnergy = target.RestoreEnergy(item.EffectValue)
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

// tryPickupInteract 玩家触发 BTN_INTERACT 边沿时，在半径 <= PickupInteractRadius 内：
//   - 对未售罄商店展台先锁定距离最近的展台（与客户端 GroundPromptTracker 展示气泡严格一致）；
//     若该展台比所有合法地面免费道具更近（或无合法地面道具），则校验购买，被拒时直接单播 PickupRejected 返回，
//     绝不跨过最近展台去误购更远的另一商店展台；
//   - 对地面免费手动道具保留“优先消费最近合法道具”的便利性；
//   - 若无合法可消费目标且无更近商店展台，则对最近被拒手动道具单播 PickupRejected。
func (r *Room) tryPickupInteract(p *PlayerEntity) {
	if !p.Alive || (len(r.pickups) == 0 && len(r.shopStands) == 0) {
		return
	}
	maxDistSq := PickupInteractRadius * PickupInteractRadius
	bestPickupIdx := -1
	bestPickupDistSq := maxDistSq

	var bestRejEntityID uint32
	var bestRejItemConfigID uint32
	bestRejReason := knight.PickupRejectReason_PICKUP_REJECT_NONE
	bestRejDistSq := maxDistSq

	for i, pk := range r.pickups {
		if pk == nil {
			continue
		}
		// 跳过本 Tick 动态生成的手动拾取物（如队友同 Tick 开箱爆出的战利品或换枪掉落武器），
		// 防止双人同 Tick 抢开宝箱时第 2 名玩家在 0 帧内盲拾/盲换武器或收到误发 PickupRejected。
		if pk.SpawnTick != 0 && pk.SpawnTick == r.tickNum {
			continue
		}
		d2 := distSq(p.Pos, pk.Pos)
		if d2 > maxDistSq {
			continue
		}
		ok, reason := evaluateItemApplyWithSnap(p, pk.ConfigID, r.cfgSnap)
		if ok {
			if bestPickupIdx < 0 || d2 < bestPickupDistSq {
				bestPickupDistSq = d2
				bestPickupIdx = i
			}
		} else if reason != knight.PickupRejectReason_PICKUP_REJECT_NONE &&
			(bestRejReason == knight.PickupRejectReason_PICKUP_REJECT_NONE || d2 < bestRejDistSq) {
			bestRejDistSq = d2
			bestRejEntityID = pk.EntityID
			bestRejItemConfigID = pk.ConfigID
			bestRejReason = reason
		}
	}

	nearestShopIdx := -1
	nearestShopDistSq := maxDistSq
	for i, stand := range r.shopStands {
		if stand == nil || stand.Sold {
			continue
		}
		d2 := distSq(p.Pos, stand.Pos)
		if d2 > maxDistSq {
			continue
		}
		if nearestShopIdx < 0 || d2 < nearestShopDistSq {
			nearestShopDistSq = d2
			nearestShopIdx = i
		}
	}

	if nearestShopIdx >= 0 && (bestPickupIdx < 0 || nearestShopDistSq < bestPickupDistSq) {
		stand := r.shopStands[nearestShopIdx]
		ok, reason := evaluateShopBuyWithSnap(p, stand, r.cfgSnap)
		if !ok {
			if reason != knight.PickupRejectReason_PICKUP_REJECT_NONE {
				r.sendReliableTo(p.UID, &knight.Envelope{Payload: &knight.Envelope_PickupRejected{
					PickupRejected: &knight.PickupRejected{
						TargetEntityId: stand.EntityID,
						ItemConfigId:   stand.ItemConfigID,
						Reason:         reason,
					},
				}})
			}
			return
		}
		if !p.SpendGold(stand.Price) {
			return
		}
		stand.Sold = true
		copy(r.shopStands[nearestShopIdx:], r.shopStands[nearestShopIdx+1:])
		r.shopStands[len(r.shopStands)-1] = nil
		r.shopStands = r.shopStands[:len(r.shopStands)-1]

		healed, restoredEnergy, newWeaponID, droppedWeaponID := applyItemEffectWithSnap(p, stand.ItemConfigID, r.cfgSnap)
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

		if droppedWeaponID != 0 && r.hasWeapon(droppedWeaponID) {
			dropped := &PickupEntity{
				EntityID:  r.allocEntityID(),
				ConfigID:  PickupConfigWeaponBase + droppedWeaponID,
				Pos:       resolveCollisions(p.Pos, globalCfg.PickupPlacementRadius, r.geom),
				SpawnTick: r.tickNum,
			}
			r.pickups = append(r.pickups, dropped)
			r.broadcastEntitySpawn([]*knight.EntityState{dropped.toProto()})
		}
		return
	}

	if bestPickupIdx < 0 {
		if bestRejReason != knight.PickupRejectReason_PICKUP_REJECT_NONE {
			r.sendReliableTo(p.UID, &knight.Envelope{Payload: &knight.Envelope_PickupRejected{
				PickupRejected: &knight.PickupRejected{
					TargetEntityId: bestRejEntityID,
					ItemConfigId:   bestRejItemConfigID,
					Reason:         bestRejReason,
				},
			}})
		}
		return
	}
	pk := r.pickups[bestPickupIdx]
	copy(r.pickups[bestPickupIdx:], r.pickups[bestPickupIdx+1:])
	r.pickups[len(r.pickups)-1] = nil
	r.pickups = r.pickups[:len(r.pickups)-1]

	if item, ok := r.itemConfig(pk.ConfigID); ok && (item.EffectType == ItemEffectRewardChest || item.EffectType == ItemEffectWeaponChest) {
		r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_ItemPicked{
			ItemPicked: &knight.ItemPicked{
				ItemEntityId: pk.EntityID,
				Uid:          p.UID,
				ItemConfigId: pk.ConfigID,
			},
		}})
		r.broadcastEntityDespawn([]uint32{pk.EntityID}, knight.DespawnReason_DESPAWN_CONSUMED)
		r.spawnChestLoot(pk.Pos, item.EffectType)
		return
	}

	healed, restoredEnergy, newWeaponID, droppedWeaponID := applyItemEffectWithSnap(p, pk.ConfigID, r.cfgSnap)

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

	if droppedWeaponID != 0 && r.hasWeapon(droppedWeaponID) {
		dropped := &PickupEntity{
			EntityID:  r.allocEntityID(),
			ConfigID:  PickupConfigWeaponBase + droppedWeaponID,
			Pos:       resolveCollisions(p.Pos, globalCfg.PickupPlacementRadius, r.geom),
			SpawnTick: r.tickNum,
		}
		r.pickups = append(r.pickups, dropped)
		r.broadcastEntitySpawn([]*knight.EntityState{dropped.toProto()})
	}
}

func hypot(x, y float32) float64 {
	return math.Hypot(float64(x), float64(y))
}
