<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import {
  FileClock,
  LayoutDashboard,
  Sliders,
  Swords,
  Users,
  WifiOff,
} from 'lucide-vue-next'
import { useAuthStore } from '@/stores/auth'
import { useStreamStore } from '@/stores/stream'
import PulseBar from './PulseBar.vue'
import EventFeedSidebar from './EventFeedSidebar.vue'

const route = useRoute()
const auth = useAuthStore()
const stream = useStreamStore()

const feedOpen = ref(true)

const navItems = [
  { path: '/dashboard', name: 'dashboard', label: '战术总览', sub: 'Dashboard', icon: LayoutDashboard },
  { path: '/players', name: 'players', label: '玩家档案', sub: 'Players', icon: Users },
  { path: '/rooms', name: 'rooms', label: '战局与种子实验', sub: 'Rooms & Seed Lab', icon: Swords },
  { path: '/netem', name: 'netem', label: '弱网实验台', sub: 'NetEm Lab', icon: WifiOff },
  { path: '/config', name: 'config', label: '数值热更中心', sub: 'Config Studio', icon: Sliders },
  { path: '/audit', name: 'audit', label: '审计&压测', sub: 'Audit & Load Test', icon: FileClock },
]

onMounted(async () => {
  if (!auth.verified) {
    await auth.fetchMe()
  }
  if (auth.isAuthenticated) {
    stream.connect()
  }
})

onUnmounted(() => {
  stream.disconnect()
})
</script>

<template>
  <div class="h-screen w-screen overflow-hidden flex flex-col bg-obsidian text-slate-100">
    <!-- Persistent Top Server Pulse Bar -->
    <PulseBar :feed-open="feedOpen" @toggle-feed="feedOpen = !feedOpen" />

    <!-- Main 3-column Body -->
    <div class="flex-1 min-h-0 flex overflow-hidden">
      <!-- Left Sidebar Navigation -->
      <nav class="w-56 shrink-0 bg-panel border-r border-border flex flex-col justify-between py-3 px-2.5 overflow-y-auto">
        <div class="space-y-1">
          <div class="px-2.5 pb-1.5 text-[10px] font-mono uppercase tracking-widest text-slate-500">
            Command Deck
          </div>

          <router-link
            v-for="item in navItems"
            :key="item.path"
            :to="item.path"
            class="group flex items-center gap-2.5 px-3 py-2.5 rounded-lg border transition-all"
            :class="
              route.name === item.name
                ? 'bg-gold/12 border-gold/45 text-gold shadow-sm'
                : 'border-transparent text-slate-300 hover:bg-panel-elevated hover:text-slate-100 hover:border-border'
            "
          >
            <component
              :is="item.icon"
              class="w-4 h-4 shrink-0"
              :class="route.name === item.name ? 'text-gold' : 'text-slate-400 group-hover:text-slate-200'"
            />
            <div class="min-w-0 leading-tight">
              <div class="text-sm font-medium truncate">{{ item.label }}</div>
              <div class="text-[10px] font-mono text-slate-500 truncate">{{ item.sub }}</div>
            </div>
          </router-link>
        </div>

        <!-- Bottom Server Telemetry Summary -->
        <div class="mt-4 p-3 rounded-lg bg-obsidian border border-border text-[11px] space-y-1.5">
          <div class="flex items-center justify-between text-slate-400">
            <span>Goroutines</span>
            <span class="font-mono tabular-nums text-energy">
              {{ stream.latestPulse?.goroutines ?? '—' }}
            </span>
          </div>
          <div class="flex items-center justify-between text-slate-400">
            <span>活跃模拟单元</span>
            <span class="font-mono tabular-nums text-shield">
              {{ stream.latestPulse?.tick?.unit_count ?? '—' }}
            </span>
          </div>
          <div class="flex items-center justify-between text-slate-400">
            <span>Config Ver</span>
            <span class="font-mono tabular-nums text-gems">
              v{{ auth.me?.config_version ?? 1 }}
            </span>
          </div>
        </div>
      </nav>

      <!-- Main Workspace -->
      <main class="flex-1 min-w-0 overflow-y-auto p-5 lg:p-6">
        <router-view />
      </main>

      <!-- Right Collapsible Live Event Feed -->
      <EventFeedSidebar v-if="feedOpen" @close="feedOpen = false" />
    </div>
  </div>
</template>
