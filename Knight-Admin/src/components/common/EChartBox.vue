<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import * as echarts from 'echarts'
import type { ECharts, EChartsOption } from 'echarts'

const props = withDefaults(
  defineProps<{
    option: EChartsOption
    height?: string
  }>(),
  {
    height: '260px',
  },
)

const containerRef = ref<HTMLElement | null>(null)
let chart: ECharts | null = null
let resizeObserver: ResizeObserver | null = null

function renderChart() {
  if (!chart) return
  chart.setOption(props.option, { notMerge: true, lazyUpdate: true })
}

onMounted(() => {
  if (!containerRef.value) return
  chart = echarts.init(containerRef.value, undefined, { renderer: 'canvas' })
  renderChart()

  resizeObserver = new ResizeObserver(() => {
    chart?.resize()
  })
  resizeObserver.observe(containerRef.value)
})

watch(
  () => props.option,
  () => {
    renderChart()
  },
  { deep: true },
)

onUnmounted(() => {
  resizeObserver?.disconnect()
  resizeObserver = null
  chart?.dispose()
  chart = null
})

function getDataURL(opts?: {
  type?: 'png' | 'jpeg'
  pixelRatio?: number
  backgroundColor?: string
}): string | null {
  if (!chart) return null
  return chart.getDataURL({
    type: opts?.type ?? 'png',
    pixelRatio: opts?.pixelRatio ?? 2,
    backgroundColor: opts?.backgroundColor ?? '#161B22',
  })
}

defineExpose({ getDataURL })
</script>

<template>
  <div ref="containerRef" class="w-full" :style="{ height }" />
</template>
