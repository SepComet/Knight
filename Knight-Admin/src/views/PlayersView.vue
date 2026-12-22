<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  ChevronLeft,
  ChevronRight,
  Eye,
  RefreshCw,
  Search,
  Users,
} from 'lucide-vue-next'
import { listPlayers } from '@/api/endpoints'
import type { PlayerSummary } from '@/types/admin'
import { getCharacterMeta } from '@/constants/gameMeta'
import { formatDateTime, formatNumber } from '@/utils/format'
import PixelSprite from '@/components/common/PixelSprite.vue'
import StateBanner from '@/components/common/StateBanner.vue'
import PlayerDetailDrawer from '@/components/players/PlayerDetailDrawer.vue'

const q = ref('')
const status = ref('')
const onlineOnly = ref(false)
const sort = ref('created_at_desc')
const page = ref(1)
const pageSize = ref(20)

const loading = ref(true)
const errorMsg = ref('')
const items = ref<PlayerSummary[]>([])
const total = ref(0)

const selectedUid = ref<string | null>(null)

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)))

async function loadPlayers() {
  loading.value = true
  errorMsg.value = ''
  try {
    const res = await listPlayers({
      q: q.value.trim(),
      status: status.value,
      online_only: onlineOnly.value,
      sort: sort.value,
      page: page.value,
      page_size: pageSize.value,
    })
    items.value = res.items ?? []
    total.value = res.total ?? 0
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : '查询玩家列表失败'
  } finally {
    loading.value = false
  }
}

function handleSearch() {
  page.value = 1
  loadPlayers()
}

function handleReset() {
  q.value = ''
  status.value = ''
  onlineOnly.value = false
  sort.value = 'created_at_desc'
  page.value = 1
  loadPlayers()
}

function goPage(p: number) {
  if (p < 1 || p > totalPages.value) return
  page.value = p
  loadPlayers()
}

onMounted(loadPlayers)
</script>

<template>
  <div class="space-y-4">
    <!-- Header -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-bold text-slate-100 flex items-center gap-2">
          <Users class="w-5 h-5 text-gold" />
          <span>玩家档案与资产管理</span>
        </h1>
        <p class="text-xs text-slate-400 mt-0.5">
          检索冒险者账号、蓝币流水、角色阵容与封禁状态；点击任意行打开右侧档案抽屉
        </p>
      </div>
      <button type="button" class="ops-btn-ghost text-xs" :disabled="loading" @click="loadPlayers">
        <RefreshCw class="w-3.5 h-3.5" :class="loading ? 'animate-spin' : ''" />
        刷新列表
      </button>
    </div>

    <!-- Filters Bar -->
    <form
      class="ops-card p-3.5 flex flex-wrap items-center gap-2.5"
      @submit.prevent="handleSearch"
    >
      <div class="relative flex-1 min-w-[220px]">
        <Search class="w-4 h-4 text-slate-500 absolute left-3 top-1/2 -translate-y-1/2" />
        <input
          v-model="q"
          type="text"
          placeholder="搜索 UID（雪花 ID）、用户名或昵称..."
          class="ops-input w-full pl-9"
        />
      </div>

      <select v-model="status" class="ops-input text-xs" @change="handleSearch">
        <option value="">全部状态</option>
        <option value="0">正常账号</option>
        <option value="1">已封禁</option>
      </select>

      <select v-model="sort" class="ops-input text-xs" @change="handleSearch">
        <option value="created_at_desc">按注册时间降序</option>
        <option value="coins_desc">按蓝币余额降序</option>
        <option value="matches_desc">按总场次降序</option>
      </select>

      <label
        class="inline-flex items-center gap-2 px-3 py-1.5 rounded-md border border-border bg-obsidian text-xs text-slate-300 cursor-pointer select-none"
      >
        <input
          v-model="onlineOnly"
          type="checkbox"
          class="accent-healthy rounded"
          @change="handleSearch"
        />
        <span>仅看在线</span>
      </label>

      <button type="submit" class="ops-btn-gold text-xs">查询</button>
      <button type="button" class="ops-btn-ghost text-xs" @click="handleReset">重置</button>
    </form>

    <!-- Table Card -->
    <StateBanner v-if="loading && !items.length" mode="loading" />
    <StateBanner
      v-else-if="errorMsg && !items.length"
      mode="error"
      :title="errorMsg"
      @retry="loadPlayers"
    />
    <StateBanner
      v-else-if="!items.length"
      mode="empty"
      title="未找到匹配的冒险者"
      description="尝试清空筛选条件或调整搜索关键字"
    />

    <div v-else class="ops-card overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-xs">
          <thead class="bg-obsidian/80 text-slate-400 border-b border-border">
            <tr>
              <th class="px-4 py-2.5 text-left font-medium">冒险者 / UID</th>
              <th class="px-4 py-2.5 text-left font-medium">在线 / 状态</th>
              <th class="px-4 py-2.5 text-right font-medium">蓝币余额</th>
              <th class="px-4 py-2.5 text-left font-medium">持有角色</th>
              <th class="px-4 py-2.5 text-right font-medium">战绩（胜/总）</th>
              <th class="px-4 py-2.5 text-left font-medium">最近登录</th>
              <th class="px-4 py-2.5 text-right font-medium">操作</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-border/60">
            <tr
              v-for="p in items"
              :key="p.uid"
              class="hover:bg-panel-elevated/70 cursor-pointer transition-colors"
              @click="selectedUid = p.uid"
            >
              <td class="px-4 py-3">
                <div class="font-semibold text-slate-100">{{ p.nickname || p.username }}</div>
                <div class="text-[11px] font-mono tabular-nums text-slate-500">
                  {{ p.uid }} <span class="text-slate-600">· @{{ p.username }}</span>
                </div>
              </td>

              <td class="px-4 py-3 whitespace-nowrap">
                <div class="flex items-center gap-2">
                  <span
                    class="inline-flex items-center gap-1 text-[11px]"
                    :class="p.online ? 'text-healthy font-medium' : 'text-slate-500'"
                  >
                    <span
                      class="w-2 h-2 rounded-full"
                      :class="p.online ? 'bg-healthy' : 'bg-slate-600'"
                    />
                    {{ p.online ? '在线' : '离线' }}
                  </span>
                  <span
                    v-if="p.status === 1"
                    class="px-1.5 py-0.5 rounded text-[10px] font-semibold bg-hp/20 text-hp border border-hp/40"
                  >
                    已封禁
                  </span>
                </div>
              </td>

              <td class="px-4 py-3 text-right whitespace-nowrap">
                <div class="inline-flex items-center justify-end gap-1.5 font-mono tabular-nums text-purple-300 font-semibold">
                  <PixelSprite src="/sprites/icon_coin_blue.png" alt="蓝币" :size="15" />
                  <span>{{ formatNumber(p.coins) }}</span>
                </div>
              </td>

              <td class="px-4 py-3">
                <div class="flex items-center gap-1.5 flex-wrap">
                  <div
                    v-for="c in p.characters"
                    :key="c.character_id"
                    class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-obsidian border border-border"
                    :title="`${getCharacterMeta(c.character_id).displayName} Lv.${c.level}`"
                  >
                    <PixelSprite
                      :src="getCharacterMeta(c.character_id).sprite"
                      :alt="getCharacterMeta(c.character_id).displayName"
                      :size="16"
                    />
                    <span class="text-[10px] font-mono tabular-nums text-gold">Lv{{ c.level }}</span>
                  </div>
                  <span v-if="!p.characters?.length" class="text-slate-600">—</span>
                </div>
              </td>

              <td class="px-4 py-3 text-right font-mono tabular-nums whitespace-nowrap">
                <span class="text-healthy font-semibold">{{ p.wins }}</span>
                <span class="text-slate-500"> / {{ p.total_matches }}</span>
              </td>

              <td class="px-4 py-3 font-mono tabular-nums text-slate-400 whitespace-nowrap">
                {{ formatDateTime(p.last_login_at || p.created_at) }}
              </td>

              <td class="px-4 py-3 text-right whitespace-nowrap" @click.stop>
                <button
                  type="button"
                  class="ops-btn-ghost px-2.5 py-1 text-xs"
                  @click="selectedUid = p.uid"
                >
                  <Eye class="w-3.5 h-3.5 text-gold" />
                  档案
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <!-- Pagination -->
      <div class="px-4 py-3 border-t border-border bg-obsidian/50 flex items-center justify-between text-xs text-slate-400">
        <span class="font-mono tabular-nums">
          共 {{ formatNumber(total) }} 名玩家 · 第 {{ page }} / {{ totalPages }} 页
        </span>
        <div class="flex items-center gap-1.5">
          <button
            type="button"
            class="ops-btn-ghost px-2 py-1 text-xs"
            :disabled="page <= 1"
            @click="goPage(page - 1)"
          >
            <ChevronLeft class="w-3.5 h-3.5" />
            上一页
          </button>
          <button
            type="button"
            class="ops-btn-ghost px-2 py-1 text-xs"
            :disabled="page >= totalPages"
            @click="goPage(page + 1)"
          >
            下一页
            <ChevronRight class="w-3.5 h-3.5" />
          </button>
        </div>
      </div>
    </div>

    <!-- Player Detail Slide-over Drawer -->
    <PlayerDetailDrawer
      :uid="selectedUid"
      @close="selectedUid = null"
      @updated="loadPlayers"
    />
  </div>
</template>
