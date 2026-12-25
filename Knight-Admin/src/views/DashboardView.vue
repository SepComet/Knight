<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import type { EChartsOption } from 'echarts'
import {
  Activity,
  Award,
  Coins,
  RefreshCw,
  Skull,
  Swords,
  Users,
} from 'lucide-vue-next'
import { getDashboardBalance, getDashboardOverview } from '@/api/endpoints'
import { useStreamStore } from '@/stores/stream'
import type {
  DashboardBalanceResponse,
  DashboardOverviewResponse,
} from '@/types/admin'
import {
  BOSSES,
  getBossColor,
  getBossName,
  getBossSprite,
  getCharacterMeta,
  getWeaponMeta,
} from '@/constants/gameMeta'
import { formatNumber, formatPercent } from '@/utils/format'
import EChartBox from '@/components/common/EChartBox.vue'
import PixelSprite from '@/components/common/PixelSprite.vue'
import StateBanner from '@/components/common/StateBanner.vue'

const stream = useStreamStore()

const days = ref<7 | 30>(7)
const loading = ref(true)
const errorMsg = ref('')

const overview = ref<DashboardOverviewResponse | null>(null)
const balance = ref<DashboardBalanceResponse | null>(null)

async function loadData() {
  loading.value = true
  errorMsg.value = ''
  try {
    const [ov, bal] = await Promise.all([
      getDashboardOverview(days.value),
      getDashboardBalance(),
    ])
    overview.value = ov
    balance.value = bal
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : '加载总览数据失败'
  } finally {
    loading.value = false
  }
}

function switchDays(d: 7 | 30) {
  if (days.value === d) return
  days.value = d
  loadData()
}

onMounted(loadData)

// Live-augmented KPIs (prefer SSE pulse for instant metrics when connected)
const liveOnline = computed(
  () => stream.latestPulse?.online_count ?? overview.value?.kpi?.online_users ?? 0,
)
const liveWaiting = computed(
  () => stream.latestPulse?.waiting_rooms ?? overview.value?.kpi?.waiting_rooms ?? 0,
)
const liveRunning = computed(
  () => stream.latestPulse?.running_rooms ?? overview.value?.kpi?.running_rooms ?? 0,
)
const liveTickAvg = computed(
  () => stream.latestPulse?.tick?.avg_ms ?? overview.value?.kpi?.tick_avg_ms ?? 0,
)
const liveTickP99 = computed(
  () => stream.latestPulse?.tick?.p99_ms ?? overview.value?.kpi?.tick_p99_ms ?? 0,
)

// 1. 60s Rolling Tick Latency Line Chart (SSE pulse)
const tickChartOption = computed<EChartsOption>(() => {
  const history = stream.pulseHistory
  const xLabels = history.map((p) => p.timeLabel)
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
      data: xLabels.length > 0 ? xLabels : ['等待脉搏...'],
      axisLine: { lineStyle: { color: '#2A313C' } },
      axisLabel: { color: '#64748B', fontSize: 10 },
    },
    yAxis: [
      {
        type: 'value',
        name: 'ms',
        nameTextStyle: { color: '#64748B', fontSize: 10 },
        max: (val) => Math.max(38, Math.ceil(val.max * 1.15)),
        splitLine: { lineStyle: { color: '#1F2630' } },
        axisLabel: { color: '#94A3B8', fontSize: 10 },
      },
      {
        type: 'value',
        name: 'Units/Go',
        nameTextStyle: { color: '#64748B', fontSize: 10 },
        splitLine: { show: false },
        axisLabel: { color: '#64748B', fontSize: 10 },
      },
    ],
    series: [
      {
        name: 'Avg ms',
        type: 'line',
        smooth: true,
        showSymbol: false,
        data: history.map((p) => Number(p.avgMs.toFixed(2))),
        lineStyle: { color: '#58A6FF', width: 2 },
        areaStyle: {
          color: 'rgba(88, 166, 255, 0.14)',
        },
        markLine: {
          silent: true,
          symbol: 'none',
          lineStyle: { color: '#E5534B', type: 'dashed', width: 1.5 },
          label: {
            formatter: '33.3ms 预算红线',
            color: '#E5534B',
            fontSize: 10,
            position: 'insideEndTop',
          },
          data: [{ yAxis: 33.3 }],
        },
      },
      {
        name: 'P99 ms',
        type: 'line',
        smooth: true,
        showSymbol: false,
        data: history.map((p) => Number(p.p99Ms.toFixed(2))),
        lineStyle: { color: '#F2B84B', width: 1.5, type: 'dashed' },
      },
      {
        name: 'Goroutines',
        type: 'line',
        yAxisIndex: 1,
        smooth: true,
        showSymbol: false,
        data: history.map((p) => p.goroutines),
        lineStyle: { color: '#39C5CF', width: 1.5 },
      },
    ],
  }
})

// 2. Weapon Quadrant Bubble Chart
const weaponChartOption = computed<EChartsOption>(() => {
  const weapons = balance.value?.weapons ?? []
  const totalPicks = weapons.reduce((acc, w) => acc + (w.picks || 0), 0) || 1
  const maxDmg = Math.max(...weapons.map((w) => w.avg_damage || 0), 1)
  const palette = ['#58A6FF', '#F2B84B', '#39C5CF', '#E5534B', '#8B5CF6', '#3FB950', '#FB923C']

  const points = weapons.map((w, idx) => {
    const pickRate = Number(((w.picks / totalPicks) * 100).toFixed(1))
    const winPct = Number(((w.win_rate > 1 ? w.win_rate : w.win_rate * 100)).toFixed(1))
    const meta = getWeaponMeta(w.weapon_id)
    return {
      name: w.name || meta.displayName,
      value: [pickRate, winPct, Math.round(w.avg_damage || 0), w.picks],
      itemStyle: { color: palette[idx % palette.length], opacity: 0.85 },
    }
  })

  return {
    backgroundColor: 'transparent',
    tooltip: {
      backgroundColor: '#161B22',
      borderColor: '#2A313C',
      textStyle: { color: '#E6EDF3', fontSize: 12 },
      formatter: (params: unknown) => {
        const p = params as { name: string; value: number[] }
        return `<div class="font-semibold text-amber-300 mb-1">${p.name}</div>
          <div>出场率：<b>${p.value[0]}%</b>（${p.value[3]} 局）</div>
          <div>通关胜率：<b>${p.value[1]}%</b></div>
          <div>场均伤害：<b>${p.value[2]}</b></div>`
      },
    },
    grid: { top: 24, left: 46, right: 24, bottom: 34 },
    xAxis: {
      type: 'value',
      name: '出场率 %',
      nameLocation: 'middle',
      nameGap: 22,
      nameTextStyle: { color: '#94A3B8', fontSize: 11 },
      splitLine: { lineStyle: { color: '#1F2630' } },
      axisLabel: { color: '#94A3B8', fontSize: 10 },
    },
    yAxis: {
      type: 'value',
      name: '胜率 %',
      min: 0,
      max: 100,
      nameTextStyle: { color: '#94A3B8', fontSize: 11 },
      splitLine: { lineStyle: { color: '#1F2630' } },
      axisLabel: { color: '#94A3B8', fontSize: 10 },
    },
    series: [
      {
        type: 'scatter',
        symbolSize: (val: number[]) => {
          const dmg = val[2] || 0
          return Math.max(16, Math.min(48, 14 + (dmg / maxDmg) * 34))
        },
        label: {
          show: true,
          formatter: '{b}',
          position: 'top',
          color: '#CBD5E1',
          fontSize: 10,
        },
        markLine: {
          silent: true,
          symbol: 'none',
          lineStyle: { color: '#334155', type: 'dashed' },
          data: [{ yAxis: 50 }],
        },
        data: points,
      },
    ],
  }
})

// 3. Character Performance Multi-metric Bar Chart
const characterChartOption = computed<EChartsOption>(() => {
  const chars = balance.value?.characters ?? []
  const names = chars.map((c) => c.name || getCharacterMeta(c.character_id).displayName)
  const winRates = chars.map((c) => Number(((c.win_rate > 1 ? c.win_rate : c.win_rate * 100)).toFixed(1)))
  const survRates = chars.map((c) => Number(((c.survival_rate > 1 ? c.survival_rate : c.survival_rate * 100)).toFixed(1)))

  return {
    backgroundColor: 'transparent',
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      backgroundColor: '#161B22',
      borderColor: '#2A313C',
      textStyle: { color: '#E6EDF3', fontSize: 12 },
    },
    legend: {
      top: 0,
      right: 0,
      textStyle: { color: '#94A3B8', fontSize: 11 },
    },
    grid: { top: 32, left: 42, right: 16, bottom: 26 },
    xAxis: {
      type: 'category',
      data: names,
      axisLine: { lineStyle: { color: '#2A313C' } },
      axisLabel: { color: '#CBD5E1', fontSize: 11 },
    },
    yAxis: {
      type: 'value',
      max: 100,
      axisLabel: { color: '#94A3B8', fontSize: 10, formatter: '{value}%' },
      splitLine: { lineStyle: { color: '#1F2630' } },
    },
    series: [
      {
        name: '通关胜率',
        type: 'bar',
        barMaxWidth: 22,
        itemStyle: { color: '#3FB950', borderRadius: [3, 3, 0, 0] },
        data: winRates,
      },
      {
        name: '存活率',
        type: 'bar',
        barMaxWidth: 22,
        itemStyle: { color: '#58A6FF', borderRadius: [3, 3, 0, 0] },
        data: survRates,
      },
    ],
  }
})

// 4. Coin Faucet vs Sink Stacked Bar Chart
const coinFlowOption = computed<EChartsOption>(() => {
  const flow = overview.value?.coin_flow ?? []
  const dates = flow.map((f) => f.date)
  return {
    backgroundColor: 'transparent',
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      backgroundColor: '#161B22',
      borderColor: '#2A313C',
      textStyle: { color: '#E6EDF3', fontSize: 12 },
    },
    legend: {
      top: 0,
      right: 0,
      textStyle: { color: '#94A3B8', fontSize: 11 },
    },
    grid: { top: 34, left: 52, right: 16, bottom: 26 },
    xAxis: {
      type: 'category',
      data: dates,
      axisLine: { lineStyle: { color: '#2A313C' } },
      axisLabel: { color: '#94A3B8', fontSize: 10 },
    },
    yAxis: {
      type: 'value',
      splitLine: { lineStyle: { color: '#1F2630' } },
      axisLabel: { color: '#94A3B8', fontSize: 10 },
    },
    series: [
      {
        name: '对局产出',
        type: 'bar',
        stack: 'faucet',
        barMaxWidth: 20,
        itemStyle: { color: '#3FB950' },
        data: flow.map((f) => Math.abs(f.faucet_match || 0)),
      },
      {
        name: '运营发放',
        type: 'bar',
        stack: 'faucet',
        barMaxWidth: 20,
        itemStyle: { color: '#F2B84B' },
        data: flow.map((f) => Math.abs(f.faucet_admin || 0)),
      },
      {
        name: '解锁消耗',
        type: 'bar',
        stack: 'sink',
        barMaxWidth: 20,
        itemStyle: { color: '#8B5CF6' },
        data: flow.map((f) => -Math.abs(f.sink_unlock || 0)),
      },
      {
        name: '升级消耗',
        type: 'bar',
        stack: 'sink',
        barMaxWidth: 20,
        itemStyle: { color: '#E5534B' },
        data: flow.map((f) => -Math.abs(f.sink_upgrade || 0)),
      },
    ],
  }
})

// 5. Stage Funnel Chart (dynamic 3x5 multi-stage buckets)
function formatFunnelStageLabel(stage: string): string {
  const normalized = stage.trim().toLowerCase()
  if (normalized === 'victory' || normalized === 'win' || normalized === 'cleared') {
    return '通关 Victory'
  }
  return stage
}

const stageFunnelSummaryText = computed(() => {
  const funnel = balance.value?.stage_funnel ?? []
  if (!funnel.length) {
    return '3×5 多大关推进折损漏斗（按服务端阶段桶动态渲染）'
  }
  return funnel.map((item) => formatFunnelStageLabel(item.stage)).join(' → ')
})

const stageFunnelHeight = computed(() => {
  const count = balance.value?.stage_funnel?.length ?? 0
  return `${Math.min(320, Math.max(190, count * 34))}px`
})

const stageFunnelOption = computed<EChartsOption>(() => {
  const funnel = balance.value?.stage_funnel ?? []
  const colors = ['#58A6FF', '#39C5CF', '#2DD4BF', '#F2B84B', '#FB923C', '#F87171', '#C084FC', '#3FB950']
  const firstCount = funnel[0]?.count ?? 0

  return {
    backgroundColor: 'transparent',
    tooltip: {
      trigger: 'item',
      backgroundColor: '#161B22',
      borderColor: '#2A313C',
      textStyle: { color: '#E6EDF3', fontSize: 12 },
      formatter: (params: unknown) => {
        const p = params as { name: string; value: number }
        if (firstCount > 0) {
          const pct = ((p.value / firstCount) * 100).toFixed(1)
          return `${p.name}：<b>${p.value}</b> 局（留存 ${pct}%）`
        }
        return `${p.name}：<b>${p.value}</b> 局`
      },
    },
    series: [
      {
        name: '关卡折损',
        type: 'funnel',
        left: '8%',
        right: '8%',
        top: 10,
        bottom: 10,
        minSize: '18%',
        sort: 'none',
        gap: funnel.length > 6 ? 2 : 4,
        label: {
          show: true,
          position: 'inside',
          color: '#0D1117',
          fontWeight: 'bold',
          fontSize: 11,
          formatter: '{b} ({c})',
        },
        itemStyle: { borderColor: '#0D1117', borderWidth: 1 },
        data: funnel.map((item, idx) => {
          const isVictory = item.stage.trim().toLowerCase() === 'victory'
          return {
            name: formatFunnelStageLabel(item.stage),
            value: item.count,
            itemStyle: { color: isVictory ? '#3FB950' : colors[idx % colors.length] },
          }
        }),
      },
    ],
  }
})
</script>

<template>
  <div class="space-y-5">
    <!-- Header -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-bold text-slate-100 flex items-center gap-2">
          <PixelSprite src="/sprites/trophy.png" alt="Ops" :size="24" />
          <span>战术总览</span>
        </h1>
        <p class="text-xs text-slate-400 mt-0.5">
          实时 30Hz 服务端脉搏 · 武器/角色平衡性 · 蓝币经济水龙头与关卡漏斗
        </p>
      </div>

      <div class="flex items-center gap-2">
        <div class="inline-flex rounded-md border border-border bg-panel p-0.5 text-xs">
          <button
            type="button"
            class="px-2.5 py-1 rounded transition-colors"
            :class="days === 7 ? 'bg-gold text-obsidian font-semibold' : 'text-slate-400 hover:text-slate-200'"
            @click="switchDays(7)"
          >
            近 7 天
          </button>
          <button
            type="button"
            class="px-2.5 py-1 rounded transition-colors"
            :class="days === 30 ? 'bg-gold text-obsidian font-semibold' : 'text-slate-400 hover:text-slate-200'"
            @click="switchDays(30)"
          >
            近 30 天
          </button>
        </div>

        <button type="button" class="ops-btn-ghost text-xs" :disabled="loading" @click="loadData">
          <RefreshCw class="w-3.5 h-3.5" :class="loading ? 'animate-spin' : ''" />
          <span>刷新</span>
        </button>
      </div>
    </div>

    <StateBanner
      v-if="errorMsg && !overview"
      mode="error"
      :title="errorMsg"
      description="请确认内网管理服务 (:37782) 正常运行"
      @retry="loadData"
    />

    <!-- KPI Cards -->
    <div class="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-5 gap-3.5">
      <div class="ops-card p-4">
        <div class="flex items-center justify-between text-xs text-slate-400">
          <span>注册总玩家</span>
          <Users class="w-4 h-4 text-gems" />
        </div>
        <div class="text-2xl font-bold font-mono tabular-nums text-slate-100 mt-2">
          {{ formatNumber(overview?.kpi?.total_users ?? 0) }}
        </div>
        <div class="text-[11px] text-slate-500 mt-1">L1 MySQL 持久化账号</div>
      </div>

      <div class="ops-card p-4">
        <div class="flex items-center justify-between text-xs text-slate-400">
          <span>当前在线会话</span>
          <span class="w-2.5 h-2.5 rounded-full bg-healthy animate-pulse" />
        </div>
        <div class="text-2xl font-bold font-mono tabular-nums text-healthy mt-2">
          {{ formatNumber(liveOnline) }}
        </div>
        <div class="text-[11px] text-slate-500 mt-1">KCP 活跃连接实时同步</div>
      </div>

      <div class="ops-card p-4">
        <div class="flex items-center justify-between text-xs text-slate-400">
          <span>活跃房间</span>
          <Swords class="w-4 h-4 text-gold" />
        </div>
        <div class="text-2xl font-bold font-mono tabular-nums text-gold mt-2">
          {{ liveWaiting + liveRunning }}
        </div>
        <div class="text-[11px] font-mono tabular-nums text-slate-400 mt-1">
          等待 {{ liveWaiting }} · 战斗 {{ liveRunning }}
        </div>
      </div>

      <div class="ops-card p-4">
        <div class="flex items-center justify-between text-xs text-slate-400">
          <span>24h 对局 / 胜率</span>
          <Award class="w-4 h-4 text-energy" />
        </div>
        <div class="flex items-baseline gap-2 mt-2">
          <span class="text-2xl font-bold font-mono tabular-nums text-slate-100">
            {{ formatNumber(overview?.kpi?.matches_24h ?? 0) }}
          </span>
          <span class="text-sm font-mono tabular-nums text-healthy font-semibold">
            {{ formatPercent(overview?.kpi?.win_rate_24h ?? 0) }}
          </span>
        </div>
        <div class="text-[11px] text-slate-500 mt-1">近 24 小时通关转化</div>
      </div>

      <div class="ops-card p-4">
        <div class="flex items-center justify-between text-xs text-slate-400">
          <span>30Hz Tick 耗时</span>
          <Activity class="w-4 h-4 text-shield" />
        </div>
        <div class="flex items-baseline gap-2 mt-2">
          <span
            class="text-2xl font-bold font-mono tabular-nums"
            :class="liveTickAvg >= 33.3 ? 'text-hp' : 'text-shield'"
          >
            {{ liveTickAvg.toFixed(2) }}<span class="text-xs ml-0.5">ms</span>
          </span>
          <span class="text-xs font-mono tabular-nums text-slate-400">
            P99 {{ liveTickP99.toFixed(2) }}ms
          </span>
        </div>
        <div class="text-[11px] font-mono tabular-nums text-slate-500 mt-1">
          Overrun: {{ stream.latestPulse?.tick?.overrun_total ?? 0 }}
        </div>
      </div>
    </div>

    <!-- Live 60s Tick Chart -->
    <div class="ops-card p-4">
      <div class="flex flex-wrap items-center justify-between gap-2 mb-2">
        <div>
          <h2 class="text-sm font-semibold text-slate-100">服务端 30Hz Tick 耗时（SSE 60s 滚动窗口）</h2>
          <p class="text-[11px] text-slate-500">
            红线阈值 33.3ms（单帧预算上限），叠加实时 Goroutines 遥测
          </p>
        </div>
        <span class="text-[11px] font-mono tabular-nums text-slate-400">
          已采集 {{ stream.pulseHistory.length }} / 60 点
        </span>
      </div>
      <EChartBox :option="tickChartOption" height="250px" />
    </div>

    <!-- Balance Row: Weapon Quadrant + Character Comparison -->
    <div class="grid grid-cols-1 xl:grid-cols-2 gap-4">
      <!-- Weapon Quadrant -->
      <div class="ops-card p-4 flex flex-col">
        <div class="flex items-center justify-between mb-2">
          <div>
            <h2 class="text-sm font-semibold text-slate-100">武器强度象限气泡图</h2>
            <p class="text-[11px] text-slate-500">X 轴出场率 · Y 轴通关胜率 · 气泡大小代表场均伤害</p>
          </div>
        </div>

        <StateBanner
          v-if="loading && !balance"
          mode="loading"
          compact
        />
        <StateBanner
          v-else-if="!balance?.weapons?.length"
          mode="empty"
          title="暂无武器对局统计"
          description="完成至少一局地牢战斗后即可呈现武器象限分布"
          compact
        />
        <template v-else>
          <EChartBox :option="weaponChartOption" height="260px" />
          <div class="flex flex-wrap gap-2 mt-2 pt-2 border-t border-border">
            <div
              v-for="w in balance.weapons"
              :key="w.weapon_id"
              class="flex items-center gap-1.5 px-2 py-1 rounded bg-obsidian border border-border text-[11px]"
            >
              <PixelSprite :src="getWeaponMeta(w.weapon_id).sprite" :alt="w.name" :size="16" />
              <span class="text-slate-300">{{ w.name || getWeaponMeta(w.weapon_id).displayName }}</span>
              <span class="font-mono tabular-nums text-healthy">{{ formatPercent(w.win_rate, 0) }}</span>
            </div>
          </div>
        </template>
      </div>

      <!-- Character Performance -->
      <div class="ops-card p-4 flex flex-col">
        <div class="mb-2">
          <h2 class="text-sm font-semibold text-slate-100">角色表现多维对比</h2>
          <p class="text-[11px] text-slate-500">6 角色胜率、存活率与场均输出/承伤明细</p>
        </div>

        <StateBanner v-if="loading && !balance" mode="loading" compact />
        <StateBanner
          v-else-if="!balance?.characters?.length"
          mode="empty"
          title="暂无角色表现数据"
          compact
        />
        <template v-else>
          <EChartBox :option="characterChartOption" height="210px" />
          <div class="mt-2 overflow-x-auto border-t border-border pt-2">
            <table class="w-full text-xs">
              <thead>
                <tr class="text-slate-500 text-left">
                  <th class="py-1 font-medium">角色</th>
                  <th class="py-1 font-medium text-right">出场</th>
                  <th class="py-1 font-medium text-right">胜率</th>
                  <th class="py-1 font-medium text-right">场均输出</th>
                  <th class="py-1 font-medium text-right">场均承伤</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-border/50">
                <tr v-for="c in balance.characters" :key="c.character_id">
                  <td class="py-1.5 flex items-center gap-2">
                    <PixelSprite :src="getCharacterMeta(c.character_id).sprite" :alt="c.name" :size="18" />
                    <span class="text-slate-200">{{ c.name || getCharacterMeta(c.character_id).displayName }}</span>
                  </td>
                  <td class="py-1.5 text-right font-mono tabular-nums text-slate-300">{{ c.picks }}</td>
                  <td class="py-1.5 text-right font-mono tabular-nums text-healthy">{{ formatPercent(c.win_rate) }}</td>
                  <td class="py-1.5 text-right font-mono tabular-nums text-gold">{{ Math.round(c.avg_damage_dealt) }}</td>
                  <td class="py-1.5 text-right font-mono tabular-nums text-hp">{{ Math.round(c.avg_damage_taken) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </template>
      </div>
    </div>

    <!-- Economy & Funnel Row -->
    <div class="grid grid-cols-1 xl:grid-cols-3 gap-4">
      <!-- Coin Faucet vs Sink -->
      <div class="ops-card p-4 xl:col-span-2">
        <div class="flex items-center justify-between mb-2">
          <div class="flex items-center gap-2">
            <PixelSprite src="/sprites/icon_coin_blue.png" alt="蓝币" :size="18" />
            <div>
              <h2 class="text-sm font-semibold text-slate-100">蓝币经济：水龙头 vs 回收池（近 {{ days }} 天）</h2>
              <p class="text-[11px] text-slate-500">正柱为流入（对局结算 + 运营发放），负柱为消耗（解锁 + 升级）</p>
            </div>
          </div>
          <Coins class="w-4 h-4 text-gems" />
        </div>

        <StateBanner v-if="loading && !overview" mode="loading" compact />
        <StateBanner
          v-else-if="!overview?.coin_flow?.length"
          mode="empty"
          title="暂无蓝币流水统计"
          compact
        />
        <EChartBox v-else :option="coinFlowOption" height="250px" />
      </div>

      <!-- Stage Funnel & Boss Win Rates -->
      <div class="ops-card p-4 flex flex-col">
        <div class="flex items-center justify-between mb-2 gap-2">
          <div class="min-w-0">
            <h2 class="text-sm font-semibold text-slate-100">关卡折损漏斗 & Boss 胜率</h2>
            <p class="text-[11px] text-slate-500 break-words">{{ stageFunnelSummaryText }}</p>
          </div>
          <Skull class="w-4 h-4 text-hp shrink-0" />
        </div>

        <StateBanner v-if="loading && !balance" mode="loading" compact />
        <StateBanner
          v-else-if="!balance?.stage_funnel?.length && !balance?.bosses?.length"
          mode="empty"
          title="暂无关卡与 Boss 数据"
          compact
        />
        <template v-else>
          <EChartBox
            v-if="balance?.stage_funnel?.length"
            :option="stageFunnelOption"
            :height="stageFunnelHeight"
          />

          <div v-if="balance?.bosses?.length" class="mt-3 pt-3 border-t border-border space-y-2">
            <div class="text-[11px] font-medium text-slate-400">各 Boss 通关率对比</div>
            <div
              v-for="b in balance.bosses"
              :key="b.boss_id"
              class="p-2.5 rounded-lg bg-obsidian border border-border flex items-center justify-between gap-2.5"
            >
              <div class="flex items-center gap-2.5 min-w-0">
                <div
                  class="w-9 h-9 rounded-md border flex items-center justify-center shrink-0"
                  :style="{
                    backgroundColor: `${getBossColor(b.boss_id)}24`,
                    borderColor: `${getBossColor(b.boss_id)}66`,
                  }"
                >
                  <PixelSprite
                    v-if="getBossSprite(b.boss_id)"
                    :src="getBossSprite(b.boss_id)!"
                    :alt="b.name || getBossName(b.boss_id)"
                    :size="28"
                  />
                  <Skull v-else class="w-4 h-4 text-hp" />
                </div>
                <div class="min-w-0">
                  <div class="text-xs font-semibold text-slate-200 truncate">
                    {{ b.name || BOSSES[b.boss_id]?.displayName || getBossName(b.boss_id) }}
                  </div>
                  <div class="text-[11px] font-mono tabular-nums text-slate-500">
                    遭遇 {{ b.matches }} 局 · 击败 {{ b.victories }} 次
                  </div>
                </div>
              </div>
              <span
                class="text-sm font-bold font-mono tabular-nums shrink-0"
                :class="(b.win_rate > 1 ? b.win_rate : b.win_rate * 100) >= 50 ? 'text-healthy' : 'text-hp'"
              >
                {{ formatPercent(b.win_rate) }}
              </span>
            </div>
          </div>
        </template>
      </div>
    </div>
  </div>
</template>
