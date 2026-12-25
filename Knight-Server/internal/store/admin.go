package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"
)

// 蓝币变动来源（coin_ledger.source 枚举约定）。
const (
	CoinSourceMatchReward = "match_reward"
	CoinSourceUnlockChar  = "unlock_char"
	CoinSourceUpgradeChar = "upgrade_char"
	CoinSourceAdminAdjust = "admin_adjust"
)

// CoinLedgerRow 蓝币变动流水行。
type CoinLedgerRow struct {
	ID           uint64    `json:"id,string"`
	UID          uint64    `json:"uid,string"`
	Delta        int64     `json:"delta"`
	BalanceAfter uint64    `json:"balance_after"`
	Source       string    `json:"source"`
	RefID        string    `json:"ref_id"`
	Remark       string    `json:"remark"`
	CreatedAt    time.Time `json:"created_at"`
}

// AuditLogInput 写入运营审计日志入参。
type AuditLogInput struct {
	Operator   string
	Action     string
	TargetType string
	TargetID   string
	BeforeJSON []byte
	AfterJSON  []byte
	Reason     string
	RemoteIP   string
}

// AuditLogRow 运营审计日志行。
type AuditLogRow struct {
	ID         uint64          `json:"id,string"`
	Operator   string          `json:"operator"`
	Action     string          `json:"action"`
	TargetType string          `json:"target_type"`
	TargetID   string          `json:"target_id"`
	BeforeJSON json.RawMessage `json:"before_json"`
	AfterJSON  json.RawMessage `json:"after_json"`
	Reason     string          `json:"reason"`
	RemoteIP   string          `json:"remote_ip"`
	CreatedAt  time.Time       `json:"created_at"`
}

// AuditLogFilter 审计日志分页查询筛选条件。
type AuditLogFilter struct {
	Operator   string
	Action     string
	TargetType string
	TargetID   string
	Page       int
	PageSize   int
}

// AdminUserFilter 玩家列表分页筛选条件。
type AdminUserFilter struct {
	Query      string
	Status     *uint8
	OnlineOnly bool
	OnlineUIDs []uint64
	Sort       string // created_at (default) | coins | matches
	Page       int
	PageSize   int
}

// AdminUserCharSummary 玩家列表中的角色角标摘要。
type AdminUserCharSummary struct {
	CharacterID uint32 `json:"character_id"`
	Level       uint32 `json:"level"`
}

// AdminUserSummary 玩家列表分页项。
type AdminUserSummary struct {
	UID          uint64                 `json:"uid,string"`
	Name         string                 `json:"name"`
	Coins        uint64                 `json:"coins"`
	Status       uint8                  `json:"status"`
	BanReason    string                 `json:"ban_reason"`
	BannedUntil  *time.Time             `json:"banned_until"`
	Characters   []AdminUserCharSummary `json:"characters"`
	TotalMatches uint64                 `json:"total_matches"`
	Wins         uint64                 `json:"wins"`
	CreatedAt    time.Time              `json:"created_at"`
	LastLoginAt  *time.Time             `json:"last_login_at"`
}

// AdminUserDetail 玩家详情抽屉数据（用户 + 持有角色 + 最近 20 条蓝币流水 + 最近 20 场战绩）。
type AdminUserDetail struct {
	User          User            `json:"user"`
	Characters    []CharacterRow  `json:"characters"`
	Ledger        []CoinLedgerRow `json:"ledger"`
	RecentMatches []MatchRow      `json:"recent_matches"`
}

// AdminMatchFilter 历史对局分页筛选条件。
type AdminMatchFilter struct {
	Outcome  *uint32
	BossID   *uint32
	UID      *uint64
	Seed     *uint64
	From     *time.Time
	To       *time.Time
	Page     int
	PageSize int
}

// AdminMatchSummary 全服历史对局列表项。
type AdminMatchSummary struct {
	MatchID      uint64    `json:"match_id,string"`
	Outcome      uint32    `json:"outcome"`
	DurationSec  uint32    `json:"duration_sec"`
	Seed         uint64    `json:"seed,string"`
	ReachedStage string    `json:"reached_stage"`
	RoomsCleared uint32    `json:"rooms_cleared"`
	BossID       uint32    `json:"boss_id"`
	PlayerCount  int       `json:"player_count"`
	TotalKills   uint32    `json:"total_kills"`
	FinishedAt   time.Time `json:"finished_at"`
}

// AdminMatchPlayerDetail 单局结算玩家明细。
type AdminMatchPlayerDetail struct {
	UID         uint64 `json:"uid,string"`
	Name        string `json:"name"`
	CharacterID uint32 `json:"character_id"`
	WeaponID    uint32 `json:"weapon_id"`
	Kills       uint32 `json:"kills"`
	DamageDealt int32  `json:"damage_dealt"`
	DamageTaken int32  `json:"damage_taken"`
	Alive       bool   `json:"alive"`
}

// AdminMatchDetail 单局完整明细。
type AdminMatchDetail struct {
	Match   AdminMatchSummary        `json:"match"`
	Players []AdminMatchPlayerDetail `json:"players"`
}

// DailyMatchPoint 每日对局统计点。
type DailyMatchPoint struct {
	Date      string `json:"date"`
	Total     int64  `json:"total"`
	Victories int64  `json:"victories"`
	Defeats   int64  `json:"defeats"`
}

// DailyCoinFlowPoint 每日蓝币水龙头/回收池统计点。
type DailyCoinFlowPoint struct {
	Date        string `json:"date"`
	FaucetMatch int64  `json:"faucet_match"`
	FaucetAdmin int64  `json:"faucet_admin"`
	SinkUnlock  int64  `json:"sink_unlock"`
	SinkUpgrade int64  `json:"sink_upgrade"`
}

// DashboardOverview 战术总览聚合指标。
type DashboardOverview struct {
	TotalUsers   int64                `json:"total_users"`
	Matches24h   int64                `json:"matches_24h"`
	Victories24h int64                `json:"victories_24h"`
	WinRate24h   float64              `json:"win_rate_24h"`
	DailyMatches []DailyMatchPoint    `json:"daily_matches"`
	CoinFlow     []DailyCoinFlowPoint `json:"coin_flow"`
}

// WeaponBalanceStat 武器平衡统计。
type WeaponBalanceStat struct {
	WeaponID  uint32  `json:"weapon_id"`
	Picks     int64   `json:"picks"`
	Wins      int64   `json:"wins"`
	WinRate   float64 `json:"win_rate"`
	AvgDamage float64 `json:"avg_damage"`
}

// CharacterBalanceStat 角色平衡统计。
type CharacterBalanceStat struct {
	CharacterID    uint32  `json:"character_id"`
	Picks          int64   `json:"picks"`
	Wins           int64   `json:"wins"`
	WinRate        float64 `json:"win_rate"`
	SurvivalRate   float64 `json:"survival_rate"`
	AvgDamageDealt float64 `json:"avg_damage_dealt"`
	AvgDamageTaken float64 `json:"avg_damage_taken"`
}

// BossBalanceStat Boss 胜率统计。
type BossBalanceStat struct {
	BossID    uint32  `json:"boss_id"`
	Matches   int64   `json:"matches"`
	Victories int64   `json:"victories"`
	WinRate   float64 `json:"win_rate"`
}

// StageFunnelStep 关卡折损漏斗阶段。
type StageFunnelStep struct {
	Stage string `json:"stage"`
	Count int64  `json:"count"`
}

// BalanceStats 武器/角色/Boss/关卡折损平衡聚合统计。
type BalanceStats struct {
	Weapons     []WeaponBalanceStat    `json:"weapons"`
	Characters  []CharacterBalanceStat `json:"characters"`
	Bosses      []BossBalanceStat      `json:"bosses"`
	StageFunnel []StageFunnelStep      `json:"stage_funnel"`
}

// RuntimeOverrideRow 运行时配置热更覆盖记录。
type RuntimeOverrideRow struct {
	Scope     string          `json:"scope"`
	ItemKey   string          `json:"item_key"`
	PatchJSON json.RawMessage `json:"patch_json"`
	Version   uint32          `json:"version"`
	UpdatedBy string          `json:"updated_by"`
	UpdatedAt time.Time       `json:"updated_at"`
}

// ---------------------------------------------------------------- 玩家管理

// AdminListUsers 分页查询玩家列表，并批量聚合持有角色与历史对局/胜场数。
func (s *Store) AdminListUsers(ctx context.Context, filter AdminUserFilter) ([]AdminUserSummary, int64, error) {
	page, pageSize, offset := normalizePagination(filter.Page, filter.PageSize)

	if filter.OnlineOnly && len(filter.OnlineUIDs) == 0 {
		return []AdminUserSummary{}, 0, nil
	}

	var where []string
	var args []any

	if q := strings.TrimSpace(filter.Query); q != "" {
		like := "%" + escapeLike(q) + "%"
		if uid, err := strconv.ParseUint(q, 10, 64); err == nil {
			where = append(where, "(u.uid = ? OR u.name LIKE ? ESCAPE '\\\\')")
			args = append(args, uid, like)
		} else {
			where = append(where, "u.name LIKE ? ESCAPE '\\\\'")
			args = append(args, like)
		}
	}
	if filter.Status != nil {
		where = append(where, "u.status = ?")
		args = append(args, *filter.Status)
	}
	if filter.OnlineOnly {
		placeholders := strings.Repeat("?,", len(filter.OnlineUIDs))
		placeholders = placeholders[:len(placeholders)-1]
		where = append(where, "u.uid IN ("+placeholders+")")
		for _, uid := range filter.OnlineUIDs {
			args = append(args, uid)
		}
	}

	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}

	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users u"+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 || int64(offset) >= total {
		_ = page
		return []AdminUserSummary{}, total, nil
	}

	orderSQL := "u.created_at DESC, u.uid DESC"
	switch filter.Sort {
	case "coins":
		orderSQL = "u.coins DESC, u.uid DESC"
	case "matches":
		orderSQL = "total_matches DESC, u.uid DESC"
	}

	query := `
SELECT u.uid, u.name, u.coins, u.status, u.ban_reason, u.banned_until, u.created_at, u.last_login_at,
       COALESCE(ms.total_matches, 0) AS total_matches,
       COALESCE(ms.wins, 0) AS wins
FROM users u
LEFT JOIN (
    SELECT mp.uid,
           COUNT(*) AS total_matches,
           SUM(CASE WHEN m.outcome = 1 THEN 1 ELSE 0 END) AS wins
    FROM match_players mp
    JOIN matches m ON m.match_id = mp.match_id
    GROUP BY mp.uid
) ms ON ms.uid = u.uid` + whereSQL + `
ORDER BY ` + orderSQL + `
LIMIT ? OFFSET ?`

	pageArgs := append(append([]any(nil), args...), pageSize, offset)
	rows, err := s.db.QueryContext(ctx, query, pageArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]AdminUserSummary, 0, pageSize)
	idxByUID := make(map[uint64]int, pageSize)
	uids := make([]uint64, 0, pageSize)

	for rows.Next() {
		var item AdminUserSummary
		var bannedUntil, lastLoginAt sql.NullTime
		if err := rows.Scan(
			&item.UID, &item.Name, &item.Coins, &item.Status, &item.BanReason, &bannedUntil,
			&item.CreatedAt, &lastLoginAt, &item.TotalMatches, &item.Wins,
		); err != nil {
			return nil, 0, err
		}
		if bannedUntil.Valid {
			t := bannedUntil.Time
			item.BannedUntil = &t
		}
		if lastLoginAt.Valid {
			t := lastLoginAt.Time
			item.LastLoginAt = &t
		}
		item.Characters = []AdminUserCharSummary{}
		idxByUID[item.UID] = len(items)
		uids = append(uids, item.UID)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	if len(uids) > 0 {
		placeholders := strings.Repeat("?,", len(uids))
		placeholders = placeholders[:len(placeholders)-1]
		charArgs := make([]any, 0, len(uids))
		for _, uid := range uids {
			charArgs = append(charArgs, uid)
		}
		cRows, err := s.db.QueryContext(ctx,
			`SELECT uid, character_id, level FROM characters WHERE uid IN (`+placeholders+`) ORDER BY character_id ASC`,
			charArgs...)
		if err != nil {
			return nil, 0, err
		}
		defer cRows.Close()
		for cRows.Next() {
			var uid uint64
			var cs AdminUserCharSummary
			if err := cRows.Scan(&uid, &cs.CharacterID, &cs.Level); err != nil {
				return nil, 0, err
			}
			if idx, ok := idxByUID[uid]; ok {
				items[idx].Characters = append(items[idx].Characters, cs)
			}
		}
		if err := cRows.Err(); err != nil {
			return nil, 0, err
		}
	}

	return items, total, nil
}

// AdminGetUserDetail 查询单个玩家完整档案：基本信息 + 持有角色 + 最近 20 条蓝币流水 + 最近 20 场战绩。
func (s *Store) AdminGetUserDetail(ctx context.Context, uid uint64) (AdminUserDetail, error) {
	u, err := s.GetUserByID(ctx, uid)
	if err != nil {
		return AdminUserDetail{}, err
	}
	chars, err := s.ListCharacters(ctx, uid)
	if err != nil {
		return AdminUserDetail{}, err
	}
	if chars == nil {
		chars = []CharacterRow{}
	}

	ledgerRows, err := s.db.QueryContext(ctx, `
SELECT id, uid, delta, balance_after, source, ref_id, remark, created_at
FROM coin_ledger
WHERE uid = ?
ORDER BY created_at DESC, id DESC
LIMIT 20`, uid)
	if err != nil {
		return AdminUserDetail{}, err
	}
	defer ledgerRows.Close()

	ledger := make([]CoinLedgerRow, 0)
	for ledgerRows.Next() {
		var r CoinLedgerRow
		if err := ledgerRows.Scan(&r.ID, &r.UID, &r.Delta, &r.BalanceAfter, &r.Source, &r.RefID, &r.Remark, &r.CreatedAt); err != nil {
			return AdminUserDetail{}, err
		}
		ledger = append(ledger, r)
	}
	if err := ledgerRows.Err(); err != nil {
		return AdminUserDetail{}, err
	}

	matches, err := s.listMatchesByUIDLimit(ctx, uid, 20)
	if err != nil {
		return AdminUserDetail{}, err
	}

	return AdminUserDetail{
		User:          u,
		Characters:    chars,
		Ledger:        ledger,
		RecentMatches: matches,
	}, nil
}

// AdminAdjustCoinsTx 单事务原子调整玩家蓝币（防止负余额与 uint32 溢出），同时写入 coin_ledger 与 admin_audit_logs。
func (s *Store) AdminAdjustCoinsTx(ctx context.Context, uid uint64, delta int64, audit AuditLogInput) (uint64, error) {
	if delta == 0 || delta == math.MinInt64 {
		return 0, ErrInvalidArgument
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var curCoins uint64
	if err := tx.QueryRowContext(ctx, `SELECT coins FROM users WHERE uid = ? FOR UPDATE`, uid).Scan(&curCoins); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, err
	}

	var newCoins uint64
	if delta < 0 {
		deduct := uint64(-delta)
		if curCoins < deduct {
			return 0, ErrInsufficientCoins
		}
		newCoins = curCoins - deduct
	} else {
		add := uint64(delta)
		if add > uint64(math.MaxUint32)-curCoins {
			return 0, ErrInvalidArgument
		}
		newCoins = curCoins + add
	}

	if _, err := tx.ExecContext(ctx, `UPDATE users SET coins = ? WHERE uid = ?`, newCoins, uid); err != nil {
		return 0, err
	}

	if audit.Action == "" {
		audit.Action = "adjust_coins"
	}
	if audit.TargetType == "" {
		audit.TargetType = "user"
	}
	if audit.TargetID == "" {
		audit.TargetID = strconv.FormatUint(uid, 10)
	}
	if len(audit.BeforeJSON) == 0 {
		audit.BeforeJSON = mustMarshalJSON(map[string]any{"coins": curCoins})
	}
	if len(audit.AfterJSON) == 0 {
		audit.AfterJSON = mustMarshalJSON(map[string]any{"coins": newCoins, "delta": delta})
	}

	auditID, err := insertAuditLogTx(ctx, tx, audit)
	if err != nil {
		return 0, err
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO coin_ledger (uid, delta, balance_after, source, ref_id, remark)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		uid, delta, newCoins, CoinSourceAdminAdjust, strconv.FormatUint(auditID, 10), audit.Reason); err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return newCoins, nil
}

// AdminSetCharacterTx 单事务解锁或调整角色等级（UPSERT characters + 写 admin_audit_logs）。
func (s *Store) AdminSetCharacterTx(ctx context.Context, uid uint64, characterID uint32, level uint32, audit AuditLogInput) (CharacterRow, error) {
	if characterID == 0 || level == 0 {
		return CharacterRow{}, ErrInvalidArgument
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CharacterRow{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var exists uint64
	if err := tx.QueryRowContext(ctx, `SELECT uid FROM users WHERE uid = ? FOR UPDATE`, uid).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return CharacterRow{}, ErrNotFound
		}
		return CharacterRow{}, err
	}

	var prevLevel uint32
	prevOwned := true
	if err := tx.QueryRowContext(ctx,
		`SELECT level FROM characters WHERE uid = ? AND character_id = ? FOR UPDATE`,
		uid, characterID).Scan(&prevLevel); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			prevOwned = false
		} else {
			return CharacterRow{}, err
		}
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO characters (uid, character_id, level, exp) VALUES (?, ?, ?, 0)
		 ON DUPLICATE KEY UPDATE level = VALUES(level)`,
		uid, characterID, level); err != nil {
		return CharacterRow{}, err
	}

	var row CharacterRow
	if err := tx.QueryRowContext(ctx,
		`SELECT character_id, level, exp, acquired_at FROM characters WHERE uid = ? AND character_id = ?`,
		uid, characterID).Scan(&row.CharacterID, &row.Level, &row.Exp, &row.AcquiredAt); err != nil {
		return CharacterRow{}, err
	}

	if audit.Action == "" {
		audit.Action = "set_character"
	}
	if audit.TargetType == "" {
		audit.TargetType = "user"
	}
	if audit.TargetID == "" {
		audit.TargetID = strconv.FormatUint(uid, 10)
	}
	if len(audit.BeforeJSON) == 0 {
		audit.BeforeJSON = mustMarshalJSON(map[string]any{
			"character_id": characterID,
			"owned":        prevOwned,
			"level":        prevLevel,
		})
	}
	if len(audit.AfterJSON) == 0 {
		audit.AfterJSON = mustMarshalJSON(map[string]any{
			"character_id": characterID,
			"owned":        true,
			"level":        row.Level,
		})
	}

	if _, err := insertAuditLogTx(ctx, tx, audit); err != nil {
		return CharacterRow{}, err
	}
	if err := tx.Commit(); err != nil {
		return CharacterRow{}, err
	}
	return row, nil
}

// AdminSetBanTx 单事务更新玩家封禁状态并写入 admin_audit_logs。
func (s *Store) AdminSetBanTx(ctx context.Context, uid uint64, banned bool, reason string, bannedUntil *time.Time, audit AuditLogInput) (User, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var u User
	var oldUntil, lastLogin sql.NullTime
	if err := tx.QueryRowContext(ctx,
		`SELECT uid, name, coins, status, ban_reason, banned_until, created_at, last_login_at
		 FROM users WHERE uid = ? FOR UPDATE`, uid).
		Scan(&u.UID, &u.Name, &u.Coins, &u.Status, &u.BanReason, &oldUntil, &u.CreatedAt, &lastLogin); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return User{}, ErrNotFound
		}
		return User{}, err
	}
	if oldUntil.Valid {
		t := oldUntil.Time
		u.BannedUntil = &t
	}
	if lastLogin.Valid {
		t := lastLogin.Time
		u.LastLoginAt = &t
	}

	beforePayload := map[string]any{
		"status":       u.Status,
		"ban_reason":   u.BanReason,
		"banned_until": u.BannedUntil,
	}

	var newStatus uint8
	var newReason string
	var newUntilVal any
	var newUntilPtr *time.Time
	if banned {
		newStatus = UserStatusBanned
		newReason = reason
		if bannedUntil != nil {
			t := bannedUntil.UTC()
			newUntilPtr = &t
			newUntilVal = t
		}
	} else {
		newStatus = UserStatusNormal
		newReason = ""
		newUntilVal = nil
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE users SET status = ?, ban_reason = ?, banned_until = ? WHERE uid = ?`,
		newStatus, newReason, newUntilVal, uid); err != nil {
		return User{}, err
	}

	u.Status = newStatus
	u.BanReason = newReason
	u.BannedUntil = newUntilPtr

	if audit.Action == "" {
		if banned {
			audit.Action = "ban_user"
		} else {
			audit.Action = "unban_user"
		}
	}
	if audit.TargetType == "" {
		audit.TargetType = "user"
	}
	if audit.TargetID == "" {
		audit.TargetID = strconv.FormatUint(uid, 10)
	}
	if audit.Reason == "" {
		audit.Reason = reason
	}
	if len(audit.BeforeJSON) == 0 {
		audit.BeforeJSON = mustMarshalJSON(beforePayload)
	}
	if len(audit.AfterJSON) == 0 {
		audit.AfterJSON = mustMarshalJSON(map[string]any{
			"status":       u.Status,
			"ban_reason":   u.BanReason,
			"banned_until": u.BannedUntil,
		})
	}

	if _, err := insertAuditLogTx(ctx, tx, audit); err != nil {
		return User{}, err
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return u, nil
}

// ---------------------------------------------------------------- 历史对局

// AdminListMatches 全服历史对局分页查询。
func (s *Store) AdminListMatches(ctx context.Context, filter AdminMatchFilter) ([]AdminMatchSummary, int64, error) {
	_, pageSize, offset := normalizePagination(filter.Page, filter.PageSize)

	var where []string
	var args []any

	if filter.Outcome != nil {
		where = append(where, "m.outcome = ?")
		args = append(args, *filter.Outcome)
	}
	if filter.BossID != nil {
		where = append(where, "m.boss_id = ?")
		args = append(args, *filter.BossID)
	}
	if filter.UID != nil {
		where = append(where, "EXISTS (SELECT 1 FROM match_players mp WHERE mp.match_id = m.match_id AND mp.uid = ?)")
		args = append(args, *filter.UID)
	}
	if filter.Seed != nil {
		where = append(where, "m.seed = ?")
		args = append(args, *filter.Seed)
	}
	if filter.From != nil {
		where = append(where, "m.finished_at >= ?")
		args = append(args, *filter.From)
	}
	if filter.To != nil {
		where = append(where, "m.finished_at <= ?")
		args = append(args, *filter.To)
	}

	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}

	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM matches m"+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 || int64(offset) >= total {
		return []AdminMatchSummary{}, total, nil
	}

	query := `
SELECT m.match_id, m.outcome, m.duration_sec, m.seed, m.reached_stage, m.rooms_cleared, m.boss_id,
       COALESCE(agg.player_count, 0) AS player_count,
       COALESCE(agg.total_kills, 0) AS total_kills,
       m.finished_at
FROM matches m
LEFT JOIN (
    SELECT match_id, COUNT(*) AS player_count, COALESCE(SUM(kills), 0) AS total_kills
    FROM match_players
    GROUP BY match_id
) agg ON agg.match_id = m.match_id` + whereSQL + `
ORDER BY m.finished_at DESC, m.match_id DESC
LIMIT ? OFFSET ?`

	pageArgs := append(append([]any(nil), args...), pageSize, offset)
	rows, err := s.db.QueryContext(ctx, query, pageArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]AdminMatchSummary, 0, pageSize)
	for rows.Next() {
		var item AdminMatchSummary
		if err := rows.Scan(
			&item.MatchID, &item.Outcome, &item.DurationSec, &item.Seed,
			&item.ReachedStage, &item.RoomsCleared, &item.BossID,
			&item.PlayerCount, &item.TotalKills, &item.FinishedAt,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

// AdminGetMatchDetail 查询单局完整信息及全体玩家战绩明细。
func (s *Store) AdminGetMatchDetail(ctx context.Context, matchID uint64) (AdminMatchDetail, error) {
	var m AdminMatchSummary
	err := s.db.QueryRowContext(ctx, `
SELECT match_id, outcome, duration_sec, seed, reached_stage, rooms_cleared, boss_id, finished_at
FROM matches WHERE match_id = ?`, matchID).
		Scan(&m.MatchID, &m.Outcome, &m.DurationSec, &m.Seed, &m.ReachedStage, &m.RoomsCleared, &m.BossID, &m.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return AdminMatchDetail{}, ErrNotFound
	}
	if err != nil {
		return AdminMatchDetail{}, err
	}

	rows, err := s.db.QueryContext(ctx, `
SELECT mp.uid, COALESCE(u.name, ''), mp.character_id, mp.weapon_id, mp.kills, mp.damage_dealt, mp.damage_taken, mp.alive
FROM match_players mp
LEFT JOIN users u ON u.uid = mp.uid
WHERE mp.match_id = ?
ORDER BY mp.kills DESC, mp.uid ASC`, matchID)
	if err != nil {
		return AdminMatchDetail{}, err
	}
	defer rows.Close()

	players := make([]AdminMatchPlayerDetail, 0)
	var totalKills uint32
	for rows.Next() {
		var p AdminMatchPlayerDetail
		var alive int
		if err := rows.Scan(&p.UID, &p.Name, &p.CharacterID, &p.WeaponID, &p.Kills, &p.DamageDealt, &p.DamageTaken, &alive); err != nil {
			return AdminMatchDetail{}, err
		}
		p.Alive = alive != 0
		totalKills += p.Kills
		players = append(players, p)
	}
	if err := rows.Err(); err != nil {
		return AdminMatchDetail{}, err
	}
	m.PlayerCount = len(players)
	m.TotalKills = totalKills

	return AdminMatchDetail{
		Match:   m,
		Players: players,
	}, nil
}

// ---------------------------------------------------------------- 概览与平衡统计

// AdminGetDashboardOverview 聚合战术总览数据：总用户数、24h 战局与胜率、近 N 天对局趋势、近 N 天蓝币流水。
func (s *Store) AdminGetDashboardOverview(ctx context.Context, days int) (DashboardOverview, error) {
	if days <= 0 {
		days = 7
	}
	if days > 90 {
		days = 90
	}

	var out DashboardOverview
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&out.TotalUsers); err != nil {
		return DashboardOverview{}, err
	}

	if err := s.db.QueryRowContext(ctx, `
SELECT COUNT(*), COALESCE(SUM(CASE WHEN outcome = 1 THEN 1 ELSE 0 END), 0)
FROM matches
WHERE finished_at >= NOW() - INTERVAL 24 HOUR`).Scan(&out.Matches24h, &out.Victories24h); err != nil {
		return DashboardOverview{}, err
	}
	if out.Matches24h > 0 {
		out.WinRate24h = float64(out.Victories24h) / float64(out.Matches24h)
	}

	sinceDays := days - 1
	mRows, err := s.db.QueryContext(ctx, `
SELECT DATE_FORMAT(finished_at, '%Y-%m-%d') AS d,
       COUNT(*) AS total,
       COALESCE(SUM(CASE WHEN outcome = 1 THEN 1 ELSE 0 END), 0) AS victories,
       COALESCE(SUM(CASE WHEN outcome = 2 THEN 1 ELSE 0 END), 0) AS defeats
FROM matches
WHERE finished_at >= CURDATE() - INTERVAL ? DAY
GROUP BY d
ORDER BY d ASC`, sinceDays)
	if err != nil {
		return DashboardOverview{}, err
	}
	defer mRows.Close()

	matchMap := make(map[string]DailyMatchPoint, days)
	for mRows.Next() {
		var pt DailyMatchPoint
		if err := mRows.Scan(&pt.Date, &pt.Total, &pt.Victories, &pt.Defeats); err != nil {
			return DashboardOverview{}, err
		}
		matchMap[pt.Date] = pt
	}
	if err := mRows.Err(); err != nil {
		return DashboardOverview{}, err
	}
	out.DailyMatches = fillDailyMatches(time.Now(), days, matchMap)

	cRows, err := s.db.QueryContext(ctx, `
SELECT DATE_FORMAT(created_at, '%Y-%m-%d') AS d,
       COALESCE(SUM(CASE WHEN source = 'match_reward' AND delta > 0 THEN delta ELSE 0 END), 0) AS faucet_match,
       COALESCE(SUM(CASE WHEN source = 'admin_adjust' AND delta > 0 THEN delta ELSE 0 END), 0) AS faucet_admin,
       COALESCE(SUM(CASE WHEN source = 'unlock_char' AND delta < 0 THEN -delta ELSE 0 END), 0) AS sink_unlock,
       COALESCE(SUM(CASE WHEN source = 'upgrade_char' AND delta < 0 THEN -delta ELSE 0 END), 0) AS sink_upgrade
FROM coin_ledger
WHERE created_at >= CURDATE() - INTERVAL ? DAY
GROUP BY d
ORDER BY d ASC`, sinceDays)
	if err != nil {
		return DashboardOverview{}, err
	}
	defer cRows.Close()

	coinMap := make(map[string]DailyCoinFlowPoint, days)
	for cRows.Next() {
		var pt DailyCoinFlowPoint
		if err := cRows.Scan(&pt.Date, &pt.FaucetMatch, &pt.FaucetAdmin, &pt.SinkUnlock, &pt.SinkUpgrade); err != nil {
			return DashboardOverview{}, err
		}
		coinMap[pt.Date] = pt
	}
	if err := cRows.Err(); err != nil {
		return DashboardOverview{}, err
	}
	out.CoinFlow = fillDailyCoinFlow(time.Now(), days, coinMap)

	return out, nil
}

// AdminGetBalanceStats 聚合武器强度、角色表现、Boss 胜率与关卡折损漏斗。
func (s *Store) AdminGetBalanceStats(ctx context.Context) (BalanceStats, error) {
	out := BalanceStats{
		Weapons:    []WeaponBalanceStat{},
		Characters: []CharacterBalanceStat{},
		Bosses:     []BossBalanceStat{},
	}

	wRows, err := s.db.QueryContext(ctx, `
SELECT mp.weapon_id,
       COUNT(*) AS picks,
       COALESCE(SUM(CASE WHEN m.outcome = 1 THEN 1 ELSE 0 END), 0) AS wins,
       COALESCE(AVG(mp.damage_dealt), 0) AS avg_damage
FROM match_players mp
JOIN matches m ON m.match_id = mp.match_id
GROUP BY mp.weapon_id
ORDER BY mp.weapon_id ASC`)
	if err != nil {
		return BalanceStats{}, err
	}
	defer wRows.Close()
	for wRows.Next() {
		var w WeaponBalanceStat
		if err := wRows.Scan(&w.WeaponID, &w.Picks, &w.Wins, &w.AvgDamage); err != nil {
			return BalanceStats{}, err
		}
		if w.Picks > 0 {
			w.WinRate = float64(w.Wins) / float64(w.Picks)
		}
		out.Weapons = append(out.Weapons, w)
	}
	if err := wRows.Err(); err != nil {
		return BalanceStats{}, err
	}

	cRows, err := s.db.QueryContext(ctx, `
SELECT mp.character_id,
       COUNT(*) AS picks,
       COALESCE(SUM(CASE WHEN m.outcome = 1 THEN 1 ELSE 0 END), 0) AS wins,
       COALESCE(AVG(CASE WHEN mp.alive != 0 THEN 1.0 ELSE 0.0 END), 0) AS survival_rate,
       COALESCE(AVG(mp.damage_dealt), 0) AS avg_damage_dealt,
       COALESCE(AVG(mp.damage_taken), 0) AS avg_damage_taken
FROM match_players mp
JOIN matches m ON m.match_id = mp.match_id
GROUP BY mp.character_id
ORDER BY mp.character_id ASC`)
	if err != nil {
		return BalanceStats{}, err
	}
	defer cRows.Close()
	for cRows.Next() {
		var c CharacterBalanceStat
		if err := cRows.Scan(&c.CharacterID, &c.Picks, &c.Wins, &c.SurvivalRate, &c.AvgDamageDealt, &c.AvgDamageTaken); err != nil {
			return BalanceStats{}, err
		}
		if c.Picks > 0 {
			c.WinRate = float64(c.Wins) / float64(c.Picks)
		}
		out.Characters = append(out.Characters, c)
	}
	if err := cRows.Err(); err != nil {
		return BalanceStats{}, err
	}

	bRows, err := s.db.QueryContext(ctx, `
SELECT boss_id,
       COUNT(*) AS matches,
       COALESCE(SUM(CASE WHEN outcome = 1 THEN 1 ELSE 0 END), 0) AS victories
FROM matches
WHERE boss_id > 0
GROUP BY boss_id
ORDER BY boss_id ASC`)
	if err != nil {
		return BalanceStats{}, err
	}
	defer bRows.Close()
	for bRows.Next() {
		var b BossBalanceStat
		if err := bRows.Scan(&b.BossID, &b.Matches, &b.Victories); err != nil {
			return BalanceStats{}, err
		}
		if b.Matches > 0 {
			b.WinRate = float64(b.Victories) / float64(b.Matches)
		}
		out.Bosses = append(out.Bosses, b)
	}
	if err := bRows.Err(); err != nil {
		return BalanceStats{}, err
	}

	sRows, err := s.db.QueryContext(ctx, `
SELECT reached_stage, outcome, COUNT(*)
FROM matches
GROUP BY reached_stage, outcome`)
	if err != nil {
		return BalanceStats{}, err
	}
	defer sRows.Close()
	var buckets []stageOutcomeCount
	for sRows.Next() {
		var b stageOutcomeCount
		if err := sRows.Scan(&b.stage, &b.outcome, &b.count); err != nil {
			return BalanceStats{}, err
		}
		buckets = append(buckets, b)
	}
	if err := sRows.Err(); err != nil {
		return BalanceStats{}, err
	}
	out.StageFunnel = buildStageFunnel(buckets)

	return out, nil
}

// ---------------------------------------------------------------- 运行时配置热更覆盖

// UpsertRuntimeOverrideTx 单事务写入或更新运行时配置覆盖项（递增 version）并记录审计日志。
func (s *Store) UpsertRuntimeOverrideTx(ctx context.Context, scope, itemKey string, patchJSON []byte, updatedBy string, audit AuditLogInput) (RuntimeOverrideRow, error) {
	scope = strings.TrimSpace(scope)
	itemKey = strings.TrimSpace(itemKey)
	if scope == "" || itemKey == "" || !json.Valid(patchJSON) {
		return RuntimeOverrideRow{}, ErrInvalidArgument
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return RuntimeOverrideRow{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var prevPatch sql.NullString
	var prevVersion uint32
	if err := tx.QueryRowContext(ctx,
		`SELECT patch_json, version FROM runtime_config_overrides WHERE scope = ? AND item_key = ? FOR UPDATE`,
		scope, itemKey).Scan(&prevPatch, &prevVersion); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return RuntimeOverrideRow{}, err
	}

	if _, err := tx.ExecContext(ctx, `
INSERT INTO runtime_config_overrides (scope, item_key, patch_json, version, updated_by)
VALUES (?, ?, ?, 1, ?)
ON DUPLICATE KEY UPDATE
    patch_json = VALUES(patch_json),
    version = version + 1,
    updated_by = VALUES(updated_by)`,
		scope, itemKey, string(patchJSON), updatedBy); err != nil {
		return RuntimeOverrideRow{}, err
	}

	var row RuntimeOverrideRow
	var rawPatch string
	if err := tx.QueryRowContext(ctx, `
SELECT scope, item_key, patch_json, version, updated_by, updated_at
FROM runtime_config_overrides
WHERE scope = ? AND item_key = ?`, scope, itemKey).
		Scan(&row.Scope, &row.ItemKey, &rawPatch, &row.Version, &row.UpdatedBy, &row.UpdatedAt); err != nil {
		return RuntimeOverrideRow{}, err
	}
	row.PatchJSON = json.RawMessage(rawPatch)

	if audit.Operator == "" {
		audit.Operator = updatedBy
	}
	if audit.Action == "" {
		audit.Action = "update_config"
	}
	if audit.TargetType == "" {
		audit.TargetType = "config"
	}
	if audit.TargetID == "" {
		audit.TargetID = scope + "/" + itemKey
	}
	if len(audit.BeforeJSON) == 0 && prevPatch.Valid {
		audit.BeforeJSON = []byte(prevPatch.String)
	}
	if len(audit.AfterJSON) == 0 {
		audit.AfterJSON = append([]byte(nil), patchJSON...)
	}

	if _, err := insertAuditLogTx(ctx, tx, audit); err != nil {
		return RuntimeOverrideRow{}, err
	}
	if err := tx.Commit(); err != nil {
		return RuntimeOverrideRow{}, err
	}
	return row, nil
}

// DeleteRuntimeOverrideTx 单事务删除指定配置覆盖项并记录审计日志；若原本不存在返回 deleted=false。
func (s *Store) DeleteRuntimeOverrideTx(ctx context.Context, scope, itemKey string, audit AuditLogInput) (bool, error) {
	scope = strings.TrimSpace(scope)
	itemKey = strings.TrimSpace(itemKey)
	if scope == "" || itemKey == "" {
		return false, ErrInvalidArgument
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var prevPatch string
	if err := tx.QueryRowContext(ctx,
		`SELECT patch_json FROM runtime_config_overrides WHERE scope = ? AND item_key = ? FOR UPDATE`,
		scope, itemKey).Scan(&prevPatch); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}

	if _, err := tx.ExecContext(ctx,
		`DELETE FROM runtime_config_overrides WHERE scope = ? AND item_key = ?`,
		scope, itemKey); err != nil {
		return false, err
	}

	if audit.Action == "" {
		audit.Action = "delete_config"
	}
	if audit.TargetType == "" {
		audit.TargetType = "config"
	}
	if audit.TargetID == "" {
		audit.TargetID = scope + "/" + itemKey
	}
	if len(audit.BeforeJSON) == 0 {
		audit.BeforeJSON = []byte(prevPatch)
	}

	if _, err := insertAuditLogTx(ctx, tx, audit); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// ListRuntimeOverrides 返回全部运行时配置覆盖项（按 scope, item_key 升序）。
func (s *Store) ListRuntimeOverrides(ctx context.Context) ([]RuntimeOverrideRow, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT scope, item_key, patch_json, version, updated_by, updated_at
FROM runtime_config_overrides
ORDER BY scope ASC, item_key ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]RuntimeOverrideRow, 0)
	for rows.Next() {
		var r RuntimeOverrideRow
		var rawPatch string
		if err := rows.Scan(&r.Scope, &r.ItemKey, &rawPatch, &r.Version, &r.UpdatedBy, &r.UpdatedAt); err != nil {
			return nil, err
		}
		r.PatchJSON = json.RawMessage(rawPatch)
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- 运营审计日志

// InsertAuditLog 写入单条运营审计日志（供非事务型操作如 NetEm 调整、强关房间使用）。
func (s *Store) InsertAuditLog(ctx context.Context, in AuditLogInput) (uint64, error) {
	var beforeVal, afterVal any
	if len(in.BeforeJSON) > 0 {
		beforeVal = string(in.BeforeJSON)
	}
	if len(in.AfterJSON) > 0 {
		afterVal = string(in.AfterJSON)
	}
	res, err := s.db.ExecContext(ctx, `
INSERT INTO admin_audit_logs (operator, action, target_type, target_id, before_json, after_json, reason, remote_ip)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Operator, in.Action, in.TargetType, in.TargetID, beforeVal, afterVal, in.Reason, in.RemoteIP)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil || id < 0 {
		return 0, err
	}
	return uint64(id), nil
}

func insertAuditLogTx(ctx context.Context, tx *sql.Tx, in AuditLogInput) (uint64, error) {
	var beforeVal, afterVal any
	if len(in.BeforeJSON) > 0 {
		beforeVal = string(in.BeforeJSON)
	}
	if len(in.AfterJSON) > 0 {
		afterVal = string(in.AfterJSON)
	}
	res, err := tx.ExecContext(ctx, `
INSERT INTO admin_audit_logs (operator, action, target_type, target_id, before_json, after_json, reason, remote_ip)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Operator, in.Action, in.TargetType, in.TargetID, beforeVal, afterVal, in.Reason, in.RemoteIP)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil || id < 0 {
		return 0, err
	}
	return uint64(id), nil
}

// ListAuditLogs 分页查询运营审计日志（按时间倒序）。
func (s *Store) ListAuditLogs(ctx context.Context, filter AuditLogFilter) ([]AuditLogRow, int64, error) {
	_, pageSize, offset := normalizePagination(filter.Page, filter.PageSize)

	var where []string
	var args []any

	if op := strings.TrimSpace(filter.Operator); op != "" {
		where = append(where, "operator = ?")
		args = append(args, op)
	}
	if act := strings.TrimSpace(filter.Action); act != "" {
		where = append(where, "action = ?")
		args = append(args, act)
	}
	if tt := strings.TrimSpace(filter.TargetType); tt != "" {
		where = append(where, "target_type = ?")
		args = append(args, tt)
	}
	if tid := strings.TrimSpace(filter.TargetID); tid != "" {
		where = append(where, "target_id = ?")
		args = append(args, tid)
	}

	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}

	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM admin_audit_logs"+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 || int64(offset) >= total {
		return []AuditLogRow{}, total, nil
	}

	pageArgs := append(append([]any(nil), args...), pageSize, offset)
	rows, err := s.db.QueryContext(ctx, `
SELECT id, operator, action, target_type, target_id, before_json, after_json, reason, remote_ip, created_at
FROM admin_audit_logs`+whereSQL+`
ORDER BY created_at DESC, id DESC
LIMIT ? OFFSET ?`, pageArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]AuditLogRow, 0, pageSize)
	for rows.Next() {
		var r AuditLogRow
		var beforeStr, afterStr sql.NullString
		if err := rows.Scan(&r.ID, &r.Operator, &r.Action, &r.TargetType, &r.TargetID, &beforeStr, &afterStr, &r.Reason, &r.RemoteIP, &r.CreatedAt); err != nil {
			return nil, 0, err
		}
		if beforeStr.Valid {
			r.BeforeJSON = json.RawMessage(beforeStr.String)
		}
		if afterStr.Valid {
			r.AfterJSON = json.RawMessage(afterStr.String)
		}
		items = append(items, r)
	}
	return items, total, rows.Err()
}

// ---------------------------------------------------------------- 内部辅助

func normalizePagination(page, pageSize int) (int, int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize, (page - 1) * pageSize
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func mustMarshalJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("{}")
	}
	return b
}

type stageOutcomeCount struct {
	stage   string
	outcome uint32
	count   int64
}

const (
	stageFunnelTotalMajor = 3
	stageFunnelTotalMinor = 5
	stageFunnelMaxIndex   = stageFunnelTotalMajor * stageFunnelTotalMinor
)

// parseStageMinor 将 "major-minor" 解析为 3×5 体系的 1-based 线性小关进度（1-1=1 .. 1-5=5, 2-1=6 .. 2-5=10, 3-1=11 .. 3-5=15）。
func parseStageMinor(stage string) int {
	parts := strings.Split(strings.TrimSpace(stage), "-")
	if len(parts) != 2 {
		return 1
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || major <= 0 || minor <= 0 {
		return 1
	}
	if major > stageFunnelTotalMajor {
		major = stageFunnelTotalMajor
	}
	if minor > stageFunnelTotalMinor {
		minor = stageFunnelTotalMinor
	}
	return (major-1)*stageFunnelTotalMinor + minor
}

func buildStageFunnel(buckets []stageOutcomeCount) []StageFunnelStep {
	milestones := []struct {
		label    string
		minIndex int
	}{
		{label: "1-1", minIndex: 1},
		{label: "1-3", minIndex: 3},
		{label: "1-5", minIndex: 5},
		{label: "2-1", minIndex: 6},
		{label: "2-5", minIndex: 10},
		{label: "3-1", minIndex: 11},
		{label: "3-5", minIndex: 15},
	}
	counts := make([]int64, len(milestones))
	var vic int64
	for _, b := range buckets {
		progress := parseStageMinor(b.stage)
		if b.outcome == 1 {
			vic += b.count
			if progress < stageFunnelMaxIndex {
				progress = stageFunnelMaxIndex
			}
		}
		for i, m := range milestones {
			if progress >= m.minIndex {
				counts[i] += b.count
			}
		}
	}
	out := make([]StageFunnelStep, 0, len(milestones)+1)
	for i, m := range milestones {
		out = append(out, StageFunnelStep{Stage: m.label, Count: counts[i]})
	}
	out = append(out, StageFunnelStep{Stage: "victory", Count: vic})
	return out
}

func fillDailyMatches(now time.Time, days int, byDate map[string]DailyMatchPoint) []DailyMatchPoint {
	out := make([]DailyMatchPoint, 0, days)
	base := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	for i := days - 1; i >= 0; i-- {
		d := base.AddDate(0, 0, -i).Format("2006-01-02")
		if pt, ok := byDate[d]; ok {
			out = append(out, pt)
		} else {
			out = append(out, DailyMatchPoint{Date: d})
		}
	}
	return out
}

func fillDailyCoinFlow(now time.Time, days int, byDate map[string]DailyCoinFlowPoint) []DailyCoinFlowPoint {
	out := make([]DailyCoinFlowPoint, 0, days)
	base := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	for i := days - 1; i >= 0; i-- {
		d := base.AddDate(0, 0, -i).Format("2006-01-02")
		if pt, ok := byDate[d]; ok {
			out = append(out, pt)
		} else {
			out = append(out, DailyCoinFlowPoint{Date: d})
		}
	}
	return out
}
