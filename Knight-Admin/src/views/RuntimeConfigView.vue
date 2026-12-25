<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import {
  ArrowRight,
  BookOpen,
  Coins,
  Crosshair,
  Layers,
  Lock,
  Package,
  RefreshCw,
  RotateCcw,
  Save,
  Search,
  Shield,
  Skull,
  Sliders,
  Users,
} from 'lucide-vue-next'
import {
  getRuntimeConfig,
  resetRuntimeGlobalConfig,
  updateRuntimeGlobalConfig,
} from '@/api/endpoints'
import { useAuthStore } from '@/stores/auth'
import { useToastStore } from '@/stores/toast'
import type {
  AdminConfigResponse,
  CharacterConfigItem,
  ConfigPatchValue,
  EnemyConfigItem,
  ItemConfigItem,
  WeaponConfigItem,
} from '@/types/admin'
import {
  ENEMY_LIST,
  WEAPON_LIST,
  formatElementMask,
  getCharacterMeta,
  getEnemyMeta,
  getItemSprite,
  getWeaponMeta,
} from '@/constants/gameMeta'
import PixelSprite from '@/components/common/PixelSprite.vue'
import StateBanner from '@/components/common/StateBanner.vue'
import ConfirmReasonModal from '@/components/common/ConfirmReasonModal.vue'

const auth = useAuthStore()
const toast = useToastStore()

type DomainTab = 'runtime' | 'character' | 'weapon' | 'enemy' | 'item'
const activeTab = ref<DomainTab>('runtime')

const loading = ref(true)
const errorMsg = ref('')
const data = ref<AdminConfigResponse | null>(null)
const submitting = ref(false)

type WeaponCategoryFilter = 'all' | 'ranged' | 'melee'
const weaponFilter = ref<WeaponCategoryFilter>('all')
type EnemyCategoryFilter = 'all' | 'normal' | 'boss'
const enemyFilter = ref<EnemyCategoryFilter>('all')
const searchKeyword = ref('')

interface FieldSpec {
  key: string
  label: string
  kind?: 'number' | 'boolean' | 'percent' | 'element'
  integer?: boolean
  unit?: string
  visibility?: 'all' | 'ranged' | 'melee'
}

const CHARACTER_FIELDS: FieldSpec[] = [
  { key: 'base_hp', label: '基础生命', integer: true },
  { key: 'base_shield', label: '基础护盾', integer: true },
  { key: 'base_energy', label: '基础能量', integer: true },
  { key: 'speed', label: '移动速度' },
  { key: 'unlock_cost', label: '解锁蓝币', integer: true },
  { key: 'shield_regen_delay', label: '回盾延迟', unit: 's' },
  { key: 'shield_regen_amount', label: '回盾量', integer: true },
  { key: 'base_crit', label: '基础暴击', kind: 'percent' },
]

const WEAPON_FIELDS: FieldSpec[] = [
  // Shared core stats
  { key: 'damage', label: '单发伤害', integer: true, visibility: 'all' },
  { key: 'cooldown_sec', label: '攻击冷却', unit: 's', visibility: 'all' },
  { key: 'range', label: '射程/范围', visibility: 'all' },
  { key: 'energy_cost', label: '能量消耗', integer: true, visibility: 'all' },
  { key: 'shop_price', label: '商店售价', integer: true, visibility: 'all' },
  { key: 'crit_rate', label: '暴击率', kind: 'percent', visibility: 'all' },
  { key: 'charge_max_sec', label: '最大蓄力', unit: 's', visibility: 'all' },
  { key: 'element_type', label: '元素异常', kind: 'element', integer: true, visibility: 'all' },
  { key: 'special_value', label: '特性参数', visibility: 'all' },
  // Ranged stats
  { key: 'projectile_speed', label: '弹道速度', visibility: 'ranged' },
  { key: 'pellet_count', label: '弹丸数', integer: true, visibility: 'ranged' },
  { key: 'spread_deg', label: '散射角', unit: '°', visibility: 'ranged' },
  { key: 'inaccuracy_deg', label: '散布角', unit: '°', visibility: 'ranged' },
  { key: 'pierce_count', label: '穿透数', integer: true, visibility: 'ranged' },
  { key: 'splash_radius', label: '溅射半径', visibility: 'ranged' },
  { key: 'bounce_count', label: '反弹次数', integer: true, visibility: 'ranged' },
  { key: 'homing_turn_rate_deg', label: '追踪转向', unit: '°/s', visibility: 'ranged' },
  // Melee stats
  { key: 'melee_arc_deg', label: '挥砍弧度', unit: '°', visibility: 'melee' },
  { key: 'melee_half_width', label: '突刺半宽', visibility: 'melee' },
  { key: 'lunge_distance', label: '前冲距离', visibility: 'melee' },
  { key: 'knockback_force', label: '击退力度', visibility: 'melee' },
  { key: 'chain_radius', label: '闪电链半径', visibility: 'melee' },
  { key: 'can_destroy_bullets', label: '劈散弹幕', kind: 'boolean', visibility: 'melee' },
]

const ENEMY_FIELDS: FieldSpec[] = [
  { key: 'max_hp', label: '最大生命', integer: true },
  { key: 'speed', label: '移动速度' },
  { key: 'damage', label: '攻击伤害', integer: true },
  { key: 'attack_range', label: '攻击范围' },
  { key: 'attack_cooldown', label: '攻击冷却', unit: 's' },
]

const ITEM_FIELDS: FieldSpec[] = [
  { key: 'effect_value', label: '主效果值', integer: true },
  { key: 'secondary_effect_value', label: '副效果值', integer: true },
  { key: 'shop_price', label: '商店售价', integer: true },
]

const FIRE_MODE_LABELS: Record<number, string> = {
  0: '单发',
  1: '散射',
  2: '连发',
  3: '爆炸',
  4: '反弹',
  5: '挥砍',
  6: '突刺',
  7: '蓄力',
  8: '光束',
  9: '喷射',
  10: '回旋',
  11: '地雷',
  12: '震地重锤',
  13: '医疗',
  14: '引力牵引',
  15: '信号标记',
}

function isMeleeWeapon(wpn?: WeaponConfigItem | Record<string, unknown>): boolean {
  if (!wpn) return false
  return Number((wpn as Record<string, unknown>).category ?? 0) === 1
}

function getFireModeLabel(mode?: number): string {
  if (mode === undefined || mode === null) return ''
  return FIRE_MODE_LABELS[mode] ?? `模式${mode}`
}

function visibleWeaponFields(wpn: WeaponConfigItem): FieldSpec[] {
  const melee = isMeleeWeapon(wpn)
  return WEAPON_FIELDS.filter(
    (f) => !f.visibility || f.visibility === 'all' || (melee ? f.visibility === 'melee' : f.visibility === 'ranged'),
  )
}

function formatPct(rate?: number): string {
  if (typeof rate !== 'number' || !Number.isFinite(rate)) return '0%'
  return `${Math.round(rate * 100)}%`
}

function normalizeList<T extends { id: number }>(
  input?: T[] | Record<string, T> | null,
): T[] {
  if (!input) return []
  const arr = Array.isArray(input) ? input : Object.values(input)
  return [...arr].sort((a, b) => a.id - b.id)
}

function readNumericField(obj: Record<string, unknown> | undefined, field: string): number {
  if (!obj) return 0
  if (field === 'pellet_count') {
    const raw = obj.pellet_count ?? obj.pellets ?? 0
    return Number(raw) || 0
  }
  const raw = obj[field]
  return typeof raw === 'number' && Number.isFinite(raw) ? raw : Number(raw ?? 0) || 0
}

function readBooleanField(obj: Record<string, unknown> | undefined, field: string): boolean {
  if (!obj) return false
  return Boolean(obj[field])
}

function readFieldValue(obj: Record<string, unknown> | undefined, spec: FieldSpec): ConfigPatchValue {
  if (spec.kind === 'boolean') return readBooleanField(obj, spec.key)
  return readNumericField(obj, spec.key)
}

function approxEqual(a: number, b: number): boolean {
  return Math.abs(a - b) < 1e-5
}

function formatVal(v: ConfigPatchValue, spec?: FieldSpec): string {
  if (spec?.kind === 'boolean' || typeof v === 'boolean') return v ? '支持' : '不支持'
  if (!Number.isFinite(v)) return '—'
  if (spec?.kind === 'element') return formatElementMask(v)
  if (spec?.kind === 'percent') return `${Math.round(v * 100)}%`
  const formatted = spec?.integer || Number.isInteger(v) ? String(v) : Number(v.toFixed(3)).toString()
  return spec?.unit ? `${formatted} ${spec.unit}` : formatted
}

function matchesSearch(keyword: string, ...fields: Array<string | number | undefined>): boolean {
  const q = keyword.trim().toLowerCase()
  if (!q) return true
  return fields.some((f) => f !== undefined && String(f).toLowerCase().includes(q))
}

// ===== Read-Only Luban Baseline Arrays =====
const characters = computed(() => normalizeList<CharacterConfigItem>(data.value?.base?.characters))
const weapons = computed(() => normalizeList<WeaponConfigItem>(data.value?.base?.weapons))
const effectiveWeaponMap = computed(() => {
  const map = new Map<number, WeaponConfigItem>()
  for (const w of normalizeList<WeaponConfigItem>(data.value?.effective?.weapons)) {
    map.set(w.id, w)
  }
  return map
})
const enemies = computed(() => normalizeList<EnemyConfigItem>(data.value?.base?.enemies))
const items = computed(() => normalizeList<ItemConfigItem>(data.value?.base?.items))

function getWeaponEffective(wpn: WeaponConfigItem): WeaponConfigItem {
  return effectiveWeaponMap.value.get(wpn.id) ?? wpn
}

function getWeaponOverride(wpnId: number): Record<string, ConfigPatchValue | undefined> | undefined {
  return data.value?.overrides?.weapon?.[String(wpnId)] ?? undefined
}

function isWeaponOverridden(wpnId: number): boolean {
  const ov = getWeaponOverride(wpnId)
  return Boolean(ov && Object.keys(ov).length > 0)
}

function isWeaponFieldOverridden(wpn: WeaponConfigItem, spec: FieldSpec): boolean {
  const ov = getWeaponOverride(wpn.id)
  if (ov && Object.prototype.hasOwnProperty.call(ov, spec.key)) return true
  const eff = getWeaponEffective(wpn)
  const baseVal = readFieldValue(wpn as unknown as Record<string, unknown>, spec)
  const effVal = readFieldValue(eff as unknown as Record<string, unknown>, spec)
  if (typeof baseVal === 'boolean' || typeof effVal === 'boolean') {
    return baseVal !== effVal
  }
  return !approxEqual(baseVal, effVal)
}

const rangedWeaponCount = computed(() => weapons.value.filter((w) => !isMeleeWeapon(w)).length)
const meleeWeaponCount = computed(() => weapons.value.filter((w) => isMeleeWeapon(w)).length)

const filteredCharacters = computed(() =>
  characters.value.filter((c) => {
    const meta = getCharacterMeta(c.id)
    return matchesSearch(searchKeyword.value, c.id, c.name, c.display_name, meta.displayName, c.skill_name, c.passive_name)
  }),
)

const filteredWeapons = computed(() => {
  const byCat =
    weaponFilter.value === 'ranged'
      ? weapons.value.filter((w) => !isMeleeWeapon(w))
      : weaponFilter.value === 'melee'
        ? weapons.value.filter((w) => isMeleeWeapon(w))
        : weapons.value
  return byCat.filter((w) => {
    const meta = getWeaponMeta(w.id)
    const eff = getWeaponEffective(w)
    return matchesSearch(
      searchKeyword.value,
      w.id,
      w.name,
      w.display_name,
      meta.displayName,
      w.description,
      getFireModeLabel(w.fire_mode),
      formatElementMask(eff.element_type),
    )
  })
})

const normalEnemyCount = computed(() => enemies.value.filter((e) => !(e.is_boss || e.id >= 100)).length)
const bossEnemyCount = computed(() => enemies.value.filter((e) => Boolean(e.is_boss || e.id >= 100)).length)

const filteredEnemies = computed(() => {
  const byCat =
    enemyFilter.value === 'normal'
      ? enemies.value.filter((e) => !(e.is_boss || e.id >= 100))
      : enemyFilter.value === 'boss'
        ? enemies.value.filter((e) => Boolean(e.is_boss || e.id >= 100))
        : enemies.value
  return byCat.filter((e) => {
    const meta = getEnemyMeta(e.id)
    return matchesSearch(
      searchKeyword.value,
      e.id,
      e.name,
      e.display_name,
      meta.displayName,
      meta.codeName,
      e.is_boss || e.id >= 100 ? 'boss' : '小怪',
    )
  })
})

const filteredItems = computed(() =>
  items.value.filter((it) => matchesSearch(searchKeyword.value, it.id, it.name, it.display_name)),
)

// ===== Runtime Global State (Operational Switches Only) =====
const runtimeForm = reactive({
  min_players: 2,
  coin_multiplier: 1.0,
})

const baseMinPlayers = computed(() => data.value?.base?.runtime?.min_players ?? 2)
const baseCoinMultiplier = computed(() => data.value?.base?.runtime?.coin_multiplier ?? 1.0)
const effMinPlayers = computed(() => data.value?.effective?.runtime?.min_players ?? 2)
const effCoinMultiplier = computed(() => data.value?.effective?.runtime?.coin_multiplier ?? 1.0)

const isMinPlayersOverridden = computed(() => effMinPlayers.value !== baseMinPlayers.value)
const isCoinMultOverridden = computed(() => !approxEqual(effCoinMultiplier.value, baseCoinMultiplier.value))
const isRuntimeOverridden = computed(() => isMinPlayersOverridden.value || isCoinMultOverridden.value)

const runtimeHasChanges = computed(() => {
  if (!data.value) return false
  return (
    runtimeForm.min_players !== effMinPlayers.value ||
    !approxEqual(runtimeForm.coin_multiplier, effCoinMultiplier.value)
  )
})

const runtimeValidationError = computed(() => {
  if (!Number.isInteger(runtimeForm.min_players) || runtimeForm.min_players < 1 || runtimeForm.min_players > 4) {
    return 'min_players 必须为 1 ~ 4 之间的整数'
  }
  if (
    typeof runtimeForm.coin_multiplier !== 'number' ||
    !Number.isFinite(runtimeForm.coin_multiplier) ||
    runtimeForm.coin_multiplier < 0.1 ||
    runtimeForm.coin_multiplier > 10.0
  ) {
    return 'coin_multiplier 必须在 0.1 ~ 10.0 之间'
  }
  return ''
})

function syncRuntimeForm(res: AdminConfigResponse) {
  runtimeForm.min_players = res.effective.runtime.min_players
  runtimeForm.coin_multiplier = res.effective.runtime.coin_multiplier
}

// ===== Load Config =====
async function loadConfig() {
  loading.value = true
  errorMsg.value = ''
  try {
    const res = await getRuntimeConfig()
    data.value = res
    syncRuntimeForm(res)
    if (auth.me) {
      auth.me.config_version = res.config_version
    }
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : '加载配置表失败'
  } finally {
    loading.value = false
  }
}

// ===== Confirm Modal (Runtime Global Only) =====
interface PendingRuntimeModal {
  kind: 'put' | 'delete'
  patch?: { min_players?: number; coin_multiplier?: number }
  title: string
  description: string
  confirmLabel: string
  danger: boolean
  chips: string[]
  diffLines?: string[]
}

const modalState = ref<PendingRuntimeModal | null>(null)

function openSaveRuntimeModal() {
  if (runtimeValidationError.value) {
    toast.error(runtimeValidationError.value)
    return
  }
  const patch: { min_players?: number; coin_multiplier?: number } = {}
  const diffLines: string[] = []
  if (runtimeForm.min_players !== effMinPlayers.value) {
    patch.min_players = runtimeForm.min_players
    diffLines.push(`min_players: ${effMinPlayers.value} → ${runtimeForm.min_players}`)
  }
  if (!approxEqual(runtimeForm.coin_multiplier, effCoinMultiplier.value)) {
    const val = Number(runtimeForm.coin_multiplier.toFixed(2))
    patch.coin_multiplier = val
    diffLines.push(`coin_multiplier: ${effCoinMultiplier.value}x → ${val}x`)
  }
  if (Object.keys(patch).length === 0) return

  modalState.value = {
    kind: 'put',
    patch,
    title: '保存并生效全局运行参数',
    description: '更新将持久化写入服务端运行参数配置并立即生效，不影响 Git/Luban 静态数值配表。',
    confirmLabel: '确认更新',
    danger: false,
    chips: ['活动双倍蓝币开启', '单人测试开局', '恢复常规开局人数'],
    diffLines,
  }
}

function openResetRuntimeModal() {
  modalState.value = {
    kind: 'delete',
    title: '还原全局运行参数为服务默认值',
    description: `将删除 runtime/global 运行期覆盖，恢复 min_players=${baseMinPlayers.value} 与 coin_multiplier=${baseCoinMultiplier.value}x。`,
    confirmLabel: '确认还原默认',
    danger: true,
    chips: ['活动结束还原', '测试还原默认'],
  }
}

async function handleConfirmModal(reason: string) {
  if (!modalState.value) return
  const m = modalState.value
  submitting.value = true
  try {
    const res =
      m.kind === 'put'
        ? await updateRuntimeGlobalConfig({ patch: m.patch!, reason })
        : await resetRuntimeGlobalConfig(reason)

    toast.success(
      m.kind === 'put'
        ? `全局运行参数已更新（Config v${res.config_version}）`
        : `已还原全局运行参数默认值（Config v${res.config_version}）`,
    )

    modalState.value = null
    if (res?.base && res?.effective) {
      data.value = res as AdminConfigResponse
      syncRuntimeForm(data.value)
      if (auth.me) auth.me.config_version = res.config_version
    } else {
      await loadConfig()
    }
  } catch (err) {
    toast.error(err instanceof Error ? err.message : '运行参数更新失败')
  } finally {
    submitting.value = false
  }
}

onMounted(loadConfig)
</script>

<template>
  <div class="space-y-4">
    <!-- Header & Top Action Toolbar -->
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h1 class="text-xl font-bold text-slate-100 flex items-center gap-2">
          <BookOpen class="w-5 h-5 text-gold" />
          <span>数值配表与运行参数（Config Viewer & Runtime）</span>
        </h1>
        <p class="text-xs text-slate-400 mt-0.5">
          4 张 Luban 游戏数值配表（角色 / 武器 / 怪物 / 道具）受单一数据源（SSOT）保护，后台仅供只读查阅；仅「全局运行参数」支持在线运维调节
        </p>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <div
          v-if="data"
          class="px-3 py-1.5 rounded-md bg-panel border border-border text-xs font-mono tabular-nums flex items-center gap-2"
        >
          <Layers class="w-3.5 h-3.5 text-gems" />
          <span class="text-slate-400">Config</span>
          <span class="text-gems font-bold">v{{ data.config_version }}</span>
        </div>

        <span
          v-if="data && isRuntimeOverridden"
          class="px-2.5 py-1.5 rounded-md text-xs font-mono font-semibold bg-gold/20 text-gold border border-gold/50"
        >
          运行参数已热调
        </span>
        <span
          v-else-if="data"
          class="px-2.5 py-1.5 rounded-md text-xs font-mono bg-healthy/15 text-healthy border border-healthy/30"
        >
          LUBAN SSOT · 默认基线
        </span>

        <button type="button" class="ops-btn-ghost text-xs" :disabled="loading" @click="loadConfig">
          <RefreshCw class="w-3.5 h-3.5" :class="loading ? 'animate-spin' : ''" />
          刷新
        </button>
      </div>
    </div>

    <!-- 5 Domain Tabs -->
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border pb-2.5">
      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          class="px-3.5 py-2 rounded-lg text-xs font-medium flex items-center gap-2 border transition-colors"
          :class="
            activeTab === 'runtime'
              ? 'bg-gold/15 border-gold/50 text-gold'
              : 'bg-panel border-border text-slate-400 hover:text-slate-200'
          "
          @click="activeTab = 'runtime'"
        >
          <Sliders class="w-3.5 h-3.5" />
          <span>全局运行参数</span>
          <span
            v-if="isRuntimeOverridden"
            class="px-1.5 py-0.5 rounded bg-gold/25 text-gold font-mono text-[10px] font-bold"
          >
            已热调
          </span>
        </button>

        <button
          type="button"
          class="px-3.5 py-2 rounded-lg text-xs font-medium flex items-center gap-2 border transition-colors"
          :class="
            activeTab === 'character'
              ? 'bg-shield/15 border-shield/50 text-shield'
              : 'bg-panel border-border text-slate-400 hover:text-slate-200'
          "
          @click="activeTab = 'character'"
        >
          <Shield class="w-3.5 h-3.5" />
          <span>角色三围 ({{ characters.length || 6 }})</span>
          <Lock class="w-3 h-3 opacity-60" />
        </button>

        <button
          type="button"
          class="px-3.5 py-2 rounded-lg text-xs font-medium flex items-center gap-2 border transition-colors"
          :class="
            activeTab === 'weapon'
              ? 'bg-energy/15 border-energy/50 text-energy'
              : 'bg-panel border-border text-slate-400 hover:text-slate-200'
          "
          @click="activeTab = 'weapon'"
        >
          <Crosshair class="w-3.5 h-3.5" />
          <span>武器库 ({{ weapons.length || WEAPON_LIST.length }})</span>
          <Lock class="w-3 h-3 opacity-60" />
        </button>

        <button
          type="button"
          class="px-3.5 py-2 rounded-lg text-xs font-medium flex items-center gap-2 border transition-colors"
          :class="
            activeTab === 'enemy'
              ? 'bg-hp/15 border-hp/50 text-hp'
              : 'bg-panel border-border text-slate-400 hover:text-slate-200'
          "
          @click="activeTab = 'enemy'"
        >
          <Skull class="w-3.5 h-3.5" />
          <span>怪物与 Boss ({{ enemies.length || ENEMY_LIST.length }})</span>
          <Lock class="w-3 h-3 opacity-60" />
        </button>

        <button
          type="button"
          class="px-3.5 py-2 rounded-lg text-xs font-medium flex items-center gap-2 border transition-colors"
          :class="
            activeTab === 'item'
              ? 'bg-gems/15 border-gems/50 text-purple-300'
              : 'bg-panel border-border text-slate-400 hover:text-slate-200'
          "
          @click="activeTab = 'item'"
        >
          <Package class="w-3.5 h-3.5" />
          <span>道具与商店 ({{ items.length }})</span>
          <Lock class="w-3 h-3 opacity-60" />
        </button>
      </div>

      <div v-if="activeTab !== 'runtime'" class="relative">
        <Search class="w-3.5 h-3.5 text-slate-500 absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
        <input
          v-model="searchKeyword"
          type="text"
          placeholder="搜索 ID / 名称..."
          class="ops-input pl-8 pr-3 py-1.5 w-52 text-xs"
        />
      </div>
    </div>

    <!-- Read-Only SSOT Notice for Luban Tables -->
    <div
      v-if="data && activeTab !== 'runtime'"
      class="px-3.5 py-2.5 rounded-lg bg-panel border border-border flex flex-wrap items-center justify-between gap-2 text-xs"
    >
      <div class="flex items-center gap-2 text-slate-300">
        <Lock class="w-3.5 h-3.5 text-shield shrink-0" />
        <span>
          <strong class="text-slate-100">只读数值视图（Luban SSOT）</strong>：以下数据直接读取自服务端当前加载的 Luban 配表，后台禁止写入以防止与开发环境 Excel 产生双源漂移。如需修改，请编辑 Git 仓库中的 Luban Excel 并重新导表发布。
        </span>
      </div>
    </div>

    <StateBanner v-if="loading && !data" mode="loading" />
    <StateBanner v-else-if="errorMsg && !data" mode="error" :title="errorMsg" @retry="loadConfig" />

    <!-- ==================== TAB 1: RUNTIME GLOBAL (EDITABLE) ==================== -->
    <div v-else-if="data && activeTab === 'runtime'" class="space-y-4">
      <div class="ops-card p-4 flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-3 text-xs">
          <span class="px-2 py-0.5 rounded bg-obsidian border border-border font-mono text-energy">
            scope: runtime / key: global
          </span>
          <span
            v-if="isRuntimeOverridden"
            class="px-2 py-0.5 rounded text-[11px] font-mono font-semibold bg-gold/20 text-gold border border-gold/50"
          >
            OVERRIDDEN
          </span>
          <span
            v-else
            class="px-2 py-0.5 rounded text-[11px] font-mono bg-healthy/15 text-healthy border border-healthy/30"
          >
            SERVER DEFAULT
          </span>
          <span class="text-slate-500">纯服务端运维开关（不属于 Luban Excel 配表）</span>
        </div>

        <button
          type="button"
          class="ops-btn-danger text-xs"
          :disabled="!isRuntimeOverridden"
          @click="openResetRuntimeModal"
        >
          <RotateCcw class="w-3.5 h-3.5" />
          还原默认
        </button>
      </div>

      <div class="grid grid-cols-1 lg:grid-cols-2 gap-4">
        <!-- min_players -->
        <div
          class="ops-card p-5 space-y-4 transition-colors"
          :class="isMinPlayersOverridden ? 'border-gold/55' : ''"
        >
          <div class="flex items-start justify-between gap-3">
            <div class="flex items-center gap-2.5">
              <div class="w-9 h-9 rounded-lg bg-shield/15 border border-shield/40 flex items-center justify-center">
                <Users class="w-4 h-4 text-shield" />
              </div>
              <div>
                <div class="flex items-center gap-2">
                  <h2 class="text-sm font-bold text-slate-100">开局最小人数</h2>
                  <code class="text-[11px] text-slate-400 font-mono">min_players</code>
                </div>
                <p class="text-[11px] text-slate-500 mt-0.5">
                  控制大厅房开局所需的最低人数（合法范围：1 ~ 4）
                </p>
              </div>
            </div>

            <span
              v-if="isMinPlayersOverridden"
              class="px-2 py-0.5 rounded text-[10px] font-mono font-bold bg-gold/20 text-gold border border-gold/50 shrink-0"
            >
              OVERRIDDEN
            </span>
          </div>

          <div class="p-3 rounded-lg bg-obsidian border border-border flex items-center justify-between text-xs font-mono tabular-nums">
            <div>
              <span class="text-slate-500">服务默认：</span>
              <span class="text-slate-300 font-semibold">{{ baseMinPlayers }}</span>
            </div>
            <ArrowRight class="w-3.5 h-3.5 text-slate-600" />
            <div>
              <span class="text-slate-500">当前生效：</span>
              <span :class="isMinPlayersOverridden ? 'text-gold font-bold' : 'text-healthy font-semibold'">
                {{ effMinPlayers }}
              </span>
            </div>
          </div>

          <div class="grid grid-cols-4 gap-2">
            <button
              v-for="n in [1, 2, 3, 4]"
              :key="n"
              type="button"
              class="py-2 rounded-md text-xs font-mono tabular-nums border transition-colors"
              :class="
                runtimeForm.min_players === n
                  ? 'bg-gold text-obsidian border-gold font-bold'
                  : 'bg-obsidian border-border text-slate-300 hover:border-slate-500'
              "
              @click="runtimeForm.min_players = n"
            >
              {{ n }} 人
            </button>
          </div>
        </div>

        <!-- coin_multiplier -->
        <div
          class="ops-card p-5 space-y-4 transition-colors"
          :class="isCoinMultOverridden ? 'border-gold/55' : ''"
        >
          <div class="flex items-start justify-between gap-3">
            <div class="flex items-center gap-2.5">
              <div class="w-9 h-9 rounded-lg bg-gems/15 border border-gems/40 flex items-center justify-center">
                <Coins class="w-4 h-4 text-purple-300" />
              </div>
              <div>
                <div class="flex items-center gap-2">
                  <h2 class="text-sm font-bold text-slate-100">蓝币结算倍率</h2>
                  <code class="text-[11px] text-slate-400 font-mono">coin_multiplier</code>
                </div>
                <p class="text-[11px] text-slate-500 mt-0.5">
                  对局结束结算局外蓝币的全局乘数（合法范围：0.1 ~ 10.0）
                </p>
              </div>
            </div>

            <span
              v-if="isCoinMultOverridden"
              class="px-2 py-0.5 rounded text-[10px] font-mono font-bold bg-gold/20 text-gold border border-gold/50 shrink-0"
            >
              OVERRIDDEN
            </span>
          </div>

          <div class="p-3 rounded-lg bg-obsidian border border-border flex items-center justify-between text-xs font-mono tabular-nums">
            <div>
              <span class="text-slate-500">服务默认：</span>
              <span class="text-slate-300 font-semibold">{{ baseCoinMultiplier.toFixed(2) }}x</span>
            </div>
            <ArrowRight class="w-3.5 h-3.5 text-slate-600" />
            <div>
              <span class="text-slate-500">当前生效：</span>
              <span :class="isCoinMultOverridden ? 'text-gold font-bold' : 'text-healthy font-semibold'">
                {{ effCoinMultiplier.toFixed(2) }}x
              </span>
            </div>
          </div>

          <div class="space-y-2.5">
            <div class="flex items-center gap-3">
              <input
                v-model.number="runtimeForm.coin_multiplier"
                type="range"
                min="0.1"
                max="10"
                step="0.1"
                class="flex-1 accent-gems"
              />
              <input
                v-model.number="runtimeForm.coin_multiplier"
                type="number"
                min="0.1"
                max="10"
                step="0.1"
                class="ops-input w-24 font-mono tabular-nums text-right"
              />
            </div>
            <div class="flex flex-wrap gap-1.5">
              <button
                v-for="mult in [0.5, 1.0, 1.5, 2.0, 3.0, 5.0]"
                :key="mult"
                type="button"
                class="px-2 py-0.5 rounded text-xs font-mono tabular-nums border transition-colors"
                :class="
                  approxEqual(runtimeForm.coin_multiplier, mult)
                    ? 'bg-gems/25 border-gems text-purple-200 font-semibold'
                    : 'bg-obsidian border-border text-slate-400 hover:text-slate-200'
                "
                @click="runtimeForm.coin_multiplier = mult"
              >
                {{ mult.toFixed(1) }}x
              </button>
            </div>
          </div>
        </div>
      </div>

      <div class="ops-card p-4 flex flex-wrap items-center justify-between gap-3">
        <div class="text-xs">
          <span v-if="runtimeValidationError" class="text-hp font-medium">{{ runtimeValidationError }}</span>
          <span v-else-if="runtimeHasChanges" class="text-gold">
            待更新：min_players={{ runtimeForm.min_players }}, coin_multiplier={{ runtimeForm.coin_multiplier }}x
          </span>
          <span v-else class="text-slate-500">当前表单与服务端生效参数一致</span>
        </div>

        <div class="flex items-center gap-2">
          <button
            type="button"
            class="ops-btn-ghost text-xs"
            :disabled="!runtimeHasChanges"
            @click="loadConfig"
          >
            放弃修改
          </button>
          <button
            type="button"
            class="ops-btn-gold text-xs"
            :disabled="!runtimeHasChanges || Boolean(runtimeValidationError)"
            @click="openSaveRuntimeModal"
          >
            <Save class="w-3.5 h-3.5" />
            保存生效
          </button>
        </div>
      </div>
    </div>

    <!-- ==================== TAB 2: CHARACTERS (READ-ONLY) ==================== -->
    <div v-else-if="data && activeTab === 'character'" class="space-y-3.5">
      <StateBanner
        v-if="!filteredCharacters.length"
        mode="empty"
        title="未找到匹配的角色配置"
      />
      <div
        v-for="char in filteredCharacters"
        :key="char.id"
        class="ops-card p-4 space-y-3.5"
      >
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div class="flex items-center gap-3">
            <div class="w-11 h-11 rounded-lg bg-obsidian border border-border flex items-center justify-center shrink-0">
              <PixelSprite
                :src="getCharacterMeta(char.id).sprite"
                :alt="char.display_name || getCharacterMeta(char.id).displayName"
                :size="30"
              />
            </div>
            <div>
              <div class="flex flex-wrap items-center gap-2">
                <span class="text-sm font-bold text-slate-100">
                  {{ char.display_name || getCharacterMeta(char.id).displayName }}
                </span>
                <code class="text-[11px] font-mono text-slate-500">
                  #{{ char.id }} {{ char.name || getCharacterMeta(char.id).codeName }}
                </code>
              </div>
              <div class="text-[11px] text-slate-500 mt-0.5">
                技能：{{ char.skill_name || getCharacterMeta(char.id).skillName }}
                <span
                  v-if="char.passive_name"
                  class="ml-2 text-slate-400"
                  :title="char.passive_description || ''"
                >
                  · 被动(Lv.6)：{{ char.passive_name }}
                </span>
              </div>
            </div>
          </div>

          <span class="px-2 py-0.5 rounded text-[10px] font-mono bg-obsidian text-slate-400 border border-border">
            Luban 只读
          </span>
        </div>

        <div class="grid grid-cols-2 sm:grid-cols-4 lg:grid-cols-8 gap-2.5">
          <div
            v-for="f in CHARACTER_FIELDS"
            :key="f.key"
            class="p-2.5 rounded-lg bg-obsidian border border-border space-y-1"
          >
            <div class="text-[11px] text-slate-400">{{ f.label }}</div>
            <div class="text-sm font-bold font-mono tabular-nums text-slate-100">
              {{ formatVal(readFieldValue(char as unknown as Record<string, unknown>, f), f) }}
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- ==================== TAB 3: WEAPONS (READ-ONLY) ==================== -->
    <div v-else-if="data && activeTab === 'weapon'" class="space-y-3.5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            class="px-2.5 py-1 rounded-md text-xs font-mono border transition-colors"
            :class="
              weaponFilter === 'all'
                ? 'bg-energy/20 border-energy/60 text-energy font-semibold'
                : 'bg-panel border-border text-slate-400 hover:text-slate-200'
            "
            @click="weaponFilter = 'all'"
          >
            全部 ({{ weapons.length }})
          </button>
          <button
            type="button"
            class="px-2.5 py-1 rounded-md text-xs font-mono border transition-colors"
            :class="
              weaponFilter === 'ranged'
                ? 'bg-shield/20 border-shield/60 text-shield font-semibold'
                : 'bg-panel border-border text-slate-400 hover:text-slate-200'
            "
            @click="weaponFilter = 'ranged'"
          >
            远程 ({{ rangedWeaponCount }})
          </button>
          <button
            type="button"
            class="px-2.5 py-1 rounded-md text-xs font-mono border transition-colors"
            :class="
              weaponFilter === 'melee'
                ? 'bg-gems/20 border-gems/60 text-purple-300 font-semibold'
                : 'bg-panel border-border text-slate-400 hover:text-slate-200'
            "
            @click="weaponFilter = 'melee'"
          >
            近战 ({{ meleeWeaponCount }})
          </button>
        </div>
        <div class="text-[11px] text-slate-500 font-mono">
          按武器类型自适应展示远程/近战数值
        </div>
      </div>

      <StateBanner
        v-if="!filteredWeapons.length"
        mode="empty"
        title="未找到匹配的武器配置"
      />
      <div
        v-for="wpn in filteredWeapons"
        :key="wpn.id"
        class="ops-card p-4 space-y-3.5"
        :class="isWeaponOverridden(wpn.id) ? 'border-gold/55' : ''"
      >
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div class="flex items-center gap-3">
            <div class="w-11 h-11 rounded-lg bg-obsidian border border-border flex items-center justify-center shrink-0">
              <PixelSprite
                :src="getWeaponMeta(wpn.id).sprite"
                :alt="wpn.display_name || getWeaponMeta(wpn.id).displayName"
                :size="30"
              />
            </div>
            <div>
              <div class="flex flex-wrap items-center gap-2">
                <span class="text-sm font-bold text-slate-100">
                  {{ wpn.display_name || getWeaponMeta(wpn.id).displayName }}
                </span>
                <code class="text-[11px] font-mono text-slate-500">
                  #{{ wpn.id }} {{ wpn.name || getWeaponMeta(wpn.id).codeName }}
                </code>
                <span
                  class="px-1.5 py-0.5 rounded text-[10px] font-mono font-bold border"
                  :class="
                    isMeleeWeapon(wpn)
                      ? 'bg-gems/20 text-purple-300 border-gems/50'
                      : 'bg-shield/15 text-shield border-shield/40'
                  "
                >
                  {{ isMeleeWeapon(wpn) ? '近战' : '远程' }}
                </span>
                <span
                  v-if="wpn.fire_mode !== undefined"
                  class="px-1.5 py-0.5 rounded text-[10px] font-mono bg-obsidian text-slate-300 border border-border"
                >
                  {{ getFireModeLabel(wpn.fire_mode) }}
                </span>
                <span
                  v-if="(getWeaponEffective(wpn).element_type ?? 0) > 0"
                  class="px-1.5 py-0.5 rounded text-[10px] font-mono bg-hp/15 text-hp border border-hp/40"
                >
                  元素：{{ formatElementMask(getWeaponEffective(wpn).element_type) }}
                </span>
                <span
                  v-if="(getWeaponEffective(wpn).charge_max_sec ?? 0) > 0"
                  class="px-1.5 py-0.5 rounded text-[10px] font-mono tabular-nums bg-energy/15 text-energy border border-energy/40"
                >
                  蓄力 {{ getWeaponEffective(wpn).charge_max_sec }}s
                </span>
                <span
                  v-if="getWeaponEffective(wpn).crit_rate !== undefined"
                  class="px-1.5 py-0.5 rounded text-[10px] font-mono tabular-nums bg-gold/10 text-gold/90 border border-gold/30"
                >
                  暴击 {{ formatPct(getWeaponEffective(wpn).crit_rate) }}
                </span>
                <span
                  v-if="!isMeleeWeapon(wpn) && (getWeaponEffective(wpn).bounce_count ?? 0) > 0"
                  class="px-1.5 py-0.5 rounded text-[10px] font-mono bg-energy/15 text-energy border border-energy/40"
                >
                  反弹×{{ getWeaponEffective(wpn).bounce_count }}
                </span>
                <span
                  v-if="!isMeleeWeapon(wpn) && (getWeaponEffective(wpn).homing_turn_rate_deg ?? 0) > 0"
                  class="px-1.5 py-0.5 rounded text-[10px] font-mono bg-healthy/15 text-healthy border border-healthy/40"
                >
                  追踪
                </span>
                <span
                  v-if="isMeleeWeapon(wpn) && getWeaponEffective(wpn).can_destroy_bullets"
                  class="px-1.5 py-0.5 rounded text-[10px] font-mono bg-healthy/15 text-healthy border border-healthy/40"
                >
                  可消弹
                </span>
                <span
                  v-if="isMeleeWeapon(wpn) && (getWeaponEffective(wpn).chain_radius ?? 0) > 0"
                  class="px-1.5 py-0.5 rounded text-[10px] font-mono bg-energy/15 text-energy border border-energy/40"
                >
                  闪电链
                </span>
              </div>
              <div v-if="wpn.description" class="text-[11px] text-slate-500 mt-0.5">
                {{ wpn.description }}
              </div>
            </div>
          </div>

          <span
            v-if="isWeaponOverridden(wpn.id)"
            class="px-2 py-0.5 rounded text-[10px] font-mono font-semibold bg-gold/20 text-gold border border-gold/50"
          >
            已热更覆盖
          </span>
          <span
            v-else
            class="px-2 py-0.5 rounded text-[10px] font-mono bg-obsidian text-slate-400 border border-border"
          >
            Luban 只读
          </span>
        </div>

        <div class="grid grid-cols-2 sm:grid-cols-4 lg:grid-cols-7 gap-2.5">
          <div
            v-for="f in visibleWeaponFields(wpn)"
            :key="f.key"
            class="p-2.5 rounded-lg bg-obsidian border space-y-1"
            :class="isWeaponFieldOverridden(wpn, f) ? 'border-gold/50' : 'border-border'"
          >
            <div class="flex items-center justify-between gap-1">
              <span class="text-[11px] text-slate-400">{{ f.label }}</span>
              <span
                v-if="isWeaponFieldOverridden(wpn, f)"
                class="text-[9px] font-mono px-1 rounded bg-gold/20 text-gold"
              >
                覆盖
              </span>
            </div>
            <div
              v-if="f.kind === 'boolean'"
              class="text-xs font-mono font-semibold"
              :class="
                isWeaponFieldOverridden(wpn, f)
                  ? 'text-gold'
                  : readBooleanField(getWeaponEffective(wpn) as unknown as Record<string, unknown>, f.key)
                    ? 'text-healthy'
                    : 'text-slate-500'
              "
            >
              {{ formatVal(readFieldValue(getWeaponEffective(wpn) as unknown as Record<string, unknown>, f), f) }}
            </div>
            <div
              v-else
              class="text-sm font-bold font-mono tabular-nums"
              :class="isWeaponFieldOverridden(wpn, f) ? 'text-gold' : 'text-slate-100'"
            >
              {{ formatVal(readFieldValue(getWeaponEffective(wpn) as unknown as Record<string, unknown>, f), f) }}
            </div>
            <div
              v-if="isWeaponFieldOverridden(wpn, f)"
              class="text-[10px] font-mono text-slate-500 tabular-nums"
            >
              默认: {{ formatVal(readFieldValue(wpn as unknown as Record<string, unknown>, f), f) }}
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- ==================== TAB 4: ENEMIES & BOSSES (READ-ONLY) ==================== -->
    <div v-else-if="data && activeTab === 'enemy'" class="space-y-3.5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            class="px-2.5 py-1 rounded-md text-xs font-mono border transition-colors"
            :class="
              enemyFilter === 'all'
                ? 'bg-hp/20 border-hp/60 text-hp font-semibold'
                : 'bg-panel border-border text-slate-400 hover:text-slate-200'
            "
            @click="enemyFilter = 'all'"
          >
            全部 ({{ enemies.length }})
          </button>
          <button
            type="button"
            class="px-2.5 py-1 rounded-md text-xs font-mono border transition-colors"
            :class="
              enemyFilter === 'normal'
                ? 'bg-healthy/20 border-healthy/60 text-healthy font-semibold'
                : 'bg-panel border-border text-slate-400 hover:text-slate-200'
            "
            @click="enemyFilter = 'normal'"
          >
            普通与分工小怪 ({{ normalEnemyCount }})
          </button>
          <button
            type="button"
            class="px-2.5 py-1 rounded-md text-xs font-mono border transition-colors"
            :class="
              enemyFilter === 'boss'
                ? 'bg-gold/20 border-gold/60 text-gold font-semibold'
                : 'bg-panel border-border text-slate-400 hover:text-slate-200'
            "
            @click="enemyFilter = 'boss'"
          >
            Boss ({{ bossEnemyCount }})
          </button>
        </div>
        <div class="text-[11px] text-slate-500 font-mono">
          1~12 小怪 · 101~106 领主与协作 Boss
        </div>
      </div>

      <StateBanner
        v-if="!filteredEnemies.length"
        mode="empty"
        title="未找到匹配的怪物配置"
      />
      <div
        v-for="en in filteredEnemies"
        :key="en.id"
        class="ops-card p-4 space-y-3.5"
        :class="en.is_boss || en.id >= 100 ? 'border-hp/35' : ''"
      >
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div class="flex items-center gap-3">
            <div
              class="w-11 h-11 rounded-lg border flex items-center justify-center shrink-0"
              :style="
                en.is_boss || en.id >= 100
                  ? {
                      borderColor: `${getEnemyMeta(en.id).color}80`,
                      backgroundColor: `${getEnemyMeta(en.id).color}22`,
                    }
                  : undefined
              "
              :class="en.is_boss || en.id >= 100 ? '' : 'bg-obsidian border-border'"
            >
              <PixelSprite
                :src="getEnemyMeta(en.id).sprite"
                :alt="en.display_name || getEnemyMeta(en.id).displayName"
                :size="en.is_boss || en.id >= 100 ? 34 : 28"
              />
            </div>
            <div>
              <div class="flex items-center gap-2">
                <span class="text-sm font-bold text-slate-100">
                  {{ en.display_name || getEnemyMeta(en.id).displayName }}
                </span>
                <code class="text-[11px] font-mono text-slate-500">
                  #{{ en.id }} {{ en.name || getEnemyMeta(en.id).codeName }}
                </code>
                <span
                  v-if="en.is_boss || en.id >= 100"
                  class="px-1.5 py-0.5 rounded text-[10px] font-mono font-bold bg-hp/20 text-hp border border-hp/40"
                >
                  BOSS
                </span>
              </div>
            </div>
          </div>

          <span class="px-2 py-0.5 rounded text-[10px] font-mono bg-obsidian text-slate-400 border border-border">
            Luban 只读
          </span>
        </div>

        <div class="grid grid-cols-2 sm:grid-cols-5 gap-2.5">
          <div
            v-for="f in ENEMY_FIELDS"
            :key="f.key"
            class="p-2.5 rounded-lg bg-obsidian border border-border space-y-1"
          >
            <div class="text-[11px] text-slate-400">{{ f.label }}</div>
            <div class="text-sm font-bold font-mono tabular-nums text-slate-100">
              {{ formatVal(readFieldValue(en as unknown as Record<string, unknown>, f), f) }}
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- ==================== TAB 5: ITEMS & SHOP (READ-ONLY) ==================== -->
    <div v-else-if="data && activeTab === 'item'" class="space-y-3.5">
      <StateBanner
        v-if="!filteredItems.length"
        mode="empty"
        title="未找到匹配的道具配置"
      />
      <div class="grid grid-cols-1 lg:grid-cols-2 gap-3.5">
        <div
          v-for="it in filteredItems"
          :key="it.id"
          class="ops-card p-4 space-y-3"
        >
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-2.5 min-w-0">
              <div class="w-9 h-9 rounded-lg bg-obsidian border border-border flex items-center justify-center shrink-0">
                <PixelSprite
                  :src="getItemSprite(it.id)"
                  :alt="it.display_name || it.name || `道具 #${it.id}`"
                  :size="22"
                />
              </div>
              <div class="min-w-0">
                <div class="flex items-center gap-2">
                  <span class="text-sm font-bold text-slate-100 truncate">
                    {{ it.display_name || it.name || `道具 #${it.id}` }}
                  </span>
                  <code class="text-[11px] font-mono text-slate-500">#{{ it.id }}</code>
                </div>
                <div class="text-[11px] font-mono text-slate-500">{{ it.name }}</div>
              </div>
            </div>

            <span class="px-2 py-0.5 rounded text-[10px] font-mono bg-obsidian text-slate-400 border border-border shrink-0">
              Luban 只读
            </span>
          </div>

          <div class="grid grid-cols-3 gap-2">
            <div
              v-for="f in ITEM_FIELDS"
              :key="f.key"
              class="p-2.5 rounded-lg bg-obsidian border border-border space-y-1"
            >
              <div class="text-[11px] text-slate-400">{{ f.label }}</div>
              <div class="text-sm font-bold font-mono tabular-nums text-slate-100">
                {{ formatVal(readFieldValue(it as unknown as Record<string, unknown>, f), f) }}
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Confirm Reason Modal for Runtime Global actions -->
    <ConfirmReasonModal
      :open="Boolean(modalState)"
      :title="modalState?.title ?? ''"
      :description="modalState?.description"
      :confirm-label="modalState?.confirmLabel ?? '确认执行'"
      :danger="modalState?.danger ?? false"
      :loading="submitting"
      :chips="modalState?.chips"
      @close="modalState = null"
      @confirm="handleConfirmModal"
    >
      <div
        v-if="modalState?.diffLines?.length"
        class="p-3 rounded-lg bg-obsidian border border-gold/30 space-y-1 text-xs font-mono tabular-nums"
      >
        <div class="text-[11px] font-sans text-slate-400 mb-1">本次运行参数变更预览：</div>
        <div
          v-for="line in modalState.diffLines"
          :key="line"
          class="text-gold"
        >
          • {{ line }}
        </div>
      </div>
    </ConfirmReasonModal>
  </div>
</template>
