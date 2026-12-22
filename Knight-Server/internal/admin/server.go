package admin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"knight-server/internal/kcp2k"
)

const (
	maxAdminBodyBytes = 64 << 10 // 64 KiB
	defaultPage       = 1
	defaultPageSize   = 20
	maxPageSize       = 100
	maxReasonRunes    = 255
)

// Config controls the admin server authentication, flags, and runtime defaults.
type Config struct {
	Username           string
	Password           string
	TokenTTL           time.Duration
	DevDesignSync      bool
	DebugAPIEnabled    bool
	PulseInterval      time.Duration
	SpectateInterval   time.Duration
	BaseMinPlayers     int
	BaseCoinMultiplier float64
}

// DefaultConfig returns sensible defaults aligned with Knight M5.
func DefaultConfig() Config {
	return Config{
		Username:           "admin",
		Password:           "knight-admin",
		TokenTTL:           12 * time.Hour,
		DevDesignSync:      false,
		DebugAPIEnabled:    false,
		PulseInterval:      time.Second,
		SpectateInterval:   160 * time.Millisecond,
		BaseMinPlayers:     2,
		BaseCoinMultiplier: 1.0,
	}
}

// Server serves the /api/admin/* REST and SSE endpoints.
type Server struct {
	cfg       Config
	deps      Deps
	tokens    *AdminTokenStore
	telemetry *TelemetryRingBuffer

	configMu      sync.Mutex
	configVersion atomic.Uint64

	// SSE lifecycle & fan-out hub
	sseMu            sync.Mutex
	sseClients       map[chan LiveEvent]struct{}
	spectatorStreams atomic.Int64
	eventUnsub       func()
	done             chan struct{}
	closeOnce        sync.Once
}

// NewServer constructs an admin Server with its own isolated AdminTokenStore.
// Call Close() during server shutdown to cleanly terminate active SSE streams
// and unsubscribe from the event bus.
func NewServer(cfg Config, deps Deps) *Server {
	if cfg.Username == "" {
		cfg.Username = "admin"
	}
	if cfg.TokenTTL <= 0 {
		cfg.TokenTTL = 12 * time.Hour
	}
	if cfg.PulseInterval <= 0 {
		cfg.PulseInterval = time.Second
	}
	if cfg.SpectateInterval <= 0 {
		cfg.SpectateInterval = 160 * time.Millisecond
	}
	if cfg.BaseMinPlayers < 1 || cfg.BaseMinPlayers > 4 {
		cfg.BaseMinPlayers = 2
	}
	if cfg.BaseCoinMultiplier < 0.1 || cfg.BaseCoinMultiplier > 10.0 {
		cfg.BaseCoinMultiplier = 1.0
	}

	telemetryBuf := deps.Telemetry
	if telemetryBuf == nil {
		telemetryBuf = NewTelemetryRingBuffer(defaultTelemetryCapacity)
	}
	var netemFn func() kcp2k.NetEmSnapshot
	if deps.NetEm != nil {
		netemFn = deps.NetEm.Snapshot
	}
	var tickFn func() TickStats
	if deps.Runtime != nil {
		tickFn = deps.Runtime.TickStats
	}
	telemetryBuf.setDefaultEnrichers(netemFn, tickFn)

	s := &Server{
		cfg:        cfg,
		deps:       deps,
		tokens:     NewAdminTokenStore(cfg.TokenTTL),
		telemetry:  telemetryBuf,
		sseClients: make(map[chan LiveEvent]struct{}),
		done:       make(chan struct{}),
	}
	s.configVersion.Store(1)

	if deps.Events != nil {
		s.eventUnsub = deps.Events.Subscribe(s.broadcastEvent)
	}
	return s
}

// TokenStore exposes the admin token pool for tests or diagnostics.
func (s *Server) TokenStore() *AdminTokenStore {
	return s.tokens
}

// Telemetry exposes the in-memory client telemetry ring buffer.
func (s *Server) Telemetry() *TelemetryRingBuffer {
	return s.telemetry
}

// RecordClientTelemetry records a client synchronization telemetry sample into
// the server's ring buffer, automatically attaching UTC timestamp, live NetEm
// config, and live tick latency stats. Returns the current buffered sample count.
func (s *Server) RecordClientTelemetry(sample TelemetrySample) int {
	return s.telemetry.Record(sample)
}

// Close shuts down all active SSE streams and unsubscribes from event sources (idempotent).
func (s *Server) Close() {
	s.closeOnce.Do(func() {
		if s.eventUnsub != nil {
			s.eventUnsub()
		}
		close(s.done)
	})
}

// Handler builds and returns the complete /api/admin/* HTTP router with middleware.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Auth
	mux.HandleFunc("POST /api/admin/login", s.handleLogin)
	mux.HandleFunc("POST /api/admin/logout", s.requireAuth(s.handleLogout))
	mux.HandleFunc("GET /api/admin/me", s.requireAuth(s.handleMe))

	// SSE real-time streams (support Bearer header OR ?token= query param)
	mux.HandleFunc("GET /api/admin/stream/events", s.requireAuthWithQuery(s.handleStreamEvents, true))
	mux.HandleFunc("GET /api/admin/stream/rooms/{roomId}", s.requireAuthWithQuery(s.handleStreamRoom, true))

	// Dashboard
	mux.HandleFunc("GET /api/admin/dashboard/overview", s.requireAuth(s.handleDashboardOverview))
	mux.HandleFunc("GET /api/admin/dashboard/balance", s.requireAuth(s.handleDashboardBalance))

	// Players
	mux.HandleFunc("GET /api/admin/players", s.requireAuth(s.handleListPlayers))
	mux.HandleFunc("GET /api/admin/players/{uid}", s.requireAuth(s.handleGetPlayer))
	mux.HandleFunc("POST /api/admin/players/{uid}/coins", s.requireAuth(s.handleAdjustCoins))
	mux.HandleFunc("POST /api/admin/players/{uid}/characters", s.requireAuth(s.handleSetCharacter))
	mux.HandleFunc("POST /api/admin/players/{uid}/ban", s.requireAuth(s.handleBanPlayer))

	// Rooms, GM Director & Matches
	mux.HandleFunc("GET /api/admin/rooms", s.requireAuth(s.handleListRooms))
	mux.HandleFunc("POST /api/admin/rooms/{roomId}/close", s.requireAuth(s.handleCloseRoom))
	mux.HandleFunc("POST /api/admin/rooms/{roomId}/gm", s.requireAuth(s.handleRoomGM))
	mux.HandleFunc("GET /api/admin/matches", s.requireAuth(s.handleListMatches))
	mux.HandleFunc("GET /api/admin/matches/{matchId}", s.requireAuth(s.handleGetMatch))

	// Seed Topology Lab (P1)
	mux.HandleFunc("POST /api/admin/seed/inspect", s.requireAuth(s.handleSeedInspect))
	mux.HandleFunc("POST /api/admin/seed/benchmark", s.requireAuth(s.handleSeedBenchmark))

	// NetEm & Client Telemetry (P0 + P2)
	mux.HandleFunc("GET /api/admin/netem", s.requireAuth(s.handleGetNetEm))
	mux.HandleFunc("POST /api/admin/netem", s.requireAuth(s.handleSetNetEm))
	mux.HandleFunc("GET /api/admin/netem/metrics", s.requireAuth(s.handleGetNetEmMetrics))
	mux.HandleFunc("DELETE /api/admin/netem/metrics", s.requireAuth(s.handleClearNetEmMetrics))

	// Runtime & 5-Scope Config Hot-Reload (P0 + P1)
	mux.HandleFunc("GET /api/admin/config", s.requireAuth(s.handleGetConfig))
	mux.HandleFunc("DELETE /api/admin/config", s.requireAuth(s.handleDeleteAllConfig))
	mux.HandleFunc("GET /api/admin/config/export-patch", s.requireAuth(s.handleExportConfigPatch))
	mux.HandleFunc("PUT /api/admin/config/{scope}/{key}", s.requireAuth(s.handlePutConfig))
	mux.HandleFunc("DELETE /api/admin/config/{scope}/{key}", s.requireAuth(s.handleDeleteConfig))
	mux.HandleFunc("POST /api/admin/config/sync-excel", s.requireAuth(s.handleSyncExcelGuard))

	// Audit Logs & Virtual Room Load Tester (P0 + P2)
	mux.HandleFunc("GET /api/admin/audit-logs", s.requireAuth(s.handleListAuditLogs))
	mux.HandleFunc("GET /api/admin/loadtest/status", s.requireAuth(s.handleGetLoadTestStatus))
	mux.HandleFunc("POST /api/admin/loadtest/start", s.requireAuth(s.handleStartLoadTest))
	mux.HandleFunc("POST /api/admin/loadtest/stop", s.requireAuth(s.handleStopLoadTest))

	// JSON 404 fallback for unknown /api/admin/* paths (still auth-protected)
	mux.HandleFunc("/api/admin/", s.requireAuth(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not found")
	}))

	return s.logRequests(mux)
}

func (s *Server) currentConfigVersion() uint64 {
	return s.configVersion.Load()
}

func (s *Server) syncConfigVersion(ver uint64) uint64 {
	for {
		cur := s.configVersion.Load()
		if ver <= cur {
			return cur
		}
		if s.configVersion.CompareAndSwap(cur, ver) {
			return ver
		}
	}
}

func (s *Server) bumpConfigVersion(minVersion uint64) uint64 {
	for {
		cur := s.configVersion.Load()
		next := cur + 1
		if minVersion > next {
			next = minVersion
		}
		if s.configVersion.CompareAndSwap(cur, next) {
			return next
		}
	}
}

// ---------------------------------------------------------------- Middleware & Helpers

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("admin http handler panic",
					"method", r.Method, "path", r.URL.Path, "panic", rec,
					"stack", string(debug.Stack()))
				if !sw.wroteHeader {
					writeError(sw, http.StatusInternalServerError, "internal error")
				}
			}
			level := slog.LevelInfo
			switch {
			case sw.status >= 500:
				level = slog.LevelError
			case sw.status >= 400:
				level = slog.LevelWarn
			}
			slog.Log(context.Background(), level, "admin http request",
				"method", r.Method, "path", r.URL.Path, "status", sw.status,
				"duration_ms", time.Since(start).Milliseconds(), "remote", r.RemoteAddr)
		}()
		next.ServeHTTP(sw, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.status = code
		w.wroteHeader = true
		w.ResponseWriter.WriteHeader(code)
	}
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.wroteHeader = true
	}
	return w.ResponseWriter.Write(b)
}

// Flush delegates to the underlying Flusher so SSE streaming works through middleware.
func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap supports http.NewResponseController.
func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any, disallowUnknown bool) bool {
	if r.Body == nil {
		writeError(w, http.StatusBadRequest, "empty request body")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxAdminBodyBytes)
	dec := json.NewDecoder(r.Body)
	if disallowUnknown {
		dec.DisallowUnknownFields()
	}
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "unexpected trailing data in JSON body")
		return false
	}
	return true
}

func validateReason(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	if len([]rune(trimmed)) > maxReasonRunes {
		return "", false
	}
	return trimmed, true
}

func parsePagination(r *http.Request) (page, pageSize int, ok bool) {
	page = defaultPage
	pageSize = defaultPageSize
	q := r.URL.Query()
	if raw := strings.TrimSpace(q.Get("page")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			return 0, 0, false
		}
		page = v
	}
	if raw := strings.TrimSpace(q.Get("page_size")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > maxPageSize {
			return 0, 0, false
		}
		pageSize = v
	}
	return page, pageSize, true
}

func parsePathUint64(r *http.Request, name string) (uint64, bool) {
	v, err := strconv.ParseUint(strings.TrimSpace(r.PathValue(name)), 10, 64)
	if err != nil || v == 0 {
		return 0, false
	}
	return v, true
}

func parsePathUint32(r *http.Request, name string) (uint32, bool) {
	v, err := strconv.ParseUint(strings.TrimSpace(r.PathValue(name)), 10, 32)
	if err != nil || v == 0 {
		return 0, false
	}
	return uint32(v), true
}

func clientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		if first, _, ok := strings.Cut(xff, ","); ok {
			return strings.TrimSpace(first)
		}
		return xff
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func mustMarshalRaw(v any) json.RawMessage {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return json.RawMessage(b)
}

func normalizeJSONRaw(raw json.RawMessage) json.RawMessage {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	if !json.Valid([]byte(trimmed)) {
		return mustMarshalRaw(trimmed)
	}
	return json.RawMessage(trimmed)
}
