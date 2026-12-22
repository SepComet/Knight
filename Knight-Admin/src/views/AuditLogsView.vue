<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  FileClock,
  Gauge,
  RefreshCw,
  Search,
} from 'lucide-vue-next'
import { listAuditLogs } from '@/api/endpoints'
import type { AuditLogItem } from '@/types/admin'
import { AUDIT_ACTION_LABELS } from '@/constants/gameMeta'
import {
  computeJsonDiff,
  formatDateTime,
  formatNumber,
  prettyJson,
} from '@/utils/format'
import StateBanner from '@/components/common/StateBanner.vue'
import LoadTestPanel from '@/components/audit/LoadTestPanel.vue'

const route = useRoute()
const router = useRouter()

type AuditViewTab = 'audit' | 'loadtest'
const activeTab = ref<AuditViewTab>('audit')

const operatorFilter = ref('')
const actionFilter = ref('')
const targetTypeFilter = ref('')
const targetIdFilter = ref('')

const page = ref(1)
const pageSize = ref(20)
const loading = ref(true)
const errorMsg = ref('')
const items = ref<AuditLogItem[]>([])
const total = ref(0)

const expandedIds = ref<Set<string>>(new Set())

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)))

async function loadLogs() {
  loading.value = true
  errorMsg.value = ''
  try {
    const res = await listAuditLogs({
      operator: operatorFilter.value.trim(),
      action: actionFilter.value,
      target_type: targetTypeFilter.value,
      target_id: targetIdFilter.value.trim(),
      page: page.value,
      page_size: pageSize.value,
    })
    items.value = res.items ?? []
    total.value = res.total ?? 0
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : '加载审计日志失败'
  } finally {
    loading.value = false
  }
}

function handleSearch() {
  page.value = 1
  loadLogs()
}

function handleReset() {
  operatorFilter.value = ''
  actionFilter.value = ''
  targetTypeFilter.value = ''
  targetIdFilter.value = ''
  page.value = 1
  loadLogs()
}

function goPage(p: number) {
  if (p < 1 || p > totalPages.value) return
  page.value = p
  loadLogs()
}

function toggleExpand(id: string) {
  const next = new Set(expandedIds.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  expandedIds.value = next
}

function actionBadgeClass(action: string): string {
  if (
    action.includes('ban') ||
    action.includes('close') ||
    action.includes('delete') ||
    action.includes('clear') ||
    action.includes('stop')
  ) {
    return 'text-hp bg-hp/15 border-hp/35'
  }
  if (action.includes('config') || action.includes('netem')) {
    return 'text-gold bg-gold/15 border-gold/35'
  }
  if (action.includes('loadtest')) {
    return 'text-energy bg-energy/15 border-energy/35'
  }
  if (action.includes('coin') || action.includes('char')) {
    return 'text-purple-300 bg-gems/15 border-gems/35'
  }
  return 'text-shield bg-shield/15 border-shield/35'
}

function switchTab(tab: AuditViewTab) {
  activeTab.value = tab
  const nextQuery = tab === 'loadtest' ? { tab: 'loadtest' } : {}
  void router.replace({ name: 'audit', query: nextQuery })
}

function applyRouteQuery() {
  const qTab = typeof route.query.tab === 'string' ? route.query.tab : ''
  activeTab.value = qTab === 'loadtest' ? 'loadtest' : 'audit'
}

watch(
  () => route.query.tab,
  () => {
    applyRouteQuery()
  },
)

onMounted(() => {
  applyRouteQuery()
  void loadLogs()
})
</script>

<template>
  <div class="space-y-4">
    <!-- Header -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-bold text-slate-100 flex items-center gap-2">
          <FileClock class="w-5 h-5 text-gold" />
          <span>审计日志与并发压测</span>
        </h1>
        <p class="text-xs text-slate-400 mt-0.5">
          {{
            activeTab === 'audit'
              ? '全量记录高危写操作的变更前后 JSON 快照与操作原因；点击任意行展开字段级 Diff'
              : '挂载虚拟战斗房间至服务端 30Hz tick.Runner 进行高并发压测，实时观测 Tick P95/P99 与实体负载曲线'
          }}
        </p>
      </div>
      <button
        v-if="activeTab === 'audit'"
        type="button"
        class="ops-btn-ghost text-xs"
        :disabled="loading"
        @click="loadLogs"
      >
        <RefreshCw class="w-3.5 h-3.5" :class="loading ? 'animate-spin' : ''" />
        刷新
      </button>
    </div>

    <!-- Top Dual Tabs (§5.7) -->
    <div class="flex flex-wrap items-center gap-2 border-b border-border pb-2">
      <button
        type="button"
        class="px-3.5 py-2 rounded-lg text-xs font-medium flex items-center gap-2 border transition-colors"
        :class="
          activeTab === 'audit'
            ? 'bg-gold/15 border-gold/50 text-gold'
            : 'bg-panel border-border text-slate-400 hover:text-slate-200'
        "
        @click="switchTab('audit')"
      >
        <FileClock class="w-3.5 h-3.5" />
        <span>运营审计日志</span>
        <span class="px-1.5 py-0.5 rounded bg-obsidian font-mono tabular-nums text-[11px]">
          {{ total }}
        </span>
      </button>

      <button
        type="button"
        class="px-3.5 py-2 rounded-lg text-xs font-medium flex items-center gap-2 border transition-colors"
        :class="
          activeTab === 'loadtest'
            ? 'bg-energy/15 border-energy/50 text-energy'
            : 'bg-panel border-border text-slate-400 hover:text-slate-200'
        "
        @click="switchTab('loadtest')"
      >
        <Gauge class="w-3.5 h-3.5" />
        <span>虚拟房间并发压测</span>
      </button>
    </div>

    <!-- TAB 1: Audit Logs -->
    <div v-if="activeTab === 'audit'" class="space-y-4">
      <!-- Filters -->
      <form
        class="ops-card p-3.5 flex flex-wrap items-center gap-2.5"
        @submit.prevent="handleSearch"
      >
        <div class="relative w-40">
          <Search class="w-3.5 h-3.5 text-slate-500 absolute left-3 top-1/2 -translate-y-1/2" />
          <input
            v-model="operatorFilter"
            type="text"
            placeholder="操作员 (如 admin)"
            class="ops-input w-full pl-8 text-xs"
          />
        </div>

        <select v-model="actionFilter" class="ops-input text-xs" @change="handleSearch">
          <option value="">全部动作</option>
          <option value="adjust_coins">adjust_coins · 调整蓝币</option>
          <option value="set_character">set_character · 角色改级</option>
          <option value="ban_user">ban_user · 封禁/解封</option>
          <option value="force_close_room">force_close_room · 强关房间</option>
          <option value="netem_set">netem_set · 弱网注入</option>
          <option value="clear_netem_metrics">clear_netem_metrics · 清空遥测样本</option>
          <option value="loadtest_start">loadtest_start · 启动并发压测</option>
          <option value="loadtest_stop">loadtest_stop · 停止并发压测</option>
          <option value="update_config">update_config · 参数热更</option>
          <option value="delete_config">delete_config · 还原默认</option>
        </select>

        <select v-model="targetTypeFilter" class="ops-input text-xs" @change="handleSearch">
          <option value="">全部目标类型</option>
          <option value="user">user (玩家)</option>
          <option value="room">room (房间)</option>
          <option value="netem">netem (弱网)</option>
          <option value="loadtest">loadtest (并发压测)</option>
          <option value="config">config (配置)</option>
        </select>

        <input
          v-model="targetIdFilter"
          type="text"
          placeholder="目标 ID (UID / RoomID / global)..."
          class="ops-input flex-1 min-w-[180px] text-xs font-mono"
        />

        <button type="submit" class="ops-btn-gold text-xs">筛选</button>
        <button type="button" class="ops-btn-ghost text-xs" @click="handleReset">重置</button>
      </form>

      <!-- Table -->
      <StateBanner v-if="loading && !items.length" mode="loading" />
      <StateBanner
        v-else-if="errorMsg && !items.length"
        mode="error"
        :title="errorMsg"
        @retry="loadLogs"
      />
      <StateBanner
        v-else-if="!items.length"
        mode="empty"
        title="暂无匹配的审计日志"
        description="执行任意写操作（调整蓝币、封禁、弱网、热更、并发压测）后将自动记录在此"
      />

      <div v-else class="ops-card overflow-hidden">
        <div class="overflow-x-auto">
          <table class="w-full text-xs">
            <thead class="bg-obsidian/80 text-slate-400 border-b border-border">
              <tr>
                <th class="w-8 px-3 py-2.5" />
                <th class="px-3 py-2.5 text-left font-medium">时间 / ID</th>
                <th class="px-3 py-2.5 text-left font-medium">操作员</th>
                <th class="px-3 py-2.5 text-left font-medium">动作</th>
                <th class="px-3 py-2.5 text-left font-medium">目标</th>
                <th class="px-3 py-2.5 text-left font-medium">原因</th>
                <th class="px-3 py-2.5 text-left font-medium">来源 IP</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border/60">
              <template v-for="row in items" :key="row.id">
                <tr
                  class="hover:bg-panel-elevated/70 cursor-pointer transition-colors"
                  @click="toggleExpand(row.id)"
                >
                  <td class="px-3 py-2.5 text-slate-500">
                    <ChevronDown
                      class="w-4 h-4 transition-transform"
                      :class="expandedIds.has(row.id) ? 'rotate-0 text-gold' : '-rotate-90'"
                    />
                  </td>
                  <td class="px-3 py-2.5 font-mono tabular-nums whitespace-nowrap">
                    <div class="text-slate-200">{{ formatDateTime(row.created_at) }}</div>
                    <div class="text-[10px] text-slate-500">#{{ row.id }}</div>
                  </td>
                  <td class="px-3 py-2.5 font-mono text-energy whitespace-nowrap">
                    {{ row.operator }}
                  </td>
                  <td class="px-3 py-2.5 whitespace-nowrap">
                    <span
                      class="px-2 py-0.5 rounded text-[11px] font-mono border"
                      :class="actionBadgeClass(row.action)"
                    >
                      {{ AUDIT_ACTION_LABELS[row.action] || row.action }}
                    </span>
                  </td>
                  <td class="px-3 py-2.5 font-mono tabular-nums whitespace-nowrap">
                    <span class="text-slate-500">{{ row.target_type }}:</span>
                    <span class="text-slate-200 ml-1">{{ row.target_id }}</span>
                  </td>
                  <td class="px-3 py-2.5 text-slate-300 max-w-[260px] truncate" :title="row.reason">
                    {{ row.reason || '—' }}
                  </td>
                  <td class="px-3 py-2.5 font-mono tabular-nums text-slate-500 whitespace-nowrap">
                    {{ row.remote_ip || '—' }}
                  </td>
                </tr>

                <!-- Expandable Diff Row -->
                <tr v-if="expandedIds.has(row.id)" class="bg-obsidian/90">
                  <td colspan="7" class="px-5 py-4 border-t border-border/70">
                    <div class="space-y-3">
                      <!-- Field-level Diff Table -->
                      <div v-if="computeJsonDiff(row.before_json, row.after_json).length">
                        <div class="text-[11px] font-semibold text-slate-400 mb-1.5">
                          字段级变更对比（before_json → after_json）
                        </div>
                        <div class="rounded-lg border border-border overflow-hidden">
                          <table class="w-full text-xs font-mono">
                            <thead class="bg-panel text-slate-500 border-b border-border">
                              <tr>
                                <th class="px-3 py-1.5 text-left w-1/4">字段</th>
                                <th class="px-3 py-1.5 text-left w-3/8">变更前 (Before)</th>
                                <th class="px-3 py-1.5 text-left w-3/8">变更后 (After)</th>
                              </tr>
                            </thead>
                            <tbody class="divide-y divide-border/50">
                              <tr
                                v-for="diff in computeJsonDiff(row.before_json, row.after_json)"
                                :key="diff.key"
                                :class="diff.changed ? 'bg-gold/5' : ''"
                              >
                                <td class="px-3 py-1.5 text-slate-300 font-semibold">
                                  {{ diff.key }}
                                </td>
                                <td
                                  class="px-3 py-1.5 break-all"
                                  :class="diff.changed ? 'text-hp' : 'text-slate-500'"
                                >
                                  {{ diff.before }}
                                </td>
                                <td
                                  class="px-3 py-1.5 break-all"
                                  :class="diff.changed ? 'text-healthy font-semibold' : 'text-slate-500'"
                                >
                                  {{ diff.after }}
                                </td>
                              </tr>
                            </tbody>
                          </table>
                        </div>
                      </div>

                      <!-- Raw JSON Side-by-Side -->
                      <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
                        <div class="rounded-lg border border-border bg-panel p-3">
                          <div class="text-[10px] font-mono uppercase text-slate-500 mb-1">
                            before_json
                          </div>
                          <pre class="text-[11px] font-mono text-slate-300 overflow-x-auto whitespace-pre-wrap break-all">{{ prettyJson(row.before_json) }}</pre>
                        </div>
                        <div class="rounded-lg border border-border bg-panel p-3">
                          <div class="text-[10px] font-mono uppercase text-slate-500 mb-1">
                            after_json
                          </div>
                          <pre class="text-[11px] font-mono text-healthy overflow-x-auto whitespace-pre-wrap break-all">{{ prettyJson(row.after_json) }}</pre>
                        </div>
                      </div>
                    </div>
                  </td>
                </tr>
              </template>
            </tbody>
          </table>
        </div>

        <!-- Pagination -->
        <div class="px-4 py-3 border-t border-border bg-obsidian/50 flex items-center justify-between text-xs text-slate-400">
          <span class="font-mono tabular-nums">
            共 {{ formatNumber(total) }} 条审计记录 · 第 {{ page }} / {{ totalPages }} 页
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
    </div>

    <!-- TAB 2: Virtual Room Concurrent Load Test Studio -->
    <LoadTestPanel v-else />
  </div>
</template>
