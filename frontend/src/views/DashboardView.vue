<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, ref } from 'vue'
import { Calendar, Check, Refresh, Right } from '@element-plus/icons-vue'
import { api, type DailyCount, type Overview } from '../api'
import { useAuthStore } from '../stores/auth'
import LearningPath from '../components/LearningPath.vue'
import DailyGoals from '../components/DailyGoals.vue'
import ArtIcon from '../components/ArtIcon.vue'

const ActivityChart = defineAsyncComponent(() => import('../components/ActivityChart.vue'))
const auth = useAuthStore()
const overview = ref<Overview>()
const daily = ref<DailyCount[]>([])
const loading = ref(true)
const failed = ref(false)
const now = new Date()
const hour = now.getHours()
const greeting = hour < 6 ? '夜深了' : hour < 12 ? '上午好' : hour < 18 ? '下午好' : '晚上好'
const dateLabel = now.toLocaleDateString('zh-CN', { month: 'long', day: 'numeric' })
  + '　' + now.toLocaleDateString('zh-CN', { weekday: 'long' })
const week = computed(() => Array.from({ length: 7 }, (_, i) => {
  const item = daily.value[daily.value.length + i - 7]
  const day = item ? new Date(item.date + 'T12:00:00') : new Date(now.getFullYear(), now.getMonth(), now.getDate() + i - 6)
  const active = !!item && (item.learned > 0 || item.reviewed > 0)
  return {
    label: i === 6 ? '今' : '日一二三四五六'[day.getDay()],
    title: day.toLocaleDateString('zh-CN') + (item ? (active ? ' 已学习' : ' 无学习记录') : ' 暂无数据'),
    active,
  }
}))
const summary = computed(() => {
  const stats = overview.value
  return [
    { icon: 'stack', label: '累计单词', value: stats?.total_learned, unit: '词' },
    { icon: 'trophy', label: '累计复习', value: stats?.total_reviewed, unit: '次' },
    { icon: 'target', label: '复习正确率', value: stats?.total_reviewed ? Math.round(stats.accuracy * 100) : undefined, unit: '%' },
  ] as const
})

async function load() {
  loading.value = true
  failed.value = false
  const [stats, history] = await Promise.allSettled([api.overview(), api.daily(14)])
  if (stats.status === 'fulfilled') overview.value = stats.value
  if (history.status === 'fulfilled') daily.value = history.value ?? []
  failed.value = stats.status === 'rejected' || history.status === 'rejected'
  loading.value = false
}

onMounted(load)
</script>

<template>
  <div class="dashboard">
    <div class="main-column">
      <section class="hero">
        <img class="reader" src="/reader.svg" alt="" />
        <div class="intro">
          <div class="date"><el-icon :size="17"><Calendar /></el-icon>{{ dateLabel }}</div>
          <h1 :title="auth.user?.username">
            {{ greeting }}<template v-if="auth.user">，<span>{{ auth.user.username }}</span></template>！
          </h1>
          <template v-if="loading && !overview">
            <p role="status">正在加载学习进度…</p>
            <span class="placeholder" aria-hidden="true" />
          </template>
          <template v-else-if="overview?.due_count">
            <p>今天还有 <b>{{ overview.due_count }}</b> 个单词待复习</p>
            <router-link class="action" to="/review">开始复习 <el-icon><Right /></el-icon></router-link>
          </template>
          <template v-else-if="overview">
            <p>{{ overview?.today_reviewed ? '复习完成！再学几个新词吧。' : '从今天的第一个新词开始吧！' }}</p>
            <router-link class="action" to="/words">学习新词 <el-icon><Right /></el-icon></router-link>
          </template>
          <template v-else>
            <p>学习进度暂时无法加载</p>
            <button type="button" class="action" @click="load">重新加载 <el-icon><Refresh /></el-icon></button>
          </template>
        </div>
      </section>

      <LearningPath />

      <section class="panel trend">
        <ActivityChart v-if="daily.length" :daily="daily" />
        <template v-else>
          <h2>学习趋势</h2>
          <div class="blank-state">
            <ArtIcon name="calendar" />
            <span>{{ loading ? '正在加载学习记录…' : failed ? '学习记录暂时无法加载' : '学习后，就能在这里看到每天的进步。' }}</span>
          </div>
        </template>
        <div v-if="failed && overview" role="alert" class="retry">
          <span>请检查服务连接后重试</span>
          <el-button link type="primary" :icon="Refresh" @click="load">重新加载</el-button>
        </div>
      </section>
    </div>

    <aside class="details" aria-label="学习数据" :aria-busy="loading">
      <section class="panel streak">
        <div class="streak-info">
          <div>
            <h2>连续学习</h2>
            <strong>{{ overview?.streak_days ?? '—' }} <span>天</span></strong>
          </div>
          <ArtIcon name="flame" />
        </div>
        <ol aria-label="最近七天的学习记录">
          <li v-for="day in week" :key="day.title" :title="day.title" :aria-label="day.title">
            {{ day.label }}
            <span :class="{ active: day.active }">
              <el-icon v-if="day.active" :size="17"><Check /></el-icon>
            </span>
          </li>
        </ol>
      </section>

      <DailyGoals :overview="overview" />

      <section class="panel summary">
        <h2>学习统计</h2>
        <div v-for="item in summary" :key="item.label" class="metric">
          <ArtIcon :name="item.icon" />
          <span>{{ item.label }}</span>
          <strong>{{ item.value?.toLocaleString() ?? '—' }}<small v-if="item.value != null">{{ item.unit }}</small></strong>
        </div>
      </section>
    </aside>
  </div>
</template>

<style scoped>
.dashboard {
  display: grid;
  grid-template-columns: minmax(0, 1fr) clamp(288px, 24vw, 354px);
  gap: var(--gap);
  align-items: start;
}
.main-column, .details { display: grid; min-width: 0; grid-template-columns: minmax(0,1fr); }
.main-column { gap: 28px; }
.details { gap: 22px; }
.details :deep(.panel), .trend { padding: clamp(19px, 1.7vw, 28px); }
.hero {
  position: relative;
  isolation: isolate;
  display: flex;
  align-items: center;
  overflow: hidden;
  min-height: clamp(220px, 17.5vw, 272px);
  background: #dff7ff url('/meadow.svg') center / 100% 100% no-repeat;
  border-radius: 23px;
}
.reader {
  position: absolute;
  z-index: -1;
  width: 51%;
  max-height: 99%;
  object-fit: contain;
  object-position: bottom right;
  right: 1.6%;
  bottom: 1%;
}
.intro { width: 54%; padding: 22px 0 34px 5.4%; }
.date, h1 { display: flex; align-items: center; }
.date { font-size: 14px; font-weight: 600; gap: 7px; color: #477a8a; }
h1 { margin: 8px 0 4px; font-size: clamp(25px, 2.25vw, 36px); color: #234256; white-space: nowrap; }
h1 span { overflow: hidden; text-overflow: ellipsis; }
.intro p { color: #406475; font-size: clamp(15px, 1.18vw, 18px); font-weight: 550; line-height: 28px; }
.intro b { font-size: 1.28em; line-height: 1; color: #0079b2; font-weight: 800; }
.action { margin-top: 19px; min-width: 154px; }
.placeholder { display: block; margin-top: 19px; width: 154px; height: 46px; background: #ffffff9e; border-radius: 14px; }
.action .el-icon { font-size: 21px; }
.action :deep(path), .streak :deep(.el-icon path) { stroke: currentColor; stroke-width: 60; }
.streak-info { display: flex; justify-content: space-between; align-items: center; }
.streak-info .art-icon { width: 78px; margin-right: 4px; }
.streak-info strong { display: block; font-size: 38px; font-weight: 800; color: #ff8c15; line-height: 1.3; }
.streak-info strong span { font-size: 19px; margin-left: -4px; }
ol { display: flex; list-style: none; margin: 20px 0 0; padding: 0; justify-content: space-between; }
li { display: grid; justify-items: center; gap: 7px; font-size: 13px; color: var(--muted); font-weight: 600; }
li span { width: clamp(25px, 2.18vw, 32px); aspect-ratio: 1; display: grid; place-items: center; background: #edf1f4; border-radius: 50%; }
li:last-child { color: #e77608; }
li:last-child span { box-shadow: 0 0 0 2px white, 0 0 0 4px #ffbd4a; }
li .active { background: #ffac28; color: white; box-shadow: inset 0 -2px #ff9919; }
.summary h2 { margin-bottom: 14px; }
.metric { display: flex; align-items: center; gap: 12px; color: var(--body); padding: 10px 0; }
.metric + .metric { border-top: 1px solid #edf1f3; }
.metric:last-child { padding-bottom: 1px; }
.metric .art-icon { width: 32px; }
.metric strong { margin-left: auto; color: var(--ink); font-size: 20px; }
.metric small { color: var(--muted); font-size: 14px; margin-left: 5px; }
.trend { min-height: 260px; }
.trend .blank-state { padding-block: 20px; }
.retry { border-radius: 12px; display: flex; align-items: center; justify-content: center; gap: 14px; font-size: 14px; color: var(--body); background: var(--soft); padding: 8px; }
@media (max-width: 1130px) {
  .dashboard { grid-template-columns: minmax(0,1fr) 265px; }
  .intro { padding-left: 4.5%; width: 56%; }
  .reader { right: -1%; width: 52%; }
  .streak-info .art-icon { width: 65px; }
  .metric { font-size: 14px; gap: 8px; }
}
</style>
