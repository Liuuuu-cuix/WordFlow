<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api, type CandidateWord, type DocumentItem } from '../api'
import { articleQuestion } from '../router'
import WordAddTable from '../components/WordAddTable.vue'

const docs = ref<DocumentItem[]>([])
const loading = ref(false)
const uploading = ref(false)
const wordsDialog = ref(false)
const adding = ref(false)
const candidates = ref<CandidateWord[]>([])
const currentDoc = ref<DocumentItem | null>(null)

async function load() {
  loading.value = true
  try {
    docs.value = await api.documents()
  } finally {
    loading.value = false
  }
}

onMounted(load)

async function upload(option: { file: File }) {
  uploading.value = true
  const form = new FormData()
  form.append('file', option.file)
  try {
    await fetch('/api/v1/documents', {
      method: 'POST',
      headers: { Authorization: `Bearer ${localStorage.getItem('token')}` },
      body: form,
    })
    ElMessage.success('上传成功，正在后台处理')
    await load()
  } finally {
    uploading.value = false
  }
}

async function refreshStatus() {
  const withTasks = docs.value.filter((d) => d.status === 'pending' || d.status === 'processing')
  for (const doc of withTasks) {
    const s = await api.documentStatus(doc.id)
    doc.status = s.status
    doc.error_message = s.error_message
  }
  await load()
}

async function showWords(doc: DocumentItem) {
  currentDoc.value = doc
  const words = await api.documentWords(doc.id)
  if (currentDoc.value.id !== doc.id || wordsDialog.value) return
  candidates.value = words
  wordsDialog.value = true
}

async function retry(doc: DocumentItem) {
  await api.retryDocument(doc.id)
  ElMessage.success('已重新排队')
  await load()
}

async function remove(doc: DocumentItem) {
  await api.deleteDocument(doc.id)
  ElMessage.success('已删除')
  await load()
}

function statusTag(status: string) {
  const map: Record<string, { type: string; label: string }> = {
    pending: { type: 'info', label: '等待处理' },
    processing: { type: 'warning', label: '处理中' },
    completed: { type: 'success', label: '已完成' },
    failed: { type: 'danger', label: '失败' },
  }
  return map[status] || { type: 'info', label: status }
}

function markAdded(ids: number[]) {
  const added = new Set(ids)
  for (const word of candidates.value) {
    if (added.has(word.word_id)) word.in_notebook = true
  }
}
</script>

<template>
  <div>
    <el-card>
      <template #header>
        <div class="head">
          <span>我的资料</span>
          <el-button size="small" @click="refreshStatus">刷新状态</el-button>
        </div>
      </template>
      <el-upload :show-file-list="false" :http-request="upload" accept=".txt,.pdf">
        <el-button type="primary" :loading="uploading">上传 TXT / PDF</el-button>
      </el-upload>

      <el-table :data="docs" v-loading="loading" class="table">
        <el-table-column prop="filename" label="文件名" />
        <el-table-column label="类型" width="64">
          <template #default="{ row }">{{ row.file_type.toUpperCase() }}</template>
        </el-table-column>
        <el-table-column label="状态" width="96">
          <template #default="{ row }">
            <el-tag :type="statusTag(row.status).type">{{ statusTag(row.status).label }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="154" fixed="right">
          <template #default="{ row }">
            <el-button v-if="row.status === 'completed'" link type="primary" @click="showWords(row)">词汇</el-button>
            <router-link v-if="row.status === 'completed'" class="ask" :to="articleQuestion(row.id)">提问</router-link>
            <el-button v-if="row.status === 'failed'" link type="warning" @click="retry(row)">重试</el-button>
            <el-button link type="danger" @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog
      v-model="wordsDialog"
      :title="`${currentDoc?.filename} 的候选词汇`"
      width="min(880px, 94vw)"
      top="8vh"
      destroy-on-close
      :close-on-click-modal="!adding"
      :close-on-press-escape="!adding"
      :show-close="!adding"
    >
      <WordAddTable
        v-model:adding="adding"
        :words="candidates"
        max-height="58vh"
        empty-text="这篇资料暂无候选词汇"
        @added="markAdded"
      >
        <el-table-column prop="form" label="文中形式" min-width="112" />
        <el-table-column prop="context_meaning" label="语境释义" min-width="112" />
        <el-table-column prop="sentence" label="原文句子" min-width="176" show-overflow-tooltip />
      </WordAddTable>
    </el-dialog>
  </div>
</template>

<style scoped>
.head {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
.table {
  margin-top: 16px;
}
.ask {
  display: inline-block;
  margin: 0 12px;
  color: var(--el-color-primary);
  text-decoration: none;
  vertical-align: middle;
}
.ask:hover { text-decoration: underline; }
</style>
