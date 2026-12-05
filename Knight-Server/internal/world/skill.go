package world

import (
	"math"

	knight "knight-server/protogen"
)

// 主动技能逻辑识别 ID（与 SkillEvent.skill_id 及 TbSkillConfig.id 对应；数值全部源自 Luban 表）。
const (
	SkillConfigDashSlash uint32 = 1 // 冲刺闪避斩
	SkillConfigShield    uint32 = 2 // 圣盾守护
	SkillConfigNovaBurst uint32 = 3 // 范围爆发冲击波
	SkillConfigHealAura  uint32 = 4 // 群体治疗光环
)

// SkillStrategy 可扩展的主动技能策略接口。
type SkillStrategy interface {
	ID() uint32
	Cooldown() float32
	Execute(r *Room, p *PlayerEntity, cmd *knight.InputCmd) (posX, posY, dirAngle float32)
}

var builtinSkills = map[uint32]SkillStrategy{
	SkillConfigDashSlash: skillDashSlash{},
	SkillConfigShield:    skillShield{},
	SkillConfigNovaBurst: skillNovaBurst{},
	SkillConfigHealAura:  skillHealAura{},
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

// triggerPlayerSkill 校验冷却与能量并执行玩家主动技能，广播 SkillEvent。
func (r *Room) triggerPlayerSkill(p *PlayerEntity, cmd *knight.InputCmd) {
	if !p.Alive || p.SkillCD > 0 {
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
	cd := strat.Cooldown()
	p.SkillCD = cd
	p.SkillCDTotal = cd
	p.AnimState = knight.EntityAnimState_ANIM_ATTACKING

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
}

// skillDashSlash 技能 1：冲刺位移 + 无敌帧 + 落点范围斩击（数值源自 TbSkillConfig）。
type skillDashSlash struct{}

func (skillDashSlash) ID() uint32        { return SkillConfigDashSlash }
func (skillDashSlash) Cooldown() float32 { return mustSkillConfig(SkillConfigDashSlash).CooldownSec }

func (skillDashSlash) Execute(r *Room, p *PlayerEntity, cmd *knight.InputCmd) (float32, float32, float32) {
	cfg := mustSkillConfig(SkillConfigDashSlash)
	mx, my := sanitizeMove(cmd.MoveX, cmd.MoveY)
	var dir Vec2
	dirAngle := p.Facing
	if mx != 0 || my != 0 {
		mag := float32(math.Hypot(float64(mx), float64(my)))
		dir = Vec2{X: mx / mag, Y: my / mag}
		dirAngle = float32(math.Atan2(float64(dir.Y), float64(dir.X)) * 180.0 / math.Pi)
	} else {
		dir = degToDir(p.Facing)
	}

	steps := cfg.DashSteps
	if steps < 1 {
		steps = 1
	}
	stepDist := cfg.DashDistance / float32(steps)
	for i := 0; i < steps; i++ {
		next := Vec2{X: p.Pos.X + dir.X*stepDist, Y: p.Pos.Y + dir.Y*stepDist}
		p.Pos = resolveCollisions(next, r.playerRadius, r.mapDef)
	}

	p.InvulnTimer = cfg.InvulnSec
	dmg := r.calcPlayerDamage(p, cfg.BaseDamage)
	r.triggerAOE(p.EntityID, p.UID, true, p.Pos, cfg.AOERadius, dmg)
	return p.Pos.X, p.Pos.Y, dirAngle
}

// skillShield 技能 2：圣盾守护（持续时间与减伤源自 TbSkillConfig / TbGlobalConfig）。
type skillShield struct{}

func (skillShield) ID() uint32        { return SkillConfigShield }
func (skillShield) Cooldown() float32 { return mustSkillConfig(SkillConfigShield).CooldownSec }

func (skillShield) Execute(_ *Room, p *PlayerEntity, _ *knight.InputCmd) (float32, float32, float32) {
	cfg := mustSkillConfig(SkillConfigShield)
	if p.ShieldTimer < cfg.DurationSec {
		p.ShieldTimer = cfg.DurationSec
	}
	return p.Pos.X, p.Pos.Y, p.Facing
}

// skillNovaBurst 技能 3：以自身为中心范围爆发（数值源自 TbSkillConfig）。
type skillNovaBurst struct{}

func (skillNovaBurst) ID() uint32        { return SkillConfigNovaBurst }
func (skillNovaBurst) Cooldown() float32 { return mustSkillConfig(SkillConfigNovaBurst).CooldownSec }

func (skillNovaBurst) Execute(r *Room, p *PlayerEntity, _ *knight.InputCmd) (float32, float32, float32) {
	cfg := mustSkillConfig(SkillConfigNovaBurst)
	dmg := r.calcPlayerDamage(p, cfg.BaseDamage)
	r.triggerAOE(p.EntityID, p.UID, true, p.Pos, cfg.AOERadius, dmg)
	return p.Pos.X, p.Pos.Y, p.Facing
}

// skillHealAura 技能 4：范围内所有存活队友恢复 HP 与 Shield（数值源自 TbSkillConfig）。
type skillHealAura struct{}

func (skillHealAura) ID() uint32        { return SkillConfigHealAura }
func (skillHealAura) Cooldown() float32 { return mustSkillConfig(SkillConfigHealAura).CooldownSec }

func (skillHealAura) Execute(r *Room, p *PlayerEntity, _ *knight.InputCmd) (float32, float32, float32) {
	cfg := mustSkillConfig(SkillConfigHealAura)
	radiusSq := cfg.AOERadius * cfg.AOERadius
	for _, ally := range r.players {
		if !ally.Alive {
			continue
		}
		if distSq(p.Pos, ally.Pos) <= radiusSq {
			ally.RestoreHP(cfg.HealHP)
			ally.RestoreShield(cfg.HealShield)
		}
	}
	return p.Pos.X, p.Pos.Y, p.Facing
}
