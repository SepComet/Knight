package world

import (
	"math"

	knight "knight-server/protogen"
)

// 多波次战斗房与动态难度缩放权威常量（对齐 玩法内容扩充设计文档 §5.1）。
const (
	combatRoomTotalWaves uint32  = 2
	waveWarningDelaySec  float32 = 1.2
	waveAvoidPlayerDist  float64 = 3.5
)

func (r *Room) stageNumbers() (majorStage, minorStage uint32) {
	majorStage, minorStage = DefaultMajorStage, 1
	if r != nil && r.floor != nil {
		if r.floor.MajorStage > 0 {
			majorStage = r.floor.MajorStage
		}
		if r.floor.MinorStage > 0 {
			minorStage = r.floor.MinorStage
		}
	}
	return majorStage, minorStage
}

func enemyPartyHPMult(playerCount int, isBoss bool) float64 {
	if isBoss {
		switch {
		case playerCount <= 1:
			return 1.00
		case playerCount == 2:
			return 1.40
		case playerCount == 3:
			return 1.90
		default:
			return 2.50
		}
	}
	switch {
	case playerCount <= 1:
		return 1.00
	case playerCount == 2:
		return 1.15
	case playerCount == 3:
		return 1.30
	default:
		return 1.50
	}
}

// enemyDifficultyHPMult 计算基于开局人数与大关/小关进度的权威血量缩放倍率。
//   - 小怪：1人 1.00× / 2人 1.15× / 3人 1.30× / 4人+ 1.50×，
//     每小关 +15%（1 + 0.15*(minorStage-1)），跨大关额外 +25%（1 + 0.25*(majorStage-1)）。
//   - Boss：1人 1.00× / 2人 1.40× / 3人 1.90× / 4人+ 2.50×，
//     跨大关额外 +30%（1 + 0.30*(majorStage-1)）。
func enemyDifficultyHPMult(playerCount int, majorStage, minorStage uint32, isBoss bool) float64 {
	if playerCount < 1 {
		playerCount = 1
	}
	if majorStage < 1 {
		majorStage = 1
	}
	if minorStage < 1 {
		minorStage = 1
	}
	partyMult := enemyPartyHPMult(playerCount, isBoss)
	if isBoss {
		majorMult := 1.0 + 0.30*float64(majorStage-1)
		return partyMult * majorMult
	}
	minorMult := 1.0 + 0.15*float64(minorStage-1)
	majorMult := 1.0 + 0.25*float64(majorStage-1)
	return partyMult * minorMult * majorMult
}

func (r *Room) enemyHPMultiplier(isBoss bool) float64 {
	playerCount := 1
	if r != nil {
		if r.initialPlayerCount > 0 {
			playerCount = r.initialPlayerCount
		} else if len(r.players) > 0 {
			playerCount = len(r.players)
		}
	}
	majorStage, minorStage := r.stageNumbers()
	return enemyDifficultyHPMult(playerCount, majorStage, minorStage, isBoss)
}

// extraElitePromotions 计算 3~4 人局与 1-2/1-3 及更高大关下的额外精英晋升数量。
func extraElitePromotions(playerCount int, majorStage, minorStage uint32, waveIndex uint32) int {
	score := 0
	if playerCount == 3 {
		score += 1
	} else if playerCount >= 4 {
		score += 2
	}
	if minorStage == 2 {
		score += 1
	} else if minorStage >= 3 {
		score += 2
	}
	if majorStage >= 2 {
		score += int(majorStage - 1)
	}
	if waveIndex >= 2 && score > 0 {
		score += 1
	}
	switch {
	case score <= 0:
		return 0
	case score <= 2:
		return 1
	case score <= 4:
		return 2
	default:
		return 3
	}
}

// applyWaveElitePromotions 在不超过模板刷怪点数量的前提下，将部分非精英小怪晋升为精英。
func (r *Room) applyWaveElitePromotions(specs []EnemySpawnSpec, waveIndex uint32) {
	if len(specs) == 0 {
		return
	}
	playerCount := r.initialPlayerCount
	if playerCount < 1 {
		playerCount = 1
	}
	majorStage, minorStage := r.stageNumbers()
	wantExtra := extraElitePromotions(playerCount, majorStage, minorStage, waveIndex)
	if wantExtra <= 0 {
		return
	}

	candidates := make([]int, 0, len(specs))
	for i, sp := range specs {
		if !sp.IsBoss && !sp.IsElite {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 {
		return
	}
	if wantExtra > len(candidates) {
		wantExtra = len(candidates)
	}
	// 使用房间确定性随机数对候选点位洗牌后晋升，确保同种子结果可复现。
	if r.rng != nil && len(candidates) > 1 {
		for i := len(candidates) - 1; i > 0; i-- {
			j := r.rng.IntN(i + 1)
			candidates[i], candidates[j] = candidates[j], candidates[i]
		}
	}
	for i := 0; i < wantExtra; i++ {
		specs[candidates[i]].IsElite = true
	}
}

// buildCombatWaves 为普通房/精英房构建 2 波次刷怪列表（波次 2 刷怪数受人数/小关密度控制，绝不超过模板刷怪点数）。
func (r *Room) buildCombatWaves(baseSpawns []EnemySpawnSpec, role RoomRole) [][]EnemySpawnSpec {
	if len(baseSpawns) == 0 {
		return nil
	}
	wave1 := make([]EnemySpawnSpec, len(baseSpawns))
	copy(wave1, baseSpawns)
	r.mixD3CombatWaveEnemies(wave1, role, 1)
	r.applyWaveElitePromotions(wave1, 1)

	if role != RoleNormal && role != RoleElite {
		return [][]EnemySpawnSpec{wave1}
	}

	// 波次 2 刷怪密度：1~2 人在 1-1 略收敛至 max(2, N-1)，3~4 人或 1-2/1-3/精英房使用全量模板点位（绝不超过 N）。
	playerCount := r.initialPlayerCount
	if playerCount < 1 {
		playerCount = 1
	}
	majorStage, minorStage := r.stageNumbers()
	wave2Count := len(baseSpawns)
	if role == RoleNormal && playerCount <= 2 && majorStage == 1 && minorStage == 1 && wave2Count > 2 {
		wave2Count--
	}

	wave2 := make([]EnemySpawnSpec, 0, wave2Count)
	// 从偏移位取点，避免第 2 波刷怪组合与第 1 波在缩减密度时完全机械重合。
	offset := 1 % len(baseSpawns)
	for i := 0; i < wave2Count; i++ {
		wave2 = append(wave2, baseSpawns[(i+offset)%len(baseSpawns)])
	}
	r.mixD3CombatWaveEnemies(wave2, role, 2)
	r.applyWaveElitePromotions(wave2, 2)

	return [][]EnemySpawnSpec{wave1, wave2}
}

func (r *Room) resetWaveState() {
	r.waveIndex = 0
	r.waveTotal = 0
	r.pendingWaves = nil
	r.waveWarningActive = false
	r.waveWarningTimer = 0
	r.waveWarningSpecs = nil
}

// safeWaveSpawnPos 为后续波次计算远离墙体与当前存活玩家的安全落点（保证与 WaveWarning 落点完全一致）。
func safeWaveSpawnPos(pos Vec2, radius float32, avoidPoints []Vec2, m MapDef, g CollisionGeom) Vec2 {
	resolved := resolveCollisions(pos, radius, g)
	if len(avoidPoints) == 0 || minDistToSpawns(resolved, avoidPoints) >= waveAvoidPlayerDist {
		return resolved
	}
	mirrored := Vec2{X: m.Width - pos.X, Y: m.Height - pos.Y}
	mirroredResolved := resolveCollisions(mirrored, radius, g)
	if minDistToSpawns(mirroredResolved, avoidPoints) >= waveAvoidPlayerDist {
		return mirroredResolved
	}

	var cx, cy float64
	for _, sp := range avoidPoints {
		cx += float64(sp.X)
		cy += float64(sp.Y)
	}
	cx /= float64(len(avoidPoints))
	cy /= float64(len(avoidPoints))

	dx := float64(pos.X) - cx
	dy := float64(pos.Y) - cy
	dist := math.Hypot(dx, dy)
	if dist < 1e-4 {
		dx = float64(m.Width)/2.0 - cx
		dy = float64(m.Height)/2.0 - cy
		dist = math.Hypot(dx, dy)
		if dist < 1e-4 {
			dx, dy, dist = 1, 0, 1
		}
	}
	ux, uy := dx/dist, dy/dist

	minX, maxX := enemySafeClampMargin, m.Width-enemySafeClampMargin
	if maxX < minX {
		minX, maxX = m.Width/2, m.Width/2
	}
	minY, maxY := enemySafeClampMargin, m.Height-enemySafeClampMargin
	if maxY < minY {
		minY, maxY = m.Height/2, m.Height/2
	}
	pushed := Vec2{
		X: clampF32(float32(cx+ux*enemyPushAwayDist), minX, maxX),
		Y: clampF32(float32(cy+uy*enemyPushAwayDist), minY, maxY),
	}
	return resolveCollisions(pushed, radius, g)
}

// startNextWaveWarning 从 pendingWaves 弹出下一波，计算安全落点并进入 1.2s 落雷预警期。
func (r *Room) startNextWaveWarning() {
	if len(r.pendingWaves) == 0 || r.waveWarningActive {
		return
	}
	nextSpecs := r.pendingWaves[0]
	r.pendingWaves = r.pendingWaves[1:]

	avoid := make([]Vec2, 0, len(r.players))
	for _, p := range r.players {
		if p.Alive {
			avoid = append(avoid, p.Pos)
		}
	}

	resolvedSpecs := make([]EnemySpawnSpec, 0, len(nextSpecs))
	points := make([]*knight.WaveSpawnPoint, 0, len(nextSpecs))
	for _, spec := range nextSpecs {
		adjusted := spec
		cfgID := spec.ConfigID
		if spec.IsBoss && cfgID == 0 {
			majorStage, _ := r.stageNumbers()
			cfgID = SelectBossConfigIDForStage(r.seed, majorStage)
		}
		cfg := r.enemyConfig(cfgID, spec.IsBoss)
		adjusted.Pos = safeWaveSpawnPos(spec.Pos, cfg.Radius, avoid, r.mapDef, r.geom)
		resolvedSpecs = append(resolvedSpecs, adjusted)
		points = append(points, &knight.WaveSpawnPoint{
			PosX:    adjusted.Pos.X,
			PosY:    adjusted.Pos.Y,
			IsElite: adjusted.IsElite && !cfg.IsBoss,
		})
	}

	r.waveWarningActive = true
	r.waveWarningTimer = waveWarningDelaySec
	r.waveWarningSpecs = resolvedSpecs

	nextWaveIdx := r.waveIndex + 1
	totalWaves := r.waveTotal
	if totalWaves < nextWaveIdx {
		totalWaves = nextWaveIdx
	}
	r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_WaveWarning{
		WaveWarning: &knight.WaveWarning{
			WaveIndex:  nextWaveIdx,
			TotalWaves: totalWaves,
			DelaySec:   waveWarningDelaySec,
			Points:     points,
		},
	}})
}

// tickWaveWarning 推进波次落雷预警计时器，到期后正式刷出待刷波次并广播 EntitySpawn。
func (r *Room) tickWaveWarning(dtSec float32) {
	if !r.waveWarningActive {
		return
	}
	r.waveWarningTimer -= dtSec
	if r.waveWarningTimer > 0 {
		return
	}
	r.waveWarningActive = false
	r.waveWarningTimer = 0
	r.waveIndex++

	specs := r.waveWarningSpecs
	r.waveWarningSpecs = nil

	newEnemies := make([]*EnemyEntity, 0, len(specs))
	for _, spec := range specs {
		if spec.IsBoss {
			newEnemies = append(newEnemies, r.spawnBossSpec(spec, false)...)
			continue
		}
		newEnemies = append(newEnemies, r.spawnEnemy(spec))
	}
	r.refreshD3LinksAndMechFlags()
	if len(newEnemies) > 0 {
		spawned := make([]*knight.EntityState, 0, len(newEnemies))
		for _, e := range newEnemies {
			if e != nil && e.Alive {
				spawned = append(spawned, e.toProto())
			}
		}
		if len(spawned) > 0 {
			r.broadcastEntitySpawn(spawned)
		}
	}
}
