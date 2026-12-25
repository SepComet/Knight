<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from 'vue'
import {
  Clock,
  Compass,
  Crosshair,
  Flame,
  Hash,
  PackagePlus,
  Power,
  Radio,
  Skull,
  UserMinus,
  Zap,
} from 'lucide-vue-next'
import { getStoredToken } from '@/api/client'
import { executeRoomGM, forceCloseRoom } from '@/api/endpoints'
import { useToastStore } from '@/stores/toast'
import type {
  GMCommandType,
  RadarClosedEvent,
  RadarFloorNode,
  RadarFrame,
} from '@/types/admin'
import {
  AIRDROP_ITEMS,
  getCharacterMeta,
  getDestructibleMeta,
  getEnemyMeta,
  getFieldKindMeta,
  getPickupDisplayName,
  getRoomDisplayName,
  getRoomRoleMeta,
  getWeaponMeta,
} from '@/constants/gameMeta'
import { formatDuration, formatTimeOnly } from '@/utils/format'
import SlideDrawer from '@/components/common/SlideDrawer.vue'
import ConfirmReasonModal from '@/components/common/ConfirmReasonModal.vue'
import PixelSprite from '@/components/common/PixelSprite.vue'

const props = defineProps<{
  roomId: number | string | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'room-closed', roomId: number | string): void
  (e: 'inspect-seed', seed: string): void
}>()

const toast = useToastStore()

// ===== SSE Stream State =====
type SpectatorStatus = 'idle' | 'connecting' | 'live' | 'reconnecting' | 'closed' | 'error'
const streamStatus = ref<SpectatorStatus>('idle')
const closedReason = ref('')
const frame = ref<RadarFrame | null>(null)
const frameCount = ref(0)
const lastFrameAt = ref<number | null>(null)
const estimatedHz = ref(0)

let eventSource: EventSource | null = null
let hzWindowStart = 0
let hzWindowFrames = 0

function closeStream() {
  if (eventSource) {
    eventSource.close()
    eventSource = null
  }
}

function connectStream(roomId: number | string) {
  closeStream()
  frame.value = null
  frameCount.value = 0
  closedReason.value = ''
  estimatedHz.value = 0
  hzWindowStart = performance.now()
  hzWindowFrames = 0

  const token = getStoredToken()
  if (!token) {
    streamStatus.value = 'error'
    closedReason.value = '缺少管理员登录令牌'
    return
  }

  streamStatus.value = 'connecting'
  const url = `/api/admin/stream/rooms/${encodeURIComponent(String(roomId))}?token=${encodeURIComponent(token)}`
  const es = new EventSource(url)
  eventSource = es

  es.addEventListener('radar', (ev: MessageEvent) => {
    if (eventSource !== es) return
    try {
      const parsed = JSON.parse(ev.data) as RadarFrame
      frame.value = parsed
      streamStatus.value = 'live'
      frameCount.value += 1
      lastFrameAt.value = Date.now()

      hzWindowFrames += 1
      const now = performance.now()
      const elapsed = now - hzWindowStart
      if (elapsed >= 1200) {
        estimatedHz.value = Number(((hzWindowFrames * 1000) / elapsed).toFixed(1))
        hzWindowStart = now
        hzWindowFrames = 0
      }

      // Auto-select first alive player for GM controls if unset
      const players = parsed.players ?? []
      if (players.length > 0) {
        if (airdropTargetUid.value && !players.some((p) => p.uid === airdropTargetUid.value)) {
          airdropTargetUid.value = ''
        }
        if (kickTargetUid.value && !players.some((p) => p.uid === kickTargetUid.value)) {
          kickTargetUid.value = players[0]?.uid ?? ''
        } else if (!kickTargetUid.value) {
          kickTargetUid.value = players[0]?.uid ?? ''
        }
      }

      nextTick(drawRadarCanvas)
    } catch {
      // ignore malformed radar payload
    }
  })

  es.addEventListener('closed', (ev: MessageEvent) => {
    if (eventSource !== es) return
    let reason = 'room_closed'
    try {
      const data = JSON.parse(ev.data) as RadarClosedEvent
      if (data?.reason) reason = data.reason
    } catch {
      // keep default reason
    }
    streamStatus.value = 'closed'
    closedReason.value = reason
    closeStream()
    emit('room-closed', roomId)
  })

  es.onerror = () => {
    if (eventSource !== es) return
    if (streamStatus.value === 'closed') return
    streamStatus.value = 'reconnecting'
  }
}

watch(
  () => props.roomId,
  (id) => {
    if (id !== null && id !== undefined && id !== '') {
      gmLogs.value = []
      connectStream(id)
    } else {
      closeStream()
      streamStatus.value = 'idle'
      frame.value = null
    }
  },
  { immediate: true },
)

onUnmounted(() => {
  closeStream()
  resizeObserver?.disconnect()
  resizeObserver = null
})

// ===== 5x5 Dungeon Grid Topology Helpers =====
const DOOR_N = 1
const DOOR_S = 2
const DOOR_E = 4
const DOOR_W = 8

const GRID_CELL = 44
const GRID_GAP = 8
const GRID_PAD = 12
const GRID_SVG_SIZE = GRID_PAD * 2 + GRID_CELL * 5 + GRID_GAP * 4

function cellCenter(gridX: number, gridY: number) {
  const col = gridX
  const row = 4 - gridY // +Y is North (top)
  const x = GRID_PAD + col * (GRID_CELL + GRID_GAP) + GRID_CELL / 2
  const y = GRID_PAD + row * (GRID_CELL + GRID_GAP) + GRID_CELL / 2
  return { x, y, left: x - GRID_CELL / 2, top: y - GRID_CELL / 2 }
}

const nodeCoordMap = computed(() => {
  const m = new Map<string, RadarFloorNode>()
  for (const n of frame.value?.floor_nodes ?? []) {
    m.set(`${n.grid_x},${n.grid_y}`, n)
  }
  return m
})

const adjacentToVisitedSet = computed(() => {
  const set = new Set<number>()
  const nodes = frame.value?.floor_nodes ?? []
  const byCoord = nodeCoordMap.value
  for (const n of nodes) {
    if (!n.visited) continue
    const dirs: [number, number, number][] = [
      [DOOR_N, 0, 1],
      [DOOR_S, 0, -1],
      [DOOR_E, 1, 0],
      [DOOR_W, -1, 0],
    ]
    for (const [mask, dx, dy] of dirs) {
      if ((n.doors_mask & mask) !== 0) {
        const nb = byCoord.get(`${n.grid_x + dx},${n.grid_y + dy}`)
        if (nb && !nb.visited) {
          set.add(nb.node_id)
        }
      }
    }
  }
  return set
})

const gridCorridors = computed(() => {
  const lines: { key: string; x1: number; y1: number; x2: number; y2: number; visited: boolean }[] = []
  const nodes = frame.value?.floor_nodes ?? []
  const byCoord = nodeCoordMap.value
  for (const n of nodes) {
    const c1 = cellCenter(n.grid_x, n.grid_y)
    // Only draw North and East edges to avoid duplicates
    if ((n.doors_mask & DOOR_N) !== 0) {
      const nb = byCoord.get(`${n.grid_x},${n.grid_y + 1}`)
      if (nb) {
        const c2 = cellCenter(nb.grid_x, nb.grid_y)
        lines.push({
          key: `${n.node_id}-N-${nb.node_id}`,
          x1: c1.x,
          y1: c1.y,
          x2: c2.x,
          y2: c2.y,
          visited: n.visited || nb.visited,
        })
      }
    }
    if ((n.doors_mask & DOOR_E) !== 0) {
      const nb = byCoord.get(`${n.grid_x + 1},${n.grid_y}`)
      if (nb) {
        const c2 = cellCenter(nb.grid_x, nb.grid_y)
        lines.push({
          key: `${n.node_id}-E-${nb.node_id}`,
          x1: c1.x,
          y1: c1.y,
          x2: c2.x,
          y2: c2.y,
          visited: n.visited || nb.visited,
        })
      }
    }
  }
  return lines
})

const visitedStats = computed(() => {
  const nodes = frame.value?.floor_nodes ?? []
  const visited = nodes.filter((n) => n.visited).length
  const cleared = nodes.filter((n) => n.cleared).length
  return { total: nodes.length, visited, cleared }
})

const activeBosses = computed(() => {
  return (frame.value?.enemies ?? []).filter((e) => e.boss && e.hp > 0)
})

const activeBoss = computed(() => activeBosses.value[0] ?? null)

// ===== Dynamic-Size HTML5 Canvas 2D Battle Radar =====
const canvasWrapRef = ref<HTMLElement | null>(null)
const canvasRef = ref<HTMLCanvasElement | null>(null)
let resizeObserver: ResizeObserver | null = null

watch(canvasWrapRef, (el) => {
  resizeObserver?.disconnect()
  resizeObserver = null
  if (el) {
    resizeObserver = new ResizeObserver(() => {
      drawRadarCanvas()
    })
    resizeObserver.observe(el)
    nextTick(drawRadarCanvas)
  }
})

function drawRoundedRect(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  w: number,
  h: number,
  r: number,
) {
  const rad = Math.min(r, w / 2, h / 2)
  ctx.beginPath()
  ctx.moveTo(x + rad, y)
  ctx.lineTo(x + w - rad, y)
  ctx.quadraticCurveTo(x + w, y, x + w, y + rad)
  ctx.lineTo(x + w, y + h - rad)
  ctx.quadraticCurveTo(x + w, y + h, x + w - rad, y + h)
  ctx.lineTo(x + rad, y + h)
  ctx.quadraticCurveTo(x, y + h, x, y + h - rad)
  ctx.lineTo(x, y + rad)
  ctx.quadraticCurveTo(x, y, x + rad, y)
  ctx.closePath()
}

function drawRadarCanvas() {
  const canvas = canvasRef.value
  const wrap = canvasWrapRef.value
  if (!canvas || !wrap) return

  const rect = wrap.getBoundingClientRect()
  const cssW = Math.max(320, Math.floor(rect.width))
  const cssH = Math.max(320, Math.floor(rect.height))
  const dpr = Math.min(window.devicePixelRatio || 1, 2)

  if (canvas.width !== Math.floor(cssW * dpr) || canvas.height !== Math.floor(cssH * dpr)) {
    canvas.width = Math.floor(cssW * dpr)
    canvas.height = Math.floor(cssH * dpr)
  }

  const ctx = canvas.getContext('2d')
  if (!ctx) return

  ctx.save()
  ctx.scale(dpr, dpr)

  // Outer dark background
  ctx.fillStyle = '#0A0E14'
  ctx.fillRect(0, 0, cssW, cssH)

  const f = frame.value
  if (!f || !f.width || !f.height) {
    ctx.fillStyle = '#64748B'
    ctx.font = '13px ui-monospace, SFMono-Regular, Menlo, monospace'
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    ctx.fillText(
      streamStatus.value === 'closed'
        ? '对局已结束'
        : '等待权威战斗雷达帧...',
      cssW / 2,
      cssH / 2,
    )
    ctx.restore()
    return
  }

  const worldW = Math.max(1, f.width)
  const worldH = Math.max(1, f.height)
  const pad = 26
  const scale = Math.min((cssW - pad * 2) / worldW, (cssH - pad * 2) / worldH)
  const roomPxW = worldW * scale
  const roomPxH = worldH * scale
  const offsetX = (cssW - roomPxW) / 2
  const offsetY = (cssH - roomPxH) / 2

  // World (+X right, +Y up) -> Canvas (+X right, +Y down)
  const wxToCx = (wx: number) => offsetX + wx * scale
  const wyToCy = (wy: number) => offsetY + (worldH - wy) * scale

  // 1. Room floor background
  ctx.fillStyle = '#111720'
  ctx.fillRect(offsetX, offsetY, roomPxW, roomPxH)

  // 2. Tile gridlines
  ctx.strokeStyle = 'rgba(42, 49, 60, 0.45)'
  ctx.lineWidth = 1
  ctx.beginPath()
  for (let gx = 0; gx <= worldW; gx += 1) {
    const x = Math.round(wxToCx(gx)) + 0.5
    ctx.moveTo(x, offsetY)
    ctx.lineTo(x, offsetY + roomPxH)
  }
  for (let gy = 0; gy <= worldH; gy += 1) {
    const y = Math.round(wyToCy(gy)) + 0.5
    ctx.moveTo(offsetX, y)
    ctx.lineTo(offsetX + roomPxW, y)
  }
  ctx.stroke()

  // Room dimension watermark
  ctx.fillStyle = 'rgba(148, 163, 184, 0.14)'
  ctx.font = 'bold 12px ui-monospace, SFMono-Regular, Menlo, monospace'
  ctx.textAlign = 'right'
  ctx.textBaseline = 'bottom'
  ctx.fillText(`${worldW}×${worldH} tiles`, offsetX + roomPxW - 8, offsetY + roomPxH - 6)

  // 3. Walls ([minX, minY, maxX, maxY] in +Y up world coords)
  for (const wall of f.walls ?? []) {
    if (!Array.isArray(wall) || wall.length < 4) continue
    const [minX, minY, maxX, maxY] = wall
    const rx = wxToCx(minX)
    const ry = wyToCy(maxY)
    const rw = Math.max(1, (maxX - minX) * scale)
    const rh = Math.max(1, (maxY - minY) * scale)
    ctx.fillStyle = '#2A313C'
    ctx.fillRect(rx, ry, rw, rh)
    ctx.strokeStyle = '#4B5565'
    ctx.lineWidth = 1
    ctx.strokeRect(rx + 0.5, ry + 0.5, Math.max(0, rw - 1), Math.max(0, rh - 1))
  }

  // Room outer boundary
  ctx.strokeStyle = '#3D4858'
  ctx.lineWidth = 2
  ctx.strokeRect(offsetX, offsetY, roomPxW, roomPxH)

  // 4. Four-way doors (N=1, S=2, E=4, W=8)
  const doorColor = f.door_open ? '#3FB950' : '#E5534B'
  const doorGlow = f.door_open ? 'rgba(63, 185, 80, 0.35)' : 'rgba(229, 83, 75, 0.35)'
  const doorSpan = Math.max(18, Math.min(scale * 2.4, 52))
  const doorThick = 7

  const drawDoor = (x: number, y: number, w: number, h: number, label: string, lx: number, ly: number) => {
    ctx.save()
    ctx.shadowColor = doorGlow
    ctx.shadowBlur = 10
    ctx.fillStyle = doorColor
    drawRoundedRect(ctx, x, y, w, h, 3)
    ctx.fill()
    ctx.restore()

    ctx.fillStyle = doorColor
    ctx.font = 'bold 10px ui-monospace, SFMono-Regular, Menlo, monospace'
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    ctx.fillText(label, lx, ly)
  }

  if ((f.doors_mask & DOOR_N) !== 0) {
    const cx = wxToCx(worldW / 2)
    const cy = wyToCy(worldH)
    drawDoor(cx - doorSpan / 2, cy - doorThick / 2, doorSpan, doorThick, 'N', cx, cy - 13)
  }
  if ((f.doors_mask & DOOR_S) !== 0) {
    const cx = wxToCx(worldW / 2)
    const cy = wyToCy(0)
    drawDoor(cx - doorSpan / 2, cy - doorThick / 2, doorSpan, doorThick, 'S', cx, cy + 13)
  }
  if ((f.doors_mask & DOOR_E) !== 0) {
    const cx = wxToCx(worldW)
    const cy = wyToCy(worldH / 2)
    drawDoor(cx - doorThick / 2, cy - doorSpan / 2, doorThick, doorSpan, 'E', cx + 13, cy)
  }
  if ((f.doors_mask & DOOR_W) !== 0) {
    const cx = wxToCx(0)
    const cy = wyToCy(worldH / 2)
    drawDoor(cx - doorThick / 2, cy - doorSpan / 2, doorThick, doorSpan, 'W', cx - 13, cy)
  }

  // 5. Shop stands
  for (const st of f.shop_stands ?? []) {
    const cx = wxToCx(st.x)
    const cy = wyToCy(st.y)
    const sz = Math.max(8, Math.min(13, scale * 0.5))
    ctx.save()
    ctx.fillStyle = st.sold ? '#334155' : 'rgba(242, 184, 75, 0.25)'
    ctx.strokeStyle = st.sold ? '#64748B' : '#F2B84B'
    ctx.lineWidth = 1.6
    drawRoundedRect(ctx, cx - sz, cy - sz, sz * 2, sz * 2, 3)
    ctx.fill()
    ctx.stroke()

    ctx.fillStyle = st.sold ? '#94A3B8' : '#F2B84B'
    ctx.font = 'bold 9px ui-monospace, SFMono-Regular, Menlo, monospace'
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    ctx.fillText(st.sold ? 'SOLD' : `$${st.price}`, cx, cy)
    ctx.restore()
  }

  // 6. Destructibles (201 GoldOre / 202 EnergyOre / 203 VoidCrystal / 204 ColossusBoulder)
  for (const ore of f.ores ?? []) {
    const cx = wxToCx(ore.x)
    const cy = wyToCy(ore.y)
    const meta = getDestructibleMeta(ore.config_id)
    const fill = meta.color

    ctx.save()
    let r = Math.max(6, Math.min(11, scale * 0.42))
    if (meta.shape === 'crystal') {
      r = Math.max(7, Math.min(12, scale * 0.48))
      ctx.shadowColor = fill
      ctx.shadowBlur = 8
      ctx.beginPath()
      ctx.moveTo(cx, cy - r * 1.15)
      ctx.lineTo(cx + r * 0.8, cy)
      ctx.lineTo(cx, cy + r * 1.15)
      ctx.lineTo(cx - r * 0.8, cy)
      ctx.closePath()
      ctx.fillStyle = fill
      ctx.globalAlpha = 0.88
      ctx.fill()
      ctx.globalAlpha = 1
      ctx.shadowBlur = 0
      ctx.strokeStyle = '#F5D0FE'
      ctx.lineWidth = 1.2
      ctx.stroke()
    } else if (meta.shape === 'boulder') {
      r = Math.max(9, Math.min(15, scale * 0.62))
      ctx.beginPath()
      for (let i = 0; i < 8; i++) {
        const a = (Math.PI / 4) * i + Math.PI / 8
        const px = cx + Math.cos(a) * r
        const py = cy + Math.sin(a) * r
        if (i === 0) ctx.moveTo(px, py)
        else ctx.lineTo(px, py)
      }
      ctx.closePath()
      ctx.fillStyle = '#475569'
      ctx.fill()
      ctx.strokeStyle = '#CBD5E1'
      ctx.lineWidth = 1.6
      ctx.stroke()
    } else {
      ctx.beginPath()
      for (let i = 0; i < 6; i++) {
        const a = (Math.PI / 3) * i - Math.PI / 6
        const px = cx + Math.cos(a) * r
        const py = cy + Math.sin(a) * r
        if (i === 0) ctx.moveTo(px, py)
        else ctx.lineTo(px, py)
      }
      ctx.closePath()
      ctx.fillStyle = fill
      ctx.globalAlpha = 0.85
      ctx.fill()
      ctx.globalAlpha = 1
      ctx.strokeStyle = '#E6EDF3'
      ctx.lineWidth = 1
      ctx.stroke()
    }

    // Destructible HP bar
    if (ore.max_hp > 0) {
      const bw = meta.shape === 'boulder' ? 28 : 22
      const ratio = Math.max(0, Math.min(1, ore.hp / ore.max_hp))
      ctx.fillStyle = '#0D1117'
      ctx.fillRect(cx - bw / 2, cy - r - 7, bw, 3.5)
      ctx.fillStyle = fill
      ctx.fillRect(cx - bw / 2, cy - r - 7, bw * ratio, 3.5)
    }

    if (meta.shape === 'crystal' || meta.shape === 'boulder') {
      ctx.fillStyle = meta.shape === 'crystal' ? '#E9D5FF' : '#CBD5E1'
      ctx.font = '9px sans-serif'
      ctx.textAlign = 'center'
      ctx.textBaseline = 'top'
      ctx.fillText(meta.shortLabel, cx, cy + r + 3)
    }
    ctx.restore()
  }

  // 7. Pickups
  for (const pk of f.pickups ?? []) {
    const cx = wxToCx(pk.x)
    const cy = wyToCy(pk.y)
    let color = '#3FB950'
    if (pk.config_id === 1 || pk.config_id === 2) color = '#F43F5E'
    else if (pk.config_id === 3 || pk.config_id === 4 || pk.config_id === 13) color = '#39C5CF'
    else if (pk.config_id === 5) color = '#58A6FF'
    else if (pk.config_id === 11 || pk.config_id === 12) color = '#F2B84B'
    else if (pk.config_id >= 101 || pk.config_id === 31 || pk.config_id === 32) color = '#A78BFA'

    ctx.save()
    ctx.fillStyle = color
    ctx.beginPath()
    ctx.moveTo(cx, cy - 5)
    ctx.lineTo(cx + 5, cy)
    ctx.lineTo(cx, cy + 5)
    ctx.lineTo(cx - 5, cy)
    ctx.closePath()
    ctx.fill()
    ctx.strokeStyle = '#0D1117'
    ctx.lineWidth = 1
    ctx.stroke()

    if (pk.config_id >= 101 || pk.config_id === 31 || pk.config_id === 32 || pk.config_id <= 5) {
      ctx.fillStyle = '#CBD5E1'
      ctx.font = '9px sans-serif'
      ctx.textAlign = 'center'
      ctx.textBaseline = 'top'
      ctx.fillText(getPickupDisplayName(pk.config_id), cx, cy + 6)
    }
    ctx.restore()
  }

  // 7.5 Battlefield Fields (optional C5 entity_field / field layer)
  for (const fd of f.fields ?? []) {
    if (!Number.isFinite(fd.x) || !Number.isFinite(fd.y)) continue
    const cx = wxToCx(fd.x)
    const cy = wyToCy(fd.y)
    const meta = getFieldKindMeta(fd.field_kind ?? fd.kind)
    const worldRadius = typeof fd.radius === 'number' && fd.radius > 0 ? fd.radius : 1.5
    const r = Math.max(8, worldRadius * scale)
    const tag = fd.tier && fd.tier > 1 ? `${meta.label} T${fd.tier}` : meta.label

    ctx.save()
    if (meta.kindId === 1 || meta.kindId === 4) {
      // Wall-type field aligned perpendicular to authoritative dir_angle (+X right, +Y up -> flip Y)
      const dirAngle = typeof fd.dir_angle === 'number' && Number.isFinite(fd.dir_angle) ? fd.dir_angle : 0
      const fdx = Math.cos(dirAngle)
      const fdy = -Math.sin(dirAngle)
      const pdx = -fdy
      const pdy = fdx
      const x1 = cx - pdx * r
      const y1 = cy - pdy * r
      const x2 = cx + pdx * r
      const y2 = cy + pdy * r

      if (meta.kindId === 4) {
        // Conversion Shield: curved arc whose chord endpoints match authoritative ±radius
        const halfSpan = 0.6
        const arcR = r / Math.sin(halfSpan)
        const offset = arcR * Math.cos(halfSpan)
        const acx = cx - fdx * offset
        const acy = cy - fdy * offset
        const midAngle = Math.atan2(fdy, fdx)

        ctx.strokeStyle = meta.color
        ctx.lineWidth = 1
        ctx.setLineDash([3, 3])
        ctx.beginPath()
        ctx.moveTo(x1, y1)
        ctx.lineTo(x2, y2)
        ctx.stroke()
        ctx.setLineDash([])

        ctx.strokeStyle = meta.fill
        ctx.lineWidth = 8
        ctx.lineCap = 'round'
        ctx.beginPath()
        ctx.arc(acx, acy, arcR, midAngle - halfSpan, midAngle + halfSpan)
        ctx.stroke()

        ctx.strokeStyle = meta.color
        ctx.lineWidth = 3
        ctx.beginPath()
        ctx.arc(acx, acy, arcR, midAngle - halfSpan, midAngle + halfSpan)
        ctx.stroke()
      } else {
        // Flame Banner: glowing perpendicular energy gate
        ctx.strokeStyle = meta.fill
        ctx.lineWidth = 8
        ctx.lineCap = 'round'
        ctx.beginPath()
        ctx.moveTo(x1, y1)
        ctx.lineTo(x2, y2)
        ctx.stroke()

        ctx.strokeStyle = meta.color
        ctx.lineWidth = 3
        ctx.beginPath()
        ctx.moveTo(x1, y1)
        ctx.lineTo(x2, y2)
        ctx.stroke()
      }

      // Anchor cap dots at ±radius endpoints
      ctx.fillStyle = meta.color
      ctx.beginPath()
      ctx.arc(x1, y1, 3, 0, Math.PI * 2)
      ctx.fill()
      ctx.beginPath()
      ctx.arc(x2, y2, 3, 0, Math.PI * 2)
      ctx.fill()

      ctx.fillStyle = meta.color
      ctx.font = 'bold 9px sans-serif'
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      ctx.fillText(tag, cx + fdx * 12, cy + fdy * 12)
    } else {
      ctx.beginPath()
      ctx.arc(cx, cy, r, 0, Math.PI * 2)
      ctx.fillStyle = meta.fill
      ctx.fill()
      ctx.strokeStyle = meta.color
      ctx.lineWidth = fd.tier && fd.tier >= 2 ? 2 : 1.3
      ctx.setLineDash([4, 3])
      ctx.stroke()
      ctx.setLineDash([])

      ctx.fillStyle = meta.color
      ctx.font = 'bold 9px sans-serif'
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      ctx.fillText(tag, cx, cy)
    }
    ctx.restore()
  }

  // 8. Projectiles
  for (const proj of f.projectiles ?? []) {
    const cx = wxToCx(proj.x)
    const cy = wyToCy(proj.y)
    const color = proj.from_player ? '#39C5CF' : '#E5534B'
    const mag = Math.hypot(proj.vx, proj.vy)
    ctx.save()
    if (mag > 0.01) {
      const tailLen = Math.min(12, Math.max(5, scale * 0.35))
      const tx = cx - (proj.vx / mag) * tailLen
      const ty = cy + (proj.vy / mag) * tailLen // flip vy
      ctx.strokeStyle = proj.from_player ? 'rgba(57,197,207,0.55)' : 'rgba(229,83,75,0.55)'
      ctx.lineWidth = 2
      ctx.beginPath()
      ctx.moveTo(tx, ty)
      ctx.lineTo(cx, cy)
      ctx.stroke()
    }
    ctx.fillStyle = color
    ctx.beginPath()
    ctx.arc(cx, cy, proj.from_player ? 2.6 : 3, 0, Math.PI * 2)
    ctx.fill()
    ctx.restore()
  }

  // 9. Enemies & Boss
  for (const en of f.enemies ?? []) {
    const cx = wxToCx(en.x)
    const cy = wyToCy(en.y)
    const enMeta = getEnemyMeta(en.config_id)
    const isBoss = Boolean(en.boss || enMeta.isBoss)
    const isElite = Boolean(en.elite)
    const r = isBoss
      ? Math.max(13, Math.min(20, scale * 0.85))
      : isElite
        ? Math.max(8, Math.min(12, scale * 0.5))
        : Math.max(6, Math.min(9.5, scale * 0.4))

    ctx.save()
    if (isBoss) {
      const bossColor = enMeta.color || '#E5534B'
      ctx.shadowColor = bossColor
      ctx.shadowBlur = 14
      ctx.fillStyle = bossColor
      ctx.beginPath()
      ctx.arc(cx, cy, r, 0, Math.PI * 2)
      ctx.fill()
      ctx.shadowBlur = 0
      ctx.strokeStyle = '#F2B84B'
      ctx.lineWidth = 2.5
      ctx.stroke()
    } else if (isElite) {
      ctx.fillStyle = '#E5534B'
      ctx.beginPath()
      ctx.arc(cx, cy, r, 0, Math.PI * 2)
      ctx.fill()
      ctx.strokeStyle = '#F2B84B'
      ctx.lineWidth = 2.2
      ctx.stroke()
    } else {
      ctx.fillStyle = enMeta.color || '#E5534B'
      ctx.beginPath()
      ctx.arc(cx, cy, r, 0, Math.PI * 2)
      ctx.fill()
      ctx.strokeStyle = '#FCA5A5'
      ctx.lineWidth = 1.2
      ctx.stroke()
    }

    // HP Bar
    const bw = isBoss ? 52 : isElite ? 32 : 24
    const bh = isBoss ? 5 : 3.5
    const hpRatio = en.max_hp > 0 ? Math.max(0, Math.min(1, en.hp / en.max_hp)) : 0
    ctx.fillStyle = '#0D1117'
    ctx.fillRect(cx - bw / 2, cy - r - bh - 4, bw, bh)
    ctx.fillStyle = isBoss ? '#F2B84B' : '#E5534B'
    ctx.fillRect(cx - bw / 2, cy - r - bh - 4, bw * hpRatio, bh)

    // AI state badge / name
    const aiTag = (en.ai_state || '').toUpperCase()
    if (isBoss || aiTag) {
      const bossLabel = en.name || enMeta.displayName || 'BOSS'
      const label = isBoss ? `${bossLabel}${aiTag ? ` · ${aiTag}` : ''}` : aiTag
      ctx.font = isBoss
        ? 'bold 10px ui-monospace, SFMono-Regular, Menlo, monospace'
        : '9px ui-monospace, SFMono-Regular, Menlo, monospace'
      const textW = ctx.measureText(label).width + 8
      const tagY = cy + r + 4
      ctx.fillStyle = isBoss ? 'rgba(229, 83, 75, 0.85)' : 'rgba(13, 17, 23, 0.82)'
      drawRoundedRect(ctx, cx - textW / 2, tagY, textW, 13, 3)
      ctx.fill()
      ctx.fillStyle = isBoss ? '#FFFFFF' : '#FCA5A5'
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      ctx.fillText(label, cx, tagY + 6.5)
    }
    ctx.restore()
  }

  // 10. Players (circle + aim arrow + 3-bar HP/Shield/Energy + name/gold)
  for (const pl of f.players ?? []) {
    const cx = wxToCx(pl.x)
    const cy = wyToCy(pl.y)
    const meta = getCharacterMeta(pl.character_id)
    const r = Math.max(7.5, Math.min(11, scale * 0.45))

    ctx.save()
    // Aim direction arrow (+X right, +Y up -> canvas dx=cos, dy=-sin)
    if (pl.alive) {
      const dx = Math.cos(pl.aim_angle || 0)
      const dy = -Math.sin(pl.aim_angle || 0)
      const tipX = cx + dx * (r + 10)
      const tipY = cy + dy * (r + 10)
      ctx.strokeStyle = '#F2B84B'
      ctx.lineWidth = 2
      ctx.beginPath()
      ctx.moveTo(cx + dx * r, cy + dy * r)
      ctx.lineTo(tipX, tipY)
      ctx.stroke()

      // Arrowhead
      const headLen = 5
      const ang = Math.atan2(dy, dx)
      ctx.fillStyle = '#F2B84B'
      ctx.beginPath()
      ctx.moveTo(tipX, tipY)
      ctx.lineTo(tipX - headLen * Math.cos(ang - 0.5), tipY - headLen * Math.sin(ang - 0.5))
      ctx.lineTo(tipX - headLen * Math.cos(ang + 0.5), tipY - headLen * Math.sin(ang + 0.5))
      ctx.closePath()
      ctx.fill()
    }

    // Player body circle
    ctx.fillStyle = pl.alive ? meta.color : '#475569'
    ctx.beginPath()
    ctx.arc(cx, cy, r, 0, Math.PI * 2)
    ctx.fill()
    ctx.strokeStyle = pl.alive ? '#FFFFFF' : '#94A3B8'
    ctx.lineWidth = 1.8
    ctx.stroke()

    if (!pl.alive) {
      ctx.strokeStyle = '#E5534B'
      ctx.lineWidth = 2
      ctx.beginPath()
      ctx.moveTo(cx - 4, cy - 4)
      ctx.lineTo(cx + 4, cy + 4)
      ctx.moveTo(cx + 4, cy - 4)
      ctx.lineTo(cx - 4, cy + 4)
      ctx.stroke()
    }

    // Mini 3-bar (HP / Shield / Energy) above head
    const bw = 38
    const bx = cx - bw / 2
    const by = cy - r - 17
    ctx.fillStyle = 'rgba(13, 17, 23, 0.88)'
    ctx.fillRect(bx - 1, by - 1, bw + 2, 13)

    const hpRatio = pl.max_hp > 0 ? Math.max(0, Math.min(1, pl.hp / pl.max_hp)) : 0
    const shRatio = pl.max_shield > 0 ? Math.max(0, Math.min(1, pl.shield / pl.max_shield)) : 0
    const enRatio = pl.max_energy > 0 ? Math.max(0, Math.min(1, pl.energy / pl.max_energy)) : 0

    ctx.fillStyle = '#E5534B'
    ctx.fillRect(bx, by, bw * hpRatio, 3)
    ctx.fillStyle = '#58A6FF'
    ctx.fillRect(bx, by + 4, bw * shRatio, 3)
    ctx.fillStyle = '#39C5CF'
    ctx.fillRect(bx, by + 8, bw * enRatio, 3)

    // Name + Gold pill underneath
    const displayName = (pl.name || pl.uid).slice(0, 10)
    const label = `${displayName} · ${pl.gold}G`
    ctx.font = 'bold 10px ui-monospace, SFMono-Regular, Menlo, monospace'
    const lw = ctx.measureText(label).width + 8
    const ly = cy + r + 4
    ctx.fillStyle = 'rgba(13, 17, 23, 0.86)'
    drawRoundedRect(ctx, cx - lw / 2, ly, lw, 14, 3)
    ctx.fill()
    ctx.fillStyle = pl.alive ? '#F8FAFC' : '#94A3B8'
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    ctx.fillText(label, cx, ly + 7)
    ctx.restore()
  }

  ctx.restore()
}

// ===== GM Director Panel State =====
const airdropTargetUid = ref('')
const airdropConfigId = ref<number>(107) // Default: Plasma laser box or potion
const kickTargetUid = ref('')

interface PendingAction {
  kind: 'gm' | 'close'
  command?: GMCommandType
  title: string
  description: string
  confirmLabel: string
  danger: boolean
  chips: string[]
  uid?: string
  config_id?: number
}

const pendingAction = ref<PendingAction | null>(null)
const executingGM = ref(false)
const gmLogs = ref<{ time: string; cmd: string; detail: string; ok: boolean }[]>([])

const potionAirdropItems = computed(() => AIRDROP_ITEMS.filter((i) => i.category === 'potion'))
const weaponAirdropItems = computed(() => AIRDROP_ITEMS.filter((i) => i.category === 'weapon'))
const weaponAirdropGroupLabel = computed(() => {
  const items = weaponAirdropItems.value
  if (!items.length) return '武器箱'
  return `武器箱 (${items[0].configId}~${items[items.length - 1].configId})`
})

const selectedAirdropMeta = computed(
  () => AIRDROP_ITEMS.find((item) => item.configId === airdropConfigId.value) ?? AIRDROP_ITEMS[0],
)

function openAirdropModal() {
  const item = selectedAirdropMeta.value
  const targetPlayer = (frame.value?.players ?? []).find((p) => p.uid === airdropTargetUid.value)
  const targetLabel = targetPlayer ? `${targetPlayer.name} (${targetPlayer.uid})` : '首位存活玩家'
  pendingAction.value = {
    kind: 'gm',
    command: 'airdrop',
    config_id: item.configId,
    uid: airdropTargetUid.value || undefined,
    title: `GM 空投补给：${item.label}`,
    description: `将在房间 #${props.roomId} 的目标「${targetLabel}」脚边生成权威掉落物（config_id=${item.configId}），所有客户端实时可见可拾取。`,
    confirmLabel: '确认空投',
    danger: false,
    chips: ['演示空投武器', '测试补给拾取', '协助通关测试'],
  }
}

function openClearEnemiesModal() {
  pendingAction.value = {
    kind: 'gm',
    command: 'clear_enemies',
    title: '一键清空当前房怪物',
    description: `将通过 tick.Runner.Post 按正常战斗死亡链路击杀房间 #${props.roomId} 当前房内全部存活怪物（含 Boss），并自动触发清房解锁/宝箱/胜利判定。`,
    confirmLabel: '确认清怪',
    danger: true,
    chips: ['秒杀清房测试', '卡怪异常解救', '快速推进关卡'],
  }
}

function openBossPhase2Modal() {
  pendingAction.value = {
    kind: 'gm',
    command: 'boss_phase2',
    title: '强制开启 Boss 二阶段狂暴',
    description: `将立即把房间 #${props.roomId} 当前 Boss 切换至 Phase 2 狂暴状态并广播状态更新（若当前房无存活 Boss 将返回提示）。`,
    confirmLabel: '强制进入二阶段',
    danger: true,
    chips: ['Boss 狂暴阶段测试', '弹幕压测演示', '二阶段行为验证'],
  }
}

function openKickModal() {
  if (!kickTargetUid.value) {
    toast.error('请先选择要踢出的成员')
    return
  }
  const target = (frame.value?.players ?? []).find((p) => p.uid === kickTargetUid.value)
  pendingAction.value = {
    kind: 'gm',
    command: 'kick',
    uid: kickTargetUid.value,
    title: `踢出房间成员：${target?.name || kickTargetUid.value}`,
    description: `将把玩家 ${target?.name || ''} (UID: ${kickTargetUid.value}) 移出房间 #${props.roomId} 并断开其在线会话。`,
    confirmLabel: '确认踢出',
    danger: true,
    chips: ['异常挂机清理', '违规行为踢出', '断线重连测试'],
  }
}

function openForceCloseModal() {
  pendingAction.value = {
    kind: 'close',
    title: `强制终止对局 #${props.roomId}`,
    description: '将通过 tick.Runner.Post 在下一个 33ms tick 边界终止该权威战斗房并通知所有客户端退出。',
    confirmLabel: '确认终止对局',
    danger: true,
    chips: ['异常卡死清理', '版本维护清房', '测试强关链路'],
  }
}

async function confirmAction(reason: string) {
  if (!pendingAction.value || props.roomId === null) return
  const act = pendingAction.value
  executingGM.value = true
  try {
    if (act.kind === 'close') {
      await forceCloseRoom(props.roomId, reason)
      toast.warning(`已强制终止战斗房 #${props.roomId}`)
      gmLogs.value.unshift({
        time: formatTimeOnly(Date.now()),
        cmd: 'force_close',
        detail: `已强关房间 #${props.roomId}`,
        ok: true,
      })
      pendingAction.value = null
      emit('room-closed', props.roomId)
      return
    }

    const res = await executeRoomGM(props.roomId, {
      command: act.command!,
      uid: act.uid,
      config_id: act.config_id,
      reason,
    })
    const detail = res.detail || `指令 ${res.command} 执行成功`
    toast.success(detail)
    gmLogs.value.unshift({
      time: formatTimeOnly(Date.now()),
      cmd: act.command!,
      detail,
      ok: true,
    })
    pendingAction.value = null
  } catch (err) {
    const msg = err instanceof Error ? err.message : '执行 GM 指令失败'
    toast.error(msg)
    gmLogs.value.unshift({
      time: formatTimeOnly(Date.now()),
      cmd: act.command || 'close',
      detail: msg,
      ok: false,
    })
  } finally {
    executingGM.value = false
  }
}

const isRoomEnded = computed(() => streamStatus.value === 'closed')
</script>

<template>
  <SlideDrawer
    :open="roomId !== null && roomId !== undefined && roomId !== ''"
    :title="frame ? `上帝视角雷达 · 房间 #${frame.room_id} (${frame.stage})` : `上帝视角雷达 · 房间 #${roomId ?? ''}`"
    :subtitle="
      frame
        ? `${getRoomDisplayName(frame.map_id, frame.room_name)} · ${frame.width}×${frame.height} tiles · Seed ${frame.seed}`
        : '正在建立 6Hz SSE 实时雷达流...'
    "
    width-class="max-w-6xl"
    @close="emit('close')"
  >
    <template #header-actions>
      <div class="flex items-center gap-2 text-xs font-mono tabular-nums">
        <span
          class="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full border text-[11px]"
          :class="
            streamStatus === 'live'
              ? 'bg-healthy/15 border-healthy/40 text-healthy'
              : streamStatus === 'closed'
                ? 'bg-hp/15 border-hp/40 text-hp'
                : 'bg-gold/15 border-gold/40 text-gold'
          "
        >
          <Radio class="w-3 h-3" :class="streamStatus === 'live' ? 'animate-pulse' : ''" />
          <template v-if="streamStatus === 'live'">
            LIVE {{ estimatedHz > 0 ? `${estimatedHz}Hz` : '~6Hz' }}
          </template>
          <template v-else-if="streamStatus === 'closed'">已结束</template>
          <template v-else-if="streamStatus === 'reconnecting'">重连中...</template>
          <template v-else>连接中...</template>
        </span>
      </div>
    </template>

    <div class="space-y-4">
      <!-- Closed Banner -->
      <div
        v-if="streamStatus === 'closed'"
        class="p-3 rounded-lg bg-hp/15 border border-hp/40 text-xs text-hp flex items-center justify-between"
      >
        <span>该权威战斗房已结束并关闭（reason: <code class="font-mono">{{ closedReason }}</code>），SSE 连接已自动释放。</span>
        <button type="button" class="ops-btn-ghost px-2.5 py-1 text-xs" @click="emit('close')">
          关闭抽屉
        </button>
      </div>

      <!-- Top Telemetry Strip -->
      <div
        v-if="frame"
        class="ops-card px-4 py-2.5 bg-obsidian/70 flex flex-wrap items-center justify-between gap-3 text-xs font-mono tabular-nums"
      >
        <div class="flex flex-wrap items-center gap-3">
          <span class="px-2 py-0.5 rounded bg-gold/15 text-gold border border-gold/40 font-bold">
            关卡 {{ frame.stage }}
          </span>
          <span class="text-slate-300">
            {{ getRoomDisplayName(frame.map_id, frame.room_name) }}
            <span class="text-slate-500">({{ frame.width }}×{{ frame.height }})</span>
          </span>
          <span class="inline-flex items-center gap-1 text-energy">
            <Clock class="w-3.5 h-3.5" />
            {{ formatDuration(frame.elapsed_sec) }}
          </span>
          <button
            type="button"
            class="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-panel border border-border text-slate-300 hover:border-gold hover:text-gold transition-colors"
            title="在 Seed 实验室中复现该地牢"
            @click="emit('inspect-seed', frame.seed)"
          >
            <Hash class="w-3 h-3 text-gold" />
            <span>Seed {{ frame.seed }}</span>
          </button>
        </div>

        <div class="flex items-center gap-3">
          <span
            class="px-2 py-0.5 rounded border text-[11px]"
            :class="
              frame.door_open
                ? 'bg-healthy/15 border-healthy/40 text-healthy'
                : 'bg-hp/15 border-hp/40 text-hp'
            "
          >
            {{ frame.door_open ? '四向门：已解锁' : '四向门：战斗锁定' }}
          </span>
          <span class="text-slate-500 text-[11px]">
            帧 #{{ frameCount }} · {{ lastFrameAt ? formatTimeOnly(lastFrameAt) : '--:--:--' }}
          </span>
        </div>
      </div>

      <!-- 3-Column Tactical Body -->
      <div class="grid grid-cols-1 xl:grid-cols-12 gap-4 items-start">
        <!-- LEFT COLUMN: 5x5 Dungeon Grid Topology + Players -->
        <div class="xl:col-span-3 space-y-3.5">
          <div class="ops-card p-3.5 space-y-2.5">
            <div class="flex items-center justify-between">
              <h3 class="text-xs font-bold text-slate-200 flex items-center gap-1.5">
                <Compass class="w-3.5 h-3.5 text-gold" />
                <span>5×5 地牢网格拓扑</span>
              </h3>
              <span class="text-[11px] font-mono tabular-nums text-slate-400">
                已探 {{ visitedStats.visited }}/{{ visitedStats.total }}
              </span>
            </div>

            <div class="bg-obsidian rounded-lg border border-border p-1.5 flex justify-center">
              <svg
                :viewBox="`0 0 ${GRID_SVG_SIZE} ${GRID_SVG_SIZE}`"
                class="w-full max-w-[260px] h-auto select-none"
              >
                <!-- Subtle 5x5 empty guide slots -->
                <template v-for="gx in 5" :key="`bg-x-${gx}`">
                  <rect
                    v-for="gy in 5"
                    :key="`bg-${gx}-${gy}`"
                    :x="GRID_PAD + (gx - 1) * (GRID_CELL + GRID_GAP)"
                    :y="GRID_PAD + (gy - 1) * (GRID_CELL + GRID_GAP)"
                    :width="GRID_CELL"
                    :height="GRID_CELL"
                    rx="6"
                    fill="#11161E"
                    stroke="#1D2430"
                    stroke-width="1"
                  />
                </template>

                <!-- Corridors from doors_mask -->
                <line
                  v-for="edge in gridCorridors"
                  :key="edge.key"
                  :x1="edge.x1"
                  :y1="edge.y1"
                  :x2="edge.x2"
                  :y2="edge.y2"
                  :stroke="edge.visited ? '#58A6FF' : '#334155'"
                  :stroke-width="edge.visited ? 4 : 2.5"
                  :stroke-dasharray="edge.visited ? undefined : '4 3'"
                  stroke-linecap="round"
                />

                <!-- Floor nodes -->
                <g v-for="node in frame?.floor_nodes ?? []" :key="node.node_id">
                  <rect
                    :x="cellCenter(node.grid_x, node.grid_y).left"
                    :y="cellCenter(node.grid_x, node.grid_y).top"
                    :width="GRID_CELL"
                    :height="GRID_CELL"
                    rx="7"
                    :fill="
                      node.current
                        ? 'rgba(242, 184, 75, 0.28)'
                        : node.visited
                          ? node.cleared
                            ? '#182820'
                            : '#1A2433'
                          : '#0F141B'
                    "
                    :stroke="
                      node.current
                        ? '#F2B84B'
                        : node.visited
                          ? node.cleared
                            ? '#3FB950'
                            : '#58A6FF'
                          : adjacentToVisitedSet.has(node.node_id)
                            ? '#64748B'
                            : '#2A313C'
                    "
                    :stroke-width="node.current ? 2.5 : 1.5"
                    :stroke-dasharray="!node.visited ? '3 3' : undefined"
                  />

                  <!-- Role color dot -->
                  <circle
                    :cx="cellCenter(node.grid_x, node.grid_y).left + 9"
                    :cy="cellCenter(node.grid_x, node.grid_y).top + 9"
                    r="3.2"
                    :fill="getRoomRoleMeta(node.role, node.role_name).color"
                  />

                  <!-- Short Role Label -->
                  <text
                    :x="cellCenter(node.grid_x, node.grid_y).x"
                    :y="cellCenter(node.grid_x, node.grid_y).y + 2"
                    text-anchor="middle"
                    dominant-baseline="middle"
                    font-size="13"
                    font-weight="700"
                    :fill="
                      node.current
                        ? '#F2B84B'
                        : node.visited
                          ? getRoomRoleMeta(node.role, node.role_name).color
                          : '#64748B'
                    "
                  >
                    {{ getRoomRoleMeta(node.role, node.role_name).short }}
                  </text>

                  <!-- Node ID corner -->
                  <text
                    :x="cellCenter(node.grid_x, node.grid_y).left + GRID_CELL - 4"
                    :y="cellCenter(node.grid_x, node.grid_y).top + GRID_CELL - 4"
                    text-anchor="end"
                    font-size="8"
                    font-family="ui-monospace, monospace"
                    fill="#64748B"
                  >
                    #{{ node.node_id }}
                  </text>
                </g>
              </svg>
            </div>

            <!-- Grid legend -->
            <div class="grid grid-cols-2 gap-1.5 text-[10px] text-slate-400">
              <div class="flex items-center gap-1.5">
                <span class="w-2.5 h-2.5 rounded-sm bg-gold/30 border border-gold inline-block" />
                <span>当前所在房</span>
              </div>
              <div class="flex items-center gap-1.5">
                <span class="w-2.5 h-2.5 rounded-sm bg-[#182820] border border-healthy inline-block" />
                <span>已清理房间</span>
              </div>
              <div class="flex items-center gap-1.5">
                <span class="w-2.5 h-2.5 rounded-sm bg-[#0F141B] border border-dashed border-slate-500 inline-block" />
                <span>未探相邻房</span>
              </div>
              <div class="flex items-center gap-1.5">
                <span class="w-2.5 h-2.5 rounded-full bg-hp inline-block" />
                <span>王=Boss / 商=商店</span>
              </div>
            </div>
          </div>

          <!-- Live Player Roster -->
          <div class="ops-card p-3.5 space-y-2">
            <div class="flex items-center justify-between text-xs">
              <span class="font-bold text-slate-200">房内冒险者 ({{ frame?.players?.length ?? 0 }})</span>
              <span class="text-[11px] font-mono text-slate-400">
                怪 {{ frame?.enemies?.length ?? 0 }} · 弹 {{ frame?.projectiles?.length ?? 0 }}
                <template v-if="frame?.fields?.length"> · 阵 {{ frame.fields.length }}</template>
              </span>
            </div>

            <div v-if="!frame?.players?.length" class="text-xs text-slate-500 py-2 text-center">
              暂无玩家实体数据
            </div>

            <div v-else class="space-y-2">
              <div
                v-for="p in frame.players"
                :key="p.uid"
                class="p-2 rounded-md bg-obsidian border border-border/80 space-y-1.5 text-[11px]"
              >
                <div class="flex items-center justify-between gap-1.5">
                  <div class="flex items-center gap-1.5 min-w-0">
                    <PixelSprite
                      :src="getCharacterMeta(p.character_id).sprite"
                      :alt="getCharacterMeta(p.character_id).displayName"
                      :size="18"
                    />
                    <PixelSprite
                      :src="getWeaponMeta(p.weapon_id).sprite"
                      :alt="getWeaponMeta(p.weapon_id).displayName"
                      :size="16"
                    />
                    <span class="font-semibold text-slate-200 truncate">{{ p.name || p.uid }}</span>
                  </div>
                  <span
                    class="px-1.5 py-0.5 rounded text-[10px] font-mono tabular-nums"
                    :class="p.alive ? 'bg-healthy/15 text-healthy' : 'bg-hp/15 text-hp'"
                  >
                    {{ p.alive ? `${p.gold}G` : '阵亡' }}
                  </span>
                </div>

                <div class="grid grid-cols-3 gap-1 font-mono tabular-nums text-[10px]">
                  <div class="text-hp">HP {{ p.hp }}/{{ p.max_hp }}</div>
                  <div class="text-shield">SH {{ p.shield }}/{{ p.max_shield }}</div>
                  <div class="text-energy">EN {{ p.energy }}/{{ p.max_energy }}</div>
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- CENTER COLUMN: Dynamic-Size Canvas 2D Battle Radar -->
        <div class="xl:col-span-6 space-y-2.5">
          <div class="ops-card p-3 space-y-2.5">
            <div class="flex items-center justify-between text-xs">
              <span class="font-bold text-slate-200 flex items-center gap-1.5">
                <Crosshair class="w-3.5 h-3.5 text-shield" />
                <span>权威 2D 动态战局雷达</span>
              </span>
              <span v-if="frame" class="text-[11px] font-mono tabular-nums text-slate-400">
                动态视口 {{ frame.width }}×{{ frame.height }} · +Y 朝北
              </span>
            </div>

            <div
              ref="canvasWrapRef"
              class="w-full h-[430px] rounded-lg overflow-hidden border border-border bg-[#0A0E14]"
            >
              <canvas ref="canvasRef" class="w-full h-full block" />
            </div>

            <!-- Radar Entity Legend -->
            <div class="flex flex-wrap items-center gap-x-4 gap-y-1.5 px-1 text-[11px] text-slate-400">
              <span class="inline-flex items-center gap-1.5">
                <span class="w-2.5 h-2.5 rounded-full bg-gold border border-white inline-block" />
                玩家 + 朝向
              </span>
              <span class="inline-flex items-center gap-1.5">
                <span class="w-2.5 h-2.5 rounded-full bg-hp inline-block" />
                普通怪
              </span>
              <span class="inline-flex items-center gap-1.5">
                <span class="w-2.5 h-2.5 rounded-full bg-hp border-2 border-gold inline-block" />
                精英 / Boss
              </span>
              <span class="inline-flex items-center gap-1.5">
                <span class="w-2.5 h-2.5 rounded-sm bg-gold/30 border border-gold inline-block" />
                商店展台
              </span>
              <span class="inline-flex items-center gap-1.5">
                <span class="w-2.5 h-2.5 rounded-full bg-energy inline-block" />
                矿簇 / 玩家弹道
              </span>
              <span class="inline-flex items-center gap-1.5">
                <span class="w-2.5 h-2.5 rotate-45 bg-purple-500 border border-purple-200 inline-block" />
                虚空水晶
              </span>
              <span class="inline-flex items-center gap-1.5">
                <span class="w-2.5 h-2.5 rounded-sm bg-slate-500 border border-slate-300 inline-block" />
                掩体巨石
              </span>
              <span class="inline-flex items-center gap-1.5">
                <span class="w-2.5 h-2.5 rounded-full bg-red-500/35 border border-dashed border-red-400 inline-block" />
                熔岩危险区
              </span>
              <span class="inline-flex items-center gap-1.5">
                <span class="w-2.5 h-2.5 rotate-45 bg-purple-400 inline-block" />
                掉落物 / 武器箱
              </span>
              <span class="inline-flex items-center gap-1.5">
                <span class="w-3 h-1.5 rounded bg-healthy inline-block" />
                门开
                <span class="w-3 h-1.5 rounded bg-hp inline-block ml-1" />
                门锁
              </span>
            </div>
          </div>
        </div>

        <!-- RIGHT COLUMN: GM Director Intervention Panel -->
        <div class="xl:col-span-3 space-y-3.5">
          <div class="ops-card p-3.5 space-y-3.5 border-gold/30">
            <div class="flex items-center justify-between">
              <h3 class="text-xs font-bold text-gold flex items-center gap-1.5">
                <Zap class="w-3.5 h-3.5" />
                <span>「地牢导演」GM 实时干预</span>
              </h3>
              <span class="text-[10px] font-mono text-slate-500">tick.Post</span>
            </div>

            <!-- 1. Airdrop Supply / Weapon Box -->
            <div class="p-3 rounded-lg bg-obsidian border border-border space-y-2.5">
              <div class="text-xs font-semibold text-slate-200 flex items-center gap-1.5">
                <PackagePlus class="w-3.5 h-3.5 text-energy" />
                <span>空投补给 / 武器箱</span>
              </div>

              <div class="space-y-1.5">
                <label class="block text-[11px] text-slate-400">目标玩家</label>
                <select
                  v-model="airdropTargetUid"
                  class="ops-input w-full text-xs"
                  :disabled="isRoomEnded"
                >
                  <option value="">默认（首位存活玩家）</option>
                  <option
                    v-for="p in frame?.players ?? []"
                    :key="p.uid"
                    :value="p.uid"
                  >
                    {{ p.name || p.uid }} ({{ p.alive ? '存活' : '阵亡' }})
                  </option>
                </select>
              </div>

              <div class="space-y-1.5">
                <label class="block text-[11px] text-slate-400">空投物品</label>
                <select
                  v-model.number="airdropConfigId"
                  class="ops-input w-full text-xs"
                  :disabled="isRoomEnded"
                >
                  <optgroup label="补给药水">
                    <option
                      v-for="item in potionAirdropItems"
                      :key="item.configId"
                      :value="item.configId"
                    >
                      [#{{ item.configId }}] {{ item.label }} ({{ item.detail }})
                    </option>
                  </optgroup>
                  <optgroup :label="weaponAirdropGroupLabel">
                    <option
                      v-for="item in weaponAirdropItems"
                      :key="item.configId"
                      :value="item.configId"
                    >
                      [#{{ item.configId }}] {{ item.label }}
                    </option>
                  </optgroup>
                </select>
              </div>

              <div class="flex items-center justify-between pt-1">
                <div class="flex items-center gap-2 min-w-0">
                  <PixelSprite
                    :src="selectedAirdropMeta.sprite"
                    :alt="selectedAirdropMeta.label"
                    :size="22"
                  />
                  <span class="text-[11px] text-slate-300 truncate">
                    {{ selectedAirdropMeta.label }}
                  </span>
                </div>
                <button
                  type="button"
                  class="ops-btn-gold px-2.5 py-1 text-xs shrink-0"
                  :disabled="isRoomEnded"
                  @click="openAirdropModal"
                >
                  空投
                </button>
              </div>
            </div>

            <!-- 2. Combat Room Controls -->
            <div class="p-3 rounded-lg bg-obsidian border border-border space-y-2">
              <div class="text-xs font-semibold text-slate-200">战局一键调控</div>

              <button
                type="button"
                class="ops-btn-shield w-full justify-start text-xs"
                :disabled="isRoomEnded"
                @click="openClearEnemiesModal"
              >
                <Skull class="w-3.5 h-3.5" />
                <span>一键清空当前房怪物</span>
                <span class="ml-auto font-mono tabular-nums text-[10px] opacity-80">
                  {{ frame?.enemies?.length ?? 0 }} 只
                </span>
              </button>

              <button
                type="button"
                class="ops-btn-gems w-full justify-start text-xs"
                :disabled="isRoomEnded"
                @click="openBossPhase2Modal"
              >
                <Flame class="w-3.5 h-3.5" />
                <span>强制开启 Boss 二阶段狂暴</span>
                <span
                  v-if="activeBoss"
                  class="ml-auto px-1 rounded bg-hp/25 text-hp text-[10px]"
                >
                  {{ activeBosses.length > 1 ? `BOSS×${activeBosses.length}` : 'BOSS' }}
                </span>
              </button>
            </div>

            <!-- 3. Kick Player -->
            <div class="p-3 rounded-lg bg-obsidian border border-border space-y-2">
              <div class="text-xs font-semibold text-slate-200 flex items-center gap-1.5">
                <UserMinus class="w-3.5 h-3.5 text-hp" />
                <span>踢出指定成员</span>
              </div>
              <div class="flex items-center gap-1.5">
                <select
                  v-model="kickTargetUid"
                  class="ops-input flex-1 min-w-0 text-xs"
                  :disabled="isRoomEnded || !(frame?.players?.length)"
                >
                  <option v-if="!(frame?.players?.length)" value="">无在线成员</option>
                  <option
                    v-for="p in frame?.players ?? []"
                    :key="p.uid"
                    :value="p.uid"
                  >
                    {{ p.name || p.uid }}
                  </option>
                </select>
                <button
                  type="button"
                  class="ops-btn-danger px-2.5 py-1.5 text-xs shrink-0"
                  :disabled="isRoomEnded || !kickTargetUid"
                  @click="openKickModal"
                >
                  踢出
                </button>
              </div>
            </div>

            <!-- 4. Force Close Battle Room -->
            <button
              type="button"
              class="ops-btn-danger w-full text-xs"
              :disabled="isRoomEnded"
              @click="openForceCloseModal"
            >
              <Power class="w-3.5 h-3.5" />
              强制终止对局
            </button>
          </div>

          <!-- Session GM Action Feedback -->
          <div v-if="gmLogs.length" class="ops-card p-3 space-y-1.5">
            <div class="text-[11px] font-semibold text-slate-400">本次导演操作记录</div>
            <div class="space-y-1 max-h-32 overflow-y-auto text-[11px] font-mono">
              <div
                v-for="(log, idx) in gmLogs.slice(0, 8)"
                :key="idx"
                class="px-2 py-1 rounded bg-obsidian border border-border/70"
                :class="log.ok ? 'text-slate-300' : 'text-hp'"
              >
                <span class="text-slate-500">[{{ log.time }}]</span>
                <span class="text-gold ml-1">{{ log.cmd }}</span>:
                <span class="font-sans">{{ log.detail }}</span>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Confirm Reason Modal for ALL GM & Close actions -->
    <ConfirmReasonModal
      :open="Boolean(pendingAction)"
      :title="pendingAction?.title ?? ''"
      :description="pendingAction?.description"
      :confirm-label="pendingAction?.confirmLabel ?? '确认执行'"
      :danger="pendingAction?.danger ?? false"
      :loading="executingGM"
      :chips="pendingAction?.chips"
      @close="pendingAction = null"
      @confirm="confirmAction"
    />
  </SlideDrawer>
</template>
