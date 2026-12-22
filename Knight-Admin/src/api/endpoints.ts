import { ApiError, apiRequest, getStoredToken } from './client'
import type {
  AdjustCoinsRequest,
  AdjustCoinsResponse,
  AdminConfigResponse,
  AdminMeResponse,
  AdminRoomsResponse,
  AuditLogItem,
  BanPlayerRequest,
  BanPlayerResponse,
  ClearTelemetryResponse,
  CloseRoomResponse,
  ConfigScope,
  DashboardBalanceResponse,
  DashboardOverviewResponse,
  GMCommandRequest,
  GMCommandResponse,
  LoadTestStatus,
  LoginRequest,
  LoginResponse,
  MatchDetailResponse,
  MatchSummary,
  NetEmResponse,
  NetEmUpdateRequest,
  PaginatedResponse,
  PlayerDetailResponse,
  PlayerSummary,
  SeedBenchmarkResult,
  SeedInspectResult,
  SetCharacterRequest,
  SetCharacterResponse,
  StartLoadTestRequest,
  StopLoadTestRequest,
  TelemetryMetricsResponse,
  UpdateDomainConfigRequest,
  UpdateRuntimeConfigRequest,
  UpdateRuntimeConfigResponse,
} from '@/types/admin'

async function downloadAuthenticatedFile(
  path: string,
  filename: string,
  options: {
    query?: Record<string, string | number | boolean | undefined | null>
    accept?: string
  } = {},
): Promise<void> {
  let url = `/api/admin${path}`
  if (options.query) {
    const params = new URLSearchParams()
    for (const [k, v] of Object.entries(options.query)) {
      if (v !== undefined && v !== null && v !== '') {
        params.set(k, String(v))
      }
    }
    const qs = params.toString()
    if (qs) url += `?${qs}`
  }

  const token = getStoredToken()
  const headers: Record<string, string> = {
    Accept: options.accept ?? '*/*',
  }
  if (token) {
    headers.Authorization = `Bearer ${token}`
  }

  const res = await fetch(url, {
    method: 'GET',
    headers,
  })
  if (!res.ok) {
    let msg = `导出失败 (HTTP ${res.status})`
    try {
      const data = (await res.json()) as { error?: string }
      if (data?.error) msg = data.error
    } catch {
      // ignore non-json error body
    }
    throw new ApiError(res.status, msg)
  }

  const blob = await res.blob()
  const objectUrl = URL.createObjectURL(blob)
  try {
    const a = document.createElement('a')
    a.href = objectUrl
    a.download = filename
    document.body.appendChild(a)
    a.click()
    a.remove()
  } finally {
    URL.revokeObjectURL(objectUrl)
  }
}

// ===== Auth =====
export function loginAdmin(req: LoginRequest) {
  return apiRequest<LoginResponse>('/login', {
    method: 'POST',
    body: req,
    skipAuthRedirect: true,
  })
}

export function logoutAdmin() {
  return apiRequest<{ ok: boolean }>('/logout', {
    method: 'POST',
    skipAuthRedirect: true,
  })
}

export function getAdminMe() {
  return apiRequest<AdminMeResponse>('/me')
}

// ===== Dashboard =====
export function getDashboardOverview(days = 7) {
  return apiRequest<DashboardOverviewResponse>('/dashboard/overview', {
    query: { days },
  })
}

export function getDashboardBalance() {
  return apiRequest<DashboardBalanceResponse>('/dashboard/balance')
}

// ===== Players =====
export interface PlayersQuery {
  q?: string
  status?: string
  online_only?: boolean
  sort?: string
  page?: number
  page_size?: number
}

export function listPlayers(query: PlayersQuery) {
  return apiRequest<PaginatedResponse<PlayerSummary>>('/players', {
    query: {
      q: query.q,
      status: query.status,
      online_only: query.online_only ? 'true' : undefined,
      sort: query.sort,
      page: query.page ?? 1,
      page_size: query.page_size ?? 20,
    },
  })
}

export function getPlayerDetail(uid: string) {
  return apiRequest<PlayerDetailResponse>(`/players/${encodeURIComponent(uid)}`)
}

export function adjustPlayerCoins(uid: string, req: AdjustCoinsRequest) {
  return apiRequest<AdjustCoinsResponse>(`/players/${encodeURIComponent(uid)}/coins`, {
    method: 'POST',
    body: req,
  })
}

export function setPlayerCharacter(uid: string, req: SetCharacterRequest) {
  return apiRequest<SetCharacterResponse>(`/players/${encodeURIComponent(uid)}/characters`, {
    method: 'POST',
    body: req,
  })
}

export function banPlayer(uid: string, req: BanPlayerRequest) {
  return apiRequest<BanPlayerResponse>(`/players/${encodeURIComponent(uid)}/ban`, {
    method: 'POST',
    body: req,
  })
}

// ===== Rooms & Matches =====
export function listRooms() {
  return apiRequest<AdminRoomsResponse>('/rooms')
}

export function forceCloseRoom(roomId: number | string, reason: string) {
  return apiRequest<CloseRoomResponse>(`/rooms/${encodeURIComponent(String(roomId))}/close`, {
    method: 'POST',
    body: { reason },
  })
}

export function executeRoomGM(roomId: number | string, req: GMCommandRequest) {
  return apiRequest<GMCommandResponse>(`/rooms/${encodeURIComponent(String(roomId))}/gm`, {
    method: 'POST',
    body: req,
  })
}

// ===== Seed Topology Lab (M5-P1) =====
export function inspectSeed(seed: string | number) {
  return apiRequest<SeedInspectResult>('/seed/inspect', {
    method: 'POST',
    body: { seed: String(seed).trim() },
  })
}

export function benchmarkSeeds(startSeed: string | number, count: number) {
  return apiRequest<SeedBenchmarkResult>('/seed/benchmark', {
    method: 'POST',
    body: { start_seed: String(startSeed).trim(), count },
  })
}

export interface MatchesQuery {
  outcome?: string
  boss_id?: string
  uid?: string
  seed?: string
  page?: number
  page_size?: number
}

export function listMatches(query: MatchesQuery) {
  return apiRequest<PaginatedResponse<MatchSummary>>('/matches', {
    query: {
      outcome: query.outcome,
      boss_id: query.boss_id,
      uid: query.uid,
      seed: query.seed,
      page: query.page ?? 1,
      page_size: query.page_size ?? 20,
    },
  })
}

export function getMatchDetail(matchId: string) {
  return apiRequest<MatchDetailResponse>(`/matches/${encodeURIComponent(matchId)}`)
}

// ===== NetEm & Client Telemetry (M5-P2) =====
export function getNetEm() {
  return apiRequest<NetEmResponse>('/netem')
}

export function updateNetEm(req: NetEmUpdateRequest) {
  return apiRequest<NetEmResponse>('/netem', {
    method: 'POST',
    body: req,
  })
}

export interface NetEmMetricsQuery {
  limit?: number
  session_id?: string
}

export function getNetEmMetrics(query: NetEmMetricsQuery = {}) {
  return apiRequest<TelemetryMetricsResponse>('/netem/metrics', {
    query: {
      limit: query.limit ?? 500,
      session_id: query.session_id?.trim() || undefined,
    },
  })
}

export function downloadNetEmMetricsCsv(query: NetEmMetricsQuery = {}): Promise<void> {
  return downloadAuthenticatedFile('/netem/metrics', 'netem-telemetry.csv', {
    query: {
      format: 'csv',
      session_id: query.session_id?.trim() || undefined,
      limit: query.limit,
    },
    accept: 'text/csv',
  })
}

export function clearNetEmMetrics(reason: string) {
  return apiRequest<ClearTelemetryResponse>('/netem/metrics', {
    method: 'DELETE',
    query: { reason },
    body: { reason },
  })
}

// ===== Runtime Config & Full 5-Domain Studio (M5-P1) =====
export function getRuntimeConfig() {
  return apiRequest<AdminConfigResponse>('/config')
}

export function updateRuntimeGlobalConfig(req: UpdateRuntimeConfigRequest) {
  return apiRequest<UpdateRuntimeConfigResponse>('/config/runtime/global', {
    method: 'PUT',
    body: req,
  })
}

export function resetRuntimeGlobalConfig(reason?: string) {
  return apiRequest<UpdateRuntimeConfigResponse>('/config/runtime/global', {
    method: 'DELETE',
    query: reason ? { reason } : undefined,
  })
}

export function updateDomainConfig(scope: ConfigScope, key: string, req: UpdateDomainConfigRequest) {
  return apiRequest<AdminConfigResponse>(
    `/config/${encodeURIComponent(scope)}/${encodeURIComponent(key)}`,
    {
      method: 'PUT',
      body: req,
    },
  )
}

export function deleteDomainConfig(scope: ConfigScope, key: string, reason?: string) {
  return apiRequest<AdminConfigResponse>(
    `/config/${encodeURIComponent(scope)}/${encodeURIComponent(key)}`,
    {
      method: 'DELETE',
      query: reason ? { reason } : undefined,
    },
  )
}

export function resetAllConfigOverrides(reason?: string) {
  return apiRequest<AdminConfigResponse>('/config', {
    method: 'DELETE',
    query: reason ? { reason } : undefined,
  })
}

export function downloadConfigExportPatch(): Promise<void> {
  return downloadAuthenticatedFile('/config/export-patch', 'overrides-patch.json', {
    accept: 'application/json',
  })
}

// ===== Audit Logs =====
export interface AuditLogsQuery {
  operator?: string
  action?: string
  target_type?: string
  target_id?: string
  page?: number
  page_size?: number
}

export function listAuditLogs(query: AuditLogsQuery) {
  return apiRequest<PaginatedResponse<AuditLogItem>>('/audit-logs', {
    query: {
      operator: query.operator,
      action: query.action,
      target_type: query.target_type,
      target_id: query.target_id,
      page: query.page ?? 1,
      page_size: query.page_size ?? 20,
    },
  })
}

// ===== Virtual Room Concurrent Load Test (M5-P2) =====
export function getLoadTestStatus() {
  return apiRequest<LoadTestStatus>('/loadtest/status')
}

export function startLoadTest(req: StartLoadTestRequest) {
  return apiRequest<LoadTestStatus>('/loadtest/start', {
    method: 'POST',
    body: req,
  })
}

export function stopLoadTest(req: StopLoadTestRequest) {
  return apiRequest<LoadTestStatus>('/loadtest/stop', {
    method: 'POST',
    body: req,
  })
}

export function downloadLoadTestCsv(): Promise<void> {
  return downloadAuthenticatedFile('/loadtest/status', 'loadtest-metrics.csv', {
    query: { format: 'csv' },
    accept: 'text/csv',
  })
}
