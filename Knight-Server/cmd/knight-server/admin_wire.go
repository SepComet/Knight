package main

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"knight-server/internal/account"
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

	knight "knight-server/protogen"
)

// ---------------------------------------------------------------- Internal Backend Interfaces

type adminStoreBackend interface {
	Ping(ctx context.Context) error
	AdminGetDashboardOverview(ctx context.Context, days int) (store.DashboardOverview, error)
	AdminGetBalanceStats(ctx context.Context) (store.BalanceStats, error)
	AdminListUsers(ctx context.Context, filter store.AdminUserFilter) ([]store.AdminUserSummary, int64, error)
	AdminGetUserDetail(ctx context.Context, uid uint64) (store.AdminUserDetail, error)
	ListMatchesByUID(ctx context.Context, uid uint64) ([]store.MatchRow, error)
	AdminAdjustCoinsTx(ctx context.Context, uid uint64, delta int64, audit store.AuditLogInput) (uint64, error)
	AdminSetCharacterTx(ctx context.Context, uid uint64, characterID uint32, level uint32, audit store.AuditLogInput) (store.CharacterRow, error)
	AdminSetBanTx(ctx context.Context, uid uint64, banned bool, reason string, bannedUntil *time.Time, audit store.AuditLogInput) (store.User, error)
	AdminListMatches(ctx context.Context, filter store.AdminMatchFilter) ([]store.AdminMatchSummary, int64, error)
	AdminGetMatchDetail(ctx context.Context, matchID uint64) (store.AdminMatchDetail, error)
	ListRuntimeOverrides(ctx context.Context) ([]store.RuntimeOverrideRow, error)
	UpsertRuntimeOverrideTx(ctx context.Context, scope, itemKey string, patchJSON []byte, updatedBy string, audit store.AuditLogInput) (store.RuntimeOverrideRow, error)
	DeleteRuntimeOverrideTx(ctx context.Context, scope, itemKey string, audit store.AuditLogInput) (bool, error)
	InsertAuditLog(ctx context.Context, in store.AuditLogInput) (uint64, error)
	ListAuditLogs(ctx context.Context, filter store.AuditLogFilter) ([]store.AuditLogRow, int64, error)
}

type tickStatsProvider interface {
	Stats() tick.TickStats
}

type onlineSessionProvider interface {
	OnlineSnapshot() []session.OnlineSessionInfo
}

type lobbyRoomBackend interface {
	RoomsSnapshot() []lobby.RoomSummary
	ForceCloseRoom(roomID uint32) bool
}

type worldRoomBackend interface {
	RoomsSnapshot() []world.BattleRoomSummary
	ForceCloseRoom(roomID uint32, reason string) bool
}

type tokenRevoker interface {
	RevokeByUID(uid uint64) int
}

type playerKicker interface {
	KickUID(uid uint64, reason string) bool
}

type characterCacheInvalidator interface {
	InvalidateCharacterCache(uid uint64)
}

type lobbyMinPlayersConfig interface {
	SetMinPlayers(n int)
	MinPlayers() int
}

type worldCoinMultConfig interface {
	SetCoinMultiplier(mult float64)
	CoinMultiplier() float64
}

// Compile-time contract assertions between concrete server packages and admin interfaces.
var (
	_ adminStoreBackend            = (*store.Store)(nil)
	_ tickStatsProvider            = (*tick.Runner)(nil)
	_ onlineSessionProvider        = (*session.Manager)(nil)
	_ lobbyRoomBackend             = (*lobby.Manager)(nil)
	_ worldRoomBackend             = (*world.Manager)(nil)
	_ tokenRevoker                 = (*auth.TokenStore)(nil)
	_ playerKicker                 = (*session.Manager)(nil)
	_ characterCacheInvalidator    = (*account.Service)(nil)
	_ lobbyMinPlayersConfig        = (*lobby.Manager)(nil)
	_ worldCoinMultConfig          = (*world.Manager)(nil)
	_ admin.NetEmController        = (*kcp2k.NetEm)(nil)
	_ admin.Store                  = (*adminStoreAdapter)(nil)
	_ admin.RuntimeSource          = (*adminRuntimeAdapter)(nil)
	_ admin.RoomController         = (*adminRoomAdapter)(nil)
	_ admin.PlayerSessionController = (*adminPlayerSessionAdapter)(nil)
	_ admin.RuntimeConfigApplier   = (*adminRuntimeConfigAdapter)(nil)
)

// ---------------------------------------------------------------- Wiring Entrypoints

func newAdminServer(
	cfg config.Config,
	st *store.Store,
	runner *tick.Runner,
	sessions *session.Manager,
	lobbyMgr *lobby.Manager,
	worldMgr *world.Manager,
	accounts *account.Service,
	tokens *auth.TokenStore,
	netem *kcp2k.NetEm,
	bus *event.Bus,
) *admin.Server {
	adminCfg := admin.Config{
		Username:           cfg.AdminUser,
		Password:           cfg.AdminPassword,
		TokenTTL:           cfg.AdminTokenTTL,
		DevDesignSync:      cfg.DevDesignSync,
		DebugAPIEnabled:    cfg.DebugAPIEnabled,
		PulseInterval:      time.Second,
		BaseMinPlayers:     cfg.MinPlayers,
		BaseCoinMultiplier: 1.0,
	}

	var deps admin.Deps
	if st != nil {
		deps.Store = &adminStoreAdapter{st: st}
	}
	deps.Runtime = &adminRuntimeAdapter{
		runner:   runner,
		sessions: sessions,
	}
	deps.Rooms = &adminRoomAdapter{
		lobby:    lobbyMgr,
		world:    worldMgr,
		sessions: sessions,
	}
	deps.Players = &adminPlayerSessionAdapter{
		tokens:   tokens,
		sessions: sessions,
		accounts: accounts,
	}
	if netem != nil {
		deps.NetEm = netem
	}
	if bus != nil {
		deps.Events = admin.NewBusEventSubscriber(bus)
	}
	deps.RuntimeConfig = &adminRuntimeConfigAdapter{
		lobby: lobbyMgr,
		world: worldMgr,
	}
	return admin.NewServer(adminCfg, deps)
}

func newAdminHTTPServer(port int, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              ":" + strconv.Itoa(port),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		// Do not set WriteTimeout so long-lived SSE streams (/api/admin/stream/events) never time out.
	}
}

// ---------------------------------------------------------------- Store Adapter

type adminStoreAdapter struct {
	st adminStoreBackend
}

func mapStoreErr(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		return admin.ErrNotFound
	case errors.Is(err, store.ErrInsufficientCoins):
		return admin.ErrInsufficientCoins
	case errors.Is(err, store.ErrInvalidArgument):
		return admin.ErrInvalidArgument
	default:
		return err
	}
}

func normalizeStoreUserSort(sort string) string {
	switch sort {
	case "coins", "coins_desc", "-coins":
		return "coins"
	case "matches", "matches_desc", "total_matches", "-total_matches":
		return "matches"
	default:
		return "created_at"
	}
}

func (a *adminStoreAdapter) Ping(ctx context.Context) error {
	return a.st.Ping(ctx)
}

func (a *adminStoreAdapter) GetDashboardOverview(ctx context.Context, days int) (admin.DashboardOverviewData, error) {
	ov, err := a.st.AdminGetDashboardOverview(ctx, days)
	if err != nil {
		return admin.DashboardOverviewData{}, mapStoreErr(err)
	}
	dailyMatches := make([]admin.DailyMatchPoint, 0, len(ov.DailyMatches))
	for _, m := range ov.DailyMatches {
		dailyMatches = append(dailyMatches, admin.DailyMatchPoint{
			Date:      m.Date,
			Total:     m.Total,
			Victories: m.Victories,
			Defeats:   m.Defeats,
		})
	}
	coinFlow := make([]admin.DailyCoinFlowPoint, 0, len(ov.CoinFlow))
	for _, c := range ov.CoinFlow {
		coinFlow = append(coinFlow, admin.DailyCoinFlowPoint{
			Date:        c.Date,
			FaucetMatch: c.FaucetMatch,
			FaucetAdmin: c.FaucetAdmin,
			SinkUnlock:  c.SinkUnlock,
			SinkUpgrade: c.SinkUpgrade,
		})
	}
	return admin.DashboardOverviewData{
		TotalUsers:   ov.TotalUsers,
		Matches24h:   ov.Matches24h,
		WinRate24h:   ov.WinRate24h,
		DailyMatches: dailyMatches,
		CoinFlow:     coinFlow,
	}, nil
}

func (a *adminStoreAdapter) GetBalanceStats(ctx context.Context) (admin.BalanceStats, error) {
	bs, err := a.st.AdminGetBalanceStats(ctx)
	if err != nil {
		return admin.BalanceStats{}, mapStoreErr(err)
	}
	weapons := make([]admin.WeaponBalanceStat, 0, len(bs.Weapons))
	for _, w := range bs.Weapons {
		weapons = append(weapons, admin.WeaponBalanceStat{
			WeaponID:  w.WeaponID,
			Picks:     w.Picks,
			Wins:      w.Wins,
			WinRate:   w.WinRate,
			AvgDamage: w.AvgDamage,
		})
	}
	chars := make([]admin.CharacterBalanceStat, 0, len(bs.Characters))
	for _, c := range bs.Characters {
		chars = append(chars, admin.CharacterBalanceStat{
			CharacterID:    c.CharacterID,
			Picks:          c.Picks,
			Wins:           c.Wins,
			WinRate:        c.WinRate,
			SurvivalRate:   c.SurvivalRate,
			AvgDamageDealt: c.AvgDamageDealt,
			AvgDamageTaken: c.AvgDamageTaken,
		})
	}
	bosses := make([]admin.BossBalanceStat, 0, len(bs.Bosses))
	for _, b := range bs.Bosses {
		bosses = append(bosses, admin.BossBalanceStat{
			BossID:    b.BossID,
			Matches:   b.Matches,
			Victories: b.Victories,
			WinRate:   b.WinRate,
		})
	}
	funnel := make([]admin.StageFunnelPoint, 0, len(bs.StageFunnel))
	for _, f := range bs.StageFunnel {
		funnel = append(funnel, admin.StageFunnelPoint{
			Stage: f.Stage,
			Count: f.Count,
		})
	}
	return admin.BalanceStats{
		Weapons:     weapons,
		Characters:  chars,
		Bosses:      bosses,
		StageFunnel: funnel,
	}, nil
}

func (a *adminStoreAdapter) ListUsers(ctx context.Context, filter admin.UserListFilter) ([]admin.AdminUserItem, int64, error) {
	rows, total, err := a.st.AdminListUsers(ctx, store.AdminUserFilter{
		Query:      filter.Query,
		Status:     filter.Status,
		OnlineOnly: filter.OnlineOnly,
		OnlineUIDs: filter.OnlineUIDs,
		Sort:       normalizeStoreUserSort(filter.Sort),
		Page:       filter.Page,
		PageSize:   filter.PageSize,
	})
	if err != nil {
		return nil, 0, mapStoreErr(err)
	}
	items := make([]admin.AdminUserItem, 0, len(rows))
	for _, u := range rows {
		chars := make([]admin.AdminCharacterBrief, 0, len(u.Characters))
		for _, c := range u.Characters {
			chars = append(chars, admin.AdminCharacterBrief{
				CharacterID: c.CharacterID,
				Level:       c.Level,
			})
		}
		items = append(items, admin.AdminUserItem{
			UID:          u.UID,
			Username:     u.Name,
			Nickname:     u.Name,
			Coins:        u.Coins,
			Status:       u.Status,
			BanReason:    u.BanReason,
			BannedUntil:  u.BannedUntil,
			Characters:   chars,
			TotalMatches: int64(u.TotalMatches),
			Wins:         int64(u.Wins),
			CreatedAt:    u.CreatedAt,
			LastLoginAt:  u.LastLoginAt,
		})
	}
	return items, total, nil
}

func (a *adminStoreAdapter) GetUserDetail(ctx context.Context, uid uint64) (admin.AdminUserDetail, error) {
	d, err := a.st.AdminGetUserDetail(ctx, uid)
	if err != nil {
		return admin.AdminUserDetail{}, mapStoreErr(err)
	}

	charBriefs := make([]admin.AdminCharacterBrief, 0, len(d.Characters))
	chars := make([]admin.AdminCharacterDetail, 0, len(d.Characters))
	for _, c := range d.Characters {
		charBriefs = append(charBriefs, admin.AdminCharacterBrief{
			CharacterID: c.CharacterID,
			Level:       c.Level,
		})
		chars = append(chars, admin.AdminCharacterDetail{
			CharacterID: c.CharacterID,
			Level:       c.Level,
			Exp:         c.Exp,
			AcquiredAt:  c.AcquiredAt,
		})
	}

	ledger := make([]admin.CoinLedgerEntry, 0, len(d.Ledger))
	for _, l := range d.Ledger {
		ledger = append(ledger, admin.CoinLedgerEntry{
			ID:           l.ID,
			UID:          l.UID,
			Delta:        l.Delta,
			BalanceAfter: l.BalanceAfter,
			Source:       l.Source,
			RefID:        l.RefID,
			Remark:       l.Remark,
			CreatedAt:    l.CreatedAt,
		})
	}

	recentMatches := make([]admin.PlayerMatchSummary, 0, len(d.RecentMatches))
	var wins int64
	for _, m := range d.RecentMatches {
		if m.Outcome == uint32(knight.GameOutcome_OUTCOME_VICTORY) {
			wins++
		}
		recentMatches = append(recentMatches, admin.PlayerMatchSummary{
			MatchID:      m.MatchID,
			Outcome:      m.Outcome,
			DurationSec:  m.DurationSec,
			Seed:         m.Seed,
			ReachedStage: m.ReachedStage,
			RoomsCleared: m.RoomsCleared,
			BossID:       m.BossID,
			CharacterID:  m.CharacterID,
			WeaponID:     m.WeaponID,
			Kills:        m.Kills,
			DamageDealt:  m.DamageDealt,
			DamageTaken:  m.DamageTaken,
			Alive:        m.Alive,
			FinishedAt:   m.FinishedAt,
		})
	}

	totalMatches := int64(len(d.RecentMatches))
	if len(d.RecentMatches) >= 20 {
		if allMatches, mErr := a.st.ListMatchesByUID(ctx, uid); mErr == nil {
			totalMatches = int64(len(allMatches))
			wins = 0
			for _, m := range allMatches {
				if m.Outcome == uint32(knight.GameOutcome_OUTCOME_VICTORY) {
					wins++
				}
			}
		}
	}

	return admin.AdminUserDetail{
		Player: admin.AdminUserItem{
			UID:          d.User.UID,
			Username:     d.User.Name,
			Nickname:     d.User.Name,
			Coins:        d.User.Coins,
			Status:       d.User.Status,
			BanReason:    d.User.BanReason,
			BannedUntil:  d.User.BannedUntil,
			Characters:   charBriefs,
			TotalMatches: totalMatches,
			Wins:         wins,
			CreatedAt:    d.User.CreatedAt,
			LastLoginAt:  d.User.LastLoginAt,
		},
		Characters:    chars,
		Ledger:        ledger,
		RecentMatches: recentMatches,
	}, nil
}

func (a *adminStoreAdapter) AdjustCoinsTx(ctx context.Context, in admin.AdjustCoinsInput) (uint64, error) {
	bal, err := a.st.AdminAdjustCoinsTx(ctx, in.UID, in.Delta, store.AuditLogInput{
		Operator: in.Operator,
		Reason:   in.Reason,
		RemoteIP: in.RemoteIP,
	})
	return bal, mapStoreErr(err)
}

func (a *adminStoreAdapter) SetCharacterTx(ctx context.Context, in admin.SetCharacterInput) error {
	_, err := a.st.AdminSetCharacterTx(ctx, in.UID, in.CharacterID, in.Level, store.AuditLogInput{
		Operator: in.Operator,
		Reason:   in.Reason,
		RemoteIP: in.RemoteIP,
	})
	return mapStoreErr(err)
}

func (a *adminStoreAdapter) SetBanTx(ctx context.Context, in admin.SetBanInput) (admin.BanResult, error) {
	u, err := a.st.AdminSetBanTx(ctx, in.UID, in.Banned, in.Reason, in.BannedUntil, store.AuditLogInput{
		Operator: in.Operator,
		Reason:   in.Reason,
		RemoteIP: in.RemoteIP,
	})
	if err != nil {
		return admin.BanResult{}, mapStoreErr(err)
	}
	return admin.BanResult{
		Status:      u.Status,
		BanReason:   u.BanReason,
		BannedUntil: u.BannedUntil,
	}, nil
}

func (a *adminStoreAdapter) ListMatches(ctx context.Context, filter admin.MatchListFilter) ([]admin.MatchListItem, int64, error) {
	rows, total, err := a.st.AdminListMatches(ctx, store.AdminMatchFilter{
		Outcome:  filter.Outcome,
		BossID:   filter.BossID,
		UID:      filter.UID,
		Seed:     filter.Seed,
		From:     filter.From,
		To:       filter.To,
		Page:     filter.Page,
		PageSize: filter.PageSize,
	})
	if err != nil {
		return nil, 0, mapStoreErr(err)
	}
	items := make([]admin.MatchListItem, 0, len(rows))
	for _, m := range rows {
		items = append(items, admin.MatchListItem{
			MatchID:      m.MatchID,
			Outcome:      m.Outcome,
			DurationSec:  m.DurationSec,
			Seed:         m.Seed,
			ReachedStage: m.ReachedStage,
			RoomsCleared: m.RoomsCleared,
			BossID:       m.BossID,
			PlayerCount:  m.PlayerCount,
			FinishedAt:   m.FinishedAt,
		})
	}
	return items, total, nil
}

func (a *adminStoreAdapter) GetMatchDetail(ctx context.Context, matchID uint64) (admin.MatchDetailResponse, error) {
	d, err := a.st.AdminGetMatchDetail(ctx, matchID)
	if err != nil {
		return admin.MatchDetailResponse{}, mapStoreErr(err)
	}
	players := make([]admin.MatchPlayerDetail, 0, len(d.Players))
	for _, p := range d.Players {
		players = append(players, admin.MatchPlayerDetail{
			UID:         p.UID,
			Username:    p.Name,
			Nickname:    p.Name,
			CharacterID: p.CharacterID,
			WeaponID:    p.WeaponID,
			Kills:       p.Kills,
			DamageDealt: p.DamageDealt,
			DamageTaken: p.DamageTaken,
			Alive:       p.Alive,
		})
	}
	return admin.MatchDetailResponse{
		Match: admin.MatchListItem{
			MatchID:      d.Match.MatchID,
			Outcome:      d.Match.Outcome,
			DurationSec:  d.Match.DurationSec,
			Seed:         d.Match.Seed,
			ReachedStage: d.Match.ReachedStage,
			RoomsCleared: d.Match.RoomsCleared,
			BossID:       d.Match.BossID,
			PlayerCount:  d.Match.PlayerCount,
			FinishedAt:   d.Match.FinishedAt,
		},
		Players: players,
	}, nil
}

func (a *adminStoreAdapter) ListRuntimeOverrides(ctx context.Context) ([]admin.RuntimeOverrideRecord, error) {
	rows, err := a.st.ListRuntimeOverrides(ctx)
	if err != nil {
		return nil, mapStoreErr(err)
	}
	out := make([]admin.RuntimeOverrideRecord, 0, len(rows))
	for _, r := range rows {
		out = append(out, admin.RuntimeOverrideRecord{
			Scope:     r.Scope,
			Key:       r.ItemKey,
			PatchJSON: r.PatchJSON,
			Version:   r.Version,
			UpdatedBy: r.UpdatedBy,
			UpdatedAt: r.UpdatedAt,
		})
	}
	return out, nil
}

func (a *adminStoreAdapter) UpsertRuntimeOverrideTx(ctx context.Context, in admin.UpsertOverrideInput) (uint32, error) {
	row, err := a.st.UpsertRuntimeOverrideTx(ctx, in.Scope, in.Key, []byte(in.PatchJSON), in.Operator, store.AuditLogInput{
		Operator:   in.Operator,
		Action:     "update_config",
		TargetType: "config",
		TargetID:   in.Scope + "/" + in.Key,
		BeforeJSON: []byte(in.BeforeJSON),
		AfterJSON:  []byte(in.AfterJSON),
		Reason:     in.Reason,
		RemoteIP:   in.RemoteIP,
	})
	if err != nil {
		return 0, mapStoreErr(err)
	}
	return row.Version, nil
}

func (a *adminStoreAdapter) DeleteRuntimeOverrideTx(ctx context.Context, in admin.DeleteOverrideInput) error {
	deleted, err := a.st.DeleteRuntimeOverrideTx(ctx, in.Scope, in.Key, store.AuditLogInput{
		Operator:   in.Operator,
		Action:     "delete_config",
		TargetType: "config",
		TargetID:   in.Scope + "/" + in.Key,
		BeforeJSON: []byte(in.BeforeJSON),
		AfterJSON:  []byte(in.AfterJSON),
		Reason:     in.Reason,
		RemoteIP:   in.RemoteIP,
	})
	if err != nil {
		return mapStoreErr(err)
	}
	if !deleted {
		return admin.ErrNotFound
	}
	return nil
}

func (a *adminStoreAdapter) InsertAuditLog(ctx context.Context, entry admin.AuditLogInput) error {
	_, err := a.st.InsertAuditLog(ctx, store.AuditLogInput{
		Operator:   entry.Operator,
		Action:     entry.Action,
		TargetType: entry.TargetType,
		TargetID:   entry.TargetID,
		BeforeJSON: []byte(entry.BeforeJSON),
		AfterJSON:  []byte(entry.AfterJSON),
		Reason:     entry.Reason,
		RemoteIP:   entry.RemoteIP,
	})
	return mapStoreErr(err)
}

func (a *adminStoreAdapter) ListAuditLogs(ctx context.Context, filter admin.AuditLogFilter) ([]admin.AuditLogItem, int64, error) {
	rows, total, err := a.st.ListAuditLogs(ctx, store.AuditLogFilter{
		Operator:   filter.Operator,
		Action:     filter.Action,
		TargetType: filter.TargetType,
		TargetID:   filter.TargetID,
		Page:       filter.Page,
		PageSize:   filter.PageSize,
	})
	if err != nil {
		return nil, 0, mapStoreErr(err)
	}
	items := make([]admin.AuditLogItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, admin.AuditLogItem{
			ID:         r.ID,
			Operator:   r.Operator,
			Action:     r.Action,
			TargetType: r.TargetType,
			TargetID:   r.TargetID,
			BeforeJSON: r.BeforeJSON,
			AfterJSON:  r.AfterJSON,
			Reason:     r.Reason,
			RemoteIP:   r.RemoteIP,
			CreatedAt:  r.CreatedAt,
		})
	}
	return items, total, nil
}

// ---------------------------------------------------------------- Runtime Source Adapter

type adminRuntimeAdapter struct {
	runner   tickStatsProvider
	sessions onlineSessionProvider
}

func (a *adminRuntimeAdapter) TickStats() admin.TickStats {
	if a.runner == nil {
		return admin.TickStats{RecentMs: []float64{}}
	}
	s := a.runner.Stats()
	recent := s.RecentMs
	if recent == nil {
		recent = []float64{}
	}
	return admin.TickStats{
		RateHz:       s.RateHz,
		AvgMs:        s.AvgMs,
		P95Ms:        s.P95Ms,
		P99Ms:        s.P99Ms,
		MaxMs:        s.MaxMs,
		UnitCount:    s.UnitCount,
		OverrunTotal: s.OverrunTotal,
		RecentMs:     recent,
	}
}

func (a *adminRuntimeAdapter) OnlineSessions() []admin.OnlineSessionInfo {
	if a.sessions == nil {
		return nil
	}
	snaps := a.sessions.OnlineSnapshot()
	out := make([]admin.OnlineSessionInfo, 0, len(snaps))
	for _, s := range snaps {
		out = append(out, admin.OnlineSessionInfo{
			UID:        s.UID,
			Name:       s.Name,
			ConnID:     s.ConnID,
			LastPacket: s.LastPacket,
		})
	}
	return out
}

// ---------------------------------------------------------------- Room Controller Adapter

type adminRoomAdapter struct {
	lobby    lobbyRoomBackend
	world    worldRoomBackend
	sessions onlineSessionProvider
}

func (a *adminRoomAdapter) WaitingRooms() []admin.WaitingRoomSummary {
	if a.lobby == nil {
		return []admin.WaitingRoomSummary{}
	}
	rooms := a.lobby.RoomsSnapshot()
	out := make([]admin.WaitingRoomSummary, 0, len(rooms))
	for _, r := range rooms {
		if r.State != "WAITING" {
			continue
		}
		members := make([]admin.WaitingRoomMember, 0, len(r.Members))
		for _, m := range r.Members {
			members = append(members, admin.WaitingRoomMember{
				UID:         m.UID,
				Name:        m.Name,
				CharacterID: m.CharacterID,
				WeaponID:    m.WeaponID,
				Ready:       m.Ready,
			})
		}
		out = append(out, admin.WaitingRoomSummary{
			RoomID:      r.RoomID,
			OwnerUID:    r.OwnerUID,
			HasPassword: r.HasPassword,
			MaxPlayers:  r.MaxPlayers,
			MemberCount: r.PlayerCount,
			Members:     members,
		})
	}
	return out
}

func (a *adminRoomAdapter) RunningRooms() []admin.RunningRoomSummary {
	if a.world == nil {
		return []admin.RunningRoomSummary{}
	}
	rooms := a.world.RoomsSnapshot()
	if len(rooms) == 0 {
		return []admin.RunningRoomSummary{}
	}

	nameByUID := make(map[uint64]string)
	if a.sessions != nil {
		for _, s := range a.sessions.OnlineSnapshot() {
			if s.Name != "" {
				nameByUID[s.UID] = s.Name
			}
		}
	}
	if a.lobby != nil {
		for _, lr := range a.lobby.RoomsSnapshot() {
			for _, m := range lr.Members {
				if m.Name != "" && nameByUID[m.UID] == "" {
					nameByUID[m.UID] = m.Name
				}
			}
		}
	}

	out := make([]admin.RunningRoomSummary, 0, len(rooms))
	for _, r := range rooms {
		players := make([]admin.BattleRoomPlayer, 0, len(r.Players))
		for _, p := range r.Players {
			players = append(players, admin.BattleRoomPlayer{
				UID:         p.UID,
				Name:        nameByUID[p.UID],
				CharacterID: p.CharacterID,
				WeaponID:    p.WeaponID,
				HP:          p.HP,
				MaxHP:       p.MaxHP,
				Shield:      p.Shield,
				MaxShield:   p.MaxShield,
				Alive:       p.Alive,
				Kills:       p.Kills,
			})
		}
		out = append(out, admin.RunningRoomSummary{
			RoomID:          r.RoomID,
			Stage:           r.Stage,
			ElapsedSec:      r.ElapsedSec,
			Seed:            r.Seed,
			AlivePlayers:    r.AlivePlayers,
			TotalPlayers:    r.TotalPlayers,
			CurrentRoomRole: r.RoomRole,
			Players:         players,
		})
	}
	return out
}

func (a *adminRoomAdapter) ForceCloseWaitingRoom(roomID uint32) bool {
	if a.lobby == nil {
		return false
	}
	return a.lobby.ForceCloseRoom(roomID)
}

func (a *adminRoomAdapter) ForceCloseRunningRoom(roomID uint32, reason string) bool {
	if a.world == nil {
		return false
	}
	return a.world.ForceCloseRoom(roomID, reason)
}

// ---------------------------------------------------------------- Player Session Adapter

type adminPlayerSessionAdapter struct {
	tokens   tokenRevoker
	sessions playerKicker
	accounts characterCacheInvalidator
}

func (a *adminPlayerSessionAdapter) RevokePlayerTokens(uid uint64) int {
	if a.tokens == nil {
		return 0
	}
	return a.tokens.RevokeByUID(uid)
}

func (a *adminPlayerSessionAdapter) KickPlayer(uid uint64, reason string) bool {
	if a.sessions == nil {
		return false
	}
	return a.sessions.KickUID(uid, reason)
}

func (a *adminPlayerSessionAdapter) InvalidateCharacterCache(uid uint64) {
	if a.accounts != nil {
		a.accounts.InvalidateCharacterCache(uid)
	}
}

// ---------------------------------------------------------------- Runtime Config Applier Adapter

type adminRuntimeConfigAdapter struct {
	lobby lobbyMinPlayersConfig
	world worldCoinMultConfig
}

func (a *adminRuntimeConfigAdapter) SetMinPlayers(n int) {
	if a.lobby != nil {
		a.lobby.SetMinPlayers(n)
	}
}

func (a *adminRuntimeConfigAdapter) MinPlayers() int {
	if a.lobby == nil {
		return 0
	}
	return a.lobby.MinPlayers()
}

func (a *adminRuntimeConfigAdapter) SetCoinMultiplier(m float64) {
	if a.world != nil {
		a.world.SetCoinMultiplier(m)
	}
}

func (a *adminRuntimeConfigAdapter) CoinMultiplier() float64 {
	if a.world == nil {
		return 1.0
	}
	return a.world.CoinMultiplier()
}
