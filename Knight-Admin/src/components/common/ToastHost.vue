<script setup lang="ts">
import { AlertCircle, AlertTriangle, CheckCircle2, Info, X } from 'lucide-vue-next'
import { useToastStore } from '@/stores/toast'

const toast = useToastStore()

function toneClass(type: string) {
  switch (type) {
    case 'success':
      return 'border-healthy/60 bg-panel text-healthy'
    case 'error':
      return 'border-hp/60 bg-panel text-hp'
    case 'warning':
      return 'border-gold/60 bg-panel text-gold'
    default:
      return 'border-shield/60 bg-panel text-shield'
  }
}
</script>

<template>
  <div class="fixed bottom-4 right-4 z-[80] flex flex-col gap-2 max-w-sm w-full pointer-events-none">
    <TransitionGroup
      enter-active-class="transition duration-200 ease-out"
      enter-from-class="opacity-0 translate-y-2"
      enter-to-class="opacity-100 translate-y-0"
      leave-active-class="transition duration-150 ease-in"
      leave-from-class="opacity-100 translate-y-0"
      leave-to-class="opacity-0 translate-x-4"
    >
      <div
        v-for="item in toast.items"
        :key="item.id"
        class="pointer-events-auto flex items-start gap-2.5 px-3.5 py-2.5 rounded-lg border shadow-tactical text-sm"
        :class="toneClass(item.type)"
      >
        <CheckCircle2 v-if="item.type === 'success'" class="w-4 h-4 shrink-0 mt-0.5" />
        <AlertCircle v-else-if="item.type === 'error'" class="w-4 h-4 shrink-0 mt-0.5" />
        <AlertTriangle v-else-if="item.type === 'warning'" class="w-4 h-4 shrink-0 mt-0.5" />
        <Info v-else class="w-4 h-4 shrink-0 mt-0.5" />
        <span class="flex-1 text-slate-100 leading-snug break-words">{{ item.message }}</span>
        <button
          type="button"
          class="text-slate-400 hover:text-slate-200 shrink-0"
          @click="toast.remove(item.id)"
        >
          <X class="w-4 h-4" />
        </button>
      </div>
    </TransitionGroup>
  </div>
</template>
