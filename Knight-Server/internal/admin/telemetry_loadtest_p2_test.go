package admin

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"knight-server/internal/kcp2k"
)

// ---------------------------------------------------------------- Fake LoadTestController

type fakeLoadTester struct {
	mu     sync.Mutex
	status LoadTestStatus
}

func newFakeLoadTester() *fakeLoadTester {
	return &fakeLoadTester{
		status: LoadTestStatus{
			Points: []LoadTestPoint{},
		},
	}
}

func (f *fakeLoadTester) StartLoadTest(cfg LoadTestConfig) (LoadTestStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.status.Running {
		return LoadTestStatus{}, ErrConflict
	}
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	f.status = LoadTestStatus{
		Running:        true,
		Rooms:          cfg.Rooms,
		PlayersPerRoom: cfg.PlayersPerRoom,
		DurationSec:    cfg.DurationSec,
		StartedAt:      &now,
		FinishedAt:     nil,
		ElapsedSec:     0,
		RemainingSec:   cfg.DurationSec,
		ActiveRooms:    cfg.Rooms,
		TotalEntities:  cfg.Rooms * (cfg.PlayersPerRoom + 6),
		Points: []LoadTestPoint{
			{
				TS:            now,
				ElapsedSec:    1,
				ActiveRooms:   cfg.Rooms,
				TotalEntities: cfg.Rooms * (cfg.PlayersPerRoom + 6),
				TickAvgMs:     1.85,
				TickP95Ms:     3.2,
				TickP99Ms:     4.1,
				TickMaxMs:     6.5,
				OverrunTotal:  0,
				Goroutines:    42,
			},
		},
	}
	return f.cloneStatusLocked(), nil
}

func (f *fakeLoadTester) StopLoadTest() LoadTestStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Date(2026, 12, 22, 12, 0, 15, 0, time.UTC)
	f.status.Running = false
	f.status.FinishedAt = &now
	f.status.ActiveRooms = 0
	f.status.TotalEntities = 0
	f.status.RemainingSec = 0
	f.status.ElapsedSec = 15
	return f.cloneStatusLocked()
}

func (f *fakeLoadTester) LoadTestStatus() LoadTestStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cloneStatusLocked()
}

func (f *fakeLoadTester) cloneStatusLocked() LoadTestStatus {
	cp := f.status
	if f.status.Points != nil {
		cp.Points = append([]LoadTestPoint(nil), f.status.Points...)
	}
	return cp
}

// ---------------------------------------------------------------- Telemetry RingBuffer Tests

func TestTelemetryRingBuffer_WrapEnrichSummaryAndRace(t *testing.T) {
	buf := NewTelemetryRingBuffer(4)
	t0 := time.Date(2026, 12, 22, 11, 0, 0, 0, time.UTC)
	step := 0
	buf.nowFn = func() time.Time {
		ts := t0.Add(time.Duration(step) * time.Second)
		step++
		return ts
	}
	buf.SetEnrichers(
		func() kcp2k.NetEmSnapshot {
			return kcp2k.NetEmSnapshot{DelayMs: 100, JitterMs: 25, LossPercent: 3.0}
		},
		func() TickStats {
			return TickStats{AvgMs: 1.75, P99Ms: 3.5}
		},
	)

	// Insert 6 samples into capacity 4 -> oldest 2 evicted, newest 4 kept in order.
	for i := 0; i < 6; i++ {
		n := buf.Record(TelemetrySample{
			SessionID:             fmt.Sprintf("sess-%d", i%2),
			UID:                   testUID1,
			RoomID:                uint32(10 + i),
			PredictionEnabled:     i%2 == 0,
			InterpolationEnabled:  true,
			FPS:                   60.0 + float64(i),
			RTTMs:                 100.0 + float64(i*10),
			AvgPosError:           0.1 * float64(i+1),
			ReconciliationsPerSec: 0.5 * float64(i),
		})
		wantN := i + 1
		if wantN > 4 {
			wantN = 4
		}
		if n != wantN {
			t.Fatalf("Record #%d: expected len %d, got %d", i, wantN, n)
		}
	}

	// Query all 4 surviving samples (indices 2, 3, 4, 5).
	res := buf.Query("", 10)
	if res.TotalSamples != 4 || len(res.Samples) != 4 {
		t.Fatalf("expected 4 samples, got total=%d len=%d", res.TotalSamples, len(res.Samples))
	}
	// Verify chronological order (RoomID 12, 13, 14, 15) and enriched server fields.
	for idx, wantRoom := range []uint32{12, 13, 14, 15} {
		s := res.Samples[idx]
		if s.RoomID != wantRoom {
			t.Fatalf("sample[%d]: expected room %d, got %d", idx, wantRoom, s.RoomID)
		}
		if s.NetEmDelayMs != 100 || s.NetEmJitterMs != 25 || s.NetEmLossPercent != 3.0 {
			t.Fatalf("sample[%d]: missing NetEm enrichment: %+v", idx, s)
		}
		if s.TickAvgMs != 1.75 || s.TickP99Ms != 3.5 {
			t.Fatalf("sample[%d]: missing TickStats enrichment: %+v", idx, s)
		}
		if s.TS.IsZero() {
			t.Fatalf("sample[%d]: expected UTC timestamp attached", idx)
		}
	}

	// PredictionOn = indices 2, 4 -> AvgPosError = (0.3 + 0.5) / 2 = 0.4, RTT = (120 + 140) / 2 = 130.
	if res.Summary.PredictionOn.Count != 2 || math.Abs(res.Summary.PredictionOn.AvgPosError-0.4) > 1e-9 ||
		math.Abs(res.Summary.PredictionOn.AvgRTTMs-130.0) > 1e-9 {
		t.Fatalf("unexpected PredictionOn summary: %+v", res.Summary.PredictionOn)
	}
	// PredictionOff = indices 3, 5 -> AvgPosError = (0.4 + 0.6) / 2 = 0.5, RTT = (130 + 150) / 2 = 140.
	if res.Summary.PredictionOff.Count != 2 || math.Abs(res.Summary.PredictionOff.AvgPosError-0.5) > 1e-9 ||
		math.Abs(res.Summary.PredictionOff.AvgRTTMs-140.0) > 1e-9 {
		t.Fatalf("unexpected PredictionOff summary: %+v", res.Summary.PredictionOff)
	}

	// Session filter + limit truncation.
	sess0 := buf.Query("sess-0", 1)
	if sess0.TotalSamples != 2 || len(sess0.Samples) != 1 || sess0.Samples[0].RoomID != 14 {
		t.Fatalf("unexpected session filtered query: total=%d samples=%+v", sess0.TotalSamples, sess0.Samples)
	}

	// NaN / Inf sanitization & Clear.
	buf.Record(TelemetrySample{
		SessionID:             "nan-test",
		FPS:                   math.NaN(),
		RTTMs:                 math.Inf(1),
		AvgPosError:           math.Inf(-1),
		ReconciliationsPerSec: math.NaN(),
	})
	nanRes := buf.Query("nan-test", 10)
	if len(nanRes.Samples) != 1 || nanRes.Samples[0].FPS != 0 || nanRes.Samples[0].RTTMs != 0 ||
		nanRes.Samples[0].AvgPosError != 0 || nanRes.Samples[0].ReconciliationsPerSec != 0 {
		t.Fatalf("expected NaN/Inf sanitized to 0, got %+v", nanRes.Samples)
	}

	cleared := buf.Clear()
	if cleared != 4 || buf.Len() != 0 {
		t.Fatalf("expected Clear()=4 and Len()=0, got cleared=%d len=%d", cleared, buf.Len())
	}

	// Concurrent race test.
	raceBuf := NewTelemetryRingBuffer(64)
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				raceBuf.Record(TelemetrySample{
					SessionID:         fmt.Sprintf("g-%d", id),
					UID:               testUID1,
					PredictionEnabled: j%2 == 0,
					FPS:               60,
					RTTMs:             50,
				})
				_ = raceBuf.Query("", 20)
				if j%33 == 0 {
					_ = raceBuf.Clear()
				}
			}
		}(g)
	}
	wg.Wait()
}

// ---------------------------------------------------------------- NetEm Telemetry HTTP Tests

func TestNetEmTelemetry_MetricsCSVAndClear(t *testing.T) {
	st := newFakeStore()
	rt := &fakeRuntime{
		tick: TickStats{RateHz: 30, AvgMs: 1.6, P95Ms: 2.4, P99Ms: 3.1, MaxMs: 4.8},
	}
	netem := kcp2k.NewNetEmWithSeed(9)
	t.Cleanup(netem.Close)
	if err := netem.SetConfig(kcp2k.NetEmConfig{
		DelayMs:     100,
		JitterMs:    25,
		LossPercent: 3.0,
		Direction:   kcp2k.NetEmDirectionBoth,
	}); err != nil {
		t.Fatalf("netem SetConfig: %v", err)
	}

	cfg := DefaultConfig()
	cfg.DebugAPIEnabled = true
	srv := NewServer(cfg, Deps{
		Store:   st,
		Runtime: rt,
		NetEm:   netem,
	})
	defer srv.Close()
	h := srv.Handler()
	tok := loginAdmin(t, h, cfg.Username, cfg.Password)

	// 1. Empty state returns non-null samples slice and debug_api_enabled=true.
	rec := doReq(t, h, http.MethodGet, "/api/admin/netem/metrics", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("empty GET metrics: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	emptyResp := decodeMap(t, rec)
	if emptyResp["debug_api_enabled"] != true || emptyResp["total_samples"] != float64(0) {
		t.Fatalf("unexpected empty metrics resp: %v", emptyResp)
	}
	if samples, ok := emptyResp["samples"].([]any); !ok || len(samples) != 0 {
		t.Fatalf("expected non-null empty samples array, got %#v", emptyResp["samples"])
	}

	// 2. Record samples via Server.RecordClientTelemetry (enriched automatically with NetEm + TickStats).
	t1 := time.Date(2026, 12, 22, 12, 10, 0, 0, time.UTC)
	srv.RecordClientTelemetry(TelemetrySample{
		TS:                    t1,
		SessionID:             "exp-a",
		UID:                   testUID1,
		RoomID:                20,
		PredictionEnabled:     true,
		InterpolationEnabled:  true,
		FPS:                   60.0,
		RTTMs:                 105.5,
		AvgPosError:           0.12,
		ReconciliationsPerSec: 1.5,
	})
	srv.RecordClientTelemetry(TelemetrySample{
		TS:                    t1.Add(time.Second),
		SessionID:             "exp-a",
		UID:                   testUID2,
		RoomID:                20,
		PredictionEnabled:     false,
		InterpolationEnabled:  true,
		FPS:                   59.0,
		RTTMs:                 108.0,
		AvgPosError:           0.68,
		ReconciliationsPerSec: 0.0,
	})
	srv.RecordClientTelemetry(TelemetrySample{
		TS:                    t1.Add(2 * time.Second),
		SessionID:             "exp-b",
		UID:                   testUID1,
		RoomID:                21,
		PredictionEnabled:     true,
		InterpolationEnabled:  false,
		FPS:                   61.0,
		RTTMs:                 102.0,
		AvgPosError:           0.10,
		ReconciliationsPerSec: 1.0,
	})

	// 3. Query JSON with session_id filter and verify 64-bit string UID & enriched fields.
	rec = doReq(t, h, http.MethodGet, "/api/admin/netem/metrics?limit=500&session_id=exp-a&format=json", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET metrics exp-a: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	mResp := decodeMap(t, rec)
	if mResp["total_samples"] != float64(2) {
		t.Fatalf("expected 2 exp-a samples, got %v", mResp["total_samples"])
	}
	summary := mResp["summary"].(map[string]any)
	predOn := summary["prediction_on"].(map[string]any)
	predOff := summary["prediction_off"].(map[string]any)
	if predOn["count"] != float64(1) || predOn["avg_pos_error"] != 0.12 || predOn["avg_reconciliations_per_sec"] != 1.5 ||
		predOn["avg_rtt_ms"] != 105.5 || predOn["avg_fps"] != 60.0 {
		t.Fatalf("unexpected prediction_on summary: %v", predOn)
	}
	if predOff["count"] != float64(1) || predOff["avg_pos_error"] != 0.68 || predOff["avg_rtt_ms"] != 108.0 {
		t.Fatalf("unexpected prediction_off summary: %v", predOff)
	}
	samples := mResp["samples"].([]any)
	s0 := samples[0].(map[string]any)
	if s0["uid"] != fmt.Sprintf("%d", testUID1) || s0["netem_delay_ms"] != float64(100) ||
		s0["netem_jitter_ms"] != float64(25) || s0["netem_loss_percent"] != 3.0 ||
		s0["tick_avg_ms"] != 1.6 || s0["tick_p99_ms"] != 3.1 {
		t.Fatalf("unexpected enriched sample[0]: %v", s0)
	}

	// 4. Query validation errors -> 400.
	for _, bad := range []string{
		"/api/admin/netem/metrics?format=xml",
		"/api/admin/netem/metrics?limit=0",
		"/api/admin/netem/metrics?limit=2001",
		"/api/admin/netem/metrics?limit=abc",
	} {
		if r := doReq(t, h, http.MethodGet, bad, tok, nil); r.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d (%s)", bad, r.Code, r.Body.String())
		}
	}

	// 5. CSV export -> UTF-8 BOM, exact headers, exact values.
	csvRec := doReq(t, h, http.MethodGet, "/api/admin/netem/metrics?format=csv", tok, nil)
	if csvRec.Code != http.StatusOK {
		t.Fatalf("GET metrics csv: expected 200, got %d (%s)", csvRec.Code, csvRec.Body.String())
	}
	if ct := csvRec.Header().Get("Content-Type"); !strings.Contains(ct, "text/csv") {
		t.Fatalf("unexpected Content-Type: %q", ct)
	}
	if cd := csvRec.Header().Get("Content-Disposition"); cd != `attachment; filename="netem-telemetry.csv"` {
		t.Fatalf("unexpected Content-Disposition: %q", cd)
	}
	rawCSV := csvRec.Body.Bytes()
	if !bytes.HasPrefix(rawCSV, utf8BOM) {
		t.Fatalf("expected UTF-8 BOM prefix on netem CSV")
	}
	rows, err := csv.NewReader(bytes.NewReader(rawCSV[len(utf8BOM):])).ReadAll()
	if err != nil {
		t.Fatalf("parse netem CSV: %v", err)
	}
	wantHeader := "ts,session_id,uid,room_id,netem_delay_ms,netem_jitter_ms,netem_loss_percent,prediction_enabled,interpolation_enabled,fps,rtt_ms,avg_pos_error,reconciliations_per_sec,tick_avg_ms,tick_p99_ms"
	if len(rows) != 4 || strings.Join(rows[0], ",") != wantHeader {
		t.Fatalf("unexpected netem CSV header/rows: len=%d header=%q", len(rows), strings.Join(rows[0], ","))
	}
	if rows[1][0] != "2026-12-22T12:10:00Z" || rows[1][1] != "exp-a" || rows[1][2] != fmt.Sprintf("%d", testUID1) ||
		rows[1][4] != "100" || rows[1][7] != "true" || rows[1][13] != "1.6" {
		t.Fatalf("unexpected netem CSV row 1: %v", rows[1])
	}

	// 6. DELETE /api/admin/netem/metrics requires non-empty reason.
	if r := doReq(t, h, http.MethodDelete, "/api/admin/netem/metrics", tok, nil); r.Code != http.StatusBadRequest {
		t.Fatalf("DELETE without reason: expected 400, got %d", r.Code)
	}
	if r := doReq(t, h, http.MethodDelete, "/api/admin/netem/metrics", tok, map[string]string{"reason": "   "}); r.Code != http.StatusBadRequest {
		t.Fatalf("DELETE blank reason: expected 400, got %d", r.Code)
	}

	// Valid DELETE via JSON body -> clears all 3 samples and logs audit action clear_netem_metrics.
	delRec := doReq(t, h, http.MethodDelete, "/api/admin/netem/metrics", tok, map[string]string{"reason": "开始新一轮弱网对比"})
	if delRec.Code != http.StatusOK {
		t.Fatalf("DELETE metrics: expected 200, got %d (%s)", delRec.Code, delRec.Body.String())
	}
	delBody := decodeMap(t, delRec)
	if delBody["ok"] != true || delBody["cleared"] != float64(3) {
		t.Fatalf("unexpected DELETE metrics resp: %v", delBody)
	}
	if st.lastAudit().Action != "clear_netem_metrics" || st.lastAudit().TargetType != "netem" || st.lastAudit().Reason != "开始新一轮弱网对比" {
		t.Fatalf("unexpected clear_netem_metrics audit: %+v", st.lastAudit())
	}

	// Valid DELETE via ?reason=... query parameter also works.
	srv.RecordClientTelemetry(TelemetrySample{SessionID: "q-test", UID: testUID1})
	delQ := doReq(t, h, http.MethodDelete, "/api/admin/netem/metrics?reason=query-clear", tok, nil)
	if delQ.Code != http.StatusOK || decodeMap(t, delQ)["cleared"] != float64(1) {
		t.Fatalf("DELETE metrics via query: status=%d body=%s", delQ.Code, delQ.Body.String())
	}
}

// ---------------------------------------------------------------- LoadTest HTTP & CSV Tests

func TestLoadTest_StartStatusCSVStopAndValidation(t *testing.T) {
	st := newFakeStore()
	lt := newFakeLoadTester()
	cfg := DefaultConfig()
	srv := NewServer(cfg, Deps{
		Store:    st,
		LoadTest: lt,
	})
	defer srv.Close()
	h := srv.Handler()
	tok := loginAdmin(t, h, cfg.Username, cfg.Password)

	// 1. Validation bounds -> 400.
	badStarts := []map[string]any{
		{"rooms": 0, "players_per_room": 2, "duration_sec": 30, "reason": "bad"},
		{"rooms": 65, "players_per_room": 2, "duration_sec": 30, "reason": "bad"},
		{"rooms": 8, "players_per_room": 0, "duration_sec": 30, "reason": "bad"},
		{"rooms": 8, "players_per_room": 5, "duration_sec": 30, "reason": "bad"},
		{"rooms": 8, "players_per_room": 2, "duration_sec": 4, "reason": "bad"},
		{"rooms": 8, "players_per_room": 2, "duration_sec": 301, "reason": "bad"},
		{"rooms": 8, "players_per_room": 2, "duration_sec": 30, "reason": ""},
	}
	for _, body := range badStarts {
		if r := doReq(t, h, http.MethodPost, "/api/admin/loadtest/start", tok, body); r.Code != http.StatusBadRequest {
			t.Fatalf("bad start %v: expected 400, got %d (%s)", body, r.Code, r.Body.String())
		}
	}

	// 2. Valid Start -> 200 + audit log loadtest_start.
	startRec := doReq(t, h, http.MethodPost, "/api/admin/loadtest/start", tok, map[string]any{
		"rooms":            16,
		"players_per_room": 4,
		"duration_sec":     30,
		"reason":           "16房并发稳定性压测",
	})
	if startRec.Code != http.StatusOK {
		t.Fatalf("start loadtest: expected 200, got %d (%s)", startRec.Code, startRec.Body.String())
	}
	startBody := decodeMap(t, startRec)
	if startBody["running"] != true || startBody["rooms"] != float64(16) ||
		startBody["players_per_room"] != float64(4) || startBody["duration_sec"] != float64(30) ||
		startBody["active_rooms"] != float64(16) || startBody["total_entities"] != float64(160) {
		t.Fatalf("unexpected start loadtest resp: %v", startBody)
	}
	if st.lastAudit().Action != "loadtest_start" || st.lastAudit().TargetType != "loadtest" || st.lastAudit().Reason != "16房并发稳定性压测" {
		t.Fatalf("unexpected loadtest_start audit: %+v", st.lastAudit())
	}

	// 3. Second concurrent Start -> 409 Conflict.
	conflictRec := doReq(t, h, http.MethodPost, "/api/admin/loadtest/start", tok, map[string]any{
		"rooms":            8,
		"players_per_room": 2,
		"duration_sec":     15,
		"reason":           "重复启动",
	})
	if conflictRec.Code != http.StatusConflict {
		t.Fatalf("concurrent start: expected 409, got %d (%s)", conflictRec.Code, conflictRec.Body.String())
	}

	// 4. GET /api/admin/loadtest/status JSON & CSV.
	stRec := doReq(t, h, http.MethodGet, "/api/admin/loadtest/status", tok, nil)
	if stRec.Code != http.StatusOK {
		t.Fatalf("GET loadtest status: expected 200, got %d", stRec.Code)
	}
	stBody := decodeMap(t, stRec)
	pts := stBody["points"].([]any)
	if len(pts) != 1 || pts[0].(map[string]any)["tick_p99_ms"] != 4.1 {
		t.Fatalf("unexpected loadtest status points: %v", pts)
	}

	if r := doReq(t, h, http.MethodGet, "/api/admin/loadtest/status?format=yaml", tok, nil); r.Code != http.StatusBadRequest {
		t.Fatalf("bad loadtest format: expected 400, got %d", r.Code)
	}

	csvRec := doReq(t, h, http.MethodGet, "/api/admin/loadtest/status?format=csv", tok, nil)
	if csvRec.Code != http.StatusOK {
		t.Fatalf("GET loadtest csv: expected 200, got %d (%s)", csvRec.Code, csvRec.Body.String())
	}
	if ct := csvRec.Header().Get("Content-Type"); !strings.Contains(ct, "text/csv") {
		t.Fatalf("unexpected loadtest CSV Content-Type: %q", ct)
	}
	if cd := csvRec.Header().Get("Content-Disposition"); cd != `attachment; filename="loadtest-metrics.csv"` {
		t.Fatalf("unexpected loadtest CSV Content-Disposition: %q", cd)
	}
	rawCSV := csvRec.Body.Bytes()
	if !bytes.HasPrefix(rawCSV, utf8BOM) {
		t.Fatalf("expected UTF-8 BOM prefix on loadtest CSV")
	}
	rows, err := csv.NewReader(bytes.NewReader(rawCSV[len(utf8BOM):])).ReadAll()
	if err != nil {
		t.Fatalf("parse loadtest CSV: %v", err)
	}
	wantHeader := "ts,elapsed_sec,active_rooms,total_entities,tick_avg_ms,tick_p95_ms,tick_p99_ms,tick_max_ms,overrun_total,goroutines"
	if len(rows) != 2 || strings.Join(rows[0], ",") != wantHeader {
		t.Fatalf("unexpected loadtest CSV header/rows: len=%d header=%q", len(rows), strings.Join(rows[0], ","))
	}
	if rows[1][0] != "2026-12-22T12:00:00Z" || rows[1][1] != "1" || rows[1][2] != "16" ||
		rows[1][3] != "160" || rows[1][6] != "4.1" || rows[1][9] != "42" {
		t.Fatalf("unexpected loadtest CSV row 1: %v", rows[1])
	}

	// 5. POST /api/admin/loadtest/stop requires reason, stops run, writes audit loadtest_stop.
	if r := doReq(t, h, http.MethodPost, "/api/admin/loadtest/stop", tok, map[string]string{"reason": ""}); r.Code != http.StatusBadRequest {
		t.Fatalf("stop empty reason: expected 400, got %d", r.Code)
	}
	stopRec := doReq(t, h, http.MethodPost, "/api/admin/loadtest/stop", tok, map[string]string{"reason": "提前结束压测"})
	if stopRec.Code != http.StatusOK {
		t.Fatalf("stop loadtest: expected 200, got %d (%s)", stopRec.Code, stopRec.Body.String())
	}
	stopBody := decodeMap(t, stopRec)
	if stopBody["running"] != false || stopBody["active_rooms"] != float64(0) || stopBody["finished_at"] == nil {
		t.Fatalf("unexpected stop loadtest resp: %v", stopBody)
	}
	if st.lastAudit().Action != "loadtest_stop" || st.lastAudit().TargetType != "loadtest" || st.lastAudit().Reason != "提前结束压测" {
		t.Fatalf("unexpected loadtest_stop audit: %+v", st.lastAudit())
	}
}

func TestP2_DegradedNilLoadTestAndSyncExcelRetired(t *testing.T) {
	cfg := DefaultConfig()
	cfg.DevDesignSync = true // Even if legacy env flag is enabled, sync-excel MUST return 410 Gone.
	srv := NewServer(cfg, Deps{})
	defer srv.Close()
	h := srv.Handler()
	tok := loginAdmin(t, h, cfg.Username, cfg.Password)

	// LoadTest endpoints return 503 when LoadTest dependency is nil.
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/admin/loadtest/status"},
		{http.MethodPost, "/api/admin/loadtest/start"},
		{http.MethodPost, "/api/admin/loadtest/stop"},
	} {
		rec := doReq(t, h, tc.method, tc.path, tok, nil)
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s %s with nil LoadTest: expected 503, got %d (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// POST /api/admin/config/sync-excel ALWAYS returns 410 Gone with SSOT explanation.
	rec := doReq(t, h, http.MethodPost, "/api/admin/config/sync-excel", tok, nil)
	if rec.Code != http.StatusGone {
		t.Fatalf("POST sync-excel: expected 410 Gone, got %d (%s)", rec.Code, rec.Body.String())
	}
	errMsg, _ := decodeMap(t, rec)["error"].(string)
	if !strings.Contains(errMsg, "single-source-of-truth") || !strings.Contains(errMsg, "overrides-patch.json") {
		t.Fatalf("unexpected 410 error message: %q", errMsg)
	}
}
