package world

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
)

// 房间布局烘焙产物（Docs/room-layout-bake.md）：由客户端 Godot 烘焙器从 Room_NNN.tscn 生成，
// 是服务端房间几何 / 门 / 点位的唯一来源。禁止手改，重新烘焙见 knight-dev MCP map_bake。
//
//go:embed data/room_layouts.json
var embeddedRoomLayoutsJSON []byte

// RoomLayoutSchemaVersion 当前支持的 room_layouts.json schema_version。
const RoomLayoutSchemaVersion = 1

// minRoomLayoutCount / minRoomWidth / minRoomHeight 动态房间数量与可变尺寸下限（契约 §2、§7.7）。
const (
	minRoomLayoutCount = 8
	minRoomWidth       = 14
	minRoomHeight      = 12
)

// roomLayoutHash 内嵌布局的 layout_hash（握手一致性校验用）。
var roomLayoutHash string

// LayoutHash 返回服务端内嵌 room_layouts.json 的 layout_hash（Docs/room-layout-bake.md §5）。
func LayoutHash() string { return roomLayoutHash }

type rawRoomLayoutFile struct {
	SchemaVersion  int             `json:"schema_version"`
	TileSizePixels int             `json:"tile_size_pixels"`
	LayoutHash     string          `json:"layout_hash"`
	SourceHash     string          `json:"source_hash"`
	Rooms          []rawRoomLayout `json:"rooms"`
}

type rawRoomLayout struct {
	ID          uint32                  `json:"id"`
	Name        string                  `json:"name"`
	DisplayName string                  `json:"display_name"`
	Role        int                     `json:"role"`
	Width       int                     `json:"width"`
	Height      int                     `json:"height"`
	Solid       []string                `json:"solid"`
	Walls       [][4]float64            `json:"walls"`
	Doors       map[string]rawDoor      `json:"doors"`
	EntrySpawns map[string][][2]float64 `json:"entry_spawns"`
	Enemies     []rawEnemy              `json:"enemies"`
	Pickups     []rawConfigPoint        `json:"pickups"`
	ShopStands  [][2]float64            `json:"shop_stands"`
	Ores        []rawConfigPoint        `json:"ores"`
	PortalZone  *[4]float64             `json:"portal_zone"`
	RewardChest *[2]float64             `json:"reward_chest"`
}

type rawDoor struct {
	Cells    [][2]int     `json:"cells"`
	Blockers [][4]float64 `json:"blockers"`
	Trigger  *[4]float64  `json:"trigger"`
}

type rawEnemy struct {
	Pos      [2]float64 `json:"pos"`
	ConfigID uint32     `json:"config_id"`
	Elite    bool       `json:"elite"`
	Boss     bool       `json:"boss"`
}

type rawConfigPoint struct {
	Pos      [2]float64 `json:"pos"`
	ConfigID uint32     `json:"config_id"`
}

// doorKeys 契约固定的门方向键与掩码映射（遍历顺序 N,S,E,W）。
var doorKeys = []struct {
	Key string
	Dir uint32
}{
	{"N", DoorNorth},
	{"S", DoorSouth},
	{"E", DoorEast},
	{"W", DoorWest},
}

// parseRoomLayouts 解析并校验 room_layouts.json，返回按 id 索引的 MapDef 与 layout_hash。
func parseRoomLayouts(raw []byte) (map[uint32]MapDef, string, error) {
	var file rawRoomLayoutFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, "", fmt.Errorf("decode: %w", err)
	}
	if file.SchemaVersion != RoomLayoutSchemaVersion {
		return nil, "", fmt.Errorf("schema_version=%d, want %d", file.SchemaVersion, RoomLayoutSchemaVersion)
	}
	if file.TileSizePixels <= 0 {
		return nil, "", fmt.Errorf("tile_size_pixels=%d, must be > 0", file.TileSizePixels)
	}
	if want := int(globalCfg.TileSizePixels); want > 0 && file.TileSizePixels != want {
		return nil, "", fmt.Errorf("tile_size_pixels=%d, want %d (globalCfg.TileSizePixels)", file.TileSizePixels, want)
	}
	if strings.TrimSpace(file.LayoutHash) == "" {
		return nil, "", errors.New("layout_hash missing")
	}
	if len(file.Rooms) < minRoomLayoutCount {
		return nil, "", fmt.Errorf("rooms count=%d, must be >= %d", len(file.Rooms), minRoomLayoutCount)
	}
	maps := make(map[uint32]MapDef, len(file.Rooms))
	roleSeen := make(map[RoomRole]bool, int(RolePortal)+1)
	for i, rr := range file.Rooms {
		if rr.ID != uint32(i+1) {
			return nil, "", fmt.Errorf("rooms[%d].id=%d, want %d (ids must be 1..%d ascending)", i, rr.ID, i+1, len(file.Rooms))
		}
		m, err := buildMapDef(rr)
		if err != nil {
			return nil, "", fmt.Errorf("room %d: %w", rr.ID, err)
		}
		maps[m.ID] = m
		roleSeen[m.Role] = true
	}
	for role := RoleStart; role <= RolePortal; role++ {
		if !roleSeen[role] {
			return nil, "", fmt.Errorf("missing required room role %d (each role %d..%d must have at least 1 template)", role, RoleStart, RolePortal)
		}
	}
	return maps, file.LayoutHash, nil
}

func buildMapDef(rr rawRoomLayout) (MapDef, error) {
	if rr.Role < int(RoleStart) || rr.Role > int(RolePortal) {
		return MapDef{}, fmt.Errorf("role=%d out of range", rr.Role)
	}
	if rr.Width < minRoomWidth || rr.Height < minRoomHeight || rr.Width%2 != 0 || rr.Height%2 != 0 {
		return MapDef{}, fmt.Errorf("invalid size %dx%d (must be even and >= %dx%d)", rr.Width, rr.Height, minRoomWidth, minRoomHeight)
	}
	if len(rr.Solid) != rr.Height {
		return MapDef{}, fmt.Errorf("solid rows=%d, want %d", len(rr.Solid), rr.Height)
	}
	for k, row := range rr.Solid {
		if len(row) != rr.Width {
			return MapDef{}, fmt.Errorf("solid row %d len=%d, want %d", k, len(row), rr.Width)
		}
	}
	m := MapDef{
		ID:          rr.ID,
		Name:        rr.Name,
		DisplayName: rr.DisplayName,
		Role:        RoomRole(rr.Role),
		Width:       float32(rr.Width),
		Height:      float32(rr.Height),
		Solid:       append([]string(nil), rr.Solid...),
		Doors:       make(map[uint32]DoorDef, len(doorKeys)),
		EntrySpawns: make(map[uint32][]Vec2, len(doorKeys)+1),
	}

	walls := make([]Rect, 0, len(rr.Walls))
	for i, w := range rr.Walls {
		r, err := rectFromRaw(w)
		if err != nil {
			return MapDef{}, fmt.Errorf("walls[%d]: %w", i, err)
		}
		walls = append(walls, r)
	}
	m.Walls = walls

	for _, dk := range doorKeys {
		rd, ok := rr.Doors[dk.Key]
		if !ok {
			return MapDef{}, fmt.Errorf("door %s missing", dk.Key)
		}
		if rd.Trigger == nil {
			return MapDef{}, fmt.Errorf("door %s trigger missing", dk.Key)
		}
		if len(rd.Blockers) == 0 {
			return MapDef{}, fmt.Errorf("door %s has no blockers", dk.Key)
		}
		trig, err := rectFromRaw(*rd.Trigger)
		if err != nil {
			return MapDef{}, fmt.Errorf("door %s trigger: %w", dk.Key, err)
		}
		d := DoorDef{Trigger: trig, Blockers: make([]Rect, 0, len(rd.Blockers))}
		for i, b := range rd.Blockers {
			br, err := rectFromRaw(b)
			if err != nil {
				return MapDef{}, fmt.Errorf("door %s blockers[%d]: %w", dk.Key, i, err)
			}
			d.Blockers = append(d.Blockers, br)
		}
		for _, c := range rd.Cells {
			d.Cells = append(d.Cells, [2]int32{int32(c[0]), int32(c[1])})
		}
		m.Doors[dk.Dir] = d
	}

	entryKeys := append([]struct {
		Key string
		Dir uint32
	}{{"start", DoorNone}}, doorKeys...)
	for _, ek := range entryKeys {
		pts, ok := rr.EntrySpawns[ek.Key]
		if !ok || len(pts) != 4 {
			return MapDef{}, fmt.Errorf("entry_spawns.%s must have exactly 4 points (got %d)", ek.Key, len(pts))
		}
		spawns := make([]Vec2, 0, len(pts))
		for i, p := range pts {
			v, err := vecFromRaw(p)
			if err != nil {
				return MapDef{}, fmt.Errorf("entry_spawns.%s[%d]: %w", ek.Key, i, err)
			}
			spawns = append(spawns, v)
		}
		m.EntrySpawns[ek.Dir] = spawns
	}

	for i, e := range rr.Enemies {
		v, err := vecFromRaw(e.Pos)
		if err != nil {
			return MapDef{}, fmt.Errorf("enemies[%d]: %w", i, err)
		}
		if !e.Boss && e.ConfigID == 0 {
			return MapDef{}, fmt.Errorf("enemies[%d]: non-boss enemy requires config_id > 0", i)
		}
		m.EnemySpawns = append(m.EnemySpawns, EnemySpawnSpec{Pos: v, ConfigID: e.ConfigID, IsBoss: e.Boss, IsElite: e.Elite})
	}
	for i, p := range rr.Pickups {
		v, err := vecFromRaw(p.Pos)
		if err != nil {
			return MapDef{}, fmt.Errorf("pickups[%d]: %w", i, err)
		}
		m.PickupSpawns = append(m.PickupSpawns, PickupSpawnSpec{Pos: v, ConfigID: p.ConfigID})
	}
	for i, p := range rr.ShopStands {
		v, err := vecFromRaw(p)
		if err != nil {
			return MapDef{}, fmt.Errorf("shop_stands[%d]: %w", i, err)
		}
		m.ShopStands = append(m.ShopStands, v)
	}
	for i, o := range rr.Ores {
		v, err := vecFromRaw(o.Pos)
		if err != nil {
			return MapDef{}, fmt.Errorf("ores[%d]: %w", i, err)
		}
		m.OreSpawns = append(m.OreSpawns, OreSpawnSpec{Pos: v, ConfigID: o.ConfigID})
	}
	if rr.PortalZone != nil {
		pz, err := rectFromRaw(*rr.PortalZone)
		if err != nil {
			return MapDef{}, fmt.Errorf("portal_zone: %w", err)
		}
		m.PortalZone = &pz
	}
	if rr.RewardChest != nil {
		rc, err := vecFromRaw(*rr.RewardChest)
		if err != nil {
			return MapDef{}, fmt.Errorf("reward_chest: %w", err)
		}
		m.RewardChest = &rc
	}

	// 角色必需点位与 0 怪房约束（契约 §7.6，服务端运行时依赖的子集）。
	switch m.Role {
	case RoleStart, RoleSupply, RoleShop, RoleOre, RolePortal:
		if len(m.EnemySpawns) > 0 {
			return MapDef{}, fmt.Errorf("non-combat role %d must not have enemies (got %d)", m.Role, len(m.EnemySpawns))
		}
	}
	switch m.Role {
	case RoleShop:
		if len(m.ShopStands) != 3 {
			return MapDef{}, fmt.Errorf("shop room needs 3 shop_stands (got %d)", len(m.ShopStands))
		}
	case RoleOre:
		if len(m.OreSpawns) == 0 {
			return MapDef{}, errors.New("ore room needs at least 1 ore")
		}
	case RolePortal:
		if m.PortalZone == nil {
			return MapDef{}, errors.New("portal room needs portal_zone")
		}
	case RoleBoss:
		bosses := 0
		for _, e := range m.EnemySpawns {
			if e.IsBoss {
				bosses++
			}
		}
		if bosses != 1 {
			return MapDef{}, fmt.Errorf("boss room needs exactly 1 boss enemy (got %d)", bosses)
		}
	case RoleNormal, RoleElite:
		if len(m.EnemySpawns) == 0 {
			return MapDef{}, errors.New("combat room needs at least 1 enemy")
		}
	}
	return m, nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func rectFromRaw(a [4]float64) (Rect, error) {
	for _, v := range a {
		if !finite(v) || v != math.Trunc(v) {
			return Rect{}, fmt.Errorf("rect %v must be integer-aligned", a)
		}
	}
	if a[0] >= a[2] || a[1] >= a[3] {
		return Rect{}, fmt.Errorf("rect %v has non-positive extent", a)
	}
	return Rect{MinX: float32(a[0]), MinY: float32(a[1]), MaxX: float32(a[2]), MaxY: float32(a[3])}, nil
}

func vecFromRaw(a [2]float64) (Vec2, error) {
	if !finite(a[0]) || !finite(a[1]) {
		return Vec2{}, fmt.Errorf("point %v not finite", a)
	}
	return Vec2{X: float32(a[0]), Y: float32(a[1])}, nil
}

// validateRoomLayoutsTables 交叉校验布局点位的 config_id 与 Luban 配置表。
func validateRoomLayoutsTables(maps map[uint32]MapDef) error {
	for id := uint32(1); id <= uint32(len(maps)); id++ {
		m, ok := maps[id]
		if !ok {
			continue
		}
		for _, e := range m.EnemySpawns {
			if !e.IsBoss {
				if e.ConfigID == 0 {
					return fmt.Errorf("room %d non-boss enemy config_id=0", id)
				}
				if _, ok := enemyConfigs[e.ConfigID]; !ok {
					return fmt.Errorf("room %d enemy config_id=%d missing from tbenemyconfig.json", id, e.ConfigID)
				}
			} else if e.ConfigID != 0 {
				if _, ok := enemyConfigs[e.ConfigID]; !ok {
					return fmt.Errorf("room %d boss enemy config_id=%d missing from tbenemyconfig.json", id, e.ConfigID)
				}
			}
		}
		for _, o := range m.OreSpawns {
			if _, ok := destructibleConfigs[o.ConfigID]; !ok {
				return fmt.Errorf("room %d ore config_id=%d missing from tbdestructibleconfig.json", id, o.ConfigID)
			}
		}
		for _, p := range m.PickupSpawns {
			if _, ok := itemConfigs[p.ConfigID]; !ok {
				return fmt.Errorf("room %d pickup config_id=%d missing from tbitemconfig.json", id, p.ConfigID)
			}
		}
	}
	return nil
}

// initBuiltinMaps 从内嵌 room_layouts.json 构建内置房间表；数据非法直接 panic（启动即失败）。
func initBuiltinMaps() {
	maps, hash, err := parseRoomLayouts(embeddedRoomLayoutsJSON)
	if err != nil {
		panic(fmt.Sprintf("world: failed to load embedded room_layouts.json: %v", err))
	}
	if err := validateRoomLayoutsTables(maps); err != nil {
		panic(fmt.Sprintf("world: room_layouts.json %v", err))
	}
	builtinMaps = maps
	roomLayoutHash = hash
}
