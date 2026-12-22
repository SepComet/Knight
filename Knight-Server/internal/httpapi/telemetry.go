package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
)

const (
	maxTelemetrySessionIDLen = 64
	maxTelemetryFPS          = 1000.0
	maxTelemetryRTTMs        = 60000.0
	maxTelemetryPosError     = 1000.0
	maxTelemetryReconcileHz  = 1000.0
)

// ClientTelemetrySample 客户端弱网同步遥测单条样本（POST /api/v1/debug/client-metrics）。
// UID 按雪花 ID 约定序列化为字符串；HTTP 解析层同时兼容字符串或无符号整数形式。
type ClientTelemetrySample struct {
	SessionID             string  `json:"session_id"`
	UID                   uint64  `json:"uid,string"`
	RoomID                uint32  `json:"room_id"`
	FPS                   float64 `json:"fps"`
	RTTMs                 float64 `json:"rtt_ms"`
	AvgPosError           float64 `json:"avg_pos_error"`
	ReconciliationsPerSec float64 `json:"reconciliations_per_sec"`
	PredictionEnabled     bool    `json:"prediction_enabled"`
	InterpolationEnabled  bool    `json:"interpolation_enabled"`
}

// TelemetryIngestor 客户端遥测样本消费接口（由 internal/admin 环形缓冲实现并注入）。
type TelemetryIngestor interface {
	RecordClientTelemetry(sample ClientTelemetrySample) int
}

// flexUint64 允许 JSON 中以字符串（"12345" / ""）或非负整数（12345）传入 uint64。
type flexUint64 uint64

func (u *flexUint64) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" || trimmed == `""` {
		*u = 0
		return nil
	}
	if len(trimmed) >= 2 && trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		s = strings.TrimSpace(s)
		if s == "" {
			*u = 0
			return nil
		}
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid uid: %w", err)
		}
		*u = flexUint64(v)
		return nil
	}
	v, err := strconv.ParseUint(trimmed, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid uid: %w", err)
	}
	*u = flexUint64(v)
	return nil
}

type clientTelemetryReq struct {
	SessionID             string     `json:"session_id"`
	UID                   flexUint64 `json:"uid"`
	RoomID                uint32     `json:"room_id"`
	FPS                   float64    `json:"fps"`
	RTTMs                 float64    `json:"rtt_ms"`
	AvgPosError           float64    `json:"avg_pos_error"`
	ReconciliationsPerSec float64    `json:"reconciliations_per_sec"`
	PredictionEnabled     bool       `json:"prediction_enabled"`
	InterpolationEnabled  bool       `json:"interpolation_enabled"`
}

type clientTelemetryResp struct {
	OK          bool `json:"ok"`
	SampleCount int  `json:"sample_count"`
}

// ValidateClientTelemetrySample 校验客户端遥测样本字段范围与有限性。
func ValidateClientTelemetrySample(sample ClientTelemetrySample) error {
	if len(sample.SessionID) > maxTelemetrySessionIDLen {
		return errors.New("session_id exceeds 64 chars")
	}
	if err := validateFiniteRange("fps", sample.FPS, 0, maxTelemetryFPS); err != nil {
		return err
	}
	if err := validateFiniteRange("rtt_ms", sample.RTTMs, 0, maxTelemetryRTTMs); err != nil {
		return err
	}
	if err := validateFiniteRange("avg_pos_error", sample.AvgPosError, 0, maxTelemetryPosError); err != nil {
		return err
	}
	if err := validateFiniteRange("reconciliations_per_sec", sample.ReconciliationsPerSec, 0, maxTelemetryReconcileHz); err != nil {
		return err
	}
	return nil
}

func validateFiniteRange(field string, v, minVal, maxVal float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("%s must be finite", field)
	}
	if v < minVal || v > maxVal {
		return fmt.Errorf("%s must be between %.0f and %.0f", field, minVal, maxVal)
	}
	return nil
}

// guardTelemetry 客户端遥测调试路由前置：未启用调试开关返回 403，未装配 TelemetryIngestor 返回 503。
func (s *Server) guardTelemetry(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.debugEnabled {
			writeError(w, http.StatusForbidden, "debug api disabled")
			return
		}
		if s.telemetry == nil {
			writeError(w, http.StatusServiceUnavailable, "telemetry ingestor not available")
			return
		}
		next(w, r)
	}
}

// handleClientTelemetry POST /api/v1/debug/client-metrics → 200 {"ok":true,"sample_count":n} / 400
func (s *Server) handleClientTelemetry(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	var req clientTelemetryReq
	if err := dec.Decode(&req); err != nil {
		slog.Warn("invalid client telemetry request body", "err", err)
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}

	sample := ClientTelemetrySample{
		SessionID:             strings.TrimSpace(req.SessionID),
		UID:                   uint64(req.UID),
		RoomID:                req.RoomID,
		FPS:                   req.FPS,
		RTTMs:                 req.RTTMs,
		AvgPosError:           req.AvgPosError,
		ReconciliationsPerSec: req.ReconciliationsPerSec,
		PredictionEnabled:     req.PredictionEnabled,
		InterpolationEnabled:  req.InterpolationEnabled,
	}
	if err := ValidateClientTelemetrySample(sample); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	count := s.telemetry.RecordClientTelemetry(sample)
	writeJSON(w, http.StatusOK, clientTelemetryResp{
		OK:          true,
		SampleCount: count,
	})
}
