// Package admin implements the internal game operations HTTP & SSE API
// mounted on the isolated admin port (:37782) for Knight M5-P0.
//
// All external dependencies (MySQL store, live runtime metrics, lobby/world
// room controllers, player session/token/cache hooks, NetEm, event bus, and
// runtime config appliers) are injected through minimal interfaces in this file
// so the package compiles and tests independently of concrete wiring in main.go.
package admin

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"knight-server/internal/kcp2k"
)

// Domain sentinel errors mapped to HTTP status codes by admin handlers.
var (
	ErrNotFound          = errors.New("admin: not found")
	ErrInsufficientCoins = errors.New("admin: insufficient coins")
	ErrInvalidArgument   = errors.New("admin: invalid argument")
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

// ConfigOverrideGroup groups overridden fields by scope.
type ConfigOverrideGroup struct {
	Runtime RuntimeParamsOverride `json:"runtime"`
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
