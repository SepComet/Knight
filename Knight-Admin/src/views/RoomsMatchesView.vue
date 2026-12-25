<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  ChevronLeft,
  ChevronRight,
  Clock,
  Eye,
  FlaskConical,
  Hash,
  History,
  Lock,
  Power,
  Radar,
  RefreshCw,
  Search,
  Swords,
  Users,
} from 'lucide-vue-next'
import { forceCloseRoom, listMatches, listRooms } from '@/api/endpoints'
import { useToastStore } from '@/stores/toast'
import type {
  MatchSummary,
  RunningRoomSummary,
  WaitingRoomSummary,
} from '@/types/admin'
import {
  BOSS_LIST,
  getBossName,
  getBossSprite,
  getCharacterMeta,
  getWeaponMeta,
} from '@/constants/gameMeta'
import {
  formatDateTime,
  formatDuration,
  formatNumber,
  isVictoryOutcome,
} from '@/utils/format'
import PixelSprite from '@/components/common/PixelSprite.vue'
import StateBanner from '@/components/common/StateBanner.vue'
import ConfirmReasonModal from '@/components/common/ConfirmReasonModal.vue'
import MatchDetailDrawer from '@/components/rooms/MatchDetailDrawer.vue'
import RoomSpectatorDrawer from '@/components/rooms/RoomSpectatorDrawer.vue'
import SeedLabPanel from '@/components/rooms/SeedLabPanel.vue'

const route = useRoute()
const router = useRouter()
const toast = useToastStore()

type ActiveTab = 'waiting' | 'running' | 'matches' | 'seed'
const activeTab = ref<ActiveTab>('waiting')
const activeSeedForLab = ref<string>('')
const spectateRoomId = ref<number | string | null>(null)

// Live rooms state
const roomsLoading = ref(false)
const roomsError = ref('')
const waitingRooms = ref<WaitingRoomSummary[]>([])
const runningRooms = ref<RunningRoomSummary[]>([])

// Force close modal
const closeTarget = ref<{ roomId: number | string; kind: 'waiting' | 'running' } | null>(null)
const closing = ref(false)

// History matches state
const matchesLoading = ref(false)
const matchesError = ref('')
const matches = ref<MatchSummary[]>([])
const matchesTotal = ref(0)
const matchPage = ref(1)
const matchPageSize = ref(20)
const outcomeFilter = ref('')
const bossFilter = ref('')
const uidFilter = ref('')
const seedFilter = ref('')

const selectedMatchId = ref<string | null>(null)

const matchTotalPages = computed(() =>
  Math.max(1, Math.ceil(matchesTotal.value / matchPageSize.value)),
)

async function loadRooms() {
  roomsLoading.value = true
  roomsError.value = ''
  try {
    const res = await listRooms()
    waitingRooms.value = res.waiting ?? []
    runningRooms.value = res.running ?? []
  } catch (err) {
    roomsError.value = err instanceof Error ? err.message : '加载实时房间失败'
  } finally {
    roomsLoading.value = false
  }
}

async function loadMatches() {
  matchesLoading.value = true
  matchesError.value = ''
  try {
    const res = await listMatches({
      outcome: outcomeFilter.value,
      boss_id: bossFilter.value,
      uid: uidFilter.value.trim(),
      seed: seedFilter.value.trim(),
      page: matchPage.value,
      page_size: matchPageSize.value,
    })
    matches.value = res.items ?? []
    matchesTotal.value = res.total ?? 0
  } catch (err) {
    matchesError.value = err instanceof Error ? err.message : '加载历史对局失败'
  } finally {
    matchesLoading.value = false
  }
}

async function confirmForceClose(reason: string) {
  if (!closeTarget.value) return
  closing.value = true
  try {
    const { roomId } = closeTarget.value
    await forceCloseRoom(roomId, reason)
    toast.warning(`已强制关闭房间 #${roomId}`)
    closeTarget.value = null
    await loadRooms()
  } catch (err) {
    toast.error(err instanceof Error ? err.message : '关闭房间失败')
  } finally {
    closing.value = false
  }
}

function searchMatches() {
  matchPage.value = 1
  loadMatches()
}

function resetMatchFilters() {
  outcomeFilter.value = ''
  bossFilter.value = ''
  uidFilter.value = ''
  seedFilter.value = ''
  matchPage.value = 1
  loadMatches()
}

function goMatchPage(p: number) {
  if (p < 1 || p > matchTotalPages.value) return
  matchPage.value = p
  loadMatches()
}

function waitingMembers(room: WaitingRoomSummary) {
  return room.members ?? room.players ?? []
}

function runningPlayers(room: RunningRoomSummary) {
  return room.players ?? room.members ?? []
}

function jumpToSeedLab(seed?: string | null) {
  if (!seed) return
  const clean = String(seed).trim()
  if (!clean) return
  selectedMatchId.value = null
  spectateRoomId.value = null
  activeSeedForLab.value = clean
  activeTab.value = 'seed'
  router.replace({ name: 'rooms', query: { tab: 'seed', seed: clean } })
}

function applyRouteQuery() {
  const qTab = typeof route.query.tab === 'string' ? route.query.tab : ''
  const qSeed = typeof route.query.seed === 'string' ? route.query.seed.trim() : ''
  if (qSeed) {
    activeSeedForLab.value = qSeed
    activeTab.value = 'seed'
  } else if (qTab === 'waiting' || qTab === 'running' || qTab === 'matches' || qTab === 'seed') {
    activeTab.value = qTab
  }
}

watch(
  () => route.query,
  () => {
    applyRouteQuery()
  },
)

watch(activeTab, (tab) => {
  if (tab === 'matches' && matches.value.length === 0) {
    loadMatches()
  } else if (tab === 'waiting' || tab === 'running') {
    loadRooms()
  }
})

onMounted(() => {
  applyRouteQuery()
  loadRooms()
  loadMatches()
})
</script>

<template>
  <div class="space-y-4">
    <!-- Header -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-bold text-slate-100 flex items-center gap-2">
          <Swords class="w-5 h-5 text-gold" />
          <span>实时与历史战局</span>
        </h1>
        <p class="text-xs text-slate-400 mt-0.5">
          监控等待大厅与战斗中权威房间（支持安全投递 tick 强关），以及全服历史战绩明细
        </p>
      </div>

      <button
        v-if="activeTab !== 'seed'"
        type="button"
        class="ops-btn-ghost text-xs"
        :disabled="roomsLoading || matchesLoading"
        @click="activeTab === 'matches' ? loadMatches() : loadRooms()"
      >
        <RefreshCw class="w-3.5 h-3.5" :class="roomsLoading || matchesLoading ? 'animate-spin' : ''" />
        刷新当前视图
      </button>
    </div>

    <!-- Tabs -->
    <div class="flex items-center gap-2 border-b border-border pb-2">
      <button
        type="button"
        class="px-3.5 py-2 rounded-lg text-xs font-medium flex items-center gap-2 border transition-colors"
        :class="
          activeTab === 'waiting'
            ? 'bg-gold/15 border-gold/50 text-gold'
            : 'bg-panel border-border text-slate-400 hover:text-slate-200'
        "
        @click="activeTab = 'waiting'"
      >
        <Users class="w-3.5 h-3.5" />
        <span>等待房间</span>
        <span class="px-1.5 py-0.5 rounded bg-obsidian font-mono tabular-nums text-[11px]">
          {{ waitingRooms.length }}
        </span>
      </button>

      <button
        type="button"
        class="px-3.5 py-2 rounded-lg text-xs font-medium flex items-center gap-2 border transition-colors"
        :class="
          activeTab === 'running'
            ? 'bg-shield/15 border-shield/50 text-shield'
            : 'bg-panel border-border text-slate-400 hover:text-slate-200'
        "
        @click="activeTab = 'running'"
      >
        <Swords class="w-3.5 h-3.5" />
        <span>战斗中房间</span>
        <span class="px-1.5 py-0.5 rounded bg-obsidian font-mono tabular-nums text-[11px]">
          {{ runningRooms.length }}
        </span>
      </button>

      <button
        type="button"
        class="px-3.5 py-2 rounded-lg text-xs font-medium flex items-center gap-2 border transition-colors"
        :class="
          activeTab === 'matches'
            ? 'bg-gems/15 border-gems/50 text-purple-300'
            : 'bg-panel border-border text-slate-400 hover:text-slate-200'
        "
        @click="activeTab = 'matches'"
      >
        <History class="w-3.5 h-3.5" />
        <span>历史对局</span>
        <span class="px-1.5 py-0.5 rounded bg-obsidian font-mono tabular-nums text-[11px]">
          {{ matchesTotal }}
        </span>
      </button>

      <button
        type="button"
        class="px-3.5 py-2 rounded-lg text-xs font-medium flex items-center gap-2 border transition-colors"
        :class="
          activeTab === 'seed'
            ? 'bg-energy/15 border-energy/50 text-energy'
            : 'bg-panel border-border text-slate-400 hover:text-slate-200'
        "
        @click="activeTab = 'seed'"
      >
        <FlaskConical class="w-3.5 h-3.5" />
        <span>Seed 实验室</span>
      </button>
    </div>

    <!-- TAB 1: Waiting Rooms -->
    <div v-if="activeTab === 'waiting'">
      <StateBanner v-if="roomsLoading && !waitingRooms.length" mode="loading" />
      <StateBanner v-else-if="roomsError" mode="error" :title="roomsError" @retry="loadRooms" />
      <StateBanner
        v-else-if="!waitingRooms.length"
        mode="empty"
        title="当前没有等待中的大厅房间"
        description="玩家在客户端创建房间后将实时显示在此列表"
      />

      <div v-else class="grid grid-cols-1 lg:grid-cols-2 gap-3.5">
        <div
          v-for="room in waitingRooms"
          :key="room.room_id"
          class="ops-card p-4 space-y-3"
        >
          <div class="flex items-start justify-between gap-3">
            <div>
              <div class="flex items-center gap-2">
                <span class="text-base font-bold font-mono tabular-nums text-gold">
                  #{{ room.room_id }}
                </span>
                <span v-if="room.name" class="text-sm font-medium text-slate-200">
                  {{ room.name }}
                </span>
                <span
                  v-if="room.has_password || room.locked"
                  class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-[10px] bg-gold/15 text-gold border border-gold/30"
                >
                  <Lock class="w-3 h-3" />
                  密码房
                </span>
              </div>
              <div class="text-[11px] font-mono tabular-nums text-slate-500 mt-0.5">
                房主 UID: {{ room.host_uid || room.owner_uid || '—' }} ·
                人数 {{ waitingMembers(room).length || room.member_count || room.player_count || 0 }} / {{ room.max_players ?? 4 }}
              </div>
            </div>

            <button
              type="button"
              class="ops-btn-danger px-2.5 py-1 text-xs"
              @click="closeTarget = { roomId: room.room_id, kind: 'waiting' }"
            >
              <Power class="w-3.5 h-3.5" />
              强制解散
            </button>
          </div>

          <div class="space-y-1.5 pt-2 border-t border-border">
            <div
              v-for="m in waitingMembers(room)"
              :key="m.uid"
              class="flex items-center justify-between px-2.5 py-1.5 rounded bg-obsidian border border-border/80 text-xs"
            >
              <div class="flex items-center gap-2 min-w-0">
                <PixelSprite
                  :src="getCharacterMeta(m.character_id).sprite"
                  :alt="getCharacterMeta(m.character_id).displayName"
                  :size="20"
                />
                <PixelSprite
                  v-if="m.weapon_id"
                  :src="getWeaponMeta(m.weapon_id).sprite"
                  :alt="getWeaponMeta(m.weapon_id).displayName"
                  :size="18"
                />
                <span class="text-slate-200 truncate">{{ m.nickname || m.name || m.uid }}</span>
                <span class="text-[10px] font-mono tabular-nums text-slate-500">{{ m.uid }}</span>
              </div>
              <span
                class="px-1.5 py-0.5 rounded text-[10px] border shrink-0"
                :class="
                  m.ready
                    ? 'text-healthy bg-healthy/15 border-healthy/30'
                    : 'text-slate-400 bg-panel border-border'
                "
              >
                {{ m.ready ? '已准备' : '未准备' }}
              </span>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- TAB 2: Running Battle Rooms -->
    <div v-else-if="activeTab === 'running'">
      <StateBanner v-if="roomsLoading && !runningRooms.length" mode="loading" />
      <StateBanner v-else-if="roomsError" mode="error" :title="roomsError" @retry="loadRooms" />
      <StateBanner
        v-else-if="!runningRooms.length"
        mode="empty"
        title="当前没有进行中的地牢战斗"
        description="开局后的权威战斗房会显示当前关卡、种子、存活成员及强关控制"
      />

      <div v-else class="grid grid-cols-1 lg:grid-cols-2 gap-3.5">
        <div
          v-for="room in runningRooms"
          :key="room.room_id"
          class="ops-card p-4 space-y-3 border-shield/30"
        >
          <div class="flex items-start justify-between gap-3">
            <div>
              <div class="flex items-center gap-2">
                <span class="text-base font-bold font-mono tabular-nums text-shield">
                  #{{ room.room_id }}
                </span>
                <span class="px-2 py-0.5 rounded text-xs font-mono bg-gold/15 text-gold border border-gold/30 font-semibold">
                  {{ room.stage || room.current_stage || '1-1' }}
                </span>
                <span
                  v-if="room.current_room_role || room.room_role"
                  class="px-2 py-0.5 rounded text-[11px] bg-obsidian text-energy border border-border font-mono"
                >
                  {{ room.current_room_role || room.room_role }}
                </span>
              </div>
              <div class="flex flex-wrap items-center gap-3 text-[11px] font-mono tabular-nums text-slate-400 mt-1">
                <span class="inline-flex items-center gap-1">
                  <Clock class="w-3 h-3 text-slate-500" />
                  {{ formatDuration(room.elapsed_sec) }}
                </span>
                <button
                  v-if="room.seed"
                  type="button"
                  class="inline-flex items-center gap-1 hover:text-gold transition-colors"
                  title="点击在 Seed 实验室中复现该地牢"
                  @click="jumpToSeedLab(room.seed)"
                >
                  <Hash class="w-3 h-3 text-slate-500" />
                  <span class="underline decoration-dotted underline-offset-2">Seed {{ room.seed }}</span>
                </button>
                <span v-else class="inline-flex items-center gap-1">
                  <Hash class="w-3 h-3 text-slate-500" />
                  Seed —
                </span>
                <span class="text-healthy">
                  存活 {{ room.alive_players ?? room.alive_count ?? 0 }} /
                  {{ room.total_players ?? room.player_count ?? runningPlayers(room).length }}
                </span>
              </div>
            </div>

            <div class="flex items-center gap-2 shrink-0">
              <button
                type="button"
                class="ops-btn-gold px-2.5 py-1 text-xs"
                @click="spectateRoomId = room.room_id"
              >
                <Radar class="w-3.5 h-3.5" />
                进入上帝视角
              </button>
              <button
                type="button"
                class="ops-btn-danger px-2.5 py-1 text-xs"
                @click="closeTarget = { roomId: room.room_id, kind: 'running' }"
              >
                <Power class="w-3.5 h-3.5" />
                强制终止
              </button>
            </div>
          </div>

          <div
            v-if="runningPlayers(room).length"
            class="space-y-1.5 pt-2 border-t border-border"
          >
            <div
              v-for="p in runningPlayers(room)"
              :key="p.uid"
              class="flex items-center justify-between px-2.5 py-1.5 rounded bg-obsidian border border-border/80 text-xs"
            >
              <div class="flex items-center gap-2 min-w-0">
                <PixelSprite
                  :src="getCharacterMeta(p.character_id).sprite"
                  :alt="getCharacterMeta(p.character_id).displayName"
                  :size="20"
                />
                <span class="text-slate-200 truncate">{{ p.nickname || p.name || p.uid }}</span>
                <span class="text-[10px] font-mono tabular-nums text-slate-500">{{ p.uid }}</span>
              </div>
              <div class="flex items-center gap-2 shrink-0 font-mono tabular-nums">
                <span v-if="p.hp !== undefined && p.max_hp !== undefined" class="text-[11px] text-hp">
                  HP {{ p.hp }}/{{ p.max_hp }}
                </span>
                <span
                  class="px-1.5 py-0.5 rounded text-[10px] border"
                  :class="
                    p.alive !== false
                      ? 'text-healthy bg-healthy/15 border-healthy/30'
                      : 'text-hp bg-hp/15 border-hp/30'
                  "
                >
                  {{ p.alive !== false ? '存活' : '阵亡' }}
                </span>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- TAB 3: History Matches -->
    <div v-else-if="activeTab === 'matches'" class="space-y-3.5">
      <form
        class="ops-card p-3.5 flex flex-wrap items-center gap-2.5"
        @submit.prevent="searchMatches"
      >
        <select v-model="outcomeFilter" class="ops-input text-xs" @change="searchMatches">
          <option value="">全部胜负</option>
          <option value="victory">Victory 通关</option>
          <option value="defeat">Defeat 团灭</option>
        </select>

        <select v-model="bossFilter" class="ops-input text-xs" @change="searchMatches">
          <option value="">全部 Boss</option>
          <option v-for="boss in BOSS_LIST" :key="boss.id" :value="String(boss.id)">
            {{ boss.displayName }} ({{ boss.id }})
          </option>
        </select>

        <div class="relative min-w-[180px] flex-1">
          <Search class="w-3.5 h-3.5 text-slate-500 absolute left-3 top-1/2 -translate-y-1/2" />
          <input
            v-model="uidFilter"
            type="text"
            placeholder="筛选参战玩家 UID..."
            class="ops-input w-full pl-8 text-xs font-mono"
          />
        </div>

        <input
          v-model="seedFilter"
          type="text"
          placeholder="筛选地牢 Seed..."
          class="ops-input w-44 text-xs font-mono"
        />

        <button type="submit" class="ops-btn-gold text-xs">筛选</button>
        <button type="button" class="ops-btn-ghost text-xs" @click="resetMatchFilters">重置</button>
      </form>

      <StateBanner v-if="matchesLoading && !matches.length" mode="loading" />
      <StateBanner
        v-else-if="matchesError && !matches.length"
        mode="error"
        :title="matchesError"
        @retry="loadMatches"
      />
      <StateBanner
        v-else-if="!matches.length"
        mode="empty"
        title="暂无历史对局记录"
      />

      <div v-else class="ops-card overflow-hidden">
        <div class="overflow-x-auto">
          <table class="w-full text-xs">
            <thead class="bg-obsidian/80 text-slate-400 border-b border-border">
              <tr>
                <th class="px-4 py-2.5 text-left font-medium">对局 ID</th>
                <th class="px-4 py-2.5 text-left font-medium">结果</th>
                <th class="px-4 py-2.5 text-left font-medium">关卡 / 清理房数</th>
                <th class="px-4 py-2.5 text-left font-medium">Boss</th>
                <th class="px-4 py-2.5 text-left font-medium">Seed</th>
                <th class="px-4 py-2.5 text-right font-medium">耗时</th>
                <th class="px-4 py-2.5 text-left font-medium">结算时间</th>
                <th class="px-4 py-2.5 text-right font-medium">详情</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border/60">
              <tr
                v-for="m in matches"
                :key="m.match_id"
                class="hover:bg-panel-elevated/70 cursor-pointer"
                @click="selectedMatchId = m.match_id"
              >
                <td class="px-4 py-2.5 font-mono tabular-nums text-slate-200 font-medium">
                  {{ m.match_id }}
                </td>
                <td class="px-4 py-2.5">
                  <span
                    class="px-1.5 py-0.5 rounded text-[11px] font-semibold border"
                    :class="
                      isVictoryOutcome(m.outcome)
                        ? 'text-healthy bg-healthy/15 border-healthy/30'
                        : 'text-hp bg-hp/15 border-hp/30'
                    "
                  >
                    {{ isVictoryOutcome(m.outcome) ? 'Victory' : 'Defeat' }}
                  </span>
                </td>
                <td class="px-4 py-2.5 font-mono tabular-nums text-slate-300">
                  {{ m.reached_stage || '—' }}
                  <span class="text-slate-500">({{ m.rooms_cleared ?? 0 }} 房)</span>
                </td>
                <td class="px-4 py-2.5 text-slate-300">
                  <div class="inline-flex items-center gap-1.5">
                    <PixelSprite
                      v-if="getBossSprite(m.boss_id)"
                      :src="getBossSprite(m.boss_id)!"
                      :alt="getBossName(m.boss_id)"
                      :size="20"
                    />
                    <span>{{ getBossName(m.boss_id) }}</span>
                  </div>
                </td>
                <td class="px-4 py-2.5 font-mono tabular-nums" @click.stop>
                  <button
                    v-if="m.seed"
                    type="button"
                    class="inline-flex items-center gap-1 text-energy hover:text-gold transition-colors underline decoration-dotted underline-offset-2"
                    title="点击跳转到 Seed 实验室复现此局地牢拓扑"
                    @click="jumpToSeedLab(m.seed)"
                  >
                    <Hash class="w-3 h-3" />
                    <span>{{ m.seed }}</span>
                  </button>
                  <span v-else class="text-slate-500">—</span>
                </td>
                <td class="px-4 py-2.5 text-right font-mono tabular-nums text-energy">
                  {{ formatDuration(m.duration_sec) }}
                </td>
                <td class="px-4 py-2.5 font-mono tabular-nums text-slate-400 whitespace-nowrap">
                  {{ formatDateTime(m.finished_at || m.created_at) }}
                </td>
                <td class="px-4 py-2.5 text-right" @click.stop>
                  <button
                    type="button"
                    class="ops-btn-ghost px-2.5 py-1 text-xs"
                    @click="selectedMatchId = m.match_id"
                  >
                    <Eye class="w-3.5 h-3.5 text-gold" />
                    明细
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <div class="px-4 py-3 border-t border-border bg-obsidian/50 flex items-center justify-between text-xs text-slate-400">
          <span class="font-mono tabular-nums">
            共 {{ formatNumber(matchesTotal) }} 局 · 第 {{ matchPage }} / {{ matchTotalPages }} 页
          </span>
          <div class="flex items-center gap-1.5">
            <button
              type="button"
              class="ops-btn-ghost px-2 py-1 text-xs"
              :disabled="matchPage <= 1"
              @click="goMatchPage(matchPage - 1)"
            >
              <ChevronLeft class="w-3.5 h-3.5" />
              上一页
            </button>
            <button
              type="button"
              class="ops-btn-ghost px-2 py-1 text-xs"
              :disabled="matchPage >= matchTotalPages"
              @click="goMatchPage(matchPage + 1)"
            >
              下一页
              <ChevronRight class="w-3.5 h-3.5" />
            </button>
          </div>
        </div>
      </div>
    </div>

    <!-- TAB 4: Seed Topology Lab -->
    <SeedLabPanel
      v-else
      :initial-seed="activeSeedForLab"
    />

    <!-- Force Close Room Modal -->
    <ConfirmReasonModal
      :open="Boolean(closeTarget)"
      :title="`强制关闭房间 #${closeTarget?.roomId ?? ''}`"
      :description="
        closeTarget?.kind === 'running'
          ? '将通过 tick.Runner.Post 在下一个 33ms 边界安全终止该权威战斗房并通知所有客户端退出。'
          : '将立即解散该等待房间并踢出房内所有玩家。'
      "
      confirm-label="确认强制关闭"
      danger
      :loading="closing"
      :chips="['异常卡死清理', '版本维护清房', '测试强关链路']"
      @close="closeTarget = null"
      @confirm="confirmForceClose"
    />

    <!-- Match Detail Drawer -->
    <MatchDetailDrawer
      :match-id="selectedMatchId"
      @close="selectedMatchId = null"
      @inspect-seed="jumpToSeedLab"
    />

    <!-- Live Spectator 2D Radar & GM Director Drawer -->
    <RoomSpectatorDrawer
      :room-id="spectateRoomId"
      @close="spectateRoomId = null"
      @room-closed="loadRooms"
      @inspect-seed="jumpToSeedLab"
    />
  </div>
</template>
