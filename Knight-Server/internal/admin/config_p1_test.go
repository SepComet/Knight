package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
)

type fakeConfigCatalog struct {
	mu          sync.Mutex
	base        ConfigCatalogData
	effective   ConfigCatalogData
	version     uint64
	rejectErr   error
	applyCalled int
}

func newFakeConfigCatalog() *fakeConfigCatalog {
	srv := NewServer(DefaultConfig(), Deps{})
	base := srv.defaultWorldCatalogData(RuntimeParams{MinPlayers: 2, CoinMultiplier: 1.0})
	srv.Close()
	return &fakeConfigCatalog{
		base:      base,
		effective: cloneCatalogData(base),
		version:   1,
	}
}

func cloneCatalogData(in ConfigCatalogData) ConfigCatalogData {
	out := ConfigCatalogData{
		Runtime:    in.Runtime,
		Characters: append([]CharacterConfigItem(nil), in.Characters...),
		Weapons:    append([]WeaponConfigItem(nil), in.Weapons...),
		Enemies:    append([]EnemyConfigItem(nil), in.Enemies...),
		Items:      append([]ItemConfigItem(nil), in.Items...),
	}
	return out
}

func (f *fakeConfigCatalog) BaseCatalog() ConfigCatalogData {
	f.mu.Lock()
	defer f.mu.Unlock()
	return cloneCatalogData(f.base)
}

func (f *fakeConfigCatalog) EffectiveCatalog() ConfigCatalogData {
	f.mu.Lock()
	defer f.mu.Unlock()
	return cloneCatalogData(f.effective)
}

func (f *fakeConfigCatalog) ValidateAndApply(overrides []RuntimeOverrideRow) (uint64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.applyCalled++
	if f.rejectErr != nil {
		return f.version, f.rejectErr
	}
	next := cloneCatalogData(f.base)
	for _, row := range overrides {
		var patch map[string]float64
		if err := json.Unmarshal(row.PatchJSON, &patch); err != nil {
			return f.version, err
		}
		switch row.Scope {
		case configScopeRuntime:
			if v, ok := patch["min_players"]; ok {
				next.Runtime.MinPlayers = int(v)
			}
			if v, ok := patch["coin_multiplier"]; ok {
				next.Runtime.CoinMultiplier = v
			}
		case configScopeCharacter:
			id, _ := strconv.ParseUint(row.ItemKey, 10, 32)
			for i := range next.Characters {
				if next.Characters[i].ID == uint32(id) {
					if v, ok := patch["base_hp"]; ok {
						next.Characters[i].BaseHP = int32(v)
					}
					if v, ok := patch["speed"]; ok {
						next.Characters[i].Speed = float32(v)
					}
					if v, ok := patch["unlock_cost"]; ok {
						next.Characters[i].UnlockCost = uint64(v)
					}
				}
			}
		case configScopeWeapon:
			id, _ := strconv.ParseUint(row.ItemKey, 10, 32)
			for i := range next.Weapons {
				if next.Weapons[i].ID == uint32(id) {
					if v, ok := patch["damage"]; ok {
						next.Weapons[i].Damage = int32(v)
					}
					if v, ok := patch["energy_cost"]; ok {
						next.Weapons[i].EnergyCost = int32(v)
					}
					if v, ok := patch["pellet_count"]; ok {
						next.Weapons[i].PelletCount = int(v)
					}
				}
			}
		case configScopeEnemy:
			id, _ := strconv.ParseUint(row.ItemKey, 10, 32)
			for i := range next.Enemies {
				if next.Enemies[i].ID == uint32(id) {
					if v, ok := patch["max_hp"]; ok {
						next.Enemies[i].MaxHP = int32(v)
					}
					if v, ok := patch["attack_cooldown"]; ok {
						next.Enemies[i].AttackCooldown = float32(v)
					}
				}
			}
		case configScopeItem:
			id, _ := strconv.ParseUint(row.ItemKey, 10, 32)
			for i := range next.Items {
				if next.Items[i].ID == uint32(id) {
					if v, ok := patch["effect_value"]; ok {
						next.Items[i].EffectValue = int32(v)
					}
					if v, ok := patch["shop_price"]; ok {
						next.Items[i].ShopPrice = uint32(v)
					}
				}
			}
		}
	}
	f.effective = next
	f.version++
	return f.version, nil
}

type failingUpsertStore struct {
	*fakeStore
	failUpsert bool
}

func (s *failingUpsertStore) UpsertRuntimeOverrideTx(ctx context.Context, in UpsertOverrideInput) (uint32, error) {
	if s.failUpsert {
		return 0, errors.New("simulated db error")
	}
	return s.fakeStore.UpsertRuntimeOverrideTx(ctx, in)
}

func TestConfigP1_FiveScopesPutDeleteClearExportAndSync(t *testing.T) {
	st := &failingUpsertStore{fakeStore: newFakeStore()}
	cat := newFakeConfigCatalog()
	rcfg := &fakeRuntimeConfig{minPlayers: 2, coinMultiplier: 1.0}

	cfg := DefaultConfig()
	srv := NewServer(cfg, Deps{
		Store:         st,
		RuntimeConfig: rcfg,
		ConfigCatalog: cat,
	})
	defer srv.Close()
	h := srv.Handler()
	tok := loginAdmin(t, h, cfg.Username, cfg.Password)

	// 1. GET /api/admin/config returns all 5 domains in base, overrides, effective.
	rec := doReq(t, h, http.MethodGet, "/api/admin/config", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET config: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	c0 := decodeMap(t, rec)
	base := c0["base"].(map[string]any)
	if len(base["characters"].([]any)) != 6 || len(base["weapons"].([]any)) != 23 ||
		len(base["enemies"].([]any)) != 18 || len(base["items"].([]any)) != 10 {
		t.Fatalf("unexpected base catalog counts: chars=%d weapons=%d enemies=%d items=%d",
			len(base["characters"].([]any)), len(base["weapons"].([]any)),
			len(base["enemies"].([]any)), len(base["items"].([]any)))
	}
	// Verify C3 weapon fields are present in GET /api/admin/config response.
	var foundMelee14 bool
	for _, rawW := range base["weapons"].([]any) {
		wm := rawW.(map[string]any)
		if wm["id"] == float64(14) {
			foundMelee14 = true
			for _, field := range []string{"category", "fire_mode", "inaccuracy_deg", "crit_rate", "bounce_count", "can_destroy_bullets", "melee_arc_deg", "melee_half_width", "lunge_distance", "knockback_force", "chain_radius", "homing_turn_rate_deg"} {
				if _, ok := wm[field]; !ok {
					t.Fatalf("weapon 14 missing C3 field %q: %v", field, wm)
				}
			}
		}
	}
	if !foundMelee14 {
		t.Fatal("weapon 14 missing from admin base catalog")
	}
	ovs := c0["overrides"].(map[string]any)
	for _, scope := range []string{"runtime", "character", "weapon", "enemy", "item"} {
		if _, ok := ovs[scope].(map[string]any); !ok {
			t.Fatalf("expected non-null overrides.%s object, got %#v", scope, ovs[scope])
		}
	}

	// 2. Read-only Luban scopes (character / weapon / enemy / item) MUST return 410 Gone on PUT and DELETE.
	readOnlyPaths := []string{
		"/api/admin/config/character/1",
		"/api/admin/config/weapon/4",
		"/api/admin/config/enemy/101",
		"/api/admin/config/item/2",
	}
	for _, path := range readOnlyPaths {
		if rec := doReq(t, h, http.MethodPut, path, tok, map[string]any{"patch": map[string]any{"damage": 99}, "reason": "x"}); rec.Code != http.StatusGone {
			t.Fatalf("PUT read-only %s: expected 410 Gone, got %d (%s)", path, rec.Code, rec.Body.String())
		}
		if rec := doReq(t, h, http.MethodDelete, path, tok, map[string]any{"reason": "x"}); rec.Code != http.StatusGone {
			t.Fatalf("DELETE read-only %s: expected 410 Gone, got %d (%s)", path, rec.Code, rec.Body.String())
		}
	}

	// 2b. Validation errors on unknown scope & runtime/global -> 400.
	badPuts := []struct {
		path string
		body map[string]any
	}{
		{"/api/admin/config/unknown/1", map[string]any{"patch": map[string]any{"a": 1}, "reason": "x"}},
		{"/api/admin/config/runtime/notglobal", map[string]any{"patch": map[string]any{"min_players": 1}, "reason": "x"}},
		{"/api/admin/config/runtime/global", map[string]any{"patch": map[string]any{"min_players": 0}, "reason": "x"}},
		{"/api/admin/config/runtime/global", map[string]any{"patch": map[string]any{"coin_multiplier": 10.5}, "reason": "x"}},
	}
	for _, bp := range badPuts {
		if rec := doReq(t, h, http.MethodPut, bp.path, tok, bp.body); rec.Code != http.StatusBadRequest {
			t.Fatalf("bad PUT %s: expected 400, got %d (%s)", bp.path, rec.Code, rec.Body.String())
		}
	}

	// 3. PUT on runtime/global works (with partial merge).
	puts := []struct {
		path   string
		patch  map[string]any
		reason string
	}{
		{"/api/admin/config/runtime/global", map[string]any{"min_players": 1}, "单人活动"},
		{"/api/admin/config/runtime/global", map[string]any{"coin_multiplier": 2.0}, "双倍蓝币(保留单人)"},
	}
	for _, p := range puts {
		rec := doReq(t, h, http.MethodPut, p.path, tok, map[string]any{"patch": p.patch, "reason": p.reason})
		if rec.Code != http.StatusOK {
			t.Fatalf("PUT %s: expected 200, got %d (%s)", p.path, rec.Code, rec.Body.String())
		}
		m := decodeMap(t, rec)
		for _, k := range []string{"config_version", "base", "overrides", "effective"} {
			if _, ok := m[k]; !ok {
				t.Fatalf("PUT %s missing key %q in response", p.path, k)
			}
		}
	}

	// Verify partial merge preserved min_players=1 AND coin_multiplier=2.0.
	rec = doReq(t, h, http.MethodGet, "/api/admin/config", tok, nil)
	full := decodeMap(t, rec)
	rtOv := full["overrides"].(map[string]any)["runtime"].(map[string]any)
	if rtOv["min_players"] != float64(1) || rtOv["coin_multiplier"] != float64(2.0) {
		t.Fatalf("expected merged runtime override {min_players:1, coin_multiplier:2.0}, got %v", rtOv)
	}
	if rcfg.MinPlayers() != 1 || rcfg.CoinMultiplier() != 2.0 {
		t.Fatalf("expected live RuntimeConfigApplier updated to 1 / 2.0, got %d / %v", rcfg.MinPlayers(), rcfg.CoinMultiplier())
	}

	// 4. Rollback test: if Store fails on runtime/global, in-memory catalog rolls back cleanly.
	st.failUpsert = true
	rec = doReq(t, h, http.MethodPut, "/api/admin/config/runtime/global", tok, map[string]any{
		"patch":  map[string]any{"min_players": 4},
		"reason": "should fail & rollback",
	})
	st.failUpsert = false
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("failing store upsert: expected 500, got %d", rec.Code)
	}
	if cat.EffectiveCatalog().Runtime.MinPlayers != 1 {
		t.Fatalf("expected runtime min_players rolled back to 1, got %d", cat.EffectiveCatalog().Runtime.MinPlayers)
	}

	// 5. Seed a legacy enemy override directly in Store to verify SSOT ignores non-runtime rows.
	_, _ = st.fakeStore.UpsertRuntimeOverrideTx(context.Background(), UpsertOverrideInput{
		Scope:     configScopeEnemy,
		Key:       "101",
		PatchJSON: json.RawMessage(`{"max_hp":9999}`),
		Operator:  "legacy",
		Reason:    "legacy row",
	})

	// GET /api/admin/config/export-patch only exports runtime overrides (ignores legacy Luban rows).
	expRec := doReq(t, h, http.MethodGet, "/api/admin/config/export-patch", tok, nil)
	if expRec.Code != http.StatusOK {
		t.Fatalf("export-patch: expected 200, got %d (%s)", expRec.Code, expRec.Body.String())
	}
	cd := expRec.Header().Get("Content-Disposition")
	if !strings.Contains(cd, `attachment; filename="overrides-patch.json"`) {
		t.Fatalf("unexpected Content-Disposition: %q", cd)
	}
	exp := decodeMap(t, expRec)
	expItems := exp["overrides"].([]any)
	if len(expItems) != 1 {
		t.Fatalf("expected 1 exported runtime override, got %d: %v", len(expItems), expItems)
	}
	if exp["exported_at"] == "" || exp["config_version"] == nil {
		t.Fatalf("missing exported_at/config_version in export-patch: %v", exp)
	}

	// 6. Startup SyncRuntimeConfig restores runtime/global and IGNORES legacy Luban table overrides!
	catFresh := newFakeConfigCatalog()
	rcfgFresh := &fakeRuntimeConfig{minPlayers: 2, coinMultiplier: 1.0}
	srvFresh := NewServer(DefaultConfig(), Deps{
		Store:         st,
		RuntimeConfig: rcfgFresh,
		ConfigCatalog: catFresh,
	})
	defer srvFresh.Close()
	if err := srvFresh.SyncRuntimeConfig(context.Background()); err != nil {
		t.Fatalf("SyncRuntimeConfig: %v", err)
	}
	if rcfgFresh.MinPlayers() != 1 || rcfgFresh.CoinMultiplier() != 2.0 {
		t.Fatalf("fresh applier not synced: %d / %v", rcfgFresh.MinPlayers(), rcfgFresh.CoinMultiplier())
	}
	for _, e := range catFresh.EffectiveCatalog().Enemies {
		if e.ID == 101 && e.MaxHP == 9999 {
			t.Fatalf("SyncRuntimeConfig MUST ignore legacy enemy/101 override to protect Luban SSOT")
		}
	}

	// 7. DELETE /api/admin/config/runtime/global restores runtime defaults.
	delRec := doReq(t, h, http.MethodDelete, "/api/admin/config/runtime/global", tok, map[string]any{"reason": "还原运行参数"})
	if delRec.Code != http.StatusOK {
		t.Fatalf("DELETE runtime/global: expected 200, got %d (%s)", delRec.Code, delRec.Body.String())
	}
	if rcfg.MinPlayers() != 2 || rcfg.CoinMultiplier() != 1.0 {
		t.Fatalf("expected live RuntimeConfigApplier restored to {2, 1.0}, got %d / %v", rcfg.MinPlayers(), rcfg.CoinMultiplier())
	}

	// 8. Re-apply runtime override, then DELETE /api/admin/config clears overrides + writes audit log.
	_ = doReq(t, h, http.MethodPut, "/api/admin/config/runtime/global", tok, map[string]any{
		"patch":  map[string]any{"min_players": 1},
		"reason": "re-apply",
	})
	clearRec := doReq(t, h, http.MethodDelete, "/api/admin/config", tok, map[string]any{"reason": "全部回滚默认"})
	if clearRec.Code != http.StatusOK {
		t.Fatalf("DELETE all config: expected 200, got %d (%s)", clearRec.Code, clearRec.Body.String())
	}
	clearMap := decodeMap(t, clearRec)
	clearOvs := clearMap["overrides"].(map[string]any)
	for _, scope := range []string{"runtime", "character", "weapon", "enemy", "item"} {
		if len(clearOvs[scope].(map[string]any)) != 0 {
			t.Fatalf("expected empty overrides.%s after clear all, got %v", scope, clearOvs[scope])
		}
	}
	if rcfg.MinPlayers() != 2 || rcfg.CoinMultiplier() != 1.0 {
		t.Fatalf("expected live RuntimeConfigApplier restored to base {2, 1.0}, got %d / %v", rcfg.MinPlayers(), rcfg.CoinMultiplier())
	}
	if st.lastAudit().Action != "clear_all_config" || st.lastAudit().TargetID != "all" || st.lastAudit().Reason != "全部回滚默认" {
		t.Fatalf("unexpected clear_all_config audit: %+v", st.lastAudit())
	}
}

func TestP1DegradedNilDependencies(t *testing.T) {
	cfg := DefaultConfig()
	srv := NewServer(cfg, Deps{})
	defer srv.Close()
	h := srv.Handler()
	tok := loginAdmin(t, h, cfg.Username, cfg.Password)

	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/admin/stream/rooms/1"},
		{http.MethodPost, "/api/admin/rooms/1/gm"},
		{http.MethodPost, "/api/admin/seed/inspect"},
		{http.MethodPost, "/api/admin/seed/benchmark"},
		{http.MethodDelete, "/api/admin/config"},
	} {
		rec := doReq(t, h, tc.method, tc.path, tok, nil)
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s %s with nil deps: expected 503, got %d (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// export-patch degrades gracefully to empty overrides list when Store is nil.
	rec := doReq(t, h, http.MethodGet, "/api/admin/config/export-patch", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET export-patch nil deps: expected 200, got %d", rec.Code)
	}
}

func TestConfigP1_D2WeaponFieldsWhitelistValidation(t *testing.T) {
	cat := newFakeConfigCatalog()
	base := cat.BaseCatalog()

	// 1. Valid D2 weapon patch values (including boundary values) must pass whitelist validation.
	validCases := []struct {
		key   string
		patch string
	}{
		{"15", `{"charge_max_sec": 0.9, "element_type": 0, "special_value": 2.2}`},
		{"15", `{"charge_max_sec": 10.0, "element_type": 31, "special_value": 100.0}`},
		{"16", `{"charge_max_sec": 0, "element_type": 4, "special_value": 0, "projectile_speed": 0}`},
	}
	for _, tc := range validCases {
		got, err := parseAndValidateScopePatchForItem(configScopeWeapon, tc.key, base, json.RawMessage(tc.patch))
		if err != nil {
			t.Fatalf("expected valid D2 weapon patch key=%s patch=%s to pass, got err=%v", tc.key, tc.patch, err)
		}
		if _, ok := got["charge_max_sec"]; !ok {
			t.Fatalf("missing charge_max_sec in parsed patch: %v", got)
		}
		if _, ok := got["element_type"]; !ok {
			t.Fatalf("missing element_type in parsed patch: %v", got)
		}
		if _, ok := got["special_value"]; !ok {
			t.Fatalf("missing special_value in parsed patch: %v", got)
		}
	}

	// 2. Out-of-range / wrong-type D2 weapon patch values must be rejected.
	invalidCases := []struct {
		name  string
		patch string
	}{
		{"charge_max_sec negative", `{"charge_max_sec": -0.1}`},
		{"charge_max_sec > 10", `{"charge_max_sec": 10.1}`},
		{"element_type negative", `{"element_type": -1}`},
		{"element_type > 31", `{"element_type": 32}`},
		{"element_type float", `{"element_type": 1.5}`},
		{"special_value negative", `{"special_value": -0.01}`},
		{"special_value > 100", `{"special_value": 100.1}`},
	}
	for _, tc := range invalidCases {
		if _, err := parseAndValidateScopePatchForItem(configScopeWeapon, "15", base, json.RawMessage(tc.patch)); err == nil {
			t.Fatalf("expected invalid D2 weapon patch (%s: %s) to be rejected", tc.name, tc.patch)
		}
	}
}
