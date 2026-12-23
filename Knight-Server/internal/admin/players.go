package admin

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"knight-server/internal/world"
)

type paginatedUsersResponse struct {
	Items    []AdminUserItem `json:"items"`
	Total    int64           `json:"total"`
	Page     int             `json:"page"`
	PageSize int             `json:"page_size"`
}

type adjustCoinsRequest struct {
	Delta  int64  `json:"delta"`
	Reason string `json:"reason"`
}

type adjustCoinsResponse struct {
	UID          uint64 `json:"uid,string"`
	BalanceAfter uint64 `json:"balance_after"`
}

type setCharacterRequest struct {
	CharacterID uint32 `json:"character_id"`
	Level       uint32 `json:"level"`
	Reason      string `json:"reason"`
}

type setCharacterResponse struct {
	UID         uint64 `json:"uid,string"`
	CharacterID uint32 `json:"character_id"`
	Level       uint32 `json:"level"`
}

type banPlayerRequest struct {
	Banned      bool   `json:"banned"`
	DurationSec int64  `json:"duration_sec"`
	Reason      string `json:"reason"`
}

type banPlayerResponse struct {
	UID         uint64     `json:"uid,string"`
	Status      uint8      `json:"status"`
	BanReason   string     `json:"ban_reason"`
	BannedUntil *time.Time `json:"banned_until"`
	Kicked      bool       `json:"kicked"`
}

var allowedPlayerSorts = map[string]struct{}{
	"":                {},
	"created_at":      {},
	"created_at_asc":  {},
	"created_at_desc": {},
	"coins":           {},
	"coins_asc":       {},
	"coins_desc":      {},
	"total_matches":   {},
	"matches":         {},
	"matches_asc":     {},
	"matches_desc":    {},
	"wins":            {},
	"wins_desc":       {},
	"last_login_at":   {},
	"uid":             {},
	"-created_at":     {},
	"-coins":          {},
	"-total_matches":  {},
	"-last_login_at":  {},
}

func (s *Server) handleListPlayers(w http.ResponseWriter, r *http.Request) {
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
	filter := UserListFilter{
		Query:    strings.TrimSpace(q.Get("q")),
		Sort:     strings.TrimSpace(q.Get("sort")),
		Page:     page,
		PageSize: pageSize,
	}
	if _, validSort := allowedPlayerSorts[filter.Sort]; !validSort {
		writeError(w, http.StatusBadRequest, "invalid sort field")
		return
	}

	if rawStatus := strings.TrimSpace(strings.ToLower(q.Get("status"))); rawStatus != "" && rawStatus != "all" {
		switch rawStatus {
		case "0", "normal", "active":
			v := uint8(0)
			filter.Status = &v
		case "1", "banned":
			v := uint8(1)
			filter.Status = &v
		default:
			writeError(w, http.StatusBadRequest, "invalid status filter")
			return
		}
	}

	if rawOnline := strings.TrimSpace(strings.ToLower(q.Get("online_only"))); rawOnline != "" {
		switch rawOnline {
		case "true", "1":
			filter.OnlineOnly = true
		case "false", "0":
			filter.OnlineOnly = false
		default:
			writeError(w, http.StatusBadRequest, "invalid online_only filter")
			return
		}
	}

	onlineSet, onlineUIDs := s.onlineUIDSnapshot()
	if filter.OnlineOnly {
		if len(onlineUIDs) == 0 {
			writeJSON(w, http.StatusOK, paginatedUsersResponse{
				Items:    []AdminUserItem{},
				Total:    0,
				Page:     page,
				PageSize: pageSize,
			})
			return
		}
		filter.OnlineUIDs = onlineUIDs
	}

	items, total, err := s.deps.Store.ListUsers(r.Context(), filter)
	if err != nil {
		slog.Error("admin list players failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if items == nil {
		items = []AdminUserItem{}
	}
	for i := range items {
		normalizeUserItem(&items[i], onlineSet)
	}

	writeJSON(w, http.StatusOK, paginatedUsersResponse{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

func (s *Server) handleGetPlayer(w http.ResponseWriter, r *http.Request) {
	if s.deps.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "store not available")
		return
	}
	uid, ok := parsePathUint64(r, "uid")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid uid")
		return
	}

	detail, err := s.deps.Store.GetUserDetail(r.Context(), uid)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			writeError(w, http.StatusNotFound, "player not found")
			return
		}
		slog.Error("admin get player detail failed", "uid", uid, "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	onlineSet, _ := s.onlineUIDSnapshot()
	normalizeUserItem(&detail.Player, onlineSet)
	if detail.Characters == nil {
		detail.Characters = []AdminCharacterDetail{}
	}
	if detail.Ledger == nil {
		detail.Ledger = []CoinLedgerEntry{}
	}
	if detail.RecentMatches == nil {
		detail.RecentMatches = []PlayerMatchSummary{}
	}

	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleAdjustCoins(w http.ResponseWriter, r *http.Request) {
	if s.deps.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "store not available")
		return
	}
	uid, ok := parsePathUint64(r, "uid")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid uid")
		return
	}

	var req adjustCoinsRequest
	if !decodeJSON(w, r, &req, true) {
		return
	}
	if req.Delta == 0 {
		writeError(w, http.StatusBadRequest, "delta must not be zero")
		return
	}
	reason, valid := validateReason(req.Reason)
	if !valid {
		writeError(w, http.StatusBadRequest, "reason is required and must be at most 255 characters")
		return
	}

	balanceAfter, err := s.deps.Store.AdjustCoinsTx(r.Context(), AdjustCoinsInput{
		UID:      uid,
		Delta:    req.Delta,
		Reason:   reason,
		Operator: operatorFromContext(r.Context()),
		RemoteIP: clientIP(r),
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			writeError(w, http.StatusNotFound, "player not found")
		case errors.Is(err, ErrInsufficientCoins):
			writeError(w, http.StatusConflict, "insufficient coins")
		case errors.Is(err, ErrInvalidArgument):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			slog.Error("admin adjust coins failed", "uid", uid, "delta", req.Delta, "err", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}

	writeJSON(w, http.StatusOK, adjustCoinsResponse{
		UID:          uid,
		BalanceAfter: balanceAfter,
	})
}

func (s *Server) handleSetCharacter(w http.ResponseWriter, r *http.Request) {
	if s.deps.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "store not available")
		return
	}
	uid, ok := parsePathUint64(r, "uid")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid uid")
		return
	}

	var req setCharacterRequest
	if !decodeJSON(w, r, &req, true) {
		return
	}
	if !world.IsValidCharacterID(req.CharacterID) {
		writeError(w, http.StatusBadRequest, "invalid character_id")
		return
	}
	maxLv := maxCharacterLevel()
	if req.Level < 1 || req.Level > maxLv {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("level must be in [1, %d]", maxLv))
		return
	}
	reason, valid := validateReason(req.Reason)
	if !valid {
		writeError(w, http.StatusBadRequest, "reason is required and must be at most 255 characters")
		return
	}

	err := s.deps.Store.SetCharacterTx(r.Context(), SetCharacterInput{
		UID:         uid,
		CharacterID: req.CharacterID,
		Level:       req.Level,
		Reason:      reason,
		Operator:    operatorFromContext(r.Context()),
		RemoteIP:    clientIP(r),
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			writeError(w, http.StatusNotFound, "player not found")
		case errors.Is(err, ErrInvalidArgument):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			slog.Error("admin set character failed", "uid", uid, "character_id", req.CharacterID, "level", req.Level, "err", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}

	if s.deps.Players != nil {
		s.deps.Players.InvalidateCharacterCache(uid)
	}

	writeJSON(w, http.StatusOK, setCharacterResponse{
		UID:         uid,
		CharacterID: req.CharacterID,
		Level:       req.Level,
	})
}

func (s *Server) handleBanPlayer(w http.ResponseWriter, r *http.Request) {
	if s.deps.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "store not available")
		return
	}
	uid, ok := parsePathUint64(r, "uid")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid uid")
		return
	}

	var req banPlayerRequest
	if !decodeJSON(w, r, &req, true) {
		return
	}
	if req.DurationSec < 0 {
		writeError(w, http.StatusBadRequest, "duration_sec must be >= 0")
		return
	}
	reason, valid := validateReason(req.Reason)
	if !valid {
		writeError(w, http.StatusBadRequest, "reason is required and must be at most 255 characters")
		return
	}

	var bannedUntil *time.Time
	if req.Banned && req.DurationSec > 0 {
		t := time.Now().UTC().Add(time.Duration(req.DurationSec) * time.Second)
		bannedUntil = &t
	}

	res, err := s.deps.Store.SetBanTx(r.Context(), SetBanInput{
		UID:         uid,
		Banned:      req.Banned,
		BannedUntil: bannedUntil,
		Reason:      reason,
		Operator:    operatorFromContext(r.Context()),
		RemoteIP:    clientIP(r),
	})
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			writeError(w, http.StatusNotFound, "player not found")
			return
		}
		slog.Error("admin ban player failed", "uid", uid, "banned", req.Banned, "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	kicked := false
	if req.Banned && s.deps.Players != nil {
		s.deps.Players.RevokePlayerTokens(uid)
		kicked = s.deps.Players.KickPlayer(uid, "account_banned")
	}

	writeJSON(w, http.StatusOK, banPlayerResponse{
		UID:         uid,
		Status:      res.Status,
		BanReason:   res.BanReason,
		BannedUntil: res.BannedUntil,
		Kicked:      kicked,
	})
}

func (s *Server) onlineUIDSnapshot() (map[uint64]struct{}, []uint64) {
	if s.deps.Runtime == nil {
		return nil, nil
	}
	sessions := s.deps.Runtime.OnlineSessions()
	if len(sessions) == 0 {
		return nil, nil
	}
	set := make(map[uint64]struct{}, len(sessions))
	list := make([]uint64, 0, len(sessions))
	for _, sess := range sessions {
		if sess.UID == 0 {
			continue
		}
		if _, dup := set[sess.UID]; !dup {
			set[sess.UID] = struct{}{}
			list = append(list, sess.UID)
		}
	}
	return set, list
}

func normalizeUserItem(item *AdminUserItem, onlineSet map[uint64]struct{}) {
	if item.Nickname == "" {
		item.Nickname = item.Username
	}
	if item.Username == "" {
		item.Username = item.Nickname
	}
	if onlineSet != nil {
		_, item.Online = onlineSet[item.UID]
	}
	if item.Characters == nil {
		item.Characters = []AdminCharacterBrief{}
	}
}

func maxCharacterLevel() uint32 {
	if lv := world.Global().MaxCharacterLevel; lv > 0 {
		return lv
	}
	return world.MaxCharacterLevel
}
