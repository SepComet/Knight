package store

import (
	"context"
	"sort"
	"strconv"
	"time"
)

// MatchMeta 对局扩展元数据（关卡进度、清房数、遭遇的 Boss ID）。
type MatchMeta struct {
	ReachedStage string
	RoomsCleared uint32
	BossID       uint32
}

// MatchPlayerRow 对局中单个玩家的结算明细（对齐 GameResult.PlayerResult，
// 外加对局时角色/武器快照与本局蓝币奖励）。
type MatchPlayerRow struct {
	UID         uint64
	CharacterID uint32 // 对局时使用的角色 config_id
	WeaponID    uint32 // 对局时装备的武器 config_id
	Kills       uint32
	DamageDealt int32
	DamageTaken int32
	Alive       bool
	CoinsEarned uint32 // 本局结算发放的蓝币（在同一事务内累加到 users.coins 并记入 coin_ledger）
}

// MatchRow 一条历史战绩（对齐 protocol.md §3 的 /matches 列表项）。
type MatchRow struct {
	MatchID      uint64    `json:"match_id,string"`
	Outcome      uint32    `json:"outcome"` // knight.GameOutcome：1=Victory 2=Defeat
	DurationSec  uint32    `json:"duration_sec"`
	Seed         uint64    `json:"seed,string"`
	ReachedStage string    `json:"reached_stage"`
	RoomsCleared uint32    `json:"rooms_cleared"`
	BossID       uint32    `json:"boss_id"`
	CharacterID  uint32    `json:"character_id"`
	WeaponID     uint32    `json:"weapon_id"`
	Kills        uint32    `json:"kills"`
	DamageDealt  int32     `json:"damage_dealt"`
	DamageTaken  int32     `json:"damage_taken"`
	Alive        bool      `json:"alive"`
	FinishedAt   time.Time `json:"finished_at"`
}

// InsertMatch 写入一局结算（兼容旧签名，seed=0）。
func (s *Store) InsertMatch(ctx context.Context, matchID uint64, outcome uint32, durationSec uint32, players []MatchPlayerRow) error {
	return s.InsertMatchWithSeed(ctx, matchID, outcome, durationSec, 0, players)
}

// InsertMatchWithSeed 写入一局结算（兼容签名，meta 置零）。
// matchID 由应用层雪花生成后传入；uid 不存在的玩家会因外键约束写入失败。
func (s *Store) InsertMatchWithSeed(ctx context.Context, matchID uint64, outcome uint32, durationSec uint32, seed uint64, players []MatchPlayerRow) error {
	return s.InsertMatchWithMeta(ctx, matchID, outcome, durationSec, seed, MatchMeta{}, players)
}

// InsertMatchWithMeta 写入一局完整结算（match 主记录含随机种子与关卡/Boss 元数据 + 全体玩家明细 + 蓝币入账与 coin_ledger 流水，单事务）。
func (s *Store) InsertMatchWithMeta(ctx context.Context, matchID uint64, outcome uint32, durationSec uint32, seed uint64, meta MatchMeta, players []MatchPlayerRow) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO matches (match_id, outcome, duration_sec, seed, reached_stage, rooms_cleared, boss_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		matchID, outcome, durationSec, seed, meta.ReachedStage, meta.RoomsCleared, meta.BossID); err != nil {
		return err
	}

	type coinGrant struct {
		uid    uint64
		amount uint32
	}
	var grants []coinGrant
	for _, p := range players {
		alive := 0
		if p.Alive {
			alive = 1
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO match_players (match_id, uid, character_id, weapon_id, kills, damage_dealt, damage_taken, alive)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			matchID, p.UID, p.CharacterID, p.WeaponID, p.Kills, p.DamageDealt, p.DamageTaken, alive); err != nil {
			return err
		}
		if p.CoinsEarned > 0 {
			grants = append(grants, coinGrant{uid: p.UID, amount: p.CoinsEarned})
		}
	}

	// 按 UID 升序锁用户行并入账，防止多局并发结算交叉死锁，并记录精确 balance_after 到 coin_ledger。
	sort.Slice(grants, func(i, j int) bool { return grants[i].uid < grants[j].uid })
	matchRef := strconv.FormatUint(matchID, 10)
	for _, g := range grants {
		var curCoins uint64
		if err := tx.QueryRowContext(ctx,
			`SELECT coins FROM users WHERE uid = ? FOR UPDATE`, g.uid).Scan(&curCoins); err != nil {
			return err
		}
		newCoins := curCoins + uint64(g.amount)
		if _, err := tx.ExecContext(ctx,
			`UPDATE users SET coins = ? WHERE uid = ?`, newCoins, g.uid); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO coin_ledger (uid, delta, balance_after, source, ref_id, remark)
			 VALUES (?, ?, ?, ?, ?, '')`,
			g.uid, int64(g.amount), newCoins, CoinSourceMatchReward, matchRef); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// ListMatchesByUID 按 finished_at 倒序列出玩家全部战绩。
// 账号不存在无法在单查询中区分——调用方先用 GetUserByID 校验。
func (s *Store) ListMatchesByUID(ctx context.Context, uid uint64) ([]MatchRow, error) {
	return s.listMatchesByUIDLimit(ctx, uid, 0)
}

func (s *Store) listMatchesByUIDLimit(ctx context.Context, uid uint64, limit int) ([]MatchRow, error) {
	query := `
SELECT m.match_id, m.outcome, m.duration_sec, m.seed,
       m.reached_stage, m.rooms_cleared, m.boss_id,
       p.character_id, p.weapon_id,
       p.kills, p.damage_dealt, p.damage_taken, p.alive, m.finished_at
FROM match_players p
JOIN matches m ON m.match_id = p.match_id
WHERE p.uid = ?
ORDER BY m.finished_at DESC, m.match_id DESC`
	var (
		rows interface {
			Next() bool
			Scan(dest ...any) error
			Err() error
			Close() error
		}
		err error
	)
	if limit > 0 {
		rows, err = s.db.QueryContext(ctx, query+" LIMIT ?", uid, limit)
	} else {
		rows, err = s.db.QueryContext(ctx, query, uid)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]MatchRow, 0)
	for rows.Next() {
		var r MatchRow
		var finishedAt time.Time
		var alive int
		if err := rows.Scan(&r.MatchID, &r.Outcome, &r.DurationSec, &r.Seed,
			&r.ReachedStage, &r.RoomsCleared, &r.BossID,
			&r.CharacterID, &r.WeaponID,
			&r.Kills, &r.DamageDealt, &r.DamageTaken, &alive, &finishedAt); err != nil {
			return nil, err
		}
		r.Alive = alive != 0
		r.FinishedAt = finishedAt
		out = append(out, r)
	}
	return out, rows.Err()
}
