package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"knight-server/internal/world"

	"github.com/go-sql-driver/mysql"
)

// 领域错误（HTTP 层映射为 409/404 等）。
var (
	ErrNameTaken         = errors.New("store: name already taken")
	ErrNotFound          = errors.New("store: not found")
	ErrInsufficientCoins = errors.New("store: insufficient coins")
	ErrAlreadyOwned      = errors.New("store: character already owned")
	ErrMaxLevel          = errors.New("store: character already at max level")
	ErrInvalidArgument   = errors.New("store: invalid argument")
)

// 账号状态枚举（users.status）。
const (
	UserStatusNormal uint8 = 0
	UserStatusBanned uint8 = 1
)

// User 账号信息。
type User struct {
	UID         uint64     `json:"uid,string"`
	Name        string     `json:"name"`
	Coins       uint64     `json:"coins"` // 蓝币
	Status      uint8      `json:"status"`
	BanReason   string     `json:"ban_reason"`
	BannedUntil *time.Time `json:"banned_until"`
	CreatedAt   time.Time  `json:"created_at"`
	LastLoginAt *time.Time `json:"last_login_at"`
}

// CreateUser 注册账号并自动赠送默认角色 1（骑士）；uid 由应用层雪花生成，名称唯一冲突返回 ErrNameTaken。
func (s *Store) CreateUser(ctx context.Context, uid uint64, name, passwordHash string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO users (uid, name, password_hash, coins) VALUES (?, ?, ?, ?)`, uid, name, passwordHash, world.Global().InitialAccountCoins); err != nil {
		if isDuplicateEntry(err) {
			return ErrNameTaken
		}
		return err
	}
	for _, charID := range world.InitiallyOwnedCharacterIDs() {
		if _, err := tx.ExecContext(ctx,
			`INSERT IGNORE INTO characters (uid, character_id, level, exp) VALUES (?, ?, 1, 0)`, uid, charID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// GetUserByName 按名称查账号（登录用）。
func (s *Store) GetUserByName(ctx context.Context, name string) (User, string, error) {
	var u User
	var hash string
	var createdAt time.Time
	var bannedUntil, lastLoginAt sql.NullTime
	err := s.db.QueryRowContext(ctx,
		`SELECT uid, name, coins, status, ban_reason, banned_until, password_hash, created_at, last_login_at
		 FROM users WHERE name = ?`, name).
		Scan(&u.UID, &u.Name, &u.Coins, &u.Status, &u.BanReason, &bannedUntil, &hash, &createdAt, &lastLoginAt)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, "", ErrNotFound
	}
	if err != nil {
		return User{}, "", err
	}
	u.CreatedAt = createdAt
	if bannedUntil.Valid {
		t := bannedUntil.Time
		u.BannedUntil = &t
	}
	if lastLoginAt.Valid {
		t := lastLoginAt.Time
		u.LastLoginAt = &t
	}
	return u, hash, nil
}

// GetUserByID 按 ID 查账号。
func (s *Store) GetUserByID(ctx context.Context, uid uint64) (User, error) {
	var u User
	var createdAt time.Time
	var bannedUntil, lastLoginAt sql.NullTime
	err := s.db.QueryRowContext(ctx,
		`SELECT uid, name, coins, status, ban_reason, banned_until, created_at, last_login_at
		 FROM users WHERE uid = ?`, uid).
		Scan(&u.UID, &u.Name, &u.Coins, &u.Status, &u.BanReason, &bannedUntil, &createdAt, &lastLoginAt)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	u.CreatedAt = createdAt
	if bannedUntil.Valid {
		t := bannedUntil.Time
		u.BannedUntil = &t
	}
	if lastLoginAt.Valid {
		t := lastLoginAt.Time
		u.LastLoginAt = &t
	}
	return u, nil
}

// UpdateLastLogin 更新账号最近登录时间。
func (s *Store) UpdateLastLogin(ctx context.Context, uid uint64, at time.Time) error {
	if at.IsZero() {
		at = time.Now()
	}
	res, err := s.db.ExecContext(ctx, `UPDATE users SET last_login_at = ? WHERE uid = ?`, at, uid)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ClearBan 解除账号封禁状态（用于限时封禁到期后的自动复位）。
func (s *Store) ClearBan(ctx context.Context, uid uint64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE users SET status = ?, ban_reason = '', banned_until = NULL WHERE uid = ?`,
		UserStatusNormal, uid)
	return err
}

// AddCoins 蓝币入账（奖励/补偿），amount 为 0 视为无操作。
// 账号不存在返回 ErrNotFound。
func (s *Store) AddCoins(ctx context.Context, uid, amount uint64) error {
	if amount == 0 {
		return nil
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE users SET coins = coins + ? WHERE uid = ?`, amount, uid)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// SpendCoins 蓝币扣减：WHERE coins >= ? 保证余额充足才扣（原子，防负数）。
// amount 为 0 视为无操作。余额不足返回 ErrInsufficientCoins，账号不存在返回 ErrNotFound。
func (s *Store) SpendCoins(ctx context.Context, uid, amount uint64) error {
	if amount == 0 {
		return nil
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE users SET coins = coins - ? WHERE uid = ? AND coins >= ?`, amount, uid, amount)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		// 区分账号不存在与余额不足（低频路径，多一次点查）
		if _, err := s.GetUserByID(ctx, uid); errors.Is(err, ErrNotFound) {
			return ErrNotFound
		}
		return ErrInsufficientCoins
	}
	return nil
}

// isDuplicateEntry 识别 MySQL 唯一键冲突（error 1062）。
func isDuplicateEntry(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == 1062
}
