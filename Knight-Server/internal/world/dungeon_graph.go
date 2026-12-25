package world

import (
	"math/rand/v2"

	knight "knight-server/protogen"
)

// 大关-小关网格地牢默认常量（对齐 玩法内容扩充设计文档 §3.1）。
const (
	DefaultMajorStage       uint32 = 1
	DefaultTotalMajorStages uint32 = 3
	DefaultTotalMinorStages uint32 = 5

	DungeonGridSize   int32 = 5
	DungeonStartGridX int32 = 2
	DungeonStartGridY int32 = 2

	normalStageMinRooms = 5
	normalStageMaxRooms = 7
	bossStageMinRooms   = 6
	bossStageMaxRooms   = 8

	maxFloorGenAttempts = 512
)

// FloorNodeState 单小关内单个网格房间的拓扑元数据与运行时持久化状态（3.2）。
type FloorNodeState struct {
	NodeID        uint32
	GridX         int32
	GridY         int32
	MapID         uint32
	Role          RoomRole
	DoorsMask     uint32
	Neighbors     map[uint32]uint32 // dir(1/2/4/8) -> neighbor NodeID
	DistFromStart int

	// 运行时持久化状态：离开后回溯保留，不重复刷怪
	Visited       bool
	Cleared       bool
	Initialized   bool
	Enemies       []*EnemyEntity
	Pickups       []*PickupEntity
	ShopStands    []*ShopStandEntity
	Destructibles []*DestructibleEntity
	WaveIndex     uint32
	WaveTotal     uint32
	PendingWaves  [][]EnemySpawnSpec
}

// ToProto 转换为协议 FloorNodeMeta。
func (n *FloorNodeState) ToProto() *knight.FloorNodeMeta {
	return &knight.FloorNodeMeta{
		NodeId:    n.NodeID,
		GridX:     n.GridX,
		GridY:     n.GridY,
		MapId:     n.MapID,
		Role:      uint32(n.Role),
		DoorsMask: n.DoorsMask,
		Cleared:   n.Cleared,
		Visited:   n.Visited,
	}
}

// FloorInstance 单个小关（如 1-1 / 1-2 / 1-3）的完整 2D 网格地牢实例。
type FloorInstance struct {
	Seed             uint64
	MajorStage       uint32
	MinorStage       uint32
	TotalMinorStages uint32
	StartNodeID      uint32
	CurrentNodeID    uint32
	Nodes            []*FloorNodeState
	ByID             map[uint32]*FloorNodeState
}

// CurrentNode 返回玩家当前所在的网格节点。
func (f *FloorInstance) CurrentNode() *FloorNodeState {
	if f == nil {
		return nil
	}
	return f.ByID[f.CurrentNodeID]
}

// VisitedCount 返回本小关已访问过的房间数。
func (f *FloorInstance) VisitedCount() uint32 {
	if f == nil {
		return 0
	}
	var count uint32
	for _, n := range f.Nodes {
		if n.Visited {
			count++
		}
	}
	return count
}

// MapIDs 返回本小关所有节点的 map_id 列表（按 NodeID 升序）。
func (f *FloorInstance) MapIDs() []uint32 {
	if f == nil {
		return nil
	}
	out := make([]uint32, 0, len(f.Nodes))
	for _, n := range f.Nodes {
		out = append(out, n.MapID)
	}
	return out
}

// ToProto 转换为协议 FloorLayout 消息。
func (f *FloorInstance) ToProto() *knight.FloorLayout {
	if f == nil {
		return nil
	}
	metas := make([]*knight.FloorNodeMeta, 0, len(f.Nodes))
	for _, n := range f.Nodes {
		metas = append(metas, n.ToProto())
	}
	return &knight.FloorLayout{
		MajorStage:       f.MajorStage,
		MinorStage:       f.MinorStage,
		TotalMinorStages: f.TotalMinorStages,
		CurrentNodeId:    f.CurrentNodeID,
		Nodes:            metas,
	}
}

// mixFloorSeed 将 (seed, majorStage, minorStage, attempt) 确定性混合为独立 128-bit PCG 种子。
func mixFloorSeed(seed uint64, majorStage, minorStage, attempt uint32) (uint64, uint64) {
	s1 := seed ^ (uint64(majorStage) * 0x9e3779b97f4a7c15) ^ (uint64(minorStage) * 0xbf58476d1ce4e5b9)
	s2 := (seed ^ 0x94d049bb133111eb) + uint64(attempt)*0x517cc1b727220a95 + uint64(majorStage)<<32 + uint64(minorStage)
	// SplitMix64 混淆，确保相邻种子与重试序号完全去相关
	s1 = splitMix64(s1 + uint64(attempt))
	s2 = splitMix64(s2 ^ (s1 >> 17))
	return s1, s2
}

func splitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

type gridPos struct {
	x int32
	y int32
}

type expandCandidate struct {
	parentIdx int
	dir       uint32
	pos       gridPos
}

// GenerateFloorGraph 基于 (seed, majorStage, minorStage, totalMinorStages) 确定性构建满足 3.1 全部强约束的 2D 网格小关。
func GenerateFloorGraph(seed uint64, majorStage, minorStage, totalMinorStages uint32) *FloorInstance {
	if majorStage == 0 {
		majorStage = DefaultMajorStage
	}
	if totalMinorStages == 0 {
		totalMinorStages = DefaultTotalMinorStages
	}
	if minorStage == 0 {
		minorStage = 1
	}
	if minorStage > totalMinorStages {
		minorStage = totalMinorStages
	}
	isFinalMinor := minorStage == totalMinorStages

	for attempt := uint32(0); attempt < maxFloorGenAttempts; attempt++ {
		s1, s2 := mixFloorSeed(seed, majorStage, minorStage, attempt)
		rng := rand.New(rand.NewPCG(s1, s2))
		if floor := tryBuildFloorGraph(rng, seed, majorStage, minorStage, totalMinorStages, isFinalMinor); floor != nil {
			return floor
		}
	}

	// 理论兜底：若极罕见全部重试耗尽，按确定性模板构造必满足所有约束的合法拓扑
	s1, s2 := mixFloorSeed(seed, majorStage, minorStage, maxFloorGenAttempts)
	rng := rand.New(rand.NewPCG(s1, s2))
	return buildFallbackFloorGraph(rng, seed, majorStage, minorStage, totalMinorStages, isFinalMinor)
}

func tryBuildFloorGraph(rng *rand.Rand, seed uint64, majorStage, minorStage, totalMinorStages uint32, isFinalMinor bool) *FloorInstance {
	minRooms, maxRooms := normalStageMinRooms, normalStageMaxRooms
	if isFinalMinor {
		minRooms, maxRooms = bossStageMinRooms, bossStageMaxRooms
	}
	targetRooms := minRooms + rng.IntN(maxRooms-minRooms+1)

	// 步骤 1：以 (2, 2) 为根在 5×5 网格上生长无环连通树
	nodes := make([]*FloorNodeState, 0, targetRooms)
	occupied := make(map[gridPos]*FloorNodeState, targetRooms)

	startNode := &FloorNodeState{
		NodeID:    1,
		GridX:     DungeonStartGridX,
		GridY:     DungeonStartGridY,
		Neighbors: make(map[uint32]uint32, 4),
		Visited:   true,
	}
	nodes = append(nodes, startNode)
	occupied[gridPos{DungeonStartGridX, DungeonStartGridY}] = startNode

	for len(nodes) < targetRooms {
		candidates := collectExpansionCandidates(nodes, occupied)
		if len(candidates) == 0 {
			return nil
		}
		pick := candidates[rng.IntN(len(candidates))]
		parent := nodes[pick.parentIdx]
		child := &FloorNodeState{
			NodeID:    uint32(len(nodes) + 1),
			GridX:     pick.pos.x,
			GridY:     pick.pos.y,
			Neighbors: make(map[uint32]uint32, 4),
		}
		opp := OppositeDoor(pick.dir)
		parent.Neighbors[pick.dir] = child.NodeID
		parent.DoorsMask |= pick.dir
		child.Neighbors[opp] = parent.NodeID
		child.DoorsMask |= opp

		nodes = append(nodes, child)
		occupied[pick.pos] = child
	}

	// 防退化检查 1：禁止 2×2 团块
	if has2x2Clump(occupied) {
		return nil
	}

	// 步骤 2：以 Start 为源点 BFS 测距，锚定最远叶节点
	byID := make(map[uint32]*FloorNodeState, len(nodes))
	for _, n := range nodes {
		byID[n.NodeID] = n
	}
	parentOf := make(map[uint32]uint32, len(nodes))
	queue := []uint32{startNode.NodeID}
	visited := map[uint32]bool{startNode.NodeID: true}
	startNode.DistFromStart = 0

	for head := 0; head < len(queue); head++ {
		curID := queue[head]
		cur := byID[curID]
		for _, dir := range AllDoorDirs {
			nbID, ok := cur.Neighbors[dir]
			if !ok || visited[nbID] {
				continue
			}
			visited[nbID] = true
			parentOf[nbID] = curID
			byID[nbID].DistFromStart = cur.DistFromStart + 1
			queue = append(queue, nbID)
		}
	}
	if len(visited) != len(nodes) {
		return nil
	}

	// 防退化检查 2：至少 2 个非起点叶节点，且最远叶节点距离 >= 3（保证主干中间 >= 2 个战斗房）
	var nonStartLeaves []*FloorNodeState
	maxDist := 0
	for _, n := range nodes {
		if n.NodeID == startNode.NodeID {
			continue
		}
		if len(n.Neighbors) == 1 {
			nonStartLeaves = append(nonStartLeaves, n)
			if n.DistFromStart > maxDist {
				maxDist = n.DistFromStart
			}
		}
	}
	if len(nonStartLeaves) < 2 || maxDist < 3 {
		return nil
	}

	// 选择最远叶节点作为终点房（多并列时确定性随机挑一）
	var farthestLeaves []*FloorNodeState
	for _, leaf := range nonStartLeaves {
		if leaf.DistFromStart == maxDist {
			farthestLeaves = append(farthestLeaves, leaf)
		}
	}
	endNode := farthestLeaves[rng.IntN(len(farthestLeaves))]

	// 记录 Start → End 主干中间节点（不含 Start 与 End）
	onSpine := make(map[uint32]bool, maxDist+1)
	onSpine[startNode.NodeID] = true
	onSpine[endNode.NodeID] = true
	var spineInterior []*FloorNodeState
	for cur := parentOf[endNode.NodeID]; cur != 0 && cur != startNode.NodeID; cur = parentOf[cur] {
		onSpine[cur] = true
		spineInterior = append(spineInterior, byID[cur])
	}
	if len(spineInterior) < 2 {
		return nil
	}

	var branchLeaves []*FloorNodeState
	for _, leaf := range nonStartLeaves {
		if leaf.NodeID != endNode.NodeID {
			branchLeaves = append(branchLeaves, leaf)
		}
	}
	if len(branchLeaves) < 1 {
		return nil
	}

	var branchInterior []*FloorNodeState
	for _, n := range nodes {
		if onSpine[n.NodeID] || len(n.Neighbors) == 1 {
			continue
		}
		branchInterior = append(branchInterior, n)
	}

	// 步骤 3：强约束角色分配
	assignFloorRoles(rng, startNode, endNode, spineInterior, branchLeaves, branchInterior, isFinalMinor)

	// 步骤 4：模板映射（同小关内同类型战斗房优先不重复；Boss 房与当前大关 Boss 原型精准匹配）
	assignFloorTemplatesForSeed(rng, seed, majorStage, nodes)

	return &FloorInstance{
		Seed:             seed,
		MajorStage:       majorStage,
		MinorStage:       minorStage,
		TotalMinorStages: totalMinorStages,
		StartNodeID:      startNode.NodeID,
		CurrentNodeID:    startNode.NodeID,
		Nodes:            nodes,
		ByID:             byID,
	}
}

func collectExpansionCandidates(nodes []*FloorNodeState, occupied map[gridPos]*FloorNodeState) []expandCandidate {
	var out []expandCandidate
	for idx, n := range nodes {
		for _, dir := range AllDoorDirs {
			dx, dy := DoorDelta(dir)
			nx, ny := n.GridX+dx, n.GridY+dy
			if nx < 0 || nx >= DungeonGridSize || ny < 0 || ny >= DungeonGridSize {
				continue
			}
			pos := gridPos{nx, ny}
			if _, exists := occupied[pos]; exists {
				continue
			}
			// 目标空位在网格上仅与当前父节点相邻：天然杜绝环路、杜绝 2×2 团块、且所有网格相邻房必有门连通
			if countOccupiedNeighbors(pos, occupied) != 1 {
				continue
			}
			out = append(out, expandCandidate{
				parentIdx: idx,
				dir:       dir,
				pos:       pos,
			})
		}
	}
	return out
}

func countOccupiedNeighbors(pos gridPos, occupied map[gridPos]*FloorNodeState) int {
	n := 0
	for _, dir := range AllDoorDirs {
		dx, dy := DoorDelta(dir)
		if _, ok := occupied[gridPos{pos.x + dx, pos.y + dy}]; ok {
			n++
		}
	}
	return n
}

func has2x2Clump(occupied map[gridPos]*FloorNodeState) bool {
	for x := int32(0); x < DungeonGridSize-1; x++ {
		for y := int32(0); y < DungeonGridSize-1; y++ {
			if _, a := occupied[gridPos{x, y}]; !a {
				continue
			}
			if _, b := occupied[gridPos{x + 1, y}]; !b {
				continue
			}
			if _, c := occupied[gridPos{x, y + 1}]; !c {
				continue
			}
			if _, d := occupied[gridPos{x + 1, y + 1}]; d {
				return true
			}
		}
	}
	return false
}

func assignFloorRoles(
	rng *rand.Rand,
	startNode *FloorNodeState,
	endNode *FloorNodeState,
	spineInterior []*FloorNodeState,
	branchLeaves []*FloorNodeState,
	branchInterior []*FloorNodeState,
	isFinalMinor bool,
) {
	startNode.Role = RoleStart

	// 打乱副本顺序以便随机分配（不改变原拓扑结构）
	spine := append([]*FloorNodeState(nil), spineInterior...)
	shuffleSlice(rng, spine)
	leaves := append([]*FloorNodeState(nil), branchLeaves...)
	shuffleSlice(rng, leaves)
	extras := append([]*FloorNodeState(nil), branchInterior...)
	shuffleSlice(rng, extras)

	if !isFinalMinor {
		// 普通小关（1-1、1-2）：
		// 硬约束：1×Start、1×Portal(最远叶)、>=2×Normal(主干)、>=1×非战斗功能房(分支叶)
		endNode.Role = RolePortal

		for i, n := range spine {
			if i < 2 {
				n.Role = RoleNormal
			} else if rng.IntN(100) < 35 {
				n.Role = RoleElite
			} else {
				n.Role = RoleNormal
			}
		}

		funcPool := []RoomRole{RoleShop, RoleOre, RoleSupply}
		shuffleSlice(rng, funcPool)
		for i, n := range leaves {
			if i < len(funcPool) {
				n.Role = funcPool[i]
			} else {
				n.Role = funcPool[rng.IntN(len(funcPool))]
			}
		}

		for _, n := range extras {
			if rng.IntN(100) < 30 {
				n.Role = RoleElite
			} else {
				n.Role = RoleNormal
			}
		}
		return
	}

	// 大关末小关（1-3 Boss 关）：
	// 硬约束：1×Start、1×Boss(最远叶)、1×Shop(分支叶)、主干 >=2×战斗房且含 >=1×Elite
	endNode.Role = RoleBoss

	spine[0].Role = RoleElite
	spine[1].Role = RoleNormal
	for i := 2; i < len(spine); i++ {
		if rng.IntN(100) < 25 {
			spine[i].Role = RoleElite
		} else {
			spine[i].Role = RoleNormal
		}
	}

	leaves[0].Role = RoleShop
	secondaryFunc := []RoomRole{RoleOre, RoleSupply}
	shuffleSlice(rng, secondaryFunc)
	for i := 1; i < len(leaves); i++ {
		if i-1 < len(secondaryFunc) {
			leaves[i].Role = secondaryFunc[i-1]
		} else {
			leaves[i].Role = RoleNormal
		}
	}

	for _, n := range extras {
		if rng.IntN(100) < 25 {
			n.Role = RoleElite
		} else {
			n.Role = RoleNormal
		}
	}
}

func assignFloorTemplates(rng *rand.Rand, nodes []*FloorNodeState) {
	assignFloorTemplatesForSeed(rng, 0, DefaultMajorStage, nodes)
}

func assignFloorTemplatesForSeed(rng *rand.Rand, seed uint64, majorStage uint32, nodes []*FloorNodeState) {
	pools := make(map[RoomRole][]uint32, int(RolePortal)+1)
	cursors := make(map[RoomRole]int, int(RolePortal)+1)
	for role := RoleStart; role <= RolePortal; role++ {
		pool := MapIDsByRole(role)
		if len(pool) > 1 {
			shuffleSlice(rng, pool)
		}
		pools[role] = pool
	}

	for _, n := range nodes {
		if n.Role == RoleBoss {
			bossMapID := BossMapIDForBoss(SelectBossConfigIDForStage(seed, majorStage))
			if m, ok := builtinMaps[bossMapID]; ok && m.Role == RoleBoss {
				n.MapID = bossMapID
				continue
			}
		}
		pool := pools[n.Role]
		if len(pool) == 0 {
			if starts := pools[RoleStart]; len(starts) > 0 {
				n.MapID = starts[0]
			} else {
				n.MapID = Map1ID
			}
			continue
		}
		cur := cursors[n.Role]
		if cur >= len(pool) {
			if len(pool) > 1 {
				shuffleSlice(rng, pool)
			}
			cur = 0
		}
		n.MapID = pool[cur]
		cursors[n.Role] = cur + 1
	}
}

func buildFallbackFloorGraph(rng *rand.Rand, seed uint64, majorStage, minorStage, totalMinorStages uint32, isFinalMinor bool) *FloorInstance {
	// 确定性兜底拓扑（6 节点无环树，无 2×2，3 个非起点叶，最远距 3）：
	// Start(2,2) -> E(3,2) -> E(4,2) -> N(4,3)[End]
	//            -> W(1,2)[BranchLeaf1]
	//            -> S(2,1)[BranchLeaf2]
	coords := []gridPos{
		{2, 2}, // 1: Start
		{3, 2}, // 2: Spine 1
		{4, 2}, // 3: Spine 2
		{4, 3}, // 4: End (dist=3)
		{1, 2}, // 5: Branch leaf 1
		{2, 1}, // 6: Branch leaf 2
	}
	edges := [][3]int{
		{0, 1, int(DoorEast)},
		{1, 2, int(DoorEast)},
		{2, 3, int(DoorNorth)},
		{0, 4, int(DoorWest)},
		{0, 5, int(DoorSouth)},
	}
	nodes := make([]*FloorNodeState, len(coords))
	byID := make(map[uint32]*FloorNodeState, len(coords))
	for i, c := range coords {
		n := &FloorNodeState{
			NodeID:    uint32(i + 1),
			GridX:     c.x,
			GridY:     c.y,
			Neighbors: make(map[uint32]uint32, 4),
		}
		if i == 0 {
			n.Visited = true
		}
		nodes[i] = n
		byID[n.NodeID] = n
	}
	for _, e := range edges {
		a, b, dir := nodes[e[0]], nodes[e[1]], uint32(e[2])
		opp := OppositeDoor(dir)
		a.Neighbors[dir] = b.NodeID
		a.DoorsMask |= dir
		b.Neighbors[opp] = a.NodeID
		b.DoorsMask |= opp
	}
	nodes[0].DistFromStart = 0
	nodes[1].DistFromStart = 1
	nodes[2].DistFromStart = 2
	nodes[3].DistFromStart = 3
	nodes[4].DistFromStart = 1
	nodes[5].DistFromStart = 1

	assignFloorRoles(rng, nodes[0], nodes[3], []*FloorNodeState{nodes[1], nodes[2]}, []*FloorNodeState{nodes[4], nodes[5]}, nil, isFinalMinor)
	assignFloorTemplatesForSeed(rng, seed, majorStage, nodes)
	return &FloorInstance{
		Seed:             seed,
		MajorStage:       majorStage,
		MinorStage:       minorStage,
		TotalMinorStages: totalMinorStages,
		StartNodeID:      1,
		CurrentNodeID:    1,
		Nodes:            nodes,
		ByID:             byID,
	}
}

func shuffleSlice[T any](rng *rand.Rand, s []T) {
	for i := len(s) - 1; i > 0; i-- {
		j := rng.IntN(i + 1)
		s[i], s[j] = s[j], s[i]
	}
}
