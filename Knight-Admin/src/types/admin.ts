// Exact M5-P0 / M5-P1 / M5-P2 API & SSE contracts (matching Knight-Server/internal/admin)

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
  boss_name?: string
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
  boss_name?: string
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

// ===== Runtime Config & Full 5-Domain Studio (M5-P1) =====
export type ConfigScope = 'runtime' | 'character' | 'weapon' | 'enemy' | 'item'

export interface RuntimeGlobalParams {
  min_players: number
  coin_multiplier: number
}

export interface CharacterConfigItem {
  id: number
  name?: string
  display_name?: string
  base_hp: number
  base_shield: number
  base_energy: number
  speed: number
  unlock_cost: number
  shield_regen_delay: number
  shield_regen_amount: number
  base_crit?: number
  skill_name?: string
  description?: string
  passive_id?: number
  passive_name?: string
  passive_description?: string
}

export interface WeaponConfigItem {
  id: number
  name?: string
  display_name?: string
  rarity?: number
  category?: number
  fire_mode?: number
  damage: number
  cooldown_sec: number
  projectile_speed: number
  range: number
  energy_cost: number
  shop_price: number
  pellet_count?: number
  pellets?: number
  spread_deg: number
  inaccuracy_deg?: number
  crit_rate?: number
  pierce_count: number
  splash_radius: number
  bounce_count?: number
  can_destroy_bullets?: boolean
  melee_arc_deg?: number
  melee_half_width?: number
  lunge_distance?: number
  knockback_force?: number
  chain_radius?: number
  homing_turn_rate_deg?: number
  charge_max_sec?: number
  element_type?: number
  special_value?: number
  description?: string
}

export interface EnemyConfigItem {
  id: number
  name?: string
  display_name?: string
  max_hp: number
  speed: number
  damage: number
  attack_range: number
  attack_cooldown: number
  is_boss?: boolean
}

export interface ItemConfigItem {
  id: number
  name?: string
  display_name?: string
  effect_value: number
  secondary_effect_value: number
  shop_price: number
}

export interface ConfigDomainGroup {
  runtime: RuntimeGlobalParams
  characters?: CharacterConfigItem[] | Record<string, CharacterConfigItem>
  weapons?: WeaponConfigItem[] | Record<string, WeaponConfigItem>
  enemies?: EnemyConfigItem[] | Record<string, EnemyConfigItem>
  items?: ItemConfigItem[] | Record<string, ItemConfigItem>
}

export type ConfigPatchValue = number | boolean

export interface WeaponConfigOverridePatch {
  damage?: number
  cooldown_sec?: number
  projectile_speed?: number
  range?: number
  energy_cost?: number
  shop_price?: number
  pellet_count?: number
  spread_deg?: number
  inaccuracy_deg?: number
  crit_rate?: number
  pierce_count?: number
  splash_radius?: number
  bounce_count?: number
  can_destroy_bullets?: boolean
  melee_arc_deg?: number
  melee_half_width?: number
  lunge_distance?: number
  knockback_force?: number
  chain_radius?: number
  homing_turn_rate_deg?: number
  charge_max_sec?: number
  element_type?: number
  special_value?: number
  [key: string]: ConfigPatchValue | undefined
}

export interface ConfigOverrideGroup {
  runtime?: Partial<RuntimeGlobalParams> | Record<string, Record<string, ConfigPatchValue>> | null
  character?: Record<string, Record<string, ConfigPatchValue>> | null
  weapon?: Record<string, WeaponConfigOverridePatch> | null
  enemy?: Record<string, Record<string, ConfigPatchValue>> | null
  item?: Record<string, Record<string, ConfigPatchValue>> | null
}

export interface AdminConfigResponse {
  config_version: number
  base: ConfigDomainGroup
  overrides: ConfigOverrideGroup
  effective: ConfigDomainGroup
}

export interface UpdateRuntimeConfigRequest {
  patch: Partial<RuntimeGlobalParams>
  reason: string
}

export interface UpdateDomainConfigRequest {
  patch: Record<string, ConfigPatchValue>
  reason: string
}

export interface UpdateRuntimeConfigResponse {
  config_version: number
  base?: ConfigDomainGroup
  overrides?: ConfigOverrideGroup
  effective: ConfigDomainGroup
}

// ===== Spectator Radar & GM Director (M5-P1) =====
export interface RadarFloorNode {
  node_id: number
  grid_x: number
  grid_y: number
  role: number | string
  role_name: string
  visited: boolean
  cleared: boolean
  doors_mask: number
  current: boolean
}

export interface RadarPlayer {
  uid: string
  name: string
  character_id: number
  weapon_id: number
  x: number
  y: number
  aim_angle: number
  hp: number
  max_hp: number
  shield: number
  max_shield: number
  energy: number
  max_energy: number
  gold: number
  alive: boolean
}

export interface RadarEnemy {
  id: number
  config_id: number
  name: string
  x: number
  y: number
  hp: number
  max_hp: number
  elite: boolean
  boss: boolean
  ai_state: string
}

export interface RadarShopStand {
  id: number
  slot: number
  x: number
  y: number
  item_config_id: number
  price: number
  sold: boolean
}

export interface RadarOre {
  id: number
  config_id: number
  x: number
  y: number
  hp: number
  max_hp: number
}

export interface RadarPickup {
  id: number
  config_id: number
  x: number
  y: number
}

export interface RadarProjectile {
  id: number
  x: number
  y: number
  vx: number
  vy: number
  from_player: boolean
}

export interface RadarField {
  id: number
  kind?: number | string
  field_kind?: number | string
  owner_id?: number
  x: number
  y: number
  radius?: number
  dir_angle?: number
  tier?: number
  charge_ratio?: number
}

export interface RadarFrame {
  room_id: number
  stage: string
  major_stage: number
  minor_stage: number
  seed: string
  elapsed_sec: number
  map_id: number
  room_name: string
  width: number
  height: number
  walls: [number, number, number, number][]
  doors_mask: number
  door_open: boolean
  current_node_id: number
  floor_nodes: RadarFloorNode[]
  players: RadarPlayer[]
  enemies: RadarEnemy[]
  shop_stands: RadarShopStand[]
  ores: RadarOre[]
  pickups: RadarPickup[]
  projectiles: RadarProjectile[]
  fields?: RadarField[]
}

export interface RadarClosedEvent {
  room_id: number | string
  reason: string
}

export type GMCommandType = 'airdrop' | 'clear_enemies' | 'boss_phase2' | 'kick'

export interface GMCommandRequest {
  command: GMCommandType
  uid?: string
  config_id?: number
  reason: string
}

export interface GMCommandResponse {
  ok: boolean
  room_id: number | string
  command: string
  detail?: string
}

// ===== Seed Topology Lab (M5-P1) =====
export interface SeedFloorNode {
  node_id: number
  grid_x: number
  grid_y: number
  map_id: number
  role: number | string
  role_name: string
  doors_mask: number
  dist_from_start: number
  on_main_path: boolean
}

export interface SeedFloorInspect {
  stage: string
  major_stage: number
  minor_stage: number
  room_count: number
  main_path_len: number
  main_path_node_ids: number[]
  nodes: SeedFloorNode[]
}

export interface SeedInspectResult {
  seed: string
  boss_id: number
  boss_name: string
  stage_bosses?: number[]
  floors: SeedFloorInspect[]
}

export interface BossDistItem {
  boss_id: number
  name: string
  count: number
  ratio: number
}

export type SeedBenchmarkMode = 'random' | 'sequential'

export interface SeedBenchmarkResult {
  mode?: SeedBenchmarkMode
  start_seed: string
  count: number
  total_duration_ms: number
  avg_micros_per_run: number
  constraint_pass_count: number
  constraint_pass_rate: number
  room_count_histogram: Record<string, Record<string, number>>
  role_frequency: Record<string, Record<string, number>>
  main_path_dist_histogram: Record<string, number>
  boss_distribution: BossDistItem[]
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

// ===== NetEm Client Telemetry (M5-P2) =====
export interface TelemetryBucket {
  count: number
  avg_pos_error: number
  avg_reconciliations_per_sec: number
  avg_rtt_ms: number
  avg_fps: number
}

export interface TelemetrySample {
  ts: string
  session_id: string
  uid: string
  room_id: number
  netem_delay_ms: number
  netem_jitter_ms: number
  netem_loss_percent: number
  prediction_enabled: boolean
  interpolation_enabled: boolean
  fps: number
  rtt_ms: number
  avg_pos_error: number
  reconciliations_per_sec: number
  tick_avg_ms: number
  tick_p99_ms: number
}

export interface TelemetrySummary {
  prediction_on: TelemetryBucket
  prediction_off: TelemetryBucket
}

export interface TelemetryMetricsResponse {
  debug_api_enabled: boolean
  total_samples: number
  summary: TelemetrySummary
  samples: TelemetrySample[]
}

export interface ClearTelemetryResponse {
  ok: boolean
  cleared: number
}

// ===== Virtual Room Concurrent Load Test (M5-P2) =====
export interface LoadTestPoint {
  ts: string
  elapsed_sec: number
  active_rooms: number
  total_entities: number
  tick_avg_ms: number
  tick_p95_ms: number
  tick_p99_ms: number
  tick_max_ms: number
  overrun_total: number
  goroutines: number
}

export interface LoadTestStatus {
  running: boolean
  rooms: number
  players_per_room: number
  duration_sec: number
  started_at?: string | null
  finished_at?: string | null
  elapsed_sec: number
  remaining_sec: number
  active_rooms: number
  total_entities: number
  points: LoadTestPoint[]
}

export interface StartLoadTestRequest {
  rooms: number
  players_per_room: number
  duration_sec: number
  reason: string
}

export interface StopLoadTestRequest {
  reason: string
}
