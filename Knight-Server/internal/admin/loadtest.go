package admin

import (
	"encoding/csv"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	loadTestRoomsMin          = 1
	loadTestRoomsMax          = 64
	loadTestPlayersPerRoomMin = 1
	loadTestPlayersPerRoomMax = 4
	loadTestDurationMinSec    = 5
	loadTestDurationMaxSec    = 300
)

type startLoadTestRequest struct {
	Rooms          int    `json:"rooms"`
	PlayersPerRoom int    `json:"players_per_room"`
	DurationSec    int    `json:"duration_sec"`
	Reason         string `json:"reason"`
}

type stopLoadTestRequest struct {
	Reason string `json:"reason"`
}

func (s *Server) handleGetLoadTestStatus(w http.ResponseWriter, r *http.Request) {
	if s.deps.LoadTest == nil {
		writeError(w, http.StatusServiceUnavailable, "loadtest not available")
		return
	}

	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "" {
		format = "json"
	}
	if format != "json" && format != "csv" {
		writeError(w, http.StatusBadRequest, "format must be json or csv")
		return
	}

	status := normalizeLoadTestStatus(s.deps.LoadTest.LoadTestStatus())
	if format == "csv" {
		writeLoadTestCSV(w, status.Points)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleStartLoadTest(w http.ResponseWriter, r *http.Request) {
	if s.deps.LoadTest == nil {
		writeError(w, http.StatusServiceUnavailable, "loadtest not available")
		return
	}

	var req startLoadTestRequest
	if !decodeJSON(w, r, &req, true) {
		return
	}
	if req.Rooms < loadTestRoomsMin || req.Rooms > loadTestRoomsMax {
		writeError(w, http.StatusBadRequest, "rooms must be between 1 and 64")
		return
	}
	if req.PlayersPerRoom < loadTestPlayersPerRoomMin || req.PlayersPerRoom > loadTestPlayersPerRoomMax {
		writeError(w, http.StatusBadRequest, "players_per_room must be between 1 and 4")
		return
	}
	if req.DurationSec < loadTestDurationMinSec || req.DurationSec > loadTestDurationMaxSec {
		writeError(w, http.StatusBadRequest, "duration_sec must be between 5 and 300")
		return
	}
	reason, valid := validateReason(req.Reason)
	if !valid {
		writeError(w, http.StatusBadRequest, "reason is required and must be at most 255 characters")
		return
	}

	cfg := LoadTestConfig{
		Rooms:          req.Rooms,
		PlayersPerRoom: req.PlayersPerRoom,
		DurationSec:    req.DurationSec,
	}
	status, err := s.deps.LoadTest.StartLoadTest(cfg)
	if err != nil {
		switch {
		case errors.Is(err, ErrConflict):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, ErrInvalidArgument):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			slog.Error("admin start loadtest failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}

	status = normalizeLoadTestStatus(status)
	if s.deps.Store != nil {
		auditErr := s.deps.Store.InsertAuditLog(r.Context(), AuditLogInput{
			Operator:   operatorFromContext(r.Context()),
			Action:     "loadtest_start",
			TargetType: "loadtest",
			TargetID:   "virtual_rooms",
			BeforeJSON: nil,
			AfterJSON:  mustMarshalRaw(cfg),
			Reason:     reason,
			RemoteIP:   clientIP(r),
		})
		if auditErr != nil {
			slog.Error("admin loadtest start audit log failed", "err", auditErr)
		}
	}

	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleStopLoadTest(w http.ResponseWriter, r *http.Request) {
	if s.deps.LoadTest == nil {
		writeError(w, http.StatusServiceUnavailable, "loadtest not available")
		return
	}

	var req stopLoadTestRequest
	if !decodeJSON(w, r, &req, true) {
		return
	}
	reason, valid := validateReason(req.Reason)
	if !valid {
		writeError(w, http.StatusBadRequest, "reason is required and must be at most 255 characters")
		return
	}

	before := normalizeLoadTestStatus(s.deps.LoadTest.LoadTestStatus())
	after := normalizeLoadTestStatus(s.deps.LoadTest.StopLoadTest())

	if s.deps.Store != nil {
		auditErr := s.deps.Store.InsertAuditLog(r.Context(), AuditLogInput{
			Operator:   operatorFromContext(r.Context()),
			Action:     "loadtest_stop",
			TargetType: "loadtest",
			TargetID:   "virtual_rooms",
			BeforeJSON: mustMarshalRaw(map[string]any{
				"running":      before.Running,
				"active_rooms": before.ActiveRooms,
				"elapsed_sec":  before.ElapsedSec,
			}),
			AfterJSON: mustMarshalRaw(map[string]any{
				"running":      after.Running,
				"active_rooms": after.ActiveRooms,
				"elapsed_sec":  after.ElapsedSec,
				"points":       len(after.Points),
			}),
			Reason:   reason,
			RemoteIP: clientIP(r),
		})
		if auditErr != nil {
			slog.Error("admin loadtest stop audit log failed", "err", auditErr)
		}
	}

	writeJSON(w, http.StatusOK, after)
}

func normalizeLoadTestStatus(st LoadTestStatus) LoadTestStatus {
	if st.Points == nil {
		st.Points = []LoadTestPoint{}
	}
	return st
}

func writeLoadTestCSV(w http.ResponseWriter, points []LoadTestPoint) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="loadtest-metrics.csv"`)
	w.WriteHeader(http.StatusOK)

	_, _ = w.Write(utf8BOM)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"ts",
		"elapsed_sec",
		"active_rooms",
		"total_entities",
		"tick_avg_ms",
		"tick_p95_ms",
		"tick_p99_ms",
		"tick_max_ms",
		"overrun_total",
		"goroutines",
	})
	for _, pt := range points {
		_ = cw.Write([]string{
			pt.TS.UTC().Format(time.RFC3339),
			strconv.Itoa(pt.ElapsedSec),
			strconv.Itoa(pt.ActiveRooms),
			strconv.Itoa(pt.TotalEntities),
			strconv.FormatFloat(sanitizeFinite(pt.TickAvgMs), 'f', -1, 64),
			strconv.FormatFloat(sanitizeFinite(pt.TickP95Ms), 'f', -1, 64),
			strconv.FormatFloat(sanitizeFinite(pt.TickP99Ms), 'f', -1, 64),
			strconv.FormatFloat(sanitizeFinite(pt.TickMaxMs), 'f', -1, 64),
			strconv.FormatUint(pt.OverrunTotal, 10),
			strconv.Itoa(pt.Goroutines),
		})
	}
	cw.Flush()
}
