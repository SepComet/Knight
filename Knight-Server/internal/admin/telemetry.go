package admin

import (
	"encoding/csv"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"knight-server/internal/kcp2k"
)

const (
	defaultTelemetryCapacity   = 2000
	defaultTelemetryQueryLimit = 500
	maxTelemetryQueryLimit     = 2000
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// TelemetryRingBuffer is a thread-safe fixed-capacity in-memory ring buffer storing
// client weak-network synchronization telemetry samples for comparison and CSV export.
type TelemetryRingBuffer struct {
	mu          sync.RWMutex
	buf         []TelemetrySample
	cap         int
	head        int // index of next write
	count       int
	nowFn       func() time.Time
	netemGetter func() kcp2k.NetEmSnapshot
	tickGetter  func() TickStats
}

// NewTelemetryRingBuffer creates a ring buffer with the given capacity.
// If cap <= 0, it defaults to 2000 samples.
func NewTelemetryRingBuffer(cap int) *TelemetryRingBuffer {
	if cap <= 0 {
		cap = defaultTelemetryCapacity
	}
	return &TelemetryRingBuffer{
		buf:   make([]TelemetrySample, cap),
		cap:   cap,
		nowFn: func() time.Time { return time.Now().UTC() },
	}
}

// SetEnrichers configures optional live server getters used by Record to attach
// current NetEm configuration and tick latency metrics to each incoming sample.
func (b *TelemetryRingBuffer) SetEnrichers(netemFn func() kcp2k.NetEmSnapshot, tickFn func() TickStats) {
	b.mu.Lock()
	b.netemGetter = netemFn
	b.tickGetter = tickFn
	b.mu.Unlock()
}

func (b *TelemetryRingBuffer) setDefaultEnrichers(netemFn func() kcp2k.NetEmSnapshot, tickFn func() TickStats) {
	b.mu.Lock()
	if b.netemGetter == nil && netemFn != nil {
		b.netemGetter = netemFn
	}
	if b.tickGetter == nil && tickFn != nil {
		b.tickGetter = tickFn
	}
	b.mu.Unlock()
}

// Record appends one telemetry sample to the ring buffer, automatically attaching
// UTC timestamp, live NetEm config, and live TickStats when enrichers are configured.
// Returns the number of samples currently stored in the buffer.
func (b *TelemetryRingBuffer) Record(sample TelemetrySample) int {
	b.mu.RLock()
	nowFn := b.nowFn
	netemFn := b.netemGetter
	tickFn := b.tickGetter
	b.mu.RUnlock()

	if sample.TS.IsZero() {
		if nowFn != nil {
			sample.TS = nowFn().UTC()
		} else {
			sample.TS = time.Now().UTC()
		}
	} else {
		sample.TS = sample.TS.UTC()
	}

	if netemFn != nil {
		snap := netemFn()
		sample.NetEmDelayMs = snap.DelayMs
		sample.NetEmJitterMs = snap.JitterMs
		sample.NetEmLossPercent = sanitizeFinite(snap.LossPercent)
	} else {
		sample.NetEmLossPercent = sanitizeFinite(sample.NetEmLossPercent)
	}

	if tickFn != nil {
		ts := tickFn()
		sample.TickAvgMs = sanitizeFinite(ts.AvgMs)
		sample.TickP99Ms = sanitizeFinite(ts.P99Ms)
	} else {
		sample.TickAvgMs = sanitizeFinite(sample.TickAvgMs)
		sample.TickP99Ms = sanitizeFinite(sample.TickP99Ms)
	}

	sample.SessionID = strings.TrimSpace(sample.SessionID)
	sample.FPS = sanitizeFinite(sample.FPS)
	sample.RTTMs = sanitizeFinite(sample.RTTMs)
	sample.AvgPosError = sanitizeFinite(sample.AvgPosError)
	sample.ReconciliationsPerSec = sanitizeFinite(sample.ReconciliationsPerSec)

	b.mu.Lock()
	b.buf[b.head] = sample
	b.head = (b.head + 1) % b.cap
	if b.count < b.cap {
		b.count++
	}
	n := b.count
	b.mu.Unlock()
	return n
}

// Query returns chronological samples (oldest -> newest, up to the most recent limit)
// optionally filtered by sessionID, along with PredictionOn / PredictionOff summary stats.
func (b *TelemetryRingBuffer) Query(sessionID string, limit int) TelemetryMetricsResponse {
	sessionID = strings.TrimSpace(sessionID)

	b.mu.RLock()
	if limit <= 0 {
		limit = defaultTelemetryQueryLimit
	}
	if limit > b.cap {
		limit = b.cap
	}

	matched := make([]TelemetrySample, 0, b.count)
	var onAcc, offAcc telemetryBucketAcc

	start := (b.head - b.count + b.cap) % b.cap
	for i := 0; i < b.count; i++ {
		s := b.buf[(start+i)%b.cap]
		if sessionID != "" && s.SessionID != sessionID {
			continue
		}
		matched = append(matched, s)
		if s.PredictionEnabled {
			onAcc.add(s)
		} else {
			offAcc.add(s)
		}
	}
	b.mu.RUnlock()

	total := len(matched)
	if len(matched) > limit {
		matched = append([]TelemetrySample(nil), matched[len(matched)-limit:]...)
	}

	return TelemetryMetricsResponse{
		TotalSamples: total,
		Summary: TelemetrySummary{
			PredictionOn:  onAcc.finalize(),
			PredictionOff: offAcc.finalize(),
		},
		Samples: matched,
	}
}

// Clear removes all buffered telemetry samples and returns the number cleared.
func (b *TelemetryRingBuffer) Clear() int {
	b.mu.Lock()
	cleared := b.count
	for i := range b.buf {
		b.buf[i] = TelemetrySample{}
	}
	b.head = 0
	b.count = 0
	b.mu.Unlock()
	return cleared
}

// Len returns the number of samples currently stored in the ring buffer.
func (b *TelemetryRingBuffer) Len() int {
	b.mu.RLock()
	n := b.count
	b.mu.RUnlock()
	return n
}

type telemetryBucketAcc struct {
	count      int
	sumPosErr  float64
	sumReconc  float64
	sumRTT     float64
	sumFPS     float64
}

func (a *telemetryBucketAcc) add(s TelemetrySample) {
	a.count++
	a.sumPosErr += s.AvgPosError
	a.sumReconc += s.ReconciliationsPerSec
	a.sumRTT += s.RTTMs
	a.sumFPS += s.FPS
}

func (a telemetryBucketAcc) finalize() TelemetryBucket {
	if a.count == 0 {
		return TelemetryBucket{}
	}
	denom := float64(a.count)
	return TelemetryBucket{
		Count:                    a.count,
		AvgPosError:              a.sumPosErr / denom,
		AvgReconciliationsPerSec: a.sumReconc / denom,
		AvgRTTMs:                 a.sumRTT / denom,
		AvgFPS:                   a.sumFPS / denom,
	}
}

func sanitizeFinite(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func writeTelemetryCSV(w http.ResponseWriter, samples []TelemetrySample) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="netem-telemetry.csv"`)
	w.WriteHeader(http.StatusOK)

	_, _ = w.Write(utf8BOM)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"ts",
		"session_id",
		"uid",
		"room_id",
		"netem_delay_ms",
		"netem_jitter_ms",
		"netem_loss_percent",
		"prediction_enabled",
		"interpolation_enabled",
		"fps",
		"rtt_ms",
		"avg_pos_error",
		"reconciliations_per_sec",
		"tick_avg_ms",
		"tick_p99_ms",
	})
	for _, s := range samples {
		_ = cw.Write([]string{
			s.TS.UTC().Format(time.RFC3339),
			s.SessionID,
			strconv.FormatUint(s.UID, 10),
			strconv.FormatUint(uint64(s.RoomID), 10),
			strconv.Itoa(s.NetEmDelayMs),
			strconv.Itoa(s.NetEmJitterMs),
			strconv.FormatFloat(s.NetEmLossPercent, 'f', -1, 64),
			strconv.FormatBool(s.PredictionEnabled),
			strconv.FormatBool(s.InterpolationEnabled),
			strconv.FormatFloat(s.FPS, 'f', -1, 64),
			strconv.FormatFloat(s.RTTMs, 'f', -1, 64),
			strconv.FormatFloat(s.AvgPosError, 'f', -1, 64),
			strconv.FormatFloat(s.ReconciliationsPerSec, 'f', -1, 64),
			strconv.FormatFloat(s.TickAvgMs, 'f', -1, 64),
			strconv.FormatFloat(s.TickP99Ms, 'f', -1, 64),
		})
	}
	cw.Flush()
}
