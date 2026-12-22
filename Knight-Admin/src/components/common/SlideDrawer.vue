<script setup lang="ts">
import { onMounted, onUnmounted, watch } from 'vue'
import { X } from 'lucide-vue-next'

const props = withDefaults(
  defineProps<{
    open: boolean
    title: string
    subtitle?: string
    widthClass?: string
  }>(),
  {
    widthClass: 'max-w-3xl',
  },
)

const emit = defineEmits<{
  (e: 'close'): void
}>()

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && props.open) {
    emit('close')
  }
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onUnmounted(() => window.removeEventListener('keydown', onKeydown))

watch(
  () => props.open,
  (val) => {
    document.body.style.overflow = val ? 'hidden' : ''
  },
)
</script>

<template>
  <Teleport to="body">
    <Transition
      enter-active-class="transition duration-200 ease-out"
      enter-from-class="opacity-0"
      enter-to-class="opacity-100"
      leave-active-class="transition duration-150 ease-in"
      leave-from-class="opacity-100"
      leave-to-class="opacity-0"
    >
      <div
        v-if="open"
        class="fixed inset-0 z-50 bg-black/65 backdrop-blur-[2px] flex justify-end"
        @click.self="emit('close')"
      >
        <div
          class="w-full h-full bg-panel border-l border-border shadow-tactical flex flex-col"
          :class="widthClass"
        >
          <div class="flex items-center justify-between px-5 py-4 border-b border-border bg-obsidian/60 shrink-0">
            <div class="min-w-0">
              <h2 class="text-base font-semibold text-slate-100 truncate">{{ title }}</h2>
              <p v-if="subtitle" class="text-xs text-slate-400 font-mono tabular-nums mt-0.5 truncate">
                {{ subtitle }}
              </p>
            </div>
            <div class="flex items-center gap-2 ml-4 shrink-0">
              <slot name="header-actions" />
              <button
                type="button"
                class="p-1.5 rounded-md text-slate-400 hover:text-slate-100 hover:bg-panel-elevated border border-transparent hover:border-border transition-colors"
                title="关闭 (ESC)"
                @click="emit('close')"
              >
                <X class="w-4 h-4" />
              </button>
            </div>
          </div>

          <div class="flex-1 overflow-y-auto p-5">
            <slot />
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>
