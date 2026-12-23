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
	if len(base["characters"].([]any)) != 4 || len(base["weapons"].([]any)) != 14 ||
		len(base["enemies"].([]any)) != 9 || len(base["items"].([]any)) != 10 {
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

	// 2. Validation errors across scopes -> 400.
	badPuts := []struct {
		path string
		body map[string]any
	}{
		{"/api/admin/config/unknown/1", map[string]any{"patch": map[string]any{"a": 1}, "reason": "x"}},
		{"/api/admin/config/runtime/notglobal", map[string]any{"patch": map[string]any{"min_players": 1}, "reason": "x"}},
		{"/api/admin/config/character/99", map[string]any{"patch": map[string]any{"base_hp": 100}, "reason": "x"}},
		{"/api/admin/config/character/01", map[string]any{"patch": map[string]any{"base_hp": 100}, "reason": "x"}},
		{"/api/admin/config/character/1", map[string]any{"patch": map[string]any{"base_hp": 0}, "reason": "x"}},
		{"/api/admin/config/character/1", map[string]any{"patch": map[string]any{"bad_field": 1}, "reason": "x"}},
		{"/api/admin/config/weapon/99", map[string]any{"patch": map[string]any{"damage": 10}, "reason": "x"}},
		{"/api/admin/config/weapon/4", map[string]any{"patch": map[string]any{"damage": -5}, "reason": "x"}},
		{"/api/admin/config/weapon/4", map[string]any{"patch": map[string]any{"pellet_count": 0}, "reason": "x"}},
		{"/api/admin/config/weapon/7", map[string]any{"patch": map[string]any{"bounce_count": -1}, "reason": "x"}},
		{"/api/admin/config/weapon/7", map[string]any{"patch": map[string]any{"bounce_count": 100001}, "reason": "x"}},
		{"/api/admin/config/weapon/9", map[string]any{"patch": map[string]any{"homing_turn_rate_deg": -0.1}, "reason": "x"}},
		{"/api/admin/config/weapon/9", map[string]any{"patch": map[string]any{"homing_turn_rate_deg": 1080.1}, "reason": "x"}},
		{"/api/admin/config/weapon/11", map[string]any{"patch": map[string]any{"knockback_force": -0.1}, "reason": "x"}},
		{"/api/admin/config/weapon/11", map[string]any{"patch": map[string]any{"knockback_force": 100.1}, "reason": "x"}},
		{"/api/admin/config/weapon/13", map[string]any{"patch": map[string]any{"lunge_distance": -0.1}, "reason": "x"}},
		{"/api/admin/config/weapon/13", map[string]any{"patch": map[string]any{"lunge_distance": 100.1}, "reason": "x"}},
		{"/api/admin/config/weapon/11", map[string]any{"patch": map[string]any{"melee_arc_deg": -0.1}, "reason": "x"}},
		{"/api/admin/config/weapon/11", map[string]any{"patch": map[string]any{"melee_arc_deg": 360.1}, "reason": "x"}},
		{"/api/admin/config/weapon/13", map[string]any{"patch": map[string]any{"melee_half_width": -0.1}, "reason": "x"}},
		{"/api/admin/config/weapon/13", map[string]any{"patch": map[string]any{"melee_half_width": 100.1}, "reason": "x"}},
		{"/api/admin/config/weapon/14", map[string]any{"patch": map[string]any{"chain_radius": -0.1}, "reason": "x"}},
		{"/api/admin/config/weapon/14", map[string]any{"patch": map[string]any{"chain_radius": 100.1}, "reason": "x"}},
		{"/api/admin/config/weapon/1", map[string]any{"patch": map[string]any{"inaccuracy_deg": -0.1}, "reason": "x"}},
		{"/api/admin/config/weapon/1", map[string]any{"patch": map[string]any{"inaccuracy_deg": 360.1}, "reason": "x"}},
		{"/api/admin/config/weapon/1", map[string]any{"patch": map[string]any{"crit_rate": -0.01}, "reason": "x"}},
		{"/api/admin/config/weapon/1", map[string]any{"patch": map[string]any{"crit_rate": 1.01}, "reason": "x"}},
		{"/api/admin/config/enemy/50", map[string]any{"patch": map[string]any{"max_hp": 100}, "reason": "x"}},
		{"/api/admin/config/enemy/101", map[string]any{"patch": map[string]any{"attack_cooldown": 0}, "reason": "x"}},
		{"/api/admin/config/item/99", map[string]any{"patch": map[string]any{"shop_price": 10}, "reason": "x"}},
		{"/api/admin/config/item/2", map[string]any{"patch": map[string]any{"effect_value": -1}, "reason": "x"}},
	}
	for _, bp := range badPuts {
		if rec := doReq(t, h, http.MethodPut, bp.path, tok, bp.body); rec.Code != http.StatusBadRequest {
			t.Fatalf("bad PUT %s: expected 400, got %d (%s)", bp.path, rec.Code, rec.Body.String())
		}
	}

	// 3. PUT across all 5 scopes!
	puts := []struct {
		path   string
		patch  map[string]any
		reason string
	}{
		{"/api/admin/config/runtime/global", map[string]any{"min_players": 1, "coin_multiplier": 2.0}, "单人活动"},
		{"/api/admin/config/character/1", map[string]any{"base_hp": 150, "speed": 5.5}, "骑士加强"},
		{"/api/admin/config/weapon/4", map[string]any{"damage": 45}, "榴弹增伤"},
		{"/api/admin/config/weapon/4", map[string]any{"energy_cost": 2}, "榴弹降耗(保留增伤)"},
		{"/api/admin/config/enemy/101", map[string]any{"max_hp": 600, "attack_cooldown": 1.4}, "Boss增强"},
		{"/api/admin/config/item/2", map[string]any{"effect_value": 100, "shop_price": 25}, "大血瓶促销"},
	}
	for _, p := range puts {
		rec := doReq(t, h, http.MethodPut, p.path, tok, map[string]any{"patch": p.patch, "reason": p.reason})
		if rec.Code != http.StatusOK {
			t.Fatalf("PUT %s: expected 200, got %d (%s)", p.path, rec.Code, rec.Body.String())
		}
		m := decodeMap(t, rec)
		// Full {config_version, base, overrides, effective} returned on mutation.
		for _, k := range []string{"config_version", "base", "overrides", "effective"} {
			if _, ok := m[k]; !ok {
				t.Fatalf("PUT %s missing key %q in response", p.path, k)
			}
		}
	}

	// Verify partial merge on weapon/4 preserved damage=45 AND energy_cost=2.
	rec = doReq(t, h, http.MethodGet, "/api/admin/config", tok, nil)
	full := decodeMap(t, rec)
	w4Ov := full["overrides"].(map[string]any)["weapon"].(map[string]any)["4"].(map[string]any)
	if w4Ov["damage"] != float64(45) || w4Ov["energy_cost"] != float64(2) {
		t.Fatalf("expected merged weapon/4 override {damage:45, energy_cost:2}, got %v", w4Ov)
	}
	if rcfg.MinPlayers() != 1 || rcfg.CoinMultiplier() != 2.0 {
		t.Fatalf("expected live RuntimeConfigApplier updated to 1 / 2.0, got %d / %v", rcfg.MinPlayers(), rcfg.CoinMultiplier())
	}

	// 4. Rollback test: if Store fails, in-memory catalog rolls back cleanly.
	st.failUpsert = true
	rec = doReq(t, h, http.MethodPut, "/api/admin/config/weapon/4", tok, map[string]any{
		"patch":  map[string]any{"damage": 999},
		"reason": "should fail & rollback",
	})
	st.failUpsert = false
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("failing store upsert: expected 500, got %d", rec.Code)
	}
	for _, w := range cat.EffectiveCatalog().Weapons {
		if w.ID == 4 && w.Damage != 45 {
			t.Fatalf("expected weapon 4 rolled back to damage=45, got %d", w.Damage)
		}
	}

	// 5. GET /api/admin/config/export-patch downloads JSON attachment with all 5 overrides sorted.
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
	if len(expItems) != 5 {
		t.Fatalf("expected 5 exported overrides across all 5 scopes, got %d: %v", len(expItems), expItems)
	}
	if exp["exported_at"] == "" || exp["config_version"] == nil {
		t.Fatalf("missing exported_at/config_version in export-patch: %v", exp)
	}

	// 6. Startup SyncRuntimeConfig restores all 5 scopes into a fresh ConfigCatalog + RuntimeConfigApplier!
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
	effFresh := catFresh.EffectiveCatalog()
	foundBoss := false
	for _, e := range effFresh.Enemies {
		if e.ID == 101 && e.MaxHP == 600 {
			foundBoss = true
		}
	}
	if !foundBoss {
		t.Fatalf("SyncRuntimeConfig did not restore enemy/101 max_hp=600")
	}

	// 7. DELETE /api/admin/config/weapon/4 restores weapon 4 to base while keeping other scopes.
	delRec := doReq(t, h, http.MethodDelete, "/api/admin/config/weapon/4", tok, map[string]any{"reason": "还原榴弹"})
	if delRec.Code != http.StatusOK {
		t.Fatalf("DELETE weapon/4: expected 200, got %d (%s)", delRec.Code, delRec.Body.String())
	}
	delMap := decodeMap(t, delRec)
	if len(delMap["overrides"].(map[string]any)["weapon"].(map[string]any)) != 0 {
		t.Fatalf("expected weapon overrides cleared after DELETE")
	}
	if len(delMap["overrides"].(map[string]any)["enemy"].(map[string]any)) != 1 {
		t.Fatalf("expected enemy overrides preserved after DELETE weapon/4")
	}

	// 8. DELETE /api/admin/config clears ALL overrides across all scopes + writes audit log.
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
