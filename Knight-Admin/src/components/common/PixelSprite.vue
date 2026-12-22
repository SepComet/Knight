<script setup lang="ts">
import { ref } from 'vue'

defineProps<{
  src: string
  alt: string
  size?: number
  rounded?: boolean
}>()

const failed = ref(false)
</script>

<template>
  <img
    v-if="!failed"
    :src="src"
    :alt="alt"
    :style="{ width: `${size ?? 24}px`, height: `${size ?? 24}px` }"
    class="pixelated object-contain shrink-0 select-none"
    :class="rounded ? 'rounded' : ''"
    @error="failed = true"
  />
  <span
    v-else
    :style="{ width: `${size ?? 24}px`, height: `${size ?? 24}px` }"
    class="inline-flex items-center justify-center rounded bg-obsidian border border-border text-[10px] font-mono text-slate-400 shrink-0"
  >
    {{ alt.slice(0, 2) }}
  </span>
</template>
