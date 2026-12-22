import { apiRequest } from './client'
import type {
  AdjustCoinsRequest,
  AdjustCoinsResponse,
  AdminConfigResponse,
  AdminMeResponse,
  AdminRoomsResponse,
  AuditLogItem,
  BanPlayerRequest,
  BanPlayerResponse,
  CloseRoomResponse,
  DashboardBalanceResponse,
  DashboardOverviewResponse,
  LoginRequest,
  LoginResponse,
  MatchDetailResponse,
  MatchSummary,
  NetEmResponse,
  NetEmUpdateRequest,
  PaginatedResponse,
  PlayerDetailResponse,
  PlayerSummary,
  SetCharacterRequest,
  SetCharacterResponse,
  UpdateRuntimeConfigRequest,
  UpdateRuntimeConfigResponse,
} from '@/types/admin'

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

// ===== NetEm =====
export function getNetEm() {
  return apiRequest<NetEmResponse>('/netem')
}

export function updateNetEm(req: NetEmUpdateRequest) {
  return apiRequest<NetEmResponse>('/netem', {
    method: 'POST',
    body: req,
  })
}

// ===== Runtime Config =====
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
