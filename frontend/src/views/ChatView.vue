<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, type DocumentItem, type RAGAnswer } from '../api'

const docs = ref<DocumentItem[]>([])
const selectedDoc = ref<number | null>(null)
const question = ref('')
const answer = ref<RAGAnswer | null>(null)
const loading = ref(false)

onMounted(async () => {
  docs.value = (await api.documents()).filter((d) => d.status === 'completed')
})

async function ask() {
  if (!selectedDoc.value || !question.value.trim()) return
  loading.value = true
  try {
    answer.value = await api.chat(selectedDoc.value, question.value.trim())
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div>
    <el-card>
      <template #header>AI 问答</template>
      <el-form label-width="80px">
        <el-form-item label="选择文档">
          <el-select v-model="selectedDoc" placeholder="选择一篇已处理的文章" style="width: 100%">
            <el-option v-for="d in docs" :key="d.id" :label="d.filename" :value="d.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="问题">
          <el-input v-model="question" type="textarea" :rows="3" placeholder="围绕这篇文章提问" />
        </el-form-item>
        <el-button type="primary" :loading="loading" :disabled="!selectedDoc || !question" @click="ask">提问</el-button>
      </el-form>

      <div v-if="answer" class="answer">
        <h4>回答</h4>
        <p>{{ answer.answer }}</p>
        <template v-if="answer.sources.length">
          <h4>参考原文片段</h4>
          <el-card v-for="(s, i) in answer.sources" :key="i" shadow="never" class="source">
            <p>{{ s.content }}</p>
          </el-card>
        </template>
      </div>
    </el-card>
  </div>
</template>

<style scoped>
.answer {
  margin-top: 20px;
  border-top: 1px solid var(--el-border-color-lighter);
  padding-top: 16px;
}
.source {
  margin-bottom: 8px;
  background: var(--el-fill-color-light);
}
</style>
