package admin

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type roomsListResponse struct {
	Waiting []WaitingRoomSummary `json:"waiting"`
	Running []RunningRoomSummary `json:"running"`
}

type closeRoomRequest struct {
	Reason string `json:"reason"`
}

type closeRoomResponse struct {
	Closed bool   `json:"closed"`
	RoomID uint32 `json:"room_id"`
}

type paginatedMatchesResponse struct {
	Items    []MatchListItem `json:"items"`
	Total    int64           `json:"total"`
	Page     int             `json:"page"`
	PageSize int             `json:"page_size"`
}

func (s *Server) handleListRooms(w http.ResponseWriter, _ *http.Request) {
	resp := roomsListResponse{
		Waiting: []WaitingRoomSummary{},
		Running: []RunningRoomSummary{},
	}
	if s.deps.Rooms != nil {
		if waiting := s.deps.Rooms.WaitingRooms(); waiting != nil {
			for i := range waiting {
				if waiting[i].Members == nil {
					waiting[i].Members = []WaitingRoomMember{}
				}
			}
			resp.Waiting = waiting
		}
		if running := s.deps.Rooms.RunningRooms(); running != nil {
			for i := range running {
				if running[i].Players == nil {
					running[i].Players = []BattleRoomPlayer{}
				}
			}
			resp.Running = running
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleCloseRoom(w http.ResponseWriter, r *http.Request) {
	if s.deps.Rooms == nil {
		writeError(w, http.StatusServiceUnavailable, "room controller not available")
		return
	}
	roomID, ok := parsePathUint32(r, "roomId")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid room_id")
		return
	}

	var req closeRoomRequest
	if !decodeJSON(w, r, &req, true) {
		return
	}
	reason, valid := validateReason(req.Reason)
	if !valid {
		writeError(w, http.StatusBadRequest, "reason is required and must be at most 255 characters")
		return
	}

	roomKind := ""
	if s.deps.Rooms.ForceCloseWaitingRoom(roomID) {
		roomKind = "waiting"
	} else if s.deps.Rooms.ForceCloseRunningRoom(roomID, reason) {
		roomKind = "running"
	} else {
		writeError(w, http.StatusNotFound, "room not found")
		return
	}

	if s.deps.Store != nil {
		auditErr := s.deps.Store.InsertAuditLog(r.Context(), AuditLogInput{
			Operator:   operatorFromContext(r.Context()),
			Action:     "force_close_room",
			TargetType: "room",
			TargetID:   strconv.FormatUint(uint64(roomID), 10),
			BeforeJSON: mustMarshalRaw(map[string]any{"room_id": roomID, "state": roomKind}),
			AfterJSON:  mustMarshalRaw(map[string]any{"room_id": roomID, "closed": true}),
			Reason:     reason,
			RemoteIP:   clientIP(r),
		})
		if auditErr != nil {
			slog.Error("admin close room audit log failed", "room_id", roomID, "err", auditErr)
		}
	}

	writeJSON(w, http.StatusOK, closeRoomResponse{
		Closed: true,
		RoomID: roomID,
	})
}

func (s *Server) handleListMatches(w http.ResponseWriter, r *http.Request) {
	if s.deps.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "store not available")
		return
	}
	page, pageSize, ok := parsePagination(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid page or page_size")
		return
	}

	q := r.URL.Query()
	filter := MatchListFilter{
		Page:     page,
		PageSize: pageSize,
	}

	if raw := strings.TrimSpace(q.Get("outcome")); raw != "" {
		switch strings.ToLower(raw) {
		case "1", "victory":
			v := uint32(1)
			filter.Outcome = &v
		case "2", "defeat":
			v := uint32(2)
			filter.Outcome = &v
		default:
			writeError(w, http.StatusBadRequest, "invalid outcome filter")
			return
		}
	}
	if raw := strings.TrimSpace(q.Get("boss_id")); raw != "" {
		v, err := strconv.ParseUint(raw, 10, 32)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid boss_id")
			return
		}
		u := uint32(v)
		filter.BossID = &u
	}
	if raw := strings.TrimSpace(q.Get("uid")); raw != "" {
		v, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || v == 0 {
			writeError(w, http.StatusBadRequest, "invalid uid")
			return
		}
		filter.UID = &v
	}
	if raw := strings.TrimSpace(q.Get("seed")); raw != "" {
		v, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid seed")
			return
		}
		filter.Seed = &v
	}
	if raw := strings.TrimSpace(q.Get("from")); raw != "" {
		t, err := parseQueryTime(raw, false)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid from timestamp")
			return
		}
		filter.From = &t
	}
	if raw := strings.TrimSpace(q.Get("to")); raw != "" {
		t, err := parseQueryTime(raw, true)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid to timestamp")
			return
		}
		filter.To = &t
	}

	items, total, err := s.deps.Store.ListMatches(r.Context(), filter)
	if err != nil {
		slog.Error("admin list matches failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if items == nil {
		items = []MatchListItem{}
	}
	for i := range items {
		if items[i].BossName == "" && items[i].BossID != 0 {
			items[i].BossName = enemyDisplayName(items[i].BossID)
		}
	}

	writeJSON(w, http.StatusOK, paginatedMatchesResponse{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

func (s *Server) handleGetMatch(w http.ResponseWriter, r *http.Request) {
	if s.deps.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "store not available")
		return
	}
	matchID, ok := parsePathUint64(r, "matchId")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid match_id")
		return
	}

	detail, err := s.deps.Store.GetMatchDetail(r.Context(), matchID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			writeError(w, http.StatusNotFound, "match not found")
			return
		}
		slog.Error("admin get match detail failed", "match_id", matchID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	if detail.Match.BossName == "" && detail.Match.BossID != 0 {
		detail.Match.BossName = enemyDisplayName(detail.Match.BossID)
	}
	if detail.Players == nil {
		detail.Players = []MatchPlayerDetail{}
	}
	weaponNames := weaponNameMap()
	for i := range detail.Players {
		p := &detail.Players[i]
		if p.Nickname == "" {
			p.Nickname = p.Username
		}
		if p.Username == "" {
			p.Username = p.Nickname
		}
		if p.CharacterName == "" {
			p.CharacterName = characterDisplayName(p.CharacterID)
		}
		if p.WeaponName == "" {
			if name, ok := weaponNames[p.WeaponID]; ok {
				p.WeaponName = name
			}
		}
	}

	writeJSON(w, http.StatusOK, detail)
}

func parseQueryTime(raw string, endOfDay bool) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		if endOfDay {
			return t.UTC().Add(24*time.Hour - time.Millisecond), nil
		}
		return t.UTC(), nil
	}
	return time.Time{}, errors.New("unsupported time format")
}
