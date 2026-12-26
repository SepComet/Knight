package world

import (
	"math"
	"sort"

	knight "knight-server/protogen"
)

// EntityState.status_flags 位掩码（对齐 M3/M4 跨端契约）。
const (
	StatusFlagInvuln      uint32 = 1 << 0 // 无敌/冲刺帧
	StatusFlagShield      uint32 = 1 << 1 // 护盾减伤（50%）
	StatusFlagHasteBuff   uint32 = 1 << 2 // 4：圣光阵攻速/增伤增益
	StatusFlagAtkBuff     uint32 = 1 << 2 // 兼容别名（同 StatusFlagHasteBuff）
	StatusFlagBossPhase2  uint32 = 1 << 3 // Boss 二阶段狂暴
	StatusFlagElite       uint32 = 1 << 4 // 精英词条强化（16）
	StatusFlagShadowBoost uint32 = 1 << 5 // 32：刺客残像移速/暴击增益
)

// 实体逻辑识别 config_id 常量（按 EntityType 分域，仅作查表主键，数值全部来自 Luban 表）。
const (
	ProjConfigRifle       uint32 = 1
	ProjConfigShotgun     uint32 = 2
	ProjConfigBurst       uint32 = 3
	ProjConfigGrenade     uint32 = 4
	ProjConfigSniper      uint32 = 5
	ProjConfigSMG         uint32 = 6
	ProjConfigPlasma        uint32 = 7
	ProjConfigPistol        uint32 = 8
	ProjConfigElementOrb    uint32 = 9
	ProjConfigGatlingTracer uint32 = 10
	ProjConfigEnemy        uint32 = 11
	ProjConfigBoss         uint32 = 12
	ProjConfigEnemySniper  uint32 = 13
	ProjConfigTurret       uint32 = 14
	ProjConfigPriest         uint32 = 15
	ProjConfigVoidArchmage   uint32 = 16
	ProjConfigCompositeArrow uint32 = 17
	ProjConfigPulseLaserBeam uint32 = 18
	ProjConfigFrostSpray     uint32 = 19
	ProjConfigBoomerangBlade uint32 = 20
	ProjConfigVenomMine      uint32 = 21
	ProjConfigHolyMedicBolt  uint32 = 22
	ProjConfigGravityOrb     uint32 = 23
	ProjConfigFlareShot      uint32 = 24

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

// WeaponCategory 武器大类。
type WeaponCategory uint8

const (
	WeaponCategoryRanged WeaponCategory = iota
	WeaponCategoryMelee
)

// FireMode 武器弹道/攻击模式。
type FireMode uint8

const (
	FireSingle FireMode = iota
	FireSpread
	FireBurst
	FireAOE
	FireBounce
	FireMeleeSlash
	FireMeleeThrust
	FireCharge
	FireBeam
	FireSpray
	FireBoomerang
	FireMine
	FireMeleeSlam
	FireHealBolt
	FireGravityPull
	FireFlareMark
)

// D2 新武器形态权威常量（对齐 玩法内容扩充设计文档 §4.1~§4.3 / D2）。
const (
	chargeMinDamageMult    float32 = 0.50
	chargeFullThreshold    float32 = 0.95
	chargeSpeedBonusScale  float32 = 0.45
	chargeFullPierceBonus  int     = 2

	boomerangCatchRadius   float32 = 0.9
	boomerangReturnTimeout float32 = 2.5

	mineSlideDurationSec  float32 = 0.35
	mineLifetimeSec       float32 = 12.0
	mineDefaultTriggerRad float32 = 2.2
	mineDefaultAOERad     float32 = 2.6
	maxMinesPerPlayer     int     = 4

	healBoltDefaultHP    int32   = 12
	healBoltShieldAmount int32   = 15
	healBoltComboRadius  float32 = 1.2

	gravityPullDefaultRad float32 = 3.5
	gravityPullMaxNormal  float32 = 2.2
	gravityPullMaxBoss    float32 = 0.5
	gravityPullStepSize   float32 = 0.25
)

// WeaponConfig 权威武器数值配置（由 Luban tbweaponconfig.json 驱动，兼作 /api/v1/catalog JSON 契约）。
type WeaponConfig struct {
	ID                uint32         `json:"id"`
	Name              string         `json:"name"`
	DisplayName       string         `json:"display_name"`
	Description       string         `json:"description"`
	Category          WeaponCategory `json:"category"`
	Mode              FireMode       `json:"-"`
	Rarity            int32          `json:"rarity"`
	ShopPrice         uint32         `json:"shop_price"`
	CooldownSec       float32        `json:"cooldown_sec"`
	Damage            int32          `json:"damage"`
	ProjSpeed         float32        `json:"projectile_speed"`
	Range             float32        `json:"range"`
	ProjRadius        float32        `json:"-"`
	ProjConfigID      uint32         `json:"-"`
	PelletCount       int            `json:"pellets"`              // 散射/连发弹丸数
	SpreadDeg         float32        `json:"spread_deg"`           // 散射总夹角（度）
	InaccuracyDeg     float32        `json:"inaccuracy_deg"`       // 单发散布偏移角度（度）
	CritRate          float32        `json:"crit_rate"`            // 武器暴击率（0~1）
	BurstCount        int            `json:"-"`                    // 连发弹数
	BurstInterval     float32        `json:"-"`                    // 连发间隔（秒）
	PierceCount       int            `json:"pierce_count"`         // 可穿透目标数（默认 1）
	SplashRadius      float32        `json:"splash_radius"`        // 爆炸/溅射半径（>0 时命中/终点触发范围伤害）
	EnergyCost        int32          `json:"energy_cost"`          // 单次开火消耗能量（0 表示无耗蓝）
	MuzzleOffsetTiles float32        `json:"-"`                    // 枪口额外生成偏移（世界单位）
	BounceCount       int            `json:"bounce_count"`         // 墙面反弹次数
	CanDestroyBullets bool           `json:"can_destroy_bullets"`  // 近战攻击是否可劈散敌方弹幕
	MeleeArcDeg       float32        `json:"melee_arc_deg"`        // 近战挥砍扇形总角度（度）
	MeleeHalfWidth    float32        `json:"melee_half_width"`     // 近战突刺矩形半宽（世界单位）
	LungeDistance     float32        `json:"lunge_distance"`       // 近战攻击前冲距离（世界单位）
	KnockbackForce    float32        `json:"knockback_force"`      // 近战命中击退力度（世界单位）
	ChainRadius       float32        `json:"chain_radius"`         // 闪电链跳转半径（世界单位）
	HomingTurnRateDeg float32        `json:"homing_turn_rate_deg"` // 弹道追踪最大转向速度（度/秒）
	ChargeMaxSec      float32        `json:"charge_max_sec"`       // 蓄力武器最大蓄力时长（秒）
	ElementType       uint32         `json:"element_type"`         // 武器附带元素异常类型（ElementStatusFlag）
	SpecialValue      float32        `json:"special_value"`        // 武器形态专属数值参数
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
	EntityID          uint32
	OwnerID           uint32
	OwnerUID          uint64 // 非 0 表示玩家发射，用于击杀/伤害归因
	FromPlayer        bool
	ConfigID          uint32
	Pos               Vec2
	Vel               Vec2
	Speed             float32 // 标称飞行速度（用于追踪转向保持速率恒定）
	Facing            float32
	Damage            int32
	Radius            float32
	RemainingDist     float32
	AOERadius         float32
	PierceLeft        int                 // 剩余可穿透次数（<=1 表示命中即销毁）
	BounceLeft        int                 // 剩余墙面反弹次数（>0 时碰墙反射而不销毁）
	IsCrit            bool                // 本发弹道是否触发暴击（伤害已翻倍，透传至 DamageEvent）
	HomingTurnRateDeg float32                      // 追踪最大转向角速度（度/秒，<=0 不追踪）
	HitEntities       map[uint32]struct{}          // 已命中的实体集合，防止穿透弹同一目标多次判定
	SplashHitEntities map[uint32]struct{}          // 穿透弹道单程战旗/AOE 溅射去重集合，防止聚怪触发 O(N²) 重复爆炸
	EnhanceKind       knight.ProjectileEnhanceKind // 战场交互物强化/弹反视觉类型
	EnhanceFlags      uint32                       // 多交互物增幅位掩码（ProjectileEnhanceFlag）
	PassedFields      map[uint32]struct{}          // 已触发过的战场交互物 ID，防多 Tick 重复触发

	// D2 元素异常与新武器形态扩展字段
	ElementType              uint32
	ElementDuration          float32
	MaxRange                 float32
	IsBoomerang              bool
	BoomerangReturning       bool
	BoomerangReturnTimer     float32
	BoomerangReturnPassFlags uint32
	IsMine                   bool
	MineSlideTimer           float32
	MineArmed                bool
	MineLifetime             float32
	MineTriggerRadius        float32
	IsHealBolt               bool
	HealHPAmount             int32
	HealShieldAmount         int32
	IsGravityPull            bool
	GravityPullRadius        float32
	IsFlareMark              bool
	FlareMarkDuration        float32
	ShockwaveCleared         bool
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
	state := knight.EntityAnimState_ANIM_MOVING
	if p.IsMine && p.MineArmed {
		state = knight.EntityAnimState_ANIM_IDLE
	}
	return &knight.EntityState{
		EntityId:          p.EntityID,
		Type:              knight.EntityType_ENTITY_PROJECTILE,
		PosX:              p.Pos.X,
		PosY:              p.Pos.Y,
		Facing:            p.Facing,
		State:             state,
		Hp:                1,
		MaxHp:             1,
		ConfigId:          p.ConfigID,
		ProjectileEnhance: p.EnhanceKind,
		EnhanceFlags:      p.EnhanceFlags,
		ElementStatusMask: p.ElementType,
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
	scale := p.DamageScale
	if p.HasteBuffTimer > 0 {
		scale *= hasteBuffDamageMult
	}
	return ScaleDamage(base, scale)
}

func (r *Room) rollCrit(p *PlayerEntity, w WeaponConfig) bool {
	return r.rollCritWithBonus(p, w, 0)
}

func (r *Room) rollCritWithBonus(p *PlayerEntity, w WeaponConfig, bonus float32) bool {
	chance := p.BaseCrit + w.CritRate + bonus
	if p.ShadowBoostTimer > 0 {
		chance += shadowBoostCritBonus
	}
	if chance <= 0 {
		return false
	}
	if chance >= 1 {
		return true
	}
	if r.rng == nil {
		return false
	}
	return r.rng.Float32() < chance
}

func (r *Room) calcShotDamage(p *PlayerEntity, w WeaponConfig) (int32, bool) {
	return r.calcShotDamageWithBonus(p, w, 0)
}

func (r *Room) calcShotDamageWithBonus(p *PlayerEntity, w WeaponConfig, critBonus float32) (int32, bool) {
	dmg := r.calcPlayerDamage(p, w.Damage)
	if r.rollCritWithBonus(p, w, critBonus) {
		return ScaleDamage(dmg, 2.0), true
	}
	return dmg, false
}

func (r *Room) applyInaccuracy(angle, inaccDeg float32) float32 {
	if inaccDeg > 0 && r.rng != nil {
		return angle + (r.rng.Float32()-0.5)*inaccDeg
	}
	return angle
}

func (r *Room) applyPlayerInaccuracy(p *PlayerEntity, angle, inaccDeg float32) float32 {
	if p != nil && p.HasTalent(TalentPrecisionCrit) {
		inaccDeg *= talentPrecisionInaccuracyMult
	}
	return r.applyInaccuracy(angle, inaccDeg)
}

func normalizeAngleDeg(deg float32) float32 {
	d := math.Mod(float64(deg), 360.0)
	if d > 180.0 {
		d -= 360.0
	} else if d <= -180.0 {
		d += 360.0
	}
	return float32(d)
}

func (r *Room) createPlayerProjectile(p *PlayerEntity, w WeaponConfig, angle float32, dmg int32, isCrit bool, pierce int) *ProjectileEntity {
	return r.createPlayerProjectileWithSpeed(p, w, angle, w.ProjSpeed, dmg, isCrit, pierce)
}

// decomposeWeaponElements 按固定顺序（火、冰、雷、毒）拆解武器元素位掩码中的激活单元素位。
func decomposeWeaponElements(mask uint32) []uint32 {
	if mask == 0 {
		return nil
	}
	order := [4]uint32{
		uint32(knight.ElementStatusFlag_ELEMENT_STATUS_BURN),
		uint32(knight.ElementStatusFlag_ELEMENT_STATUS_FREEZE),
		uint32(knight.ElementStatusFlag_ELEMENT_STATUS_SHOCK),
		uint32(knight.ElementStatusFlag_ELEMENT_STATUS_POISON),
	}
	var out []uint32
	for _, bit := range order {
		if mask&bit != 0 {
			out = append(out, bit)
		}
	}
	return out
}

func (r *Room) createPlayerProjectileWithSpeed(p *PlayerEntity, w WeaponConfig, angle, speed float32, dmg int32, isCrit bool, pierce int) *ProjectileEntity {
	muzzleExtra := w.MuzzleOffsetTiles
	if muzzleExtra <= 0 {
		muzzleExtra = r.weaponConfig(globalCfg.DefaultWeaponID).MuzzleOffsetTiles
	}
	// 游侠 Lv6 被动「致命穿透」：所有远程暴击子弹额外穿透。
	if isCrit && p.PassiveUnlocked && p.PassiveID == PassiveRangerCritPierce {
		pierce += passiveStatInt(p.PassiveID, PassiveStatCritPierceBonus, 1)
	}
	proj := r.createProjectileFull(p.EntityID, p.UID, true, w.ProjConfigID, p.Pos, angle, speed, w.Range, w.ProjRadius, dmg, w.SplashRadius, pierce, muzzleExtra)
	proj.BounceLeft = w.BounceCount
	if p.HasTalent(TalentBulletBounce) {
		proj.BounceLeft++
	}
	proj.IsCrit = isCrit
	proj.HomingTurnRateDeg = w.HomingTurnRateDeg
	proj.Speed = speed
	proj.MaxRange = w.Range
	if elems := decomposeWeaponElements(w.ElementType); len(elems) == 1 &&
		w.Mode != FireBeam && w.Mode != FireHealBolt && w.Mode != FireGravityPull && w.Mode != FireCharge {
		proj.ElementType = elems[0]
		if w.SpecialValue > 0 {
			proj.ElementDuration = w.SpecialValue
		}
	}
	if proj.ElementType == 0 && w.Mode != FireHealBolt && w.Mode != FireMine && w.Mode != FireFlareMark &&
		p.HasTalent(TalentCoopElementalAmmo) && r.hasNearbyStandingAlly(p, talentCoopAmmoAllyRadius) {
		proj.ElementType = r.nextCoopCycleElement(p)
	}
	if (proj.BounceLeft > 0 || pierce > 1) && proj.HitEntities == nil {
		proj.HitEntities = make(map[uint32]struct{}, pierce)
	}
	return proj
}

// cloneProjectileForMultiShot 在持有天赋 13（多重火力）且未超上限时，派生一道 65% 伤害副弹道并保留武器特性。
func (r *Room) cloneProjectileForMultiShot(p *PlayerEntity, w WeaponConfig, mainProj *ProjectileEntity, twinAngle, speed float32, pierce int) *ProjectileEntity {
	if p == nil || !p.HasTalent(TalentMultiShot) || len(r.projectiles)+len(r.pendingProjectiles) >= maxRoomProjectiles {
		return nil
	}
	twinDmg := ScaleDamage(mainProj.Damage, talentMultiShotTwinDmgMult)
	twin := r.createPlayerProjectileWithSpeed(p, w, twinAngle, speed, twinDmg, mainProj.IsCrit, pierce)
	twin.ElementType = mainProj.ElementType
	twin.ElementDuration = mainProj.ElementDuration
	twin.IsBoomerang = mainProj.IsBoomerang
	twin.MaxRange = mainProj.MaxRange
	if twin.IsBoomerang && twin.HitEntities == nil {
		twin.HitEntities = make(map[uint32]struct{}, 8)
	}
	twin.IsHealBolt = mainProj.IsHealBolt
	twin.HealHPAmount = mainProj.HealHPAmount
	twin.HealShieldAmount = mainProj.HealShieldAmount
	twin.IsGravityPull = mainProj.IsGravityPull
	twin.GravityPullRadius = mainProj.GravityPullRadius
	twin.IsFlareMark = mainProj.IsFlareMark
	twin.FlareMarkDuration = mainProj.FlareMarkDuration
	return twin
}

// releaseChargeWeapon 处理蓄力型武器（如复合长弓 ID=15）松手边沿发射：
// t = clamp(ChargeTime / ChargeMaxSec, 0, 1)，伤害 0.50x->SpecialValue(2.20x)，弹速 1.0x->1.45x，
// 满蓄 (t >= 0.95) 必暴 (critBonus=1.0) 且穿透 +2。
func (r *Room) releaseChargeWeapon(p *PlayerEntity, w WeaponConfig) {
	chargeTime := p.ChargeTime
	p.clearCharge()
	if !p.Alive || p.Downed || p.WeaponCD > 0 || chargeTime <= 0 {
		return
	}
	if w.EnergyCost > 0 {
		if p.Energy < w.EnergyCost {
			return
		}
		p.Energy -= w.EnergyCost
	}
	p.WeaponCD = r.effectiveWeaponCD(p, w.CooldownSec)
	p.AnimState = knight.EntityAnimState_ANIM_ATTACKING

	maxSec := w.ChargeMaxSec
	if maxSec <= 0 {
		maxSec = 0.9
	}
	t := clampF32(chargeTime/maxSec, 0, 1)
	maxMult := w.SpecialValue
	if maxMult < chargeMinDamageMult {
		maxMult = 2.2
	}
	dmgMult := float64(chargeMinDamageMult + (maxMult-chargeMinDamageMult)*t)
	speed := w.ProjSpeed * (1.0 + chargeSpeedBonusScale*t)

	pierce := w.PierceCount
	if pierce < 1 {
		pierce = 1
	}
	var critBonus float32
	if t >= chargeFullThreshold {
		critBonus = 1.0
		pierce += chargeFullPierceBonus
	}

	baseDmg := ScaleDamage(w.Damage, dmgMult)
	dmg := r.calcPlayerDamage(p, baseDmg)
	isCrit := r.rollCritWithBonus(p, w, critBonus)
	if isCrit {
		dmg = ScaleDamage(dmg, 2.0)
	}
	angle := r.applyPlayerInaccuracy(p, p.Facing, w.InaccuracyDeg)
	if p.HasTalent(TalentMultiShot) {
		proj := r.createPlayerProjectileWithSpeed(p, w, angle-talentMultiShotTwinAngleDeg, speed, dmg, isCrit, pierce)
		spawned := []*knight.EntityState{proj.toProto()}
		if twin := r.cloneProjectileForMultiShot(p, w, proj, angle+talentMultiShotTwinAngleDeg, speed, pierce); twin != nil {
			spawned = append(spawned, twin.toProto())
		}
		r.broadcastEntitySpawn(spawned)
		return
	}
	proj := r.createPlayerProjectileWithSpeed(p, w, angle, speed, dmg, isCrit, pierce)
	r.broadcastEntitySpawn([]*knight.EntityState{proj.toProto()})
}

// performBeamAttack 处理瞬时直线穿透光束（如脉冲激光枪 ID=16）；持有天赋 13 时额外折射一道 65% 伤害副光束。
func (r *Room) performBeamAttack(p *PlayerEntity, w WeaponConfig) {
	r.fireBeamAlongAngle(p, w, p.Facing, 1.0)
	if p.HasTalent(TalentMultiShot) && r.phase != phaseClosed {
		r.fireBeamAlongAngle(p, w, p.Facing+talentMultiShotBeamAngleDeg, talentMultiShotTwinDmgMult)
	}
}

func (r *Room) fireBeamAlongAngle(p *PlayerEntity, w WeaponConfig, angleDeg float32, extraDmgMult float64) {
	dir := degToDir(angleDeg)
	beamR := w.ProjRadius
	if beamR <= 0 {
		beamR = 0.25
	}
	muzzleExtra := w.MuzzleOffsetTiles
	if muzzleExtra <= 0 {
		muzzleExtra = 0.25
	}
	wallR := projectileWallRadius(beamR)
	desiredStart := Vec2{
		X: p.Pos.X + dir.X*(beamR+muzzleExtra),
		Y: p.Pos.Y + dir.Y*(beamR+muzzleExtra),
	}
	startPos, muzzleHitWall := sweepCircleAgainstWalls(p.Pos, desiredStart, wallR, r.geom)
	endPos := startPos
	if !muzzleHitWall {
		maxRange := w.Range
		if maxRange <= 0 {
			maxRange = 18.0
		}
		desiredEnd := Vec2{
			X: startPos.X + dir.X*maxRange,
			Y: startPos.Y + dir.Y*maxRange,
		}
		endPos, _ = sweepCircleAgainstWalls(startPos, desiredEnd, wallR, r.geom)
	}

	var enhanceFlags uint32
	dmgMult := 1.0
	var flameBannerHit *FieldEntity
	flameFlag := uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME)
	thunderFlag := uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_THUNDER)

	for _, f := range r.fields {
		if f.Duration <= 0 {
			continue
		}
		switch f.Kind {
		case knight.FieldKind_FIELD_FLAME_BANNER:
			if projectileCrossesWall(startPos, endPos, beamR, f.Pos, f.DirAngle, f.Radius) {
				r.tryTriggerFieldSynergyMana(p.UID, f)
				if enhanceFlags&flameFlag == 0 {
					enhanceFlags |= flameFlag
					dmgMult *= flameBannerDamageMult
					flameBannerHit = f
				}
			}
		case knight.FieldKind_FIELD_CONVERSION_SHIELD:
			if projectileCrossesWall(startPos, endPos, beamR, f.Pos, f.DirAngle, f.Radius) {
				r.tryTriggerFieldSynergyMana(p.UID, f)
				if enhanceFlags&thunderFlag == 0 && r.isConversionShieldEnhanced(f) {
					enhanceFlags |= thunderFlag
					dmgMult *= conversionShieldDamageMult
				}
			}
		case knight.FieldKind_FIELD_ARCANE_PRISM, knight.FieldKind_FIELD_RESONANCE_AURA, knight.FieldKind_FIELD_SHADOW_CLONE:
			hitR := float64(f.Radius + beamR)
			if distPointToSegmentSq(f.Pos, startPos, endPos) <= hitR*hitR {
				r.tryTriggerFieldSynergyMana(p.UID, f)
			}
		}
	}

	type beamEnemyHit struct {
		enemy *EnemyEntity
		proj  float32
	}
	hits := make([]beamEnemyHit, 0, len(r.enemies))
	for _, e := range r.enemies {
		if !e.Alive {
			continue
		}
		hitR := float64(beamR + e.Radius)
		if distPointToSegmentSq(e.Pos, startPos, endPos) <= hitR*hitR {
			along := (e.Pos.X-startPos.X)*dir.X + (e.Pos.Y-startPos.Y)*dir.Y
			hits = append(hits, beamEnemyHit{enemy: e, proj: along})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].proj != hits[j].proj {
			return hits[i].proj < hits[j].proj
		}
		return hits[i].enemy.EntityID < hits[j].enemy.EntityID
	})

	shockDur := w.SpecialValue
	if shockDur <= 0 {
		shockDur = shockDefaultDurationSec
	}
	burnTickDmg := r.calcPlayerDamage(p, burnDefaultTickDamage)
	scaledBase := ScaleDamage(w.Damage, dmgMult*extraDmgMult)

	var hitCount uint32
	for _, h := range hits {
		if r.phase == phaseClosed {
			break
		}
		e := h.enemy
		if !e.Alive {
			continue
		}
		hitCount++
		dmg := r.calcPlayerDamage(p, scaledBase)
		isCrit := r.rollCritWithBonus(p, w, enemyBonusCritRate(e))
		if isCrit {
			dmg = ScaleDamage(dmg, 2.0)
		}
		r.damageEnemyWithOptions(p.EntityID, p.UID, e, dmg, e.Pos, damageEnemyOptions{
			IsCrit:            isCrit,
			TriggerHitMarks:   true,
			SourcePos:         startPos,
			HasSourcePos:      true,
			BypassFrontShield: true,
		})
		if e.Alive {
			if w.ElementType == uint32(knight.ElementStatusFlag_ELEMENT_STATUS_SHOCK) || enhanceFlags&thunderFlag != 0 {
				r.applyEnemyShock(e, p.EntityID, p.UID, shockDur)
			}
			if enhanceFlags&flameFlag != 0 {
				r.applyEnemyBurn(e, p.EntityID, p.UID, burnDefaultDurationSec, burnTickDmg)
			}
		}
	}

	if r.phase != phaseClosed {
		for _, d := range r.destructibles {
			if !isPlayerDamageableDestructible(d) {
				continue
			}
			hitR := float64(beamR + d.Radius)
			if distPointToSegmentSq(d.Pos, startPos, endPos) <= hitR*hitR {
				dmg := r.calcPlayerDamage(p, scaledBase)
				isCrit := r.rollCrit(p, w)
				if isCrit {
					dmg = ScaleDamage(dmg, 2.0)
				}
				r.damageDestructibleWithCrit(p.EntityID, d, dmg, d.Pos, isCrit)
			}
		}
	}

	if flameBannerHit != nil && r.phase != phaseClosed {
		r.addFlameBannerCharge(flameBannerHit, 1)
	}

	if r.phase != phaseClosed {
		r.broadcastReliable(&knight.Envelope{
			MsgId: knight.MsgId_MSG_BEAM_EVENT,
			Payload: &knight.Envelope_BeamEvent{
				BeamEvent: &knight.BeamEvent{
					AttackerId:   p.EntityID,
					WeaponId:     w.ID,
					StartX:       startPos.X,
					StartY:       startPos.Y,
					EndX:         endPos.X,
					EndY:         endPos.Y,
					EnhanceFlags: enhanceFlags,
					HitCount:     hitCount,
				},
			},
		})
	}
}

func (r *Room) enforcePlayerMineCap(ownerUID uint64, maxKeep int) {
	if maxKeep < 0 {
		maxKeep = 0
	}
	var mineIndices []int
	for i, proj := range r.projectiles {
		if proj.IsMine && proj.OwnerUID == ownerUID {
			mineIndices = append(mineIndices, i)
		}
	}
	excess := len(mineIndices) - maxKeep
	if excess <= 0 {
		return
	}
	toRemove := make(map[int]struct{}, excess)
	despawnIDs := make([]uint32, 0, excess)
	for i := 0; i < excess; i++ {
		idx := mineIndices[i]
		toRemove[idx] = struct{}{}
		despawnIDs = append(despawnIDs, r.projectiles[idx].EntityID)
	}
	kept := r.projectiles[:0]
	for i, proj := range r.projectiles {
		if _, drop := toRemove[i]; drop {
			continue
		}
		kept = append(kept, proj)
	}
	clear(r.projectiles[len(kept):])
	r.projectiles = kept
	if len(despawnIDs) > 0 {
		r.broadcastEntityDespawn(despawnIDs, knight.DespawnReason_DESPAWN_LIFETIME_END)
	}
}

// tryFireWeapon 玩家按住 BTN_ATTACK 时校验冷却与能量，并按武器模式执行近战挥砍/突刺/砸地、瞬时光束或发射远程弹道。
func (r *Room) tryFireWeapon(p *PlayerEntity) {
	if !p.Alive || p.Downed || p.WeaponCD > 0 {
		return
	}
	w := r.weaponConfig(p.WeaponID)
	if w.Mode == FireCharge {
		return
	}
	if w.EnergyCost > 0 {
		if p.Energy < w.EnergyCost {
			return
		}
		p.Energy -= w.EnergyCost
	}
	p.WeaponCD = r.effectiveWeaponCD(p, w.CooldownSec)
	p.AnimState = knight.EntityAnimState_ANIM_ATTACKING

	if w.Category == WeaponCategoryMelee || w.Mode == FireMeleeSlash || w.Mode == FireMeleeThrust || w.Mode == FireMeleeSlam {
		r.performMeleeAttack(p, w)
		return
	}
	if w.Mode == FireBeam {
		r.performBeamAttack(p, w)
		return
	}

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
		spreadDeg := w.SpreadDeg
		if p.HasTalent(TalentMultiShot) {
			count += talentMultiShotExtraPellets
			spreadDeg *= talentMultiShotSpreadMult
			if spreadDeg < talentMultiShotMinSpreadDeg {
				spreadDeg = talentMultiShotMinSpreadDeg
			}
		}
		elems := decomposeWeaponElements(w.ElementType)
		cycleBase := int(p.ElementCycleIdx)
		if len(elems) > 1 {
			p.ElementCycleIdx++
		}
		var spawned []*knight.EntityState
		for i := 0; i < count; i++ {
			offset := float32(0)
			if count > 1 {
				offset = -spreadDeg/2 + spreadDeg*float32(i)/float32(count-1)
			}
			angle := r.applyPlayerInaccuracy(p, p.Facing+offset, w.InaccuracyDeg)
			dmg, isCrit := r.calcShotDamage(p, w)
			proj := r.createPlayerProjectile(p, w, angle, dmg, isCrit, pierce)
			if len(elems) > 0 {
				proj.ElementType = elems[(cycleBase+i)%len(elems)]
				if w.SpecialValue > 0 {
					proj.ElementDuration = w.SpecialValue
				}
			}
			spawned = append(spawned, proj.toProto())
		}
		r.broadcastEntitySpawn(spawned)

	case FireBurst:
		// 立即发射第 1 发，剩余连发入队按间隔发射
		angle := r.applyPlayerInaccuracy(p, p.Facing, w.InaccuracyDeg)
		dmg, isCrit := r.calcShotDamage(p, w)
		if p.HasTalent(TalentMultiShot) {
			proj := r.createPlayerProjectile(p, w, angle-talentMultiShotTwinAngleDeg, dmg, isCrit, pierce)
			spawned := []*knight.EntityState{proj.toProto()}
			if twin := r.cloneProjectileForMultiShot(p, w, proj, angle+talentMultiShotTwinAngleDeg, w.ProjSpeed, pierce); twin != nil {
				spawned = append(spawned, twin.toProto())
			}
			r.broadcastEntitySpawn(spawned)
		} else {
			proj := r.createPlayerProjectile(p, w, angle, dmg, isCrit, pierce)
			r.broadcastEntitySpawn([]*knight.EntityState{proj.toProto()})
		}
		if w.BurstCount > 1 {
			p.BurstRemaining = w.BurstCount - 1
			p.BurstTimer = w.BurstInterval
		}

	case FireAOE:
		angle := r.applyPlayerInaccuracy(p, p.Facing, w.InaccuracyDeg)
		dmg, isCrit := r.calcShotDamage(p, w)
		if p.HasTalent(TalentMultiShot) {
			proj := r.createPlayerProjectile(p, w, angle-talentMultiShotTwinAngleDeg, dmg, isCrit, pierce)
			spawned := []*knight.EntityState{proj.toProto()}
			if twin := r.cloneProjectileForMultiShot(p, w, proj, angle+talentMultiShotTwinAngleDeg, w.ProjSpeed, pierce); twin != nil {
				spawned = append(spawned, twin.toProto())
			}
			r.broadcastEntitySpawn(spawned)
		} else {
			proj := r.createPlayerProjectile(p, w, angle, dmg, isCrit, pierce)
			r.broadcastEntitySpawn([]*knight.EntityState{proj.toProto()})
		}

	case FireSpray:
		count := w.PelletCount
		if count < 1 {
			count = 1
		}
		spreadDeg := w.SpreadDeg
		if p.HasTalent(TalentMultiShot) {
			count += talentMultiShotExtraPellets
			spreadDeg *= talentMultiShotSpreadMult
			if spreadDeg < talentMultiShotMinSpreadDeg {
				spreadDeg = talentMultiShotMinSpreadDeg
			}
		}
		var spawned []*knight.EntityState
		for i := 0; i < count; i++ {
			angle := p.Facing
			if count > 1 {
				angle += -spreadDeg/2 + spreadDeg*float32(i)/float32(count-1)
			} else if spreadDeg > 0 && r.rng != nil {
				angle += (r.rng.Float32() - 0.5) * spreadDeg
			}
			angle = r.applyPlayerInaccuracy(p, angle, w.InaccuracyDeg)
			dmg, isCrit := r.calcShotDamage(p, w)
			proj := r.createPlayerProjectile(p, w, angle, dmg, isCrit, pierce)
			proj.ElementType = w.ElementType
			proj.ElementDuration = w.SpecialValue
			spawned = append(spawned, proj.toProto())
		}
		r.broadcastEntitySpawn(spawned)

	case FireBoomerang:
		angle := r.applyPlayerInaccuracy(p, p.Facing, w.InaccuracyDeg)
		dmg, isCrit := r.calcShotDamage(p, w)
		baseAngle := angle
		if p.HasTalent(TalentMultiShot) {
			baseAngle -= talentMultiShotTwinAngleDeg
		}
		proj := r.createPlayerProjectile(p, w, baseAngle, dmg, isCrit, pierce)
		proj.IsBoomerang = true
		proj.MaxRange = w.Range
		if proj.HitEntities == nil {
			proj.HitEntities = make(map[uint32]struct{}, 8)
		}
		spawned := []*knight.EntityState{proj.toProto()}
		if twin := r.cloneProjectileForMultiShot(p, w, proj, angle+talentMultiShotTwinAngleDeg, w.ProjSpeed, pierce); twin != nil {
			spawned = append(spawned, twin.toProto())
		}
		r.broadcastEntitySpawn(spawned)

	case FireMine:
		r.enforcePlayerMineCap(p.UID, maxMinesPerPlayer-1)
		angle := r.applyPlayerInaccuracy(p, p.Facing, w.InaccuracyDeg)
		dmg, isCrit := r.calcShotDamage(p, w)
		proj := r.createPlayerProjectile(p, w, angle, dmg, isCrit, 1)
		proj.IsMine = true
		proj.MineSlideTimer = mineSlideDurationSec
		proj.MineLifetime = mineLifetimeSec
		triggerR := w.SpecialValue
		if triggerR <= 0 {
			triggerR = mineDefaultTriggerRad
		}
		proj.MineTriggerRadius = triggerR
		if proj.AOERadius <= 0 {
			proj.AOERadius = mineDefaultAOERad
		}
		proj.ElementType = w.ElementType
		if proj.ElementType == 0 {
			proj.ElementType = uint32(knight.ElementStatusFlag_ELEMENT_STATUS_POISON)
		}
		proj.ElementDuration = poisonDefaultDurationSec
		r.broadcastEntitySpawn([]*knight.EntityState{proj.toProto()})

	case FireHealBolt:
		angle := r.applyPlayerInaccuracy(p, p.Facing, w.InaccuracyDeg)
		dmg, isCrit := r.calcShotDamage(p, w)
		baseAngle := angle
		if p.HasTalent(TalentMultiShot) {
			baseAngle -= talentMultiShotTwinAngleDeg
		}
		proj := r.createPlayerProjectile(p, w, baseAngle, dmg, isCrit, pierce)
		proj.IsHealBolt = true
		healHP := int32(math.Round(float64(w.SpecialValue)))
		if healHP <= 0 {
			healHP = healBoltDefaultHP
		}
		proj.HealHPAmount = healHP
		proj.HealShieldAmount = healBoltShieldAmount
		spawned := []*knight.EntityState{proj.toProto()}
		if twin := r.cloneProjectileForMultiShot(p, w, proj, angle+talentMultiShotTwinAngleDeg, w.ProjSpeed, pierce); twin != nil {
			spawned = append(spawned, twin.toProto())
		}
		r.broadcastEntitySpawn(spawned)

	case FireGravityPull:
		angle := r.applyPlayerInaccuracy(p, p.Facing, w.InaccuracyDeg)
		dmg, isCrit := r.calcShotDamage(p, w)
		baseAngle := angle
		if p.HasTalent(TalentMultiShot) {
			baseAngle -= talentMultiShotTwinAngleDeg
		}
		proj := r.createPlayerProjectile(p, w, baseAngle, dmg, isCrit, pierce)
		proj.IsGravityPull = true
		pullR := w.SpecialValue
		if pullR <= 0 {
			pullR = w.SplashRadius
		}
		if pullR <= 0 {
			pullR = gravityPullDefaultRad
		}
		proj.GravityPullRadius = pullR
		spawned := []*knight.EntityState{proj.toProto()}
		if twin := r.cloneProjectileForMultiShot(p, w, proj, angle+talentMultiShotTwinAngleDeg, w.ProjSpeed, pierce); twin != nil {
			spawned = append(spawned, twin.toProto())
		}
		r.broadcastEntitySpawn(spawned)

	case FireFlareMark:
		angle := r.applyPlayerInaccuracy(p, p.Facing, w.InaccuracyDeg)
		dmg, isCrit := r.calcShotDamage(p, w)
		baseAngle := angle
		if p.HasTalent(TalentMultiShot) {
			baseAngle -= talentMultiShotTwinAngleDeg
		}
		proj := r.createPlayerProjectile(p, w, baseAngle, dmg, isCrit, pierce)
		proj.IsFlareMark = true
		markDur := w.SpecialValue
		if markDur <= 0 {
			markDur = flareMarkDefaultDuration
		}
		proj.FlareMarkDuration = markDur
		proj.ElementType = uint32(knight.ElementStatusFlag_ELEMENT_STATUS_BURN)
		proj.ElementDuration = flareBurnDurationSec
		spawned := []*knight.EntityState{proj.toProto()}
		if twin := r.cloneProjectileForMultiShot(p, w, proj, angle+talentMultiShotTwinAngleDeg, w.ProjSpeed, pierce); twin != nil {
			spawned = append(spawned, twin.toProto())
		}
		r.broadcastEntitySpawn(spawned)

	default: // FireSingle / FireBounce（支持狙击穿透、SMG 微散射、等离子反弹+溅射、手枪等）
		angle := p.Facing
		if w.SpreadDeg > 0 && r.rng != nil {
			angle += (r.rng.Float32() - 0.5) * w.SpreadDeg
		}
		angle = r.applyPlayerInaccuracy(p, angle, w.InaccuracyDeg)
		dmg, isCrit := r.calcShotDamage(p, w)
		if p.HasTalent(TalentMultiShot) {
			proj := r.createPlayerProjectile(p, w, angle-talentMultiShotTwinAngleDeg, dmg, isCrit, pierce)
			spawned := []*knight.EntityState{proj.toProto()}
			if twin := r.cloneProjectileForMultiShot(p, w, proj, angle+talentMultiShotTwinAngleDeg, w.ProjSpeed, pierce); twin != nil {
				spawned = append(spawned, twin.toProto())
			}
			r.broadcastEntitySpawn(spawned)
		} else {
			proj := r.createPlayerProjectile(p, w, angle, dmg, isCrit, pierce)
			r.broadcastEntitySpawn([]*knight.EntityState{proj.toProto()})
		}
	}
}

func (r *Room) tickPlayerBurst(p *PlayerEntity, dtSec float32) {
	if !p.Alive || p.Downed || p.BurstRemaining <= 0 {
		p.BurstRemaining = 0
		return
	}
	p.BurstTimer -= dtSec
	if p.BurstTimer > 0 {
		return
	}
	w := r.weaponConfig(p.WeaponID)
	pierce := w.PierceCount
	if pierce < 1 {
		pierce = 1
	}
	angle := p.Facing
	if w.SpreadDeg > 0 && r.rng != nil {
		angle += (r.rng.Float32() - 0.5) * w.SpreadDeg
	}
	angle = r.applyPlayerInaccuracy(p, angle, w.InaccuracyDeg)
	dmg, isCrit := r.calcShotDamage(p, w)
	proj := r.createPlayerProjectile(p, w, angle, dmg, isCrit, pierce)
	r.broadcastEntitySpawn([]*knight.EntityState{proj.toProto()})
	p.BurstRemaining--
	p.BurstTimer = w.BurstInterval
}

// isCircleInSector 判断圆 (targetPos, targetRadius) 是否与以 origin 为顶点、朝向 dirAngle、半径 radius、总张角 arcDeg 的扇形相交。
// 计入目标碰撞半径的角容差，避免贴脸或擦边漏判。
func isCircleInSector(origin Vec2, dirAngle, radius, arcDeg float32, targetPos Vec2, targetRadius float32) bool {
	if targetRadius < 0 {
		targetRadius = 0
	}
	dx := float64(targetPos.X - origin.X)
	dy := float64(targetPos.Y - origin.Y)
	distSqVal := dx*dx + dy*dy
	maxDist := float64(radius + targetRadius)
	if distSqVal > maxDist*maxDist {
		return false
	}
	if distSqVal < 1e-8 || arcDeg >= 360 {
		return true
	}
	dist := math.Sqrt(distSqVal)
	if float64(targetRadius) >= dist {
		return true
	}
	targetAngle := float32(math.Atan2(dy, dx) * 180.0 / math.Pi)
	diff := math.Abs(float64(normalizeAngleDeg(targetAngle - dirAngle)))
	halfArc := float64(arcDeg) * 0.5
	if targetRadius > 0 {
		halfArc += math.Asin(float64(targetRadius)/dist) * 180.0 / math.Pi
	}
	return diff <= halfArc
}

// isCircleInOBB 判断圆 (targetPos, targetRadius) 是否与沿 dirAngle 方向、起点 origin、长度 length、半宽 halfWidth 的有向矩形相交。
func isCircleInOBB(origin Vec2, dirAngle, length, halfWidth float32, targetPos Vec2, targetRadius float32) bool {
	if targetRadius < 0 {
		targetRadius = 0
	}
	dir := degToDir(dirAngle)
	dx := targetPos.X - origin.X
	dy := targetPos.Y - origin.Y
	forward := dx*dir.X + dy*dir.Y
	lateral := -dx*dir.Y + dy*dir.X
	cx := clampF32(forward, 0, length)
	cy := clampF32(lateral, -halfWidth, halfWidth)
	ddx := float64(forward - cx)
	ddy := float64(lateral - cy)
	return ddx*ddx+ddy*ddy <= float64(targetRadius)*float64(targetRadius)
}

const (
	knockbackMaxDistance float32 = 8.0
	knockbackStepSize    float32 = 0.25
)

func (r *Room) applyKnockback(e *EnemyEntity, dir Vec2, force float32) {
	if e == nil || !e.Alive || !(force > 0) {
		return
	}
	actualForce := force
	if e.IsBoss {
		actualForce *= 0.25
	}
	if actualForce > knockbackMaxDistance {
		actualForce = knockbackMaxDistance
	}
	if !(actualForce > 0) {
		return
	}
	steps := int(math.Ceil(float64(actualForce / knockbackStepSize)))
	if steps < 1 {
		steps = 1
	}
	stepDist := actualForce / float32(steps)
	for i := 0; i < steps; i++ {
		nextPos := Vec2{
			X: e.Pos.X + dir.X*stepDist,
			Y: e.Pos.Y + dir.Y*stepDist,
		}
		e.Pos = resolveCollisions(nextPos, e.Radius, r.geom)
	}
}

// performMeleeAttack 权威结算近战挥砍（扇形）、前戳（有向矩形穿透、前冲微位移、雷电连锁）与 360° 震地重锤砸地（径向击退+眩晕+全向消弹）。
func (r *Room) performMeleeAttack(p *PlayerEntity, w WeaponConfig) {
	isThrust := w.Mode == FireMeleeThrust
	isSlam := w.Mode == FireMeleeSlam
	style := knight.MeleeAttackStyle_MELEE_STYLE_SLASH
	arcOrWidth := w.MeleeArcDeg
	if isThrust {
		style = knight.MeleeAttackStyle_MELEE_STYLE_THRUST
		arcOrWidth = w.MeleeHalfWidth * 2
	} else if isSlam {
		style = knight.MeleeAttackStyle_MELEE_STYLE_SLAM
		arcOrWidth = w.MeleeArcDeg
		if arcOrWidth <= 0 {
			arcOrWidth = 360
		}
	}

	dir := degToDir(p.Facing)
	preLungePos := p.Pos
	if isThrust && w.LungeDistance > 0 {
		const lungeStepSize float32 = 0.25
		lungeSteps := int(math.Ceil(float64(w.LungeDistance / lungeStepSize)))
		if lungeSteps < 1 {
			lungeSteps = 1
		}
		stepDist := w.LungeDistance / float32(lungeSteps)
		for i := 0; i < lungeSteps; i++ {
			next := Vec2{
				X: p.Pos.X + dir.X*stepDist,
				Y: p.Pos.Y + dir.Y*stepDist,
			}
			p.Pos = resolveCollisions(next, r.playerRadius, r.geom)
		}
	}

	origin := p.Pos
	actualLunge := float32(hypot(p.Pos.X-preLungePos.X, p.Pos.Y-preLungePos.Y))
	// 刺客 Lv6 被动「弹反大师」：近战范围提升，且格挡转为弹反敌弹。
	deflectActive := p.PassiveUnlocked && p.PassiveID == PassiveAssassinDeflect
	effectiveRange := w.Range
	if deflectActive {
		effectiveRange *= passiveStatFixed(p.PassiveID, PassiveStatMeleeRangeMult, 1.0)
	}
	if p.HasTalent(TalentMeleeMastery) {
		effectiveRange *= talentMeleeRangeMult
	}
	hitTest := func(targetPos Vec2, targetRadius float32) bool {
		if isThrust {
			// 从突进前起点扫掠至突进后枪尖最远位置，避免大步突进漏掉贴脸目标/子弹。
			return isCircleInOBB(preLungePos, p.Facing, actualLunge+effectiveRange, w.MeleeHalfWidth, targetPos, targetRadius)
		}
		if isSlam {
			return circlesOverlap(origin, effectiveRange, targetPos, targetRadius)
		}
		return isCircleInSector(origin, p.Facing, effectiveRange, w.MeleeArcDeg, targetPos, targetRadius)
	}

	type chainTrigger struct {
		primaryID uint32
		pos       Vec2
		damage    int32
	}
	var chains []chainTrigger

	// 1. 命中存活敌怪（伤害 + 暴击 + 安全击退 + 眩晕/感电 + 共鸣弹附魔 + 收集暴击连锁电击）
	var coopMeleeElem uint32
	if p.HasTalent(TalentCoopElementalAmmo) && r.hasNearbyStandingAlly(p, talentCoopAmmoAllyRadius) {
		coopMeleeElem = r.nextCoopCycleElement(p)
	}
	for _, e := range r.enemies {
		if !e.Alive {
			continue
		}
		if !hitTest(e.Pos, e.Radius) {
			continue
		}
		critBonus := enemyBonusCritRate(e)
		dmg, isCrit := r.calcShotDamageWithBonus(p, w, critBonus)
		primaryPos := e.Pos
		r.damageEnemyWithOptions(p.EntityID, p.UID, e, dmg, primaryPos, damageEnemyOptions{
			IsCrit:            isCrit,
			TriggerHitMarks:   true,
			SourcePos:         origin,
			HasSourcePos:      true,
			BypassFrontShield: isSlam,
		})
		if coopMeleeElem != 0 && e.Alive {
			switch coopMeleeElem {
			case uint32(knight.ElementStatusFlag_ELEMENT_STATUS_BURN):
				r.applyEnemyBurn(e, p.EntityID, p.UID, 2.5, r.calcPlayerDamage(p, burnDefaultTickDamage))
			case uint32(knight.ElementStatusFlag_ELEMENT_STATUS_FREEZE):
				r.applyEnemyFreezeBy(e, p.EntityID, p.UID, 2.0)
			case uint32(knight.ElementStatusFlag_ELEMENT_STATUS_SHOCK):
				r.applyEnemyShock(e, p.EntityID, p.UID, 2.5)
			}
		}
		if w.KnockbackForce > 0 && e.Alive {
			kbDir := dir
			if isSlam {
				dx := e.Pos.X - origin.X
				dy := e.Pos.Y - origin.Y
				if d := float32(hypot(dx, dy)); d > 1e-4 {
					kbDir = Vec2{X: dx / d, Y: dy / d}
				}
			}
			r.applyKnockback(e, kbDir, w.KnockbackForce)
		}
		if isSlam && e.Alive {
			stunDur := w.SpecialValue
			if stunDur <= 0 {
				stunDur = stunDefaultDurationSec
			}
			r.applyEnemyStun(e, stunDur)
		}
		if isThrust && w.ChainRadius > 0 && isCrit {
			if e.Alive {
				r.applyEnemyShock(e, p.EntityID, p.UID, shockDefaultDurationSec)
			}
			chains = append(chains, chainTrigger{
				primaryID: e.EntityID,
				pos:       primaryPos,
				damage:    ScaleDamage(dmg, 0.5),
			})
		}
	}

	// 1b. 雷电长矛暴击连锁电击（单层触发，严禁递归链式死循环；同时附加感电）
	for _, ch := range chains {
		for _, other := range r.enemies {
			if !other.Alive || other.EntityID == ch.primaryID {
				continue
			}
			if circlesOverlap(ch.pos, w.ChainRadius, other.Pos, other.Radius) {
				r.damageEnemyWithCrit(p.EntityID, p.UID, other, ch.damage, other.Pos, false)
				if other.Alive {
					r.applyEnemyShock(other, p.EntityID, p.UID, shockDefaultDurationSec)
				}
			}
		}
	}

	// 2. 命中可破坏矿石（跳过重甲巨像巨石掩体 204）
	for _, d := range r.destructibles {
		if !isPlayerDamageableDestructible(d) {
			continue
		}
		if !hitTest(d.Pos, d.Radius) {
			continue
		}
		dmg, isCrit := r.calcShotDamage(p, w)
		r.damageDestructibleWithCrit(p.EntityID, d, dmg, d.Pos, isCrit)
	}

	// 3. 消弹/弹反机制（仅影响敌方飞行子弹）
	var destroyedBullets uint32
	if w.CanDestroyBullets && len(r.projectiles) > 0 {
		var despawnBullets []uint32
		kept := r.projectiles[:0]
		for _, proj := range r.projectiles {
			if !proj.FromPlayer && hitTest(proj.Pos, proj.Radius) {
				destroyedBullets++
				if deflectActive {
					r.deflectEnemyProjectile(proj, p)
					kept = append(kept, proj)
					continue
				}
				despawnBullets = append(despawnBullets, proj.EntityID)
				continue
			}
			kept = append(kept, proj)
		}
		clear(r.projectiles[len(kept):])
		r.projectiles = kept
		if len(despawnBullets) > 0 {
			r.broadcastEntityDespawn(despawnBullets, knight.DespawnReason_DESPAWN_KILLED)
		}
	}
	if destroyedBullets > 0 && p.HasTalent(TalentMeleeMastery) {
		gain := int32(destroyedBullets) * talentMeleeClearEnergyPerBullet
		if gain > talentMeleeClearEnergyCap {
			gain = talentMeleeClearEnergyCap
		}
		p.RestoreEnergy(gain)
	}

	// 3b. 近战兼容交互物增幅：靠近战旗(<=2.2u)或满能/圣域光盾(<=2.2u)发射短程火焰/雷电/融合剑气
	meleeEnhanceFlags := r.tryEmitMeleeFieldWave(p, w, preLungePos, origin)

	// 4. 广播近战攻击事件（供客户端播放刀光/枪芒/消弹特效）
	r.broadcastReliable(&knight.Envelope{
		MsgId: knight.MsgId_MSG_MELEE_EVENT,
		Payload: &knight.Envelope_MeleeEvent{
			MeleeEvent: &knight.MeleeEvent{
				AttackerId:       p.EntityID,
				WeaponId:         w.ID,
				AttackStyle:      style,
				PosX:             origin.X,
				PosY:             origin.Y,
				DirAngle:         p.Facing,
				Range:            effectiveRange,
				ArcOrWidth:       arcOrWidth,
				DestroyedBullets: destroyedBullets,
				EnhanceFlags:     meleeEnhanceFlags,
			},
		},
	})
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
	var muzzleExtra float32
	if fromPlayer {
		muzzleExtra = r.weaponConfig(globalCfg.DefaultWeaponID).MuzzleOffsetTiles
	}
	return r.createProjectileFull(ownerID, ownerUID, fromPlayer, cfgID, origin, angle, speed, maxDist, radius, damage, aoeRadius, pierce, muzzleExtra)
}

func (r *Room) createProjectileFull(ownerID uint32, ownerUID uint64, fromPlayer bool, cfgID uint32, origin Vec2, angle float32, speed, maxDist, radius float32, damage int32, aoeRadius float32, pierce int, muzzleExtra float32) *ProjectileEntity {
	if pierce < 1 {
		pierce = 1
	}
	if muzzleExtra < 0 {
		muzzleExtra = 0
	}
	dir := degToDir(angle)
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
		Speed:         speed,
		Facing:        angle,
		Damage:        damage,
		Radius:        radius,
		RemainingDist: maxDist,
		AOERadius:     aoeRadius,
		PierceLeft:    pierce,
		HitEntities:   hitSet,
	}
	if r.iteratingProjectiles {
		r.pendingProjectiles = append(r.pendingProjectiles, proj)
	} else {
		r.projectiles = append(r.projectiles, proj)
	}
	return proj
}

func (r *Room) steerHomingProjectile(proj *ProjectileEntity, dtSec float32) {
	if proj.HomingTurnRateDeg <= 0 || !proj.FromPlayer || proj.RemainingDist <= 0 || dtSec <= 0 {
		return
	}
	maxRangeSq := proj.RemainingDist * proj.RemainingDist
	var (
		hasTarget bool
		targetPos Vec2
		bestD2    = maxRangeSq
	)
	for _, e := range r.enemies {
		if !e.Alive {
			continue
		}
		d2 := distSq(proj.Pos, e.Pos)
		if d2 <= bestD2 {
			bestD2 = d2
			targetPos = e.Pos
			hasTarget = true
		}
	}
	if !hasTarget {
		for _, d := range r.destructibles {
			if !isPlayerDamageableDestructible(d) {
				continue
			}
			d2 := distSq(proj.Pos, d.Pos)
			if d2 <= bestD2 {
				bestD2 = d2
				targetPos = d.Pos
				hasTarget = true
			}
		}
	}
	if !hasTarget || bestD2 < 1e-8 {
		return
	}
	desiredAngle := angleDeg(proj.Pos, targetPos)
	delta := normalizeAngleDeg(desiredAngle - proj.Facing)
	maxTurn := proj.HomingTurnRateDeg * dtSec
	if delta > maxTurn {
		delta = maxTurn
	} else if delta < -maxTurn {
		delta = -maxTurn
	}
	proj.Facing = normalizeAngleDeg(proj.Facing + delta)
	speed := proj.Speed
	if speed <= 0 {
		speed = float32(hypot(proj.Vel.X, proj.Vel.Y))
	}
	dir := degToDir(proj.Facing)
	proj.Vel = Vec2{X: dir.X * speed, Y: dir.Y * speed}
}

func (r *Room) turnBoomerangAround(proj *ProjectileEntity, turnPos, wallNormal Vec2) {
	const pushEps float32 = 0.04
	if wallNormal.X != 0 || wallNormal.Y != 0 {
		wallR := projectileWallRadius(proj.Radius)
		proj.Pos = clampToRoomBounds(Vec2{
			X: turnPos.X + wallNormal.X*pushEps,
			Y: turnPos.Y + wallNormal.Y*pushEps,
		}, wallR, r.geom)
	} else {
		proj.Pos = turnPos
	}
	proj.BoomerangReturning = true
	proj.BoomerangReturnTimer = boomerangReturnTimeout
	proj.BoomerangReturnPassFlags = 0
	// 折返瞬间清空 HitEntities、SplashHitEntities 与 PassedFields，支持回程二次穿透敌怪与双穿战旗/棱镜。
	if proj.HitEntities != nil {
		clear(proj.HitEntities)
	} else {
		proj.HitEntities = make(map[uint32]struct{}, 8)
	}
	if proj.SplashHitEntities != nil {
		clear(proj.SplashHitEntities)
	}
	if proj.PassedFields != nil {
		clear(proj.PassedFields)
	}
	proj.PierceLeft = 99
	if proj.MaxRange > 0 {
		proj.RemainingDist = proj.MaxRange * 2.5
	} else {
		proj.RemainingDist = 24.0
	}
}

func (r *Room) applyProjectileHitEffects(proj *ProjectileEntity, e *EnemyEntity) {
	if r.phase == phaseClosed || proj == nil || !proj.FromPlayer || e == nil || !e.Alive {
		return
	}
	flameFlag := uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME)
	shockFlags := uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_THUNDER | knight.ProjectileEnhanceFlag_ENHANCE_FLAG_ARCANE)

	if proj.EnhanceFlags&flameFlag != 0 {
		burnTick := r.calcFieldDamage(proj.OwnerUID, burnDefaultTickDamage)
		r.applyEnemyBurn(e, proj.OwnerID, proj.OwnerUID, burnDefaultDurationSec, burnTick)
	} else if proj.ElementType == uint32(knight.ElementStatusFlag_ELEMENT_STATUS_BURN) {
		dur := proj.ElementDuration
		if dur <= 0 {
			dur = burnDefaultDurationSec
		}
		burnTick := r.calcFieldDamage(proj.OwnerUID, burnDefaultTickDamage)
		r.applyEnemyBurn(e, proj.OwnerID, proj.OwnerUID, dur, burnTick)
	}

	if proj.ElementType == uint32(knight.ElementStatusFlag_ELEMENT_STATUS_FREEZE) {
		dur := proj.ElementDuration
		if dur <= 0 {
			dur = freezeDefaultDurationSec
		}
		r.applyEnemyFreezeBy(e, proj.OwnerID, proj.OwnerUID, dur)
	}

	if proj.EnhanceFlags&shockFlags != 0 || proj.ElementType == uint32(knight.ElementStatusFlag_ELEMENT_STATUS_SHOCK) {
		dur := shockDefaultDurationSec
		if proj.ElementType == uint32(knight.ElementStatusFlag_ELEMENT_STATUS_SHOCK) && proj.ElementDuration > 0 {
			dur = proj.ElementDuration
		}
		r.applyEnemyShock(e, proj.OwnerID, proj.OwnerUID, dur)
	}

	if proj.ElementType == uint32(knight.ElementStatusFlag_ELEMENT_STATUS_POISON) {
		dur := proj.ElementDuration
		if dur <= 0 {
			dur = poisonDefaultDurationSec
		}
		poisonTick := r.calcFieldDamage(proj.OwnerUID, poisonDefaultTickDamage)
		r.applyEnemyPoison(e, proj.OwnerID, proj.OwnerUID, dur, poisonTick)
	}

	if proj.IsFlareMark {
		dur := proj.FlareMarkDuration
		if dur <= 0 {
			dur = flareMarkDefaultDuration
		}
		r.applyEnemyFlareMark(e, dur)
	}
}

func (r *Room) triggerProjectileAOE(proj *ProjectileEntity, center Vec2, damage int32, isCrit bool) {
	if proj.FromPlayer {
		dedupSplash := proj.PierceLeft > 1 || proj.IsBoomerang || proj.SplashHitEntities != nil
		if dedupSplash && proj.SplashHitEntities == nil {
			proj.SplashHitEntities = make(map[uint32]struct{}, 8)
		}
		for _, e := range r.enemies {
			if !e.Alive {
				continue
			}
			if dedupSplash {
				if _, already := proj.SplashHitEntities[e.EntityID]; already {
					continue
				}
			}
			if circlesOverlap(center, proj.AOERadius, e.Pos, e.Radius) {
				if dedupSplash {
					proj.SplashHitEntities[e.EntityID] = struct{}{}
				}
				r.damageEnemyWithOptions(proj.OwnerID, proj.OwnerUID, e, damage, e.Pos, damageEnemyOptions{
					IsCrit:            isCrit,
					TriggerHitMarks:   true,
					BypassFrontShield: true,
				})
				r.applyProjectileHitEffects(proj, e)
				if r.phase == phaseClosed {
					return
				}
			}
		}
		for _, d := range r.destructibles {
			if !isPlayerDamageableDestructible(d) {
				continue
			}
			if dedupSplash {
				if _, already := proj.SplashHitEntities[d.EntityID]; already {
					continue
				}
			}
			if circlesOverlap(center, proj.AOERadius, d.Pos, d.Radius) {
				if dedupSplash {
					proj.SplashHitEntities[d.EntityID] = struct{}{}
				}
				r.damageDestructibleWithCrit(proj.OwnerID, d, damage, d.Pos, isCrit)
			}
		}
		return
	}
	r.triggerAOEWithCrit(proj.OwnerID, proj.OwnerUID, false, center, proj.AOERadius, damage, isCrit)
}

func (r *Room) triggerGravityPull(actorID uint32, center Vec2, radius float32) {
	if r.phase == phaseClosed || radius <= 0 {
		return
	}
	for _, e := range r.enemies {
		if !e.Alive {
			continue
		}
		if !circlesOverlap(center, radius, e.Pos, e.Radius) {
			continue
		}
		dx := center.X - e.Pos.X
		dy := center.Y - e.Pos.Y
		dist := float32(hypot(dx, dy))
		if dist <= 0.05 {
			continue
		}
		maxPull := gravityPullMaxNormal
		if e.IsBoss {
			maxPull = gravityPullMaxBoss
		}
		pullDist := dist
		if pullDist > maxPull {
			pullDist = maxPull
		}
		dir := Vec2{X: dx / dist, Y: dy / dist}
		steps := int(math.Ceil(float64(pullDist / gravityPullStepSize)))
		if steps < 1 {
			steps = 1
		}
		stepDist := pullDist / float32(steps)
		for i := 0; i < steps; i++ {
			nextPos := Vec2{
				X: e.Pos.X + dir.X*stepDist,
				Y: e.Pos.Y + dir.Y*stepDist,
			}
			e.Pos = resolveCollisions(nextPos, e.Radius, r.geom)
		}
	}
	r.broadcastComboEvent(knight.ComboEventKind_COMBO_GRAVITY_PULL, center, radius, actorID, 0)
}

func (r *Room) tryHealBoltHitAlly(proj *ProjectileEntity, prevPos, nextPos Vec2) bool {
	if !proj.FromPlayer || !proj.IsHealBolt {
		return false
	}
	hitR := float64(proj.Radius + r.playerRadius)
	hitRSq := hitR * hitR
	var bestAlly *PlayerEntity
	bestD2 := float32(math.MaxFloat32)
	for _, ally := range r.players {
		if ally.EntityID == proj.OwnerID || ally.UID == proj.OwnerUID || !ally.Alive || ally.Downed {
			continue
		}
		// 仅命中缺血或缺盾队友；满血满盾自动穿透。
		if ally.HP >= ally.MaxHP && ally.Shield >= ally.MaxShield {
			continue
		}
		if distPointToSegmentSq(ally.Pos, prevPos, nextPos) <= hitRSq {
			d2 := distSq(prevPos, ally.Pos)
			if bestAlly == nil || d2 < bestD2 {
				bestD2 = d2
				bestAlly = ally
			}
		}
	}
	if bestAlly == nil {
		return false
	}
	bestAlly.RestoreHP(proj.HealHPAmount)
	bestAlly.RestoreShield(proj.HealShieldAmount)
	r.broadcastComboEvent(knight.ComboEventKind_COMBO_ALLY_HEAL, bestAlly.Pos, healBoltComboRadius, proj.OwnerID, bestAlly.EntityID)
	return true
}

func (r *Room) tickProjectiles(dtSec float32) {
	if len(r.projectiles) == 0 {
		return
	}
	const bouncePushEpsilon float32 = 0.02
	var despawnLifetime []uint32
	var despawnKilled []uint32
	var extraProjectiles []*ProjectileEntity
	var extraSpawns []*knight.EntityState

	r.iteratingProjectiles = true
	kept := r.projectiles[:0]
	for _, proj := range r.projectiles {
		if r.phase == phaseClosed {
			break
		}
		if proj.ShockwaveCleared {
			despawnKilled = append(despawnKilled, proj.EntityID)
			continue
		}

		// 0a. 感应毒雷（FireMine）：先滑行 0.35s 后原地武装，存活敌怪进入 2.2u 触发 2.6u 毒雾 AOE + 中毒
		if proj.IsMine {
			if !proj.MineArmed {
				prevPos := proj.Pos
				stepX := proj.Vel.X * dtSec
				stepY := proj.Vel.Y * dtSec
				nextPos := Vec2{X: prevPos.X + stepX, Y: prevPos.Y + stepY}
				proj.RemainingDist -= float32(hypot(stepX, stepY))
				proj.MineSlideTimer -= dtSec
				wallR := projectileWallRadius(proj.Radius)
				if wallHitPos, _, hitWall := sweepCircleAgainstWallsWithNormal(prevPos, nextPos, wallR, r.geom); hitWall {
					proj.Pos = wallHitPos
					proj.Vel = Vec2{}
					proj.MineArmed = true
				} else {
					proj.Pos = nextPos
					fieldConsumed, splitProjs := r.onProjectilePassFields(proj, prevPos, nextPos, len(extraProjectiles))
					if len(splitProjs) > 0 {
						extraProjectiles = append(extraProjectiles, splitProjs...)
						for _, sp := range splitProjs {
							extraSpawns = append(extraSpawns, sp.toProto())
						}
					}
					if fieldConsumed {
						despawnKilled = append(despawnKilled, proj.EntityID)
						continue
					}
					if proj.MineSlideTimer <= 0 || proj.RemainingDist <= 0 {
						proj.Vel = Vec2{}
						proj.MineArmed = true
					}
				}
			}
			if proj.MineArmed {
				proj.MineLifetime -= dtSec
				triggerR := proj.MineTriggerRadius
				if triggerR <= 0 {
					triggerR = mineDefaultTriggerRad
				}
				triggerR2 := triggerR * triggerR
				triggered := false
				for _, e := range r.enemies {
					if e.Alive && distSq(proj.Pos, e.Pos) <= triggerR2 {
						triggered = true
						break
					}
				}
				if triggered {
					if proj.AOERadius <= 0 {
						proj.AOERadius = mineDefaultAOERad
					}
					r.triggerProjectileAOE(proj, proj.Pos, proj.Damage, proj.IsCrit)
					if r.phase == phaseClosed {
						break
					}
					despawnKilled = append(despawnKilled, proj.EntityID)
					continue
				}
				if proj.MineLifetime <= 0 {
					despawnLifetime = append(despawnLifetime, proj.EntityID)
					continue
				}
			}
			kept = append(kept, proj)
			continue
		}

		// 0b. 回旋飞刃折返态（BoomerangReturning）：追踪施法者，二次穿透敌怪与交互物，回手 <= 0.9u 或超时销毁
		if proj.IsBoomerang && proj.BoomerangReturning {
			proj.BoomerangReturnTimer -= dtSec
			owner, ok := r.byUID[proj.OwnerUID]
			if !ok || owner == nil || !owner.Alive || owner.Downed || proj.BoomerangReturnTimer <= 0 {
				despawnLifetime = append(despawnLifetime, proj.EntityID)
				continue
			}
			d := float32(hypot(owner.Pos.X-proj.Pos.X, owner.Pos.Y-proj.Pos.Y))
			if d <= boomerangCatchRadius {
				despawnLifetime = append(despawnLifetime, proj.EntityID)
				continue
			}
			dir := Vec2{X: (owner.Pos.X - proj.Pos.X) / d, Y: (owner.Pos.Y - proj.Pos.Y) / d}
			speed := proj.Speed
			if speed <= 0 {
				speed = 17.0
			}
			proj.Vel = Vec2{X: dir.X * speed, Y: dir.Y * speed}
			proj.Facing = angleDeg(proj.Pos, owner.Pos)

			prevPos := proj.Pos
			stepDist := speed * dtSec
			caughtThisStep := false
			var nextPos Vec2
			if stepDist >= d-boomerangCatchRadius {
				nextPos = owner.Pos
				caughtThisStep = true
			} else {
				nextPos = Vec2{X: prevPos.X + dir.X*stepDist, Y: prevPos.Y + dir.Y*stepDist}
			}
			proj.Pos = nextPos

			fieldConsumed, splitProjs := r.onProjectilePassFields(proj, prevPos, nextPos, len(extraProjectiles))
			if len(splitProjs) > 0 {
				extraProjectiles = append(extraProjectiles, splitProjs...)
				for _, sp := range splitProjs {
					extraSpawns = append(extraSpawns, sp.toProto())
				}
			}
			if fieldConsumed {
				despawnKilled = append(despawnKilled, proj.EntityID)
				continue
			}

			for _, e := range r.enemies {
				if !e.Alive {
					continue
				}
				if proj.HitEntities != nil {
					if _, already := proj.HitEntities[e.EntityID]; already {
						continue
					}
				}
				hitR := float64(proj.Radius + e.Radius)
				if distPointToSegmentSq(e.Pos, prevPos, nextPos) <= hitR*hitR {
					if proj.HitEntities != nil {
						proj.HitEntities[e.EntityID] = struct{}{}
					}
					hitDmg := proj.Damage
					hitCrit := proj.IsCrit
					if !hitCrit {
						if bonus := enemyBonusCritRate(e); bonus > 0 && r.rng != nil && r.rng.Float32() < bonus {
							hitDmg = ScaleDamage(hitDmg, 2.0)
							hitCrit = true
						}
					}
					if proj.AOERadius > 0 {
						r.triggerProjectileAOE(proj, proj.Pos, hitDmg, hitCrit)
					} else {
						sourcePos := prevPos
						if distSq(e.Pos, sourcePos) < 1e-4 {
							dDir := degToDir(proj.Facing)
							sourcePos = Vec2{X: e.Pos.X - dDir.X, Y: e.Pos.Y - dDir.Y}
						}
						r.damageEnemyWithOptions(proj.OwnerID, proj.OwnerUID, e, hitDmg, e.Pos, damageEnemyOptions{
							IsCrit:            hitCrit,
							TriggerHitMarks:   true,
							SourcePos:         sourcePos,
							HasSourcePos:      true,
							BypassFrontShield: true,
						})
						r.applyProjectileHitEffects(proj, e)
					}
					if r.phase == phaseClosed {
						break
					}
				}
			}
			if r.phase == phaseClosed {
				break
			}
			for _, dest := range r.destructibles {
				if !isPlayerDamageableDestructible(dest) {
					continue
				}
				if proj.HitEntities != nil {
					if _, already := proj.HitEntities[dest.EntityID]; already {
						continue
					}
				}
				hitR := float64(proj.Radius + dest.Radius)
				if distPointToSegmentSq(dest.Pos, prevPos, nextPos) <= hitR*hitR {
					if proj.HitEntities != nil {
						proj.HitEntities[dest.EntityID] = struct{}{}
					}
					if proj.AOERadius > 0 {
						r.triggerProjectileAOE(proj, proj.Pos, proj.Damage, proj.IsCrit)
					} else {
						r.damageDestructibleWithCrit(proj.OwnerID, dest, proj.Damage, dest.Pos, proj.IsCrit)
					}
				}
			}
			if caughtThisStep || distSq(proj.Pos, owner.Pos) <= boomerangCatchRadius*boomerangCatchRadius {
				despawnLifetime = append(despawnLifetime, proj.EntityID)
				continue
			}
			kept = append(kept, proj)
			continue
		}

		// 0. 追踪弹转向（如元素法杖：有上限角速度转向最近存活敌怪/矿石）
		if proj.HomingTurnRateDeg > 0 {
			r.steerHomingProjectile(proj, dtSec)
		}

		prevPos := proj.Pos
		stepX := proj.Vel.X * dtSec
		stepY := proj.Vel.Y * dtSec
		nextPos := Vec2{X: prevPos.X + stepX, Y: prevPos.Y + stepY}
		proj.RemainingDist -= float32(hypot(stepX, stepY))

		// 1. 扫掠碰墙检测（紧凑半径 + 线段求交，支持法线反弹与回旋飞刃撞墙折返）
		wallR := projectileWallRadius(proj.Radius)
		if wallHitPos, normal, hitWall := sweepCircleAgainstWallsWithNormal(prevPos, nextPos, wallR, r.geom); hitWall {
			if proj.IsBoomerang {
				r.turnBoomerangAround(proj, wallHitPos, normal)
				kept = append(kept, proj)
				continue
			}
			if proj.BounceLeft > 0 {
				dot := proj.Vel.X*normal.X + proj.Vel.Y*normal.Y
				if dot < 0 {
					proj.Vel.X -= 2 * dot * normal.X
					proj.Vel.Y -= 2 * dot * normal.Y
				}
				proj.Facing = float32(math.Atan2(float64(proj.Vel.Y), float64(proj.Vel.X)) * 180.0 / math.Pi)
				proj.Pos = clampToRoomBounds(Vec2{
					X: wallHitPos.X + normal.X*bouncePushEpsilon,
					Y: wallHitPos.Y + normal.Y*bouncePushEpsilon,
				}, wallR, r.geom)
				proj.BounceLeft--
				clear(proj.HitEntities)
				clear(proj.SplashHitEntities)
				if proj.RemainingDist <= 0 {
					if proj.AOERadius > 0 {
						r.triggerProjectileAOE(proj, proj.Pos, proj.Damage, proj.IsCrit)
						if r.phase == phaseClosed {
							break
						}
					}
					if proj.IsGravityPull {
						r.triggerGravityPull(proj.OwnerID, proj.Pos, proj.GravityPullRadius)
					}
					despawnLifetime = append(despawnLifetime, proj.EntityID)
					continue
				}
				kept = append(kept, proj)
				continue
			}
			proj.Pos = wallHitPos
			if proj.AOERadius > 0 {
				r.triggerProjectileAOE(proj, proj.Pos, proj.Damage, proj.IsCrit)
				if r.phase == phaseClosed {
					break
				}
			}
			if proj.IsGravityPull {
				r.triggerGravityPull(proj.OwnerID, proj.Pos, proj.GravityPullRadius)
			}
			despawnLifetime = append(despawnLifetime, proj.EntityID)
			continue
		}
		proj.Pos = nextPos

		// 1b. 战场交互物穿越 Hook（烈焰战旗/奥术棱镜/单向转换光盾）
		fieldConsumed, splitProjs := r.onProjectilePassFields(proj, prevPos, nextPos, len(extraProjectiles))
		if len(splitProjs) > 0 {
			extraProjectiles = append(extraProjectiles, splitProjs...)
			for _, sp := range splitProjs {
				extraSpawns = append(extraSpawns, sp.toProto())
			}
		}
		if fieldConsumed {
			despawnKilled = append(despawnKilled, proj.EntityID)
			continue
		}

		// 1c. 圣光医疗枪友方优先检测：命中缺血或缺盾队友即治疗并销毁，满状态穿透
		if proj.IsHealBolt && r.tryHealBoltHitAlly(proj, prevPos, nextPos) {
			despawnKilled = append(despawnKilled, proj.EntityID)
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
					sourcePos := prevPos
					if distSq(e.Pos, sourcePos) < 1e-4 {
						dDir := degToDir(proj.Facing)
						sourcePos = Vec2{X: e.Pos.X - dDir.X, Y: e.Pos.Y - dDir.Y}
					}
					isPierceOrThunder := proj.PierceLeft > 1 || proj.IsBoomerang || (proj.EnhanceFlags&uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_THUNDER) != 0)
					shieldBlocked := e.ConfigID == EnemyConfigShieldbearer && proj.AOERadius <= 0 && !isPierceOrThunder && isFromEnemyFront(e, sourcePos, shieldbearerFrontHalfArcDeg)

					hitDmg := proj.Damage
					hitCrit := proj.IsCrit
					if !hitCrit {
						if bonus := enemyBonusCritRate(e); bonus > 0 && r.rng != nil && r.rng.Float32() < bonus {
							hitDmg = ScaleDamage(hitDmg, 2.0)
							hitCrit = true
							// 弱点信标/信号枪触发暴击时，同步联动游侠 Lv6 被动「致命穿透」补 +1 穿透（被重盾正面格挡时不穿透）。
							if !shieldBlocked && proj.OwnerUID != 0 {
								if owner, ok := r.byUID[proj.OwnerUID]; ok && owner.PassiveUnlocked && owner.PassiveID == PassiveRangerCritPierce {
									proj.PierceLeft += passiveStatInt(owner.PassiveID, PassiveStatCritPierceBonus, 1)
									if proj.HitEntities == nil {
										proj.HitEntities = make(map[uint32]struct{}, proj.PierceLeft)
									}
									proj.HitEntities[e.EntityID] = struct{}{}
								}
							}
						}
					}
					if proj.AOERadius > 0 {
						r.triggerProjectileAOE(proj, proj.Pos, hitDmg, hitCrit)
					} else {
						r.damageEnemyWithOptions(proj.OwnerID, proj.OwnerUID, e, hitDmg, proj.Pos, damageEnemyOptions{
							IsCrit:            hitCrit,
							TriggerHitMarks:   true,
							SourcePos:         sourcePos,
							HasSourcePos:      true,
							BypassFrontShield: isPierceOrThunder,
						})
						r.applyProjectileHitEffects(proj, e)
					}
					if r.phase == phaseClosed {
						break
					}
					if proj.IsGravityPull {
						r.triggerGravityPull(proj.OwnerID, proj.Pos, proj.GravityPullRadius)
					}
					if shieldBlocked {
						proj.PierceLeft = 0
						consumed = true
						break
					}
					proj.PierceLeft--
					if proj.PierceLeft <= 0 {
						consumed = true
						break
					}
				}
			}
			if r.phase == phaseClosed {
				break
			}
			if !consumed {
				for _, d := range r.destructibles {
					if !isPlayerDamageableDestructible(d) {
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
							r.triggerProjectileAOE(proj, proj.Pos, proj.Damage, proj.IsCrit)
						} else {
							r.damageDestructibleWithCrit(proj.OwnerID, d, proj.Damage, proj.Pos, proj.IsCrit)
						}
						if proj.IsGravityPull {
							r.triggerGravityPull(proj.OwnerID, proj.Pos, proj.GravityPullRadius)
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
			// 先检测敌方弹道与存活重甲巨像巨石掩体（204）的线段碰撞，防穿隧并拦截掩体后玩家受击。
			for _, d := range r.destructibles {
				if !d.Alive || d.ConfigID != DestructibleConfigColossusBoulder {
					continue
				}
				hitR := float64(proj.Radius + d.Radius)
				if distPointToSegmentSq(d.Pos, prevPos, proj.Pos) <= hitR*hitR {
					consumed = true
					r.damageDestructibleWithCrit(proj.OwnerID, d, proj.Damage, proj.Pos, false)
					break
				}
			}
			if r.phase == phaseClosed {
				break
			}
			if !consumed {
				for _, p := range r.players {
					if !p.Alive || p.Downed || p.InvulnTimer > 0 {
						continue
					}
					if circlesOverlap(proj.Pos, proj.Radius, p.Pos, r.playerRadius) {
						consumed = true
						r.damagePlayer(proj.OwnerID, p, proj.Damage, proj.Pos)
						if r.phase != phaseClosed && p.Alive && !p.Downed {
							r.applyEnemyProjectileStatusToPlayer(proj, p)
						}
						break
					}
				}
			}
			if r.phase == phaseClosed {
				break
			}
		}

		if consumed {
			despawnKilled = append(despawnKilled, proj.EntityID)
			continue
		}

		// 3. 射程到期（回旋飞刃不销毁而转入折返态）
		if proj.RemainingDist <= 0 {
			if proj.IsBoomerang {
				r.turnBoomerangAround(proj, proj.Pos, Vec2{})
				kept = append(kept, proj)
				continue
			}
			if proj.AOERadius > 0 {
				r.triggerProjectileAOE(proj, proj.Pos, proj.Damage, proj.IsCrit)
				if r.phase == phaseClosed {
					break
				}
			}
			if proj.IsGravityPull {
				r.triggerGravityPull(proj.OwnerID, proj.Pos, proj.GravityPullRadius)
			}
			despawnLifetime = append(despawnLifetime, proj.EntityID)
			continue
		}

		kept = append(kept, proj)
	}
	r.iteratingProjectiles = false
	if r.phase == phaseClosed {
		clear(r.pendingProjectiles)
		r.pendingProjectiles = r.pendingProjectiles[:0]
		return
	}
	clear(r.projectiles[len(kept):])
	r.projectiles = kept
	if len(r.projectiles) > 0 {
		filtered := r.projectiles[:0]
		for _, proj := range r.projectiles {
			if proj.ShockwaveCleared {
				despawnKilled = append(despawnKilled, proj.EntityID)
				continue
			}
			filtered = append(filtered, proj)
		}
		clear(r.projectiles[len(filtered):])
		r.projectiles = filtered
	}
	if len(r.pendingProjectiles) > 0 {
		r.projectiles = append(r.projectiles, r.pendingProjectiles...)
		clear(r.pendingProjectiles)
		r.pendingProjectiles = r.pendingProjectiles[:0]
	}
	if len(extraProjectiles) > 0 {
		r.projectiles = append(r.projectiles, extraProjectiles...)
		r.broadcastEntitySpawn(extraSpawns)
	}

	if len(despawnKilled) > 0 {
		r.broadcastEntityDespawn(despawnKilled, knight.DespawnReason_DESPAWN_KILLED)
	}
	if len(despawnLifetime) > 0 {
		r.broadcastEntityDespawn(despawnLifetime, knight.DespawnReason_DESPAWN_LIFETIME_END)
	}
}

func (r *Room) triggerAOE(attackerID uint32, attackerUID uint64, fromPlayer bool, center Vec2, radius float32, damage int32) {
	r.triggerAOEWithCrit(attackerID, attackerUID, fromPlayer, center, radius, damage, false)
}

func (r *Room) triggerAOEWithCrit(attackerID uint32, attackerUID uint64, fromPlayer bool, center Vec2, radius float32, damage int32, isCrit bool) {
	if fromPlayer {
		for _, e := range r.enemies {
			if !e.Alive {
				continue
			}
			if circlesOverlap(center, radius, e.Pos, e.Radius) {
				r.damageEnemyWithOptions(attackerID, attackerUID, e, damage, e.Pos, damageEnemyOptions{
					IsCrit:            isCrit,
					TriggerHitMarks:   true,
					BypassFrontShield: true,
				})
			}
		}
		for _, d := range r.destructibles {
			if !isPlayerDamageableDestructible(d) {
				continue
			}
			if circlesOverlap(center, radius, d.Pos, d.Radius) {
				r.damageDestructibleWithCrit(attackerID, d, damage, d.Pos, isCrit)
			}
		}
		return
	}
	for _, p := range r.players {
		if !p.Alive || p.Downed || p.InvulnTimer > 0 {
			continue
		}
		if circlesOverlap(center, radius, p.Pos, r.playerRadius) {
			r.damagePlayer(attackerID, p, damage, p.Pos)
			if r.phase == phaseClosed {
				return
			}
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

type damageEnemyOptions struct {
	IsCrit            bool
	TriggerHitMarks   bool
	SourcePos         Vec2
	HasSourcePos      bool
	BypassFrontShield bool
	BypassReductions  bool
	DamageFlags       uint32
}

func (r *Room) damageEnemy(attackerID uint32, attackerUID uint64, e *EnemyEntity, rawDamage int32, hitPos Vec2) {
	r.damageEnemyWithOptions(attackerID, attackerUID, e, rawDamage, hitPos, damageEnemyOptions{TriggerHitMarks: true})
}

func (r *Room) damageEnemyWithCrit(attackerID uint32, attackerUID uint64, e *EnemyEntity, rawDamage int32, hitPos Vec2, isCrit bool) {
	r.damageEnemyWithOptions(attackerID, attackerUID, e, rawDamage, hitPos, damageEnemyOptions{IsCrit: isCrit, TriggerHitMarks: true})
}

func (r *Room) damageEnemyWithOptions(attackerID uint32, attackerUID uint64, e *EnemyEntity, rawDamage int32, hitPos Vec2, opts damageEnemyOptions) {
	if r.phase == phaseClosed || !e.Alive || rawDamage <= 0 {
		return
	}
	// 虚空母巢水晶无敌护盾期间免疫一切伤害（GM 清怪等 BypassReductions 除外）
	if e.InvulnActive && !opts.BypassReductions {
		return
	}
	shouldShockChain := opts.TriggerHitMarks && e.ShockTimer > 0 && e.ShockChainCD <= 0
	shockOrigin := e.Pos
	shockTargetID := e.EntityID
	if shouldShockChain {
		e.ShockChainCD = shockChainThrottleSec
	}

	sourcePos := opts.SourcePos
	hasSourcePos := opts.HasSourcePos
	if !hasSourcePos && opts.TriggerHitMarks && attackerUID != 0 {
		if p, ok := r.byUID[attackerUID]; ok {
			sourcePos = p.Pos
			hasSourcePos = true
		}
	}

	isCrit := opts.IsCrit
	dmg := rawDamage
	if e.ShadowMarkTimer > 0 {
		dmg = ScaleDamage(dmg, shadowMarkDamageMult)
	}
	if e.PoisonTimer > 0 {
		dmg = ScaleDamage(dmg, poisonVulnerabilityMult)
	}
	if e.VulnerableTimer > 0 && e.VulnerableMult > 1.0 {
		dmg = ScaleDamage(dmg, e.VulnerableMult)
	}
	if !opts.BypassReductions {
		if e.ConfigID == EnemyConfigShieldbearer && !opts.BypassFrontShield && hasSourcePos && isFromEnemyFront(e, sourcePos, shieldbearerFrontHalfArcDeg) {
			dmg = ScaleDamage(dmg, 1.0-shieldbearerFrontReduction)
		}
		if e.ConfigID == EnemyConfigBossColossus && hasSourcePos {
			if isFromEnemyFront(e, sourcePos, colossusFrontHalfArcDeg) {
				dmg = ScaleDamage(dmg, 1.0-colossusFrontReduction)
			} else if isFromEnemyBack(e, sourcePos, colossusBackHalfArcDeg) {
				dmg = ScaleDamage(dmg, colossusBackWeakpoint)
			}
		}
		if e.BossMechFlags&uint32(knight.BossMechFlag_BOSS_MECH_TOTEM_LINKED) != 0 {
			if e.ConfigID == EnemyConfigBossTwinFlame || e.ConfigID == EnemyConfigBossTwinFrost {
				dmg = ScaleDamage(dmg, 1.0-twinLinkDamageReduction)
			} else {
				dmg = ScaleDamage(dmg, 1.0-totemLinkDamageReduction)
			}
		}
		if e.ShieldTimer > 0 {
			dmg = applyShieldReduction(dmg)
		}
	}
	damageFlags := opts.DamageFlags
	isDoT := damageFlags&uint32(knight.DamageFeedbackFlag_DAMAGE_FEEDBACK_DOT_BURN|knight.DamageFeedbackFlag_DAMAGE_FEEDBACK_DOT_POISON) != 0
	if !isDoT && (e.PoisonTimer > 0 || (e.VulnerableTimer > 0 && e.VulnerableMult > 1.0)) {
		damageFlags |= uint32(knight.DamageFeedbackFlag_DAMAGE_FEEDBACK_VULNERABLE_AMP)
	}

	actual := dmg
	if actual > e.HP {
		actual = e.HP
	}
	e.HP -= actual
	if !isDoT {
		e.DamagedTimer = globalCfg.EnemyHitFlashSec
	}

	if attackerUID != 0 {
		if p, ok := r.byUID[attackerUID]; ok {
			p.DamageDealt += actual
		}
	}

	r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_DamageEvent{
		DamageEvent: &knight.DamageEvent{
			AttackerId:  attackerID,
			TargetId:    e.EntityID,
			PosX:        hitPos.X,
			PosY:        hitPos.Y,
			NewHp:       e.HP,
			Damage:      actual,
			IsCrit:      isCrit,
			DamageFlags: damageFlags,
		},
	}})

	// 天赋 2（暴击回蓝）：暴击命中敌怪回 +4 能量（0.25s 节流）
	r.onCritHitEnergy(attackerUID, isCrit)

	if e.IsBoss && !e.Phase2 && e.HP > 0 {
		cfg := r.enemyConfig(e.ConfigID, true)
		phase2Ratio := cfg.StatFixed(EnemyStatPhase2HpRatio, 0)
		if phase2Ratio > 0 && float32(e.HP) <= float32(e.MaxHP)*phase2Ratio {
			e.Phase2 = true
			if shieldDur := cfg.StatFixed(EnemyStatPhase2ShieldDurationMs, 0); shieldDur > 0 {
				e.ShieldTimer = shieldDur
			}
			r.onBossEnterPhase2(e)
		}
	}

	if e.HP <= 0 {
		e.HP = 0
		e.Alive = false
		allBossesDefeated := e.IsBoss && !r.hasAliveBoss()
		if e.IsBoss {
			if attackerUID != 0 {
				if p, ok := r.byUID[attackerUID]; ok {
					p.Kills++
				}
			}
			if allBossesDefeated {
				for _, pl := range r.players {
					if pl.Alive {
						pl.BossKills++
					}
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
		// 天赋 10（协战护盾）：队友或自己击杀敌怪恢复 +6 护盾（1.0s 节流）
		r.onEnemyKilledAssistShield(attackerUID)
		// 法师 Lv6 被动「奥术虹吸」：暴击击杀敌怪恢复能量。
		if isCrit && attackerUID != 0 {
			if killer, ok := r.byUID[attackerUID]; ok && killer.PassiveUnlocked && killer.PassiveID == PassiveMageArcaneSiphon {
				killer.RestoreEnergy(passiveStatInt32(killer.PassiveID, PassiveStatEnergyRestore, 0))
			}
		}
		// 游侠弱点信标：即使第 8 击直接致死也必须触发引爆 AOE 与冷却返还（DoT 不计入命中层数）。
		if opts.TriggerHitMarks {
			r.onEnemyHitMarks(attackerUID, e)
		}
		// 刺客暗影裂痕死亡爆发：360° 飞镖 + 减冷却。
		r.onEnemyDeathMarks(e)
		// 天赋 15（元素剧变）：击杀携带元素异常的敌怪时引发 2.8u 元素瘟疫新星并传染异常。
		r.tryTriggerCatalystDeathNova(attackerID, attackerUID, e)
		if e.IsBoss {
			if allBossesDefeated {
				r.dropLootForBoss(e)
			} else {
				r.dropResourcesForEnemy(e)
			}
		} else {
			r.dropResourcesForEnemy(e)
		}
		r.onD3EnemyKilled(e)
	} else if opts.TriggerHitMarks {
		// 游侠弱点信标命中累计与满 8 层引爆（DoT 不计入命中层数）。
		r.onEnemyHitMarks(attackerUID, e)
	}
	if shouldShockChain && r.phase != phaseClosed {
		r.triggerShockChain(attackerID, attackerUID, shockTargetID, shockOrigin, rawDamage)
	}
}

func (r *Room) damagePlayer(attackerID uint32, p *PlayerEntity, rawDamage int32, hitPos Vec2) {
	if !p.Alive || p.Downed || p.InvulnTimer > 0 || rawDamage <= 0 {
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
	hadShield := p.Shield > 0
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
	// 骑士 Lv6 被动「破盾庇护」：破盾瞬间获得无敌帧（与防溢出保护叠加）。
	shieldBroken := hadShield && p.Shield == 0
	if shieldBroken && p.PassiveUnlocked && p.PassiveID == PassiveKnightShieldBreak {
		if invuln := passiveStatFixed(p.PassiveID, PassiveStatShieldBreakInvulnMs, 0); p.InvulnTimer < invuln {
			p.InvulnTimer = invuln
		}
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
		p.Shield = 0
		p.BurstRemaining = 0
		p.BurstTimer = 0
		p.clearCharge()
		if r.hasOtherStandingPlayer(p) {
			p.Downed = true
			p.DownedTimer = downedDurationSec
			p.DownedMaxTimer = downedDurationSec
			p.ReviveProgress = 0
			p.AnimState = knight.EntityAnimState_ANIM_DOWNED
		} else {
			p.Downed = false
			p.DownedTimer = 0
			p.DownedMaxTimer = 0
			p.ReviveProgress = 0
			p.Alive = false
			p.AnimState = knight.EntityAnimState_ANIM_DEAD
			r.broadcastEntityDespawn([]uint32{p.EntityID}, knight.DespawnReason_DESPAWN_KILLED)
			r.finishMatch(knight.GameOutcome_OUTCOME_DEFEAT)
		}
		return
	}

	if shieldBroken && r.phase == phaseActive {
		r.triggerShieldShockwave(p)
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
func (r *Room) spawnChestLoot(origin Vec2, effectType ItemEffectType) {
	g := globalCfg
	var cfgIDs []uint32
	switch effectType {
	case ItemEffectOpenWeaponChest:
		wID := r.pickRandomUnownedWeaponID(r.rng)
		cfgIDs = append(cfgIDs, PickupConfigWeaponBase+wID)
	case ItemEffectOpenRewardChest:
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

		hasEnergy := item.HasEffect(ItemEffectRestoreEnergy)
		hasGold := item.HasEffect(ItemEffectAddGold)
		var target *PlayerEntity
		bestD2 := magnetRadiusSq
		for _, p := range r.players {
			if !p.Alive || p.Downed {
				continue
			}
			if hasEnergy && !hasGold && p.Energy >= p.MaxEnergy {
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
			for _, ef := range item.Effects {
				switch ef.Type {
				case ItemEffectAddGold:
					g := uint32(ef.Value)
					goldGained += g
					if r.sharedResourceDrop {
						for _, pl := range r.players {
							if pl.Alive {
								pl.AddGold(g)
							}
						}
					} else {
						target.AddGold(g)
					}
				case ItemEffectRestoreEnergy:
					restoredEnergy += target.RestoreEnergy(ef.Value)
				}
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

// trySwapWeapon 处理 BTN_SWAP_WEAPON 上升沿：副槽非空时互换主/副武器并清空连发与蓄力状态。
func (r *Room) trySwapWeapon(p *PlayerEntity) {
	if !p.Alive || p.Downed || p.SecondaryWeaponID == 0 {
		return
	}
	p.WeaponID, p.SecondaryWeaponID = p.SecondaryWeaponID, p.WeaponID
	p.BurstRemaining = 0
	p.BurstTimer = 0
	p.clearCharge()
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
	if !p.Alive || p.Downed || (len(r.pickups) == 0 && len(r.shopStands) == 0) {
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

	if item, ok := r.itemConfig(pk.ConfigID); ok && item.IsChest() {
		r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_ItemPicked{
			ItemPicked: &knight.ItemPicked{
				ItemEntityId: pk.EntityID,
				Uid:          p.UID,
				ItemConfigId: pk.ConfigID,
			},
		}})
		r.broadcastEntityDespawn([]uint32{pk.EntityID}, knight.DespawnReason_DESPAWN_CONSUMED)
		r.spawnChestLoot(pk.Pos, item.ChestEffectType())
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
