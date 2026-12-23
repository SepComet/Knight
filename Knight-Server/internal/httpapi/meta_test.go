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
	if got := rec.Header().Get("ETag"); got != `"v1"` {
		t.Fatalf("ETag = %q, want %q", got, `"v1"`)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("Cache-Control = %q, want no-cache", got)
	}
	var body struct {
		ConfigVersion     uint64               `json:"config_version"`
		RuntimeParams     CatalogRuntimeParams `json:"runtime_params"`
		MaxCharacterLevel uint32               `json:"max_character_level"`
		UpgradeCosts      []uint64             `json:"upgrade_costs"`
		Lv2HPBonus        int32                `json:"lv2_hp_bonus"`
		Lv3ShieldBonus    int32                `json:"lv3_shield_bonus"`
		Lv4EnergyBonus    int32                `json:"lv4_energy_bonus"`
		Lv5SkillCDScale   float32              `json:"lv5_skill_cooldown_scale"`
		Lv7DamageBonus    float64              `json:"lv7_damage_bonus"`
		Lv7CritBonus      float32              `json:"lv7_crit_bonus"`
		Characters        []any                `json:"characters"`
		Weapons           []any                `json:"weapons"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body.ConfigVersion != 1 || body.RuntimeParams.MinPlayers != 2 || body.RuntimeParams.CoinMultiplier != 1.0 {
		t.Fatalf("unexpected default runtime catalog fields: version=%d runtime=%+v", body.ConfigVersion, body.RuntimeParams)
	}
	if body.MaxCharacterLevel != 7 || len(body.Characters) != 6 || len(body.Weapons) != 14 {
		t.Fatalf("unexpected catalog: %+v", body)
	}
	wantCosts := []uint64{50, 100, 150, 250, 400, 600}
	if len(body.UpgradeCosts) != len(wantCosts) {
		t.Fatalf("upgrade_costs len = %d, want %d", len(body.UpgradeCosts), len(wantCosts))
	}
	for i, w := range wantCosts {
		if body.UpgradeCosts[i] != w {
			t.Fatalf("upgrade_costs[%d] = %d, want %d", i, body.UpgradeCosts[i], w)
		}
	}
	if body.Lv2HPBonus != 15 || body.Lv3ShieldBonus != 15 || body.Lv4EnergyBonus != 40 ||
		body.Lv5SkillCDScale != 0.8 || body.Lv7DamageBonus != 0.1 || body.Lv7CritBonus != 0.05 {
		t.Fatalf("unexpected progression bonuses in catalog: %+v", body)
	}
}

func TestCatalogRuntimeProviderAndETag304(t *testing.T) {
	version := uint64(5)
	minPlayers := 1
	coinMultiplier := 1.75

	srv := NewServer(nil, nil, nil)
	srv.SetCatalogRuntimeProvider(func() (uint64, int, float64) {
		return version, minPlayers, coinMultiplier
	})
	h := srv.Handler()

	// 首次请求（无 If-None-Match）-> 200 + ETag "v5"
	rec := getJSON(t, h, "/api/v1/catalog", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("initial status = %d body=%s", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("ETag"); got != `"v5"` {
		t.Fatalf("ETag = %q, want %q", got, `"v5"`)
	}
	var body struct {
		ConfigVersion uint64               `json:"config_version"`
		RuntimeParams CatalogRuntimeParams `json:"runtime_params"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body.ConfigVersion != 5 || body.RuntimeParams.MinPlayers != 1 || body.RuntimeParams.CoinMultiplier != 1.75 {
		t.Fatalf("unexpected catalog body: %+v", body)
	}

	// 命中 If-None-Match（强/弱/多值/通配）-> 304 Not Modified 且无响应体
	for _, hdr := range []string{`"v5"`, `W/"v5"`, `"v3", "v5"`, `*`} {
		rec304 := getJSON(t, h, "/api/v1/catalog", map[string]string{"If-None-Match": hdr})
		if rec304.Code != http.StatusNotModified {
			t.Fatalf("If-None-Match=%s status = %d, want 304", hdr, rec304.Code)
		}
		if got := rec304.Header().Get("ETag"); got != `"v5"` {
			t.Fatalf("If-None-Match=%s ETag = %q, want %q", hdr, got, `"v5"`)
		}
		if rec304.Body.Len() != 0 {
			t.Fatalf("If-None-Match=%s body len = %d, want 0", hdr, rec304.Body.Len())
		}
	}

	// 不匹配旧版本 -> 200
	recStale := getJSON(t, h, "/api/v1/catalog", map[string]string{"If-None-Match": `"v4"`})
	if recStale.Code != http.StatusOK {
		t.Fatalf("stale If-None-Match status = %d, want 200", recStale.Code)
	}

	// 服务端热更版本升级到 v6 -> 旧 "v5" 重新返回 200 + "v6"，新 "v6" 返回 304
	version = 6
	minPlayers = 3
	coinMultiplier = 2.5
	recBumped := getJSON(t, h, "/api/v1/catalog", map[string]string{"If-None-Match": `"v5"`})
	if recBumped.Code != http.StatusOK {
		t.Fatalf("bumped status = %d, want 200", recBumped.Code)
	}
	if got := recBumped.Header().Get("ETag"); got != `"v6"` {
		t.Fatalf("bumped ETag = %q, want %q", got, `"v6"`)
	}
	if err := json.Unmarshal(recBumped.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal bumped: %v", err)
	}
	if body.ConfigVersion != 6 || body.RuntimeParams.MinPlayers != 3 || body.RuntimeParams.CoinMultiplier != 2.5 {
		t.Fatalf("unexpected bumped body: %+v", body)
	}

	recBumped304 := getJSON(t, h, "/api/v1/catalog", map[string]string{"If-None-Match": `"v6"`})
	if recBumped304.Code != http.StatusNotModified {
		t.Fatalf("bumped 304 status = %d, want 304", recBumped304.Code)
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
