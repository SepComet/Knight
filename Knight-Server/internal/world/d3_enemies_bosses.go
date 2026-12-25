package world

import (
	"math"

	knight "knight-server/protogen"
)

// D3 分工小怪、攻击前摇预警与轻量团本协作 Boss 权威常量（对齐 玩法内容扩充设计文档 §5.2~§5.3 / D3）。
const (
	// 既有小怪攻击前摇预警
	sniperTelegraphDurationSec   float32 = 0.8
	sniperTelegraphWidth         float32 = 0.18
	kamikazeTelegraphDurationSec float32 = 0.6

	// 5 种多人分工小怪（8..12）
	shieldbearerFrontHalfArcDeg float32 = 65.0
	shieldbearerFrontReduction  float64 = 0.75

	totemLinkDamageReduction float64 = 0.50

	splitterChildCount  int     = 2
	splitterChildBaseHP float64 = 30.0
	splitterChildRadius float32 = 0.34

	areaDenialTelegraphSec  float32 = 0.7
	hazardPoolDurationSec   float32 = 4.0
	hazardPoolRadius        float32 = 2.0
	hazardPoolTickSec       float32 = 0.6
	hazardPoolDefaultDamage int32   = 10

	chargerTelegraphSec    float32 = 0.8
	chargerTelegraphWidth  float32 = 0.55
	chargerDashSpeed       float32 = 11.5
	chargerMaxDashSec      float32 = 0.9
	chargerWallStunSec     float32 = 2.0
	chargerWallVulnMult    float64 = 1.35
	chargerPlayerKnockback float32 = 1.6

	// 冰火双子（103 + 104）
	twinSpawnOffsetX          float32 = 3.5
	twinLinkMaxDist           float32 = 5.0
	twinLinkDamageReduction   float64 = 0.60
	twinEnrageSpeedMult       float32 = 1.25
	twinEnrageAttackSpeedMult float32 = 1.35
	twinComboThrottleSec      float32 = 1.5
	twinFlameMeleeRange       float32 = 2.3
	twinPlayerBurnDuration    float32 = 2.0
	twinPlayerBurnTickSec     float32 = 0.6
	twinPlayerBurnTickDmg     int32   = 4
	twinPlayerFreezeDuration  float32 = 1.8
	twinPlayerFreezeSpeedMult float32 = 0.75

	// 重甲巨像（105）
	colossusFrontHalfArcDeg  float32 = 70.0
	colossusFrontReduction   float64 = 0.70
	colossusBackHalfArcDeg   float32 = 60.0
	colossusBackWeakpoint    float64 = 1.50
	colossusLaserIntervalSec float32 = 6.5
	colossusLaserFirstCD     float32 = 1.5
	colossusLaserTelegraph   float32 = 1.2
	colossusLaserWidth       float32 = 0.55
	colossusLaserMaxRange    float32 = 28.0
	colossusLaserDmgMult     float64 = 1.50
	colossusLaserBoulderDmg  int32   = 40

	// 虚空母巢（106）
	hiveCrystalCount            int     = 3
	hiveCrystalPhaseDurationSec float32 = 10.0
	hiveCrystalRecastSec        float32 = 16.0
	hiveBreakStunSec            float32 = 4.0
	hiveBreakVulnMult           float64 = 1.50
	hiveTimeoutHealRatio        float64 = 0.08
	hiveTimeoutRingShots        int     = 12
)

var d3DivisionEnemyPool = []uint32{
	EnemyConfigShieldbearer,
	EnemyConfigLinkTotem,
	EnemyConfigSplitter,
	EnemyConfigAreaDenial,
	EnemyConfigCharger,
}

// BossMapIDForBoss 返回与 Boss 原型精准匹配的预制 Boss 房模板 ID：
//   - 101 / 102 -> 9（熔岩王座）
//   - 103 / 104 -> 19（双子竞技场）
//   - 105 / 106 -> 20（虚空巨像神殿）
func BossMapIDForBoss(bossConfigID uint32) uint32 {
	switch bossConfigID {
	case EnemyConfigBossTwinFlame, EnemyConfigBossTwinFrost:
		if m, ok := builtinMaps[BossTwinArenaMapID]; ok && m.Role == RoleBoss {
			return BossTwinArenaMapID
		}
	case EnemyConfigBossColossus, EnemyConfigBossVoidHive:
		if m, ok := builtinMaps[BossVoidSanctumMapID]; ok && m.Role == RoleBoss {
			return BossVoidSanctumMapID
		}
	}
	return BossMapID
}

// initEnemyD3Defaults 在生成敌怪/Boss 实体时初始化常驻机制位掩码。
func initEnemyD3Defaults(e *EnemyEntity) {
	if e == nil {
		return
	}
	switch e.ConfigID {
	case EnemyConfigShieldbearer:
		e.BossMechFlags |= uint32(knight.BossMechFlag_BOSS_MECH_FRONT_SHIELD)
	case EnemyConfigBossColossus:
		e.BossMechFlags |= uint32(knight.BossMechFlag_BOSS_MECH_FRONT_SHIELD | knight.BossMechFlag_BOSS_MECH_BACK_WEAKPOINT)
	}
}

func (e *EnemyEntity) clearTelegraph() {
	if e == nil {
		return
	}
	e.TelegraphKind = knight.TelegraphKind_TELEGRAPH_NONE
	e.TelegraphTimer = 0
	e.TelegraphTargetPos = Vec2{}
}

// broadcastTelegraphEvent 广播敌怪/Boss 攻击前摇预警（MSG_TELEGRAPH_EVENT）。
func (r *Room) broadcastTelegraphEvent(sourceID uint32, kind knight.TelegraphKind, start, end Vec2, radiusOrWidth, durationSec float32) {
	if r.phase == phaseClosed {
		return
	}
	r.broadcastReliable(&knight.Envelope{
		MsgId: knight.MsgId_MSG_TELEGRAPH_EVENT,
		Payload: &knight.Envelope_TelegraphEvent{
			TelegraphEvent: &knight.TelegraphEvent{
				SourceEntityId: sourceID,
				Kind:           kind,
				StartX:         start.X,
				StartY:         start.Y,
				EndX:           end.X,
				EndY:           end.Y,
				RadiusOrWidth:  radiusOrWidth,
				DurationSec:    durationSec,
			},
		},
	})
}

// raycastWallEndpoint 计算从 start 沿 angleDeg 方向最多 maxRange 距离时遇墙精确截断终点。
func (r *Room) raycastWallEndpoint(start Vec2, angleDeg, maxRange, rayRadius float32) Vec2 {
	dir := degToDir(angleDeg)
	desiredEnd := Vec2{
		X: start.X + dir.X*maxRange,
		Y: start.Y + dir.Y*maxRange,
	}
	endPos, _ := sweepCircleAgainstWalls(start, desiredEnd, rayRadius, r.geom)
	return endPos
}

// hasLineOfSight 判断从 from 到 to 之间是否无生效墙体阻挡。
func (r *Room) hasLineOfSight(from, to Vec2, rayRadius float32) bool {
	_, hitWall := sweepCircleAgainstWalls(from, to, rayRadius, r.geom)
	return !hitWall
}

// isFromEnemyFront 判断来源位置是否落在敌怪正面 ±halfArcDeg 弧度内。
func isFromEnemyFront(e *EnemyEntity, sourcePos Vec2, halfArcDeg float32) bool {
	if e == nil || distSq(e.Pos, sourcePos) < 1e-6 {
		return false
	}
	ang := angleDeg(e.Pos, sourcePos)
	diff := math.Abs(float64(normalizeAngleDeg(ang - e.Facing)))
	return diff <= float64(halfArcDeg)
}

// isFromEnemyBack 判断来源位置是否落在敌怪背部 ±halfArcDeg 弧度内。
func isFromEnemyBack(e *EnemyEntity, sourcePos Vec2, halfArcDeg float32) bool {
	if e == nil || distSq(e.Pos, sourcePos) < 1e-6 {
		return false
	}
	ang := angleDeg(e.Pos, sourcePos)
	backFacing := normalizeAngleDeg(e.Facing + 180)
	diff := math.Abs(float64(normalizeAngleDeg(ang - backFacing)))
	return diff <= float64(halfArcDeg)
}

// mixD3CombatWaveEnemies 在战斗房第 2 波以及 1-2/1-3 房间按确定性 RNG 混入 8..12 分工小怪，
// 保持 1-1 第 1 波原样不变，兼容既有单测同时保证单局稳定体验所有分工小怪。
func (r *Room) mixD3CombatWaveEnemies(specs []EnemySpawnSpec, role RoomRole, waveIndex uint32) {
	if len(specs) == 0 || (role != RoleNormal && role != RoleElite) {
		return
	}
	majorStage, minorStage := r.stageNumbers()
	if waveIndex == 1 && majorStage == 1 && minorStage == 1 {
		return
	}

	candidates := make([]int, 0, len(specs))
	for i, sp := range specs {
		if !sp.IsBoss {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 {
		return
	}

	replaceCount := len(candidates) / 2
	if waveIndex >= 2 {
		replaceCount = (len(candidates) + 1) / 2
	}
	if replaceCount < 1 {
		replaceCount = 1
	}
	if replaceCount > len(candidates) {
		replaceCount = len(candidates)
	}

	if r.rng != nil && len(candidates) > 1 {
		for i := len(candidates) - 1; i > 0; i-- {
			j := r.rng.IntN(i + 1)
			candidates[i], candidates[j] = candidates[j], candidates[i]
		}
	}

	totemChosen := false
	for i := 0; i < replaceCount; i++ {
		idx := candidates[i]
		var picked uint32
		if r.rng != nil {
			picked = d3DivisionEnemyPool[r.rng.IntN(len(d3DivisionEnemyPool))]
		} else {
			picked = d3DivisionEnemyPool[(idx+int(minorStage)+int(waveIndex))%len(d3DivisionEnemyPool)]
		}
		// 单波仅允许至多 1 只图腾师，且至少有 1 只其他友军可保护
		if picked == EnemyConfigLinkTotem && (totemChosen || len(candidates) < 2) {
			picked = EnemyConfigShieldbearer
		}
		if picked == EnemyConfigLinkTotem {
			totemChosen = true
		}
		specs[idx].ConfigID = picked
	}
}

// spawnBossSpec 按 Boss 原型刷出单个 Boss 或成对冰火双子（103 + 104 绕出生点左右 ±3.5u），
// 并返回全部生成的 Boss 实体列表。
func (r *Room) spawnBossSpec(spec EnemySpawnSpec, useSafeEntry bool) []*EnemyEntity {
	cfgID := spec.ConfigID
	if spec.IsBoss && cfgID == 0 {
		majorStage, _ := r.stageNumbers()
		cfgID = SelectBossConfigIDForStage(r.seed, majorStage)
	}
	if cfgID == EnemyConfigBossTwinFlame {
		flameCfg := r.enemyConfig(EnemyConfigBossTwinFlame, true)
		frostCfg := r.enemyConfig(EnemyConfigBossTwinFrost, true)
		leftRaw := Vec2{X: spec.Pos.X - twinSpawnOffsetX, Y: spec.Pos.Y}
		rightRaw := Vec2{X: spec.Pos.X + twinSpawnOffsetX, Y: spec.Pos.Y}
		if useSafeEntry {
			leftRaw = safeEnemySpawnPos(leftRaw, flameCfg.Radius, r.entryDir, r.mapDef, r.geom)
			rightRaw = safeEnemySpawnPos(rightRaw, frostCfg.Radius, r.entryDir, r.mapDef, r.geom)
		}
		flame := r.spawnEnemy(EnemySpawnSpec{Pos: leftRaw, ConfigID: EnemyConfigBossTwinFlame, IsBoss: true})
		frost := r.spawnEnemy(EnemySpawnSpec{Pos: rightRaw, ConfigID: EnemyConfigBossTwinFrost, IsBoss: true})
		r.roomHadBoss = true
		r.bossID = EnemyConfigBossTwinFlame
		r.refreshD3LinksAndMechFlags()
		return []*EnemyEntity{flame, frost}
	}

	adjusted := spec
	adjusted.ConfigID = cfgID
	if useSafeEntry {
		cfg := r.enemyConfig(cfgID, spec.IsBoss)
		adjusted.Pos = safeEnemySpawnPos(spec.Pos, cfg.Radius, r.entryDir, r.mapDef, r.geom)
	}
	e := r.spawnEnemy(adjusted)
	if e.IsBoss {
		r.roomHadBoss = true
		r.bossID = e.ConfigID
	}
	return []*EnemyEntity{e}
}

// refreshD3LinksAndMechFlags 统一刷新护盾图腾师连线、冰火双子距离共鸣盾及常驻/易伤/狂暴机制位掩码。
func (r *Room) refreshD3LinksAndMechFlags() {
	if len(r.enemies) == 0 {
		return
	}

	// 1. 重置瞬态连线与机制位，保留常驻/狂暴/易伤状态
	var totems []*EnemyEntity
	var twinFlame, twinFrost *EnemyEntity
	for _, e := range r.enemies {
		if !e.Alive {
			e.LinkedTargetID = 0
			e.BossMechFlags = 0
			continue
		}
		var flags uint32
		switch e.ConfigID {
		case EnemyConfigShieldbearer:
			flags |= uint32(knight.BossMechFlag_BOSS_MECH_FRONT_SHIELD)
		case EnemyConfigBossColossus:
			flags |= uint32(knight.BossMechFlag_BOSS_MECH_FRONT_SHIELD | knight.BossMechFlag_BOSS_MECH_BACK_WEAKPOINT)
		case EnemyConfigLinkTotem:
			totems = append(totems, e)
		case EnemyConfigBossTwinFlame:
			twinFlame = e
		case EnemyConfigBossTwinFrost:
			twinFrost = e
		}
		if e.VulnerableTimer > 0 {
			flags |= uint32(knight.BossMechFlag_BOSS_MECH_VULNERABLE)
		}
		if e.Enraged {
			flags |= uint32(knight.BossMechFlag_BOSS_MECH_ENRAGED)
		}
		e.BossMechFlags = flags
		e.LinkedTargetID = 0
	}

	// 2. 护盾图腾师（9）：选择房内最近 1 只存活非图腾友军（优先精英/其他小怪）建立连线与 50% 减伤
	for _, totem := range totems {
		if totem.IsHardStunned() {
			continue
		}
		var best *EnemyEntity
		bestRank := -1
		bestD2 := float32(math.MaxFloat32)
		for _, ally := range r.enemies {
			if !ally.Alive || ally.EntityID == totem.EntityID || ally.ConfigID == EnemyConfigLinkTotem {
				continue
			}
			rank := 1
			if ally.IsElite || ally.ConfigID == EnemyConfigElite {
				rank = 2
			} else if ally.IsBoss {
				rank = 0
			}
			d2 := distSq(totem.Pos, ally.Pos)
			if rank > bestRank || (rank == bestRank && (d2 < bestD2 || (d2 == bestD2 && (best == nil || ally.EntityID < best.EntityID)))) {
				bestRank = rank
				bestD2 = d2
				best = ally
			}
		}
		if best != nil {
			totem.LinkedTargetID = best.EntityID
			best.BossMechFlags |= uint32(knight.BossMechFlag_BOSS_MECH_TOTEM_LINKED)
		}
	}

	// 3. 冰火双子（103 + 104）：双存活且距离 <= 5.0u 互连并激活 60% 共鸣减伤；拉开 > 5.0u 解除并节流播 COMBO_TWIN_SHIELD_BREAK
	if twinFlame != nil && twinFrost != nil {
		d2 := distSq(twinFlame.Pos, twinFrost.Pos)
		if d2 <= twinLinkMaxDist*twinLinkMaxDist {
			twinFlame.LinkedTargetID = twinFrost.EntityID
			twinFrost.LinkedTargetID = twinFlame.EntityID
			twinFlame.BossMechFlags |= uint32(knight.BossMechFlag_BOSS_MECH_TOTEM_LINKED)
			twinFrost.BossMechFlags |= uint32(knight.BossMechFlag_BOSS_MECH_TOTEM_LINKED)
			twinFlame.WasTwinLinked = true
			twinFrost.WasTwinLinked = true
		} else {
			if twinFlame.WasTwinLinked || twinFrost.WasTwinLinked {
				twinFlame.WasTwinLinked = false
				twinFrost.WasTwinLinked = false
				if twinFlame.TwinComboThrottle <= 0 && r.phase != phaseClosed {
					twinFlame.TwinComboThrottle = twinComboThrottleSec
					twinFrost.TwinComboThrottle = twinComboThrottleSec
					mid := Vec2{
						X: (twinFlame.Pos.X + twinFrost.Pos.X) * 0.5,
						Y: (twinFlame.Pos.Y + twinFrost.Pos.Y) * 0.5,
					}
					r.broadcastComboEvent(knight.ComboEventKind_COMBO_TWIN_SHIELD_BREAK, mid, twinLinkMaxDist, twinFlame.EntityID, twinFrost.EntityID)
				}
			}
		}
	}
}

// tickEnemyD3Timers 推进敌怪/Boss 易伤、双子节流与母巢冷却等 D3 运行时计时器。
func (r *Room) tickEnemyD3Timers(e *EnemyEntity, dtSec float32) {
	if e == nil || !e.Alive {
		return
	}
	if e.VulnerableTimer > 0 {
		e.VulnerableTimer -= dtSec
		if e.VulnerableTimer <= 0 {
			e.VulnerableTimer = 0
			e.VulnerableMult = 0
			e.BossMechFlags &^= uint32(knight.BossMechFlag_BOSS_MECH_VULNERABLE)
		}
	}
	tickTimer(&e.TwinComboThrottle, dtSec)
	if e.ConfigID == EnemyConfigBossVoidHive && e.Phase2 && !e.HiveCrystalPhaseActive {
		tickTimer(&e.HiveCrystalCooldown, dtSec)
	}
	if e.ConfigID == EnemyConfigBossColossus && e.Phase2 && e.TelegraphKind != knight.TelegraphKind_TELEGRAPH_COLOSSUS_LASER {
		tickTimer(&e.ColossusLaserCD, dtSec)
	}
}

// onD3EnemyKilled 处理分工小怪与协作 Boss 死亡后的联动机制（图腾断线、史莱姆分裂、双子狂暴）。
func (r *Room) onD3EnemyKilled(e *EnemyEntity) {
	if r.phase == phaseClosed || e == nil {
		return
	}
	switch e.ConfigID {
	case EnemyConfigLinkTotem:
		e.LinkedTargetID = 0
		r.refreshD3LinksAndMechFlags()

	case EnemyConfigSplitter:
		if !e.IsSplitChild {
			r.spawnSplitSlimes(e)
		}

	case EnemyConfigBossTwinFlame, EnemyConfigBossTwinFrost:
		partnerCfg := EnemyConfigBossTwinFrost
		if e.ConfigID == EnemyConfigBossTwinFrost {
			partnerCfg = EnemyConfigBossTwinFlame
		}
		for _, other := range r.enemies {
			if other.Alive && other.ConfigID == partnerCfg {
				other.Enraged = true
				other.LinkedTargetID = 0
				other.WasTwinLinked = false
				other.BossMechFlags &^= uint32(knight.BossMechFlag_BOSS_MECH_TOTEM_LINKED)
				other.BossMechFlags |= uint32(knight.BossMechFlag_BOSS_MECH_ENRAGED)
				r.broadcastComboEvent(knight.ComboEventKind_COMBO_TWIN_SHIELD_BREAK, other.Pos, 3.5, e.EntityID, other.EntityID)
				break
			}
		}
	}
}

// spawnSplitSlimes 分裂史莱姆（10）本体死亡时在周围安全点分裂 2 只小型史莱姆（IsSplitChild=true, MaxHP=scaled(30), Radius=0.34）。
func (r *Room) spawnSplitSlimes(parent *EnemyEntity) {
	if r.phase == phaseClosed || parent == nil {
		return
	}
	cfg := r.enemyConfig(EnemyConfigSplitter, false)
	childHP := int32(math.Round(splitterChildBaseHP * r.enemyHPMultiplier(false)))
	if childHP < 1 {
		childHP = 1
	}
	offsets := [splitterChildCount]Vec2{
		{X: -0.75, Y: 0.45},
		{X: 0.75, Y: -0.45},
	}
	spawned := make([]*knight.EntityState, 0, splitterChildCount)
	for _, off := range offsets {
		rawPos := Vec2{X: parent.Pos.X + off.X, Y: parent.Pos.Y + off.Y}
		pos := resolveCollisions(rawPos, splitterChildRadius, r.geom)
		child := &EnemyEntity{
			EntityID:     r.allocEntityID(),
			ConfigID:     EnemyConfigSplitter,
			IsBoss:       false,
			IsElite:      false,
			IsSplitChild: true,
			Pos:          pos,
			Facing:       parent.Facing,
			AnimState:    knight.EntityAnimState_ANIM_IDLE,
			HP:           childHP,
			MaxHP:        childHP,
			Radius:       splitterChildRadius,
			MoveSpeed:    cfg.MoveSpeed,
			Damage:       cfg.Damage,
			AttackCD:     cfg.AttackCD,
			AttackTimer:  0.4,
			Alive:        true,
			AIState:      AIStateChase,
		}
		r.enemies = append(r.enemies, child)
		spawned = append(spawned, child.toProto())
	}
	if len(spawned) > 0 {
		r.broadcastEntitySpawn(spawned)
	}
}

// onBossEnterPhase2 Boss 首次跌破 50% HP 进入二阶段时的专属机制钩子。
func (r *Room) onBossEnterPhase2(e *EnemyEntity) {
	if r.phase == phaseClosed || e == nil || !e.Alive || !e.IsBoss {
		return
	}
	switch e.ConfigID {
	case EnemyConfigBossColossus:
		r.ensureColossusPhase2Boulders(e)
	case EnemyConfigBossVoidHive:
		if !e.HiveCrystalPhaseActive {
			r.startHiveCrystalPhase(e)
		}
	}
}

// ============================================================================
// 5.2 现有小怪预警（狙击手 4 / 自爆怪 6）+ 5 种分工小怪 AI（8..12）
// ============================================================================

// tickSniperWithTelegraphAI 远程狙击手（4）：0.8s 红色瞄准线前摇（锁定方向且不移动），到期发射高速狙击弹。
func (r *Room) tickSniperWithTelegraphAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	cfg := r.enemyConfig(e.ConfigID, false)
	projSpec := projectileSpecFor(cfg.ProjConfigID)

	if e.TelegraphKind == knight.TelegraphKind_TELEGRAPH_SNIPER_LINE {
		e.Facing = e.TelegraphDir
		e.AIState = AIStateAttack
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		e.TelegraphTimer -= dtSec
		if e.TelegraphTimer <= 0 {
			fireDir := e.TelegraphDir
			e.clearTelegraph()
			e.AttackTimer = e.AttackCD
			proj := r.createProjectile(e.EntityID, 0, false, cfg.ProjConfigID, e.Pos, fireDir, projSpec.Speed, projSpec.Range, projSpec.ColliderRadius, e.Damage, 0)
			r.broadcastEntitySpawn([]*knight.EntityState{proj.toProto()})
		}
		return
	}

	e.Facing = angleDeg(e.Pos, target.Pos)
	d := float32(math.Sqrt(float64(distSq(e.Pos, target.Pos))))
	minDist := cfg.StatFixed(EnemyStatPreferredMinDist, 0)
	maxDist := cfg.StatFixed(EnemyStatPreferredMaxDist, 0)

	if d > maxDist {
		e.AIState = AIStateChase
		dir := Vec2{X: (target.Pos.X - e.Pos.X) / d, Y: (target.Pos.Y - e.Pos.Y) / d}
		r.moveEnemyToward(e, dir, e.MoveSpeed, dtSec)
	} else if d < minDist && d > 0.01 {
		e.AIState = AIStateKeepDistance
		dir := Vec2{X: (e.Pos.X - target.Pos.X) / d, Y: (e.Pos.Y - target.Pos.Y) / d}
		r.moveEnemyToward(e, dir, e.MoveSpeed, dtSec)
	} else {
		e.AnimState = knight.EntityAnimState_ANIM_IDLE
	}

	wallR := projectileWallRadius(projSpec.ColliderRadius)
	if d <= cfg.AttackRange && e.AttackTimer <= 0 && r.hasLineOfSight(e.Pos, target.Pos, wallR) {
		maxR := projSpec.Range
		if maxR <= 0 {
			maxR = cfg.AttackRange
		}
		endPos := r.raycastWallEndpoint(e.Pos, e.Facing, maxR, wallR)
		e.TelegraphKind = knight.TelegraphKind_TELEGRAPH_SNIPER_LINE
		e.TelegraphTimer = sniperTelegraphDurationSec
		e.TelegraphDir = e.Facing
		e.TelegraphTargetPos = endPos
		e.AIState = AIStateAttack
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		r.broadcastTelegraphEvent(e.EntityID, knight.TelegraphKind_TELEGRAPH_SNIPER_LINE, e.Pos, endPos, sniperTelegraphWidth, sniperTelegraphDurationSec)
	}
}

// tickKamikazeWithTelegraphAI 自爆冲锋怪（6）：进入引爆距离后原地 0.6s 膨胀预警，到期存活未硬控时触发 AOE 自爆并销毁。
func (r *Room) tickKamikazeWithTelegraphAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	cfg := r.enemyConfig(e.ConfigID, false)
	explodeRadius := cfg.StatFixed(EnemyStatSelfDestructRadius, 2.8)

	if e.TelegraphKind == knight.TelegraphKind_TELEGRAPH_KAMIKAZE_CIRCLE {
		e.AIState = AIStateAttack
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		e.TelegraphTimer -= dtSec
		if e.TelegraphTimer <= 0 {
			e.clearTelegraph()
			r.triggerAOE(e.EntityID, 0, false, e.Pos, explodeRadius, e.Damage)
			e.HP = 0
			e.Alive = false
			if r.phase != phaseClosed {
				r.broadcastEntityDespawn([]uint32{e.EntityID}, knight.DespawnReason_DESPAWN_KILLED)
			}
		}
		return
	}

	e.Facing = angleDeg(e.Pos, target.Pos)
	d := float32(math.Sqrt(float64(distSq(e.Pos, target.Pos))))
	if d <= cfg.AttackRange {
		e.TelegraphKind = knight.TelegraphKind_TELEGRAPH_KAMIKAZE_CIRCLE
		e.TelegraphTimer = kamikazeTelegraphDurationSec
		e.TelegraphTargetPos = e.Pos
		e.AIState = AIStateAttack
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		r.broadcastTelegraphEvent(e.EntityID, knight.TelegraphKind_TELEGRAPH_KAMIKAZE_CIRCLE, e.Pos, e.Pos, explodeRadius, kamikazeTelegraphDurationSec)
		return
	}

	e.AIState = AIStateChase
	dir := Vec2{X: (target.Pos.X - e.Pos.X) / d, Y: (target.Pos.Y - e.Pos.Y) / d}
	r.moveEnemyToward(e, dir, e.MoveSpeed, dtSec)
}

// tickAreaDenialAI 熔岩/毒液投掷手（11）：锁定目标落点发 0.7s 危险圈预警，到期生成 4.0s FIELD_HAZARD_POOL（半径 2.0u）。
func (r *Room) tickAreaDenialAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	cfg := r.enemyConfig(e.ConfigID, false)

	if e.TelegraphKind == knight.TelegraphKind_TELEGRAPH_HAZARD_DROP {
		e.AIState = AIStateAttack
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		e.TelegraphTimer -= dtSec
		if e.TelegraphTimer <= 0 {
			dropPos := e.TelegraphTargetPos
			e.clearTelegraph()
			e.AttackTimer = e.AttackCD
			dmg := e.Damage
			if dmg <= 0 {
				dmg = hazardPoolDefaultDamage
			}
			r.spawnField(&FieldEntity{
				Kind:         knight.FieldKind_FIELD_HAZARD_POOL,
				OwnerID:      e.EntityID,
				OwnerUID:     0,
				Pos:          dropPos,
				Radius:       hazardPoolRadius,
				Duration:     hazardPoolDurationSec,
				MaxDuration:  hazardPoolDurationSec,
				PulseTimer:   0,
				Tier:         1,
				StoredDamage: dmg,
			})
		}
		return
	}

	e.Facing = angleDeg(e.Pos, target.Pos)
	d := float32(math.Sqrt(float64(distSq(e.Pos, target.Pos))))
	minDist := cfg.StatFixed(EnemyStatPreferredMinDist, 5.5)
	maxDist := cfg.StatFixed(EnemyStatPreferredMaxDist, 11.0)
	kiteMult := cfg.StatFixed(EnemyStatKiteSpeedMult, 0.85)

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
		dropPos := resolveCollisions(target.Pos, 0.4, r.geom)
		e.TelegraphKind = knight.TelegraphKind_TELEGRAPH_HAZARD_DROP
		e.TelegraphTimer = areaDenialTelegraphSec
		e.TelegraphTargetPos = dropPos
		e.AIState = AIStateAttack
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		r.broadcastTelegraphEvent(e.EntityID, knight.TelegraphKind_TELEGRAPH_HAZARD_DROP, e.Pos, dropPos, hazardPoolRadius, areaDenialTelegraphSec)
	}
}

// applyPlayerKnockback 安全击退玩家（分步 resolveCollisions 防卡墙）。
func (r *Room) applyPlayerKnockback(p *PlayerEntity, dir Vec2, dist float32) {
	if p == nil || !p.Alive || p.Downed || !(dist > 0) {
		return
	}
	steps := int(math.Ceil(float64(dist / knockbackStepSize)))
	if steps < 1 {
		steps = 1
	}
	stepDist := dist / float32(steps)
	for i := 0; i < steps; i++ {
		next := Vec2{
			X: p.Pos.X + dir.X*stepDist,
			Y: p.Pos.Y + dir.Y*stepDist,
		}
		p.Pos = resolveCollisions(next, r.playerRadius, r.geom)
	}
}

// tickChargerAI 冲锋红线怪（12）：12u 内锁定方向发 0.8s 红线预警，随后 11.5u/s 高速直冲最多 0.9s，
// 撞玩家造成伤害+击退，撞墙立即停下进入 2.0s 眩晕 + BOSS_MECH_VULNERABLE(×1.35) 并播 COMBO_CHARGER_WALL_STUN。
func (r *Room) tickChargerAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	cfg := r.enemyConfig(e.ConfigID, false)

	// 1. 高速直线冲撞阶段
	if e.ChargerDashTimer > 0 {
		e.AIState = AIStateBossCharge
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		e.ChargerDashTimer -= dtSec
		prevPos := e.Pos
		stepDist := chargerDashSpeed * dtSec
		desiredPos := Vec2{
			X: prevPos.X + e.ChargerDashDir.X*stepDist,
			Y: prevPos.Y + e.ChargerDashDir.Y*stepDist,
		}
		wallHitPos, hitWall := sweepCircleAgainstWalls(prevPos, desiredPos, e.Radius, r.geom)
		if hitWall {
			e.Pos = resolveCollisions(wallHitPos, e.Radius, r.geom)
		} else {
			e.Pos = resolveCollisions(desiredPos, e.Radius, r.geom)
		}

		// 沿途撞击玩家：伤害 + 安全击退（单次冲锋每名玩家至多受击 1 次）
		if e.ChargerHitUIDs == nil {
			e.ChargerHitUIDs = make(map[uint64]struct{}, 2)
		}
		hitR := float64(e.Radius + r.playerRadius + 0.15)
		hitRSq := hitR * hitR
		for _, p := range r.players {
			if !p.Alive || p.Downed || p.InvulnTimer > 0 {
				continue
			}
			if _, already := e.ChargerHitUIDs[p.UID]; already {
				continue
			}
			if distPointToSegmentSq(p.Pos, prevPos, e.Pos) <= hitRSq {
				e.ChargerHitUIDs[p.UID] = struct{}{}
				r.damagePlayer(e.EntityID, p, e.Damage, p.Pos)
				if r.phase == phaseClosed {
					return
				}
				if p.Alive && !p.Downed {
					r.applyPlayerKnockback(p, e.ChargerDashDir, chargerPlayerKnockback)
				}
			}
		}

		if hitWall {
			e.ChargerDashTimer = 0
			e.ChargerHitUIDs = nil
			e.AIState = AIStateIdle
			e.AnimState = knight.EntityAnimState_ANIM_IDLE
			e.AttackTimer = e.AttackCD
			r.applyEnemyStun(e, chargerWallStunSec)
			e.VulnerableTimer = chargerWallStunSec
			e.VulnerableMult = chargerWallVulnMult
			e.BossMechFlags |= uint32(knight.BossMechFlag_BOSS_MECH_VULNERABLE)
			r.broadcastComboEvent(knight.ComboEventKind_COMBO_CHARGER_WALL_STUN, e.Pos, e.Radius*2.0, e.EntityID, e.EntityID)
			return
		}
		if e.ChargerDashTimer <= 0 {
			e.ChargerDashTimer = 0
			e.ChargerHitUIDs = nil
			e.AIState = AIStateChase
			e.AttackTimer = e.AttackCD
		}
		return
	}

	// 2. 0.8s 冲锋红线预警阶段
	if e.TelegraphKind == knight.TelegraphKind_TELEGRAPH_CHARGER_LINE {
		e.Facing = e.TelegraphDir
		e.AIState = AIStateAttack
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		e.TelegraphTimer -= dtSec
		if e.TelegraphTimer <= 0 {
			e.ChargerDashDir = degToDir(e.TelegraphDir)
			e.ChargerDashTimer = chargerMaxDashSec
			e.ChargerHitUIDs = make(map[uint64]struct{}, 2)
			e.clearTelegraph()
		}
		return
	}

	// 3. 追击并在 12u 视野内起手红线预警
	e.Facing = angleDeg(e.Pos, target.Pos)
	d := float32(math.Sqrt(float64(distSq(e.Pos, target.Pos))))
	detectRange := cfg.AttackRange
	if detectRange <= 0 {
		detectRange = 12.0
	}
	if d <= detectRange && e.AttackTimer <= 0 && r.hasLineOfSight(e.Pos, target.Pos, e.Radius*0.5) {
		endPos := r.raycastWallEndpoint(e.Pos, e.Facing, chargerDashSpeed*chargerMaxDashSec, e.Radius)
		e.TelegraphKind = knight.TelegraphKind_TELEGRAPH_CHARGER_LINE
		e.TelegraphTimer = chargerTelegraphSec
		e.TelegraphDir = e.Facing
		e.TelegraphTargetPos = endPos
		e.AIState = AIStateAttack
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		r.broadcastTelegraphEvent(e.EntityID, knight.TelegraphKind_TELEGRAPH_CHARGER_LINE, e.Pos, endPos, chargerTelegraphWidth, chargerTelegraphSec)
		return
	}

	if d > 0.01 {
		e.AIState = AIStateChase
		dir := Vec2{X: (target.Pos.X - e.Pos.X) / d, Y: (target.Pos.Y - e.Pos.Y) / d}
		r.moveEnemyToward(e, dir, e.MoveSpeed, dtSec)
	}
}

// ============================================================================
// 5.3 3 组轻量团本协作 Boss（103+104 冰火双子 / 105 重甲巨像 / 106 虚空母巢）
// ============================================================================

// applyEnemyProjectileStatusToPlayer 处理敌方元素弹幕（冰火双子灼烧/寒霜弹）命中玩家时的轻量元素效果。
func (r *Room) applyEnemyProjectileStatusToPlayer(proj *ProjectileEntity, p *PlayerEntity) {
	if r.phase == phaseClosed || proj == nil || p == nil || !p.Alive || p.Downed {
		return
	}
	switch proj.ElementType {
	case uint32(knight.ElementStatusFlag_ELEMENT_STATUS_BURN):
		if p.PlayerBurnTimer < twinPlayerBurnDuration {
			p.PlayerBurnTimer = twinPlayerBurnDuration
		}
		if p.PlayerBurnTickTimer <= 0 {
			p.PlayerBurnTickTimer = twinPlayerBurnTickSec
		}
		p.PlayerBurnAttackerID = proj.OwnerID
	case uint32(knight.ElementStatusFlag_ELEMENT_STATUS_FREEZE):
		if p.PlayerFreezeTimer < twinPlayerFreezeDuration {
			p.PlayerFreezeTimer = twinPlayerFreezeDuration
		}
	}
}

// tickPlayerElementStatuses 推进玩家身上的冰火双子灼烧/寒霜异常计时器（严守无敌帧与 phaseClosed 早退）。
func (r *Room) tickPlayerElementStatuses(p *PlayerEntity, dtSec float32) {
	if r.phase == phaseClosed || p == nil || !p.Alive || p.Downed {
		return
	}
	tickTimer(&p.PlayerFreezeTimer, dtSec)
	if p.PlayerBurnTimer <= 0 {
		return
	}
	p.PlayerBurnTimer -= dtSec
	p.PlayerBurnTickTimer -= dtSec
	for p.PlayerBurnTickTimer <= 0 && p.Alive && !p.Downed {
		if r.phase == phaseClosed {
			return
		}
		p.PlayerBurnTickTimer += twinPlayerBurnTickSec
		if p.InvulnTimer <= 0 {
			r.damagePlayer(p.PlayerBurnAttackerID, p, twinPlayerBurnTickDmg, p.Pos)
			if r.phase == phaseClosed {
				return
			}
		}
		if p.PlayerBurnTimer <= 0 {
			break
		}
	}
	if p.PlayerBurnTimer <= 0 || !p.Alive || p.Downed {
		p.PlayerBurnTimer = 0
		p.PlayerBurnTickTimer = 0
		p.PlayerBurnAttackerID = 0
	}
}

// tickBossTwinFlameAI 烈焰双子（103）：近战追击 + 火焰扇形弹（附 Burn）；单亡后狂暴（移速 1.25×、攻速 1.35×）。
func (r *Room) tickBossTwinFlameAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	cfg := r.enemyConfig(EnemyConfigBossTwinFlame, true)
	speed := e.MoveSpeed
	cdScale := float32(1.0)
	if e.Phase2 {
		speed *= cfg.StatFixed(EnemyStatPhase2SpeedMult, 1.28)
		cdScale = cfg.StatFixed(EnemyStatPhase2CooldownScale, 0.75)
	}
	if e.Enraged {
		speed *= twinEnrageSpeedMult
		cdScale /= twinEnrageAttackSpeedMult
	}

	e.Facing = angleDeg(e.Pos, target.Pos)
	d := float32(math.Sqrt(float64(distSq(e.Pos, target.Pos))))
	if d > twinFlameMeleeRange*0.85 {
		e.AIState = AIStateChase
		dir := Vec2{X: (target.Pos.X - e.Pos.X) / d, Y: (target.Pos.Y - e.Pos.Y) / d}
		r.moveEnemyToward(e, dir, speed, dtSec)
	} else {
		e.AnimState = knight.EntityAnimState_ANIM_IDLE
	}

	if e.AttackTimer > 0 {
		return
	}
	e.AttackTimer = cfg.AttackCD * cdScale
	e.AIState = AIStateAttack
	e.AnimState = knight.EntityAnimState_ANIM_ATTACKING

	// 近身挥斩（附 Burn）
	if d <= twinFlameMeleeRange {
		r.damagePlayer(e.EntityID, target, e.Damage, target.Pos)
		if r.phase == phaseClosed {
			return
		}
		if target.Alive && !target.Downed {
			if target.PlayerBurnTimer < twinPlayerBurnDuration {
				target.PlayerBurnTimer = twinPlayerBurnDuration
			}
			if target.PlayerBurnTickTimer <= 0 {
				target.PlayerBurnTickTimer = twinPlayerBurnTickSec
			}
			target.PlayerBurnAttackerID = e.EntityID
		}
	}

	// 火焰扇形弹幕（附 Burn）
	count := cfg.StatInt(EnemyStatBurstCount, 3)
	spread := cfg.StatFixed(EnemyStatBurstSpreadDeg, 36)
	if e.Phase2 {
		count = cfg.StatInt(EnemyStatPhase2BurstCount, 5)
		spread = cfg.StatFixed(EnemyStatPhase2BurstSpreadDeg, 55)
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
		proj.ElementType = uint32(knight.ElementStatusFlag_ELEMENT_STATUS_BURN)
		proj.ElementDuration = twinPlayerBurnDuration
		proj.EnhanceKind = knight.ProjectileEnhanceKind_PROJ_ENHANCE_FLAME
		proj.EnhanceFlags = uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME)
		spawned = append(spawned, proj.toProto())
	}
	r.broadcastEntitySpawn(spawned)
}

// tickBossTwinFrostAI 寒霜双子（104）：保持远程距离 + 寒霜扇形弹幕（附 Freeze）；单亡后狂暴（移速 1.25×、攻速 1.35×）。
func (r *Room) tickBossTwinFrostAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	cfg := r.enemyConfig(EnemyConfigBossTwinFrost, true)
	speed := e.MoveSpeed
	cdScale := float32(1.0)
	if e.Phase2 {
		speed *= cfg.StatFixed(EnemyStatPhase2SpeedMult, 1.22)
		cdScale = cfg.StatFixed(EnemyStatPhase2CooldownScale, 0.75)
	}
	if e.Enraged {
		speed *= twinEnrageSpeedMult
		cdScale /= twinEnrageAttackSpeedMult
	}

	e.Facing = angleDeg(e.Pos, target.Pos)
	d := float32(math.Sqrt(float64(distSq(e.Pos, target.Pos))))
	minDist := cfg.StatFixed(EnemyStatPreferredMinDist, 5.5)
	if d < minDist && d > 0.01 {
		e.AIState = AIStateKeepDistance
		dir := Vec2{X: (e.Pos.X - target.Pos.X) / d, Y: (e.Pos.Y - target.Pos.Y) / d}
		r.moveEnemyToward(e, dir, speed, dtSec)
	} else if d > minDist*2.0 {
		e.AIState = AIStateChase
		dir := Vec2{X: (target.Pos.X - e.Pos.X) / d, Y: (target.Pos.Y - e.Pos.Y) / d}
		r.moveEnemyToward(e, dir, speed, dtSec)
	} else {
		e.AnimState = knight.EntityAnimState_ANIM_IDLE
	}

	if e.AttackTimer > 0 {
		return
	}
	e.AttackTimer = cfg.AttackCD * cdScale
	e.AIState = AIStateAttack
	e.AnimState = knight.EntityAnimState_ANIM_ATTACKING

	count := cfg.StatInt(EnemyStatBurstCount, 4)
	spread := cfg.StatFixed(EnemyStatBurstSpreadDeg, 42)
	if e.Phase2 {
		count = cfg.StatInt(EnemyStatPhase2BurstCount, 6)
		spread = cfg.StatFixed(EnemyStatPhase2BurstSpreadDeg, 60)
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
		proj.ElementType = uint32(knight.ElementStatusFlag_ELEMENT_STATUS_FREEZE)
		proj.ElementDuration = twinPlayerFreezeDuration
		proj.EnhanceKind = knight.ProjectileEnhanceKind_PROJ_ENHANCE_ARCANE
		proj.EnhanceFlags = uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_ARCANE)
		spawned = append(spawned, proj.toProto())
	}
	r.broadcastEntitySpawn(spawned)
}

// ensureColossusPhase2Boulders 重甲巨像（105）进入二阶段时在对称安全点生成 2 块巨石掩体（204）。
func (r *Room) ensureColossusPhase2Boulders(e *EnemyEntity) {
	if r.phase == phaseClosed || e == nil || !e.Alive || e.ColossusBouldersSpawned {
		return
	}
	e.ColossusBouldersSpawned = true
	if e.ColossusLaserCD <= 0 {
		e.ColossusLaserCD = colossusLaserFirstCD
	}
	cfg := mustDestructible(DestructibleConfigColossusBoulder)
	cx, cy := r.mapDef.Width/2, r.mapDef.Height/2
	dx := r.mapDef.Width * 0.16
	if dx > 5.0 {
		dx = 5.0
	}
	rawPoints := []Vec2{
		{X: cx - dx, Y: cy},
		{X: cx + dx, Y: cy},
	}
	spawned := make([]*knight.EntityState, 0, len(rawPoints))
	for _, pt := range rawPoints {
		pos := resolveCollisions(pt, cfg.ColliderRadius, r.geom)
		boulder := &DestructibleEntity{
			EntityID: r.allocEntityID(),
			ConfigID: cfg.ID,
			Pos:      pos,
			Radius:   cfg.ColliderRadius,
			HP:       cfg.MaxHP,
			MaxHP:    cfg.MaxHP,
			Alive:    true,
		}
		r.destructibles = append(r.destructibles, boulder)
		spawned = append(spawned, boulder.toProto())
	}
	if len(spawned) > 0 {
		r.broadcastEntitySpawn(spawned)
	}
}

// raySegmentIntersectDist 计算射线 start + t*dir (t >= 0) 与线段 ab 的首次相交距离 t。
func raySegmentIntersectDist(start, dir, a, b Vec2) (float64, bool) {
	rx, ry := float64(dir.X), float64(dir.Y)
	sx, sy := float64(b.X-a.X), float64(b.Y-a.Y)
	denom := rx*sy - ry*sx
	if math.Abs(denom) < 1e-9 {
		return 0, false
	}
	qpx := float64(a.X - start.X)
	qpy := float64(a.Y - start.Y)
	t := (qpx*sy - qpy*sx) / denom
	u := (qpx*ry - qpy*rx) / denom
	if t >= 0 && u >= -1e-4 && u <= 1.0+1e-4 {
		return t, true
	}
	return 0, false
}

// computeColossusLaserHit 计算重甲巨像激光沿 angleDeg 方向的截断终点，同时检测墙体、巨石掩体（204）与圣骑士转换光盾正面阻挡。
func (r *Room) computeColossusLaserHit(start Vec2, angleDeg float32, includeShield bool) (endPos Vec2, hitBoulder *DestructibleEntity, hitShield *FieldEntity) {
	dir := degToDir(angleDeg)
	desiredEnd := Vec2{
		X: start.X + dir.X*colossusLaserMaxRange,
		Y: start.Y + dir.Y*colossusLaserMaxRange,
	}
	wallEnd, _ := sweepCircleAgainstWalls(start, desiredEnd, projectileWallRadius(colossusLaserWidth), r.geom)
	bestDist := math.Hypot(float64(wallEnd.X-start.X), float64(wallEnd.Y-start.Y))

	// 1. 检测巨石掩体（204）阻挡
	for _, d := range r.destructibles {
		if !d.Alive || d.ConfigID != DestructibleConfigColossusBoulder {
			continue
		}
		ox := float64(d.Pos.X - start.X)
		oy := float64(d.Pos.Y - start.Y)
		proj := ox*float64(dir.X) + oy*float64(dir.Y)
		if proj <= 0 || proj >= bestDist {
			continue
		}
		perpSq := ox*ox + oy*oy - proj*proj
		rSum := float64(d.Radius + 0.15)
		if perpSq <= rSum*rSum {
			hitDist := proj - math.Sqrt(rSum*rSum-perpSq)
			if hitDist < 0 {
				hitDist = 0
			}
			if hitDist < bestDist {
				bestDist = hitDist
				hitBoulder = d
			}
		}
	}

	// 2. 检测圣骑士单向转换光盾正面阻挡（激光方向与光盾法线相反 dot <= 0）
	if includeShield {
		for _, f := range r.fields {
			if f.Duration <= 0 || f.Kind != knight.FieldKind_FIELD_CONVERSION_SHIELD {
				continue
			}
			shieldNormal := degToDir(f.DirAngle)
			if dir.X*shieldNormal.X+dir.Y*shieldNormal.Y > 0 {
				continue
			}
			tan := Vec2{X: -shieldNormal.Y, Y: shieldNormal.X}
			halfW := f.Radius + 0.15
			a := Vec2{X: f.Pos.X - tan.X*halfW, Y: f.Pos.Y - tan.Y*halfW}
			b := Vec2{X: f.Pos.X + tan.X*halfW, Y: f.Pos.Y + tan.Y*halfW}
			if t, ok := raySegmentIntersectDist(start, dir, a, b); ok && t < bestDist {
				bestDist = t
				hitShield = f
				hitBoulder = nil
			}
		}
	}

	endPos = Vec2{
		X: start.X + dir.X*float32(bestDist),
		Y: start.Y + dir.Y*float32(bestDist),
	}
	return endPos, hitBoulder, hitShield
}

// fireColossusLaser 发射重甲巨像二阶段扫射穿透激光并广播 MSG_BEAM_EVENT。
func (r *Room) fireColossusLaser(e *EnemyEntity) {
	if r.phase == phaseClosed || e == nil || !e.Alive {
		return
	}
	start := e.Pos
	endPos, hitBoulder, hitShield := r.computeColossusLaserHit(start, e.TelegraphDir, true)
	laserDmg := ScaleDamage(e.Damage, colossusLaserDmgMult)

	if hitShield != nil {
		shieldNormal := degToDir(hitShield.DirAngle)
		if owner := r.fieldOwner(hitShield); owner != nil && owner.Alive && !owner.Downed {
			owner.RestoreEnergy(conversionShieldEnergyGain)
		}
		r.addConversionShieldAbsorb(hitShield, laserDmg, shieldNormal)
		if auras := r.findEnclosingResonanceAuras(hitShield.Pos); len(auras) > 0 {
			hitShield.Tier = 2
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
		}
	} else if hitBoulder != nil {
		r.damageDestructible(e.EntityID, hitBoulder, colossusLaserBoulderDmg, endPos)
	}

	hitR := float64(colossusLaserWidth + r.playerRadius)
	hitRSq := hitR * hitR
	var hitCount uint32
	for _, p := range r.players {
		if !p.Alive || p.Downed || p.InvulnTimer > 0 {
			continue
		}
		if distPointToSegmentSq(p.Pos, start, endPos) <= hitRSq {
			hitCount++
			r.damagePlayer(e.EntityID, p, laserDmg, p.Pos)
			if r.phase == phaseClosed {
				return
			}
		}
	}

	if r.phase != phaseClosed {
		r.broadcastReliable(&knight.Envelope{
			MsgId: knight.MsgId_MSG_BEAM_EVENT,
			Payload: &knight.Envelope_BeamEvent{
				BeamEvent: &knight.BeamEvent{
					AttackerId:   e.EntityID,
					WeaponId:     0,
					StartX:       start.X,
					StartY:       start.Y,
					EndX:         endPos.X,
					EndY:         endPos.Y,
					EnhanceFlags: 0,
					HitCount:     hitCount,
				},
			},
		})
	}
}

// tickBossColossusAI 重甲巨像（105）：正盾背弱、二阶段生成 2 巨石掩体 + 每 6.5s 蓄力 1.2s 穿透激光。
func (r *Room) tickBossColossusAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	cfg := r.enemyConfig(EnemyConfigBossColossus, true)
	if e.Phase2 && !e.ColossusBouldersSpawned {
		r.ensureColossusPhase2Boulders(e)
	}

	// 二阶段激光 1.2s 前摇蓄力（锁定方向不转身，便于队友绕背或躲巨石/圣骑士光盾）
	if e.TelegraphKind == knight.TelegraphKind_TELEGRAPH_COLOSSUS_LASER {
		e.Facing = e.TelegraphDir
		e.AIState = AIStateAttack
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		e.TelegraphTimer -= dtSec
		if e.TelegraphTimer <= 0 {
			r.fireColossusLaser(e)
			e.clearTelegraph()
			e.ColossusLaserCD = colossusLaserIntervalSec
			e.AttackTimer = cfg.AttackCD * 0.75
		}
		return
	}

	// 二阶段激光就绪：进入 1.2s 蓄力并广播 TELEGRAPH_COLOSSUS_LASER
	if e.Phase2 && e.ColossusLaserCD <= 0 {
		e.Facing = angleDeg(e.Pos, target.Pos)
		e.TelegraphDir = e.Facing
		previewEnd, _, _ := r.computeColossusLaserHit(e.Pos, e.TelegraphDir, true)
		e.TelegraphKind = knight.TelegraphKind_TELEGRAPH_COLOSSUS_LASER
		e.TelegraphTimer = colossusLaserTelegraph
		e.TelegraphTargetPos = previewEnd
		e.AIState = AIStateAttack
		e.AnimState = knight.EntityAnimState_ANIM_ATTACKING
		r.broadcastTelegraphEvent(e.EntityID, knight.TelegraphKind_TELEGRAPH_COLOSSUS_LASER, e.Pos, previewEnd, colossusLaserWidth, colossusLaserTelegraph)
		return
	}

	speed := e.MoveSpeed
	cdScale := float32(1.0)
	if e.Phase2 {
		speed *= cfg.StatFixed(EnemyStatPhase2SpeedMult, 1.15)
		cdScale = cfg.StatFixed(EnemyStatPhase2CooldownScale, 0.78)
	}

	e.Facing = angleDeg(e.Pos, target.Pos)
	d := float32(math.Sqrt(float64(distSq(e.Pos, target.Pos))))
	minDist := cfg.StatFixed(EnemyStatPreferredMinDist, 4.0)
	if d > minDist {
		e.AIState = AIStateChase
		dir := Vec2{X: (target.Pos.X - e.Pos.X) / d, Y: (target.Pos.Y - e.Pos.Y) / d}
		r.moveEnemyToward(e, dir, speed, dtSec)
	} else {
		e.AnimState = knight.EntityAnimState_ANIM_IDLE
	}

	if e.AttackTimer > 0 {
		return
	}
	e.AttackTimer = cfg.AttackCD * cdScale
	e.AIState = AIStateAttack
	e.AnimState = knight.EntityAnimState_ANIM_ATTACKING

	count := cfg.StatInt(EnemyStatBurstCount, 3)
	spread := cfg.StatFixed(EnemyStatBurstSpreadDeg, 32)
	if e.Phase2 {
		count = cfg.StatInt(EnemyStatPhase2BurstCount, 5)
		spread = cfg.StatFixed(EnemyStatPhase2BurstSpreadDeg, 48)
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

// hiveCrystalCornersFor 计算虚空母巢 4 个安全角落水晶点位（避开 Boss 房四柱与外墙）。
func hiveCrystalCornersFor(m MapDef) [4]Vec2 {
	cx, cy := m.Width/2, m.Height/2
	dx := m.Width * 0.32
	dy := m.Height * 0.32
	if dx > m.Width/2-2.2 {
		dx = m.Width/2 - 2.2
	}
	if dy > m.Height/2-2.2 {
		dy = m.Height/2 - 2.2
	}
	return [4]Vec2{
		{X: cx - dx, Y: cy + dy},
		{X: cx + dx, Y: cy + dy},
		{X: cx + dx, Y: cy - dy},
		{X: cx - dx, Y: cy - dy},
	}
}

// startHiveCrystalPhase 虚空母巢（106）开启无敌护盾并在安全四角生成 3 枚虚空能量水晶（203），启动 10.0s 倒计时。
func (r *Room) startHiveCrystalPhase(e *EnemyEntity) {
	if r.phase == phaseClosed || e == nil || !e.Alive || e.HiveCrystalPhaseActive {
		return
	}
	cfg := mustDestructible(DestructibleConfigVoidCrystal)
	corners := hiveCrystalCornersFor(r.mapDef)
	startIdx := e.PatternIndex % len(corners)
	e.PatternIndex++

	e.HiveCrystalPhaseActive = true
	e.InvulnActive = true
	e.HiveCrystalTimer = hiveCrystalPhaseDurationSec
	e.HiveCrystalIDs = make([]uint32, 0, hiveCrystalCount)

	spawned := make([]*knight.EntityState, 0, hiveCrystalCount)
	for i := 0; i < hiveCrystalCount; i++ {
		rawPos := corners[(startIdx+i)%len(corners)]
		pos := resolveCollisions(rawPos, cfg.ColliderRadius, r.geom)
		crystal := &DestructibleEntity{
			EntityID: r.allocEntityID(),
			ConfigID: cfg.ID,
			Pos:      pos,
			Radius:   cfg.ColliderRadius,
			HP:       cfg.MaxHP,
			MaxHP:    cfg.MaxHP,
			Alive:    true,
		}
		r.destructibles = append(r.destructibles, crystal)
		e.HiveCrystalIDs = append(e.HiveCrystalIDs, crystal.EntityID)
		spawned = append(spawned, crystal.toProto())
	}
	if len(spawned) > 0 {
		r.broadcastEntitySpawn(spawned)
	}
}

// countAliveHiveCrystals 统计当前虚空母巢本轮仍存活的水晶数量。
func (r *Room) countAliveHiveCrystals(e *EnemyEntity) int {
	if e == nil || len(e.HiveCrystalIDs) == 0 {
		return 0
	}
	aliveSet := make(map[uint32]struct{}, len(e.HiveCrystalIDs))
	for _, id := range e.HiveCrystalIDs {
		aliveSet[id] = struct{}{}
	}
	count := 0
	for _, d := range r.destructibles {
		if d.Alive {
			if _, ok := aliveSet[d.EntityID]; ok {
				count++
			}
		}
	}
	return count
}

// completeHiveCrystalsBroken 3 枚水晶全破：立即解除无敌，母巢进入 4.0s 瘫痪易伤（×1.50），播 COMBO_HIVE_CRYSTALS_BROKEN。
func (r *Room) completeHiveCrystalsBroken(e *EnemyEntity) {
	if r.phase == phaseClosed || e == nil || !e.Alive || !e.HiveCrystalPhaseActive {
		return
	}
	e.HiveCrystalPhaseActive = false
	e.InvulnActive = false
	e.HiveCrystalTimer = 0
	e.HiveCrystalIDs = nil
	e.HiveCrystalCooldown = hiveCrystalRecastSec

	e.StunTimer = hiveBreakStunSec
	e.HardStunOverride = true
	e.VulnerableTimer = hiveBreakStunSec
	e.VulnerableMult = hiveBreakVulnMult
	e.BossMechFlags |= uint32(knight.BossMechFlag_BOSS_MECH_VULNERABLE)
	e.AIState = AIStateIdle
	e.AnimState = knight.EntityAnimState_ANIM_IDLE
	r.broadcastComboEvent(knight.ComboEventKind_COMBO_HIVE_CRYSTALS_BROKEN, e.Pos, 4.0, e.EntityID, e.EntityID)
}

// onDestructibleShattered 当虚空能量水晶（203）被击碎时立即检查虚空母巢是否 3 枚全破。
func (r *Room) onDestructibleShattered(d *DestructibleEntity) {
	if r.phase == phaseClosed || d == nil || d.ConfigID != DestructibleConfigVoidCrystal {
		return
	}
	for _, e := range r.enemies {
		if e.Alive && e.ConfigID == EnemyConfigBossVoidHive && e.HiveCrystalPhaseActive {
			if r.countAliveHiveCrystals(e) == 0 {
				r.completeHiveCrystalsBroken(e)
			}
		}
	}
}

// resolveHiveCrystalTimeout 10.0s 超时仍有残余水晶：销毁残余水晶、每枚回 8% MaxHP、发射 12 方向虚空弹幕波并解除无敌。
func (r *Room) resolveHiveCrystalTimeout(e *EnemyEntity) {
	if r.phase == phaseClosed || e == nil || !e.Alive || !e.HiveCrystalPhaseActive {
		return
	}
	crystalSet := make(map[uint32]struct{}, len(e.HiveCrystalIDs))
	for _, id := range e.HiveCrystalIDs {
		crystalSet[id] = struct{}{}
	}
	var remIDs []uint32
	for _, d := range r.destructibles {
		if d.Alive {
			if _, ok := crystalSet[d.EntityID]; ok {
				d.HP = 0
				d.Alive = false
				remIDs = append(remIDs, d.EntityID)
			}
		}
	}
	if len(remIDs) > 0 {
		r.broadcastEntityDespawn(remIDs, knight.DespawnReason_DESPAWN_LIFETIME_END)
		heal := int32(math.Round(float64(e.MaxHP) * hiveTimeoutHealRatio * float64(len(remIDs))))
		if heal > 0 {
			e.HP += heal
			if e.HP > e.MaxHP {
				e.HP = e.MaxHP
			}
		}
	}

	// 发射 12 方向虚空弹幕波
	cfg := r.enemyConfig(EnemyConfigBossVoidHive, true)
	projSpec := projectileSpecFor(cfg.ProjConfigID)
	ringCount := cfg.StatInt(EnemyStatBossRingShotCount, hiveTimeoutRingShots)
	if ringCount < hiveTimeoutRingShots {
		ringCount = hiveTimeoutRingShots
	}
	spawned := make([]*knight.EntityState, 0, ringCount)
	for i := 0; i < ringCount; i++ {
		ang := float32(i) * (360.0 / float32(ringCount))
		proj := r.createProjectile(e.EntityID, 0, false, cfg.ProjConfigID, e.Pos, ang, projSpec.Speed, projSpec.Range, projSpec.ColliderRadius, e.Damage, 0)
		spawned = append(spawned, proj.toProto())
	}
	r.broadcastEntitySpawn(spawned)

	e.HiveCrystalPhaseActive = false
	e.InvulnActive = false
	e.HiveCrystalTimer = 0
	e.HiveCrystalIDs = nil
	e.HiveCrystalCooldown = hiveCrystalRecastSec
}

// tickBossVoidHiveAI 虚空母巢（106）：环形/螺旋虚空弹幕 + 二阶段无敌 3 水晶 10s 机制（全破 4s 瘫痪 ×1.50 / 超时回血+12 向弹幕）。
func (r *Room) tickBossVoidHiveAI(e *EnemyEntity, target *PlayerEntity, dtSec float32) {
	cfg := r.enemyConfig(EnemyConfigBossVoidHive, true)

	// 二阶段水晶无敌阶段管理
	if e.Phase2 {
		if e.HiveCrystalPhaseActive {
			if r.countAliveHiveCrystals(e) == 0 {
				r.completeHiveCrystalsBroken(e)
				return
			}
			e.HiveCrystalTimer -= dtSec
			if e.HiveCrystalTimer <= 0 {
				r.resolveHiveCrystalTimeout(e)
			}
		} else if e.HiveCrystalCooldown <= 0 {
			r.startHiveCrystalPhase(e)
		}
	}

	e.Facing = angleDeg(e.Pos, target.Pos)
	d := float32(math.Sqrt(float64(distSq(e.Pos, target.Pos))))
	minDist := cfg.StatFixed(EnemyStatPreferredMinDist, 5.5)
	if !e.HiveCrystalPhaseActive {
		speed := e.MoveSpeed
		if e.Phase2 {
			speed *= cfg.StatFixed(EnemyStatPhase2SpeedMult, 1.10)
		}
		if d < minDist && d > 0.01 {
			e.AIState = AIStateKeepDistance
			dir := Vec2{X: (e.Pos.X - target.Pos.X) / d, Y: (e.Pos.Y - target.Pos.Y) / d}
			r.moveEnemyToward(e, dir, speed, dtSec)
		} else {
			e.AnimState = knight.EntityAnimState_ANIM_IDLE
		}
	} else {
		e.AnimState = knight.EntityAnimState_ANIM_IDLE
	}

	if e.AttackTimer > 0 {
		return
	}
	cdScale := float32(1.0)
	if e.Phase2 {
		cdScale = cfg.StatFixed(EnemyStatPhase2CooldownScale, 0.75)
	}
	if e.HiveCrystalPhaseActive {
		cdScale *= 1.35 // 无敌水晶阶段稍微放慢本体弹幕频率，给队伍拆水晶留操作窗口
	}
	e.AttackTimer = cfg.AttackCD * cdScale
	e.AIState = AIStateAttack
	e.AnimState = knight.EntityAnimState_ANIM_ATTACKING

	count := cfg.StatInt(EnemyStatBurstCount, 6)
	if e.Phase2 && !e.HiveCrystalPhaseActive {
		count = cfg.StatInt(EnemyStatPhase2BurstCount, 10)
	}
	if count < 1 {
		count = 1
	}
	e.SpiralAngle += 18.0
	projSpec := projectileSpecFor(cfg.ProjConfigID)
	spawned := make([]*knight.EntityState, 0, count)
	for i := 0; i < count; i++ {
		ang := e.SpiralAngle + float32(i)*(360.0/float32(count))
		proj := r.createProjectile(e.EntityID, 0, false, cfg.ProjConfigID, e.Pos, ang, projSpec.Speed*0.92, projSpec.Range, projSpec.ColliderRadius, e.Damage, 0)
		spawned = append(spawned, proj.toProto())
	}
	r.broadcastEntitySpawn(spawned)
}
