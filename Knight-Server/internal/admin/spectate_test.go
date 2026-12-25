package admin

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeSpectator struct {
	mu      sync.Mutex
	frames  map[uint32]RadarFrame
	gmCalls []struct {
		roomID uint32
		cmd    GMCommand
	}
	gmErr    error
	gmDetail string
}

func (f *fakeSpectator) SpectateRoom(roomID uint32) (RadarFrame, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	frame, ok := f.frames[roomID]
	return frame, ok
}

func (f *fakeSpectator) ExecuteGM(roomID uint32, cmd GMCommand) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gmCalls = append(f.gmCalls, struct {
		roomID uint32
		cmd    GMCommand
	}{roomID: roomID, cmd: cmd})
	if f.gmErr != nil {
		return "", f.gmErr
	}
	if f.gmDetail != "" {
		return f.gmDetail, nil
	}
	return fmt.Sprintf("executed %s", cmd.Command), nil
}

func (f *fakeSpectator) closeRoom(roomID uint32) {
	f.mu.Lock()
	delete(f.frames, roomID)
	f.mu.Unlock()
}

func sampleRadarFrame(roomID uint32) RadarFrame {
	return RadarFrame{
		RoomID:        roomID,
		Stage:         "1-2",
		MajorStage:    1,
		MinorStage:    2,
		Seed:          testSeed1,
		ElapsedSec:    42,
		MapID:         3,
		RoomName:      "Hall of Embers",
		Width:         24,
		Height:        18,
		Walls:         [][4]float64{{0, 0, 24, 1}, {10, 8, 14, 10}},
		DoorsMask:     5,
		DoorOpen:      false,
		CurrentNodeID: 2,
		FloorNodes: []RadarFloorNode{
			{NodeID: 1, GridX: 2, GridY: 2, Role: "start", RoleName: "起点", Visited: true, Cleared: true, DoorsMask: 4, Current: false},
			{NodeID: 2, GridX: 3, GridY: 2, Role: "combat", RoleName: "战斗房", Visited: true, Cleared: false, DoorsMask: 9, Current: true},
		},
		Players: []RadarPlayer{
			{
				UID: testUID1, Name: "alice", CharacterID: 1, WeaponID: 7,
				X: 12.5, Y: 9.25, AimAngle: 1.57,
				HP: 100, MaxHP: 120, Shield: 40, MaxShield: 60, Energy: 150, MaxEnergy: 180,
				Gold: 85, Alive: true,
			},
		},
		Enemies: []RadarEnemy{
			{ID: 501, ConfigID: 101, Name: "地牢领主", X: 18.0, Y: 12.0, HP: 300, MaxHP: 450, Elite: false, Boss: true, AIState: "PHASE2"},
		},
		ShopStands: []RadarShopStand{
			{ID: 601, Slot: 1, X: 4.0, Y: 4.0, ItemConfigID: 2, Price: 35, Sold: false},
		},
		Ores: []RadarOre{
			{ID: 701, ConfigID: 1, X: 6.0, Y: 6.0, HP: 50, MaxHP: 100},
		},
		Pickups: []RadarPickup{
			{ID: 801, ConfigID: 107, X: 13.0, Y: 9.0},
		},
		Projectiles: []RadarProjectile{
			{ID: 901, X: 14.0, Y: 9.5, VX: 18.0, VY: 0.0, FromPlayer: true},
		},
	}
}

func TestSpectateSSE_StreamRadarAndRoomClosed(t *testing.T) {
	spec := &fakeSpectator{
		frames: map[uint32]RadarFrame{
			20: sampleRadarFrame(20),
		},
	}

	cfg := DefaultConfig()
	cfg.SpectateInterval = 20 * time.Millisecond
	srv := NewServer(cfg, Deps{Spectator: spec})
	defer srv.Close()

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	tok := loginAdmin(t, srv.Handler(), cfg.Username, cfg.Password)

	// Connect with ?token= query param (EventSource pattern).
	resp, err := http.Get(ts.URL + "/api/admin/stream/rooms/20?token=" + tok)
	if err != nil {
		t.Fatalf("GET spectator sse: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("expected text/event-stream, got %q", ct)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("expected Cache-Control=no-cache, got %q", cc)
	}
	if xab := resp.Header.Get("X-Accel-Buffering"); xab != "no" {
		t.Fatalf("expected X-Accel-Buffering=no, got %q", xab)
	}

	sc := bufio.NewScanner(resp.Body)

	// 1. Immediate initial radar frame with full contract verification.
	f1, ok := readSSEFrame(t, sc)
	if !ok || f1.Event != "radar" {
		t.Fatalf("expected initial radar frame, got ok=%v frame=%+v", ok, f1)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(f1.Data), &payload); err != nil {
		t.Fatalf("unmarshal radar frame: %v", err)
	}
	if payload["room_id"] != float64(20) || payload["stage"] != "1-2" ||
		payload["major_stage"] != float64(1) || payload["minor_stage"] != float64(2) ||
		payload["seed"] != fmt.Sprintf("%d", testSeed1) || payload["width"] != float64(24) || payload["height"] != float64(18) ||
		payload["map_id"] != float64(3) || payload["room_name"] != "Hall of Embers" ||
		payload["doors_mask"] != float64(5) || payload["door_open"] != false ||
		payload["current_node_id"] != float64(2) || payload["elapsed_sec"] != float64(42) {
		t.Fatalf("unexpected radar top-level fields: %v", payload)
	}
	players := payload["players"].([]any)
	p0 := players[0].(map[string]any)
	if p0["uid"] != fmt.Sprintf("%d", testUID1) || p0["name"] != "alice" || p0["gold"] != float64(85) || p0["alive"] != true {
		t.Fatalf("unexpected radar player: %v", p0)
	}
	enemies := payload["enemies"].([]any)
	e0 := enemies[0].(map[string]any)
	if e0["boss"] != true || e0["ai_state"] != "PHASE2" {
		t.Fatalf("unexpected radar enemy: %v", e0)
	}
	if len(payload["walls"].([]any)) != 2 || len(payload["floor_nodes"].([]any)) != 2 ||
		len(payload["shop_stands"].([]any)) != 1 || len(payload["ores"].([]any)) != 1 ||
		len(payload["pickups"].([]any)) != 1 || len(payload["projectiles"].([]any)) != 1 {
		t.Fatalf("unexpected radar collections: %v", payload)
	}

	// 2. Receive at least one periodic tick frame.
	f2, ok := readSSEFrame(t, sc)
	if !ok || f2.Event != "radar" {
		t.Fatalf("expected periodic radar frame, got ok=%v frame=%+v", ok, f2)
	}

	// 3. Close the room -> stream emits `event: closed` and terminates cleanly.
	spec.closeRoom(20)

	var closedData map[string]any
	for range 20 {
		f, ok := readSSEFrame(t, sc)
		if !ok {
			break
		}
		if f.Event == "closed" {
			if err := json.Unmarshal([]byte(f.Data), &closedData); err != nil {
				t.Fatalf("unmarshal closed event: %v", err)
			}
			break
		}
	}
	if closedData == nil {
		t.Fatalf("expected closed event when room ended")
	}
	if closedData["room_id"] != float64(20) || closedData["reason"] != "room_closed" {
		t.Fatalf("unexpected closed payload: %v", closedData)
	}

	// Stream should EOF immediately after closed event, leaving 0 active streams.
	for sc.Scan() {
	}
	deadline := time.Now().Add(2 * time.Second)
	for srv.ActiveSpectatorStreams() != 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if n := srv.ActiveSpectatorStreams(); n != 0 {
		t.Fatalf("expected 0 active spectator streams after room close, got %d", n)
	}
}

func TestSpectateSSE_BearerAuthDisconnectAndServerCloseCleanup(t *testing.T) {
	spec := &fakeSpectator{
		frames: map[uint32]RadarFrame{
			30: {RoomID: 30, Stage: "1-1", Seed: testSeed1, Width: 20, Height: 16}, // nil slices must serialize as []
		},
	}

	cfg := DefaultConfig()
	cfg.SpectateInterval = 25 * time.Millisecond
	srv := NewServer(cfg, Deps{Spectator: spec})

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	tok := loginAdmin(t, srv.Handler(), cfg.Username, cfg.Password)

	// Missing auth -> 401; invalid roomId -> 400.
	if rec := doReq(t, srv.Handler(), http.MethodGet, "/api/admin/stream/rooms/30", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth spectator: expected 401, got %d", rec.Code)
	}
	if rec := doReq(t, srv.Handler(), http.MethodGet, "/api/admin/stream/rooms/notanumber", tok, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad roomId: expected 400, got %d", rec.Code)
	}

	// Initially missing room emits `event: closed` immediately.
	reqMissing, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/admin/stream/rooms/999", nil)
	reqMissing.Header.Set("Authorization", "Bearer "+tok)
	respMissing, err := http.DefaultClient.Do(reqMissing)
	if err != nil {
		t.Fatalf("do missing room sse: %v", err)
	}
	scMissing := bufio.NewScanner(respMissing.Body)
	fMissing, ok := readSSEFrame(t, scMissing)
	respMissing.Body.Close()
	if !ok || fMissing.Event != "closed" {
		t.Fatalf("expected immediate closed frame for missing room, got ok=%v f=%+v", ok, fMissing)
	}

	// Client disconnect cleans up goroutine cleanly.
	ctx, cancel := context.WithCancel(context.Background())
	req1, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/admin/stream/rooms/30", nil)
	req1.Header.Set("Authorization", "Bearer "+tok)
	resp1, err := http.DefaultClient.Do(req1)
	if err != nil {
		t.Fatalf("do bearer sse: %v", err)
	}
	sc1 := bufio.NewScanner(resp1.Body)
	f1, ok := readSSEFrame(t, sc1)
	if !ok || f1.Event != "radar" {
		t.Fatalf("expected radar frame, got ok=%v f=%+v", ok, f1)
	}
	// Verify nil slices were normalized to empty JSON arrays (never null).
	var m map[string]any
	if err := json.Unmarshal([]byte(f1.Data), &m); err != nil {
		t.Fatalf("unmarshal normalized radar: %v", err)
	}
	for _, field := range []string{"walls", "floor_nodes", "players", "enemies", "shop_stands", "ores", "pickups", "projectiles"} {
		if arr, isSlice := m[field].([]any); !isSlice || len(arr) != 0 {
			t.Fatalf("expected empty array for %s, got %#v", field, m[field])
		}
	}
	cancel()
	resp1.Body.Close()
	deadline := time.Now().Add(2 * time.Second)
	for srv.ActiveSpectatorStreams() != 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if n := srv.ActiveSpectatorStreams(); n != 0 {
		t.Fatalf("expected 0 active spectator streams after client cancel, got %d", n)
	}

	// Server.Close() terminates active spectator stream cleanly.
	req2, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/admin/stream/rooms/30", nil)
	req2.Header.Set("Authorization", "Bearer "+tok)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("do sse 2: %v", err)
	}
	defer resp2.Body.Close()
	sc2 := bufio.NewScanner(resp2.Body)
	if _, ok := readSSEFrame(t, sc2); !ok {
		t.Fatalf("expected initial frame before Close")
	}

	srv.Close()
	doneCh := make(chan struct{})
	go func() {
		for sc2.Scan() {
		}
		close(doneCh)
	}()
	select {
	case <-doneCh:
	case <-time.After(2 * time.Second):
		t.Fatalf("spectator SSE did not exit after Server.Close()")
	}
	if n := srv.ActiveSpectatorStreams(); n != 0 {
		t.Fatalf("expected 0 active spectator streams after Server.Close(), got %d", n)
	}
}

func TestRoomGM_AllCommandsValidationAndAudit(t *testing.T) {
	st := newFakeStore()
	players := &fakePlayerCtrl{kickResult: true}
	spec := &fakeSpectator{
		frames: map[uint32]RadarFrame{20: sampleRadarFrame(20)},
	}
	cfg := DefaultConfig()
	srv := NewServer(cfg, Deps{
		Store:     st,
		Players:   players,
		Spectator: spec,
	})
	defer srv.Close()
	h := srv.Handler()
	tok := loginAdmin(t, h, cfg.Username, cfg.Password)

	// Validation failures -> 400.
	badReqs := []any{
		map[string]any{"command": "unknown_cmd", "reason": "test"},
		map[string]any{"command": "clear_enemies", "reason": "   "},
		map[string]any{"command": "airdrop", "config_id": 0, "reason": "drop"},
		map[string]any{"command": "airdrop", "config_id": 99, "reason": "drop"},
		map[string]any{"command": "airdrop", "config_id": 100, "reason": "drop"},
		map[string]any{"command": "airdrop", "config_id": 124, "reason": "drop"},
		map[string]any{"command": "airdrop", "config_id": 2, "uid": "not-a-uid", "reason": "drop"},
		map[string]any{"command": "kick", "reason": "kick without uid"},
		map[string]any{"command": "kick", "uid": "", "reason": "kick empty uid"},
		map[string]any{"command": "kick", "uid": "0", "reason": "kick zero uid"},
	}
	for _, body := range badReqs {
		if rec := doReq(t, h, http.MethodPost, "/api/admin/rooms/20/gm", tok, body); rec.Code != http.StatusBadRequest {
			t.Fatalf("bad GM %v: expected 400, got %d (%s)", body, rec.Code, rec.Body.String())
		}
	}
	if rec := doReq(t, h, http.MethodPost, "/api/admin/rooms/0/gm", tok, map[string]any{"command": "clear_enemies", "reason": "x"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad roomId=0: expected 400, got %d", rec.Code)
	}

	// 1. Airdrop weapon box 107 with snowflake string UID.
	rec := doReq(t, h, http.MethodPost, "/api/admin/rooms/20/gm", tok, map[string]any{
		"command":   "airdrop",
		"uid":       fmt.Sprintf("%d", testUID1),
		"config_id": 107,
		"reason":    "空投等离子激光炮",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("airdrop: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	resp := decodeMap(t, rec)
	if resp["ok"] != true || resp["room_id"] != float64(20) || resp["command"] != "airdrop" || resp["detail"] == "" {
		t.Fatalf("unexpected airdrop resp: %v", resp)
	}
	lastCall := spec.gmCalls[len(spec.gmCalls)-1]
	if lastCall.cmd.UID != testUID1 || lastCall.cmd.ConfigID != 107 {
		t.Fatalf("unexpected gm call args: %+v", lastCall)
	}
	if a := st.lastAudit(); a.Action != "gm_airdrop" || a.TargetType != "room" || a.TargetID != "20" || a.Reason != "空投等离子激光炮" {
		t.Fatalf("unexpected airdrop audit: %+v", a)
	}

	// 2. Airdrop potion without UID (empty string -> 0 = first alive player).
	rec = doReq(t, h, http.MethodPost, "/api/admin/rooms/20/gm", tok, map[string]any{
		"command":   "airdrop",
		"uid":       "",
		"config_id": 2,
		"reason":    "补给生命药水",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("airdrop without uid: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if spec.gmCalls[len(spec.gmCalls)-1].cmd.UID != 0 {
		t.Fatalf("expected uid=0 when empty string passed")
	}

	// 3. Clear enemies.
	rec = doReq(t, h, http.MethodPost, "/api/admin/rooms/20/gm", tok, map[string]any{
		"command": "clear_enemies",
		"reason":  "测试清房",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("clear_enemies: expected 200, got %d", rec.Code)
	}
	if st.lastAudit().Action != "gm_clear_enemies" {
		t.Fatalf("expected gm_clear_enemies audit, got %+v", st.lastAudit())
	}

	// 4. Boss phase 2.
	rec = doReq(t, h, http.MethodPost, "/api/admin/rooms/20/gm", tok, map[string]any{
		"command": "boss_phase2",
		"reason":  "演示二阶段狂暴",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("boss_phase2: expected 200, got %d", rec.Code)
	}
	if st.lastAudit().Action != "gm_boss_phase2" {
		t.Fatalf("expected gm_boss_phase2 audit, got %+v", st.lastAudit())
	}

	// 5. Kick player -> invokes ExecuteGM AND Players.KickPlayer!
	rec = doReq(t, h, http.MethodPost, "/api/admin/rooms/20/gm", tok, map[string]any{
		"command": "kick",
		"uid":     fmt.Sprintf("%d", testUID2),
		"reason":  "恶意挂机踢出",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("kick: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if len(players.kickedUIDs) != 1 || players.kickedUIDs[0] != testUID2 {
		t.Fatalf("expected KickPlayer(%d), got %v", testUID2, players.kickedUIDs)
	}
	if st.lastAudit().Action != "gm_kick" || st.lastAudit().TargetID != "20" {
		t.Fatalf("unexpected kick audit: %+v", st.lastAudit())
	}

	// Error mapping: ErrNotFound -> 404, domain error -> 400 (no kick/audit), timeout -> 504.
	auditsBefore := st.auditCount()
	spec.gmErr = ErrNotFound
	if rec := doReq(t, h, http.MethodPost, "/api/admin/rooms/999/gm", tok, map[string]any{"command": "clear_enemies", "reason": "x"}); rec.Code != http.StatusNotFound {
		t.Fatalf("ErrNotFound: expected 404, got %d", rec.Code)
	}
	spec.gmErr = errors.New("no active boss in current room")
	if rec := doReq(t, h, http.MethodPost, "/api/admin/rooms/20/gm", tok, map[string]any{"command": "boss_phase2", "reason": "x"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("domain error: expected 400, got %d", rec.Code)
	}
	spec.gmErr = context.DeadlineExceeded
	if rec := doReq(t, h, http.MethodPost, "/api/admin/rooms/20/gm", tok, map[string]any{"command": "kick", "uid": fmt.Sprintf("%d", testUID1), "reason": "x"}); rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("timeout: expected 504, got %d", rec.Code)
	}
	if len(players.kickedUIDs) != 1 || st.auditCount() != auditsBefore {
		t.Fatalf("failed GM commands must not kick or write audit logs")
	}
}

func TestRoomGM_AirdropD2WeaponBoxes115To123(t *testing.T) {
	st := newFakeStore()
	spec := &fakeSpectator{
		frames: map[uint32]RadarFrame{20: sampleRadarFrame(20)},
	}
	cfg := DefaultConfig()
	srv := NewServer(cfg, Deps{
		Store:     st,
		Spectator: spec,
	})
	defer srv.Close()
	h := srv.Handler()
	tok := loginAdmin(t, h, cfg.Username, cfg.Password)

	// All D2 weapon boxes (115..123, corresponding to weapons 15..23) must be accepted.
	for cfgID := uint32(115); cfgID <= 123; cfgID++ {
		rec := doReq(t, h, http.MethodPost, "/api/admin/rooms/20/gm", tok, map[string]any{
			"command":   "airdrop",
			"uid":       fmt.Sprintf("%d", testUID1),
			"config_id": cfgID,
			"reason":    fmt.Sprintf("空投 D2 武器箱 %d", cfgID),
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("airdrop D2 weapon box %d: expected 200, got %d (%s)", cfgID, rec.Code, rec.Body.String())
		}
		lastCall := spec.gmCalls[len(spec.gmCalls)-1]
		if lastCall.cmd.ConfigID != cfgID {
			t.Fatalf("expected gm call ConfigID=%d, got %d", cfgID, lastCall.cmd.ConfigID)
		}
	}

	// Out-of-range weapon box IDs (100, 124, 999) must still be rejected with 400.
	for _, badID := range []uint32{100, 124, 999} {
		rec := doReq(t, h, http.MethodPost, "/api/admin/rooms/20/gm", tok, map[string]any{
			"command":   "airdrop",
			"config_id": badID,
			"reason":    "invalid weapon box",
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("airdrop invalid weapon box %d: expected 400, got %d (%s)", badID, rec.Code, rec.Body.String())
		}
	}
}
