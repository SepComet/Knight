package world

import (
	"context"
	"math"
	"sync"
	"testing"
	"time"

	"knight-server/internal/event"
	"knight-server/internal/tick"

	knight "knight-server/protogen"
)

type metaMatchRecorder struct {
	mu          sync.Mutex
	metaCalls   int
	legacyCalls int
	lastOutcome knight.GameOutcome
	lastMeta    MatchMeta
	lastPlayers []MatchPlayerStat
}

func (r *metaMatchRecorder) RecordMatch(_ context.Context, outcome knight.GameOutcome, _ uint32, _ uint64, players []MatchPlayerStat) (uint64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.legacyCalls++
	r.lastOutcome = outcome
	r.lastPlayers = append([]MatchPlayerStat(nil), players...)
	return 1001, nil
}

func (r *metaMatchRecorder) RecordMatchWithMeta(_ context.Context, outcome knight.GameOutcome, _ uint32, _ uint64, meta MatchMeta, players []MatchPlayerStat) (uint64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.metaCalls++
	r.lastOutcome = outcome
	r.lastMeta = meta
	r.lastPlayers = append([]MatchPlayerStat(nil), players...)
	return 2002, nil
}

func TestWorldRoomsSnapshotForceCloseAndCoinMultiplier(t *testing.T) {
	bus := event.NewBus()
	sender := newFakeSender()
	runner, err := tick.NewRunner(tick.Config{Rate: 30})
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}

	var (
		endedMu sync.Mutex
		ended   []event.GameEndedArgs
	)
	event.Subscribe(bus, event.GameEnded, func(a event.GameEndedArgs) {
		endedMu.Lock()
		ended = append(ended, a)
		endedMu.Unlock()
	})

	rec := &metaMatchRecorder{}
	mgr := NewManager(Config{
		TickRate: 30,
		Recorder: rec,
	}, runner, sender, nil, bus)

	// 默认蓝币倍率为 1.0，校验边界钳制与 NaN/Inf 忽略
	if got := mgr.CoinMultiplier(); got != 1.0 {
		t.Fatalf("default CoinMultiplier = %v, want 1.0", got)
	}
	mgr.SetCoinMultiplier(math.NaN())
	mgr.SetCoinMultiplier(math.Inf(1))
	if got := mgr.CoinMultiplier(); got != 1.0 {
		t.Fatalf("NaN/Inf should be ignored, got %v", got)
	}
	mgr.SetCoinMultiplier(0.01)
	if got := mgr.CoinMultiplier(); got != 0.1 {
		t.Fatalf("clamped low CoinMultiplier = %v, want 0.1", got)
	}
	mgr.SetCoinMultiplier(50.0)
	if got := mgr.CoinMultiplier(); got != 10.0 {
		t.Fatalf("clamped high CoinMultiplier = %v, want 10.0", got)
	}
	mgr.SetCoinMultiplier(2.0)

	// 启动房间 10（捕获 2.0 倍率）
	event.Publish(bus, event.GameStarted, event.GameStartedArgs{
		RoomID:     10,
		Seed:       42,
		PlayerUIDs: []uint64{1001, 1002},
		PlayerLoadouts: []event.PlayerLoadout{
			{UID: 1001, CharacterID: 1, WeaponID: 1, CharacterLevel: 1},
			{UID: 1002, CharacterID: 2, WeaponID: 2, CharacterLevel: 1},
		},
	})
	runner.Step(1)

	// 验证 RoomsSnapshot
	snaps := mgr.RoomsSnapshot()
	if len(snaps) != 1 {
		t.Fatalf("RoomsSnapshot len = %d, want 1", len(snaps))
	}
	s := snaps[0]
	if s.RoomID != 10 || s.Stage != "1-1" || s.Seed != 42 || s.AlivePlayers != 2 || s.TotalPlayers != 2 || s.RoomRole != "start" || len(s.Players) != 2 {
		t.Fatalf("unexpected BattleRoomSummary: %+v", s)
	}

	// 并发测试 RoomsSnapshot + CoinMultiplier 在真实 Run 下无竞态
	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan struct{})
	go func() {
		defer close(runDone)
		runner.Run(ctx)
	}()

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_ = mgr.RoomsSnapshot()
				mgr.SetCoinMultiplier(1.5)
				_ = mgr.CoinMultiplier()
				time.Sleep(time.Millisecond)
			}
		}()
	}
	wg.Wait()

	// ForceCloseRoom 经 runner.Post 关闭战斗房 10
	if mgr.ForceCloseRoom(999, "nope") {
		t.Fatal("ForceCloseRoom unknown room should return false")
	}
	if !mgr.ForceCloseRoom(10, "admin_cleanup") {
		t.Fatal("ForceCloseRoom room 10 should return true")
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if mgr.RoomCount() == 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-runDone

	if mgr.RoomCount() != 0 {
		t.Fatalf("RoomCount = %d after ForceCloseRoom, want 0", mgr.RoomCount())
	}
	endedMu.Lock()
	gotEnded := append([]event.GameEndedArgs(nil), ended...)
	endedMu.Unlock()
	if len(gotEnded) != 1 || gotEnded[0].RoomID != 10 || gotEnded[0].Reason != "admin_cleanup" {
		t.Fatalf("GameEnded = %+v, want RoomID=10 Reason=admin_cleanup", gotEnded)
	}
}

func TestWorldCoinMultiplierAndMetaRecorder(t *testing.T) {
	bus := event.NewBus()
	sender := newFakeSender()
	runner, err := tick.NewRunner(tick.Config{Rate: 30})
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}

	rec := &metaMatchRecorder{}
	mgr := NewManager(Config{
		TickRate: 30,
		Recorder: rec,
	}, runner, sender, nil, bus)

	mgr.SetCoinMultiplier(2.0)

	event.Publish(bus, event.GameStarted, event.GameStartedArgs{
		RoomID:     20,
		Seed:       77,
		PlayerUIDs: []uint64{1001},
		PlayerLoadouts: []event.PlayerLoadout{
			{UID: 1001, CharacterID: 1, WeaponID: 1, CharacterLevel: 1},
		},
	})
	runner.Step(1)

	// 改变全局倍率到 5.0，但已开局房间 20 仍保持开局快照 2.0
	mgr.SetCoinMultiplier(5.0)

	// 通过 runner.Post 模拟房间 20 在 1-3 击败 Boss 101 结算
	mgr.mu.RLock()
	room := mgr.rooms[20]
	mgr.mu.RUnlock()
	if room == nil {
		t.Fatal("room 20 missing")
	}
	runner.Post(func() {
		room.roomsCleared = 4
		room.bossID = BossConfigLord
		room.players[0].NormalKills = 3
		room.players[0].BossKills = 1
		room.players[0].Kills = 4
		room.finishMatch(knight.GameOutcome_OUTCOME_VICTORY)
	})
	runner.Step(1)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := mgr.WaitPersist(ctx); err != nil {
		t.Fatalf("WaitPersist: %v", err)
	}

	rec.mu.Lock()
	defer rec.mu.Unlock()
	if rec.metaCalls != 1 || rec.legacyCalls != 0 {
		t.Fatalf("metaCalls=%d legacyCalls=%d, want 1/0", rec.metaCalls, rec.legacyCalls)
	}
	if rec.lastMeta.ReachedStage != "1-1" || rec.lastMeta.RoomsCleared != 4 || rec.lastMeta.BossID != BossConfigLord {
		t.Fatalf("lastMeta = %+v", rec.lastMeta)
	}
	baseBD := CalcMatchCoinsBreakdown(knight.GameOutcome_OUTCOME_VICTORY, 4, 3, 0, 1, 0, true, 1)
	wantBD := applyCoinMultiplier(baseBD, 2.0)
	if len(rec.lastPlayers) != 1 || rec.lastPlayers[0].CoinsEarned != wantBD.Total {
		t.Fatalf("CoinsEarned = %d, want %d (2x of %d)", rec.lastPlayers[0].CoinsEarned, wantBD.Total, baseBD.Total)
	}
}
