<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import type { EChartsOption } from 'echarts'
import {
  Activity,
  AlertOctagon,
  Boxes,
  Cpu,
  Download,
  Gauge,
  ImageDown,
  Play,
  RefreshCw,
  Square,
  Timer,
  Users,
} from 'lucide-vue-next'
import {
  downloadLoadTestCsv,
  getLoadTestStatus,
  startLoadTest,
  stopLoadTest,
} from '@/api/endpoints'
import { useToastStore } from '@/stores/toast'
import type { LoadTestPoint, LoadTestStatus } from '@/types/admin'
import { formatDateTime, formatDuration, formatNumber } from '@/utils/format'
import EChartBox from '@/components/common/EChartBox.vue'
import StateBanner from '@/components/common/StateBanner.vue'
import ConfirmReasonModal from '@/components/common/ConfirmReasonModal.vue'

const toast = useToastStore()

const ROOM_PRESETS = [8, 16, 32, 64]
const DURATION_PRESETS = [15, 30, 60, 120]

const form = reactive({
  rooms: 16,
  players_per_room: 4,
  duration_sec: 30,
})

const loading = ref(true)
const errorMsg = ref('')
const status = ref<LoadTestStatus | null>(null)
const exportingCsv = ref(false)
const submitting = ref(false)

type ModalKind = 'start' | 'stop'
const modalKind = ref<ModalKind | null>(null)

const chartRef = ref<InstanceType<typeof EChartBox> | null>(null)

// 1s live polling while status.running === true
let pollTimer: ReturnType<typeof setInterval> | null = null
let pollInFlight = false
let wasRunning = false

function stopPolling() {
  if (pollTimer !== null) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

function startPolling() {
  if (pollTimer !== null) return
  pollTimer = setInterval(() => {
    void fetchStatus(true)
  }, 1000)
}

async function fetchStatus(silent = false) {
  if (pollInFlight) return
  pollInFlight = true
  if (!silent) {
    loading.value = true
    errorMsg.value = ''
  }
  try {
    const res = await getLoadTestStatus()
    const previouslyRunning = wasRunning
    wasRunning = Boolean(res.running)
    status.value = res
    errorMsg.value = ''

    if (res.running) {
      startPolling()
    } else {
      stopPolling()
      if (previouslyRunning && silent) {
        const ptCount = res.points?.length ?? 0
        toast.success(`并发压测已结束，共采集 ${ptCount} 个时序采样点`)
      }
    }
  } catch (err) {
    const msg = err instanceof Error ? err.message : '获取并发压测状态失败'
    if (!silent) {
      errorMsg.value = msg
    }
  } finally {
    pollInFlight = false
    if (!silent) {
      loading.value = false
    }
  }
}

const isRunning = computed(() => Boolean(status.value?.running))
const points = computed<LoadTestPoint[]>(() => status.value?.points ?? [])

const latestPoint = computed<LoadTestPoint | null>(() => {
  const list = points.value
  return list.length > 0 ? list[list.length - 1] : null
})

const progressPercent = computed(() => {
  const s = status.value
  if (!s || !s.duration_sec) return 0
  if (!s.running && s.finished_at && s.elapsed_sec >= s.duration_sec) return 100
  return Math.min(100, Math.max(0, Math.round((s.elapsed_sec / s.duration_sec) * 100)))
})

const estimatedPlayers = computed(() => {
  const r = Number.isFinite(form.rooms) ? Math.max(0, Math.floor(form.rooms)) : 0
  const p = Number.isFinite(form.players_per_room) ? Math.max(0, Math.floor(form.players_per_room)) : 0
  return r * p
})

const tickSeverityClass = computed(() => {
  const p99 = latestPoint.value?.tick_p99_ms ?? 0
  const avg = latestPoint.value?.tick_avg_ms ?? 0
  if (p99 >= 30 || avg >= 28) return 'text-hp'
  if (p99 >= 20 || avg >= 18) return 'text-gold'
  return 'text-healthy'
})

const tickCardBorderClass = computed(() => {
  const p99 = latestPoint.value?.tick_p99_ms ?? 0
  if (p99 >= 30) return 'border-hp/60'
  if (p99 >= 20) return 'border-gold/50'
  return ''
})

const tickBudgetBadge = computed(() => {
  const pt = latestPoint.value
  if (!pt) return { label: '等待采样', cls: 'text-slate-400 bg-obsidian border-border' }
  if (pt.tick_p99_ms >= 33.3) return { label: '超过 33.3ms 预算', cls: 'text-hp bg-hp/15 border-hp/40' }
  if (pt.tick_p99_ms >= 25) return { label: '接近 33.3ms 阈值', cls: 'text-gold bg-gold/15 border-gold/40' }
  return { label: '30Hz 稳态充裕', cls: 'text-healthy bg-healthy/15 border-healthy/30' }
})

const validationError = computed(() => {
  if (!Number.isInteger(form.rooms) || form.rooms < 1 || form.rooms > 64) {
    return '虚拟房间数必须为 1 ~ 64 的整数'
  }
  if (
    !Number.isInteger(form.players_per_room) ||
    form.players_per_room < 1 ||
    form.players_per_room > 4
  ) {
    return '每房虚拟玩家数必须为 1 ~ 4 的整数'
  }
  if (!Number.isInteger(form.duration_sec) || form.duration_sec < 10 || form.duration_sec > 300) {
    return '压测持续时长必须在 10 ~ 300 秒之间'
  }
  return ''
})

function openStartModal() {
  if (validationError.value) {
    toast.error(validationError.value)
    return
  }
  modalKind.value = 'start'
}

function openStopModal() {
  modalKind.value = 'stop'
}

async function handleConfirmModal(reason: string) {
  if (!modalKind.value) return
  submitting.value = true
  try {
    if (modalKind.value === 'start') {
      const res = await startLoadTest({
        rooms: Math.floor(form.rooms),
        players_per_room: Math.floor(form.players_per_room),
        duration_sec: Math.floor(form.duration_sec),
        reason,
      })
      status.value = res
      wasRunning = Boolean(res.running)
      if (res.running) startPolling()
      toast.success(
        `已启动虚拟房间并发压测：${res.rooms} 房 × ${res.players_per_room} 人，持续 ${res.duration_sec}s`,
      )
    } else {
      const res = await stopLoadTest({ reason })
      status.value = res
      wasRunning = Boolean(res.running)
      stopPolling()
      toast.warning('已紧急停止并发压测并清理全部虚拟房间')
    }
    modalKind.value = null
  } catch (err) {
    toast.error(err instanceof Error ? err.message : '操作并发压测失败')
    await fetchStatus(true)
  } finally {
    submitting.value = false
  }
}

async function handleExportCsv() {
  exportingCsv.value = true
  try {
    await downloadLoadTestCsv()
    toast.success('已导出压测时序数据 loadtest-metrics.csv')
  } catch (err) {
    toast.error(err instanceof Error ? err.message : '导出压测 CSV 失败')
  } finally {
    exportingCsv.value = false
  }
}

function handleExportPng() {
  const url = chartRef.value?.getDataURL({
    type: 'png',
    pixelRatio: 2,
    backgroundColor: '#161B22',
  })
  if (!url) {
    toast.error('压测曲线尚未就绪')
    return
  }
  const a = document.createElement('a')
  a.href = url
  const rooms = status.value?.rooms ?? form.rooms
  const ppr = status.value?.players_per_room ?? form.players_per_room
  a.download = `loadtest-tick-curve-${rooms}r-${ppr}p.png`
  document.body.appendChild(a)
  a.click()
  a.remove()
  toast.success('已导出并发压测曲线 PNG')
}

const chartOption = computed<EChartsOption>(() => {
  const list = points.value
  const xLabels = list.map((p) => `${p.elapsed_sec}s`)
  const maxTickVal = list.reduce(
    (m, p) => Math.max(m, p.tick_p99_ms ?? 0, p.tick_p95_ms ?? 0, p.tick_avg_ms ?? 0),
    0,
  )
  const leftMax = Math.max(36, Math.ceil((maxTickVal * 1.15) / 5) * 5)

  return {
    backgroundColor: 'transparent',
    tooltip: {
      trigger: 'axis',
      backgroundColor: '#0D1117',
      borderColor: '#2A313C',
      textStyle: { color: '#E6EDF3', fontSize: 12 },
      formatter(params: unknown) {
        const items = Array.isArray(params) ? params : [params]
        const first = items[0] as { dataIndex?: number } | undefined
        const idx = first?.dataIndex ?? -1
        const pt = idx >= 0 ? list[idx] : undefined
        if (!pt) return ''
        const lines = [
          `<div style="font-family: ui-monospace, monospace; margin-bottom: 4px; color: #F2B84B; font-weight: 600;">T+${pt.elapsed_sec}s · ${pt.active_rooms} 房 · ${pt.goroutines} goroutines</div>`,
          `<div><span style="color:#58A6FF;">●</span> Tick Avg: <b>${pt.tick_avg_ms.toFixed(2)} ms</b></div>`,
          `<div><span style="color:#F2B84B;">●</span> Tick P95: <b>${pt.tick_p95_ms.toFixed(2)} ms</b></div>`,
          `<div><span style="color:#E5534B;">●</span> Tick P99: <b>${pt.tick_p99_ms.toFixed(2)} ms</b> (Max ${pt.tick_max_ms.toFixed(2)} ms)</div>`,
          `<div><span style="color:#39C5CF;">●</span> 模拟实体总数: <b>${pt.total_entities}</b></div>`,
          `<div style="color:${pt.overrun_total > 0 ? '#E5534B' : '#94A3B8'};">累计 Overrun: <b>${pt.overrun_total}</b></div>`,
        ]
        return lines.join('')
      },
    },
    legend: {
      top: 0,
      right: 0,
      textStyle: { color: '#94A3B8', fontSize: 11 },
    },
    grid: { top: 40, left: 52, right: 56, bottom: 28 },
    xAxis: {
      type: 'category',
      data: xLabels,
      axisLine: { lineStyle: { color: '#2A313C' } },
      axisLabel: { color: '#64748B', fontSize: 10 },
    },
    yAxis: [
      {
        type: 'value',
        name: 'Tick (ms)',
        min: 0,
        max: leftMax,
        nameTextStyle: { color: '#94A3B8', fontSize: 10 },
        splitLine: { lineStyle: { color: '#1F2630' } },
        axisLabel: { color: '#94A3B8', fontSize: 10 },
      },
      {
        type: 'value',
        name: 'Entities',
        min: 0,
        nameTextStyle: { color: '#39C5CF', fontSize: 10 },
        splitLine: { show: false },
        axisLabel: { color: '#39C5CF', fontSize: 10 },
      },
    ],
    series: [
      {
        name: 'Tick Avg (ms)',
        type: 'line',
        smooth: true,
        showSymbol: list.length <= 25,
        symbolSize: 5,
        itemStyle: { color: '#58A6FF' },
        lineStyle: { color: '#58A6FF', width: 2 },
        areaStyle: { color: 'rgba(88, 166, 255, 0.08)' },
        data: list.map((p) => Number(p.tick_avg_ms.toFixed(3))),
      },
      {
        name: 'Tick P95 (ms)',
        type: 'line',
        smooth: true,
        showSymbol: false,
        itemStyle: { color: '#F2B84B' },
        lineStyle: { color: '#F2B84B', width: 2 },
        data: list.map((p) => Number(p.tick_p95_ms.toFixed(3))),
      },
      {
        name: 'Tick P99 (ms)',
        type: 'line',
        smooth: true,
        showSymbol: list.length <= 25,
        symbolSize: 5,
        itemStyle: { color: '#E5534B' },
        lineStyle: { color: '#E5534B', width: 2 },
        markLine: {
          silent: true,
          symbol: 'none',
          label: {
            formatter: '33.3ms (30Hz 预算红线)',
            color: '#E5534B',
            fontSize: 10,
            position: 'insideEndTop',
          },
          lineStyle: { color: '#E5534B', type: 'dashed', width: 1.5 },
          data: [{ yAxis: 33.3 }],
        },
        data: list.map((p) => Number(p.tick_p99_ms.toFixed(3))),
      },
      {
        name: 'Total Entities',
        type: 'line',
        yAxisIndex: 1,
        smooth: false,
        showSymbol: false,
        itemStyle: { color: '#39C5CF' },
        lineStyle: { color: '#39C5CF', width: 2, type: 'dashed' },
        data: list.map((p) => p.total_entities),
      },
    ],
  }
})

watch(isRunning, (running) => {
  if (running) startPolling()
  else stopPolling()
})

onMounted(() => {
  void fetchStatus(false)
})

onUnmounted(() => {
  stopPolling()
})
</script>

<template>
  <div class="space-y-4">
    <StateBanner v-if="errorMsg && !status" mode="error" :title="errorMsg" @retry="fetchStatus(false)" />

    <!-- Parameter & Control Panel -->
    <div class="ops-card p-5 space-y-5">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 class="text-sm font-bold text-slate-100 flex items-center gap-2">
            <Gauge class="w-4 h-4 text-gold" />
            <span>虚拟房间并发压测控制台</span>
            <span
              v-if="isRunning"
              class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded text-[11px] font-mono bg-hp/20 text-hp border border-hp/40"
            >
              <span class="w-1.5 h-1.5 rounded-full bg-hp animate-ping" />
              RUNNING · 1s 轮询中
            </span>
            <span
              v-else-if="points.length > 0"
              class="px-2 py-0.5 rounded text-[11px] font-mono bg-healthy/15 text-healthy border border-healthy/30"
            >
              COMPLETED
            </span>
            <span
              v-else
              class="px-2 py-0.5 rounded text-[11px] font-mono bg-obsidian text-slate-400 border border-border"
            >
              IDLE
            </span>
          </h2>
          <p class="text-[11px] text-slate-500 mt-0.5">
            在服务端内部向 <code class="font-mono text-energy">tick.Runner</code> 挂载模拟战斗房并注入移动/射击输入，实时监测 30Hz 主循环稳定性
          </p>
        </div>

        <div class="flex items-center gap-2">
          <button
            type="button"
            class="ops-btn-ghost text-xs"
            :disabled="loading"
            @click="fetchStatus(false)"
          >
            <RefreshCw class="w-3.5 h-3.5" :class="loading ? 'animate-spin' : ''" />
            刷新状态
          </button>
          <button
            v-if="isRunning"
            type="button"
            class="ops-btn bg-hp text-white hover:bg-red-500 font-semibold text-xs shadow-sm"
            @click="openStopModal"
          >
            <Square class="w-3.5 h-3.5 fill-current" />
            紧急停止压测
          </button>
          <button
            v-else
            type="button"
            class="ops-btn-gold text-xs"
            :disabled="Boolean(validationError)"
            @click="openStartModal"
          >
            <Play class="w-3.5 h-3.5 fill-current" />
            启动并发压测
          </button>
        </div>
      </div>

      <!-- Parameter Inputs -->
      <div class="grid grid-cols-1 lg:grid-cols-3 gap-4">
        <!-- Virtual Rooms (1..64) -->
        <div class="p-3.5 rounded-lg bg-obsidian border border-border space-y-2.5">
          <div class="flex items-center justify-between text-xs">
            <label class="text-slate-300 font-medium flex items-center gap-1.5">
              <Boxes class="w-3.5 h-3.5 text-gold" />
              虚拟房间数 (Rooms)
            </label>
            <span class="font-mono tabular-nums text-gold font-bold">{{ form.rooms }} 房</span>
          </div>
          <div class="flex items-center gap-2.5">
            <input
              v-model.number="form.rooms"
              type="range"
              min="1"
              max="64"
              step="1"
              :disabled="isRunning"
              class="flex-1 accent-gold disabled:opacity-45"
            />
            <input
              v-model.number="form.rooms"
              type="number"
              min="1"
              max="64"
              :disabled="isRunning"
              class="ops-input w-20 text-xs font-mono tabular-nums text-right"
            />
          </div>
          <div class="flex items-center gap-1.5">
            <span class="text-[10px] text-slate-500 mr-1">快捷档位</span>
            <button
              v-for="preset in ROOM_PRESETS"
              :key="preset"
              type="button"
              :disabled="isRunning"
              class="px-2 py-0.5 rounded text-[11px] font-mono tabular-nums border transition-colors disabled:opacity-45"
              :class="
                form.rooms === preset
                  ? 'bg-gold/20 border-gold text-gold font-semibold'
                  : 'bg-panel border-border text-slate-400 hover:text-slate-200'
              "
              @click="form.rooms = preset"
            >
              {{ preset }}
            </button>
          </div>
        </div>

        <!-- Players per Room (1..4) -->
        <div class="p-3.5 rounded-lg bg-obsidian border border-border space-y-2.5">
          <div class="flex items-center justify-between text-xs">
            <label class="text-slate-300 font-medium flex items-center gap-1.5">
              <Users class="w-3.5 h-3.5 text-shield" />
              每房虚拟玩家数
            </label>
            <span class="font-mono tabular-nums text-shield font-bold">
              {{ form.players_per_room }} 人 / 房
            </span>
          </div>
          <div class="grid grid-cols-4 gap-2 pt-0.5">
            <button
              v-for="n in [1, 2, 3, 4]"
              :key="n"
              type="button"
              :disabled="isRunning"
              class="py-2 rounded-md text-xs font-mono tabular-nums border transition-colors disabled:opacity-45"
              :class="
                form.players_per_room === n
                  ? 'bg-shield/20 border-shield text-shield font-bold'
                  : 'bg-panel border-border text-slate-300 hover:border-slate-500'
              "
              @click="form.players_per_room = n"
            >
              {{ n }} 人
            </button>
          </div>
          <div class="text-[11px] font-mono tabular-nums text-slate-500">
            预计虚拟玩家总数：<span class="text-slate-200 font-semibold">{{ estimatedPlayers }}</span> 人（另含怪物与弹道实体）
          </div>
        </div>

        <!-- Duration (10..300s) -->
        <div class="p-3.5 rounded-lg bg-obsidian border border-border space-y-2.5">
          <div class="flex items-center justify-between text-xs">
            <label class="text-slate-300 font-medium flex items-center gap-1.5">
              <Timer class="w-3.5 h-3.5 text-energy" />
              压测持续时长 (Duration)
            </label>
            <span class="font-mono tabular-nums text-energy font-bold">{{ form.duration_sec }}s</span>
          </div>
          <div class="flex items-center gap-2.5">
            <input
              v-model.number="form.duration_sec"
              type="range"
              min="10"
              max="300"
              step="5"
              :disabled="isRunning"
              class="flex-1 accent-energy disabled:opacity-45"
            />
            <input
              v-model.number="form.duration_sec"
              type="number"
              min="10"
              max="300"
              :disabled="isRunning"
              class="ops-input w-20 text-xs font-mono tabular-nums text-right"
            />
          </div>
          <div class="flex items-center gap-1.5">
            <span class="text-[10px] text-slate-500 mr-1">常用时长</span>
            <button
              v-for="sec in DURATION_PRESETS"
              :key="sec"
              type="button"
              :disabled="isRunning"
              class="px-2 py-0.5 rounded text-[11px] font-mono tabular-nums border transition-colors disabled:opacity-45"
              :class="
                form.duration_sec === sec
                  ? 'bg-energy/20 border-energy text-energy font-semibold'
                  : 'bg-panel border-border text-slate-400 hover:text-slate-200'
              "
              @click="form.duration_sec = sec"
            >
              {{ sec }}s
            </button>
          </div>
        </div>
      </div>

      <div v-if="validationError" class="text-xs text-hp font-medium">
        {{ validationError }}
      </div>

      <!-- Progress Bar -->
      <div
        v-if="status && (status.running || points.length > 0)"
        class="p-3.5 rounded-lg bg-obsidian border border-border space-y-2"
      >
        <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
          <div class="flex flex-wrap items-center gap-3 font-mono tabular-nums">
            <span class="text-slate-300 font-semibold">
              压测进度：{{ status.elapsed_sec }}s / {{ status.duration_sec }}s ({{ progressPercent }}%)
            </span>
            <span v-if="status.running" class="text-gold">
              剩余 {{ formatDuration(status.remaining_sec) }}
            </span>
            <span v-else-if="status.finished_at" class="text-healthy">
              完成于 {{ formatDateTime(status.finished_at) }}
            </span>
          </div>
          <div class="text-[11px] font-mono tabular-nums text-slate-500">
            配置：{{ status.rooms }} 房 × {{ status.players_per_room }} 人
            <span v-if="status.started_at"> · 启动于 {{ formatDateTime(status.started_at) }}</span>
          </div>
        </div>
        <div class="w-full h-2 rounded-full bg-panel overflow-hidden border border-border/60">
          <div
            class="h-full rounded-full transition-all duration-500"
            :class="status.running ? 'bg-gradient-to-r from-shield via-energy to-gold' : 'bg-healthy'"
            :style="{ width: `${progressPercent}%` }"
          />
        </div>
      </div>
    </div>

    <!-- 4 KPI Cards -->
    <div class="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-3.5">
      <!-- KPI 1: Active Virtual Rooms -->
      <div class="ops-card p-4 space-y-1.5">
        <div class="flex items-center justify-between text-xs text-slate-400">
          <span>活跃虚拟房间</span>
          <Boxes class="w-4 h-4 text-gold" />
        </div>
        <div class="flex items-baseline gap-2">
          <span class="text-2xl font-bold font-mono tabular-nums text-gold">
            {{ formatNumber(status?.active_rooms ?? 0) }}
          </span>
          <span class="text-xs font-mono tabular-nums text-slate-500">
            / 目标 {{ status?.rooms ?? form.rooms }} 房
          </span>
        </div>
        <div class="text-[11px] text-slate-500">
          每房 {{ status?.players_per_room ?? form.players_per_room }} 名模拟玩家
        </div>
      </div>

      <!-- KPI 2: Total Simulated Entities -->
      <div class="ops-card p-4 space-y-1.5">
        <div class="flex items-center justify-between text-xs text-slate-400">
          <span>模拟实体总数</span>
          <Activity class="w-4 h-4 text-energy" />
        </div>
        <div class="flex items-baseline gap-2">
          <span class="text-2xl font-bold font-mono tabular-nums text-energy">
            {{ formatNumber(status?.total_entities ?? latestPoint?.total_entities ?? 0) }}
          </span>
          <span class="text-xs text-slate-500">entities</span>
        </div>
        <div class="text-[11px] text-slate-500">
          包含模拟玩家、怪物与活跃弹道
        </div>
      </div>

      <!-- KPI 3: Latest Tick Avg / P99 ms -->
      <div class="ops-card p-4 space-y-1.5 transition-colors" :class="tickCardBorderClass">
        <div class="flex items-center justify-between text-xs text-slate-400">
          <span>最新 Tick Avg / P99</span>
          <span class="px-1.5 py-0.5 rounded text-[10px] font-mono border" :class="tickBudgetBadge.cls">
            {{ tickBudgetBadge.label }}
          </span>
        </div>
        <div class="flex items-baseline gap-2 font-mono tabular-nums">
          <span class="text-2xl font-bold text-shield">
            {{ latestPoint ? latestPoint.tick_avg_ms.toFixed(2) : '0.00' }}
          </span>
          <span class="text-slate-500 text-xs">/</span>
          <span class="text-xl font-bold" :class="tickSeverityClass">
            {{ latestPoint ? latestPoint.tick_p99_ms.toFixed(2) : '0.00' }}
          </span>
          <span class="text-xs text-slate-500">ms</span>
        </div>
        <div class="text-[11px] font-mono tabular-nums text-slate-500">
          P95 {{ latestPoint ? latestPoint.tick_p95_ms.toFixed(2) : '0.00' }}ms ·
          Max {{ latestPoint ? latestPoint.tick_max_ms.toFixed(2) : '0.00' }}ms (预算 33.3ms)
        </div>
      </div>

      <!-- KPI 4: Overruns & Goroutines -->
      <div class="ops-card p-4 space-y-1.5">
        <div class="flex items-center justify-between text-xs text-slate-400">
          <span>Overruns & Goroutines</span>
          <Cpu class="w-4 h-4 text-purple-300" />
        </div>
        <div class="flex items-baseline gap-3 font-mono tabular-nums">
          <div>
            <span
              class="text-2xl font-bold"
              :class="(latestPoint?.overrun_total ?? 0) > 0 ? 'text-hp' : 'text-healthy'"
            >
              {{ formatNumber(latestPoint?.overrun_total ?? 0) }}
            </span>
            <span class="text-[11px] text-slate-500 ml-1">overruns</span>
          </div>
          <span class="text-slate-600">·</span>
          <div>
            <span class="text-lg font-bold text-purple-300">
              {{ formatNumber(latestPoint?.goroutines ?? 0) }}
            </span>
            <span class="text-[11px] text-slate-500 ml-1">gr</span>
          </div>
        </div>
        <div class="text-[11px] font-mono tabular-nums text-slate-500">
          已采集 {{ points.length }} 个 1Hz 时序点
        </div>
      </div>
    </div>

    <!-- Dual-Axis Tick & Entities Chart -->
    <div class="ops-card p-4 space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 class="text-sm font-semibold text-slate-100">
            服务端 30Hz Tick 稳定性 & 模拟实体规模曲线
          </h3>
          <p class="text-[11px] text-slate-500">
            左轴：Tick Avg / P95 / P99 耗时（含 33.3ms 预算红线）；右轴：全服模拟实体总数（虚线）
          </p>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            class="ops-btn-shield text-xs"
            :disabled="exportingCsv || points.length === 0"
            @click="handleExportCsv"
          >
            <Download class="w-3.5 h-3.5" />
            {{ exportingCsv ? '导出中...' : '导出压测 CSV' }}
          </button>
          <button
            type="button"
            class="ops-btn-gems text-xs"
            :disabled="points.length === 0"
            @click="handleExportPng"
          >
            <ImageDown class="w-3.5 h-3.5" />
            导出曲线 PNG
          </button>
        </div>
      </div>

      <div v-if="points.length > 0">
        <EChartBox ref="chartRef" :option="chartOption" height="320px" />
      </div>

      <div
        v-else
        class="rounded-lg bg-obsidian border border-dashed border-border p-8 text-center space-y-2.5"
      >
        <AlertOctagon class="w-7 h-7 text-slate-500 mx-auto" />
        <div class="text-sm font-medium text-slate-300">
          {{ isRunning ? '压测已启动，正在等待首个 1Hz 采样点...' : '尚未产生压测时序数据' }}
        </div>
        <p class="text-xs text-slate-500 max-w-xl mx-auto leading-relaxed">
          选择虚拟房间数（建议从 8 / 16 / 32 / 64 逐级递增）并点击「启动并发压测」，服务端将自动在
          <code class="font-mono text-energy">tick.Runner</code>
          中运行模拟地牢房间，每秒采样 Tick Avg/P95/P99、Overrun 与 Goroutine 数量，并在结束或停止时自动清理全部压测资源。
        </p>
      </div>
    </div>

    <!-- Confirm Start / Emergency Stop Modal -->
    <ConfirmReasonModal
      :open="modalKind !== null"
      :title="modalKind === 'stop' ? '确认紧急停止并发压测' : '确认启动虚拟房间并发压测'"
      :description="
        modalKind === 'stop'
          ? '将立即终止当前并发压测并释放全部虚拟房间与模拟实体（已采样的时序点保留可供导出 CSV/PNG）。'
          : `将在服务端拉起 ${form.rooms} 个虚拟战斗房间 × ${form.players_per_room} 名虚拟玩家（共 ${estimatedPlayers} 模拟玩家），持续 ${form.duration_sec} 秒。`
      "
      :confirm-label="modalKind === 'stop' ? '立即停止并清理' : '确认启动压测'"
      :danger="modalKind === 'stop' || form.rooms >= 32"
      :loading="submitting"
      :chips="
        modalKind === 'stop'
          ? ['提前结束压测', 'Tick 超限紧急止损', '调整参数重新测试']
          : ['服务端 30Hz 并发压测', '毕业论文性能基准采集', '多房负载回归验证']
      "
      @close="modalKind = null"
      @confirm="handleConfirmModal"
    />
  </div>
</template>
