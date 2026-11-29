package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

type fakeMeta struct {
	profile     UserProfile
	profileErr  error
	unlockResp  UnlockCharacterResponse
	unlockErr   error
	upgradeResp UpgradeCharacterResponse
	upgradeErr  error
	speedrun    []SpeedrunLeaderboardEntry
	kills       []KillsLeaderboardEntry
}

func (f *fakeMeta) Profile(_ context.Context, _ uint64) (UserProfile, error) {
	return f.profile, f.profileErr
}
func (f *fakeMeta) UnlockCharacter(_ context.Context, _ uint64, _ uint32) (UnlockCharacterResponse, error) {
	return f.unlockResp, f.unlockErr
}
func (f *fakeMeta) UpgradeCharacter(_ context.Context, _ uint64, _ uint32) (UpgradeCharacterResponse, error) {
	return f.upgradeResp, f.upgradeErr
}
func (f *fakeMeta) SpeedrunLeaderboard(_ context.Context, _ int) ([]SpeedrunLeaderboardEntry, error) {
	return f.speedrun, nil
}
func (f *fakeMeta) KillsLeaderboard(_ context.Context, _ int) ([]KillsLeaderboardEntry, error) {
	return f.kills, nil
}

func TestCatalogEndpoint(t *testing.T) {
	srv := NewServer(nil, nil, nil)
	rec := getJSON(t, srv.Handler(), "/api/v1/catalog", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body)
	}
	var body struct {
		MaxCharacterLevel uint32 `json:"max_character_level"`
		Characters        []any  `json:"characters"`
		Weapons           []any  `json:"weapons"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body.MaxCharacterLevel != 10 || len(body.Characters) != 4 || len(body.Weapons) != 7 {
		t.Fatalf("unexpected catalog: %+v", body)
	}
}

func TestProfileUnlockUpgradeAuthAndErrors(t *testing.T) {
	meta := &fakeMeta{
		profile: UserProfile{
			UID:   7,
			Name:  "alice",
			Coins: 200,
			Characters: []OwnedCharacter{
				{CharacterID: 1, Level: 2, AcquiredAt: time.Unix(1700000000, 0).UTC()},
			},
		},
		unlockResp: UnlockCharacterResponse{
			Coins:     100,
			Character: OwnedCharacter{CharacterID: 2, Level: 1},
		},
		upgradeResp: UpgradeCharacterResponse{
			Coins:       50,
			CharacterID: 1,
			Level:       3,
		},
	}
	srv := NewServer(nil, &fakeAccounts{}, fakeTokens{ok: true})
	srv.SetMeta(meta)
	h := srv.Handler()
	authHdr := map[string]string{"Authorization": "Bearer tok"}

	// 未鉴权 -> 401
	if rec := getJSON(t, h, "/api/v1/users/7/profile", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth profile code = %d, want 401", rec.Code)
	}
	// 跨账号访问 -> 403
	if rec := getJSON(t, h, "/api/v1/users/8/profile", authHdr); rec.Code != http.StatusForbidden {
		t.Fatalf("other uid profile code = %d, want 403", rec.Code)
	}
	// 本人查询 -> 200
	if rec := getJSON(t, h, "/api/v1/users/7/profile", authHdr); rec.Code != http.StatusOK {
		t.Fatalf("self profile code = %d body=%s", rec.Code, rec.Body)
	}

	// 解锁成功 -> 200
	if rec := postJSON(t, h, "/api/v1/users/7/characters/unlock", `{"character_id":2}`, authHdr); rec.Code != http.StatusOK {
		t.Fatalf("unlock code = %d body=%s", rec.Code, rec.Body)
	}
	// 余额不足 -> 409
	meta.unlockErr = ErrInsufficientCoins
	if rec := postJSON(t, h, "/api/v1/users/7/characters/unlock", `{"character_id":3}`, authHdr); rec.Code != http.StatusConflict {
		t.Fatalf("unlock insufficient code = %d, want 409", rec.Code)
	}
	// 升级未持有角色 -> 404
	meta.upgradeErr = ErrCharacterNotOwned
	if rec := postJSON(t, h, "/api/v1/users/7/characters/upgrade", `{"character_id":4}`, authHdr); rec.Code != http.StatusNotFound {
		t.Fatalf("upgrade not owned code = %d, want 404", rec.Code)
	}
	// 升级成功 -> 200
	meta.upgradeErr = nil
	if rec := postJSON(t, h, "/api/v1/users/7/characters/upgrade", `{"character_id":1}`, authHdr); rec.Code != http.StatusOK {
		t.Fatalf("upgrade ok code = %d body=%s", rec.Code, rec.Body)
	}
}

func TestLeaderboardEndpoint(t *testing.T) {
	meta := &fakeMeta{
		speedrun: []SpeedrunLeaderboardEntry{
			{Rank: 1, MatchID: 99, DurationSec: 42, Seed: 7, Players: []string{"alice"}},
		},
		kills: []KillsLeaderboardEntry{
			{Rank: 1, UID: 7, Name: "alice", TotalKills: 50, Matches: 3},
		},
	}
	srv := NewServer(nil, nil, nil)
	srv.SetMeta(meta)
	h := srv.Handler()

	if rec := getJSON(t, h, "/api/v1/leaderboard?type=speedrun&limit=10", nil); rec.Code != http.StatusOK {
		t.Fatalf("speedrun code = %d body=%s", rec.Code, rec.Body)
	}
	if rec := getJSON(t, h, "/api/v1/leaderboard?type=kills&limit=10", nil); rec.Code != http.StatusOK {
		t.Fatalf("kills code = %d body=%s", rec.Code, rec.Body)
	}
	if rec := getJSON(t, h, "/api/v1/leaderboard?type=unknown", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid type code = %d, want 400", rec.Code)
	}
}
