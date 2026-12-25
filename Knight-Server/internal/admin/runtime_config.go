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
	"sort"
	"strconv"
	"strings"
	"time"

	"knight-server/internal/world"
)

const (
	configScopeRuntime   = "runtime"
	configScopeCharacter = "character"
	configScopeWeapon    = "weapon"
	configScopeEnemy     = "enemy"
	configScopeItem      = "item"
	configKeyGlobal      = "global"

	minPlayersLower = 1
	minPlayersUpper = 4

	coinMultiplierLower = 0.1
	coinMultiplierUpper = 10.0

	lubanReadOnlyErrMsg = "Luban config tables (character/weapon/enemy/item) are read-only in admin to preserve single-source-of-truth; edit Luban Excel in Git instead"
)

func isReadOnlyLubanScope(scope string) bool {
	switch scope {
	case configScopeCharacter, configScopeWeapon, configScopeEnemy, configScopeItem:
		return true
	default:
		return false
	}
}

type configResponse struct {
	ConfigVersion uint64              `json:"config_version"`
	Base          ConfigCatalogData   `json:"base"`
	Overrides     ConfigOverrideGroup `json:"overrides"`
	Effective     ConfigCatalogData   `json:"effective"`
}

type putConfigRequest struct {
	Patch  json.RawMessage `json:"patch"`
	Reason string          `json:"reason"`
}

type deleteConfigRequest struct {
	Reason string `json:"reason"`
}

type exportPatchItem struct {
	Scope     string          `json:"scope"`
	ItemKey   string          `json:"item_key"`
	Patch     json.RawMessage `json:"patch"`
	Version   uint32          `json:"version"`
	UpdatedBy string          `json:"updated_by"`
	UpdatedAt time.Time       `json:"updated_at"`
}

type exportPatchResponse struct {
	ExportedAt    time.Time         `json:"exported_at"`
	ConfigVersion uint64            `json:"config_version"`
	Overrides     []exportPatchItem `json:"overrides"`
}

// SyncRuntimeConfig loads all persisted config overrides from Store on server
// startup and applies them through ConfigCatalogController and RuntimeConfigApplier.
func (s *Server) SyncRuntimeConfig(ctx context.Context) error {
	s.configMu.Lock()
	defer s.configMu.Unlock()

	if s.deps.Store == nil {
		if s.deps.ConfigCatalog != nil {
			eff := s.normalizeCatalogData(s.deps.ConfigCatalog.EffectiveCatalog(), s.baseRuntimeParams())
			s.applyRuntimeLive(eff.Runtime)
		}
		return nil
	}

	records, err := s.deps.Store.ListRuntimeOverrides(ctx)
	if err != nil {
		return err
	}

	ovGroup, rows, maxVer := s.collectOverrideRecords(records)
	if maxVer > 0 {
		s.syncConfigVersion(uint64(maxVer))
	}

	if s.deps.ConfigCatalog != nil {
		ver, err := s.deps.ConfigCatalog.ValidateAndApply(rows)
		if err != nil {
			return err
		}
		if ver > 0 {
			s.syncConfigVersion(ver)
		}
		eff := s.normalizeCatalogData(s.deps.ConfigCatalog.EffectiveCatalog(), s.applyOverrideToBase(ovGroup.Runtime))
		s.applyRuntimeLive(eff.Runtime)
		return nil
	}

	effective := s.applyOverrideToBase(ovGroup.Runtime)
	s.applyRuntimeLive(effective)
	return nil
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	s.configMu.Lock()
	defer s.configMu.Unlock()

	var records []RuntimeOverrideRecord
	if s.deps.Store != nil {
		var err error
		records, err = s.deps.Store.ListRuntimeOverrides(r.Context())
		if err != nil {
			slog.Error("admin load runtime config failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
	}

	ovGroup, _, maxVer := s.collectOverrideRecords(records)
	if maxVer > 0 {
		s.syncConfigVersion(uint64(maxVer))
	}

	writeJSON(w, http.StatusOK, s.buildConfigResponse(ovGroup))
}

func (s *Server) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	scope := strings.TrimSpace(r.PathValue("scope"))
	key := strings.TrimSpace(r.PathValue("key"))
	if isReadOnlyLubanScope(scope) {
		writeError(w, http.StatusGone, lubanReadOnlyErrMsg)
		return
	}
	if s.deps.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "store not available")
		return
	}
	if s.deps.ConfigCatalog == nil {
		if scope != configScopeRuntime || key != configKeyGlobal {
			writeError(w, http.StatusBadRequest, "only runtime/global config is supported without config catalog")
			return
		}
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

	s.configMu.Lock()
	defer s.configMu.Unlock()

	base := s.baseCatalogData()
	if err := validateScopeAndKey(scope, key, base); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	incomingPatch, err := parseAndValidateScopePatchForItem(scope, key, base, req.Patch)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	records, err := s.deps.Store.ListRuntimeOverrides(r.Context())
	if err != nil {
		slog.Error("admin load existing overrides failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	prevGroup, prevRows, _ := s.collectOverrideRecords(records)
	beforeCatalog := s.effectiveCatalogData(prevGroup)
	beforeItem := lookupCatalogItem(beforeCatalog, scope, key)

	mergedPatch := mergeOverridePatch(prevGroup, scope, key, incomingPatch)
	mergedRaw := mustMarshalRaw(mergedPatch)

	nextRecords := replaceOverrideRecord(records, RuntimeOverrideRecord{
		Scope:     scope,
		Key:       key,
		PatchJSON: mergedRaw,
	})
	nextGroup, nextRows, _ := s.collectOverrideRecords(nextRecords)

	var appliedVer uint64
	if s.deps.ConfigCatalog != nil {
		appliedVer, err = s.deps.ConfigCatalog.ValidateAndApply(nextRows)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	afterCatalog := s.effectiveCatalogData(nextGroup)
	afterItem := lookupCatalogItem(afterCatalog, scope, key)

	storeVer, err := s.deps.Store.UpsertRuntimeOverrideTx(r.Context(), UpsertOverrideInput{
		Scope:      scope,
		Key:        key,
		PatchJSON:  mergedRaw,
		Operator:   operatorFromContext(r.Context()),
		Reason:     reason,
		RemoteIP:   clientIP(r),
		BeforeJSON: mustMarshalRaw(beforeItem),
		AfterJSON:  mustMarshalRaw(afterItem),
	})
	if err != nil {
		// Roll back in-memory catalog to match persisted state if DB write fails.
		if s.deps.ConfigCatalog != nil {
			if _, rbErr := s.deps.ConfigCatalog.ValidateAndApply(prevRows); rbErr != nil {
				slog.Error("admin rollback config catalog failed", "err", rbErr)
			}
		}
		slog.Error("admin upsert runtime override failed", "scope", scope, "key", key, "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.applyRuntimeLive(afterCatalog.Runtime)
	minVer := uint64(storeVer)
	if appliedVer > minVer {
		minVer = appliedVer
	}
	s.bumpConfigVersion(minVer)

	writeJSON(w, http.StatusOK, s.buildConfigResponse(nextGroup))
}

func (s *Server) handleDeleteConfig(w http.ResponseWriter, r *http.Request) {
	scope := strings.TrimSpace(r.PathValue("scope"))
	key := strings.TrimSpace(r.PathValue("key"))
	if isReadOnlyLubanScope(scope) {
		writeError(w, http.StatusGone, lubanReadOnlyErrMsg)
		return
	}
	if s.deps.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "store not available")
		return
	}
	if s.deps.ConfigCatalog == nil {
		if scope != configScopeRuntime || key != configKeyGlobal {
			writeError(w, http.StatusBadRequest, "only runtime/global config is supported without config catalog")
			return
		}
	}

	reason, ok := parseOptionalReason(w, r, "reset_to_default")
	if !ok {
		return
	}

	s.configMu.Lock()
	defer s.configMu.Unlock()

	base := s.baseCatalogData()
	if err := validateScopeAndKey(scope, key, base); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	records, err := s.deps.Store.ListRuntimeOverrides(r.Context())
	if err != nil {
		slog.Error("admin load overrides before delete failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	prevGroup, _, _ := s.collectOverrideRecords(records)
	beforeCatalog := s.effectiveCatalogData(prevGroup)
	beforeItem := lookupCatalogItem(beforeCatalog, scope, key)
	baseItem := lookupCatalogItem(base, scope, key)

	err = s.deps.Store.DeleteRuntimeOverrideTx(r.Context(), DeleteOverrideInput{
		Scope:      scope,
		Key:        key,
		Operator:   operatorFromContext(r.Context()),
		Reason:     reason,
		RemoteIP:   clientIP(r),
		BeforeJSON: mustMarshalRaw(beforeItem),
		AfterJSON:  mustMarshalRaw(baseItem),
	})
	if err != nil && !errors.Is(err, ErrNotFound) {
		slog.Error("admin delete runtime override failed", "scope", scope, "key", key, "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	remainingRecords := removeOverrideRecord(records, scope, key)
	nextGroup, nextRows, _ := s.collectOverrideRecords(remainingRecords)

	var appliedVer uint64
	if s.deps.ConfigCatalog != nil {
		appliedVer, err = s.deps.ConfigCatalog.ValidateAndApply(nextRows)
		if err != nil {
			slog.Error("admin apply remaining overrides after delete failed", "scope", scope, "key", key, "err", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
	}

	afterCatalog := s.effectiveCatalogData(nextGroup)
	s.applyRuntimeLive(afterCatalog.Runtime)
	s.bumpConfigVersion(appliedVer)

	writeJSON(w, http.StatusOK, s.buildConfigResponse(nextGroup))
}

func (s *Server) handleDeleteAllConfig(w http.ResponseWriter, r *http.Request) {
	if s.deps.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "store not available")
		return
	}

	reason, ok := parseOptionalReason(w, r, "reset_all_to_default")
	if !ok {
		return
	}

	s.configMu.Lock()
	defer s.configMu.Unlock()

	records, err := s.deps.Store.ListRuntimeOverrides(r.Context())
	if err != nil {
		slog.Error("admin list overrides before clear-all failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	prevGroup, _, _ := s.collectOverrideRecords(records)
	base := s.baseCatalogData()
	beforeCatalog := s.effectiveCatalogData(prevGroup)

	operator := operatorFromContext(r.Context())
	remoteIP := clientIP(r)
	for _, rec := range records {
		delErr := s.deps.Store.DeleteRuntimeOverrideTx(r.Context(), DeleteOverrideInput{
			Scope:      rec.Scope,
			Key:        rec.Key,
			Operator:   operator,
			Reason:     reason,
			RemoteIP:   remoteIP,
			BeforeJSON: mustMarshalRaw(lookupCatalogItem(beforeCatalog, rec.Scope, rec.Key)),
			AfterJSON:  mustMarshalRaw(lookupCatalogItem(base, rec.Scope, rec.Key)),
		})
		if delErr != nil && !errors.Is(delErr, ErrNotFound) {
			slog.Error("admin delete override during clear-all failed", "scope", rec.Scope, "key", rec.Key, "err", delErr)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
	}

	if auditErr := s.deps.Store.InsertAuditLog(r.Context(), AuditLogInput{
		Operator:   operator,
		Action:     "clear_all_config",
		TargetType: "config",
		TargetID:   "all",
		BeforeJSON: mustMarshalRaw(prevGroup),
		AfterJSON:  mustMarshalRaw(emptyConfigOverrideGroup()),
		Reason:     reason,
		RemoteIP:   remoteIP,
	}); auditErr != nil {
		slog.Error("admin clear-all config audit log failed", "err", auditErr)
	}

	var appliedVer uint64
	if s.deps.ConfigCatalog != nil {
		appliedVer, err = s.deps.ConfigCatalog.ValidateAndApply(nil)
		if err != nil {
			slog.Error("admin restore base catalog failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
	}

	emptyGroup := emptyConfigOverrideGroup()
	s.applyRuntimeLive(base.Runtime)
	s.bumpConfigVersion(appliedVer)

	writeJSON(w, http.StatusOK, s.buildConfigResponse(emptyGroup))
}

func (s *Server) handleExportConfigPatch(w http.ResponseWriter, r *http.Request) {
	s.configMu.Lock()
	defer s.configMu.Unlock()

	var records []RuntimeOverrideRecord
	if s.deps.Store != nil {
		var err error
		records, err = s.deps.Store.ListRuntimeOverrides(r.Context())
		if err != nil {
			slog.Error("admin list overrides for export failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
	}

	items := make([]exportPatchItem, 0, len(records))
	var maxVer uint32
	for _, rec := range records {
		if rec.Version > maxVer {
			maxVer = rec.Version
		}
		if rec.Scope != configScopeRuntime || rec.Key != configKeyGlobal {
			continue
		}
		patch := normalizeJSONRaw(rec.PatchJSON)
		if len(patch) == 0 {
			patch = json.RawMessage("{}")
		}
		items = append(items, exportPatchItem{
			Scope:     rec.Scope,
			ItemKey:   rec.Key,
			Patch:     patch,
			Version:   rec.Version,
			UpdatedBy: rec.UpdatedBy,
			UpdatedAt: rec.UpdatedAt,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Scope != items[j].Scope {
			return items[i].Scope < items[j].Scope
		}
		return items[i].ItemKey < items[j].ItemKey
	})
	if maxVer > 0 {
		s.syncConfigVersion(uint64(maxVer))
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="overrides-patch.json"`)
	w.WriteHeader(http.StatusOK)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(exportPatchResponse{
		ExportedAt:    time.Now().UTC(),
		ConfigVersion: s.currentConfigVersion(),
		Overrides:     items,
	})
}

func (s *Server) handleSyncExcelGuard(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusGone, "server-side excel write-back is intentionally disabled to preserve single-source-of-truth; export overrides-patch.json and edit Luban Excel in Git instead")
}

// ---------------------------------------------------------------- Helpers

func parseOptionalReason(w http.ResponseWriter, r *http.Request, defaultReason string) (string, bool) {
	reason := strings.TrimSpace(r.URL.Query().Get("reason"))
	if reason == "" && r.Body != nil {
		r.Body = http.MaxBytesReader(w, r.Body, maxAdminBodyBytes)
		var req deleteConfigRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "invalid JSON body")
			return "", false
		}
		reason = strings.TrimSpace(req.Reason)
	}
	if len([]rune(reason)) > maxReasonRunes {
		writeError(w, http.StatusBadRequest, "reason must be at most 255 characters")
		return "", false
	}
	if reason == "" {
		reason = defaultReason
	}
	return reason, true
}

func (s *Server) buildConfigResponse(ovGroup ConfigOverrideGroup) configResponse {
	base := s.baseCatalogData()
	eff := s.effectiveCatalogData(ovGroup)
	return configResponse{
		ConfigVersion: s.currentConfigVersion(),
		Base:          base,
		Overrides:     ovGroup,
		Effective:     eff,
	}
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

func (s *Server) baseCatalogData() ConfigCatalogData {
	if s.deps.ConfigCatalog != nil {
		return s.normalizeCatalogData(s.deps.ConfigCatalog.BaseCatalog(), s.baseRuntimeParams())
	}
	return s.defaultWorldCatalogData(s.baseRuntimeParams())
}

func (s *Server) effectiveCatalogData(ovGroup ConfigOverrideGroup) ConfigCatalogData {
	fallbackRuntime := s.applyOverrideToBase(ovGroup.Runtime)
	if s.deps.ConfigCatalog != nil {
		return s.normalizeCatalogData(s.deps.ConfigCatalog.EffectiveCatalog(), fallbackRuntime)
	}
	return s.defaultWorldCatalogData(fallbackRuntime)
}

func (s *Server) normalizeCatalogData(data ConfigCatalogData, fallbackRuntime RuntimeParams) ConfigCatalogData {
	if data.Runtime.MinPlayers < minPlayersLower || data.Runtime.MinPlayers > minPlayersUpper {
		data.Runtime.MinPlayers = fallbackRuntime.MinPlayers
	}
	if data.Runtime.CoinMultiplier < coinMultiplierLower || data.Runtime.CoinMultiplier > coinMultiplierUpper {
		data.Runtime.CoinMultiplier = fallbackRuntime.CoinMultiplier
	}
	if data.Characters == nil {
		data.Characters = []CharacterConfigItem{}
	}
	if data.Weapons == nil {
		data.Weapons = []WeaponConfigItem{}
	}
	if data.Enemies == nil {
		data.Enemies = []EnemyConfigItem{}
	}
	if data.Items == nil {
		data.Items = []ItemConfigItem{}
	}
	return data
}

func (s *Server) defaultWorldCatalogData(rt RuntimeParams) ConfigCatalogData {
	wChars := world.AllCharacters()
	chars := make([]CharacterConfigItem, 0, len(wChars))
	for _, c := range wChars {
		chars = append(chars, CharacterConfigItem{
			ID:                  c.ID,
			Name:                c.Name,
			DisplayName:         c.DisplayName,
			InitiallyOwned:      c.InitiallyOwned,
			DefaultWeaponID:     c.DefaultWeaponID,
			BaseHP:              c.BaseHP,
			BaseShield:          c.BaseShield,
			BaseEnergy:          c.BaseEnergy,
			Speed:               c.Speed,
			UnlockCost:          c.UnlockCost,
			ShieldRegenDelay:    c.ShieldRegenDelay,
			ShieldRegenInterval: c.ShieldRegenInterval,
			ShieldRegenAmount:   c.ShieldRegenAmount,
			BaseCrit:            c.BaseCrit,
			SkillID:             c.SkillID,
			SkillName:           c.SkillName,
			Description:         c.Description,
			PassiveID:           c.PassiveID,
			PassiveName:         c.PassiveName,
			PassiveDescription:  c.PassiveDescription,
		})
	}

	wWeapons := world.AllWeapons()
	weapons := make([]WeaponConfigItem, 0, len(wWeapons))
	for _, w := range wWeapons {
		weapons = append(weapons, WeaponConfigItem{
			ID:                w.ID,
			Name:              w.Name,
			DisplayName:       w.DisplayName,
			Description:       w.Description,
			Category:          int32(w.Category),
			FireMode:          int32(w.Mode),
			Rarity:            w.Rarity,
			Damage:            w.Damage,
			CooldownSec:       w.CooldownSec,
			ProjectileSpeed:   w.ProjSpeed,
			Range:             w.Range,
			EnergyCost:        w.EnergyCost,
			ShopPrice:         w.ShopPrice,
			PelletCount:       w.PelletCount,
			SpreadDeg:         w.SpreadDeg,
			InaccuracyDeg:     w.InaccuracyDeg,
			CritRate:          w.CritRate,
			PierceCount:       w.PierceCount,
			SplashRadius:      w.SplashRadius,
			BounceCount:       w.BounceCount,
			CanDestroyBullets: w.CanDestroyBullets,
			MeleeArcDeg:       w.MeleeArcDeg,
			MeleeHalfWidth:    w.MeleeHalfWidth,
			LungeDistance:     w.LungeDistance,
			KnockbackForce:    w.KnockbackForce,
			ChainRadius:       w.ChainRadius,
			HomingTurnRateDeg: w.HomingTurnRateDeg,
			ChargeMaxSec:      w.ChargeMaxSec,
			ElementType:       w.ElementType,
			SpecialValue:      w.SpecialValue,
		})
	}

	wEnemies := world.AllEnemies()
	enemies := make([]EnemyConfigItem, 0, len(wEnemies))
	for _, e := range wEnemies {
		enemies = append(enemies, EnemyConfigItem{
			ID:             e.ConfigID,
			Name:           e.CodeName,
			DisplayName:    e.DisplayName,
			MaxHP:          e.MaxHP,
			Speed:          e.MoveSpeed,
			Damage:         e.Damage,
			AttackRange:    e.AttackRange,
			AttackCooldown: e.AttackCD,
			IsBoss:         e.IsBoss,
		})
	}

	var wItems []world.ItemConfigItem
	if reg := world.DefaultConfigRegistry(); reg != nil {
		if snap := reg.Current(); snap != nil {
			wItems = snap.AllItems()
		}
	}
	items := make([]ItemConfigItem, 0, len(wItems))
	for _, it := range wItems {
		items = append(items, ItemConfigItem{
			ID:                   it.ID,
			Name:                 it.Name,
			DisplayName:          it.DisplayName,
			EffectType:           it.EffectType,
			EffectValue:          it.EffectValue,
			SecondaryEffectValue: it.SecondaryEffectValue,
			ShopPrice:            it.ShopPrice,
		})
	}

	return ConfigCatalogData{
		Runtime:    rt,
		Characters: chars,
		Weapons:    weapons,
		Enemies:    enemies,
		Items:      items,
	}
}

func emptyConfigOverrideGroup() ConfigOverrideGroup {
	return ConfigOverrideGroup{
		Character: map[string]map[string]any{},
		Weapon:    map[string]map[string]any{},
		Enemy:     map[string]map[string]any{},
		Item:      map[string]map[string]any{},
	}
}

func (s *Server) collectOverrideRecords(records []RuntimeOverrideRecord) (ConfigOverrideGroup, []RuntimeOverrideRow, uint32) {
	group := emptyConfigOverrideGroup()
	rows := make([]RuntimeOverrideRow, 0, len(records))
	var maxVer uint32

	for _, rec := range records {
		if rec.Version > maxVer {
			maxVer = rec.Version
		}
		if len(bytes.TrimSpace(rec.PatchJSON)) == 0 {
			continue
		}
		switch rec.Scope {
		case configScopeRuntime:
			if rec.Key != configKeyGlobal {
				continue
			}
			parsed, err := parseAndValidateRuntimePatch(rec.PatchJSON)
			if err != nil {
				slog.Warn("ignoring invalid persisted runtime override", "err", err)
				continue
			}
			group.Runtime = parsed
			rows = append(rows, RuntimeOverrideRow{
				Scope:     rec.Scope,
				ItemKey:   rec.Key,
				PatchJSON: append(json.RawMessage(nil), rec.PatchJSON...),
				Version:   rec.Version,
				UpdatedBy: rec.UpdatedBy,
				UpdatedAt: rec.UpdatedAt,
			})
		case configScopeCharacter, configScopeWeapon, configScopeEnemy, configScopeItem:
			// Luban tables are read-only in admin to preserve single-source-of-truth;
			// ignore any legacy persisted overrides in DB.
			slog.Warn("ignoring legacy Luban table override (read-only SSOT)", "scope", rec.Scope, "key", rec.Key)
			continue
		}
	}

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Scope != rows[j].Scope {
			return rows[i].Scope < rows[j].Scope
		}
		return rows[i].ItemKey < rows[j].ItemKey
	})
	return group, rows, maxVer
}

func mergeOverridePatch(prev ConfigOverrideGroup, scope, key string, incoming map[string]any) map[string]any {
	merged := make(map[string]any, len(incoming))
	switch scope {
	case configScopeRuntime:
		if prev.Runtime.MinPlayers != nil {
			merged["min_players"] = *prev.Runtime.MinPlayers
		}
		if prev.Runtime.CoinMultiplier != nil {
			merged["coin_multiplier"] = *prev.Runtime.CoinMultiplier
		}
	case configScopeCharacter:
		for k, v := range prev.Character[key] {
			merged[k] = v
		}
	case configScopeWeapon:
		for k, v := range prev.Weapon[key] {
			merged[k] = v
		}
	case configScopeEnemy:
		for k, v := range prev.Enemy[key] {
			merged[k] = v
		}
	case configScopeItem:
		for k, v := range prev.Item[key] {
			merged[k] = v
		}
	}
	for k, v := range incoming {
		merged[k] = v
	}
	return merged
}

func replaceOverrideRecord(records []RuntimeOverrideRecord, next RuntimeOverrideRecord) []RuntimeOverrideRecord {
	out := make([]RuntimeOverrideRecord, 0, len(records)+1)
	replaced := false
	for _, rec := range records {
		if rec.Scope == next.Scope && rec.Key == next.Key {
			out = append(out, next)
			replaced = true
			continue
		}
		out = append(out, rec)
	}
	if !replaced {
		out = append(out, next)
	}
	return out
}

func removeOverrideRecord(records []RuntimeOverrideRecord, scope, key string) []RuntimeOverrideRecord {
	out := make([]RuntimeOverrideRecord, 0, len(records))
	for _, rec := range records {
		if rec.Scope == scope && rec.Key == key {
			continue
		}
		out = append(out, rec)
	}
	return out
}

func lookupCatalogItem(cat ConfigCatalogData, scope, key string) any {
	if scope == configScopeRuntime {
		return cat.Runtime
	}
	id64, err := strconv.ParseUint(key, 10, 32)
	if err != nil {
		return nil
	}
	id := uint32(id64)
	switch scope {
	case configScopeCharacter:
		for _, c := range cat.Characters {
			if c.ID == id {
				return c
			}
		}
	case configScopeWeapon:
		for _, w := range cat.Weapons {
			if w.ID == id {
				return w
			}
		}
	case configScopeEnemy:
		for _, e := range cat.Enemies {
			if e.ID == id {
				return e
			}
		}
	case configScopeItem:
		for _, it := range cat.Items {
			if it.ID == id {
				return it
			}
		}
	}
	return nil
}

func validateScopeAndKey(scope, key string, base ConfigCatalogData) error {
	switch scope {
	case configScopeRuntime:
		if key != configKeyGlobal {
			return fmt.Errorf("invalid key %q for runtime scope (must be %q)", key, configKeyGlobal)
		}
		return nil
	case configScopeCharacter, configScopeWeapon, configScopeEnemy, configScopeItem:
		id64, err := strconv.ParseUint(key, 10, 32)
		if err != nil || id64 == 0 || strconv.FormatUint(id64, 10) != key {
			return fmt.Errorf("invalid key %q for %s scope", key, scope)
		}
		id := uint32(id64)
		switch scope {
		case configScopeCharacter:
			for _, c := range base.Characters {
				if c.ID == id {
					return nil
				}
			}
			if len(base.Characters) == 0 && world.IsValidCharacterID(id) {
				return nil
			}
			return fmt.Errorf("unknown character id: %s", key)
		case configScopeWeapon:
			for _, w := range base.Weapons {
				if w.ID == id {
					return nil
				}
			}
			if len(base.Weapons) == 0 && world.IsValidWeaponID(id) {
				return nil
			}
			return fmt.Errorf("unknown weapon id: %s", key)
		case configScopeEnemy:
			for _, e := range base.Enemies {
				if e.ID == id {
					return nil
				}
			}
			if len(base.Enemies) == 0 {
				if _, ok := world.GetEnemyConfig(id); ok {
					return nil
				}
			}
			return fmt.Errorf("unknown enemy id: %s", key)
		case configScopeItem:
			for _, it := range base.Items {
				if it.ID == id {
					return nil
				}
			}
			if len(base.Items) == 0 {
				if _, ok := world.GetItemConfig(id); ok {
					return nil
				}
			}
			return fmt.Errorf("unknown item id: %s", key)
		}
	}
	return fmt.Errorf("unsupported config scope: %s", scope)
}

func isMeleeWeaponKey(base ConfigCatalogData, key string) bool {
	id64, err := strconv.ParseUint(key, 10, 32)
	if err != nil {
		return false
	}
	id := uint32(id64)
	for _, w := range base.Weapons {
		if w.ID == id {
			return w.Category == int32(world.WeaponCategoryMelee)
		}
	}
	if world.IsValidWeaponID(id) {
		return world.GetWeaponConfig(id).Category == world.WeaponCategoryMelee
	}
	return false
}

func isZeroSpeedWeaponKey(base ConfigCatalogData, key string) bool {
	id64, err := strconv.ParseUint(key, 10, 32)
	if err != nil {
		return false
	}
	id := uint32(id64)
	for _, w := range base.Weapons {
		if w.ID == id {
			return w.Category == int32(world.WeaponCategoryMelee) || w.FireMode == int32(world.FireBeam)
		}
	}
	if world.IsValidWeaponID(id) {
		w := world.GetWeaponConfig(id)
		return w.Category == world.WeaponCategoryMelee || w.Mode == world.FireBeam
	}
	return false
}

func parseAndValidateScopePatch(scope string, raw json.RawMessage) (map[string]any, error) {
	return parseAndValidateScopePatchWithFlags(scope, raw, false, false)
}

func parseAndValidateScopePatchForItem(scope, key string, base ConfigCatalogData, raw json.RawMessage) (map[string]any, error) {
	isMelee := scope == configScopeWeapon && isMeleeWeaponKey(base, key)
	allowZeroSpeed := scope == configScopeWeapon && isZeroSpeedWeaponKey(base, key)
	return parseAndValidateScopePatchWithFlags(scope, raw, isMelee, allowZeroSpeed)
}

func parseAndValidateScopePatchWithFlags(scope string, raw json.RawMessage, isMelee, allowZeroSpeed bool) (map[string]any, error) {
	if scope == configScopeRuntime {
		ov, err := parseAndValidateRuntimePatch(raw)
		if err != nil {
			return nil, err
		}
		out := make(map[string]any, 2)
		if ov.MinPlayers != nil {
			out["min_players"] = *ov.MinPlayers
		}
		if ov.CoinMultiplier != nil {
			out["coin_multiplier"] = *ov.CoinMultiplier
		}
		return out, nil
	}

	fields, err := decodePatchObject(raw)
	if err != nil {
		return nil, err
	}

	out := make(map[string]any, len(fields))
	for k, v := range fields {
		switch scope {
		case configScopeCharacter:
			switch k {
			case "base_hp":
				iv, err := parseJSONInt(v, 1, 100000)
				if err != nil {
					return nil, fmt.Errorf("character.base_hp: %w", err)
				}
				out[k] = iv
			case "base_shield", "base_energy", "shield_regen_amount":
				iv, err := parseJSONInt(v, 0, 100000)
				if err != nil {
					return nil, fmt.Errorf("character.%s: %w", k, err)
				}
				out[k] = iv
			case "unlock_cost":
				iv, err := parseJSONInt(v, 0, 10000000)
				if err != nil {
					return nil, fmt.Errorf("character.unlock_cost: %w", err)
				}
				out[k] = iv
			case "speed":
				fv, err := parseJSONFloat(v, 0.1, 100.0, false)
				if err != nil {
					return nil, fmt.Errorf("character.speed: %w", err)
				}
				out[k] = fv
			case "shield_regen_delay":
				fv, err := parseJSONFloat(v, 0, 120.0, true)
				if err != nil {
					return nil, fmt.Errorf("character.shield_regen_delay: %w", err)
				}
				out[k] = fv
			case "base_crit":
				fv, err := parseJSONFloat(v, 0, 1.0, true)
				if err != nil {
					return nil, fmt.Errorf("character.base_crit: %w", err)
				}
				out[k] = fv
			default:
				return nil, fmt.Errorf("unsupported character config field: %s", k)
			}

		case configScopeWeapon:
			switch k {
			case "damage":
				iv, err := parseJSONInt(v, 1, 100000)
				if err != nil {
					return nil, fmt.Errorf("weapon.damage: %w", err)
				}
				out[k] = iv
			case "energy_cost", "shop_price":
				iv, err := parseJSONInt(v, 0, 100000)
				if err != nil {
					return nil, fmt.Errorf("weapon.%s: %w", k, err)
				}
				out[k] = iv
			case "bounce_count":
				iv, err := parseJSONInt(v, world.WeaponBounceCountMin, world.WeaponBounceCountMax)
				if err != nil {
					return nil, fmt.Errorf("weapon.%s: %w", k, err)
				}
				out[k] = iv
			case "pellet_count":
				minPellet := 1
				if isMelee {
					minPellet = 0
				}
				iv, err := parseJSONInt(v, minPellet, 100)
				if err != nil {
					return nil, fmt.Errorf("weapon.%s: %w", k, err)
				}
				out[k] = iv
			case "pierce_count":
				iv, err := parseJSONInt(v, 1, 100)
				if err != nil {
					return nil, fmt.Errorf("weapon.%s: %w", k, err)
				}
				out[k] = iv
			case "cooldown_sec", "range":
				fv, err := parseJSONFloat(v, 0.01, 1000.0, false)
				if err != nil {
					return nil, fmt.Errorf("weapon.%s: %w", k, err)
				}
				out[k] = fv
			case "projectile_speed":
				minSpeed := 0.01
				allowZero := false
				if isMelee || allowZeroSpeed {
					minSpeed = 0
					allowZero = true
				}
				fv, err := parseJSONFloat(v, minSpeed, 1000.0, allowZero)
				if err != nil {
					return nil, fmt.Errorf("weapon.%s: %w", k, err)
				}
				out[k] = fv
			case "spread_deg":
				fv, err := parseJSONFloat(v, 0, 360.0, true)
				if err != nil {
					return nil, fmt.Errorf("weapon.%s: %w", k, err)
				}
				out[k] = fv
			case "inaccuracy_deg":
				fv, err := parseJSONFloat(v, world.WeaponInaccuracyDegMin, world.WeaponInaccuracyDegMax, true)
				if err != nil {
					return nil, fmt.Errorf("weapon.%s: %w", k, err)
				}
				out[k] = fv
			case "melee_arc_deg":
				fv, err := parseJSONFloat(v, world.WeaponMeleeArcDegMin, world.WeaponMeleeArcDegMax, true)
				if err != nil {
					return nil, fmt.Errorf("weapon.%s: %w", k, err)
				}
				out[k] = fv
			case "crit_rate":
				fv, err := parseJSONFloat(v, world.WeaponCritRateMin, world.WeaponCritRateMax, true)
				if err != nil {
					return nil, fmt.Errorf("weapon.crit_rate: %w", err)
				}
				out[k] = fv
			case "splash_radius":
				fv, err := parseJSONFloat(v, 0, 100.0, true)
				if err != nil {
					return nil, fmt.Errorf("weapon.%s: %w", k, err)
				}
				out[k] = fv
			case "melee_half_width":
				fv, err := parseJSONFloat(v, world.WeaponMeleeHalfWidthMin, world.WeaponMeleeHalfWidthMax, true)
				if err != nil {
					return nil, fmt.Errorf("weapon.%s: %w", k, err)
				}
				out[k] = fv
			case "lunge_distance":
				fv, err := parseJSONFloat(v, world.WeaponLungeDistanceMin, world.WeaponLungeDistanceMax, true)
				if err != nil {
					return nil, fmt.Errorf("weapon.%s: %w", k, err)
				}
				out[k] = fv
			case "knockback_force":
				fv, err := parseJSONFloat(v, world.WeaponKnockbackForceMin, world.WeaponKnockbackForceMax, true)
				if err != nil {
					return nil, fmt.Errorf("weapon.%s: %w", k, err)
				}
				out[k] = fv
			case "chain_radius":
				fv, err := parseJSONFloat(v, world.WeaponChainRadiusMin, world.WeaponChainRadiusMax, true)
				if err != nil {
					return nil, fmt.Errorf("weapon.%s: %w", k, err)
				}
				out[k] = fv
			case "homing_turn_rate_deg":
				fv, err := parseJSONFloat(v, world.WeaponHomingTurnRateDegMin, world.WeaponHomingTurnRateDegMax, true)
				if err != nil {
					return nil, fmt.Errorf("weapon.homing_turn_rate_deg: %w", err)
				}
				out[k] = fv
			case "charge_max_sec":
				fv, err := parseJSONFloat(v, world.WeaponChargeMaxSecMin, world.WeaponChargeMaxSecMax, true)
				if err != nil {
					return nil, fmt.Errorf("weapon.charge_max_sec: %w", err)
				}
				out[k] = fv
			case "element_type":
				iv, err := parseJSONInt(v, 0, world.WeaponElementMaskMax)
				if err != nil {
					return nil, fmt.Errorf("weapon.element_type: %w", err)
				}
				out[k] = iv
			case "special_value":
				fv, err := parseJSONFloat(v, world.WeaponSpecialValueMin, world.WeaponSpecialValueMax, true)
				if err != nil {
					return nil, fmt.Errorf("weapon.special_value: %w", err)
				}
				out[k] = fv
			case "can_destroy_bullets":
				bv, err := parseJSONBool(v)
				if err != nil {
					return nil, fmt.Errorf("weapon.can_destroy_bullets: %w", err)
				}
				out[k] = bv
			default:
				return nil, fmt.Errorf("unsupported weapon config field: %s", k)
			}

		case configScopeEnemy:
			switch k {
			case "max_hp":
				iv, err := parseJSONInt(v, 1, 1000000)
				if err != nil {
					return nil, fmt.Errorf("enemy.max_hp: %w", err)
				}
				out[k] = iv
			case "damage":
				iv, err := parseJSONInt(v, 0, 100000)
				if err != nil {
					return nil, fmt.Errorf("enemy.damage: %w", err)
				}
				out[k] = iv
			case "speed", "attack_range":
				fv, err := parseJSONFloat(v, 0, 1000.0, true)
				if err != nil {
					return nil, fmt.Errorf("enemy.%s: %w", k, err)
				}
				out[k] = fv
			case "attack_cooldown":
				fv, err := parseJSONFloat(v, 0.05, 120.0, false)
				if err != nil {
					return nil, fmt.Errorf("enemy.attack_cooldown: %w", err)
				}
				out[k] = fv
			default:
				return nil, fmt.Errorf("unsupported enemy config field: %s", k)
			}

		case configScopeItem:
			switch k {
			case "effect_value", "secondary_effect_value", "shop_price":
				iv, err := parseJSONInt(v, 0, 100000)
				if err != nil {
					return nil, fmt.Errorf("item.%s: %w", k, err)
				}
				out[k] = iv
			default:
				return nil, fmt.Errorf("unsupported item config field: %s", k)
			}

		default:
			return nil, fmt.Errorf("unsupported config scope: %s", scope)
		}
	}
	return out, nil
}

func decodePatchObject(raw json.RawMessage) (map[string]json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, errors.New("patch must be a non-empty JSON object")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &fields); err != nil {
		return nil, errors.New("patch must be a valid JSON object")
	}
	if len(fields) == 0 {
		return nil, errors.New("patch must contain at least one field")
	}
	return fields, nil
}

func parseJSONInt(raw json.RawMessage, minVal, maxVal int) (int, error) {
	var num float64
	if err := json.Unmarshal(raw, &num); err != nil || math.IsNaN(num) || math.IsInf(num, 0) || math.Trunc(num) != num {
		return 0, fmt.Errorf("must be an integer in [%d, %d]", minVal, maxVal)
	}
	iv := int(num)
	if iv < minVal || iv > maxVal {
		return 0, fmt.Errorf("must be in [%d, %d]", minVal, maxVal)
	}
	return iv, nil
}

func parseJSONBool(raw json.RawMessage) (bool, error) {
	var b bool
	if err := json.Unmarshal(raw, &b); err != nil {
		return false, errors.New("must be a boolean")
	}
	return b, nil
}

func parseJSONFloat(raw json.RawMessage, minVal, maxVal float64, allowZero bool) (float64, error) {
	var num float64
	if err := json.Unmarshal(raw, &num); err != nil || math.IsNaN(num) || math.IsInf(num, 0) {
		return 0, fmt.Errorf("must be a finite number in [%.2f, %.2f]", minVal, maxVal)
	}
	if (!allowZero && num <= 0) || num < minVal || num > maxVal {
		return 0, fmt.Errorf("must be in [%.2f, %.2f]", minVal, maxVal)
	}
	return num, nil
}

func parseAndValidateRuntimePatch(raw json.RawMessage) (RuntimeParamsOverride, error) {
	fields, err := decodePatchObject(raw)
	if err != nil {
		return RuntimeParamsOverride{}, err
	}

	var out RuntimeParamsOverride
	for k, v := range fields {
		switch k {
		case "min_players":
			iv, err := parseJSONInt(v, minPlayersLower, minPlayersUpper)
			if err != nil {
				return RuntimeParamsOverride{}, fmt.Errorf("min_players %w", err)
			}
			out.MinPlayers = &iv
		case "coin_multiplier":
			num, err := parseJSONFloat(v, coinMultiplierLower, coinMultiplierUpper, false)
			if err != nil {
				return RuntimeParamsOverride{}, fmt.Errorf("coin_multiplier %w", err)
			}
			out.CoinMultiplier = &num
		default:
			return RuntimeParamsOverride{}, fmt.Errorf("unsupported runtime config field: %s", k)
		}
	}
	return out, nil
}
