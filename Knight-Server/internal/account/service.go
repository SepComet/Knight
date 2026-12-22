// Package account 账号业务实现：组合 store（持久化）与 auth（令牌/密码），
// 实现 httpapi.Accounts 接口。
package account

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"knight-server/internal/auth"
	"knight-server/internal/httpapi"
	"knight-server/internal/snowflake"
	"knight-server/internal/store"
	"knight-server/internal/world"
)

// ErrAccountBanned 与 BannedError 对齐 httpapi 层封禁错误契约，供业务与管理端统一断言。
var ErrAccountBanned = httpapi.ErrAccountBanned

type BannedError = httpapi.AccountBannedError

const defaultCharacterCacheTTL = 30 * time.Second

type charCacheItem struct {
	level     uint32
	owned     bool
	expiresAt time.Time
}

// Service 账号业务服务。
type Service struct {
	store  *store.Store
	tokens *auth.TokenStore
	ids    *snowflake.Node

	charCacheMu         sync.RWMutex
	charCache           map[uint64]map[uint32]charCacheItem
	charCacheTTL        time.Duration
	now                 func() time.Time
	getCharFunc         func(ctx context.Context, uid uint64, characterID uint32) (store.CharacterRow, error)
	getUserByNameFunc   func(ctx context.Context, name string) (store.User, string, error)
	clearBanFunc        func(ctx context.Context, uid uint64) error
	updateLastLoginFunc func(ctx context.Context, uid uint64, at time.Time) error
}

// NewService 构造。ids 为全局雪花 ID 生成器（uid 分配）。
func NewService(st *store.Store, tokens *auth.TokenStore, ids *snowflake.Node) *Service {
	return &Service{
		store:        st,
		tokens:       tokens,
		ids:          ids,
		charCache:    make(map[uint64]map[uint32]charCacheItem),
		charCacheTTL: defaultCharacterCacheTTL,
		now:          time.Now,
	}
}

// Register 注册账号：bcrypt 加盐哈希后落库；uid 由雪花生成；名称唯一。
func (s *Service) Register(ctx context.Context, name, password string) (uint64, error) {
	uid, err := s.ids.Next()
	if err != nil {
		return 0, err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return 0, err
	}
	if err := s.store.CreateUser(ctx, uid, name, hash); err != nil {
		if errors.Is(err, store.ErrNameTaken) {
			return 0, httpapi.ErrNameTaken
		}
		return 0, err
	}
	return uid, nil
}

// Login 校验凭证并签发令牌。账号不存在与密码错误统一返回
// ErrBadCredentials（不泄露账号是否存在）；处于封禁期返回 *BannedError；
// 若限时封禁已到期则自动复位封禁态并放行；登录成功后更新 last_login_at。
func (s *Service) Login(ctx context.Context, name, password string) (uint64, string, string, error) {
	u, hash, err := s.fetchUserByName(ctx, name)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return 0, "", "", httpapi.ErrBadCredentials
		}
		return 0, "", "", err
	}
	if !auth.VerifyPassword(hash, password) {
		return 0, "", "", httpapi.ErrBadCredentials
	}
	now := s.currentTime()
	if u.Status == store.UserStatusBanned {
		if u.BannedUntil != nil && !now.Before(*u.BannedUntil) {
			if err := s.clearBan(ctx, u.UID); err != nil {
				slog.Warn("auto unban failed on login", "uid", u.UID, "err", err)
			}
		} else {
			return 0, "", "", &BannedError{
				BanReason:   u.BanReason,
				BannedUntil: u.BannedUntil,
			}
		}
	}
	if err := s.updateLastLogin(ctx, u.UID, now); err != nil {
		slog.Warn("update last_login_at failed", "uid", u.UID, "err", err)
	}
	token := s.tokens.Create(u.UID, u.Name)
	return u.UID, u.Name, token, nil
}

// User 用户基本信息。
func (s *Service) User(ctx context.Context, uid uint64) (httpapi.AccountUser, error) {
	u, err := s.store.GetUserByID(ctx, uid)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return httpapi.AccountUser{}, httpapi.ErrAccountNotFound
		}
		return httpapi.AccountUser{}, err
	}
	return httpapi.AccountUser{
		UID:       u.UID,
		Name:      u.Name,
		Coins:     u.Coins,
		CreatedAt: u.CreatedAt,
	}, nil
}

// Matches 历史战绩（按完成时间倒序）。
func (s *Service) Matches(ctx context.Context, uid uint64) ([]httpapi.MatchEntry, error) {
	rows, err := s.store.ListMatchesByUID(ctx, uid)
	if err != nil {
		return nil, err
	}
	out := make([]httpapi.MatchEntry, 0, len(rows))
	for _, r := range rows {
		out = append(out, httpapi.MatchEntry{
			MatchID:     r.MatchID,
			Outcome:     r.Outcome,
			DurationSec: r.DurationSec,
			Seed:        r.Seed,
			CharacterID: r.CharacterID,
			WeaponID:    r.WeaponID,
			Kills:       r.Kills,
			DamageDealt: r.DamageDealt,
			DamageTaken: r.DamageTaken,
			Alive:       r.Alive,
			FinishedAt:  r.FinishedAt,
		})
	}
	return out, nil
}

// Profile 玩家档案（基本信息 + 蓝币 + 持有角色列表，默认角色 1 兜底存在）。
func (s *Service) Profile(ctx context.Context, uid uint64) (httpapi.UserProfile, error) {
	u, err := s.store.GetUserByID(ctx, uid)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return httpapi.UserProfile{}, httpapi.ErrAccountNotFound
		}
		return httpapi.UserProfile{}, err
	}
	rows, err := s.store.ListCharacters(ctx, uid)
	if err != nil {
		return httpapi.UserProfile{}, err
	}
	ownedSet := make(map[uint32]bool, len(rows))
	chars := make([]httpapi.OwnedCharacter, 0, len(rows)+1)
	for _, r := range rows {
		ownedSet[r.CharacterID] = true
		chars = append(chars, httpapi.OwnedCharacter{
			CharacterID: r.CharacterID,
			Level:       r.Level,
			Exp:         r.Exp,
			AcquiredAt:  r.AcquiredAt,
		})
	}
	for _, initID := range world.InitiallyOwnedCharacterIDs() {
		if !ownedSet[initID] {
			_, _ = s.store.GrantCharacter(ctx, uid, initID)
			chars = append([]httpapi.OwnedCharacter{{
				CharacterID: initID,
				Level:       1,
				Exp:         0,
				AcquiredAt:  u.CreatedAt,
			}}, chars...)
		}
	}
	return httpapi.UserProfile{
		UID:        u.UID,
		Name:       u.Name,
		Coins:      u.Coins,
		Characters: chars,
	}, nil
}

// UnlockCharacter 校验配置并在 MySQL 事务内原子扣减蓝币解锁角色。
func (s *Service) UnlockCharacter(ctx context.Context, uid uint64, characterID uint32) (httpapi.UnlockCharacterResponse, error) {
	cfg, ok := world.GetCharacterConfig(characterID)
	if !ok {
		return httpapi.UnlockCharacterResponse{}, httpapi.ErrInvalidCharacter
	}
	coins, row, err := s.store.UnlockCharacter(ctx, uid, characterID, cfg.UnlockCost)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			return httpapi.UnlockCharacterResponse{}, httpapi.ErrAccountNotFound
		case errors.Is(err, store.ErrAlreadyOwned):
			return httpapi.UnlockCharacterResponse{}, httpapi.ErrAlreadyOwned
		case errors.Is(err, store.ErrInsufficientCoins):
			return httpapi.UnlockCharacterResponse{}, httpapi.ErrInsufficientCoins
		default:
			return httpapi.UnlockCharacterResponse{}, err
		}
	}
	s.invalidateCharacterCache(uid)
	return httpapi.UnlockCharacterResponse{
		Coins: coins,
		Character: httpapi.OwnedCharacter{
			CharacterID: row.CharacterID,
			Level:       row.Level,
			Exp:         row.Exp,
			AcquiredAt:  row.AcquiredAt,
		},
	}, nil
}

// UpgradeCharacter 校验配置并在 MySQL 事务内原子扣减蓝币升级角色。
func (s *Service) UpgradeCharacter(ctx context.Context, uid uint64, characterID uint32) (httpapi.UpgradeCharacterResponse, error) {
	if !world.IsValidCharacterID(characterID) {
		return httpapi.UpgradeCharacterResponse{}, httpapi.ErrInvalidCharacter
	}
	coins, newLevel, err := s.store.UpgradeCharacter(ctx, uid, characterID, world.MaxCharacterLevel, world.CharacterUpgradeCost)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			if _, uErr := s.store.GetUserByID(ctx, uid); errors.Is(uErr, store.ErrNotFound) {
				return httpapi.UpgradeCharacterResponse{}, httpapi.ErrAccountNotFound
			}
			return httpapi.UpgradeCharacterResponse{}, httpapi.ErrCharacterNotOwned
		case errors.Is(err, store.ErrMaxLevel):
			return httpapi.UpgradeCharacterResponse{}, httpapi.ErrMaxCharacterLevel
		case errors.Is(err, store.ErrInsufficientCoins):
			return httpapi.UpgradeCharacterResponse{}, httpapi.ErrInsufficientCoins
		default:
			return httpapi.UpgradeCharacterResponse{}, err
		}
	}
	s.invalidateCharacterCache(uid)
	return httpapi.UpgradeCharacterResponse{
		Coins:       coins,
		CharacterID: characterID,
		Level:       newLevel,
	}, nil
}

// SpeedrunLeaderboard 最快通关榜。
func (s *Service) SpeedrunLeaderboard(ctx context.Context, limit int) ([]httpapi.SpeedrunLeaderboardEntry, error) {
	rows, err := s.store.GetSpeedrunLeaderboard(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := make([]httpapi.SpeedrunLeaderboardEntry, 0, len(rows))
	for i, r := range rows {
		out = append(out, httpapi.SpeedrunLeaderboardEntry{
			Rank:        i + 1,
			MatchID:     r.MatchID,
			DurationSec: r.DurationSec,
			Seed:        r.Seed,
			Players:     r.Players,
			FinishedAt:  r.FinishedAt,
		})
	}
	return out, nil
}

// KillsLeaderboard 总击杀榜。
func (s *Service) KillsLeaderboard(ctx context.Context, limit int) ([]httpapi.KillsLeaderboardEntry, error) {
	rows, err := s.store.GetKillsLeaderboard(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := make([]httpapi.KillsLeaderboardEntry, 0, len(rows))
	for i, r := range rows {
		out = append(out, httpapi.KillsLeaderboardEntry{
			Rank:       i + 1,
			UID:        r.UID,
			Name:       r.Name,
			TotalKills: r.TotalKills,
			Matches:    r.Matches,
		})
	}
	return out, nil
}

// GetCharacterLevel 实现 lobby.CharacterChecker：查询玩家是否持有指定角色及其当前等级。
// 使用按 uid 的轻量 TTL 内存缓存降低 KCP gate goroutine 同步查 MySQL 的频率；
// UnlockCharacter / UpgradeCharacter 写库成功后主动失效对应 uid 缓存。
func (s *Service) GetCharacterLevel(ctx context.Context, uid uint64, characterID uint32) (uint32, bool, error) {
	now := s.currentTime()
	if s.charCacheTTL > 0 {
		s.charCacheMu.RLock()
		if byChar, ok := s.charCache[uid]; ok {
			if item, hit := byChar[characterID]; hit && now.Before(item.expiresAt) {
				s.charCacheMu.RUnlock()
				return item.level, item.owned, nil
			}
		}
		s.charCacheMu.RUnlock()
	}

	row, err := s.fetchCharacter(ctx, uid, characterID)
	var level uint32
	var owned bool
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			return 0, false, err
		}
		if cfg, ok := world.GetCharacterConfig(characterID); ok && cfg.InitiallyOwned {
			level, owned = 1, true
		}
	} else {
		level, owned = row.Level, true
	}

	if s.charCacheTTL > 0 {
		s.charCacheMu.Lock()
		if s.charCache == nil {
			s.charCache = make(map[uint64]map[uint32]charCacheItem)
		}
		byChar := s.charCache[uid]
		if byChar == nil {
			byChar = make(map[uint32]charCacheItem, 4)
			s.charCache[uid] = byChar
		}
		byChar[characterID] = charCacheItem{
			level:     level,
			owned:     owned,
			expiresAt: now.Add(s.charCacheTTL),
		}
		s.charCacheMu.Unlock()
	}
	return level, owned, nil
}

// InvalidateCharacterCache 主动失效指定玩家的角色等级内存缓存（供管理后台修改角色等级后立即调用）。
func (s *Service) InvalidateCharacterCache(uid uint64) {
	s.charCacheMu.Lock()
	delete(s.charCache, uid)
	s.charCacheMu.Unlock()
}

func (s *Service) invalidateCharacterCache(uid uint64) {
	s.InvalidateCharacterCache(uid)
}

func (s *Service) currentTime() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *Service) fetchCharacter(ctx context.Context, uid uint64, characterID uint32) (store.CharacterRow, error) {
	if s.getCharFunc != nil {
		return s.getCharFunc(ctx, uid, characterID)
	}
	return s.store.GetCharacter(ctx, uid, characterID)
}

func (s *Service) fetchUserByName(ctx context.Context, name string) (store.User, string, error) {
	if s.getUserByNameFunc != nil {
		return s.getUserByNameFunc(ctx, name)
	}
	return s.store.GetUserByName(ctx, name)
}

func (s *Service) clearBan(ctx context.Context, uid uint64) error {
	if s.clearBanFunc != nil {
		return s.clearBanFunc(ctx, uid)
	}
	return s.store.ClearBan(ctx, uid)
}

func (s *Service) updateLastLogin(ctx context.Context, uid uint64, at time.Time) error {
	if s.updateLastLoginFunc != nil {
		return s.updateLastLoginFunc(ctx, uid, at)
	}
	return s.store.UpdateLastLogin(ctx, uid, at)
}
