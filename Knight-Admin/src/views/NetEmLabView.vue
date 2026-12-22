<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import type { EChartsOption } from 'echarts'
import {
  Activity,
  AlertTriangle,
  PackageX,
  RefreshCw,
  RotateCcw,
  Save,
  WifiOff,
  Zap,
} from 'lucide-vue-next'
import { getNetEm, updateNetEm } from '@/api/endpoints'
import { useStreamStore } from '@/stores/stream'
import { useToastStore } from '@/stores/toast'
import type { NetEmConfig, NetEmDirection, NetEmResponse } from '@/types/admin'
import { NETEM_PRESETS } from '@/constants/gameMeta'
import { formatNumber } from '@/utils/format'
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

onMounted(loadNetEm)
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
  </div>
</template>
