<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api, type ReviewEntry } from '../api'

const words = ref<ReviewEntry[]>([])
const loading = ref(false)
const feedbackLoading = ref<number | null>(null)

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
          <span class="en">{{ w.word }}</span>
          <span class="meaning">{{ w.meaning }}</span>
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
  padding: 16px 8px;
  border-bottom: 1px solid var(--el-border-color-lighter);
}
.word {
  display: flex;
  align-items: baseline;
  gap: 12px;
}
.en {
  font-size: 22px;
  font-weight: 600;
}
.meaning {
  color: var(--el-text-color-regular);
}
</style>
