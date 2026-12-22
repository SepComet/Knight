package world

import (
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"knight-server/internal/tick"
)

func startTestRunner(t *testing.T, rate int) (*tick.Runner, func()) {
	t.Helper()
	runner, err := tick.NewRunner(tick.Config{Rate: rate})
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		runner.Run(ctx)
	}()
	cleanup := func() {
		cancel()
		<-done
	}
	return runner, cleanup
}

func TestLoadTesterValidationBounds(t *testing.T) {
	runner, err := tick.NewRunner(tick.Config{Rate: 30})
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}
	lt := NewLoadTester(runner, 30)
	defer lt.Close()

	cases := []struct {
		name string
		cfg  LoadTestConfig
	}{
		{"rooms_zero", LoadTestConfig{Rooms: 0, PlayersPerRoom: 2, DurationSec: 10}},
		{"rooms_negative", LoadTestConfig{Rooms: -1, PlayersPerRoom: 2, DurationSec: 10}},
		{"rooms_too_many", LoadTestConfig{Rooms: 65, PlayersPerRoom: 2, DurationSec: 10}},
		{"players_zero", LoadTestConfig{Rooms: 2, PlayersPerRoom: 0, DurationSec: 10}},
		{"players_too_many", LoadTestConfig{Rooms: 2, PlayersPerRoom: 5, DurationSec: 10}},
		{"duration_too_short", LoadTestConfig{Rooms: 2, PlayersPerRoom: 2, DurationSec: 1}},
		{"duration_four", LoadTestConfig{Rooms: 2, PlayersPerRoom: 2, DurationSec: 4}},
		{"duration_too_long", LoadTestConfig{Rooms: 2, PlayersPerRoom: 2, DurationSec: 301}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := lt.Start(tc.cfg); !errors.Is(err, ErrInvalidLoadTestConfig) {
				t.Fatalf("Start(%+v) err = %v, want ErrInvalidLoadTestConfig", tc.cfg, err)
			}
		})
	}

	// nil runner 同样拒绝
	nilLT := NewLoadTester(nil, 30)
	if _, err := nilLT.Start(LoadTestConfig{Rooms: 1, PlayersPerRoom: 1, DurationSec: 5}); !errors.Is(err, ErrInvalidLoadTestConfig) {
		t.Fatalf("nil runner Start err = %v, want ErrInvalidLoadTestConfig", err)
	}
}

func TestLoadTesterConcurrentStartRejected(t *testing.T) {
	runner, stopRunner := startTestRunner(t, 30)
	defer stopRunner()

	lt := NewLoadTester(runner, 30)
	defer lt.Close()

	const workers = 12
	var (
		wg        sync.WaitGroup
		succeeded atomic.Int32
		rejected  atomic.Int32
		otherErr  atomic.Int32
		startGate = make(chan struct{})
	)
	cfg := LoadTestConfig{Rooms: 4, PlayersPerRoom: 2, DurationSec: 15}

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-startGate
			_, err := lt.Start(cfg)
			switch {
			case err == nil:
				succeeded.Add(1)
			case errors.Is(err, ErrLoadTestRunning):
				rejected.Add(1)
			default:
				otherErr.Add(1)
			}
		}()
	}
	close(startGate)
	wg.Wait()

	if succeeded.Load() != 1 {
		t.Fatalf("expected exactly 1 Start success, got %d", succeeded.Load())
	}
	if rejected.Load() != workers-1 {
		t.Fatalf("expected %d ErrLoadTestRunning rejections, got %d (other=%d)", workers-1, rejected.Load(), otherErr.Load())
	}

	final := lt.Stop()
	if final.Running {
		t.Fatal("expected Running=false after Stop")
	}
	if runner.Stats().UnitCount != 0 {
		t.Fatalf("expected runner UnitCount=0 after Stop, got %d", runner.Stats().UnitCount)
	}
}

func TestLoadTesterRealExecutionAndCleanup(t *testing.T) {
	runner, stopRunner := startTestRunner(t, 30)
	defer stopRunner()

	// 记录基线 goroutine 数以验证无协程泄漏
	runtime.GC()
	baseGoroutines := runtime.NumGoroutine()

	lt := NewLoadTester(runner, 30)
	defer lt.Close()

	// 初始空闲态校验与 JSON 序列化契约
	idle := lt.Status()
	if idle.Running || idle.ActiveRooms != 0 || idle.TotalEntities != 0 || len(idle.Points) != 0 {
		t.Fatalf("unexpected idle status: %+v", idle)
	}
	if idle.Points == nil {
		t.Fatal("expected non-nil empty Points slice for clean JSON encoding")
	}

	// 启动 8 房间 × 4 玩家，持续运行约 2.5s 后提前 Stop()
	cfg := LoadTestConfig{Rooms: 8, PlayersPerRoom: 4, DurationSec: 10}
	started, err := lt.Start(cfg)
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	if !started.Running || started.Rooms != 8 || started.PlayersPerRoom != 4 || started.DurationSec != 10 {
		t.Fatalf("unexpected start status: %+v", started)
	}
	if started.StartedAt == nil || started.FinishedAt != nil {
		t.Fatalf("unexpected timestamps on start: started=%v finished=%v", started.StartedAt, started.FinishedAt)
	}

	// 并发读写 Status() 与真实 30Hz 模拟运行约 2.4s，确保采集至少 2 个 1Hz 采样点
	var pollWG sync.WaitGroup
	pollDone := make(chan struct{})
	pollWG.Add(1)
	go func() {
		defer pollWG.Done()
		for {
			select {
			case <-pollDone:
				return
			default:
				st := lt.Status()
				if len(st.Points) > 0 {
					// 修改返回切片不应影响内部状态
					st.Points[0].ActiveRooms = -999
				}
				time.Sleep(50 * time.Millisecond)
			}
		}
	}()

	time.Sleep(2400 * time.Millisecond)
	mid := lt.Status()
	close(pollDone)
	pollWG.Wait()

	if !mid.Running {
		t.Fatal("expected load test still running before Stop")
	}
	if mid.ActiveRooms != 8 {
		t.Fatalf("expected 8 active rooms during run, got %d", mid.ActiveRooms)
	}
	if mid.TotalEntities <= 32 {
		// 8 房 × 4 玩家 = 32 玩家，再加战斗房敌怪/弹道应显著大于 32
		t.Fatalf("expected TotalEntities > 32 (players + enemies/projectiles), got %d", mid.TotalEntities)
	}
	if len(mid.Points) < 2 {
		t.Fatalf("expected at least 2 sampled points in 2.4s, got %d", len(mid.Points))
	}
	if runner.Stats().UnitCount != 8 {
		t.Fatalf("expected runner UnitCount=8 during run, got %d", runner.Stats().UnitCount)
	}

	// 验证采样点字段合法性且未被外部切片修改污染
	for i, pt := range mid.Points {
		if pt.ActiveRooms != 8 {
			t.Fatalf("point[%d].ActiveRooms = %d, want 8", i, pt.ActiveRooms)
		}
		if pt.TotalEntities <= 0 {
			t.Fatalf("point[%d].TotalEntities = %d, want > 0", i, pt.TotalEntities)
		}
		if pt.TickAvgMs < 0 || pt.TickP95Ms < 0 || pt.TickP99Ms < 0 || pt.TickMaxMs < 0 {
			t.Fatalf("point[%d] has negative tick stats: %+v", i, pt)
		}
		if pt.Goroutines <= 0 {
			t.Fatalf("point[%d].Goroutines = %d, want > 0", i, pt.Goroutines)
		}
	}

	// 提前 Stop() 并验证彻底清理且保留 Points
	stopped := lt.Stop()
	if stopped.Running {
		t.Fatal("expected Running=false after Stop")
	}
	if stopped.FinishedAt == nil {
		t.Fatal("expected FinishedAt != nil after Stop")
	}
	if stopped.ActiveRooms != 0 || stopped.TotalEntities != 0 || stopped.RemainingSec != 0 {
		t.Fatalf("expected zero live counters after Stop, got %+v", stopped)
	}
	if len(stopped.Points) < 2 {
		t.Fatalf("expected Points preserved after Stop, got %d", len(stopped.Points))
	}
	if got := runner.Stats().UnitCount; got != 0 {
		t.Fatalf("expected runner UnitCount=0 after Stop, got %d", got)
	}

	// 验证 JSON 契约完整可序列化
	raw, err := json.Marshal(stopped)
	if err != nil {
		t.Fatalf("json.Marshal(status) failed: %v", err)
	}
	var decoded LoadTestStatus
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal(status) failed: %v", err)
	}
	if len(decoded.Points) != len(stopped.Points) || decoded.Rooms != 8 {
		t.Fatalf("JSON roundtrip mismatch: got %+v", decoded)
	}

	// 幂等 Stop() 与无 goroutine 泄漏检查
	stoppedAgain := lt.Stop()
	if len(stoppedAgain.Points) != len(stopped.Points) {
		t.Fatalf("second Stop altered Points: %d vs %d", len(stoppedAgain.Points), len(stopped.Points))
	}

	runtime.GC()
	time.Sleep(50 * time.Millisecond)
	if after := runtime.NumGoroutine(); after > baseGoroutines+2 {
		t.Fatalf("goroutine leak detected: base=%d after=%d", baseGoroutines, after)
	}
}

func TestLoadTesterAutoExpiresAndAllowsRestart(t *testing.T) {
	runner, stopRunner := startTestRunner(t, 30)
	defer stopRunner()

	lt := NewLoadTester(runner, 30)
	lt.minDurationSec = 1
	lt.sampleInterval = 300 * time.Millisecond
	defer lt.Close()

	if _, err := lt.Start(LoadTestConfig{Rooms: 4, PlayersPerRoom: 2, DurationSec: 1}); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !lt.Status().Running {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	st := lt.Status()
	if st.Running {
		t.Fatal("expected load test to auto-expire after DurationSec=1")
	}
	if st.FinishedAt == nil {
		t.Fatal("expected FinishedAt to be set on auto-expiry")
	}
	if st.ActiveRooms != 0 || st.TotalEntities != 0 {
		t.Fatalf("expected zero live counters after auto-expiry, got %+v", st)
	}
	if len(st.Points) == 0 {
		t.Fatal("expected recorded points on auto-expiry")
	}
	if got := runner.Stats().UnitCount; got != 0 {
		t.Fatalf("expected runner UnitCount=0 after auto-expiry, got %d", got)
	}

	// 自动结束后应允许立即启动新一轮压测，且幂等 Close() 正常清理
	if _, err := lt.Start(LoadTestConfig{Rooms: 2, PlayersPerRoom: 2, DurationSec: 2}); err != nil {
		t.Fatalf("restart Start failed: %v", err)
	}
	lt.Close()
	lt.Close() // 幂等
	if lt.Status().Running {
		t.Fatal("expected Running=false after Close")
	}
	if got := runner.Stats().UnitCount; got != 0 {
		t.Fatalf("expected runner UnitCount=0 after Close, got %d", got)
	}
}

func TestVirtualRoomRespawnsHarmlesslyOnEarlyClearOrDefeat(t *testing.T) {
	u := newVirtualRoomUnit(0, 2, 30, 2, 424242, nil)
	if u.room == nil || u.room.phase != phaseActive {
		t.Fatalf("expected newly created virtual room to be active, got phase=%v", u.room.phase)
	}
	initialRespawns := u.respawnCount

	// 推进若干 tick 验证战斗/输入/弹道/AI 正常运行不崩溃
	dt := time.Second / 30
	for i := 0; i < 45; i++ {
		u.Tick(dt)
	}
	if !u.active.Load() || u.entityCount.Load() <= 0 {
		t.Fatalf("expected active virtual room with entities, active=%v entities=%d", u.active.Load(), u.entityCount.Load())
	}

	// 模拟房间内怪物全部清空，下一次 tick 应自动重建新战斗房保持压测负载
	for _, e := range u.room.enemies {
		e.Alive = false
		e.HP = 0
	}
	u.room.tickNum = uint32(u.tickRate)
	u.Tick(dt)
	if u.respawnCount <= initialRespawns {
		t.Fatalf("expected virtual room to respawn after enemy clear, respawnCount=%d", u.respawnCount)
	}
	if u.room.aliveEnemyCount() == 0 {
		t.Fatal("expected respawned combat room to have alive enemies")
	}

	// 模拟全员团灭导致 phaseClosed，下一次 tick 应无崩溃自动重建
	prevRespawns := u.respawnCount
	for _, p := range u.room.players {
		p.Alive = false
		p.HP = 0
	}
	u.Tick(dt)
	if u.respawnCount <= prevRespawns {
		t.Fatalf("expected virtual room to respawn after team defeat, respawnCount=%d", u.respawnCount)
	}
	if u.room.phase != phaseActive || u.room.alivePlayerCount() != 2 {
		t.Fatalf("expected healthy active room after defeat respawn, phase=%v alivePlayers=%d", u.room.phase, u.room.alivePlayerCount())
	}
}
