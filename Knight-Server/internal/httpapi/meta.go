package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"knight-server/internal/world"
)

// 局外养成业务错误（由 MetaProgression 实现返回，HTTP 层映射状态码）。
var (
	ErrInvalidCharacter  = errors.New("invalid character_id")
	ErrAlreadyOwned      = errors.New("already owned")
	ErrInsufficientCoins = errors.New("insufficient coins")
	ErrCharacterNotOwned = errors.New("character not owned")
	ErrMaxCharacterLevel = errors.New("character already at max level")
)

// OwnedCharacter 玩家持有的角色状态。
type OwnedCharacter struct {
	CharacterID uint32    `json:"character_id"`
	Level       uint32    `json:"level"`
	Exp         uint32    `json:"exp"`
	AcquiredAt  time.Time `json:"acquired_at"`
}

// UserProfile GET /api/v1/users/{uid}/profile 响应体。
type UserProfile struct {
	UID        uint64           `json:"uid,string"`
	Name       string           `json:"name"`
	Coins      uint64           `json:"coins"`
	Characters []OwnedCharacter `json:"characters"`
}

// UnlockCharacterResponse POST /api/v1/users/{uid}/characters/unlock 响应体。
type UnlockCharacterResponse struct {
	Coins     uint64         `json:"coins"`
	Character OwnedCharacter `json:"character"`
}

// UpgradeCharacterResponse POST /api/v1/users/{uid}/characters/upgrade 响应体。
type UpgradeCharacterResponse struct {
	Coins       uint64 `json:"coins"`
	CharacterID uint32 `json:"character_id"`
	Level       uint32 `json:"level"`
}

// SpeedrunLeaderboardEntry 最快通关榜条目。
type SpeedrunLeaderboardEntry struct {
	Rank        int       `json:"rank"`
	MatchID     uint64    `json:"match_id,string"`
	DurationSec uint32    `json:"duration_sec"`
	Seed        uint64    `json:"seed,string"`
	Players     []string  `json:"players"`
	FinishedAt  time.Time `json:"finished_at"`
}

// KillsLeaderboardEntry 总击杀榜条目。
type KillsLeaderboardEntry struct {
	Rank       int    `json:"rank"`
	UID        uint64 `json:"uid,string"`
	Name       string `json:"name"`
	TotalKills uint64 `json:"total_kills"`
	Matches    uint32 `json:"matches"`
}

// MetaProgression 局外养成与排行榜业务抽象（生产由 internal/account.Service 实现）。
type MetaProgression interface {
	Profile(ctx context.Context, uid uint64) (UserProfile, error)
	UnlockCharacter(ctx context.Context, uid uint64, characterID uint32) (UnlockCharacterResponse, error)
	UpgradeCharacter(ctx context.Context, uid uint64, characterID uint32) (UpgradeCharacterResponse, error)
	SpeedrunLeaderboard(ctx context.Context, limit int) ([]SpeedrunLeaderboardEntry, error)
	KillsLeaderboard(ctx context.Context, limit int) ([]KillsLeaderboardEntry, error)
}

// CatalogRuntimeParams 服务端运行时热更参数（供客户端同步展示与校验）。
type CatalogRuntimeParams struct {
	MinPlayers     int     `json:"min_players"`
	CoinMultiplier float64 `json:"coin_multiplier"`
}

type catalogResponse struct {
	ConfigVersion       uint64                  `json:"config_version"`
	RuntimeParams       CatalogRuntimeParams    `json:"runtime_params"`
	MaxCharacterLevel   uint32                  `json:"max_character_level"`
	HPPerLevel          int32                   `json:"hp_per_level"`
	DamageBonusPerLevel float64                 `json:"damage_bonus_per_level"`
	UpgradeCostPerLevel uint64                  `json:"upgrade_cost_per_level"`
	UpgradeCosts        []uint64                `json:"upgrade_costs"`
	Lv2HPBonus          int32                   `json:"lv2_hp_bonus"`
	Lv3ShieldBonus      int32                   `json:"lv3_shield_bonus"`
	Lv4EnergyBonus      int32                   `json:"lv4_energy_bonus"`
	Lv5SkillCDScale     float32                 `json:"lv5_skill_cooldown_scale"`
	Lv7DamageBonus      float64                 `json:"lv7_damage_bonus"`
	Lv7CritBonus        float32                 `json:"lv7_crit_bonus"`
	Characters          []world.CharacterConfig `json:"characters"`
	Weapons             []world.WeaponConfig    `json:"weapons"`
}

type characterActionReq struct {
	CharacterID uint32 `json:"character_id"`
}

func (s *Server) guardMetaPublic(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.meta == nil {
			writeError(w, http.StatusServiceUnavailable, "meta progression not available")
			return
		}
		next(w, r)
	}
}

func (s *Server) guardMetaAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.meta == nil || s.tokens == nil {
			writeError(w, http.StatusServiceUnavailable, "meta progression not available")
			return
		}
		next(w, r)
	}
}

// bearerUID 校验 Authorization: Bearer <token> 并返回对应 uid。
func (s *Server) bearerUID(w http.ResponseWriter, r *http.Request) (uint64, bool) {
	const prefix = "Bearer "
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, prefix) {
		writeError(w, http.StatusUnauthorized, "missing bearer token")
		return 0, false
	}
	uid, _, ok := s.tokens.Lookup(strings.TrimPrefix(auth, prefix))
	if !ok {
		writeError(w, http.StatusUnauthorized, "invalid token")
		return 0, false
	}
	return uid, true
}

// authOwnerUID 校验 Bearer 且路径 {uid} 与令牌 uid 一致（不一致返回 403）。
func (s *Server) authOwnerUID(w http.ResponseWriter, r *http.Request) (uint64, bool) {
	tokenUID, ok := s.bearerUID(w, r)
	if !ok {
		return 0, false
	}
	pathUID, ok := parseUID(w, r)
	if !ok {
		return 0, false
	}
	if tokenUID != pathUID {
		writeError(w, http.StatusForbidden, "forbidden")
		return 0, false
	}
	return pathUID, true
}

// handleCatalog GET /api/v1/catalog（公开）→ 返回全部角色/武器配置、养成公式与运行时热更参数。
// 支持 ETag: "v<config_version>" 与 If-None-Match（命中返回 304 Not Modified）。
func (s *Server) handleCatalog(w http.ResponseWriter, r *http.Request) {
	configVersion := uint64(1)
	minPlayers := 2
	coinMultiplier := 1.0
	if provider := s.catalogRuntime; provider != nil {
		v, mp, cm := provider()
		if v > 0 {
			configVersion = v
		}
		if mp > 0 {
			minPlayers = mp
		}
		if cm > 0 && !math.IsNaN(cm) && !math.IsInf(cm, 0) {
			coinMultiplier = cm
		}
	}

	etag := fmt.Sprintf(`"v%d"`, configVersion)
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-cache")
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	g := world.Global()
	writeJSON(w, http.StatusOK, catalogResponse{
		ConfigVersion: configVersion,
		RuntimeParams: CatalogRuntimeParams{
			MinPlayers:     minPlayers,
			CoinMultiplier: coinMultiplier,
		},
		MaxCharacterLevel:   world.MaxCharacterLevel,
		HPPerLevel:          world.HPPerCharacterLevel,
		DamageBonusPerLevel: world.DamageBonusPerLevel,
		UpgradeCostPerLevel: world.UpgradeCostPerLevel,
		UpgradeCosts:        world.CharacterUpgradeCosts(),
		Lv2HPBonus:          g.Lv2HPBonus,
		Lv3ShieldBonus:      g.Lv3ShieldBonus,
		Lv4EnergyBonus:      g.Lv4EnergyBonus,
		Lv5SkillCDScale:     g.Lv5SkillCooldownScale,
		Lv7DamageBonus:      g.Lv7DamageBonus,
		Lv7CritBonus:        g.Lv7CritBonus,
		Characters:          world.AllCharacters(),
		Weapons:             world.AllWeapons(),
	})
}

// etagMatches 按 RFC 9110 弱比较规则匹配 If-None-Match 与当前 ETag。
func etagMatches(ifNoneMatch, currentETag string) bool {
	if strings.TrimSpace(ifNoneMatch) == "" {
		return false
	}
	for _, part := range strings.Split(ifNoneMatch, ",") {
		candidate := strings.TrimSpace(part)
		if candidate == "" {
			continue
		}
		if candidate == "*" {
			return true
		}
		candidate = strings.TrimPrefix(candidate, "W/")
		if candidate == currentETag || `"`+candidate+`"` == currentETag {
			return true
		}
	}
	return false
}

// handleProfile GET /api/v1/users/{uid}/profile（Bearer + 本人校验）。
func (s *Server) handleProfile(w http.ResponseWriter, r *http.Request) {
	uid, ok := s.authOwnerUID(w, r)
	if !ok {
		return
	}
	prof, err := s.meta.Profile(r.Context(), uid)
	if err != nil {
		if errors.Is(err, ErrAccountNotFound) {
			writeError(w, http.StatusNotFound, "user not found")
		} else {
			slog.Error("profile query failed", "uid", uid, "err", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}
	if prof.Characters == nil {
		prof.Characters = []OwnedCharacter{}
	}
	writeJSON(w, http.StatusOK, prof)
}

// handleUnlockCharacter POST /api/v1/users/{uid}/characters/unlock（Bearer + 本人校验）。
func (s *Server) handleUnlockCharacter(w http.ResponseWriter, r *http.Request) {
	uid, ok := s.authOwnerUID(w, r)
	if !ok {
		return
	}
	var req characterActionReq
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CharacterID == 0 {
		writeError(w, http.StatusBadRequest, "invalid character_id")
		return
	}
	resp, err := s.meta.UnlockCharacter(r.Context(), uid, req.CharacterID)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidCharacter):
			writeError(w, http.StatusBadRequest, "invalid character_id")
		case errors.Is(err, ErrAccountNotFound):
			writeError(w, http.StatusNotFound, "user not found")
		case errors.Is(err, ErrAlreadyOwned):
			writeError(w, http.StatusConflict, "already owned")
		case errors.Is(err, ErrInsufficientCoins):
			writeError(w, http.StatusConflict, "insufficient coins")
		default:
			slog.Error("unlock character failed", "uid", uid, "character_id", req.CharacterID, "err", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleUpgradeCharacter POST /api/v1/users/{uid}/characters/upgrade（Bearer + 本人校验）。
func (s *Server) handleUpgradeCharacter(w http.ResponseWriter, r *http.Request) {
	uid, ok := s.authOwnerUID(w, r)
	if !ok {
		return
	}
	var req characterActionReq
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CharacterID == 0 {
		writeError(w, http.StatusBadRequest, "invalid character_id")
		return
	}
	resp, err := s.meta.UpgradeCharacter(r.Context(), uid, req.CharacterID)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidCharacter):
			writeError(w, http.StatusBadRequest, "invalid character_id")
		case errors.Is(err, ErrAccountNotFound):
			writeError(w, http.StatusNotFound, "user not found")
		case errors.Is(err, ErrCharacterNotOwned):
			writeError(w, http.StatusNotFound, "character not owned")
		case errors.Is(err, ErrMaxCharacterLevel):
			writeError(w, http.StatusConflict, "character already at max level")
		case errors.Is(err, ErrInsufficientCoins):
			writeError(w, http.StatusConflict, "insufficient coins")
		default:
			slog.Error("upgrade character failed", "uid", uid, "character_id", req.CharacterID, "err", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleLeaderboard GET /api/v1/leaderboard?type=speedrun|kills&limit=20（公开）。
func (s *Server) handleLeaderboard(w http.ResponseWriter, r *http.Request) {
	lbType := r.URL.Query().Get("type")
	if lbType == "" {
		lbType = "speedrun"
	}
	limit := world.Global().LeaderboardDefaultLimit
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			writeError(w, http.StatusBadRequest, "invalid limit")
			return
		}
		if n > world.Global().LeaderboardMaxLimit {
			n = world.Global().LeaderboardMaxLimit
		}
		limit = n
	}

	switch lbType {
	case "speedrun":
		entries, err := s.meta.SpeedrunLeaderboard(r.Context(), limit)
		if err != nil {
			slog.Error("speedrun leaderboard failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		if entries == nil {
			entries = []SpeedrunLeaderboardEntry{}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"type":    "speedrun",
			"entries": entries,
		})
	case "kills":
		entries, err := s.meta.KillsLeaderboard(r.Context(), limit)
		if err != nil {
			slog.Error("kills leaderboard failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		if entries == nil {
			entries = []KillsLeaderboardEntry{}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"type":    "kills",
			"entries": entries,
		})
	default:
		writeError(w, http.StatusBadRequest, "invalid leaderboard type")
	}
}
