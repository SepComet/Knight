package admin

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"knight-server/internal/event"
	"knight-server/internal/kcp2k"
)

type sseFrame struct {
	Event string
	Data  string
}

func readSSEFrame(t *testing.T, sc *bufio.Scanner) (sseFrame, bool) {
	t.Helper()
	var f sseFrame
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			if f.Event != "" || f.Data != "" {
				return f, true
			}
			continue
		}
		if strings.HasPrefix(line, "event:") {
			f.Event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		} else if strings.HasPrefix(line, "data:") {
			f.Data = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		}
	}
	return f, false
}

func TestSSE_PulseAndBusEventDeliveryAndCleanup(t *testing.T) {
	bus := event.NewBus()
	netem := kcp2k.NewNetEmWithSeed(42)
	defer netem.Close()
	if err := netem.SetConfig(kcp2k.NetEmConfig{
		DelayMs:     50,
		JitterMs:    10,
		LossPercent: 2.5,
		Direction:   kcp2k.NetEmDirectionBoth,
	}); err != nil {
		t.Fatalf("set netem: %v", err)
	}

	rt := &fakeRuntime{
		tick: TickStats{
			RateHz:       30,
			AvgMs:        1.25,
			P95Ms:        2.4,
			P99Ms:        3.1,
			MaxMs:        4.2,
			UnitCount:    2,
			OverrunTotal: 1,
			RecentMs:     []float64{1.1, 1.4},
		},
		sessions: []OnlineSessionInfo{
			{UID: testUID1, Name: "alice", ConnID: "c1", LastPacket: time.Now().UTC()},
		},
	}
	rooms := &fakeRooms{
		waiting: map[uint32]WaitingRoomSummary{1: {RoomID: 1, OwnerUID: testUID1}},
		running: map[uint32]RunningRoomSummary{2: {RoomID: 2, Seed: testSeed1, Stage: "1-2"}},
	}

	cfg := DefaultConfig()
	cfg.PulseInterval = 30 * time.Millisecond
	srv := NewServer(cfg, Deps{
		Store:   newFakeStore(),
		Runtime: rt,
		Rooms:   rooms,
		NetEm:   netem,
		Events:  NewBusEventSubscriber(bus),
	})
	defer srv.Close()

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Authenticate via HTTP login on live test server.
	loginBody, _ := json.Marshal(map[string]string{"username": cfg.Username, "password": cfg.Password})
	loginResp, err := http.Post(ts.URL+"/api/admin/login", "application/json", strings.NewReader(string(loginBody)))
	if err != nil {
		t.Fatalf("login request: %v", err)
	}
	var loginData struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(loginResp.Body).Decode(&loginData); err != nil {
		t.Fatalf("decode login: %v", err)
	}
	loginResp.Body.Close()

	// Connect SSE using ?token= query parameter (EventSource pattern).
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/admin/stream/events?token="+loginData.Token, nil)
	if err != nil {
		t.Fatalf("new sse req: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do sse req: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for SSE, got %d", resp.StatusCode)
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

	// 1. Read initial pulse frame and verify exact contract shape.
	frame, ok := readSSEFrame(t, sc)
	if !ok || frame.Event != "pulse" {
		t.Fatalf("expected initial pulse frame, got ok=%v frame=%+v", ok, frame)
	}
	var pulse map[string]any
	if err := json.Unmarshal([]byte(frame.Data), &pulse); err != nil {
		t.Fatalf("unmarshal pulse: %v", err)
	}
	if pulse["db_up"] != true || pulse["online_count"] != float64(1) || pulse["waiting_rooms"] != float64(1) || pulse["running_rooms"] != float64(1) {
		t.Fatalf("unexpected pulse top-level fields: %v", pulse)
	}
	tickMap := pulse["tick"].(map[string]any)
	if tickMap["rate_hz"] != float64(30) || tickMap["avg_ms"] != 1.25 || tickMap["p99_ms"] != 3.1 {
		t.Fatalf("unexpected pulse tick fields: %v", tickMap)
	}
	netemMap := pulse["netem"].(map[string]any)
	if netemMap["enabled"] != true || netemMap["delay_ms"] != float64(50) || netemMap["jitter_ms"] != float64(10) || netemMap["loss_percent"] != 2.5 {
		t.Fatalf("unexpected pulse netem fields: %v", netemMap)
	}
	for _, k := range []string{"total_packets", "dropped_loss", "dropped_overflow", "queue_depth"} {
		if _, exists := netemMap[k]; !exists {
			t.Fatalf("missing netem field %q in pulse: %v", k, netemMap)
		}
	}

	// 2. Publish real-time event.Bus events and confirm SSE event frame delivery with 64-bit string IDs.
	event.Publish(bus, event.GameStarted, event.GameStartedArgs{
		RoomID:     9,
		Seed:       testSeed1,
		PlayerUIDs: []uint64{testUID1},
	})

	var gotEvent map[string]any
	for range 10 {
		f, ok := readSSEFrame(t, sc)
		if !ok {
			t.Fatalf("stream ended before receiving event frame")
		}
		if f.Event == "event" {
			if err := json.Unmarshal([]byte(f.Data), &gotEvent); err != nil {
				t.Fatalf("unmarshal event: %v", err)
			}
			break
		}
	}
	if gotEvent == nil {
		t.Fatalf("did not receive SSE event frame")
	}
	if gotEvent["type"] != "lobby.game_started" {
		t.Fatalf("expected type=lobby.game_started, got %v", gotEvent["type"])
	}
	payload := gotEvent["payload"].(map[string]any)
	if payload["seed"] != "9876543210987654321" {
		t.Fatalf("expected 64-bit seed as string, got %#v", payload["seed"])
	}
	uids := payload["player_uids"].([]any)
	if len(uids) != 1 || uids[0] != "1891234567890123456" {
		t.Fatalf("expected 64-bit uid as string in player_uids, got %#v", uids)
	}

	// 3. Client disconnect cleans up subscriber registration without leak.
	cancel()
	resp.Body.Close()

	deadline := time.Now().Add(2 * time.Second)
	for srv.ActiveSSEClients() != 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if n := srv.ActiveSSEClients(); n != 0 {
		t.Fatalf("expected 0 active SSE clients after disconnect, got %d", n)
	}
}

func TestSSE_BearerAuthAndServerShutdownCleanup(t *testing.T) {
	cfg := DefaultConfig()
	cfg.PulseInterval = 200 * time.Millisecond
	srv := NewServer(cfg, Deps{Store: newFakeStore()})

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	tok := loginAdmin(t, srv.Handler(), cfg.Username, cfg.Password)

	// Connect with Authorization: Bearer header.
	req, err := http.NewRequest(http.MethodGet, ts.URL+"/api/admin/stream/events", nil)
	if err != nil {
		t.Fatalf("new req: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do req: %v", err)
	}
	defer resp.Body.Close()

	sc := bufio.NewScanner(resp.Body)
	if f, ok := readSSEFrame(t, sc); !ok || f.Event != "pulse" {
		t.Fatalf("expected initial pulse over Bearer SSE, got ok=%v f=%+v", ok, f)
	}
	if srv.ActiveSSEClients() != 1 {
		t.Fatalf("expected 1 active SSE client, got %d", srv.ActiveSSEClients())
	}

	// Closing the admin server terminates the active stream cleanly.
	srv.Close()
	srv.Close() // idempotent

	doneCh := make(chan struct{})
	go func() {
		for sc.Scan() {
		}
		close(doneCh)
	}()

	select {
	case <-doneCh:
	case <-time.After(2 * time.Second):
		t.Fatalf("SSE stream did not terminate after Server.Close()")
	}

	if srv.ActiveSSEClients() != 0 {
		t.Fatalf("expected 0 active SSE clients after Server.Close(), got %d", srv.ActiveSSEClients())
	}
}

func TestBusEventSubscriber_AllEventsAndDBDownPulse(t *testing.T) {
	bus := event.NewBus()
	sub := NewBusEventSubscriber(bus)

	var received []LiveEvent
	unsub := sub.Subscribe(func(ev LiveEvent) {
		received = append(received, ev)
	})

	event.Publish(bus, event.SessionReady, event.SessionReadyArgs{UID: testUID1, Name: "alice", ConnID: "c1"})
	event.Publish(bus, event.SessionEnd, event.SessionEndArgs{UID: testUID1, ConnID: "c1", Reason: event.SessionEndDisconnect})
	event.Publish(bus, event.RoomCreated, event.RoomCreatedArgs{RoomID: 1, OwnerUID: testUID1})
	event.Publish(bus, event.RoomDestroyed, event.RoomDestroyedArgs{RoomID: 1})
	event.Publish(bus, event.MemberJoined, event.MemberJoinedArgs{RoomID: 1, UID: testUID2, Name: "bob"})
	event.Publish(bus, event.MemberLeft, event.MemberLeftArgs{RoomID: 1, UID: testUID2, Reason: event.LeaveActive})
	event.Publish(bus, event.OwnerChanged, event.OwnerChangedArgs{RoomID: 1, FromUID: testUID1, ToUID: testUID2})
	event.Publish(bus, event.GameStarted, event.GameStartedArgs{RoomID: 1, Seed: testSeed1, PlayerUIDs: []uint64{testUID1, testUID2}})
	event.Publish(bus, event.GameEnded, event.GameEndedArgs{RoomID: 1, Reason: event.GameEndVictory})

	if len(received) != 9 {
		t.Fatalf("expected 9 bridged events, got %d", len(received))
	}
	for _, ev := range received {
		if ev.Type == "" || ev.Summary == "" || ev.Ts.IsZero() {
			t.Fatalf("incomplete bridged event: %+v", ev)
		}
	}

	// Unsubscribe stops further event delivery.
	unsub()
	event.Publish(bus, event.GameEnded, event.GameEndedArgs{RoomID: 2, Reason: event.GameEndDefeat})
	if len(received) != 9 {
		t.Fatalf("expected no events after unsub, got %d", len(received))
	}

	// Verify buildPulse reports db_up=false when Ping fails, and slow SSE channel doesn't block broadcastEvent.
	st := newFakeStore()
	st.pingErr = context.DeadlineExceeded
	srv := NewServer(DefaultConfig(), Deps{Store: st})
	defer srv.Close()

	pulse := srv.buildPulse(context.Background())
	if pulse.DBUp {
		t.Fatalf("expected db_up=false when Ping fails")
	}

	ch := srv.registerSSEClient()
	defer srv.unregisterSSEClient(ch)
	for range sseClientBufSize + 20 {
		srv.broadcastEvent(LiveEvent{Type: "test.burst", Summary: "burst"})
	}
	if len(ch) != sseClientBufSize {
		t.Fatalf("expected channel capped at %d without blocking, got %d", sseClientBufSize, len(ch))
	}
}
