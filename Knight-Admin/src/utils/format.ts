export function formatDateTime(input?: string | number | null): string {
  if (input === undefined || input === null || input === '') return '—'
  const date = typeof input === 'number' ? new Date(input < 1e12 ? input * 1000 : input) : new Date(input)
  if (Number.isNaN(date.getTime())) return String(input)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
}

export function formatTimeOnly(input?: string | number | null): string {
  if (input === undefined || input === null || input === '') return '--:--:--'
  const date = typeof input === 'number' ? new Date(input < 1e12 ? input * 1000 : input) : new Date(input)
  if (Number.isNaN(date.getTime())) return '--:--:--'
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
}

export function formatDuration(seconds?: number | null): string {
  if (seconds === undefined || seconds === null || Number.isNaN(seconds)) return '—'
  const s = Math.max(0, Math.floor(seconds))
  const m = Math.floor(s / 60)
  const rem = s % 60
  if (m >= 60) {
    const h = Math.floor(m / 60)
    const rm = m % 60
    return `${h}h ${String(rm).padStart(2, '0')}m ${String(rem).padStart(2, '0')}s`
  }
  return `${String(m).padStart(2, '0')}:${String(rem).padStart(2, '0')}`
}

export function formatPercent(ratio?: number | null, digits = 1): string {
  if (ratio === undefined || ratio === null || Number.isNaN(ratio)) return '0.0%'
  // Accept both 0..1 ratio or 0..100 percentage defensively: values > 1 treated as already percent
  const pct = ratio > 1 ? ratio : ratio * 100
  return `${pct.toFixed(digits)}%`
}

export function formatNumber(n?: number | null, digits = 0): string {
  if (n === undefined || n === null || Number.isNaN(n)) return '0'
  return n.toLocaleString('en-US', {
    minimumFractionDigits: digits,
    maximumFractionDigits: digits,
  })
}

export function isVictoryOutcome(outcome?: number | string | null): boolean {
  if (outcome === undefined || outcome === null) return false
  if (typeof outcome === 'number') return outcome === 1
  const lower = String(outcome).trim().toLowerCase()
  return lower === '1' || lower === 'victory' || lower === 'win' || lower === 'cleared'
}

export function parseJsonSafe(raw: unknown): Record<string, unknown> | null {
  if (raw === null || raw === undefined || raw === '') return null
  if (typeof raw === 'object' && !Array.isArray(raw)) {
    return raw as Record<string, unknown>
  }
  if (typeof raw === 'string') {
    try {
      const parsed = JSON.parse(raw)
      if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
        return parsed as Record<string, unknown>
      }
      return { value: parsed }
    } catch {
      return { raw }
    }
  }
  return { value: raw }
}

export interface DiffEntry {
  key: string
  before: string
  after: string
  changed: boolean
}

export function computeJsonDiff(beforeRaw: unknown, afterRaw: unknown): DiffEntry[] {
  const beforeObj = parseJsonSafe(beforeRaw) ?? {}
  const afterObj = parseJsonSafe(afterRaw) ?? {}
  const keys = Array.from(new Set([...Object.keys(beforeObj), ...Object.keys(afterObj)])).sort()
  return keys.map((key) => {
    const bVal = key in beforeObj ? JSON.stringify(beforeObj[key]) : '—'
    const aVal = key in afterObj ? JSON.stringify(afterObj[key]) : '—'
    return {
      key,
      before: bVal,
      after: aVal,
      changed: bVal !== aVal,
    }
  })
}

export function prettyJson(raw: unknown): string {
  if (raw === null || raw === undefined || raw === '') return 'null'
  if (typeof raw === 'string') {
    try {
      return JSON.stringify(JSON.parse(raw), null, 2)
    } catch {
      return raw
    }
  }
  try {
    return JSON.stringify(raw, null, 2)
  } catch {
    return String(raw)
  }
}
