package auth

import (
	"testing"
	"time"
)

func TestTokenCreateLookup(t *testing.T) {
	s := NewTokenStore(time.Hour)
	tok := s.Create(42, "alice")

	uid, name, ok := s.Lookup(tok)
	if !ok || uid != 42 || name != "alice" {
		t.Fatalf("lookup = %d %q %v", uid, name, ok)
	}

	// 未知令牌
	if _, _, ok := s.Lookup("no-such-token"); ok {
		t.Fatal("unknown token should not lookup")
	}
}

func TestTokenExpiry(t *testing.T) {
	s := NewTokenStore(10 * time.Millisecond)
	tok := s.Create(1, "bob")

	time.Sleep(20 * time.Millisecond)
	if _, _, ok := s.Lookup(tok); ok {
		t.Fatal("expired token should not lookup")
	}
	if s.Len() != 0 {
		t.Fatalf("len = %d, expired entry should be purged", s.Len())
	}
}

func TestTokenUniqueness(t *testing.T) {
	s := NewTokenStore(time.Hour)
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		tok := s.Create(uint64(i), "u")
		if seen[tok] {
			t.Fatal("duplicate token")
		}
		seen[tok] = true
	}
	if s.Len() != 100 {
		t.Fatalf("len = %d, want 100", s.Len())
	}
}

func TestTokenRevokeByUID(t *testing.T) {
	s := NewTokenStore(time.Hour)
	t1 := s.Create(100, "alice")
	t2 := s.Create(100, "alice")
	tOther := s.Create(200, "bob")

	if n := s.RevokeByUID(999); n != 0 {
		t.Fatalf("revoke unknown uid = %d, want 0", n)
	}
	if n := s.RevokeByUID(100); n != 2 {
		t.Fatalf("revoke uid 100 = %d, want 2", n)
	}
	if _, _, ok := s.Lookup(t1); ok {
		t.Fatal("t1 should be revoked")
	}
	if _, _, ok := s.Lookup(t2); ok {
		t.Fatal("t2 should be revoked")
	}
	if uid, name, ok := s.Lookup(tOther); !ok || uid != 200 || name != "bob" {
		t.Fatalf("other user token affected: %d %q %v", uid, name, ok)
	}
	if s.Len() != 1 {
		t.Fatalf("len = %d, want 1", s.Len())
	}
}

func TestPasswordHashVerify(t *testing.T) {
	h, err := HashPassword("s3cret-密码")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if h == "s3cret-密码" || len(h) < 50 {
		t.Fatal("hash should be salted and long")
	}
	if !VerifyPassword(h, "s3cret-密码") {
		t.Fatal("correct password should verify")
	}
	if VerifyPassword(h, "wrong") {
		t.Fatal("wrong password should not verify")
	}

	// 同一密码两次哈希结果不同（盐随机）
	h2, _ := HashPassword("s3cret-密码")
	if h == h2 {
		t.Fatal("hashes should differ across salts")
	}
}
