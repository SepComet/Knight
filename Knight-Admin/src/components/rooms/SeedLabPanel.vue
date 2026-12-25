<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import type { EChartsOption } from 'echarts'
import {
  Activity,
  CheckCircle2,
  Compass,
  Dice5,
  Download,
  FlaskConical,
  ImageDown,
  Play,
  Route,
  Timer,
} from 'lucide-vue-next'
import { benchmarkSeeds, inspectSeed } from '@/api/endpoints'
import { useToastStore } from '@/stores/toast'
import type {
  SeedBenchmarkMode,
  SeedBenchmarkResult,
  SeedFloorInspect,
  SeedFloorNode,
  SeedInspectResult,
} from '@/types/admin'
import {
  getBossColor,
  getBossName,
  getEnemyMeta,
  getRoomDisplayName,
  getRoomRoleMeta,
} from '@/constants/gameMeta'
import { formatNumber, formatPercent } from '@/utils/format'
import EChartBox from '@/components/common/EChartBox.vue'
import PixelSprite from '@/components/common/PixelSprite.vue'
import StateBanner from '@/components/common/StateBanner.vue'

const props = defineProps<{
  initialSeed?: string
}>()

const toast = useToastStore()

// ===== Part A: Single Seed Inspect =====
const seedInput = ref('10086')
const inspectLoading = ref(false)
const inspectError = ref('')
const inspectData = ref<SeedInspectResult | null>(null)
const hoveredNode = ref<{ stage: string; node: SeedFloorNode } | null>(null)

async function runInspect(overrideSeed?: string) {
  const target = (overrideSeed ?? seedInput.value).trim()
  if (!target) {
    toast.error('请输入要复现的 Seed 数值')
    return
  }
  if (!/^\d+$/.test(target)) {
    toast.error('Seed 必须为非负整数')
    return
  }
  seedInput.value = target
  inspectLoading.value = true
  inspectError.value = ''
  hoveredNode.value = null
  try {
    inspectData.value = await inspectSeed(target)
  } catch (err) {
    inspectError.value = err instanceof Error ? err.message : '解析 Seed 拓扑失败'
  } finally {
    inspectLoading.value = false
  }
}

function randomizeSeed() {
  const hi = Math.floor(Math.random() * 900000) + 100000
  const lo = Math.floor(Math.random() * 900000) + 100000
  seedInput.value = `${hi}${lo}`
  runInspect()
}

watch(
  () => props.initialSeed,
  (val) => {
    if (val && val.trim()) {
      runInspect(val.trim())
    }
  },
  { immediate: true },
)

// 5x5 SVG topology helpers (+X East right, +Y North top)
const CELL = 44
const GAP = 8
const PAD = 14
const SVG_SIZE = PAD * 2 + CELL * 5 + GAP * 4
const DOOR_N = 1
const DOOR_E = 4

function nodePos(gridX: number, gridY: number) {
  const col = gridX
  const row = 4 - gridY
  const cx = PAD + col * (CELL + GAP) + CELL / 2
  const cy = PAD + row * (CELL + GAP) + CELL / 2
  return { cx, cy, left: cx - CELL / 2, top: cy - CELL / 2 }
}

function floorEdges(floor: SeedFloorInspect) {
  const byCoord = new Map<string, SeedFloorNode>()
  for (const n of floor.nodes) {
    byCoord.set(`${n.grid_x},${n.grid_y}`, n)
  }

  // Consecutive pairs along main_path_node_ids
  const mainEdgeSet = new Set<string>()
  const mp = floor.main_path_node_ids ?? []
  for (let i = 0; i + 1 < mp.length; i++) {
    const a = mp[i]
    const b = mp[i + 1]
    mainEdgeSet.add(`${Math.min(a, b)}-${Math.max(a, b)}`)
  }

  const edges: { key: string; x1: number; y1: number; x2: number; y2: number; onMain: boolean }[] = []
  for (const n of floor.nodes) {
    const p1 = nodePos(n.grid_x, n.grid_y)
    if ((n.doors_mask & DOOR_N) !== 0) {
      const nb = byCoord.get(`${n.grid_x},${n.grid_y + 1}`)
      if (nb) {
        const p2 = nodePos(nb.grid_x, nb.grid_y)
        const edgeKey = `${Math.min(n.node_id, nb.node_id)}-${Math.max(n.node_id, nb.node_id)}`
        edges.push({
          key: `${n.node_id}-N-${nb.node_id}`,
          x1: p1.cx,
          y1: p1.cy,
          x2: p2.cx,
          y2: p2.cy,
          onMain: mainEdgeSet.has(edgeKey),
        })
      }
    }
    if ((n.doors_mask & DOOR_E) !== 0) {
      const nb = byCoord.get(`${n.grid_x + 1},${n.grid_y}`)
      if (nb) {
        const p2 = nodePos(nb.grid_x, nb.grid_y)
        const edgeKey = `${Math.min(n.node_id, nb.node_id)}-${Math.max(n.node_id, nb.node_id)}`
        edges.push({
          key: `${n.node_id}-E-${nb.node_id}`,
          x1: p1.cx,
          y1: p1.cy,
          x2: p2.cx,
          y2: p2.cy,
          onMain: mainEdgeSet.has(edgeKey),
        })
      }
    }
  }
  return edges
}

function mainPathPolyline(floor: SeedFloorInspect): string {
  const byId = new Map<number, SeedFloorNode>()
  for (const n of floor.nodes) byId.set(n.node_id, n)
  return (floor.main_path_node_ids ?? [])
    .map((id) => byId.get(id))
    .filter((n): n is SeedFloorNode => Boolean(n))
    .map((n) => {
      const p = nodePos(n.grid_x, n.grid_y)
      return `${p.cx},${p.cy}`
    })
    .join(' ')
}

const inspectFloors = computed(() => inspectData.value?.floors ?? [])

const inspectFloorCount = computed(() => inspectFloors.value.length || 5)

const inspectStageRangeLabel = computed(() => {
  const floors = inspectFloors.value
  if (!floors.length) return '1-1 ~ 1-5'
  if (floors.length === 1) return floors[0].stage
  return `${floors[0].stage} ~ ${floors[floors.length - 1].stage}`
})

const inspectBossStage = computed(() => {
  const floors = inspectFloors.value
  const bossFloor = floors.find((f) =>
    f.nodes.some((n) => getRoomRoleMeta(n.role, n.role_name).key === 'boss'),
  )
  if (bossFloor) return bossFloor.stage
  if (floors.length > 0) return floors[floors.length - 1].stage
  return '1-5'
})

const inspectStageBosses = computed(() => {
  const list = inspectData.value?.stage_bosses ?? []
  const minorCount = inspectFloorCount.value
  return list
    .filter((id) => Number.isFinite(id) && id > 0)
    .map((bossId, idx) => ({
      majorStage: idx + 1,
      stageTitle: `第 ${idx + 1} 大关`,
      bossStageCode: `${idx + 1}-${minorCount}`,
      isFinalMajor: idx === list.length - 1,
      bossId,
      name: getBossName(bossId),
      color: getBossColor(bossId),
      sprite: getEnemyMeta(bossId).sprite,
    }))
})

function isBossFloor(fl: SeedFloorInspect, idx: number, total: number): boolean {
  return (
    fl.nodes.some((n) => getRoomRoleMeta(n.role, n.role_name).key === 'boss') ||
    (total > 0 && idx === total - 1)
  )
}

const totalInspectRooms = computed(() => {
  return inspectFloors.value.reduce((sum, f) => sum + (f.room_count ?? f.nodes.length), 0)
})

const totalMainPathSteps = computed(() => {
  return inspectFloors.value.reduce((sum, f) => sum + (f.main_path_len ?? 0), 0)
})

const bossRoomSummary = computed(() => {
  const bossNode = inspectFloors.value
    .flatMap((f) => f.nodes)
    .find((n) => getRoomRoleMeta(n.role, n.role_name).key === 'boss')
  if (!bossNode) return null
  return {
    mapId: bossNode.map_id,
    label: getRoomDisplayName(bossNode.map_id),
  }
})

// ===== Part B: Batch Seed Benchmark =====
const benchMode = ref<SeedBenchmarkMode>('random')
const benchStartSeed = ref('10000')
const benchCount = ref<number>(1000)
const benchLoading = ref(false)
const benchError = ref('')
const benchData = ref<SeedBenchmarkResult | null>(null)

const roomChartRef = ref<InstanceType<typeof EChartBox> | null>(null)
const roleChartRef = ref<InstanceType<typeof EChartBox> | null>(null)
const distChartRef = ref<InstanceType<typeof EChartBox> | null>(null)
const bossChartRef = ref<InstanceType<typeof EChartBox> | null>(null)

function randomizeBenchStartSeed() {
  const hi = Math.floor(Math.random() * 900000) + 100000
  const lo = Math.floor(Math.random() * 900000) + 100000
  benchStartSeed.value = `${hi}${lo}`
}

async function runBenchmark() {
  const start = benchStartSeed.value.trim()
  if (benchMode.value === 'sequential' && (!start || !/^\d+$/.test(start))) {
    toast.error('连续种子模式下，起始种子必须为非负整数')
    return
  }
  const n = Math.floor(Number(benchCount.value))
  if (!Number.isFinite(n) || n < 1 || n > 5000) {
    toast.error('样本数必须在 1 ~ 5000 之间')
    return
  }
  benchCount.value = n
  benchLoading.value = true
  benchError.value = ''
  try {
    benchData.value = await benchmarkSeeds(
      n,
      benchMode.value,
      benchMode.value === 'sequential' ? start : undefined,
    )
    const modeLabel = benchMode.value === 'random' ? '随机抽样' : `连续 Seed ${start}`
    toast.success(`批量拓扑压测完成（${modeLabel} · ${n} 组种子，耗时 ${benchData.value.total_duration_ms.toFixed(1)} ms）`)
  } catch (err) {
    benchError.value = err instanceof Error ? err.message : '批量种子统计失败'
    toast.error(benchError.value)
  } finally {
    benchLoading.value = false
  }
}

const benchResultTag = computed(() => {
  const d = benchData.value
  if (!d) return 'sample'
  return d.mode === 'random' ? 'random' : `seed-${d.start_seed}`
})

const DEFAULT_STAGE_KEYS = ['1-1', '1-2', '1-3', '1-4', '1-5']

function compareStageKey(a: string, b: string): number {
  const pa = a.split('-').map(Number)
  const pb = b.split('-').map(Number)
  if (pa.length === 2 && pb.length === 2 && pa.every(Number.isFinite) && pb.every(Number.isFinite)) {
    if (pa[0] !== pb[0]) return pa[0] - pb[0]
    return pa[1] - pb[1]
  }
  return a.localeCompare(b)
}

const stageKeys = computed(() => {
  const hist = benchData.value?.room_count_histogram ?? {}
  const keys = Object.keys(hist).sort(compareStageKey)
  return keys.length ? keys : DEFAULT_STAGE_KEYS
})

const benchFinalStage = computed(() => {
  const keys = stageKeys.value
  return keys.length ? keys[keys.length - 1] : '1-5'
})

const benchStageListLabel = computed(() => stageKeys.value.join(' / '))

const benchStageRangeLabel = computed(() => {
  const keys = stageKeys.value
  if (!keys.length) return '1-1 ~ 1-5'
  if (keys.length === 1) return keys[0]
  return `${keys[0]} ~ ${keys[keys.length - 1]}`
})

const STAGE_COLOR_PALETTE = [
  '#58A6FF', // 1-1
  '#39C5CF', // 1-2
  '#3FB950', // 1-3
  '#F2B84B', // 1-4
  '#E5534B', // 1-5 (本大关 Boss)
  '#8B5CF6',
  '#FB923C',
  '#F472B6',
]

const stageColors: Record<string, string> = {
  '1-1': '#58A6FF',
  '1-2': '#39C5CF',
  '1-3': '#3FB950',
  '1-4': '#F2B84B',
  '1-5': '#E5534B',
}

function getStageColor(stage: string, index: number): string {
  return stageColors[stage] ?? STAGE_COLOR_PALETTE[index % STAGE_COLOR_PALETTE.length]
}

function formatBenchStageLegend(stage: string, index: number, total: number): string {
  return total > 0 && index === total - 1 ? `${stage} (本大关 Boss)` : stage
}

// Chart 1: Room Count Histogram (dynamic minor stages, default 1-1 ~ 1-5)
const roomCountOption = computed<EChartsOption>(() => {
  const hist = benchData.value?.room_count_histogram ?? {}
  const roomNumSet = new Set<number>()
  for (const s of stageKeys.value) {
    for (const k of Object.keys(hist[s] ?? {})) {
      roomNumSet.add(Number(k))
    }
  }
  const xCats = Array.from(roomNumSet).sort((a, b) => a - b)

  return {
    backgroundColor: 'transparent',
    tooltip: { trigger: 'axis', backgroundColor: '#0D1117', borderColor: '#2A313C', textStyle: { color: '#E6EDF3', fontSize: 12 } },
    legend: { top: 2, textStyle: { color: '#94A3B8', fontSize: 11 } },
    grid: { left: 44, right: 16, top: 36, bottom: 28 },
    xAxis: {
      type: 'category',
      data: xCats.map((c) => `${c} 房`),
      axisLabel: { color: '#94A3B8', fontSize: 11 },
      axisLine: { lineStyle: { color: '#2A313C' } },
    },
    yAxis: {
      type: 'value',
      axisLabel: { color: '#94A3B8', fontSize: 11 },
      splitLine: { lineStyle: { color: '#1F2630' } },
    },
    series: stageKeys.value.map((st, idx) => ({
      name: formatBenchStageLegend(st, idx, stageKeys.value.length),
      type: 'bar',
      barMaxWidth: 18,
      itemStyle: { color: getStageColor(st, idx), borderRadius: [3, 3, 0, 0] },
      data: xCats.map((c) => hist[st]?.[String(c)] ?? 0),
    })),
  }
})

// Chart 2: Functional Room Frequency Bar (shop / ore / supply / elite)
const roleFreqOption = computed<EChartsOption>(() => {
  const freq = benchData.value?.role_frequency ?? {}
  const roles = ['shop', 'ore', 'supply', 'elite']
  const roleLabels: Record<string, string> = {
    shop: '商店房 (shop)',
    ore: '矿石房 (ore)',
    supply: '补给房 (supply)',
    elite: '精英房 (elite)',
  }

  return {
    backgroundColor: 'transparent',
    tooltip: {
      trigger: 'axis',
      backgroundColor: '#0D1117',
      borderColor: '#2A313C',
      textStyle: { color: '#E6EDF3', fontSize: 12 },
      valueFormatter: (v) => `${Number(v).toFixed(1)}%`,
    },
    legend: { top: 2, textStyle: { color: '#94A3B8', fontSize: 11 } },
    grid: { left: 48, right: 16, top: 36, bottom: 28 },
    xAxis: {
      type: 'category',
      data: roles.map((r) => roleLabels[r]),
      axisLabel: { color: '#94A3B8', fontSize: 11 },
      axisLine: { lineStyle: { color: '#2A313C' } },
    },
    yAxis: {
      type: 'value',
      max: 100,
      axisLabel: { color: '#94A3B8', fontSize: 11, formatter: '{value}%' },
      splitLine: { lineStyle: { color: '#1F2630' } },
    },
    series: stageKeys.value.map((st, idx) => ({
      name: formatBenchStageLegend(st, idx, stageKeys.value.length),
      type: 'bar',
      barMaxWidth: 18,
      itemStyle: { color: getStageColor(st, idx), borderRadius: [3, 3, 0, 0] },
      data: roles.map((r) => {
        const raw = freq[st]?.[r] ?? 0
        return Number((raw > 1 ? raw : raw * 100).toFixed(2))
      }),
    })),
  }
})

// Chart 3: Main Path Distance Distribution
const mainPathDistOption = computed<EChartsOption>(() => {
  const dist = benchData.value?.main_path_dist_histogram ?? {}
  const keys = Object.keys(dist).sort((a, b) => Number(a) - Number(b))
  return {
    backgroundColor: 'transparent',
    tooltip: { trigger: 'axis', backgroundColor: '#0D1117', borderColor: '#2A313C', textStyle: { color: '#E6EDF3', fontSize: 12 } },
    grid: { left: 48, right: 16, top: 24, bottom: 28 },
    xAxis: {
      type: 'category',
      data: keys.map((k) => `距离 ${k}`),
      axisLabel: { color: '#94A3B8', fontSize: 11 },
      axisLine: { lineStyle: { color: '#2A313C' } },
    },
    yAxis: {
      type: 'value',
      axisLabel: { color: '#94A3B8', fontSize: 11 },
      splitLine: { lineStyle: { color: '#1F2630' } },
    },
    series: [
      {
        name: '小关样本频次',
        type: 'bar',
        barMaxWidth: 34,
        itemStyle: {
          color: '#3FB950',
          borderRadius: [4, 4, 0, 0],
        },
        data: keys.map((k) => dist[k] ?? 0),
      },
    ],
  }
})

// Chart 4: Boss Split Pie
const bossSplitOption = computed<EChartsOption>(() => {
  const items = benchData.value?.boss_distribution ?? []
  return {
    backgroundColor: 'transparent',
    tooltip: {
      trigger: 'item',
      backgroundColor: '#0D1117',
      borderColor: '#2A313C',
      textStyle: { color: '#E6EDF3', fontSize: 12 },
      formatter: '{b}: {c} 次 ({d}%)',
    },
    legend: { bottom: 0, textStyle: { color: '#CBD5E1', fontSize: 11 } },
    series: [
      {
        name: 'Boss 分配',
        type: 'pie',
        radius: ['44%', '72%'],
        center: ['50%', '45%'],
        label: {
          color: '#E6EDF3',
          fontSize: 11,
          formatter: '{b}\n{c} 次 ({d}%)',
        },
        data: items.map((b) => ({
          name: b.name || getBossName(b.boss_id),
          value: b.count,
          itemStyle: {
            color: getBossColor(b.boss_id),
          },
        })),
      },
    ],
  }
})

// ===== Export CSV (UTF-8 BOM for Excel / Thesis tables) =====
function exportBenchmarkCsv() {
  const d = benchData.value
  if (!d) return
  const mode = d.mode ?? 'sequential'
  const rows: string[][] = [
    ['Section', 'Stage/Category', 'Key', 'Value', 'Ratio(%)'],
    ['Summary', 'All', 'sampling_mode', mode, ''],
    ['Summary', 'All', 'start_seed', mode === 'random' ? 'crypto/rand' : d.start_seed, ''],
    ['Summary', 'All', 'sample_count', String(d.count), ''],
    ['Summary', 'All', 'total_duration_ms', d.total_duration_ms.toFixed(3), ''],
    ['Summary', 'All', 'avg_micros_per_run', d.avg_micros_per_run.toFixed(3), ''],
    [
      'Summary',
      'All',
      'constraint_pass_count',
      String(d.constraint_pass_count),
      formatPercent(d.constraint_pass_rate, 2),
    ],
  ]

  const histStages = Object.keys(d.room_count_histogram ?? {}).sort(compareStageKey)
  for (let i = 0; i < histStages.length; i++) {
    const st = histStages[i]
    const stageLabel = formatBenchStageLegend(st, i, histStages.length)
    const map = d.room_count_histogram[st]
    for (const k of Object.keys(map).sort((a, b) => Number(a) - Number(b))) {
      const cnt = map[k]
      rows.push(['RoomCountHistogram', stageLabel, `${k}_rooms`, String(cnt), ((cnt / d.count) * 100).toFixed(2)])
    }
  }

  const roleStages = Object.keys(d.role_frequency ?? {}).sort(compareStageKey)
  for (let i = 0; i < roleStages.length; i++) {
    const st = roleStages[i]
    const stageLabel = formatBenchStageLegend(st, i, roleStages.length)
    const map = d.role_frequency[st]
    for (const role of Object.keys(map).sort()) {
      const raw = map[role]
      const pct = raw > 1 ? raw : raw * 100
      rows.push(['RoleFrequency', stageLabel, role, raw.toFixed(4), pct.toFixed(2)])
    }
  }

  for (const dist of Object.keys(d.main_path_dist_histogram ?? {}).sort((a, b) => Number(a) - Number(b))) {
    const cnt = d.main_path_dist_histogram[dist]
    rows.push(['MainPathDistance', 'AllStages', `dist_${dist}`, String(cnt), ''])
  }

  const bossStageLabel = `${benchFinalStage.value} (本大关 Boss)`
  for (const b of d.boss_distribution ?? []) {
    const pct = b.ratio > 1 ? b.ratio : b.ratio * 100
    rows.push(['BossDistribution', bossStageLabel, `${b.boss_id}_${b.name}`, String(b.count), pct.toFixed(2)])
  }

  const csv = '\uFEFF' + rows.map((r) => r.map((cell) => `"${String(cell).replace(/"/g, '""')}"`).join(',')).join('\n')
  const blob = new Blob([csv], { type: 'text/csv;charset=utf-8;' })
  const url = URL.createObjectURL(blob)
  try {
    const a = document.createElement('a')
    a.href = url
    a.download = `knight-seed-benchmark-${benchResultTag.value}-n${d.count}.csv`
    document.body.appendChild(a)
    a.click()
    a.remove()
    toast.success('已导出 UTF-8 CSV 统计表')
  } finally {
    URL.revokeObjectURL(url)
  }
}

function downloadDataUrl(dataUrl: string, filename: string) {
  const a = document.createElement('a')
  a.href = dataUrl
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
}

function exportSingleChartPng(chartRef: InstanceType<typeof EChartBox> | null, suffix: string) {
  const url = chartRef?.getDataURL({ type: 'png', pixelRatio: 2, backgroundColor: '#161B22' })
  if (!url) {
    toast.error('图表尚未就绪')
    return
  }
  const d = benchData.value
  downloadDataUrl(url, `seed-benchmark-${suffix}-${benchResultTag.value}-n${d?.count ?? 0}.png`)
  toast.success(`已导出图表 PNG (${suffix})`)
}

// Composite 2x2 PNG export stitching all 4 ECharts getDataURL images
async function exportAllChartsPng() {
  const d = benchData.value
  if (!d) return
  const entries = [
    { title: `各小关房间数直方图 (${benchStageListLabel.value})`, url: roomChartRef.value?.getDataURL() },
    { title: '功能房出现频率 (%)', url: roleChartRef.value?.getDataURL() },
    { title: '主干最短路径距离分布', url: distChartRef.value?.getDataURL() },
    { title: `${benchFinalStage.value} 本大关 Boss 随机分配均衡性`, url: bossChartRef.value?.getDataURL() },
  ]
  if (entries.some((e) => !e.url)) {
    toast.error('请等待图表渲染完成后再导出')
    return
  }

  const loadImage = (src: string) =>
    new Promise<HTMLImageElement>((resolve, reject) => {
      const img = new Image()
      img.onload = () => resolve(img)
      img.onerror = reject
      img.src = src
    })

  try {
    const imgs = await Promise.all(entries.map((e) => loadImage(e.url!)))
    const cellW = 760
    const cellH = 420
    const headerH = 84
    const gap = 24
    const outW = cellW * 2 + gap * 3
    const outH = headerH + cellH * 2 + gap * 3

    const canvas = document.createElement('canvas')
    canvas.width = outW
    canvas.height = outH
    const ctx = canvas.getContext('2d')
    if (!ctx) return

    ctx.fillStyle = '#0D1117'
    ctx.fillRect(0, 0, outW, outH)

    const sampleDesc = d.mode === 'random' ? 'crypto/rand 随机抽样' : `连续 Seed ${d.start_seed}`
    ctx.fillStyle = '#E6EDF3'
    ctx.font = 'bold 26px sans-serif'
    ctx.fillText(`Knight 地牢拓扑算法批量统计报告 (${sampleDesc}, N=${d.count})`, gap, 38)
    ctx.fillStyle = '#94A3B8'
    ctx.font = '16px ui-monospace, monospace'
    ctx.fillText(
      `Total: ${d.total_duration_ms.toFixed(1)} ms  |  Avg: ${d.avg_micros_per_run.toFixed(1)} μs/run  |  Hard Constraints Pass: ${formatPercent(d.constraint_pass_rate, 2)} (${d.constraint_pass_count}/${d.count})`,
      gap,
      68,
    )

    imgs.forEach((img, idx) => {
      const col = idx % 2
      const row = Math.floor(idx / 2)
      const x = gap + col * (cellW + gap)
      const y = headerH + gap + row * (cellH + gap)

      ctx.fillStyle = '#161B22'
      ctx.fillRect(x, y, cellW, cellH)
      ctx.strokeStyle = '#2A313C'
      ctx.lineWidth = 2
      ctx.strokeRect(x, y, cellW, cellH)

      ctx.fillStyle = '#F2B84B'
      ctx.font = 'bold 16px sans-serif'
      ctx.fillText(entries[idx].title, x + 16, y + 28)
      ctx.drawImage(img, x + 12, y + 40, cellW - 24, cellH - 52)
    })

    downloadDataUrl(canvas.toDataURL('image/png'), `knight-seed-benchmark-report-${benchResultTag.value}-n${d.count}.png`)
    toast.success('已导出 4 图合集 PNG 报告')
  } catch {
    // Fallback to exporting the primary room histogram PNG
    exportSingleChartPng(roomChartRef.value, 'room-histogram')
  }
}

onMounted(() => {
  if (!inspectData.value && !inspectLoading.value) {
    runInspect(props.initialSeed || seedInput.value)
  }
})
</script>

<template>
  <div class="space-y-6">
    <!-- ==================== PART A: SINGLE SEED INSPECT ==================== -->
    <section class="ops-card p-4 space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 class="text-sm font-bold text-slate-100 flex items-center gap-2">
            <Compass class="w-4 h-4 text-gold" />
            <span>单局 Seed 拓扑复现（{{ inspectStageRangeLabel }} 确定性生成）</span>
          </h2>
          <p class="text-xs text-slate-500 mt-0.5">
            直接调用服务端同款 PCG 地牢生成算法，还原任意对局的 {{ inspectFloorCount }} 小关 5×5 网格结构、主干最短路径与本大关 Boss 分配
          </p>
        </div>

        <form class="flex flex-wrap items-center gap-2" @submit.prevent="runInspect()">
          <input
            v-model="seedInput"
            type="text"
            placeholder="输入地牢 Seed..."
            class="ops-input w-52 text-xs font-mono tabular-nums"
          />
          <button type="button" class="ops-btn-ghost text-xs" @click="randomizeSeed">
            <Dice5 class="w-3.5 h-3.5 text-energy" />
            随机 Seed
          </button>
          <button type="submit" class="ops-btn-gold text-xs" :disabled="inspectLoading">
            <Play class="w-3.5 h-3.5" />
            {{ inspectLoading ? '解析中...' : '解析拓扑' }}
          </button>
        </form>
      </div>

      <StateBanner v-if="inspectLoading && !inspectData" mode="loading" compact />
      <StateBanner v-else-if="inspectError" mode="error" :title="inspectError" @retry="runInspect()" />

      <div v-else-if="inspectData" class="space-y-4">
        <!-- Boss & Summary Strip -->
        <div class="grid grid-cols-1 md:grid-cols-4 gap-3">
          <div class="p-3 rounded-lg bg-obsidian border border-border flex items-center gap-3 md:col-span-2">
            <div
              class="w-11 h-11 rounded-lg border flex items-center justify-center shrink-0"
              :style="{
                backgroundColor: `${getBossColor(inspectData.boss_id)}24`,
                borderColor: `${getBossColor(inspectData.boss_id)}66`,
              }"
            >
              <PixelSprite
                :src="getEnemyMeta(inspectData.boss_id).sprite"
                :alt="inspectData.boss_name || getBossName(inspectData.boss_id)"
                :size="34"
              />
            </div>
            <div class="min-w-0">
              <div class="text-[11px] text-slate-500">{{ inspectBossStage }} 本大关 Boss 分配</div>
              <div class="text-sm font-bold text-slate-100 flex flex-wrap items-center gap-2">
                <span>{{ inspectData.boss_name || getBossName(inspectData.boss_id) }}</span>
                <span class="px-1.5 py-0.5 rounded bg-panel border border-border text-[10px] font-mono text-gold">
                  Boss #{{ inspectData.boss_id }}
                </span>
                <span
                  v-if="bossRoomSummary"
                  class="px-1.5 py-0.5 rounded bg-hp/15 border border-hp/35 text-[10px] font-mono text-hp"
                >
                  {{ bossRoomSummary.label }}
                </span>
              </div>
            </div>
          </div>

          <div class="p-3 rounded-lg bg-obsidian border border-border">
            <div class="text-[11px] text-slate-500">当前 Seed</div>
            <div class="text-sm font-bold font-mono tabular-nums text-energy mt-0.5 truncate" :title="inspectData.seed">
              {{ inspectData.seed }}
            </div>
          </div>

          <div class="p-3 rounded-lg bg-obsidian border border-border">
            <div class="text-[11px] text-slate-500">{{ inspectFloorCount }} 小关总房数 / 主干总步数</div>
            <div class="text-sm font-bold font-mono tabular-nums text-gold mt-0.5">
              {{ totalInspectRooms }} 房 · {{ totalMainPathSteps }} 步
            </div>
          </div>
        </div>

        <!-- 3-Major-Stage Without-Replacement Boss Sequence -->
        <div
          v-if="inspectStageBosses.length > 0"
          class="p-3 rounded-lg bg-obsidian/90 border border-border space-y-2.5"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="text-xs font-semibold text-slate-200 flex items-center gap-2">
              <span>{{ inspectStageBosses.length }} 大关无放回 Boss 序列</span>
              <span class="px-1.5 py-0.5 rounded bg-gems/15 border border-gems/35 text-[10px] font-mono text-purple-200">
                3×{{ inspectFloorCount }} 多大关体系
              </span>
            </div>
            <span class="text-[11px] text-slate-500">
              确定性洗牌 · 同一 Seed 下各大关 Boss 互不重复
            </span>
          </div>

          <div class="grid grid-cols-1 md:grid-cols-3 gap-2.5">
            <div
              v-for="sb in inspectStageBosses"
              :key="`major-boss-${sb.majorStage}`"
              class="p-2.5 rounded-lg bg-panel/80 border border-border flex items-center gap-2.5"
            >
              <div
                class="w-9 h-9 rounded-md border flex items-center justify-center shrink-0"
                :style="{
                  backgroundColor: `${sb.color}24`,
                  borderColor: `${sb.color}66`,
                }"
              >
                <PixelSprite :src="sb.sprite" :alt="sb.name" :size="28" />
              </div>
              <div class="min-w-0 flex-1">
                <div class="flex items-center gap-1.5 text-[11px]">
                  <span class="px-1.5 py-0.5 rounded bg-gold/15 border border-gold/35 text-gold font-mono font-semibold">
                    {{ sb.stageTitle }}
                  </span>
                  <span class="text-slate-500 font-mono">{{ sb.bossStageCode }}</span>
                  <span
                    v-if="sb.isFinalMajor"
                    class="px-1 py-0.5 rounded bg-hp/15 border border-hp/35 text-[10px] text-hp"
                  >
                    终局
                  </span>
                </div>
                <div class="text-xs font-bold text-slate-100 mt-1 flex items-center gap-1.5 truncate">
                  <span class="truncate">{{ sb.name }}</span>
                  <span class="text-[10px] font-mono text-slate-400 shrink-0">#{{ sb.bossId }}</span>
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- Dynamic Side-by-Side 5x5 Floor Maps -->
        <div class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
          <div
            v-for="(fl, idx) in inspectFloors"
            :key="fl.stage"
            class="p-3.5 rounded-lg bg-obsidian/80 border border-border space-y-2.5"
          >
            <div class="flex items-center justify-between text-xs gap-2">
              <div class="flex items-center gap-1.5 min-w-0">
                <span class="px-2 py-0.5 rounded bg-gold/15 text-gold border border-gold/40 font-mono font-bold shrink-0">
                  {{ fl.stage }}
                </span>
                <span
                  v-if="isBossFloor(fl, idx, inspectFloors.length)"
                  class="px-1.5 py-0.5 rounded bg-hp/15 border border-hp/35 text-[10px] text-hp font-medium shrink-0"
                >
                  本大关 Boss
                </span>
                <span class="text-slate-400 font-mono tabular-nums shrink-0">{{ fl.room_count }} 房</span>
              </div>
              <span class="inline-flex items-center gap-1 text-[11px] font-mono tabular-nums text-healthy shrink-0">
                <Route class="w-3 h-3" />
                主干 {{ fl.main_path_len }} 步
              </span>
            </div>

            <div class="flex justify-center">
              <svg :viewBox="`0 0 ${SVG_SIZE} ${SVG_SIZE}`" class="w-full max-w-[270px] h-auto select-none">
                <!-- Background 5x5 guide -->
                <template v-for="gx in 5" :key="`g-x-${gx}`">
                  <rect
                    v-for="gy in 5"
                    :key="`g-${gx}-${gy}`"
                    :x="PAD + (gx - 1) * (CELL + GAP)"
                    :y="PAD + (gy - 1) * (CELL + GAP)"
                    :width="CELL"
                    :height="CELL"
                    rx="6"
                    fill="#10151D"
                    stroke="#1D2430"
                    stroke-width="1"
                  />
                </template>

                <!-- Normal corridors -->
                <line
                  v-for="edge in floorEdges(fl).filter((e) => !e.onMain)"
                  :key="edge.key"
                  :x1="edge.x1"
                  :y1="edge.y1"
                  :x2="edge.x2"
                  :y2="edge.y2"
                  stroke="#3B4758"
                  stroke-width="3"
                  stroke-linecap="round"
                />

                <!-- Highlighted Main Path route (Start -> Portal/Boss) -->
                <polyline
                  v-if="fl.main_path_node_ids?.length > 1"
                  :points="mainPathPolyline(fl)"
                  fill="none"
                  stroke="#F2B84B"
                  stroke-width="5"
                  stroke-opacity="0.45"
                  stroke-linejoin="round"
                  stroke-linecap="round"
                />
                <line
                  v-for="edge in floorEdges(fl).filter((e) => e.onMain)"
                  :key="edge.key"
                  :x1="edge.x1"
                  :y1="edge.y1"
                  :x2="edge.x2"
                  :y2="edge.y2"
                  stroke="#F2B84B"
                  stroke-width="3"
                  stroke-linecap="round"
                />

                <!-- Nodes -->
                <g
                  v-for="node in fl.nodes"
                  :key="node.node_id"
                  class="cursor-pointer"
                  @mouseenter="hoveredNode = { stage: fl.stage, node }"
                  @mouseleave="hoveredNode = null"
                >
                  <rect
                    :x="nodePos(node.grid_x, node.grid_y).left"
                    :y="nodePos(node.grid_x, node.grid_y).top"
                    :width="CELL"
                    :height="CELL"
                    rx="7"
                    :fill="getRoomRoleMeta(node.role, node.role_name).bg"
                    :stroke="
                      node.on_main_path
                        ? '#F2B84B'
                        : getRoomRoleMeta(node.role, node.role_name).border
                    "
                    :stroke-width="node.on_main_path ? 2.2 : 1.4"
                  />

                  <!-- Distance badge (top-left) -->
                  <text
                    :x="nodePos(node.grid_x, node.grid_y).left + 4"
                    :y="nodePos(node.grid_x, node.grid_y).top + 10"
                    font-size="8"
                    font-family="ui-monospace, monospace"
                    :fill="node.on_main_path ? '#F2B84B' : '#94A3B8'"
                  >
                    d{{ node.dist_from_start }}
                  </text>

                  <!-- Short Chinese Role Glyph -->
                  <text
                    :x="nodePos(node.grid_x, node.grid_y).cx"
                    :y="nodePos(node.grid_x, node.grid_y).cy + 3"
                    text-anchor="middle"
                    dominant-baseline="middle"
                    font-size="13"
                    font-weight="700"
                    :fill="getRoomRoleMeta(node.role, node.role_name).color"
                  >
                    {{ getRoomRoleMeta(node.role, node.role_name).short }}
                  </text>

                  <!-- Map ID (bottom-right) -->
                  <text
                    :x="nodePos(node.grid_x, node.grid_y).left + CELL - 4"
                    :y="nodePos(node.grid_x, node.grid_y).top + CELL - 4"
                    text-anchor="end"
                    font-size="7.5"
                    font-family="ui-monospace, monospace"
                    fill="#94A3B8"
                  >
                    m{{ node.map_id }}
                  </text>
                </g>
              </svg>
            </div>

            <!-- Main path node chain -->
            <div class="text-[11px] font-mono tabular-nums text-slate-400 truncate" :title="fl.main_path_node_ids.join(' → ')">
              主干链：<span class="text-gold">{{ fl.main_path_node_ids.join(' → ') }}</span>
            </div>
          </div>
        </div>

        <!-- Role Legend + Hover Inspector -->
        <div class="flex flex-wrap items-center justify-between gap-2 px-3 py-2 rounded-lg bg-obsidian border border-border text-[11px]">
          <div class="flex flex-wrap items-center gap-3 text-slate-400">
            <span
              v-for="roleKey in ['start', 'normal', 'shop', 'ore', 'supply', 'elite', 'portal', 'boss']"
              :key="roleKey"
              class="inline-flex items-center gap-1"
            >
              <span
                class="w-4 h-4 rounded text-[10px] font-bold inline-flex items-center justify-center border"
                :style="{
                  color: getRoomRoleMeta(roleKey).color,
                  background: getRoomRoleMeta(roleKey).bg,
                  borderColor: getRoomRoleMeta(roleKey).border,
                }"
              >
                {{ getRoomRoleMeta(roleKey).short }}
              </span>
              <span>{{ getRoomRoleMeta(roleKey).label }}</span>
            </span>
          </div>

          <div v-if="hoveredNode" class="font-mono tabular-nums text-gold">
            [{{ hoveredNode.stage }}] Node #{{ hoveredNode.node.node_id }}
            ({{ hoveredNode.node.grid_x }},{{ hoveredNode.node.grid_y }}) ·
            {{ getRoomRoleMeta(hoveredNode.node.role, hoveredNode.node.role_name).label }} ·
            Map #{{ hoveredNode.node.map_id }} {{ getRoomDisplayName(hoveredNode.node.map_id) }} ·
            距起点 {{ hoveredNode.node.dist_from_start }} 步
          </div>
          <div v-else class="text-slate-500">悬停网格房间查看节点详情 · 金边高亮为主干最短路径</div>
        </div>
      </div>
    </section>

    <!-- ==================== PART B: BATCH SEED BENCHMARK ==================== -->
    <section class="ops-card p-4 space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 class="text-sm font-bold text-slate-100 flex items-center gap-2">
            <FlaskConical class="w-4 h-4 text-gems" />
            <span>地牢算法批量统计沙盘（Seed Benchmark）</span>
          </h2>
          <p class="text-xs text-slate-500 mt-0.5">
            批量抽样 1~5000 组种子评估房间分布、功能房频率、主干距离、Boss 均衡性与硬约束满足率（支持论文导出 CSV / PNG）
          </p>
        </div>

        <div v-if="benchData" class="flex items-center gap-2">
          <button type="button" class="ops-btn-shield text-xs" @click="exportBenchmarkCsv">
            <Download class="w-3.5 h-3.5" />
            导出 CSV
          </button>
          <button type="button" class="ops-btn-gems text-xs" @click="exportAllChartsPng">
            <ImageDown class="w-3.5 h-3.5" />
            导出 PNG
          </button>
        </div>
      </div>

      <!-- Benchmark Controls -->
      <form
        class="p-3.5 rounded-lg bg-obsidian border border-border flex flex-wrap items-end gap-3"
        @submit.prevent="runBenchmark"
      >
        <div class="space-y-1">
          <label class="block text-[11px] text-slate-400">抽样模式</label>
          <div class="inline-flex rounded-md border border-border bg-panel p-0.5">
            <button
              type="button"
              class="px-2.5 py-1 rounded text-xs font-medium transition-colors"
              :class="
                benchMode === 'random'
                  ? 'bg-gems/25 text-purple-200 font-semibold'
                  : 'text-slate-400 hover:text-slate-200'
              "
              @click="benchMode = 'random'"
            >
              随机抽样（模拟真实对局）
            </button>
            <button
              type="button"
              class="px-2.5 py-1 rounded text-xs font-medium transition-colors"
              :class="
                benchMode === 'sequential'
                  ? 'bg-shield/20 text-shield font-semibold'
                  : 'text-slate-400 hover:text-slate-200'
              "
              @click="benchMode = 'sequential'"
            >
              连续种子（可复现）
            </button>
          </div>
        </div>

        <div v-if="benchMode === 'sequential'" class="space-y-1">
          <label class="block text-[11px] text-slate-400">起始种子 (start_seed)</label>
          <div class="flex items-center gap-1.5">
            <input
              v-model="benchStartSeed"
              type="text"
              class="ops-input w-40 text-xs font-mono tabular-nums"
              placeholder="10000"
            />
            <button
              type="button"
              class="ops-btn-ghost px-2 py-1.5 text-xs"
              title="随机更换起始种子"
              @click="randomizeBenchStartSeed"
            >
              <Dice5 class="w-3.5 h-3.5 text-energy" />
            </button>
          </div>
        </div>

        <div v-else class="space-y-1">
          <label class="block text-[11px] text-slate-400">种子来源</label>
          <div class="px-2.5 py-1.5 rounded-md bg-panel border border-border text-xs font-mono text-energy">
            crypto/rand 64-bit 独立随机
          </div>
        </div>

        <div class="space-y-1">
          <label class="block text-[11px] text-slate-400">抽样次数 (1 ~ 5000)</label>
          <input
            v-model.number="benchCount"
            type="number"
            min="1"
            max="5000"
            class="ops-input w-28 text-xs font-mono tabular-nums"
          />
        </div>

        <div class="flex items-center gap-1.5">
          <button
            v-for="preset in [100, 500, 1000, 2000, 5000]"
            :key="preset"
            type="button"
            class="px-2 py-1.5 rounded text-xs font-mono tabular-nums border transition-colors"
            :class="
              benchCount === preset
                ? 'bg-gems/20 border-gems text-purple-200 font-semibold'
                : 'bg-panel border-border text-slate-400 hover:text-slate-200'
            "
            @click="benchCount = preset"
          >
            N={{ preset }}
          </button>
        </div>

        <button type="submit" class="ops-btn-gold text-xs ml-auto" :disabled="benchLoading">
          <Activity class="w-3.5 h-3.5" :class="benchLoading ? 'animate-spin' : ''" />
          {{ benchLoading ? '批量生成统计中...' : '运行批量统计' }}
        </button>
      </form>

      <StateBanner v-if="benchLoading && !benchData" mode="loading" title="正在批量生成地牢拓扑并校验硬约束..." compact />
      <StateBanner v-else-if="benchError && !benchData" mode="error" :title="benchError" @retry="runBenchmark" />

      <div v-else-if="benchData" class="space-y-4">
        <!-- KPI Summary Cards -->
        <div class="grid grid-cols-2 lg:grid-cols-4 gap-3">
          <div class="p-3.5 rounded-lg bg-obsidian border border-border">
            <div class="text-[11px] text-slate-500">样本总数 (Total Samples)</div>
            <div class="text-xl font-bold font-mono tabular-nums text-slate-100 mt-1">
              {{ formatNumber(benchData.count) }}
            </div>
            <div class="text-[10px] font-mono text-slate-500 mt-0.5">
              {{ benchData.mode === 'random' ? 'crypto/rand 独立随机种子' : `连续起始 Seed ${benchData.start_seed}` }}
            </div>
          </div>

          <div class="p-3.5 rounded-lg bg-obsidian border border-border">
            <div class="text-[11px] text-slate-500 flex items-center gap-1">
              <Timer class="w-3 h-3 text-shield" />
              <span>总耗时 (Total Time)</span>
            </div>
            <div class="text-xl font-bold font-mono tabular-nums text-shield mt-1">
              {{ benchData.total_duration_ms.toFixed(1) }} <span class="text-xs font-normal">ms</span>
            </div>
            <div class="text-[10px] text-slate-500 mt-0.5">
              覆盖 {{ benchStageRangeLabel }} 共 {{ stageKeys.length }} 小关
            </div>
          </div>

          <div class="p-3.5 rounded-lg bg-obsidian border border-border">
            <div class="text-[11px] text-slate-500">单局平均耗时 (Avg μs/Run)</div>
            <div class="text-xl font-bold font-mono tabular-nums text-energy mt-1">
              {{ benchData.avg_micros_per_run.toFixed(1) }} <span class="text-xs font-normal">μs</span>
            </div>
            <div class="text-[10px] text-slate-500 mt-0.5">微秒级确定性生成</div>
          </div>

          <div class="p-3.5 rounded-lg bg-obsidian border border-healthy/40">
            <div class="text-[11px] text-slate-400 flex items-center gap-1">
              <CheckCircle2 class="w-3 h-3 text-healthy" />
              <span>硬约束满足率 (Pass Rate)</span>
            </div>
            <div class="text-xl font-bold font-mono tabular-nums text-healthy mt-1">
              {{ formatPercent(benchData.constraint_pass_rate, 1) }}
            </div>
            <div class="text-[10px] font-mono tabular-nums text-slate-400 mt-0.5">
              {{ formatNumber(benchData.constraint_pass_count) }} / {{ formatNumber(benchData.count) }} 全部通过
            </div>
          </div>
        </div>

        <!-- 4 ECharts Grid -->
        <div class="grid grid-cols-1 lg:grid-cols-2 gap-4">
          <div class="p-3.5 rounded-lg bg-obsidian/70 border border-border space-y-2">
            <div class="flex items-center justify-between">
              <h3 class="text-xs font-semibold text-slate-200">
                各小关房间数直方图（{{ benchStageListLabel }}）
              </h3>
              <button
                type="button"
                class="text-[11px] text-slate-400 hover:text-gold inline-flex items-center gap-1"
                @click="exportSingleChartPng(roomChartRef, 'room-count')"
              >
                <ImageDown class="w-3 h-3" />
                PNG
              </button>
            </div>
            <EChartBox ref="roomChartRef" :option="roomCountOption" height="250px" />
          </div>

          <div class="p-3.5 rounded-lg bg-obsidian/70 border border-border space-y-2">
            <div class="flex items-center justify-between">
              <h3 class="text-xs font-semibold text-slate-200">功能房出现频率（shop / ore / supply / elite）</h3>
              <button
                type="button"
                class="text-[11px] text-slate-400 hover:text-gold inline-flex items-center gap-1"
                @click="exportSingleChartPng(roleChartRef, 'role-freq')"
              >
                <ImageDown class="w-3 h-3" />
                PNG
              </button>
            </div>
            <EChartBox ref="roleChartRef" :option="roleFreqOption" height="250px" />
          </div>

          <div class="p-3.5 rounded-lg bg-obsidian/70 border border-border space-y-2">
            <div class="flex items-center justify-between">
              <h3 class="text-xs font-semibold text-slate-200">起点到终点主干距离分布</h3>
              <button
                type="button"
                class="text-[11px] text-slate-400 hover:text-gold inline-flex items-center gap-1"
                @click="exportSingleChartPng(distChartRef, 'main-path-dist')"
              >
                <ImageDown class="w-3 h-3" />
                PNG
              </button>
            </div>
            <EChartBox ref="distChartRef" :option="mainPathDistOption" height="250px" />
          </div>

          <div class="p-3.5 rounded-lg bg-obsidian/70 border border-border space-y-2">
            <div class="flex items-center justify-between">
              <h3 class="text-xs font-semibold text-slate-200">
                {{ benchFinalStage }} 本大关 Boss 随机分配均衡性
              </h3>
              <button
                type="button"
                class="text-[11px] text-slate-400 hover:text-gold inline-flex items-center gap-1"
                @click="exportSingleChartPng(bossChartRef, 'boss-split')"
              >
                <ImageDown class="w-3 h-3" />
                PNG
              </button>
            </div>
            <EChartBox ref="bossChartRef" :option="bossSplitOption" height="250px" />
          </div>
        </div>
      </div>

      <div
        v-else
        class="p-6 rounded-lg bg-obsidian/60 border border-dashed border-border text-center text-xs text-slate-400"
      >
        点击「运行批量统计」，即可毫秒级压测 1000 组种子并生成 4 项地牢算法统计图表与论文导出文件
      </div>
    </section>
  </div>
</template>
