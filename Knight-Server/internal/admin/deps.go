// Package admin implements the internal game operations HTTP & SSE API
// mounted on the isolated admin port (:37782) for Knight M5-P0.
//
// All external dependencies (MySQL store, live runtime metrics, lobby/world
// room controllers, player session/token/cache hooks, NetEm, event bus, and
// runtime config appliers) are injected through minimal interfaces in this file
// so the package compiles and tests independently of concrete wiring in main.go.
package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"knight-server/internal/kcp2k"
)

// Domain sentinel errors mapped to HTTP status codes by admin handlers.
var (
	ErrNotFound          = errors.New("admin: not found")
	ErrInsufficientCoins = errors.New("admin: insufficient coins")
	ErrInvalidArgument   = errors.New("admin: invalid argument")
	ErrConflict          = errors.New("admin: conflict")
)

// ---------------------------------------------------------------- Dependencies

// Deps bundles all external dependencies for the admin HTTP/SSE server.
// Any optional dependency may be nil in tests or degraded environments;
// handlers degrade gracefully or return 503 where required.
type Deps struct {
	Store         Store
	Runtime       RuntimeSource
	Rooms         RoomController
	Players       PlayerSessionController
	NetEm         NetEmController
	Events        EventSubscriber
	RuntimeConfig RuntimeConfigApplier
	Spectator     SpectatorController
	SeedLab       SeedLabProvider
	ConfigCatalog ConfigCatalogController
	Telemetry     *TelemetryRingBuffer
	LoadTest      LoadTestController
}

// Store abstracts persistent MySQL operations needed by the admin subsystem.
type Store interface {
	Ping(ctx context.Context) error

	// Dashboard analytics
	GetDashboardOverview(ctx context.Context, days int) (DashboardOverviewData, error)
	GetBalanceStats(ctx context.Context) (BalanceStats, error)

	// Players & economy
	ListUsers(ctx context.Context, filter UserListFilter) ([]AdminUserItem, int64, error)
	GetUserDetail(ctx context.Context, uid uint64) (AdminUserDetail, error)
	AdjustCoinsTx(ctx context.Context, in AdjustCoinsInput) (uint64, error)
	SetCharacterTx(ctx context.Context, in SetCharacterInput) error
	SetBanTx(ctx context.Context, in SetBanInput) (BanResult, error)

	// Historical matches
	ListMatches(ctx context.Context, filter MatchListFilter) ([]MatchListItem, int64, error)
	GetMatchDetail(ctx context.Context, matchID uint64) (MatchDetailResponse, error)

	// Runtime config overrides
	ListRuntimeOverrides(ctx context.Context) ([]RuntimeOverrideRecord, error)
	UpsertRuntimeOverrideTx(ctx context.Context, in UpsertOverrideInput) (uint32, error)
	DeleteRuntimeOverrideTx(ctx context.Context, in DeleteOverrideInput) error

	// Audit logs
	InsertAuditLog(ctx context.Context, entry AuditLogInput) error
	ListAuditLogs(ctx context.Context, filter AuditLogFilter) ([]AuditLogItem, int64, error)
}

// RuntimeSource provides read-only snapshots of live server runtime telemetry.
type RuntimeSource interface {
	TickStats() TickStats
	OnlineSessions() []OnlineSessionInfo
}

// RoomController provides snapshots and force-close hooks for lobby & battle rooms.
type RoomController interface {
	WaitingRooms() []WaitingRoomSummary
	RunningRooms() []RunningRoomSummary
	ForceCloseWaitingRoom(roomID uint32) bool
	ForceCloseRunningRoom(roomID uint32, reason string) bool
}

// PlayerSessionController hooks into in-memory player auth, KCP sessions, and caches
// to keep runtime state consistent with MySQL mutations (ban/kick/character level).
type PlayerSessionController interface {
	RevokePlayerTokens(uid uint64) int
	KickPlayer(uid uint64, reason string) bool
	InvalidateCharacterCache(uid uint64)
}

// NetEmController controls runtime KCP network emulation (*kcp2k.NetEm satisfies this).
type NetEmController interface {
	SetConfig(cfg kcp2k.NetEmConfig) error
	Snapshot() kcp2k.NetEmSnapshot
	ResetStats()
}

// EventSubscriber subscribes to real-time game server events for SSE streaming.
type EventSubscriber interface {
	Subscribe(fn func(LiveEvent)) (unsubscribe func())
}

// RuntimeConfigApplier applies live P0 runtime parameters atomically to lobby & world.
type RuntimeConfigApplier interface {
	SetMinPlayers(n int)
	MinPlayers() int
	SetCoinMultiplier(m float64)
	CoinMultiplier() float64
}

// SpectatorController provides live room radar snapshots and GM director actions.
type SpectatorController interface {
	SpectateRoom(roomID uint32) (RadarFrame, bool)
	ExecuteGM(roomID uint32, cmd GMCommand) (string, error)
}

// SeedLabProvider runs deterministic dungeon generation inspection and batch benchmarks.
type SeedLabProvider interface {
	InspectSeed(seed uint64) SeedInspectResult
	BenchmarkSeeds(startSeed uint64, count int, mode string) (SeedBenchmarkResult, error)
}

// ConfigCatalogController manages the full 5-scope Luban baseline + override hot-reload
// snapshot (optional; when nil, the admin server falls back to P0 runtime-only config).
type ConfigCatalogController interface {
	BaseCatalog() ConfigCatalogData
	EffectiveCatalog() ConfigCatalogData
	ValidateAndApply(overrides []RuntimeOverrideRow) (uint64, error)
}

// LoadTestController manages isolated virtual battle room concurrent load testing.
type LoadTestController interface {
	StartLoadTest(cfg LoadTestConfig) (LoadTestStatus, error)
	StopLoadTest() LoadTestStatus
	LoadTestStatus() LoadTestStatus
}

// ---------------------------------------------------------------- JSON Helpers

// FlexUint64 unmarshals a uint64 encoded either as a JSON string ("12345") or a
// non-negative JSON integer (12345), protecting >2^53 IDs and seeds in JS clients.
type FlexUint64 uint64

// UnmarshalJSON parses a decimal uint64 from a JSON string or integer number.
func (f *FlexUint64) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return errors.New("value must be an unsigned integer or numeric string")
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return fmt.Errorf("invalid string uint64: %w", err)
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return errors.New("numeric string must not be empty")
		}
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid uint64 string %q", s)
		}
		*f = FlexUint64(v)
		return nil
	}
	raw := string(trimmed)
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return fmt.Errorf("invalid uint64 number %q", raw)
		}
	}
	v, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid uint64 number %q", raw)
	}
	*f = FlexUint64(v)
	return nil
}

// Uint64 returns the underlying uint64 value.
func (f FlexUint64) Uint64() uint64 { return uint64(f) }

// OptionalFlexUint64 behaves like FlexUint64 but also treats null or empty string "" as 0.
type OptionalFlexUint64 uint64

// UnmarshalJSON parses an optional uint64 from string, integer, empty string, or null.
func (f *OptionalFlexUint64) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*f = 0
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return fmt.Errorf("invalid string uint64: %w", err)
		}
		s = strings.TrimSpace(s)
		if s == "" {
			*f = 0
			return nil
		}
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid uint64 string %q", s)
		}
		*f = OptionalFlexUint64(v)
		return nil
	}
	var strict FlexUint64
	if err := strict.UnmarshalJSON(trimmed); err != nil {
		return err
	}
	*f = OptionalFlexUint64(strict)
	return nil
}

// Uint64 returns the underlying uint64 value.
func (f OptionalFlexUint64) Uint64() uint64 { return uint64(f) }

// ---------------------------------------------------------------- Telemetry & SSE DTOs

// TickStats represents fixed-timestep simulation loop latency metrics.
type TickStats struct {
	RateHz       int       `json:"rate_hz"`
	AvgMs        float64   `json:"avg_ms"`
	P95Ms        float64   `json:"p95_ms"`
	P99Ms        float64   `json:"p99_ms"`
	MaxMs        float64   `json:"max_ms"`
	UnitCount    int       `json:"unit_count"`
	OverrunTotal uint64    `json:"overrun_total"`
	RecentMs     []float64 `json:"recent_ms"`
}

// OnlineSessionInfo represents an active handshaked KCP player session.
type OnlineSessionInfo struct {
	UID        uint64    `json:"uid,string"`
	Name       string    `json:"name"`
	ConnID     string    `json:"conn_id"`
	LastPacket time.Time `json:"last_packet"`
}

// PulseNetEm is the flattened NetEm snapshot included in 1Hz SSE pulse events.
type PulseNetEm struct {
	Enabled         bool                 `json:"enabled"`
	DelayMs         int                  `json:"delay_ms"`
	JitterMs        int                  `json:"jitter_ms"`
	LossPercent     float64              `json:"loss_percent"`
	Direction       kcp2k.NetEmDirection `json:"direction"`
	TotalPackets    uint64               `json:"total_packets"`
	DroppedLoss     uint64               `json:"dropped_loss"`
	DroppedOverflow uint64               `json:"dropped_overflow"`
	QueueDepth      int                  `json:"queue_depth"`
}

// PulseEvent is emitted as SSE `event: pulse` every 1s.
type PulseEvent struct {
	Ts           time.Time  `json:"ts"`
	Tick         TickStats  `json:"tick"`
	OnlineCount  int        `json:"online_count"`
	WaitingRooms int        `json:"waiting_rooms"`
	RunningRooms int        `json:"running_rooms"`
	DBUp         bool       `json:"db_up"`
	NetEm        PulseNetEm `json:"netem"`
	Goroutines   int        `json:"goroutines"`
}

// LiveEvent is emitted as SSE `event: event` when a server event occurs.
type LiveEvent struct {
	Ts      time.Time      `json:"ts"`
	Type    string         `json:"type"`
	Summary string         `json:"summary"`
	Payload map[string]any `json:"payload"`
}

// ---------------------------------------------------------------- Dashboard DTOs

// DashboardOverviewData holds the persisted aggregations returned by Store.
type DashboardOverviewData struct {
	TotalUsers   int64
	Matches24h   int64
	WinRate24h   float64
	DailyMatches []DailyMatchPoint
	CoinFlow     []DailyCoinFlowPoint
}

// DashboardKPI combines persisted and live KPI metrics.
type DashboardKPI struct {
	TotalUsers   int64   `json:"total_users"`
	OnlineUsers  int     `json:"online_users"`
	WaitingRooms int     `json:"waiting_rooms"`
	RunningRooms int     `json:"running_rooms"`
	Matches24h   int64   `json:"matches_24h"`
	WinRate24h   float64 `json:"win_rate_24h"`
	TickAvgMs    float64 `json:"tick_avg_ms"`
	TickP99Ms    float64 `json:"tick_p99_ms"`
}

// DailyMatchPoint represents one day in the match outcome trend chart.
type DailyMatchPoint struct {
	Date      string `json:"date"`
	Total     int64  `json:"total"`
	Victories int64  `json:"victories"`
	Defeats   int64  `json:"defeats"`
}

// DailyCoinFlowPoint represents one day in the coin faucet vs sink chart.
type DailyCoinFlowPoint struct {
	Date        string `json:"date"`
	FaucetMatch int64  `json:"faucet_match"`
	FaucetAdmin int64  `json:"faucet_admin"`
	SinkUnlock  int64  `json:"sink_unlock"`
	SinkUpgrade int64  `json:"sink_upgrade"`
}

// DashboardOverviewResponse is the response body for GET /api/admin/dashboard/overview.
type DashboardOverviewResponse struct {
	KPI          DashboardKPI         `json:"kpi"`
	DailyMatches []DailyMatchPoint    `json:"daily_matches"`
	CoinFlow     []DailyCoinFlowPoint `json:"coin_flow"`
}

// WeaponBalanceStat holds aggregated balance metrics for one weapon.
type WeaponBalanceStat struct {
	WeaponID  uint32  `json:"weapon_id"`
	Name      string  `json:"name"`
	Picks     int64   `json:"picks"`
	Wins      int64   `json:"wins"`
	WinRate   float64 `json:"win_rate"`
	AvgDamage float64 `json:"avg_damage"`
}

// CharacterBalanceStat holds aggregated balance metrics for one character.
type CharacterBalanceStat struct {
	CharacterID    uint32  `json:"character_id"`
	Name           string  `json:"name"`
	Picks          int64   `json:"picks"`
	Wins           int64   `json:"wins"`
	WinRate        float64 `json:"win_rate"`
	SurvivalRate   float64 `json:"survival_rate"`
	AvgDamageDealt float64 `json:"avg_damage_dealt"`
	AvgDamageTaken float64 `json:"avg_damage_taken"`
}

// BossBalanceStat holds aggregated encounter metrics for one boss.
type BossBalanceStat struct {
	BossID    uint32  `json:"boss_id"`
	Name      string  `json:"name"`
	Matches   int64   `json:"matches"`
	Victories int64   `json:"victories"`
	WinRate   float64 `json:"win_rate"`
}

// StageFunnelPoint holds one stage conversion step in the dungeon funnel.
type StageFunnelPoint struct {
	Stage string `json:"stage"`
	Count int64  `json:"count"`
}

// BalanceStats is the response body for GET /api/admin/dashboard/balance.
type BalanceStats struct {
	Weapons     []WeaponBalanceStat    `json:"weapons"`
	Characters  []CharacterBalanceStat `json:"characters"`
	Bosses      []BossBalanceStat      `json:"bosses"`
	StageFunnel []StageFunnelPoint     `json:"stage_funnel"`
}

// ---------------------------------------------------------------- Player DTOs

// UserListFilter holds query parameters for GET /api/admin/players.
type UserListFilter struct {
	Query      string
	Status     *uint8 // nil = all, 0 = normal, 1 = banned
	OnlineOnly bool
	OnlineUIDs []uint64
	Sort       string
	Page       int
	PageSize   int
}

// AdminCharacterBrief is a compact character ownership summary for player list rows.
type AdminCharacterBrief struct {
	CharacterID uint32 `json:"character_id"`
	Level       uint32 `json:"level"`
}

// AdminUserItem represents one player row in GET /api/admin/players and player detail.
type AdminUserItem struct {
	UID          uint64                `json:"uid,string"`
	Username     string                `json:"username"`
	Nickname     string                `json:"nickname"`
	Online       bool                  `json:"online"`
	Coins        uint64                `json:"coins"`
	Status       uint8                 `json:"status"`
	BanReason    string                `json:"ban_reason"`
	BannedUntil  *time.Time            `json:"banned_until"`
	Characters   []AdminCharacterBrief `json:"characters"`
	TotalMatches int64                 `json:"total_matches"`
	Wins         int64                 `json:"wins"`
	CreatedAt    time.Time             `json:"created_at"`
	LastLoginAt  *time.Time            `json:"last_login_at"`
}

// AdminCharacterDetail represents an owned character in player detail.
type AdminCharacterDetail struct {
	CharacterID uint32    `json:"character_id"`
	Level       uint32    `json:"level"`
	Exp         uint32    `json:"exp"`
	AcquiredAt  time.Time `json:"acquired_at"`
}

// CoinLedgerEntry represents one row from coin_ledger.
type CoinLedgerEntry struct {
	ID           uint64    `json:"id,string"`
	UID          uint64    `json:"uid,string"`
	Delta        int64     `json:"delta"`
	BalanceAfter uint64    `json:"balance_after"`
	Source       string    `json:"source"`
	RefID        string    `json:"ref_id"`
	Remark       string    `json:"remark"`
	CreatedAt    time.Time `json:"created_at"`
}

// PlayerMatchSummary represents one recent match row inside player detail.
type PlayerMatchSummary struct {
	MatchID      uint64    `json:"match_id,string"`
	Outcome      uint32    `json:"outcome"`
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

// AdminUserDetail is the response body for GET /api/admin/players/{uid}.
type AdminUserDetail struct {
	Player        AdminUserItem          `json:"player"`
	Characters    []AdminCharacterDetail `json:"characters"`
	Ledger        []CoinLedgerEntry      `json:"ledger"`
	RecentMatches []PlayerMatchSummary   `json:"recent_matches"`
}

// AdjustCoinsInput passes validated coin adjustment details to Store.
type AdjustCoinsInput struct {
	UID      uint64
	Delta    int64
	Reason   string
	Operator string
	RemoteIP string
}

// SetCharacterInput passes validated character unlock/level details to Store.
type SetCharacterInput struct {
	UID         uint64
	CharacterID uint32
	Level       uint32
	Reason      string
	Operator    string
	RemoteIP    string
}

// SetBanInput passes validated ban/unban details to Store.
type SetBanInput struct {
	UID         uint64
	Banned      bool
	BannedUntil *time.Time
	Reason      string
	Operator    string
	RemoteIP    string
}

// BanResult returns persisted ban state after Store.SetBanTx.
type BanResult struct {
	Status      uint8
	BanReason   string
	BannedUntil *time.Time
}

// ---------------------------------------------------------------- Room & Match DTOs

// WaitingRoomMember represents one player inside a lobby waiting room.
type WaitingRoomMember struct {
	UID         uint64 `json:"uid,string"`
	Name        string `json:"name"`
	CharacterID uint32 `json:"character_id"`
	WeaponID    uint32 `json:"weapon_id"`
	Ready       bool   `json:"ready"`
}

// WaitingRoomSummary describes a lobby room waiting to start.
type WaitingRoomSummary struct {
	RoomID      uint32              `json:"room_id"`
	OwnerUID    uint64              `json:"owner_uid,string"`
	HasPassword bool                `json:"has_password"`
	MaxPlayers  int                 `json:"max_players"`
	MemberCount int                 `json:"member_count"`
	Members     []WaitingRoomMember `json:"members"`
}

// BattleRoomPlayer represents one player inside an active battle room.
type BattleRoomPlayer struct {
	UID         uint64 `json:"uid,string"`
	Name        string `json:"name"`
	CharacterID uint32 `json:"character_id"`
	WeaponID    uint32 `json:"weapon_id"`
	HP          int32  `json:"hp"`
	MaxHP       int32  `json:"max_hp"`
	Shield      int32  `json:"shield"`
	MaxShield   int32  `json:"max_shield"`
	Alive       bool   `json:"alive"`
	Kills       uint32 `json:"kills"`
}

// RunningRoomSummary describes an active battle room in world.Manager.
type RunningRoomSummary struct {
	RoomID          uint32             `json:"room_id"`
	Stage           string             `json:"stage"`
	ElapsedSec      uint32             `json:"elapsed_sec"`
	Seed            uint64             `json:"seed,string"`
	AlivePlayers    int                `json:"alive_players"`
	TotalPlayers    int                `json:"total_players"`
	CurrentRoomRole string             `json:"current_room_role"`
	Players         []BattleRoomPlayer `json:"players"`
}

// MatchListFilter holds query parameters for GET /api/admin/matches.
type MatchListFilter struct {
	Outcome  *uint32
	BossID   *uint32
	UID      *uint64
	Seed     *uint64
	From     *time.Time
	To       *time.Time
	Page     int
	PageSize int
}

// MatchListItem represents one match summary in list and detail responses.
type MatchListItem struct {
	MatchID      uint64    `json:"match_id,string"`
	Outcome      uint32    `json:"outcome"`
	DurationSec  uint32    `json:"duration_sec"`
	Seed         uint64    `json:"seed,string"`
	ReachedStage string    `json:"reached_stage"`
	RoomsCleared uint32    `json:"rooms_cleared"`
	BossID       uint32    `json:"boss_id"`
	BossName     string    `json:"boss_name,omitempty"`
	PlayerCount  int       `json:"player_count"`
	FinishedAt   time.Time `json:"finished_at"`
}

// MatchPlayerDetail represents one player's stats in GET /api/admin/matches/{matchId}.
type MatchPlayerDetail struct {
	UID           uint64 `json:"uid,string"`
	Username      string `json:"username"`
	Nickname      string `json:"nickname"`
	CharacterID   uint32 `json:"character_id"`
	CharacterName string `json:"character_name,omitempty"`
	WeaponID      uint32 `json:"weapon_id"`
	WeaponName    string `json:"weapon_name,omitempty"`
	Kills         uint32 `json:"kills"`
	DamageDealt   int32  `json:"damage_dealt"`
	DamageTaken   int32  `json:"damage_taken"`
	Alive         bool   `json:"alive"`
}

// MatchDetailResponse is the response body for GET /api/admin/matches/{matchId}.
type MatchDetailResponse struct {
	Match   MatchListItem       `json:"match"`
	Players []MatchPlayerDetail `json:"players"`
}

// ---------------------------------------------------------------- Runtime Config DTOs

// RuntimeParams holds the P0 live-tunable runtime configuration fields.
type RuntimeParams struct {
	MinPlayers     int     `json:"min_players"`
	CoinMultiplier float64 `json:"coin_multiplier"`
}

// RuntimeParamsOverride holds optional overridden runtime fields (nil = not overridden).
type RuntimeParamsOverride struct {
	MinPlayers     *int     `json:"min_players,omitempty"`
	CoinMultiplier *float64 `json:"coin_multiplier,omitempty"`
}

// ConfigScopeGroup groups the P0 runtime config scope.
type ConfigScopeGroup struct {
	Runtime RuntimeParams `json:"runtime"`
}

// CharacterConfigItem is the admin DTO for one character in the 5-scope config catalog.
type CharacterConfigItem struct {
	ID                  uint32  `json:"id"`
	Name                string  `json:"name"`
	DisplayName         string  `json:"display_name"`
	InitiallyOwned      bool    `json:"initially_owned"`
	DefaultWeaponID     uint32  `json:"default_weapon_id"`
	BaseHP              int32   `json:"base_hp"`
	BaseShield          int32   `json:"base_shield"`
	BaseEnergy          int32   `json:"base_energy"`
	Speed               float32 `json:"speed"`
	UnlockCost          uint64  `json:"unlock_cost"`
	ShieldRegenDelay    float32 `json:"shield_regen_delay"`
	ShieldRegenInterval float32 `json:"shield_regen_interval"`
	ShieldRegenAmount   int32   `json:"shield_regen_amount"`
	BaseCrit            float32 `json:"base_crit"`
	SkillID             uint32  `json:"skill_id"`
	SkillName           string  `json:"skill_name"`
	Description         string  `json:"description,omitempty"`
	PassiveID           uint32  `json:"passive_id,omitempty"`
	PassiveName         string  `json:"passive_name,omitempty"`
	PassiveDescription  string  `json:"passive_description,omitempty"`
}

// WeaponConfigItem is the admin DTO for one weapon in the 5-scope config catalog.
type WeaponConfigItem struct {
	ID                uint32  `json:"id"`
	Name              string  `json:"name"`
	DisplayName       string  `json:"display_name"`
	Description       string  `json:"description,omitempty"`
	Category          int32   `json:"category"`
	FireMode          int32   `json:"fire_mode"`
	Rarity            int32   `json:"rarity"`
	Damage            int32   `json:"damage"`
	CooldownSec       float32 `json:"cooldown_sec"`
	ProjectileSpeed   float32 `json:"projectile_speed"`
	Range             float32 `json:"range"`
	EnergyCost        int32   `json:"energy_cost"`
	ShopPrice         uint32  `json:"shop_price"`
	PelletCount       int     `json:"pellet_count"`
	SpreadDeg         float32 `json:"spread_deg"`
	InaccuracyDeg     float32 `json:"inaccuracy_deg"`
	CritRate          float32 `json:"crit_rate"`
	PierceCount       int     `json:"pierce_count"`
	SplashRadius      float32 `json:"splash_radius"`
	BounceCount       int     `json:"bounce_count"`
	CanDestroyBullets bool    `json:"can_destroy_bullets"`
	MeleeArcDeg       float32 `json:"melee_arc_deg"`
	MeleeHalfWidth    float32 `json:"melee_half_width"`
	LungeDistance     float32 `json:"lunge_distance"`
	KnockbackForce    float32 `json:"knockback_force"`
	ChainRadius       float32 `json:"chain_radius"`
	HomingTurnRateDeg float32 `json:"homing_turn_rate_deg"`
	ChargeMaxSec      float32 `json:"charge_max_sec"`
	ElementType       uint32  `json:"element_type"`
	SpecialValue      float32 `json:"special_value"`
}

// EnemyConfigItem is the admin DTO for one enemy/boss in the 5-scope config catalog.
type EnemyConfigItem struct {
	ID             uint32  `json:"id"`
	Name           string  `json:"name"`
	DisplayName    string  `json:"display_name"`
	MaxHP          int32   `json:"max_hp"`
	Speed          float32 `json:"speed"`
	Damage         int32   `json:"damage"`
	AttackRange    float32 `json:"attack_range"`
	AttackCooldown float32 `json:"attack_cooldown"`
	IsBoss         bool    `json:"is_boss"`
}

// ItemConfigItem is the admin DTO for one pickup/shop item in the 5-scope config catalog.
type ItemConfigItem struct {
	ID                   uint32 `json:"id"`
	Name                 string `json:"name"`
	DisplayName          string `json:"display_name"`
	EffectType           int32  `json:"effect_type"`
	EffectValue          int32  `json:"effect_value"`
	SecondaryEffectValue int32  `json:"secondary_effect_value"`
	ShopPrice            uint32 `json:"shop_price"`
}

// ConfigCatalogData holds all 5 config domains for base or effective snapshots.
type ConfigCatalogData struct {
	Runtime    RuntimeParams         `json:"runtime"`
	Characters []CharacterConfigItem `json:"characters"`
	Weapons    []WeaponConfigItem    `json:"weapons"`
	Enemies    []EnemyConfigItem     `json:"enemies"`
	Items      []ItemConfigItem      `json:"items"`
}

// ConfigOverrideGroup groups overridden fields across all 5 config scopes.
type ConfigOverrideGroup struct {
	Runtime   RuntimeParamsOverride     `json:"runtime"`
	Character map[string]map[string]any `json:"character"`
	Weapon    map[string]map[string]any `json:"weapon"`
	Enemy     map[string]map[string]any `json:"enemy"`
	Item      map[string]map[string]any `json:"item"`
}

// RuntimeOverrideRow represents one override entry passed to ConfigCatalogController.
type RuntimeOverrideRow struct {
	Scope     string          `json:"scope"`
	ItemKey   string          `json:"item_key"`
	PatchJSON json.RawMessage `json:"patch_json"`
	Version   uint32          `json:"version,omitempty"`
	UpdatedBy string          `json:"updated_by,omitempty"`
	UpdatedAt time.Time       `json:"updated_at,omitempty"`
}

// ---------------------------------------------------------------- Spectator & GM DTOs

// GMCommand carries a validated live battle room GM director command.
type GMCommand struct {
	Command  string `json:"command"`
	UID      uint64 `json:"uid,omitempty"`
	ConfigID uint32 `json:"config_id,omitempty"`
	Reason   string `json:"reason"`
}

// RadarFloorNode describes one node in the 5x5 dungeon floor topology.
type RadarFloorNode struct {
	NodeID    uint32 `json:"node_id"`
	GridX     int    `json:"grid_x"`
	GridY     int    `json:"grid_y"`
	Role      string `json:"role"`
	RoleName  string `json:"role_name"`
	Visited   bool   `json:"visited"`
	Cleared   bool   `json:"cleared"`
	DoorsMask uint32 `json:"doors_mask"`
	Current   bool   `json:"current"`
}

// RadarPlayer describes one player entity in a live spectator radar frame.
type RadarPlayer struct {
	UID         uint64  `json:"uid,string"`
	Name        string  `json:"name"`
	CharacterID uint32  `json:"character_id"`
	WeaponID    uint32  `json:"weapon_id"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	AimAngle    float64 `json:"aim_angle"`
	HP          int32   `json:"hp"`
	MaxHP       int32   `json:"max_hp"`
	Shield      int32   `json:"shield"`
	MaxShield   int32   `json:"max_shield"`
	Energy      int32   `json:"energy"`
	MaxEnergy   int32   `json:"max_energy"`
	Gold        uint32  `json:"gold"`
	Alive       bool    `json:"alive"`
}

// RadarEnemy describes one enemy or boss entity in a live spectator radar frame.
type RadarEnemy struct {
	ID       uint32  `json:"id"`
	ConfigID uint32  `json:"config_id"`
	Name     string  `json:"name"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	HP       int32   `json:"hp"`
	MaxHP    int32   `json:"max_hp"`
	Elite    bool    `json:"elite"`
	Boss     bool    `json:"boss"`
	AIState  string  `json:"ai_state"`
}

// RadarShopStand describes one shop stand in a live spectator radar frame.
type RadarShopStand struct {
	ID           uint32  `json:"id"`
	Slot         uint32  `json:"slot"`
	X            float64 `json:"x"`
	Y            float64 `json:"y"`
	ItemConfigID uint32  `json:"item_config_id"`
	Price        uint32  `json:"price"`
	Sold         bool    `json:"sold"`
}

// RadarOre describes one destructible ore node in a live spectator radar frame.
type RadarOre struct {
	ID       uint32  `json:"id"`
	ConfigID uint32  `json:"config_id"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	HP       int32   `json:"hp"`
	MaxHP    int32   `json:"max_hp"`
}

// RadarPickup describes one dropped pickup in a live spectator radar frame.
type RadarPickup struct {
	ID       uint32  `json:"id"`
	ConfigID uint32  `json:"config_id"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
}

// RadarProjectile describes one in-flight projectile in a live spectator radar frame.
type RadarProjectile struct {
	ID         uint32  `json:"id"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	VX         float64 `json:"vx"`
	VY         float64 `json:"vy"`
	FromPlayer bool    `json:"from_player"`
}

// RadarFrame is emitted as SSE `event: radar` by GET /api/admin/stream/rooms/{roomId}.
type RadarFrame struct {
	RoomID        uint32            `json:"room_id"`
	Stage         string            `json:"stage"`
	MajorStage    uint32            `json:"major_stage"`
	MinorStage    uint32            `json:"minor_stage"`
	Seed          uint64            `json:"seed,string"`
	ElapsedSec    uint32            `json:"elapsed_sec"`
	MapID         uint32            `json:"map_id"`
	RoomName      string            `json:"room_name"`
	Width         int               `json:"width"`
	Height        int               `json:"height"`
	Walls         [][4]float64      `json:"walls"`
	DoorsMask     uint32            `json:"doors_mask"`
	DoorOpen      bool              `json:"door_open"`
	CurrentNodeID uint32            `json:"current_node_id"`
	FloorNodes    []RadarFloorNode  `json:"floor_nodes"`
	Players       []RadarPlayer     `json:"players"`
	Enemies       []RadarEnemy      `json:"enemies"`
	ShopStands    []RadarShopStand  `json:"shop_stands"`
	Ores          []RadarOre        `json:"ores"`
	Pickups       []RadarPickup     `json:"pickups"`
	Projectiles   []RadarProjectile `json:"projectiles"`
}

// ---------------------------------------------------------------- Seed Lab DTOs

// SeedInspectNode describes one generated dungeon room node in SeedInspectResult.
type SeedInspectNode struct {
	NodeID        uint32 `json:"node_id"`
	GridX         int    `json:"grid_x"`
	GridY         int    `json:"grid_y"`
	MapID         uint32 `json:"map_id"`
	Role          string `json:"role"`
	RoleName      string `json:"role_name"`
	DoorsMask     uint32 `json:"doors_mask"`
	DistFromStart int    `json:"dist_from_start"`
	OnMainPath    bool   `json:"on_main_path"`
}

// SeedFloorInspect describes one generated stage floor (1-1 .. 1-5) for a seed.
type SeedFloorInspect struct {
	Stage           string            `json:"stage"`
	MajorStage      uint32            `json:"major_stage"`
	MinorStage      uint32            `json:"minor_stage"`
	RoomCount       int               `json:"room_count"`
	MainPathLen     int               `json:"main_path_len"`
	MainPathNodeIDs []uint32          `json:"main_path_node_ids"`
	Nodes           []SeedInspectNode `json:"nodes"`
}

// SeedInspectResult is the response body for POST /api/admin/seed/inspect.
type SeedInspectResult struct {
	Seed        uint64             `json:"seed,string"`
	BossID      uint32             `json:"boss_id"`
	BossName    string             `json:"boss_name"`
	StageBosses []uint32           `json:"stage_bosses"`
	Floors      []SeedFloorInspect `json:"floors"`
}

// BossDistItem summarizes one boss's share in a batch seed benchmark.
type BossDistItem struct {
	BossID uint32  `json:"boss_id"`
	Name   string  `json:"name"`
	Count  int     `json:"count"`
	Ratio  float64 `json:"ratio"`
}

// SeedBenchmarkResult is the response body for POST /api/admin/seed/benchmark.
type SeedBenchmarkResult struct {
	Mode                  string                        `json:"mode"`
	StartSeed             uint64                        `json:"start_seed,string"`
	Count                 int                           `json:"count"`
	TotalDurationMs       float64                       `json:"total_duration_ms"`
	AvgMicrosPerRun       float64                       `json:"avg_micros_per_run"`
	ConstraintPassCount   int                           `json:"constraint_pass_count"`
	ConstraintPassRate    float64                       `json:"constraint_pass_rate"`
	RoomCountHistogram    map[string]map[string]int     `json:"room_count_histogram"`
	RoleFrequency         map[string]map[string]float64 `json:"role_frequency"`
	MainPathDistHistogram map[string]int                `json:"main_path_dist_histogram"`
	BossDistribution      []BossDistItem                `json:"boss_distribution"`
}

// RuntimeOverrideRecord mirrors one row in runtime_config_overrides.
type RuntimeOverrideRecord struct {
	Scope     string
	Key       string
	PatchJSON json.RawMessage
	Version   uint32
	UpdatedBy string
	UpdatedAt time.Time
}

// UpsertOverrideInput passes override persistence + audit data to Store.
type UpsertOverrideInput struct {
	Scope      string
	Key        string
	PatchJSON  json.RawMessage
	Operator   string
	Reason     string
	RemoteIP   string
	BeforeJSON json.RawMessage
	AfterJSON  json.RawMessage
}

// DeleteOverrideInput passes override deletion + audit data to Store.
type DeleteOverrideInput struct {
	Scope      string
	Key        string
	Operator   string
	Reason     string
	RemoteIP   string
	BeforeJSON json.RawMessage
	AfterJSON  json.RawMessage
}

// ---------------------------------------------------------------- Audit Log DTOs

// AuditLogInput represents an audit record to insert into admin_audit_logs.
type AuditLogInput struct {
	Operator   string
	Action     string
	TargetType string
	TargetID   string
	BeforeJSON json.RawMessage
	AfterJSON  json.RawMessage
	Reason     string
	RemoteIP   string
}

// AuditLogFilter holds query filters for GET /api/admin/audit-logs.
type AuditLogFilter struct {
	Operator   string
	Action     string
	TargetType string
	TargetID   string
	Page       int
	PageSize   int
}

// AuditLogItem represents one row returned by GET /api/admin/audit-logs.
type AuditLogItem struct {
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

// ---------------------------------------------------------------- NetEm Telemetry DTOs (P2)

// TelemetrySample represents one client-reported weak-network synchronization telemetry
// sample enriched with server-side timestamp, NetEm configuration, and tick latency stats.
type TelemetrySample struct {
	TS                    time.Time `json:"ts"`
	SessionID             string    `json:"session_id"`
	UID                   uint64    `json:"uid,string"`
	RoomID                uint32    `json:"room_id"`
	NetEmDelayMs          int       `json:"netem_delay_ms"`
	NetEmJitterMs         int       `json:"netem_jitter_ms"`
	NetEmLossPercent      float64   `json:"netem_loss_percent"`
	PredictionEnabled     bool      `json:"prediction_enabled"`
	InterpolationEnabled  bool      `json:"interpolation_enabled"`
	FPS                   float64   `json:"fps"`
	RTTMs                 float64   `json:"rtt_ms"`
	AvgPosError           float64   `json:"avg_pos_error"`
	ReconciliationsPerSec float64   `json:"reconciliations_per_sec"`
	TickAvgMs             float64   `json:"tick_avg_ms"`
	TickP99Ms             float64   `json:"tick_p99_ms"`
}

// TelemetryBucket aggregates client telemetry metrics for one prediction mode.
type TelemetryBucket struct {
	Count                    int     `json:"count"`
	AvgPosError              float64 `json:"avg_pos_error"`
	AvgReconciliationsPerSec float64 `json:"avg_reconciliations_per_sec"`
	AvgRTTMs                 float64 `json:"avg_rtt_ms"`
	AvgFPS                   float64 `json:"avg_fps"`
}

// TelemetrySummary splits aggregated client telemetry into prediction ON vs OFF buckets.
type TelemetrySummary struct {
	PredictionOn  TelemetryBucket `json:"prediction_on"`
	PredictionOff TelemetryBucket `json:"prediction_off"`
}

// TelemetryMetricsResponse is the JSON payload for GET /api/admin/netem/metrics.
type TelemetryMetricsResponse struct {
	DebugAPIEnabled bool              `json:"debug_api_enabled"`
	TotalSamples    int               `json:"total_samples"`
	Summary         TelemetrySummary  `json:"summary"`
	Samples         []TelemetrySample `json:"samples"`
}

// ---------------------------------------------------------------- Load Test DTOs (P2)

// LoadTestConfig configures a virtual room concurrent load test run.
type LoadTestConfig struct {
	Rooms          int `json:"rooms"`
	PlayersPerRoom int `json:"players_per_room"`
	DurationSec    int `json:"duration_sec"`
}

// LoadTestPoint represents one 1Hz tick and entity load sample during a load test.
type LoadTestPoint struct {
	TS            time.Time `json:"ts"`
	ElapsedSec    int       `json:"elapsed_sec"`
	ActiveRooms   int       `json:"active_rooms"`
	TotalEntities int       `json:"total_entities"`
	TickAvgMs     float64   `json:"tick_avg_ms"`
	TickP95Ms     float64   `json:"tick_p95_ms"`
	TickP99Ms     float64   `json:"tick_p99_ms"`
	TickMaxMs     float64   `json:"tick_max_ms"`
	OverrunTotal  uint64    `json:"overrun_total"`
	Goroutines    int       `json:"goroutines"`
}

// LoadTestStatus summarizes current or most recent virtual room load test state.
type LoadTestStatus struct {
	Running        bool            `json:"running"`
	Rooms          int             `json:"rooms"`
	PlayersPerRoom int             `json:"players_per_room"`
	DurationSec    int             `json:"duration_sec"`
	StartedAt      *time.Time      `json:"started_at"`
	FinishedAt     *time.Time      `json:"finished_at"`
	ElapsedSec     int             `json:"elapsed_sec"`
	RemainingSec   int             `json:"remaining_sec"`
	ActiveRooms    int             `json:"active_rooms"`
	TotalEntities  int             `json:"total_entities"`
	Points         []LoadTestPoint `json:"points"`
}
