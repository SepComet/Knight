<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import {
  ArrowRight,
  Coins,
  Layers,
  RefreshCw,
  RotateCcw,
  Save,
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
import type { AdminConfigResponse, RuntimeGlobalParams } from '@/types/admin'
import StateBanner from '@/components/common/StateBanner.vue'
import ConfirmReasonModal from '@/components/common/ConfirmReasonModal.vue'

const auth = useAuthStore()
const toast = useToastStore()

const loading = ref(true)
const errorMsg = ref('')
const data = ref<AdminConfigResponse | null>(null)

const form = reactive({
  min_players: 1,
  coin_multiplier: 1.0,
})

const saveModalOpen = ref(false)
const resetModalOpen = ref(false)
const submitting = ref(false)

async function loadConfig() {
  loading.value = true
  errorMsg.value = ''
  try {
    const res = await getRuntimeConfig()
    data.value = res
    form.min_players = res.effective.runtime.min_players
    form.coin_multiplier = res.effective.runtime.coin_multiplier
    if (auth.me) {
      auth.me.config_version = res.config_version
    }
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : '加载运行时配置失败'
  } finally {
    loading.value = false
  }
}

const baseMinPlayers = computed(() => data.value?.base?.runtime?.min_players ?? 1)
const baseCoinMultiplier = computed(() => data.value?.base?.runtime?.coin_multiplier ?? 1.0)

const effectiveMinPlayers = computed(() => data.value?.effective?.runtime?.min_players ?? 1)
const effectiveCoinMultiplier = computed(() => data.value?.effective?.runtime?.coin_multiplier ?? 1.0)

const isMinPlayersOverridden = computed(() => {
  return effectiveMinPlayers.value !== baseMinPlayers.value
})

const isCoinMultOverridden = computed(() => {
  return Math.abs(effectiveCoinMultiplier.value - baseCoinMultiplier.value) > 1e-6
})

const hasAnyOverride = computed(() => isMinPlayersOverridden.value || isCoinMultOverridden.value)

const hasFormChanges = computed(() => {
  if (!data.value) return false
  return (
    form.min_players !== effectiveMinPlayers.value ||
    Math.abs(form.coin_multiplier - effectiveCoinMultiplier.value) > 1e-6
  )
})

const validationError = computed(() => {
  if (!Number.isInteger(form.min_players) || form.min_players < 1 || form.min_players > 4) {
    return 'min_players 必须为 1 ~ 4 之间的整数'
  }
  if (
    typeof form.coin_multiplier !== 'number' ||
    !Number.isFinite(form.coin_multiplier) ||
    form.coin_multiplier < 0.1 ||
    form.coin_multiplier > 10.0
  ) {
    return 'coin_multiplier 必须在 0.1 ~ 10.0 之间'
  }
  return ''
})

async function handleSave(reason: string) {
  if (validationError.value) {
    toast.error(validationError.value)
    return
  }
  const patch: Partial<RuntimeGlobalParams> = {}
  if (form.min_players !== effectiveMinPlayers.value) {
    patch.min_players = form.min_players
  }
  if (Math.abs(form.coin_multiplier - effectiveCoinMultiplier.value) > 1e-6) {
    patch.coin_multiplier = Number(form.coin_multiplier.toFixed(2))
  }
  if (Object.keys(patch).length === 0) {
    saveModalOpen.value = false
    return
  }
  submitting.value = true
  try {
    const res = await updateRuntimeGlobalConfig({
      patch,
      reason,
    })
    toast.success(`运行时参数热更成功（Config v${res.config_version}）`)
    saveModalOpen.value = false
    await loadConfig()
  } catch (err) {
    toast.error(err instanceof Error ? err.message : '保存运行时参数失败')
  } finally {
    submitting.value = false
  }
}

async function handleReset(reason: string) {
  submitting.value = true
  try {
    const res = await resetRuntimeGlobalConfig(reason)
    toast.success(`已还原全部运行时参数为 Luban 默认基线（Config v${res.config_version}）`)
    resetModalOpen.value = false
    await loadConfig()
  } catch (err) {
    toast.error(err instanceof Error ? err.message : '还原默认配置失败')
  } finally {
    submitting.value = false
  }
}

onMounted(loadConfig)
</script>

<template>
  <div class="space-y-5">
    <!-- Header -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-bold text-slate-100 flex items-center gap-2">
          <Sliders class="w-5 h-5 text-gold" />
          <span>运行时参数热更（Runtime Config）</span>
        </h1>
        <p class="text-xs text-slate-400 mt-0.5">
          基于「Luban 基线 + MySQL 覆盖层」合并模型；热更后新开对局与大厅立即生效，服务端重启不丢失
        </p>
      </div>

      <div class="flex items-center gap-2">
        <div
          v-if="data"
          class="px-3 py-1.5 rounded-md bg-panel border border-border text-xs font-mono tabular-nums flex items-center gap-2"
        >
          <Layers class="w-3.5 h-3.5 text-gems" />
          <span class="text-slate-400">Config Version</span>
          <span class="text-gems font-bold">v{{ data.config_version }}</span>
        </div>

        <button type="button" class="ops-btn-ghost text-xs" :disabled="loading" @click="loadConfig">
          <RefreshCw class="w-3.5 h-3.5" :class="loading ? 'animate-spin' : ''" />
          刷新
        </button>
      </div>
    </div>

    <StateBanner v-if="loading && !data" mode="loading" />
    <StateBanner v-else-if="errorMsg && !data" mode="error" :title="errorMsg" @retry="loadConfig" />

    <div v-else-if="data" class="space-y-4">
      <!-- Scope Status Bar -->
      <div class="ops-card p-4 flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-3 text-xs">
          <span class="px-2 py-0.5 rounded bg-obsidian border border-border font-mono text-energy">
            scope: runtime / key: global
          </span>
          <span
            v-if="hasAnyOverride"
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
          :disabled="!hasAnyOverride"
          @click="resetModalOpen = true"
        >
          <RotateCcw class="w-3.5 h-3.5" />
          一键还原为 Luban 默认值
        </button>
      </div>

      <!-- Parameter Cards -->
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

          <!-- Base vs Effective Diff Strip -->
          <div class="p-3 rounded-lg bg-obsidian border border-border flex items-center justify-between text-xs font-mono tabular-nums">
            <div>
              <span class="text-slate-500">Luban 基线：</span>
              <span class="text-slate-300 font-semibold">{{ baseMinPlayers }}</span>
            </div>
            <ArrowRight class="w-3.5 h-3.5 text-slate-600" />
            <div>
              <span class="text-slate-500">当前生效：</span>
              <span :class="isMinPlayersOverridden ? 'text-gold font-bold' : 'text-healthy font-semibold'">
                {{ effectiveMinPlayers }}
              </span>
            </div>
          </div>

          <!-- Input Selector -->
          <div class="flex items-center justify-between gap-3">
            <div class="grid grid-cols-4 gap-2 flex-1">
              <button
                v-for="n in [1, 2, 3, 4]"
                :key="n"
                type="button"
                class="py-2 rounded-md text-xs font-mono tabular-nums border transition-colors"
                :class="
                  form.min_players === n
                    ? 'bg-gold text-obsidian border-gold font-bold'
                    : 'bg-obsidian border-border text-slate-300 hover:border-slate-500'
                "
                @click="form.min_players = n"
              >
                {{ n }} 人
              </button>
            </div>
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

          <!-- Base vs Effective Diff Strip -->
          <div class="p-3 rounded-lg bg-obsidian border border-border flex items-center justify-between text-xs font-mono tabular-nums">
            <div>
              <span class="text-slate-500">Luban 基线：</span>
              <span class="text-slate-300 font-semibold">{{ baseCoinMultiplier.toFixed(2) }}x</span>
            </div>
            <ArrowRight class="w-3.5 h-3.5 text-slate-600" />
            <div>
              <span class="text-slate-500">当前生效：</span>
              <span :class="isCoinMultOverridden ? 'text-gold font-bold' : 'text-healthy font-semibold'">
                {{ effectiveCoinMultiplier.toFixed(2) }}x
              </span>
            </div>
          </div>

          <!-- Slider & Quick Multiplier Chips -->
          <div class="space-y-2.5">
            <div class="flex items-center gap-3">
              <input
                v-model.number="form.coin_multiplier"
                type="range"
                min="0.1"
                max="10"
                step="0.1"
                class="flex-1 accent-gems"
              />
              <input
                v-model.number="form.coin_multiplier"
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
                  Math.abs(form.coin_multiplier - mult) < 1e-6
                    ? 'bg-gems/25 border-gems text-purple-200 font-semibold'
                    : 'bg-obsidian border-border text-slate-400 hover:text-slate-200'
                "
                @click="form.coin_multiplier = mult"
              >
                {{ mult.toFixed(1) }}x
              </button>
            </div>
          </div>
        </div>
      </div>

      <!-- Footer Action Bar -->
      <div class="ops-card p-4 flex flex-wrap items-center justify-between gap-3">
        <div class="text-xs">
          <span v-if="validationError" class="text-hp font-medium">{{ validationError }}</span>
          <span v-else-if="hasFormChanges" class="text-gold">
            检测到未提交的参数修改：min_players={{ form.min_players }}, coin_multiplier={{ form.coin_multiplier }}x
          </span>
          <span v-else class="text-slate-500">
            表单值与当前生效配置一致
          </span>
        </div>

        <div class="flex items-center gap-2">
          <button
            type="button"
            class="ops-btn-ghost text-xs"
            :disabled="!hasFormChanges"
            @click="loadConfig"
          >
            放弃修改
          </button>
          <button
            type="button"
            class="ops-btn-gold text-xs"
            :disabled="!hasFormChanges || Boolean(validationError)"
            @click="saveModalOpen = true"
          >
            <Save class="w-3.5 h-3.5" />
            保存并原子热更
          </button>
        </div>
      </div>
    </div>

    <!-- Save Modal -->
    <ConfirmReasonModal
      :open="saveModalOpen"
      title="确认热更运行时参数"
      :description="`将更新 min_players=${form.min_players}，coin_multiplier=${form.coin_multiplier}x，持久化写入 runtime_config_overrides 并立即生效。`"
      confirm-label="确认热更"
      :loading="submitting"
      :chips="['平衡性热调', '活动双倍蓝币开启', '单人测试调优']"
      @close="saveModalOpen = false"
      @confirm="handleSave"
    />

    <!-- Reset Modal -->
    <ConfirmReasonModal
      :open="resetModalOpen"
      title="还原为 Luban 默认基线"
      :description="`将删除 runtime/global 覆盖记录，恢复 min_players=${baseMinPlayers} 与 coin_multiplier=${baseCoinMultiplier}x。`"
      confirm-label="确认还原默认"
      danger
      :loading="submitting"
      :chips="['活动结束还原', '平衡性回滚', '测试还原默认']"
      @close="resetModalOpen = false"
      @confirm="handleReset"
    />
  </div>
</template>
