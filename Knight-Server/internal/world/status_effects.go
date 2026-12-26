package world

import (
	"math"
	"sort"

	knight "knight-server/protogen"
)

// 元素异常、控制与战术标记权威常量（对齐 玩法内容扩充设计文档 §4.2 / D2）。
const (
	burnDefaultDurationSec   float32 = 3.0
	burnTickIntervalSec      float32 = 0.5
	burnDefaultTickDamage    int32   = 8
	flareBurnDurationSec     float32 = 2.5

	freezeDefaultDurationSec float32 = 2.5
	freezeMoveSpeedMult      float32 = 0.50
	freezeAttackCDRate       float32 = 0.65

	shockDefaultDurationSec float32 = 3.0
	shockChainThrottleSec   float32 = 0.35
	shockChainRadius        float32 = 3.2
	shockChainMaxTargets    int     = 2
	shockChainDamageRatio   float64 = 0.30
	shockChainMinDamage     int32   = 6

	poisonDefaultDurationSec float32 = 4.0
	poisonTickIntervalSec    float32 = 0.5
	poisonDefaultTickDamage  int32   = 7
	poisonVulnerabilityMult  float64 = 1.15

	stunDefaultDurationSec float32 = 1.2
	bossStunDurationScale  float32 = 0.30
	bossStunMoveSpeedMult  float32 = 0.80

	flareMarkDefaultDuration float32 = 5.0
	flareMarkCritBonus       float32 = 0.20

	elementReactionCooldownSec float32 = 0.65

	shatterBaseRadius     float32 = 2.6
	shatterBaseDamage     int32   = 32
	shatterVulnerableSec  float32 = 2.5
	shatterVulnerableMult float64 = 1.25

	venomBlastBaseRadius      float32 = 3.0
	venomBlastBaseDamage      int32   = 34
	venomBlastSpreadPoisonSec float32 = 3.0
	venomBlastSpreadBurnSec   float32 = 2.5

	overloadBaseRadius    float32 = 2.8
	overloadBaseDamage    int32   = 28
	overloadKnockbackDist float32 = 1.35
	overloadStunSec       float32 = 0.8
)

// EnemyStatusState 敌怪/Boss 结构化轻量化元素异常与控制状态容器（嵌入 EnemyEntity）。
// 统一承载灼烧（Burn）、冰冻/减速（Freeze）、感电（Shock）、中毒（Poison）、眩晕（Stun）
// 以及信号枪团队暴击标记（FlareMark），并输出 EntityState.element_status_mask 位掩码。
type EnemyStatusState struct {
	// Burn（灼烧, bit0）：持续火焰 DoT（TriggerHitMarks=false，不白嫖弱点信标）
	BurnTimer      float32
	BurnTickTimer  float32
	BurnDamageTick int32
	BurnOwnerID    uint32
	BurnOwnerUID   uint64

	// Freeze（冰冻/减速, bit1）：移速×50%，AI 攻击冷却速率×65%
	FreezeTimer float32

	// Shock（感电, bit2）：受直接伤害且不在 0.35s 节流期内时向 3.2u 内最多 2 敌怪跳转连锁电伤
	ShockTimer    float32
	ShockChainCD  float32
	ShockOwnerID  uint32
	ShockOwnerUID uint64

	// Poison（中毒, bit3）：持续毒伤 DoT（TriggerHitMarks=false）+ 全伤害易伤 ×1.15
	PoisonTimer      float32
	PoisonTickTimer  float32
	PoisonDamageTick int32
	PoisonOwnerID    uint32
	PoisonOwnerUID   uint64

	// Stun（眩晕, bit4）：普通/精英停止移动与攻击；Boss 持续时间折算 30% 仅轻减速防逃课
	StunTimer float32

	// FlareMark（信号枪暴击标记, mark_mask bit2=4）：全队对其暴击率 +20%
	FlareMarkTimer float32

	// ElementReactionCD 跨元素反应单目标冷却（防止高频弹幕/多段跳伤无限引爆）
	ElementReactionCD float32
}

// ElementStatusMask 返回同步给客户端的 ElementStatusFlag 位掩码。
func (s *EnemyStatusState) ElementStatusMask() uint32 {
	var mask uint32
	if s.BurnTimer > 0 {
		mask |= uint32(knight.ElementStatusFlag_ELEMENT_STATUS_BURN)
	}
	if s.FreezeTimer > 0 {
		mask |= uint32(knight.ElementStatusFlag_ELEMENT_STATUS_FREEZE)
	}
	if s.ShockTimer > 0 {
		mask |= uint32(knight.ElementStatusFlag_ELEMENT_STATUS_SHOCK)
	}
	if s.PoisonTimer > 0 {
		mask |= uint32(knight.ElementStatusFlag_ELEMENT_STATUS_POISON)
	}
	if s.StunTimer > 0 {
		mask |= uint32(knight.ElementStatusFlag_ELEMENT_STATUS_STUN)
	}
	return mask
}

// IsHardStunned 判断敌怪是否处于完全硬控眩晕态（Boss 默认免疫硬控仅轻减速，除非进入机制瘫痪 HardStunOverride）。
func (e *EnemyEntity) IsHardStunned() bool {
	if e == nil || e.StunTimer <= 0 {
		return false
	}
	if e.IsBoss {
		return e.HardStunOverride
	}
	return true
}

// MoveSpeedScale 计算冰冻减速与 Boss 轻眩晕减速对敌怪移速的综合倍率。
func (e *EnemyEntity) MoveSpeedScale() float32 {
	if e == nil {
		return 1.0
	}
	scale := float32(1.0)
	if e.FreezeTimer > 0 {
		scale *= freezeMoveSpeedMult
	}
	if e.IsBoss && e.StunTimer > 0 {
		scale *= bossStunMoveSpeedMult
	}
	return scale
}

// AttackCooldownRate 计算元素异常对敌怪 AI 攻击冷却推进速率的影响（冰冻降为 65%）。
func (e *EnemyEntity) AttackCooldownRate() float32 {
	if e != nil && e.FreezeTimer > 0 {
		return freezeAttackCDRate
	}
	return 1.0
}

// enemyBonusCritRate 返回敌怪当前共享标记（弱点信标 + 信号枪标记）提供的额外团队暴击率。
func enemyBonusCritRate(e *EnemyEntity) float32 {
	if e == nil {
		return 0
	}
	var bonus float32
	if e.BeaconTimer > 0 {
		bonus += beaconCritBonus
	}
	if e.FlareMarkTimer > 0 {
		bonus += flareMarkCritBonus
	}
	return bonus
}

// applyEnemyBurn 对敌怪施加或刷新灼烧 DoT（保留更高时长与单跳伤害），并检测跨元素剧变。
func (r *Room) applyEnemyBurn(e *EnemyEntity, ownerID uint32, ownerUID uint64, durationSec float32, tickDmg int32) {
	if r.phase == phaseClosed || e == nil || !e.Alive || durationSec <= 0 || tickDmg <= 0 {
		return
	}
	if e.BurnTimer < durationSec {
		e.BurnTimer = durationSec
	}
	if e.BurnTickTimer <= 0 {
		e.BurnTickTimer = burnTickIntervalSec
	}
	if tickDmg > e.BurnDamageTick {
		e.BurnDamageTick = tickDmg
	}
	e.BurnOwnerID = ownerID
	e.BurnOwnerUID = ownerUID
	r.tryTriggerElementReaction(e, uint32(knight.ElementStatusFlag_ELEMENT_STATUS_BURN), ownerID, ownerUID)
}

// applyEnemyFreeze 对敌怪施加或刷新冰冻/减速状态（兼容既有调用方）。
func (r *Room) applyEnemyFreeze(e *EnemyEntity, durationSec float32) {
	r.applyEnemyFreezeBy(e, 0, 0, durationSec)
}

// applyEnemyFreezeBy 对敌怪施加或刷新冰冻/减速状态并归因施法者以检测跨元素碎冰。
func (r *Room) applyEnemyFreezeBy(e *EnemyEntity, ownerID uint32, ownerUID uint64, durationSec float32) {
	if r.phase == phaseClosed || e == nil || !e.Alive || durationSec <= 0 {
		return
	}
	if r.tryTriggerElementReaction(e, uint32(knight.ElementStatusFlag_ELEMENT_STATUS_FREEZE), ownerID, ownerUID) {
		return
	}
	if e.FreezeTimer < durationSec {
		e.FreezeTimer = durationSec
	}
}

// applyEnemyShock 对敌怪施加或刷新感电状态，并检测跨元素剧变。
func (r *Room) applyEnemyShock(e *EnemyEntity, ownerID uint32, ownerUID uint64, durationSec float32) {
	if r.phase == phaseClosed || e == nil || !e.Alive || durationSec <= 0 {
		return
	}
	if e.ShockTimer < durationSec {
		e.ShockTimer = durationSec
	}
	e.ShockOwnerID = ownerID
	e.ShockOwnerUID = ownerUID
	r.tryTriggerElementReaction(e, uint32(knight.ElementStatusFlag_ELEMENT_STATUS_SHOCK), ownerID, ownerUID)
}

// applyEnemyPoison 对敌怪施加或刷新中毒 DoT 与 +15% 易伤状态，并检测跨元素剧变。
func (r *Room) applyEnemyPoison(e *EnemyEntity, ownerID uint32, ownerUID uint64, durationSec float32, tickDmg int32) {
	if r.phase == phaseClosed || e == nil || !e.Alive || durationSec <= 0 || tickDmg <= 0 {
		return
	}
	if e.PoisonTimer < durationSec {
		e.PoisonTimer = durationSec
	}
	if e.PoisonTickTimer <= 0 {
		e.PoisonTickTimer = poisonTickIntervalSec
	}
	if tickDmg > e.PoisonDamageTick {
		e.PoisonDamageTick = tickDmg
	}
	e.PoisonOwnerID = ownerID
	e.PoisonOwnerUID = ownerUID
	r.tryTriggerElementReaction(e, uint32(knight.ElementStatusFlag_ELEMENT_STATUS_POISON), ownerID, ownerUID)
}

// tryTriggerElementReaction 在敌怪携带互补元素时触发权威跨元素反应，返回是否消耗了入站元素本身（如碎冰消耗 Freeze）。
func (r *Room) tryTriggerElementReaction(e *EnemyEntity, incomingFlag uint32, attackerID uint32, attackerUID uint64) bool {
	if r.phase == phaseClosed || r.inElementReaction || e == nil || !e.Alive || e.InvulnActive || e.ElementReactionCD > 0 {
		return false
	}
	const (
		burnBit   = uint32(knight.ElementStatusFlag_ELEMENT_STATUS_BURN)
		freezeBit = uint32(knight.ElementStatusFlag_ELEMENT_STATUS_FREEZE)
		shockBit  = uint32(knight.ElementStatusFlag_ELEMENT_STATUS_SHOCK)
		poisonBit = uint32(knight.ElementStatusFlag_ELEMENT_STATUS_POISON)
	)

	var kind knight.ComboEventKind
	switch {
	case (incomingFlag == burnBit && e.PoisonTimer > 0) || (incomingFlag == poisonBit && e.BurnTimer > 0):
		kind = knight.ComboEventKind_COMBO_ELEMENT_VENOM_BLAST
	case (incomingFlag == freezeBit && (e.BurnTimer > 0 || e.ShockTimer > 0)) ||
		((incomingFlag == burnBit || incomingFlag == shockBit) && e.FreezeTimer > 0):
		kind = knight.ComboEventKind_COMBO_ELEMENT_SHATTER
	case (incomingFlag == burnBit && e.ShockTimer > 0) || (incomingFlag == shockBit && e.BurnTimer > 0):
		kind = knight.ComboEventKind_COMBO_ELEMENT_OVERLOAD
	default:
		return false
	}

	e.ElementReactionCD = elementReactionCooldownSec
	r.inElementReaction = true
	defer func() { r.inElementReaction = false }()

	var radius float32
	var baseDmg int32
	switch kind {
	case knight.ComboEventKind_COMBO_ELEMENT_SHATTER:
		radius = shatterBaseRadius
		baseDmg = shatterBaseDamage
	case knight.ComboEventKind_COMBO_ELEMENT_VENOM_BLAST:
		radius = venomBlastBaseRadius
		baseDmg = venomBlastBaseDamage
	case knight.ComboEventKind_COMBO_ELEMENT_OVERLOAD:
		radius = overloadBaseRadius
		baseDmg = overloadBaseDamage
	}

	if attackerUID != 0 {
		if attacker, ok := r.byUID[attackerUID]; ok && attacker != nil && attacker.HasTalent(TalentElementalCatalyst) {
			radius *= talentCatalystReactionMult
			baseDmg = ScaleDamage(baseDmg, float64(talentCatalystReactionMult))
		}
	}

	dmg := r.calcFieldDamage(attackerUID, baseDmg)
	origin := e.Pos
	primaryID := e.EntityID
	consumedIncoming := false

	switch kind {
	case knight.ComboEventKind_COMBO_ELEMENT_SHATTER:
		e.FreezeTimer = 0
		if incomingFlag == freezeBit {
			consumedIncoming = true
		}
		r.broadcastComboEvent(knight.ComboEventKind_COMBO_ELEMENT_SHATTER, origin, radius, attackerID, primaryID)
		for _, target := range r.enemies {
			if r.phase == phaseClosed {
				break
			}
			if !target.Alive || !circlesOverlap(origin, radius, target.Pos, target.Radius) {
				continue
			}
			if target.VulnerableTimer < shatterVulnerableSec {
				target.VulnerableTimer = shatterVulnerableSec
			}
			if target.VulnerableMult < shatterVulnerableMult {
				target.VulnerableMult = shatterVulnerableMult
			}
			target.BossMechFlags |= uint32(knight.BossMechFlag_BOSS_MECH_VULNERABLE)
			r.damageEnemyWithOptions(attackerID, attackerUID, target, dmg, target.Pos, damageEnemyOptions{
				TriggerHitMarks:   false,
				BypassFrontShield: true,
				DamageFlags:       uint32(knight.DamageFeedbackFlag_DAMAGE_FEEDBACK_REACTION_BLAST),
			})
		}

	case knight.ComboEventKind_COMBO_ELEMENT_VENOM_BLAST:
		r.broadcastComboEvent(knight.ComboEventKind_COMBO_ELEMENT_VENOM_BLAST, origin, radius, attackerID, primaryID)
		spreadPoisonTick := r.calcFieldDamage(attackerUID, poisonDefaultTickDamage)
		spreadBurnTick := r.calcFieldDamage(attackerUID, burnDefaultTickDamage)
		for _, target := range r.enemies {
			if r.phase == phaseClosed {
				break
			}
			if !target.Alive || !circlesOverlap(origin, radius, target.Pos, target.Radius) {
				continue
			}
			r.damageEnemyWithOptions(attackerID, attackerUID, target, dmg, target.Pos, damageEnemyOptions{
				TriggerHitMarks:   false,
				BypassFrontShield: true,
				DamageFlags:       uint32(knight.DamageFeedbackFlag_DAMAGE_FEEDBACK_REACTION_BLAST),
			})
			if target.Alive && target.EntityID != primaryID {
				r.applyEnemyPoison(target, attackerID, attackerUID, venomBlastSpreadPoisonSec, spreadPoisonTick)
				r.applyEnemyBurn(target, attackerID, attackerUID, venomBlastSpreadBurnSec, spreadBurnTick)
				if target.ElementReactionCD < elementReactionCooldownSec {
					target.ElementReactionCD = elementReactionCooldownSec
				}
			}
		}

	case knight.ComboEventKind_COMBO_ELEMENT_OVERLOAD:
		r.broadcastComboEvent(knight.ComboEventKind_COMBO_ELEMENT_OVERLOAD, origin, radius, attackerID, primaryID)
		var attackerPos Vec2
		hasAttackerPos := false
		if attackerUID != 0 {
			if attacker, ok := r.byUID[attackerUID]; ok && attacker != nil {
				attackerPos = attacker.Pos
				hasAttackerPos = true
			}
		}
		for _, target := range r.enemies {
			if r.phase == phaseClosed {
				break
			}
			if !target.Alive || !circlesOverlap(origin, radius, target.Pos, target.Radius) {
				continue
			}
			r.damageEnemyWithOptions(attackerID, attackerUID, target, dmg, target.Pos, damageEnemyOptions{
				TriggerHitMarks:   false,
				BypassFrontShield: true,
				DamageFlags:       uint32(knight.DamageFeedbackFlag_DAMAGE_FEEDBACK_REACTION_BLAST),
			})
			if !target.Alive {
				continue
			}
			var kbDir Vec2
			dx := target.Pos.X - origin.X
			dy := target.Pos.Y - origin.Y
			if d := float32(hypot(dx, dy)); d > 1e-4 {
				kbDir = Vec2{X: dx / d, Y: dy / d}
			} else if hasAttackerPos {
				adx := target.Pos.X - attackerPos.X
				ady := target.Pos.Y - attackerPos.Y
				if ad := float32(hypot(adx, ady)); ad > 1e-4 {
					kbDir = Vec2{X: adx / ad, Y: ady / ad}
				} else {
					kbDir = Vec2{X: 1, Y: 0}
				}
			} else {
				kbDir = Vec2{X: 1, Y: 0}
			}
			r.applyKnockback(target, kbDir, overloadKnockbackDist)
			r.applyEnemyStun(target, overloadStunSec)
		}
	}

	return consumedIncoming
}

// tryTriggerCatalystDeathNova 天赋 15（元素剧变）：击杀携带元素异常的敌人时引发 2.8u 元素瘟疫新星并传染异常。
func (r *Room) tryTriggerCatalystDeathNova(attackerID uint32, attackerUID uint64, dead *EnemyEntity) {
	if r.phase == phaseClosed || r.inElementReaction || attackerUID == 0 || dead == nil {
		return
	}
	attacker, ok := r.byUID[attackerUID]
	if !ok || attacker == nil || !attacker.HasTalent(TalentElementalCatalyst) {
		return
	}
	hadBurn := dead.BurnTimer > 0
	hadFreeze := dead.FreezeTimer > 0
	hadShock := dead.ShockTimer > 0
	hadPoison := dead.PoisonTimer > 0
	if !hadBurn && !hadFreeze && !hadShock && !hadPoison {
		return
	}

	r.inElementReaction = true
	defer func() { r.inElementReaction = false }()

	origin := dead.Pos
	novaDmg := r.calcPlayerDamage(attacker, talentCatalystNovaDamage)
	burnTick := r.calcPlayerDamage(attacker, burnDefaultTickDamage)
	poisonTick := r.calcPlayerDamage(attacker, poisonDefaultTickDamage)

	for _, other := range r.enemies {
		if r.phase == phaseClosed {
			return
		}
		if !other.Alive || other.EntityID == dead.EntityID {
			continue
		}
		if !circlesOverlap(origin, talentCatalystNovaRadius, other.Pos, other.Radius) {
			continue
		}
		r.damageEnemyWithOptions(attackerID, attackerUID, other, novaDmg, other.Pos, damageEnemyOptions{
			TriggerHitMarks:   false,
			BypassFrontShield: true,
			DamageFlags:       uint32(knight.DamageFeedbackFlag_DAMAGE_FEEDBACK_REACTION_BLAST),
		})
		if !other.Alive {
			continue
		}
		if hadBurn {
			r.applyEnemyBurn(other, attackerID, attackerUID, 2.5, burnTick)
		}
		if hadFreeze {
			r.applyEnemyFreezeBy(other, attackerID, attackerUID, 2.0)
		}
		if hadShock {
			r.applyEnemyShock(other, attackerID, attackerUID, 2.5)
		}
		if hadPoison {
			r.applyEnemyPoison(other, attackerID, attackerUID, 3.0, poisonTick)
		}
	}
}

// applyEnemyStun 对敌怪施加眩晕（Boss 持续时间折算 30% 且仅轻减速防逃课）。
func (r *Room) applyEnemyStun(e *EnemyEntity, durationSec float32) {
	if r.phase == phaseClosed || e == nil || !e.Alive || durationSec <= 0 {
		return
	}
	effective := durationSec
	if e.IsBoss {
		effective *= bossStunDurationScale
	}
	if e.StunTimer < effective {
		e.StunTimer = effective
	}
	// 护盾图腾师被硬晕时立即解除连线减伤；小怪被硬晕打断当前前摇与冲锋
	if e.IsHardStunned() {
		e.clearTelegraph()
		e.ChargerDashTimer = 0
		e.ChargerHitUIDs = nil
		if e.ConfigID == EnemyConfigLinkTotem {
			e.LinkedTargetID = 0
			r.refreshD3LinksAndMechFlags()
		}
	}
}

// applyEnemyFlareMark 对敌怪施加或刷新信号枪团队暴击标记（全队暴击率 +20%）。
func (r *Room) applyEnemyFlareMark(e *EnemyEntity, durationSec float32) {
	if r.phase == phaseClosed || e == nil || !e.Alive || durationSec <= 0 {
		return
	}
	if e.FlareMarkTimer < durationSec {
		e.FlareMarkTimer = durationSec
	}
}

// tickEnemyBurn 推进灼烧 DoT（供统一状态推进与既有单测直接调用）。
func (r *Room) tickEnemyBurn(e *EnemyEntity, dtSec float32) {
	if r.phase == phaseClosed || e == nil || !e.Alive || e.BurnTimer <= 0 {
		return
	}
	e.BurnTimer -= dtSec
	e.BurnTickTimer -= dtSec
	for e.BurnTickTimer <= 0 && e.Alive {
		if r.phase == phaseClosed {
			return
		}
		e.BurnTickTimer += burnTickIntervalSec
		r.damageEnemyWithOptions(e.BurnOwnerID, e.BurnOwnerUID, e, e.BurnDamageTick, e.Pos, damageEnemyOptions{
			TriggerHitMarks: false,
			DamageFlags:     uint32(knight.DamageFeedbackFlag_DAMAGE_FEEDBACK_DOT_BURN),
		})
		if e.BurnTimer <= 0 {
			break
		}
	}
	if e.BurnTimer <= 0 || !e.Alive {
		e.BurnTimer = 0
		e.BurnTickTimer = 0
		e.BurnDamageTick = 0
		e.BurnOwnerID = 0
		e.BurnOwnerUID = 0
	}
}

func (r *Room) tickEnemyPoison(e *EnemyEntity, dtSec float32) {
	if r.phase == phaseClosed || e == nil || !e.Alive || e.PoisonTimer <= 0 {
		return
	}
	e.PoisonTimer -= dtSec
	e.PoisonTickTimer -= dtSec
	for e.PoisonTickTimer <= 0 && e.Alive {
		if r.phase == phaseClosed {
			return
		}
		e.PoisonTickTimer += poisonTickIntervalSec
		r.damageEnemyWithOptions(e.PoisonOwnerID, e.PoisonOwnerUID, e, e.PoisonDamageTick, e.Pos, damageEnemyOptions{
			TriggerHitMarks: false,
			DamageFlags:     uint32(knight.DamageFeedbackFlag_DAMAGE_FEEDBACK_DOT_POISON),
		})
		if e.PoisonTimer <= 0 {
			break
		}
	}
	if e.PoisonTimer <= 0 || !e.Alive {
		e.PoisonTimer = 0
		e.PoisonTickTimer = 0
		e.PoisonDamageTick = 0
		e.PoisonOwnerID = 0
		e.PoisonOwnerUID = 0
	}
}

// tickEnemyStatusEffects 统一推进敌怪的 4 种元素异常、眩晕硬控与信号枪标记计时器。
func (r *Room) tickEnemyStatusEffects(e *EnemyEntity, dtSec float32) {
	if r.phase == phaseClosed || e == nil || !e.Alive {
		return
	}
	tickTimer(&e.FreezeTimer, dtSec)
	tickTimer(&e.StunTimer, dtSec)
	if e.StunTimer <= 0 {
		e.HardStunOverride = false
	}
	tickTimer(&e.FlareMarkTimer, dtSec)
	tickTimer(&e.ElementReactionCD, dtSec)
	tickTimer(&e.ShockChainCD, dtSec)
	if e.ShockTimer > 0 {
		e.ShockTimer -= dtSec
		if e.ShockTimer <= 0 {
			e.ShockTimer = 0
			e.ShockOwnerID = 0
			e.ShockOwnerUID = 0
		}
	}
	r.tickEnemyBurn(e, dtSec)
	if r.phase == phaseClosed || !e.Alive {
		return
	}
	r.tickEnemyPoison(e, dtSec)
}

// triggerShockChain 感电目标受直接伤害时，向 3.2u 内最多 2 个最近存活敌怪跳转连锁电伤（防递归）。
func (r *Room) triggerShockChain(attackerID uint32, attackerUID uint64, sourceEnemyID uint32, origin Vec2, rawDmg int32) {
	if r.phase == phaseClosed || rawDmg <= 0 {
		return
	}
	chainDmg := int32(math.Round(float64(rawDmg) * shockChainDamageRatio))
	if chainDmg < shockChainMinDamage {
		chainDmg = shockChainMinDamage
	}

	type candidate struct {
		enemy *EnemyEntity
		d2    float32
	}
	maxR2 := shockChainRadius * shockChainRadius
	candidates := make([]candidate, 0, 4)
	for _, other := range r.enemies {
		if !other.Alive || other.EntityID == sourceEnemyID {
			continue
		}
		d2 := distSq(origin, other.Pos)
		if d2 <= maxR2 {
			candidates = append(candidates, candidate{enemy: other, d2: d2})
		}
	}
	if len(candidates) == 0 {
		return
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].d2 != candidates[j].d2 {
			return candidates[i].d2 < candidates[j].d2
		}
		return candidates[i].enemy.EntityID < candidates[j].enemy.EntityID
	})
	if len(candidates) > shockChainMaxTargets {
		candidates = candidates[:shockChainMaxTargets]
	}

	for _, c := range candidates {
		if r.phase == phaseClosed {
			return
		}
		if !c.enemy.Alive {
			continue
		}
		targetID := c.enemy.EntityID
		r.broadcastComboEvent(knight.ComboEventKind_COMBO_SHOCK_CHAIN, origin, shockChainRadius, sourceEnemyID, targetID)
		r.damageEnemyWithOptions(attackerID, attackerUID, c.enemy, chainDmg, c.enemy.Pos, damageEnemyOptions{
			IsCrit:          false,
			TriggerHitMarks: false,
		})
	}
}
