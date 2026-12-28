<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { Hide, View } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import { api, type ReviewEntry } from '../api'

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
    const result = await api.submitReview(word.id, feedback, requestId)
    revealed.delete(word.id)
    const labels: Record<string, string> = { FORGOT: '忘记了', VAGUE: '模糊', REMEMBERED: '记住了' }
    ElMessage.success(`${labels[feedback]}，下次复习：${new Date(result.next_review_at).toLocaleString()}`)
    await load()
  } finally {
    feedbackLoading.value = null
  }
}
</script>

<template>
  <div>
    <el-card>
      <template #header>今日待复习（{{ words.length }}）</template>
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
          <div v-if="revealed.has(w.id)" class="meaning">{{ w.meaning?.trim() || '暂无释义' }}</div>
        </div>
        <div class="actions">
          <el-button type="danger" :loading="feedbackLoading === w.id" @click="submit(w, 'FORGOT')">忘记了</el-button>
          <el-button type="warning" :loading="feedbackLoading === w.id" @click="submit(w, 'VAGUE')">模糊</el-button>
          <el-button type="success" :loading="feedbackLoading === w.id" @click="submit(w, 'REMEMBERED')">记住了</el-button>
        </div>
      </div>
    </el-card>
  </div>
</template>

<style scoped>
.word-card {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px 24px;
  padding: 16px 8px;
  border-bottom: 1px solid var(--el-border-color-lighter);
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
}
.toggle-label {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 14px;
  color: var(--el-color-primary);
}
.reveal:hover .toggle-label {
  color: var(--el-color-primary-dark-2);
}
.meaning {
  margin-top: 6px;
  line-height: 1.6;
  color: var(--el-text-color-regular);
}
.actions {
  display: flex;
  flex-shrink: 0;
}
@media (max-width: 640px) {
  .word-card {
    align-items: flex-start;
    flex-direction: column;
    padding-inline: 0;
  }
  .actions {
    flex-wrap: wrap;
    gap: 8px;
  }
  .actions .el-button {
    margin: 0;
    padding-inline: 12px;
  }
}
</style>
