# Knight 网络协议规范

**文档版本：** V0.16（D4 局内构筑与 3×5 多大关推进：新增 `MSG_TALENT_OFFER (81)` / `MSG_TALENT_SELECT (82)` / `MSG_TALENT_PROGRESS (83)` 与 `FieldKind.FIELD_STAGE_PORTAL (7)`，支持 3 大关 × 5 小关推进、`1-1/1-3/1-5/2-3/2-5` 各自三选一局内天赋同步选择与 15s 超时/掉线兜底、12 个权威局内天赋及非终局 Boss 房跨大关传送门；`proto_version = 19`）
**上游需求：** [SRS-需求规格说明书.md](./SRS-需求规格说明书.md) §3 / §4 / §6 / §7
**契约源：** [Knight-Proto/knight.proto](../Knight-Proto/knight.proto) —— 唯一消息定义处，本文档不复制定义，只描述流程与语义
**代码生成：** [Knight-Tools/gen-proto.ps1](../Knight-Tools/gen-proto.ps1)

---

## 1. 范围与原则

本文档定义 Godot 客户端（C#）与 Go 服务端之间的线上协议：传输方式、封包规则、握手与会话生命周期、消息语义与校验规则、核心时序、数值单位约定。

原则：

1. `knight.proto` 是唯一契约源；两端的任何解析代码都从它生成，不得手写消息结构。
2. MVP 不承诺向后兼容：proto 任何改动（含仅新增）→ `proto_version` +1，握手版本不一致直接拒绝。
3. 所有消息当前均走同一条 KCP 可靠有序通道；消息 ID 域段是**未来的通道拆分单位**，不是当前的可靠性差异。
4. 客户端不产生任何权威状态：一切位置、伤害、生死、进度以服务端为准（SRS §7.1）。

### 1.1 关键决策一览

| 决策 | 结论 | 理由摘要 |
|---|---|---|
| HTTP 职责 | 仅注册 / 登录换 token / 战绩查询；其余全部走一条 KCP 长连接 | 状态推送需要持久链路，HTTP 只做无状态请求，边界最干净 |
| 传输通道 | MVP 单 KCP 通道；ID 域段（96~127 高频段）预留未来拆分 | MVP 研究重点是同步算法而非传输层 |
| 快照编码 | 全量快照；`baseline_seq` 字段预留未来增量 | 当前规模带宽不敏感，"丢一个快照无所谓"简化插值层 |
| 时钟同步 | 不做显式时钟同步；插值以**本地接收时刻**为基准 | 免周期校准；MVP 验收（平滑显示）不依赖时钟映射 |
| 快照实体 | 统一 `repeated EntityState`，`EntityType` + `config_id` 标注类型/资源，`player_uid` 关联玩家账号 | 一套生成/更新/销毁管线；复杂类型专属动态状态的 oneof 扩展位待需要时引入 |
| 输入形态 | `InputBatch` 每次携带**全部未确认输入** | 预测/校正正确性的前提（SRS §7.3 回放依赖） |
| 封包 | 每个 KCP 包 = 一条 `Envelope{msg_id, oneof payload}` | KCP 消息模式边界保真；oneof 限定 payload 类型，接收端仍须校验 msg_id 与分支匹配 |
| 身份绑定 | 握手携 token 验证，uid 绑定到 KCP 会话，客户端后续请求不再携带身份 | 防伪造、省字节；服务端实体状态仍携带玩家身份映射 |
| 版本协商 | 握手强校验 `proto_version`，不一致拒绝 | 一条字段换掉两端协议漂移的排障成本 |
| 断线（对局中） | 移除实体并广播，规则判定视同被击败；会话继续 | 与"无断线重连"（SRS §9.2）自洽，规则面侵入最小 |
| 房间切换 | 等 `RoomLoaded` 确认，3s 超时强制开始 | 换取加载时序确定性 |
| 伤害反馈 | 可靠事件 `DamageEvent` | 频率低，换确定的表现数据（命中点、新 HP） |
| 拾取 | 复用输入位 `BTN_INTERACT` + `ItemPicked` 事件 | 与攻击同构（提交意图，服务端校验执行） |
| 开局人数 | 服务端配置 `min_players_to_start`，默认 2 | SRS §3.2 字面满足，开发期可切 1 自测 |

---

## 2. 传输层

- **单 KCP 通道，承载 UDP**，默认端口 `37777`（可配置）。
- KCP 工作在**消息模式**：应用层每调用一次 send = 一个完整 Envelope。
- 两端传输实现均为 **kcp2k**（V1.41）：客户端源码 vendor 于 `Knight-Client/Scripts/ThirdParty/kcp2k`；
  服务端为逐函数移植的 Go 实现 `Knight-Server/internal/kcp2k`（待定项 #2 已解决）。

### 2.1 线上帧格式（kcp2k 封装，两端逐字节一致）

```
UDP 数据报 = [1B channel][4B cookie 小端][载荷]
  channel: 1 = Reliable（载荷为 KCP 段流，MTU=1200-5）
           2 = Unreliable（载荷 = [1B 消息头][内容]，单包直发，不经 KCP）
可靠消息（KCP 重组后）= [1B 消息头][内容]
  Hello=1（空，bare 握手）  Ping=2（4B 发送方时间戳）  Data=3（= Envelope 字节）  Pong=4（4B 回显时间戳）
不可靠消息 = [1B 消息头][内容]
  Data=4  Disconnect=5（主动断开 = 5 连发）
```

- **cookie**：服务端每连接 `crypto/rand` 生成，之后每个下行包都携带；客户端从收到的首个非零 cookie 采纳并回带。
  服务端仅在 bare 握手完成后校验（不匹配即丢弃该包）——客户端 Hello 重传（cookie=0）属正常现象。
- **bare 握手**：客户端连接后立即发 Hello；服务端回 Hello（带 cookie）后连接才进入可通信状态。
  客户端在收到服务端 Hello 前收到 Data 会按协议违规断开，因此服务端认证前禁止发送任何 Data。
- **保活**：kcp2k 层每 1s 互发 Ping/Pong（可靠通道，Pong 限频 1s 一次）；10s 无任何入包 → 断开；
  死链（单段重传 20 次无 ACK）→ 断开；收发队列总量 ≥ 10000 → 拥塞断开。
- **消息上限**：可靠 `(MTU−24−5)×(接收窗口−1)−1 ≈ 147KB`；不可靠 `MTU−6 = 1194B`。
  应用层心跳（§4.2 的 3s Heartbeat）与 kcp2k 层 Ping 相互独立，前者不计入传输层活性。

### 2.2 初始 KCP 参数

- `nodelay=1, interval=10, resend=2, nc=1`（turbo 模式，关闭拥塞窗口；待 §8.3 网络测试调优）。
- 未来拆分原则（MVP 不实现）：`96~127` 高频段优先移出可靠通道；`Envelope` 结构与消息 ID 不变，仅路由层变化，对业务代码透明。

---

## 3. HTTP 接口

用于账号注册/登录换取 token、局外养成（档案/角色解锁与升级/配置目录）、战绩与全服排行榜查询、弱网调试控制。数据格式 JSON，错误统一 `4xx + {"error": "<描述>"}`。

| 方法与路径 | 说明 | 请求体 | 成功响应 | 失败 |
|---|---|---|---|---|
| `POST /api/v1/register` | 注册账号（自动赠送 1 号角色骑士 Lv.1） | `{name, password}` | `200 {uid}` | `409` 名称已存在 |
| `POST /api/v1/login` | 登录换取 token | `{name, password}` | `200 {uid, name, token}` | `401` 凭证错误 |
| `GET /api/v1/catalog` | 公开配置目录（支持 `ETag`/`304`：6 角色含被动字段、23 武器含 D2 蓄力/元素/特殊参数、Lv1～Lv7 阶梯加成与 `upgrade_costs`、运行时热更参数） | — | `200 {config_version, runtime_params, max_character_level, upgrade_costs[], lv2_hp_bonus, lv3_shield_bonus, lv4_energy_bonus, lv5_skill_cooldown_scale, lv7_damage_bonus, lv7_crit_bonus, characters[], weapons[]}` | `304` 未变更 |
| `GET /api/v1/users/{uid}` | 用户基本信息 | — | `200 {uid, name, coins, created_at}` | `404` |
| `GET /api/v1/users/{uid}/profile` | 用户档案（蓝币余额 + 已持有角色与等级，需本人 Bearer 鉴权） | — | `200 {uid, name, coins, characters:[{character_id, level, exp, acquired_at}]}` | `401` / `403` / `404` |
| `POST /api/v1/users/{uid}/characters/unlock` | 蓝币解锁角色（MySQL 事务 `FOR UPDATE` 防超扣，需本人 Bearer 鉴权） | `{character_id}` | `200 {coins, character:{character_id, level, exp, acquired_at}}` | `400` 余额不足/非法 ID · `403` · `409` 已持有 |
| `POST /api/v1/users/{uid}/characters/upgrade` | 蓝币升级角色（Lv 1~7 阶梯费用 `50/100/150/250/400/600`，需本人 Bearer 鉴权） | `{character_id}` | `200 {coins, character_id, level}` | `400` 余额不足 · `403` · `404` 未持有 · `409` 已满级 |
| `GET /api/v1/users/{uid}/matches` | 历史战绩列表 | — | `200 [{match_id, outcome, duration_sec, seed, character_id, weapon_id, kills, damage_dealt, damage_taken, alive, finished_at}]` | `404` |
| `GET /api/v1/leaderboard?type=speedrun\|kills&limit=20` | 全服排行榜（公开；`speedrun` 最快通关榜，`kills` 历史总击杀榜） | — | `200 {type, entries[]}` | `400` 非法类型 |
| `GET /api/v1/debug/netem` | 查询 KCP 弱网注入配置与统计（需开启 `KNIGHT_DEBUG_API_ENABLED=true`） | — | `200 {enabled, delay_ms, jitter_ms, loss_percent, direction, stats}` | `403` 未开启 |
| `POST /api/v1/debug/netem` | 热更新 KCP 弱网注入参数（`delay_ms` 为单向延迟） | `{delay_ms, jitter_ms, loss_percent, direction, reset_stats}` | `200 {enabled, delay_ms, jitter_ms, loss_percent, direction, stats}` | `400` / `403` |

- 除 `/register`、`/login`、`/catalog`、`/leaderboard` 外，用户接口均需带 `Authorization: Bearer <token>`（写操作及 `/profile` 强校验路径 `{uid}` 必须与 token 归属一致，越权返回 `403`）。
- token：服务端生成的随机 128 位串，**内存态**，有效期 24h，进程重启失效（MVP 接受，见 §12 待定项）。
- 密码加盐哈希存储，不落明文。
- uid、match_id 与 seed 为 64 位无符号整数（超 JS 安全整数 2^53）：**JSON 中一律序列化为字符串**；KCP 侧 proto `uint64` 不受影响。
- `coins` = 蓝币；`character_id` / `weapon_id` 为对局时角色/武器 config_id 快照（对齐 Luban 配置，与 `EntityState.config_id` 同约定，非数据库外键）。

---

## 4. 连接生命周期

### 4.1 握手

KCP 连接建立后的第一条消息必须是 `HandshakeReq`。握手完成前收到任何其他消息：回 `Error{ERR_INVALID_REQUEST}` 并关闭连接。

```mermaid
sequenceDiagram
    participant C as 客户端
    participant H as HTTP API
    participant S as 游戏服务端(KCP)

    C->>H: POST /api/v1/login {name, password}
    H-->>C: 200 {uid, token}
    C->>S: HandshakeReq{proto_version, token, room_layout_hash}
    alt 校验通过
        S-->>C: HandshakeAck{uid, name}
        Note over C,S: uid 绑定到本 KCP 会话，<br/>此后所有消息不再携带身份
    else 校验失败
        S-->>C: Error{code}
        S->>C: 关闭连接
    end
```

握手校验顺序与错误码：

1. `proto_version` 不等于服务端当前版本 → `ERR_VERSION_MISMATCH`。
2. `room_layout_hash` 不等于服务端内嵌 `room_layouts.json` 的 `layout_hash`（字符串精确比对，形如 `sha256:<hex>`）→ `ERR_ROOM_LAYOUT_MISMATCH`，客户端提示「地图数据版本不一致，请更新客户端」。布局契约见 [room-layout-bake.md](./room-layout-bake.md) §5。
3. token 无效/过期 → `ERR_INVALID_TOKEN`。
4. 该 uid 已有活跃 KCP 会话 → `ERR_ALREADY_ONLINE`（拒绝**新**连接，旧会话不受影响）。
5. 服务端会话数达上限 → `ERR_SERVER_FULL`。

### 4.2 心跳与超时

| 项 | 规则 |
|---|---|
| 客户端 | 空闲时每 **3s** 发一条 `Heartbeat`（无条件发送，不做"最近有流量就跳过"的优化） |
| 服务端 | **任何收到的包**都重置计时器；**10s** 无任何包 → 判定断线：回 `Error{ERR_KICKED_TIMEOUT}` → 关闭连接 → 会话清理（见 §5.6） |
| 客户端断线感知 | 依赖 KCP 发送超时；感知后本地清理并回登录界面，MVP 不做自动重连 |

### 4.3 连接与游戏会话解耦

- **KCP 连接**：登录后长期存活，跨越多个游戏会话。
- **游戏会话**（SRS §6.1 的 Game Session）：对局结束（`GameResult` + `ROOM_CLOSED`）后，同一连接回到大厅态，可继续创建/加入房间。
- 连接断开（超时/异常）才触发会话清理。客户端回大厅还是回登录界面，取决于连接是否仍然存活。

---

## 5. 消息域与语义

### 5.1 消息 ID 总表

| 域段 | 消息 | 方向 | 用途 |
|---|---|---|---|
| 1~31 连接/会话 | `HandshakeReq` / `HandshakeAck` / `Heartbeat` / `Error` | 见表 | 握手、保活、错误 |
| 32~63 大厅/房间 | `CreateRoomReq` `JoinRoomReq` `LeaveRoom` `SetReady` `StartGame` `GetRoomListReq` `SetLoadout` `RoomChatReq` | C→S | 房间操作、选角/选枪（`MSG_SET_LOADOUT = 41`）、房间聊天（`MSG_ROOM_CHAT_REQ = 42`） |
| | `RoomStatePush` `GameStart` `GetRoomListResp` `RoomChatPush` | S→C | 房间状态广播（含成员 `character_id/weapon_id/character_level`）、开局、房间列表、房间聊天广播（`MSG_ROOM_CHAT_PUSH = 43`） |
| 64~95 游戏事件 | `EntitySpawn` `EntityDespawn` `DamageEvent` `DoorState` `RoomTransition` `ItemPicked` `PlayerLeft` `GameResult` `SkillEvent` `MeleeEvent` `FloorLayout` `PickupRejected` `WaveWarning` `ComboEvent` `BeamEvent` `TelegraphEvent` `TalentOffer` `TalentProgress` | S→C | 可靠事件（`MSG_SKILL_EVENT = 73`，`MSG_MELEE_EVENT = 74`，`MSG_FLOOR_LAYOUT = 75`，`MSG_PICKUP_REJECTED = 76`，`MSG_WAVE_WARNING = 77`，`MSG_COMBO_EVENT = 78`，`MSG_BEAM_EVENT = 79`，`MSG_TELEGRAPH_EVENT = 80`，`MSG_TALENT_OFFER = 81` 单播三选一候选，`MSG_TALENT_PROGRESS = 83` 广播全队选择进度与倒计时） |
| | `RoomLoaded` `TalentSelect` | C→S | 加载确认（携带 `map_id` 与 `transition_seq`）；`MSG_TALENT_SELECT = 82`（提交本轮三选一天赋选择） |
| 96~127 高频 | `Snapshot` | S→C 单播 | 全量快照 |
| | `InputBatch` | C→S | 批量输入 |

### 5.2 大厅与房间：校验规则

| 消息 | 服务端校验 | 失败处理 |
|---|---|---|
| `CreateRoomReq` | 会话数上限 / 密码长度（≤32 字符） | `ERR_SERVER_FULL` / `ERR_INVALID_REQUEST` |
| `JoinRoomReq` | 房间存在 / 密码匹配 / 未开局 / 未满 | `ERR_ROOM_NOT_FOUND` / `ERR_ROOM_PASSWORD_MISMATCH` / `ERR_GAME_ALREADY_STARTED` / `ERR_ROOM_FULL` |
| `SetReady` | 会话处于 `ROOM_WAITING` | `ERR_INVALID_REQUEST` |
| `SetLoadout` | 会话处于 `ROOM_WAITING` / 角色已持有 / 武器在 `1..23`（默认武器 `8` 制式手枪） / 限频（≥200ms） | `ERR_INVALID_REQUEST` |
| `RoomChatReq` | 会话处于 `ROOM_WAITING` / 去首尾空白后长度 `1..200` / 限频（1s 至多 1 条） | `ERR_INVALID_REQUEST` |
| `StartGame` | 发送者是房主 / 在场人数 ≥ `min_players_to_start` | `ERR_NOT_ROOM_OWNER` / `ERR_INVALID_REQUEST` |
| `LeaveRoom` | 任意时刻可发 | 房主离开：剩余成员中最早加入者继任；无人则销毁房间（SRS §3.2） |

- `GetRoomListReq`（任意会话、任意时刻可发）返回全部非 `CLOSED` 房间的摘要 `RoomSummary{room_id, has_password, player_count, state}`，按房间号升序；仅暴露是否加密，不泄露密码本身。客户端据此生成房间列表并择房加入。
- 房间号由服务端生成。
- 房间密码**可选**：`CreateRoomReq.password` 为空即公开房间（凭房间号直接加入）；非空为加密房间，`JoinRoomReq.password` 必须匹配。密码只存服务端，不进 `RoomStatePush` 广播。
- `RoomStatePush` 为**全量快照式广播**（非增量），成员任何变化（加入/离开/准备/房主变更）都重发完整成员表，含变更者本人。
- MVP 的 `RoomSessionState` 只使用 `WAITING / RUNNING / CLOSED`；`PREPARING` 枚举保留以对齐 SRS §6.1（见 §12 待定项）。

### 5.3 开局序列

```mermaid
sequenceDiagram
    participant A as 房主 A
    participant S as 服务端
    participant B as 玩家 B

    A->>S: CreateRoomReq
    S-->>A: RoomStatePush（私有下发 room_id）
    B->>S: JoinRoomReq{room_id}
    S-->>A: RoomStatePush（全量广播）
    S-->>B: RoomStatePush（全量广播）
    Note over A,B: SetReady / 准备状态变化同样经 RoomStatePush 广播
    A->>S: StartGame
    S-->>A: GameStart{map_ids, seed}
    S-->>B: GameStart{map_ids, seed}
    S-->>A: FloorLayout{1-1 网格拓扑与探索状态}
    S-->>B: FloorLayout{1-1 网格拓扑与探索状态}
    S-->>A: RoomTransition{map_id=1, node_id=1, doors_mask, entry_dir=0, transition_seq=1, spawns}
    S-->>B: RoomTransition{map_id=1, node_id=1, doors_mask, entry_dir=0, transition_seq=1, spawns}
    A->>S: RoomLoaded{map_id=1, transition_seq=1}
    B->>S: RoomLoaded{map_id=1, transition_seq=1}
    Note over S: 收齐确认（或 3s 超时）→ 激活房间、下发 DoorState 与首帧快照
```

- **开局加载与房间切换共用同一序列**：`GameStart` 之后按序紧跟首小关 `FloorLayout` 与首房间的 `RoomTransition`，客户端只有一条"进房"代码路径。
- `GameStart.map_ids` 与 `1-1` 小关 `FloorLayout.nodes`（按 `node_id` 升序）的 `map_id` 列表逐元素一致（旧线性 4 房模式已删除，仅保留网格地牢）；`map_id` 由两端各自从 `room_layouts.json`（字节一致、握手校验 `layout_hash`）映射为预制房几何与点位，协议不传地图几何数据。

### 5.4 游戏内事件语义

| 事件 | 时机 | 备注 |
|---|---|---|
| `EntitySpawn` | 子弹生成、道具生成、（兜底）房间实体补发 | 可批量 |
| `EntityDespawn` | 死亡 / 被拾取 / 到寿 / 房间清理 | `DespawnReason` 区分 |
| `DamageEvent` | 每次命中 | `damage` 为本次实际扣血量（非负，致死时按剩余 HP 截断），`shield_absorbed` 为护盾吸收的伤害量（护盾优先承伤，默认开启破盾防溢出保护），`is_crit` 标识是否暴击；权威 HP/Shield 以快照为准 |
| `DoorState` | 房间内敌人清空，或 0 怪房间（出生前厅/补给/商店/矿石/传送门房）激活，或回溯已清房时 `DOOR_OPEN`；3s 超时激活后收到迟到 `RoomLoaded` 时向该玩家单播补发 | SRS §5.5 |
| `RoomTransition` | 服务端控制切换（§6.2） | 携带全员出生点、`room_index` / `total_rooms`，以及网格模式扩展字段：`node_id`、`doors_mask`（4-bit：`N=1, S=2, E=4, W=8`）、`entry_dir`（`0=初始出生, 1=北, 2=南, 4=东, 8=西`）、`major_stage`、`minor_stage`、`room_role`（`0..7`）、`transition_seq`（单调递增切房序号） |
| `FloorLayout` | 开局、四向切房、清怪状态变化、跨小关切换，及 3s 超时后迟到 `RoomLoaded` 单播补发（`MSG_FLOOR_LAYOUT = 75`） | 携带 `major_stage`、`minor_stage`、`total_minor_stages`、`current_node_id` 与全小关 `nodes[]`（`FloorNodeMeta{node_id, grid_x, grid_y, map_id, role, doors_mask, cleared, visited}`），驱动客户端 2D 网格小地图与迷雾 |
| `ItemPicked` | `BTN_INTERACT` 拾取/开箱/商店购买校验通过，或资源自动吸附入账后 | `healed_hp` / `restored_energy` / `gold_gained` 为实际结算增量，`item_config_id` 区分（由 Luban `TbItemConfig` 驱动，已移除攻击/护盾核心）：`1` 小生命药水(+30 HP / 15G)、`2` 大生命药水(+70 HP / 35G)、`3` 小能量药水(+60 Energy / 15G)、`4` 大能量药水(+150 Energy / 35G)、`5` 复原药水(+40 HP +80 Energy / 45G)、自动吸附资源(`11=小金币 +5G`, `12=大金币 +15G`, `13=能量球 +12 Energy`)、可交互宝箱(`31=奖励宝箱`, `32=武器宝箱`)、武器箱(`100+weapon_id`，`101..123`)；开箱时按序下发 `ItemPicked(31/32)` → `EntityDespawn(DESPAWN_CONSUMED)` → 战利品 `EntitySpawn`；拾取/购买武器时通过 `new_weapon_id` 同步新武器 |
| `PickupRejected` | `BTN_INTERACT` 命中半径内交互目标但被防误拾/金币/武器校验拒绝时（`MSG_PICKUP_REJECTED = 76`，**仅单播给请求者**） | 携带 `target_entity_id`、`item_config_id` 与 `PickupRejectReason`（`1=HP_FULL`、`2=ENERGY_FULL`、`3=BOTH_FULL`、`4=INSUFFICIENT_GOLD`、`5=ALREADY_OWNED_WEAPON`）；自动吸附资源（`11/12/13`）永不触发拒收 |
| `SkillEvent` | `BTN_SKILL` 冷却校验通过后 | 携带 `caster_id`、`skill_id`、施法位置/朝向与冷却时长，驱动客户端技能特效与音效 |
| `MeleeEvent` | 近战武器攻击触发且冷却/能量校验通过后（`MSG_MELEE_EVENT = 74`，`Envelope.melee_event = 46`） | 携带 `attacker_id`、`weapon_id`、`attack_style`（`MeleeAttackStyle`：`0=MELEE_STYLE_NONE`、`1=MELEE_STYLE_SLASH` 挥砍扇形、`2=MELEE_STYLE_THRUST` 前戳窄矩形、`3=MELEE_STYLE_SLAM` 360° 震地重锤全向砸地）、`pos_x`/`pos_y`、`dir_angle`、`range`、`arc_or_width`（挥砍为扇形张角，前戳为全宽，砸地为 360°）、`destroyed_bullets`（本次消弹数）与 `enhance_flags`（近战交互物增幅位掩码，同 `ProjectileEnhanceFlag`），驱动客户端挥砍/突刺/砸地特效、增幅弧光染色、音效与消弹反馈 |
| `WaveWarning` | 多波次战斗房（`Normal` / `Elite`）清完前一波、即将刷出下一波前 `1.2s`（`MSG_WAVE_WARNING = 77`，`Envelope.wave_warning = 47`） | 携带 `wave_index`（1-based）、`total_waves`、`delay_sec`（默认 `1.2`）与 `points[]`（`WaveSpawnPoint{pos_x, pos_y, is_elite}`），驱动客户端地面落雷预警圈与波次轻提示；预警期门保持锁定 |
| `ComboEvent` | 跨角色技能化学反应触发、队友救援成功、D2 感电/引力/治疗或 D3 机制破局触发时（`MSG_COMBO_EVENT = 78`，`Envelope.combo_event = 48`） | 携带 `kind`（`ComboEventKind`：`1=COMBO_FLAME_PRISM_STORM`、`2=COMBO_SANCTUARY_BASTION`、`3=COMBO_EXECUTION_CHAIN`、`4=COMBO_TEAM_REVIVE`、`5=COMBO_SHOCK_CHAIN`、`6=COMBO_GRAVITY_PULL`、`7=COMBO_ALLY_HEAL`、`8=COMBO_CHARGER_WALL_STUN` 冲锋撞墙破防、`9=COMBO_HIVE_CRYSTALS_BROKEN` 母巢水晶全破瘫痪、`10=COMBO_TWIN_SHIELD_BREAK` 双子共鸣变动）、`pos_x`/`pos_y`、`radius`、`actor_id`、`target_id`；客户端仅播放纯视觉爆发特效、音效与非数字轻反馈 |
| `BeamEvent` | 瞬时穿透光束武器（如脉冲激光枪 `ID=16`）或重甲巨像二阶段扫射激光（`weapon_id=0`）开火时（`MSG_BEAM_EVENT = 79`，`Envelope.beam_event = 49`） | 携带 `attacker_id`、`weapon_id`、`start_x`/`start_y`、`end_x`/`end_y`（遇墙体/巨石掩体/光盾截断）、`enhance_flags` 与 `hit_count`，驱动客户端激光光束与增幅/敌方巨像配色特效 |
| `TelegraphEvent` | 敌怪/Boss 攻击前摇启动时（`MSG_TELEGRAPH_EVENT = 80`，`Envelope.telegraph_event = 50`） | 携带 `source_entity_id`、`kind`（`TelegraphKind`：`1=TELEGRAPH_SNIPER_LINE` 0.8s 狙击红线、`2=TELEGRAPH_KAMIKAZE_CIRCLE` 0.6s 自爆爆炸圈、`3=TELEGRAPH_HAZARD_DROP` 0.7s 熔岩投掷落点圈、`4=TELEGRAPH_CHARGER_LINE` 0.8s 冲锋红线、`5=TELEGRAPH_COLOSSUS_LASER` 1.2s 巨像激光前摇）、`start_x`/`start_y`、`end_x`/`end_y`、`radius_or_width`、`duration_sec`；**坐标语义**：射线类（`1/4/5`）为 `start→end`；自爆圈（`2`）为 `start=end=圆心`；投掷圈（`3`）为 `start=投掷手位置, end=实际落点圆心`；源实体被击杀或硬晕打断时客户端按 `source_entity_id` 即时撤销 |
| `TalentOffer` | 刚完成 `1-1 / 1-3 / 1-5 / 2-3 / 2-5` 并全员进入传送门后（`MSG_TALENT_OFFER = 81`，`Envelope.talent_offer = 51`，**单播**） | 进入 `phaseTalentSelect` 暂停战斗模拟；为每位存活玩家独立抽取 3 个未持有局内天赋 ID（`1..12`，尽量含通用与多人专属各 ≥1）；已彻底阵亡观战玩家收到空 `option_ids` 且不计入 `total_voters`；附带 `timeout_sec = 15.0` 与单调递增 `offer_seq` |
| `TalentSelect` | 玩家在 `phaseTalentSelect` 提交本轮三选一天赋（`MSG_TALENT_SELECT = 82`，`Envelope.talent_select = 52`，**C→S**） | 服务端强校验 `phaseTalentSelect`、`offer_seq`、存活 voter、未重复提交且 `talent_id` 在本人 `option_ids` 白名单内；生效后广播 `TalentProgress` |
| `TalentProgress` | 进入 `phaseTalentSelect`、任意玩家提交选择、玩家掉线重算或每秒倒计时节流刷新时（`MSG_TALENT_PROGRESS = 83`，`Envelope.talent_progress = 53`，广播） | 携带 `offer_seq`、`selected_count`、`total_voters`、`remaining_sec` 及每人选择摘要 `choices[]`；当全员存活玩家均已选定，或 15s 超时自动为未选者赋 `option_ids[0]` 后，立即推进下一小关/大关并下发 `FloorLayout` + `RoomTransition` |
| `PlayerLeft` | 对局中玩家心跳超时 | 该玩家规则判定视同被击败 |
| `GameResult` | Boss 被击败（Victory）或全员被击败（Defeat） | 携带 `match_id` 与每人 `coins_earned` 蓝币总计及 4 项明细（`coins_progress`、`coins_kills`、`coins_gold_convert`、`coins_bonus`、`gold_remaining`），服务端已在同一事务持久化战绩与蓝币 |

服务端校验规则：

- **攻击**：输入带 `BTN_ATTACK` 且玩家存活、冷却结束且能量足够（`energy >= weapon.energy_cost`，0 耗蓝武器不受限）→ 扣减武器 `energy_cost` 并生成子弹（`EntitySpawn`）或执行近战判定并广播 `MeleeEvent`；冷却未结束或能量不足则静默忽略，不回错。
- **技能**：输入带 `BTN_SKILL`（bit2）且玩家存活且主动技能冷却结束 → 执行权威技能策略并广播 `SkillEvent`；冷却进度通过 `EntityState.skill_cd_remaining` / `skill_cd_total` 同步。
- **拾取、开箱、商店购买、防误拾单播轻提示与自动吸附**：输入带 `BTN_INTERACT`（单帧边沿）→ 在 `pickup_radius (2.2u)` 内综合查找最近的合法地面手动道具/未开宝箱（跳过 `11/12/13` 自动吸附资源及本 Tick 刚由开箱生成的战利品，防多人同 Tick 盲拾）或最近未售商店展台（`ENTITY_SHOP_STAND`）。宝箱（`31=奖励宝箱` / `32=武器宝箱`）满血满蓝均可开启：战斗房（`RoleNormal`/`RoleElite`）首次清怪开门时在安全空地生成 1 个 `31`（回溯不重刷），开箱按 `70:20:10` 权重散布资源（3~5 能量球 + 2~4 小金币，精英房额外 +1 大金币）/ 药水 / 随机未持有武器；独立宝箱房（`RoleSupply`，Map 6/7）中央生成 1 个 `32`，开箱 100% 必出 1 把优先全队未持有的随机武器箱；普通怪仅低概率（30%）掉 1~2 能量球 + 20% 掉小金币，精英怪 60% 掉 1~2 能量球 + 50% 掉大金币（不再直掉药水/武器）。对于商店展台，先锁定半径内最近展台（与客户端地面气泡目标一致）：若该展台比任何合法地面道具更近却被校验拒绝（金币不足、满血购生命药水 `1/2`、满蓝购能量药水 `3/4`、双满购复原药水 `5`、或已持有同武器），直接对该展台单播 `PickupRejected` 返回，绝不跨过它误扣金币购买更远展台；地面免费道具优先消费合法目标，无合法目标时对最近被拒手动道具单播 `PickupRejected`（不扣金币、不销毁实体）。满双槽购入/拾取新武器时置换主槽并在脚下 `EntitySpawn` 旧主武器箱（随节点持久化）。自动吸附资源（`11=小金币 +5 Gold`、`12=大金币 +15 Gold`、`13=能量球 +12 Energy`）在距离存活玩家 `<= 3.5u` 时以 `4.0u/s` 起步、`32.0u/s²` 加速至 `12.0u/s` 朝目标飞行（飞行态 `EntityState.state = ANIM_MOVING`，静止或回溯复位为 `ANIM_IDLE`），进入 `<= 0.6u` 自动入账并广播 `ItemPicked`（`SharedResourceDrop=true` 时金币全队存活玩家共享，能量球仅归非满蓝拾取者）。
- **切枪**：输入带 `BTN_SWAP_WEAPON`（bit3，单帧边沿）且玩家存活、副武器槽非空（`secondary_weapon_id > 0`）→ 互换主/副武器并清空连发状态。
- **移动输入**：`move_x/move_y` 模长 > 1 时钳制到 1（防作弊加速）。
- **实体扩展状态**：`EntityState` 携带 `max_hp`、`shield`、`max_shield`（脱离受击 4.0s 后每 1.0s 自动回复 10 点，圣骑士 Lv6 被动「坚壁再生」缩短至 2.5s；受击重置计时器）、`energy`、`max_energy`、`gold`（仅局内内存，不落库）、`secondary_weapon_id`（副武器 ID，0 表示空槽）、`shop_price` / `shop_item_config_id`（仅 `ENTITY_SHOP_STAND`）、`skill_cd_remaining`、`skill_cd_total`、`weapon_id`（当前装备武器 `1..23`，默认 `8` 制式手枪）、`status_flags` 位掩码（`1=无敌/冲刺/虚空母巢无敌盾`、`2=护盾减伤`、`4=圣光阵攻速增伤(HasteBuff)`、`8=Boss二阶段`、`16=精英词条`、`32=暗影残像移速暴击(ShadowBoost)`），以及 C5/D1/D2/D3 字段 `23..37`：`field_kind`（`FieldKind 1..6`，新增 `6=FIELD_HAZARD_POOL` 敌方 4s 熔岩危险池）、`field_owner_id`、`field_radius`、`field_charge_ratio`、`field_tier`、`mark_mask`（`1=弱点信标, 2=暗影裂痕, 4=信号枪全队+20%暴击标记`）/ `mark_stacks`（仅敌怪）、`projectile_enhance`、`enhance_flags`、`downed_ratio` / `revive_ratio`、`element_status_mask`（敌怪/Boss 及玩家元素异常位掩码：`1=灼烧, 2=冰冻减速(玩家0.75×/敌怪0.5×), 4=感电, 8=中毒易伤, 16=眩晕`）、`charge_ratio`（仅 `ENTITY_PLAYER`：蓄力进度 `0~1`）、`linked_target_id`（仅敌怪/Boss：护盾图腾师→友军或冰火双子互连目标 `entity_id`）与 `boss_mech_flags`（仅敌怪/Boss：`BossMechFlag` 位掩码 `1=正面重盾, 2=背部弱点, 4=图腾/双子共鸣减伤, 8=破防易伤, 16=双子狂暴`）；真正阵亡玩家在 `EntityDespawn` 后不再写入 `Snapshot.entities`（仍接收快照观战队友）。
- **濒死倒地与团队救援（`ANIM_DOWNED = 6`）**：玩家 HP 归 0 时，若房内仍有其他站立存活队友则不发送 `EntityDespawn`，而是进入 `18s` 倒地爬行态（`state = ANIM_DOWNED`、`hp = 0`、移速缩放 `0.35×`、屏蔽攻击/技能/交互/切枪、免疫敌伤、怪物 AI 跳过）；任意站立队友靠近 `<= 2.0u` 停留 `2.5s` 自动拉起（任一方位于共鸣圣光阵内时救援速率翻倍至 `2.0×`，救援期间暂停流血，无人靠近按 `0.5/s` 衰减），拉起恢复 `ceil(30% MaxHP) + 满盾 + 2s 无敌` 并广播 `ComboEvent(COMBO_TEAM_REVIVE)`；清房/Boss 击杀与切房过渡时自动兜底拉起未流血致死的倒地队友；流血耗尽才真正阵亡并发送 `EntityDespawn(DESPAWN_KILLED)`；当全队不再有站立存活玩家（含单人局 HP 归 0 或最后站立队友倒地/断线）时立即判定 `OUTCOME_DEFEAT`。
- **战场交互物实体（`ENTITY_FIELD = 8`）**：支持 `1=烈焰战旗`、`2=奥术棱镜`、`3=共鸣圣光阵`、`4=单向转换光盾`、`5=暗影残像`、`6=熔岩危险区（敌方 4s）`、`7=跨大关次元传送门（FIELD_STAGE_PORTAL，1-5 / 2-5 非终局 Boss 房击败 Boss 后在房心生成，1.5s 预热后全员踩入推进下一大关）`；切房时统一 `DESPAWN_ROOM_CLEANUP`（回溯已清非终局 Boss 房时自动重建传送门）。
- **事件房新增实体类型**：
  - `ENTITY_DESTRUCTIBLE = 6`（矿石等可破坏场景实体）：`config_id = 201`（金币矿，80 HP）与 `202`（能量矿，80 HP），不阻挡房间开门；可被玩家子弹与技能命中触发 `DamageEvent`，每累计损失 25% HP 分段喷出 1~2 枚受击掉落（金币矿喷小金币 `11`，能量矿喷能量球 `13`），击碎时按 `shatterDropItemId` 额外爆出（金币矿爆 `1~2` 枚大金币 `12`，单矿总计 `4~8` 枚 / `30~60 Gold`；能量矿爆 `3~5` 枚能量球 `13`，单矿总计 `6~10` 枚 / `72~120 Energy`）并广播 `EntityDespawn(DESPAWN_KILLED)`；残血与已击碎状态随网格节点持久化。
  - `ENTITY_SHOP_STAND = 7`（地牢商店展台）：每个商店房确定性生成 3 个展台（槽 1 从 4 种基础药水 `1..4` 随机；槽 2 按 `shopRestorePotionChance=0.2` 概率刷复原药水 `5`（45G），否则与槽 1 生命/能量互补；槽 3 为玩家未持有的中高阶武器），通过 `shop_price`（15/35/45/30/50/80 Gold）与 `shop_item_config_id` 同步价格与商品类型；全队共享库存先买先得，已售状态随网格节点持久化，离开商店清理旧房实体时广播 `DESPAWN_ROOM_CLEANUP`（非 `DESPAWN_CONSUMED`）。

### 5.5 高频通道

**快照（S→C，15Hz，单播）**

- 每个客户端收到**自己的**快照：内容为当前房间全部存活实体的全量状态，`last_input_seq` 为该客户端自己的校正锚点。
- 4 人规模下按客户端单播（而非组播同一份）是刻意的：`last_input_seq` 逐客户端不同，且带宽开销可忽略。

**输入（C→S，30Hz，批量）**

- 客户端每 33ms 发送一次 `InputBatch`，`inputs` 携带**所有未被 `last_input_seq` 确认的输入**。
- 单一可靠通道下输入理论上不丢；全量重发是为未来拆分不可靠通道预留的自愈能力，同时让"确认"语义显式化。
- 上限 120 条/批；超限视为协议违规：`ERR_INVALID_REQUEST` + 断开。
- 非对局状态（大厅/等待）收到的输入直接丢弃。

### 5.6 对局中断线处理

```
玩家 P 心跳超时（10s）
  → 服务端移除 P 的实体：EntityDespawn{[P.entity_id]} + PlayerLeft{P.uid, LEFT_DISCONNECT}
  → P 在后续所有规则判定中视同被击败：
      不阻塞出口集合判定（SRS §3.3）、结算中 alive=false
  → 剩余玩家继续游戏；最后一名玩家断线/离开时销毁会话
```

---

## 6. 核心时序

### 6.1 战斗循环

```
客户端 30Hz   ：采样输入 → seq 自增 → 存入待确认队列 → 发 InputBatch（全部未确认项）
服务端 30Hz   ：按 seq 顺序应用输入 → 推进固定 Tick 模拟（移动/子弹/AI/碰撞/伤害）
服务端 15Hz   ：组装全量快照（附该客户端 last_input_seq）→ 单播
客户端 渲染帧 ：本地玩家 = 预测 + 校正；远端实体 = 快照插值（延迟 100ms，只内插不外推）
```

### 6.2 房间切换与跨小关推进

```mermaid
sequenceDiagram
    participant S as 服务端
    participant C as 各客户端
    Note over S: 敌人清空（或 0 怪房 / 回溯已清房）
    S-->>C: EntityDespawn(KILLED) + DoorState{DOOR_OPEN} + FloorLayout
    Note over S: 门开且该方向有邻居时全员存活玩家圆心落入该方向门洞 trigger（N/S/E/W）<br/>或进入 RolePortal 布局 portal_zone（1-1→1-2→1-3）
    S->>S: 保存当前节点持久化状态 → 暂停模拟
    S-->>C: EntityDespawn{DESPAWN_ROOM_CLEANUP}（清理旧房实体）
    S-->>C: FloorLayout（更新 current_node_id / visited 或新小关拓扑）
    S-->>C: RoomTransition{map_id, node_id, doors_mask, entry_dir, ..., transition_seq, spawns}
    C->>S: RoomLoaded{map_id, transition_seq}（各自确认）
    Note over S: 收齐确认，或任一玩家 3s 未确认则超时强制激活
    S->>S: 生成或恢复目标节点实体（含敌怪安全出生距离校验）→ 恢复模拟
    S-->>C: EntitySpawn + DoorState + Snapshot（新房间首帧）
```

- **门洞碰撞（room-layout-bake.md §4）**：碰撞墙列表 = 布局 `walls` 按序 + 生效门挡板按 `N,S,E,W` 追加；方向 `dir` 挡板生效当且仅当 `(doors_mask & dir) == 0 || !door_open`。玩家 / 怪物 / 子弹 / 掉落放置统一使用该列表，切房与 `DoorState` 变化时重算；客户端预测必须逐字节同规则。
- **四向动态门与反方向出生**：玩家从方向 `dir`（`N=1, S=2, E=4, W=8`）离开当前节点时，服务端置目标房 `entry_dir = OppositeDoor(dir)` 并分配布局 `entry_spawns[入口方向]` 的 4 人出生点（位于门洞 trigger 外，防切房回弹），同时给予存活玩家至少 `0.8s` 进房短暂无敌保护；首次生成战斗房/Boss 房敌怪时自动校验并调整与当前入口出生组的安全距离，杜绝四向进房贴脸受击。
- **`transition_seq` 回溯防错配**：网格地牢支持自由回溯与跨小关复用同一 `map_id`，每次切房/切小关服务端单调递增 `RoomTransition.transition_seq`（初始为 `1`，跨小关不归零）。客户端 `RoomLoaded` 必须同时回显 `map_id` 与 `transition_seq`；当 `transition_seq > 0` 时服务端严格按 `transition_seq == current` 匹配，重复或过期确认一律忽略。
- **3s 超时防卡红门双保险**：若慢速客户端加载超过 3s 触发服务端超时激活，客户端过渡守卫缓存过渡期到达的 `DoorState`；同时服务端在 `phaseActive` 下收到在场玩家匹配当前 `transition_seq` 的迟到 `RoomLoaded` 时，向该玩家单播补发当前 `FloorLayout` 与 `DoorState`，确保客户端永不卡死在锁定红门状态。
- **节点持久化**：同小关内离开节点时保留存活敌怪、未拾取掉落（含满槽置换掉落的旧武器箱）、未售商店展台与矿石剩余血量/已毁状态；回溯已清房时 0 刷怪且立即 `DOOR_OPEN`。跨小关（经 `RolePortal` 中央传送门 `1-1 → 1-2 → 1-3`）时生成全新 `FloorLayout` 并重置节点集合。

### 6.3 结算与关闭

```
Boss 被击败 / 全员被击败
  → GameResult{match_id, outcome, duration_sec, results[]}（服务端已持久化）
  → RoomStatePush{state=ROOM_CLOSED}
  → 客户端回大厅；KCP 连接保留（§4.3）
```

---

## 7. 同步语义（客户端实现契约）

本节是对 SRS §7.3 / §7.4 在协议层的落实，客户端网络层必须按此实现。

### 7.1 校正（本地玩家）

1. 收到 `Snapshot`，读取 `last_input_seq`。
2. 若 `last_input_seq` < 本地已预测的输入 seq：恢复服务端权威状态，丢弃已确认输入，从 `last_input_seq + 1` 起用本地缓存的输入**逐条重放**，得到新预测位置。
3. 权威位置与重放结果差异超过阈值（数值待定，初值建议 0.05 unit）→ 位置直接拉回；否则向权威位置平滑收敛。
4. 待确认队列中 `seq ≤ last_input_seq` 的输入删除。

### 7.2 插值（远端实体）

- 每个远端实体维护快照历史缓冲；**渲染时间 = 最新快照本地到达时刻 − 100ms**（`interp_delay`）。
- 在渲染时间两侧的相邻快照之间对 `pos_x/pos_y` 线性插值；`facing` 按角度最短路径插值。
- 不做外推：渲染时间落后于最早缓冲快照时（严重卡顿）直接吸附到最新快照。
- 快照间隔 66ms（15Hz），100ms 延迟 ≈ 1.5 个快照间隔的缓冲余量。

### 7.3 实体生死与兜底

- **权威**：实体是否存在于世界中，以快照中是否出现为准。
- **事件是前导通知**：`EntitySpawn` / `EntityDespawn` 用于即时驱动特效、音效与流程（如 `DoorState` 解锁音），比快照提前最多一个快照周期。
- **兜底规则**：快照中出现客户端未知的 `entity_id` → 本地立即创建；`EntityDespawn` 先于快照到达 → 立即播放销毁表现并标记，快照确认后删除。
- 本地玩家开火时**立即**播放枪口特效（预测表现），但子弹实体不做本地预测，一律等 `EntitySpawn` + 快照。
- `EntityState.player_uid` 在玩家实体上必须是非零账号 ID，其余实体为 0；客户端以它与 `HandshakeAck.uid` 匹配来识别本地玩家，并与房间成员关联。账号 ID 与运行时 `entity_id` 是不同空间，不得按数值相等、位置或列表顺序推断身份；完整快照本身必须包含这一映射。
- `EntityState.config_id` 为非零、按 `EntityType` 分域的内置配置/表现资源键；`EntitySpawn` 与 `Snapshot` 对同一实体必须保持一致。客户端以 `(type, config_id)` 查本地资源，服务端以同一键查权威配置，不在网络上传输配置内容。MVP 的普通怪物配置键 `1` = 近战、`2` = 远程；玩家、Boss、子弹、生命恢复道具各自类型内使用键 `1`。同一键的资源与数值由两端配置保持一致；键 `0` 无效，不可用它代替缺失的实体配置。

---

## 8. 数值与单位

| 项 | 约定 |
|---|---|
| 位置 | `float32`，单位 = 世界单位（1 单位 = 1 地面 tile；Godot 客户端按 tile 尺寸换算到 Godot 坐标） |
| 角度（`facing` / `aim_angle`） | `float32`，单位 = 度；0° = +X（右），90° = +Y（上），逆时针 |
| 移动输入 | 已归一化 `float32`，模长 ≤ 1 |
| 生命值 / 伤害 / 恢复量 | `int32` |
| 为什么不用定点数 | 服务端权威单点模拟，无跨端确定性需求；SRS §9.2 已排除 Rollback |
| ID 空间 | `uid`（`uint64`）= 持久账号 ID；`entity_id`（`uint32`）= 会话内运行时实体 ID，服务端单调分配不复用；`room_id`（`uint32`）= 服务端生成的房间号；`map_id`（`uint32`）= 12 张 30×20 预制房间模板键（见下表）；`GameStart` 携带 `seed` 与 `1-1` 网格图全部节点按 `node_id` 升序排列的 `map_ids`（常规小关 5~7 房，Boss 小关 6~8 房） |
| 网格与四向门 | 5×5 逻辑网格，坐标 `+X` 为东、`+Y` 为北（客户端小地图 Y 轴向下绘制时按 `maxY - grid_y` 翻转）；4-bit 门掩码 `N=1, S=2, E=4, W=8`；房间角色枚举 `room_role / FloorNodeMeta.role`：`0=Start, 1=Normal, 2=Supply, 3=Elite, 4=Boss, 5=Shop, 6=Ore, 7=Portal` |
| 按钮 | `BTN_ATTACK`（bit0）按住持续；`BTN_INTERACT`（bit1）单帧边沿；`BTN_SKILL`（bit2）主动技能触发；`BTN_SWAP_WEAPON`（bit3）单帧边沿切换主/副武器 |

#### 8.1 内置 20 套可变尺寸预制房间模板总表（含 3 套 Boss 房 `9 / 19 / 20`）

几何（墙 / 门洞 / 触发区）与点位（出生点 / 怪物 / 道具 / 展台 / 矿石 / 传送门 / 清房宝箱）全部来自烘焙产物 `room_layouts.json`（契约见 [room-layout-bake.md](./room-layout-bake.md)）；下表仅为角色与玩法说明，尺寸与坐标以产物为准。

| `map_id` | 名称 | 角色 (`room_role`) | 说明 |
|---|---|---|---|
| `1` | Entry Hall（出生前厅） | `0` (`RoleStart`) | 起点固定 `(2, 2)`，0 怪安全房，进房门即开 |
| `2..5`, `13..17` | 普通战斗房模板池（9 套） | `1` (`RoleNormal`) | 四柱神殿 / 十字回廊 / 双翼掩体 / U型堡垒 / 紧凑深坑 / 双桥长廊 / 回廊大厅 / 错落堡垒 / 下沉凹室（支持 2 波次与 D3 分工小怪） |
| `6`, `7` | Fountain Shrine / Armory Vault | `2` (`RoleSupply`) | 独立宝箱房（0 怪，中央 1 个武器宝箱 `32`，开启必出随机武器） |
| `8`, `18` | Gladiator Altar / Blood Trial Arena | `3` (`RoleElite`) | 精英战斗房（含 `StatusFlagElite` 强化怪，支持 2 波次与 D3 分工小怪） |
| `9` | Lava Throne（熔岩王座） | `4` (`RoleBoss`) | Boss 房 #1（32×22；适配 `101` 地牢领主 / `102` 虚空大法师） |
| `19` | Twin Arena（双子竞技场） | `4` (`RoleBoss`) | Boss 房 #2（32×22；适配 `103+104` 冰火双子） |
| `20` | Void Sanctum（虚空巨像神殿） | `4` (`RoleBoss`) | Boss 房 #3（32×22；适配 `105` 重甲巨像 / `106` 虚空母巢） |
| `10` | Dungeon Shop（地牢商店） | `5` (`RoleShop`) | 0 怪事件房；3 个 `ENTITY_SHOP_STAND` 展台，1-3 必含 |
| `11` | Crystal Mine（晶簇矿洞） | `6` (`RoleOre`) | 0 怪事件房；金币矿(`201`) + 能量矿(`202`) 各 1 颗（80 HP） |
| `12` | Dimensional Portal（次元传送门） | `7` (`RolePortal`) | 0 怪终点房（1-1 / 1-2 最远叶节点）；`portal_zone` 传送门推进下一小关 |

---

## 9. 参数与配置总表

| 参数 | 默认值 | 归属 | 来源 |
|---|---|---|---|
| `server_tick_rate` | 30 Hz | 服务端 | SRS §7.2 |
| `snapshot_rate` | 15 Hz | 服务端 | SRS §7.2 区间取上限 |
| `input_send_rate` | 30 Hz | 客户端 | SRS §7.2 |
| `input_batch_max` | 120 条 | 服务端 | 本文档（超限断开） |
| `heartbeat_interval` | 3 s | 客户端 | §4.2 |
| `server_timeout` | 10 s | 服务端 | §4.2 |
| `interp_delay` | 100 ms | 客户端 | §7.2 |
| `reconcile_threshold` | 0.02 unit | 客户端 | §7.1（超阈值回滚重放 + 平滑纠偏） |
| `reconcile_snap_threshold` | 1.5 unit | 客户端 | §7.1（超大偏差硬拉回） |
| `room_loaded_timeout` | 3 s | 服务端 | §5.3 |
| `min_players_to_start` | 2 | 服务端 | 开发期可配 1 |
| `pickup_radius` | 2.2 unit | 双端 | 手动交互拾取/商店展台与地面气泡触发半径 |
| `resource_magnet_radius` | 3.5 unit | 服务端 | 资源掉落（金币/能量球）自动吸附触发半径 |
| `resource_magnet_start_speed` | 4.0 unit/s | 服务端 | 资源掉落自动吸附起步速度（Luban `GlobalConfig`） |
| `resource_magnet_accel` | 32.0 unit/s² | 服务端 | 资源掉落自动吸附加速度（Luban `GlobalConfig`） |
| `resource_magnet_speed` | 12.0 unit/s | 服务端 | 资源掉落自动吸附最大飞行速度 |
| `resource_collect_radius` | 0.6 unit | 服务端 | 资源掉落自动吸附结算半径 |
| `kcp_port` | 37777/UDP | 服务端 | 可配置 |
| `http_port` | 37780/TCP | 服务端 | 可配置 |
| KCP 参数 | nodelay=1, interval=10, resend=2, nc=1 | 服务端 | 待网络测试调优 |
| `downed_duration_sec` | 18 s | 服务端 | D1 濒死倒地流血倒计时 |
| `downed_move_speed_mult` | 0.35 | 双端 | D1 倒地爬行移速倍率（客户端预测必须同构） |
| `revive_radius` | 2.0 unit | 双端 | D1 团队救援触发半径 |
| `revive_duration_sec` | 2.5 s | 服务端 | D1 团队救援时长（共鸣圣光阵内翻倍速率 `2.0×`） |
| `wave_warning_delay_sec` | 1.2 s | 服务端 | D1 多波次战斗房落雷预警时长 |
| `talent_select_timeout_sec` | 15.0 s | 服务端 | D4 三选一局内天赋自动兜底倒计时（`1-1/1-3/1-5/2-3/2-5` 触发） |
| `default_stage_structure` | 3 大关 × 5 小关 | 双端 | D4 方案 B：3-5 终局 Boss 胜利，1-5/2-5 Boss 房开启跨大关传送门（1.5s 激活预热） |
| `proto_version` | 19 | 双端 | 随 proto 改动递增 |

---

## 10. 错误码

| 错误码 | 触发场景 | 连接处理 |
|---|---|---|
| `ERR_VERSION_MISMATCH` | 握手版本不一致 | 关闭 |
| `ERR_ROOM_LAYOUT_MISMATCH` | 握手 `room_layout_hash` 与服务端内嵌布局不一致 | 关闭 |
| `ERR_INVALID_TOKEN` | token 无效/过期 | 关闭 |
| `ERR_ALREADY_ONLINE` | 同账号二次握手 | 关闭（旧会话保留） |
| `ERR_SERVER_FULL` | 会话数上限 | 关闭 |
| `ERR_ROOM_NOT_FOUND` | 加入不存在的房间 | 保持 |
| `ERR_ROOM_FULL` | 加入已满房间 | 保持 |
| `ERR_GAME_ALREADY_STARTED` | 加入已开局房间 | 保持 |
| `ERR_ROOM_PASSWORD_MISMATCH` | 加入加密房间密码缺失或不匹配 | 保持 |
| `ERR_NOT_ROOM_OWNER` | 非房主开局 | 保持 |
| `ERR_INVALID_REQUEST` | 状态机不合法的请求 / 封包违规 | 业务兜底保持；封包违规关闭 |
| `ERR_KICKED_TIMEOUT` | 心跳超时 | 关闭 |

错误码只增不改号。`Error.message` 仅用于日志与调试 UI，客户端不得依赖其内容做逻辑判断。

---

## 11. 版本与代码生成

### 11.1 proto 修改流程

1. 修改 `Knight-Proto/knight.proto`（遵守文件头 6 条规则）。
2. 将 `HandshakeReq` 注释中的 `PROTO_VERSION` +1（任何改动都要，含仅新增）。
3. 执行 `./Knight-Tools/gen-proto.ps1` 全量重生成两端代码（脚本先清旧产物，防改名残留）。
4. 同步更新两端使用点；MVP 不写兼容层。

### 11.2 生成产物与运行时依赖

| 端 | 产物 | 运行时依赖 |
|---|---|---|
| Godot 客户端 | `Knight-Client/Scripts/Base/Gen/Proto/Knight.cs`（命名空间 `SepCore.Definition`，与 Luban 数据定义一致；Gen 下 Proto/DataTable 子目录按来源分离） | `Google.Protobuf`（NuGet PackageReference，见 `Knight-Client/Knight-Client.csproj`）；KCP 传输层为 kcp2k 源码 vendor（`Knight-Client/Scripts/ThirdParty/kcp2k`，见其 README） |
| Go 服务端 | `Knight-Server/protogen/knight.pb.go` | `google.golang.org/protobuf` |

### 11.3 生成与契约检查

提交生成代码时使用固定版本：`protoc 33.0`、`protoc-gen-go v1.36.10`；C# 编译对应 `Google.Protobuf 3.33.0`，Go 编译对应 `google.golang.org/protobuf v1.36.10`。先将生成工具加入 `PATH`，再运行：

```powershell
pwsh -NoProfile -File Knight-Tools/gen-proto.ps1
```

契约回归检查（Python 3.9+，建议安装在独立虚拟环境中）：

```sh
python -m pip install protobuf==6.33.0
python Knight-Tools/test-proto.py
```

检查会用 `protoc` 在临时目录编译描述符，验证消息 ID 与封包字段号、实体身份/配置字段、加载确认、伤害量、版本一致性及序列化往返，不改动生成产物。它不实现也不替代服务端运行时校验；`msg_id` 与 `payload` 是否匹配、输入合法性及状态机约束仍须由两端业务代码执行。

---

## 12. 待定项

| # | 事项 | 解决时机 |
|---|---|---|
| 1 | ~~`go_package = "knight-server/protogen"` 需与 `Knight-Server/go.mod` 的 module 路径对齐~~ **已解决**：go.mod module 名为 `knight-server`，与 go_package 一致，proto 无需改动 | 已解决（服务端骨架落地） |
| 2 | ~~服务端 KCP 选型~~ **已解决**：弃用 `xtaci/kcp-go` 的 UDPSession（其按 KCP 头 conv 号分会话，而 kcp2k 客户端 conv 恒 0、按远端地址分 peer，无法对接）；改为从 kcp2k 源码逐函数移植 Go 实现（`Knight-Server/internal/kcp2k`），含 channel/cookie 封帧与 Hello/Ping 生命周期（§2.1） | 已解决（服务端传输层落地） |
| 3 | 客户端运行时依赖已落地：`Google.Protobuf` NuGet PackageReference + kcp2k 源码 vendor（无额外 NuGet 依赖） | 已解决（客户端工程建立） |
| 4 | token 为服务端内存态，进程重启全员重新登录 | MVP 接受；持久化待后续 |
| 5 | `pickup_radius`、`reconcile_snap_threshold` 等数值 | P1 数值配置表 |
| 6 | `RoomSessionState.PREPARING` 与 `WAITING` 在 MVP 服务端等价处理（枚举保留对齐 SRS §6.1） | 如后续需要区分再启用 |
| 7 | KCP 初始参数为社区推荐值 | SRS §8.3 网络测试后调优 |
