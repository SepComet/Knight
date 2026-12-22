<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { AlertTriangle, ShieldAlert, X } from 'lucide-vue-next'
import { REASON_CHIPS } from '@/constants/gameMeta'

const props = withDefaults(
  defineProps<{
    open: boolean
    title: string
    description?: string
    confirmLabel?: string
    danger?: boolean
    loading?: boolean
    chips?: string[]
    initialReason?: string
    disabledConfirm?: boolean
  }>(),
  {
    confirmLabel: '确认执行',
    danger: false,
    loading: false,
    disabledConfirm: false,
  },
)

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'confirm', reason: string): void
}>()

const reason = ref('')

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      reason.value = props.initialReason ?? ''
    }
  },
)

const activeChips = computed(() => (props.chips && props.chips.length > 0 ? props.chips : REASON_CHIPS))
const canSubmit = computed(() => reason.value.trim().length > 0 && !props.loading && !props.disabledConfirm)

function handleSubmit() {
  if (!canSubmit.value) return
  emit('confirm', reason.value.trim())
}
</script>

<template>
  <Teleport to="body">
    <Transition
      enter-active-class="transition duration-150 ease-out"
      enter-from-class="opacity-0"
      enter-to-class="opacity-100"
      leave-active-class="transition duration-100 ease-in"
      leave-from-class="opacity-100"
      leave-to-class="opacity-0"
    >
      <div
        v-if="open"
        class="fixed inset-0 z-[70] bg-black/75 backdrop-blur-[2px] flex items-center justify-center p-4"
        @click.self="!loading && emit('close')"
      >
        <div class="w-full max-w-lg bg-panel border border-border rounded-xl shadow-tactical overflow-hidden">
          <div class="flex items-center justify-between px-5 py-4 border-b border-border bg-obsidian/70">
            <div class="flex items-center gap-2.5">
              <ShieldAlert v-if="danger" class="w-5 h-5 text-hp shrink-0" />
              <AlertTriangle v-else class="w-5 h-5 text-gold shrink-0" />
              <h3 class="text-base font-semibold text-slate-100">{{ title }}</h3>
            </div>
            <button
              type="button"
              :disabled="loading"
              class="p-1 text-slate-400 hover:text-slate-100 rounded"
              @click="emit('close')"
            >
              <X class="w-4 h-4" />
            </button>
          </div>

          <form class="p-5 space-y-4" @submit.prevent="handleSubmit">
            <p v-if="description" class="text-sm text-slate-300 leading-relaxed">
              {{ description }}
            </p>

            <slot />

            <div class="space-y-2">
              <div class="flex items-center justify-between">
                <label class="text-xs font-medium text-slate-300">
                  操作原因 <span class="text-hp">*</span>
                  <span class="text-slate-500 font-normal ml-1">（写入 admin_audit_logs）</span>
                </label>
                <span class="text-[11px] font-mono tabular-nums text-slate-500">
                  {{ reason.trim().length }}/200
                </span>
              </div>

              <input
                v-model="reason"
                type="text"
                maxlength="200"
                required
                placeholder="请输入本次写操作原因，例如：测试发放 / 平衡性热调 / 异常卡死清理"
                class="ops-input w-full"
              />

              <div class="flex flex-wrap gap-1.5 pt-0.5">
                <button
                  v-for="chip in activeChips"
                  :key="chip"
                  type="button"
                  class="px-2 py-0.5 rounded text-xs border transition-colors"
                  :class="
                    reason.trim() === chip
                      ? 'border-gold bg-gold/20 text-gold'
                      : 'border-border bg-obsidian text-slate-400 hover:text-slate-200 hover:border-slate-500'
                  "
                  @click="reason = chip"
                >
                  {{ chip }}
                </button>
              </div>
            </div>

            <div class="flex items-center justify-end gap-2.5 pt-2 border-t border-border">
              <button
                type="button"
                class="ops-btn-ghost"
                :disabled="loading"
                @click="emit('close')"
              >
                取消
              </button>
              <button
                type="submit"
                :disabled="!canSubmit"
                :class="danger ? 'ops-btn bg-hp text-white hover:bg-red-500 font-semibold' : 'ops-btn-gold'"
              >
                {{ loading ? '执行中...' : confirmLabel }}
              </button>
            </div>
          </form>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>
