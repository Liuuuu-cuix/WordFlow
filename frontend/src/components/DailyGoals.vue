<script setup lang="ts">
import { computed, ref } from 'vue'
import { EditPen } from '@element-plus/icons-vue'
import { ElDialog, ElInputNumber, ElMessage } from 'element-plus'
import type { Overview } from '../api'
import { useAuthStore } from '../stores/auth'
import ArtIcon from './ArtIcon.vue'

const props = defineProps<{ overview?: Overview }>()
const key = `wordflow.goals.${useAuthStore().user?.id ?? 'local'}`
const defaults = { learned: 10, reviewed: 20 }
const valid = (value: number) => Number.isInteger(value) && value >= 1 && value <= 999

function readGoals() {
  try {
    const saved = JSON.parse(localStorage.getItem(key) || 'null')
    if (valid(saved?.learned) && valid(saved?.reviewed)) {
      return { learned: Number(saved.learned), reviewed: Number(saved.reviewed) }
    }
  } catch { /* An invalid preference should not block the dashboard. */ }
  return defaults
}

const goals = ref(readGoals())
const draft = ref({ ...goals.value })
const editing = ref(false)
const rows = computed(() => [
  { label: '新增单词', icon: 'book', done: props.overview?.today_learned, target: goals.value.learned, path: '/words' },
  { label: '复习次数', icon: 'bolt', done: props.overview?.today_reviewed, target: goals.value.reviewed, path: '/review' },
] as const)

function save() {
  if (!valid(draft.value.learned) || !valid(draft.value.reviewed)) return
  try {
    localStorage.setItem(key, JSON.stringify(draft.value))
    goals.value = { ...draft.value }
    editing.value = false
  } catch {
    ElMessage.warning('无法保存目标，请检查浏览器存储权限')
  }
}
</script>

<template>
  <section class="panel goals">
    <div class="section-heading">
      <h2>每日目标</h2>
      <button type="button" class="quiet-button" title="调整每日目标" aria-label="调整每日目标"
        @click="draft = { ...goals }; editing = true">
        <el-icon :size="21"><EditPen /></el-icon>
      </button>
    </div>
    <router-link v-for="row in rows" :key="row.icon" :to="row.path" class="goal">
      <ArtIcon :name="row.icon" />
      <div class="progress">
        <div class="goal-label">{{ row.label }}
          <span><b>{{ row.done ?? '—' }}</b> / {{ row.target }}</span>
        </div>
        <div class="track">
          <div :style="{ width: Math.min(100, (row.done ?? 0) / row.target * 100) + '%' }" />
        </div>
      </div>
    </router-link>
  </section>
  <el-dialog v-model="editing" title="调整每日目标" width="420px" align-center append-to-body>
    <form id="edit-goals" @submit.prevent="save">
      <label>新增单词
        <el-input-number v-model="draft.learned" aria-label="每日新增单词" :min="1" :max="999" :precision="0" />
      </label>
      <label>复习次数
        <el-input-number v-model="draft.reviewed" aria-label="每日复习次数" :min="1" :max="999" :precision="0" />
      </label>
      <p>目标仅保存在本机当前浏览器中，不影响复习安排。</p>
    </form>
    <template #footer>
      <el-button @click="editing = false">取消</el-button>
      <el-button type="primary" native-type="submit" form="edit-goals"
        :disabled="!valid(draft.learned) || !valid(draft.reviewed)">保存</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.goals .section-heading { margin-bottom: 15px; }
.goal { display: flex; gap: 13px; align-items: center; color: var(--body); border-radius: 8px; }
.goal + .goal { margin-top: 21px; }
.goal:hover { color: var(--blue-text); }
.art-icon { width: 36px; }
.progress { flex: 1; min-width: 0; }
.goal-label { display: flex; justify-content: space-between; align-items: baseline; font-weight: 650; }
.goal-label span { color: var(--muted); font-size: 14px; font-weight: 500; }
.goal-label b { color: var(--ink); font-weight: 750; }
.track { background: #edf1f3; margin-top: 7px; border-radius: 7px; overflow: hidden; }
.track div { background: var(--blue); border-radius: inherit; height: 13px; padding: 3px 0; transition: width .4s; }
.track div::after { content: ""; display: block; height: 3px; background: #fff5; border-radius: 8px; margin: 0 6px; }
.goal + .goal .track div { background: #ffbc19; }
label { display: flex; align-items: center; justify-content: space-between; margin-bottom: 18px; font-size: 16px; }
p { color: var(--muted); font-size: 13px; }
</style>
