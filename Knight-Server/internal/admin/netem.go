package admin

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"knight-server/internal/kcp2k"
)

type netEmConfigPayload struct {
	DelayMs     int                  `json:"delay_ms"`
	JitterMs    int                  `json:"jitter_ms"`
	LossPercent float64              `json:"loss_percent"`
	Direction   kcp2k.NetEmDirection `json:"direction"`
}

type netEmStatsPayload struct {
	TotalPackets    uint64 `json:"total_packets"`
	DroppedLoss     uint64 `json:"dropped_loss"`
	DroppedOverflow uint64 `json:"dropped_overflow"`
	QueueDepth      int    `json:"queue_depth"`
}

type netEmResponse struct {
	Config  netEmConfigPayload `json:"config"`
	Enabled bool               `json:"enabled"`
	Stats   netEmStatsPayload  `json:"stats"`
}

type setNetEmRequest struct {
	DelayMs     int                  `json:"delay_ms"`
	JitterMs    int                  `json:"jitter_ms"`
	LossPercent float64              `json:"loss_percent"`
	Direction   kcp2k.NetEmDirection `json:"direction"`
	Reason      string               `json:"reason"`
	ResetStats  bool                 `json:"reset_stats"`
}

func (s *Server) handleGetNetEm(w http.ResponseWriter, _ *http.Request) {
	if s.deps.NetEm == nil {
		writeError(w, http.StatusServiceUnavailable, "netem not available")
		return
	}
	writeJSON(w, http.StatusOK, toNetEmResponse(s.deps.NetEm.Snapshot()))
}

func (s *Server) handleSetNetEm(w http.ResponseWriter, r *http.Request) {
	if s.deps.NetEm == nil {
		writeError(w, http.StatusServiceUnavailable, "netem not available")
		return
	}

	var req setNetEmRequest
	if !decodeJSON(w, r, &req, true) {
		return
	}

	cfg := kcp2k.NetEmConfig{
		DelayMs:     req.DelayMs,
		JitterMs:    req.JitterMs,
		LossPercent: req.LossPercent,
		Direction:   req.Direction,
	}
	if err := cfg.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	reason := strings.TrimSpace(req.Reason)
	if len([]rune(reason)) > maxReasonRunes {
		writeError(w, http.StatusBadRequest, "reason must be at most 255 characters")
		return
	}
	if reason == "" {
		if cfg.Enabled() {
			reason = "netem_update"
		} else {
			reason = "netem_reset"
		}
	}

	before := toNetEmResponse(s.deps.NetEm.Snapshot()).Config
	if err := s.deps.NetEm.SetConfig(cfg); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ResetStats {
		s.deps.NetEm.ResetStats()
	}

	afterResp := toNetEmResponse(s.deps.NetEm.Snapshot())
	if s.deps.Store != nil {
		auditErr := s.deps.Store.InsertAuditLog(r.Context(), AuditLogInput{
			Operator:   operatorFromContext(r.Context()),
			Action:     "netem_set",
			TargetType: "netem",
			TargetID:   "global",
			BeforeJSON: mustMarshalRaw(before),
			AfterJSON:  mustMarshalRaw(afterResp.Config),
			Reason:     reason,
			RemoteIP:   clientIP(r),
		})
		if auditErr != nil {
			slog.Error("admin netem audit log failed", "err", auditErr)
		}
	}

	writeJSON(w, http.StatusOK, afterResp)
}

func (s *Server) handleGetNetEmMetrics(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	format := strings.ToLower(strings.TrimSpace(q.Get("format")))
	if format == "" {
		format = "json"
	}
	if format != "json" && format != "csv" {
		writeError(w, http.StatusBadRequest, "format must be json or csv")
		return
	}

	limit := defaultTelemetryQueryLimit
	if format == "csv" {
		limit = maxTelemetryQueryLimit
	}
	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		v, err := strconv.Atoi(rawLimit)
		if err != nil || v < 1 || v > maxTelemetryQueryLimit {
			writeError(w, http.StatusBadRequest, "limit must be between 1 and 2000")
			return
		}
		limit = v
	}

	sessionID := strings.TrimSpace(q.Get("session_id"))
	resp := s.telemetry.Query(sessionID, limit)
	resp.DebugAPIEnabled = s.cfg.DebugAPIEnabled

	if format == "csv" {
		writeTelemetryCSV(w, resp.Samples)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

type clearNetEmMetricsRequest struct {
	Reason string `json:"reason"`
}

func (s *Server) handleClearNetEmMetrics(w http.ResponseWriter, r *http.Request) {
	reason, ok := parseRequiredReason(w, r)
	if !ok {
		return
	}

	cleared := s.telemetry.Clear()
	if s.deps.Store != nil {
		auditErr := s.deps.Store.InsertAuditLog(r.Context(), AuditLogInput{
			Operator:   operatorFromContext(r.Context()),
			Action:     "clear_netem_metrics",
			TargetType: "netem",
			TargetID:   "metrics",
			BeforeJSON: mustMarshalRaw(map[string]any{"total_samples": cleared}),
			AfterJSON:  mustMarshalRaw(map[string]any{"total_samples": 0}),
			Reason:     reason,
			RemoteIP:   clientIP(r),
		})
		if auditErr != nil {
			slog.Error("admin clear netem metrics audit log failed", "err", auditErr)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"cleared": cleared,
	})
}

func parseRequiredReason(w http.ResponseWriter, r *http.Request) (string, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get("reason"))
	if raw == "" && r.Body != nil {
		r.Body = http.MaxBytesReader(w, r.Body, maxAdminBodyBytes)
		var req clearNetEmMetricsRequest
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "invalid JSON body")
			return "", false
		}
		if err := dec.Decode(&struct{}{}); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "unexpected trailing data in JSON body")
			return "", false
		}
		raw = req.Reason
	}
	reason, valid := validateReason(raw)
	if !valid {
		writeError(w, http.StatusBadRequest, "reason is required and must be at most 255 characters")
		return "", false
	}
	return reason, true
}

func toNetEmResponse(snap kcp2k.NetEmSnapshot) netEmResponse {
	dir := snap.Direction
	if dir == "" {
		dir = kcp2k.NetEmDirectionBoth
	}
	return netEmResponse{
		Config: netEmConfigPayload{
			DelayMs:     snap.DelayMs,
			JitterMs:    snap.JitterMs,
			LossPercent: snap.LossPercent,
			Direction:   dir,
		},
		Enabled: snap.Enabled,
		Stats: netEmStatsPayload{
			TotalPackets:    snap.Stats.TotalPackets,
			DroppedLoss:     snap.Stats.DroppedPackets,
			DroppedOverflow: snap.Stats.OverflowDroppedPackets,
			QueueDepth:      snap.Stats.QueuedPackets,
		},
	}
}
