// Package world 实现服务端权威战斗世界与地牢房间模拟（Docs/protocol.md §5.4~§6.2，消息域 64~127）。
//
// 并发模型（对齐 internal/tick）：
//   - Manager 在 gate goroutine 上接收消息（Route）与大厅事件（GameStarted/MemberLeft）；
//   - 每个对局 Room 作为 tick.Tickable 注册到 tick.Runner，其内部状态仅在模拟 goroutine 上读写，无锁；
//   - 跨 goroutine 投递（RoomLoaded / InputBatch / 玩家离场）统一经 runner.Post 在 tick 边界串行执行。
package world

import "math/rand/v2"

// Vec2 二维世界坐标（单位 = 地面 tile；+X 向右，+Y 向上，见 Docs/protocol.md §8）。
type Vec2 struct {
	X float32
	Y float32
}

// Rect 轴对齐包围盒（AABB），用于房间边界、墙体碰撞与出口触发区。
type Rect struct {
	MinX float32
	MinY float32
	MaxX float32
	MaxY float32
}

// RoomRole 预制房间模板角色分类（双端严格对齐 0..7）。
type RoomRole uint8

const (
	RoleStart  RoomRole = iota // 0: 出生/前厅房
	RoleNormal                 // 1: 普通战斗房
	RoleSupply                 // 2: 补给宝箱房（0 怪，进房门即开）
	RoleElite                  // 3: 精英战斗房
	RoleBoss                   // 4: Boss 房
	RoleShop                   // 5: 地牢商店房（0 怪，3 商品展台）
	RoleOre                    // 6: 矿石资源房（0 怪，金币矿+能量矿）
	RolePortal                 // 7: 传送门终点房（0 怪，中央传送门切下一小关）
)

// 四向门掩码（+X=东 E，+Y=北 N，双端严格一致）。
const (
	DoorNone  uint32 = 0
	DoorNorth uint32 = 1 << 0 // 1: 北 (x, y+1)
	DoorSouth uint32 = 1 << 1 // 2: 南 (x, y-1)
	DoorEast  uint32 = 1 << 2 // 4: 东 (x+1, y)
	DoorWest  uint32 = 1 << 3 // 8: 西 (x-1, y)
)

// AllDoorDirs 固定遍历顺序的四向门常量，确保确定性行为。
var AllDoorDirs = []uint32{DoorNorth, DoorSouth, DoorEast, DoorWest}

// OppositeDoor 返回方向门的对侧方向（进入目标房时的入口方向）。
func OppositeDoor(dir uint32) uint32 {
	switch dir {
	case DoorNorth:
		return DoorSouth
	case DoorSouth:
		return DoorNorth
	case DoorEast:
		return DoorWest
	case DoorWest:
		return DoorEast
	default:
		return DoorNone
	}
}

// DoorDelta 返回方向门在 2D 网格中的坐标增量（+X 东，+Y 北）。
func DoorDelta(dir uint32) (dx, dy int32) {
	switch dir {
	case DoorNorth:
		return 0, 1
	case DoorSouth:
		return 0, -1
	case DoorEast:
		return 1, 0
	case DoorWest:
		return -1, 0
	default:
		return 0, 0
	}
}

// DoorTriggerZone 返回指定方向的门触发区 AABB（位于 [1,29]×[1,19] 可行走区域内侧）。
func DoorTriggerZone(dir uint32) (Rect, bool) {
	switch dir {
	case DoorNorth:
		return northDoorTriggerZone, true
	case DoorSouth:
		return southDoorTriggerZone, true
	case DoorEast:
		return eastDoorTriggerZone, true
	case DoorWest:
		return westDoorTriggerZone, true
	default:
		return Rect{}, false
	}
}

// EntrySpawnsForDir 返回按入口方向进入目标房时的 4 个不重叠玩家出生点（均位于对应门触发区外侧，防止回弹）。
func EntrySpawnsForDir(entryDir uint32) []Vec2 {
	switch entryDir {
	case DoorNorth:
		return northEntrySpawns
	case DoorSouth:
		return southEntrySpawns
	case DoorEast:
		return eastEntrySpawns
	case DoorWest:
		return westEntrySpawns
	default:
		return startEntrySpawns
	}
}

// EnemySpawnSpec 房间内怪物/Boss 出生配置。
type EnemySpawnSpec struct {
	Pos      Vec2
	ConfigID uint32
	IsBoss   bool
	IsElite  bool
}

// PickupSpawnSpec 房间内初始道具配置。
type PickupSpawnSpec struct {
	Pos      Vec2
	ConfigID uint32
}

// MapDef 单个地牢房间的几何、出生点、怪物/道具与出口区定义（世界单位 = tile）。
type MapDef struct {
	ID           uint32
	Name         string
	Role         RoomRole
	Width        float32
	Height       float32
	Walls        []Rect // 外围边界墙 + 内部障碍墙
	Spawns       []Vec2 // 玩家出生点列表（按加入顺序分配）
	ExitZone     Rect   // 出口触发区域（右侧中央门）
	EnemySpawns  []EnemySpawnSpec
	PickupSpawns []PickupSpawnSpec
}

// 内置关键预制房模板 ID。
const (
	Map1ID      uint32 = 1
	BossMapID   uint32 = 9
	ShopMapID   uint32 = 10
	OreMapID    uint32 = 11
	PortalMapID uint32 = 12
)

var (
	// 统一 30×20 外围 1 tile 厚边界墙，围出 [1, 29] × [1, 19] 可行走区域。
	outerBoundaryWalls = []Rect{
		{MinX: 0, MinY: 0, MaxX: 30, MaxY: 1},   // 底墙
		{MinX: 0, MinY: 19, MaxX: 30, MaxY: 20}, // 顶墙
		{MinX: 0, MinY: 0, MaxX: 1, MaxY: 20},   // 左墙
		{MinX: 29, MinY: 0, MaxX: 30, MaxY: 20}, // 右墙
	}

	// 四向门触发区（与客户端 BattleMapCatalog 100% 同构）。
	northDoorTriggerZone = Rect{MinX: 13.5, MinY: 16.5, MaxX: 16.5, MaxY: 19.0}
	southDoorTriggerZone = Rect{MinX: 13.5, MinY: 1.0, MaxX: 16.5, MaxY: 3.5}
	eastDoorTriggerZone  = Rect{MinX: 26.5, MinY: 8.5, MaxX: 29.0, MaxY: 11.5}
	westDoorTriggerZone  = Rect{MinX: 1.0, MinY: 8.5, MaxX: 3.5, MaxY: 11.5}

	// RolePortal 中央传送门触发区（3×3，中心 (15, 10)）。
	PortalTriggerZone = Rect{MinX: 13.5, MinY: 8.5, MaxX: 16.5, MaxY: 11.5}

	// 兼容旧线性模式的右侧默认出口区域。
	defaultExitZone = eastDoorTriggerZone

	// 各入口方向 4 人出生点（均严格位于对应方向门触发区外侧，防切房回弹）。
	startEntrySpawns = []Vec2{
		{X: 4.0, Y: 12.0},
		{X: 4.0, Y: 8.0},
		{X: 6.0, Y: 12.0},
		{X: 6.0, Y: 8.0},
	}
	northEntrySpawns = []Vec2{
		{X: 14.2, Y: 15.6},
		{X: 15.8, Y: 15.6},
		{X: 14.2, Y: 14.8},
		{X: 15.8, Y: 14.8},
	}
	southEntrySpawns = []Vec2{
		{X: 14.2, Y: 4.4},
		{X: 15.8, Y: 4.4},
		{X: 14.2, Y: 5.2},
		{X: 15.8, Y: 5.2},
	}
	eastEntrySpawns = []Vec2{
		{X: 25.5, Y: 10.8},
		{X: 25.5, Y: 9.2},
		{X: 24.5, Y: 10.8},
		{X: 24.5, Y: 9.2},
	}
	westEntrySpawns = []Vec2{
		{X: 4.5, Y: 10.8},
		{X: 4.5, Y: 9.2},
		{X: 5.5, Y: 10.8},
		{X: 5.5, Y: 9.2},
	}

	// 通用左侧安全出生点。
	defaultSpawns = []Vec2{
		{X: 3, Y: 11.5},
		{X: 3, Y: 8.5},
		{X: 5, Y: 11.5},
		{X: 5, Y: 8.5},
	}
)

func withOuterWalls(inner ...Rect) []Rect {
	walls := make([]Rect, 0, len(outerBoundaryWalls)+len(inner))
	walls = append(walls, outerBoundaryWalls...)
	walls = append(walls, inner...)
	return walls
}

// map1Def Map 1（出生前厅，保留 M1/M2 原障碍与出生点几何完全兼容）。
var map1Def = MapDef{
	ID:     1,
	Name:   "Entry Hall",
	Role:   RoleStart,
	Width:  30,
	Height: 20,
	Walls: withOuterWalls(
		Rect{MinX: 10, MinY: 9, MaxX: 11, MaxY: 15},  // 左中竖墙
		Rect{MinX: 15, MinY: 8, MaxX: 20, MaxY: 9},   // 中下横墙
		Rect{MinX: 23, MinY: 11, MaxX: 24, MaxY: 15}, // 右上竖墙
	),
	Spawns: []Vec2{
		{X: 4, Y: 12},
		{X: 4, Y: 8},
		{X: 6, Y: 12},
		{X: 6, Y: 8},
	},
	ExitZone: defaultExitZone,
	EnemySpawns: []EnemySpawnSpec{
		{Pos: Vec2{X: 18, Y: 14}, ConfigID: EnemyConfigMelee},
		{Pos: Vec2{X: 21, Y: 6}, ConfigID: EnemyConfigMelee},
	},
}

var builtinMaps = map[uint32]MapDef{
	1: map1Def,
	2: {
		ID:       2,
		Name:     "Four Pillars Temple",
		Role:     RoleNormal,
		Width:    30,
		Height:   20,
		Walls: withOuterWalls(
			Rect{MinX: 9, MinY: 13, MaxX: 11, MaxY: 15},
			Rect{MinX: 9, MinY: 5, MaxX: 11, MaxY: 7},
			Rect{MinX: 19, MinY: 13, MaxX: 21, MaxY: 15},
			Rect{MinX: 19, MinY: 5, MaxX: 21, MaxY: 7},
		),
		Spawns:   defaultSpawns,
		ExitZone: defaultExitZone,
		EnemySpawns: []EnemySpawnSpec{
			{Pos: Vec2{X: 15, Y: 14}, ConfigID: EnemyConfigMelee},
			{Pos: Vec2{X: 15, Y: 6}, ConfigID: EnemyConfigKamikaze},
			{Pos: Vec2{X: 23, Y: 10}, ConfigID: EnemyConfigRanged},
		},
	},
	3: {
		ID:       3,
		Name:     "Cross Corridor",
		Role:     RoleNormal,
		Width:    30,
		Height:   20,
		Walls: withOuterWalls(
			Rect{MinX: 14, MinY: 11, MaxX: 16, MaxY: 13.5},
			Rect{MinX: 14, MinY: 6.5, MaxX: 16, MaxY: 9},
			Rect{MinX: 9, MinY: 9, MaxX: 13, MaxY: 11},
			Rect{MinX: 17, MinY: 9, MaxX: 21, MaxY: 11},
		),
		Spawns:   defaultSpawns,
		ExitZone: defaultExitZone,
		EnemySpawns: []EnemySpawnSpec{
			{Pos: Vec2{X: 19, Y: 15}, ConfigID: EnemyConfigMelee},
			{Pos: Vec2{X: 19, Y: 5}, ConfigID: EnemyConfigSniper},
			{Pos: Vec2{X: 24, Y: 10}, ConfigID: EnemyConfigTurret},
		},
	},
	4: {
		ID:       4,
		Name:     "Twin Wings",
		Role:     RoleNormal,
		Width:    30,
		Height:   20,
		Walls: withOuterWalls(
			Rect{MinX: 8, MinY: 13, MaxX: 14, MaxY: 14},
			Rect{MinX: 16, MinY: 6, MaxX: 22, MaxY: 7},
			Rect{MinX: 12, MinY: 9, MaxX: 18, MaxY: 10},
		),
		Spawns:   defaultSpawns,
		ExitZone: defaultExitZone,
		EnemySpawns: []EnemySpawnSpec{
			{Pos: Vec2{X: 17, Y: 15}, ConfigID: EnemyConfigPriest},
			{Pos: Vec2{X: 22, Y: 12}, ConfigID: EnemyConfigMelee},
			{Pos: Vec2{X: 22, Y: 4}, ConfigID: EnemyConfigSniper},
		},
	},
	5: {
		ID:       5,
		Name:     "U-Fortress",
		Role:     RoleNormal,
		Width:    30,
		Height:   20,
		Walls: withOuterWalls(
			Rect{MinX: 11, MinY: 6, MaxX: 12, MaxY: 14},
			Rect{MinX: 12, MinY: 13, MaxX: 19, MaxY: 14},
			Rect{MinX: 12, MinY: 6, MaxX: 19, MaxY: 7},
		),
		Spawns:   defaultSpawns,
		ExitZone: defaultExitZone,
		EnemySpawns: []EnemySpawnSpec{
			{Pos: Vec2{X: 16, Y: 10}, ConfigID: EnemyConfigTurret},
			{Pos: Vec2{X: 22, Y: 15}, ConfigID: EnemyConfigKamikaze},
			{Pos: Vec2{X: 22, Y: 5}, ConfigID: EnemyConfigRanged},
		},
	},
	6: {
		ID:       6,
		Name:     "Fountain Shrine",
		Role:     RoleSupply,
		Width:    30,
		Height:   20,
		Walls: withOuterWalls(
			Rect{MinX: 11, MinY: 13, MaxX: 13, MaxY: 15},
			Rect{MinX: 17, MinY: 13, MaxX: 19, MaxY: 15},
			Rect{MinX: 11, MinY: 5, MaxX: 13, MaxY: 7},
			Rect{MinX: 17, MinY: 5, MaxX: 19, MaxY: 7},
		),
		Spawns:   defaultSpawns,
		ExitZone: defaultExitZone,
		PickupSpawns: []PickupSpawnSpec{
			{Pos: Vec2{X: 15, Y: 11.5}, ConfigID: PickupConfigHealth},
			{Pos: Vec2{X: 15, Y: 8.5}, ConfigID: PickupConfigShield},
			{Pos: Vec2{X: 18, Y: 10}, ConfigID: PickupConfigWeaponBase + WeaponConfigPlasma},
		},
	},
	7: {
		ID:       7,
		Name:     "Armory Vault",
		Role:     RoleSupply,
		Width:    30,
		Height:   20,
		Walls: withOuterWalls(
			Rect{MinX: 9, MinY: 14, MaxX: 12, MaxY: 15},
			Rect{MinX: 18, MinY: 14, MaxX: 21, MaxY: 15},
			Rect{MinX: 9, MinY: 5, MaxX: 12, MaxY: 6},
			Rect{MinX: 18, MinY: 5, MaxX: 21, MaxY: 6},
		),
		Spawns:   defaultSpawns,
		ExitZone: defaultExitZone,
		PickupSpawns: []PickupSpawnSpec{
			{Pos: Vec2{X: 14, Y: 10}, ConfigID: PickupConfigAtkBuff},
			{Pos: Vec2{X: 17, Y: 10}, ConfigID: PickupConfigHealth},
			{Pos: Vec2{X: 20, Y: 10}, ConfigID: PickupConfigWeaponBase + WeaponConfigSniper},
		},
	},
	8: {
		ID:       8,
		Name:     "Gladiator Altar",
		Role:     RoleElite,
		Width:    30,
		Height:   20,
		Walls: withOuterWalls(
			Rect{MinX: 8, MinY: 14, MaxX: 10, MaxY: 16},
			Rect{MinX: 20, MinY: 14, MaxX: 22, MaxY: 16},
			Rect{MinX: 8, MinY: 4, MaxX: 10, MaxY: 6},
			Rect{MinX: 20, MinY: 4, MaxX: 22, MaxY: 6},
			Rect{MinX: 14, MinY: 9, MaxX: 16, MaxY: 11},
		),
		Spawns:   defaultSpawns,
		ExitZone: defaultExitZone,
		EnemySpawns: []EnemySpawnSpec{
			{Pos: Vec2{X: 18, Y: 13}, ConfigID: EnemyConfigElite, IsElite: true},
			{Pos: Vec2{X: 18, Y: 7}, ConfigID: EnemyConfigPriest},
			{Pos: Vec2{X: 24, Y: 14}, ConfigID: EnemyConfigRanged, IsElite: true},
			{Pos: Vec2{X: 24, Y: 6}, ConfigID: EnemyConfigSniper},
		},
	},
	9: {
		ID:       9,
		Name:     "Lava Throne",
		Role:     RoleBoss,
		Width:    30,
		Height:   20,
		Walls: withOuterWalls(
			Rect{MinX: 10, MinY: 13, MaxX: 12, MaxY: 16},
			Rect{MinX: 10, MinY: 4, MaxX: 12, MaxY: 7},
			Rect{MinX: 20, MinY: 13, MaxX: 22, MaxY: 16},
			Rect{MinX: 20, MinY: 4, MaxX: 22, MaxY: 7},
		),
		Spawns:   defaultSpawns,
		ExitZone: defaultExitZone,
		EnemySpawns: []EnemySpawnSpec{
			// ConfigID=0 + IsBoss=true：进房时按 seed % 2 确定性选择 101(地牢领主) 或 102(虚空大法师)
			{Pos: Vec2{X: 22, Y: 10}, ConfigID: 0, IsBoss: true},
		},
	},
	10: {
		ID:     10,
		Name:   "Dungeon Shop",
		Role:   RoleShop,
		Width:  30,
		Height: 20,
		Walls: withOuterWalls(
			Rect{MinX: 7, MinY: 14, MaxX: 9, MaxY: 16},
			Rect{MinX: 21, MinY: 14, MaxX: 23, MaxY: 16},
			Rect{MinX: 7, MinY: 4, MaxX: 9, MaxY: 6},
			Rect{MinX: 21, MinY: 4, MaxX: 23, MaxY: 6},
		),
		Spawns:   defaultSpawns,
		ExitZone: defaultExitZone,
	},
	11: {
		ID:     11,
		Name:   "Crystal Mine",
		Role:   RoleOre,
		Width:  30,
		Height: 20,
		Walls: withOuterWalls(
			Rect{MinX: 8, MinY: 13, MaxX: 10, MaxY: 15},
			Rect{MinX: 20, MinY: 13, MaxX: 22, MaxY: 15},
			Rect{MinX: 8, MinY: 5, MaxX: 10, MaxY: 7},
			Rect{MinX: 20, MinY: 5, MaxX: 22, MaxY: 7},
		),
		Spawns:   defaultSpawns,
		ExitZone: defaultExitZone,
	},
	12: {
		ID:     12,
		Name:   "Dimensional Portal",
		Role:   RolePortal,
		Width:  30,
		Height: 20,
		Walls: withOuterWalls(
			Rect{MinX: 9, MinY: 13, MaxX: 11, MaxY: 15},
			Rect{MinX: 19, MinY: 13, MaxX: 21, MaxY: 15},
			Rect{MinX: 9, MinY: 5, MaxX: 11, MaxY: 7},
			Rect{MinX: 19, MinY: 5, MaxX: 21, MaxY: 7},
		),
		Spawns:   defaultSpawns,
		ExitZone: defaultExitZone,
	},
}

// GetMap 按 map_id 查找内置地图定义；未命中时返回 false。
func GetMap(id uint32) (MapDef, bool) {
	m, ok := builtinMaps[id]
	return m, ok
}

// AllMapIDs 返回内置全部预制房间模板 ID（升序）。
func AllMapIDs() []uint32 {
	return []uint32{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
}

// GenerateDungeon 基于随机种子从 9 张预制房间模板池中生成 4 房地牢序列：
// [1(出生房), rand(2..5 普通战斗房), rand(6..8 补给/精英房), 9(Boss 房)]。
// 保证同局模板不重复、必达 Boss 房、同 Seed 100% 确定性复现。
func GenerateDungeon(seed uint64) []uint32 {
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	normalPool := []uint32{2, 3, 4, 5}
	specialPool := []uint32{6, 7, 8}

	normalID := normalPool[rng.IntN(len(normalPool))]
	specialID := specialPool[rng.IntN(len(specialPool))]
	return []uint32{Map1ID, normalID, specialID, BossMapID}
}
