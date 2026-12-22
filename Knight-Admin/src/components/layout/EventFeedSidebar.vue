<script setup lang="ts">
import { Pause, Play, Radio, Trash2, X } from 'lucide-vue-next'
import { useStreamStore } from '@/stores/stream'
import { formatTimeOnly } from '@/utils/format'

defineEmits<{
  (e: 'close'): void
}>()

const stream = useStreamStore()

function badgeTone(type: string): string {
  const lower = type.toLowerCase()
  if (lower.includes('ban') || lower.includes('error') || lower.includes('defeat') || lower.includes('close')) {
    return 'text-hp bg-hp/15 border-hp/30'
  }
  if (lower.includes('victory') || lower.includes('login') || lower.includes('join')) {
    return 'text-healthy bg-healthy/15 border-healthy/30'
  }
  if (lower.includes('netem') || lower.includes('config') || lower.includes('coin')) {
    return 'text-gold bg-gold/15 border-gold/30'
  }
  if (lower.includes('match') || lower.includes('room') || lower.includes('battle')) {
    return 'text-shield bg-shield/15 border-shield/30'
  }
  return 'text-energy bg-energy/15 border-energy/30'
}
</script>

<template>
  <aside class="w-72 shrink-0 bg-panel border-l border-border flex flex-col h-full">
    <div class="px-3.5 py-3 border-b border-border flex items-center justify-between bg-obsidian/50">
      <div class="flex items-center gap-2">
        <Radio
          class="w-4 h-4"
          :class="stream.status === 'connected' ? 'text-healthy animate-pulse' : 'text-slate-500'"
        />
        <span class="text-xs font-semibold tracking-wide text-slate-200">实时战报流</span>
      </div>
      <div class="flex items-center gap-1">
        <button
          type="button"
          class="p-1 rounded text-slate-400 hover:text-slate-100 hover:bg-panel-elevated"
          :title="stream.feedPaused ? '恢复接收' : '暂停滚动'"
          @click="stream.feedPaused = !stream.feedPaused"
        >
          <Play v-if="stream.feedPaused" class="w-3.5 h-3.5 text-gold" />
          <Pause v-else class="w-3.5 h-3.5" />
        </button>
        <button
          type="button"
          class="p-1 rounded text-slate-400 hover:text-hp hover:bg-panel-elevated"
          title="清空战报"
          @click="stream.clearEvents()"
        >
          <Trash2 class="w-3.5 h-3.5" />
        </button>
        <button
          type="button"
          class="p-1 rounded text-slate-400 hover:text-slate-100 hover:bg-panel-elevated"
          title="折叠战报栏"
          @click="$emit('close')"
        >
          <X class="w-3.5 h-3.5" />
        </button>
      </div>
    </div>

    <div
      v-if="stream.feedPaused"
      class="px-3 py-1.5 bg-gold/15 border-b border-gold/30 text-[11px] text-gold flex items-center justify-between"
    >
      <span>已暂停实时战报入队</span>
      <button type="button" class="underline" @click="stream.feedPaused = false">恢复</button>
    </div>

    <div class="flex-1 overflow-y-auto p-3 space-y-2">
      <div
        v-if="stream.events.length === 0"
        class="py-12 px-4 text-center text-xs text-slate-500 border border-dashed border-border rounded-lg"
      >
        <p>等待服务端 event.Bus 推送...</p>
        <p class="mt-1 text-[11px] text-slate-600 font-mono">
          SSE: {{ stream.status }}
        </p>
      </div>

      <div
        v-for="ev in stream.events"
        :key="ev.id"
        class="p-2.5 rounded-lg bg-obsidian/80 border border-border/80 hover:border-slate-600 transition-colors"
      >
        <div class="flex items-center justify-between gap-2 mb-1">
          <span
            class="px-1.5 py-0.5 rounded text-[10px] font-mono border truncate max-w-[140px]"
            :class="badgeTone(ev.type)"
          >
            {{ ev.type }}
          </span>
          <span class="text-[11px] font-mono tabular-nums text-slate-500 shrink-0">
            {{ formatTimeOnly(ev.ts) }}
          </span>
        </div>
        <p class="text-xs text-slate-200 leading-relaxed break-words">
          {{ ev.summary }}
        </p>
      </div>
    </div>
  </aside>
</template>
