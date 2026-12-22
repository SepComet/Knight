package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"knight-server/internal/admin"
	"knight-server/internal/auth"
	"knight-server/internal/config"
	"knight-server/internal/event"
	"knight-server/internal/kcp2k"
	"knight-server/internal/lobby"
	"knight-server/internal/session"
	"knight-server/internal/store"
	"knight-server/internal/tick"
	"knight-server/internal/world"
)

// ---------------------------------------------------------------- Fake Store Backend

type fakeStoreBackend struct {
	pingErr       error
	adjustCoinsFn func(ctx context.Context, uid uint64, delta int64, audit store.AuditLogInput) (uint64, error)
	setCharFn     func(ctx context.Context, uid uint64, characterID uint32, level uint32, audit store.AuditLogInput) (store.CharacterRow, error)
	setBanFn      func(ctx context.Context, uid uint64, banned bool, reason string, bannedUntil *time.Time, audit store.AuditLogInput) (store.User, error)
	getUserFn     func(ctx context.Context, uid uint64) (store.AdminUserDetail, error)
	listUsersFn   func(ctx context.Context, filter store.AdminUserFilter) ([]store.AdminUserSummary, int64, error)
	listByUIDFn   func(ctx context.Context, uid uint64) ([]store.MatchRow, error)
	getMatchFn    func(ctx context.Context, matchID uint64) (store.AdminMatchDetail, error)
	deleteOvFn    func(ctx context.Context, scope, itemKey string, audit store.AuditLogInput) (bool, error)
	upsertOvFn    func(ctx context.Context, scope, itemKey string, patchJSON []byte, updatedBy string, audit store.AuditLogInput) (store.RuntimeOverrideRow, error)
	listOvFn      func(ctx context.Context) ([]store.RuntimeOverrideRow, error)
}

func (f *fakeStoreBackend) Ping(context.Context) error { return f.pingErr }
func (f *fakeStoreBackend) AdminGetDashboardOverview(context.Context, int) (store.DashboardOverview, error) {
	return store.DashboardOverview{}, nil
}
func (f *fakeStoreBackend) AdminGetBalanceStats(context.Context) (store.BalanceStats, error) {
	return store.BalanceStats{}, nil
}
func (f *fakeStoreBackend) AdminListUsers(ctx context.Context, filter store.AdminUserFilter) ([]store.AdminUserSummary, int64, error) {
	if f.listUsersFn != nil {
		return f.listUsersFn(ctx, filter)
	}
	return nil, 0, nil
}
func (f *fakeStoreBackend) AdminGetUserDetail(ctx context.Context, uid uint64) (store.AdminUserDetail, error) {
	if f.getUserFn != nil {
		return f.getUserFn(ctx, uid)
	}
	return store.AdminUserDetail{}, store.ErrNotFound
}
func (f *fakeStoreBackend) ListMatchesByUID(ctx context.Context, uid uint64) ([]store.MatchRow, error) {
	if f.listByUIDFn != nil {
		return f.listByUIDFn(ctx, uid)
	}
	return nil, nil
}
func (f *fakeStoreBackend) AdminAdjustCoinsTx(ctx context.Context, uid uint64, delta int64, audit store.AuditLogInput) (uint64, error) {
	if f.adjustCoinsFn != nil {
		return f.adjustCoinsFn(ctx, uid, delta, audit)
	}
	return 0, nil
}
func (f *fakeStoreBackend) AdminSetCharacterTx(ctx context.Context, uid uint64, characterID uint32, level uint32, audit store.AuditLogInput) (store.CharacterRow, error) {
	if f.setCharFn != nil {
		return f.setCharFn(ctx, uid, characterID, level, audit)
	}
	return store.CharacterRow{}, nil
}
func (f *fakeStoreBackend) AdminSetBanTx(ctx context.Context, uid uint64, banned bool, reason string, bannedUntil *time.Time, audit store.AuditLogInput) (store.User, error) {
	if f.setBanFn != nil {
		return f.setBanFn(ctx, uid, banned, reason, bannedUntil, audit)
	}
	return store.User{}, nil
}
func (f *fakeStoreBackend) AdminListMatches(context.Context, store.AdminMatchFilter) ([]store.AdminMatchSummary, int64, error) {
	return nil, 0, nil
}
func (f *fakeStoreBackend) AdminGetMatchDetail(ctx context.Context, matchID uint64) (store.AdminMatchDetail, error) {
	if f.getMatchFn != nil {
		return f.getMatchFn(ctx, matchID)
	}
	return store.AdminMatchDetail{}, store.ErrNotFound
}
func (f *fakeStoreBackend) ListRuntimeOverrides(ctx context.Context) ([]store.RuntimeOverrideRow, error) {
	if f.listOvFn != nil {
		return f.listOvFn(ctx)
	}
	return nil, nil
}
func (f *fakeStoreBackend) UpsertRuntimeOverrideTx(ctx context.Context, scope, itemKey string, patchJSON []byte, updatedBy string, audit store.AuditLogInput) (store.RuntimeOverrideRow, error) {
	if f.upsertOvFn != nil {
		return f.upsertOvFn(ctx, scope, itemKey, patchJSON, updatedBy, audit)
	}
	return store.RuntimeOverrideRow{Scope: scope, ItemKey: itemKey, PatchJSON: patchJSON, Version: 1, UpdatedBy: updatedBy}, nil
}
func (f *fakeStoreBackend) DeleteRuntimeOverrideTx(ctx context.Context, scope, itemKey string, audit store.AuditLogInput) (bool, error) {
	if f.deleteOvFn != nil {
		return f.deleteOvFn(ctx, scope, itemKey, audit)
	}
	return true, nil
}
func (f *fakeStoreBackend) InsertAuditLog(context.Context, store.AuditLogInput) (uint64, error) {
	return 1, nil
}
func (f *fakeStoreBackend) ListAuditLogs(context.Context, store.AuditLogFilter) ([]store.AuditLogRow, int64, error) {
	return nil, 0, nil
}

// ---------------------------------------------------------------- Tests: Error Mapping & Store Adapter

func TestMapStoreErr(t *testing.T) {
	otherErr := errors.New("db timeout")
	cases := []struct {
		name string
		in   error
		want error
	}{
		{"nil", nil, nil},
		{"not found", store.ErrNotFound, admin.ErrNotFound},
		{"wrapped not found", fmt.Errorf("wrap: %w", store.ErrNotFound), admin.ErrNotFound},
		{"insufficient coins", store.ErrInsufficientCoins, admin.ErrInsufficientCoins},
		{"invalid argument", store.ErrInvalidArgument, admin.ErrInvalidArgument},
		{"passthrough", otherErr, otherErr},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := mapStoreErr(tc.in)
			if !errors.Is(got, tc.want) {
				t.Fatalf("mapStoreErr(%v) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestAdminStoreAdapterErrorsAndSortNormalization(t *testing.T) {
	var capturedSort string
	fake := &fakeStoreBackend{
		adjustCoinsFn: func(context.Context, uint64, int64, store.AuditLogInput) (uint64, error) {
			return 0, store.ErrInsufficientCoins
		},
		setCharFn: func(context.Context, uint64, uint32, uint32, store.AuditLogInput) (store.CharacterRow, error) {
			return store.CharacterRow{}, store.ErrInvalidArgument
		},
		setBanFn: func(context.Context, uint64, bool, string, *time.Time, store.AuditLogInput) (store.User, error) {
			return store.User{}, store.ErrNotFound
		},
		deleteOvFn: func(context.Context, string, string, store.AuditLogInput) (bool, error) {
			return false, nil
		},
		listUsersFn: func(_ context.Context, filter store.AdminUserFilter) ([]store.AdminUserSummary, int64, error) {
			capturedSort = filter.Sort
			return nil, 0, nil
		},
	}
	adapter := &adminStoreAdapter{st: fake}
	ctx := context.Background()

	if _, err := adapter.AdjustCoinsTx(ctx, admin.AdjustCoinsInput{UID: 1, Delta: -10}); !errors.Is(err, admin.ErrInsufficientCoins) {
		t.Fatalf("AdjustCoinsTx err = %v, want admin.ErrInsufficientCoins", err)
	}
	if err := adapter.SetCharacterTx(ctx, admin.SetCharacterInput{UID: 1, CharacterID: 1, Level: 99}); !errors.Is(err, admin.ErrInvalidArgument) {
		t.Fatalf("SetCharacterTx err = %v, want admin.ErrInvalidArgument", err)
	}
	if _, err := adapter.SetBanTx(ctx, admin.SetBanInput{UID: 99, Banned: true}); !errors.Is(err, admin.ErrNotFound) {
		t.Fatalf("SetBanTx err = %v, want admin.ErrNotFound", err)
	}
	if _, err := adapter.GetUserDetail(ctx, 99); !errors.Is(err, admin.ErrNotFound) {
		t.Fatalf("GetUserDetail err = %v, want admin.ErrNotFound", err)
	}
	if _, err := adapter.GetMatchDetail(ctx, 99); !errors.Is(err, admin.ErrNotFound) {
		t.Fatalf("GetMatchDetail err = %v, want admin.ErrNotFound", err)
	}
	if err := adapter.DeleteRuntimeOverrideTx(ctx, admin.DeleteOverrideInput{Scope: "runtime", Key: "global"}); !errors.Is(err, admin.ErrNotFound) {
		t.Fatalf("DeleteRuntimeOverrideTx err = %v, want admin.ErrNotFound", err)
	}

	sortCases := map[string]string{
		"coins_desc":      "coins",
		"-coins":          "coins",
		"matches_desc":    "matches",
		"total_matches":   "matches",
		"created_at_desc": "created_at",
		"":                "created_at",
	}
	for in, want := range sortCases {
		if _, _, err := adapter.ListUsers(ctx, admin.UserListFilter{Sort: in}); err != nil {
			t.Fatalf("ListUsers(%q) err = %v", in, err)
		}
		if capturedSort != want {
			t.Fatalf("ListUsers sort(%q) normalized to %q, want %q", in, capturedSort, want)
		}
	}
}

// ---------------------------------------------------------------- Tests: RoomController Waiting/Running Fallback

type fakeLobbyRooms struct {
	rooms     []lobby.RoomSummary
	closedIDs map[uint32]bool
}

func (f *fakeLobbyRooms) RoomsSnapshot() []lobby.RoomSummary { return f.rooms }
func (f *fakeLobbyRooms) ForceCloseRoom(roomID uint32) bool {
	for _, r := range f.rooms {
		if r.RoomID == roomID && r.State == "WAITING" {
			f.closedIDs[roomID] = true
			return true
		}
	}
	return false
}

type fakeWorldRooms struct {
	rooms       []world.BattleRoomSummary
	closedCause map[uint32]string
}

func (f *fakeWorldRooms) RoomsSnapshot() []world.BattleRoomSummary { return f.rooms }
func (f *fakeWorldRooms) ForceCloseRoom(roomID uint32, reason string) bool {
	for _, r := range f.rooms {
		if r.RoomID == roomID {
			f.closedCause[roomID] = reason
			return true
		}
	}
	return false
}

type fakeOnlineSessions struct {
	list []session.OnlineSessionInfo
}

func (f *fakeOnlineSessions) OnlineSnapshot() []session.OnlineSessionInfo { return f.list }

func TestAdminRoomAdapterWaitingFilterAndCloseFallback(t *testing.T) {
	fLobby := &fakeLobbyRooms{
		rooms: []lobby.RoomSummary{
			{
				RoomID:      10,
				State:       "WAITING",
				OwnerUID:    1001,
				PlayerCount: 1,
				MaxPlayers:  4,
				Members:     []lobby.RoomMemberSummary{{UID: 1001, Name: "Alice", CharacterID: 1, WeaponID: 1, Ready: true}},
			},
			{
				RoomID:      20,
				State:       "RUNNING",
				OwnerUID:    2001,
				PlayerCount: 1,
				MaxPlayers:  4,
				Members:     []lobby.RoomMemberSummary{{UID: 2001, Name: "Bob", CharacterID: 2, WeaponID: 3}},
			},
		},
		closedIDs: map[uint32]bool{},
	}
	fWorld := &fakeWorldRooms{
		rooms: []world.BattleRoomSummary{
			{
				RoomID:       20,
				Stage:        "1-2",
				ElapsedSec:   45,
				Seed:         998877,
				AlivePlayers: 1,
				TotalPlayers: 1,
				RoomRole:     "COMBAT",
				Players: []world.BattlePlayerSummary{
					{UID: 2001, CharacterID: 2, WeaponID: 3, HP: 80, MaxHP: 100, Shield: 20, MaxShield: 50, Alive: true, Kills: 7},
				},
			},
		},
		closedCause: map[uint32]string{},
	}
	fSess := &fakeOnlineSessions{
		list: []session.OnlineSessionInfo{{UID: 2001, Name: "BobOnline", ConnID: "c1"}},
	}

	rooms := &adminRoomAdapter{
		lobby:    fLobby,
		world:    fWorld,
		sessions: fSess,
	}

	// WaitingRooms must filter out RUNNING rooms from lobby snapshot.
	waiting := rooms.WaitingRooms()
	if len(waiting) != 1 || waiting[0].RoomID != 10 {
		t.Fatalf("WaitingRooms() = %+v, want only room 10", waiting)
	}

	// RunningRooms must enrich player name from online sessions.
	running := rooms.RunningRooms()
	if len(running) != 1 || running[0].RoomID != 20 || len(running[0].Players) != 1 || running[0].Players[0].Name != "BobOnline" {
		t.Fatalf("RunningRooms() = %+v, want room 20 with player BobOnline", running)
	}

	// Verify admin HTTP handler fallback: waiting room 10 -> lobby, running room 20 -> world, unknown 99 -> 404.
	srv := admin.NewServer(admin.Config{Username: "admin", Password: "pw"}, admin.Deps{
		Rooms: rooms,
	})
	defer srv.Close()
	tok, _ := srv.TokenStore().Create("admin")
	h := srv.Handler()

	// 1. Force close waiting room 10
	req := httptest.NewRequest(http.MethodPost, "/api/admin/rooms/10/close", strings.NewReader(`{"reason":"cleanup waiting"}`))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !fLobby.closedIDs[10] {
		t.Fatalf("close waiting room 10: code=%d closed=%v body=%s", rec.Code, fLobby.closedIDs[10], rec.Body.String())
	}

	// 2. Force close running room 20 (ForceCloseWaitingRoom returns false -> falls back to ForceCloseRunningRoom)
	req = httptest.NewRequest(http.MethodPost, "/api/admin/rooms/20/close", strings.NewReader(`{"reason":"stuck boss"}`))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || fWorld.closedCause[20] != "stuck boss" {
		t.Fatalf("close running room 20: code=%d cause=%q body=%s", rec.Code, fWorld.closedCause[20], rec.Body.String())
	}

	// 3. Force close nonexistent room 99 -> 404
	req = httptest.NewRequest(http.MethodPost, "/api/admin/rooms/99/close", strings.NewReader(`{"reason":"missing"}`))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("close unknown room 99: code=%d, want 404", rec.Code)
	}
}

// ---------------------------------------------------------------- Tests: RuntimeConfigApplier + SyncRuntimeConfig

type noopSender struct{}

func (noopSender) Send(string, []byte, kcp2k.Channel)                {}
func (noopSender) SendToUID(uint64, []byte, kcp2k.Channel) bool      { return true }
func (noopSender) Reject(string, string)                             {}

func TestAdminRuntimeConfigApplierAndStartupSync(t *testing.T) {
	bus := event.NewBus()
	runner, err := tick.NewRunner(tick.Config{Rate: 30})
	if err != nil {
		t.Fatalf("tick.NewRunner: %v", err)
	}
	lobbyMgr := lobby.NewManager(lobby.Config{MaxPlayers: 4, MinPlayers: 2, MaxRooms: 16}, noopSender{}, noopSender{}, bus)
	worldMgr := world.NewManager(world.Config{TickRate: 30}, runner, noopSender{}, nil, bus)

	applier := &adminRuntimeConfigAdapter{lobby: lobbyMgr, world: worldMgr}
	if applier.MinPlayers() != 2 || applier.CoinMultiplier() != 1.0 {
		t.Fatalf("initial runtime config = (%d, %v), want (2, 1.0)", applier.MinPlayers(), applier.CoinMultiplier())
	}

	applier.SetMinPlayers(1)
	applier.SetCoinMultiplier(2.5)
	if lobbyMgr.MinPlayers() != 1 || worldMgr.CoinMultiplier() != 2.5 {
		t.Fatalf("after Set: lobby=%d world=%v, want (1, 2.5)", lobbyMgr.MinPlayers(), worldMgr.CoinMultiplier())
	}

	// Verify SyncRuntimeConfig restores persisted overrides from Store onto live lobby/world managers.
	fakeSt := &fakeStoreBackend{
		listOvFn: func(context.Context) ([]store.RuntimeOverrideRow, error) {
			return []store.RuntimeOverrideRow{
				{
					Scope:     "runtime",
					ItemKey:   "global",
					PatchJSON: json.RawMessage(`{"min_players":3,"coin_multiplier":1.75}`),
					Version:   4,
					UpdatedBy: "admin",
				},
			}, nil
		},
	}
	srv := admin.NewServer(admin.Config{
		Username:           "admin",
		Password:           "pw",
		BaseMinPlayers:     2,
		BaseCoinMultiplier: 1.0,
	}, admin.Deps{
		Store:         &adminStoreAdapter{st: fakeSt},
		RuntimeConfig: applier,
	})
	defer srv.Close()

	if err := srv.SyncRuntimeConfig(context.Background()); err != nil {
		t.Fatalf("SyncRuntimeConfig: %v", err)
	}
	if lobbyMgr.MinPlayers() != 3 || worldMgr.CoinMultiplier() != 1.75 {
		t.Fatalf("after SyncRuntimeConfig: lobby=%d world=%v, want (3, 1.75)", lobbyMgr.MinPlayers(), worldMgr.CoinMultiplier())
	}
}

func TestNewAdminHTTPServerNoWriteTimeoutAndWiringSmoke(t *testing.T) {
	cfg := config.Defaults()
	bus := event.NewBus()
	runner, err := tick.NewRunner(tick.Config{Rate: cfg.TickRate})
	if err != nil {
		t.Fatalf("tick.NewRunner: %v", err)
	}
	tokens := auth.NewTokenStore(cfg.TokenTTL)
	lobbyMgr := lobby.NewManager(lobby.Config{MaxPlayers: cfg.MaxPlayers, MinPlayers: cfg.MinPlayers, MaxRooms: cfg.MaxRooms}, noopSender{}, noopSender{}, bus)
	worldMgr := world.NewManager(world.Config{TickRate: cfg.TickRate}, runner, noopSender{}, nil, bus)

	srv := newAdminServer(cfg, nil, runner, nil, lobbyMgr, worldMgr, nil, tokens, nil, bus)
	defer srv.Close()

	httpSrv := newAdminHTTPServer(cfg.AdminPort, srv.Handler())
	if httpSrv.Addr != ":37782" {
		t.Fatalf("Addr = %q, want :37782", httpSrv.Addr)
	}
	if httpSrv.ReadHeaderTimeout != 5*time.Second {
		t.Fatalf("ReadHeaderTimeout = %v, want 5s", httpSrv.ReadHeaderTimeout)
	}
	if httpSrv.WriteTimeout != 0 {
		t.Fatalf("WriteTimeout = %v, want 0 (must not time out SSE streams)", httpSrv.WriteTimeout)
	}
}
