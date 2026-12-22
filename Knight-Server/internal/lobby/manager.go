// Package lobby 实现房间大厅（Docs/protocol.md §5.2，消息域 32~63）：
// 创建/按号加入/退出/准备/房主开局。成员任何变化全量广播 RoomStatePush。
// 房间状态变化经事件总线发布（Docs/server-event-pipeline.md），供战绩/日志等
// 内部消费方订阅；客户端状态同步仍走 RoomStatePush 全量广播，两条管线互不干扰。
// 房间校验规则（协议契约）：
//   - 单房最多 MaxPlayers 人；开局后禁止加入
//   - 房主才有开始权限，人数 ≥ MinPlayers 才能开局
//   - 房主退出 → 最早加入者继任；房间空 → 销毁
//   - 对局中（RUNNING）成员离开：不再广播 RoomStatePush（游戏内由 world 广播 PlayerLeft）；
//     对局结束/关闭时经 event.GameEnded 统一清理房间与成员索引并下发 ROOM_CLOSED
package lobby

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"log"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"knight-server/internal/event"
	"knight-server/internal/kcp2k"
	"knight-server/internal/protocol"
	"knight-server/internal/world"

	knight "knight-server/protogen"
)

// CharacterChecker 校验玩家是否持有指定角色及其当前等级（由上层 store/account 注入）；
// 为 nil 时（纯内存单测）默认所有角色 1..4 均已持有且等级为 1。
type CharacterChecker interface {
	GetCharacterLevel(ctx context.Context, uid uint64, characterID uint32) (level uint32, owned bool, err error)
}

// Config 大厅配置。
type Config struct {
	MaxPlayers int // 单房人数上限（协议 4）
	MinPlayers int // 开局最少人数（协议默认 2，开发期可配 1）
	MaxRooms   int // 同时存在房间数上限
	// SeedGenerator 可选随机种子生成器（测试可注入固定种子）；为空时使用加密随机数。
	SeedGenerator func() uint64
	// DungeonGenerator 可选 GameStart.map_ids 生成器（须与 world 侧 1-1 网格图拓扑一致）；
	// 为空时按 world 默认大关/小关数生成 1-1 网格图节点 map_id 列表。
	DungeonGenerator func(seed uint64) []uint32
	// CharacterChecker 可选角色持有与等级校验器；为空时放行 1..4 全部角色（Lv1）。
	CharacterChecker CharacterChecker
	// LoadoutMinInterval 单玩家 SetLoadout 最小间隔；<=0 时默认 200ms。
	LoadoutMinInterval time.Duration
	// ChatMinInterval 单玩家 RoomChatReq 最小间隔；<=0 时默认 1s。
	ChatMinInterval time.Duration
	// Now 可选时钟源（测试注入）；为空时使用 time.Now。
	Now func() time.Time
}

// 限流默认间隔（角色/武器范围、密码与聊天上限全部由 Luban TbGlobalConfig / TbCharacterStatsConfig / TbWeaponConfig 驱动）。
const (
	defaultLoadoutInterval = 200 * time.Millisecond
	defaultChatInterval    = time.Second
)

// Member 房间成员。ConnID 由 session 层管理，广播按 uid 定向发送（UIDSender）。
type Member struct {
	UID            uint64
	Name           string
	Ready          bool
	CharacterID    uint32
	WeaponID       uint32
	CharacterLevel uint32
	lastLoadoutAt  time.Time
	lastChatAt     time.Time
}

// Room 游戏房间（大厅阶段）。
type Room struct {
	ID       uint32
	State    knight.RoomSessionState // MVP 只用 WAITING / RUNNING / CLOSED
	password string                  // 可选房间密码；空 = 公开房间。不进广播，成员列表不泄露
	members  []*Member               // 按加入顺序；members[0] 为当前房主
}

// owner 当前房主。
func (r *Room) owner() *Member { return r.members[0] }

// find 按 uid 找成员。
func (r *Room) find(uid uint64) *Member {
	for _, m := range r.members {
		if m.UID == uid {
			return m
		}
	}
	return nil
}

// remove 移除成员；若房主离开则由最早加入者继任。返回被移除者。
func (r *Room) remove(uid uint64) *Member {
	for i, m := range r.members {
		if m.UID == uid {
			r.members = append(r.members[:i], r.members[i+1:]...)
			return m
		}
	}
	return nil
}

// full 是否满员。
func (r *Room) full(max int) bool { return len(r.members) >= max }

// pushRoomState 组 RoomStatePush 消息（全量快照式）。
func pushRoomState(r *Room) *knight.Envelope {
	members := make([]*knight.RoomMember, 0, len(r.members))
	defaultCharID := world.Global().DefaultCharacterID
	defaultWeaponID := world.Global().DefaultWeaponID
	for _, m := range r.members {
		charID := m.CharacterID
		if charID == 0 {
			charID = defaultCharID
		}
		weaponID := m.WeaponID
		if weaponID == 0 {
			weaponID = defaultWeaponID
		}
		charLv := m.CharacterLevel
		if charLv == 0 {
			charLv = 1
		}
		members = append(members, &knight.RoomMember{
			Uid:            m.UID,
			Name:           m.Name,
			Ready:          m.Ready,
			CharacterId:    charID,
			WeaponId:       weaponID,
			CharacterLevel: charLv,
		})
	}
	return &knight.Envelope{Payload: &knight.Envelope_RoomStatePush{RoomStatePush: &knight.RoomStatePush{
		RoomId:   r.ID,
		State:    r.State,
		OwnerUid: r.owner().UID,
		Members:  members,
	}}}
}

// Sender 发送抽象（kcp2k.Server 满足）；用于连接域的请求应答（replyError）。
type Sender interface {
	Send(connID string, data []byte, channel kcp2k.Channel)
}

// UIDSender 按 uid 定向发送（session.Manager 满足）；用于用户域广播。
// 接口定义在使用方（Go 惯例），实现方不感知本包。
type UIDSender interface {
	SendToUID(uid uint64, data []byte, channel kcp2k.Channel) bool
}

// Manager 大厅管理器。Route 由 session 层调用（gate goroutine），
// SessionEnd 事件触发断线退房——命令与事件处理器同在 gate goroutine 上串行执行，
// 房间表无并发写；互斥锁仅为诊断读接口（RoomCount/RoomsSnapshot）与管理热控兜底。
type Manager struct {
	cfg        Config
	minPlayers atomic.Int32
	gate       Sender    // 连接域：请求应答按发起连接定向
	uidSender  UIDSender // 用户域：广播按 uid 定向
	bus        *event.Bus

	mu         sync.Mutex
	rooms      map[uint32]*Room
	roomOf     map[uint64]uint32 // uid → 房间号
	nextRoomID uint32
}

// RoomMemberSummary 大厅房间成员只读摘要（供管理后台展示）。
type RoomMemberSummary struct {
	UID            uint64 `json:"uid,string"`
	Name           string `json:"name"`
	Ready          bool   `json:"ready"`
	CharacterID    uint32 `json:"character_id"`
	WeaponID       uint32 `json:"weapon_id"`
	CharacterLevel uint32 `json:"character_level"`
}

// RoomSummary 大厅房间只读摘要（供管理后台展示）。
type RoomSummary struct {
	RoomID      uint32              `json:"room_id"`
	State       string              `json:"state"` // WAITING / RUNNING / CLOSED
	HasPassword bool                `json:"has_password"`
	OwnerUID    uint64              `json:"owner_uid,string"`
	PlayerCount int                 `json:"player_count"`
	MaxPlayers  int                 `json:"max_players"`
	Members     []RoomMemberSummary `json:"members"`
}

// NewManager 构造并订阅 SessionEnd（断线/超时 → 在房间内按退房处理）。
// 订阅随进程常驻（对齐客户端 NetworkEventBridge 约定），不退订。
func NewManager(cfg Config, gate Sender, uidSender UIDSender, bus *event.Bus) *Manager {
	if cfg.LoadoutMinInterval <= 0 {
		cfg.LoadoutMinInterval = defaultLoadoutInterval
	}
	if cfg.ChatMinInterval <= 0 {
		cfg.ChatMinInterval = defaultChatInterval
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	m := &Manager{
		cfg:        cfg,
		gate:       gate,
		uidSender:  uidSender,
		bus:        bus,
		rooms:      make(map[uint32]*Room),
		roomOf:     make(map[uint64]uint32),
		nextRoomID: 1,
	}
	m.minPlayers.Store(int32(cfg.MinPlayers))
	event.Subscribe(bus, event.SessionEnd, func(args event.SessionEndArgs) {
		m.onSessionEnd(args.UID)
	})
	event.Subscribe(bus, event.GameEnded, func(args event.GameEndedArgs) {
		m.onGameEnded(args.RoomID)
	})
	return m
}

// RoomCount 当前房间数（诊断用）。
func (m *Manager) RoomCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.rooms)
}

// MinPlayers 返回当前生效的开局最少人数（原子读取）。
func (m *Manager) MinPlayers() int {
	return int(m.minPlayers.Load())
}

// SetMinPlayers 运行时原子更新开局最少人数（钳制至 [1, MaxPlayers]）。
func (m *Manager) SetMinPlayers(n int) {
	if n < 1 {
		n = 1
	}
	if m.cfg.MaxPlayers > 0 && n > m.cfg.MaxPlayers {
		n = m.cfg.MaxPlayers
	}
	m.minPlayers.Store(int32(n))
}

// RoomsSnapshot 返回当前全部活跃大厅房间的只读快照（按 RoomID 升序）。
func (m *Manager) RoomsSnapshot() []RoomSummary {
	m.mu.Lock()
	out := make([]RoomSummary, 0, len(m.rooms))
	defaultCharID := world.Global().DefaultCharacterID
	defaultWeaponID := world.Global().DefaultWeaponID
	for _, r := range m.rooms {
		if r.State == knight.RoomSessionState_ROOM_CLOSED {
			continue
		}
		var ownerUID uint64
		if len(r.members) > 0 {
			ownerUID = r.members[0].UID
		}
		members := make([]RoomMemberSummary, 0, len(r.members))
		for _, mem := range r.members {
			charID := mem.CharacterID
			if charID == 0 {
				charID = defaultCharID
			}
			weaponID := mem.WeaponID
			if weaponID == 0 {
				weaponID = defaultWeaponID
			}
			charLv := mem.CharacterLevel
			if charLv == 0 {
				charLv = 1
			}
			members = append(members, RoomMemberSummary{
				UID:            mem.UID,
				Name:           mem.Name,
				Ready:          mem.Ready,
				CharacterID:    charID,
				WeaponID:       weaponID,
				CharacterLevel: charLv,
			})
		}
		out = append(out, RoomSummary{
			RoomID:      r.ID,
			State:       roomSessionStateString(r.State),
			HasPassword: r.password != "",
			OwnerUID:    ownerUID,
			PlayerCount: len(r.members),
			MaxPlayers:  m.cfg.MaxPlayers,
			Members:     members,
		})
	}
	m.mu.Unlock()

	sort.Slice(out, func(i, j int) bool { return out[i].RoomID < out[j].RoomID })
	return out
}

func roomSessionStateString(st knight.RoomSessionState) string {
	switch st {
	case knight.RoomSessionState_ROOM_WAITING:
		return "WAITING"
	case knight.RoomSessionState_ROOM_RUNNING:
		return "RUNNING"
	case knight.RoomSessionState_ROOM_CLOSED:
		return "CLOSED"
	default:
		return "UNKNOWN"
	}
}

// ForceCloseRoom 强制解散指定等待中（WAITING）的大厅房间：
// 清理索引、广播 RoomStatePush{ROOM_CLOSED} 并发布 event.RoomDestroyed。
// 若房间不存在或已开局（RUNNING，应交由 world.Manager.ForceCloseRoom 经 tick.Runner.Post 终止），返回 false。
func (m *Manager) ForceCloseRoom(roomID uint32) bool {
	m.mu.Lock()
	room, ok := m.rooms[roomID]
	if !ok || room.State != knight.RoomSessionState_ROOM_WAITING {
		m.mu.Unlock()
		return false
	}
	delete(m.rooms, roomID)
	for _, mem := range room.members {
		if m.roomOf[mem.UID] == roomID {
			delete(m.roomOf, mem.UID)
		}
	}
	room.State = knight.RoomSessionState_ROOM_CLOSED
	m.mu.Unlock()

	if len(room.members) > 0 {
		m.broadcast(room)
	}
	log.Printf("[lobby] room %d force-closed by admin", roomID)
	event.Publish(m.bus, event.RoomDestroyed, event.RoomDestroyedArgs{RoomID: roomID})
	return true
}

// ---------------------------------------------------------------- 消息入口

// Route 实现 session.Router：分发大厅消息，未知消息按 ERR_INVALID_REQUEST 应答。
// 各 handler 在持锁状态下收集待发布事件（返回闭包），Route 在锁外统一发布——
// 事件处理器同步执行，持锁发布会让回调大厅方法的处理器死锁。
func (m *Manager) Route(uid uint64, name string, connID string, env *knight.Envelope) {
	// 涉及外部存储查询的逻辑在锁外完成，避免持锁阻塞或死锁。
	var defaultCharLv uint32 = 1
	var loadoutLv uint32 = 1
	var loadoutOwned = true
	switch env.Payload.(type) {
	case *knight.Envelope_CreateRoomReq, *knight.Envelope_JoinRoomReq:
		defaultCharLv, _ = m.queryCharacter(uid, world.Global().DefaultCharacterID)
	case *knight.Envelope_SetLoadout:
		if errMsg := m.checkAndMarkLoadoutRate(uid); errMsg != "" {
			m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, errMsg)
			return
		}
		req := env.GetSetLoadout()
		if world.IsValidCharacterID(req.GetCharacterId()) {
			loadoutLv, loadoutOwned = m.queryCharacter(uid, req.GetCharacterId())
		}
	}

	var pending []func()
	m.mu.Lock()
	switch env.Payload.(type) {
	case *knight.Envelope_CreateRoomReq:
		pending = m.handleCreate(uid, name, connID, env.GetCreateRoomReq(), defaultCharLv)
	case *knight.Envelope_JoinRoomReq:
		pending = m.handleJoin(uid, name, connID, env.GetJoinRoomReq(), defaultCharLv)
	case *knight.Envelope_LeaveRoom:
		pending = m.handleLeave(uid)
	case *knight.Envelope_SetReady:
		pending = m.handleSetReady(uid, connID, env.GetSetReady())
	case *knight.Envelope_SetLoadout:
		pending = m.handleSetLoadout(uid, connID, env.GetSetLoadout(), loadoutLv, loadoutOwned)
	case *knight.Envelope_RoomChatReq:
		pending = m.handleRoomChat(uid, connID, env.GetRoomChatReq())
	case *knight.Envelope_StartGame:
		pending = m.handleStart(uid, connID)
	case *knight.Envelope_GetRoomListReq:
		pending = m.handleGetRoomList(connID)
	default:
		// 64~127 游戏内消息：由 world 路由处理
		m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, "not implemented yet")
	}
	m.mu.Unlock()
	for _, p := range pending {
		p()
	}
}

// checkAndMarkLoadoutRate 在查询外部存储前校验房间状态与每玩家 SetLoadout 最小间隔，
// 防止高频 SetLoadout 在单线程 KCP gate goroutine 上放大为数据库阻塞。
func (m *Manager) checkAndMarkLoadoutRate(uid uint64) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	roomID, ok := m.roomOf[uid]
	if !ok {
		return "not in a room"
	}
	room := m.rooms[roomID]
	if room.State != knight.RoomSessionState_ROOM_WAITING {
		return "game already started"
	}
	mem := room.find(uid)
	if mem == nil {
		return "not in a room"
	}
	now := m.cfg.Now()
	if !mem.lastLoadoutAt.IsZero() && now.Sub(mem.lastLoadoutAt) < m.cfg.LoadoutMinInterval {
		return "loadout change too frequent"
	}
	mem.lastLoadoutAt = now
	return ""
}

// queryCharacter 查询角色持有与等级；未配 CharacterChecker 时全部放行（Lv1），默认角色 1 始终合法。
func (m *Manager) queryCharacter(uid uint64, characterID uint32) (uint32, bool) {
	if m.cfg.CharacterChecker == nil {
		return 1, true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	lv, owned, err := m.cfg.CharacterChecker.GetCharacterLevel(ctx, uid, characterID)
	if err != nil {
		log.Printf("[lobby] query character failed uid=%d char=%d: %v", uid, characterID, err)
		if characterID == 1 {
			return 1, true
		}
		return 1, false
	}
	if !owned && characterID == 1 {
		return 1, true
	}
	if lv == 0 {
		lv = 1
	}
	return lv, owned
}

// onSessionEnd 会话结束（断线/超时）：在房间内按退房处理并广播。
func (m *Manager) onSessionEnd(uid uint64) {
	m.mu.Lock()
	pending := m.leave(uid, event.LeaveDisconnect)
	m.mu.Unlock()
	for _, p := range pending {
		p()
	}
}

// onGameEnded 响应游戏域对局结束/房间关闭：清理 rooms 与 roomOf 索引，
// 若仍有在场成员则下发 RoomStatePush{ROOM_CLOSED}（protocol.md §6.3），避免玩家被锁死在旧房间。
func (m *Manager) onGameEnded(roomID uint32) {
	m.mu.Lock()
	room, ok := m.rooms[roomID]
	if !ok {
		m.mu.Unlock()
		return
	}
	delete(m.rooms, roomID)
	for _, mem := range room.members {
		if m.roomOf[mem.UID] == roomID {
			delete(m.roomOf, mem.UID)
		}
	}
	room.State = knight.RoomSessionState_ROOM_CLOSED
	m.mu.Unlock()

	if len(room.members) > 0 {
		m.broadcast(room)
	}
	log.Printf("[lobby] room %d closed (game ended)", roomID)
	event.Publish(m.bus, event.RoomDestroyed, event.RoomDestroyedArgs{RoomID: roomID})
}

// ---------------------------------------------------------------- 房间操作

func (m *Manager) handleCreate(uid uint64, name, connID string, req *knight.CreateRoomReq, defaultCharLv uint32) []func() {
	if _, inRoom := m.roomOf[uid]; inRoom {
		m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, "already in a room")
		return nil
	}
	if len(m.rooms) >= m.cfg.MaxRooms {
		m.replyError(connID, knight.ErrorCode_ERR_SERVER_FULL, "too many rooms")
		return nil
	}
	// 密码可选：空 = 公开房间；非空最长 32 字符
	if len(req.GetPassword()) > world.Global().MaxRoomPasswordBytes {
		m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, "password too long")
		return nil
	}

	room := &Room{ID: m.nextRoomID, State: knight.RoomSessionState_ROOM_WAITING, password: req.GetPassword()}
	m.nextRoomID++
	room.members = append(room.members, &Member{
		UID:            uid,
		Name:           name,
		CharacterID:    world.Global().DefaultCharacterID,
		WeaponID:       world.Global().DefaultWeaponID,
		CharacterLevel: defaultCharLv,
	})
	m.rooms[room.ID] = room
	m.roomOf[uid] = room.ID

	log.Printf("[lobby] room %d created by uid=%d (password=%t)", room.ID, uid, room.password != "")
	m.broadcast(room)
	roomID := room.ID
	return []func(){func() {
		event.Publish(m.bus, event.RoomCreated, event.RoomCreatedArgs{RoomID: roomID, OwnerUID: uid})
	}}
}

func (m *Manager) handleJoin(uid uint64, name, connID string, req *knight.JoinRoomReq, defaultCharLv uint32) []func() {
	if _, inRoom := m.roomOf[uid]; inRoom {
		m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, "already in a room")
		return nil
	}
	room, ok := m.rooms[req.RoomId]
	if !ok {
		m.replyError(connID, knight.ErrorCode_ERR_ROOM_NOT_FOUND, "room not found")
		return nil
	}
	// 加密房间必须密码匹配；公开房间忽略入参密码
	if room.password != "" && req.GetPassword() != room.password {
		m.replyError(connID, knight.ErrorCode_ERR_ROOM_PASSWORD_MISMATCH, "room password mismatch")
		return nil
	}
	if room.State != knight.RoomSessionState_ROOM_WAITING {
		m.replyError(connID, knight.ErrorCode_ERR_GAME_ALREADY_STARTED, "game already started")
		return nil
	}
	if room.full(m.cfg.MaxPlayers) {
		m.replyError(connID, knight.ErrorCode_ERR_ROOM_FULL, "room full")
		return nil
	}

	room.members = append(room.members, &Member{
		UID:            uid,
		Name:           name,
		CharacterID:    world.Global().DefaultCharacterID,
		WeaponID:       world.Global().DefaultWeaponID,
		CharacterLevel: defaultCharLv,
	})
	m.roomOf[uid] = room.ID

	log.Printf("[lobby] uid=%d joined room %d (%d/%d)", uid, room.ID, len(room.members), m.cfg.MaxPlayers)
	m.broadcast(room)
	roomID := room.ID
	return []func(){func() {
		event.Publish(m.bus, event.MemberJoined, event.MemberJoinedArgs{RoomID: roomID, UID: uid, Name: name})
	}}
}

func (m *Manager) handleLeave(uid uint64) []func() {
	// 在大厅时退出：按协议忽略（不回错）
	return m.leave(uid, event.LeaveActive)
}

// leave 执行退房；返回待发布事件（调用方须在锁外执行）。
// 房主离开由最早加入者继任；房间空则销毁。
func (m *Manager) leave(uid uint64, reason string) []func() {
	roomID, ok := m.roomOf[uid]
	if !ok {
		return nil
	}
	room := m.rooms[roomID]
	wasOwner := room.owner().UID == uid // 房主恒为 members[0]，先于 remove 判断
	room.remove(uid)
	delete(m.roomOf, uid)

	var pending []func()
	pending = append(pending, func() {
		event.Publish(m.bus, event.MemberLeft, event.MemberLeftArgs{RoomID: roomID, UID: uid, Reason: reason})
	})
	if len(room.members) == 0 {
		// 无人则销毁
		delete(m.rooms, roomID)
		log.Printf("[lobby] room %d destroyed (empty)", roomID)
		pending = append(pending, func() {
			event.Publish(m.bus, event.RoomDestroyed, event.RoomDestroyedArgs{RoomID: roomID})
		})
		return pending
	}
	log.Printf("[lobby] uid=%d left room %d, owner now uid=%d", uid, roomID, room.owner().UID)
	if wasOwner {
		// 房主离开 → 最早加入者继任（remove 后 members[0] 即新任房主）
		toUID := room.owner().UID
		pending = append(pending, func() {
			event.Publish(m.bus, event.OwnerChanged, event.OwnerChangedArgs{RoomID: roomID, FromUID: uid, ToUID: toUID})
		})
	}
	// 仅在 ROOM_WAITING 阶段广播成员变化 RoomStatePush；
	// ROOM_RUNNING 期间由 world 广播 PlayerLeft，大厅不再发 RoomStatePush（protocol.md §5.6）。
	if room.State == knight.RoomSessionState_ROOM_WAITING {
		m.broadcast(room)
	}
	return pending
}

func (m *Manager) handleSetReady(uid uint64, connID string, req *knight.SetReady) []func() {
	roomID, ok := m.roomOf[uid]
	if !ok {
		m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, "not in a room")
		return nil
	}
	room := m.rooms[roomID]
	if room.State != knight.RoomSessionState_ROOM_WAITING {
		m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, "game already started")
		return nil
	}
	room.find(uid).Ready = req.Ready
	m.broadcast(room)
	return nil // 准备状态无独立事件，RoomStatePush 已覆盖
}

func (m *Manager) handleSetLoadout(uid uint64, connID string, req *knight.SetLoadout, charLevel uint32, owned bool) []func() {
	roomID, ok := m.roomOf[uid]
	if !ok {
		m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, "not in a room")
		return nil
	}
	room := m.rooms[roomID]
	if room.State != knight.RoomSessionState_ROOM_WAITING {
		m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, "game already started")
		return nil
	}
	charID := req.GetCharacterId()
	weaponID := req.GetWeaponId()
	if !world.IsValidCharacterID(charID) {
		m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, "invalid character_id")
		return nil
	}
	if !world.IsValidWeaponID(weaponID) {
		m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, "invalid weapon_id")
		return nil
	}
	if !owned {
		m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, "character not owned")
		return nil
	}
	mem := room.find(uid)
	if mem == nil {
		m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, "not in a room")
		return nil
	}
	mem.CharacterID = charID
	mem.WeaponID = weaponID
	if charLevel == 0 {
		charLevel = 1
	}
	mem.CharacterLevel = charLevel
	m.broadcast(room)
	return nil
}

func (m *Manager) handleRoomChat(uid uint64, connID string, req *knight.RoomChatReq) []func() {
	roomID, ok := m.roomOf[uid]
	if !ok {
		m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, "not in a room")
		return nil
	}
	room := m.rooms[roomID]
	if room.State != knight.RoomSessionState_ROOM_WAITING {
		m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, "chat only allowed in waiting room")
		return nil
	}
	mem := room.find(uid)
	if mem == nil {
		m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, "not in a room")
		return nil
	}
	now := m.cfg.Now()
	if !mem.lastChatAt.IsZero() && now.Sub(mem.lastChatAt) < m.cfg.ChatMinInterval {
		m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, "chat too frequent")
		return nil
	}
	content := strings.TrimSpace(req.GetContent())
	n := utf8.RuneCountInString(content)
	if n == 0 || n > world.Global().MaxRoomChatRunes {
		m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, "invalid chat content length")
		return nil
	}
	data, err := protocol.Encode(&knight.Envelope{Payload: &knight.Envelope_RoomChatPush{
		RoomChatPush: &knight.RoomChatPush{
			SenderUid:   uid,
			SenderName:  mem.Name,
			Content:     content,
			TimestampMs: now.UnixMilli(),
		},
	}})
	if err != nil {
		log.Printf("[lobby] encode room chat push failed: %v", err)
		return nil
	}
	mem.lastChatAt = now
	for _, member := range room.members {
		m.uidSender.SendToUID(member.UID, data, kcp2k.ChannelReliable)
	}
	return nil
}

func (m *Manager) handleStart(uid uint64, connID string) []func() {
	roomID, ok := m.roomOf[uid]
	if !ok {
		m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, "not in a room")
		return nil
	}
	room := m.rooms[roomID]
	if room.owner().UID != uid {
		m.replyError(connID, knight.ErrorCode_ERR_NOT_ROOM_OWNER, "not room owner")
		return nil
	}
	if room.State != knight.RoomSessionState_ROOM_WAITING {
		m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, "game already started")
		return nil
	}
	if len(room.members) < m.MinPlayers() {
		m.replyError(connID, knight.ErrorCode_ERR_INVALID_REQUEST, "not enough players")
		return nil
	}

	room.State = knight.RoomSessionState_ROOM_RUNNING

	// 基于随机种子生成 1-1 小关网格图，GameStart.map_ids = 全部节点 map_id（按 node_id 升序）
	seed := m.nextSeed()
	var mapIDs []uint32
	if m.cfg.DungeonGenerator != nil {
		mapIDs = m.cfg.DungeonGenerator(seed)
	} else {
		mapIDs = world.GenerateFloorGraph(seed, world.DefaultMajorStage, 1, world.DefaultTotalMinorStages).MapIDs()
	}
	if data, err := protocol.Encode(&knight.Envelope{Payload: &knight.Envelope_GameStart{
		GameStart: &knight.GameStart{MapIds: mapIDs, Seed: seed},
	}}); err == nil {
		for _, mem := range room.members {
			m.uidSender.SendToUID(mem.UID, data, kcp2k.ChannelReliable)
		}
	}

	log.Printf("[lobby] room %d game started (%d players, seed=%d, maps=%v)", room.ID, len(room.members), seed, mapIDs)
	m.broadcast(room) // RoomStatePush{RUNNING}

	playerUIDs := make([]uint64, 0, len(room.members))
	playerLoadouts := make([]event.PlayerLoadout, 0, len(room.members))
	defaultCharID := world.Global().DefaultCharacterID
	defaultWeaponID := world.Global().DefaultWeaponID
	for _, mem := range room.members {
		playerUIDs = append(playerUIDs, mem.UID)
		charID := mem.CharacterID
		if charID == 0 {
			charID = defaultCharID
		}
		weaponID := mem.WeaponID
		if weaponID == 0 {
			weaponID = defaultWeaponID
		}
		charLv := mem.CharacterLevel
		if charLv == 0 {
			charLv = 1
		}
		playerLoadouts = append(playerLoadouts, event.PlayerLoadout{
			UID:            mem.UID,
			CharacterID:    charID,
			WeaponID:       weaponID,
			CharacterLevel: charLv,
		})
	}
	startRoomID := room.ID
	return []func(){func() {
		event.Publish(m.bus, event.GameStarted, event.GameStartedArgs{
			RoomID:         startRoomID,
			MapIDs:         mapIDs,
			Seed:           seed,
			PlayerUIDs:     playerUIDs,
			PlayerLoadouts: playerLoadouts,
		})
	}}
}

func (m *Manager) nextSeed() uint64 {
	if m.cfg.SeedGenerator != nil {
		if s := m.cfg.SeedGenerator(); s != 0 {
			return s
		}
	}
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		if s := binary.LittleEndian.Uint64(b[:]); s != 0 {
			return s
		}
	}
	return uint64(time.Now().UnixNano())
}

// ---------------------------------------------------------------- 广播/应答

// broadcast 向房间全体成员全量下发 RoomStatePush（协议：任何变化全量广播）。
// 用户域广播按 uid 定向发送，不感知传输层 connID。
func (m *Manager) broadcast(room *Room) {
	data, err := protocol.Encode(pushRoomState(room))
	if err != nil {
		log.Printf("[lobby] encode room state failed: %v", err)
		return
	}
	for _, mem := range room.members {
		m.uidSender.SendToUID(mem.UID, data, kcp2k.ChannelReliable)
	}
}

// replyError 应答错误（不断开；大厅类错误均为业务可恢复错误）。
func (m *Manager) replyError(connID string, code knight.ErrorCode, message string) {
	if data, err := protocol.EncodeError(code, message); err == nil {
		m.gate.Send(connID, data, kcp2k.ChannelReliable)
	}
}

// handleGetRoomList 应答当前房间列表（GetRoomListResp）：
// 全部非 CLOSED 房间的摘要，按房间号升序；不泄露密码本身。
func (m *Manager) handleGetRoomList(connID string) []func() {
	ids := make([]uint32, 0, len(m.rooms))
	for id := range m.rooms {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	rooms := make([]*knight.RoomSummary, 0, len(ids))
	for _, id := range ids {
		r := m.rooms[id]
		if r.State == knight.RoomSessionState_ROOM_CLOSED {
			continue
		}
		rooms = append(rooms, &knight.RoomSummary{
			RoomId:      r.ID,
			HasPassword: r.password != "",
			PlayerCount: uint32(len(r.members)),
			State:       r.State,
		})
	}

	data, err := protocol.Encode(&knight.Envelope{Payload: &knight.Envelope_GetRoomListResp{
		GetRoomListResp: &knight.GetRoomListResp{Rooms: rooms},
	}})
	if err != nil {
		log.Printf("[lobby] encode room list failed: %v", err)
		return nil
	}
	m.gate.Send(connID, data, kcp2k.ChannelReliable)
	return nil
}
