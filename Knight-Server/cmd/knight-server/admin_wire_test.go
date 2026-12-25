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
	"knight-server/internal/httpapi"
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
	loadTester := world.NewLoadTester(runner, cfg.TickRate)
	defer loadTester.Close()

	srv := newAdminServer(cfg, nil, runner, nil, lobbyMgr, worldMgr, nil, tokens, nil, bus, loadTester)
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

// ---------------------------------------------------------------- Tests: M5-P1 SpectatorController Adapter

type fakeWorldSpectator struct {
	frames   map[uint32]world.RadarFrame
	gmErr    error
	gmDetail string
	lastRoom uint32
	lastCmd  world.GMCommand
}

func (f *fakeWorldSpectator) SpectateRoom(roomID uint32) (world.RadarFrame, bool) {
	frame, ok := f.frames[roomID]
	return frame, ok
}

func (f *fakeWorldSpectator) ExecuteGM(roomID uint32, cmd world.GMCommand) (string, error) {
	f.lastRoom = roomID
	f.lastCmd = cmd
	if f.gmErr != nil {
		return "", f.gmErr
	}
	return f.gmDetail, nil
}

func TestAdminSpectatorAdapterFrameEnrichmentAndGMErrors(t *testing.T) {
	fWorld := &fakeWorldSpectator{
		frames: map[uint32]world.RadarFrame{
			42: {
				RoomID:        42,
				Stage:         "1-3",
				MajorStage:    1,
				MinorStage:    3,
				Seed:          123456789,
				ElapsedSec:    77,
				MapID:         8,
				RoomName:      "Boss Arena",
				Width:         24,
				Height:        20,
				Walls:         [][4]float64{{0, 0, 24, 1}},
				DoorsMask:     5,
				DoorOpen:      false,
				CurrentNodeID: 3,
				FloorNodes: []world.RadarFloorNode{
					{NodeID: 1, GridX: 2, GridY: 2, Role: uint32(world.RoleStart), RoleName: "start", Visited: true, Cleared: true, DoorsMask: 4, Current: false},
					{NodeID: 3, GridX: 3, GridY: 2, Role: uint32(world.RoleBoss), RoleName: "", Visited: true, Cleared: false, DoorsMask: 8, Current: true},
				},
				Players: []world.RadarPlayer{
					{UID: 1001, Name: "", CharacterID: 1, WeaponID: 2, X: 5.5, Y: 6.5, AimAngle: 0.5, HP: 90, MaxHP: 100, Shield: 40, MaxShield: 50, Energy: 150, MaxEnergy: 180, Gold: 30, Alive: true},
					{UID: 1002, Name: "", CharacterID: 2, WeaponID: 3, X: 7.0, Y: 6.5, HP: 80, MaxHP: 80, Alive: true},
					{UID: 1003, Name: "PresetName", CharacterID: 3, WeaponID: 4, X: 8.0, Y: 6.5, HP: 120, MaxHP: 120, Alive: true},
				},
				Enemies:     []world.RadarEnemy{{ID: 501, ConfigID: 101, Name: "地牢领主", X: 14, Y: 10, HP: 400, MaxHP: 500, Boss: true, AIState: "PHASE2"}},
				ShopStands:  []world.RadarShopStand{{ID: 601, Slot: 2, X: 4, Y: 4, ItemConfigID: 2, Price: 25, Sold: false}},
				Ores:        []world.RadarOre{{ID: 701, ConfigID: 201, X: 6, Y: 6, HP: 40, MaxHP: 40}},
				Pickups:     []world.RadarPickup{{ID: 801, ConfigID: 107, X: 9, Y: 9}},
				Projectiles: []world.RadarProjectile{{ID: 901, X: 10, Y: 10, VX: 12, VY: 0, FromPlayer: true}},
			},
		},
		gmDetail: "airdropped config_id=107",
	}
	fSess := &fakeOnlineSessions{
		list: []session.OnlineSessionInfo{{UID: 1001, Name: "AliceOnline", ConnID: "c1"}},
	}
	fLobby := &fakeLobbyRooms{
		rooms: []lobby.RoomSummary{
			{
				RoomID: 42,
				State:  "RUNNING",
				Members: []lobby.RoomMemberSummary{
					{UID: 1001, Name: "AliceLobby"},
					{UID: 1002, Name: "BobLobby"},
				},
			},
		},
	}

	adapter := &adminSpectatorAdapter{
		world:    fWorld,
		lobby:    fLobby,
		sessions: fSess,
	}

	if _, ok := adapter.SpectateRoom(999); ok {
		t.Fatalf("SpectateRoom(999) expected ok=false")
	}

	frame, ok := adapter.SpectateRoom(42)
	if !ok {
		t.Fatalf("SpectateRoom(42) expected ok=true")
	}
	if frame.RoomID != 42 || frame.Width != 24 || frame.Height != 20 || len(frame.FloorNodes) != 2 {
		t.Fatalf("unexpected frame header: %+v", frame)
	}
	if frame.FloorNodes[0].Role != "start" || frame.FloorNodes[1].Role != "boss" || frame.FloorNodes[1].RoleName != "boss" {
		t.Fatalf("unexpected floor node roles: %+v", frame.FloorNodes)
	}
	if len(frame.Players) != 3 || frame.Players[0].Name != "AliceOnline" || frame.Players[1].Name != "BobLobby" || frame.Players[2].Name != "PresetName" {
		t.Fatalf("unexpected enriched players: %+v", frame.Players)
	}
	if len(frame.ShopStands) != 1 || frame.ShopStands[0].Slot != 2 {
		t.Fatalf("unexpected shop stands: %+v", frame.ShopStands)
	}
	if len(frame.Ores) != 1 || frame.Ores[0].ConfigID != 201 || len(frame.Pickups) != 1 || len(frame.Projectiles) != 1 {
		t.Fatalf("unexpected entities: ores=%+v pickups=%+v proj=%+v", frame.Ores, frame.Pickups, frame.Projectiles)
	}

	detail, err := adapter.ExecuteGM(42, admin.GMCommand{Command: "airdrop", UID: 1001, ConfigID: 107, Reason: "test"})
	if err != nil || detail != "airdropped config_id=107" || fWorld.lastRoom != 42 || fWorld.lastCmd.ConfigID != 107 {
		t.Fatalf("ExecuteGM success failed: detail=%q err=%v lastCmd=%+v", detail, err, fWorld.lastCmd)
	}

	errCases := []struct {
		name     string
		worldErr error
		wantErr  error
		wantCode int
	}{
		{"room not found", world.ErrRoomNotFound, admin.ErrNotFound, http.StatusNotFound},
		{"invalid gm command", fmt.Errorf("%w: bad", world.ErrInvalidGMCommand), admin.ErrInvalidArgument, http.StatusBadRequest},
		{"player not in room", world.ErrPlayerNotInRoom, admin.ErrInvalidArgument, http.StatusBadRequest},
		{"no active boss", world.ErrNoActiveBoss, admin.ErrInvalidArgument, http.StatusBadRequest},
		{"gm timeout", world.ErrGMTimeout, context.DeadlineExceeded, http.StatusGatewayTimeout},
	}

	srv := admin.NewServer(admin.Config{Username: "admin", Password: "pw"}, admin.Deps{
		Spectator: adapter,
	})
	defer srv.Close()
	tok, _ := srv.TokenStore().Create("admin")
	h := srv.Handler()

	for _, tc := range errCases {
		t.Run(tc.name, func(t *testing.T) {
			fWorld.gmErr = tc.worldErr
			_, gotErr := adapter.ExecuteGM(42, admin.GMCommand{Command: "boss_phase2", Reason: "probe"})
			if !errors.Is(gotErr, tc.wantErr) {
				t.Fatalf("ExecuteGM err = %v, want %v", gotErr, tc.wantErr)
			}

			req := httptest.NewRequest(http.MethodPost, "/api/admin/rooms/42/gm", strings.NewReader(`{"command":"boss_phase2","reason":"probe"}`))
			req.Header.Set("Authorization", "Bearer "+tok)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.wantCode {
				t.Fatalf("HTTP status = %d, want %d (body=%s)", rec.Code, tc.wantCode, rec.Body.String())
			}
		})
	}
}

// ---------------------------------------------------------------- Tests: M5-P1 SeedLabProvider Adapter

func TestAdminSeedLabAdapterInspectAndBenchmark(t *testing.T) {
	lab := adminSeedLabAdapter{}

	insp := lab.InspectSeed(10086)
	if insp.Seed != 10086 {
		t.Fatalf("InspectSeed.Seed = %d, want 10086", insp.Seed)
	}
	switch insp.BossID {
	case world.BossConfigLord, world.BossConfigVoidArchmage, world.EnemyConfigBossTwinFlame, world.EnemyConfigBossColossus, world.EnemyConfigBossVoidHive:
	default:
		t.Fatalf("unexpected BossID = %d", insp.BossID)
	}
	if insp.BossName == "" {
		t.Fatalf("expected non-empty BossName")
	}
	if len(insp.StageBosses) != 3 || insp.StageBosses[0] != insp.BossID ||
		insp.StageBosses[0] == insp.StageBosses[1] || insp.StageBosses[0] == insp.StageBosses[2] || insp.StageBosses[1] == insp.StageBosses[2] {
		t.Fatalf("expected 3 unique StageBosses starting with BossID=%d, got %v", insp.BossID, insp.StageBosses)
	}
	if len(insp.Floors) != 5 {
		t.Fatalf("expected 5 floors (1-1..1-5), got %d", len(insp.Floors))
	}
	for i, fl := range insp.Floors {
		if fl.RoomCount != len(fl.Nodes) || fl.RoomCount == 0 || len(fl.MainPathNodeIDs) == 0 {
			t.Fatalf("floor[%d] invalid: %+v", i, fl)
		}
		for _, n := range fl.Nodes {
			if n.Role == "" || n.RoleName == "" {
				t.Fatalf("floor[%d] node %d missing role: %+v", i, n.NodeID, n)
			}
		}
	}

	bench, err := lab.BenchmarkSeeds(1, 20, "sequential")
	if err != nil {
		t.Fatalf("BenchmarkSeeds(1, 20, sequential) err = %v", err)
	}
	if bench.Mode != "sequential" || bench.StartSeed != 1 || bench.Count != 20 || bench.ConstraintPassCount != 20 || bench.ConstraintPassRate != 1.0 {
		t.Fatalf("unexpected benchmark result: %+v", bench)
	}
	if len(bench.BossDistribution) != 5 || len(bench.RoomCountHistogram) != 5 {
		t.Fatalf("unexpected benchmark distributions: boss=%+v hist=%+v", bench.BossDistribution, bench.RoomCountHistogram)
	}

	randBench, err := lab.BenchmarkSeeds(0, 20, "random")
	if err != nil {
		t.Fatalf("BenchmarkSeeds(0, 20, random) err = %v", err)
	}
	if randBench.Mode != "random" || randBench.StartSeed != 0 || randBench.Count != 20 || randBench.ConstraintPassCount != 20 {
		t.Fatalf("unexpected random benchmark result: %+v", randBench)
	}

	if _, err := lab.BenchmarkSeeds(1, 0, "sequential"); !errors.Is(err, admin.ErrInvalidArgument) {
		t.Fatalf("BenchmarkSeeds(count=0) err = %v, want admin.ErrInvalidArgument", err)
	}
	if _, err := lab.BenchmarkSeeds(1, 5001, "sequential"); !errors.Is(err, admin.ErrInvalidArgument) {
		t.Fatalf("BenchmarkSeeds(count=5001) err = %v, want admin.ErrInvalidArgument", err)
	}
	if _, err := lab.BenchmarkSeeds(1, 10, "unknown"); !errors.Is(err, admin.ErrInvalidArgument) {
		t.Fatalf("BenchmarkSeeds(mode=unknown) err = %v, want admin.ErrInvalidArgument", err)
	}
}

// ---------------------------------------------------------------- Tests: M5-P1 ConfigCatalogController + /api/v1/catalog Version Sync

func TestAdminConfigCatalogAdapter5ScopeApplyRevertAndCatalogSync(t *testing.T) {
	world.ResetConfigRegistryForTest()
	t.Cleanup(world.ResetConfigRegistryForTest)

	bus := event.NewBus()
	runner, err := tick.NewRunner(tick.Config{Rate: 30})
	if err != nil {
		t.Fatalf("tick.NewRunner: %v", err)
	}
	lobbyMgr := lobby.NewManager(lobby.Config{MaxPlayers: 4, MinPlayers: 2, MaxRooms: 16}, noopSender{}, noopSender{}, bus)
	worldMgr := world.NewManager(world.Config{TickRate: 30}, runner, noopSender{}, nil, bus)

	reg := world.DefaultConfigRegistry()
	ctrl := &adminConfigCatalogAdapter{
		reg:                reg,
		lobby:              lobbyMgr,
		world:              worldMgr,
		baseMinPlayers:     2,
		baseCoinMultiplier: 1.0,
	}

	apiSrv := httpapi.NewServer(nil, nil, nil)
	apiSrv.SetCatalogRuntimeProvider(newCatalogRuntimeProvider(reg, lobbyMgr, worldMgr))
	apiHandler := apiSrv.Handler()

	// Baseline checks
	base := ctrl.BaseCatalog()
	if base.Runtime.MinPlayers != 2 || base.Runtime.CoinMultiplier != 1.0 {
		t.Fatalf("unexpected base runtime: %+v", base.Runtime)
	}
	if len(base.Characters) < 4 || len(base.Weapons) < 7 || len(base.Enemies) < 9 || len(base.Items) == 0 {
		t.Fatalf("incomplete base catalog: chars=%d weapons=%d enemies=%d items=%d",
			len(base.Characters), len(base.Weapons), len(base.Enemies), len(base.Items))
	}
	origCharHP := base.Characters[0].BaseHP
	origWeaponDmg := base.Weapons[0].Damage

	// Helper to fetch /api/v1/catalog
	fetchCatalog := func(ifNoneMatch string) (*httptest.ResponseRecorder, map[string]any) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/catalog", nil)
		if ifNoneMatch != "" {
			req.Header.Set("If-None-Match", ifNoneMatch)
		}
		rec := httptest.NewRecorder()
		apiHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			return rec, nil
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode /api/v1/catalog: %v", err)
		}
		return rec, body
	}

	// Initial /api/v1/catalog returns v1 and 304 on matching ETag
	rec1, body1 := fetchCatalog("")
	if rec1.Code != http.StatusOK || rec1.Header().Get("ETag") != `"v1"` {
		t.Fatalf("initial /api/v1/catalog: code=%d etag=%q", rec1.Code, rec1.Header().Get("ETag"))
	}
	if body1["config_version"] != float64(1) {
		t.Fatalf("initial config_version = %v, want 1", body1["config_version"])
	}
	rec304, _ := fetchCatalog(`"v1"`)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("If-None-Match v1: code=%d, want 304", rec304.Code)
	}

	// Apply overrides across all 5 scopes
	ver2, err := ctrl.ValidateAndApply([]admin.RuntimeOverrideRow{
		{Scope: "runtime", ItemKey: "global", PatchJSON: json.RawMessage(`{"min_players":1,"coin_multiplier":2.5}`)},
		{Scope: "character", ItemKey: "1", PatchJSON: json.RawMessage(`{"base_hp":180,"speed":8.5}`)},
		{Scope: "weapon", ItemKey: "1", PatchJSON: json.RawMessage(`{"damage":42,"cooldown_sec":0.15}`)},
		{Scope: "enemy", ItemKey: "101", PatchJSON: json.RawMessage(`{"max_hp":999}`)},
		{Scope: "item", ItemKey: "1", PatchJSON: json.RawMessage(`{"effect_value":55,"shop_price":18}`)},
	})
	if err != nil {
		t.Fatalf("ValidateAndApply 5 scopes failed: %v", err)
	}
	if ver2 <= 1 {
		t.Fatalf("expected version > 1 after apply, got %d", ver2)
	}
	if lobbyMgr.MinPlayers() != 1 || worldMgr.CoinMultiplier() != 2.5 {
		t.Fatalf("live runtime not updated: lobby=%d world=%v, want (1, 2.5)", lobbyMgr.MinPlayers(), worldMgr.CoinMultiplier())
	}

	eff := ctrl.EffectiveCatalog()
	if eff.Runtime.MinPlayers != 1 || eff.Runtime.CoinMultiplier != 2.5 {
		t.Fatalf("effective runtime = %+v, want (1, 2.5)", eff.Runtime)
	}
	if eff.Characters[0].BaseHP != 180 || eff.Weapons[0].Damage != 42 {
		t.Fatalf("effective char/weapon not updated: charHP=%d weaponDmg=%d", eff.Characters[0].BaseHP, eff.Weapons[0].Damage)
	}
	// Base must remain immutable
	if ctrl.BaseCatalog().Characters[0].BaseHP != origCharHP || ctrl.BaseCatalog().Weapons[0].Damage != origWeaponDmg {
		t.Fatalf("base catalog mutated unexpectedly")
	}

	// /api/v1/catalog must reflect new version, runtime params, and hot-reloaded character/weapon values
	rec2, body2 := fetchCatalog(`"v1"`)
	wantETag2 := fmt.Sprintf(`"v%d"`, ver2)
	if rec2.Code != http.StatusOK || rec2.Header().Get("ETag") != wantETag2 {
		t.Fatalf("post-apply /api/v1/catalog: code=%d etag=%q want %q", rec2.Code, rec2.Header().Get("ETag"), wantETag2)
	}
	rt2 := body2["runtime_params"].(map[string]any)
	if body2["config_version"] != float64(ver2) || rt2["min_players"] != float64(1) || rt2["coin_multiplier"] != float64(2.5) {
		t.Fatalf("unexpected post-apply catalog meta: ver=%v rt=%+v", body2["config_version"], rt2)
	}
	chars2 := body2["characters"].([]any)
	if chars2[0].(map[string]any)["base_hp"] != float64(180) {
		t.Fatalf("expected hot-reloaded char[0].base_hp=180 in /api/v1/catalog, got %v", chars2[0])
	}

	// Invalid override must map to admin.ErrInvalidArgument without mutating state
	if _, err := ctrl.ValidateAndApply([]admin.RuntimeOverrideRow{
		{Scope: "weapon", ItemKey: "1", PatchJSON: json.RawMessage(`{"damage":-5}`)},
	}); !errors.Is(err, admin.ErrInvalidArgument) {
		t.Fatalf("invalid override err = %v, want admin.ErrInvalidArgument", err)
	}
	if _, err := ctrl.ValidateAndApply([]admin.RuntimeOverrideRow{
		{Scope: "runtime", ItemKey: "global", PatchJSON: json.RawMessage(`{invalid`)},
	}); !errors.Is(err, admin.ErrInvalidArgument) {
		t.Fatalf("malformed json override err = %v, want admin.ErrInvalidArgument", err)
	}
	if lobbyMgr.MinPlayers() != 1 || ctrl.EffectiveCatalog().Weapons[0].Damage != 42 {
		t.Fatalf("invalid override must not mutate active state")
	}

	// Revert all overrides -> restores baseline & advances version + ETag
	ver3, err := ctrl.ValidateAndApply(nil)
	if err != nil {
		t.Fatalf("ValidateAndApply(nil) revert failed: %v", err)
	}
	if ver3 <= ver2 {
		t.Fatalf("expected version to advance on revert: ver3=%d <= ver2=%d", ver3, ver2)
	}
	if lobbyMgr.MinPlayers() != 2 || worldMgr.CoinMultiplier() != 1.0 {
		t.Fatalf("live runtime not reverted: lobby=%d world=%v, want (2, 1.0)", lobbyMgr.MinPlayers(), worldMgr.CoinMultiplier())
	}
	if ctrl.EffectiveCatalog().Characters[0].BaseHP != origCharHP || ctrl.EffectiveCatalog().Weapons[0].Damage != origWeaponDmg {
		t.Fatalf("effective catalog not reverted to baseline")
	}

	rec3, body3 := fetchCatalog(wantETag2)
	wantETag3 := fmt.Sprintf(`"v%d"`, ver3)
	if rec3.Code != http.StatusOK || rec3.Header().Get("ETag") != wantETag3 {
		t.Fatalf("post-revert /api/v1/catalog: code=%d etag=%q want %q", rec3.Code, rec3.Header().Get("ETag"), wantETag3)
	}
	rt3 := body3["runtime_params"].(map[string]any)
	if rt3["min_players"] != float64(2) || rt3["coin_multiplier"] != float64(1.0) {
		t.Fatalf("post-revert catalog runtime_params = %+v, want (2, 1.0)", rt3)
	}
}

// ---------------------------------------------------------------- Tests: M5-P2 LoadTestController Adapter

func TestAdminLoadTestAdapterLifecycleAndErrorMapping(t *testing.T) {
	runner, err := tick.NewRunner(tick.Config{Rate: 30})
	if err != nil {
		t.Fatalf("tick.NewRunner: %v", err)
	}
	runCtx, cancelRun := context.WithCancel(context.Background())
	runDone := make(chan struct{})
	go func() {
		defer close(runDone)
		runner.Run(runCtx)
	}()

	loadTester := world.NewLoadTester(runner, 30)
	t.Cleanup(func() {
		// Mirror main.go shutdown order: close loadTester BEFORE stopping runner.
		loadTester.Close()
		cancelRun()
		runner.Stop()
		<-runDone
	})

	adapter := &adminLoadTestAdapter{tester: loadTester}

	// Error mapping helper checks
	if got := mapLoadTestErr(world.ErrLoadTestRunning); !errors.Is(got, admin.ErrConflict) {
		t.Fatalf("mapLoadTestErr(ErrLoadTestRunning) = %v, want admin.ErrConflict", got)
	}
	if got := mapLoadTestErr(fmt.Errorf("wrap: %w", world.ErrInvalidLoadTestConfig)); !errors.Is(got, admin.ErrInvalidArgument) {
		t.Fatalf("mapLoadTestErr(ErrInvalidLoadTestConfig) = %v, want admin.ErrInvalidArgument", got)
	}

	// Invalid config -> admin.ErrInvalidArgument
	if _, err := adapter.StartLoadTest(admin.LoadTestConfig{Rooms: 0, PlayersPerRoom: 2, DurationSec: 10}); !errors.Is(err, admin.ErrInvalidArgument) {
		t.Fatalf("StartLoadTest(invalid rooms) err = %v, want admin.ErrInvalidArgument", err)
	}

	// Initial idle status
	idle := adapter.LoadTestStatus()
	if idle.Running || idle.ActiveRooms != 0 || idle.Points == nil {
		t.Fatalf("initial idle status unexpected: %+v", idle)
	}

	// Start load test
	started, err := adapter.StartLoadTest(admin.LoadTestConfig{
		Rooms:          2,
		PlayersPerRoom: 2,
		DurationSec:    15,
	})
	if err != nil {
		t.Fatalf("StartLoadTest failed: %v", err)
	}
	if !started.Running || started.Rooms != 2 || started.PlayersPerRoom != 2 || started.DurationSec != 15 || started.StartedAt == nil || started.ActiveRooms != 2 || started.TotalEntities <= 0 {
		t.Fatalf("unexpected started status: %+v", started)
	}

	// Second concurrent start -> admin.ErrConflict directly AND HTTP 409 via admin.Server
	if _, err := adapter.StartLoadTest(admin.LoadTestConfig{
		Rooms:          1,
		PlayersPerRoom: 1,
		DurationSec:    10,
	}); !errors.Is(err, admin.ErrConflict) {
		t.Fatalf("concurrent StartLoadTest err = %v, want admin.ErrConflict", err)
	}

	srv := admin.NewServer(admin.Config{Username: "admin", Password: "pw"}, admin.Deps{
		LoadTest: adapter,
	})
	defer srv.Close()
	tok, _ := srv.TokenStore().Create("admin")
	h := srv.Handler()

	reqConflict := httptest.NewRequest(http.MethodPost, "/api/admin/loadtest/start", strings.NewReader(`{"rooms":1,"players_per_room":1,"duration_sec":10,"reason":"dup start"}`))
	reqConflict.Header.Set("Authorization", "Bearer "+tok)
	recConflict := httptest.NewRecorder()
	h.ServeHTTP(recConflict, reqConflict)
	if recConflict.Code != http.StatusConflict {
		t.Fatalf("concurrent HTTP start status = %d, want 409 (body=%s)", recConflict.Code, recConflict.Body.String())
	}

	// Poll status while running
	cur := adapter.LoadTestStatus()
	if !cur.Running || cur.ActiveRooms != 2 {
		t.Fatalf("running LoadTestStatus unexpected: %+v", cur)
	}

	// Stop load test
	stopped := adapter.StopLoadTest()
	if stopped.Running || stopped.FinishedAt == nil || stopped.ActiveRooms != 0 || stopped.TotalEntities != 0 {
		t.Fatalf("stopped status unexpected: %+v", stopped)
	}
	if units := runner.Stats().UnitCount; units != 0 {
		t.Fatalf("expected 0 tick units after stop, got %d", units)
	}
}

// ---------------------------------------------------------------- Tests: M5-P2 TelemetryIngestor Adapter

type fakeTickStatsProvider struct {
	stats tick.TickStats
}

func (f fakeTickStatsProvider) Stats() tick.TickStats { return f.stats }

func TestAdminTelemetryIngestorAdapterFeedsAndEnriches(t *testing.T) {
	netem := kcp2k.NewNetEm()
	defer netem.Close()
	if err := netem.SetConfig(kcp2k.NetEmConfig{
		DelayMs:     80,
		JitterMs:    15,
		LossPercent: 3.5,
		Direction:   kcp2k.NetEmDirectionBoth,
	}); err != nil {
		t.Fatalf("netem.SetConfig: %v", err)
	}

	fakeTick := fakeTickStatsProvider{
		stats: tick.TickStats{
			RateHz: 30,
			AvgMs:  4.2,
			P95Ms:  7.5,
			P99Ms:  9.8,
			MaxMs:  12.1,
		},
	}

	adminSrv := admin.NewServer(admin.Config{
		Username:        "admin",
		Password:        "pw",
		DebugAPIEnabled: true,
	}, admin.Deps{
		NetEm:   netem,
		Runtime: &adminRuntimeAdapter{runner: fakeTick},
	})
	defer adminSrv.Close()

	apiSrv := httpapi.NewServer(nil, nil, nil)
	apiSrv.SetTelemetryIngestor(adminTelemetryIngestorAdapter{adminSrv})
	apiHandler := apiSrv.Handler()

	// When DebugAPIEnabled is false, POST /api/v1/debug/client-metrics must remain 403 even with ingestor wired.
	req403 := httptest.NewRequest(http.MethodPost, "/api/v1/debug/client-metrics", strings.NewReader(`{"session_id":"exp-1","uid":"9000000000000001","room_id":7,"fps":60,"rtt_ms":160,"avg_pos_error":0.12,"reconciliations_per_sec":2.5,"prediction_enabled":true,"interpolation_enabled":true}`))
	rec403 := httptest.NewRecorder()
	apiHandler.ServeHTTP(rec403, req403)
	if rec403.Code != http.StatusForbidden {
		t.Fatalf("debug disabled status = %d, want 403 (body=%s)", rec403.Code, rec403.Body.String())
	}

	// Enable debug API and ingest two samples (prediction ON & OFF).
	apiSrv.SetDebugEnabled(true)

	postSample := func(body string, wantCount int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/debug/client-metrics", strings.NewReader(body))
		rec := httptest.NewRecorder()
		apiHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST client-metrics status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
		}
		var resp struct {
			OK          bool `json:"ok"`
			SampleCount int  `json:"sample_count"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode client-metrics resp: %v", err)
		}
		if !resp.OK || resp.SampleCount != wantCount {
			t.Fatalf("client-metrics resp = %+v, want ok=true sample_count=%d", resp, wantCount)
		}
	}

	postSample(`{"session_id":"exp-1","uid":"9000000000000001","room_id":7,"fps":60,"rtt_ms":165.5,"avg_pos_error":0.15,"reconciliations_per_sec":3.0,"prediction_enabled":true,"interpolation_enabled":true}`, 1)
	postSample(`{"session_id":"exp-1","uid":"9000000000000001","room_id":7,"fps":59.5,"rtt_ms":168.0,"avg_pos_error":0.95,"reconciliations_per_sec":0.0,"prediction_enabled":false,"interpolation_enabled":false}`, 2)

	// Query GET /api/admin/netem/metrics and assert NetEm + Tick enrichment & prediction summary.
	tok, _ := adminSrv.TokenStore().Create("admin")
	reqMetrics := httptest.NewRequest(http.MethodGet, "/api/admin/netem/metrics?session_id=exp-1", nil)
	reqMetrics.Header.Set("Authorization", "Bearer "+tok)
	recMetrics := httptest.NewRecorder()
	adminSrv.Handler().ServeHTTP(recMetrics, reqMetrics)
	if recMetrics.Code != http.StatusOK {
		t.Fatalf("GET /api/admin/netem/metrics status = %d, want 200 (body=%s)", recMetrics.Code, recMetrics.Body.String())
	}

	var metrics admin.TelemetryMetricsResponse
	if err := json.Unmarshal(recMetrics.Body.Bytes(), &metrics); err != nil {
		t.Fatalf("decode netem metrics: %v", err)
	}
	if !metrics.DebugAPIEnabled || metrics.TotalSamples != 2 || len(metrics.Samples) != 2 {
		t.Fatalf("unexpected metrics header: %+v", metrics)
	}
	if metrics.Summary.PredictionOn.Count != 1 || metrics.Summary.PredictionOff.Count != 1 {
		t.Fatalf("unexpected prediction summary: %+v", metrics.Summary)
	}
	for i, s := range metrics.Samples {
		if s.TS.IsZero() {
			t.Fatalf("sample[%d] missing enriched TS", i)
		}
		if s.UID != 9000000000000001 || s.SessionID != "exp-1" || s.RoomID != 7 {
			t.Fatalf("sample[%d] identity mismatch: %+v", i, s)
		}
		if s.NetEmDelayMs != 80 || s.NetEmJitterMs != 15 || s.NetEmLossPercent != 3.5 {
			t.Fatalf("sample[%d] NetEm enrichment mismatch: delay=%d jitter=%d loss=%v", i, s.NetEmDelayMs, s.NetEmJitterMs, s.NetEmLossPercent)
		}
		if s.TickAvgMs != 4.2 || s.TickP99Ms != 9.8 {
			t.Fatalf("sample[%d] Tick enrichment mismatch: avg=%v p99=%v", i, s.TickAvgMs, s.TickP99Ms)
		}
	}
}
