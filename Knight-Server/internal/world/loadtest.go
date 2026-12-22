package world

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"knight-server/internal/event"
	"knight-server/internal/kcp2k"
	"knight-server/internal/tick"

	knight "knight-server/protogen"
)

// 并发压测参数合法边界（对齐 Docs/后台管理子系统设计文档 §5.7）。
const (
	LoadTestMinRooms          = 1
	LoadTestMaxRooms          = 64
	LoadTestMinPlayersPerRoom = 1
	LoadTestMaxPlayersPerRoom = 4
	LoadTestMinDurationSec    = 5
	LoadTestMaxDurationSec    = 300

	virtualRoomBaseID uint32 = 0x70000000
	virtualPlayerBase uint64 = 1 << 60
)

// 并发压测哨兵错误（供管理后台精确映射 HTTP 状态码）。
var (
	ErrLoadTestRunning       = errors.New("load test already running")
	ErrInvalidLoadTestConfig = errors.New("invalid load test config")
)

// LoadTestConfig 虚拟房间并发压测启动参数。
type LoadTestConfig struct {
	Rooms          int `json:"rooms"`
	PlayersPerRoom int `json:"players_per_room"`
	DurationSec    int `json:"duration_sec"`
}

// LoadTestPoint 压测期间 1Hz 采样的单点服务端性能指标。
type LoadTestPoint struct {
	TS            time.Time `json:"ts"`
	ElapsedSec    int       `json:"elapsed_sec"`
	ActiveRooms   int       `json:"active_rooms"`
	TotalEntities int       `json:"total_entities"`
	TickAvgMs     float64   `json:"tick_avg_ms"`
	TickP95Ms     float64   `json:"tick_p95_ms"`
	TickP99Ms     float64   `json:"tick_p99_ms"`
	TickMaxMs     float64   `json:"tick_max_ms"`
	OverrunTotal  uint64    `json:"overrun_total"`
	Goroutines    int       `json:"goroutines"`
}

// LoadTestStatus 并发压测当前或最近一次运行的只读状态快照。
type LoadTestStatus struct {
	Running        bool            `json:"running"`
	Rooms          int             `json:"rooms"`
	PlayersPerRoom int             `json:"players_per_room"`
	DurationSec    int             `json:"duration_sec"`
	StartedAt      *time.Time      `json:"started_at,omitempty"`
	FinishedAt     *time.Time      `json:"finished_at,omitempty"`
	ElapsedSec     int             `json:"elapsed_sec"`
	RemainingSec   int             `json:"remaining_sec"`
	ActiveRooms    int             `json:"active_rooms"`
	TotalEntities  int             `json:"total_entities"`
	Points         []LoadTestPoint `json:"points"`
}

// noopUIDSender 虚拟压测房间专用发送器：静默丢弃所有协议编码输出，零 KCP 发包、零网络干扰。
type noopUIDSender struct{}

func (noopUIDSender) SendToUID(uint64, []byte, kcp2k.Channel) bool { return true }

// LoadTester 服务端内嵌虚拟房间并发压测器。
// 在真实 tick.Runner 上挂载完全隔离的虚拟战斗房间与合成机器人输入驱动，
// 零 MySQL 写入、零 KCP 发包、零大厅/真实房间干扰，1Hz 采样 Tick 延迟与实体规模。
type LoadTester struct {
	runner         *tick.Runner
	tickRate       int
	sampleInterval time.Duration // 默认 1s（单测可覆写以加速验证）
	minDurationSec int           // 默认 LoadTestMinDurationSec（单测可覆写以验证自动到期）

	mu         sync.Mutex
	running    bool
	closed     bool
	cfg        LoadTestConfig
	startedAt  *time.Time
	finishedAt *time.Time
	points     []LoadTestPoint
	units      []*virtualRoomUnit
	cancelRun  context.CancelFunc
	runDone    chan struct{}
	runSeq     uint64
}

// NewLoadTester 构造虚拟房间并发压测器。
func NewLoadTester(runner *tick.Runner, tickRate int) *LoadTester {
	if tickRate <= 0 {
		tickRate = DefaultTickRate
	}
	return &LoadTester{
		runner:         runner,
		tickRate:       tickRate,
		sampleInterval: time.Second,
		minDurationSec: LoadTestMinDurationSec,
	}
}

func (lt *LoadTester) interval() time.Duration {
	if lt.sampleInterval > 0 {
		return lt.sampleInterval
	}
	return time.Second
}

func (lt *LoadTester) minDuration() int {
	if lt.minDurationSec > 0 {
		return lt.minDurationSec
	}
	return LoadTestMinDurationSec
}

func (lt *LoadTester) validateConfig(cfg LoadTestConfig) error {
	if lt.runner == nil {
		return fmt.Errorf("%w: nil tick runner", ErrInvalidLoadTestConfig)
	}
	if cfg.Rooms < LoadTestMinRooms || cfg.Rooms > LoadTestMaxRooms {
		return fmt.Errorf("%w: rooms=%d out of [%d, %d]", ErrInvalidLoadTestConfig, cfg.Rooms, LoadTestMinRooms, LoadTestMaxRooms)
	}
	if cfg.PlayersPerRoom < LoadTestMinPlayersPerRoom || cfg.PlayersPerRoom > LoadTestMaxPlayersPerRoom {
		return fmt.Errorf("%w: players_per_room=%d out of [%d, %d]", ErrInvalidLoadTestConfig, cfg.PlayersPerRoom, LoadTestMinPlayersPerRoom, LoadTestMaxPlayersPerRoom)
	}
	minDur := lt.minDuration()
	if cfg.DurationSec < minDur || cfg.DurationSec > LoadTestMaxDurationSec {
		return fmt.Errorf("%w: duration_sec=%d out of [%d, %d]", ErrInvalidLoadTestConfig, cfg.DurationSec, minDur, LoadTestMaxDurationSec)
	}
	return nil
}

// Start 校验参数并在真实 tick.Runner 上启动一轮隔离虚拟房间并发压测。
func (lt *LoadTester) Start(cfg LoadTestConfig) (LoadTestStatus, error) {
	if err := lt.validateConfig(cfg); err != nil {
		return LoadTestStatus{}, err
	}

	lt.mu.Lock()
	if lt.closed {
		lt.mu.Unlock()
		return LoadTestStatus{}, fmt.Errorf("%w: load tester is closed", ErrInvalidLoadTestConfig)
	}
	if lt.running {
		lt.mu.Unlock()
		return LoadTestStatus{}, ErrLoadTestRunning
	}

	var cfgSnap *GameConfigSnapshot
	if defaultConfigRegistry != nil {
		cfgSnap = defaultConfigRegistry.Current()
	}
	snapshotEvery := lt.tickRate / DefaultSnapshotRate
	if snapshotEvery < 1 {
		snapshotEvery = 1
	}

	now := time.Now()
	lt.runSeq++
	seq := lt.runSeq
	baseSeed := uint64(now.UnixNano()) ^ (seq * 0x9e3779b97f4a7c15)
	if baseSeed == 0 {
		baseSeed = 1
	}

	units := make([]*virtualRoomUnit, cfg.Rooms)
	for i := 0; i < cfg.Rooms; i++ {
		units[i] = newVirtualRoomUnit(i, cfg.PlayersPerRoom, lt.tickRate, snapshotEvery, baseSeed+uint64(i)*1009, cfgSnap)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	lt.running = true
	lt.cfg = cfg
	lt.startedAt = &now
	lt.finishedAt = nil
	lt.points = make([]LoadTestPoint, 0, cfg.DurationSec+1)
	lt.units = units
	lt.cancelRun = cancel
	lt.runDone = done

	for _, u := range units {
		lt.runner.Add(u)
	}

	go lt.runSampler(ctx, seq, cfg, now, units, done)

	status := lt.statusLocked(now)
	lt.mu.Unlock()
	return status, nil
}

// Stop 立即终止当前压测、从 tick.Runner 卸载所有虚拟房间并等待清理完成；保留已采集的 Points。
func (lt *LoadTester) Stop() LoadTestStatus {
	lt.mu.Lock()
	cancel := lt.cancelRun
	done := lt.runDone
	lt.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
	return lt.Status()
}

// Status 返回当前或最近一次压测的并发安全只读快照（深拷贝 Points 切片）。
func (lt *LoadTester) Status() LoadTestStatus {
	lt.mu.Lock()
	defer lt.mu.Unlock()
	return lt.statusLocked(time.Now())
}

// Close 幂等优雅关闭：若存在进行中的压测则立即停止并等待资源清理完成。
func (lt *LoadTester) Close() {
	lt.mu.Lock()
	lt.closed = true
	cancel := lt.cancelRun
	done := lt.runDone
	lt.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

func (lt *LoadTester) statusLocked(now time.Time) LoadTestStatus {
	st := LoadTestStatus{
		Running:        lt.running,
		Rooms:          lt.cfg.Rooms,
		PlayersPerRoom: lt.cfg.PlayersPerRoom,
		DurationSec:    lt.cfg.DurationSec,
		Points:         make([]LoadTestPoint, len(lt.points)),
	}
	copy(st.Points, lt.points)

	if lt.startedAt != nil {
		t := *lt.startedAt
		st.StartedAt = &t
	}
	if lt.finishedAt != nil {
		t := *lt.finishedAt
		st.FinishedAt = &t
	}

	if lt.running && lt.startedAt != nil {
		elapsed := int(now.Sub(*lt.startedAt).Seconds())
		if elapsed < 0 {
			elapsed = 0
		}
		if elapsed > lt.cfg.DurationSec {
			elapsed = lt.cfg.DurationSec
		}
		st.ElapsedSec = elapsed
		rem := lt.cfg.DurationSec - elapsed
		if rem < 0 {
			rem = 0
		}
		st.RemainingSec = rem
		st.ActiveRooms, st.TotalEntities = countUnitEntities(lt.units)
	} else if lt.startedAt != nil && lt.finishedAt != nil {
		elapsed := int(math.Round(lt.finishedAt.Sub(*lt.startedAt).Seconds()))
		if elapsed < 0 {
			elapsed = 0
		}
		if elapsed > lt.cfg.DurationSec {
			elapsed = lt.cfg.DurationSec
		}
		st.ElapsedSec = elapsed
		st.RemainingSec = 0
		st.ActiveRooms = 0
		st.TotalEntities = 0
	}
	return st
}

func (lt *LoadTester) runSampler(ctx context.Context, seq uint64, cfg LoadTestConfig, startedAt time.Time, units []*virtualRoomUnit, done chan struct{}) {
	defer close(done)

	ticker := time.NewTicker(lt.interval())
	defer ticker.Stop()

	deadline := time.NewTimer(time.Duration(cfg.DurationSec) * time.Second)
	defer deadline.Stop()

	for {
		if ctx.Err() != nil {
			lt.detachUnits(units)
			lt.markFinished(seq)
			return
		}
		select {
		case <-ctx.Done():
			lt.detachUnits(units)
			lt.markFinished(seq)
			return
		case <-deadline.C:
			lt.appendSample(seq, startedAt, cfg.DurationSec, units)
			lt.detachUnits(units)
			lt.markFinished(seq)
			return
		case <-ticker.C:
			if ctx.Err() != nil {
				lt.detachUnits(units)
				lt.markFinished(seq)
				return
			}
			lt.appendSample(seq, startedAt, cfg.DurationSec, units)
		}
	}
}

func (lt *LoadTester) appendSample(seq uint64, startedAt time.Time, maxDurSec int, units []*virtualRoomUnit) {
	now := time.Now()
	elapsed := int(math.Round(now.Sub(startedAt).Seconds()))
	if elapsed < 0 {
		elapsed = 0
	}
	if elapsed > maxDurSec {
		elapsed = maxDurSec
	}

	stats := lt.runner.Stats()
	activeRooms, totalEntities := countUnitEntities(units)

	pt := LoadTestPoint{
		TS:            now,
		ElapsedSec:    elapsed,
		ActiveRooms:   activeRooms,
		TotalEntities: totalEntities,
		TickAvgMs:     stats.AvgMs,
		TickP95Ms:     stats.P95Ms,
		TickP99Ms:     stats.P99Ms,
		TickMaxMs:     stats.MaxMs,
		OverrunTotal:  stats.OverrunTotal,
		Goroutines:    runtime.NumGoroutine(),
	}

	lt.mu.Lock()
	if lt.runSeq == seq && lt.running {
		lt.points = append(lt.points, pt)
	}
	lt.mu.Unlock()
}

func (lt *LoadTester) detachUnits(units []*virtualRoomUnit) {
	if len(units) == 0 {
		return
	}
	for _, u := range units {
		u.stopped.Store(true)
		u.active.Store(false)
		u.entityCount.Store(0)
	}
	if lt.runner == nil {
		return
	}

	removed := make(chan struct{})
	lt.runner.Post(func() {
		for _, u := range units {
			lt.runner.RemoveNow(u)
		}
		close(removed)
	})

	timeout := 5 * lt.runner.Dt()
	if timeout < 500*time.Millisecond {
		timeout = 500 * time.Millisecond
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case <-removed:
	case <-timer.C:
	}
}

func (lt *LoadTester) markFinished(seq uint64) {
	now := time.Now()
	lt.mu.Lock()
	defer lt.mu.Unlock()
	if lt.runSeq != seq {
		return
	}
	if lt.cancelRun != nil {
		lt.cancelRun()
		lt.cancelRun = nil
	}
	lt.running = false
	lt.finishedAt = &now
	lt.units = nil
}

func countUnitEntities(units []*virtualRoomUnit) (activeRooms int, totalEntities int) {
	for _, u := range units {
		if u.active.Load() {
			activeRooms++
			totalEntities += int(u.entityCount.Load())
		}
	}
	return activeRooms, totalEntities
}

// ---------------------------------------------------------------- 虚拟战斗房驱动单元

var _ tick.Tickable = (*virtualRoomUnit)(nil)

// virtualRoomUnit 包装一个完全隔离的 *Room，在每个 30Hz tick 注入合成移动/瞄准/开火/技能输入，
// 真实驱动碰撞、怪物 AI、弹道与快照编码；房间清怪或团灭后自动重建，保持稳定压测负载。
type virtualRoomUnit struct {
	roomIndex      int
	roomID         uint32
	playersPerRoom int
	tickRate       int
	snapshotEvery  int
	baseSeed       uint64
	cfgSnap        *GameConfigSnapshot

	// 以下字段仅在 tick.Runner 模拟 goroutine 上读写（构造阶段除外）
	room         *Room
	respawnCount uint64
	botTick      uint64
	inputSeq     []uint32

	// 跨 goroutine 只读统计与停机标记
	stopped     atomic.Bool
	active      atomic.Bool
	entityCount atomic.Int32
}

func newVirtualRoomUnit(roomIndex, playersPerRoom, tickRate, snapshotEvery int, baseSeed uint64, cfgSnap *GameConfigSnapshot) *virtualRoomUnit {
	u := &virtualRoomUnit{
		roomIndex:      roomIndex,
		roomID:         virtualRoomBaseID + uint32(roomIndex+1),
		playersPerRoom: playersPerRoom,
		tickRate:       tickRate,
		snapshotEvery:  snapshotEvery,
		baseSeed:       baseSeed,
		cfgSnap:        cfgSnap,
		inputSeq:       make([]uint32, playersPerRoom),
	}
	u.respawnRoom()
	u.updateMetrics()
	return u
}

func (u *virtualRoomUnit) Tick(dt time.Duration) {
	if u.stopped.Load() {
		u.active.Store(false)
		u.entityCount.Store(0)
		return
	}

	if u.room == nil || u.room.phase == phaseClosed {
		u.respawnRoom()
	}

	// 若虚拟玩家意外触发切房进入 loading，立即确认加载避免 3s 空等
	if u.room.phase == phaseLoading {
		for _, p := range u.room.players {
			u.room.handleRoomLoadedWithSeq(p.UID, u.room.mapDef.ID, u.room.transitionSeq)
		}
	}

	// 若当前战斗房已清怪（无活怪）且已运行至少 1s，自动重建下一轮战斗房保持真实 AI 与弹道负载
	if u.room.phase == phaseActive && u.room.aliveEnemyCount() == 0 && u.room.tickNum >= uint32(u.tickRate) {
		u.respawnRoom()
	}

	if u.room.phase == phaseActive {
		u.injectBotInputs()
	}

	u.room.Tick(dt)

	if u.room.phase == phaseClosed {
		u.respawnRoom()
	}

	u.updateMetrics()
}

func (u *virtualRoomUnit) respawnRoom() {
	u.respawnCount++
	seed := u.baseSeed + u.respawnCount*0x9e3779b97f4a7c15
	if seed == 0 {
		seed = 1
	}

	uids := make([]uint64, u.playersPerRoom)
	loadouts := make([]event.PlayerLoadout, u.playersPerRoom)
	for i := 0; i < u.playersPerRoom; i++ {
		uid := virtualPlayerBase + uint64(u.roomIndex)*16 + uint64(i+1)
		uids[i] = uid
		loadouts[i] = event.PlayerLoadout{
			UID:            uid,
			CharacterID:    uint32(1 + (u.roomIndex+i)%4),
			WeaponID:       uint32(1 + (u.roomIndex+i)%7),
			CharacterLevel: 1,
		}
		u.inputSeq[i] = 0
	}

	r, _ := newRoom(roomConfig{
		roomID:             u.roomID,
		seed:               seed,
		totalMinorStages:   DefaultTotalMinorStages,
		playerUIDs:         uids,
		playerLoadouts:     loadouts,
		loadedTimeoutTicks: 1,
		snapshotEveryTicks: u.snapshotEvery,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		coinMultiplier:     1.0,
		cfgSnap:            u.cfgSnap,
		uidSender:          noopUIDSender{},
		onMatchFinish:      nil, // 零 MySQL 写库、零事件总线发布
	})

	// 直接切入带敌怪的战斗节点，避免停留在 0 怪的 RoleStart 出生房
	if combatNode := pickCombatNode(r.floor); combatNode != nil {
		r.floor.CurrentNodeID = combatNode.NodeID
		combatNode.Visited = true
		r.mapDef = mapOrStart(combatNode.MapID)
		r.entryDir = firstDoorDir(combatNode.DoorsMask)
		r.refreshGeom()
		r.resetPlayersForTransition(r.mapDef.EntrySpawnsFor(r.entryDir))
	}

	for _, p := range r.players {
		p.Loaded = true
	}
	r.activate()
	u.room = r
}

func (u *virtualRoomUnit) injectBotInputs() {
	u.botTick++
	for i, p := range u.room.players {
		if !p.Alive {
			continue
		}
		// 持续战斗压测中能量低于 25% 时自动补满，确保高耗蓝武器持续发射弹道
		if p.MaxEnergy > 0 && p.Energy < p.MaxEnergy/4 {
			p.Energy = p.MaxEnergy
		}

		phase := float64(u.botTick)*0.07 + float64(i)*1.57 + float64(u.roomIndex)*0.31
		moveX := float32(math.Cos(phase))
		moveY := float32(math.Sin(phase * 1.3))

		aimAngle := float32(math.Mod(phase*1.7, 2*math.Pi))
		if target := nearestAliveEnemy(p.Pos, u.room.enemies); target != nil {
			aimAngle = float32(math.Atan2(float64(target.Pos.Y-p.Pos.Y), float64(target.Pos.X-p.Pos.X)))
		}

		var buttons uint32
		if (u.botTick+uint64(i*7))%25 < 20 {
			buttons |= uint32(knight.InputButtons_BTN_ATTACK)
		}
		if (u.botTick+uint64(i*19))%90 == 0 {
			buttons |= uint32(knight.InputButtons_BTN_SKILL)
		}

		u.inputSeq[i]++
		cmd := &knight.InputCmd{
			Seq:      u.inputSeq[i],
			MoveX:    moveX,
			MoveY:    moveY,
			AimAngle: aimAngle,
			Buttons:  buttons,
		}
		u.room.enqueueInputBatch(p.UID, &knight.InputBatch{
			FirstSeq: cmd.Seq,
			Inputs:   []*knight.InputCmd{cmd},
		})
	}
}

func (u *virtualRoomUnit) updateMetrics() {
	if u.stopped.Load() || u.room == nil || u.room.phase == phaseClosed {
		u.active.Store(false)
		u.entityCount.Store(0)
		return
	}
	count := u.room.alivePlayerCount() +
		u.room.aliveEnemyCount() +
		len(u.room.projectiles) +
		len(u.room.pickups) +
		countUnsoldShopStands(u.room.shopStands) +
		countAliveDestructibles(u.room.destructibles)
	u.active.Store(true)
	u.entityCount.Store(int32(count))
}

func pickCombatNode(floor *FloorInstance) *FloorNodeState {
	if floor == nil {
		return nil
	}
	var fallback *FloorNodeState
	for _, n := range floor.Nodes {
		if n == nil {
			continue
		}
		m := mapOrStart(n.MapID)
		if len(m.EnemySpawns) == 0 {
			continue
		}
		if n.Role == RoleNormal || n.Role == RoleElite {
			return n
		}
		if fallback == nil {
			fallback = n
		}
	}
	return fallback
}

func firstDoorDir(mask uint32) uint32 {
	for _, dir := range AllDoorDirs {
		if mask&dir != 0 {
			return dir
		}
	}
	return DoorNone
}

func nearestAliveEnemy(pos Vec2, enemies []*EnemyEntity) *EnemyEntity {
	var best *EnemyEntity
	bestDistSq := math.MaxFloat64
	for _, e := range enemies {
		if e == nil || !e.Alive {
			continue
		}
		dx := float64(e.Pos.X - pos.X)
		dy := float64(e.Pos.Y - pos.Y)
		d2 := dx*dx + dy*dy
		if d2 < bestDistSq {
			bestDistSq = d2
			best = e
		}
	}
	return best
}

func countUnsoldShopStands(stands []*ShopStandEntity) int {
	n := 0
	for _, s := range stands {
		if s != nil && !s.Sold {
			n++
		}
	}
	return n
}

func countAliveDestructibles(ores []*DestructibleEntity) int {
	n := 0
	for _, o := range ores {
		if o != nil && o.Alive {
			n++
		}
	}
	return n
}
