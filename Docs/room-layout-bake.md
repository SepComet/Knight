# 房间布局烘焙契约（Room Layout Bake）

> 状态：v1（schema_version = 1，自 PROTO_VERSION = 13 引入，当前已烘焙 **20 套房间模板** `Room_001..020.tscn`，含 3 套 Boss 房 `9 / 19 / 20`）。本文件是客户端房间场景、烘焙器、服务端世界模拟三方的**唯一几何契约**；改动任何字段先改本文件。

## 1. 数据流

```
Knight-Client/Prefabs/Map/Rooms/Room_NNN.tscn   (编辑器所见即所得，唯一数据源)
        │  Godot headless 烘焙器（res://Scenes/Tools/RoomLayoutBake.tscn）
        ├─► Knight-Server/internal/world/data/room_layouts.json   (go:embed，服务端权威)
        └─► Knight-Client/DataTable/room_layouts.json             (客户端预测碰撞 / 点位，与上面字节一致)
```

- 两份产物**字节完全一致**，均入库。
- 运行时客户端画面直接实例化 `Room_NNN.tscn`；碰撞与点位一律读 `room_layouts.json`，**不在运行时从 tscn 推导**。
- 当前产物全部由 Godot headless 烘焙器产出，`source_hash` 为真实 SHA-256 指纹。

## 2. 坐标系

- **世界单位 = tile**，+X 右，+Y 上（与协议 §8 一致）。单房间可自定义宽高 `width` / `height`（整数、偶数、`width >= 14`、`height >= 12`；默认 `30 × 20`）。
- **格子** `[x, y]`（整数）覆盖世界区域 `[x, x+1) × [y, y+1)`。
- **矩形** `[minX, minY, maxX, maxY]`（世界单位，全部为整数 —— 整格对齐是硬约束）。
- **点** `[x, y]`（世界单位，吸附到 0.25 tile = 8 px）。
- Godot 换算（房间根节点原点 = 房间左上角，1 tile = 32 px，TileMapLayer `scale = 2`、TileSet `tile_size = 16`）：
  - Godot 格 `(j, i)` ↔ 世界格 `[j, H-1-i]`
  - Godot 像素 `p` → 世界 `(p.x / 32, H - p.y / 32)`

## 3. 产物格式

```jsonc
{
  "schema_version": 1,
  "tile_size_pixels": 32,
  "layout_hash": "sha256:<hex>",   // = sha256(UTF-8 紧凑 JSON 序列化的 rooms 数组)；握手比对用
  "source_hash": "sha256:<hex>",   // = 烘焙输入（全部 Room_*.tscn + DungeonTileSet.tres）的指纹；陈旧检测用
  "rooms": [ /* 按 id 升序 */ {
    "id": 3,
    "name": "Cross Corridor",       // 服务端日志名
    "display_name": "十字走廊",      // 客户端展示名
    "role": 1,                      // RoomRole 0..7（Start/Normal/Supply/Elite/Boss/Shop/Ore/Portal）
    "width": 30, "height": 20,
    "solid": ["##############NN##############", "..."],  // H 行，第 k 行 = 世界 y = H-1-k；字符见 §3.1
    "walls": [[0,19,14,20], ...],   // 静态墙（'#'）贪心合并后的矩形，顺序即碰撞迭代顺序
    "doors": {
      "N": { "cells": [[14,19],[15,19]], "blockers": [[14,19,16,20]], "trigger": [14,19,16,20] },
      "S": {...}, "E": {...}, "W": {...}
    },
    "entry_spawns": { "start": [[x,y]×4], "N": [...], "S": [...], "E": [...], "W": [...] },
    "enemies":     [{ "pos": [x,y], "config_id": 1, "elite": false, "boss": false }],
    "pickups":     [{ "pos": [x,y], "config_id": 32 }],
    "shop_stands": [[x,y], ...],    // 顺序 = SlotIndex
    "ores":        [{ "pos": [x,y], "config_id": 201 }],
    "portal_zone": [13,8,17,12] | null,
    "reward_chest": [x,y] | null    // null = 服务端沿用 safeChestSpawnPos 兜底
  }]
}
```

### 3.1 `solid` 字符

| 字符 | 含义 |
|---|---|
| `#` | 静态实心（墙顶 / 墙立面 / 障碍） |
| `.` | 可行走地面 |
| `N` `S` `E` `W` | 对应方向的门洞格（动态） |

### 3.2 贪心合并算法（`walls` 与 `blockers` 共用，确定性）

按 Godot 行序（`k` 自上而下）、列序（`x` 自左向右）扫描目标字符的未使用格：先向右取最长连续段宽 `w`，再向下逐行扩展，只要该行 `[x, x+w)` 全是目标字符且未使用就 `h++`；标记已用并输出世界矩形 `[x, H-(k+h), x+w, H-k]`。输出顺序即 JSON 顺序。

## 4. 门（双端一致的规则）

- 门洞随房间尺寸居中：**N/S 占 x∈[width/2 - 1, width/2 + 1)，E/W 占 y∈[height/2 - 1, height/2 + 1)**，宽 2 格，位于外墙圈；若墙圈加厚，门洞格须从房间内侧一直贯通到房间边界。
- 每个方向门的**挡板生效**条件：`(doors_mask & dir) == 0 || !door_open`。生效挡板与 `walls` 一起参与玩家 / 怪物 / 子弹碰撞。
- 碰撞墙列表 = `walls` 按序 + 生效挡板按 `N,S,E,W` 顺序追加（两端顺序一致，保证迭代解算结果一致）。
- 切房触发：门开且该方向有邻居，所有存活玩家圆心都落在 `trigger` 内。
- 客户端画面三态（由 `RoomRoot.ApplyDoorState(doorsMask, doorOpen)` 统一驱动）：
  - `(doors_mask & dir) == 0` → `Sealed`（显示 `%DoorX/Sealed`，与外墙无缝衔接的实心墙砖）；
  - `(doors_mask & dir) != 0 && !door_open` → `Closed`（显示 `%DoorX/Closed`，战斗锁门钉刺栅栏）；
  - `(doors_mask & dir) != 0 && door_open` → `Open`（显示 `%DoorX/Open`，开启通道地栅 + 绿色指引光晕）。

## 5. 握手一致性（PROTO_VERSION 13）

- `HandshakeReq.room_layout_hash`（field 3, string）= 客户端 `room_layouts.json` 的 `layout_hash`。
- 服务端在版本校验之后比对内嵌 `layout_hash`；不一致回 `Error{ERR_ROOM_LAYOUT_MISMATCH = 12}` 并关闭连接。客户端提示「地图数据版本不一致，请更新客户端」。

## 6. 房间场景约定（编辑器侧）

```
Room_NNN (RoomRoot: Node2D, [Tool], y_sort_enabled)   导出属性 MapId / RoomName / DisplayName / Role / RoomWidth(默认 30) / RoomHeight(默认 20)
├─ Floor        TileMapLayer (unique)   只放填充块
├─ FloorDetail  TileMapLayer (unique)   纯装饰
├─ Walls        TileMapLayer (unique, y_sort_enabled)  TileSet 自定义数据 solid=true 的格子 = '#'
├─ Doors
│   ├─ DoorN (DoorSocket, unique)  导出 Direction、CellRect（Godot 格坐标）；子节点 Sealed / Closed / Open（TileMapLayer 或 Node2D）
│   └─ DoorS / DoorE / DoorW
└─ Markers  (MapMarker 节点，运行时隐藏)
    kind ∈ EntryStart | EntryN | EntryS | EntryE | EntryW | Enemy(config_id, elite, boss)
         | Pickup(config_id) | ShopStand(slot) | Ore(config_id) | PortalZone(rect) | RewardChest
```

- TileSet：`Knight-Client/Prefabs/Map/DungeonTileSet.tres`，**无物理层**；自定义数据层 `solid: bool`；地面填充与墙体 terrain 分开。
- 像素倍数全局 2×：1 源像素 = 2 世界像素（TileMapLayer、角色、敌人、掉落、道具统一）。

## 7. 烘焙器校验（任何一条失败 → 烘焙失败、不写产物）

1. 所有坐标整格 / 0.25 吸附；`width`、`height` 为偶数且 `width >= 14`、`height >= 12`；`solid` 尺寸 = `width × height`；外圈除门洞外全为 `#`。
2. 4 个门洞位置与宽度符合 §4。
3. 每个 Marker 不在 `#`/门洞格内，且与墙的距离 ≥ 玩家碰撞半径（`defaultPlayerColliderRadius`）。
4. `entry_spawns` 五组各恰好 4 个，且不落在任何 `trigger` 内。
5. 从任一入口出生点洪水填充（门洞视为可走），必须能到达全部门洞与全部 enemy / pickup / shop / ore 点位。
6. 角色必需点位：Shop = 3 个 ShopStand；Ore ≥ 1 个 Ore；Portal 必有 PortalZone；Boss 必有 1 个 boss Enemy；Normal/Elite ≥ 1 个 Enemy；0 怪房（Start/Supply/Shop/Ore/Portal）禁止存在 Enemy Marker；非 Boss Enemy / Pickup / Ore 须 `config_id > 0`；4 个 `%DoorN/S/E/W` 唯一名及 `Sealed`/`Closed`/`Open` 子节点齐全。
7. `id` 唯一且连续覆盖 `1..N`（`N >= 8`），且全部 8 种 `RoomRole`（`0..7`）各自至少包含 1 个房间模板。

## 8. 工具

- `godot-mono --headless --path Knight-Client res://Scenes/Tools/RoomLayoutBake.tscn -- --out-server=<path> --out-client=<path> [--check]`（先 `dotnet build`）。
- knight-dev MCP `map_bake`：`mode=bake` 烘焙并报告 git 变更；`mode=check` 重新烘焙到临时目录与已入库产物逐字节比对，不一致即失败。
- knight-dev MCP `deploy` 在构建镜像前自动执行 `map_bake mode=check`。
