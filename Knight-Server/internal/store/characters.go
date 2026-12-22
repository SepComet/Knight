package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"knight-server/internal/world"
)

// CharacterRow 玩家持有角色（行存在 = 已持有；未解锁不建行）。
type CharacterRow struct {
	CharacterID uint32    `json:"character_id"` // Luban 角色配置 ID
	Level       uint32    `json:"level"`
	Exp         uint32    `json:"exp"`
	AcquiredAt  time.Time `json:"acquired_at"`
}

// GrantCharacter 解锁角色（幂等：已持有则直接成功）。返回是否为本次新解锁。
func (s *Store) GrantCharacter(ctx context.Context, uid uint64, characterID uint32) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT IGNORE INTO characters (uid, character_id) VALUES (?, ?)`, uid, characterID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// GetCharacter 查询玩家持有的单个角色；未持有返回 ErrNotFound。
func (s *Store) GetCharacter(ctx context.Context, uid uint64, characterID uint32) (CharacterRow, error) {
	var r CharacterRow
	err := s.db.QueryRowContext(ctx, `
SELECT character_id, level, exp, acquired_at
FROM characters
WHERE uid = ? AND character_id = ?`, uid, characterID).
		Scan(&r.CharacterID, &r.Level, &r.Exp, &r.AcquiredAt)
	if errors.Is(err, sql.ErrNoRows) {
		return CharacterRow{}, ErrNotFound
	}
	if err != nil {
		return CharacterRow{}, err
	}
	return r, nil
}

// ListCharacters 持有角色列表，按获得时间正序。
func (s *Store) ListCharacters(ctx context.Context, uid uint64) ([]CharacterRow, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT character_id, level, exp, acquired_at
FROM characters
WHERE uid = ?
ORDER BY acquired_at, character_id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CharacterRow
	for rows.Next() {
		var r CharacterRow
		if err := rows.Scan(&r.CharacterID, &r.Level, &r.Exp, &r.AcquiredAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UnlockCharacter 事务内原子扣减蓝币并解锁角色（FOR UPDATE 锁用户行防并发超扣）：
//   - 用户不存在 → ErrNotFound
//   - 已持有该角色 → ErrAlreadyOwned
//   - 蓝币不足 → ErrInsufficientCoins
//
// 返回扣减后的最新蓝币余额与新解锁角色行。
func (s *Store) UnlockCharacter(ctx context.Context, uid uint64, characterID uint32, cost uint64) (uint64, CharacterRow, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, CharacterRow{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var coins uint64
	if err := tx.QueryRowContext(ctx,
		`SELECT coins FROM users WHERE uid = ? FOR UPDATE`, uid).Scan(&coins); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, CharacterRow{}, ErrNotFound
		}
		return 0, CharacterRow{}, err
	}

	var existing uint32
	err = tx.QueryRowContext(ctx,
		`SELECT character_id FROM characters WHERE uid = ? AND character_id = ? FOR UPDATE`,
		uid, characterID).Scan(&existing)
	if err == nil {
		return 0, CharacterRow{}, ErrAlreadyOwned
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, CharacterRow{}, err
	}

	if coins < cost {
		return 0, CharacterRow{}, ErrInsufficientCoins
	}

	newCoins := coins - cost
	if cost > 0 {
		if _, err := tx.ExecContext(ctx,
			`UPDATE users SET coins = ? WHERE uid = ?`, newCoins, uid); err != nil {
			return 0, CharacterRow{}, err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO coin_ledger (uid, delta, balance_after, source, ref_id, remark) VALUES (?, ?, ?, ?, ?, '')`,
			uid, -int64(cost), newCoins, CoinSourceUnlockChar, strconv.FormatUint(uint64(characterID), 10)); err != nil {
			return 0, CharacterRow{}, err
		}
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO characters (uid, character_id, level, exp) VALUES (?, ?, 1, 0)`,
		uid, characterID); err != nil {
		if isDuplicateEntry(err) {
			return 0, CharacterRow{}, ErrAlreadyOwned
		}
		return 0, CharacterRow{}, err
	}

	var row CharacterRow
	if err := tx.QueryRowContext(ctx,
		`SELECT character_id, level, exp, acquired_at FROM characters WHERE uid = ? AND character_id = ?`,
		uid, characterID).Scan(&row.CharacterID, &row.Level, &row.Exp, &row.AcquiredAt); err != nil {
		return 0, CharacterRow{}, err
	}

	if err := tx.Commit(); err != nil {
		return 0, CharacterRow{}, err
	}
	return newCoins, row, nil
}

// UpgradeCharacter 事务内原子扣减蓝币并提升角色等级（FOR UPDATE 锁用户与角色行）：
//   - 用户或角色未持有 → ErrNotFound（若 characterID == 1 且用户存在但历史数据缺行，自动补齐 Lv1）
//   - 已满级（level >= maxLevel）→ ErrMaxLevel
//   - 蓝币不足 → ErrInsufficientCoins
//
// 返回扣减后的最新蓝币余额与升级后的等级。
func (s *Store) UpgradeCharacter(ctx context.Context, uid uint64, characterID uint32, maxLevel uint32, costFn func(currentLevel uint32) uint64) (uint64, uint32, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var coins uint64
	if err := tx.QueryRowContext(ctx,
		`SELECT coins FROM users WHERE uid = ? FOR UPDATE`, uid).Scan(&coins); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, 0, ErrNotFound
		}
		return 0, 0, err
	}

	var level uint32
	err = tx.QueryRowContext(ctx,
		`SELECT level FROM characters WHERE uid = ? AND character_id = ? FOR UPDATE`,
		uid, characterID).Scan(&level)
	if errors.Is(err, sql.ErrNoRows) {
		if cfg, ok := world.GetCharacterConfig(characterID); ok && cfg.InitiallyOwned {
			if _, insErr := tx.ExecContext(ctx,
				`INSERT IGNORE INTO characters (uid, character_id, level, exp) VALUES (?, ?, 1, 0)`, uid, characterID); insErr != nil {
				return 0, 0, insErr
			}
			level = 1
		} else {
			return 0, 0, ErrNotFound
		}
	} else if err != nil {
		return 0, 0, err
	}

	if level >= maxLevel {
		return 0, 0, ErrMaxLevel
	}

	cost := costFn(level)
	if coins < cost {
		return 0, 0, ErrInsufficientCoins
	}

	newCoins := coins - cost
	newLevel := level + 1
	if cost > 0 {
		if _, err := tx.ExecContext(ctx,
			`UPDATE users SET coins = ? WHERE uid = ?`, newCoins, uid); err != nil {
			return 0, 0, err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO coin_ledger (uid, delta, balance_after, source, ref_id, remark) VALUES (?, ?, ?, ?, ?, ?)`,
			uid, -int64(cost), newCoins, CoinSourceUpgradeChar, strconv.FormatUint(uint64(characterID), 10), fmt.Sprintf("lv%d->lv%d", level, newLevel)); err != nil {
			return 0, 0, err
		}
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE characters SET level = ? WHERE uid = ? AND character_id = ?`,
		newLevel, uid, characterID); err != nil {
		return 0, 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return newCoins, newLevel, nil
}
