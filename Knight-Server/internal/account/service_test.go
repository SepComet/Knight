package account

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"knight-server/internal/auth"
	"knight-server/internal/snowflake"
	"knight-server/internal/store"
	"knight-server/internal/world"
)

func TestGetCharacterLevelCacheHitTTLExpiryAndInvalidation(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	var nowMu sync.Mutex
	var calls atomic.Int32
	var level atomic.Uint32
	level.Store(2)
	var injectErr atomic.Bool

	svc := NewService(nil, nil, nil)
	svc.now = func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	}
	svc.getCharFunc = func(_ context.Context, uid uint64, characterID uint32) (store.CharacterRow, error) {
		calls.Add(1)
		if injectErr.Load() {
			return store.CharacterRow{}, errors.New("db timeout")
		}
		if characterID == 3 {
			return store.CharacterRow{}, store.ErrNotFound
		}
		return store.CharacterRow{CharacterID: characterID, Level: level.Load()}, nil
	}

	ctx := context.Background()

	// 1. 首次查询穿透到 store 并写入缓存
	lv, owned, err := svc.GetCharacterLevel(ctx, 1001, 2)
	if err != nil || !owned || lv != 2 {
		t.Fatalf("first call = (%d, %v, %v), want (2, true, nil)", lv, owned, err)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected 1 store call, got %d", calls.Load())
	}

	// 2. TTL 内（29s）命中缓存，不再回源
	level.Store(5)
	nowMu.Lock()
	now = now.Add(29 * time.Second)
	nowMu.Unlock()
	lv, owned, err = svc.GetCharacterLevel(ctx, 1001, 2)
	if err != nil || !owned || lv != 2 {
		t.Fatalf("cached call = (%d, %v, %v), want (2, true, nil)", lv, owned, err)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected cache hit with 1 store call, got %d", calls.Load())
	}

	// 3. TTL 过期（>=30s）后重新回源并刷新缓存
	nowMu.Lock()
	now = now.Add(2 * time.Second)
	nowMu.Unlock()
	lv, owned, err = svc.GetCharacterLevel(ctx, 1001, 2)
	if err != nil || !owned || lv != 5 {
		t.Fatalf("post-expiry call = (%d, %v, %v), want (5, true, nil)", lv, owned, err)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected 2 store calls after TTL expiry, got %d", calls.Load())
	}

	// 4. 主动失效 uid 缓存后立即回源（导出方法 InvalidateCharacterCache）
	level.Store(6)
	svc.InvalidateCharacterCache(1001)
	lv, owned, err = svc.GetCharacterLevel(ctx, 1001, 2)
	if err != nil || !owned || lv != 6 {
		t.Fatalf("post-invalidate call = (%d, %v, %v), want (6, true, nil)", lv, owned, err)
	}
	if calls.Load() != 3 {
		t.Fatalf("expected 3 store calls after invalidation, got %d", calls.Load())
	}

	// 5. 未持有角色也缓存，且数据库瞬时错误不写入缓存
	lv, owned, err = svc.GetCharacterLevel(ctx, 1001, 3)
	if err != nil || owned || lv != 0 {
		t.Fatalf("unowned call = (%d, %v, %v), want (0, false, nil)", lv, owned, err)
	}
	if calls.Load() != 4 {
		t.Fatalf("expected 4 store calls, got %d", calls.Load())
	}
	_, owned, err = svc.GetCharacterLevel(ctx, 1001, 3)
	if err != nil || owned || calls.Load() != 4 {
		t.Fatalf("expected unowned cache hit, owned=%v err=%v calls=%d", owned, err, calls.Load())
	}

	injectErr.Store(true)
	if _, _, err := svc.GetCharacterLevel(ctx, 2002, 2); err == nil {
		t.Fatal("expected injected error")
	}
	injectErr.Store(false)
	lv, owned, err = svc.GetCharacterLevel(ctx, 2002, 2)
	if err != nil || !owned || lv != 6 {
		t.Fatalf("expected fresh fetch after transient error, got (%d, %v, %v)", lv, owned, err)
	}

	// 6. 并发读写与失效在 -race 下无竞态
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_, _, _ = svc.GetCharacterLevel(ctx, 1001, 2)
				if j%5 == 0 {
					svc.invalidateCharacterCache(1001)
				}
			}
		}(i)
	}
	wg.Wait()
}

func TestAccountCharacterCacheInvalidatedOnUnlockAndUpgrade(t *testing.T) {
	dsn := os.Getenv("KNIGHT_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("KNIGHT_TEST_MYSQL_DSN not set; skip mysql integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	st, err := store.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	node, err := snowflake.NewNode(3)
	if err != nil {
		t.Fatalf("snowflake: %v", err)
	}
	svc := NewService(st, auth.NewTokenStore(time.Hour), node)

	name := fmt.Sprintf("cache_u_%d", time.Now().UnixNano())
	uid, err := svc.Register(ctx, name, "secret123")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := st.AddCoins(ctx, uid, 500); err != nil {
		t.Fatalf("add coins: %v", err)
	}

	// 先查询未持有的角色 2，写入 (0, false) 缓存
	lv, owned, err := svc.GetCharacterLevel(ctx, uid, world.CharacterConfigRanger)
	if err != nil || owned || lv != 0 {
		t.Fatalf("before unlock = (%d, %v, %v), want (0, false, nil)", lv, owned, err)
	}

	// 解锁角色 2 必须主动失效对应 uid 缓存
	if _, err := svc.UnlockCharacter(ctx, uid, world.CharacterConfigRanger); err != nil {
		t.Fatalf("unlock ranger: %v", err)
	}
	lv, owned, err = svc.GetCharacterLevel(ctx, uid, world.CharacterConfigRanger)
	if err != nil || !owned || lv != 1 {
		t.Fatalf("after unlock = (%d, %v, %v), want (1, true, nil)", lv, owned, err)
	}

	// 升级角色 2 必须主动失效对应 uid 缓存
	if _, err := svc.UpgradeCharacter(ctx, uid, world.CharacterConfigRanger); err != nil {
		t.Fatalf("upgrade ranger: %v", err)
	}
	lv, owned, err = svc.GetCharacterLevel(ctx, uid, world.CharacterConfigRanger)
	if err != nil || !owned || lv != 2 {
		t.Fatalf("after upgrade = (%d, %v, %v), want (2, true, nil)", lv, owned, err)
	}
}

func TestLoginBanCheckAutoUnbanAndLastLogin(t *testing.T) {
	hash, err := auth.HashPassword("pw123")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	future := now.Add(time.Hour)
	past := now.Add(-time.Minute)

	var currentUser store.User
	var clearedUID uint64
	var lastLoginUID uint64
	var lastLoginAt time.Time

	tokens := auth.NewTokenStore(time.Hour)
	svc := NewService(nil, tokens, nil)
	svc.now = func() time.Time { return now }
	svc.getUserByNameFunc = func(_ context.Context, _ string) (store.User, string, error) {
		return currentUser, hash, nil
	}
	svc.clearBanFunc = func(_ context.Context, uid uint64) error {
		clearedUID = uid
		return nil
	}
	svc.updateLastLoginFunc = func(_ context.Context, uid uint64, at time.Time) error {
		lastLoginUID = uid
		lastLoginAt = at
		return nil
	}

	ctx := context.Background()

	// 1. 永久封禁拒绝登录
	currentUser = store.User{UID: 10, Name: "alice", Status: store.UserStatusBanned, BanReason: "permanent ban"}
	if _, _, _, err := svc.Login(ctx, "alice", "pw123"); !errors.Is(err, ErrAccountBanned) {
		t.Fatalf("permanent ban err = %v, want ErrAccountBanned", err)
	} else {
		var be *BannedError
		if !errors.As(err, &be) || be.BanReason != "permanent ban" || be.BannedUntil != nil {
			t.Fatalf("unexpected BannedError: %+v", be)
		}
	}

	// 2. 限时封禁未到期拒绝登录
	currentUser = store.User{UID: 10, Name: "alice", Status: store.UserStatusBanned, BanReason: "temp ban", BannedUntil: &future}
	if _, _, _, err := svc.Login(ctx, "alice", "pw123"); !errors.Is(err, ErrAccountBanned) {
		t.Fatalf("active timed ban err = %v, want ErrAccountBanned", err)
	} else {
		var be *BannedError
		if !errors.As(err, &be) || be.BannedUntil == nil || !be.BannedUntil.Equal(future) {
			t.Fatalf("unexpected timed BannedError: %+v", be)
		}
	}

	// 3. 限时封禁已到期：自动解封并允许登录，同时更新 last_login_at
	currentUser = store.User{UID: 10, Name: "alice", Status: store.UserStatusBanned, BanReason: "expired", BannedUntil: &past}
	uid, name, tok, err := svc.Login(ctx, "alice", "pw123")
	if err != nil || uid != 10 || name != "alice" || tok == "" {
		t.Fatalf("expired ban login = (%d, %q, %q, %v)", uid, name, tok, err)
	}
	if clearedUID != 10 {
		t.Fatalf("expected auto ClearBan(10), got %d", clearedUID)
	}
	if lastLoginUID != 10 || !lastLoginAt.Equal(now) {
		t.Fatalf("expected UpdateLastLogin(10, %v), got (%d, %v)", now, lastLoginUID, lastLoginAt)
	}
}
