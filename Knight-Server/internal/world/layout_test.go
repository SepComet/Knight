package world

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	knight "knight-server/protogen"
)

// mutateLayout 解析内嵌布局为通用 JSON，应用 fn 后重新序列化（用于构造非法布局）。
func mutateLayout(t *testing.T, fn func(root map[string]any)) []byte {
	t.Helper()
	var root map[string]any
	if err := json.Unmarshal(embeddedRoomLayoutsJSON, &root); err != nil {
		t.Fatalf("unmarshal embedded layout: %v", err)
	}
	fn(root)
	raw, err := json.Marshal(root)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return raw
}

func layoutRoom(root map[string]any, idx int) map[string]any {
	return root["rooms"].([]any)[idx].(map[string]any)
}

func TestEmbeddedRoomLayoutsParse(t *testing.T) {
	maps, hash, err := parseRoomLayouts(embeddedRoomLayoutsJSON)
	if err != nil {
		t.Fatalf("embedded room_layouts.json invalid: %v", err)
	}
	if hash == "" || hash != LayoutHash() {
		t.Fatalf("layout hash = %q, LayoutHash() = %q", hash, LayoutHash())
	}
	if len(maps) < minRoomLayoutCount {
		t.Fatalf("maps = %d, want >= %d", len(maps), minRoomLayoutCount)
	}
	for id := uint32(1); id <= uint32(len(maps)); id++ {
		if maps[id].ID != id {
			t.Fatalf("map %d missing", id)
		}
	}
	roleSeen := make(map[RoomRole]int)
	for _, m := range maps {
		roleSeen[m.Role]++
	}
	for role := RoleStart; role <= RolePortal; role++ {
		if roleSeen[role] == 0 {
			t.Fatalf("role %d has 0 templates", role)
		}
	}
}

func TestParseRoomLayoutsRejectsInvalid(t *testing.T) {
	cases := []struct {
		name string
		fn   func(root map[string]any)
		want string
	}{
		{"schema version", func(r map[string]any) { r["schema_version"] = 2 }, "schema_version"},
		{"tile size zero", func(r map[string]any) { r["tile_size_pixels"] = 0 }, "tile_size_pixels"},
		{"tile size mismatch", func(r map[string]any) { r["tile_size_pixels"] = 16 }, "tile_size_pixels"},
		{"missing hash", func(r map[string]any) { r["layout_hash"] = "" }, "layout_hash"},
		{"id gap", func(r map[string]any) { layoutRoom(r, 4)["id"] = 42 }, "ids must be 1.."},
		{"room count", func(r map[string]any) { r["rooms"] = r["rooms"].([]any)[:minRoomLayoutCount-1] }, "rooms count"},
		{"missing required role", func(r map[string]any) { layoutRoom(r, int(PortalMapID-1))["role"] = int(RoleStart) }, "missing required room role"},
		{"odd width", func(r map[string]any) { layoutRoom(r, 0)["width"] = 29 }, "must be even"},
		{"odd height", func(r map[string]any) { layoutRoom(r, 0)["height"] = 19 }, "must be even"},
		{"width too small", func(r map[string]any) { layoutRoom(r, 0)["width"] = 12 }, "invalid size"},
		{"height too small", func(r map[string]any) { layoutRoom(r, 0)["height"] = 10 }, "invalid size"},
		{"missing door", func(r map[string]any) { delete(layoutRoom(r, 0)["doors"].(map[string]any), "E") }, "door E missing"},
		{"non-integer wall", func(r map[string]any) {
			walls := layoutRoom(r, 2)["walls"].([]any)
			walls[0] = []any{0, 0, 1.5, 1}
		}, "integer-aligned"},
		{"entry spawn count", func(r map[string]any) {
			es := layoutRoom(r, 1)["entry_spawns"].(map[string]any)
			es["N"] = es["N"].([]any)[:3]
		}, "entry_spawns.N"},
		{"non-boss enemy config 0", func(r map[string]any) {
			enemies := layoutRoom(r, 1)["enemies"].([]any)
			enemies[0].(map[string]any)["config_id"] = 0
		}, "non-boss enemy requires config_id > 0"},
		{"enemy in start room", func(r map[string]any) {
			layoutRoom(r, 0)["enemies"] = []any{map[string]any{"pos": []any{15.0, 10.0}, "config_id": 1, "elite": false, "boss": false}}
		}, "non-combat role"},
		{"enemy in supply room", func(r map[string]any) {
			layoutRoom(r, 5)["enemies"] = []any{map[string]any{"pos": []any{15.0, 10.0}, "config_id": 1, "elite": false, "boss": false}}
		}, "non-combat role"},
		{"enemy in shop room", func(r map[string]any) {
			layoutRoom(r, int(ShopMapID-1))["enemies"] = []any{map[string]any{"pos": []any{15.0, 10.0}, "config_id": 1, "elite": false, "boss": false}}
		}, "non-combat role"},
		{"enemy in ore room", func(r map[string]any) {
			layoutRoom(r, int(OreMapID-1))["enemies"] = []any{map[string]any{"pos": []any{15.0, 10.0}, "config_id": 1, "elite": false, "boss": false}}
		}, "non-combat role"},
		{"enemy in portal room", func(r map[string]any) {
			layoutRoom(r, int(PortalMapID-1))["enemies"] = []any{map[string]any{"pos": []any{15.0, 10.0}, "config_id": 1, "elite": false, "boss": false}}
		}, "non-combat role"},
		{"shop stands", func(r map[string]any) { layoutRoom(r, int(ShopMapID-1))["shop_stands"] = []any{} }, "shop_stands"},
		{"portal zone", func(r map[string]any) { layoutRoom(r, int(PortalMapID-1))["portal_zone"] = nil }, "portal_zone"},
		{"solid rows", func(r map[string]any) {
			room := layoutRoom(r, 0)
			rows := room["solid"].([]any)
			room["solid"] = rows[:len(rows)-1]
		}, "solid rows"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := parseRoomLayouts(mutateLayout(t, tc.fn))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want containing %q", err, tc.want)
			}
		})
	}
}

func TestParseRoomLayoutsDynamicCountAndSmallEvenSize(t *testing.T) {
	// 1. 扩充房间数（>12）应自动通过校验并完整解析
	expanded := mutateLayout(t, func(root map[string]any) {
		rooms := root["rooms"].([]any)
		clone := func(src map[string]any, newID int) map[string]any {
			raw, _ := json.Marshal(src)
			var dst map[string]any
			_ = json.Unmarshal(raw, &dst)
			dst["id"] = newID
			dst["name"] = "extra"
			return dst
		}
		rooms = append(rooms,
			clone(rooms[1].(map[string]any), len(rooms)+1),
			clone(rooms[int(ShopMapID-1)].(map[string]any), len(rooms)+2),
		)
		root["rooms"] = rooms
	})
	maps, _, err := parseRoomLayouts(expanded)
	if err != nil {
		t.Fatalf("expanded rooms should parse cleanly: %v", err)
	}
	wantCount := len(builtinMaps) + 2
	if len(maps) != wantCount {
		t.Fatalf("expanded maps = %d, want %d", len(maps), wantCount)
	}

	// 2. 最小合法偶数尺寸（14x12）应通过校验
	small := mutateLayout(t, func(root map[string]any) {
		room := layoutRoom(root, 0)
		room["width"] = minRoomWidth
		room["height"] = minRoomHeight
		rows := make([]any, minRoomHeight)
		for i := range rows {
			rows[i] = strings.Repeat(".", minRoomWidth)
		}
		room["solid"] = rows
	})
	smallMaps, _, err := parseRoomLayouts(small)
	if err != nil {
		t.Fatalf("min even size %dx%d should parse cleanly: %v", minRoomWidth, minRoomHeight, err)
	}
	if smallMaps[1].Width != float32(minRoomWidth) || smallMaps[1].Height != float32(minRoomHeight) {
		t.Fatalf("small room size = %.0fx%.0f, want %dx%d", smallMaps[1].Width, smallMaps[1].Height, minRoomWidth, minRoomHeight)
	}
}

func TestValidateRoomLayoutsTablesRejectsUnknownEnemyConfig(t *testing.T) {
	base, _, err := parseRoomLayouts(embeddedRoomLayoutsJSON)
	if err != nil {
		t.Fatalf("parse embedded: %v", err)
	}
	if err := validateRoomLayoutsTables(base); err != nil {
		t.Fatalf("embedded tables valid failed: %v", err)
	}
	if len(base[Map1ID].EnemySpawns) != 0 {
		t.Fatalf("start room (Map 1) should have 0 enemies, got %d", len(base[Map1ID].EnemySpawns))
	}

	// 非 Boss 怪物引用未知 config_id
	badNormal := make(map[uint32]MapDef, len(base))
	for k, v := range base {
		badNormal[k] = v
	}
	m2 := badNormal[2]
	m2.EnemySpawns = append([]EnemySpawnSpec(nil), m2.EnemySpawns...)
	m2.EnemySpawns[0].ConfigID = 9999
	badNormal[2] = m2
	if err := validateRoomLayoutsTables(badNormal); err == nil || !strings.Contains(err.Error(), "tbenemyconfig.json") {
		t.Fatalf("expected unknown enemy config error, got %v", err)
	}

	// Boss 非 0 config_id 引用未知配置
	badBoss := make(map[uint32]MapDef, len(base))
	for k, v := range base {
		badBoss[k] = v
	}
	m9 := badBoss[BossMapID]
	m9.EnemySpawns = append([]EnemySpawnSpec(nil), m9.EnemySpawns...)
	m9.EnemySpawns[0].ConfigID = 9999
	badBoss[BossMapID] = m9
	if err := validateRoomLayoutsTables(badBoss); err == nil || !strings.Contains(err.Error(), "boss enemy config_id=9999") {
		t.Fatalf("expected unknown boss config error, got %v", err)
	}
}

// TestActiveWallsDoorBlockerRule 验证契约 §4：walls 按序 + 生效挡板按 N,S,E,W 追加，
// 生效条件 (doorsMask&dir)==0 || !doorOpen。
func TestActiveWallsDoorBlockerRule(t *testing.T) {
	m, _ := GetMap(2)
	all := DoorNorth | DoorSouth | DoorEast | DoorWest
	concat := func(dirs ...uint32) []Rect {
		out := append([]Rect(nil), m.Walls...)
		for _, d := range dirs {
			out = append(out, m.Doors[d].Blockers...)
		}
		return out
	}
	if got := m.ActiveWalls(all, false); !slices.Equal(got, concat(DoorNorth, DoorSouth, DoorEast, DoorWest)) {
		t.Fatalf("all doors closed: got %v", got)
	}
	if got := m.ActiveWalls(all, true); !slices.Equal(got, m.Walls) {
		t.Fatalf("all doors open: got %v", got)
	}
	if got := m.ActiveWalls(DoorNorth|DoorEast, true); !slices.Equal(got, concat(DoorSouth, DoorWest)) {
		t.Fatalf("N|E open: got %v", got)
	}
	if got := m.ActiveWalls(DoorNone, true); !slices.Equal(got, concat(DoorNorth, DoorSouth, DoorEast, DoorWest)) {
		t.Fatalf("no neighbors: got %v", got)
	}
}

// newDoorTestRoom 构造 1 人房间：当前节点为 mapID，仅在 linkDirs 方向挂邻居（Map 6 补给房），并完成加载激活。
func newDoorTestRoom(t *testing.T, mapID uint32, linkDirs ...uint32) (*Room, *PlayerEntity) {
	t.Helper()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             900,
		seed:               77,
		playerUIDs:         []uint64{101},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 30,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          newFakeSender(),
	}, mapID)
	cur := room.floor.CurrentNode()
	cur.DoorsMask = DoorNone
	cur.Neighbors = map[uint32]uint32{}
	for _, d := range linkDirs {
		linkNeighbor(room, d, 6)
	}
	room.handleRoomLoaded(101, mapID)
	if room.phase != phaseActive {
		t.Fatalf("room not active")
	}
	return room, room.byUID[101]
}

// walkNorth 让玩家从北门洞正下方持续向上移动最多 n tick；返回是否发生切房。
func walkNorth(room *Room, p *PlayerEntity, n int) bool {
	trig, _ := room.mapDef.DoorTrigger(DoorNorth)
	p.Pos = resolveCollisions(Vec2{X: (trig.MinX + trig.MaxX) / 2, Y: trig.MinY - 1.5}, room.playerRadius, room.geom)
	startSeq := room.transitionSeq
	for i := 1; i <= n; i++ {
		p.PendingInputs = append(p.PendingInputs, &knight.InputCmd{Seq: p.LastInputSeq + 1, MoveY: 1, AimAngle: 90})
		room.Tick(time.Second / 30)
		if room.transitionSeq != startSeq {
			return true
		}
	}
	return false
}

func TestOpenDoorWalkIntoDoorwayTriggersTransition(t *testing.T) {
	room, p := newDoorTestRoom(t, 6, DoorNorth)
	if !room.doorOpen {
		t.Fatal("supply room door should be open")
	}
	trig, _ := room.mapDef.DoorTrigger(DoorNorth)
	if !walkNorth(room, p, 120) {
		t.Fatalf("walking into open north doorway did not transition; pos=%+v trigger=%+v", p.Pos, trig)
	}
	if room.phase != phaseLoading || room.entryDir != DoorSouth || room.mapDef.ID != 6 {
		t.Fatalf("unexpected transition state: phase=%v entry=%d map=%d", room.phase, room.entryDir, room.mapDef.ID)
	}
	// 切房后新房处于加载期、门关闭 → 全部挡板生效
	if want := room.mapDef.ClosedGeom().Walls; !slices.Equal(room.geom.Walls, want) {
		t.Fatalf("geom after transition should have all blockers active")
	}
}

func TestClosedDoorBlocksPlayer(t *testing.T) {
	// Map 2 普通战斗房：有邻居但怪物存活 → 门锁 → 北门挡板生效
	room, p := newDoorTestRoom(t, 2, DoorNorth)
	if room.doorOpen {
		t.Fatal("combat room door should be locked while enemies alive")
	}
	for _, e := range room.enemies {
		e.Pos = Vec2{X: 3, Y: 3} // 远离测试路径
		e.MoveSpeed = 0
	}
	p.InvulnTimer = 100
	trig, _ := room.mapDef.DoorTrigger(DoorNorth)
	if walkNorth(room, p, 90) {
		t.Fatal("closed door must not transition")
	}
	if p.Pos.Y+room.playerRadius > trig.MinY+1e-3 {
		t.Fatalf("player penetrated closed north door: pos=%+v blocker minY=%.2f", p.Pos, trig.MinY)
	}
}

func TestNoNeighborDoorBlocksPlayer(t *testing.T) {
	// Map 6 补给房门已开，但北侧无邻居 → 北门挡板依旧生效
	room, p := newDoorTestRoom(t, 6, DoorEast)
	if !room.doorOpen {
		t.Fatal("supply room door should be open")
	}
	trig, _ := room.mapDef.DoorTrigger(DoorNorth)
	if walkNorth(room, p, 90) {
		t.Fatal("door without neighbor must not transition")
	}
	if p.Pos.Y+room.playerRadius > trig.MinY+1e-3 {
		t.Fatalf("player penetrated no-neighbor north door: pos=%+v blocker minY=%.2f", p.Pos, trig.MinY)
	}
}

// fireNorth 从北门洞正下方向上发射一枚玩家子弹，推进到子弹销毁，返回销毁时坐标。
func fireNorth(t *testing.T, room *Room, p *PlayerEntity) Vec2 {
	t.Helper()
	trig, _ := room.mapDef.DoorTrigger(DoorNorth)
	proj := &ProjectileEntity{
		EntityID:      room.allocEntityID(),
		OwnerID:       p.EntityID,
		OwnerUID:      p.UID,
		FromPlayer:    true,
		Pos:           Vec2{X: (trig.MinX + trig.MaxX) / 2, Y: trig.MinY - 2},
		Vel:           Vec2{X: 0, Y: 9},
		Facing:        90,
		Damage:        1,
		Radius:        0.15,
		RemainingDist: 40,
		PierceLeft:    1,
	}
	room.projectiles = append(room.projectiles, proj)
	for i := 0; i < 90; i++ {
		room.tickProjectiles(1.0 / 30.0)
		if !slices.Contains(room.projectiles, proj) {
			return proj.Pos
		}
	}
	t.Fatal("projectile never despawned")
	return Vec2{}
}

func TestProjectilesStopAtClosedDoors(t *testing.T) {
	closedRoom, p := newDoorTestRoom(t, 2, DoorNorth) // 门锁
	closedRoom.enemies = nil
	trig, _ := closedRoom.mapDef.DoorTrigger(DoorNorth)
	hit := fireNorth(t, closedRoom, p)
	if hit.Y > trig.MinY+0.5 {
		t.Fatalf("projectile passed closed door: despawn pos=%+v, door minY=%.2f", hit, trig.MinY)
	}

	openRoom, p2 := newDoorTestRoom(t, 6, DoorNorth) // 门开 + 有邻居
	openTrig, _ := openRoom.mapDef.DoorTrigger(DoorNorth)
	hit = fireNorth(t, openRoom, p2)
	if hit.Y <= openTrig.MinY+0.5 {
		t.Fatalf("projectile should fly through open doorway: despawn pos=%+v, door minY=%.2f", hit, openTrig.MinY)
	}
}
