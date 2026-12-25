// Package world 实现服务端权威战斗世界与地牢房间模拟（Docs/protocol.md §5.4~§6.2，消息域 64~127）。
//
// 并发模型（对齐 internal/tick）：
//   - Manager 在 gate goroutine 上接收消息（Route）与大厅事件（GameStarted/MemberLeft）；
//   - 每个对局 Room 作为 tick.Tickable 注册到 tick.Runner，其内部状态仅在模拟 goroutine 上读写，无锁；
//   - 跨 goroutine 投递（RoomLoaded / InputBatch / 玩家离场）统一经 runner.Post 在 tick 边界串行执行。
package world

// Vec2 二维世界坐标（单位 = 地面 tile；+X 向右，+Y 向上，见 Docs/protocol.md §8）。
type Vec2 struct {
	X float32
	Y float32
}

// Rect 轴对齐包围盒（AABB），用于房间边界、墙体碰撞与门 / 传送门触发区。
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

// String 返回房间角色的小写语义名称（用于管理后台与日志）。
func (r RoomRole) String() string {
	switch r {
	case RoleStart:
		return "start"
	case RoleNormal:
		return "normal"
	case RoleSupply:
		return "supply"
	case RoleElite:
		return "elite"
	case RoleBoss:
		return "boss"
	case RoleShop:
		return "shop"
	case RoleOre:
		return "ore"
	case RolePortal:
		return "portal"
	default:
		return "unknown"
	}
}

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

// OreSpawnSpec 矿石房可破坏矿石点位（config_id 对应 TbDestructibleConfig）。
type OreSpawnSpec struct {
	Pos      Vec2
	ConfigID uint32
}

// DoorDef 单个方向门洞（Docs/room-layout-bake.md §3/§4）。
type DoorDef struct {
	Cells    [][2]int32 // 门洞格（世界格坐标）
	Blockers []Rect     // 门关闭 / 无邻居时生效的挡板
	Trigger  Rect       // 切房触发区（门洞矩形）
}

// MapDef 单个预制房间模板（世界单位 = tile），全部字段来自内嵌 room_layouts.json，只读共享。
type MapDef struct {
	ID           uint32
	Name         string
	DisplayName  string
	Role         RoomRole
	Width        float32
	Height       float32
	Solid        []string           // H 行字符网格，第 k 行 = 世界 y = H-1-k（见契约 §3.1）
	Walls        []Rect             // 静态墙（顺序即碰撞迭代顺序）
	Doors        map[uint32]DoorDef // 键：DoorNorth/DoorSouth/DoorEast/DoorWest
	EntrySpawns  map[uint32][]Vec2  // 键：DoorNone(start)/DoorNorth/...；每组 4 点
	EnemySpawns  []EnemySpawnSpec
	PickupSpawns []PickupSpawnSpec
	ShopStands   []Vec2 // 顺序 = SlotIndex
	OreSpawns    []OreSpawnSpec
	PortalZone   *Rect // nil = 无传送门
	RewardChest  *Vec2 // nil = 清房宝箱走 safeChestSpawnPos 兜底
}

// EntrySpawnsFor 返回按入口方向进入本房时的 4 个玩家出生点（DoorNone = 开局 start 组）。
func (m MapDef) EntrySpawnsFor(entryDir uint32) []Vec2 {
	if pts, ok := m.EntrySpawns[entryDir]; ok && len(pts) > 0 {
		return pts
	}
	return m.EntrySpawns[DoorNone]
}

// DoorTrigger 返回指定方向门的切房触发区。
func (m MapDef) DoorTrigger(dir uint32) (Rect, bool) {
	d, ok := m.Doors[dir]
	if !ok {
		return Rect{}, false
	}
	return d.Trigger, true
}

// ActiveWalls 计算当前碰撞墙列表（契约 §4）：walls 按序 + 生效挡板按 N,S,E,W 顺序追加；
// 某方向挡板生效当且仅当 (doorsMask&dir)==0 || !doorOpen。
func (m MapDef) ActiveWalls(doorsMask uint32, doorOpen bool) []Rect {
	n := len(m.Walls)
	for _, dir := range AllDoorDirs {
		n += len(m.Doors[dir].Blockers)
	}
	walls := make([]Rect, 0, n)
	walls = append(walls, m.Walls...)
	for _, dir := range AllDoorDirs {
		if doorsMask&dir == 0 || !doorOpen {
			walls = append(walls, m.Doors[dir].Blockers...)
		}
	}
	return walls
}

// CollisionGeom 某一时刻生效的碰撞几何（房间尺寸 + 生效墙列表）。
type CollisionGeom struct {
	Width  float32
	Height float32
	Walls  []Rect
}

// Geom 构造指定门掩码 / 门状态下的碰撞几何。
func (m MapDef) Geom(doorsMask uint32, doorOpen bool) CollisionGeom {
	return CollisionGeom{Width: m.Width, Height: m.Height, Walls: m.ActiveWalls(doorsMask, doorOpen)}
}

// ClosedGeom 全部门挡板生效时的碰撞几何（加载期 / 无门房间）。
func (m MapDef) ClosedGeom() CollisionGeom { return m.Geom(DoorNone, false) }

// 内置关键预制房模板 ID。
const (
	Map1ID               uint32 = 1
	BossMapID            uint32 = 9
	ShopMapID            uint32 = 10
	OreMapID             uint32 = 11
	PortalMapID          uint32 = 12
	BossTwinArenaMapID   uint32 = 19
	BossVoidSanctumMapID uint32 = 20
)

var builtinMaps map[uint32]MapDef

// GetMap 按 map_id 查找内置地图定义；未命中时返回 false。
func GetMap(id uint32) (MapDef, bool) {
	m, ok := builtinMaps[id]
	return m, ok
}

// mapOrStart 查找地图，未命中时回退出生前厅（MapIDsByRole(RoleStart) 首个元素，无则回退 Map1ID）。
func mapOrStart(id uint32) MapDef {
	if m, ok := builtinMaps[id]; ok {
		return m
	}
	if starts := MapIDsByRole(RoleStart); len(starts) > 0 {
		return builtinMaps[starts[0]]
	}
	return builtinMaps[Map1ID]
}

// AllMapIDs 返回内置全部预制房间模板 ID（1..len(builtinMaps) 升序）。
func AllMapIDs() []uint32 {
	ids := make([]uint32, 0, len(builtinMaps))
	for id := uint32(1); id <= uint32(len(builtinMaps)); id++ {
		ids = append(ids, id)
	}
	return ids
}

// MapIDsByRole 返回指定 RoomRole 的全部内置预制房间模板 ID（按 ID 升序）。
func MapIDsByRole(role RoomRole) []uint32 {
	var ids []uint32
	for id := uint32(1); id <= uint32(len(builtinMaps)); id++ {
		if m, ok := builtinMaps[id]; ok && m.Role == role {
			ids = append(ids, id)
		}
	}
	return ids
}
