package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"knight-server/internal/kcp2k"
)

func setupTestServer(t *testing.T) (*Server, *fakeStore, *fakeRuntime, *fakeRooms, *fakePlayerCtrl, *kcp2k.NetEm, *fakeRuntimeConfig, string) {
	t.Helper()
	st := newFakeStore()
	rt := &fakeRuntime{
		tick: TickStats{
			RateHz: 30, AvgMs: 1.5, P95Ms: 2.5, P99Ms: 3.3, MaxMs: 5.0, UnitCount: 1,
		},
		sessions: []OnlineSessionInfo{
			{UID: testUID1, Name: "alice", ConnID: "conn-1", LastPacket: time.Now().UTC()},
		},
	}
	rooms := &fakeRooms{
		waiting: map[uint32]WaitingRoomSummary{
			10: {
				RoomID: 10, OwnerUID: testUID1, MaxPlayers: 4, MemberCount: 1,
				Members: []WaitingRoomMember{{UID: testUID1, Name: "alice", CharacterID: 1, WeaponID: 1, Ready: true}},
			},
		},
		running: map[uint32]RunningRoomSummary{
			20: {
				RoomID: 20, Stage: "1-2", ElapsedSec: 95, Seed: testSeed1, AlivePlayers: 1, TotalPlayers: 1, CurrentRoomRole: "combat",
				Players: []BattleRoomPlayer{{UID: testUID1, Name: "alice", CharacterID: 1, WeaponID: 1, HP: 100, MaxHP: 120, Alive: true, Kills: 12}},
			},
		},
	}
	players := &fakePlayerCtrl{kickResult: true}
	netem := kcp2k.NewNetEmWithSeed(7)
	t.Cleanup(netem.Close)
	rcfg := &fakeRuntimeConfig{minPlayers: 2, coinMultiplier: 1.0}

	cfg := DefaultConfig()
	srv := NewServer(cfg, Deps{
		Store:         st,
		Runtime:       rt,
		Rooms:         rooms,
		Players:       players,
		NetEm:         netem,
		RuntimeConfig: rcfg,
	})
	t.Cleanup(srv.Close)

	tok := loginAdmin(t, srv.Handler(), cfg.Username, cfg.Password)
	return srv, st, rt, rooms, players, netem, rcfg, tok
}

func TestDashboard_OverviewAndBalance(t *testing.T) {
	srv, st, _, _, _, _, _, tok := setupTestServer(t)
	h := srv.Handler()

	// Invalid days -> 400.
	rec := doReq(t, h, http.MethodGet, "/api/admin/dashboard/overview?days=0", tok, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("days=0: expected 400, got %d", rec.Code)
	}
	rec = doReq(t, h, http.MethodGet, "/api/admin/dashboard/overview?days=999", tok, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("days=999: expected 400, got %d", rec.Code)
	}

	// Valid overview.
	rec = doReq(t, h, http.MethodGet, "/api/admin/dashboard/overview?days=14", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("overview: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if st.overviewDays != 14 {
		t.Fatalf("expected store days=14, got %d", st.overviewDays)
	}
	ov := decodeMap(t, rec)
	kpi := ov["kpi"].(map[string]any)
	if kpi["total_users"] != float64(2) || kpi["online_users"] != float64(1) ||
		kpi["waiting_rooms"] != float64(1) || kpi["running_rooms"] != float64(1) ||
		kpi["tick_avg_ms"] != 1.5 || kpi["tick_p99_ms"] != 3.3 {
		t.Fatalf("unexpected KPI: %v", kpi)
	}

	// Balance stats enrich missing names from Luban tables.
	rec = doReq(t, h, http.MethodGet, "/api/admin/dashboard/balance", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("balance: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	bal := decodeMap(t, rec)
	weapons := bal["weapons"].([]any)
	w0 := weapons[0].(map[string]any)
	if w0["name"] != "突击步枪" {
		t.Fatalf("expected weapon 1 enriched name=突击步枪, got %v", w0["name"])
	}
	chars := bal["characters"].([]any)
	c0 := chars[0].(map[string]any)
	if c0["name"] != "骑士" {
		t.Fatalf("expected character 1 enriched name=骑士, got %v", c0["name"])
	}
	bosses := bal["bosses"].([]any)
	b0 := bosses[0].(map[string]any)
	if b0["name"] != "地牢领主" {
		t.Fatalf("expected boss 101 enriched name=地牢领主, got %v", b0["name"])
	}
}

func TestPlayers_ListDetailCoinsCharactersBan(t *testing.T) {
	srv, st, _, _, players, _, _, tok := setupTestServer(t)
	h := srv.Handler()

	// List players with online_only=true -> returns only alice, uid as JSON string.
	rec := doReq(t, h, http.MethodGet, "/api/admin/players?online_only=true&page=1&page_size=20", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list players: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	listResp := decodeMap(t, rec)
	items := listResp["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected 1 online player, got %d", len(items))
	}
	p0 := items[0].(map[string]any)
	if p0["uid"] != fmt.Sprintf("%d", testUID1) || p0["online"] != true {
		t.Fatalf("unexpected player item: %v", p0)
	}

	// Invalid query params -> 400.
	if rec := doReq(t, h, http.MethodGet, "/api/admin/players?status=weird", tok, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad status: expected 400, got %d", rec.Code)
	}
	if rec := doReq(t, h, http.MethodGet, "/api/admin/players?sort=DROP%20TABLE", tok, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad sort: expected 400, got %d", rec.Code)
	}

	// Player detail -> 200 with string 64-bit IDs in player, ledger, recent_matches.
	rec = doReq(t, h, http.MethodGet, fmt.Sprintf("/api/admin/players/%d", testUID1), tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get player: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	detail := decodeMap(t, rec)
	ledger := detail["ledger"].([]any)
	if ledger[0].(map[string]any)["id"] != fmt.Sprintf("%d", testLedgerID) {
		t.Fatalf("expected 64-bit ledger id as string, got %#v", ledger[0])
	}
	recent := detail["recent_matches"].([]any)
	m0 := recent[0].(map[string]any)
	if m0["match_id"] != fmt.Sprintf("%d", testMatchID1) || m0["seed"] != fmt.Sprintf("%d", testSeed1) {
		t.Fatalf("expected 64-bit match_id & seed as string, got %#v", m0)
	}

	// Non-existent player -> 404; invalid UID -> 400.
	if rec := doReq(t, h, http.MethodGet, "/api/admin/players/999999999", tok, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("missing player: expected 404, got %d", rec.Code)
	}
	if rec := doReq(t, h, http.MethodGet, "/api/admin/players/notanumber", tok, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid uid: expected 400, got %d", rec.Code)
	}

	// Adjust coins validation: delta=0 -> 400, empty reason -> 400, overdraft -> 409.
	coinsPath := fmt.Sprintf("/api/admin/players/%d/coins", testUID1)
	if rec := doReq(t, h, http.MethodPost, coinsPath, tok, map[string]any{"delta": 0, "reason": "test"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("delta=0: expected 400, got %d", rec.Code)
	}
	if rec := doReq(t, h, http.MethodPost, coinsPath, tok, map[string]any{"delta": 100, "reason": "   "}); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty reason: expected 400, got %d", rec.Code)
	}
	if rec := doReq(t, h, http.MethodPost, coinsPath, tok, map[string]any{"delta": -9999, "reason": "deduct"}); rec.Code != http.StatusConflict {
		t.Fatalf("insufficient coins: expected 409, got %d (%s)", rec.Code, rec.Body.String())
	}
	// Adjust coins success.
	rec = doReq(t, h, http.MethodPost, coinsPath, tok, map[string]any{"delta": 250, "reason": "测试发放"})
	if rec.Code != http.StatusOK {
		t.Fatalf("adjust coins: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	cResp := decodeMap(t, rec)
	if cResp["uid"] != fmt.Sprintf("%d", testUID1) || cResp["balance_after"] != float64(750) {
		t.Fatalf("unexpected adjust coins resp: %v", cResp)
	}

	// Set character validation: invalid char_id, out-of-range level, empty reason.
	charPath := fmt.Sprintf("/api/admin/players/%d/characters", testUID1)
	if rec := doReq(t, h, http.MethodPost, charPath, tok, map[string]any{"character_id": 999, "level": 1, "reason": "gm"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid char_id: expected 400, got %d", rec.Code)
	}
	if rec := doReq(t, h, http.MethodPost, charPath, tok, map[string]any{"character_id": 2, "level": 0, "reason": "gm"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("level=0: expected 400, got %d", rec.Code)
	}
	if rec := doReq(t, h, http.MethodPost, charPath, tok, map[string]any{"character_id": 2, "level": 99, "reason": "gm"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("level=99: expected 400, got %d", rec.Code)
	}
	if rec := doReq(t, h, http.MethodPost, charPath, tok, map[string]any{"character_id": 2, "level": 3, "reason": ""}); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty reason: expected 400, got %d", rec.Code)
	}

	// Set character success -> triggers InvalidateCharacterCache(testUID1).
	rec = doReq(t, h, http.MethodPost, charPath, tok, map[string]any{"character_id": 2, "level": 4, "reason": "解锁游侠"})
	if rec.Code != http.StatusOK {
		t.Fatalf("set character: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if len(players.invalidatedUID) != 1 || players.invalidatedUID[0] != testUID1 {
		t.Fatalf("expected InvalidateCharacterCache(%d), got %v", testUID1, players.invalidatedUID)
	}

	// Ban validation: empty reason -> 400, negative duration -> 400.
	banPath := fmt.Sprintf("/api/admin/players/%d/ban", testUID1)
	if rec := doReq(t, h, http.MethodPost, banPath, tok, map[string]any{"banned": true, "duration_sec": 3600, "reason": ""}); rec.Code != http.StatusBadRequest {
		t.Fatalf("ban empty reason: expected 400, got %d", rec.Code)
	}
	if rec := doReq(t, h, http.MethodPost, banPath, tok, map[string]any{"banned": true, "duration_sec": -10, "reason": "bad"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("ban negative duration: expected 400, got %d", rec.Code)
	}

	// Ban success -> revokes player tokens + kicks online KCP session!
	rec = doReq(t, h, http.MethodPost, banPath, tok, map[string]any{"banned": true, "duration_sec": 3600, "reason": "外挂封禁"})
	if rec.Code != http.StatusOK {
		t.Fatalf("ban player: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	banResp := decodeMap(t, rec)
	if banResp["uid"] != fmt.Sprintf("%d", testUID1) || banResp["status"] != float64(1) || banResp["kicked"] != true || banResp["banned_until"] == nil {
		t.Fatalf("unexpected ban resp: %v", banResp)
	}
	if len(players.revokedUIDs) != 1 || players.revokedUIDs[0] != testUID1 {
		t.Fatalf("expected RevokePlayerTokens(%d), got %v", testUID1, players.revokedUIDs)
	}
	if len(players.kickedUIDs) != 1 || players.kickedUIDs[0] != testUID1 || players.kickReasons[0] != "account_banned" {
		t.Fatalf("expected KickPlayer(%d, account_banned), got uids=%v reasons=%v", testUID1, players.kickedUIDs, players.kickReasons)
	}

	// Unban -> does NOT revoke or kick again.
	rec = doReq(t, h, http.MethodPost, banPath, tok, map[string]any{"banned": false, "duration_sec": 0, "reason": "申诉解封"})
	if rec.Code != http.StatusOK {
		t.Fatalf("unban player: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	unbanResp := decodeMap(t, rec)
	if unbanResp["status"] != float64(0) || unbanResp["kicked"] != false || unbanResp["banned_until"] != nil {
		t.Fatalf("unexpected unban resp: %v", unbanResp)
	}
	if len(players.kickedUIDs) != 1 {
		t.Fatalf("unban should not kick player, got %v", players.kickedUIDs)
	}
	if st.auditCount() < 4 {
		t.Fatalf("expected audit logs for coins/char/ban/unban, got %d", st.auditCount())
	}
}

func TestRoomsAndMatches(t *testing.T) {
	srv, st, _, _, _, _, _, tok := setupTestServer(t)
	h := srv.Handler()

	// GET /api/admin/rooms
	rec := doReq(t, h, http.MethodGet, "/api/admin/rooms", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list rooms: expected 200, got %d", rec.Code)
	}
	rmResp := decodeMap(t, rec)
	waiting := rmResp["waiting"].([]any)
	running := rmResp["running"].([]any)
	if len(waiting) != 1 || len(running) != 1 {
		t.Fatalf("expected 1 waiting and 1 running room, got %v", rmResp)
	}
	if waiting[0].(map[string]any)["owner_uid"] != fmt.Sprintf("%d", testUID1) {
		t.Fatalf("expected owner_uid as string, got %#v", waiting[0])
	}
	if running[0].(map[string]any)["seed"] != fmt.Sprintf("%d", testSeed1) {
		t.Fatalf("expected running room seed as string, got %#v", running[0])
	}

	// Close room validation: empty reason -> 400; missing room -> 404.
	if rec := doReq(t, h, http.MethodPost, "/api/admin/rooms/10/close", tok, map[string]string{"reason": ""}); rec.Code != http.StatusBadRequest {
		t.Fatalf("close empty reason: expected 400, got %d", rec.Code)
	}
	if rec := doReq(t, h, http.MethodPost, "/api/admin/rooms/999/close", tok, map[string]string{"reason": "cleanup"}); rec.Code != http.StatusNotFound {
		t.Fatalf("close missing room: expected 404, got %d", rec.Code)
	}

	// Close waiting room #10 -> 200 + audit log.
	rec = doReq(t, h, http.MethodPost, "/api/admin/rooms/10/close", tok, map[string]string{"reason": "异常卡死清理"})
	if rec.Code != http.StatusOK {
		t.Fatalf("close waiting room: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if decodeMap(t, rec)["closed"] != true {
		t.Fatalf("expected closed=true")
	}
	if st.lastAudit().Action != "force_close_room" || st.lastAudit().TargetID != "10" {
		t.Fatalf("unexpected audit log for waiting room close: %+v", st.lastAudit())
	}

	// Close running room #20 -> 200 + audit log.
	rec = doReq(t, h, http.MethodPost, "/api/admin/rooms/20/close", tok, map[string]string{"reason": "维护关服"})
	if rec.Code != http.StatusOK {
		t.Fatalf("close running room: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if st.lastAudit().Action != "force_close_room" || st.lastAudit().TargetID != "20" {
		t.Fatalf("unexpected audit log for running room close: %+v", st.lastAudit())
	}

	// GET /api/admin/matches with filters.
	rec = doReq(t, h, http.MethodGet, fmt.Sprintf("/api/admin/matches?outcome=victory&boss_id=101&seed=%d", testSeed1), tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list matches: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	mList := decodeMap(t, rec)
	mItems := mList["items"].([]any)
	if len(mItems) != 1 {
		t.Fatalf("expected 1 match, got %d", len(mItems))
	}
	m0 := mItems[0].(map[string]any)
	if m0["match_id"] != fmt.Sprintf("%d", testMatchID1) || m0["seed"] != fmt.Sprintf("%d", testSeed1) || m0["boss_name"] != "地牢领主" {
		t.Fatalf("unexpected match list item: %#v", m0)
	}

	// GET /api/admin/matches/{matchId}
	rec = doReq(t, h, http.MethodGet, fmt.Sprintf("/api/admin/matches/%d", testMatchID1), tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get match detail: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	mDetail := decodeMap(t, rec)
	mPlayers := mDetail["players"].([]any)
	mp0 := mPlayers[0].(map[string]any)
	if mp0["uid"] != fmt.Sprintf("%d", testUID1) || mp0["character_name"] != "骑士" || mp0["weapon_name"] != "突击步枪" {
		t.Fatalf("unexpected match player detail: %#v", mp0)
	}

	if rec := doReq(t, h, http.MethodGet, "/api/admin/matches/123456", tok, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("missing match: expected 404, got %d", rec.Code)
	}
}

func TestNetEm_GetSetValidateAndAudit(t *testing.T) {
	srv, st, _, _, _, _, _, tok := setupTestServer(t)
	h := srv.Handler()

	// Initial GET -> disabled, all 0, direction both.
	rec := doReq(t, h, http.MethodGet, "/api/admin/netem", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET netem: expected 200, got %d", rec.Code)
	}
	nResp := decodeMap(t, rec)
	if nResp["enabled"] != false {
		t.Fatalf("expected enabled=false initially, got %v", nResp)
	}
	stats := nResp["stats"].(map[string]any)
	for _, k := range []string{"total_packets", "dropped_loss", "dropped_overflow", "queue_depth"} {
		if _, ok := stats[k]; !ok {
			t.Fatalf("missing stats key %q in %v", k, stats)
		}
	}

	// Out-of-bounds validation -> 400.
	badPayloads := []map[string]any{
		{"delay_ms": 2001, "jitter_ms": 0, "loss_percent": 0, "direction": "both", "reason": "bad"},
		{"delay_ms": -1, "jitter_ms": 0, "loss_percent": 0, "direction": "both", "reason": "bad"},
		{"delay_ms": 0, "jitter_ms": 1001, "loss_percent": 0, "direction": "both", "reason": "bad"},
		{"delay_ms": 0, "jitter_ms": 0, "loss_percent": 50.1, "direction": "both", "reason": "bad"},
		{"delay_ms": 50, "jitter_ms": 10, "loss_percent": 1, "direction": "invalid", "reason": "bad"},
	}
	for _, bp := range badPayloads {
		if rec := doReq(t, h, http.MethodPost, "/api/admin/netem", tok, bp); rec.Code != http.StatusBadRequest {
			t.Fatalf("bad netem %v: expected 400, got %d", bp, rec.Code)
		}
	}

	// Valid update -> updates live NetEm and writes audit log.
	rec = doReq(t, h, http.MethodPost, "/api/admin/netem", tok, map[string]any{
		"delay_ms":     100,
		"jitter_ms":    25,
		"loss_percent": 3.0,
		"direction":    "outbound",
		"reason":       "弱网地铁测试",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST netem: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	after := decodeMap(t, rec)
	cfgMap := after["config"].(map[string]any)
	if after["enabled"] != true || cfgMap["delay_ms"] != float64(100) || cfgMap["jitter_ms"] != float64(25) ||
		cfgMap["loss_percent"] != 3.0 || cfgMap["direction"] != "outbound" {
		t.Fatalf("unexpected netem response: %v", after)
	}
	if st.lastAudit().Action != "netem_set" || st.lastAudit().TargetType != "netem" || st.lastAudit().Reason != "弱网地铁测试" {
		t.Fatalf("unexpected netem audit log: %+v", st.lastAudit())
	}
}

func TestRuntimeConfig_GetPutDeleteAndSync(t *testing.T) {
	srv, st, _, _, _, _, rcfg, tok := setupTestServer(t)
	h := srv.Handler()

	// Initial GET -> base == effective, overrides empty.
	rec := doReq(t, h, http.MethodGet, "/api/admin/config", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET config: expected 200, got %d", rec.Code)
	}
	c0 := decodeMap(t, rec)
	ovRuntime := c0["overrides"].(map[string]any)["runtime"].(map[string]any)
	if len(ovRuntime) != 0 {
		t.Fatalf("expected empty runtime overrides initially, got %v", ovRuntime)
	}

	// Luban table scopes are permanently read-only (SSOT) -> 410 Gone.
	if rec := doReq(t, h, http.MethodPut, "/api/admin/config/weapon/1", tok, map[string]any{"patch": map[string]any{"damage": 99}, "reason": "x"}); rec.Code != http.StatusGone {
		t.Fatalf("PUT read-only weapon/1: expected 410, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Validation errors -> 400.
	badConfigs := []struct {
		path string
		body map[string]any
	}{
		{"/api/admin/config/runtime/global", map[string]any{"patch": map[string]any{"min_players": 0}, "reason": "x"}},
		{"/api/admin/config/runtime/global", map[string]any{"patch": map[string]any{"min_players": 5}, "reason": "x"}},
		{"/api/admin/config/runtime/global", map[string]any{"patch": map[string]any{"min_players": 1.5}, "reason": "x"}},
		{"/api/admin/config/runtime/global", map[string]any{"patch": map[string]any{"coin_multiplier": 0.05}, "reason": "x"}},
		{"/api/admin/config/runtime/global", map[string]any{"patch": map[string]any{"coin_multiplier": 10.5}, "reason": "x"}},
		{"/api/admin/config/runtime/global", map[string]any{"patch": map[string]any{"unknown_key": 1}, "reason": "x"}},
		{"/api/admin/config/runtime/global", map[string]any{"patch": map[string]any{}, "reason": "x"}},
		{"/api/admin/config/runtime/global", map[string]any{"patch": map[string]any{"min_players": 1}, "reason": ""}},
	}
	for _, bc := range badConfigs {
		if rec := doReq(t, h, http.MethodPut, bc.path, tok, bc.body); rec.Code != http.StatusBadRequest {
			t.Fatalf("bad PUT %s %v: expected 400, got %d (%s)", bc.path, bc.body, rec.Code, rec.Body.String())
		}
	}

	// Partial PUT: override min_players=1.
	rec = doReq(t, h, http.MethodPut, "/api/admin/config/runtime/global", tok, map[string]any{
		"patch":  map[string]any{"min_players": 1},
		"reason": "单人演示开局",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT min_players: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rcfg.MinPlayers() != 1 || rcfg.CoinMultiplier() != 1.0 {
		t.Fatalf("expected live applier min_players=1 coin_multiplier=1.0, got %d / %v", rcfg.MinPlayers(), rcfg.CoinMultiplier())
	}

	// Second partial PUT: override coin_multiplier=2.5 (preserves min_players=1!).
	rec = doReq(t, h, http.MethodPut, "/api/admin/config/runtime/global", tok, map[string]any{
		"patch":  map[string]any{"coin_multiplier": 2.5},
		"reason": "周末双倍活动",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT coin_multiplier: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	mut := decodeMap(t, rec)
	eff := mut["effective"].(map[string]any)["runtime"].(map[string]any)
	if eff["min_players"] != float64(1) || eff["coin_multiplier"] != 2.5 {
		t.Fatalf("expected merged effective {1, 2.5}, got %v", eff)
	}
	if rcfg.MinPlayers() != 1 || rcfg.CoinMultiplier() != 2.5 {
		t.Fatalf("expected live applier {1, 2.5}, got %d / %v", rcfg.MinPlayers(), rcfg.CoinMultiplier())
	}
	verAfterPut := uint32(mut["config_version"].(float64))
	if verAfterPut < 2 {
		t.Fatalf("expected config_version bumped >= 2, got %d", verAfterPut)
	}

	// /api/admin/me reflects updated config_version.
	meRec := doReq(t, h, http.MethodGet, "/api/admin/me", tok, nil)
	if uint32(decodeMap(t, meRec)["config_version"].(float64)) != verAfterPut {
		t.Fatalf("expected /me config_version=%d, got %s", verAfterPut, meRec.Body.String())
	}

	// Simulate fresh server restart syncing persisted override from Store.
	rcfgFresh := &fakeRuntimeConfig{minPlayers: 2, coinMultiplier: 1.0}
	srvFresh := NewServer(DefaultConfig(), Deps{Store: st, RuntimeConfig: rcfgFresh})
	defer srvFresh.Close()
	if err := srvFresh.SyncRuntimeConfig(context.Background()); err != nil {
		t.Fatalf("SyncRuntimeConfig: %v", err)
	}
	if rcfgFresh.MinPlayers() != 1 || rcfgFresh.CoinMultiplier() != 2.5 {
		t.Fatalf("SyncRuntimeConfig did not restore overrides: %d / %v", rcfgFresh.MinPlayers(), rcfgFresh.CoinMultiplier())
	}

	// DELETE /api/admin/config/runtime/global restores defaults & applies live.
	rec = doReq(t, h, http.MethodDelete, "/api/admin/config/runtime/global?reason=恢复默认", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE config: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	delResp := decodeMap(t, rec)
	delEff := delResp["effective"].(map[string]any)["runtime"].(map[string]any)
	if delEff["min_players"] != float64(2) || delEff["coin_multiplier"] != 1.0 {
		t.Fatalf("expected restored base {2, 1.0}, got %v", delEff)
	}
	if rcfg.MinPlayers() != 2 || rcfg.CoinMultiplier() != 1.0 {
		t.Fatalf("expected live applier restored to {2, 1.0}, got %d / %v", rcfg.MinPlayers(), rcfg.CoinMultiplier())
	}
	if uint32(delResp["config_version"].(float64)) <= verAfterPut {
		t.Fatalf("expected config_version strictly increased after DELETE")
	}
}

func TestAuditLogs_ListAndFilter(t *testing.T) {
	srv, st, _, _, _, _, _, tok := setupTestServer(t)
	h := srv.Handler()

	_ = st.InsertAuditLog(context.Background(), AuditLogInput{
		Operator:   "admin",
		Action:     "adjust_coins",
		TargetType: "user",
		TargetID:   fmt.Sprintf("%d", testUID1),
		BeforeJSON: json.RawMessage(`{"coins":100}`),
		AfterJSON:  json.RawMessage(`{"coins":200}`),
		Reason:     "补偿",
		RemoteIP:   "127.0.0.1",
	})
	_ = st.InsertAuditLog(context.Background(), AuditLogInput{
		Operator:   "admin",
		Action:     "netem_set",
		TargetType: "netem",
		TargetID:   "global",
		BeforeJSON: nil,
		AfterJSON:  json.RawMessage(`{"delay_ms":50}`),
		Reason:     "测试",
		RemoteIP:   "127.0.0.1",
	})

	rec := doReq(t, h, http.MethodGet, "/api/admin/audit-logs?action=adjust_coins&page=1&page_size=10", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list audit logs: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	resp := decodeMap(t, rec)
	items := resp["items"].([]any)
	if len(items) != 1 || resp["total"] != float64(1) {
		t.Fatalf("expected 1 filtered audit log, got %v", resp)
	}
	a0 := items[0].(map[string]any)
	if a0["id"] != fmt.Sprintf("%d", testAuditID) {
		t.Fatalf("expected 64-bit audit id as string, got %#v", a0["id"])
	}
	beforeObj := a0["before_json"].(map[string]any)
	afterObj := a0["after_json"].(map[string]any)
	if beforeObj["coins"] != float64(100) || afterObj["coins"] != float64(200) {
		t.Fatalf("unexpected before/after json: %v / %v", beforeObj, afterObj)
	}

	// Null before_json stays JSON null.
	rec = doReq(t, h, http.MethodGet, "/api/admin/audit-logs?action=netem_set", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list netem audit logs: expected 200, got %d", rec.Code)
	}
	a1 := decodeMap(t, rec)["items"].([]any)[0].(map[string]any)
	if a1["before_json"] != nil {
		t.Fatalf("expected nil before_json, got %#v", a1["before_json"])
	}
}

func TestDegradedNilDependencies(t *testing.T) {
	cfg := DefaultConfig()
	srv := NewServer(cfg, Deps{})
	defer srv.Close()
	h := srv.Handler()
	tok := loginAdmin(t, h, cfg.Username, cfg.Password)

	// DB-backed & NetEm routes return 503 cleanly.
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/admin/dashboard/overview"},
		{http.MethodGet, "/api/admin/dashboard/balance"},
		{http.MethodGet, "/api/admin/players"},
		{http.MethodGet, "/api/admin/matches"},
		{http.MethodGet, "/api/admin/netem"},
		{http.MethodGet, "/api/admin/audit-logs"},
		{http.MethodPost, "/api/admin/rooms/1/close"},
		{http.MethodPut, "/api/admin/config/runtime/global"},
		{http.MethodDelete, "/api/admin/config/runtime/global"},
	} {
		rec := doReq(t, h, tc.method, tc.path, tok, nil)
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s %s with nil deps: expected 503, got %d (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// GET /rooms and GET /config degrade gracefully to empty/defaults.
	rec := doReq(t, h, http.MethodGet, "/api/admin/rooms", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /rooms nil deps: expected 200, got %d", rec.Code)
	}
	rec = doReq(t, h, http.MethodGet, "/api/admin/config", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /config nil deps: expected 200, got %d", rec.Code)
	}
}
