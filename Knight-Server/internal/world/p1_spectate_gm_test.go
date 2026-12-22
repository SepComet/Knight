package world

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"knight-server/internal/event"
	"knight-server/internal/tick"

	knight "knight-server/protogen"
)

func TestSpectateRoomAndJSONContract(t *testing.T) {
	bus := event.NewBus()
	sender := newFakeSender()
	runner, err := tick.NewRunner(tick.Config{Rate: 30})
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}
	mgr := NewManager(Config{TickRate: 30}, runner, sender, nil, bus)

	// 房间不存在时返回 false
	if _, ok := mgr.SpectateRoom(999); ok {
		t.Fatal("SpectateRoom unknown room should return false")
	}

	// 启动房间 50（Runner 未启动时应超时优雅返回 false，不阻塞不竞态）
	event.Publish(bus, event.GameStarted, event.GameStartedArgs{
		RoomID:     50,
		Seed:       9876543210123,
		PlayerUIDs: []uint64{10001, 10002},
		PlayerLoadouts: []event.PlayerLoadout{
			{UID: 10001, CharacterID: 1, WeaponID: 1, CharacterLevel: 1},
			{UID: 10002, CharacterID: 2, WeaponID: 2, CharacterLevel: 1},
		},
	})
	origTimeout := gmPostTimeout
	gmPostTimeout = 40 * time.Millisecond
	t.Cleanup(func() { gmPostTimeout = origTimeout })
	if _, ok := mgr.SpectateRoom(50); ok {
		t.Fatal("SpectateRoom on unstarted runner should gracefully time out and return false")
	}
	gmPostTimeout = origTimeout

	// 启动真实 tick.Runner 循环
	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan struct{})
	go func() {
		defer close(runDone)
		runner.Run(ctx)
	}()
	defer func() {
		cancel()
		<-runDone
	}()

	// 激活房间并在 tick goroutine 上注入各类实体验证完整雷达字段
	mgr.mu.RLock()
	room := mgr.rooms[50]
	mgr.mu.RUnlock()
	if room == nil {
		t.Fatal("room 50 missing")
	}

	ready := make(chan struct{})
	runner.Post(func() {
		room.activate()
		room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 10, Y: 7}, ConfigID: EnemyConfigMelee, IsElite: true})
		room.shopStands = append(room.shopStands, &ShopStandEntity{
			EntityID:     room.allocEntityID(),
			SlotIndex:    0,
			ItemConfigID: PickupConfigLargeHealth,
			Price:        35,
			Pos:          Vec2{X: 5, Y: 5},
		})
		room.destructibles = append(room.destructibles, &DestructibleEntity{
			EntityID: room.allocEntityID(),
			ConfigID: DestructibleConfigGoldOre,
			Pos:      Vec2{X: 6, Y: 6},
			Radius:   0.5,
			HP:       50,
			MaxHP:    80,
			Alive:    true,
		})
		room.pickups = append(room.pickups, &PickupEntity{
			EntityID: room.allocEntityID(),
			ConfigID: PickupConfigLargeEnergy,
			Pos:      Vec2{X: 7, Y: 6},
		})
		room.createProjectile(room.players[0].EntityID, 10001, true, ProjConfigRifle, room.players[0].Pos, 0, 18, 16, 0.25, 20, 0)
		close(ready)
	})
	<-ready

	frame, ok := mgr.SpectateRoom(50)
	if !ok {
		t.Fatal("SpectateRoom(50) failed on live runner")
	}
	if frame.RoomID != 50 || frame.Stage != "1-1" || frame.MajorStage != 1 || frame.MinorStage != 1 || frame.Seed != 9876543210123 {
		t.Fatalf("unexpected frame header: %+v", frame)
	}
	if frame.Width <= 0 || frame.Height <= 0 || len(frame.Walls) == 0 {
		t.Fatalf("expected non-empty room geometry: %dx%d walls=%d", frame.Width, frame.Height, len(frame.Walls))
	}
	if len(frame.FloorNodes) < 5 || len(frame.Players) != 2 || len(frame.Enemies) != 1 || len(frame.ShopStands) != 1 || len(frame.Ores) != 1 || len(frame.Pickups) != 1 || len(frame.Projectiles) < 1 {
		t.Fatalf("unexpected entity counts: nodes=%d players=%d enemies=%d shops=%d ores=%d pickups=%d projs=%d",
			len(frame.FloorNodes), len(frame.Players), len(frame.Enemies), len(frame.ShopStands), len(frame.Ores), len(frame.Pickups), len(frame.Projectiles))
	}
	if !frame.Enemies[0].Elite || frame.Enemies[0].Boss || frame.Enemies[0].AIState == "" {
		t.Fatalf("unexpected radar enemy: %+v", frame.Enemies[0])
	}

	// 严格验证 JSON 序列化契约（seed / uid 为字符串，核心字段名完全匹配）
	raw, err := json.Marshal(frame)
	if err != nil {
		t.Fatalf("marshal RadarFrame: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal RadarFrame: %v", err)
	}
	if m["seed"] != "9876543210123" {
		t.Fatalf("seed JSON = %#v, want string \"9876543210123\"", m["seed"])
	}
	requiredKeys := []string{
		"room_id", "stage", "major_stage", "minor_stage", "seed", "elapsed_sec",
		"map_id", "room_name", "width", "height", "walls", "doors_mask", "door_open",
		"current_node_id", "floor_nodes", "players", "enemies", "shop_stands",
		"ores", "pickups", "projectiles",
	}
	for _, k := range requiredKeys {
		if _, exists := m[k]; !exists {
			t.Fatalf("RadarFrame JSON missing required key %q", k)
		}
	}
	playersJSON := m["players"].([]any)
	p0 := playersJSON[0].(map[string]any)
	if p0["uid"] != "10001" {
		t.Fatalf("player uid JSON = %#v, want string \"10001\"", p0["uid"])
	}

	// 停止 runner 后再采样应优雅返回 false
	cancel()
	<-runDone
	gmPostTimeout = 40 * time.Millisecond
	if _, ok := mgr.SpectateRoom(50); ok {
		t.Fatal("SpectateRoom on stopped runner should return false")
	}
}

func TestGMDirectorCommandsAndRaceSafety(t *testing.T) {
	bus := event.NewBus()
	sender := newFakeSender()
	runner, err := tick.NewRunner(tick.Config{Rate: 30})
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}
	rec := &metaMatchRecorder{}
	mgr := NewManager(Config{TickRate: 30, Recorder: rec}, runner, sender, nil, bus)

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan struct{})
	go func() {
		defer close(runDone)
		runner.Run(ctx)
	}()
	defer func() {
		cancel()
		<-runDone
	}()

	// 启动房间 60（双人）
	event.Publish(bus, event.GameStarted, event.GameStartedArgs{
		RoomID:     60,
		Seed:       42,
		PlayerUIDs: []uint64{20001, 20002},
		PlayerLoadouts: []event.PlayerLoadout{
			{UID: 20001, CharacterID: 1, WeaponID: 1, CharacterLevel: 1},
			{UID: 20002, CharacterID: 2, WeaponID: 2, CharacterLevel: 1},
		},
	})

	// 等待房间注册并切换到一个普通战斗房测试 airdrop + clear_enemies + kick
	var room *Room
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mgr.mu.RLock()
		room = mgr.rooms[60]
		mgr.mu.RUnlock()
		if room != nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if room == nil {
		t.Fatal("room 60 not created")
	}

	setupNormalDone := make(chan struct{})
	runner.Post(func() {
		// 切换到本层第一个 RoleNormal 节点以完整验证清房开门+奖励宝箱
		for _, n := range room.floor.Nodes {
			if n.Role == RoleNormal {
				room.floor.CurrentNodeID = n.NodeID
				n.Visited = true
				n.Cleared = false
				n.Initialized = false
				room.mapDef = mapOrStart(n.MapID)
				room.refreshGeom()
				break
			}
		}
		room.phase = phaseLoading
		room.activate()
		close(setupNormalDone)
	})
	<-setupNormalDone

	// 1. 非法指令与非法参数校验
	if _, err := mgr.ExecuteGM(999, GMCommand{Command: "clear_enemies"}); !errors.Is(err, ErrRoomNotFound) {
		t.Fatalf("unknown room err = %v, want ErrRoomNotFound", err)
	}
	if _, err := mgr.ExecuteGM(60, GMCommand{Command: "unknown_cmd"}); !errors.Is(err, ErrInvalidGMCommand) {
		t.Fatalf("unknown cmd err = %v, want ErrInvalidGMCommand", err)
	}
	if _, err := mgr.ExecuteGM(60, GMCommand{Command: "airdrop", ConfigID: 999}); !errors.Is(err, ErrInvalidGMCommand) {
		t.Fatalf("invalid airdrop config err = %v, want ErrInvalidGMCommand", err)
	}
	if _, err := mgr.ExecuteGM(60, GMCommand{Command: "airdrop", UID: 88888, ConfigID: PickupConfigLargeHealth}); !errors.Is(err, ErrPlayerNotInRoom) {
		t.Fatalf("airdrop unknown uid err = %v, want ErrPlayerNotInRoom", err)
	}
	if _, err := mgr.ExecuteGM(60, GMCommand{Command: "boss_phase2"}); !errors.Is(err, ErrNoActiveBoss) {
		t.Fatalf("boss_phase2 without boss err = %v, want ErrNoActiveBoss", err)
	}
	if _, err := mgr.ExecuteGM(60, GMCommand{Command: "kick", UID: 88888}); !errors.Is(err, ErrPlayerNotInRoom) {
		t.Fatalf("kick unknown uid err = %v, want ErrPlayerNotInRoom", err)
	}

	// 2. Airdrop 药水(2)与武器箱(107)
	if detail, err := mgr.ExecuteGM(60, GMCommand{Command: "airdrop", UID: 20001, ConfigID: PickupConfigLargeHealth, Reason: "test"}); err != nil || detail == "" {
		t.Fatalf("airdrop potion failed: detail=%q err=%v", detail, err)
	}
	if detail, err := mgr.ExecuteGM(60, GMCommand{Command: "airdrop", ConfigID: PickupConfigWeaponBase + WeaponConfigPlasma, Reason: "test"}); err != nil || detail == "" {
		t.Fatalf("airdrop plasma weapon failed: detail=%q err=%v", detail, err)
	}

	frame, ok := mgr.SpectateRoom(60)
	if !ok {
		t.Fatal("SpectateRoom(60) failed")
	}
	foundPotion, foundPlasma := false, false
	for _, pk := range frame.Pickups {
		if pk.ConfigID == PickupConfigLargeHealth {
			foundPotion = true
		}
		if pk.ConfigID == PickupConfigWeaponBase+WeaponConfigPlasma {
			foundPlasma = true
		}
	}
	if !foundPotion || !foundPlasma {
		t.Fatalf("expected airdropped potion & plasma in radar pickups, got %+v", frame.Pickups)
	}
	if frame.DoorOpen || len(frame.Enemies) == 0 {
		t.Fatalf("expected locked normal room with enemies before clear, doorOpen=%v enemies=%d", frame.DoorOpen, len(frame.Enemies))
	}

	// 3. Clear enemies → 正常清房、开门、生成奖励宝箱
	if _, err := mgr.ExecuteGM(60, GMCommand{Command: "clear_enemies", Reason: "test clear"}); err != nil {
		t.Fatalf("clear_enemies failed: %v", err)
	}
	// 等待下一帧 tickActive 处理清房解锁
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		f, ok := mgr.SpectateRoom(60)
		if ok && f.DoorOpen && len(f.Enemies) == 0 {
			frame = f
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !frame.DoorOpen || len(frame.Enemies) != 0 {
		t.Fatalf("expected room cleared and door open, got doorOpen=%v enemies=%d", frame.DoorOpen, len(frame.Enemies))
	}
	foundChest := false
	for _, pk := range frame.Pickups {
		if pk.ConfigID == PickupConfigRewardChest {
			foundChest = true
		}
	}
	if !foundChest {
		t.Fatalf("expected reward chest spawned after clear_enemies in normal room, pickups=%+v", frame.Pickups)
	}

	// 4. Kick 掉其中一名玩家（房间仍保留 1 人）
	if _, err := mgr.ExecuteGM(60, GMCommand{Command: "kick", UID: 20002, Reason: "test kick"}); err != nil {
		t.Fatalf("kick 20002 failed: %v", err)
	}
	frame, ok = mgr.SpectateRoom(60)
	if !ok || len(frame.Players) != 1 || frame.Players[0].UID != 20001 {
		t.Fatalf("after kick 20002 expected only 20001, got ok=%v players=%+v", ok, frame.Players)
	}

	// 5. 生成 Boss 并测试 boss_phase2 + 并发 SpectateRoom + clear_enemies 触发 Victory
	bossReady := make(chan struct{})
	runner.Post(func() {
		boss := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 12, Y: 7}, ConfigID: BossConfigVoidArchmage, IsBoss: true})
		room.roomHadBoss = true
		room.bossID = boss.ConfigID
		close(bossReady)
	})
	<-bossReady

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				_, _ = mgr.SpectateRoom(60)
				time.Sleep(5 * time.Millisecond)
			}
		}()
	}

	if _, err := mgr.ExecuteGM(60, GMCommand{Command: "boss_phase2", Reason: "enrage test"}); err != nil {
		t.Fatalf("boss_phase2 failed: %v", err)
	}
	wg.Wait()

	frame, ok = mgr.SpectateRoom(60)
	if !ok {
		t.Fatal("SpectateRoom after boss_phase2 failed")
	}
	bossInPhase2 := false
	for _, e := range frame.Enemies {
		if e.Boss && (e.AIState == "PHASE2" || e.AIState == "PHASE2_CHARGE") {
			bossInPhase2 = true
		}
	}
	if !bossInPhase2 {
		t.Fatalf("expected Boss in PHASE2 state, got enemies=%+v", frame.Enemies)
	}

	// 秒杀 Boss 触发 Victory
	if _, err := mgr.ExecuteGM(60, GMCommand{Command: "clear_enemies", Reason: "finish boss"}); err != nil {
		t.Fatalf("clear_enemies on boss failed: %v", err)
	}

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if mgr.RoomCount() == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if mgr.RoomCount() != 0 {
		t.Fatalf("expected room 60 finished after boss clear_enemies, RoomCount=%d", mgr.RoomCount())
	}

	waitCtx, waitCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer waitCancel()
	if err := mgr.WaitPersist(waitCtx); err != nil {
		t.Fatalf("WaitPersist: %v", err)
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if rec.lastOutcome != knight.GameOutcome_OUTCOME_VICTORY || rec.lastMeta.BossID != BossConfigVoidArchmage {
		t.Fatalf("expected VICTORY with Boss 102, got outcome=%v bossID=%d", rec.lastOutcome, rec.lastMeta.BossID)
	}
}

func TestGMKickLastPlayerClosesRoom(t *testing.T) {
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
	mgr := NewManager(Config{TickRate: 30}, runner, sender, nil, bus)

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan struct{})
	go func() {
		defer close(runDone)
		runner.Run(ctx)
	}()
	defer func() {
		cancel()
		<-runDone
	}()

	event.Publish(bus, event.GameStarted, event.GameStartedArgs{
		RoomID:     70,
		Seed:       70,
		PlayerUIDs: []uint64{30001},
		PlayerLoadouts: []event.PlayerLoadout{
			{UID: 30001, CharacterID: 1, WeaponID: 1, CharacterLevel: 1},
		},
	})

	if _, err := mgr.ExecuteGM(70, GMCommand{Command: "kick", UID: 30001, Reason: "solo kick"}); err != nil {
		t.Fatalf("kick solo player failed: %v", err)
	}
	if mgr.RoomCount() != 0 {
		t.Fatalf("expected RoomCount=0 after kicking last player, got %d", mgr.RoomCount())
	}
	endedMu.Lock()
	defer endedMu.Unlock()
	if len(ended) != 1 || ended[0].RoomID != 70 || ended[0].Reason != event.GameEndEmpty {
		t.Fatalf("expected GameEnded empty for room 70, got %+v", ended)
	}
}
