package admin

import (
	"net/http"
	"testing"
	"time"
)

func TestAdminTokenStore_LifecycleAndTTL(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	ts := NewAdminTokenStore(10 * time.Minute)
	ts.nowFn = func() time.Time { return now }

	tok, exp := ts.Create("admin")
	if tok == "" || len(tok) != 64 {
		t.Fatalf("expected 64-char hex token, got %q", tok)
	}
	if !exp.Equal(now.Add(10 * time.Minute)) {
		t.Fatalf("unexpected expiresAt: %v", exp)
	}
	if ts.Len() != 1 {
		t.Fatalf("expected Len=1, got %d", ts.Len())
	}

	op, _, ok := ts.Lookup(tok)
	if !ok || op != "admin" {
		t.Fatalf("expected valid token for admin, got ok=%v op=%q", ok, op)
	}

	// Advance past TTL -> must expire and evict.
	now = now.Add(10 * time.Minute)
	if _, _, ok := ts.Lookup(tok); ok {
		t.Fatalf("expected token expired at exact TTL boundary")
	}
	if ts.Len() != 0 {
		t.Fatalf("expected Len=0 after expiry, got %d", ts.Len())
	}

	// Revoke removes active token immediately.
	tok2, _ := ts.Create("ops")
	ts.Revoke(tok2)
	if _, _, ok := ts.Lookup(tok2); ok {
		t.Fatalf("expected revoked token invalid")
	}
}

func TestAuthEndpoints_LoginMeLogoutAndGuards(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Username = "ops-admin"
	cfg.Password = "super-secret"
	cfg.DevDesignSync = false
	cfg.DebugAPIEnabled = true

	srv := NewServer(cfg, Deps{Store: newFakeStore()})
	defer srv.Close()
	h := srv.Handler()

	// Unauthenticated requests to protected routes -> 401.
	protected := []struct{ method, path string }{
		{http.MethodGet, "/api/admin/me"},
		{http.MethodPost, "/api/admin/logout"},
		{http.MethodGet, "/api/admin/dashboard/overview"},
		{http.MethodGet, "/api/admin/dashboard/balance"},
		{http.MethodGet, "/api/admin/players"},
		{http.MethodGet, "/api/admin/rooms"},
		{http.MethodGet, "/api/admin/matches"},
		{http.MethodGet, "/api/admin/netem"},
		{http.MethodGet, "/api/admin/netem/metrics"},
		{http.MethodDelete, "/api/admin/netem/metrics"},
		{http.MethodGet, "/api/admin/config"},
		{http.MethodGet, "/api/admin/audit-logs"},
		{http.MethodGet, "/api/admin/loadtest/status"},
		{http.MethodPost, "/api/admin/loadtest/start"},
		{http.MethodPost, "/api/admin/loadtest/stop"},
		{http.MethodGet, "/api/admin/stream/events"},
	}
	for _, tc := range protected {
		rec := doReq(t, h, tc.method, tc.path, "", nil)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without token: expected 401, got %d (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
		m := decodeMap(t, rec)
		if m["error"] == "" {
			t.Errorf("%s %s expected non-empty error field", tc.method, tc.path)
		}
	}

	// Bad login payload -> 400.
	rec := doReq(t, h, http.MethodPost, "/api/admin/login", "", "{bad json")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad JSON login: expected 400, got %d", rec.Code)
	}
	rec = doReq(t, h, http.MethodPost, "/api/admin/login", "", map[string]string{"username": "", "password": "x"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty username login: expected 400, got %d", rec.Code)
	}

	// Wrong credentials -> 401.
	rec = doReq(t, h, http.MethodPost, "/api/admin/login", "", map[string]string{
		"username": "ops-admin",
		"password": "wrong",
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password: expected 401, got %d", rec.Code)
	}

	// Valid login -> 200.
	tok := loginAdmin(t, h, "ops-admin", "super-secret")

	// GET /api/admin/me -> returns flags & config_version.
	rec = doReq(t, h, http.MethodGet, "/api/admin/me", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /me: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	me := decodeMap(t, rec)
	if me["operator"] != "ops-admin" {
		t.Fatalf("unexpected operator: %v", me["operator"])
	}
	if me["dev_design_sync"] != false || me["debug_api_enabled"] != true {
		t.Fatalf("unexpected flags in /me: %v", me)
	}
	if me["config_version"] != float64(1) {
		t.Fatalf("expected config_version=1, got %v", me["config_version"])
	}

	// POST /api/admin/config/sync-excel is permanently retired -> 410 Gone (SSOT).
	rec = doReq(t, h, http.MethodPost, "/api/admin/config/sync-excel", tok, nil)
	if rec.Code != http.StatusGone {
		t.Fatalf("sync-excel retired: expected 410, got %d (%s)", rec.Code, rec.Body.String())
	}

	// POST /api/admin/logout -> revokes token.
	rec = doReq(t, h, http.MethodPost, "/api/admin/logout", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("logout: expected 200, got %d", rec.Code)
	}
	if decodeMap(t, rec)["ok"] != true {
		t.Fatalf("expected {ok: true} on logout")
	}

	// Subsequent request with revoked token -> 401.
	rec = doReq(t, h, http.MethodGet, "/api/admin/me", tok, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /me after logout: expected 401, got %d", rec.Code)
	}
}
