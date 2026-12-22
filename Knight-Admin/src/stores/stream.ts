import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { getStoredToken } from '@/api/client'
import { updateNetEm } from '@/api/endpoints'
import type { LiveEventPayload, PulseHistoryPoint, PulsePayload } from '@/types/admin'
import { formatTimeOnly } from '@/utils/format'

const MAX_PULSE_HISTORY = 60
const MAX_EVENTS = 120

export type StreamState = 'disconnected' | 'connecting' | 'connected' | 'reconnecting'

export interface FeedEvent extends LiveEventPayload {
  id: number
}

let eventCounter = 1

export const useStreamStore = defineStore('stream', () => {
  const status = ref<StreamState>('disconnected')
  const latestPulse = ref<PulsePayload | null>(null)
  const pulseHistory = ref<PulseHistoryPoint[]>([])
  const events = ref<FeedEvent[]>([])
  const feedPaused = ref(false)
  const resettingNetEm = ref(false)
  const lastEventAt = ref<number | null>(null)

  let source: EventSource | null = null
  let reconnectTimer: number | null = null

  const isNetEmActive = computed(() => {
    const n = latestPulse.value?.netem
    if (!n) return false
    return Boolean(n.enabled || n.delay_ms > 0 || n.jitter_ms > 0 || n.loss_percent > 0)
  })

  const isNetEmSevere = computed(() => {
    const n = latestPulse.value?.netem
    if (!n) return false
    return n.delay_ms >= 150 || n.loss_percent >= 3
  })

  function pushPulse(data: PulsePayload) {
    latestPulse.value = data
    lastEventAt.value = Date.now()

    const tsMs =
      typeof data.ts === 'number'
        ? data.ts < 1e12
          ? data.ts * 1000
          : data.ts
        : Date.parse(String(data.ts)) || Date.now()

    const point: PulseHistoryPoint = {
      timeLabel: formatTimeOnly(tsMs),
      tsMs,
      avgMs: Number(data.tick?.avg_ms ?? 0),
      p95Ms: Number(data.tick?.p95_ms ?? 0),
      p99Ms: Number(data.tick?.p99_ms ?? 0),
      maxMs: Number(data.tick?.max_ms ?? 0),
      unitCount: Number(data.tick?.unit_count ?? 0),
      goroutines: Number(data.goroutines ?? 0),
      queueDepth: Number(data.netem?.queue_depth ?? 0),
      lossPercent: Number(data.netem?.loss_percent ?? 0),
      delayMs: Number(data.netem?.delay_ms ?? 0),
      droppedLoss: Number(data.netem?.dropped_loss ?? 0),
      totalPackets: Number(data.netem?.total_packets ?? 0),
    }

    const next = [...pulseHistory.value, point]
    if (next.length > MAX_PULSE_HISTORY) {
      next.splice(0, next.length - MAX_PULSE_HISTORY)
    }
    pulseHistory.value = next
  }

  function pushEvent(data: LiveEventPayload) {
    lastEventAt.value = Date.now()
    if (feedPaused.value) return
    const item: FeedEvent = {
      ...data,
      id: eventCounter++,
    }
    events.value = [item, ...events.value].slice(0, MAX_EVENTS)
  }

  function clearEvents() {
    events.value = []
  }

  function connect() {
    const token = getStoredToken()
    if (!token) return
    disconnect()

    status.value = 'connecting'
    const url = `/api/admin/stream/events?token=${encodeURIComponent(token)}`
    const es = new EventSource(url)
    source = es

    es.onopen = () => {
      status.value = 'connected'
    }

    es.addEventListener('pulse', (ev: MessageEvent) => {
      try {
        const payload = JSON.parse(ev.data) as PulsePayload
        status.value = 'connected'
        pushPulse(payload)
      } catch {
        // Ignore malformed frame
      }
    })

    es.addEventListener('event', (ev: MessageEvent) => {
      try {
        const payload = JSON.parse(ev.data) as LiveEventPayload
        pushEvent(payload)
      } catch {
        // Ignore malformed frame
      }
    })

    es.onerror = () => {
      if (source !== es) return
      status.value = 'reconnecting'
      if (es.readyState === EventSource.CLOSED) {
        scheduleReconnect()
      }
    }
  }

  function scheduleReconnect() {
    if (reconnectTimer !== null) return
    reconnectTimer = window.setTimeout(() => {
      reconnectTimer = null
      if (getStoredToken()) {
        connect()
      }
    }, 3000)
  }

  function disconnect() {
    if (reconnectTimer !== null) {
      window.clearTimeout(reconnectTimer)
      reconnectTimer = null
    }
    if (source) {
      source.close()
      source = null
    }
    status.value = 'disconnected'
  }

  async function quickResetNetEm() {
    resettingNetEm.value = true
    try {
      const res = await updateNetEm({
        delay_ms: 0,
        jitter_ms: 0,
        loss_percent: 0,
        direction: 'both',
        reason: '顶栏一键归零复位',
      })
      if (latestPulse.value) {
        latestPulse.value = {
          ...latestPulse.value,
          netem: {
            ...latestPulse.value.netem,
            enabled: res.enabled,
            delay_ms: res.config.delay_ms,
            jitter_ms: res.config.jitter_ms,
            loss_percent: res.config.loss_percent,
            direction: res.config.direction,
          },
        }
      }
      return res
    } finally {
      resettingNetEm.value = false
    }
  }

  return {
    status,
    latestPulse,
    pulseHistory,
    events,
    feedPaused,
    resettingNetEm,
    lastEventAt,
    isNetEmActive,
    isNetEmSevere,
    connect,
    disconnect,
    clearEvents,
    quickResetNetEm,
  }
})
