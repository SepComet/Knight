<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import {
  Ban,
  CheckCircle2,
  Coins,
  Hash,
  RefreshCw,
  ShieldOff,
  Sparkles,
  Swords,
} from 'lucide-vue-next'
import {
  adjustPlayerCoins,
  banPlayer,
  getPlayerDetail,
  setPlayerCharacter,
} from '@/api/endpoints'
import { useToastStore } from '@/stores/toast'
import type { PlayerDetailResponse } from '@/types/admin'
import {
  CHARACTER_LIST,
  COIN_SOURCE_LABELS,
  getBossName,
  getCharacterMeta,
  getWeaponMeta,
  MAX_CHARACTER_LEVEL,
} from '@/constants/gameMeta'
import {
  formatDateTime,
  formatDuration,
  formatNumber,
  isVictoryOutcome,
} from '@/utils/format'
import SlideDrawer from '@/components/common/SlideDrawer.vue'
import ConfirmReasonModal from '@/components/common/ConfirmReasonModal.vue'
import PixelSprite from '@/components/common/PixelSprite.vue'
import StateBanner from '@/components/common/StateBanner.vue'

const props = defineProps<{
  uid: string | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'updated'): void
}>()

const router = useRouter()
const toast = useToastStore()

function jumpToSeedLab(seed?: string) {
  if (!seed) return
  emit('close')
  router.push({ name: 'rooms', query: { tab: 'seed', seed: String(seed).trim() } })
}

const loading = ref(false)
const errorMsg = ref('')
const detail = ref<PlayerDetailResponse | null>(null)

// Sub-modal states
const coinModalOpen = ref(false)
const coinDelta = ref<number>(100)
const submitting = ref(false)

const charModalOpen = ref(false)
const targetCharId = ref<number>(1)
const targetCharLevel = ref<number>(1)

const banModalOpen = ref(false)
const banAction = ref<'ban' | 'unban'>('ban')
const banDurationSec = ref<number>(3600)

const banPresets = [
  { label: '1 小时', sec: 3600 },
  { label: '24 小时', sec: 86400 },
  { label: '7 天', sec: 604800 },
  { label: '永久封禁', sec: 0 },
]

async function fetchDetail(uid: string) {
  loading.value = true
  errorMsg.value = ''
  try {
    detail.value = await getPlayerDetail(uid)
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : '加载玩家档案失败'
  } finally {
    loading.value = false
  }
}

watch(
  () => props.uid,
  (uid) => {
    if (uid) {
      fetchDetail(uid)
    } else {
      detail.value = null
    }
  },
  { immediate: true },
)

const player = computed(() => detail.value?.player ?? null)
const isBanned = computed(() => (player.value?.status ?? 0) === 1)

const ownedCharMap = computed(() => {
  const map = new Map<number, number>()
  const list = detail.value?.characters ?? player.value?.characters ?? []
  for (const c of list) {
    map.set(c.character_id, c.level)
  }
  return map
})

function openCoinModal() {
  coinDelta.value = 100
  coinModalOpen.value = true
}

async function submitCoins(reason: string) {
  if (!props.uid) return
  if (!coinDelta.value || !Number.isInteger(coinDelta.value)) {
    toast.error('蓝币增减额必须为非零整数')
    return
  }
  submitting.value = true
  try {
    const res = await adjustPlayerCoins(props.uid, {
      delta: coinDelta.value,
      reason,
    })
    toast.success(`蓝币调整成功，最新余额：${formatNumber(res.balance_after)}`)
    coinModalOpen.value = false
    await fetchDetail(props.uid)
    emit('updated')
  } catch (err) {
    toast.error(err instanceof Error ? err.message : '调整蓝币失败')
  } finally {
    submitting.value = false
  }
}

function openCharModal(charId: number) {
  targetCharId.value = charId
  const cur = ownedCharMap.value.get(charId)
  targetCharLevel.value = cur ? Math.min(MAX_CHARACTER_LEVEL, cur) : 1
  charModalOpen.value = true
}

async function submitCharacter(reason: string) {
  if (!props.uid) return
  submitting.value = true
  try {
    const res = await setPlayerCharacter(props.uid, {
      character_id: targetCharId.value,
      level: targetCharLevel.value,
      reason,
    })
    toast.success(
      `${getCharacterMeta(res.character_id).displayName} 已设为 Lv.${res.level}（缓存已即时失效）`,
    )
    charModalOpen.value = false
    await fetchDetail(props.uid)
    emit('updated')
  } catch (err) {
    toast.error(err instanceof Error ? err.message : '更新角色失败')
  } finally {
    submitting.value = false
  }
}

function openBanModal(mode: 'ban' | 'unban') {
  banAction.value = mode
  banDurationSec.value = 3600
  banModalOpen.value = true
}

async function submitBan(reason: string) {
  if (!props.uid) return
  submitting.value = true
  try {
    const isBan = banAction.value === 'ban'
    const res = await banPlayer(props.uid, {
      banned: isBan,
      duration_sec: isBan ? banDurationSec.value : 0,
      reason,
    })
    if (isBan) {
      toast.warning(
        `账号已封禁${res.kicked ? '并已实时踢下线' : '（当前不在线）'}`,
      )
    } else {
      toast.success('账号已解封并恢复登录权限')
    }
    banModalOpen.value = false
    await fetchDetail(props.uid)
    emit('updated')
  } catch (err) {
    toast.error(err instanceof Error ? err.message : '封禁操作失败')
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <SlideDrawer
    :open="Boolean(uid)"
    :title="player ? `冒险者档案 · ${player.nickname || player.username}` : '冒险者档案'"
    :subtitle="uid ? `UID: ${uid}` : ''"
    width-class="max-w-3xl"
    @close="emit('close')"
  >
    <template #header-actions>
      <button
        v-if="uid"
        type="button"
        class="ops-btn-ghost px-2 py-1 text-xs"
        :disabled="loading"
        @click="fetchDetail(uid)"
      >
        <RefreshCw class="w-3.5 h-3.5" :class="loading ? 'animate-spin' : ''" />
        刷新
      </button>
    </template>

    <StateBanner v-if="loading && !detail" mode="loading" />
    <StateBanner
      v-else-if="errorMsg && !detail"
      mode="error"
      :title="errorMsg"
      @retry="uid && fetchDetail(uid)"
    />

    <div v-else-if="player" class="space-y-5">
      <!-- Profile Identity & Ban Status Banner -->
      <div class="ops-card p-4 bg-obsidian/70 flex flex-wrap items-center justify-between gap-4">
        <div class="space-y-1">
          <div class="flex items-center gap-2">
            <span
              class="w-2.5 h-2.5 rounded-full"
              :class="player.online ? 'bg-healthy' : 'bg-slate-600'"
            />
            <span class="text-base font-bold text-slate-100">{{ player.nickname || player.username }}</span>
            <span class="text-xs font-mono text-slate-500">@{{ player.username }}</span>
            <span
              v-if="isBanned"
              class="px-2 py-0.5 rounded text-[11px] font-semibold bg-hp/20 text-hp border border-hp/40"
            >
              已封禁
            </span>
            <span
              v-else
              class="px-2 py-0.5 rounded text-[11px] font-medium bg-healthy/15 text-healthy border border-healthy/30"
            >
              正常
            </span>
          </div>
          <div class="text-xs text-slate-400 font-mono tabular-nums flex flex-wrap gap-x-4 gap-y-1">
            <span>注册：{{ formatDateTime(player.created_at) }}</span>
            <span>最近登录：{{ formatDateTime(player.last_login_at) }}</span>
            <span>战绩：{{ player.wins }} 胜 / {{ player.total_matches }} 局</span>
          </div>
          <div v-if="isBanned" class="text-xs text-hp pt-1">
            封禁原因：{{ player.ban_reason || '未注明' }} ·
            解封时间：{{ player.banned_until ? formatDateTime(player.banned_until) : '永久封禁' }}
          </div>
        </div>

        <div class="flex items-center gap-2">
          <button
            v-if="!isBanned"
            type="button"
            class="ops-btn-danger text-xs"
            @click="openBanModal('ban')"
          >
            <Ban class="w-3.5 h-3.5" />
            封禁账号
          </button>
          <button
            v-else
            type="button"
            class="ops-btn bg-healthy/20 border border-healthy/50 text-healthy hover:bg-healthy/30 text-xs"
            @click="openBanModal('unban')"
          >
            <CheckCircle2 class="w-3.5 h-3.5" />
            立即解封
          </button>
        </div>
      </div>

      <!-- Blue Coins Asset Card -->
      <div class="ops-card p-4 flex flex-wrap items-center justify-between gap-4">
        <div class="flex items-center gap-3">
          <div class="w-11 h-11 rounded-lg bg-gems/15 border border-gems/40 flex items-center justify-center">
            <PixelSprite src="/sprites/icon_coin_blue.png" alt="蓝币" :size="26" />
          </div>
          <div>
            <div class="text-xs text-slate-400">局外蓝币余额（MySQL ACID）</div>
            <div class="text-2xl font-bold font-mono tabular-nums text-purple-300">
              {{ formatNumber(player.coins) }}
            </div>
          </div>
        </div>
        <button type="button" class="ops-btn-gems text-xs" @click="openCoinModal">
          <Coins class="w-3.5 h-3.5" />
          调整蓝币
        </button>
      </div>

      <!-- Character Roster Cards -->
      <div class="space-y-2.5">
        <div class="flex items-center justify-between">
          <h3 class="text-sm font-semibold text-slate-200 flex items-center gap-1.5">
            <Sparkles class="w-4 h-4 text-gold" />
            <span>角色阵容（Lv.1 ~ Lv.{{ MAX_CHARACTER_LEVEL }}）</span>
          </h3>
          <span class="text-[11px] text-slate-500">点击卡片解锁或指定等级</span>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div
            v-for="meta in CHARACTER_LIST"
            :key="meta.id"
            class="p-3 rounded-lg border transition-all flex items-center justify-between gap-3"
            :class="
              ownedCharMap.has(meta.id)
                ? 'bg-obsidian/90 border-border hover:border-gold/50'
                : 'bg-obsidian/40 border-border/50 opacity-65 hover:opacity-100'
            "
          >
            <div class="flex items-center gap-3 min-w-0">
              <div
                class="w-11 h-11 rounded-lg border flex items-center justify-center shrink-0"
                :class="ownedCharMap.has(meta.id) ? 'bg-panel border-gold/40' : 'bg-obsidian border-border grayscale'"
              >
                <PixelSprite :src="meta.sprite" :alt="meta.displayName" :size="30" />
              </div>
              <div class="min-w-0">
                <div class="flex items-center gap-2">
                  <span class="text-sm font-semibold text-slate-100">{{ meta.displayName }}</span>
                  <span
                    v-if="ownedCharMap.has(meta.id)"
                    class="px-1.5 py-0.5 rounded text-[11px] font-mono tabular-nums bg-gold/20 text-gold border border-gold/30 font-semibold"
                  >
                    Lv.{{ ownedCharMap.get(meta.id) }}
                  </span>
                  <span
                    v-else
                    class="px-1.5 py-0.5 rounded text-[11px] bg-slate-800 text-slate-500 border border-border"
                  >
                    未解锁
                  </span>
                </div>
                <div class="text-[11px] text-slate-500 truncate mt-0.5">
                  {{ meta.skillName }}
                </div>
              </div>
            </div>

            <button
              type="button"
              class="ops-btn-ghost px-2.5 py-1 text-xs shrink-0"
              @click="openCharModal(meta.id)"
            >
              {{ ownedCharMap.has(meta.id) ? '改级' : '解锁' }}
            </button>
          </div>
        </div>
      </div>

      <!-- Coin Ledger Table -->
      <div class="space-y-2">
        <h3 class="text-sm font-semibold text-slate-200">蓝币变动流水（最近 20 条）</h3>
        <StateBanner
          v-if="!detail?.ledger?.length"
          mode="empty"
          title="暂无蓝币变动记录"
          compact
        />
        <div v-else class="ops-card overflow-x-auto">
          <table class="w-full text-xs">
            <thead class="bg-obsidian/80 text-slate-400 border-b border-border">
              <tr>
                <th class="px-3 py-2 text-left font-medium">时间</th>
                <th class="px-3 py-2 text-left font-medium">来源</th>
                <th class="px-3 py-2 text-right font-medium">变动</th>
                <th class="px-3 py-2 text-right font-medium">变动后余额</th>
                <th class="px-3 py-2 text-left font-medium">备注</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border/60">
              <tr v-for="row in detail.ledger" :key="row.id" class="hover:bg-panel-elevated/60">
                <td class="px-3 py-2 font-mono tabular-nums text-slate-400 whitespace-nowrap">
                  {{ formatDateTime(row.created_at) }}
                </td>
                <td class="px-3 py-2 whitespace-nowrap">
                  <span
                    class="px-1.5 py-0.5 rounded text-[11px] border"
                    :class="COIN_SOURCE_LABELS[row.source]?.colorClass || 'text-slate-300 bg-obsidian border-border'"
                  >
                    {{ COIN_SOURCE_LABELS[row.source]?.label || row.source }}
                  </span>
                </td>
                <td
                  class="px-3 py-2 text-right font-mono tabular-nums font-semibold"
                  :class="row.delta >= 0 ? 'text-healthy' : 'text-hp'"
                >
                  {{ row.delta >= 0 ? `+${formatNumber(row.delta)}` : formatNumber(row.delta) }}
                </td>
                <td class="px-3 py-2 text-right font-mono tabular-nums text-slate-200">
                  {{ formatNumber(row.balance_after) }}
                </td>
                <td class="px-3 py-2 text-slate-400 max-w-[180px] truncate" :title="row.remark">
                  {{ row.remark || row.ref_id || '—' }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <!-- Recent Matches Table -->
      <div class="space-y-2">
        <h3 class="text-sm font-semibold text-slate-200 flex items-center gap-1.5">
          <Swords class="w-4 h-4 text-shield" />
          <span>近期战绩（最近 20 局）</span>
        </h3>
        <StateBanner
          v-if="!detail?.recent_matches?.length"
          mode="empty"
          title="该冒险者尚无对局记录"
          compact
        />
        <div v-else class="ops-card overflow-x-auto">
          <table class="w-full text-xs">
            <thead class="bg-obsidian/80 text-slate-400 border-b border-border">
              <tr>
                <th class="px-3 py-2 text-left font-medium">对局 ID / Seed</th>
                <th class="px-3 py-2 text-left font-medium">结果</th>
                <th class="px-3 py-2 text-left font-medium">配置</th>
                <th class="px-3 py-2 text-left font-medium">进度 / Boss</th>
                <th class="px-3 py-2 text-right font-medium">击杀</th>
                <th class="px-3 py-2 text-right font-medium">输出</th>
                <th class="px-3 py-2 text-center font-medium">状态</th>
                <th class="px-3 py-2 text-right font-medium">耗时</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border/60">
              <tr
                v-for="m in detail.recent_matches"
                :key="m.match_id"
                class="hover:bg-panel-elevated/60"
              >
                <td class="px-3 py-2 font-mono tabular-nums text-slate-300">
                  <div>{{ m.match_id }}</div>
                  <button
                    v-if="m.seed"
                    type="button"
                    class="inline-flex items-center gap-0.5 text-[10px] text-energy hover:text-gold underline decoration-dotted underline-offset-2 mt-0.5"
                    title="点击跳转到 Seed 实验室复现此地牢"
                    @click="jumpToSeedLab(m.seed)"
                  >
                    <Hash class="w-2.5 h-2.5" />
                    {{ m.seed }}
                  </button>
                </td>
                <td class="px-3 py-2">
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
                <td class="px-3 py-2">
                  <div class="flex items-center gap-1.5">
                    <PixelSprite
                      v-if="m.character_id"
                      :src="getCharacterMeta(m.character_id).sprite"
                      :alt="getCharacterMeta(m.character_id).displayName"
                      :size="18"
                    />
                    <PixelSprite
                      v-if="m.weapon_id"
                      :src="getWeaponMeta(m.weapon_id).sprite"
                      :alt="getWeaponMeta(m.weapon_id).displayName"
                      :size="18"
                    />
                  </div>
                </td>
                <td class="px-3 py-2 text-slate-300 font-mono tabular-nums">
                  {{ m.reached_stage || '—' }}
                  <span v-if="m.boss_id" class="text-slate-500 font-sans ml-1">
                    · {{ getBossName(m.boss_id) }}
                  </span>
                </td>
                <td class="px-3 py-2 text-right font-mono tabular-nums text-slate-200">
                  {{ m.kills ?? 0 }}
                </td>
                <td class="px-3 py-2 text-right font-mono tabular-nums text-gold">
                  {{ m.damage_dealt !== undefined ? formatNumber(m.damage_dealt) : '—' }}
                </td>
                <td class="px-3 py-2 text-center">
                  <span
                    v-if="m.alive !== undefined || m.survived !== undefined"
                    class="px-1.5 py-0.5 rounded text-[10px] border"
                    :class="
                      (m.alive ?? m.survived ?? false)
                        ? 'text-healthy bg-healthy/15 border-healthy/30'
                        : 'text-hp bg-hp/15 border-hp/30'
                    "
                  >
                    {{ (m.alive ?? m.survived ?? false) ? '存活' : '阵亡' }}
                  </span>
                  <span v-else class="text-slate-600">—</span>
                </td>
                <td class="px-3 py-2 text-right font-mono tabular-nums text-slate-400">
                  {{ formatDuration(m.duration_sec) }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <!-- Adjust Coins Modal -->
    <ConfirmReasonModal
      :open="coinModalOpen"
      title="调整玩家蓝币"
      :description="`目标玩家：${player?.nickname || player?.username} (UID ${uid})，当前余额 ${formatNumber(player?.coins ?? 0)}`"
      confirm-label="确认调整"
      :loading="submitting"
      :disabled-confirm="!coinDelta || coinDelta === 0"
      :chips="['测试发放', '补偿误扣资产', '异常资产回收', '活动奖励补发']"
      @close="coinModalOpen = false"
      @confirm="submitCoins"
    >
      <div class="space-y-2.5 p-3 rounded-lg bg-obsidian border border-border">
        <label class="block text-xs text-slate-400">增减额（正数发放，负数扣除，防扣至负值）</label>
        <input
          v-model.number="coinDelta"
          type="number"
          step="10"
          class="ops-input w-full font-mono tabular-nums text-base"
        />
        <div class="flex flex-wrap gap-1.5">
          <button
            v-for="preset in [100, 500, 1000, -100, -500]"
            :key="preset"
            type="button"
            class="px-2 py-0.5 rounded text-xs font-mono tabular-nums border border-border bg-panel hover:border-gold/60"
            :class="preset > 0 ? 'text-healthy' : 'text-hp'"
            @click="coinDelta = preset"
          >
            {{ preset > 0 ? `+${preset}` : preset }}
          </button>
        </div>
      </div>
    </ConfirmReasonModal>

    <!-- Set Character Modal -->
    <ConfirmReasonModal
      :open="charModalOpen"
      :title="`调整角色：${getCharacterMeta(targetCharId).displayName}`"
      :description="`确认后将立即写入 MySQL 并失效玩家 ${uid} 的角色等级内存缓存。`"
      confirm-label="确认写入"
      :loading="submitting"
      :chips="['测试发放', '角色养成测试', '异常数据修复']"
      @close="charModalOpen = false"
      @confirm="submitCharacter"
    >
      <div class="p-3 rounded-lg bg-obsidian border border-border flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-2.5 shrink-0">
          <PixelSprite :src="getCharacterMeta(targetCharId).sprite" :alt="getCharacterMeta(targetCharId).displayName" :size="28" />
          <span class="text-sm font-semibold text-slate-200">{{ getCharacterMeta(targetCharId).displayName }}</span>
        </div>
        <div class="flex flex-wrap items-center justify-end gap-1.5">
          <button
            v-for="lv in MAX_CHARACTER_LEVEL"
            :key="lv"
            type="button"
            class="w-9 h-8 rounded font-mono tabular-nums text-xs border transition-colors"
            :class="
              targetCharLevel === lv
                ? 'bg-gold text-obsidian border-gold font-bold'
                : 'bg-panel border-border text-slate-300 hover:border-slate-500'
            "
            @click="targetCharLevel = lv"
          >
            Lv{{ lv }}
          </button>
        </div>
      </div>
    </ConfirmReasonModal>

    <!-- Ban / Unban Modal -->
    <ConfirmReasonModal
      :open="banModalOpen"
      :title="banAction === 'ban' ? '封禁玩家账号' : '解除账号封禁'"
      :description="
        banAction === 'ban'
          ? '封禁后将立即吊销该玩家全部 HTTP Token 并强制踢出在线 KCP 会话！'
          : '解封后玩家可立即重新登录游戏。'
      "
      :confirm-label="banAction === 'ban' ? '确认封禁并踢下线' : '确认解封'"
      :danger="banAction === 'ban'"
      :loading="submitting"
      :chips="banAction === 'ban' ? ['违规行为处置', '恶意破坏对局', '测试封禁链路'] : ['误封解除', '封禁期提前释放']"
      @close="banModalOpen = false"
      @confirm="submitBan"
    >
      <div
        v-if="banAction === 'ban'"
        class="p-3 rounded-lg bg-obsidian border border-border space-y-2.5"
      >
        <div class="flex items-center gap-1.5 text-xs text-slate-400">
          <ShieldOff class="w-3.5 h-3.5 text-hp" />
          <span>封禁时长预设</span>
        </div>
        <div class="grid grid-cols-4 gap-2">
          <button
            v-for="p in banPresets"
            :key="p.label"
            type="button"
            class="px-2 py-1.5 rounded text-xs border transition-colors"
            :class="
              banDurationSec === p.sec
                ? 'bg-hp/25 border-hp text-hp font-semibold'
                : 'bg-panel border-border text-slate-300 hover:border-slate-500'
            "
            @click="banDurationSec = p.sec"
          >
            {{ p.label }}
          </button>
        </div>
      </div>
    </ConfirmReasonModal>
  </SlideDrawer>
</template>
