package httpapi

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type fakeTelemetryIngestor struct {
	mu      sync.Mutex
	samples []ClientTelemetrySample
}

func (f *fakeTelemetryIngestor) RecordClientTelemetry(sample ClientTelemetrySample) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.samples = append(f.samples, sample)
	return len(f.samples)
}

func (f *fakeTelemetryIngestor) Snapshot() []ClientTelemetrySample {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]ClientTelemetrySample, len(f.samples))
	copy(out, f.samples)
	return out
}

func postTelemetryJSON(t *testing.T, h http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/debug/client-metrics", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestClientTelemetryDisabledByDefault(t *testing.T) {
	ingestor := &fakeTelemetryIngestor{}
	srv := NewServer(nil, nil, nil)
	srv.SetTelemetryIngestor(ingestor)
	h := srv.Handler()

	rec := postTelemetryJSON(t, h, `{"session_id":"s1","uid":"10001","room_id":7,"fps":60,"rtt_ms":42.5,"avg_pos_error":0.12,"reconciliations_per_sec":1.5,"prediction_enabled":true,"interpolation_enabled":true}`)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("code = %d, want 403 (body=%s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "debug api disabled") {
		t.Fatalf("body = %s, want debug api disabled", rec.Body.String())
	}
	if got := len(ingestor.Snapshot()); got != 0 {
		t.Fatalf("recorded samples = %d, want 0 when debug disabled", got)
	}
}

func TestClientTelemetryUnavailableWhenIngestorNil(t *testing.T) {
	srv := NewServer(nil, nil, nil)
	srv.SetDebugEnabled(true)
	h := srv.Handler()

	rec := postTelemetryJSON(t, h, `{"session_id":"s1","uid":"10001","fps":60}`)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("code = %d, want 503 (body=%s)", rec.Code, rec.Body.String())
	}
}

func TestClientTelemetryRecordValidSamples(t *testing.T) {
	ingestor := &fakeTelemetryIngestor{}
	srv := NewServer(nil, nil, nil)
	srv.SetDebugEnabled(true)
	srv.SetTelemetryIngestor(ingestor)
	h := srv.Handler()

	// 1) String snowflake UID (> 2^53) + prediction enabled.
	rec := postTelemetryJSON(t, h, `{
		"session_id": "  exp-netem-01  ",
		"uid": "9007199254740993",
		"room_id": 42,
		"fps": 59.8,
		"rtt_ms": 102.5,
		"avg_pos_error": 0.235,
		"reconciliations_per_sec": 2.4,
		"prediction_enabled": true,
		"interpolation_enabled": true
	}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("sample 1 code = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	var resp clientTelemetryResp
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal resp failed: %v", err)
	}
	if !resp.OK || resp.SampleCount != 1 {
		t.Fatalf("resp = %+v, want {OK:true SampleCount:1}", resp)
	}

	// 2) Numeric UID + prediction disabled.
	rec = postTelemetryJSON(t, h, `{
		"session_id": "exp-netem-01",
		"uid": 10002,
		"room_id": 42,
		"fps": 60,
		"rtt_ms": 105,
		"avg_pos_error": 0.91,
		"reconciliations_per_sec": 0,
		"prediction_enabled": false,
		"interpolation_enabled": false
	}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("sample 2 code = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal resp 2 failed: %v", err)
	}
	if !resp.OK || resp.SampleCount != 2 {
		t.Fatalf("resp 2 = %+v, want {OK:true SampleCount:2}", resp)
	}

	samples := ingestor.Snapshot()
	if len(samples) != 2 {
		t.Fatalf("stored samples = %d, want 2", len(samples))
	}
	if samples[0].SessionID != "exp-netem-01" || samples[0].UID != 9007199254740993 || samples[0].RoomID != 42 {
		t.Fatalf("unexpected sample[0] identity: %+v", samples[0])
	}
	if samples[0].FPS != 59.8 || samples[0].RTTMs != 102.5 || samples[0].AvgPosError != 0.235 || samples[0].ReconciliationsPerSec != 2.4 {
		t.Fatalf("unexpected sample[0] metrics: %+v", samples[0])
	}
	if !samples[0].PredictionEnabled || !samples[0].InterpolationEnabled {
		t.Fatalf("unexpected sample[0] flags: %+v", samples[0])
	}
	if samples[1].UID != 10002 || samples[1].PredictionEnabled || samples[1].InterpolationEnabled {
		t.Fatalf("unexpected sample[1]: %+v", samples[1])
	}
}

func TestClientTelemetryValidationErrors(t *testing.T) {
	ingestor := &fakeTelemetryIngestor{}
	srv := NewServer(nil, nil, nil)
	srv.SetDebugEnabled(true)
	srv.SetTelemetryIngestor(ingestor)
	h := srv.Handler()

	tooLongSession := strings.Repeat("a", 65)
	badBodies := []string{
		`not json`,
		`{"fps": NaN}`,
		`{"fps": Infinity}`,
		`{"fps": -1}`,
		`{"fps": 1000.1}`,
		`{"rtt_ms": -0.1}`,
		`{"rtt_ms": 60000.1}`,
		`{"avg_pos_error": -0.01}`,
		`{"avg_pos_error": 1000.1}`,
		`{"reconciliations_per_sec": -1}`,
		`{"reconciliations_per_sec": 1000.1}`,
		`{"session_id": "` + tooLongSession + `"}`,
		`{"uid": "not-a-number"}`,
		`{"uid": -5}`,
		`{"unknown_field": 1}`,
		`{"fps": 60}{"fps": 60}`,
	}
	for _, body := range badBodies {
		rec := postTelemetryJSON(t, h, body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %q: code = %d, want 400 (resp=%s)", body, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `"error"`) {
			t.Fatalf("body %q: expected error json, got %s", body, rec.Body.String())
		}
	}

	if got := len(ingestor.Snapshot()); got != 0 {
		t.Fatalf("recorded samples = %d, want 0 after rejected requests", got)
	}
}

func TestValidateClientTelemetrySampleNaNAndInf(t *testing.T) {
	cases := []struct {
		name   string
		sample ClientTelemetrySample
	}{
		{"fps NaN", ClientTelemetrySample{FPS: math.NaN()}},
		{"fps +Inf", ClientTelemetrySample{FPS: math.Inf(1)}},
		{"rtt -Inf", ClientTelemetrySample{RTTMs: math.Inf(-1)}},
		{"avg_pos_error NaN", ClientTelemetrySample{AvgPosError: math.NaN()}},
		{"reconciliations_per_sec NaN", ClientTelemetrySample{ReconciliationsPerSec: math.NaN()}},
		{"session_id > 64", ClientTelemetrySample{SessionID: strings.Repeat("x", 65)}},
	}
	for _, tc := range cases {
		if err := ValidateClientTelemetrySample(tc.sample); err == nil {
			t.Errorf("%s: expected validation error, got nil", tc.name)
		}
	}
}

func TestClientTelemetryMethodNotAllowed(t *testing.T) {
	srv := NewServer(nil, nil, nil)
	srv.SetDebugEnabled(true)
	srv.SetTelemetryIngestor(&fakeTelemetryIngestor{})
	h := srv.Handler()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/debug/client-metrics", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET code = %d, want 405", rec.Code)
	}
}
