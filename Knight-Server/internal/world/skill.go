package world

import (
	"math"

	knight "knight-server/protogen"
)

// 主动技能逻辑识别 ID（与 SkillEvent.skill_id 及 TbSkillConfig.id 对应；数值全部源自 Luban 表）。
const (
	SkillConfigFlameBanner      uint32 = 1 // 骑士：烈焰战旗
	SkillConfigWeaknessBeacon   uint32 = 2 // 游侠：弱点信标
	SkillConfigArcanePrism      uint32 = 3 // 法师：奥术棱镜
	SkillConfigResonanceAura    uint32 = 4 // 牧师：共鸣圣光阵
	SkillConfigConversionShield uint32 = 5 // 圣骑士：单向转换光盾
	SkillConfigShadowRift       uint32 = 6 // 刺客：暗影裂隙
)

// SkillStrategy 可扩展的主动技能策略接口。
type SkillStrategy interface {
	ID() uint32
	Cooldown() float32
	Execute(r *Room, p *PlayerEntity, cmd *knight.InputCmd) (posX, posY, dirAngle float32)
}

var builtinSkills = map[uint32]SkillStrategy{
	SkillConfigFlameBanner:      skillFlameBanner{},
	SkillConfigWeaknessBeacon:   skillWeaknessBeacon{},
	SkillConfigArcanePrism:      skillArcanePrism{},
	SkillConfigResonanceAura:    skillResonanceAura{},
	SkillConfigConversionShield: skillConversionShield{},
	SkillConfigShadowRift:       skillShadowRift{},
}

func mustSkillConfig(id uint32) SkillConfig {
	if cfg, ok := skillConfigs[id]; ok {
		return cfg
	}
	return skillConfigs[globalCfg.DefaultSkillID]
}

// GetSkillStrategy 按 skill_id 查找技能策略，未命中时回退默认技能。
func GetSkillStrategy(id uint32) SkillStrategy {
	if s, ok := builtinSkills[id]; ok {
		return s
	}
	return builtinSkills[globalCfg.DefaultSkillID]
}

func skillCooldownForLevel(skillID, level uint32) float32 {
	base := GetSkillStrategy(skillID).Cooldown()
	return base * CharacterSkillCooldownScale(level)
}

// triggerPlayerSkill 校验冷却与能量并执行玩家主动技能，广播 SkillEvent。
func (r *Room) triggerPlayerSkill(p *PlayerEntity, cmd *knight.InputCmd) {
	if !p.Alive || p.Downed || p.SkillCD > 0 {
		return
	}
	strat := GetSkillStrategy(p.SkillID)
	cfg := mustSkillConfig(strat.ID())
	if cfg.EnergyCost > 0 {
		if p.Energy < cfg.EnergyCost {
			return
		}
		p.Energy -= cfg.EnergyCost
	}
	cd := strat.Cooldown() * CharacterSkillCooldownScale(p.Level)
	if p.HasTalent(TalentSkillHaste) {
		cd *= talentSkillHasteCDMult
	}
	p.SkillCD = cd
	p.SkillCDTotal = cd
	p.AnimState = knight.EntityAnimState_ANIM_ATTACKING

	// 法师 Lv6 被动「奥术虹吸」：释放主动技能立刻恢复能量。
	if p.PassiveUnlocked && p.PassiveID == PassiveMageArcaneSiphon {
		p.RestoreEnergy(passiveStatInt32(p.PassiveID, PassiveStatEnergyRestore, 0))
	}

	px, py, dir := strat.Execute(r, p, cmd)
	r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_SkillEvent{
		SkillEvent: &knight.SkillEvent{
			CasterId:    p.EntityID,
			SkillId:     strat.ID(),
			PosX:        px,
			PosY:        py,
			DirAngle:    dir,
			CooldownSec: cd,
		},
	}})
	r.tryTriggerSkillThunderPulse(p)
}

func resolveSkillDir(p *PlayerEntity, cmd *knight.InputCmd) (Vec2, float32) {
	var mx, my float32
	if cmd != nil {
		mx, my = sanitizeMove(cmd.MoveX, cmd.MoveY)
	}
	if mx != 0 || my != 0 {
		mag := float32(math.Hypot(float64(mx), float64(my)))
		dir := Vec2{X: mx / mag, Y: my / mag}
		angle := float32(math.Atan2(float64(dir.Y), float64(dir.X)) * 180.0 / math.Pi)
		return dir, angle
	}
	return degToDir(p.Facing), p.Facing
}

// skillFlameBanner 技能 1（骑士）：身前 2.2u 垂直瞄准方向竖立烈焰战旗（旧战旗先销毁顶替）。
type skillFlameBanner struct{}

func (skillFlameBanner) ID() uint32        { return SkillConfigFlameBanner }
func (skillFlameBanner) Cooldown() float32 { return mustSkillConfig(SkillConfigFlameBanner).CooldownSec }

func (skillFlameBanner) Execute(r *Room, p *PlayerEntity, _ *knight.InputCmd) (float32, float32, float32) {
	cfg := mustSkillConfig(SkillConfigFlameBanner)
	r.replaceOwnerField(p.UID, knight.FieldKind_FIELD_FLAME_BANNER)
	dir := degToDir(p.Facing)
	pos := resolveCollisions(Vec2{X: p.Pos.X + dir.X*2.2, Y: p.Pos.Y + dir.Y*2.2}, 0.4, r.geom)
	r.spawnField(&FieldEntity{
		Kind:            knight.FieldKind_FIELD_FLAME_BANNER,
		OwnerID:         p.EntityID,
		OwnerUID:        p.UID,
		Pos:             pos,
		DirAngle:        p.Facing,
		Radius:          flameBannerHalfWidth,
		Duration:        cfg.DurationSec,
		MaxDuration:     cfg.DurationSec,
		ChargeThreshold: flameBannerChargeGoal,
		Tier:            1,
	})
	return pos.X, pos.Y, p.Facing
}

// skillWeaknessBeacon 技能 2（游侠）：沿摇杆/朝向无敌翻滚 3.2u，并给最近高威胁目标挂 6.0s 弱点信标。
type skillWeaknessBeacon struct{}

func (skillWeaknessBeacon) ID() uint32 { return SkillConfigWeaknessBeacon }
func (skillWeaknessBeacon) Cooldown() float32 {
	return mustSkillConfig(SkillConfigWeaknessBeacon).CooldownSec
}

func (skillWeaknessBeacon) Execute(r *Room, p *PlayerEntity, cmd *knight.InputCmd) (float32, float32, float32) {
	cfg := mustSkillConfig(SkillConfigWeaknessBeacon)
	dir, dirAngle := resolveSkillDir(p, cmd)

	steps := cfg.DashSteps
	if steps < 1 {
		steps = 1
	}
	stepDist := cfg.DashDistance / float32(steps)
	for i := 0; i < steps; i++ {
		next := Vec2{X: p.Pos.X + dir.X*stepDist, Y: p.Pos.Y + dir.Y*stepDist}
		p.Pos = resolveCollisions(next, r.playerRadius, r.geom)
	}
	if p.InvulnTimer < cfg.InvulnSec {
		p.InvulnTimer = cfg.InvulnSec
	}

	if target := r.pickHighThreatEnemy(p.Pos); target != nil {
		target.BeaconTimer = cfg.DurationSec
		target.BeaconOwnerID = p.EntityID
		target.BeaconOwnerUID = p.UID
		target.BeaconHits = 0
	}
	return p.Pos.X, p.Pos.Y, dirAngle
}

// skillArcanePrism 技能 3（法师）：前方 3.0u 处召唤悬浮奥术棱镜（碰撞钳制在墙内，旧棱镜先顶替）。
type skillArcanePrism struct{}

func (skillArcanePrism) ID() uint32        { return SkillConfigArcanePrism }
func (skillArcanePrism) Cooldown() float32 { return mustSkillConfig(SkillConfigArcanePrism).CooldownSec }

func (skillArcanePrism) Execute(r *Room, p *PlayerEntity, _ *knight.InputCmd) (float32, float32, float32) {
	cfg := mustSkillConfig(SkillConfigArcanePrism)
	r.replaceOwnerField(p.UID, knight.FieldKind_FIELD_ARCANE_PRISM)
	dir := degToDir(p.Facing)
	target := Vec2{X: p.Pos.X + dir.X*3.0, Y: p.Pos.Y + dir.Y*3.0}
	pos, _ := sweepCircleAgainstWalls(p.Pos, target, arcanePrismRadius, r.geom)
	pos = resolveCollisions(pos, arcanePrismRadius, r.geom)
	r.spawnField(&FieldEntity{
		Kind:        knight.FieldKind_FIELD_ARCANE_PRISM,
		OwnerID:     p.EntityID,
		OwnerUID:    p.UID,
		Pos:         pos,
		DirAngle:    p.Facing,
		Radius:      arcanePrismRadius,
		Duration:    cfg.DurationSec,
		MaxDuration: cfg.DurationSec,
		Tier:        1,
	})
	return pos.X, pos.Y, p.Facing
}

// skillResonanceAura 技能 4（牧师）：以脚下为中心部署共鸣圣光阵（旧阵先顶替）。
type skillResonanceAura struct{}

func (skillResonanceAura) ID() uint32 { return SkillConfigResonanceAura }
func (skillResonanceAura) Cooldown() float32 {
	return mustSkillConfig(SkillConfigResonanceAura).CooldownSec
}

func (skillResonanceAura) Execute(r *Room, p *PlayerEntity, _ *knight.InputCmd) (float32, float32, float32) {
	cfg := mustSkillConfig(SkillConfigResonanceAura)
	r.replaceOwnerField(p.UID, knight.FieldKind_FIELD_RESONANCE_AURA)
	radius := cfg.AOERadius
	if radius <= 0 {
		radius = 3.4
	}
	tier := uint32(r.countAliveAlliesInRadius(p.Pos, radius))
	if tier < 1 {
		tier = 1
	} else if tier > 3 {
		tier = 3
	}
	r.spawnField(&FieldEntity{
		Kind:        knight.FieldKind_FIELD_RESONANCE_AURA,
		OwnerID:     p.EntityID,
		OwnerUID:    p.UID,
		Pos:         p.Pos,
		DirAngle:    p.Facing,
		Radius:      radius,
		Duration:    cfg.DurationSec,
		MaxDuration: cfg.DurationSec,
		PulseTimer:  resonanceAuraPulseSec,
		Tier:        tier,
	})
	r.refreshResonanceAuraTiers()
	r.refreshConversionShieldTiers()
	return p.Pos.X, p.Pos.Y, p.Facing
}

// skillConversionShield 技能 5（圣骑士）：身前 1.6u 垂直瞄准方向展开单向转换光盾（旧盾先顶替）。
type skillConversionShield struct{}

func (skillConversionShield) ID() uint32 { return SkillConfigConversionShield }
func (skillConversionShield) Cooldown() float32 {
	return mustSkillConfig(SkillConfigConversionShield).CooldownSec
}

func (skillConversionShield) Execute(r *Room, p *PlayerEntity, _ *knight.InputCmd) (float32, float32, float32) {
	cfg := mustSkillConfig(SkillConfigConversionShield)
	r.replaceOwnerField(p.UID, knight.FieldKind_FIELD_CONVERSION_SHIELD)
	dir := degToDir(p.Facing)
	pos := resolveCollisions(Vec2{X: p.Pos.X + dir.X*1.6, Y: p.Pos.Y + dir.Y*1.6}, 0.35, r.geom)
	halfWidth := cfg.AOERadius
	if halfWidth <= 0 {
		halfWidth = conversionShieldHalfWidth
	}
	tier := uint32(1)
	if len(r.findEnclosingResonanceAuras(pos)) > 0 {
		tier = 2
	}
	r.spawnField(&FieldEntity{
		Kind:        knight.FieldKind_FIELD_CONVERSION_SHIELD,
		OwnerID:     p.EntityID,
		OwnerUID:    p.UID,
		Pos:         pos,
		DirAngle:    p.Facing,
		Radius:      halfWidth,
		Duration:    cfg.DurationSec,
		MaxDuration: cfg.DurationSec,
		Tier:        tier,
	})
	return pos.X, pos.Y, p.Facing
}

// skillShadowRift 技能 6（刺客）：沿摇杆/朝向无敌疾跑 3.8u，起点生成暗影残像，沿途及终点 1.4u 造成伤害并挂 4.0s 暗影裂痕。
type skillShadowRift struct{}

func (skillShadowRift) ID() uint32        { return SkillConfigShadowRift }
func (skillShadowRift) Cooldown() float32 { return mustSkillConfig(SkillConfigShadowRift).CooldownSec }

func (skillShadowRift) Execute(r *Room, p *PlayerEntity, cmd *knight.InputCmd) (float32, float32, float32) {
	cfg := mustSkillConfig(SkillConfigShadowRift)
	dir, dirAngle := resolveSkillDir(p, cmd)
	startPos := p.Pos

	steps := cfg.DashSteps
	if steps < 1 {
		steps = 1
	}
	stepDist := cfg.DashDistance / float32(steps)
	for i := 0; i < steps; i++ {
		next := Vec2{X: p.Pos.X + dir.X*stepDist, Y: p.Pos.Y + dir.Y*stepDist}
		p.Pos = resolveCollisions(next, r.playerRadius, r.geom)
	}
	endPos := p.Pos
	if p.InvulnTimer < cfg.InvulnSec {
		p.InvulnTimer = cfg.InvulnSec
	}

	r.replaceOwnerField(p.UID, knight.FieldKind_FIELD_SHADOW_CLONE)
	cloneRadius := cfg.AOERadius
	if cloneRadius <= 0 {
		cloneRadius = 2.2
	}
	r.spawnField(&FieldEntity{
		Kind:               knight.FieldKind_FIELD_SHADOW_CLONE,
		OwnerID:            p.EntityID,
		OwnerUID:           p.UID,
		Pos:                startPos,
		DirAngle:           dirAngle,
		Radius:             cloneRadius,
		Duration:           cfg.DurationSec,
		MaxDuration:        cfg.DurationSec,
		DelayedActionTimer: shadowCloneDelaySec,
		Tier:               1,
	})

	dmg := r.calcPlayerDamage(p, cfg.BaseDamage)
	for _, e := range r.enemies {
		if !e.Alive {
			continue
		}
		hitR := float64(shadowRiftHitRadius + e.Radius)
		if distPointToSegmentSq(e.Pos, startPos, endPos) <= hitR*hitR {
			r.damageEnemy(p.EntityID, p.UID, e, dmg, e.Pos)
			if e.Alive {
				e.ShadowMarkTimer = shadowMarkDurationSec
				e.ShadowMarkOwnerID = p.EntityID
				e.ShadowMarkOwnerUID = p.UID
			}
		}
	}
	// 沿途及终点同样斩击可破坏矿石（跳过重甲巨像巨石掩体 204）。
	for _, d := range r.destructibles {
		if !isPlayerDamageableDestructible(d) {
			continue
		}
		hitR := float64(shadowRiftHitRadius + d.Radius)
		if distPointToSegmentSq(d.Pos, startPos, endPos) <= hitR*hitR {
			r.damageDestructible(p.EntityID, d, dmg, d.Pos)
		}
	}
	return endPos.X, endPos.Y, dirAngle
}
