// Exact M5-P0 API & SSE contracts (matching Knight-Server/internal/admin)

export interface ApiErrorPayload {
  error?: string
}

// ===== Auth =====
export interface LoginRequest {
  username: string
  password: string
}

export interface LoginResponse {
  token: string
  expires_at: string
  operator: string
}

export interface AdminMeResponse {
  operator: string
  dev_design_sync?: boolean
  debug_api_enabled?: boolean
  config_version?: number
}

// ===== SSE Stream =====
export interface TickStats {
  rate_hz: number
  avg_ms: number
  p95_ms: number
  p99_ms: number
  max_ms: number
  unit_count: number
  overrun_total: number
  recent_ms?: number[]
}

export interface NetEmPulse {
  enabled: boolean
  delay_ms: number
  jitter_ms: number
  loss_percent: number
  direction: NetEmDirection
  total_packets: number
  dropped_loss: number
  dropped_overflow: number
  queue_depth: number
}

export interface PulsePayload {
  ts: string | number
  tick: TickStats
  online_count: number
  waiting_rooms: number
  running_rooms: number
  db_up: boolean
  netem: NetEmPulse
  goroutines: number
}

export interface LiveEventPayload {
  ts: string | number
  type: string
  summary: string
  payload?: Record<string, unknown>
}

export interface PulseHistoryPoint {
  timeLabel: string
  tsMs: number
  avgMs: number
  p95Ms: number
  p99Ms: number
  maxMs: number
  unitCount: number
  goroutines: number
  queueDepth: number
  lossPercent: number
  delayMs: number
  droppedLoss: number
  totalPackets: number
}

// ===== Dashboard =====
export interface DashboardKpi {
  total_users: number
  online_users: number
  waiting_rooms: number
  running_rooms: number
  matches_24h: number
  win_rate_24h: number
  tick_avg_ms: number
  tick_p99_ms: number
}

export interface DailyMatchStat {
  date: string
  total: number
  victories: number
  defeats: number
}

export interface CoinFlowStat {
  date: string
  faucet_match: number
  faucet_admin: number
  sink_unlock: number
  sink_upgrade: number
}

export interface DashboardOverviewResponse {
  kpi: DashboardKpi
  daily_matches: DailyMatchStat[]
  coin_flow: CoinFlowStat[]
}

export interface WeaponBalanceStat {
  weapon_id: number
  name: string
  picks: number
  wins: number
  win_rate: number
  avg_damage: number
}

export interface CharacterBalanceStat {
  character_id: number
  name: string
  picks: number
  wins: number
  win_rate: number
  survival_rate: number
  avg_damage_dealt: number
  avg_damage_taken: number
}

export interface BossBalanceStat {
  boss_id: number
  name: string
  matches: number
  victories: number
  win_rate: number
}

export interface StageFunnelStat {
  stage: string
  count: number
}

export interface DashboardBalanceResponse {
  weapons: WeaponBalanceStat[]
  characters: CharacterBalanceStat[]
  bosses: BossBalanceStat[]
  stage_funnel: StageFunnelStat[]
}

// ===== Players =====
export interface PlayerCharacter {
  character_id: number
  level: number
  acquired_at?: string
  unlocked_at?: string
}

export interface PlayerSummary {
  uid: string
  username: string
  nickname: string
  online: boolean
  coins: number
  status: number // 0 = normal, 1 = banned
  ban_reason?: string
  banned_until?: string | null
  characters: PlayerCharacter[]
  total_matches: number
  wins: number
  created_at?: string
  last_login_at?: string | null
}

export interface PaginatedResponse<T> {
  items: T[]
  total: number
  page: number
  page_size: number
}

export interface CoinLedgerItem {
  id: string
  uid: string
  delta: number
  balance_after: number
  source: string
  ref_id: string
  remark: string
  created_at: string
}

export interface PlayerRecentMatch {
  match_id: string
  seed?: string
  outcome: number | string
  duration_sec?: number
  reached_stage?: string
  rooms_cleared?: number
  boss_id?: number
  character_id?: number
  weapon_id?: number
  kills?: number
  damage_dealt?: number
  damage_taken?: number
  alive?: boolean
  survived?: boolean
  coins_earned?: number
  created_at?: string
  finished_at?: string
}

export interface PlayerDetailResponse {
  player: PlayerSummary
  characters: PlayerCharacter[]
  ledger: CoinLedgerItem[]
  recent_matches: PlayerRecentMatch[]
}

export interface AdjustCoinsRequest {
  delta: number
  reason: string
}

export interface AdjustCoinsResponse {
  uid: string
  balance_after: number
}

export interface SetCharacterRequest {
  character_id: number
  level: number
  reason: string
}

export interface SetCharacterResponse {
  uid: string
  character_id: number
  level: number
}

export interface BanPlayerRequest {
  banned: boolean
  duration_sec: number
  reason: string
}

export interface BanPlayerResponse {
  uid: string
  status: number
  ban_reason: string
  banned_until: string | null
  kicked: boolean
}

// ===== Rooms & Matches =====
export interface WaitingRoomMember {
  uid: string
  nickname?: string
  name?: string
  character_id?: number
  weapon_id?: number
  ready?: boolean
  is_host?: boolean
}

export interface WaitingRoomSummary {
  room_id: number | string
  name?: string
  has_password?: boolean
  locked?: boolean
  host_uid?: string
  owner_uid?: string
  max_players?: number
  member_count?: number
  player_count?: number
  members?: WaitingRoomMember[]
  players?: WaitingRoomMember[]
  created_at?: string
}

export interface RunningRoomPlayer {
  uid: string
  nickname?: string
  name?: string
  character_id?: number
  weapon_id?: number
  alive?: boolean
  hp?: number
  max_hp?: number
}

export interface RunningRoomSummary {
  room_id: number | string
  stage?: string
  current_stage?: string
  elapsed_sec?: number
  seed?: string
  alive_players?: number
  alive_count?: number
  total_players?: number
  player_count?: number
  current_room_role?: string
  room_role?: string
  players?: RunningRoomPlayer[]
  members?: RunningRoomPlayer[]
}

export interface AdminRoomsResponse {
  waiting: WaitingRoomSummary[]
  running: RunningRoomSummary[]
}

export interface CloseRoomResponse {
  closed: boolean
  room_id: number | string
}

export interface MatchSummary {
  match_id: string
  room_id?: number | string
  seed: string
  outcome: number | string // 1=Victory, 2=Defeat (or string label)
  duration_sec: number
  reached_stage?: string
  rooms_cleared?: number
  boss_id?: number
  player_count?: number
  created_at?: string
  finished_at?: string
  started_at?: string
}

export interface MatchPlayerRecord {
  uid: string
  nickname?: string
  username?: string
  character_id: number
  weapon_id: number
  kills: number
  damage_dealt: number
  damage_taken: number
  alive?: boolean
  survived?: boolean
  coins_earned?: number
}

export interface MatchDetailResponse {
  match: MatchSummary
  players: MatchPlayerRecord[]
}

// ===== NetEm =====
export type NetEmDirection = 'both' | 'outbound' | 'inbound'

export interface NetEmConfig {
  delay_ms: number
  jitter_ms: number
  loss_percent: number
  direction: NetEmDirection
}

export interface NetEmStats {
  total_packets: number
  dropped_loss: number
  dropped_overflow: number
  queue_depth: number
}

export interface NetEmResponse {
  config: NetEmConfig
  enabled: boolean
  stats: NetEmStats
}

export interface NetEmUpdateRequest extends NetEmConfig {
  reason: string
}

// ===== Runtime Config =====
export interface RuntimeGlobalParams {
  min_players: number
  coin_multiplier: number
}

export interface AdminConfigResponse {
  config_version: number
  base: {
    runtime: RuntimeGlobalParams
  }
  overrides: {
    runtime?: Partial<RuntimeGlobalParams> | null
  }
  effective: {
    runtime: RuntimeGlobalParams
  }
}

export interface UpdateRuntimeConfigRequest {
  patch: Partial<RuntimeGlobalParams>
  reason: string
}

export interface UpdateRuntimeConfigResponse {
  config_version: number
  effective: {
    runtime: RuntimeGlobalParams
  }
}

// ===== Audit Logs =====
export interface AuditLogItem {
  id: string
  operator: string
  action: string
  target_type: string
  target_id: string
  before_json: unknown
  after_json: unknown
  reason: string
  remote_ip: string
  created_at: string
}
