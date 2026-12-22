package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strings"
)

const (
	configScopeRuntime = "runtime"
	configKeyGlobal    = "global"

	minPlayersLower = 1
	minPlayersUpper = 4

	coinMultiplierLower = 0.1
	coinMultiplierUpper = 10.0
)

type configGetResponse struct {
	ConfigVersion uint32              `json:"config_version"`
	Base          ConfigScopeGroup    `json:"base"`
	Overrides     ConfigOverrideGroup `json:"overrides"`
	Effective     ConfigScopeGroup    `json:"effective"`
}

type putConfigRequest struct {
	Patch  json.RawMessage `json:"patch"`
	Reason string          `json:"reason"`
}

type configMutateResponse struct {
	ConfigVersion uint32           `json:"config_version"`
	Effective     ConfigScopeGroup `json:"effective"`
}

type deleteConfigRequest struct {
	Reason string `json:"reason"`
}

// SyncRuntimeConfig loads persisted P0 runtime overrides from Store on server
// startup and applies the effective values to RuntimeConfigApplier.
func (s *Server) SyncRuntimeConfig(ctx context.Context) error {
	if s.deps.Store == nil {
		return nil
	}
	override, ver, err := s.loadRuntimeOverride(ctx)
	if err != nil {
		return err
	}
	if ver > s.currentConfigVersion() {
		s.configVersion.Store(ver)
	}
	effective := s.applyOverrideToBase(override)
	s.applyRuntimeLive(effective)
	return nil
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	base := s.baseRuntimeParams()
	var override RuntimeParamsOverride
	if s.deps.Store != nil {
		ov, ver, err := s.loadRuntimeOverride(r.Context())
		if err != nil {
			slog.Error("admin load runtime config failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		override = ov
		if ver > s.currentConfigVersion() {
			s.configVersion.Store(ver)
		}
	}

	effective := s.applyOverrideToBase(override)
	writeJSON(w, http.StatusOK, configGetResponse{
		ConfigVersion: s.currentConfigVersion(),
		Base:          ConfigScopeGroup{Runtime: base},
		Overrides:     ConfigOverrideGroup{Runtime: override},
		Effective:     ConfigScopeGroup{Runtime: effective},
	})
}

func (s *Server) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	if s.deps.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "store not available")
		return
	}
	scope := strings.TrimSpace(r.PathValue("scope"))
	key := strings.TrimSpace(r.PathValue("key"))
	if scope != configScopeRuntime || key != configKeyGlobal {
		writeError(w, http.StatusBadRequest, "only runtime/global config is supported in M5-P0")
		return
	}

	var req putConfigRequest
	if !decodeJSON(w, r, &req, true) {
		return
	}
	reason, valid := validateReason(req.Reason)
	if !valid {
		writeError(w, http.StatusBadRequest, "reason is required and must be at most 255 characters")
		return
	}

	patch, err := parseAndValidateRuntimePatch(req.Patch)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	existing, _, err := s.loadRuntimeOverride(r.Context())
	if err != nil {
		slog.Error("admin load existing runtime override failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	beforeEffective := s.applyOverrideToBase(existing)

	merged := existing
	if patch.MinPlayers != nil {
		v := *patch.MinPlayers
		merged.MinPlayers = &v
	}
	if patch.CoinMultiplier != nil {
		v := *patch.CoinMultiplier
		merged.CoinMultiplier = &v
	}
	afterEffective := s.applyOverrideToBase(merged)

	ver, err := s.deps.Store.UpsertRuntimeOverrideTx(r.Context(), UpsertOverrideInput{
		Scope:      scope,
		Key:        key,
		PatchJSON:  mustMarshalRaw(merged),
		Operator:   operatorFromContext(r.Context()),
		Reason:     reason,
		RemoteIP:   clientIP(r),
		BeforeJSON: mustMarshalRaw(beforeEffective),
		AfterJSON:  mustMarshalRaw(afterEffective),
	})
	if err != nil {
		slog.Error("admin upsert runtime override failed", "scope", scope, "key", key, "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.applyRuntimeLive(afterEffective)
	nextVer := s.bumpConfigVersion(ver)

	writeJSON(w, http.StatusOK, configMutateResponse{
		ConfigVersion: nextVer,
		Effective:     ConfigScopeGroup{Runtime: afterEffective},
	})
}

func (s *Server) handleDeleteConfig(w http.ResponseWriter, r *http.Request) {
	if s.deps.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "store not available")
		return
	}
	scope := strings.TrimSpace(r.PathValue("scope"))
	key := strings.TrimSpace(r.PathValue("key"))
	if scope != configScopeRuntime || key != configKeyGlobal {
		writeError(w, http.StatusBadRequest, "only runtime/global config is supported in M5-P0")
		return
	}

	reason := strings.TrimSpace(r.URL.Query().Get("reason"))
	if reason == "" && r.Body != nil {
		r.Body = http.MaxBytesReader(w, r.Body, maxAdminBodyBytes)
		var req deleteConfigRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "invalid JSON body")
			return
		}
		reason = strings.TrimSpace(req.Reason)
	}
	if len([]rune(reason)) > maxReasonRunes {
		writeError(w, http.StatusBadRequest, "reason must be at most 255 characters")
		return
	}
	if reason == "" {
		reason = "reset_to_default"
	}

	existing, _, err := s.loadRuntimeOverride(r.Context())
	if err != nil {
		slog.Error("admin load runtime override before delete failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	beforeEffective := s.applyOverrideToBase(existing)
	base := s.baseRuntimeParams()

	err = s.deps.Store.DeleteRuntimeOverrideTx(r.Context(), DeleteOverrideInput{
		Scope:      scope,
		Key:        key,
		Operator:   operatorFromContext(r.Context()),
		Reason:     reason,
		RemoteIP:   clientIP(r),
		BeforeJSON: mustMarshalRaw(beforeEffective),
		AfterJSON:  mustMarshalRaw(base),
	})
	if err != nil && !errors.Is(err, ErrNotFound) {
		slog.Error("admin delete runtime override failed", "scope", scope, "key", key, "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.applyRuntimeLive(base)
	nextVer := s.bumpConfigVersion(0)

	writeJSON(w, http.StatusOK, configMutateResponse{
		ConfigVersion: nextVer,
		Effective:     ConfigScopeGroup{Runtime: base},
	})
}

func (s *Server) handleSyncExcelGuard(w http.ResponseWriter, _ *http.Request) {
	if !s.cfg.DevDesignSync {
		writeError(w, http.StatusForbidden, "dev design sync is disabled")
		return
	}
	writeError(w, http.StatusNotImplemented, "dev design sync is not implemented in M5-P0")
}

func (s *Server) baseRuntimeParams() RuntimeParams {
	return RuntimeParams{
		MinPlayers:     s.cfg.BaseMinPlayers,
		CoinMultiplier: s.cfg.BaseCoinMultiplier,
	}
}

func (s *Server) applyOverrideToBase(ov RuntimeParamsOverride) RuntimeParams {
	eff := s.baseRuntimeParams()
	if ov.MinPlayers != nil {
		eff.MinPlayers = *ov.MinPlayers
	}
	if ov.CoinMultiplier != nil {
		eff.CoinMultiplier = *ov.CoinMultiplier
	}
	return eff
}

func (s *Server) applyRuntimeLive(eff RuntimeParams) {
	if s.deps.RuntimeConfig == nil {
		return
	}
	s.deps.RuntimeConfig.SetMinPlayers(eff.MinPlayers)
	s.deps.RuntimeConfig.SetCoinMultiplier(eff.CoinMultiplier)
}

func (s *Server) loadRuntimeOverride(ctx context.Context) (RuntimeParamsOverride, uint32, error) {
	records, err := s.deps.Store.ListRuntimeOverrides(ctx)
	if err != nil {
		return RuntimeParamsOverride{}, 0, err
	}
	var maxVer uint32
	var ov RuntimeParamsOverride
	for _, rec := range records {
		if rec.Version > maxVer {
			maxVer = rec.Version
		}
		if rec.Scope == configScopeRuntime && rec.Key == configKeyGlobal && len(rec.PatchJSON) > 0 {
			parsed, parseErr := parseAndValidateRuntimePatch(rec.PatchJSON)
			if parseErr != nil {
				slog.Warn("ignoring invalid persisted runtime override", "err", parseErr)
				continue
			}
			ov = parsed
		}
	}
	return ov, maxVer, nil
}

func parseAndValidateRuntimePatch(raw json.RawMessage) (RuntimeParamsOverride, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return RuntimeParamsOverride{}, errors.New("patch must be a non-empty JSON object")
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &fields); err != nil {
		return RuntimeParamsOverride{}, errors.New("patch must be a valid JSON object")
	}
	if len(fields) == 0 {
		return RuntimeParamsOverride{}, errors.New("patch must contain at least one field")
	}

	var out RuntimeParamsOverride
	for k, v := range fields {
		switch k {
		case "min_players":
			var num float64
			if err := json.Unmarshal(v, &num); err != nil || math.IsNaN(num) || math.IsInf(num, 0) || math.Trunc(num) != num {
				return RuntimeParamsOverride{}, fmt.Errorf("min_players must be an integer in [%d, %d]", minPlayersLower, minPlayersUpper)
			}
			iv := int(num)
			if iv < minPlayersLower || iv > minPlayersUpper {
				return RuntimeParamsOverride{}, fmt.Errorf("min_players must be in [%d, %d]", minPlayersLower, minPlayersUpper)
			}
			out.MinPlayers = &iv
		case "coin_multiplier":
			var num float64
			if err := json.Unmarshal(v, &num); err != nil || math.IsNaN(num) || math.IsInf(num, 0) {
				return RuntimeParamsOverride{}, fmt.Errorf("coin_multiplier must be a finite number in [%.1f, %.1f]", coinMultiplierLower, coinMultiplierUpper)
			}
			if num < coinMultiplierLower || num > coinMultiplierUpper {
				return RuntimeParamsOverride{}, fmt.Errorf("coin_multiplier must be in [%.1f, %.1f]", coinMultiplierLower, coinMultiplierUpper)
			}
			out.CoinMultiplier = &num
		default:
			return RuntimeParamsOverride{}, fmt.Errorf("unsupported runtime config field: %s", k)
		}
	}
	return out, nil
}
