<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import {
  ArrowRight,
  Coins,
  Crosshair,
  Download,
  Layers,
  Package,
  RefreshCw,
  RotateCcw,
  Save,
  Shield,
  Skull,
  Sliders,
  Trash2,
  Users,
} from 'lucide-vue-next'
import {
  deleteDomainConfig,
  downloadConfigExportPatch,
  getRuntimeConfig,
  resetAllConfigOverrides,
  updateDomainConfig,
} from '@/api/endpoints'
import { useAuthStore } from '@/stores/auth'
import { useToastStore } from '@/stores/toast'
import type {
  AdminConfigResponse,
  CharacterConfigItem,
  ConfigPatchValue,
  ConfigScope,
  EnemyConfigItem,
  ItemConfigItem,
  WeaponConfigItem,
} from '@/types/admin'
import {
  getCharacterMeta,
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
const exporting = ref(false)
const submitting = ref(false)

type WeaponCategoryFilter = 'all' | 'ranged' | 'melee'
const weaponFilter = ref<WeaponCategoryFilter>('all')

interface FieldSpec {
  key: string
  label: string
  kind?: 'number' | 'boolean'
  step?: number
  min?: number
  max?: number
  integer?: boolean
  positive?: boolean // strictly > 0
  unit?: string
  visibility?: 'all' | 'ranged' | 'melee'
}

const CHARACTER_FIELDS: FieldSpec[] = [
  { key: 'base_hp', label: '基础生命', step: 5, min: 1, integer: true, positive: true },
  { key: 'base_shield', label: '基础护盾', step: 5, min: 0, integer: true },
  { key: 'base_energy', label: '基础能量', step: 10, min: 0, integer: true },
  { key: 'speed', label: '移动速度', step: 0.1, min: 0.5, positive: true },
  { key: 'unlock_cost', label: '解锁蓝币', step: 10, min: 0, integer: true },
  { key: 'shield_regen_delay', label: '回盾延迟', step: 0.2, min: 0, unit: 's' },
  { key: 'shield_regen_amount', label: '回盾量', step: 1, min: 0, integer: true },
  { key: 'base_crit', label: '基础暴击', step: 0.01, min: 0, max: 1 },
]

const WEAPON_FIELDS: FieldSpec[] = [
  // Shared core stats
  { key: 'damage', label: '单发伤害', step: 1, min: 1, integer: true, positive: true, visibility: 'all' },
  { key: 'cooldown_sec', label: '攻击冷却', step: 0.05, min: 0.03, positive: true, unit: 's', visibility: 'all' },
  { key: 'range', label: '射程/范围', step: 0.2, min: 0.1, positive: true, visibility: 'all' },
  { key: 'energy_cost', label: '能量消耗', step: 1, min: 0, integer: true, visibility: 'all' },
  { key: 'shop_price', label: '商店售价', step: 5, min: 0, integer: true, visibility: 'all' },
  { key: 'crit_rate', label: '暴击率', step: 0.01, min: 0, max: 1, visibility: 'all' },
  // Ranged stats
  { key: 'projectile_speed', label: '弹道速度', step: 1, min: 0, positive: true, visibility: 'ranged' },
  { key: 'pellet_count', label: '弹丸数', step: 1, min: 0, integer: true, positive: true, visibility: 'ranged' },
  { key: 'spread_deg', label: '散射角', step: 1, min: 0, max: 360, unit: '°', visibility: 'ranged' },
  { key: 'inaccuracy_deg', label: '散布角', step: 1, min: 0, max: 360, unit: '°', visibility: 'ranged' },
  { key: 'pierce_count', label: '穿透数', step: 1, min: 1, integer: true, positive: true, visibility: 'ranged' },
  { key: 'splash_radius', label: '溅射半径', step: 0.25, min: 0, visibility: 'ranged' },
  { key: 'bounce_count', label: '反弹次数', step: 1, min: 0, integer: true, visibility: 'ranged' },
  { key: 'homing_turn_rate_deg', label: '追踪转向', step: 5, min: 0, unit: '°/s', visibility: 'ranged' },
  // Melee stats
  { key: 'melee_arc_deg', label: '挥砍弧度', step: 5, min: 0, max: 360, unit: '°', visibility: 'melee' },
  { key: 'melee_half_width', label: '突刺半宽', step: 0.05, min: 0, visibility: 'melee' },
  { key: 'lunge_distance', label: '前冲距离', step: 0.05, min: 0, visibility: 'melee' },
  { key: 'knockback_force', label: '击退力度', step: 0.1, min: 0, visibility: 'melee' },
  { key: 'chain_radius', label: '闪电链半径', step: 0.25, min: 0, visibility: 'melee' },
  { key: 'can_destroy_bullets', label: '劈散弹幕', kind: 'boolean', visibility: 'melee' },
]

const FIRE_MODE_LABELS: Record<number, string> = {
  0: '单发',
  1: '散射',
  2: '连发',
  3: '爆炸',
  4: '反弹',
  5: '挥砍',
  6: '突刺',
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

const ENEMY_FIELDS: FieldSpec[] = [
  { key: 'max_hp', label: '最大生命', step: 10, min: 1, integer: true, positive: true },
  { key: 'speed', label: '移动速度', step: 0.1, min: 0.1, positive: true },
  { key: 'damage', label: '攻击伤害', step: 1, min: 1, integer: true, positive: true },
  { key: 'attack_range', label: '攻击范围', step: 0.25, min: 0.2, positive: true },
  { key: 'attack_cooldown', label: '攻击冷却', step: 0.1, min: 0.1, positive: true, unit: 's' },
]

const ITEM_FIELDS: FieldSpec[] = [
  { key: 'effect_value', label: '主效果值', step: 5, min: 0, integer: true },
  { key: 'secondary_effect_value', label: '副效果值', step: 5, min: 0, integer: true },
  { key: 'shop_price', label: '商店售价', step: 5, min: 0, integer: true },
]

// Draft storage keyed by `${scope}:${id}` -> Record<fieldKey, ConfigPatchValue>
const drafts = reactive<Record<string, Record<string, ConfigPatchValue>>>({})

function draftKey(scope: ConfigScope, key: string | number) {
  return `${scope}:${key}`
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

function valuesEqual(a: ConfigPatchValue, b: ConfigPatchValue, spec: FieldSpec): boolean {
  if (spec.kind === 'boolean') return Boolean(a) === Boolean(b)
  return approxEqual(Number(a), Number(b))
}

// ===== Normalized Domain Arrays =====
const baseCharacters = computed(() => normalizeList<CharacterConfigItem>(data.value?.base?.characters))
const effCharacters = computed(() => normalizeList<CharacterConfigItem>(data.value?.effective?.characters))

const baseWeapons = computed(() => normalizeList<WeaponConfigItem>(data.value?.base?.weapons))
const effWeapons = computed(() => normalizeList<WeaponConfigItem>(data.value?.effective?.weapons))
const rangedWeaponCount = computed(() => effWeapons.value.filter((w) => !isMeleeWeapon(w)).length)
const meleeWeaponCount = computed(() => effWeapons.value.filter((w) => isMeleeWeapon(w)).length)
const filteredWeapons = computed(() => {
  if (weaponFilter.value === 'ranged') return effWeapons.value.filter((w) => !isMeleeWeapon(w))
  if (weaponFilter.value === 'melee') return effWeapons.value.filter((w) => isMeleeWeapon(w))
  return effWeapons.value
})

const baseEnemies = computed(() => normalizeList<EnemyConfigItem>(data.value?.base?.enemies))
const effEnemies = computed(() => normalizeList<EnemyConfigItem>(data.value?.effective?.enemies))

const baseItems = computed(() => normalizeList<ItemConfigItem>(data.value?.base?.items))
const effItems = computed(() => normalizeList<ItemConfigItem>(data.value?.effective?.items))

function byIdMap<T extends { id: number }>(list: T[]): Map<number, T> {
  const m = new Map<number, T>()
  for (const item of list) m.set(item.id, item)
  return m
}

const baseCharMap = computed(() => byIdMap(baseCharacters.value))
const baseWeaponMap = computed(() => byIdMap(baseWeapons.value))
const baseEnemyMap = computed(() => byIdMap(baseEnemies.value))
const baseItemMap = computed(() => byIdMap(baseItems.value))

// ===== Runtime Global State =====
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

// ===== Override Detection Helpers =====
function getScopeOverrideMap(scope: Exclude<ConfigScope, 'runtime'>): Record<string, Record<string, ConfigPatchValue>> {
  const ov = data.value?.overrides?.[scope]
  if (!ov || typeof ov !== 'object') return {}
  return ov
}

function findFieldSpec(scope: Exclude<ConfigScope, 'runtime'>, field: string): FieldSpec | undefined {
  const list =
    scope === 'character'
      ? CHARACTER_FIELDS
      : scope === 'weapon'
        ? WEAPON_FIELDS
        : scope === 'enemy'
          ? ENEMY_FIELDS
          : ITEM_FIELDS
  return list.find((f) => f.key === field)
}

function isFieldOverridden(
  scope: Exclude<ConfigScope, 'runtime'>,
  id: number,
  field: string,
  baseRow?: Record<string, unknown>,
  effRow?: Record<string, unknown>,
): boolean {
  const ovItem = getScopeOverrideMap(scope)[String(id)]
  if (ovItem && (field in ovItem || (field === 'pellet_count' && 'pellets' in ovItem))) {
    return true
  }
  if (!baseRow || !effRow) return false
  const spec = findFieldSpec(scope, field)
  if (spec?.kind === 'boolean') {
    return readBooleanField(baseRow, field) !== readBooleanField(effRow, field)
  }
  return !approxEqual(readNumericField(baseRow, field), readNumericField(effRow, field))
}

function isItemOverridden(
  scope: Exclude<ConfigScope, 'runtime'>,
  id: number,
  fields: FieldSpec[],
  baseRow?: Record<string, unknown>,
  effRow?: Record<string, unknown>,
): boolean {
  const ovItem = getScopeOverrideMap(scope)[String(id)]
  if (ovItem && Object.keys(ovItem).length > 0) return true
  return fields.some((f) => isFieldOverridden(scope, id, f.key, baseRow, effRow))
}

const overrideCounts = computed(() => {
  const runtime = isRuntimeOverridden.value ? 1 : 0
  const character = effCharacters.value.filter((c) =>
    isItemOverridden(
      'character',
      c.id,
      CHARACTER_FIELDS,
      baseCharMap.value.get(c.id) as unknown as Record<string, unknown>,
      c as unknown as Record<string, unknown>,
    ),
  ).length
  const weapon = effWeapons.value.filter((w) =>
    isItemOverridden(
      'weapon',
      w.id,
      WEAPON_FIELDS,
      baseWeaponMap.value.get(w.id) as unknown as Record<string, unknown>,
      w as unknown as Record<string, unknown>,
    ),
  ).length
  const enemy = effEnemies.value.filter((e) =>
    isItemOverridden(
      'enemy',
      e.id,
      ENEMY_FIELDS,
      baseEnemyMap.value.get(e.id) as unknown as Record<string, unknown>,
      e as unknown as Record<string, unknown>,
    ),
  ).length
  const item = effItems.value.filter((it) =>
    isItemOverridden(
      'item',
      it.id,
      ITEM_FIELDS,
      baseItemMap.value.get(it.id) as unknown as Record<string, unknown>,
      it as unknown as Record<string, unknown>,
    ),
  ).length
  return {
    runtime,
    character,
    weapon,
    enemy,
    item,
    total: runtime + character + weapon + enemy + item,
  }
})

// ===== Draft Sync & Dirty Checking =====
function syncDraftsFromData(res: AdminConfigResponse) {
  runtimeForm.min_players = res.effective.runtime.min_players
  runtimeForm.coin_multiplier = res.effective.runtime.coin_multiplier

  const syncDomain = <T extends { id: number }>(
    scope: Exclude<ConfigScope, 'runtime'>,
    list: T[],
    fields: FieldSpec[],
  ) => {
    for (const row of list) {
      const k = draftKey(scope, row.id)
      const obj: Record<string, ConfigPatchValue> = {}
      const rec = row as unknown as Record<string, unknown>
      for (const f of fields) {
        obj[f.key] = readFieldValue(rec, f)
      }
      drafts[k] = obj
    }
  }

  syncDomain('character', normalizeList(res.effective.characters), CHARACTER_FIELDS)
  syncDomain('weapon', normalizeList(res.effective.weapons), WEAPON_FIELDS)
  syncDomain('enemy', normalizeList(res.effective.enemies), ENEMY_FIELDS)
  syncDomain('item', normalizeList(res.effective.items), ITEM_FIELDS)
}

function getDraft(scope: Exclude<ConfigScope, 'runtime'>, id: number): Record<string, ConfigPatchValue> {
  const k = draftKey(scope, id)
  if (!drafts[k]) drafts[k] = {}
  return drafts[k]
}

function setBooleanDraft(scope: Exclude<ConfigScope, 'runtime'>, id: number, key: string, value: boolean) {
  getDraft(scope, id)[key] = value
}

function computeRowPatch(
  scope: Exclude<ConfigScope, 'runtime'>,
  id: number,
  effRow: Record<string, unknown>,
  fields: FieldSpec[],
): Record<string, ConfigPatchValue> {
  const d = getDraft(scope, id)
  const patch: Record<string, ConfigPatchValue> = {}
  for (const f of fields) {
    if (f.kind === 'boolean') {
      const cur = readBooleanField(effRow, f.key)
      const next = Boolean(d[f.key])
      if (next !== cur) {
        patch[f.key] = next
      }
      continue
    }
    const cur = readNumericField(effRow, f.key)
    const next = d[f.key]
    if (typeof next === 'number' && Number.isFinite(next) && !valuesEqual(cur, next, f)) {
      patch[f.key] = f.integer ? Math.round(next) : Number(next.toFixed(4))
    }
  }
  return patch
}

function validateRowDraft(
  scope: Exclude<ConfigScope, 'runtime'>,
  id: number,
  effRow: Record<string, unknown>,
  fields: FieldSpec[],
): string {
  const d = getDraft(scope, id)
  const isMelee = scope === 'weapon' && isMeleeWeapon(effRow)
  for (const f of fields) {
    if (f.kind === 'boolean') continue
    if (isMelee && f.visibility === 'ranged') continue
    const val = d[f.key]
    if (typeof val !== 'number' || !Number.isFinite(val)) {
      return `${f.label} (${f.key}) 必须为有效数字`
    }
    if (f.positive && val <= 0) {
      return `${f.label} (${f.key}) 必须大于 0`
    }
    if (f.min !== undefined && val < f.min) {
      return `${f.label} (${f.key}) 不能小于 ${f.min}`
    }
    if (f.max !== undefined && val > f.max) {
      return `${f.label} (${f.key}) 不能大于 ${f.max}`
    }
    if (f.integer && !Number.isInteger(val)) {
      return `${f.label} (${f.key}) 必须为整数`
    }
  }
  return ''
}

function discardRowDraft(
  scope: Exclude<ConfigScope, 'runtime'>,
  id: number,
  effRow: Record<string, unknown>,
  fields: FieldSpec[],
) {
  const obj: Record<string, ConfigPatchValue> = {}
  for (const f of fields) {
    obj[f.key] = readFieldValue(effRow, f)
  }
  drafts[draftKey(scope, id)] = obj
}

function formatVal(v: ConfigPatchValue, spec?: FieldSpec): string {
  if (spec?.kind === 'boolean' || typeof v === 'boolean') return v ? '开启' : '关闭'
  if (!Number.isFinite(v)) return '—'
  if (spec?.integer || Number.isInteger(v)) return String(v)
  return Number(v.toFixed(3)).toString()
}

// ===== Load Config =====
async function loadConfig() {
  loading.value = true
  errorMsg.value = ''
  try {
    const res = await getRuntimeConfig()
    data.value = res
    syncDraftsFromData(res)
    if (auth.me) {
      auth.me.config_version = res.config_version
    }
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : '加载配置表失败'
  } finally {
    loading.value = false
  }
}

// ===== Confirm Modal Orchestration =====
interface PendingConfigModal {
  kind: 'put' | 'delete' | 'reset_all'
  scope?: ConfigScope
  key?: string
  patch?: Record<string, ConfigPatchValue>
  title: string
  description: string
  confirmLabel: string
  danger: boolean
  chips: string[]
  diffLines?: string[]
}

const modalState = ref<PendingConfigModal | null>(null)

function openSaveRuntimeModal() {
  if (runtimeValidationError.value) {
    toast.error(runtimeValidationError.value)
    return
  }
  const patch: Record<string, number> = {}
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
    scope: 'runtime',
    key: 'global',
    patch,
    title: '保存并热更全局运行参数',
    description: '更新将持久化写入 runtime_config_overrides 并原子切换 ConfigRegistry 快照，新开对局与大厅立即生效。',
    confirmLabel: '确认热更',
    danger: false,
    chips: ['平衡性热调', '活动双倍蓝币开启', '单人测试调优'],
    diffLines,
  }
}

function openResetRuntimeModal() {
  modalState.value = {
    kind: 'delete',
    scope: 'runtime',
    key: 'global',
    title: '还原全局运行参数为 Luban 默认值',
    description: `将删除 runtime/global 覆盖记录，恢复 min_players=${baseMinPlayers.value} 与 coin_multiplier=${baseCoinMultiplier.value}x。`,
    confirmLabel: '确认还原默认',
    danger: true,
    chips: ['活动结束还原', '平衡性回滚', '测试还原默认'],
  }
}

function openSaveDomainRowModal(
  scope: Exclude<ConfigScope, 'runtime'>,
  id: number,
  displayName: string,
  effRow: Record<string, unknown>,
  fields: FieldSpec[],
) {
  const err = validateRowDraft(scope, id, effRow, fields)
  if (err) {
    toast.error(err)
    return
  }
  const patch = computeRowPatch(scope, id, effRow, fields)
  if (Object.keys(patch).length === 0) {
    toast.info('当前行无未保存的数值改动')
    return
  }
  const diffLines = Object.entries(patch).map(([k, nextVal]) => {
    const spec = fields.find((f) => f.key === k)
    const curVal = spec ? readFieldValue(effRow, spec) : readNumericField(effRow, k)
    return `${spec?.label ?? k} (${k}): ${formatVal(curVal, spec)} → ${formatVal(nextVal, spec)}`
  })

  modalState.value = {
    kind: 'put',
    scope,
    key: String(id),
    patch,
    title: `保存热更：${displayName} (${scope}/${id})`,
    description: '将持久化写入 MySQL 覆盖层并原子切换 ConfigRegistry，新开对局生效，客户端返回大厅经 /api/v1/catalog 自动同步。',
    confirmLabel: '确认保存热更',
    danger: false,
    chips: ['平衡性热调', '数值压测实验', 'Boss/武器强度调整'],
    diffLines,
  }
}

function openResetDomainRowModal(
  scope: Exclude<ConfigScope, 'runtime'>,
  id: number,
  displayName: string,
) {
  modalState.value = {
    kind: 'delete',
    scope,
    key: String(id),
    title: `还原默认：${displayName} (${scope}/${id})`,
    description: `将删除 ${scope}/${id} 的热更覆盖记录，立即还原为 Luban 基线数值。`,
    confirmLabel: '确认还原默认',
    danger: true,
    chips: ['平衡性回滚', '测试还原默认', '活动结束还原'],
  }
}

function openResetAllModal() {
  modalState.value = {
    kind: 'reset_all',
    title: '清空全部 5 个域的热更覆盖',
    description: `当前共有 ${overrideCounts.value.total} 项生效中的热更覆盖。执行后将清空全部 runtime / character / weapon / enemy / item 覆盖，全服恢复为 Luban 基线值。`,
    confirmLabel: '确认清空全部覆盖',
    danger: true,
    chips: ['全量回滚至 Luban 基线', '实验结束复位', '版本发布清理'],
  }
}

async function handleConfirmModal(reason: string) {
  if (!modalState.value) return
  const m = modalState.value
  submitting.value = true
  try {
    let res: AdminConfigResponse
    if (m.kind === 'put') {
      res = await updateDomainConfig(m.scope!, m.key!, {
        patch: m.patch!,
        reason,
      })
      toast.success(`热更生效（${m.scope}/${m.key} · Config v${res.config_version}）`)
    } else if (m.kind === 'delete') {
      res = await deleteDomainConfig(m.scope!, m.key!, reason)
      toast.success(`已还原默认（${m.scope}/${m.key} · Config v${res.config_version}）`)
    } else {
      res = await resetAllConfigOverrides(reason)
      toast.warning(`已清空全部热更覆盖（Config v${res.config_version}）`)
    }

    modalState.value = null
    if (res?.base && res?.effective) {
      data.value = res
      syncDraftsFromData(res)
      if (auth.me) auth.me.config_version = res.config_version
    } else {
      await loadConfig()
    }
  } catch (err) {
    toast.error(err instanceof Error ? err.message : '配置更新失败')
  } finally {
    submitting.value = false
  }
}

async function handleExportPatch() {
  exporting.value = true
  try {
    await downloadConfigExportPatch()
    toast.success('已导出 overrides-patch.json')
  } catch (err) {
    toast.error(err instanceof Error ? err.message : '导出差异包失败')
  } finally {
    exporting.value = false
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
          <Sliders class="w-5 h-5 text-gold" />
          <span>数值配表与热更中心（Config & Balance Studio）</span>
        </h1>
        <p class="text-xs text-slate-400 mt-0.5">
          Luban 基线 + MySQL 覆盖层三层原子合并 · 新开对局立即生效，客户端回大厅经 <code class="font-mono text-energy">/api/v1/catalog</code> 自动同步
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
          v-if="data && overrideCounts.total > 0"
          class="px-2.5 py-1.5 rounded-md text-xs font-mono tabular-nums font-semibold bg-gold/20 text-gold border border-gold/50"
        >
          {{ overrideCounts.total }} 项 OVERRIDDEN
        </span>
        <span
          v-else-if="data"
          class="px-2.5 py-1.5 rounded-md text-xs font-mono bg-healthy/15 text-healthy border border-healthy/30"
        >
          LUBAN BASELINE
        </span>

        <button
          type="button"
          class="ops-btn-shield text-xs"
          :disabled="exporting || loading"
          @click="handleExportPatch"
        >
          <Download class="w-3.5 h-3.5" />
          {{ exporting ? '导出中...' : '导出 Override Diff (JSON)' }}
        </button>

        <button
          type="button"
          class="ops-btn-danger text-xs"
          :disabled="!data || overrideCounts.total === 0"
          @click="openResetAllModal"
        >
          <Trash2 class="w-3.5 h-3.5" />
          清空全部覆盖
        </button>

        <button type="button" class="ops-btn-ghost text-xs" :disabled="loading" @click="loadConfig">
          <RefreshCw class="w-3.5 h-3.5" :class="loading ? 'animate-spin' : ''" />
          刷新
        </button>
      </div>
    </div>

    <!-- 5 Domain Tabs -->
    <div class="flex flex-wrap items-center gap-2 border-b border-border pb-2.5">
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
          v-if="overrideCounts.runtime > 0"
          class="px-1.5 py-0.5 rounded bg-gold/25 text-gold font-mono text-[10px] font-bold"
        >
          {{ overrideCounts.runtime }}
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
        <span>角色三围 ({{ effCharacters.length || 6 }})</span>
        <span
          v-if="overrideCounts.character > 0"
          class="px-1.5 py-0.5 rounded bg-gold/25 text-gold font-mono text-[10px] font-bold"
        >
          {{ overrideCounts.character }}
        </span>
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
        <span>武器库 ({{ effWeapons.length || 14 }})</span>
        <span
          v-if="overrideCounts.weapon > 0"
          class="px-1.5 py-0.5 rounded bg-gold/25 text-gold font-mono text-[10px] font-bold"
        >
          {{ overrideCounts.weapon }}
        </span>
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
        <span>怪物与 Boss ({{ effEnemies.length || 9 }})</span>
        <span
          v-if="overrideCounts.enemy > 0"
          class="px-1.5 py-0.5 rounded bg-gold/25 text-gold font-mono text-[10px] font-bold"
        >
          {{ overrideCounts.enemy }}
        </span>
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
        <span>道具与商店 ({{ effItems.length }})</span>
        <span
          v-if="overrideCounts.item > 0"
          class="px-1.5 py-0.5 rounded bg-gold/25 text-gold font-mono text-[10px] font-bold"
        >
          {{ overrideCounts.item }}
        </span>
      </button>
    </div>

    <StateBanner v-if="loading && !data" mode="loading" />
    <StateBanner v-else-if="errorMsg && !data" mode="error" :title="errorMsg" @retry="loadConfig" />

    <!-- ==================== TAB 1: RUNTIME GLOBAL ==================== -->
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
            LUBAN BASELINE
          </span>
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
              <span class="text-slate-500">Luban 基线：</span>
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
              <span class="text-slate-500">Luban 基线：</span>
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
            待热更：min_players={{ runtimeForm.min_players }}, coin_multiplier={{ runtimeForm.coin_multiplier }}x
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
            保存热更
          </button>
        </div>
      </div>
    </div>

    <!-- ==================== TAB 2: CHARACTERS (6) ==================== -->
    <div v-else-if="data && activeTab === 'character'" class="space-y-3.5">
      <StateBanner
        v-if="!effCharacters.length"
        mode="empty"
        title="服务端未返回角色配置域数据"
      />
      <div
        v-for="char in effCharacters"
        :key="char.id"
        class="ops-card p-4 space-y-3.5 transition-colors"
        :class="
          isItemOverridden('character', char.id, CHARACTER_FIELDS, baseCharMap.get(char.id) as unknown as Record<string, unknown>, char as unknown as Record<string, unknown>)
            ? 'border-gold/55'
            : ''
        "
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
              <div class="flex items-center gap-2">
                <span class="text-sm font-bold text-slate-100">
                  {{ char.display_name || getCharacterMeta(char.id).displayName }}
                </span>
                <code class="text-[11px] font-mono text-slate-500">
                  #{{ char.id }} {{ char.name || getCharacterMeta(char.id).codeName }}
                </code>
                <span
                  v-if="isItemOverridden('character', char.id, CHARACTER_FIELDS, baseCharMap.get(char.id) as unknown as Record<string, unknown>, char as unknown as Record<string, unknown>)"
                  class="px-2 py-0.5 rounded text-[10px] font-mono font-bold bg-gold/20 text-gold border border-gold/50"
                >
                  OVERRIDDEN
                </span>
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

          <div class="flex items-center gap-2">
            <button
              v-if="Object.keys(computeRowPatch('character', char.id, char as unknown as Record<string, unknown>, CHARACTER_FIELDS)).length > 0"
              type="button"
              class="ops-btn-ghost px-2.5 py-1 text-xs"
              @click="discardRowDraft('character', char.id, char as unknown as Record<string, unknown>, CHARACTER_FIELDS)"
            >
              放弃
            </button>
            <button
              type="button"
              class="ops-btn-danger px-2.5 py-1 text-xs"
              :disabled="!isItemOverridden('character', char.id, CHARACTER_FIELDS, baseCharMap.get(char.id) as unknown as Record<string, unknown>, char as unknown as Record<string, unknown>)"
              @click="openResetDomainRowModal('character', char.id, char.display_name || getCharacterMeta(char.id).displayName)"
            >
              <RotateCcw class="w-3 h-3" />
              还原默认
            </button>
            <button
              type="button"
              class="ops-btn-gold px-2.5 py-1 text-xs"
              :disabled="Object.keys(computeRowPatch('character', char.id, char as unknown as Record<string, unknown>, CHARACTER_FIELDS)).length === 0"
              @click="openSaveDomainRowModal('character', char.id, char.display_name || getCharacterMeta(char.id).displayName, char as unknown as Record<string, unknown>, CHARACTER_FIELDS)"
            >
              <Save class="w-3 h-3" />
              保存热更
            </button>
          </div>
        </div>

        <div class="grid grid-cols-2 sm:grid-cols-4 lg:grid-cols-8 gap-2.5">
          <div
            v-for="f in CHARACTER_FIELDS"
            :key="f.key"
            class="p-2.5 rounded-lg bg-obsidian border space-y-1.5"
            :class="
              isFieldOverridden('character', char.id, f.key, baseCharMap.get(char.id) as unknown as Record<string, unknown>, char as unknown as Record<string, unknown>)
                ? 'border-gold/50'
                : 'border-border'
            "
          >
            <div class="flex items-center justify-between text-[11px]">
              <span class="text-slate-300 font-medium">{{ f.label }}</span>
              <span v-if="f.unit" class="text-slate-500 font-mono text-[10px]">{{ f.unit }}</span>
            </div>
            <input
              v-model.number="getDraft('character', char.id)[f.key]"
              type="number"
              :step="f.step"
              :min="f.min"
              :max="f.max"
              class="ops-input w-full px-2 py-1 text-xs font-mono tabular-nums text-right"
            />
            <div class="flex items-center justify-between text-[10px] font-mono tabular-nums text-slate-500">
              <span>基线 {{ formatVal(readNumericField(baseCharMap.get(char.id) as unknown as Record<string, unknown>, f.key), f) }}</span>
              <span
                v-if="isFieldOverridden('character', char.id, f.key, baseCharMap.get(char.id) as unknown as Record<string, unknown>, char as unknown as Record<string, unknown>)"
                class="text-gold font-semibold"
              >
                → {{ formatVal(readNumericField(char as unknown as Record<string, unknown>, f.key), f) }}
              </span>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- ==================== TAB 3: WEAPONS (14) ==================== -->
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
            全部 ({{ effWeapons.length }})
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
          按武器类型自适应展示远程/近战 C3 参数
        </div>
      </div>

      <StateBanner
        v-if="!filteredWeapons.length"
        mode="empty"
        title="服务端未返回武器配置域数据"
      />
      <div
        v-for="wpn in filteredWeapons"
        :key="wpn.id"
        class="ops-card p-4 space-y-3.5 transition-colors"
        :class="
          isItemOverridden('weapon', wpn.id, WEAPON_FIELDS, baseWeaponMap.get(wpn.id) as unknown as Record<string, unknown>, wpn as unknown as Record<string, unknown>)
            ? 'border-gold/55'
            : ''
        "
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
                  v-if="wpn.crit_rate !== undefined"
                  class="px-1.5 py-0.5 rounded text-[10px] font-mono tabular-nums bg-gold/10 text-gold/90 border border-gold/30"
                >
                  暴击 {{ formatPct(wpn.crit_rate) }}
                </span>
                <span
                  v-if="!isMeleeWeapon(wpn) && (wpn.bounce_count ?? 0) > 0"
                  class="px-1.5 py-0.5 rounded text-[10px] font-mono bg-energy/15 text-energy border border-energy/40"
                >
                  反弹×{{ wpn.bounce_count }}
                </span>
                <span
                  v-if="!isMeleeWeapon(wpn) && (wpn.homing_turn_rate_deg ?? 0) > 0"
                  class="px-1.5 py-0.5 rounded text-[10px] font-mono bg-healthy/15 text-healthy border border-healthy/40"
                >
                  追踪
                </span>
                <span
                  v-if="isMeleeWeapon(wpn) && wpn.can_destroy_bullets"
                  class="px-1.5 py-0.5 rounded text-[10px] font-mono bg-healthy/15 text-healthy border border-healthy/40"
                >
                  可消弹
                </span>
                <span
                  v-if="isMeleeWeapon(wpn) && (wpn.chain_radius ?? 0) > 0"
                  class="px-1.5 py-0.5 rounded text-[10px] font-mono bg-energy/15 text-energy border border-energy/40"
                >
                  闪电链
                </span>
                <span
                  v-if="isItemOverridden('weapon', wpn.id, WEAPON_FIELDS, baseWeaponMap.get(wpn.id) as unknown as Record<string, unknown>, wpn as unknown as Record<string, unknown>)"
                  class="px-2 py-0.5 rounded text-[10px] font-mono font-bold bg-gold/20 text-gold border border-gold/50"
                >
                  OVERRIDDEN
                </span>
              </div>
              <div v-if="wpn.description" class="text-[11px] text-slate-500 mt-0.5">
                {{ wpn.description }}
              </div>
            </div>
          </div>

          <div class="flex items-center gap-2">
            <button
              v-if="Object.keys(computeRowPatch('weapon', wpn.id, wpn as unknown as Record<string, unknown>, WEAPON_FIELDS)).length > 0"
              type="button"
              class="ops-btn-ghost px-2.5 py-1 text-xs"
              @click="discardRowDraft('weapon', wpn.id, wpn as unknown as Record<string, unknown>, WEAPON_FIELDS)"
            >
              放弃
            </button>
            <button
              type="button"
              class="ops-btn-danger px-2.5 py-1 text-xs"
              :disabled="!isItemOverridden('weapon', wpn.id, WEAPON_FIELDS, baseWeaponMap.get(wpn.id) as unknown as Record<string, unknown>, wpn as unknown as Record<string, unknown>)"
              @click="openResetDomainRowModal('weapon', wpn.id, wpn.display_name || getWeaponMeta(wpn.id).displayName)"
            >
              <RotateCcw class="w-3 h-3" />
              还原默认
            </button>
            <button
              type="button"
              class="ops-btn-gold px-2.5 py-1 text-xs"
              :disabled="Object.keys(computeRowPatch('weapon', wpn.id, wpn as unknown as Record<string, unknown>, WEAPON_FIELDS)).length === 0"
              @click="openSaveDomainRowModal('weapon', wpn.id, wpn.display_name || getWeaponMeta(wpn.id).displayName, wpn as unknown as Record<string, unknown>, WEAPON_FIELDS)"
            >
              <Save class="w-3 h-3" />
              保存热更
            </button>
          </div>
        </div>

        <div class="grid grid-cols-2 sm:grid-cols-4 lg:grid-cols-7 gap-2.5">
          <div
            v-for="f in visibleWeaponFields(wpn)"
            :key="f.key"
            class="p-2.5 rounded-lg bg-obsidian border space-y-1.5"
            :class="
              isFieldOverridden('weapon', wpn.id, f.key, baseWeaponMap.get(wpn.id) as unknown as Record<string, unknown>, wpn as unknown as Record<string, unknown>)
                ? 'border-gold/50'
                : 'border-border'
            "
          >
            <div class="flex items-center justify-between text-[11px]">
              <span class="text-slate-300 font-medium">{{ f.label }}</span>
              <span v-if="f.unit" class="text-slate-500 font-mono text-[10px]">{{ f.unit }}</span>
            </div>
            <button
              v-if="f.kind === 'boolean'"
              type="button"
              class="w-full px-2 py-1 text-xs font-mono rounded border transition-colors"
              :class="
                getDraft('weapon', wpn.id)[f.key]
                  ? 'bg-healthy/20 border-healthy/60 text-healthy font-semibold'
                  : 'bg-panel border-border text-slate-400 hover:text-slate-200'
              "
              @click="setBooleanDraft('weapon', wpn.id, f.key, !Boolean(getDraft('weapon', wpn.id)[f.key]))"
            >
              {{ getDraft('weapon', wpn.id)[f.key] ? '开启' : '关闭' }}
            </button>
            <input
              v-else
              v-model.number="getDraft('weapon', wpn.id)[f.key]"
              type="number"
              :step="f.step"
              :min="f.min"
              :max="f.max"
              class="ops-input w-full px-2 py-1 text-xs font-mono tabular-nums text-right"
            />
            <div class="flex items-center justify-between text-[10px] font-mono tabular-nums text-slate-500">
              <span>基线 {{ formatVal(readFieldValue(baseWeaponMap.get(wpn.id) as unknown as Record<string, unknown>, f), f) }}</span>
              <span
                v-if="isFieldOverridden('weapon', wpn.id, f.key, baseWeaponMap.get(wpn.id) as unknown as Record<string, unknown>, wpn as unknown as Record<string, unknown>)"
                class="text-gold font-semibold"
              >
                → {{ formatVal(readFieldValue(wpn as unknown as Record<string, unknown>, f), f) }}
              </span>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- ==================== TAB 4: ENEMIES & BOSSES (9) ==================== -->
    <div v-else-if="data && activeTab === 'enemy'" class="space-y-3.5">
      <StateBanner
        v-if="!effEnemies.length"
        mode="empty"
        title="服务端未返回怪物配置域数据"
      />
      <div
        v-for="en in effEnemies"
        :key="en.id"
        class="ops-card p-4 space-y-3.5 transition-colors"
        :class="
          isItemOverridden('enemy', en.id, ENEMY_FIELDS, baseEnemyMap.get(en.id) as unknown as Record<string, unknown>, en as unknown as Record<string, unknown>)
            ? 'border-gold/55'
            : en.is_boss || en.id >= 100
              ? 'border-hp/35'
              : ''
        "
      >
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div class="flex items-center gap-3">
            <div
              class="w-10 h-10 rounded-lg border flex items-center justify-center shrink-0"
              :class="
                en.is_boss || en.id >= 100
                  ? 'bg-hp/20 border-hp/50 text-hp'
                  : 'bg-obsidian border-border text-slate-300'
              "
            >
              <Skull class="w-5 h-5" />
            </div>
            <div>
              <div class="flex items-center gap-2">
                <span class="text-sm font-bold text-slate-100">
                  {{ en.display_name || en.name || `怪物 #${en.id}` }}
                </span>
                <code class="text-[11px] font-mono text-slate-500">#{{ en.id }} {{ en.name }}</code>
                <span
                  v-if="en.is_boss || en.id >= 100"
                  class="px-1.5 py-0.5 rounded text-[10px] font-mono font-bold bg-hp/20 text-hp border border-hp/40"
                >
                  BOSS
                </span>
                <span
                  v-if="isItemOverridden('enemy', en.id, ENEMY_FIELDS, baseEnemyMap.get(en.id) as unknown as Record<string, unknown>, en as unknown as Record<string, unknown>)"
                  class="px-2 py-0.5 rounded text-[10px] font-mono font-bold bg-gold/20 text-gold border border-gold/50"
                >
                  OVERRIDDEN
                </span>
              </div>
            </div>
          </div>

          <div class="flex items-center gap-2">
            <button
              v-if="Object.keys(computeRowPatch('enemy', en.id, en as unknown as Record<string, unknown>, ENEMY_FIELDS)).length > 0"
              type="button"
              class="ops-btn-ghost px-2.5 py-1 text-xs"
              @click="discardRowDraft('enemy', en.id, en as unknown as Record<string, unknown>, ENEMY_FIELDS)"
            >
              放弃
            </button>
            <button
              type="button"
              class="ops-btn-danger px-2.5 py-1 text-xs"
              :disabled="!isItemOverridden('enemy', en.id, ENEMY_FIELDS, baseEnemyMap.get(en.id) as unknown as Record<string, unknown>, en as unknown as Record<string, unknown>)"
              @click="openResetDomainRowModal('enemy', en.id, en.display_name || en.name || `怪物 #${en.id}`)"
            >
              <RotateCcw class="w-3 h-3" />
              还原默认
            </button>
            <button
              type="button"
              class="ops-btn-gold px-2.5 py-1 text-xs"
              :disabled="Object.keys(computeRowPatch('enemy', en.id, en as unknown as Record<string, unknown>, ENEMY_FIELDS)).length === 0"
              @click="openSaveDomainRowModal('enemy', en.id, en.display_name || en.name || `怪物 #${en.id}`, en as unknown as Record<string, unknown>, ENEMY_FIELDS)"
            >
              <Save class="w-3 h-3" />
              保存热更
            </button>
          </div>
        </div>

        <div class="grid grid-cols-2 sm:grid-cols-5 gap-2.5">
          <div
            v-for="f in ENEMY_FIELDS"
            :key="f.key"
            class="p-2.5 rounded-lg bg-obsidian border space-y-1.5"
            :class="
              isFieldOverridden('enemy', en.id, f.key, baseEnemyMap.get(en.id) as unknown as Record<string, unknown>, en as unknown as Record<string, unknown>)
                ? 'border-gold/50'
                : 'border-border'
            "
          >
            <div class="flex items-center justify-between text-[11px]">
              <span class="text-slate-300 font-medium">{{ f.label }}</span>
              <span v-if="f.unit" class="text-slate-500 font-mono text-[10px]">{{ f.unit }}</span>
            </div>
            <input
              v-model.number="getDraft('enemy', en.id)[f.key]"
              type="number"
              :step="f.step"
              :min="f.min"
              class="ops-input w-full px-2 py-1 text-xs font-mono tabular-nums text-right"
            />
            <div class="flex items-center justify-between text-[10px] font-mono tabular-nums text-slate-500">
              <span>基线 {{ formatVal(readNumericField(baseEnemyMap.get(en.id) as unknown as Record<string, unknown>, f.key), f) }}</span>
              <span
                v-if="isFieldOverridden('enemy', en.id, f.key, baseEnemyMap.get(en.id) as unknown as Record<string, unknown>, en as unknown as Record<string, unknown>)"
                class="text-gold font-semibold"
              >
                → {{ formatVal(readNumericField(en as unknown as Record<string, unknown>, f.key), f) }}
              </span>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- ==================== TAB 5: ITEMS & SHOP ==================== -->
    <div v-else-if="data && activeTab === 'item'" class="space-y-3.5">
      <StateBanner
        v-if="!effItems.length"
        mode="empty"
        title="服务端未返回道具与商店配置域数据"
      />
      <div class="grid grid-cols-1 lg:grid-cols-2 gap-3.5">
        <div
          v-for="it in effItems"
          :key="it.id"
          class="ops-card p-4 space-y-3 transition-colors"
          :class="
            isItemOverridden('item', it.id, ITEM_FIELDS, baseItemMap.get(it.id) as unknown as Record<string, unknown>, it as unknown as Record<string, unknown>)
              ? 'border-gold/55'
              : ''
          "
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
                  <span
                    v-if="isItemOverridden('item', it.id, ITEM_FIELDS, baseItemMap.get(it.id) as unknown as Record<string, unknown>, it as unknown as Record<string, unknown>)"
                    class="px-1.5 py-0.5 rounded text-[10px] font-mono font-bold bg-gold/20 text-gold border border-gold/50 shrink-0"
                  >
                    OVERRIDDEN
                  </span>
                </div>
                <div class="text-[11px] font-mono text-slate-500">{{ it.name }}</div>
              </div>
            </div>

            <div class="flex items-center gap-1.5 shrink-0">
              <button
                type="button"
                class="ops-btn-danger px-2 py-1 text-xs"
                :disabled="!isItemOverridden('item', it.id, ITEM_FIELDS, baseItemMap.get(it.id) as unknown as Record<string, unknown>, it as unknown as Record<string, unknown>)"
                @click="openResetDomainRowModal('item', it.id, it.display_name || it.name || `道具 #${it.id}`)"
              >
                <RotateCcw class="w-3 h-3" />
                还原
              </button>
              <button
                type="button"
                class="ops-btn-gold px-2.5 py-1 text-xs"
                :disabled="Object.keys(computeRowPatch('item', it.id, it as unknown as Record<string, unknown>, ITEM_FIELDS)).length === 0"
                @click="openSaveDomainRowModal('item', it.id, it.display_name || it.name || `道具 #${it.id}`, it as unknown as Record<string, unknown>, ITEM_FIELDS)"
              >
                <Save class="w-3 h-3" />
                保存热更
              </button>
            </div>
          </div>

          <div class="grid grid-cols-3 gap-2">
            <div
              v-for="f in ITEM_FIELDS"
              :key="f.key"
              class="p-2 rounded-lg bg-obsidian border space-y-1"
              :class="
                isFieldOverridden('item', it.id, f.key, baseItemMap.get(it.id) as unknown as Record<string, unknown>, it as unknown as Record<string, unknown>)
                  ? 'border-gold/50'
                  : 'border-border'
              "
            >
              <div class="text-[11px] text-slate-300 font-medium">{{ f.label }}</div>
              <input
                v-model.number="getDraft('item', it.id)[f.key]"
                type="number"
                :step="f.step"
                :min="f.min"
                class="ops-input w-full px-2 py-1 text-xs font-mono tabular-nums text-right"
              />
              <div class="flex items-center justify-between text-[10px] font-mono tabular-nums text-slate-500">
                <span>基线 {{ formatVal(readNumericField(baseItemMap.get(it.id) as unknown as Record<string, unknown>, f.key), f) }}</span>
                <span
                  v-if="isFieldOverridden('item', it.id, f.key, baseItemMap.get(it.id) as unknown as Record<string, unknown>, it as unknown as Record<string, unknown>)"
                  class="text-gold font-semibold"
                >
                  → {{ formatVal(readNumericField(it as unknown as Record<string, unknown>, f.key), f) }}
                </span>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Confirm Reason Modal for all PUT / DELETE / RESET ALL actions -->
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
        <div class="text-[11px] font-sans text-slate-400 mb-1">本次热更字段变更预览：</div>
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
