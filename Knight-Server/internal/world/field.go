package world

import (
	"math"

	knight "knight-server/protogen"
)

// 共享标记位掩码（EntityState.mark_mask）与交互物权威常量。
const (
	MarkMaskWeaknessBeacon uint32 = 1 << 0 // 1：游侠弱点信标
	MarkMaskShadowMark     uint32 = 1 << 1 // 2：刺客暗影裂痕
	MarkMaskFlareTarget    uint32 = 1 << 2 // 4：信号枪团队暴击标记

	maxRoomProjectiles = 120

	flameBannerHalfWidth         float32 = 1.6
	flameBannerDamageMult        float64 = 1.35
	flameBannerMinAOERadius      float32 = 1.2
	flameBannerChargeGoal        uint32  = 5
	flameBannerOverlapRadiusMult float32 = 1.15

	arcanePrismRadius           float32 = 0.85
	arcanePrismDamageMult       float64 = 1.15
	arcanePrismSplitRatio       float64 = 0.60
	arcanePrismNovaChargeGoal   int32   = 200
	arcanePrismRefractTurnDeg   float32 = 45.0
	arcanePrismSplitHomingDeg   float32 = 180.0
	arcanePrismComboThrottleSec float32 = 0.5

	resonanceAuraPulseSec      float32 = 1.0
	resonanceAuraPulseDedupSec float32 = 0.95
	resonanceAuraHasteSec      float32 = 2.0
	resonanceAuraTier2Energy   int32   = 15
	hasteBuffCooldownRate      float32 = 1.2
	hasteBuffDamageMult        float64 = 1.15

	conversionShieldHalfWidth        float32 = 1.9
	conversionShieldEnergyGain       int32   = 8
	conversionShieldOrbThreshold     int32   = 20
	conversionShieldFullAbsorb       int32   = 60
	conversionShieldEnhanceRatio     float32 = 0.5
	conversionShieldDamageMult       float64 = 1.25
	sanctuaryBastionShieldRestore    int32   = 8
	sanctuaryBastionComboThrottleSec float32 = 0.4

	shadowCloneDelaySec        float32 = 0.8
	shadowCloneBoostRadius     float32 = 1.6
	shadowBoostDurationSec     float32 = 2.5
	shadowBoostMoveMult        float32 = 1.20
	shadowBoostCritBonus       float32 = 0.20
	shadowMarkDurationSec      float32 = 4.0
	shadowMarkDamageMult       float64 = 1.20
	shadowMarkDeathDartCount   int     = 6
	shadowMarkDeathDartDmg     int32   = 22
	shadowMarkDeathDartSpeed   float32 = 16.0
	shadowMarkDeathDartRange   float32 = 8.0
	shadowMarkCooldownRefund   float32 = 2.0
	shadowRiftHitRadius        float32 = 1.4
	assassinDeflectMinBaseDmg  int32   = 20
	assassinDeflectMinRange    float32 = 14.0

	beaconCritBonus        float32 = 0.25
	beaconDetonateMax      uint32  = 8
	beaconDualMarkDetonate uint32  = 5

	sameClassOverlapRadius   float32 = 3.0
	supernovaRadiusMult      float32 = 1.25
	supernovaDamageMult      float64 = 1.35
	supernovaBurnDurationSec float32 = 3.0
	supernovaBurnIntervalSec float32 = 0.5
	supernovaBurnTickDamage  int32   = 12

	meleeFieldEnhanceRadius float32 = 2.2
	meleeFlameWaveRange     float32 = 5.5
	meleeThunderWaveRange   float32 = 6.5
	meleeWaveSpeed          float32 = 16.0
	meleeWaveRadius         float32 = 0.25
	meleeWaveDamageRatio    float64 = 0.70
)

// FieldEntity 部署型战场交互物/场域实体（ENTITY_FIELD）。
type FieldEntity struct {
	EntityID           uint32
	Kind               knight.FieldKind
	OwnerID            uint32
	OwnerUID           uint64
	Pos                Vec2
	DirAngle           float32
	Radius             float32
	Duration           float32
	MaxDuration        float32
	PulseTimer         float32
	DelayedActionTimer float32
	DelayedActionDone  bool
	ChargeCount        uint32
	ChargeThreshold    uint32
	AbsorbedDamage     int32
	StoredDamage       int32
	Tier               uint32
	FlameInfused       bool
	ComboThrottleTimer float32
}

func (f *FieldEntity) chargeRatio() float32 {
	var ratio float32
	switch f.Kind {
	case knight.FieldKind_FIELD_FLAME_BANNER:
		if f.ChargeThreshold > 0 {
			ratio = float32(f.ChargeCount) / float32(f.ChargeThreshold)
		}
	case knight.FieldKind_FIELD_ARCANE_PRISM:
		ratio = float32(f.StoredDamage) / float32(arcanePrismNovaChargeGoal)
	case knight.FieldKind_FIELD_CONVERSION_SHIELD:
		ratio = float32(f.AbsorbedDamage) / float32(conversionShieldFullAbsorb)
	case knight.FieldKind_FIELD_RESONANCE_AURA:
		if f.MaxDuration > 0 {
			ratio = f.Duration / f.MaxDuration
		}
	case knight.FieldKind_FIELD_SHADOW_CLONE:
		if !f.DelayedActionDone {
			ratio = 1.0 - f.DelayedActionTimer/shadowCloneDelaySec
		} else if f.MaxDuration > 0 {
			ratio = f.Duration / f.MaxDuration
		}
	case knight.FieldKind_FIELD_HAZARD_POOL:
		if f.MaxDuration > 0 {
			ratio = f.Duration / f.MaxDuration
		}
	case knight.FieldKind_FIELD_STAGE_PORTAL:
		if f.DelayedActionTimer > 0 && stagePortalWarmupSec > 0 {
			ratio = 1.0 - f.DelayedActionTimer/stagePortalWarmupSec
		} else {
			ratio = 1.0
		}
	}
	return clampF32(ratio, 0, 1)
}

func (f *FieldEntity) toProto() *knight.EntityState {
	hp := int32(math.Ceil(float64(f.Duration * 100)))
	if hp < 0 {
		hp = 0
	}
	maxHP := int32(math.Ceil(float64(f.MaxDuration * 100)))
	if maxHP < 1 {
		maxHP = 1
	}
	return &knight.EntityState{
		EntityId:         f.EntityID,
		Type:             knight.EntityType_ENTITY_FIELD,
		PosX:             f.Pos.X,
		PosY:             f.Pos.Y,
		Facing:           f.DirAngle,
		State:            knight.EntityAnimState_ANIM_IDLE,
		Hp:               hp,
		MaxHp:            maxHP,
		FieldKind:        f.Kind,
		FieldOwnerId:     f.OwnerID,
		FieldRadius:      f.Radius,
		FieldChargeRatio: f.chargeRatio(),
		FieldTier:        f.Tier,
	}
}

func (r *Room) fieldOwner(f *FieldEntity) *PlayerEntity {
	if f == nil || f.OwnerUID == 0 {
		return nil
	}
	return r.byUID[f.OwnerUID]
}

func (r *Room) calcFieldDamage(ownerUID uint64, base int32) int32 {
	if ownerUID != 0 {
		if p, ok := r.byUID[ownerUID]; ok {
			return r.calcPlayerDamage(p, base)
		}
	}
	return base
}

// replaceOwnerField 销毁同施法者同类型的旧交互物，避免无限堆叠并广播 Despawn。
func (r *Room) replaceOwnerField(ownerUID uint64, kind knight.FieldKind) {
	if len(r.fields) == 0 {
		return
	}
	var removed []uint32
	kept := r.fields[:0]
	for _, f := range r.fields {
		if f.OwnerUID == ownerUID && f.Kind == kind {
			removed = append(removed, f.EntityID)
			continue
		}
		kept = append(kept, f)
	}
	clear(r.fields[len(kept):])
	r.fields = kept
	if len(removed) > 0 {
		r.broadcastEntityDespawn(removed, knight.DespawnReason_DESPAWN_LIFETIME_END)
	}
}

func (r *Room) spawnField(f *FieldEntity) *FieldEntity {
	if f == nil {
		return nil
	}
	if isAllyDeployableField(f.Kind) {
		if owner := r.fieldOwner(f); owner != nil && owner.HasTalent(TalentGiantFields) {
			f.Radius *= talentGiantFieldsRadiusMult
			f.Duration += talentGiantFieldsDurationBonus
			f.MaxDuration += talentGiantFieldsDurationBonus
		}
	}
	f.EntityID = r.allocEntityID()
	r.fields = append(r.fields, f)
	r.broadcastEntitySpawn([]*knight.EntityState{f.toProto()})
	return f
}

func (r *Room) clearAllFields() {
	if len(r.fields) == 0 {
		return
	}
	ids := make([]uint32, 0, len(r.fields))
	for _, f := range r.fields {
		ids = append(ids, f.EntityID)
	}
	r.fields = nil
	r.broadcastEntityDespawn(ids, knight.DespawnReason_DESPAWN_ROOM_CLEANUP)
}

func (r *Room) countAliveAlliesInRadius(center Vec2, radius float32) int {
	r2 := radius * radius
	count := 0
	for _, p := range r.players {
		if p.Alive && !p.Downed && distSq(center, p.Pos) <= r2 {
			count++
		}
	}
	return count
}

func (r *Room) nearestAliveEnemy(pos Vec2) *EnemyEntity {
	var best *EnemyEntity
	bestD2 := float32(math.MaxFloat32)
	for _, e := range r.enemies {
		if !e.Alive {
			continue
		}
		d2 := distSq(pos, e.Pos)
		if d2 < bestD2 {
			bestD2 = d2
			best = e
		}
	}
	return best
}

func (r *Room) pickHighThreatEnemy(from Vec2) *EnemyEntity {
	var best *EnemyEntity
	bestRank := -1
	bestD2 := float32(math.MaxFloat32)
	for _, e := range r.enemies {
		if !e.Alive {
			continue
		}
		rank := 0
		if e.IsBoss {
			rank = 2
		} else if e.IsElite || e.ConfigID == EnemyConfigElite {
			rank = 1
		}
		d2 := distSq(from, e.Pos)
		if rank > bestRank || (rank == bestRank && d2 < bestD2) {
			bestRank = rank
			bestD2 = d2
			best = e
		}
	}
	return best
}

// distPointToSegmentSq 点 p 到线段 ab 的最短距离平方。
func distPointToSegmentSq(p, a, b Vec2) float64 {
	abx := float64(b.X - a.X)
	aby := float64(b.Y - a.Y)
	abLenSq := abx*abx + aby*aby
	if abLenSq < 1e-12 {
		dx := float64(p.X - a.X)
		dy := float64(p.Y - a.Y)
		return dx*dx + dy*dy
	}
	t := (float64(p.X-a.X)*abx + float64(p.Y-a.Y)*aby) / abLenSq
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	cx := float64(a.X) + abx*t
	cy := float64(a.Y) + aby*t
	dx := float64(p.X) - cx
	dy := float64(p.Y) - cy
	return dx*dx + dy*dy
}

func orient2D(a, b, c Vec2) float64 {
	return float64(b.X-a.X)*float64(c.Y-a.Y) - float64(b.Y-a.Y)*float64(c.X-a.X)
}

func segmentsIntersect(a, b, c, d Vec2) bool {
	o1 := orient2D(a, b, c)
	o2 := orient2D(a, b, d)
	o3 := orient2D(c, d, a)
	o4 := orient2D(c, d, b)
	if (o1 > 0 && o2 < 0 || o1 < 0 && o2 > 0) && (o3 > 0 && o4 < 0 || o3 < 0 && o4 > 0) {
		return true
	}
	onSeg := func(p, q, r Vec2) bool {
		return r.X >= min(p.X, q.X)-1e-4 && r.X <= max(p.X, q.X)+1e-4 &&
			r.Y >= min(p.Y, q.Y)-1e-4 && r.Y <= max(p.Y, q.Y)+1e-4
	}
	const eps = 1e-7
	if math.Abs(o1) <= eps && onSeg(a, b, c) {
		return true
	}
	if math.Abs(o2) <= eps && onSeg(a, b, d) {
		return true
	}
	if math.Abs(o3) <= eps && onSeg(c, d, a) {
		return true
	}
	if math.Abs(o4) <= eps && onSeg(c, d, b) {
		return true
	}
	return false
}

// projectileCrossesWall 判断弹道扫掠线段 (prevPos, nextPos) 是否穿过以 center 为中心、法线 dirAngle、半宽 halfWidth 的横门/光壁。
func projectileCrossesWall(prevPos, nextPos Vec2, projRadius float32, center Vec2, dirAngle, halfWidth float32) bool {
	dir := degToDir(dirAngle)
	tan := Vec2{X: -dir.Y, Y: dir.X}
	a := Vec2{X: center.X - tan.X*halfWidth, Y: center.Y - tan.Y*halfWidth}
	b := Vec2{X: center.X + tan.X*halfWidth, Y: center.Y + tan.Y*halfWidth}
	if segmentsIntersect(prevPos, nextPos, a, b) {
		return true
	}
	tol := float64(projRadius + 0.15)
	tolSq := tol * tol
	if distPointToSegmentSq(prevPos, a, b) <= tolSq || distPointToSegmentSq(nextPos, a, b) <= tolSq {
		return true
	}
	if distPointToSegmentSq(a, prevPos, nextPos) <= tolSq || distPointToSegmentSq(b, prevPos, nextPos) <= tolSq {
		return true
	}
	return false
}

func markProjectileFieldPassed(proj *ProjectileEntity, fieldID uint32) {
	if proj.PassedFields == nil {
		proj.PassedFields = make(map[uint32]struct{}, 2)
	}
	proj.PassedFields[fieldID] = struct{}{}
}

func hasProjectilePassedField(proj *ProjectileEntity, fieldID uint32) bool {
	if proj.PassedFields == nil {
		return false
	}
	_, ok := proj.PassedFields[fieldID]
	return ok
}

// deflectEnemyProjectile 将敌方子弹弹反为友方强化子弹（刺客 Lv6 被动「弹反大师」共用工具）。
func (r *Room) deflectEnemyProjectile(proj *ProjectileEntity, owner *PlayerEntity) {
	proj.Vel.X = -proj.Vel.X
	proj.Vel.Y = -proj.Vel.Y
	proj.Facing = normalizeAngleDeg(proj.Facing + 180)
	proj.FromPlayer = true
	proj.OwnerID = owner.EntityID
	proj.OwnerUID = owner.UID
	if proj.RemainingDist < assassinDeflectMinRange {
		proj.RemainingDist = assassinDeflectMinRange
	}
	proj.HitEntities = nil
	proj.PassedFields = nil
	proj.PierceLeft = 1
	proj.EnhanceKind = knight.ProjectileEnhanceKind_PROJ_ENHANCE_DEFLECTED
	proj.EnhanceFlags = uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_DEFLECTED)
	minDmg := r.calcPlayerDamage(owner, assassinDeflectMinBaseDmg)
	if proj.Damage < minDmg {
		proj.Damage = minDmg
	}
}

func (r *Room) findEnclosingResonanceAuras(pos Vec2) []*FieldEntity {
	var out []*FieldEntity
	for _, f := range r.fields {
		if f.Duration > 0 && f.Kind == knight.FieldKind_FIELD_RESONANCE_AURA {
			if distSq(f.Pos, pos) <= f.Radius*f.Radius {
				out = append(out, f)
			}
		}
	}
	return out
}

func (r *Room) isPosInsideResonanceAura(pos Vec2) bool {
	for _, f := range r.fields {
		if f.Duration > 0 && f.Kind == knight.FieldKind_FIELD_RESONANCE_AURA {
			if distSq(f.Pos, pos) <= f.Radius*f.Radius {
				return true
			}
		}
	}
	return false
}

// refreshResonanceAuraTiers 计算重叠共鸣圣光阵连通分量的共享 Tier（合并覆盖范围内的去重存活队友数，钳制 1..3）。
func (r *Room) refreshResonanceAuraTiers() {
	var auras []*FieldEntity
	for _, f := range r.fields {
		if f.Duration > 0 && f.Kind == knight.FieldKind_FIELD_RESONANCE_AURA {
			auras = append(auras, f)
		}
	}
	n := len(auras)
	if n == 0 {
		return
	}
	visited := make([]bool, n)
	for i := 0; i < n; i++ {
		if visited[i] {
			continue
		}
		visited[i] = true
		comp := []int{i}
		for head := 0; head < len(comp); head++ {
			u := comp[head]
			au := auras[u]
			for v := 0; v < n; v++ {
				if visited[v] {
					continue
				}
				av := auras[v]
				sumR := au.Radius + av.Radius
				if distSq(au.Pos, av.Pos) <= sumR*sumR {
					visited[v] = true
					comp = append(comp, v)
				}
			}
		}
		covered := 0
		for _, p := range r.players {
			if !p.Alive || p.Downed {
				continue
			}
			for _, idx := range comp {
				a := auras[idx]
				if distSq(a.Pos, p.Pos) <= a.Radius*a.Radius {
					covered++
					break
				}
			}
		}
		tier := uint32(covered)
		if tier < 1 {
			tier = 1
		} else if tier > 3 {
			tier = 3
		}
		for _, idx := range comp {
			auras[idx].Tier = tier
		}
	}
}

// refreshConversionShieldTiers 同步转换光盾的圣域堡垒协同态（位于任意有效圣光阵内时 Tier=2）。
func (r *Room) refreshConversionShieldTiers() {
	for _, f := range r.fields {
		if f.Duration <= 0 || f.Kind != knight.FieldKind_FIELD_CONVERSION_SHIELD {
			continue
		}
		if len(r.findEnclosingResonanceAuras(f.Pos)) > 0 {
			f.Tier = 2
		} else {
			f.Tier = 1
		}
	}
}

// addFlameBannerCharge 推进烈焰战旗充能，并与 <= 3.0u 内的重叠同类战旗共享充能推进；
// 同重叠组内任意战旗达阈值时仅释放 1 次火焰冲击波（重叠时范围小幅扩大至 1.15x）并统一清零组内充能，防止多倍冲击波膨胀。
func (r *Room) addFlameBannerCharge(source *FieldEntity, delta uint32) {
	if source == nil || delta == 0 {
		return
	}
	overlapR2 := sameClassOverlapRadius * sameClassOverlapRadius
	targets := make([]*FieldEntity, 0, 2)
	for _, f := range r.fields {
		if f.Duration <= 0 || f.Kind != knight.FieldKind_FIELD_FLAME_BANNER {
			continue
		}
		if f.EntityID == source.EntityID || distSq(source.Pos, f.Pos) <= overlapR2 {
			targets = append(targets, f)
		}
	}
	if len(targets) == 0 {
		return
	}
	triggered := false
	for _, b := range targets {
		b.ChargeCount += delta
		if b.ChargeThreshold > 0 && b.ChargeCount >= b.ChargeThreshold {
			triggered = true
		}
	}
	if !triggered {
		return
	}
	for _, b := range targets {
		b.ChargeCount = 0
	}
	cfg := mustSkillConfig(SkillConfigFlameBanner)
	radius := cfg.AOERadius
	if len(targets) > 1 {
		radius *= flameBannerOverlapRadiusMult
	}
	shockDmg := r.calcFieldDamage(source.OwnerUID, cfg.BaseDamage)
	r.triggerAOE(source.OwnerID, source.OwnerUID, true, source.Pos, radius, shockDmg)
}

// addConversionShieldAbsorb 结算转换光盾挡弹吸收量与能量球掉落，并向 <= 3.0u 内的重叠同类光盾共享充能进度。
func (r *Room) addConversionShieldAbsorb(source *FieldEntity, dmg int32, dir Vec2) {
	if source == nil || dmg <= 0 {
		return
	}
	prevOrbs := source.AbsorbedDamage / conversionShieldOrbThreshold
	source.AbsorbedDamage += dmg
	newOrbs := source.AbsorbedDamage / conversionShieldOrbThreshold
	for i := prevOrbs; i < newOrbs; i++ {
		orbPos := resolveCollisions(Vec2{
			X: source.Pos.X - dir.X*0.8,
			Y: source.Pos.Y - dir.Y*0.8,
		}, globalCfg.PickupPlacementRadius, r.geom)
		pk := &PickupEntity{
			EntityID:  r.allocEntityID(),
			ConfigID:  PickupConfigEnergyOrb,
			Pos:       orbPos,
			SpawnTick: r.tickNum,
		}
		r.pickups = append(r.pickups, pk)
		r.broadcastEntitySpawn([]*knight.EntityState{pk.toProto()})
	}

	overlapR2 := sameClassOverlapRadius * sameClassOverlapRadius
	for _, other := range r.fields {
		if other.Duration <= 0 || other.Kind != knight.FieldKind_FIELD_CONVERSION_SHIELD || other.EntityID == source.EntityID {
			continue
		}
		if distSq(source.Pos, other.Pos) <= overlapR2 {
			other.AbsorbedDamage += dmg
		}
	}
}

func (r *Room) isConversionShieldEnhanced(f *FieldEntity) bool {
	if f == nil || f.Duration <= 0 || f.Kind != knight.FieldKind_FIELD_CONVERSION_SHIELD {
		return false
	}
	if f.Tier >= 2 || len(r.findEnclosingResonanceAuras(f.Pos)) > 0 {
		return true
	}
	return float32(f.AbsorbedDamage)/float32(conversionShieldFullAbsorb) >= conversionShieldEnhanceRatio
}

// tryEmitMeleeFieldWave 近战兼容交互物增幅与天赋 14（剑气纵横）：
// - 靠近战旗(<=2.2u)或满能/圣域激活态光盾(<=2.2u)时发射火焰/雷电/融合剑气，并返回 EnhanceFlags；
// - 持有天赋 14 且无场域增幅时，每次近战额外斩出 1 道 6.0u 穿透 2 的 65% 伤害奥术剑气（EnhanceFlags 返回 0）；
// - 持有天赋 14 且有场域增幅时，升级主剑气射程 +1.5u、穿透 +1，并两侧各追加一道 ±14° 扇形剑气。
func (r *Room) tryEmitMeleeFieldWave(p *PlayerEntity, w WeaponConfig, preLungePos, origin Vec2) uint32 {
	if p == nil {
		return 0
	}
	hasSwordWave := p.HasTalent(TalentSwordWave)
	if len(r.fields) == 0 && !hasSwordWave {
		return 0
	}
	r2 := meleeFieldEnhanceRadius * meleeFieldEnhanceRadius
	var flameBanner *FieldEntity
	var thunderShield *FieldEntity
	for _, f := range r.fields {
		if f.Duration <= 0 {
			continue
		}
		near := distSq(origin, f.Pos) <= r2 || distSq(preLungePos, f.Pos) <= r2
		if !near {
			continue
		}
		switch f.Kind {
		case knight.FieldKind_FIELD_FLAME_BANNER:
			if flameBanner == nil {
				flameBanner = f
			}
		case knight.FieldKind_FIELD_CONVERSION_SHIELD:
			if thunderShield == nil && r.isConversionShieldEnhanced(f) {
				thunderShield = f
			}
		}
	}
	var flags uint32
	if flameBanner != nil {
		flags |= uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME)
	}
	if thunderShield != nil {
		flags |= uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_THUNDER)
	}
	if flags == 0 {
		if !hasSwordWave {
			return 0
		}
		if len(r.projectiles)+len(r.pendingProjectiles) < maxRoomProjectiles {
			waveDmg := ScaleDamage(r.calcPlayerDamage(p, w.Damage), talentSwordWaveDmgMult)
			wave := r.createProjectileFull(p.EntityID, p.UID, true, ProjConfigSniper, origin, p.Facing, talentSwordWaveSpeed, talentSwordWaveRange, talentSwordWaveRadius, waveDmg, 0, talentSwordWavePierce, 0.25)
			wave.EnhanceKind = knight.ProjectileEnhanceKind_PROJ_ENHANCE_ARCANE
			wave.EnhanceFlags = uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_ARCANE)
			if p.HasTalent(TalentCoopElementalAmmo) && r.hasNearbyStandingAlly(p, talentCoopAmmoAllyRadius) {
				wave.ElementType = r.nextCoopCycleElement(p)
			}
			r.broadcastEntitySpawn([]*knight.EntityState{wave.toProto()})
		}
		return 0
	}

	if flameBanner != nil {
		r.addFlameBannerCharge(flameBanner, 1)
	}

	if len(r.projectiles)+len(r.pendingProjectiles) < maxRoomProjectiles {
		waveDmg := ScaleDamage(r.calcPlayerDamage(p, w.Damage), meleeWaveDamageRatio)
		waveRange := meleeFlameWaveRange
		waveAOE := float32(0)
		wavePierce := 1
		waveKind := knight.ProjectileEnhanceKind_PROJ_ENHANCE_NONE

		if flameBanner != nil {
			waveDmg = ScaleDamage(waveDmg, flameBannerDamageMult)
			waveAOE = flameBannerMinAOERadius
			waveKind = knight.ProjectileEnhanceKind_PROJ_ENHANCE_FLAME
		}
		if thunderShield != nil {
			waveDmg = ScaleDamage(waveDmg, conversionShieldDamageMult)
			waveRange = meleeThunderWaveRange
			wavePierce = 2
			if flameBanner == nil {
				waveKind = knight.ProjectileEnhanceKind_PROJ_ENHANCE_THUNDER
			}
		}
		if hasSwordWave {
			waveRange += talentSwordWaveFieldRangeBonus
			wavePierce++
		}

		spawnWave := func(angle float32, dmg int32) *ProjectileEntity {
			wave := r.createProjectileFull(p.EntityID, p.UID, true, ProjConfigPistol, origin, angle, meleeWaveSpeed, waveRange, meleeWaveRadius, dmg, waveAOE, wavePierce, 0.25)
			wave.EnhanceKind = waveKind
			wave.EnhanceFlags = flags
			wave.PassedFields = make(map[uint32]struct{}, 2)
			if flameBanner != nil {
				wave.PassedFields[flameBanner.EntityID] = struct{}{}
			}
			if thunderShield != nil {
				wave.PassedFields[thunderShield.EntityID] = struct{}{}
			}
			return wave
		}

		var spawned []*knight.EntityState
		center := spawnWave(p.Facing, waveDmg)
		spawned = append(spawned, center.toProto())
		if hasSwordWave {
			sideDmg := ScaleDamage(waveDmg, talentSwordWaveDmgMult)
			for _, offset := range [2]float32{-talentSwordWaveFanAngleDeg, talentSwordWaveFanAngleDeg} {
				if len(r.projectiles)+len(r.pendingProjectiles) >= maxRoomProjectiles {
					break
				}
				side := spawnWave(normalizeAngleDeg(p.Facing+offset), sideDmg)
				spawned = append(spawned, side.toProto())
			}
		}
		r.broadcastEntitySpawn(spawned)
	}

	return flags
}

func (r *Room) triggerPrismNova(f *FieldEntity) {
	cfg := mustSkillConfig(SkillConfigArcanePrism)
	baseDmg := cfg.BaseDamage + f.StoredDamage/4
	radius := cfg.AOERadius
	if f.FlameInfused {
		radius *= supernovaRadiusMult
		baseDmg = ScaleDamage(baseDmg, supernovaDamageMult)
		dmg := r.calcFieldDamage(f.OwnerUID, baseDmg)
		burnTickDmg := r.calcFieldDamage(f.OwnerUID, supernovaBurnTickDamage)
		for _, e := range r.enemies {
			if !e.Alive {
				continue
			}
			if circlesOverlap(f.Pos, radius, e.Pos, e.Radius) {
				r.damageEnemy(f.OwnerID, f.OwnerUID, e, dmg, e.Pos)
				if e.Alive {
					r.applyEnemyBurn(e, f.OwnerID, f.OwnerUID, supernovaBurnDurationSec, burnTickDmg)
				}
			}
		}
		for _, d := range r.destructibles {
			if !isPlayerDamageableDestructible(d) {
				continue
			}
			if circlesOverlap(f.Pos, radius, d.Pos, d.Radius) {
				r.damageDestructible(f.OwnerID, d, dmg, d.Pos)
			}
		}
		r.broadcastComboEvent(knight.ComboEventKind_COMBO_FLAME_PRISM_STORM, f.Pos, radius, f.OwnerID, f.EntityID)
		return
	}
	dmg := r.calcFieldDamage(f.OwnerUID, baseDmg)
	r.triggerAOE(f.OwnerID, f.OwnerUID, true, f.Pos, radius, dmg)
}

// onProjectilePassFields 处理子弹穿过战场交互物的通用 Hook（返回 consumed 与需延迟加入房间的分裂弹列表）。
func (r *Room) onProjectilePassFields(proj *ProjectileEntity, prevPos, nextPos Vec2, currentExtraCount int) (bool, []*ProjectileEntity) {
	if len(r.fields) == 0 {
		return false, nil
	}
	var spawned []*ProjectileEntity
	for _, f := range r.fields {
		if f.Duration <= 0 {
			continue
		}
		switch f.Kind {
		case knight.FieldKind_FIELD_FLAME_BANNER:
			if !proj.FromPlayer || hasProjectilePassedField(proj, f.EntityID) {
				continue
			}
			if !projectileCrossesWall(prevPos, nextPos, proj.Radius, f.Pos, f.DirAngle, f.Radius) {
				continue
			}
			markProjectileFieldPassed(proj, f.EntityID)
			r.tryTriggerFieldSynergyMana(proj.OwnerUID, f)
			r.tryImbueCoopElementFromField(proj, f)
			// 同职业防膨胀：普通子弹与去程飞刃按 EnhanceFlags 防叠；折返飞刃按 ReturnPassFlags 允许回程二穿但防同程双旗叠乘。
			flameFlag := uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME)
			if proj.BoomerangReturning {
				if proj.BoomerangReturnPassFlags&flameFlag != 0 {
					continue
				}
				proj.BoomerangReturnPassFlags |= flameFlag
			} else if proj.EnhanceFlags&flameFlag != 0 {
				continue
			}
			proj.Damage = ScaleDamage(proj.Damage, flameBannerDamageMult)
			if proj.AOERadius < flameBannerMinAOERadius {
				proj.AOERadius = flameBannerMinAOERadius
			}
			proj.EnhanceKind = knight.ProjectileEnhanceKind_PROJ_ENHANCE_FLAME
			proj.EnhanceFlags |= flameFlag
			r.addFlameBannerCharge(f, 1)

		case knight.FieldKind_FIELD_ARCANE_PRISM:
			if !proj.FromPlayer || hasProjectilePassedField(proj, f.EntityID) {
				continue
			}
			hitR := float64(f.Radius + proj.Radius)
			if distPointToSegmentSq(f.Pos, prevPos, nextPos) > hitR*hitR {
				continue
			}
			markProjectileFieldPassed(proj, f.EntityID)
			r.tryTriggerFieldSynergyMana(proj.OwnerUID, f)
			r.tryImbueCoopElementFromField(proj, f)
			// 同职业防膨胀：普通子弹与去程飞刃防二次折射；折返飞刃按 ReturnPassFlags 允许回程再次折射分裂并防同程递归。
			arcaneFlag := uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_ARCANE)
			if proj.BoomerangReturning {
				if proj.BoomerangReturnPassFlags&arcaneFlag != 0 {
					continue
				}
				proj.BoomerangReturnPassFlags |= arcaneFlag
			} else if proj.EnhanceFlags&arcaneFlag != 0 {
				continue
			}
			isFlameShot := proj.EnhanceFlags&uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME) != 0
			origDmg := proj.Damage
			proj.Damage = ScaleDamage(proj.Damage, arcanePrismDamageMult)
			proj.EnhanceKind = knight.ProjectileEnhanceKind_PROJ_ENHANCE_ARCANE
			proj.EnhanceFlags |= arcaneFlag
			if isFlameShot {
				proj.EnhanceFlags |= uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME_ARCANE)
			}

			// 折射并轻微索敌最近敌怪，保持速率恒定（回旋飞刃折返态继续追踪施法者，不改回程朝向）。
			speed := proj.Speed
			if speed <= 0 {
				speed = float32(hypot(proj.Vel.X, proj.Vel.Y))
				proj.Speed = speed
			}
			nearest := r.nearestAliveEnemy(f.Pos)
			if nearest != nil && !proj.BoomerangReturning {
				desired := angleDeg(proj.Pos, nearest.Pos)
				delta := normalizeAngleDeg(desired - proj.Facing)
				if delta > arcanePrismRefractTurnDeg {
					delta = arcanePrismRefractTurnDeg
				} else if delta < -arcanePrismRefractTurnDeg {
					delta = -arcanePrismRefractTurnDeg
				}
				proj.Facing = normalizeAngleDeg(proj.Facing + delta)
				dir := degToDir(proj.Facing)
				proj.Vel = Vec2{X: dir.X * speed, Y: dir.Y * speed}
				if proj.HomingTurnRateDeg < 90 {
					proj.HomingTurnRateDeg = 90
				}
			}

			// 额外分裂索敌弹：普通弹 +1 发，含火焰强化的友弹触发「烈焰折射风暴」升为 +2 发火焰追踪 AOE 弹。
			var splitAngles []float32
			if isFlameShot {
				baseCenter := proj.Facing
				if nearest != nil {
					baseCenter = angleDeg(f.Pos, nearest.Pos)
				}
				splitAngles = []float32{
					normalizeAngleDeg(baseCenter - 16),
					normalizeAngleDeg(baseCenter + 16),
				}
			} else {
				splitAngle := normalizeAngleDeg(proj.Facing + 20)
				if nearest != nil {
					splitAngle = normalizeAngleDeg(angleDeg(f.Pos, nearest.Pos) + 12)
				}
				splitAngles = []float32{splitAngle}
			}

			splitDmg := ScaleDamage(origDmg, arcanePrismSplitRatio)
			splitRange := proj.RemainingDist
			if splitRange < 8.0 {
				splitRange = 8.0
			}
			splitFlags := uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_ARCANE)
			splitAOE := float32(0)
			if isFlameShot {
				splitFlags |= uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME | knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME_ARCANE)
				splitAOE = flameBannerMinAOERadius
			}

			for _, splitAngle := range splitAngles {
				if len(r.projectiles)+len(r.pendingProjectiles)+currentExtraCount+len(spawned) >= maxRoomProjectiles {
					break
				}
				splitDir := degToDir(splitAngle)
				split := &ProjectileEntity{
					EntityID:          r.allocEntityID(),
					OwnerID:           proj.OwnerID,
					OwnerUID:          proj.OwnerUID,
					FromPlayer:        true,
					ConfigID:          proj.ConfigID,
					Pos:               f.Pos,
					Vel:               Vec2{X: splitDir.X * speed, Y: splitDir.Y * speed},
					Speed:             speed,
					Facing:            splitAngle,
					Damage:            splitDmg,
					Radius:            proj.Radius,
					RemainingDist:     splitRange,
					AOERadius:         splitAOE,
					PierceLeft:        1,
					HomingTurnRateDeg: arcanePrismSplitHomingDeg,
					EnhanceKind:       knight.ProjectileEnhanceKind_PROJ_ENHANCE_ARCANE,
					EnhanceFlags:      splitFlags,
					PassedFields:      map[uint32]struct{}{f.EntityID: {}},
					ElementType:       proj.ElementType,
					ElementDuration:   proj.ElementDuration,
				}
				spawned = append(spawned, split)
			}

			chargeGain := proj.Damage
			if isFlameShot {
				chargeGain *= 2
			}
			willTriggerNova := f.StoredDamage+chargeGain >= arcanePrismNovaChargeGoal && !f.DelayedActionDone
			if isFlameShot {
				wasInfused := f.FlameInfused
				f.FlameInfused = true
				f.Tier = 2
				if !willTriggerNova && (!wasInfused || f.ComboThrottleTimer <= 0) {
					f.ComboThrottleTimer = arcanePrismComboThrottleSec
					r.broadcastComboEvent(knight.ComboEventKind_COMBO_FLAME_PRISM_STORM, f.Pos, f.Radius, proj.OwnerID, f.EntityID)
				}
			}
			f.StoredDamage += chargeGain
			if f.StoredDamage >= arcanePrismNovaChargeGoal && !f.DelayedActionDone {
				f.DelayedActionDone = true
				f.Duration = 0
				r.triggerPrismNova(f)
			}

		case knight.FieldKind_FIELD_CONVERSION_SHIELD:
			if !projectileCrossesWall(prevPos, nextPos, proj.Radius, f.Pos, f.DirAngle, f.Radius) {
				continue
			}
			dir := degToDir(f.DirAngle)
			if !proj.FromPlayer {
				// 敌方子弹撞上光壁正面（速度逆向朝向法线）→ 销毁、充能并按每 20 伤在盾后产能量球。
				dot := proj.Vel.X*dir.X + proj.Vel.Y*dir.Y
				if dot > 0 {
					continue
				}
				if owner := r.fieldOwner(f); owner != nil && owner.Alive && !owner.Downed {
					owner.RestoreEnergy(conversionShieldEnergyGain)
				}
				r.addConversionShieldAbsorb(f, proj.Damage, dir)

				// 圣域堡垒协同：光盾位于共鸣圣光阵内时，挡弹为阵内全体存活站立队友恢复 8 点护盾并节流广播 COMBO_SANCTUARY_BASTION。
				if auras := r.findEnclosingResonanceAuras(f.Pos); len(auras) > 0 {
					f.Tier = 2
					for _, ally := range r.players {
						if !ally.Alive || ally.Downed {
							continue
						}
						for _, aura := range auras {
							if distSq(aura.Pos, ally.Pos) <= aura.Radius*aura.Radius {
								ally.RestoreShield(sanctuaryBastionShieldRestore)
								break
							}
						}
					}
					if f.ComboThrottleTimer <= 0 {
						f.ComboThrottleTimer = sanctuaryBastionComboThrottleSec
						r.broadcastComboEvent(knight.ComboEventKind_COMBO_SANCTUARY_BASTION, f.Pos, auras[0].Radius, f.OwnerID, auras[0].EntityID)
					}
				}
				return true, spawned
			}

			// 友方子弹穿过光壁：蓄能 >= 50% 或处于圣域堡垒协同态时立即获得雷电穿透强化。
			if hasProjectilePassedField(proj, f.EntityID) {
				continue
			}
			markProjectileFieldPassed(proj, f.EntityID)
			r.tryTriggerFieldSynergyMana(proj.OwnerUID, f)
			r.tryImbueCoopElementFromField(proj, f)
			// 同职业防膨胀：已含 ENHANCE_FLAG_THUNDER 的子弹绝不重复叠伤或叠加穿透（折返飞刃按回程位单独放行一次）。
			thunderFlag := uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_THUNDER)
			if proj.BoomerangReturning {
				if proj.BoomerangReturnPassFlags&thunderFlag != 0 {
					continue
				}
				if r.isConversionShieldEnhanced(f) {
					proj.BoomerangReturnPassFlags |= thunderFlag
					proj.Damage = ScaleDamage(proj.Damage, conversionShieldDamageMult)
					proj.EnhanceKind = knight.ProjectileEnhanceKind_PROJ_ENHANCE_THUNDER
					proj.EnhanceFlags |= thunderFlag
				}
				continue
			}
			if proj.EnhanceFlags&thunderFlag != 0 {
				continue
			}
			if r.isConversionShieldEnhanced(f) {
				proj.Damage = ScaleDamage(proj.Damage, conversionShieldDamageMult)
				proj.PierceLeft++
				if proj.HitEntities == nil {
					proj.HitEntities = make(map[uint32]struct{}, proj.PierceLeft)
				}
				proj.EnhanceKind = knight.ProjectileEnhanceKind_PROJ_ENHANCE_THUNDER
				proj.EnhanceFlags |= thunderFlag
			}

		case knight.FieldKind_FIELD_RESONANCE_AURA, knight.FieldKind_FIELD_SHADOW_CLONE:
			if !proj.FromPlayer || hasProjectilePassedField(proj, f.EntityID) {
				continue
			}
			hitR := float64(f.Radius + proj.Radius)
			if distPointToSegmentSq(f.Pos, prevPos, nextPos) > hitR*hitR {
				continue
			}
			markProjectileFieldPassed(proj, f.EntityID)
			r.tryTriggerFieldSynergyMana(proj.OwnerUID, f)
			r.tryImbueCoopElementFromField(proj, f)
		}
	}
	return false, spawned
}

// tickFields 驱动所有战场交互物的单位进入/周期脉冲/延时复刻/到期销毁逻辑。
func (r *Room) tickFields(dtSec float32) {
	for _, p := range r.players {
		tickTimer(&p.AuraPulseDedupTimer, dtSec)
	}
	if len(r.fields) == 0 {
		return
	}
	r.refreshResonanceAuraTiers()
	r.refreshConversionShieldTiers()

	var expiredIDs []uint32
	kept := r.fields[:0]
	for _, f := range r.fields {
		tickTimer(&f.ComboThrottleTimer, dtSec)
		if f.Kind != knight.FieldKind_FIELD_STAGE_PORTAL && f.Duration > 0 {
			f.Duration -= dtSec
			if f.Duration < 0 {
				f.Duration = 0
			}
		}

		switch f.Kind {
		case knight.FieldKind_FIELD_RESONANCE_AURA:
			cfg := mustSkillConfig(SkillConfigResonanceAura)
			inside := r.countAliveAlliesInRadius(f.Pos, f.Radius)
			f.PulseTimer -= dtSec
			if f.PulseTimer <= 0 && f.Duration >= 0 {
				f.PulseTimer += resonanceAuraPulseSec
				if inside >= 1 {
					r2 := f.Radius * f.Radius
					for _, ally := range r.players {
						if !ally.Alive || ally.Downed || distSq(f.Pos, ally.Pos) > r2 {
							continue
						}
						// 多个重叠圣光阵每脉冲对同一玩家去重只奶/回蓝 1 次。
						if ally.AuraPulseDedupTimer <= 0 {
							ally.AuraPulseDedupTimer = resonanceAuraPulseDedupSec
							hpH := ally.RestoreHP(cfg.HealHP)
							shH := ally.RestoreShield(cfg.HealShield)
							if hpH == 0 && shH == 0 && ally.HasteBuffTimer < resonanceAuraHasteSec {
								ally.HasteBuffTimer = resonanceAuraHasteSec
							}
							if f.Tier >= 2 {
								ally.RestoreEnergy(resonanceAuraTier2Energy)
							}
						}
						if f.Tier >= 2 && ally.HasteBuffTimer < resonanceAuraHasteSec {
							ally.HasteBuffTimer = resonanceAuraHasteSec
						}
					}
					if f.Tier >= 3 {
						r.clearEnemyBulletsInRadius(f.Pos, f.Radius, nil)
					}
				}
			}

		case knight.FieldKind_FIELD_SHADOW_CLONE:
			// 队友（含刺客）处于残像作用范围内刷新 ShadowBoostTimer=2.5s（巨化力场同步放大 Buff 半径）。
			boostR := f.Radius * 0.73
			if boostR < shadowCloneBoostRadius {
				boostR = shadowCloneBoostRadius
			}
			boostR2 := boostR * boostR
			for _, ally := range r.players {
				if ally.Alive && !ally.Downed && distSq(f.Pos, ally.Pos) <= boostR2 {
					if ally.ShadowBoostTimer < shadowBoostDurationSec {
						ally.ShadowBoostTimer = shadowBoostDurationSec
					}
				}
			}
			if !f.DelayedActionDone {
				f.DelayedActionTimer -= dtSec
				if f.DelayedActionTimer <= 0 {
					f.DelayedActionDone = true
					cfg := mustSkillConfig(SkillConfigShadowRift)
					dmg := r.calcFieldDamage(f.OwnerUID, cfg.BaseDamage)
					r.triggerAOE(f.OwnerID, f.OwnerUID, true, f.Pos, f.Radius, dmg)
					owner := r.fieldOwner(f)
					var deflectBy *PlayerEntity
					if owner != nil && owner.PassiveUnlocked && owner.PassiveID == PassiveAssassinDeflect {
						deflectBy = owner
					}
					r.clearEnemyBulletsInRadius(f.Pos, f.Radius, deflectBy)
				}
			}

		case knight.FieldKind_FIELD_STAGE_PORTAL:
			// 跨大关传送门激活预热（1.5s）递减至 0，同时保持 Duration 永久不销毁。
			tickTimer(&f.DelayedActionTimer, dtSec)

		case knight.FieldKind_FIELD_HAZARD_POOL:
			f.PulseTimer -= dtSec
			if f.PulseTimer <= 0 && f.Duration >= 0 {
				f.PulseTimer += hazardPoolTickSec
				dmg := f.StoredDamage
				if dmg <= 0 {
					dmg = hazardPoolDefaultDamage
				}
				r2 := f.Radius * f.Radius
				for _, ally := range r.players {
					if !ally.Alive || ally.Downed || ally.InvulnTimer > 0 {
						continue
					}
					if distSq(f.Pos, ally.Pos) <= r2 {
						r.damagePlayer(f.OwnerID, ally, dmg, ally.Pos)
						if r.phase == phaseClosed {
							return
						}
					}
				}
			}
		}

		if r.phase == phaseClosed {
			return
		}

		if f.Duration <= 0 {
			if f.Kind == knight.FieldKind_FIELD_ARCANE_PRISM && !f.DelayedActionDone {
				f.DelayedActionDone = true
				r.triggerPrismNova(f)
			}
			expiredIDs = append(expiredIDs, f.EntityID)
			continue
		}
		kept = append(kept, f)
	}
	clear(r.fields[len(kept):])
	r.fields = kept

	if r.phase == phaseClosed {
		return
	}

	r.refreshResonanceAuraTiers()
	r.refreshConversionShieldTiers()

	if len(expiredIDs) > 0 {
		r.broadcastEntityDespawn(expiredIDs, knight.DespawnReason_DESPAWN_LIFETIME_END)
	}
}

func (r *Room) clearEnemyBulletsInRadius(center Vec2, radius float32, deflectBy *PlayerEntity) {
	if len(r.projectiles) == 0 {
		return
	}
	if r.iteratingProjectiles {
		for _, proj := range r.projectiles {
			if !proj.FromPlayer && !proj.ShockwaveCleared && circlesOverlap(center, radius, proj.Pos, proj.Radius) {
				if deflectBy != nil {
					r.deflectEnemyProjectile(proj, deflectBy)
					continue
				}
				proj.ShockwaveCleared = true
			}
		}
		return
	}
	var despawnIDs []uint32
	kept := r.projectiles[:0]
	for _, proj := range r.projectiles {
		if !proj.FromPlayer && circlesOverlap(center, radius, proj.Pos, proj.Radius) {
			if deflectBy != nil {
				r.deflectEnemyProjectile(proj, deflectBy)
				kept = append(kept, proj)
				continue
			}
			despawnIDs = append(despawnIDs, proj.EntityID)
			continue
		}
		kept = append(kept, proj)
	}
	clear(r.projectiles[len(kept):])
	r.projectiles = kept
	if len(despawnIDs) > 0 {
		r.broadcastEntityDespawn(despawnIDs, knight.DespawnReason_DESPAWN_KILLED)
	}
}

func (r *Room) tickEnemyMarks(e *EnemyEntity, dtSec float32) {
	if e.BeaconTimer > 0 {
		e.BeaconTimer -= dtSec
		if e.BeaconTimer <= 0 {
			e.BeaconTimer = 0
			e.BeaconHits = 0
			e.BeaconOwnerID = 0
			e.BeaconOwnerUID = 0
		}
	}
	if e.ShadowMarkTimer > 0 {
		e.ShadowMarkTimer -= dtSec
		if e.ShadowMarkTimer <= 0 {
			e.ShadowMarkTimer = 0
			e.ShadowMarkOwnerID = 0
			e.ShadowMarkOwnerUID = 0
		}
	}
}

func (r *Room) spawnShadowDarts(ownerID uint32, ownerUID uint64, pos Vec2) {
	dmg := r.calcFieldDamage(ownerUID, shadowMarkDeathDartDmg)
	projR := projectileRadiusFor(ProjConfigPistol)
	var spawned []*knight.EntityState
	for i := 0; i < shadowMarkDeathDartCount; i++ {
		if len(r.projectiles)+len(r.pendingProjectiles) >= maxRoomProjectiles {
			break
		}
		angle := float32(i) * 360.0 / float32(shadowMarkDeathDartCount)
		dart := r.createProjectileFull(ownerID, ownerUID, true, ProjConfigPistol, pos, angle, shadowMarkDeathDartSpeed, shadowMarkDeathDartRange, projR, dmg, 0, 1, 0)
		dart.EnhanceKind = knight.ProjectileEnhanceKind_PROJ_ENHANCE_DEFLECTED
		dart.EnhanceFlags = uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_DEFLECTED)
		spawned = append(spawned, dart.toProto())
	}
	if len(spawned) > 0 {
		r.broadcastEntitySpawn(spawned)
	}
}

// onEnemyHitMarks 处理游侠弱点信标命中累计与满层引爆（单标记 8 击；与暗影裂痕双标记触发「处决连锁」5 击提前引爆）。
func (r *Room) onEnemyHitMarks(attackerUID uint64, e *EnemyEntity) {
	if attackerUID == 0 || e.BeaconTimer <= 0 {
		return
	}
	e.BeaconHits++
	hasDualMark := e.ShadowMarkTimer > 0
	threshold := beaconDetonateMax
	if hasDualMark {
		threshold = beaconDualMarkDetonate
	}
	if e.BeaconHits < threshold {
		return
	}
	ownerID := e.BeaconOwnerID
	ownerUID := e.BeaconOwnerUID
	shadowOwnerID := e.ShadowMarkOwnerID
	shadowOwnerUID := e.ShadowMarkOwnerUID
	pos := e.Pos
	// 先清空标记再触发 AOE，确保引爆伤害绝不递归重入且双标记不会重复炸飞镖。
	e.BeaconTimer = 0
	e.BeaconHits = 0
	e.BeaconOwnerID = 0
	e.BeaconOwnerUID = 0

	cfg := mustSkillConfig(SkillConfigWeaknessBeacon)
	baseDmg := r.calcFieldDamage(ownerUID, cfg.BaseDamage)
	if hasDualMark {
		e.ShadowMarkTimer = 0
		e.ShadowMarkOwnerID = 0
		e.ShadowMarkOwnerUID = 0
	}
	// 破甲 1.20x 仅补算给已清空标记的主目标；范围内其他带暗影裂痕的敌怪在 damageEnemy 中自然只吃 1 次 1.20x，避免二次叠乘 1.44x。
	for _, other := range r.enemies {
		if !other.Alive {
			continue
		}
		if circlesOverlap(pos, cfg.AOERadius, other.Pos, other.Radius) {
			dmg := baseDmg
			if hasDualMark && other == e {
				dmg = ScaleDamage(baseDmg, shadowMarkDamageMult)
			}
			r.damageEnemy(ownerID, ownerUID, other, dmg, other.Pos)
		}
	}
	for _, d := range r.destructibles {
		if !isPlayerDamageableDestructible(d) {
			continue
		}
		if circlesOverlap(pos, cfg.AOERadius, d.Pos, d.Radius) {
			r.damageDestructibleWithCrit(ownerID, d, baseDmg, d.Pos, false)
		}
	}

	if owner, ok := r.byUID[ownerUID]; ok && owner.SkillCD > 0 {
		owner.SkillCD -= 0.5 * owner.SkillCDTotal
		if owner.SkillCD < 0 {
			owner.SkillCD = 0
		}
	}

	if hasDualMark {
		r.spawnShadowDarts(shadowOwnerID, shadowOwnerUID, pos)
		if shadowOwner, ok := r.byUID[shadowOwnerUID]; ok && shadowOwner.SkillCD > 0 {
			shadowOwner.SkillCD -= shadowMarkCooldownRefund
			if shadowOwner.SkillCD < 0 {
				shadowOwner.SkillCD = 0
			}
		}
		r.broadcastComboEvent(knight.ComboEventKind_COMBO_EXECUTION_CHAIN, pos, cfg.AOERadius, ownerID, e.EntityID)
	}
}

// onEnemyDeathMarks 处理刺客暗影裂痕死亡爆发：360° 发射 6 枚暗影飞镖并返还刺客 2.0s 技能 CD。
func (r *Room) onEnemyDeathMarks(e *EnemyEntity) {
	if e.ShadowMarkTimer <= 0 {
		return
	}
	ownerID := e.ShadowMarkOwnerID
	ownerUID := e.ShadowMarkOwnerUID
	pos := e.Pos
	e.ShadowMarkTimer = 0
	e.ShadowMarkOwnerID = 0
	e.ShadowMarkOwnerUID = 0

	r.spawnShadowDarts(ownerID, ownerUID, pos)
	if owner, ok := r.byUID[ownerUID]; ok && owner.SkillCD > 0 {
		owner.SkillCD -= shadowMarkCooldownRefund
		if owner.SkillCD < 0 {
			owner.SkillCD = 0
		}
	}
}
