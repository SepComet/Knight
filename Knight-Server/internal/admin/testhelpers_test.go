package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// Snowflake IDs strictly larger than 2^53 (9007199254740992) to verify string encoding.
const (
	testUID1     uint64 = 1891234567890123456
	testUID2     uint64 = 1891234567890123457
	testMatchID1 uint64 = 2891234567890123456
	testSeed1    uint64 = 9876543210987654321
	testLedgerID uint64 = 3891234567890123456
	testAuditID  uint64 = 4891234567890123456
)

// ---------------------------------------------------------------- Fake Store

type fakeStore struct {
	mu sync.Mutex

	pingErr error

	overview     DashboardOverviewData
	overviewDays int
	balance      BalanceStats

	users          map[uint64]*fakeUserRecord
	lastUserFilter UserListFilter

	matches         map[uint64]MatchDetailResponse
	lastMatchFilter MatchListFilter

	overrides map[string]RuntimeOverrideRecord
	overrideV uint32

	auditLogs []AuditLogItem
	nextAudit uint64
}

type fakeUserRecord struct {
	user          AdminUserItem
	characters    map[uint32]AdminCharacterDetail
	ledger        []CoinLedgerEntry
	recentMatches []PlayerMatchSummary
}

func newFakeStore() *fakeStore {
	now := time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
	lastLogin := now.Add(30 * time.Minute)
	fs := &fakeStore{
		users:     make(map[uint64]*fakeUserRecord),
		matches:   make(map[uint64]MatchDetailResponse),
		overrides: make(map[string]RuntimeOverrideRecord),
		nextAudit: testAuditID,
		overview: DashboardOverviewData{
			TotalUsers: 2,
			Matches24h: 12,
			WinRate24h: 0.75,
			DailyMatches: []DailyMatchPoint{
				{Date: "2026-12-22", Total: 12, Victories: 9, Defeats: 3},
			},
			CoinFlow: []DailyCoinFlowPoint{
				{Date: "2026-12-22", FaucetMatch: 500, FaucetAdmin: 100, SinkUnlock: 100, SinkUpgrade: 50},
			},
		},
		balance: BalanceStats{
			Weapons: []WeaponBalanceStat{
				{WeaponID: 1, Picks: 10, Wins: 7, WinRate: 0.7, AvgDamage: 1200},
			},
			Characters: []CharacterBalanceStat{
				{CharacterID: 1, Picks: 10, Wins: 7, WinRate: 0.7, SurvivalRate: 0.9, AvgDamageDealt: 1200, AvgDamageTaken: 200},
			},
			Bosses: []BossBalanceStat{
				{BossID: 101, Matches: 8, Victories: 6, WinRate: 0.75},
			},
			StageFunnel: []StageFunnelPoint{
				{Stage: "1-1", Count: 12},
				{Stage: "1-2", Count: 10},
				{Stage: "1-3", Count: 8},
				{Stage: "clear", Count: 6},
			},
		},
	}

	fs.users[testUID1] = &fakeUserRecord{
		user: AdminUserItem{
			UID:          testUID1,
			Username:     "alice",
			Nickname:     "alice",
			Coins:        500,
			Status:       0,
			TotalMatches: 5,
			Wins:         4,
			CreatedAt:    now,
			LastLoginAt:  &lastLogin,
		},
		characters: map[uint32]AdminCharacterDetail{
			1: {CharacterID: 1, Level: 2, Exp: 10, AcquiredAt: now},
		},
		ledger: []CoinLedgerEntry{
			{ID: testLedgerID, UID: testUID1, Delta: 100, BalanceAfter: 500, Source: "match_reward", RefID: "2891234567890123456", CreatedAt: now},
		},
		recentMatches: []PlayerMatchSummary{
			{
				MatchID: testMatchID1, Outcome: 1, DurationSec: 210, Seed: testSeed1,
				ReachedStage: "1-3", RoomsCleared: 14, BossID: 101,
				CharacterID: 1, WeaponID: 1, Kills: 35, DamageDealt: 1400, DamageTaken: 120, Alive: true, FinishedAt: now,
			},
		},
	}
	fs.users[testUID2] = &fakeUserRecord{
		user: AdminUserItem{
			UID:       testUID2,
			Username:  "bob",
			Coins:     50,
			Status:    1,
			BanReason: "cheat",
			CreatedAt: now,
		},
		characters: map[uint32]AdminCharacterDetail{
			1: {CharacterID: 1, Level: 1, AcquiredAt: now},
		},
	}

	fs.matches[testMatchID1] = MatchDetailResponse{
		Match: MatchListItem{
			MatchID: testMatchID1, Outcome: 1, DurationSec: 210, Seed: testSeed1,
			ReachedStage: "1-3", RoomsCleared: 14, BossID: 101, PlayerCount: 1, FinishedAt: now,
		},
		Players: []MatchPlayerDetail{
			{
				UID: testUID1, Username: "alice", CharacterID: 1, WeaponID: 1,
				Kills: 35, DamageDealt: 1400, DamageTaken: 120, Alive: true,
			},
		},
	}
	return fs
}

func (f *fakeStore) Ping(_ context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pingErr
}

func (f *fakeStore) GetDashboardOverview(_ context.Context, days int) (DashboardOverviewData, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.overviewDays = days
	return f.overview, nil
}

func (f *fakeStore) GetBalanceStats(_ context.Context) (BalanceStats, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.balance, nil
}

func (f *fakeStore) ListUsers(_ context.Context, filter UserListFilter) ([]AdminUserItem, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastUserFilter = filter
	onlineMap := make(map[uint64]struct{}, len(filter.OnlineUIDs))
	for _, uid := range filter.OnlineUIDs {
		onlineMap[uid] = struct{}{}
	}
	var out []AdminUserItem
	for _, rec := range f.users {
		if filter.Status != nil && rec.user.Status != *filter.Status {
			continue
		}
		if filter.OnlineOnly {
			if _, ok := onlineMap[rec.user.UID]; !ok {
				continue
			}
		}
		u := rec.user
		u.Characters = make([]AdminCharacterBrief, 0, len(rec.characters))
		for _, ch := range rec.characters {
			u.Characters = append(u.Characters, AdminCharacterBrief{CharacterID: ch.CharacterID, Level: ch.Level})
		}
		out = append(out, u)
	}
	return out, int64(len(out)), nil
}

func (f *fakeStore) GetUserDetail(_ context.Context, uid uint64) (AdminUserDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rec, ok := f.users[uid]
	if !ok {
		return AdminUserDetail{}, ErrNotFound
	}
	chars := make([]AdminCharacterDetail, 0, len(rec.characters))
	briefs := make([]AdminCharacterBrief, 0, len(rec.characters))
	for _, ch := range rec.characters {
		chars = append(chars, ch)
		briefs = append(briefs, AdminCharacterBrief{CharacterID: ch.CharacterID, Level: ch.Level})
	}
	u := rec.user
	u.Characters = briefs
	return AdminUserDetail{
		Player:        u,
		Characters:    chars,
		Ledger:        append([]CoinLedgerEntry(nil), rec.ledger...),
		RecentMatches: append([]PlayerMatchSummary(nil), rec.recentMatches...),
	}, nil
}

func (f *fakeStore) AdjustCoinsTx(_ context.Context, in AdjustCoinsInput) (uint64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rec, ok := f.users[in.UID]
	if !ok {
		return 0, ErrNotFound
	}
	before := rec.user.Coins
	if in.Delta < 0 && uint64(-in.Delta) > rec.user.Coins {
		return 0, ErrInsufficientCoins
	}
	if in.Delta > 0 {
		rec.user.Coins += uint64(in.Delta)
	} else {
		rec.user.Coins -= uint64(-in.Delta)
	}
	rec.ledger = append(rec.ledger, CoinLedgerEntry{
		ID:           f.nextAudit + 1000,
		UID:          in.UID,
		Delta:        in.Delta,
		BalanceAfter: rec.user.Coins,
		Source:       "admin_adjust",
		Remark:       in.Reason,
		CreatedAt:    time.Now().UTC(),
	})
	f.appendAuditLocked(AuditLogInput{
		Operator:   in.Operator,
		Action:     "adjust_coins",
		TargetType: "user",
		TargetID:   "uid",
		BeforeJSON: mustMarshalRaw(map[string]any{"coins": before}),
		AfterJSON:  mustMarshalRaw(map[string]any{"coins": rec.user.Coins}),
		Reason:     in.Reason,
		RemoteIP:   in.RemoteIP,
	})
	return rec.user.Coins, nil
}

func (f *fakeStore) SetCharacterTx(_ context.Context, in SetCharacterInput) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	rec, ok := f.users[in.UID]
	if !ok {
		return ErrNotFound
	}
	before := rec.characters[in.CharacterID]
	rec.characters[in.CharacterID] = AdminCharacterDetail{
		CharacterID: in.CharacterID,
		Level:       in.Level,
		AcquiredAt:  time.Now().UTC(),
	}
	f.appendAuditLocked(AuditLogInput{
		Operator:   in.Operator,
		Action:     "set_character",
		TargetType: "user",
		TargetID:   "uid",
		BeforeJSON: mustMarshalRaw(before),
		AfterJSON:  mustMarshalRaw(map[string]any{"character_id": in.CharacterID, "level": in.Level}),
		Reason:     in.Reason,
		RemoteIP:   in.RemoteIP,
	})
	return nil
}

func (f *fakeStore) SetBanTx(_ context.Context, in SetBanInput) (BanResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rec, ok := f.users[in.UID]
	if !ok {
		return BanResult{}, ErrNotFound
	}
	if in.Banned {
		rec.user.Status = 1
		rec.user.BanReason = in.Reason
		rec.user.BannedUntil = in.BannedUntil
	} else {
		rec.user.Status = 0
		rec.user.BanReason = ""
		rec.user.BannedUntil = nil
	}
	action := "ban_user"
	if !in.Banned {
		action = "unban_user"
	}
	f.appendAuditLocked(AuditLogInput{
		Operator:   in.Operator,
		Action:     action,
		TargetType: "user",
		TargetID:   "uid",
		AfterJSON:  mustMarshalRaw(map[string]any{"status": rec.user.Status}),
		Reason:     in.Reason,
		RemoteIP:   in.RemoteIP,
	})
	return BanResult{
		Status:      rec.user.Status,
		BanReason:   rec.user.BanReason,
		BannedUntil: rec.user.BannedUntil,
	}, nil
}

func (f *fakeStore) ListMatches(_ context.Context, filter MatchListFilter) ([]MatchListItem, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastMatchFilter = filter
	out := make([]MatchListItem, 0, len(f.matches))
	for _, m := range f.matches {
		if filter.Outcome != nil && m.Match.Outcome != *filter.Outcome {
			continue
		}
		if filter.BossID != nil && m.Match.BossID != *filter.BossID {
			continue
		}
		if filter.Seed != nil && m.Match.Seed != *filter.Seed {
			continue
		}
		out = append(out, m.Match)
	}
	return out, int64(len(out)), nil
}

func (f *fakeStore) GetMatchDetail(_ context.Context, matchID uint64) (MatchDetailResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, ok := f.matches[matchID]
	if !ok {
		return MatchDetailResponse{}, ErrNotFound
	}
	return m, nil
}

func (f *fakeStore) ListRuntimeOverrides(_ context.Context) ([]RuntimeOverrideRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]RuntimeOverrideRecord, 0, len(f.overrides))
	for _, rec := range f.overrides {
		out = append(out, rec)
	}
	return out, nil
}

func (f *fakeStore) UpsertRuntimeOverrideTx(_ context.Context, in UpsertOverrideInput) (uint32, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.overrideV++
	key := in.Scope + "/" + in.Key
	f.overrides[key] = RuntimeOverrideRecord{
		Scope:     in.Scope,
		Key:       in.Key,
		PatchJSON: append(json.RawMessage(nil), in.PatchJSON...),
		Version:   f.overrideV,
		UpdatedBy: in.Operator,
		UpdatedAt: time.Now().UTC(),
	}
	f.appendAuditLocked(AuditLogInput{
		Operator:   in.Operator,
		Action:     "update_config",
		TargetType: "config",
		TargetID:   key,
		BeforeJSON: in.BeforeJSON,
		AfterJSON:  in.AfterJSON,
		Reason:     in.Reason,
		RemoteIP:   in.RemoteIP,
	})
	return f.overrideV, nil
}

func (f *fakeStore) DeleteRuntimeOverrideTx(_ context.Context, in DeleteOverrideInput) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := in.Scope + "/" + in.Key
	delete(f.overrides, key)
	f.appendAuditLocked(AuditLogInput{
		Operator:   in.Operator,
		Action:     "delete_config",
		TargetType: "config",
		TargetID:   key,
		BeforeJSON: in.BeforeJSON,
		AfterJSON:  in.AfterJSON,
		Reason:     in.Reason,
		RemoteIP:   in.RemoteIP,
	})
	return nil
}

func (f *fakeStore) InsertAuditLog(_ context.Context, entry AuditLogInput) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.appendAuditLocked(entry)
	return nil
}

func (f *fakeStore) ListAuditLogs(_ context.Context, filter AuditLogFilter) ([]AuditLogItem, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []AuditLogItem
	for _, item := range f.auditLogs {
		if filter.Operator != "" && item.Operator != filter.Operator {
			continue
		}
		if filter.Action != "" && item.Action != filter.Action {
			continue
		}
		if filter.TargetType != "" && item.TargetType != filter.TargetType {
			continue
		}
		if filter.TargetID != "" && item.TargetID != filter.TargetID {
			continue
		}
		out = append(out, item)
	}
	return out, int64(len(out)), nil
}

func (f *fakeStore) appendAuditLocked(in AuditLogInput) {
	id := f.nextAudit
	f.nextAudit++
	f.auditLogs = append(f.auditLogs, AuditLogItem{
		ID:         id,
		Operator:   in.Operator,
		Action:     in.Action,
		TargetType: in.TargetType,
		TargetID:   in.TargetID,
		BeforeJSON: in.BeforeJSON,
		AfterJSON:  in.AfterJSON,
		Reason:     in.Reason,
		RemoteIP:   in.RemoteIP,
		CreatedAt:  time.Now().UTC(),
	})
}

func (f *fakeStore) auditCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.auditLogs)
}

func (f *fakeStore) lastAudit() AuditLogItem {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.auditLogs[len(f.auditLogs)-1]
}

// ---------------------------------------------------------------- Other Fakes

type fakeRuntime struct {
	mu       sync.Mutex
	tick     TickStats
	sessions []OnlineSessionInfo
}

func (r *fakeRuntime) TickStats() TickStats {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.tick
}

func (r *fakeRuntime) OnlineSessions() []OnlineSessionInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]OnlineSessionInfo(nil), r.sessions...)
}

type fakeRooms struct {
	mu      sync.Mutex
	waiting map[uint32]WaitingRoomSummary
	running map[uint32]RunningRoomSummary
}

func (r *fakeRooms) WaitingRooms() []WaitingRoomSummary {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]WaitingRoomSummary, 0, len(r.waiting))
	for _, rm := range r.waiting {
		out = append(out, rm)
	}
	return out
}

func (r *fakeRooms) RunningRooms() []RunningRoomSummary {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]RunningRoomSummary, 0, len(r.running))
	for _, rm := range r.running {
		out = append(out, rm)
	}
	return out
}

func (r *fakeRooms) ForceCloseWaitingRoom(roomID uint32) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.waiting[roomID]; ok {
		delete(r.waiting, roomID)
		return true
	}
	return false
}

func (r *fakeRooms) ForceCloseRunningRoom(roomID uint32, _ string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.running[roomID]; ok {
		delete(r.running, roomID)
		return true
	}
	return false
}

type fakePlayerCtrl struct {
	mu             sync.Mutex
	revokedUIDs    []uint64
	kickedUIDs     []uint64
	kickReasons    []string
	invalidatedUID []uint64
	kickResult     bool
}

func (p *fakePlayerCtrl) RevokePlayerTokens(uid uint64) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.revokedUIDs = append(p.revokedUIDs, uid)
	return 1
}

func (p *fakePlayerCtrl) KickPlayer(uid uint64, reason string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.kickedUIDs = append(p.kickedUIDs, uid)
	p.kickReasons = append(p.kickReasons, reason)
	return p.kickResult
}

func (p *fakePlayerCtrl) InvalidateCharacterCache(uid uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.invalidatedUID = append(p.invalidatedUID, uid)
}

type fakeRuntimeConfig struct {
	mu             sync.Mutex
	minPlayers     int
	coinMultiplier float64
}

func (c *fakeRuntimeConfig) SetMinPlayers(n int) {
	c.mu.Lock()
	c.minPlayers = n
	c.mu.Unlock()
}

func (c *fakeRuntimeConfig) MinPlayers() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.minPlayers
}

func (c *fakeRuntimeConfig) SetCoinMultiplier(m float64) {
	c.mu.Lock()
	c.coinMultiplier = m
	c.mu.Unlock()
}

func (c *fakeRuntimeConfig) CoinMultiplier() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.coinMultiplier
}

// ---------------------------------------------------------------- HTTP Helpers

func doReq(t *testing.T, h http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != nil {
		switch v := body.(type) {
		case string:
			r = bytes.NewBufferString(v)
		default:
			b, err := json.Marshal(v)
			if err != nil {
				t.Fatalf("marshal request body: %v", err)
			}
			r = bytes.NewReader(b)
		}
	}
	req := httptest.NewRequest(method, path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.RemoteAddr = "127.0.0.1:54321"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func loginAdmin(t *testing.T, h http.Handler, user, pass string) string {
	t.Helper()
	rec := doReq(t, h, http.MethodPost, "/api/admin/login", "", map[string]string{
		"username": user,
		"password": pass,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("login failed: status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Token    string `json:"token"`
		Operator string `json:"operator"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode login resp: %v", err)
	}
	if resp.Token == "" || resp.Operator != user {
		t.Fatalf("unexpected login resp: %+v", resp)
	}
	return resp.Token
}

func decodeMap(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode JSON failed (status=%d body=%s): %v", rec.Code, rec.Body.String(), err)
	}
	return out
}
