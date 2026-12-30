<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { Hide, View } from '@element-plus/icons-vue'
import { api, type ReviewEntry } from '../api'
import WordMeaning from '../components/WordMeaning.vue'

const words = ref<ReviewEntry[]>([])
const loading = ref(false)
const feedbackLoading = ref<number | null>(null)
const revealed = reactive(new Set<number>())

function toggleMeaning(id: number) {
  if (revealed.has(id)) revealed.delete(id)
  else revealed.add(id)
}

async function load() {
  loading.value = true
  try {
    words.value = await api.reviewsToday()
  } finally {
    loading.value = false
  }
}

onMounted(load)

async function submit(word: ReviewEntry, feedback: 'FORGOT' | 'VAGUE' | 'REMEMBERED') {
  feedbackLoading.value = word.id
  try {
    const requestId = `${Date.now()}-${Math.random().toString(36).slice(2)}`
    await api.submitReview(word.id, feedback, requestId)
    revealed.delete(word.id)
    await load()
  } finally {
    feedbackLoading.value = null
  }
}
</script>

<template>
  <div>
    <el-card class="review" shadow="never">
      <template #header>
        <div class="heading">
          <h2>今日待复习 <span class="count">{{ words.length }}</span></h2>
          <router-link to="/assistant">用错词练习 →</router-link>
        </div>
      </template>
      <el-empty v-if="!loading && words.length === 0" description="今天没有到期的单词" />
      <div v-for="w in words" :key="w.id" class="word-card">
        <div class="word">
          <button type="button" class="reveal" :aria-expanded="revealed.has(w.id)" @click="toggleMeaning(w.id)">
            <span class="en">{{ w.word }}</span>
            <span class="toggle-label">
              <el-icon><Hide v-if="revealed.has(w.id)" /><View v-else /></el-icon>
              {{ revealed.has(w.id) ? '收起释义' : '查看释义' }}
            </span>
          </button>
          <div v-if="revealed.has(w.id)" class="meaning">
            <WordMeaning :meaning="w.meaning" />
          </div>
        </div>
        <div class="actions">
          <el-button plain type="danger" :loading="feedbackLoading === w.id" @click="submit(w, 'FORGOT')">忘记了</el-button>
          <el-button plain type="warning" :loading="feedbackLoading === w.id" @click="submit(w, 'VAGUE')">模糊</el-button>
          <el-button plain type="success" :loading="feedbackLoading === w.id" @click="submit(w, 'REMEMBERED')">记住了</el-button>
        </div>
      </div>
    </el-card>
  </div>
</template>

<style scoped>
.review {
  max-width: 1120px;
  margin-inline: auto;
  border-radius: 12px;
  font-family: system-ui, "Microsoft YaHei", sans-serif;
}
.review :deep(.el-card__body) {
  padding-block: 0;
}
.heading {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.heading a {
  color: var(--el-color-primary-dark-2);
  text-decoration: none;
  font-size: 14px;
}
h2 {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 0;
  font-size: 17px;
  font-weight: 600;
}
.count {
  padding: 2px 9px;
  border-radius: 12px;
  font-size: 13px;
  color: var(--el-color-primary-dark-2);
  background: var(--el-color-primary-light-9);
}
.word-card {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 12px 24px;
  padding: 18px 0;
}
.word-card + .word-card {
  border-top: 1px solid var(--el-border-color-lighter);
}
.word {
  min-width: 0;
  overflow-wrap: anywhere;
}
.reveal {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 14px;
  padding: 0;
  min-height: 32px;
  max-width: 100%;
  background: none;
  border: 0;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.en {
  font-size: 22px;
  font-weight: 600;
  color: #1e293b;
}
.toggle-label {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 13px;
  color: #58718e;
}
.reveal:hover .toggle-label, .reveal:focus-visible .toggle-label {
  color: var(--el-color-primary-dark-2);
}
.meaning {
  margin-top: 9px;
  font-size: 15px;
}
.actions {
  display: flex;
  flex-shrink: 0;
  gap: 8px;
}
.actions .el-button {
  margin: 0;
  border-radius: 7px;
}
.actions .el-button--danger {
  --el-button-text-color: #b83c44;
}
.actions .el-button--warning {
  --el-button-text-color: #955b0c;
}
.actions .el-button--success {
  --el-button-text-color: #337524;
}
@media (max-width: 680px) {
  .word-card {
    flex-direction: column;
    align-items: stretch;
  }
  .actions {
    flex-wrap: wrap;
  }
  .actions .el-button {
    flex: 1;
    padding-inline: 8px;
  }
}
</style>
