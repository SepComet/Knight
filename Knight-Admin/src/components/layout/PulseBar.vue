<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import {
  Activity,
  Database,
  LogOut,
  PanelRight,
  RotateCcw,
  Swords,
  Users,
  Wifi,
  Zap,
} from 'lucide-vue-next'
import { useAuthStore } from '@/stores/auth'
import { useStreamStore } from '@/stores/stream'
import { useToastStore } from '@/stores/toast'
import PixelSprite from '@/components/common/PixelSprite.vue'

defineProps<{
  feedOpen: boolean
}>()

defineEmits<{
  (e: 'toggle-feed'): void
}>()

const router = useRouter()
const auth = useAuthStore()
const stream = useStreamStore()
const toast = useToastStore()

const tickRate = computed(() => stream.latestPulse?.tick?.rate_hz ?? 30)
const tickAvg = computed(() => stream.latestPulse?.tick?.avg_ms ?? 0)
const tickOverBudget = computed(() => tickAvg.value > 25)
const tickCritical = computed(() => tickAvg.value >= 33.3)

const onlineCount = computed(() => stream.latestPulse?.online_count ?? 0)
const waitingRooms = computed(() => stream.latestPulse?.waiting_rooms ?? 0)
const runningRooms = computed(() => stream.latestPulse?.running_rooms ?? 0)
const activeRooms = computed(() => waitingRooms.value + runningRooms.value)
const dbUp = computed(() => stream.latestPulse?.db_up ?? null)

const netemSummary = computed(() => {
  const n = stream.latestPulse?.netem
  if (!n || !stream.isNetEmActive) return '关'
  return `${n.delay_ms}ms / ±${n.jitter_ms}ms / ${n.loss_percent}%`
})

async function handleQuickResetNetEm() {
  try {
    await stream.quickResetNetEm()
    toast.success('弱网注入已一键归零（0ms / 0%）')
  } catch (err) {
    toast.error(err instanceof Error ? err.message : '复位弱网失败')
  }
}

async function handleLogout() {
  stream.disconnect()
  await auth.logout()
  toast.info('已安全退出指挥台')
  router.replace({ name: 'login' })
}
</script>

<template>
  <header
    class="h-14 shrink-0 bg-panel border-b border-border px-4 flex items-center justify-between gap-3 select-none z-30"
  >
    <!-- Brand -->
    <div class="flex items-center gap-3 min-w-0">
      <div class="flex items-center gap-2.5 pr-3 border-r border-border">
        <div class="w-8 h-8 rounded-md bg-obsidian border border-gold/40 flex items-center justify-center">
          <PixelSprite src="/sprites/char_1.png" alt="Knight" :size="24" />
        </div>
        <div class="leading-tight hidden sm:block">
          <div class="text-xs font-bold tracking-wider text-gold flex items-center gap-1.5">
            <span>KNIGHT OPS</span>
            <span
              class="inline-block w-2 h-2 rounded-full"
              :class="
                stream.status === 'connected'
                  ? 'bg-healthy'
                  : stream.status === 'connecting' || stream.status === 'reconnecting'
                    ? 'bg-gold animate-pulse'
                    : 'bg-hp'
              "
              :title="`SSE: ${stream.status}`"
            />
          </div>
          <div class="text-[10px] text-slate-500 font-mono">DUNGEON COMMAND HUD</div>
        </div>
      </div>

      <!-- Server Pulse Metrics -->
      <div class="flex items-center gap-2 overflow-x-auto no-scrollbar text-xs">
        <!-- Tick -->
        <div
          class="flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-obsidian border border-border whitespace-nowrap"
          :title="`P95: ${(stream.latestPulse?.tick?.p95_ms ?? 0).toFixed(2)}ms · P99: ${(stream.latestPulse?.tick?.p99_ms ?? 0).toFixed(2)}ms · Overrun: ${stream.latestPulse?.tick?.overrun_total ?? 0}`"
        >
          <Activity
            class="w-3.5 h-3.5"
            :class="tickCritical ? 'text-hp' : tickOverBudget ? 'text-gold' : 'text-shield'"
          />
          <span class="text-slate-400">Tick</span>
          <span class="font-mono tabular-nums font-semibold text-slate-100">{{ tickRate }}Hz</span>
          <span
            class="font-mono tabular-nums"
            :class="tickCritical ? 'text-hp font-bold' : tickOverBudget ? 'text-gold' : 'text-healthy'"
          >
            ({{ tickAvg.toFixed(2) }}ms)
          </span>
        </div>

        <!-- Online -->
        <div class="flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-obsidian border border-border whitespace-nowrap">
          <Users class="w-3.5 h-3.5 text-healthy" />
          <span class="text-slate-400">在线</span>
          <span class="font-mono tabular-nums font-semibold text-slate-100">{{ onlineCount }}</span>
        </div>

        <!-- Active Rooms -->
        <div
          class="flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-obsidian border border-border whitespace-nowrap"
          :title="`等待中 ${waitingRooms} / 战斗中 ${runningRooms}`"
        >
          <Swords class="w-3.5 h-3.5 text-gold" />
          <span class="text-slate-400">活跃房</span>
          <span class="font-mono tabular-nums font-semibold text-gold">{{ activeRooms }}</span>
          <span class="text-[11px] font-mono tabular-nums text-slate-500 hidden md:inline">
            ({{ waitingRooms }}等/{{ runningRooms }}战)
          </span>
        </div>

        <!-- DB Status -->
        <div class="flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-obsidian border border-border whitespace-nowrap">
          <Database
            class="w-3.5 h-3.5"
            :class="dbUp === null ? 'text-slate-500' : dbUp ? 'text-healthy' : 'text-hp'"
          />
          <span class="text-slate-400">DB</span>
          <span
            class="font-mono font-semibold"
            :class="dbUp === null ? 'text-slate-500' : dbUp ? 'text-healthy' : 'text-hp'"
          >
            {{ dbUp === null ? '--' : dbUp ? 'UP' : 'DOWN' }}
          </span>
        </div>
      </div>
    </div>

    <!-- Right Controls: NetEm Capsule + Feed Toggle + Operator + Logout -->
    <div class="flex items-center gap-2 shrink-0">
      <!-- NetEm Capsule -->
      <div
        class="flex items-center gap-1.5 px-2.5 py-1 rounded-full border text-xs transition-all"
        :class="
          !stream.isNetEmActive
            ? 'bg-obsidian border-border text-slate-400'
            : stream.isNetEmSevere
              ? 'bg-hp/20 border-hp text-hp animate-netem-danger font-semibold'
              : 'bg-gold/20 border-gold text-gold animate-netem-warn font-semibold'
        "
      >
        <Zap class="w-3.5 h-3.5 shrink-0" />
        <router-link to="/netem" class="font-mono tabular-nums hover:underline whitespace-nowrap">
          NetEm: {{ netemSummary }}
        </router-link>
        <button
          v-if="stream.isNetEmActive"
          type="button"
          :disabled="stream.resettingNetEm"
          class="ml-1 inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full bg-obsidian/90 border border-current text-[11px] hover:bg-obsidian transition-colors"
          title="任意页面一键归零弱网参数"
          @click="handleQuickResetNetEm"
        >
          <RotateCcw class="w-3 h-3" :class="stream.resettingNetEm ? 'animate-spin' : ''" />
          <span>归零</span>
        </button>
      </div>

      <!-- Event Feed toggle -->
      <button
        type="button"
        class="ops-btn-ghost px-2 py-1 text-xs"
        :class="feedOpen ? 'border-gold/60 text-gold' : ''"
        title="切换实时战报流侧边栏"
        @click="$emit('toggle-feed')"
      >
        <PanelRight class="w-4 h-4" />
        <span class="hidden lg:inline">战报</span>
        <span
          v-if="stream.events.length > 0"
          class="px-1.5 py-0.2 rounded-full bg-gold/20 text-gold text-[10px] font-mono tabular-nums"
        >
          {{ stream.events.length > 99 ? '99+' : stream.events.length }}
        </span>
      </button>

      <!-- Operator Badge & Logout -->
      <div class="hidden xl:flex items-center gap-1.5 px-2 py-1 rounded-md bg-obsidian border border-border text-xs text-slate-300">
        <Wifi class="w-3 h-3 text-energy" />
        <span class="font-mono">{{ auth.operator || 'admin' }}</span>
      </div>

      <button
        type="button"
        class="ops-btn-ghost px-2.5 py-1 text-xs text-slate-300 hover:text-hp hover:border-hp/50"
        title="退出登录"
        @click="handleLogout"
      >
        <LogOut class="w-3.5 h-3.5" />
        <span class="hidden sm:inline">退出</span>
      </button>
    </div>
  </header>
</template>
