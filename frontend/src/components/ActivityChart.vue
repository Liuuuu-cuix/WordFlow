<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { init, use, graphic, type ECharts } from 'echarts/core'
import { BarChart, LineChart } from 'echarts/charts'
import { GridComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import type { DailyCount } from '../api'

use([BarChart, LineChart, GridComponent, TooltipComponent, CanvasRenderer])

const props = defineProps<{ daily: DailyCount[] }>()
const span = ref(14)
const recent = computed(() => props.daily.slice(-span.value))
const chartEl = ref<HTMLDivElement>()
let chart: ECharts | undefined
const observer = new ResizeObserver(() => chart?.resize())

function render() {
  if (!chartEl.value) return
  chart ??= init(chartEl.value)
  chart.setOption({
    animationDuration: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 0 : 400,
    grid: { left: 8, right: 10, top: 16, bottom: 0, containLabel: true },
    tooltip: {
      trigger: 'axis', confine: true, renderMode: 'richText', borderWidth: 0,
      backgroundColor: '#314553', textStyle: { color: '#fff' }, padding: 12,
      axisPointer: { type: 'shadow', shadowStyle: { color: '#eff8fc' } },
    },
    xAxis: {
      type: 'category',
      data: recent.value.map(d => d.date.slice(5).replace('-', '/')),
      axisLine: { lineStyle: { color: '#e8edf0' } }, axisTick: { show: false },
      axisLabel: {
        color: '#788997', margin: 12, hideOverlap: true,
        interval: (index: number) => span.value === 7 || (recent.value.length - index) % 2 === 1,
      },
    },
    yAxis: {
      type: 'value', minInterval: 1, splitNumber: 4,
      axisLabel: { color: '#788997', margin: 14 },
      splitLine: { lineStyle: { color: '#e1e8ec', type: 'dashed' } },
    },
    series: [
      {
        name: '新增单词', type: 'bar', data: recent.value.map(d => d.learned), barMaxWidth: 24,
        itemStyle: { color: '#77d538', borderRadius: [6, 6, 0, 0] },
      },
      {
        name: '复习次数', type: 'line', data: recent.value.map(d => d.reviewed), smooth: .35,
        lineStyle: { width: 3, color: '#1cb0f6' }, symbol: 'circle', symbolSize: 8,
        itemStyle: { color: '#1cb0f6', borderColor: 'white', borderWidth: 2 },
        areaStyle: { color: new graphic.LinearGradient(0, 0, 0, 1, [
          { offset: 0, color: '#1cb0f633' }, { offset: 1, color: '#1cb0f600' },
        ]) },
      },
    ],
  })
}

onMounted(() => {
  render()
  if (chartEl.value) observer.observe(chartEl.value)
})
watch(recent, render)
onBeforeUnmount(() => {
  observer.disconnect()
  chart?.dispose()
})
</script>

<template>
  <div class="section-heading">
    <h2>学习趋势</h2>
    <div class="segments" role="group" aria-label="统计周期">
      <button type="button" v-for="days in [7, 14]" :key="days" :aria-pressed="span === days" @click="span = days">
        近 {{ days }} 天
      </button>
    </div>
  </div>
  <div class="legend"><span>新增单词</span><span>复习次数</span></div>
  <div ref="chartEl" class="chart" role="img" :aria-label="`近 ${span} 天新增单词和复习次数`" />
  <details class="records">
    <summary>查看每日数据</summary>
    <table>
      <thead><tr><th>日期</th><th>新增单词</th><th>复习次数</th></tr></thead>
      <tbody>
        <tr v-for="day in recent" :key="day.date">
          <th>{{ day.date }}</th><td>{{ day.learned }}</td><td>{{ day.reviewed }}</td>
        </tr>
      </tbody>
    </table>
  </details>
</template>

<style scoped>
.section-heading { margin-bottom: 8px; }
.segments button { font-size: 13px; padding: 5px 12px; }
.legend, .legend span { display: flex; align-items: center; }
.legend { gap: 22px; font-size: 13px; line-height: 24px; color: var(--body); }
.legend span { gap: 7px; }
.legend span::before { content: ""; width: 11px; height: 11px; background: #77d538; border-radius: 3px; }
.legend span + span::before { background: var(--blue); border-radius: 50%; }
.chart { height: clamp(166px, 21vh, 235px); margin-top: 4px; }
.records { color: var(--muted); font-size: 13px; text-align: center; margin-top: 14px; }
summary { cursor: pointer; width: max-content; margin: auto; }
summary:hover { color: var(--blue-text); }
table { width: 100%; margin-top: 10px; border-collapse: collapse; }
th, td { padding: 6px; border-top: 1px solid var(--line); }
</style>
