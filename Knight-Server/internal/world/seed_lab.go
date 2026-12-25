package world

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	seedBenchmarkMinCount = 1
	seedBenchmarkMaxCount = 5000

	SeedBenchmarkModeSequential = "sequential"
	SeedBenchmarkModeRandom     = "random"
)

// SeedNodeInspect 单局 Seed 拓扑复现中的单个网格节点视图。
type SeedNodeInspect struct {
	NodeID        uint32 `json:"node_id"`
	GridX         int32  `json:"grid_x"`
	GridY         int32  `json:"grid_y"`
	MapID         uint32 `json:"map_id"`
	Role          uint32 `json:"role"`
	RoleName      string `json:"role_name"`
	DoorsMask     uint32 `json:"doors_mask"`
	DistFromStart int    `json:"dist_from_start"`
	OnMainPath    bool   `json:"on_main_path"`
}

// SeedFloorInspect 单小关（1-1 .. 1-5）的完整 5×5 拓扑复现视图。
type SeedFloorInspect struct {
	Stage           string            `json:"stage"`
	MajorStage      uint32            `json:"major_stage"`
	MinorStage      uint32            `json:"minor_stage"`
	RoomCount       int               `json:"room_count"`
	MainPathLen     int               `json:"main_path_len"`
	MainPathNodeIDs []uint32          `json:"main_path_node_ids"`
	Nodes           []SeedNodeInspect `json:"nodes"`
}

// SeedInspectResult 单局 Seed 的 1-1 ~ 1-5 全层拓扑与 3 大关无放回 Boss 复现结果。
type SeedInspectResult struct {
	Seed        uint64             `json:"seed,string"`
	BossID      uint32             `json:"boss_id"`
	BossName    string             `json:"boss_name"`
	StageBosses []uint32           `json:"stage_bosses"`
	Floors      []SeedFloorInspect `json:"floors"`
}

// BossDistItem 批量种子统计中的单个 Boss 分布条目。
type BossDistItem struct {
	BossID uint32  `json:"boss_id"`
	Name   string  `json:"name"`
	Count  int     `json:"count"`
	Ratio  float64 `json:"ratio"`
}

// SeedBenchmarkResult 批量种子算法抽样统计结果（供论文评估与图表导出）。
type SeedBenchmarkResult struct {
	Mode                  string                        `json:"mode"`
	StartSeed             uint64                        `json:"start_seed,string"`
	Count                 int                           `json:"count"`
	TotalDurationMs       float64                       `json:"total_duration_ms"`
	AvgMicrosPerRun       float64                       `json:"avg_micros_per_run"`
	ConstraintPassCount   int                           `json:"constraint_pass_count"`
	ConstraintPassRate    float64                       `json:"constraint_pass_rate"`
	RoomCountHistogram    map[string]map[string]int     `json:"room_count_histogram"`
	RoleFrequency         map[string]map[string]float64 `json:"role_frequency"`
	MainPathDistHistogram map[string]int                `json:"main_path_dist_histogram"`
	BossDistribution      []BossDistItem                `json:"boss_distribution"`
}

// InspectSeed 按指定 seed 即时运行 GenerateFloorGraph，复现 1-1 ~ 1-5 完整拓扑、主干最短路径与 3 大关无放回 Boss 分配。
func InspectSeed(seed uint64) SeedInspectResult {
	stageBosses := make([]uint32, 0, DefaultTotalMajorStages)
	for major := uint32(1); major <= DefaultTotalMajorStages; major++ {
		stageBosses = append(stageBosses, SelectBossConfigIDForStage(seed, major))
	}
	bossID := stageBosses[0]
	bossName := enemyDisplayNameByID(bossID)

	floors := make([]SeedFloorInspect, 0, DefaultTotalMinorStages)
	for minor := uint32(1); minor <= DefaultTotalMinorStages; minor++ {
		floor := GenerateFloorGraph(seed, DefaultMajorStage, minor, DefaultTotalMinorStages)
		isFinal := minor == DefaultTotalMinorStages
		mainPath := findMainPathNodeIDs(floor, isFinal)
		onMain := make(map[uint32]bool, len(mainPath))
		for _, id := range mainPath {
			onMain[id] = true
		}

		nodes := make([]SeedNodeInspect, 0, len(floor.Nodes))
		for _, n := range floor.Nodes {
			nodes = append(nodes, SeedNodeInspect{
				NodeID:        n.NodeID,
				GridX:         n.GridX,
				GridY:         n.GridY,
				MapID:         n.MapID,
				Role:          uint32(n.Role),
				RoleName:      n.Role.String(),
				DoorsMask:     n.DoorsMask,
				DistFromStart: n.DistFromStart,
				OnMainPath:    onMain[n.NodeID],
			})
		}

		mainPathLen := 0
		if len(mainPath) > 0 {
			mainPathLen = len(mainPath) - 1
		}
		floors = append(floors, SeedFloorInspect{
			Stage:           fmt.Sprintf("%d-%d", floor.MajorStage, floor.MinorStage),
			MajorStage:      floor.MajorStage,
			MinorStage:      floor.MinorStage,
			RoomCount:       len(floor.Nodes),
			MainPathLen:     mainPathLen,
			MainPathNodeIDs: mainPath,
			Nodes:           nodes,
		})
	}

	return SeedInspectResult{
		Seed:        seed,
		BossID:      bossID,
		BossName:    bossName,
		StageBosses: stageBosses,
		Floors:      floors,
	}
}

// BenchmarkSeeds 批量生成 count 个连续种子（[1, 5000]）的 1-1 ~ 1-3 地牢，校验全部硬约束并返回分布统计。
func BenchmarkSeeds(startSeed uint64, count int) (SeedBenchmarkResult, error) {
	return BenchmarkSeedsWithMode(startSeed, count, SeedBenchmarkModeSequential)
}

// BenchmarkSeedsWithMode 按指定抽样模式（sequential=连续种子，random=crypto/rand 随机种子）批量生成 count 组 1-1 ~ 1-3 地牢并统计分布。
func BenchmarkSeedsWithMode(startSeed uint64, count int, mode string) (SeedBenchmarkResult, error) {
	if count < seedBenchmarkMinCount || count > seedBenchmarkMaxCount {
		return SeedBenchmarkResult{}, fmt.Errorf("count=%d out of range [%d, %d]", count, seedBenchmarkMinCount, seedBenchmarkMaxCount)
	}

	normalizedMode := strings.ToLower(strings.TrimSpace(mode))
	if normalizedMode == "" {
		normalizedMode = SeedBenchmarkModeSequential
	}
	if normalizedMode != SeedBenchmarkModeSequential && normalizedMode != SeedBenchmarkModeRandom {
		return SeedBenchmarkResult{}, fmt.Errorf("mode=%q must be %q or %q", mode, SeedBenchmarkModeSequential, SeedBenchmarkModeRandom)
	}

	stages := make([]string, DefaultTotalMinorStages)
	roomCountHist := make(map[string]map[string]int, DefaultTotalMinorStages)
	roleAppear := make(map[string]map[string]int, DefaultTotalMinorStages)
	trackedRoles := []string{
		RoleNormal.String(),
		RoleElite.String(),
		RoleShop.String(),
		RoleOre.String(),
		RoleSupply.String(),
		RolePortal.String(),
		RoleBoss.String(),
	}
	for i := uint32(0); i < DefaultTotalMinorStages; i++ {
		st := fmt.Sprintf("%d-%d", DefaultMajorStage, i+1)
		stages[i] = st
		roomCountHist[st] = make(map[string]int)
		roleAppear[st] = make(map[string]int, len(trackedRoles))
		for _, r := range trackedRoles {
			roleAppear[st][r] = 0
		}
	}

	mainPathDistHist := make(map[string]int)
	bossCounts := map[uint32]int{
		BossConfigLord:           0,
		BossConfigVoidArchmage:   0,
		EnemyConfigBossTwinFlame: 0,
		EnemyConfigBossColossus:  0,
		EnemyConfigBossVoidHive:  0,
	}
	passCount := 0

	var seeds []uint64
	effectiveStartSeed := startSeed
	if normalizedMode == SeedBenchmarkModeRandom {
		effectiveStartSeed = 0
		seeds = make([]uint64, count)
		for i := 0; i < count; i++ {
			seeds[i] = nextRandomBenchmarkSeed()
		}
	}

	start := time.Now()
	for i := 0; i < count; i++ {
		var seed uint64
		if normalizedMode == SeedBenchmarkModeRandom {
			seed = seeds[i]
		} else {
			seed = startSeed + uint64(i)
		}
		bossCounts[SelectBossConfigID(seed)]++

		runValid := true
		for minor := uint32(1); minor <= DefaultTotalMinorStages; minor++ {
			stage := stages[minor-1]
			isFinal := minor == DefaultTotalMinorStages
			floor := GenerateFloorGraph(seed, DefaultMajorStage, minor, DefaultTotalMinorStages)

			mainPath := findMainPathNodeIDs(floor, isFinal)
			if !verifyFloorHardConstraints(floor, isFinal, mainPath) {
				runValid = false
			}

			roomCountHist[stage][strconv.Itoa(len(floor.Nodes))]++
			if len(mainPath) > 0 {
				mainPathDistHist[strconv.Itoa(len(mainPath)-1)]++
			}

			seenRole := make(map[string]bool, len(floor.Nodes))
			for _, n := range floor.Nodes {
				rn := n.Role.String()
				if !seenRole[rn] {
					seenRole[rn] = true
					roleAppear[stage][rn]++
				}
			}
		}
		if runValid {
			passCount++
		}
	}
	elapsed := time.Since(start)

	roleFreq := make(map[string]map[string]float64, DefaultTotalMinorStages)
	for _, st := range stages {
		roleFreq[st] = make(map[string]float64, len(roleAppear[st]))
		for roleName, hits := range roleAppear[st] {
			roleFreq[st][roleName] = roundFloat(float64(hits)/float64(count), 4)
		}
	}

	bossOrder := []uint32{
		BossConfigLord,
		BossConfigVoidArchmage,
		EnemyConfigBossTwinFlame,
		EnemyConfigBossColossus,
		EnemyConfigBossVoidHive,
	}
	bossDist := make([]BossDistItem, 0, len(bossOrder))
	for _, bid := range bossOrder {
		cnt := bossCounts[bid]
		bossDist = append(bossDist, BossDistItem{
			BossID: bid,
			Name:   enemyDisplayNameByID(bid),
			Count:  cnt,
			Ratio:  roundFloat(float64(cnt)/float64(count), 4),
		})
	}

	totalMs := float64(elapsed.Nanoseconds()) / 1e6
	avgMicros := float64(elapsed.Nanoseconds()) / 1e3 / float64(count)

	return SeedBenchmarkResult{
		Mode:                  normalizedMode,
		StartSeed:             effectiveStartSeed,
		Count:                 count,
		TotalDurationMs:       roundFloat(totalMs, 3),
		AvgMicrosPerRun:       roundFloat(avgMicros, 2),
		ConstraintPassCount:   passCount,
		ConstraintPassRate:    roundFloat(float64(passCount)/float64(count), 6),
		RoomCountHistogram:    roomCountHist,
		RoleFrequency:         roleFreq,
		MainPathDistHistogram: mainPathDistHist,
		BossDistribution:      bossDist,
	}, nil
}

func enemyDisplayNameByID(id uint32) string {
	if cfg, ok := GetEnemyConfig(id); ok {
		if cfg.DisplayName != "" {
			return cfg.DisplayName
		}
		return cfg.CodeName
	}
	return fmt.Sprintf("Boss#%d", id)
}

func findMainPathNodeIDs(floor *FloorInstance, isFinalMinor bool) []uint32 {
	if floor == nil || len(floor.Nodes) == 0 {
		return []uint32{}
	}
	targetRole := RolePortal
	if isFinalMinor {
		targetRole = RoleBoss
	}
	var endNode *FloorNodeState
	for _, n := range floor.Nodes {
		if n.Role == targetRole {
			endNode = n
			break
		}
	}
	if endNode == nil {
		return []uint32{}
	}

	parent := make(map[uint32]uint32, len(floor.Nodes))
	visited := map[uint32]bool{floor.StartNodeID: true}
	queue := []uint32{floor.StartNodeID}

	for head := 0; head < len(queue); head++ {
		curID := queue[head]
		if curID == endNode.NodeID {
			break
		}
		cur := floor.ByID[curID]
		if cur == nil {
			continue
		}
		for _, dir := range AllDoorDirs {
			nbID, ok := cur.Neighbors[dir]
			if !ok || visited[nbID] {
				continue
			}
			visited[nbID] = true
			parent[nbID] = curID
			queue = append(queue, nbID)
		}
	}
	if !visited[endNode.NodeID] {
		return []uint32{}
	}

	rev := make([]uint32, 0, endNode.DistFromStart+1)
	for cur := endNode.NodeID; cur != 0; cur = parent[cur] {
		rev = append(rev, cur)
		if cur == floor.StartNodeID {
			break
		}
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

func verifyFloorHardConstraints(floor *FloorInstance, isFinalMinor bool, mainPath []uint32) bool {
	if floor == nil || len(floor.Nodes) == 0 {
		return false
	}
	minRooms, maxRooms := normalStageMinRooms, normalStageMaxRooms
	if isFinalMinor {
		minRooms, maxRooms = bossStageMinRooms, bossStageMaxRooms
	}
	if len(floor.Nodes) < minRooms || len(floor.Nodes) > maxRooms {
		return false
	}

	occupied := make(map[gridPos]*FloorNodeState, len(floor.Nodes))
	startCount := 0
	portalCount := 0
	bossCount := 0
	shopCount := 0
	funcCount := 0
	edgeDoubleCount := 0

	for _, n := range floor.Nodes {
		if n.GridX < 0 || n.GridX >= DungeonGridSize || n.GridY < 0 || n.GridY >= DungeonGridSize {
			return false
		}
		pos := gridPos{n.GridX, n.GridY}
		if _, dup := occupied[pos]; dup {
			return false
		}
		occupied[pos] = n

		if _, ok := GetMap(n.MapID); !ok {
			return false
		}

		// 校验门掩码与邻居对称一致
		var expectedMask uint32
		for dir, nbID := range n.Neighbors {
			expectedMask |= dir
			nb, ok := floor.ByID[nbID]
			if !ok {
				return false
			}
			opp := OppositeDoor(dir)
			if nb.Neighbors[opp] != n.NodeID {
				return false
			}
			edgeDoubleCount++
		}
		if n.DoorsMask != expectedMask {
			return false
		}

		switch n.Role {
		case RoleStart:
			startCount++
			if n.GridX != DungeonStartGridX || n.GridY != DungeonStartGridY {
				return false
			}
		case RolePortal:
			portalCount++
		case RoleBoss:
			bossCount++
		case RoleShop:
			shopCount++
			funcCount++
		case RoleOre, RoleSupply:
			funcCount++
		}
	}

	// 无环连通树：总边数 = N - 1 且无 2×2 团块
	if edgeDoubleCount != 2*(len(floor.Nodes)-1) {
		return false
	}
	if has2x2Clump(occupied) {
		return false
	}
	if startCount != 1 {
		return false
	}

	// 校验主干路径存在、起点正确、终点为叶节点、且主干距离 >= 3（含至少 2 个中间节点）
	if len(mainPath) < 4 || mainPath[0] != floor.StartNodeID {
		return false
	}
	endNode := floor.ByID[mainPath[len(mainPath)-1]]
	if endNode == nil || len(endNode.Neighbors) != 1 {
		return false
	}

	// 主干中间节点角色约束
	spineNormal := 0
	spineElite := 0
	for _, id := range mainPath[1 : len(mainPath)-1] {
		n := floor.ByID[id]
		if n == nil {
			return false
		}
		switch n.Role {
		case RoleNormal:
			spineNormal++
		case RoleElite:
			spineElite++
		default:
			return false
		}
	}

	if !isFinalMinor {
		if portalCount != 1 || bossCount != 0 || endNode.Role != RolePortal {
			return false
		}
		if spineNormal < 2 || funcCount < 1 {
			return false
		}
		return true
	}

	if bossCount != 1 || portalCount != 0 || endNode.Role != RoleBoss {
		return false
	}
	if shopCount < 1 || spineElite < 1 || spineNormal+spineElite < 2 {
		return false
	}
	return true
}

func nextRandomBenchmarkSeed() uint64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		if s := binary.LittleEndian.Uint64(b[:]); s != 0 {
			return s
		}
	}
	if ts := uint64(time.Now().UnixNano()); ts != 0 {
		return ts
	}
	return 1
}

func roundFloat(v float64, decimals int) float64 {
	p := math.Pow10(decimals)
	return math.Round(v*p) / p
}
