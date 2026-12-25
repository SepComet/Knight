package world

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"knight-server/internal/event"
	"knight-server/internal/tick"

	knight "knight-server/protogen"
)

// TestAllMapsLayoutValid 验证内嵌 room_layouts.json 全部房间：数量/尺寸/角色齐全、门洞随房间尺寸居中、
// solid 网格与 walls/blockers 一致、外圈在全部挡板生效时闭合、五组出生点与全部点位不卡墙且不落入触发区。
func TestAllMapsLayoutValid(t *testing.T) {
	if LayoutHash() == "" {
		t.Fatal("embedded layout_hash is empty")
	}
	ids := AllMapIDs()
	if len(ids) < minRoomLayoutCount {
		t.Fatalf("AllMapIDs len = %d, want >= %d", len(ids), minRoomLayoutCount)
	}
	for i, id := range ids {
		if id != uint32(i+1) {
			t.Fatalf("AllMapIDs[%d] = %d, want %d", i, id, i+1)
		}
	}
	entryDirs := []uint32{DoorNone, DoorNorth, DoorSouth, DoorEast, DoorWest}
	inAny := func(p Vec2, rects []Rect) bool {
		for _, r := range rects {
			if p.X > r.MinX && p.X < r.MaxX && p.Y > r.MinY && p.Y < r.MaxY {
				return true
			}
		}
		return false
	}

	for _, id := range ids {
		m, ok := GetMap(id)
		if !ok {
			t.Fatalf("map %d missing", id)
		}
		W, H := int(m.Width), int(m.Height)
		if W < minRoomWidth || H < minRoomHeight || W%2 != 0 || H%2 != 0 {
			t.Fatalf("map %d size = %dx%d, want even >= %dx%d", id, W, H, minRoomWidth, minRoomHeight)
		}

		// 1. 门洞随尺寸居中：N/S 占 x∈[W/2-1, W/2+1)，E/W 占 y∈[H/2-1, H/2+1)，贯通到房间边界；静态墙不得侵入触发区。
		nsMin, nsMax := m.Width/2-1, m.Width/2+1
		ewMin, ewMax := m.Height/2-1, m.Height/2+1
		for _, dir := range AllDoorDirs {
			d, ok := m.Doors[dir]
			if !ok {
				t.Fatalf("map %d door %d missing", id, dir)
			}
			tr := d.Trigger
			switch dir {
			case DoorNorth:
				if tr.MinX != nsMin || tr.MaxX != nsMax || tr.MaxY != m.Height {
					t.Fatalf("map %d N trigger %+v, want x∈[%.0f,%.0f) touching top", id, tr, nsMin, nsMax)
				}
			case DoorSouth:
				if tr.MinX != nsMin || tr.MaxX != nsMax || tr.MinY != 0 {
					t.Fatalf("map %d S trigger %+v, want x∈[%.0f,%.0f) touching bottom", id, tr, nsMin, nsMax)
				}
			case DoorEast:
				if tr.MinY != ewMin || tr.MaxY != ewMax || tr.MaxX != m.Width {
					t.Fatalf("map %d E trigger %+v, want y∈[%.0f,%.0f) touching right", id, tr, ewMin, ewMax)
				}
			case DoorWest:
				if tr.MinY != ewMin || tr.MaxY != ewMax || tr.MinX != 0 {
					t.Fatalf("map %d W trigger %+v, want y∈[%.0f,%.0f) touching left", id, tr, ewMin, ewMax)
				}
			}
			for wi, w := range m.Walls {
				if rectsOverlapStrict(tr, w) {
					t.Fatalf("map %d static wall[%d] %+v overlaps door %d trigger %+v", id, wi, w, dir, tr)
				}
			}
		}

		// 2. solid 网格与 walls / blockers 一致（采样格中心）。
		closed := m.ClosedGeom().Walls
		for k, row := range m.Solid {
			y := H - 1 - k
			for x := 0; x < W; x++ {
				c := Vec2{X: float32(x) + 0.5, Y: float32(y) + 0.5}
				switch ch := row[x]; ch {
				case '#':
					if !inAny(c, m.Walls) {
						t.Fatalf("map %d solid '#' cell (%d,%d) not covered by walls", id, x, y)
					}
				case '.':
					if inAny(c, closed) {
						t.Fatalf("map %d floor cell (%d,%d) covered by wall/blocker", id, x, y)
					}
				case 'N', 'S', 'E', 'W':
					dir := map[byte]uint32{'N': DoorNorth, 'S': DoorSouth, 'E': DoorEast, 'W': DoorWest}[ch]
					if inAny(c, m.Walls) || !inAny(c, m.Doors[dir].Blockers) {
						t.Fatalf("map %d door cell %c (%d,%d) must be blocker-only", id, ch, x, y)
					}
				default:
					t.Fatalf("map %d unknown solid char %q", id, ch)
				}
			}
		}

		// 3. 外圈闭合：全部挡板生效时，边界每一格都被墙覆盖。
		for x := 0; x < W; x++ {
			for _, y := range []int{0, H - 1} {
				if !inAny(Vec2{X: float32(x) + 0.5, Y: float32(y) + 0.5}, closed) {
					t.Fatalf("map %d boundary cell (%d,%d) open with all doors closed", id, x, y)
				}
			}
		}
		for y := 0; y < H; y++ {
			for _, x := range []int{0, W - 1} {
				if !inAny(Vec2{X: float32(x) + 0.5, Y: float32(y) + 0.5}, closed) {
					t.Fatalf("map %d boundary cell (%d,%d) open with all doors closed", id, x, y)
				}
			}
		}

		// 4. 五组出生点各 4 个，不卡墙，且不落入任何门触发区 / 传送门区。
		geom := m.ClosedGeom()
		for _, ed := range entryDirs {
			spawns := m.EntrySpawnsFor(ed)
			if len(spawns) != 4 {
				t.Fatalf("map %d entry_dir=%d spawns len=%d, want 4", id, ed, len(spawns))
			}
			for si, sp := range spawns {
				if circleHitsAnyWall(sp, DefaultPlayerRadius, geom) {
					t.Fatalf("map %d (%s) entry_dir=%d spawn[%d] %+v hits wall", id, m.Name, ed, si, sp)
				}
				for _, dir := range AllDoorDirs {
					if zone, _ := m.DoorTrigger(dir); pointInRect(sp, zone) {
						t.Fatalf("map %d entry_dir=%d spawn[%d] %+v inside door %d trigger %+v", id, ed, si, sp, dir, zone)
					}
				}
				if m.PortalZone != nil && pointInRect(sp, *m.PortalZone) {
					t.Fatalf("map %d entry_dir=%d spawn[%d] %+v inside portal zone", id, ed, si, sp)
				}
			}
		}

		// 5. 怪物 / 道具 / 展台 / 矿石点位不卡墙。
		for i, e := range m.EnemySpawns {
			if circleHitsAnyWall(e.Pos, DefaultPlayerRadius, geom) {
				t.Fatalf("map %d enemy[%d] %+v hits wall", id, i, e.Pos)
			}
		}
		for i, p := range m.PickupSpawns {
			if circleHitsAnyWall(p.Pos, globalCfg.PickupPlacementRadius, geom) {
				t.Fatalf("map %d pickup[%d] %+v hits wall", id, i, p.Pos)
			}
		}
		for i, pos := range m.ShopStands {
			if circleHitsAnyWall(pos, globalCfg.PickupPlacementRadius, geom) {
				t.Fatalf("map %d shop stand[%d] %+v hits wall", id, i, pos)
			}
		}
		for i, o := range m.OreSpawns {
			if circleHitsAnyWall(o.Pos, DefaultOreRadius, geom) {
				t.Fatalf("map %d ore[%d] %+v hits wall", id, i, o.Pos)
			}
		}
		if m.PortalZone != nil {
			for wi, w := range m.Walls {
				if rectsOverlapStrict(*m.PortalZone, w) {
					t.Fatalf("map %d wall[%d] %+v overlaps portal zone", id, wi, w)
				}
			}
		}
	}

	// 6. 全部 8 种角色均有至少 1 套模板，关键角色房点位来自布局。
	for role := RoleStart; role <= RolePortal; role++ {
		if len(MapIDsByRole(role)) == 0 {
			t.Fatalf("role %d has no templates", role)
		}
	}
	for _, sid := range MapIDsByRole(RoleShop) {
		if shop, _ := GetMap(sid); len(shop.ShopStands) != 3 {
			t.Fatalf("shop map %d stands = %d, want 3", sid, len(shop.ShopStands))
		}
	}
	for _, oid := range MapIDsByRole(RoleOre) {
		if ore, _ := GetMap(oid); len(ore.OreSpawns) == 0 {
			t.Fatalf("ore map %d has no ores", oid)
		}
	}
	for _, pid := range MapIDsByRole(RolePortal) {
		if portal, _ := GetMap(pid); portal.PortalZone == nil {
			t.Fatalf("portal map %d has no portal zone", pid)
		}
	}
}

func rectsOverlapStrict(a, b Rect) bool {
	return a.MinX < b.MaxX && a.MaxX > b.MinX && a.MinY < b.MaxY && a.MaxY > b.MinY
}

// TestFloorGraphConstraints1000Seeds 对 1000 个随机种子 × 3 小关（1-1、1-2、1-3）进行统计与强约束校验（3.1）。
func TestFloorGraphConstraints1000Seeds(t *testing.T) {
	const numSeeds = 1000
	normalCountDist := make(map[int]int)
	bossCountDist := make(map[int]int)
	topoSignatures := make(map[string]struct{})

	// 1. 同种子确定性复现
	g1 := GenerateFloorGraph(20261205, 1, 3, 3)
	g2 := GenerateFloorGraph(20261205, 1, 3, 3)
	if floorSignature(g1) != floorSignature(g2) {
		t.Fatalf("non-deterministic floor graph:\nA=%s\nB=%s", floorSignature(g1), floorSignature(g2))
	}

	// 2. 1000 种子 × 3 小关全量强约束检查
	for i := uint64(1); i <= numSeeds; i++ {
		seed := i*0x9e3779b97f4a7c15 + 17
		for minor := uint32(1); minor <= 3; minor++ {
			f := GenerateFloorGraph(seed, 1, minor, 3)
			isBossStage := minor == 3

			// 房间数范围
			n := len(f.Nodes)
			if isBossStage {
				if n < 6 || n > 8 {
					t.Fatalf("seed=%d 1-3 rooms=%d, want [6,8]", seed, n)
				}
				bossCountDist[n]++
			} else {
				if n < 5 || n > 7 {
					t.Fatalf("seed=%d 1-%d rooms=%d, want [5,7]", seed, minor, n)
				}
				normalCountDist[n]++
			}
			if minor == 1 {
				topoSignatures[floorSignature(f)] = struct{}{}
			}

			// 起点固定 (2, 2)，RoleStart，MapID 属于 RoleStart 模板池
			start := f.ByID[f.StartNodeID]
			if start == nil || start.GridX != 2 || start.GridY != 2 || start.Role != RoleStart || !slices.Contains(MapIDsByRole(RoleStart), start.MapID) {
				t.Fatalf("seed=%d 1-%d invalid start node: %+v", seed, minor, start)
			}

			// 网格范围、坐标唯一、无 2×2 团块、双向门对称且无环连通树
			occupied := make(map[gridPos]*FloorNodeState, n)
			edgeDoubleCount := 0
			for _, node := range f.Nodes {
				if node.GridX < 0 || node.GridX >= DungeonGridSize || node.GridY < 0 || node.GridY >= DungeonGridSize {
					t.Fatalf("seed=%d 1-%d node %d out of 5x5 grid: (%d,%d)", seed, minor, node.NodeID, node.GridX, node.GridY)
				}
				p := gridPos{node.GridX, node.GridY}
				if _, dup := occupied[p]; dup {
					t.Fatalf("seed=%d 1-%d duplicate grid pos %+v", seed, minor, p)
				}
				occupied[p] = node

				var expectedMask uint32
				for dir, nbID := range node.Neighbors {
					nb := f.ByID[nbID]
					if nb == nil {
						t.Fatalf("seed=%d 1-%d missing neighbor %d", seed, minor, nbID)
					}
					dx, dy := DoorDelta(dir)
					if nb.GridX != node.GridX+dx || nb.GridY != node.GridY+dy {
						t.Fatalf("seed=%d 1-%d dir=%d delta mismatch: (%d,%d) -> (%d,%d)", seed, minor, dir, node.GridX, node.GridY, nb.GridX, nb.GridY)
					}
					opp := OppositeDoor(dir)
					if nb.Neighbors[opp] != node.NodeID {
						t.Fatalf("seed=%d 1-%d asymmetric door %d<->%d", seed, minor, node.NodeID, nbID)
					}
					expectedMask |= dir
					edgeDoubleCount++
				}
				if node.DoorsMask != expectedMask {
					t.Fatalf("seed=%d 1-%d node %d doors_mask=%d want %d", seed, minor, node.NodeID, node.DoorsMask, expectedMask)
				}
			}
			if edgeDoubleCount != 2*(n-1) {
				t.Fatalf("seed=%d 1-%d not a tree: edges=%d, want %d", seed, minor, edgeDoubleCount/2, n-1)
			}
			if has2x2Clump(occupied) {
				t.Fatalf("seed=%d 1-%d contains forbidden 2x2 clump", seed, minor)
			}

			// BFS 连通性、叶节点数、最远距离与主干路径
			parentOf := make(map[uint32]uint32, n)
			distOf := map[uint32]int{start.NodeID: 0}
			q := []uint32{start.NodeID}
			for h := 0; h < len(q); h++ {
				cur := f.ByID[q[h]]
				for _, dir := range AllDoorDirs {
					nbID, ok := cur.Neighbors[dir]
					if !ok {
						continue
					}
					if _, seen := distOf[nbID]; !seen {
						distOf[nbID] = distOf[cur.NodeID] + 1
						parentOf[nbID] = cur.NodeID
						q = append(q, nbID)
					}
				}
			}
			if len(distOf) != n {
				t.Fatalf("seed=%d 1-%d disconnected graph: visited=%d/%d", seed, minor, len(distOf), n)
			}

			var nonStartLeaves []*FloorNodeState
			var endNode *FloorNodeState
			maxLeafDist := 0
			roleCounts := make(map[RoomRole]int)
			normalMaps := make(map[uint32]int)

			for _, node := range f.Nodes {
				roleCounts[node.Role]++
				if node.Role == RoleNormal {
					normalMaps[node.MapID]++
				}
				if node.NodeID != start.NodeID && len(node.Neighbors) == 1 {
					nonStartLeaves = append(nonStartLeaves, node)
					if distOf[node.NodeID] > maxLeafDist {
						maxLeafDist = distOf[node.NodeID]
					}
				}
				if (!isBossStage && node.Role == RolePortal) || (isBossStage && node.Role == RoleBoss) {
					endNode = node
				}
			}

			if len(nonStartLeaves) < 2 {
				t.Fatalf("seed=%d 1-%d non-start leaves=%d < 2", seed, minor, len(nonStartLeaves))
			}
			if maxLeafDist < 3 {
				t.Fatalf("seed=%d 1-%d maxLeafDist=%d < 3", seed, minor, maxLeafDist)
			}
			if endNode == nil || len(endNode.Neighbors) != 1 || distOf[endNode.NodeID] != maxLeafDist {
				t.Fatalf("seed=%d 1-%d end node must be a farthest leaf (maxDist=%d), got %+v dist=%d", seed, minor, maxLeafDist, endNode, distOf[endNode.NodeID])
			}
			if roleCounts[RoleStart] != 1 {
				t.Fatalf("seed=%d 1-%d RoleStart count=%d, want 1", seed, minor, roleCounts[RoleStart])
			}

			// 检查主干中间节点角色
			var spineNormal, spineElite, spineCombat int
			for cur := parentOf[endNode.NodeID]; cur != 0 && cur != start.NodeID; cur = parentOf[cur] {
				r := f.ByID[cur].Role
				if r == RoleNormal {
					spineNormal++
					spineCombat++
				} else if r == RoleElite {
					spineElite++
					spineCombat++
				}
			}

			// 检查分支叶节点角色
			var branchFuncCount, branchShopCount int
			for _, leaf := range nonStartLeaves {
				if leaf.NodeID == endNode.NodeID {
					continue
				}
				switch leaf.Role {
				case RoleShop:
					branchShopCount++
					branchFuncCount++
				case RoleOre, RoleSupply:
					branchFuncCount++
				}
			}

			if !isBossStage {
				if roleCounts[RolePortal] != 1 {
					t.Fatalf("seed=%d 1-%d RolePortal count=%d, want 1", seed, minor, roleCounts[RolePortal])
				}
				if spineNormal < 2 {
					t.Fatalf("seed=%d 1-%d spine normal combat rooms=%d < 2", seed, minor, spineNormal)
				}
				if branchFuncCount < 1 {
					t.Fatalf("seed=%d 1-%d branch functional rooms=%d < 1", seed, minor, branchFuncCount)
				}
			} else {
				if roleCounts[RoleBoss] != 1 {
					t.Fatalf("seed=%d 1-3 RoleBoss count=%d, want 1", seed, roleCounts[RoleBoss])
				}
				if branchShopCount < 1 {
					t.Fatalf("seed=%d 1-3 mandatory branch-leaf RoleShop missing", seed)
				}
				if spineCombat < 2 || spineElite < 1 {
					t.Fatalf("seed=%d 1-3 spine combat=%d (want>=2), elite=%d (want>=1)", seed, spineCombat, spineElite)
				}
			}

			// 同小关内普通战斗房 <= 模板池大小 时模板不重复
			if roleCounts[RoleNormal] <= len(MapIDsByRole(RoleNormal)) {
				for mid, cnt := range normalMaps {
					if cnt > 1 {
						t.Fatalf("seed=%d 1-%d duplicate normal map_id=%d (%d times)", seed, minor, mid, cnt)
					}
				}
			}
		}
	}

	// 验证随机规模分布与拓扑多样性
	for _, k := range []int{5, 6, 7} {
		if normalCountDist[k] == 0 {
			t.Fatalf("normal stage room count %d never occurred across %d seeds: %v", k, numSeeds, normalCountDist)
		}
	}
	for _, k := range []int{6, 7, 8} {
		if bossCountDist[k] == 0 {
			t.Fatalf("boss stage room count %d never occurred across %d seeds: %v", k, numSeeds, bossCountDist)
		}
	}
	if len(topoSignatures) < 200 {
		t.Fatalf("expected high topology diversity, got only %d distinct layouts in 1000 seeds", len(topoSignatures))
	}
}

func floorSignature(f *FloorInstance) string {
	out := fmt.Sprintf("%d-%d/%d:", f.MajorStage, f.MinorStage, f.TotalMinorStages)
	for _, n := range f.Nodes {
		out += fmt.Sprintf("[%d:(%d,%d)m%dr%dd%d]", n.NodeID, n.GridX, n.GridY, n.MapID, n.Role, n.DoorsMask)
	}
	return out
}

// TestGridBacktrackingPersistenceAndStageProgression 端到端验证 3.2：
//   - 四向动态门切房、反方向出生点、transition_seq 防错配
//   - 战斗房清怪后回溯不刷怪、残留掉落保留、roomsCleared 不重复计数
//   - RolePortal 中央传送门推进 1-1 → 1-2 → 1-3，并在 1-3 Boss 房击杀 Boss 触发 Victory
func TestGridBacktrackingPersistenceAndStageProgression(t *testing.T) {
	bus := event.NewBus()
	sender := newFakeSender()
	rec := &fakeMatchRecorder{}
	runner, err := tick.NewRunner(tick.Config{Rate: 30})
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}
	endedCh := make(chan event.GameEndedArgs, 1)
	event.Subscribe(bus, event.GameEnded, func(args event.GameEndedArgs) {
		endedCh <- args
	})

	mgr := NewManager(Config{
		TickRate:         30,
		SnapshotRate:     15,
		TotalMajorStages: 1,
		TotalMinorStages: 3,
		Recorder:         rec,
	}, runner, sender, nil, bus)

	const seed uint64 = 424242
	event.Publish(bus, event.GameStarted, event.GameStartedArgs{
		RoomID:     801,
		Seed:       seed,
		PlayerUIDs: []uint64{101},
	})

	// 1. 开局即收到 1-1 的 FloorLayout 与 RoomTransition(seq=1, node=1)
	initMsgs := sender.drain(101)
	var initLayout *knight.FloorLayout
	var initRT *knight.RoomTransition
	for _, m := range initMsgs {
		if fl := m.GetFloorLayout(); fl != nil {
			initLayout = fl
		}
		if rt := m.GetRoomTransition(); rt != nil {
			initRT = rt
		}
	}
	if initLayout == nil || initLayout.MajorStage != 1 || initLayout.MinorStage != 1 || initLayout.TotalMinorStages != 3 || initLayout.CurrentNodeId != 1 {
		t.Fatalf("unexpected initial FloorLayout: %+v", initLayout)
	}
	if initRT == nil || initRT.NodeId != 1 || initRT.TransitionSeq != 1 || initRT.MajorStage != 1 || initRT.MinorStage != 1 || initRT.RoomRole != uint32(RoleStart) {
		t.Fatalf("unexpected initial RoomTransition: %+v", initRT)
	}

	// 错误的 transition_seq 应被忽略，正确的 transition_seq 才激活
	room := mgr.roomForUID(101)
	mgr.Route(101, "p1", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_LOADED,
		Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: 1, TransitionSeq: 999}},
	})
	runner.Step(1)
	if room.phase != phaseLoading {
		t.Fatalf("stale transition_seq should not activate room")
	}
	mgr.Route(101, "p1", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_LOADED,
		Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: 1, TransitionSeq: 1}},
	})
	runner.Step(1)
	if room.phase != phaseActive || !room.doorOpen {
		t.Fatalf("RoleStart should be active with open doors, phase=%v doorOpen=%v", room.phase, room.doorOpen)
	}
	sender.drain(101)

	// 2. 找一个与 Start 相邻的战斗房（或任一邻接房），走对应方向门进入，清怪，丢一个残留道具，再回溯到 Start 再折返验证持久化
	var firstDir uint32
	var combatNodeID uint32
	runner.Post(func() {
		startNode := room.floor.CurrentNode()
		for _, dir := range AllDoorDirs {
			if nbID, ok := startNode.Neighbors[dir]; ok {
				firstDir = dir
				combatNodeID = nbID
				if room.floor.ByID[nbID].Role == RoleNormal || room.floor.ByID[nbID].Role == RoleElite {
					break
				}
			}
		}
		zone, _ := room.mapDef.DoorTrigger(firstDir)
		room.byUID[101].Pos = Vec2{X: (zone.MinX + zone.MaxX) / 2, Y: (zone.MinY + zone.MaxY) / 2}
	})
	runner.Step(1)

	var nextRT *knight.RoomTransition
	for _, m := range sender.drain(101) {
		if rt := m.GetRoomTransition(); rt != nil {
			nextRT = rt
		}
	}
	if nextRT == nil || nextRT.NodeId != combatNodeID || nextRT.EntryDir != OppositeDoor(firstDir) || nextRT.TransitionSeq != 2 {
		t.Fatalf("unexpected transition to neighbor %d: %+v (want entry_dir=%d seq=2)", combatNodeID, nextRT, OppositeDoor(firstDir))
	}
	// 验证出生点位于对应反方向门口且在触发区外侧
	wantSpawns := room.mapDef.EntrySpawnsFor(OppositeDoor(firstDir))
	if nextRT.Spawns[0].PosX != wantSpawns[0].X || nextRT.Spawns[0].PosY != wantSpawns[0].Y {
		t.Fatalf("spawn mismatch: got (%.2f,%.2f), want (%.2f,%.2f)", nextRT.Spawns[0].PosX, nextRT.Spawns[0].PosY, wantSpawns[0].X, wantSpawns[0].Y)
	}

	// 激活邻接房，清怪并放 1 个残留药水，记录 roomsCleared
	mgr.Route(101, "p1", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_LOADED,
		Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: nextRT.MapId, TransitionSeq: nextRT.TransitionSeq}},
	})
	runner.Step(1)

	var leftoverPickupID uint32
	var clearedCountAfterFirst uint32
	runner.Post(func() {
		p := room.byUID[101]
		clearAllRoomWaves(room, p)
		leftover := &PickupEntity{
			EntityID: room.allocEntityID(),
			ConfigID: PickupConfigLargeHealth,
			Pos:      safeChestSpawnPos(room.geom),
		}
		leftoverPickupID = leftover.EntityID
		room.pickups = append(room.pickups, leftover)
	})
	runner.Step(2)

	// 确认回溯到 Start (经过反方向门)
	backDir := OppositeDoor(firstDir)
	runner.Post(func() {
		clearedCountAfterFirst = room.roomsCleared
		if !room.doorOpen {
			t.Errorf("door should be open after clearing room")
		}
		zone, _ := room.mapDef.DoorTrigger(backDir)
		room.byUID[101].Pos = Vec2{X: (zone.MinX + zone.MaxX) / 2, Y: (zone.MinY + zone.MaxY) / 2}
	})
	runner.Step(1)

	// 回到 Start，验证使用旧 seq=1 被拒绝，新 seq=3 才激活
	mgr.Route(101, "p1", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_LOADED,
		Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: 1, TransitionSeq: 1}},
	})
	runner.Step(1)
	if room.phase != phaseLoading {
		t.Fatal("backtrack to same map_id=1 must reject stale transition_seq=1")
	}
	mgr.Route(101, "p1", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_LOADED,
		Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: 1, TransitionSeq: 3}},
	})
	runner.Step(1)

	// 再次进入刚才清过的邻接房 → 0 怪、门即开、残留大血瓶仍在、roomsCleared 不重复增加
	runner.Post(func() {
		zone, _ := room.mapDef.DoorTrigger(firstDir)
		room.byUID[101].Pos = Vec2{X: (zone.MinX + zone.MaxX) / 2, Y: (zone.MinY + zone.MaxY) / 2}
	})
	runner.Step(1)
	mgr.Route(101, "p1", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_LOADED,
		Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: nextRT.MapId, TransitionSeq: 4}},
	})
	runner.Step(1)
	runner.Post(func() {
		if len(room.enemies) != 0 {
			t.Errorf("backtracked cleared room must not respawn enemies, got %d", len(room.enemies))
		}
		if !room.doorOpen {
			t.Errorf("backtracked cleared room door must open immediately")
		}
		if room.roomsCleared != clearedCountAfterFirst {
			t.Errorf("roomsCleared changed on backtrack: %d -> %d", clearedCountAfterFirst, room.roomsCleared)
		}
		foundLeftover := false
		for _, pk := range room.pickups {
			if pk.EntityID == leftoverPickupID && pk.ConfigID == PickupConfigLargeHealth {
				foundLeftover = true
			}
		}
		if !foundLeftover {
			t.Errorf("leftover pickup %d lost on backtrack", leftoverPickupID)
		}
	})
	runner.Step(1)

	// 3. 沿路径走到 1-1 Portal 房 → 进中央传送门切 1-2 → 再进 1-2 Portal 切 1-3 → 进 1-3 Boss 房击杀 Boss 胜利
	stepWalkToRole := func(targetRole RoomRole) {
		t.Helper()
		for hop := 0; hop < 16; hop++ {
			var curRole RoomRole
			var nextDir uint32
			runner.Post(func() {
				cur := room.floor.CurrentNode()
				curRole = cur.Role
				if curRole == targetRole {
					return
				}
				// BFS 找向 targetRole 的第一步方向
				nextDir = findFirstStepDirToRole(room.floor, cur.NodeID, targetRole)
				clearAllRoomWaves(room, room.byUID[101])
			})
			runner.Step(2)
			if curRole == targetRole {
				return
			}
			if nextDir == 0 {
				t.Fatalf("stage %d-%d: no path to role %d", room.floor.MajorStage, room.floor.MinorStage, targetRole)
			}
			runner.Post(func() {
				zone, _ := room.mapDef.DoorTrigger(nextDir)
				room.byUID[101].Pos = Vec2{X: (zone.MinX + zone.MaxX) / 2, Y: (zone.MinY + zone.MaxY) / 2}
			})
			runner.Step(1)
			var seq, mapID uint32
			runner.Post(func() {
				seq = room.transitionSeq
				mapID = room.mapDef.ID
			})
			runner.Step(1)
			mgr.Route(101, "p1", "c1", &knight.Envelope{
				MsgId:   knight.MsgId_MSG_ROOM_LOADED,
				Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: mapID, TransitionSeq: seq}},
			})
			runner.Step(1)
		}
		t.Fatalf("failed to reach role %d within 16 hops", targetRole)
	}

	// 1-1 → Portal → 三选一天赋 → 1-2
	stepWalkToRole(RolePortal)
	sender.drain(101)
	runner.Post(func() {
		pz := *room.mapDef.PortalZone
		room.byUID[101].Pos = Vec2{X: (pz.MinX + pz.MaxX) / 2, Y: (pz.MinY + pz.MaxY) / 2} // 进入 PortalTriggerZone
	})
	runner.Step(1)
	var offer11 *knight.TalentOffer
	for _, m := range sender.drain(101) {
		if o := m.GetTalentOffer(); o != nil {
			offer11 = o
		}
	}
	if offer11 == nil || len(offer11.OptionIds) == 0 {
		t.Fatalf("expected TalentOffer after completing 1-1, got %+v", offer11)
	}
	mgr.Route(101, "p1", "c1", &knight.Envelope{
		MsgId: knight.MsgId_MSG_TALENT_SELECT,
		Payload: &knight.Envelope_TalentSelect{TalentSelect: &knight.TalentSelect{
			OfferSeq: offer11.OfferSeq,
			TalentId: offer11.OptionIds[0],
		}},
	})
	runner.Step(1)
	var stage12Seq, stage12Map uint32
	runner.Post(func() {
		if room.floor.MinorStage != 2 {
			t.Errorf("expected MinorStage=2 after 1-1 talent select, got %d", room.floor.MinorStage)
		}
		stage12Seq = room.transitionSeq
		stage12Map = room.mapDef.ID
	})
	runner.Step(1)
	mgr.Route(101, "p1", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_LOADED,
		Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: stage12Map, TransitionSeq: stage12Seq}},
	})
	runner.Step(1)

	// 1-2 → Portal → 1-3
	stepWalkToRole(RolePortal)
	runner.Post(func() {
		pz := *room.mapDef.PortalZone
		room.byUID[101].Pos = Vec2{X: (pz.MinX + pz.MaxX) / 2, Y: (pz.MinY + pz.MaxY) / 2}
	})
	runner.Step(1)
	var stage13Seq, stage13Map uint32
	runner.Post(func() {
		if room.floor.MinorStage != 3 {
			t.Errorf("expected MinorStage=3 after 1-2 portal, got %d", room.floor.MinorStage)
		}
		stage13Seq = room.transitionSeq
		stage13Map = room.mapDef.ID
	})
	runner.Step(1)
	mgr.Route(101, "p1", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_LOADED,
		Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: stage13Map, TransitionSeq: stage13Seq}},
	})
	runner.Step(1)

	// 1-3 → Boss 房 → 击杀 Boss → Victory
	stepWalkToRole(RoleBoss)
	runner.Post(func() {
		if !room.roomHadBoss || !room.hasAliveBoss() {
			t.Errorf("expected live boss in 1-3 Boss room")
			return
		}
		for _, e := range room.enemies {
			room.damageEnemy(room.byUID[101].EntityID, 101, e, e.HP, e.Pos)
		}
	})
	runner.Step(2)

	select {
	case ended := <-endedCh:
		if ended.Reason != event.GameEndVictory {
			t.Fatalf("expected Victory after 1-3 Boss kill, got %+v", ended)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for GameEnded Victory")
	}
}

func findFirstStepDirToRole(f *FloorInstance, startID uint32, target RoleMatcher) uint32 {
	type qItem struct {
		nodeID   uint32
		firstDir uint32
	}
	visited := map[uint32]bool{startID: true}
	var queue []qItem
	start := f.ByID[startID]
	for _, dir := range AllDoorDirs {
		if nbID, ok := start.Neighbors[dir]; ok {
			visited[nbID] = true
			queue = append(queue, qItem{nodeID: nbID, firstDir: dir})
		}
	}
	for h := 0; h < len(queue); h++ {
		item := queue[h]
		node := f.ByID[item.nodeID]
		if node.Role == RoomRole(target) {
			return item.firstDir
		}
		for _, dir := range AllDoorDirs {
			if nbID, ok := node.Neighbors[dir]; ok && !visited[nbID] {
				visited[nbID] = true
				queue = append(queue, qItem{nodeID: nbID, firstDir: item.firstDir})
			}
		}
	}
	return 0
}

type RoleMatcher = RoomRole

// TestDungeonShopGenerationValidationAndPersistence 验证 3.3 地牢商店全链路：
//   - 3 槽位商品组合、确定性与售价对齐（15/35/30/30/50/80）
//   - 距离超限、金币不足、满血/满蓝防误扣校验
//   - 购买生效、共享库存先买先得、武器置换掉落、离开回溯后已售状态持久化
func TestDungeonShopGenerationValidationAndPersistence(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoom(roomConfig{
		roomID:             810,
		seed:               123456,
		totalMinorStages:   3,
		playerUIDs:         []uint64{101, 102},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 2,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	})
	// 直接构造含 1-3 Boss 关（必含 RoleShop）验证商店持久化
	room.floor = GenerateFloorGraph(123456, 1, 3, 3)
	var shopNode *FloorNodeState
	var shopBackDir uint32
	var neighborNodeID uint32
	for _, n := range room.floor.Nodes {
		if n.Role == RoleShop {
			shopNode = n
			for _, dir := range AllDoorDirs {
				if nb, ok := n.Neighbors[dir]; ok {
					shopBackDir = dir
					neighborNodeID = nb
					break
				}
			}
			break
		}
	}
	if shopNode == nil {
		t.Fatal("1-3 must contain a RoleShop node")
	}

	room.floor.CurrentNodeID = shopNode.NodeID
	shopNode.Visited = true
	room.mapDef, _ = GetMap(shopNode.MapID)
	room.handleRoomLoadedWithSeq(101, shopNode.MapID, room.transitionSeq)
	room.handleRoomLoadedWithSeq(102, shopNode.MapID, room.transitionSeq)

	if !room.doorOpen {
		t.Fatal("RoleShop door should open immediately")
	}
	if len(room.shopStands) != 3 {
		t.Fatalf("expected 3 shop stands, got %d", len(room.shopStands))
	}

	// 校验 3 槽位定价与类别约束
	s0, s1, s2 := room.shopStands[0], room.shopStands[1], room.shopStands[2]
	if s0.ItemConfigID != PickupConfigSmallHealth && s0.ItemConfigID != PickupConfigLargeHealth &&
		s0.ItemConfigID != PickupConfigSmallEnergy && s0.ItemConfigID != PickupConfigLargeEnergy {
		t.Fatalf("slot 0 must be a potion, got config_id=%d", s0.ItemConfigID)
	}
	if s2.ItemConfigID <= PickupConfigWeaponBase || !IsValidWeaponID(s2.ItemConfigID-PickupConfigWeaponBase) {
		t.Fatalf("slot 2 must be a weapon, got config_id=%d", s2.ItemConfigID)
	}
	if s2.ItemConfigID-PickupConfigWeaponBase == room.byUID[101].WeaponID {
		t.Fatalf("slot 2 weapon should not duplicate already-held weapon %d", room.byUID[101].WeaponID)
	}
	if ShopPriceForItem(PickupConfigSmallHealth) != 15 || ShopPriceForItem(PickupConfigLargeHealth) != 35 ||
		ShopPriceForItem(PickupConfigSmallEnergy) != 15 || ShopPriceForItem(PickupConfigLargeEnergy) != 35 ||
		ShopPriceForItem(PickupConfigRestorePotion) != 45 ||
		ShopPriceForItem(PickupConfigWeaponBase+WeaponConfigShotgun) != 30 ||
		ShopPriceForItem(PickupConfigWeaponBase+WeaponConfigBurst) != 50 ||
		ShopPriceForItem(PickupConfigWeaponBase+WeaponConfigSniper) != 80 {
		t.Fatal("shop pricing mismatch with design doc")
	}

	// 固定槽位商品以便精确验证防误扣与购买效果
	s0.ItemConfigID = PickupConfigLargeHealth
	s0.Price = ShopPriceForItem(PickupConfigLargeHealth)
	s1.ItemConfigID = PickupConfigLargeEnergy
	s1.Price = ShopPriceForItem(PickupConfigLargeEnergy)
	s2.ItemConfigID = PickupConfigWeaponBase + WeaponConfigPlasma
	s2.Price = ShopPriceForItem(PickupConfigWeaponBase + WeaponConfigPlasma)

	p1 := room.byUID[101]
	p2 := room.byUID[102]
	p1.Gold = 200
	p2.Gold = 200

	// 1. 距离 > 2.2u 购买应被拒绝
	p1.HP = 40
	p1.Pos = Vec2{X: s0.Pos.X, Y: s0.Pos.Y + 3.0}
	room.tryPickupInteract(p1)
	if p1.Gold != 200 || p1.HP != 40 || len(room.shopStands) != 3 {
		t.Fatal("out-of-range shop purchase must be rejected")
	}

	// 2. 满血买大血瓶 → 拒绝，不扣金币
	p1.HP = p1.MaxHP
	p1.Pos = s0.Pos
	room.tryPickupInteract(p1)
	if p1.Gold != 200 || len(room.shopStands) != 3 {
		t.Fatal("full-HP player must not buy HP potion")
	}

	// 3. 满蓝买大蓝瓶 → 拒绝，不扣金币
	p1.Energy = p1.MaxEnergy
	p1.Pos = s1.Pos
	room.tryPickupInteract(p1)
	if p1.Gold != 200 || len(room.shopStands) != 3 {
		t.Fatal("full-Energy player must not buy Energy potion")
	}

	// 4. 金币不足买紫武 → 拒绝
	p1.Gold = 79
	p1.Pos = s2.Pos
	room.tryPickupInteract(p1)
	if p1.Gold != 79 || p1.WeaponID == WeaponConfigPlasma || len(room.shopStands) != 3 {
		t.Fatal("insufficient gold must reject purchase")
	}

	// 5. 缺血购买大血瓶 → 扣 35 Gold，回 70 HP，展台销毁；队友 p2 抢购同一位置失败（先买先得）
	sender.drain(101)
	p1.Gold = 200
	p1.HP = 40
	p1.Pos = s0.Pos
	room.tryPickupInteract(p1)
	if p1.Gold != 165 || p1.HP != 110 || len(room.shopStands) != 2 {
		t.Fatalf("large HP potion purchase failed: gold=%d hp=%d stands=%d", p1.Gold, p1.HP, len(room.shopStands))
	}
	var gotItemPicked, gotDespawn bool
	for _, m := range sender.drain(101) {
		if ip := m.GetItemPicked(); ip != nil && ip.ItemEntityId == s0.EntityID && ip.HealedHp == 70 && ip.ItemConfigId == PickupConfigLargeHealth {
			gotItemPicked = true
		}
		if ed := m.GetEntityDespawn(); ed != nil && ed.Reason == knight.DespawnReason_DESPAWN_CONSUMED {
			for _, eid := range ed.EntityIds {
				if eid == s0.EntityID {
					gotDespawn = true
				}
			}
		}
	}
	if !gotItemPicked || !gotDespawn {
		t.Fatalf("expected ItemPicked and EntityDespawn on shop purchase: picked=%v despawn=%v", gotItemPicked, gotDespawn)
	}
	p2.HP = 50
	p2.Pos = s0.Pos
	room.tryPickupInteract(p2)
	if p2.Gold != 200 || p2.HP != 50 {
		t.Fatal("sold-out stand must not be purchasable by teammate")
	}

	// 6. 缺蓝购买大能量药水 → 扣 35 Gold，回 150 Energy
	p2.Energy = 20
	p2.Pos = s1.Pos
	room.tryPickupInteract(p2)
	if p2.Gold != 165 || p2.Energy != 170 || len(room.shopStands) != 1 {
		t.Fatalf("large energy potion purchase failed: gold=%d energy=%d stands=%d", p2.Gold, p2.Energy, len(room.shopStands))
	}

	// 7. 离开商店再回溯 → 仅剩未售出的武器展台（Slot 2）保留，已售出的 2 个展台不再重生
	room.transitionToGridNode(neighborNodeID, shopBackDir)
	room.handleRoomLoadedWithSeq(101, room.mapDef.ID, room.transitionSeq)
	room.handleRoomLoadedWithSeq(102, room.mapDef.ID, room.transitionSeq)

	room.transitionToGridNode(shopNode.NodeID, OppositeDoor(shopBackDir))
	room.handleRoomLoadedWithSeq(101, room.mapDef.ID, room.transitionSeq)
	room.handleRoomLoadedWithSeq(102, room.mapDef.ID, room.transitionSeq)

	if len(room.shopStands) != 1 || room.shopStands[0].EntityID != s2.EntityID {
		t.Fatalf("expected only unsold weapon stand persisted after backtrack, got %d stands", len(room.shopStands))
	}

	// 8. 购买武器展台：主槽切为 Plasma，原默认手枪（8）进入副槽
	p1.Pos = s2.Pos
	room.tryPickupInteract(p1)
	if p1.Gold != 85 || p1.WeaponID != WeaponConfigPlasma || p1.SecondaryWeaponID != WeaponConfigPistol || len(room.shopStands) != 0 {
		t.Fatalf("weapon shop purchase failed: gold=%d pri=%d sec=%d stands=%d", p1.Gold, p1.WeaponID, p1.SecondaryWeaponID, len(room.shopStands))
	}
}

// TestDestructibleOresSegmentedDropsSharedGoldAndPersistence 验证 3.4 金币矿与能量矿：
//   - 80 HP，不阻挡出口解锁，可被子弹与技能命中触发 DamageEvent
//   - 每损失 25% 血量喷出 1~2 枚掉落，击碎额外爆出 3~5 枚，总掉落严格 6~10 枚（30~50 Gold / 72~120 Energy）
//   - SharedResourceDrop=true 全队存活玩家共享金币，能量球仅归拾取者；=false 仅拾取者得金币
//   - 离开房间回溯后保留矿石剩余血量与已销毁状态，绝不重复触发已跨过的 25% 阈值
func TestDestructibleOresSegmentedDropsSharedGoldAndPersistence(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoom(roomConfig{
		roomID:             820,
		seed:               556677,
		totalMinorStages:   3,
		playerUIDs:         []uint64{101, 102},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 2,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	})

	// 找一个含 RoleOre 的楼层（或直接把某叶节点置为 RoleOre 测试回溯）
	oreNode := room.floor.ByID[2]
	oreNode.Role = RoleOre
	oreNode.MapID = OreMapID
	var backDir uint32
	var neighborID uint32
	for _, dir := range AllDoorDirs {
		if nb, ok := oreNode.Neighbors[dir]; ok {
			backDir = dir
			neighborID = nb
			break
		}
	}

	room.floor.CurrentNodeID = oreNode.NodeID
	oreNode.Visited = true
	room.mapDef, _ = GetMap(OreMapID)
	room.handleRoomLoadedWithSeq(101, OreMapID, room.transitionSeq)
	room.handleRoomLoadedWithSeq(102, OreMapID, room.transitionSeq)

	if !room.doorOpen {
		t.Fatal("RoleOre door must open immediately (ores do not block doors)")
	}
	if len(room.destructibles) != 2 {
		t.Fatalf("expected 2 ores (gold + energy), got %d", len(room.destructibles))
	}
	goldOre := room.destructibles[0]
	energyOre := room.destructibles[1]
	if goldOre.ConfigID != DestructibleConfigGoldOre || goldOre.HP != 80 ||
		energyOre.ConfigID != DestructibleConfigEnergyOre || energyOre.HP != 80 {
		t.Fatalf("unexpected ore specs: %+v %+v", goldOre, energyOre)
	}

	p1 := room.byUID[101]
	p2 := room.byUID[102]
	// 将玩家远离矿石防止测试中途自动吸附掉
	p1.Pos = Vec2{X: 3.0, Y: 3.0}
	p2.Pos = Vec2{X: 3.5, Y: 3.0}

	// 1. 玩家子弹命中金币矿（固定无暴击校验 1 发 20 伤 = 刚好损失 25% HP -> 60 HP，触发 1~2 枚小金币 + DamageEvent）
	sender.drain(101)
	nonCritSnap, err := DefaultConfigRegistry().ValidateAndMerge([]ConfigOverrideEntry{
		{Scope: ConfigScopeWeapon, ItemKey: "1", Patch: map[string]any{"crit_rate": 0.0, "inaccuracy_deg": 0.0}},
	})
	if err != nil {
		t.Fatalf("ValidateAndMerge non-crit rifle: %v", err)
	}
	room.cfgSnap = nonCritSnap
	p1.BaseCrit = 0
	p1.Pos = Vec2{X: goldOre.Pos.X - 3.0, Y: goldOre.Pos.Y}
	p1.Facing = 0
	p1.WeaponID = WeaponConfigRifle // 20 dmg
	room.tryFireWeapon(p1)
	for i := 0; i < 15; i++ {
		room.Tick(time.Second / 30)
	}
	if goldOre.HP != 60 || goldOre.TriggeredSteps != 1 {
		t.Fatalf("expected goldOre HP=60 steps=1 after 20 dmg, got HP=%d steps=%d", goldOre.HP, goldOre.TriggeredSteps)
	}
	if goldOre.DroppedCount < 1 || goldOre.DroppedCount > 2 {
		t.Fatalf("25%% HP loss should drop 1..2 coins, got %d", goldOre.DroppedCount)
	}
	gotDmgEvent := false
	for _, m := range sender.drain(101) {
		if de := m.GetDamageEvent(); de != nil && de.TargetId == goldOre.EntityID && de.NewHp == 60 && de.Damage == 20 {
			gotDmgEvent = true
		}
	}
	if !gotDmgEvent {
		t.Fatal("expected DamageEvent when hitting ore")
	}

	// 2. 离开矿石房并回溯：验证金币矿仍为 60 HP 且 TriggeredSteps=1（绝不重置为 80 HP），且不重复掉第 1 段
	prevDropped := goldOre.DroppedCount
	room.transitionToGridNode(neighborID, backDir)
	room.handleRoomLoadedWithSeq(101, room.mapDef.ID, room.transitionSeq)
	room.handleRoomLoadedWithSeq(102, room.mapDef.ID, room.transitionSeq)

	room.transitionToGridNode(oreNode.NodeID, OppositeDoor(backDir))
	room.handleRoomLoadedWithSeq(101, room.mapDef.ID, room.transitionSeq)
	room.handleRoomLoadedWithSeq(102, room.mapDef.ID, room.transitionSeq)

	if len(room.destructibles) != 2 || room.destructibles[0].HP != 60 || room.destructibles[0].TriggeredSteps != 1 {
		t.Fatalf("ore HP/steps not persisted across backtrack: %+v", room.destructibles[0])
	}
	goldOre = room.destructibles[0]
	energyOre = room.destructibles[1]

	// 再打 10 点伤（HP -> 50，未到 50% 阈值 40 HP），不应额外喷币
	room.damageDestructible(p1.EntityID, goldOre, 10, goldOre.Pos)
	if goldOre.DroppedCount != prevDropped {
		t.Fatalf("should not drop before next 25%% threshold: %d -> %d", prevDropped, goldOre.DroppedCount)
	}

	// 3. 技能（暗影裂隙 32 伤）命中并彻底击碎金币矿：总掉落必须在 [4, 8]（受击喷小金币 11，击碎爆大金币 12）
	p1.Pos = Vec2{X: goldOre.Pos.X - 0.5, Y: goldOre.Pos.Y}
	p1.Facing = 0
	p1.SkillID = SkillConfigShadowRift // 32 伤 -> HP 50 -> 18 (<=25% 阈值 20)
	p1.SkillCD = 0
	room.triggerPlayerSkill(p1, &knight.InputCmd{Seq: 1})
	if goldOre.HP != 18 || goldOre.TriggeredSteps != 3 {
		t.Fatalf("expected goldOre HP=18 steps=3 after shadow rift, got HP=%d steps=%d", goldOre.HP, goldOre.TriggeredSteps)
	}
	room.pickups = nil
	room.damageDestructible(p1.EntityID, goldOre, 25, goldOre.Pos)
	if goldOre.Alive || goldOre.HP != 0 {
		t.Fatalf("expected goldOre destroyed, got alive=%v hp=%d", goldOre.Alive, goldOre.HP)
	}
	if goldOre.DroppedCount < 4 || goldOre.DroppedCount > 8 {
		t.Fatalf("total gold ore drops=%d, want [4, 8]", goldOre.DroppedCount)
	}
	if len(room.pickups) < 1 {
		t.Fatal("expected large gold shatter drops from goldOre")
	}
	for _, pk := range room.pickups {
		if pk.ConfigID != PickupConfigLargeGold {
			t.Fatalf("goldOre shatter drop config=%d, want PickupConfigLargeGold(%d)", pk.ConfigID, PickupConfigLargeGold)
		}
	}

	// 4. 一击秒杀能量矿：仍完整触发 3 段 + 击碎爆出，总掉落严格 [6, 10]（72~120 Energy）
	room.damageDestructible(p1.EntityID, energyOre, 200, energyOre.Pos)
	if energyOre.Alive || energyOre.DroppedCount < 6 || energyOre.DroppedCount > 10 {
		t.Fatalf("one-shot energy ore drops=%d alive=%v, want [6, 10] and dead", energyOre.DroppedCount, energyOre.Alive)
	}

	// 5. 验证 SharedResourceDrop=true（默认）：p1 拾取小金币时 p1 和存活的 p2 都获得金币；能量球仅归拾取者
	room.pickups = nil
	p1.Gold, p2.Gold = 0, 0
	p1.Energy, p2.Energy = 50, 50
	p1.Pos = Vec2{X: 2, Y: 2}
	p2.Pos = Vec2{X: room.mapDef.Width - 2, Y: room.mapDef.Height - 2}
	room.pickups = []*PickupEntity{
		{EntityID: room.allocEntityID(), ConfigID: PickupConfigSmallGold, Pos: p1.Pos},
		{EntityID: room.allocEntityID(), ConfigID: PickupConfigEnergyOrb, Pos: p1.Pos},
	}
	room.stepPickups(1.0 / 30.0)
	if p1.Gold != PickupSmallGoldAmount || p2.Gold != PickupSmallGoldAmount {
		t.Fatalf("SharedResourceDrop=true should award gold to both alive players: p1=%d p2=%d", p1.Gold, p2.Gold)
	}
	if p1.Energy != 50+PickupEnergyOrbAmount || p2.Energy != 50 {
		t.Fatalf("energy orb should only go to collector p1: p1=%d p2=%d", p1.Energy, p2.Energy)
	}

	// 6. 验证 SharedResourceDrop=false：仅拾取者获得金币
	room.sharedResourceDrop = false
	p1.Gold, p2.Gold = 0, 0
	room.pickups = []*PickupEntity{
		{EntityID: room.allocEntityID(), ConfigID: PickupConfigLargeGold, Pos: p1.Pos},
	}
	room.stepPickups(1.0 / 30.0)
	if p1.Gold != PickupLargeGoldAmount || p2.Gold != 0 {
		t.Fatalf("SharedResourceDrop=false should award gold only to collector: p1=%d p2=%d", p1.Gold, p2.Gold)
	}

	// 7. 离开并回溯矿石房：两颗已击碎矿石不再重生
	room.transitionToGridNode(neighborID, backDir)
	room.handleRoomLoadedWithSeq(101, room.mapDef.ID, room.transitionSeq)
	room.handleRoomLoadedWithSeq(102, room.mapDef.ID, room.transitionSeq)
	room.transitionToGridNode(oreNode.NodeID, OppositeDoor(backDir))
	room.handleRoomLoadedWithSeq(101, room.mapDef.ID, room.transitionSeq)
	room.handleRoomLoadedWithSeq(102, room.mapDef.ID, room.transitionSeq)
	if len(room.destructibles) != 0 {
		t.Fatalf("destroyed ores must stay gone on backtrack, got %d", len(room.destructibles))
	}
}

// TestShopSecondaryDuplicateRejectedFullSlotsSwapAndSameTickRace 回归验证 P1-2：
//   - 副武器槽已持有同武器时，商店展台与地面武器箱均拒收（不扣金币、不销毁展台/箱子）
//   - 满双槽购买第 3 把武器正确置换主槽、脚下生成旧主武器箱且离开回溯后仍保留
//   - 同 Tick 双人抢购同一展台互斥不双花
func TestShopSecondaryDuplicateRejectedFullSlotsSwapAndSameTickRace(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoom(roomConfig{
		roomID:             830,
		seed:               778899,
		totalMinorStages:   3,
		playerUIDs:         []uint64{101, 102},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 2,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	})
	room.floor = GenerateFloorGraph(778899, 1, 3, 3)
	var shopNode *FloorNodeState
	var shopBackDir uint32
	var neighborNodeID uint32
	for _, n := range room.floor.Nodes {
		if n.Role == RoleShop {
			shopNode = n
			for _, dir := range AllDoorDirs {
				if nb, ok := n.Neighbors[dir]; ok {
					shopBackDir = dir
					neighborNodeID = nb
					break
				}
			}
			break
		}
	}
	if shopNode == nil {
		t.Fatal("1-3 must contain a RoleShop node")
	}
	room.floor.CurrentNodeID = shopNode.NodeID
	shopNode.Visited = true
	room.mapDef, _ = GetMap(shopNode.MapID)
	room.handleRoomLoadedWithSeq(101, shopNode.MapID, room.transitionSeq)
	room.handleRoomLoadedWithSeq(102, shopNode.MapID, room.transitionSeq)

	p1 := room.byUID[101]
	p2 := room.byUID[102]
	p1.Gold = 300
	p2.Gold = 300
	p1.WeaponID = WeaponConfigRifle
	p1.SecondaryWeaponID = WeaponConfigPlasma

	// 1. 副武器槽已持有 Plasma：商店展台售卖 Plasma 必须拒收（不扣金币、不销毁展台）
	s0, s1, s2 := room.shopStands[0], room.shopStands[1], room.shopStands[2]
	s0.ItemConfigID = PickupConfigLargeHealth
	s0.Price = ShopPriceForItem(PickupConfigLargeHealth)
	s1.ItemConfigID = PickupConfigWeaponBase + WeaponConfigSniper
	s1.Price = ShopPriceForItem(PickupConfigWeaponBase + WeaponConfigSniper)
	s2.ItemConfigID = PickupConfigWeaponBase + WeaponConfigPlasma
	s2.Price = ShopPriceForItem(PickupConfigWeaponBase + WeaponConfigPlasma)

	sender.drain(101)
	p1.Pos = s2.Pos
	room.tryPickupInteract(p1)
	if p1.Gold != 300 || p1.WeaponID != WeaponConfigRifle || p1.SecondaryWeaponID != WeaponConfigPlasma || len(room.shopStands) != 3 || s2.Sold {
		t.Fatalf("duplicate secondary weapon shop stand must be rejected: gold=%d pri=%d sec=%d stands=%d sold=%v",
			p1.Gold, p1.WeaponID, p1.SecondaryWeaponID, len(room.shopStands), s2.Sold)
	}
	for _, m := range sender.drain(101) {
		if m.GetItemPicked() != nil || m.GetEntityDespawn() != nil {
			t.Fatalf("rejected shop purchase must not emit ItemPicked/EntityDespawn: %+v", m)
		}
	}

	// 2. 副武器槽已持有 Plasma：地面 Plasma 武器箱也必须拒收（不销毁箱子、不交换武器）
	dupPos := resolveCollisions(Vec2{X: room.mapDef.Width / 2, Y: room.mapDef.Height / 2}, globalCfg.PickupPlacementRadius, room.geom)
	for _, cand := range []Vec2{
		{X: 3, Y: 3},
		{X: room.mapDef.Width - 3, Y: 3},
		{X: 3, Y: room.mapDef.Height - 3},
		{X: room.mapDef.Width - 3, Y: room.mapDef.Height - 3},
		{X: room.mapDef.Width / 2, Y: room.mapDef.Height - 3},
		{X: room.mapDef.Width / 2, Y: 3},
	} {
		far := true
		for _, st := range room.shopStands {
			if math.Hypot(float64(cand.X-st.Pos.X), float64(cand.Y-st.Pos.Y)) < 3.0 {
				far = false
				break
			}
		}
		if far {
			dupPos = resolveCollisions(cand, globalCfg.PickupPlacementRadius, room.geom)
			break
		}
	}
	dupBox := &PickupEntity{
		EntityID: room.allocEntityID(),
		ConfigID: PickupConfigWeaponBase + WeaponConfigPlasma,
		Pos:      dupPos,
	}
	room.pickups = append(room.pickups, dupBox)
	p1.Pos = dupBox.Pos
	room.tryPickupInteract(p1)
	if p1.WeaponID != WeaponConfigRifle || p1.SecondaryWeaponID != WeaponConfigPlasma || len(room.pickups) != 1 {
		t.Fatalf("duplicate secondary weapon ground pickup must be rejected: pri=%d sec=%d pickups=%d",
			p1.WeaponID, p1.SecondaryWeaponID, len(room.pickups))
	}
	// 清掉测试箱以便下一步精确检查满双槽掉落
	room.pickups = nil

	// 3. 满双槽（主 Rifle / 副 Plasma）购买第 3 把武器 Sniper：
	//    主槽切 Sniper、副槽仍为 Plasma、脚下生成旧主武器箱 Rifle 且离开回溯后仍保留
	sender.drain(101)
	p1.Pos = s1.Pos
	room.tryPickupInteract(p1)
	if p1.Gold != 220 || p1.WeaponID != WeaponConfigSniper || p1.SecondaryWeaponID != WeaponConfigPlasma || len(room.shopStands) != 2 {
		t.Fatalf("full-slot weapon purchase failed: gold=%d pri=%d sec=%d stands=%d",
			p1.Gold, p1.WeaponID, p1.SecondaryWeaponID, len(room.shopStands))
	}
	if len(room.pickups) != 1 || room.pickups[0].ConfigID != PickupConfigWeaponBase+WeaponConfigRifle {
		t.Fatalf("expected dropped old primary weapon Rifle on ground, got %+v", room.pickups)
	}
	droppedID := room.pickups[0].EntityID
	gotDroppedSpawn := false
	for _, m := range sender.drain(101) {
		if es := m.GetEntitySpawn(); es != nil {
			for _, ent := range es.Entities {
				if ent.EntityId == droppedID && ent.ConfigId == PickupConfigWeaponBase+WeaponConfigRifle {
					gotDroppedSpawn = true
				}
			}
		}
	}
	if !gotDroppedSpawn {
		t.Fatal("expected EntitySpawn broadcast for dropped old primary weapon")
	}

	// 离开商店再回溯：旧主武器箱 Rifle 仍持久化保留
	room.transitionToGridNode(neighborNodeID, shopBackDir)
	room.handleRoomLoadedWithSeq(101, room.mapDef.ID, room.transitionSeq)
	room.handleRoomLoadedWithSeq(102, room.mapDef.ID, room.transitionSeq)
	room.transitionToGridNode(shopNode.NodeID, OppositeDoor(shopBackDir))
	room.handleRoomLoadedWithSeq(101, room.mapDef.ID, room.transitionSeq)
	room.handleRoomLoadedWithSeq(102, room.mapDef.ID, room.transitionSeq)
	if len(room.pickups) != 1 || room.pickups[0].EntityID != droppedID || room.pickups[0].ConfigID != PickupConfigWeaponBase+WeaponConfigRifle {
		t.Fatalf("dropped old weapon box must persist after backtrack, got %+v", room.pickups)
	}

	// 4. 同 Tick 双人抢购同一展台 s0（大生命药水 35G）：互斥不双花，仅 1 人成交
	p1.HP, p2.HP = 40, 40
	p1.Gold, p2.Gold = 100, 100
	p1.Pos = s0.Pos
	p2.Pos = s0.Pos
	sender.drain(101)
	sender.drain(102)

	room.enqueueInputBatch(101, &knight.InputBatch{
		FirstSeq: 1,
		Inputs:   []*knight.InputCmd{{Seq: 1, Buttons: uint32(knight.InputButtons_BTN_INTERACT)}},
	})
	room.enqueueInputBatch(102, &knight.InputBatch{
		FirstSeq: 1,
		Inputs:   []*knight.InputCmd{{Seq: 1, Buttons: uint32(knight.InputButtons_BTN_INTERACT)}},
	})
	room.Tick(time.Second / 30)

	buyers := 0
	if p1.Gold == 65 && p1.HP == 110 {
		buyers++
	}
	if p2.Gold == 65 && p2.HP == 110 {
		buyers++
	}
	if buyers != 1 {
		t.Fatalf("same-tick dual shop buy must succeed for exactly 1 player: p1=(gold=%d,hp=%d) p2=(gold=%d,hp=%d)",
			p1.Gold, p1.HP, p2.Gold, p2.HP)
	}
	if (p1.Gold == 100 && p1.HP != 40) || (p2.Gold == 100 && p2.HP != 40) {
		t.Fatalf("non-winning buyer must keep gold and HP unchanged: p1=(%d,%d) p2=(%d,%d)",
			p1.Gold, p1.HP, p2.Gold, p2.HP)
	}
	if !s0.Sold {
		t.Fatal("purchased stand must be marked sold")
	}
	itemPickedCount := 0
	despawnCount := 0
	for _, m := range sender.drain(101) {
		if ip := m.GetItemPicked(); ip != nil && ip.ItemEntityId == s0.EntityID {
			itemPickedCount++
		}
		if ed := m.GetEntityDespawn(); ed != nil && ed.Reason == knight.DespawnReason_DESPAWN_CONSUMED {
			for _, id := range ed.EntityIds {
				if id == s0.EntityID {
					despawnCount++
				}
			}
		}
	}
	if itemPickedCount != 1 || despawnCount != 1 {
		t.Fatalf("expected exactly 1 ItemPicked and 1 DESPAWN_CONSUMED, got picked=%d despawn=%d", itemPickedCount, despawnCount)
	}
}

// TestAssignFloorTemplatesDynamicPoolExpansion 验证当 builtinMaps 候选池扩大时，
// assignFloorTemplates 自动纳入新增模板，同小关内优先不重复，用完后再洗牌覆盖全池。
func TestAssignFloorTemplatesDynamicPoolExpansion(t *testing.T) {
	orig := builtinMaps
	t.Cleanup(func() { builtinMaps = orig })

	cloned := make(map[uint32]MapDef, len(orig)+4)
	for k, v := range orig {
		cloned[k] = v
	}
	nextID := uint32(len(orig)) + 1
	extraShop1, extraShop2 := nextID, nextID+1
	extraOre := nextID + 2
	extraNormal := nextID + 3

	shopBase := orig[MapIDsByRole(RoleShop)[0]]
	shopBase.ID = extraShop1
	cloned[extraShop1] = shopBase
	shopBase.ID = extraShop2
	cloned[extraShop2] = shopBase

	oreBase := orig[MapIDsByRole(RoleOre)[0]]
	oreBase.ID = extraOre
	cloned[extraOre] = oreBase

	normalBase := orig[MapIDsByRole(RoleNormal)[0]]
	normalBase.ID = extraNormal
	cloned[extraNormal] = normalBase

	builtinMaps = cloned

	shopPool := MapIDsByRole(RoleShop)
	if !slices.Contains(shopPool, extraShop1) || !slices.Contains(shopPool, extraShop2) || !slices.IsSorted(shopPool) {
		t.Fatalf("unexpected expanded shop pool: %v", shopPool)
	}
	if !slices.Contains(MapIDsByRole(RoleOre), extraOre) {
		t.Fatalf("expanded ore pool missing %d", extraOre)
	}
	normalPool := MapIDsByRole(RoleNormal)
	if !slices.Contains(normalPool, extraNormal) {
		t.Fatalf("expanded normal pool missing %d", extraNormal)
	}

	// 同小关内节点数 == 池大小：每个模板恰好出现 1 次（无重复）
	rng := rand.New(rand.NewPCG(123, 456))
	shopNodes := make([]*FloorNodeState, len(shopPool))
	for i := range shopNodes {
		shopNodes[i] = &FloorNodeState{NodeID: uint32(i + 1), Role: RoleShop}
	}
	assignFloorTemplates(rng, shopNodes)
	seen := make(map[uint32]int, len(shopPool))
	for _, n := range shopNodes {
		seen[n.MapID]++
	}
	for _, id := range shopPool {
		if seen[id] != 1 {
			t.Fatalf("shop template %d count = %d, want 1 (seen=%v)", id, seen[id], seen)
		}
	}

	// 跨多次分配验证新增普通房与矿石房模板都能被抽到
	normalSeen := make(map[uint32]bool)
	oreSeen := make(map[uint32]bool)
	for i := uint64(0); i < 64; i++ {
		r := rand.New(rand.NewPCG(i+1, i*7+3))
		nodes := []*FloorNodeState{
			{NodeID: 1, Role: RoleNormal},
			{NodeID: 2, Role: RoleNormal},
			{NodeID: 3, Role: RoleOre},
		}
		assignFloorTemplates(r, nodes)
		normalSeen[nodes[0].MapID] = true
		normalSeen[nodes[1].MapID] = true
		oreSeen[nodes[2].MapID] = true
	}
	for _, id := range normalPool {
		if !normalSeen[id] {
			t.Fatalf("normal template %d was never drawn from expanded pool %v", id, normalPool)
		}
	}
	for _, id := range MapIDsByRole(RoleOre) {
		if !oreSeen[id] {
			t.Fatalf("ore template %d was never drawn from expanded pool", id)
		}
	}
}

// TestSafeEnemySpawnPosSmallRoomClamp 验证 safeEnemySpawnPos 在小尺寸房间（14x12 / 18x14）内
// 不会使用旧 30x20 硬编码边界（28/18）导致推离越界。
func TestSafeEnemySpawnPosSmallRoomClamp(t *testing.T) {
	for _, sz := range [][2]float32{{14, 12}, {18, 14}} {
		w, h := sz[0], sz[1]
		m := MapDef{
			Width:  w,
			Height: h,
			Walls: []Rect{
				{MinX: 0, MinY: 0, MaxX: w, MaxY: 1},
				{MinX: 0, MinY: h - 1, MaxX: w, MaxY: h},
				{MinX: 0, MinY: 0, MaxX: 1, MaxY: h},
				{MinX: w - 1, MinY: 0, MaxX: w, MaxY: h},
			},
			EntrySpawns: map[uint32][]Vec2{
				DoorNorth: {{X: w / 2, Y: h / 2}},
			},
		}
		geom := m.ClosedGeom()
		got := safeEnemySpawnPos(Vec2{X: w / 2, Y: h / 2}, 0.5, DoorNorth, m, geom)
		if got.X < 2.0-1e-3 || got.X > w-2.0+1e-3 || got.Y < 2.0-1e-3 || got.Y > h-2.0+1e-3 {
			t.Fatalf("size %.0fx%.0f: safeEnemySpawnPos = %+v out of [2, %.0f]x[2, %.0f]", w, h, got, w-2, h-2)
		}
	}
}

// TestFourDirEnemySpawnSafeDistanceAndTransitionInvuln 回归验证 P1-3：
//   - 遍历全部含敌怪/Boss 预制房（Map 2,3,4,5,8,9）× 全部四向入口（N/S/E/W），
//     断言所有生成敌怪/Boss 到全部入口出生点最小距离 >= 4.5u 且不卡墙
//   - 验证 resetPlayersForTransition 赋予存活玩家 >= 0.8s 进房无敌保护（不缩短已有更长无敌，不作用于阵亡玩家）
func TestFourDirEnemySpawnSafeDistanceAndTransitionInvuln(t *testing.T) {
	var combatMapIDs []uint32
	combatMapIDs = append(combatMapIDs, MapIDsByRole(RoleNormal)...)
	combatMapIDs = append(combatMapIDs, MapIDsByRole(RoleElite)...)
	combatMapIDs = append(combatMapIDs, MapIDsByRole(RoleBoss)...)
	entryDirs := []uint32{DoorNorth, DoorSouth, DoorEast, DoorWest}

	for _, mapID := range combatMapIDs {
		mapDef, ok := GetMap(mapID)
		if !ok {
			t.Fatalf("map %d missing", mapID)
		}
		seeds := []uint64{100}
		if mapDef.Role == RoleBoss {
			seeds = []uint64{100, 101, 102, 103, 104} // 覆盖全部 5 组 Boss 原型（含冰火双子 103+104）
		}
		for _, seed := range seeds {
			for _, dir := range entryDirs {
				sender := newFakeSender()
				room, _ := newRoom(roomConfig{
					roomID:             840,
					seed:               seed,
					totalMinorStages:   3,
					playerUIDs:         []uint64{101, 102},
					loadedTimeoutTicks: 90,
					snapshotEveryTicks: 2,
					moveSpeed:          DefaultMoveSpeed,
					playerRadius:       DefaultPlayerRadius,
					playerHP:           DefaultPlayerHP,
					uidSender:          sender,
				})
				room.mapDef = mapDef
				room.refreshGeom()
				room.entryDir = dir
				node := &FloorNodeState{
					NodeID:    99,
					MapID:     mapID,
					Role:      mapDef.Role,
					DoorsMask: DoorNorth | DoorSouth | DoorEast | DoorWest,
					Visited:   true,
				}
				room.spawnGridNodeContents(node)
				wantCount := len(mapDef.EnemySpawns)
				if mapDef.Role == RoleBoss && SelectBossConfigID(seed) == EnemyConfigBossTwinFlame {
					wantCount = 2
				}
				if len(room.enemies) != wantCount {
					t.Fatalf("map=%d seed=%d dir=%d spawned %d enemies, want %d", mapID, seed, dir, len(room.enemies), wantCount)
				}
				spawns := mapDef.EntrySpawnsFor(dir)
				for _, e := range room.enemies {
					if circleHitsAnyWall(e.Pos, e.Radius, mapDef.ClosedGeom()) {
						t.Fatalf("map=%d (%s) seed=%d dir=%d enemy cfg=%d pos=%+v (r=%.2f) hits wall",
							mapID, mapDef.Name, seed, dir, e.ConfigID, e.Pos, e.Radius)
					}
					minD := math.Inf(1)
					for _, sp := range spawns {
						d := math.Hypot(float64(e.Pos.X-sp.X), float64(e.Pos.Y-sp.Y))
						if d < minD {
							minD = d
						}
					}
					if minD < 4.5 {
						t.Fatalf("map=%d (%s) seed=%d dir=%d enemy cfg=%d pos=%+v too close to entry spawns: minDist=%.2f < 4.5",
							mapID, mapDef.Name, seed, dir, e.ConfigID, e.Pos, minD)
					}
				}
			}
		}
	}

	// 验证切房进房无敌保护（存活玩家 >= 0.8s，不缩短更长无敌，阵亡玩家不赋予）
	sender := newFakeSender()
	room, _ := newRoom(roomConfig{
		roomID:             841,
		seed:               2026,
		totalMinorStages:   3,
		playerUIDs:         []uint64{101, 102, 103},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 2,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	})
	p1 := room.byUID[101]
	p2 := room.byUID[102]
	p3 := room.byUID[103]
	p1.InvulnTimer = 0
	p2.InvulnTimer = 2.0
	p3.Alive = false
	p3.InvulnTimer = 0

	map2, _ := GetMap(MapIDsByRole(RoleNormal)[0])
	room.mapDef = map2
	room.refreshGeom()
	room.resetPlayersForTransition(map2.EntrySpawnsFor(DoorNorth))
	if p1.InvulnTimer < 0.8 {
		t.Fatalf("alive player p1 InvulnTimer = %.2f, want >= 0.8", p1.InvulnTimer)
	}
	if p2.InvulnTimer != 2.0 {
		t.Fatalf("alive player p2 longer InvulnTimer = %.2f, must not be shortened from 2.0", p2.InvulnTimer)
	}
	if p3.InvulnTimer != 0 {
		t.Fatalf("dead player p3 InvulnTimer = %.2f, want 0", p3.InvulnTimer)
	}
}

// TestLateRoomLoadedAfterTimeoutResendsDoorStateAndFloorLayout 回归验证 P1-5 服务端双保险：
// 模拟 3s 超时强制进入 phaseActive 后，迟到玩家发送匹配当前 transition_seq 的 RoomLoaded，
// 服务端向该玩家单播补发当前 DoorState(DOOR_OPEN) 与 FloorLayout，不打扰已加载队友，且拒绝过期/重复确认。
func TestLateRoomLoadedAfterTimeoutResendsDoorStateAndFloorLayout(t *testing.T) {
	bus := event.NewBus()
	sender := newFakeSender()
	runner, err := tick.NewRunner(tick.Config{Rate: 30})
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}
	mgr := NewManager(Config{
		TickRate:         30,
		SnapshotRate:     15,
		TotalMinorStages: 3,
	}, runner, sender, nil, bus)

	event.Publish(bus, event.GameStarted, event.GameStartedArgs{
		RoomID:     850,
		Seed:       909090,
		PlayerUIDs: []uint64{101, 102},
	})
	sender.drain(101)
	sender.drain(102)

	// 仅 101 确认加载，102 卡在切场景过渡期
	mgr.Route(101, "p1", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_LOADED,
		Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: 1, TransitionSeq: 1}},
	})
	// 步进 90 ticks (3s) 触发超时强制激活（RoleStart 房门立即开启）
	runner.Step(90)

	room := mgr.roomForUID(101)
	if room.phase != phaseActive || !room.doorOpen {
		t.Fatalf("expected phaseActive with doorOpen after 3s timeout, got phase=%v doorOpen=%v", room.phase, room.doorOpen)
	}
	// 清空收件箱，模拟 102 过渡期漏接了 DoorState(DOOR_OPEN)
	sender.drain(101)
	sender.drain(102)

	// 1. 过期 transition_seq 的迟到 RoomLoaded 必须被忽略
	mgr.Route(102, "p2", "c2", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_LOADED,
		Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: 1, TransitionSeq: 999}},
	})
	runner.Step(1)
	for _, m := range sender.drain(102) {
		if m.GetDoorState() != nil || m.GetFloorLayout() != nil {
			t.Fatalf("stale transition_seq must not trigger DoorState/FloorLayout resend: %+v", m)
		}
	}
	sender.drain(101)

	// 2. 匹配当前 transition_seq=1 的迟到 RoomLoaded → 单播补发 DoorState(DOOR_OPEN) 与 FloorLayout 给 102
	mgr.Route(102, "p2", "c2", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_LOADED,
		Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: 1, TransitionSeq: 1}},
	})
	runner.Step(1)

	var gotDoorOpen, gotFloorLayout bool
	for _, m := range sender.drain(102) {
		if ds := m.GetDoorState(); ds != nil && ds.State == knight.DoorStateValue_DOOR_OPEN {
			gotDoorOpen = true
		}
		if fl := m.GetFloorLayout(); fl != nil && fl.CurrentNodeId == 1 && fl.MajorStage == 1 && fl.MinorStage == 1 {
			gotFloorLayout = true
		}
	}
	if !gotDoorOpen || !gotFloorLayout {
		t.Fatalf("late RoomLoaded must unicast DoorState(DOOR_OPEN) and FloorLayout to 102: doorOpen=%v floorLayout=%v",
			gotDoorOpen, gotFloorLayout)
	}
	// 101 不应收到补发
	for _, m := range sender.drain(101) {
		if m.GetDoorState() != nil || m.GetFloorLayout() != nil {
			t.Fatalf("resend must be unicast to late player 102 only, 101 got: %+v", m)
		}
	}

	// 3. 102 重复再发一次 RoomLoaded(seq=1) 不再重复补发
	mgr.Route(102, "p2", "c2", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_LOADED,
		Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: 1, TransitionSeq: 1}},
	})
	runner.Step(1)
	for _, m := range sender.drain(102) {
		if m.GetDoorState() != nil || m.GetFloorLayout() != nil {
			t.Fatalf("duplicate late RoomLoaded must not re-send DoorState/FloorLayout: %+v", m)
		}
	}
}

// TestFloorGraphCoversAllBuiltinTemplatesAcrossSeeds 验证多随机种子生成的小关能自动抽到全部内置房间模板（含扩容房间）。
func TestFloorGraphCoversAllBuiltinTemplatesAcrossSeeds(t *testing.T) {
	seen := make(map[uint32]int, len(builtinMaps))
	for seed := uint64(1); seed <= 200; seed++ {
		for minor := uint32(1); minor <= 3; minor++ {
			f := GenerateFloorGraph(seed*97+13, 1, minor, 3)
			for _, n := range f.Nodes {
				seen[n.MapID]++
			}
		}
	}
	for _, id := range AllMapIDs() {
		if seen[id] == 0 {
			m, _ := GetMap(id)
			t.Fatalf("template map %d (%s, role=%d) was never drawn across 200 seeds x 3 stages", id, m.Name, m.Role)
		}
	}
}
