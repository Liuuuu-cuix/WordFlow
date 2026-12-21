<script setup lang="ts">
import { onMounted, ref } from 'vue'
import * as echarts from 'echarts'
import { api, type DailyCount, type Overview } from '../api'

const overview = ref<Overview | null>(null)
const daily = ref<DailyCount[]>([])
const chartEl = ref<HTMLDivElement>()

onMounted(async () => {
  overview.value = await api.overview()
  daily.value = await api.daily(14)
  renderChart()
})

function renderChart() {
  if (!chartEl.value) return
  const chart = echarts.init(chartEl.value)
  chart.setOption({
    tooltip: { trigger: 'axis' },
    legend: { data: ['学习', '复习'] },
    grid: { left: 40, right: 20, top: 40, bottom: 30 },
    xAxis: { type: 'category', data: daily.value.map((d) => d.date.slice(5)) },
    yAxis: { type: 'value', minInterval: 1 },
    series: [
      { name: '学习', type: 'bar', data: daily.value.map((d) => d.learned) },
      { name: '复习', type: 'line', data: daily.value.map((d) => d.reviewed) },
    ],
  })
}

function percent(v: number) {
  return `${(v * 100).toFixed(0)}%`
}
</script>

<template>
  <div>
    <el-row :gutter="16" v-if="overview">
      <el-col :span="8"><el-card><el-statistic title="今日待复习" :value="overview.due_count" /></el-card></el-col>
      <el-col :span="8"><el-card><el-statistic title="今日已学习" :value="overview.today_learned" /></el-card></el-col>
      <el-col :span="8"><el-card><el-statistic title="今日已复习" :value="overview.today_reviewed" /></el-card></el-col>
      <el-col :span="8"><el-card><el-statistic title="累计学习单词" :value="overview.total_learned" /></el-card></el-col>
      <el-col :span="8"><el-card><el-statistic title="连续学习天数" :value="overview.streak_days" /></el-card></el-col>
      <el-col :span="8"><el-card><el-statistic title="复习正确率" :value="percent(overview.accuracy)" /></el-card></el-col>
    </el-row>
    <el-card class="chart-card">
      <template #header>最近 14 天学习趋势</template>
      <div ref="chartEl" style="height: 320px" />
    </el-card>
  </div>
</template>

<style scoped>
.el-col {
  margin-bottom: 16px;
}
.chart-card {
  margin-top: 4px;
}
</style>
