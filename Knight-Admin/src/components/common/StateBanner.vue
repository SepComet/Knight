<script setup lang="ts">
import { AlertTriangle, Inbox, Loader2, RefreshCw } from 'lucide-vue-next'

defineProps<{
  mode: 'loading' | 'error' | 'empty'
  title?: string
  description?: string
  compact?: boolean
}>()

defineEmits<{
  (e: 'retry'): void
}>()
</script>

<template>
  <div
    class="flex flex-col items-center justify-center text-center rounded-lg border border-dashed border-border bg-obsidian/50"
    :class="compact ? 'py-6 px-4' : 'py-12 px-6'"
  >
    <Loader2
      v-if="mode === 'loading'"
      class="w-6 h-6 text-gold animate-spin mb-2"
    />
    <AlertTriangle
      v-else-if="mode === 'error'"
      class="w-6 h-6 text-hp mb-2"
    />
    <Inbox
      v-else
      class="w-6 h-6 text-slate-500 mb-2"
    />

    <p
      class="text-sm font-medium"
      :class="mode === 'error' ? 'text-hp' : 'text-slate-300'"
    >
      {{
        title ||
        (mode === 'loading'
          ? '正在同步权威数据...'
          : mode === 'error'
            ? '数据加载失败'
            : '暂无记录')
      }}
    </p>
    <p v-if="description" class="text-xs text-slate-500 mt-1 max-w-md">
      {{ description }}
    </p>
    <button
      v-if="mode === 'error'"
      type="button"
      class="ops-btn-ghost mt-3 text-xs"
      @click="$emit('retry')"
    >
      <RefreshCw class="w-3.5 h-3.5" />
      重试
    </button>
  </div>
</template>
