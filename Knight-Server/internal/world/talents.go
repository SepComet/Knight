package world

import (
	"log"
	"math/rand/v2"
	"sort"
	"time"

	knight "knight-server/protogen"
)

// D4 局内构筑：18 个局内天赋 ID（1..7 & 13..16 通用流派，8..12 & 17..18 多人专属）与权威数值常量。
const (
	TalentBulletBounce     uint32 = 1  // 子弹反弹+1：远程子弹 BounceLeft += 1
	TalentCritEnergy       uint32 = 2  // 暴击回蓝：暴击命中敌怪回 +4 能量（0.25s 节流）
	TalentPrecisionCrit    uint32 = 3  // 精准暴击：基础暴击率 +12%，远程散布角 InaccuracyDeg * 0.65
	TalentMeleeMastery     uint32 = 4  // 近战强化：近战范围 * 1.25，近战消弹每弹 +3 能量（单次上限 +9）
	TalentShieldShockwave  uint32 = 5  // 破盾冲击波：护盾从 >0 被打碎归 0 时触发 3.5u 清弹 + 30 伤害冲击波（5.0s 冷却）
	TalentMaxVitality      uint32 = 6  // 生命护盾扩容：立即且永久 MaxHP +20、MaxShield +15 并立刻回复对应血盾
	TalentSkillHaste       uint32 = 7  // 技能极速：主动技能冷却 * 0.80
	TalentCoopAuraHaste    uint32 = 8  // 并肩作战：距任意其他存活站立队友 <= 4.5u 时攻速 +15%（WeaponCD * 0.87）
	TalentFieldSynergyMana uint32 = 9  // 场域共鸣回蓝：自己发射的子弹穿过任意队友战场交互物回 +5 能量（0.30s 节流）
	TalentAssistShield     uint32 = 10 // 协战护盾：队友击杀敌怪（或自己击杀）恢复 +6 护盾（1.0s 节流）
	TalentReviveFury       uint32 = 11 // 浴火救援：成功救援队友或被拉起后，双方均获 5.0s 狂暴（HasteBuff & ShadowBoost）
	TalentTeamVitalAura    uint32 = 12 // 战术补给：进入新小关或清完战斗房时，全队存活玩家额外恢复 +15 护盾与 +20 能量

	// 高显性质变天赋（ID 13..16 通用流派，ID 17..18 多人专属）
	TalentMultiShot         uint32 = 13 // 多重火力：散射+2弹丸/扇角×1.20，单发远程与光束额外分裂1道65%伤害副弹道
	TalentSwordWave         uint32 = 14 // 剑气纵横：每次近战斩出6.0u穿透2的65%伤害剑气；近场域升级三道扇形剑气
	TalentElementalCatalyst uint32 = 15 // 元素剧变：跨元素反应范围与伤害+35%；击杀带异常敌人引发2.8u元素瘟疫新星
	TalentThunderPulse      uint32 = 16 // 雷霆脉动：施放主动技能向4.5u内最多3敌劈下28伤+3s感电雷弧
	TalentGiantFields       uint32 = 17 // 巨化力场：部署交互物范围×1.35、持续时间+2.0s
	TalentCoopElementalAmmo uint32 = 18 // 元素共鸣弹：靠近5.0u队友或子弹穿队友交互物时无属性攻击自动轮流附魔火/冰/雷

	talentOfferCount                   int     = 3
	talentSelectTimeoutSec             float32 = 15.0
	talentProgressBroadcastIntervalSec float32 = 1.0

	stagePortalRadius        float32 = 2.0
	stagePortalTriggerRadius float32 = 2.2
	stagePortalWarmupSec     float32 = 1.5
	stagePortalInfiniteDur   float32 = 99999.0

	talentCritEnergyAmount          int32   = 4
	talentCritEnergyThrottleSec     float32 = 0.25
	talentPrecisionCritBonus        float32 = 0.12
	talentPrecisionInaccuracyMult   float32 = 0.65
	talentMeleeRangeMult            float32 = 1.25
	talentMeleeClearEnergyPerBullet int32   = 3
	talentMeleeClearEnergyCap       int32   = 9
	talentShieldShockwaveRadius     float32 = 3.5
	talentShieldShockwaveDamage     int32   = 30
	talentShieldShockwaveCD         float32 = 5.0
	talentMaxVitalityHPBonus        int32   = 20
	talentMaxVitalityShieldBonus    int32   = 15
	talentSkillHasteCDMult          float32 = 0.80
	talentCoopAuraRadius            float32 = 4.5
	talentCoopAuraWeaponCDMult      float32 = 0.87
	talentFieldSynergyManaGain      int32   = 5
	talentFieldSynergyThrottleSec   float32 = 0.30
	talentAssistShieldGain          int32   = 6
	talentAssistShieldThrottleSec   float32 = 1.0
	talentReviveFuryDurationSec     float32 = 5.0
	talentTeamVitalShieldGain       int32   = 15
	talentTeamVitalEnergyGain       int32   = 20

	talentMultiShotExtraPellets    int     = 2
	talentMultiShotSpreadMult      float32 = 1.20
	talentMultiShotMinSpreadDeg    float32 = 16.0
	talentMultiShotTwinAngleDeg    float32 = 3.5
	talentMultiShotBeamAngleDeg    float32 = 5.0
	talentMultiShotTwinDmgMult     float64 = 0.65
	talentSwordWaveRange           float32 = 6.0
	talentSwordWaveSpeed           float32 = 17.0
	talentSwordWaveRadius          float32 = 0.30
	talentSwordWavePierce          int     = 2
	talentSwordWaveDmgMult         float64 = 0.65
	talentSwordWaveFanAngleDeg     float32 = 14.0
	talentSwordWaveFieldRangeBonus float32 = 1.5
	talentCatalystReactionMult     float32 = 1.35
	talentCatalystNovaRadius       float32 = 2.8
	talentCatalystNovaDamage       int32   = 22
	talentThunderPulseRadius       float32 = 4.5
	talentThunderPulseMaxTargets   int     = 3
	talentThunderPulseDamage       int32   = 28
	talentThunderPulseShockSec     float32 = 3.0
	talentGiantFieldsRadiusMult    float32 = 1.35
	talentGiantFieldsDurationBonus float32 = 2.0
	talentCoopAmmoAllyRadius       float32 = 5.0
)

var (
	universalTalentPool = []uint32{
		TalentBulletBounce,
		TalentCritEnergy,
		TalentPrecisionCrit,
		TalentMeleeMastery,
		TalentShieldShockwave,
		TalentMaxVitality,
		TalentSkillHaste,
		TalentMultiShot,
		TalentSwordWave,
		TalentElementalCatalyst,
		TalentThunderPulse,
	}
	coopTalentPool = []uint32{
		TalentCoopAuraHaste,
		TalentFieldSynergyMana,
		TalentAssistShield,
		TalentReviveFury,
		TalentTeamVitalAura,
		TalentGiantFields,
		TalentCoopElementalAmmo,
	}
)

// IsValidTalentID 判断天赋 ID 是否位于合法 1..18 范围。
func IsValidTalentID(id uint32) bool {
	return id >= TalentBulletBounce && id <= TalentCoopElementalAmmo
}

// IsUniversalTalentID 判断天赋 ID 是否属于通用流派（1..7 & 13..16）。
func IsUniversalTalentID(id uint32) bool {
	return (id >= TalentBulletBounce && id <= TalentSkillHaste) ||
		(id >= TalentMultiShot && id <= TalentThunderPulse)
}

// IsCoopTalentID 判断天赋 ID 是否属于多人专属流派（8..12 & 17..18）。
func IsCoopTalentID(id uint32) bool {
	return (id >= TalentCoopAuraHaste && id <= TalentTeamVitalAura) ||
		(id >= TalentGiantFields && id <= TalentCoopElementalAmmo)
}

// ShouldOfferTalent 精确判断刚完成 (majorStage, minorStage) 后是否触发三选一局内天赋。
// 仅在 1-1、1-3、1-5、2-3、2-5、3-3 返回 true；其余小关返回 false（全员进门后直接推进，零弹窗）。
func ShouldOfferTalent(majorStage, minorStage uint32) bool {
	switch majorStage {
	case 1:
		return minorStage == 1 || minorStage == 3 || minorStage == 5
	case 2:
		return minorStage == 3 || minorStage == 5
	case 3:
		return minorStage == 3
	default:
		return false
	}
}

// HasTalent 查询玩家是否已持有指定局内天赋。
func (p *PlayerEntity) HasTalent(id uint32) bool {
	return p != nil && p.Talents != nil && p.Talents[id]
}

// rollTalentOptions 按确定性 RNG 为玩家从未持有天赋中抽取最多 3 个候选（尽量含 >=1 通用流派 1..7 与 >=1 多人专属 8..12）。
func rollTalentOptions(rng *rand.Rand, owned map[uint32]bool) []uint32 {
	availUni := make([]uint32, 0, len(universalTalentPool))
	for _, id := range universalTalentPool {
		if !owned[id] {
			availUni = append(availUni, id)
		}
	}
	availCoop := make([]uint32, 0, len(coopTalentPool))
	for _, id := range coopTalentPool {
		if !owned[id] {
			availCoop = append(availCoop, id)
		}
	}
	if rng != nil {
		if len(availUni) > 1 {
			shuffleSlice(rng, availUni)
		}
		if len(availCoop) > 1 {
			shuffleSlice(rng, availCoop)
		}
	}

	picked := make([]uint32, 0, talentOfferCount)
	remainder := make([]uint32, 0, len(availUni)+len(availCoop))

	if len(availUni) > 0 {
		picked = append(picked, availUni[0])
		remainder = append(remainder, availUni[1:]...)
	}
	if len(availCoop) > 0 {
		picked = append(picked, availCoop[0])
		remainder = append(remainder, availCoop[1:]...)
	}
	if rng != nil && len(remainder) > 1 {
		shuffleSlice(rng, remainder)
	}
	for i := 0; i < len(remainder) && len(picked) < talentOfferCount; i++ {
		picked = append(picked, remainder[i])
	}
	if rng != nil && len(picked) > 1 {
		shuffleSlice(rng, picked)
	}
	return picked
}

// grantTalent 为玩家永久记录并生效指定局内天赋（幂等，防止重复赋予）。
func (r *Room) grantTalent(p *PlayerEntity, talentID uint32) bool {
	if p == nil || !IsValidTalentID(talentID) {
		return false
	}
	if p.Talents == nil {
		p.Talents = make(map[uint32]bool, 5)
	}
	if p.Talents[talentID] {
		return false
	}
	p.Talents[talentID] = true
	p.OwnedTalents = append(p.OwnedTalents, talentID)

	switch talentID {
	case TalentPrecisionCrit:
		p.BaseCrit += talentPrecisionCritBonus
	case TalentMaxVitality:
		p.MaxHP += talentMaxVitalityHPBonus
		p.MaxShield += talentMaxVitalityShieldBonus
		p.RestoreHP(talentMaxVitalityHPBonus)
		p.RestoreShield(talentMaxVitalityShieldBonus)
	case TalentSkillHaste:
		cd := skillCooldownForLevel(p.SkillID, p.Level) * talentSkillHasteCDMult
		p.SkillCDTotal = cd
		if p.SkillCD > cd {
			p.SkillCD = cd
		}
	}
	return true
}

// clearCombatResidueForTalentSelect 暂停战斗模拟前清空残留子弹、敌方危险池与玩家待处理输入。
func (r *Room) clearCombatResidueForTalentSelect() {
	r.resetWaveState()
	for _, p := range r.players {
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
		if p.Alive {
			p.AnimState = knight.EntityAnimState_ANIM_IDLE
		}
	}

	var despawnIDs []uint32
	for _, proj := range r.projectiles {
		despawnIDs = append(despawnIDs, proj.EntityID)
	}
	for _, proj := range r.pendingProjectiles {
		despawnIDs = append(despawnIDs, proj.EntityID)
	}
	r.projectiles = nil
	r.pendingProjectiles = nil
	r.iteratingProjectiles = false

	if len(r.fields) > 0 {
		kept := r.fields[:0]
		for _, f := range r.fields {
			if f.Kind == knight.FieldKind_FIELD_HAZARD_POOL {
				despawnIDs = append(despawnIDs, f.EntityID)
				continue
			}
			kept = append(kept, f)
		}
		clear(r.fields[len(kept):])
		r.fields = kept
	}

	if len(despawnIDs) > 0 {
		r.broadcastEntityDespawn(despawnIDs, knight.DespawnReason_DESPAWN_ROOM_CLEANUP)
	}
}

// enterTalentSelect 进入多人同步三选一局内天赋阶段。
func (r *Room) enterTalentSelect(stageMajor, stageMinor, nextMajor, nextMinor uint32) {
	if r.phase == phaseClosed {
		return
	}
	r.reviveAllDownedPlayers()
	r.clearCombatResidueForTalentSelect()

	r.phase = phaseTalentSelect
	r.talentOfferSeq++
	r.talentStageMajor = stageMajor
	r.talentStageMinor = stageMinor
	r.talentNextMajor = nextMajor
	r.talentNextMinor = nextMinor
	r.talentTimer = talentSelectTimeoutSec
	r.talentBroadcastTimer = talentProgressBroadcastIntervalSec
	r.talentOptionsByUID = make(map[uint64][]uint32, len(r.players))
	r.talentChosenByUID = make(map[uint64]uint32, len(r.players))
	r.talentVoterOrder = make([]uint64, 0, len(r.players))

	for _, p := range r.players {
		if !p.Alive {
			continue
		}
		opts := rollTalentOptions(r.rng, p.Talents)
		if len(opts) == 0 {
			continue
		}
		r.talentOptionsByUID[p.UID] = opts
		r.talentChosenByUID[p.UID] = 0
		r.talentVoterOrder = append(r.talentVoterOrder, p.UID)
	}

	totalVoters := uint32(len(r.talentVoterOrder))
	if totalVoters == 0 {
		if r.alivePlayerCount() == 0 {
			r.finishMatch(knight.GameOutcome_OUTCOME_DEFEAT)
		} else {
			r.finishTalentSelectAndAdvance()
		}
		return
	}

	for _, p := range r.players {
		var optionIDs []uint32
		if opts, ok := r.talentOptionsByUID[p.UID]; ok {
			optionIDs = append([]uint32(nil), opts...)
		}
		r.sendReliableTo(p.UID, &knight.Envelope{
			MsgId: knight.MsgId_MSG_TALENT_OFFER,
			Payload: &knight.Envelope_TalentOffer{
				TalentOffer: &knight.TalentOffer{
					StageMajor:  stageMajor,
					StageMinor:  stageMinor,
					NextMajor:   nextMajor,
					NextMinor:   nextMinor,
					OptionIds:   optionIDs,
					TimeoutSec:  talentSelectTimeoutSec,
					TotalVoters: totalVoters,
					OfferSeq:    r.talentOfferSeq,
				},
			},
		})
	}

	log.Printf("[world] room %d entered talent select seq=%d (%d-%d -> %d-%d, voters=%d)",
		r.id, r.talentOfferSeq, stageMajor, stageMinor, nextMajor, nextMinor, totalVoters)
	r.refreshSummary()
	r.broadcastTalentProgress()
}

func (r *Room) talentSelectedCount() int {
	count := 0
	for _, uid := range r.talentVoterOrder {
		if r.talentChosenByUID[uid] != 0 {
			count++
		}
	}
	return count
}

func (r *Room) broadcastTalentProgress() {
	if r.phase != phaseTalentSelect {
		return
	}
	rem := r.talentTimer
	if rem < 0 {
		rem = 0
	}
	choices := make([]*knight.TalentChoiceSummary, 0, len(r.talentVoterOrder))
	selected := uint32(0)
	for _, uid := range r.talentVoterOrder {
		chosen := r.talentChosenByUID[uid]
		if chosen != 0 {
			selected++
		}
		choices = append(choices, &knight.TalentChoiceSummary{
			Uid:      uid,
			TalentId: chosen,
		})
	}
	r.broadcastReliable(&knight.Envelope{
		MsgId: knight.MsgId_MSG_TALENT_PROGRESS,
		Payload: &knight.Envelope_TalentProgress{
			TalentProgress: &knight.TalentProgress{
				OfferSeq:      r.talentOfferSeq,
				SelectedCount: selected,
				TotalVoters:   uint32(len(r.talentVoterOrder)),
				RemainingSec:  rem,
				Choices:       choices,
			},
		},
	})
}

func (r *Room) tickTalentSelect(dt time.Duration) {
	if r.phase != phaseTalentSelect {
		return
	}
	stepSec := float32(dt.Seconds())
	r.talentTimer -= stepSec
	if r.talentTimer <= 0 {
		r.talentTimer = 0
		for _, uid := range r.talentVoterOrder {
			if r.talentChosenByUID[uid] != 0 {
				continue
			}
			opts := r.talentOptionsByUID[uid]
			if len(opts) == 0 {
				continue
			}
			chosen := opts[0]
			r.talentChosenByUID[uid] = chosen
			if p, ok := r.byUID[uid]; ok && p.Alive {
				r.grantTalent(p, chosen)
			}
		}
		r.broadcastTalentProgress()
		r.finishTalentSelectAndAdvance()
		return
	}

	r.talentBroadcastTimer -= stepSec
	if r.talentBroadcastTimer <= 0 {
		r.talentBroadcastTimer += talentProgressBroadcastIntervalSec
		r.broadcastTalentProgress()
	}
}

// handleTalentSelect 权威校验玩家提交的三选一局内天赋，全员选定后立刻推进下一关。
func (r *Room) handleTalentSelect(uid uint64, offerSeq uint32, talentID uint32) {
	if r.phase != phaseTalentSelect {
		return
	}
	if offerSeq != r.talentOfferSeq || !IsValidTalentID(talentID) {
		return
	}
	p, ok := r.byUID[uid]
	if !ok || !p.Alive {
		return
	}
	opts, isVoter := r.talentOptionsByUID[uid]
	if !isVoter {
		return
	}
	if r.talentChosenByUID[uid] != 0 {
		return
	}
	validOption := false
	for _, opt := range opts {
		if opt == talentID {
			validOption = true
			break
		}
	}
	if !validOption {
		return
	}

	r.talentChosenByUID[uid] = talentID
	r.grantTalent(p, talentID)
	r.broadcastTalentProgress()

	if r.talentSelectedCount() >= len(r.talentVoterOrder) {
		r.finishTalentSelectAndAdvance()
	}
}

// onPlayerRemovedDuringTalentSelect 选天赋期间有玩家掉线时的防卡死兜底。
func (r *Room) onPlayerRemovedDuringTalentSelect(uid uint64) {
	if r.phase != phaseTalentSelect {
		return
	}
	delete(r.talentOptionsByUID, uid)
	delete(r.talentChosenByUID, uid)
	kept := r.talentVoterOrder[:0]
	for _, v := range r.talentVoterOrder {
		if v != uid {
			kept = append(kept, v)
		}
	}
	r.talentVoterOrder = kept

	if r.alivePlayerCount() == 0 {
		r.finishMatch(knight.GameOutcome_OUTCOME_DEFEAT)
		return
	}
	r.broadcastTalentProgress()
	if r.talentSelectedCount() >= len(r.talentVoterOrder) {
		r.finishTalentSelectAndAdvance()
	}
}

func (r *Room) finishTalentSelectAndAdvance() {
	nextMajor := r.talentNextMajor
	nextMinor := r.talentNextMinor
	r.talentOptionsByUID = nil
	r.talentChosenByUID = nil
	r.talentVoterOrder = nil
	r.talentTimer = 0
	r.talentBroadcastTimer = 0
	r.advanceToStage(nextMajor, nextMinor)
}

// -------------------- 跨大关传送门（FIELD_STAGE_PORTAL） --------------------

func safeStagePortalPos(m CollisionGeom) Vec2 {
	cx, cy := m.Width/2, m.Height/2
	clearRadius := float32(0.8)
	candidates := []Vec2{
		{X: cx, Y: cy},
		{X: cx, Y: cy + 2.5},
		{X: cx, Y: cy - 2.5},
		{X: cx - 3.0, Y: cy},
		{X: cx + 3.0, Y: cy},
	}
	for _, c := range candidates {
		if !circleHitsAnyWall(c, clearRadius, m) {
			return resolveCollisions(c, DefaultPlayerRadius, m)
		}
	}
	return safeChestSpawnPos(m)
}

func (r *Room) activeStagePortal() *FieldEntity {
	for _, f := range r.fields {
		if f.Duration > 0 && f.Kind == knight.FieldKind_FIELD_STAGE_PORTAL {
			return f
		}
	}
	return nil
}

func (r *Room) spawnStagePortal() *FieldEntity {
	if existing := r.activeStagePortal(); existing != nil {
		return existing
	}
	pos := safeStagePortalPos(r.geom)
	return r.spawnField(&FieldEntity{
		Kind:               knight.FieldKind_FIELD_STAGE_PORTAL,
		Pos:                pos,
		Radius:             stagePortalRadius,
		Duration:           stagePortalInfiniteDur,
		MaxDuration:        stagePortalInfiniteDur,
		DelayedActionTimer: stagePortalWarmupSec,
		Tier:               1,
	})
}

func (r *Room) allAlivePlayersInCircle(center Vec2, radius float32) bool {
	r2 := radius * radius
	aliveCount := 0
	for _, p := range r.players {
		if !p.Alive {
			continue
		}
		aliveCount++
		if distSq(p.Pos, center) > r2 {
			return false
		}
	}
	return aliveCount > 0
}

// -------------------- 12 个局内天赋战斗 Hook --------------------

// onCritHitEnergy 天赋 2（暴击回蓝）：暴击命中敌怪回 +4 能量（0.25s 节流）。
func (r *Room) onCritHitEnergy(attackerUID uint64, isCrit bool) {
	if !isCrit || attackerUID == 0 {
		return
	}
	attacker, ok := r.byUID[attackerUID]
	if !ok || !attacker.Alive || attacker.Downed || !attacker.HasTalent(TalentCritEnergy) || attacker.TalentCritEnergyCD > 0 {
		return
	}
	attacker.RestoreEnergy(talentCritEnergyAmount)
	attacker.TalentCritEnergyCD = talentCritEnergyThrottleSec
}

// triggerShieldShockwave 天赋 5（破盾冲击波）：护盾从 >0 被打碎归 0 时触发 3.5u 清弹 + 30 伤害冲击波（5.0s 冷却）。
func (r *Room) triggerShieldShockwave(p *PlayerEntity) {
	if p == nil || !p.HasTalent(TalentShieldShockwave) || p.TalentShieldShockwaveCD > 0 || r.phase != phaseActive {
		return
	}
	p.TalentShieldShockwaveCD = talentShieldShockwaveCD
	r.clearEnemyBulletsInRadius(p.Pos, talentShieldShockwaveRadius, nil)
	r.triggerAOE(p.EntityID, p.UID, true, p.Pos, talentShieldShockwaveRadius, talentShieldShockwaveDamage)
}

// hasNearbyStandingAlly 天赋 8（并肩作战）辅助判定：距任意其他存活站立队友 <= radius。
func (r *Room) hasNearbyStandingAlly(p *PlayerEntity, radius float32) bool {
	if p == nil {
		return false
	}
	r2 := radius * radius
	for _, other := range r.players {
		if other == p || !other.Alive || other.Downed {
			continue
		}
		if distSq(p.Pos, other.Pos) <= r2 {
			return true
		}
	}
	return false
}

// effectiveWeaponCD 计算含天赋 8（并肩作战）加成的武器开火冷却。
func (r *Room) effectiveWeaponCD(p *PlayerEntity, baseCD float32) float32 {
	if p != nil && p.HasTalent(TalentCoopAuraHaste) && r.hasNearbyStandingAlly(p, talentCoopAuraRadius) {
		return baseCD * talentCoopAuraWeaponCDMult
	}
	return baseCD
}

// isAllyDeployableField 判断场域实体是否属于队友可部署交互物（1..5，排除敌方危险池与跨大关传送门）。
func isAllyDeployableField(kind knight.FieldKind) bool {
	switch kind {
	case knight.FieldKind_FIELD_FLAME_BANNER,
		knight.FieldKind_FIELD_ARCANE_PRISM,
		knight.FieldKind_FIELD_RESONANCE_AURA,
		knight.FieldKind_FIELD_CONVERSION_SHIELD,
		knight.FieldKind_FIELD_SHADOW_CLONE:
		return true
	default:
		return false
	}
}

// tryTriggerFieldSynergyMana 天赋 9（场域共鸣回蓝）：子弹穿过任意队友战场交互物回 +5 能量（0.30s 节流）。
func (r *Room) tryTriggerFieldSynergyMana(shooterUID uint64, f *FieldEntity) {
	if shooterUID == 0 || f == nil || f.OwnerUID == 0 || f.OwnerUID == shooterUID || !isAllyDeployableField(f.Kind) {
		return
	}
	p, ok := r.byUID[shooterUID]
	if !ok || !p.Alive || p.Downed || !p.HasTalent(TalentFieldSynergyMana) || p.TalentFieldSynergyCD > 0 {
		return
	}
	p.RestoreEnergy(talentFieldSynergyManaGain)
	p.TalentFieldSynergyCD = talentFieldSynergyThrottleSec
}

// onEnemyKilledAssistShield 天赋 10（协战护盾）：队友或自己击杀敌怪时恢复 +6 护盾（1.0s 节流）。
func (r *Room) onEnemyKilledAssistShield(attackerUID uint64) {
	if attackerUID == 0 {
		return
	}
	for _, pl := range r.players {
		if !pl.Alive || pl.Downed || !pl.HasTalent(TalentAssistShield) || pl.TalentAssistShieldCD > 0 {
			continue
		}
		pl.RestoreShield(talentAssistShieldGain)
		pl.TalentAssistShieldCD = talentAssistShieldThrottleSec
	}
}

// applyReviveFury 天赋 11（浴火救援）：成功救援队友或被拉起后，双方均获 5.0s 狂暴（HasteBuff & ShadowBoost）。
func (r *Room) applyReviveFury(revived *PlayerEntity, rescuerEntityID uint32) {
	if revived == nil {
		return
	}
	var rescuer *PlayerEntity
	if rescuerEntityID != 0 {
		for _, pl := range r.players {
			if pl.EntityID == rescuerEntityID {
				rescuer = pl
				break
			}
		}
	}
	if !revived.HasTalent(TalentReviveFury) && (rescuer == nil || !rescuer.HasTalent(TalentReviveFury)) {
		return
	}
	grantFury := func(target *PlayerEntity) {
		if target == nil || !target.Alive || target.Downed {
			return
		}
		if target.HasteBuffTimer < talentReviveFuryDurationSec {
			target.HasteBuffTimer = talentReviveFuryDurationSec
		}
		if target.ShadowBoostTimer < talentReviveFuryDurationSec {
			target.ShadowBoostTimer = talentReviveFuryDurationSec
		}
	}
	grantFury(revived)
	grantFury(rescuer)
}

// applyTeamVitalAura 天赋 12（战术补给）：进入新小关或清完战斗房时，全队存活玩家额外恢复 +15 护盾与 +20 能量。
func (r *Room) applyTeamVitalAura() {
	hasAura := false
	for _, p := range r.players {
		if p.Alive && p.HasTalent(TalentTeamVitalAura) {
			hasAura = true
			break
		}
	}
	if !hasAura {
		return
	}
	for _, p := range r.players {
		if !p.Alive {
			continue
		}
		p.RestoreShield(talentTeamVitalShieldGain)
		p.RestoreEnergy(talentTeamVitalEnergyGain)
	}
}

// nextCoopCycleElement 按火 → 冰 → 雷顺序轮换返回单元素位（供元素法杖/共鸣弹共享）。
func (r *Room) nextCoopCycleElement(p *PlayerEntity) uint32 {
	if p == nil {
		return uint32(knight.ElementStatusFlag_ELEMENT_STATUS_BURN)
	}
	cycle := [3]uint32{
		uint32(knight.ElementStatusFlag_ELEMENT_STATUS_BURN),
		uint32(knight.ElementStatusFlag_ELEMENT_STATUS_FREEZE),
		uint32(knight.ElementStatusFlag_ELEMENT_STATUS_SHOCK),
	}
	elem := cycle[p.ElementCycleIdx%uint32(len(cycle))]
	p.ElementCycleIdx++
	return elem
}

// tryImbueCoopElementFromField 天赋 18（元素共鸣弹）：无属性友方子弹穿过队友可部署交互物时轮流附魔火/冰/雷。
func (r *Room) tryImbueCoopElementFromField(proj *ProjectileEntity, f *FieldEntity) {
	if proj == nil || f == nil || !proj.FromPlayer || proj.IsHealBolt || proj.ElementType != 0 {
		return
	}
	if f.OwnerUID == 0 || f.OwnerUID == proj.OwnerUID || !isAllyDeployableField(f.Kind) {
		return
	}
	shooter, ok := r.byUID[proj.OwnerUID]
	if !ok || shooter == nil || !shooter.HasTalent(TalentCoopElementalAmmo) {
		return
	}
	proj.ElementType = r.nextCoopCycleElement(shooter)
}

// tryTriggerSkillThunderPulse 天赋 16（雷霆脉动）：施放主动技能瞬间向 4.5u 内最多 3 名最近敌怪劈下雷弧。
func (r *Room) tryTriggerSkillThunderPulse(p *PlayerEntity) {
	if r.phase == phaseClosed || p == nil || !p.Alive || p.Downed || !p.HasTalent(TalentThunderPulse) {
		return
	}
	type targetCand struct {
		enemy *EnemyEntity
		d2    float32
	}
	maxR2 := talentThunderPulseRadius * talentThunderPulseRadius
	cands := make([]targetCand, 0, 4)
	for _, e := range r.enemies {
		if !e.Alive {
			continue
		}
		if d2 := distSq(p.Pos, e.Pos); d2 <= maxR2 {
			cands = append(cands, targetCand{enemy: e, d2: d2})
		}
	}
	if len(cands) == 0 {
		return
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].d2 != cands[j].d2 {
			return cands[i].d2 < cands[j].d2
		}
		return cands[i].enemy.EntityID < cands[j].enemy.EntityID
	})
	if len(cands) > talentThunderPulseMaxTargets {
		cands = cands[:talentThunderPulseMaxTargets]
	}

	dmg := r.calcPlayerDamage(p, talentThunderPulseDamage)
	for _, c := range cands {
		if r.phase == phaseClosed {
			return
		}
		if !c.enemy.Alive {
			continue
		}
		r.broadcastComboEvent(knight.ComboEventKind_COMBO_SHOCK_CHAIN, p.Pos, talentThunderPulseRadius, p.EntityID, c.enemy.EntityID)
		r.damageEnemyWithOptions(p.EntityID, p.UID, c.enemy, dmg, c.enemy.Pos, damageEnemyOptions{
			TriggerHitMarks: false,
		})
		if c.enemy.Alive {
			r.applyEnemyShock(c.enemy, p.EntityID, p.UID, talentThunderPulseShockSec)
		}
	}
}
