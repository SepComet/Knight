<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import type { EChartsOption } from 'echarts'
import {
  Activity,
  AlertTriangle,
  Download,
  ImageDown,
  Info,
  PackageX,
  Pause,
  Play,
  RefreshCw,
  RotateCcw,
  Save,
  Search,
  ShieldCheck,
  ShieldOff,
  Trash2,
  WifiOff,
  X,
  Zap,
} from 'lucide-vue-next'
import {
  clearNetEmMetrics,
  downloadNetEmMetricsCsv,
  getNetEm,
  getNetEmMetrics,
  updateNetEm,
} from '@/api/endpoints'
import { useStreamStore } from '@/stores/stream'
import { useToastStore } from '@/stores/toast'
import type {
  NetEmConfig,
  NetEmDirection,
  NetEmResponse,
  TelemetryBucket,
  TelemetryMetricsResponse,
  TelemetrySample,
} from '@/types/admin'
import { NETEM_PRESETS } from '@/constants/gameMeta'
import { formatNumber, formatTimeOnly } from '@/utils/format'
import EChartBox from '@/components/common/EChartBox.vue'
import StateBanner from '@/components/common/StateBanner.vue'
import ConfirmReasonModal from '@/components/common/ConfirmReasonModal.vue'

const stream = useStreamStore()
const toast = useToastStore()

const loading = ref(true)
const errorMsg = ref('')
const serverData = ref<NetEmResponse | null>(null)

const form = reactive<NetEmConfig>({
  delay_ms: 0,
  jitter_ms: 0,
  loss_percent: 0,
  direction: 'both',
})

const confirmOpen = ref(false)
const pendingLabel = ref('')
const submitting = ref(false)

async function loadNetEm() {
  loading.value = true
  errorMsg.value = ''
  try {
    const res = await getNetEm()
    serverData.value = res
    form.delay_ms = res.config.delay_ms
    form.jitter_ms = res.config.jitter_ms
    form.loss_percent = res.config.loss_percent
    form.direction = res.config.direction || 'both'
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : '加载弱网配置失败'
  } finally {
    loading.value = false
  }
}

const liveStats = computed(() => {
  const pulse = stream.latestPulse?.netem
  if (pulse) {
    return {
      enabled: pulse.enabled,
      delay_ms: pulse.delay_ms,
      jitter_ms: pulse.jitter_ms,
      loss_percent: pulse.loss_percent,
      direction: pulse.direction,
      total_packets: pulse.total_packets,
      dropped_loss: pulse.dropped_loss,
      dropped_overflow: pulse.dropped_overflow,
      queue_depth: pulse.queue_depth,
    }
  }
  const s = serverData.value
  return {
    enabled: s?.enabled ?? false,
    delay_ms: s?.config?.delay_ms ?? 0,
    jitter_ms: s?.config?.jitter_ms ?? 0,
    loss_percent: s?.config?.loss_percent ?? 0,
    direction: s?.config?.direction ?? 'both',
    total_packets: s?.stats?.total_packets ?? 0,
    dropped_loss: s?.stats?.dropped_loss ?? 0,
    dropped_overflow: s?.stats?.dropped_overflow ?? 0,
    queue_depth: s?.stats?.queue_depth ?? 0,
  }
})

const effectiveDropRate = computed(() => {
  const total = liveStats.value.total_packets
  if (!total) return '0.00%'
  const dropped = liveStats.value.dropped_loss + liveStats.value.dropped_overflow
  return `${((dropped / total) * 100).toFixed(2)}%`
})

function isPresetActive(preset: (typeof NETEM_PRESETS)[number]) {
  return (
    liveStats.value.delay_ms === preset.delay_ms &&
    liveStats.value.jitter_ms === preset.jitter_ms &&
    liveStats.value.loss_percent === preset.loss_percent
  )
}

function selectPreset(preset: (typeof NETEM_PRESETS)[number]) {
  form.delay_ms = preset.delay_ms
  form.jitter_ms = preset.jitter_ms
  form.loss_percent = preset.loss_percent
  form.direction = preset.direction
  pendingLabel.value = `切换到预设「${preset.name}」(${preset.subtitle})`
  confirmOpen.value = true
}

function openCustomConfirm() {
  pendingLabel.value = `应用自定义弱网参数 (${form.delay_ms}ms / ±${form.jitter_ms}ms / ${form.loss_percent}% / ${form.direction})`
  confirmOpen.value = true
}

async function submitNetEm(reason: string) {
  submitting.value = true
  try {
    const res = await updateNetEm({
      delay_ms: Number(form.delay_ms),
      jitter_ms: Number(form.jitter_ms),
      loss_percent: Number(form.loss_percent),
      direction: form.direction as NetEmDirection,
      reason,
    })
    serverData.value = res
    toast.success(
      res.enabled
        ? `弱网注入已生效：${res.config.delay_ms}ms / ±${res.config.jitter_ms}ms / ${res.config.loss_percent}%`
        : '弱网参数已复位归零（理想内网）',
    )
    confirmOpen.value = false
  } catch (err) {
    toast.error(err instanceof Error ? err.message : '修改弱网参数失败')
  } finally {
    submitting.value = false
  }
}

const liveChartOption = computed<EChartsOption>(() => {
  const history = stream.pulseHistory
  return {
    backgroundColor: 'transparent',
    tooltip: {
      trigger: 'axis',
      backgroundColor: '#161B22',
      borderColor: '#2A313C',
      textStyle: { color: '#E6EDF3', fontSize: 12 },
    },
    legend: {
      top: 0,
      right: 0,
      textStyle: { color: '#94A3B8', fontSize: 11 },
    },
    grid: { top: 34, left: 46, right: 48, bottom: 26 },
    xAxis: {
      type: 'category',
      data: history.length ? history.map((p) => p.timeLabel) : ['等待遥测...'],
      axisLine: { lineStyle: { color: '#2A313C' } },
      axisLabel: { color: '#64748B', fontSize: 10 },
    },
    yAxis: [
      {
        type: 'value',
        name: 'Queue / Loss%',
        nameTextStyle: { color: '#64748B', fontSize: 10 },
        splitLine: { lineStyle: { color: '#1F2630' } },
        axisLabel: { color: '#94A3B8', fontSize: 10 },
      },
      {
        type: 'value',
        name: 'Tick ms',
        nameTextStyle: { color: '#64748B', fontSize: 10 },
        splitLine: { show: false },
        axisLabel: { color: '#58A6FF', fontSize: 10 },
      },
    ],
    series: [
      {
        name: '延迟队列深度',
        type: 'bar',
        barMaxWidth: 14,
        itemStyle: { color: 'rgba(242, 184, 75, 0.55)', borderRadius: [2, 2, 0, 0] },
        data: history.map((p) => p.queueDepth),
      },
      {
        name: '设定丢包率 %',
        type: 'line',
        step: 'end',
        showSymbol: false,
        lineStyle: { color: '#E5534B', width: 2 },
        data: history.map((p) => p.lossPercent),
      },
      {
        name: 'Tick Avg ms',
        type: 'line',
        yAxisIndex: 1,
        smooth: true,
        showSymbol: false,
        lineStyle: { color: '#58A6FF', width: 2 },
        data: history.map((p) => Number(p.avgMs.toFixed(2))),
      },
    ],
  }
})

// ===== M5-P2: Client NetEm Telemetry Comparison & Export =====
type TelemetryMetricKey = 'avg_pos_error' | 'reconciliations_per_sec' | 'rtt_ms'

const TELEMETRY_METRICS: {
  key: TelemetryMetricKey
  label: string
  unit: string
  digits: number
}[] = [
  { key: 'avg_pos_error', label: '平均位置误差 (tiles)', unit: 'tiles', digits: 3 },
  { key: 'reconciliations_per_sec', label: '校正频率 (/s)', unit: '/s', digits: 2 },
  { key: 'rtt_ms', label: 'RTT (ms)', unit: 'ms', digits: 1 },
]

const EMPTY_BUCKET: TelemetryBucket = {
  count: 0,
  avg_pos_error: 0,
  avg_reconciliations_per_sec: 0,
  avg_rtt_ms: 0,
  avg_fps: 0,
}

const telemetryLoading = ref(false)
const telemetryError = ref('')
const telemetryData = ref<TelemetryMetricsResponse | null>(null)
const sessionIdFilter = ref('')
const appliedSessionId = ref('')
const autoRefresh = ref(true)
const selectedMetric = ref<TelemetryMetricKey>('avg_pos_error')
const exportingTelemetryCsv = ref(false)
const clearConfirmOpen = ref(false)
const clearingTelemetry = ref(false)
const telemetryChartRef = ref<InstanceType<typeof EChartBox> | null>(null)

let telemetryTimer: ReturnType<typeof setInterval> | null = null
let telemetryInFlight = false

function stopTelemetryPolling() {
  if (telemetryTimer !== null) {
    clearInterval(telemetryTimer)
    telemetryTimer = null
  }
}

function startTelemetryPolling() {
  if (telemetryTimer !== null) return
  telemetryTimer = setInterval(() => {
    void loadTelemetry(true)
  }, 3000)
}

watch(autoRefresh, (enabled) => {
  if (enabled) startTelemetryPolling()
  else stopTelemetryPolling()
})

async function loadTelemetry(silent = false) {
  if (telemetryInFlight) return
  telemetryInFlight = true
  if (!silent) {
    telemetryLoading.value = true
    telemetryError.value = ''
  }
  try {
    const res = await getNetEmMetrics({
      limit: 500,
      session_id: appliedSessionId.value,
    })
    telemetryData.value = res
    telemetryError.value = ''
  } catch (err) {
    if (!silent) {
      telemetryError.value = err instanceof Error ? err.message : '加载客户端遥测样本失败'
    }
  } finally {
    telemetryInFlight = false
    if (!silent) {
      telemetryLoading.value = false
    }
  }
}

function applySessionFilter() {
  appliedSessionId.value = sessionIdFilter.value.trim()
  void loadTelemetry(false)
}

function clearSessionFilter() {
  sessionIdFilter.value = ''
  appliedSessionId.value = ''
  void loadTelemetry(false)
}

const debugApiEnabled = computed(() => telemetryData.value?.debug_api_enabled ?? false)
const totalTelemetrySamples = computed(() => telemetryData.value?.total_samples ?? 0)
const telemetrySamples = computed<TelemetrySample[]>(() => telemetryData.value?.samples ?? [])

const predOnBucket = computed<TelemetryBucket>(
  () => telemetryData.value?.summary?.prediction_on ?? EMPTY_BUCKET,
)
const predOffBucket = computed<TelemetryBucket>(
  () => telemetryData.value?.summary?.prediction_off ?? EMPTY_BUCKET,
)

const predOnSamples = computed(() =>
  telemetrySamples.value.filter((s) => s.prediction_enabled),
)
const predOffSamples = computed(() =>
  telemetrySamples.value.filter((s) => !s.prediction_enabled),
)

const posErrorDeltaText = computed(() => {
  if (predOnBucket.value.count === 0 || predOffBucket.value.count === 0) return ''
  const offVal = predOffBucket.value.avg_pos_error
  const onVal = predOnBucket.value.avg_pos_error
  if (offVal <= 0) return ''
  const diffPct = ((offVal - onVal) / offVal) * 100
  if (Math.abs(diffPct) < 0.1) return '与关闭预测持平'
  return diffPct > 0
    ? `较关闭预测降低 ${diffPct.toFixed(1)}%`
    : `较关闭预测增加 ${Math.abs(diffPct).toFixed(1)}%`
})

const currentMetricMeta = computed(
  () => TELEMETRY_METRICS.find((m) => m.key === selectedMetric.value) ?? TELEMETRY_METRICS[0],
)

const telemetryChartOption = computed<EChartsOption>(() => {
  const onList = predOnSamples.value
  const offList = predOffSamples.value
  const maxLen = Math.max(onList.length, offList.length)
  const metric = currentMetricMeta.value
  const xCats = Array.from({ length: maxLen }, (_, idx) => `#${idx + 1}`)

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
        if (idx < 0) return ''
        const onS = onList[idx]
        const offS = offList[idx]
        const lines: string[] = [
          `<div style="font-family: ui-monospace, monospace; margin-bottom: 4px; color: #F2B84B; font-weight: 600;">样本序号 #${idx + 1} · ${metric.label}</div>`,
        ]
        if (onS) {
          lines.push(
            `<div><span style="color:#58A6FF;">●</span> 开启预测: <b>${onS[metric.key].toFixed(metric.digits)} ${metric.unit}</b> <span style="color:#94A3B8;font-size:11px;">(${formatTimeOnly(onS.ts)} · ${onS.netem_delay_ms}ms/${onS.netem_loss_percent}% · ${onS.fps.toFixed(0)} FPS)</span></div>`,
          )
        }
        if (offS) {
          lines.push(
            `<div><span style="color:#E5534B;">●</span> 关闭预测: <b>${offS[metric.key].toFixed(metric.digits)} ${metric.unit}</b> <span style="color:#94A3B8;font-size:11px;">(${formatTimeOnly(offS.ts)} · ${offS.netem_delay_ms}ms/${offS.netem_loss_percent}% · ${offS.fps.toFixed(0)} FPS)</span></div>`,
          )
        }
        return lines.join('')
      },
    },
    legend: {
      top: 0,
      right: 0,
      textStyle: { color: '#94A3B8', fontSize: 11 },
    },
    grid: { top: 38, left: 54, right: 24, bottom: 30 },
    xAxis: {
      type: 'category',
      name: '采样序号',
      nameLocation: 'middle',
      nameGap: 20,
      nameTextStyle: { color: '#64748B', fontSize: 10 },
      data: xCats,
      axisLine: { lineStyle: { color: '#2A313C' } },
      axisLabel: { color: '#64748B', fontSize: 10 },
    },
    yAxis: {
      type: 'value',
      name: metric.unit,
      nameTextStyle: { color: '#94A3B8', fontSize: 10 },
      splitLine: { lineStyle: { color: '#1F2630' } },
      axisLabel: { color: '#94A3B8', fontSize: 10 },
    },
    series: [
      {
        name: `开启客户端预测 (${onList.length})`,
        type: 'line',
        smooth: true,
        showSymbol: onList.length <= 40,
        symbolSize: 5,
        itemStyle: { color: '#58A6FF' },
        lineStyle: { color: '#58A6FF', width: 2 },
        areaStyle: { color: 'rgba(88, 166, 255, 0.1)' },
        data: onList.map((s) => Number(s[metric.key].toFixed(metric.digits))),
      },
      {
        name: `关闭客户端预测 (${offList.length})`,
        type: 'line',
        smooth: true,
        showSymbol: offList.length <= 40,
        symbolSize: 5,
        itemStyle: { color: '#E5534B' },
        lineStyle: { color: '#E5534B', width: 2 },
        areaStyle: { color: 'rgba(229, 83, 75, 0.08)' },
        data: offList.map((s) => Number(s[metric.key].toFixed(metric.digits))),
      },
    ],
  }
})

async function handleExportTelemetryCsv() {
  exportingTelemetryCsv.value = true
  try {
    await downloadNetEmMetricsCsv({
      session_id: appliedSessionId.value,
    })
    toast.success('已导出论文实验数据 netem-telemetry.csv')
  } catch (err) {
    toast.error(err instanceof Error ? err.message : '导出遥测 CSV 失败')
  } finally {
    exportingTelemetryCsv.value = false
  }
}

function handleExportTelemetryPng() {
  const url = telemetryChartRef.value?.getDataURL({
    type: 'png',
    pixelRatio: 2,
    backgroundColor: '#161B22',
  })
  if (!url) {
    toast.error('对比图表尚未就绪')
    return
  }
  const a = document.createElement('a')
  a.href = url
  a.download = `netem-telemetry-${selectedMetric.value}.png`
  document.body.appendChild(a)
  a.click()
  a.remove()
  toast.success('已导出预测对比图 PNG')
}

async function handleConfirmClearTelemetry(reason: string) {
  clearingTelemetry.value = true
  try {
    const res = await clearNetEmMetrics(reason)
    toast.warning(`已清空本轮遥测样本（共清理 ${res.cleared} 条）`)
    clearConfirmOpen.value = false
    await loadTelemetry(false)
  } catch (err) {
    toast.error(err instanceof Error ? err.message : '清空遥测样本失败')
  } finally {
    clearingTelemetry.value = false
  }
}

onMounted(() => {
  void loadNetEm()
  void loadTelemetry(false)
  if (autoRefresh.value) {
    startTelemetryPolling()
  }
})

onUnmounted(() => {
  stopTelemetryPolling()
})
</script>

<template>
  <div class="space-y-5">
    <!-- Header -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-bold text-slate-100 flex items-center gap-2">
          <WifiOff class="w-5 h-5 text-gold" />
          <span>弱网同步实验台（NetEm Lab）</span>
        </h1>
        <p class="text-xs text-slate-400 mt-0.5">
          基于 KCP 传输层实时注入延迟、抖动与随机丢包，无缝对齐 SRS §8.3 四档弱网同步对比实验
        </p>
      </div>
      <div class="flex items-center gap-2">
        <button
          v-if="liveStats.enabled"
          type="button"
          class="ops-btn-danger text-xs"
          @click="selectPreset(NETEM_PRESETS[0])"
        >
          <RotateCcw class="w-3.5 h-3.5" />
          一键归零 (0/0/0)
        </button>
        <button type="button" class="ops-btn-ghost text-xs" :disabled="loading" @click="loadNetEm">
          <RefreshCw class="w-3.5 h-3.5" :class="loading ? 'animate-spin' : ''" />
          刷新
        </button>
      </div>
    </div>

    <StateBanner v-if="errorMsg && !serverData" mode="error" :title="errorMsg" @retry="loadNetEm" />

    <!-- Active Warning Banner -->
    <div
      v-if="liveStats.enabled"
      class="p-3.5 rounded-lg bg-hp/15 border border-hp/50 flex flex-wrap items-center justify-between gap-3"
    >
      <div class="flex items-center gap-2.5 text-xs text-hp">
        <AlertTriangle class="w-4 h-4 shrink-0" />
        <span>
          <strong>弱网注入生效中：</strong>
          延迟 <span class="font-mono tabular-nums">{{ liveStats.delay_ms }}ms</span> ·
          抖动 <span class="font-mono tabular-nums">±{{ liveStats.jitter_ms }}ms</span> ·
          丢包 <span class="font-mono tabular-nums">{{ liveStats.loss_percent }}%</span> ·
          方向 <span class="font-mono">{{ liveStats.direction }}</span>
        </span>
      </div>
      <span class="text-[11px] font-mono text-hp/80">实验结束后请及时归零</span>
    </div>

    <!-- 4 One-Click Presets -->
    <div class="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-3">
      <button
        v-for="preset in NETEM_PRESETS"
        :key="preset.key"
        type="button"
        class="ops-card p-4 text-left transition-all hover:border-gold/60"
        :class="
          isPresetActive(preset)
            ? 'border-gold bg-gold/10 ring-1 ring-gold/40'
            : 'hover:bg-panel-elevated'
        "
        @click="selectPreset(preset)"
      >
        <div class="flex items-center justify-between">
          <span class="text-sm font-bold text-slate-100">{{ preset.name }}</span>
          <span
            v-if="isPresetActive(preset)"
            class="px-1.5 py-0.5 rounded text-[10px] font-mono bg-gold text-obsidian font-bold"
          >
            ACTIVE
          </span>
          <Zap
            v-else
            class="w-4 h-4"
            :class="
              preset.accent === 'healthy'
                ? 'text-healthy'
                : preset.accent === 'shield'
                  ? 'text-shield'
                  : preset.accent === 'gold'
                    ? 'text-gold'
                    : 'text-hp'
            "
          />
        </div>
        <div class="text-xs font-mono tabular-nums text-slate-400 mt-1.5">
          {{ preset.subtitle }}
        </div>
        <div class="text-[11px] text-slate-500 mt-2">点击一键应用并记录审计日志</div>
      </button>
    </div>

    <!-- Fine Controls + Packet Telemetry -->
    <div class="grid grid-cols-1 xl:grid-cols-3 gap-4">
      <!-- Sliders & Inputs -->
      <div class="ops-card p-5 xl:col-span-2 space-y-5">
        <div class="flex items-center justify-between">
          <h2 class="text-sm font-semibold text-slate-100">精细调参区</h2>
          <span class="text-[11px] font-mono text-slate-500">POST /api/admin/netem</span>
        </div>

        <div class="grid grid-cols-1 md:grid-cols-2 gap-5">
          <!-- Delay -->
          <div class="space-y-2">
            <div class="flex items-center justify-between text-xs">
              <label class="text-slate-300 font-medium">基础延迟 Delay (ms)</label>
              <span class="font-mono tabular-nums text-shield font-semibold">{{ form.delay_ms }} ms</span>
            </div>
            <input
              v-model.number="form.delay_ms"
              type="range"
              min="0"
              max="2000"
              step="10"
              class="w-full accent-shield"
            />
            <input
              v-model.number="form.delay_ms"
              type="number"
              min="0"
              max="2000"
              class="ops-input w-full font-mono tabular-nums text-xs"
            />
          </div>

          <!-- Jitter -->
          <div class="space-y-2">
            <div class="flex items-center justify-between text-xs">
              <label class="text-slate-300 font-medium">随机抖动 Jitter (ms)</label>
              <span class="font-mono tabular-nums text-energy font-semibold">±{{ form.jitter_ms }} ms</span>
            </div>
            <input
              v-model.number="form.jitter_ms"
              type="range"
              min="0"
              max="1000"
              step="5"
              class="w-full accent-energy"
            />
            <input
              v-model.number="form.jitter_ms"
              type="number"
              min="0"
              max="1000"
              class="ops-input w-full font-mono tabular-nums text-xs"
            />
          </div>

          <!-- Loss -->
          <div class="space-y-2">
            <div class="flex items-center justify-between text-xs">
              <label class="text-slate-300 font-medium">随机丢包率 Loss (%)</label>
              <span class="font-mono tabular-nums text-hp font-semibold">{{ form.loss_percent }}%</span>
            </div>
            <input
              v-model.number="form.loss_percent"
              type="range"
              min="0"
              max="50"
              step="0.5"
              class="w-full accent-hp"
            />
            <input
              v-model.number="form.loss_percent"
              type="number"
              min="0"
              max="50"
              step="0.5"
              class="ops-input w-full font-mono tabular-nums text-xs"
            />
          </div>

          <!-- Direction -->
          <div class="space-y-2">
            <label class="block text-xs text-slate-300 font-medium">注入方向 Direction</label>
            <div class="grid grid-cols-3 gap-2 pt-1">
              <button
                v-for="dir in [
                  { value: 'both', label: '双向 both' },
                  { value: 'outbound', label: '下行 out' },
                  { value: 'inbound', label: '上行 in' },
                ]"
                :key="dir.value"
                type="button"
                class="px-2 py-2 rounded-md text-xs border transition-colors"
                :class="
                  form.direction === dir.value
                    ? 'bg-gold/20 border-gold text-gold font-semibold'
                    : 'bg-obsidian border-border text-slate-400 hover:text-slate-200'
                "
                @click="form.direction = dir.value as NetEmDirection"
              >
                {{ dir.label }}
              </button>
            </div>
            <p class="text-[11px] text-slate-500">
              both 对客户端上行与服务端下行同时生效
            </p>
          </div>
        </div>

        <div class="pt-3 border-t border-border flex items-center justify-end gap-2.5">
          <button
            type="button"
            class="ops-btn-ghost text-xs"
            @click="loadNetEm"
          >
            重置表单
          </button>
          <button
            type="button"
            class="ops-btn-gold text-xs"
            @click="openCustomConfirm"
          >
            <Save class="w-3.5 h-3.5" />
            应用弱网配置
          </button>
        </div>
      </div>

      <!-- Live Packet Counters -->
      <div class="ops-card p-5 space-y-3">
        <div class="flex items-center justify-between">
          <h2 class="text-sm font-semibold text-slate-100">实时 KCP 报文统计</h2>
          <Activity class="w-4 h-4 text-shield" />
        </div>

        <div class="space-y-2.5">
          <div class="p-3 rounded-lg bg-obsidian border border-border flex items-center justify-between">
            <span class="text-xs text-slate-400">总处理包数</span>
            <span class="text-base font-bold font-mono tabular-nums text-slate-100">
              {{ formatNumber(liveStats.total_packets) }}
            </span>
          </div>

          <div class="p-3 rounded-lg bg-obsidian border border-border flex items-center justify-between">
            <span class="text-xs text-slate-400 flex items-center gap-1.5">
              <PackageX class="w-3.5 h-3.5 text-hp" />
              人为丢弃 (Loss)
            </span>
            <span class="text-base font-bold font-mono tabular-nums text-hp">
              {{ formatNumber(liveStats.dropped_loss) }}
            </span>
          </div>

          <div class="p-3 rounded-lg bg-obsidian border border-border flex items-center justify-between">
            <span class="text-xs text-slate-400">队列溢出丢弃</span>
            <span class="text-base font-bold font-mono tabular-nums text-gold">
              {{ formatNumber(liveStats.dropped_overflow) }}
            </span>
          </div>

          <div class="p-3 rounded-lg bg-obsidian border border-border flex items-center justify-between">
            <span class="text-xs text-slate-400">当前延迟队列深度</span>
            <span class="text-base font-bold font-mono tabular-nums text-energy">
              {{ formatNumber(liveStats.queue_depth) }}
            </span>
          </div>

          <div class="p-3 rounded-lg bg-obsidian border border-border flex items-center justify-between">
            <span class="text-xs text-slate-400">累计实际丢包率</span>
            <span class="text-sm font-bold font-mono tabular-nums text-purple-300">
              {{ effectiveDropRate }}
            </span>
          </div>
        </div>
      </div>
    </div>

    <!-- Live ECharts NetEm & Tick Chart -->
    <div class="ops-card p-4">
      <div class="flex items-center justify-between mb-2">
        <div>
          <h2 class="text-sm font-semibold text-slate-100">NetEm 延迟队列 / 丢包率 & Tick 耗时实时联合遥测</h2>
          <p class="text-[11px] text-slate-500">来自 SSE 1Hz 脉搏滑窗（60s），便于验证弱网下服务端主循环稳定性</p>
        </div>
      </div>
      <EChartBox :option="liveChartOption" height="260px" />
    </div>

    <!-- M5-P2: Client NetEm Telemetry Comparison & Thesis Export -->
    <div class="ops-card p-5 space-y-4">
      <!-- Section Header & Status Bar -->
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div class="space-y-1">
          <div class="flex flex-wrap items-center gap-2">
            <h2 class="text-sm font-bold text-slate-100 flex items-center gap-2">
              <Activity class="w-4 h-4 text-shield" />
              <span>客户端弱网同步遥测与论文对比</span>
            </h2>

            <!-- debug_api_enabled badge -->
            <span
              v-if="debugApiEnabled"
              class="inline-flex items-center gap-1 px-2 py-0.5 rounded text-[11px] font-mono bg-healthy/15 text-healthy border border-healthy/35"
              title="服务端已开启 KNIGHT_DEBUG_API=1，允许 Godot 客户端向 POST /api/v1/debug/client-metrics 上报弱网同步指标"
            >
              <ShieldCheck class="w-3 h-3" />
              DEBUG API 已开启 · 实验采集模式
            </span>
            <span
              v-else
              class="inline-flex items-center gap-1 px-2 py-0.5 rounded text-[11px] font-mono bg-gold/15 text-gold border border-gold/35"
              title="当前为生产保护模式（KNIGHT_DEBUG_API=0），客户端上报入口已关闭，仅可查阅或导出已有样本"
            >
              <ShieldOff class="w-3 h-3" />
              DEBUG API 已关闭 · 生产保护模式
            </span>

            <span class="px-2 py-0.5 rounded text-[11px] font-mono tabular-nums bg-obsidian border border-border text-slate-300">
              累计样本：<strong class="text-energy">{{ formatNumber(totalTelemetrySamples) }}</strong>
              <template v-if="appliedSessionId">
                · 当前会话：{{ telemetrySamples.length }}
              </template>
            </span>
          </div>
          <p class="text-[11px] text-slate-500">
            聚合客户端上报的预测误差、校正频率、RTT 与 FPS，同屏对比「开启预测 vs 关闭预测」并导出论文图表数据
          </p>
        </div>

        <!-- Toolbar Controls -->
        <div class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            class="ops-btn text-xs border"
            :class="
              autoRefresh
                ? 'bg-healthy/15 border-healthy/40 text-healthy hover:bg-healthy/20'
                : 'bg-panel-elevated border-border text-slate-400 hover:text-slate-200'
            "
            @click="autoRefresh = !autoRefresh"
          >
            <Pause v-if="autoRefresh" class="w-3.5 h-3.5" />
            <Play v-else class="w-3.5 h-3.5" />
            <span>{{ autoRefresh ? '自动刷新 3s' : '已暂停刷新' }}</span>
          </button>

          <button
            type="button"
            class="ops-btn-ghost text-xs"
            :disabled="telemetryLoading"
            @click="loadTelemetry(false)"
          >
            <RefreshCw class="w-3.5 h-3.5" :class="telemetryLoading ? 'animate-spin' : ''" />
            拉取
          </button>

          <button
            type="button"
            class="ops-btn-shield text-xs"
            :disabled="exportingTelemetryCsv || telemetrySamples.length === 0"
            @click="handleExportTelemetryCsv"
          >
            <Download class="w-3.5 h-3.5" />
            {{ exportingTelemetryCsv ? '导出中...' : '导出论文实验 CSV' }}
          </button>

          <button
            type="button"
            class="ops-btn-gems text-xs"
            :disabled="telemetrySamples.length === 0"
            @click="handleExportTelemetryPng"
          >
            <ImageDown class="w-3.5 h-3.5" />
            导出对比图 PNG
          </button>

          <button
            type="button"
            class="ops-btn-danger text-xs"
            :disabled="totalTelemetrySamples === 0"
            @click="clearConfirmOpen = true"
          >
            <Trash2 class="w-3.5 h-3.5" />
            清空本轮样本
          </button>
        </div>
      </div>

      <!-- Session ID Filter Bar -->
      <form
        class="flex flex-wrap items-center justify-between gap-2.5 pt-2 border-t border-border/70"
        @submit.prevent="applySessionFilter"
      >
        <div class="flex flex-wrap items-center gap-2 flex-1 min-w-[240px]">
          <div class="relative flex-1 max-w-xs">
            <Search class="w-3.5 h-3.5 text-slate-500 absolute left-3 top-1/2 -translate-y-1/2" />
            <input
              v-model="sessionIdFilter"
              type="text"
              placeholder="按 session_id 过滤单轮实验样本..."
              class="ops-input w-full pl-8 pr-7 text-xs font-mono"
            />
            <button
              v-if="sessionIdFilter || appliedSessionId"
              type="button"
              class="absolute right-2 top-1/2 -translate-y-1/2 text-slate-500 hover:text-slate-200"
              title="清除过滤"
              @click="clearSessionFilter"
            >
              <X class="w-3.5 h-3.5" />
            </button>
          </div>
          <button type="submit" class="ops-btn-ghost text-xs">按会话筛选</button>
        </div>

        <!-- Metric Switcher -->
        <div class="flex flex-wrap items-center gap-1.5">
          <span class="text-[11px] text-slate-500 mr-1">对比指标：</span>
          <button
            v-for="m in TELEMETRY_METRICS"
            :key="m.key"
            type="button"
            class="px-2.5 py-1 rounded-md text-xs border transition-colors"
            :class="
              selectedMetric === m.key
                ? 'bg-gold/15 border-gold/60 text-gold font-semibold'
                : 'bg-obsidian border-border text-slate-400 hover:text-slate-200'
            "
            @click="selectedMetric = m.key"
          >
            {{ m.label }}
          </button>
        </div>
      </form>

      <StateBanner
        v-if="telemetryError && !telemetryData"
        mode="error"
        :title="telemetryError"
        @retry="loadTelemetry(false)"
      />

      <!-- Side-by-Side Comparison Cards: Prediction ON (#58A6FF) vs Prediction OFF (#E5534B) -->
      <div class="grid grid-cols-1 lg:grid-cols-2 gap-3.5">
        <!-- Prediction ON Card -->
        <div class="rounded-lg bg-obsidian border border-shield/45 p-4 space-y-3">
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-2">
              <span class="w-2.5 h-2.5 rounded-full bg-shield shrink-0" />
              <h3 class="text-sm font-bold text-shield">开启客户端预测 (Prediction ON)</h3>
            </div>
            <div class="flex items-center gap-2">
              <span
                v-if="posErrorDeltaText"
                class="px-2 py-0.5 rounded text-[10px] font-mono bg-shield/15 text-shield border border-shield/35"
              >
                误差{{ posErrorDeltaText }}
              </span>
              <span class="px-2 py-0.5 rounded text-[11px] font-mono tabular-nums bg-panel border border-border text-slate-300">
                {{ formatNumber(predOnBucket.count) }} 样本
              </span>
            </div>
          </div>

          <div class="grid grid-cols-2 sm:grid-cols-4 gap-2.5">
            <div class="p-2.5 rounded-md bg-panel border border-border/80">
              <div class="text-[10px] text-slate-500">平均位置误差</div>
              <div class="text-base font-bold font-mono tabular-nums text-shield mt-0.5">
                {{ predOnBucket.count ? predOnBucket.avg_pos_error.toFixed(3) : '—' }}
              </div>
              <div class="text-[10px] font-mono text-slate-500">tiles</div>
            </div>
            <div class="p-2.5 rounded-md bg-panel border border-border/80">
              <div class="text-[10px] text-slate-500">平均校正频率</div>
              <div class="text-base font-bold font-mono tabular-nums text-slate-100 mt-0.5">
                {{ predOnBucket.count ? predOnBucket.avg_reconciliations_per_sec.toFixed(2) : '—' }}
              </div>
              <div class="text-[10px] font-mono text-slate-500">/s</div>
            </div>
            <div class="p-2.5 rounded-md bg-panel border border-border/80">
              <div class="text-[10px] text-slate-500">平均 RTT</div>
              <div class="text-base font-bold font-mono tabular-nums text-energy mt-0.5">
                {{ predOnBucket.count ? predOnBucket.avg_rtt_ms.toFixed(1) : '—' }}
              </div>
              <div class="text-[10px] font-mono text-slate-500">ms</div>
            </div>
            <div class="p-2.5 rounded-md bg-panel border border-border/80">
              <div class="text-[10px] text-slate-500">平均帧率</div>
              <div class="text-base font-bold font-mono tabular-nums text-healthy mt-0.5">
                {{ predOnBucket.count ? predOnBucket.avg_fps.toFixed(1) : '—' }}
              </div>
              <div class="text-[10px] font-mono text-slate-500">FPS</div>
            </div>
          </div>
        </div>

        <!-- Prediction OFF Card -->
        <div class="rounded-lg bg-obsidian border border-hp/45 p-4 space-y-3">
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-2">
              <span class="w-2.5 h-2.5 rounded-full bg-hp shrink-0" />
              <h3 class="text-sm font-bold text-hp">关闭客户端预测 (Prediction OFF)</h3>
            </div>
            <span class="px-2 py-0.5 rounded text-[11px] font-mono tabular-nums bg-panel border border-border text-slate-300">
              {{ formatNumber(predOffBucket.count) }} 样本
            </span>
          </div>

          <div class="grid grid-cols-2 sm:grid-cols-4 gap-2.5">
            <div class="p-2.5 rounded-md bg-panel border border-border/80">
              <div class="text-[10px] text-slate-500">平均位置误差</div>
              <div class="text-base font-bold font-mono tabular-nums text-hp mt-0.5">
                {{ predOffBucket.count ? predOffBucket.avg_pos_error.toFixed(3) : '—' }}
              </div>
              <div class="text-[10px] font-mono text-slate-500">tiles</div>
            </div>
            <div class="p-2.5 rounded-md bg-panel border border-border/80">
              <div class="text-[10px] text-slate-500">平均校正频率</div>
              <div class="text-base font-bold font-mono tabular-nums text-slate-100 mt-0.5">
                {{ predOffBucket.count ? predOffBucket.avg_reconciliations_per_sec.toFixed(2) : '—' }}
              </div>
              <div class="text-[10px] font-mono text-slate-500">/s</div>
            </div>
            <div class="p-2.5 rounded-md bg-panel border border-border/80">
              <div class="text-[10px] text-slate-500">平均 RTT</div>
              <div class="text-base font-bold font-mono tabular-nums text-energy mt-0.5">
                {{ predOffBucket.count ? predOffBucket.avg_rtt_ms.toFixed(1) : '—' }}
              </div>
              <div class="text-[10px] font-mono text-slate-500">ms</div>
            </div>
            <div class="p-2.5 rounded-md bg-panel border border-border/80">
              <div class="text-[10px] text-slate-500">平均帧率</div>
              <div class="text-base font-bold font-mono tabular-nums text-healthy mt-0.5">
                {{ predOffBucket.count ? predOffBucket.avg_fps.toFixed(1) : '—' }}
              </div>
              <div class="text-[10px] font-mono text-slate-500">FPS</div>
            </div>
          </div>
        </div>
      </div>

      <!-- Dual-Series Comparison Chart OR Graceful Empty-State Guide -->
      <div v-if="telemetrySamples.length > 0" class="pt-1">
        <EChartBox ref="telemetryChartRef" :option="telemetryChartOption" height="290px" />
      </div>

      <div
        v-else
        class="rounded-lg bg-obsidian border border-dashed border-border p-6 space-y-3"
      >
        <div class="flex items-start gap-3">
          <Info class="w-5 h-5 text-shield shrink-0 mt-0.5" />
          <div class="space-y-2 text-xs text-slate-300">
            <div class="text-sm font-semibold text-slate-100">
              {{ appliedSessionId ? `会话 "${appliedSessionId}" 暂无遥测样本` : '尚未收到客户端弱网同步遥测样本' }}
            </div>
            <p class="text-slate-400 leading-relaxed">
              按以下步骤开启客户端遥测上报，后台将每 3 秒自动聚合并绘制「开启预测 vs 关闭预测」对比曲线：
            </p>
            <ol class="list-decimal list-inside space-y-1.5 text-slate-400">
              <li>
                确认服务端以实验模式启动（环境变量
                <code class="px-1.5 py-0.5 rounded bg-panel border border-border font-mono text-energy">KNIGHT_DEBUG_API=1</code>
                ，当前状态：<strong :class="debugApiEnabled ? 'text-healthy' : 'text-gold'">{{ debugApiEnabled ? '已开启' : '已关闭' }}</strong>）。
              </li>
              <li>
                在 Godot 客户端战斗中按
                <kbd class="px-1.5 py-0.5 rounded bg-panel border border-border font-mono text-gold">F3</kbd>
                打开调试悬浮窗并勾选 <strong>「遥测上报」</strong>，或在启动客户端前设置环境变量
                <code class="px-1.5 py-0.5 rounded bg-panel border border-border font-mono text-shield">KNIGHT_TELEMETRY_ENABLED=1</code>。
              </li>
              <li>
                在上方切换到目标弱网档位（如 <span class="text-gold">弱网地铁 100ms / ±25ms / 3%</span>），分别在「开启预测」与「关闭预测」下各试玩 20~30 秒，即可导出论文 CSV 与高清对比图 PNG。
              </li>
            </ol>
          </div>
        </div>
      </div>
    </div>

    <ConfirmReasonModal
      :open="confirmOpen"
      title="确认修改弱网注入参数"
      :description="pendingLabel"
      confirm-label="立即生效"
      :danger="form.loss_percent >= 3 || form.delay_ms >= 150"
      :loading="submitting"
      :chips="['弱网对比实验', 'SRS §8.3 验证', '实验结束归零复位']"
      @close="confirmOpen = false"
      @confirm="submitNetEm"
    />

    <ConfirmReasonModal
      :open="clearConfirmOpen"
      title="确认清空本轮弱网遥测样本"
      :description="`将清空服务端内存环形缓冲中的全部 ${totalTelemetrySamples} 条客户端弱网遥测样本并写入审计日志，清空后无法恢复。`"
      confirm-label="确认清空样本"
      danger
      :loading="clearingTelemetry"
      :chips="['新一轮弱网对比实验', '清理测试脏数据', '实验结束归零复位']"
      @close="clearConfirmOpen = false"
      @confirm="handleConfirmClearTelemetry"
    />
  </div>
</template>
