package world

import (
	"context"
	"log"
	"math"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"knight-server/internal/event"
	"knight-server/internal/kcp2k"
	"knight-server/internal/protocol"
	"knight-server/internal/tick"

	knight "knight-server/protogen"
)

// MatchRecorder 对局结算持久化接口（生产由 store.Store + snowflake.Node 实现，测试可为 nil 或 fake）。
type MatchRecorder interface {
	RecordMatch(ctx context.Context, outcome knight.GameOutcome, durationSec uint32, seed uint64, players []MatchPlayerStat) (matchID uint64, err error)
}

// MatchMetaRecorder 可选扩展对局持久化接口：除基础字段外额外接收关卡进度、清房数与 Boss ID。
// 当 Recorder 同时实现本接口时，Manager 优先调用 RecordMatchWithMeta；否则平滑回退至 RecordMatch。
type MatchMetaRecorder interface {
	MatchRecorder
	RecordMatchWithMeta(ctx context.Context, outcome knight.GameOutcome, durationSec uint32, seed uint64, meta MatchMeta, players []MatchPlayerStat) (matchID uint64, err error)
}

// Config 战斗世界配置（零值字段回落为协议默认值）。
type Config struct {
	TickRate           int           // 模拟频率（默认 30Hz）
	SnapshotRate       int           // 快照频率（默认 15Hz）
	RoomLoadedTimeout  time.Duration // RoomLoaded 超时（默认 3s）
	MoveSpeed          float32       // 玩家移动速度（世界单位/秒，默认 3.0）
	PlayerRadius       float32       // 玩家碰撞半径（世界单位，默认 5/32）
	PlayerHP           int32         // 玩家初始生命值（默认 100）
	TotalMajorStages   uint32        // 总大关数（默认 3：1 ~ 3 大关）
	TotalMinorStages   uint32        // 每大关小关数（默认 5：X-1 ~ X-5）
	SharedResourceDrop *bool         // 矿石/怪物金币掉落是否全队存活玩家共享（nil 默认 true）
	Recorder           MatchRecorder // 可选对局持久化器
}

func (c Config) withDefaults() Config {
	if c.TickRate <= 0 {
		c.TickRate = DefaultTickRate
	}
	if c.SnapshotRate <= 0 {
		c.SnapshotRate = DefaultSnapshotRate
	}
	if c.RoomLoadedTimeout <= 0 {
		c.RoomLoadedTimeout = DefaultRoomLoadedTimeout
	}
	if c.MoveSpeed <= 0 {
		c.MoveSpeed = DefaultMoveSpeed
	}
	if c.PlayerRadius <= 0 {
		c.PlayerRadius = DefaultPlayerRadius
	}
	if c.PlayerHP <= 0 {
		c.PlayerHP = DefaultPlayerHP
	}
	return c
}

// Manager 战斗世界管理器：
//   - 实现 session.Router（负责消息域 64~127）
//   - 订阅大厅 GameStarted / MemberLeft 事件，管理活跃对局 Room 的生命周期与 tick.Runner 挂载。
type Manager struct {
	cfg                Config
	snapshotEveryTicks int
	loadedTimeoutTicks int
	runner             *tick.Runner
	uidSender          UIDSender
	rejecter           Rejecter
	bus                *event.Bus
	fallbackMatchSeq   atomic.Uint64
	coinMultBits       atomic.Uint64
	coinMultExplicit   atomic.Bool
	coinMultRegVer     atomic.Uint64
	persistWG          sync.WaitGroup

	mu     sync.RWMutex
	rooms  map[uint32]*Room
	roomOf map[uint64]*Room
}

// NewManager 构造战斗世界管理器并订阅大厅生命周期事件。
func NewManager(cfg Config, runner *tick.Runner, uidSender UIDSender, rejecter Rejecter, bus *event.Bus) *Manager {
	cfg = cfg.withDefaults()
	every := cfg.TickRate / cfg.SnapshotRate
	if every < 1 {
		every = 1
	}
	timeoutTicks := int(math.Round(cfg.RoomLoadedTimeout.Seconds() * float64(cfg.TickRate)))
	if timeoutTicks < 1 {
		timeoutTicks = 1
	}
	m := &Manager{
		cfg:                cfg,
		snapshotEveryTicks: every,
		loadedTimeoutTicks: timeoutTicks,
		runner:             runner,
		uidSender:          uidSender,
		rejecter:           rejecter,
		bus:                bus,
		rooms:              make(map[uint32]*Room),
		roomOf:             make(map[uint64]*Room),
	}
	m.coinMultBits.Store(math.Float64bits(1.0))
	event.Subscribe(bus, event.GameStarted, m.onGameStarted)
	event.Subscribe(bus, event.MemberLeft, m.onMemberLeft)
	return m
}

// RoomCount 当前活跃战斗房间数（诊断/测试用）。
func (m *Manager) RoomCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.rooms)
}

// CoinMultiplier 返回当前生效的新开对局蓝币结算倍率（默认 1.0，并发安全）。
// 同时兼容 P0 SetCoinMultiplier 与 P1 DefaultConfigRegistry().ApplyOverrides：
// 若未显式 SetCoinMultiplier，或注册表 runtime.coin_multiplier 在之后发生热更，则读取注册表当前快照值。
func (m *Manager) CoinMultiplier() float64 {
	if defaultConfigRegistry != nil {
		if !m.coinMultExplicit.Load() || m.coinMultRegVer.Load() != defaultConfigRegistry.runtimeCoinVer.Load() {
			if snap := defaultConfigRegistry.Current(); snap != nil && snap.CoinMultiplier > 0 && !math.IsNaN(snap.CoinMultiplier) && !math.IsInf(snap.CoinMultiplier, 0) {
				return snap.CoinMultiplier
			}
		}
	}
	v := math.Float64frombits(m.coinMultBits.Load())
	if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 1.0
	}
	return v
}

// SetCoinMultiplier 并发安全地更新新开对局蓝币结算倍率（钳制至 [0.1, 10.0]；NaN/Inf 忽略）。
// 遵循对局快照隔离原则：仅影响此后新创建的战斗房间，进行中的对局不受中途突变影响。
func (m *Manager) SetCoinMultiplier(mult float64) {
	if math.IsNaN(mult) || math.IsInf(mult, 0) {
		return
	}
	if mult < 0.1 {
		mult = 0.1
	} else if mult > 10.0 {
		mult = 10.0
	}
	m.coinMultBits.Store(math.Float64bits(mult))
	if defaultConfigRegistry != nil {
		m.coinMultRegVer.Store(defaultConfigRegistry.runtimeCoinVer.Load())
	}
	m.coinMultExplicit.Store(true)
}

// RoomsSnapshot 返回当前全部活跃战斗房间的只读摘要快照（按 RoomID 升序，无锁读取各房原子快照，零竞态）。
func (m *Manager) RoomsSnapshot() []BattleRoomSummary {
	m.mu.RLock()
	rooms := make([]*Room, 0, len(m.rooms))
	for _, r := range m.rooms {
		rooms = append(rooms, r)
	}
	m.mu.RUnlock()

	now := time.Now()
	out := make([]BattleRoomSummary, 0, len(rooms))
	for _, r := range rooms {
		snap := r.summarySnap.Load()
		if snap == nil {
			continue
		}
		cp := *snap
		cp.Players = append([]BattlePlayerSummary(nil), snap.Players...)
		if !cp.StartedAt.IsZero() {
			if sec := now.Sub(cp.StartedAt).Seconds(); sec > 0 {
				cp.ElapsedSec = uint32(math.Round(sec))
			}
		}
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RoomID < out[j].RoomID })
	return out
}

// ForceCloseRoom 强制终止指定战斗房间（管理后台调用）。
// 严格遵守 tick.Runner 单线程模型：经 runner.Post 在模拟 goroutine 上安全关闭房间、注销 Tickable、
// 清理索引并发布 event.GameEnded（触发大厅下发 ROOM_CLOSED）；返回 false 表示房间不存在。
func (m *Manager) ForceCloseRoom(roomID uint32, reason string) bool {
	m.mu.RLock()
	room, ok := m.rooms[roomID]
	m.mu.RUnlock()
	if !ok {
		return false
	}
	if reason == "" {
		reason = "admin_force_close"
	}

	m.runner.Post(func() {
		if room.phase == phaseClosed {
			return
		}
		room.phase = phaseClosed
		m.runner.RemoveNow(room)

		var removed bool
		m.mu.Lock()
		if m.rooms[roomID] == room {
			delete(m.rooms, roomID)
			removed = true
		}
		for _, p := range room.players {
			if m.roomOf[p.UID] == room {
				delete(m.roomOf, p.UID)
			}
		}
		m.mu.Unlock()

		if removed {
			log.Printf("[world] room %d force-closed (reason=%s)", roomID, reason)
			event.Publish(m.bus, event.GameEnded, event.GameEndedArgs{
				RoomID: roomID,
				Reason: reason,
			})
		}
	})
	return true
}

// Route 实现 session.Router：分发游戏域消息（64~127）。
func (m *Manager) Route(uid uint64, _ string, connID string, env *knight.Envelope) {
	switch env.Payload.(type) {
	case *knight.Envelope_RoomLoaded:
		room := m.roomForUID(uid)
		if room == nil {
			return
		}
		rl := env.GetRoomLoaded()
		mapID := rl.GetMapId()
		transitionSeq := rl.GetTransitionSeq()
		m.runner.Post(func() {
			room.handleRoomLoadedWithSeq(uid, mapID, transitionSeq)
		})
	case *knight.Envelope_TalentSelect:
		room := m.roomForUID(uid)
		if room == nil {
			return
		}
		ts := env.GetTalentSelect()
		offerSeq := ts.GetOfferSeq()
		talentID := ts.GetTalentId()
		m.runner.Post(func() {
			room.handleTalentSelect(uid, offerSeq, talentID)
		})
	case *knight.Envelope_InputBatch:
		batch := env.GetInputBatch()
		if err := validateInputBatch(batch); err != nil {
			if m.rejecter != nil {
				m.rejecter.Reject(connID, knight.ErrorCode_ERR_INVALID_REQUEST, err.Error())
			}
			return
		}
		room := m.roomForUID(uid)
		if room == nil {
			// 非对局状态收到的输入直接丢弃（protocol.md §5.5）
			return
		}
		m.runner.Post(func() {
			room.enqueueInputBatch(uid, batch)
		})
	default:
		if data, err := protocol.EncodeError(knight.ErrorCode_ERR_INVALID_REQUEST, "unsupported game message"); err == nil {
			m.uidSender.SendToUID(uid, data, kcp2k.ChannelReliable)
		}
	}
}

// onGameStarted 响应大厅开局：创建战斗房间、立即下发首房间 RoomTransition 并注册到 tick.Runner。
func (m *Manager) onGameStarted(args event.GameStartedArgs) {
	var cfgSnap *GameConfigSnapshot
	if defaultConfigRegistry != nil {
		cfgSnap = defaultConfigRegistry.Current()
	}
	var room *Room
	var spawns []*knight.SpawnAssignment
	room, spawns = newRoom(roomConfig{
		roomID:             args.RoomID,
		seed:               args.Seed,
		totalMajorStages:   m.cfg.TotalMajorStages,
		totalMinorStages:   m.cfg.TotalMinorStages,
		sharedResourceDrop: m.cfg.SharedResourceDrop,
		playerUIDs:         args.PlayerUIDs,
		playerLoadouts:     args.PlayerLoadouts,
		loadedTimeoutTicks: m.loadedTimeoutTicks,
		snapshotEveryTicks: m.snapshotEveryTicks,
		moveSpeed:          m.cfg.MoveSpeed,
		playerRadius:       m.cfg.PlayerRadius,
		playerHP:           m.cfg.PlayerHP,
		coinMultiplier:     m.CoinMultiplier(),
		cfgSnap:            cfgSnap,
		uidSender:          m.uidSender,
		onMatchFinish: func(report MatchFinishReport) {
			m.onRoomFinished(room, report)
		},
	})

	m.mu.Lock()
	m.rooms[args.RoomID] = room
	for _, uid := range args.PlayerUIDs {
		m.roomOf[uid] = room
	}
	m.mu.Unlock()

	// 网格地牢模式：先下发首小关 FloorLayout，再紧随下发首房间 RoomTransition（同一可靠通道保序）
	if room.floor != nil {
		if layoutData, err := protocol.Encode(&knight.Envelope{Payload: &knight.Envelope_FloorLayout{
			FloorLayout: room.floor.ToProto(),
		}}); err == nil {
			for _, uid := range args.PlayerUIDs {
				m.uidSender.SendToUID(uid, layoutData, kcp2k.ChannelReliable)
			}
		} else {
			log.Printf("[world] encode floor layout failed: %v", err)
		}
	}

	// 紧随 GameStart 下发首房间 RoomTransition（同一可靠通道保序，protocol.md §5.3）
	if data, err := protocol.Encode(&knight.Envelope{Payload: &knight.Envelope_RoomTransition{
		RoomTransition: room.buildRoomTransition(spawns),
	}}); err == nil {
		for _, uid := range args.PlayerUIDs {
			m.uidSender.SendToUID(uid, data, kcp2k.ChannelReliable)
		}
	} else {
		log.Printf("[world] encode room transition failed: %v", err)
	}

	m.runner.Add(room)
}

// onRoomFinished 在 tick goroutine 上收到对局胜利/失败回调：
// 立即注销房间，异步持久化并下发 GameResult + event.GameEnded（避免阻塞 30Hz 模拟循环）。
func (m *Manager) onRoomFinished(room *Room, report MatchFinishReport) {
	m.runner.RemoveNow(room)

	// 先递增 persistWG 再从 m.rooms 注销，确保外部观测到 RoomCount()==0 后立即调用 WaitPersist 不会与 Add(1) 竞态。
	m.persistWG.Add(1)

	m.mu.Lock()
	if m.rooms[report.RoomID] == room {
		delete(m.rooms, report.RoomID)
	}
	for _, uid := range report.RecipientUID {
		if m.roomOf[uid] == room {
			delete(m.roomOf, uid)
		}
	}
	m.mu.Unlock()

	go func() {
		defer m.persistWG.Done()
		m.persistAndBroadcastResult(report)
	}()
}

// WaitPersist 等待所有在途对局结算写库与结果下发协程完成（供优雅停机在 runner.Stop 之后调用）。
func (m *Manager) WaitPersist(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		m.persistWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *Manager) persistAndBroadcastResult(report MatchFinishReport) {
	var matchID uint64
	if m.cfg.Recorder != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		var (
			id  uint64
			err error
		)
		if metaRec, ok := m.cfg.Recorder.(MatchMetaRecorder); ok {
			id, err = metaRec.RecordMatchWithMeta(ctx, report.Outcome, report.DurationSec, report.Seed, MatchMeta{
				ReachedStage: report.ReachedStage,
				RoomsCleared: report.RoomsCleared,
				BossID:       report.BossID,
			}, report.Players)
		} else {
			id, err = m.cfg.Recorder.RecordMatch(ctx, report.Outcome, report.DurationSec, report.Seed, report.Players)
		}
		cancel()
		if err != nil {
			log.Printf("[world] room %d record match failed: %v", report.RoomID, err)
		} else {
			matchID = id
		}
	}
	if matchID == 0 {
		matchID = m.fallbackMatchSeq.Add(1)
	}

	results := make([]*knight.PlayerResult, 0, len(report.Players))
	for _, p := range report.Players {
		results = append(results, &knight.PlayerResult{
			Uid:              p.UID,
			Kills:            p.Kills,
			DamageDealt:      p.DamageDealt,
			DamageTaken:      p.DamageTaken,
			Alive:            p.Alive,
			CoinsEarned:      p.CoinsEarned,
			CoinsProgress:    p.CoinsProgress,
			CoinsKills:       p.CoinsKills,
			CoinsGoldConvert: p.CoinsGoldConvert,
			CoinsBonus:       p.CoinsBonus,
			GoldRemaining:    p.GoldRemaining,
		})
	}

	if data, err := protocol.Encode(&knight.Envelope{Payload: &knight.Envelope_GameResult{
		GameResult: &knight.GameResult{
			MatchId:     matchID,
			Outcome:     report.Outcome,
			DurationSec: report.DurationSec,
			Results:     results,
		},
	}}); err == nil {
		for _, uid := range report.RecipientUID {
			m.uidSender.SendToUID(uid, data, kcp2k.ChannelReliable)
		}
	} else {
		log.Printf("[world] encode game result failed: %v", err)
	}

	reason := event.GameEndDefeat
	if report.Outcome == knight.GameOutcome_OUTCOME_VICTORY {
		reason = event.GameEndVictory
	}
	log.Printf("[world] room %d finished (outcome=%s, match_id=%d, duration=%ds)",
		report.RoomID, reason, matchID, report.DurationSec)
	event.Publish(m.bus, event.GameEnded, event.GameEndedArgs{
		RoomID: report.RoomID,
		Reason: reason,
	})
}

// onMemberLeft 响应玩家断线或退房：从战斗房间移除实体并广播 PlayerLeft，空房则注销。
func (m *Manager) onMemberLeft(args event.MemberLeftArgs) {
	m.mu.Lock()
	room, ok := m.roomOf[args.UID]
	if ok {
		delete(m.roomOf, args.UID)
	}
	m.mu.Unlock()
	if !ok {
		return
	}

	roomID := room.id
	uid := args.UID
	reason := args.Reason
	m.runner.Post(func() {
		if empty := room.removePlayer(uid, reason); empty {
			m.runner.RemoveNow(room)
			var removed bool
			m.mu.Lock()
			if m.rooms[roomID] == room {
				delete(m.rooms, roomID)
				removed = true
			}
			m.mu.Unlock()
			if removed {
				event.Publish(m.bus, event.GameEnded, event.GameEndedArgs{
					RoomID: roomID,
					Reason: event.GameEndEmpty,
				})
			}
		}
	})
}

func (m *Manager) roomForUID(uid uint64) *Room {
	m.mu.RLock()
	room := m.roomOf[uid]
	m.mu.RUnlock()
	return room
}
