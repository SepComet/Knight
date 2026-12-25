package store

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"testing"
	"time"
)

func TestAdminHelpers(t *testing.T) {
	if p, ps, off := normalizePagination(0, 0); p != 1 || ps != 20 || off != 0 {
		t.Fatalf("normalizePagination(0,0) = (%d,%d,%d)", p, ps, off)
	}
	if p, ps, off := normalizePagination(3, 500); p != 3 || ps != 100 || off != 200 {
		t.Fatalf("normalizePagination(3,500) = (%d,%d,%d)", p, ps, off)
	}
	if got := escapeLike(`a%b_c\d`); got != `a\%b\_c\\d` {
		t.Fatalf("escapeLike = %q", got)
	}

	// 3×5 关卡漏斗分桶：验证 1-4..3-5 不再被压扁进 1-3，且覆盖全部 8 个里程碑（1-1/1-3/1-5/2-1/2-5/3-1/3-5/victory）
	if got := parseStageMinor("1-1"); got != 1 {
		t.Fatalf("parseStageMinor(1-1) = %d, want 1", got)
	}
	if got := parseStageMinor("1-5"); got != 5 {
		t.Fatalf("parseStageMinor(1-5) = %d, want 5", got)
	}
	if got := parseStageMinor("2-1"); got != 6 {
		t.Fatalf("parseStageMinor(2-1) = %d, want 6", got)
	}
	if got := parseStageMinor("3-5"); got != 15 {
		t.Fatalf("parseStageMinor(3-5) = %d, want 15", got)
	}

	funnel := buildStageFunnel([]stageOutcomeCount{
		{stage: "1-1", outcome: 2, count: 5},
		{stage: "1-2", outcome: 2, count: 2},
		{stage: "1-3", outcome: 2, count: 3},
		{stage: "1-4", outcome: 2, count: 2},
		{stage: "1-5", outcome: 2, count: 4},
		{stage: "2-1", outcome: 2, count: 3},
		{stage: "2-3", outcome: 2, count: 1},
		{stage: "2-5", outcome: 2, count: 2},
		{stage: "3-1", outcome: 2, count: 2},
		{stage: "3-5", outcome: 2, count: 1},
		{stage: "3-5", outcome: 1, count: 4},
		{stage: "1-3", outcome: 1, count: 1}, // 兼容 D4 前历史胜利记录
	})
	wantFunnel := []StageFunnelStep{
		{Stage: "1-1", Count: 30},
		{Stage: "1-3", Count: 23},
		{Stage: "1-5", Count: 18},
		{Stage: "2-1", Count: 14},
		{Stage: "2-5", Count: 10},
		{Stage: "3-1", Count: 8},
		{Stage: "3-5", Count: 6},
		{Stage: "victory", Count: 5},
	}
	if len(funnel) != len(wantFunnel) {
		t.Fatalf("funnel len = %d, want %d: %+v", len(funnel), len(wantFunnel), funnel)
	}
	for i, w := range wantFunnel {
		if funnel[i] != w {
			t.Fatalf("funnel[%d] = %+v, want %+v (full=%+v)", i, funnel[i], w, funnel)
		}
	}

	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	dm := fillDailyMatches(now, 3, map[string]DailyMatchPoint{
		"2026-12-21": {Date: "2026-12-21", Total: 5, Victories: 3, Defeats: 2},
	})
	if len(dm) != 3 || dm[0].Date != "2026-12-20" || dm[1].Total != 5 || dm[2].Date != "2026-12-22" {
		t.Fatalf("unexpected daily matches = %+v", dm)
	}
	cf := fillDailyCoinFlow(now, 2, map[string]DailyCoinFlowPoint{
		"2026-12-22": {Date: "2026-12-22", FaucetMatch: 120},
	})
	if len(cf) != 2 || cf[0].Date != "2026-12-21" || cf[1].FaucetMatch != 120 {
		t.Fatalf("unexpected coin flow = %+v", cf)
	}
}

func TestAdminInputValidationWithoutDB(t *testing.T) {
	var s Store
	ctx := context.Background()
	if _, err := s.AdminAdjustCoinsTx(ctx, 1, 0, AuditLogInput{}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("delta=0 err = %v, want ErrInvalidArgument", err)
	}
	if _, err := s.AdminAdjustCoinsTx(ctx, 1, math.MinInt64, AuditLogInput{}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("delta=MinInt64 err = %v, want ErrInvalidArgument", err)
	}
	if _, err := s.AdminSetCharacterTx(ctx, 1, 0, 1, AuditLogInput{}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("charID=0 err = %v, want ErrInvalidArgument", err)
	}
	if _, err := s.AdminSetCharacterTx(ctx, 1, 1, 0, AuditLogInput{}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("level=0 err = %v, want ErrInvalidArgument", err)
	}
	if _, err := s.UpsertRuntimeOverrideTx(ctx, "", "global", []byte(`{}`), "admin", AuditLogInput{}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("empty scope err = %v, want ErrInvalidArgument", err)
	}
	if _, err := s.UpsertRuntimeOverrideTx(ctx, "runtime", "global", []byte(`not-json`), "admin", AuditLogInput{}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("invalid json err = %v, want ErrInvalidArgument", err)
	}
	if _, err := s.DeleteRuntimeOverrideTx(ctx, "", "global", AuditLogInput{}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("empty scope delete err = %v, want ErrInvalidArgument", err)
	}
}

// TestAdminStoreIntegration 完整验证 M5-P0 后台 MySQL 迁移、流水、玩家管理、统计、热更覆盖与审计日志。
// 设置 KNIGHT_TEST_MYSQL_DSN 后执行。
func TestAdminStoreIntegration(t *testing.T) {
	dsn := os.Getenv("KNIGHT_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("KNIGHT_TEST_MYSQL_DSN not set; skip mysql integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	st, err := Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer st.Close()

	// 1. 验证新表全部存在且二次迁移幂等
	if err := st.migrate(ctx); err != nil {
		t.Fatalf("re-migrate: %v", err)
	}
	for _, tbl := range []string{"coin_ledger", "runtime_config_overrides", "admin_audit_logs"} {
		var cnt int
		if err := st.db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = ?`, tbl).Scan(&cnt); err != nil || cnt != 1 {
			t.Fatalf("table %s missing: cnt=%d err=%v", tbl, cnt, err)
		}
	}

	// 2. 创建用户 + AdminAdjustCoinsTx（加币、防负余额、流水+审计原子落库）
	uid, name := newTestUser(ctx, t, st)
	bal, err := st.AdminAdjustCoinsTx(ctx, uid, 500, AuditLogInput{Operator: "admin", Reason: "test_grant", RemoteIP: "127.0.0.1"})
	if err != nil || bal != 500 {
		t.Fatalf("adjust +500 = (%d, %v)", bal, err)
	}
	if _, err := st.AdminAdjustCoinsTx(ctx, uid, -600, AuditLogInput{Operator: "admin", Reason: "over_deduct"}); !errors.Is(err, ErrInsufficientCoins) {
		t.Fatalf("over deduct err = %v, want ErrInsufficientCoins", err)
	}
	bal, err = st.AdminAdjustCoinsTx(ctx, uid, -100, AuditLogInput{Operator: "admin", Reason: "deduct"})
	if err != nil || bal != 400 {
		t.Fatalf("adjust -100 = (%d, %v)", bal, err)
	}

	// 3. UnlockCharacter / UpgradeCharacter / InsertMatchWithMeta 均写入 coin_ledger
	if _, _, err := st.UnlockCharacter(ctx, uid, 2, 100); err != nil {
		t.Fatalf("unlock char 2: %v", err)
	}
	if _, _, err := st.UpgradeCharacter(ctx, uid, 2, 5, func(lv uint32) uint64 { return 50 }); err != nil {
		t.Fatalf("upgrade char 2: %v", err)
	}
	matchID := uint64(time.Now().UnixNano())
	if err := st.InsertMatchWithMeta(ctx, matchID, 1, 95, 12345, MatchMeta{
		ReachedStage: "1-3",
		RoomsCleared: 6,
		BossID:       101,
	}, []MatchPlayerRow{
		{UID: uid, CharacterID: 2, WeaponID: 4, Kills: 12, DamageDealt: 1200, DamageTaken: 80, Alive: true, CoinsEarned: 90},
	}); err != nil {
		t.Fatalf("InsertMatchWithMeta: %v", err)
	}

	// 4. AdminSetCharacterTx + AdminSetBanTx + UpdateLastLogin
	ch, err := st.AdminSetCharacterTx(ctx, uid, 3, 4, AuditLogInput{Operator: "admin", Reason: "gm_unlock"})
	if err != nil || ch.CharacterID != 3 || ch.Level != 4 {
		t.Fatalf("AdminSetCharacterTx = (%+v, %v)", ch, err)
	}
	until := time.Now().Add(2 * time.Hour).UTC().Truncate(time.Millisecond)
	bannedUser, err := st.AdminSetBanTx(ctx, uid, true, "cheating", &until, AuditLogInput{Operator: "admin", Reason: "cheating"})
	if err != nil || bannedUser.Status != UserStatusBanned || bannedUser.BanReason != "cheating" || bannedUser.BannedUntil == nil {
		t.Fatalf("AdminSetBanTx = (%+v, %v)", bannedUser, err)
	}
	if err := st.UpdateLastLogin(ctx, uid, time.Now().UTC()); err != nil {
		t.Fatalf("UpdateLastLogin: %v", err)
	}

	// 5. AdminListUsers & AdminGetUserDetail
	statusBanned := UserStatusBanned
	users, total, err := st.AdminListUsers(ctx, AdminUserFilter{Query: name, Status: &statusBanned, Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(users) != 1 || users[0].UID != uid || len(users[0].Characters) < 3 {
		t.Fatalf("AdminListUsers = (%+v, %d, %v)", users, total, err)
	}
	detail, err := st.AdminGetUserDetail(ctx, uid)
	if err != nil || detail.User.UID != uid || len(detail.Ledger) < 5 || len(detail.RecentMatches) != 1 {
		t.Fatalf("AdminGetUserDetail = (%+v, %v)", detail, err)
	}

	// 6. AdminListMatches & AdminGetMatchDetail
	matches, mTotal, err := st.AdminListMatches(ctx, AdminMatchFilter{UID: &uid, Page: 1, PageSize: 10})
	if err != nil || mTotal != 1 || len(matches) != 1 || matches[0].BossID != 101 || matches[0].ReachedStage != "1-3" {
		t.Fatalf("AdminListMatches = (%+v, %d, %v)", matches, mTotal, err)
	}
	mDetail, err := st.AdminGetMatchDetail(ctx, matchID)
	if err != nil || len(mDetail.Players) != 1 || mDetail.Players[0].UID != uid {
		t.Fatalf("AdminGetMatchDetail = (%+v, %v)", mDetail, err)
	}

	// 7. Overview & Balance
	ov, err := st.AdminGetDashboardOverview(ctx, 7)
	if err != nil || ov.TotalUsers < 1 || len(ov.DailyMatches) != 7 || len(ov.CoinFlow) != 7 {
		t.Fatalf("AdminGetDashboardOverview = (%+v, %v)", ov, err)
	}
	bs, err := st.AdminGetBalanceStats(ctx)
	if err != nil || len(bs.StageFunnel) != 8 {
		t.Fatalf("AdminGetBalanceStats = (%+v, %v)", bs, err)
	}

	// 8. Runtime overrides & audit logs
	scopeKey := "test_scope"
	ovRow, err := st.UpsertRuntimeOverrideTx(ctx, scopeKey, "global", json.RawMessage(`{"min_players":1}`), "admin", AuditLogInput{Reason: "hotfix"})
	if err != nil || ovRow.Version < 1 {
		t.Fatalf("UpsertRuntimeOverrideTx = (%+v, %v)", ovRow, err)
	}
	ovRow2, err := st.UpsertRuntimeOverrideTx(ctx, scopeKey, "global", json.RawMessage(`{"min_players":2}`), "admin", AuditLogInput{Reason: "hotfix2"})
	if err != nil || ovRow2.Version != ovRow.Version+1 {
		t.Fatalf("second UpsertRuntimeOverrideTx = (%+v, %v)", ovRow2, err)
	}
	listOv, err := st.ListRuntimeOverrides(ctx)
	if err != nil || len(listOv) == 0 {
		t.Fatalf("ListRuntimeOverrides = (%+v, %v)", listOv, err)
	}
	del, err := st.DeleteRuntimeOverrideTx(ctx, scopeKey, "global", AuditLogInput{Operator: "admin", Reason: "cleanup"})
	if err != nil || !del {
		t.Fatalf("DeleteRuntimeOverrideTx = (%v, %v)", del, err)
	}

	if _, err := st.InsertAuditLog(ctx, AuditLogInput{Operator: "admin", Action: "netem_set", TargetType: "netem", TargetID: "global", Reason: "demo"}); err != nil {
		t.Fatalf("InsertAuditLog: %v", err)
	}
	audits, aTotal, err := st.ListAuditLogs(ctx, AuditLogFilter{Operator: "admin", Page: 1, PageSize: 20})
	if err != nil || aTotal == 0 || len(audits) == 0 {
		t.Fatalf("ListAuditLogs = (%+v, %d, %v)", audits, aTotal, err)
	}
}
