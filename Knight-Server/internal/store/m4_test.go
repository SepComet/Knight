package store

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestM4MetaProgressionAndLeaderboards 验证 M4 MySQL 事务养成（并发防超扣）、结算发蓝币与排行榜查询。
// 设置 KNIGHT_TEST_MYSQL_DSN 后执行。
func TestM4MetaProgressionAndLeaderboards(t *testing.T) {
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

	uid1, name1 := newTestUser(ctx, t, st)
	time.Sleep(time.Millisecond)
	uid2, name2 := newTestUser(ctx, t, st)

	// 1. 注册自动拥有默认角色 1
	row1, err := st.GetCharacter(ctx, uid1, 1)
	if err != nil || row1.Level != 1 {
		t.Fatalf("expected default char 1 lv1, got %+v err=%v", row1, err)
	}

	// 2. 结算写库原子发蓝币（同事务 UPDATE users.coins）
	matchID1 := uint64(time.Now().UnixNano())
	if err := st.InsertMatchWithSeed(ctx, matchID1, 1, 45, 777, []MatchPlayerRow{
		{UID: uid1, CharacterID: 1, WeaponID: 1, Kills: 10, DamageDealt: 500, DamageTaken: 20, Alive: true, CoinsEarned: 130},
		{UID: uid2, CharacterID: 1, WeaponID: 2, Kills: 4, DamageDealt: 200, DamageTaken: 40, Alive: true, CoinsEarned: 100},
	}); err != nil {
		t.Fatalf("insert match 1: %v", err)
	}
	u1, err := st.GetUserByID(ctx, uid1)
	if err != nil || u1.Coins != 130 {
		t.Fatalf("u1 coins = %d, want 130 (err=%v)", u1.Coins, err)
	}

	// 3. 并发解锁测试：u1 仅有 130 蓝币，同时并发解锁角色 2(100) 与角色 3(100)，最多只能成功 1 个，绝不超扣
	var okCount atomic.Int32
	var wg sync.WaitGroup
	for _, cid := range []uint32{2, 3} {
		wg.Add(1)
		go func(charID uint32) {
			defer wg.Done()
			if _, _, err := st.UnlockCharacter(ctx, uid1, charID, 100); err == nil {
				okCount.Add(1)
			}
		}(cid)
	}
	wg.Wait()
	if okCount.Load() != 1 {
		t.Fatalf("concurrent unlock succeeded %d times, want exactly 1", okCount.Load())
	}
	u1After, _ := st.GetUserByID(ctx, uid1)
	if u1After.Coins != 30 {
		t.Fatalf("u1 coins after concurrent unlock = %d, want 30", u1After.Coins)
	}

	// 4. 升级角色事务（先加币，再升级 Lv1->Lv2 扣 50，再尝试余额不足）
	if err := st.AddCoins(ctx, uid1, 40); err != nil { // 30 + 40 = 70
		t.Fatalf("add coins: %v", err)
	}
	coinsLeft, newLv, err := st.UpgradeCharacter(ctx, uid1, 1, 10, func(lv uint32) uint64 { return uint64(lv) * 50 })
	if err != nil || coinsLeft != 20 || newLv != 2 {
		t.Fatalf("upgrade lv1->2 failed: coins=%d lv=%d err=%v", coinsLeft, newLv, err)
	}
	if _, _, err := st.UpgradeCharacter(ctx, uid1, 1, 10, func(lv uint32) uint64 { return uint64(lv) * 50 }); !errors.Is(err, ErrInsufficientCoins) {
		t.Fatalf("expected ErrInsufficientCoins, got %v", err)
	}

	// 5. 排行榜查询（speedrun + kills）
	sr, err := st.GetSpeedrunLeaderboard(ctx, 20)
	if err != nil || len(sr) == 0 {
		t.Fatalf("speedrun leaderboard err=%v len=%d", err, len(sr))
	}
	foundMatch := false
	for _, e := range sr {
		if e.MatchID == matchID1 && len(e.Players) == 2 {
			foundMatch = true
		}
	}
	if !foundMatch {
		t.Fatalf("expected match %d (%s, %s) in speedrun leaderboard: %+v", matchID1, name1, name2, sr)
	}

	kl, err := st.GetKillsLeaderboard(ctx, 20)
	if err != nil || len(kl) == 0 {
		t.Fatalf("kills leaderboard err=%v len=%d", err, len(kl))
	}
}

// TestM4ConcurrentUnlockAndUpgradeNoOverdraft 压测 MySQL 事务并发防超扣：
// 余额刚好够 1 次解锁/升级时，8 个并发 goroutine 同时请求，恰好 1 次成功、7 次失败且最终 coins == 0。
func TestM4ConcurrentUnlockAndUpgradeNoOverdraft(t *testing.T) {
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

	const workers = 8

	t.Run("ConcurrentUnlock8Goroutines", func(t *testing.T) {
		uid, _ := newTestUser(ctx, t, st)
		if err := st.AddCoins(ctx, uid, 100); err != nil {
			t.Fatalf("add coins: %v", err)
		}

		start := make(chan struct{})
		var okCount, failCount, otherErrCount atomic.Int32
		var wg sync.WaitGroup
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				<-start
				// 使用不同 characterID 确保唯一约束不会掩盖扣币并发竞争
				_, _, err := st.UnlockCharacter(ctx, uid, uint32(10+idx), 100)
				if err == nil {
					okCount.Add(1)
				} else if errors.Is(err, ErrInsufficientCoins) {
					failCount.Add(1)
				} else {
					otherErrCount.Add(1)
					t.Errorf("worker %d unexpected unlock err: %v", idx, err)
				}
			}(i)
		}
		close(start)
		wg.Wait()

		if okCount.Load() != 1 || failCount.Load() != workers-1 || otherErrCount.Load() != 0 {
			t.Fatalf("concurrent unlock: ok=%d insufficient=%d other=%d, want ok=1 insufficient=%d other=0",
				okCount.Load(), failCount.Load(), otherErrCount.Load(), workers-1)
		}
		u, err := st.GetUserByID(ctx, uid)
		if err != nil {
			t.Fatalf("get user: %v", err)
		}
		if u.Coins != 0 {
			t.Fatalf("final coins = %d, want 0 (overdraft or missed deduction)", u.Coins)
		}
	})

	t.Run("ConcurrentUpgrade8Goroutines", func(t *testing.T) {
		uid, _ := newTestUser(ctx, t, st)
		// Lv1 -> Lv2 消耗 50 蓝币，刚好够 1 次升级
		if err := st.AddCoins(ctx, uid, 50); err != nil {
			t.Fatalf("add coins: %v", err)
		}

		start := make(chan struct{})
		var okCount, failCount, otherErrCount atomic.Int32
		var wg sync.WaitGroup
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				<-start
				_, _, err := st.UpgradeCharacter(ctx, uid, 1, 10, func(lv uint32) uint64 { return uint64(lv) * 50 })
				if err == nil {
					okCount.Add(1)
				} else if errors.Is(err, ErrInsufficientCoins) {
					failCount.Add(1)
				} else {
					otherErrCount.Add(1)
					t.Errorf("worker %d unexpected upgrade err: %v", idx, err)
				}
			}(i)
		}
		close(start)
		wg.Wait()

		if okCount.Load() != 1 || failCount.Load() != workers-1 || otherErrCount.Load() != 0 {
			t.Fatalf("concurrent upgrade: ok=%d insufficient=%d other=%d, want ok=1 insufficient=%d other=0",
				okCount.Load(), failCount.Load(), otherErrCount.Load(), workers-1)
		}
		u, err := st.GetUserByID(ctx, uid)
		if err != nil {
			t.Fatalf("get user: %v", err)
		}
		if u.Coins != 0 {
			t.Fatalf("final coins = %d, want 0", u.Coins)
		}
		ch, err := st.GetCharacter(ctx, uid, 1)
		if err != nil || ch.Level != 2 {
			t.Fatalf("final char 1 level = %d (err=%v), want 2", ch.Level, err)
		}
	})
}
