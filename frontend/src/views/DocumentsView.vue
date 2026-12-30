<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  ElDialog, ElInput, ElMessage, ElPopconfirm, ElTable, ElTableColumn, ElTag, ElTooltip, ElUpload, vLoading,
} from 'element-plus'
import { Refresh } from '@element-plus/icons-vue'
import { api, type CandidateWord, type DocumentItem } from '../api'
import { articleQuestion } from '../router'
import WordAddTable from '../components/WordAddTable.vue'
import ArtIcon from '../components/ArtIcon.vue'

const docs = ref<DocumentItem[]>([])
const keyword = ref('')
const uploaded = ref('')
const selected = ref<number[]>([])
const filtered = computed(() => docs.value.filter(d =>
  d.filename.toLowerCase().includes(keyword.value.trim().toLowerCase()) &&
  (!uploaded.value || d.created_at.slice(0,10) === uploaded.value)))
function selectRows(rows: DocumentItem[]) {
  selected.value = rows.map(d => d.id)
}
const loading = ref(false)
const failed = ref(false)
const uploading = ref(false)
const wordsDialog = ref(false)
const adding = ref(false)
const candidates = ref<CandidateWord[]>([])
const currentDoc = ref<DocumentItem>()
const busy = ref<number>()

async function load() {
  loading.value = true
  try {
    docs.value = await api.documents() ?? []
    failed.value = false
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}

onMounted(load)

function validateFile(file: File) {
  if (/\.(txt|pdf)$/i.test(file.name)) return true
  ElMessage.warning('请选择 TXT 或 PDF 文件')
  return false
}

async function upload({ file }: { file: File }) {
  if (uploading.value) return
  uploading.value = true
  const form = new FormData()
  form.append('file', file)
  try {
    await api.uploadDocument(form)
    ElMessage.success('上传成功，正在后台处理')
    await load()
  } finally {
    uploading.value = false
  }
}

async function act(doc: DocumentItem, action: 'words' | 'retry' | 'remove') {
  if (busy.value) return
  busy.value = doc.id
  try {
    if (action === 'words') {
      candidates.value = await api.documentWords(doc.id) ?? []
      currentDoc.value = doc
      wordsDialog.value = true
      return
    }
    if (action === 'retry') {
      await api.retryDocument(doc.id)
      ElMessage.success('已重新排队')
    } else {
      await api.deleteDocument(doc.id)
      ElMessage.success('已删除')
    }
    await load()
  } catch {
    // The shared HTTP client displays the server's error message.
  } finally {
    busy.value = undefined
  }
}

const status: Record<string, { type: 'info' | 'warning' | 'success' | 'danger'; label: string }> = {
  pending: { type: 'info', label: '等待处理' },
  processing: { type: 'warning', label: '处理中' },
  completed: { type: 'success', label: '已完成' },
  failed: { type: 'danger', label: '失败' },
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
    <header class="page-heading">
      <h1><ArtIcon name="folder" />我的资料</h1>
      <el-button :icon="Refresh" :loading="loading" :disabled="uploading || !!busy" @click="load">刷新状态</el-button>
    </header>
    <el-upload class="upload" drag :show-file-list="false" :http-request="upload" accept=".txt,.pdf"
      :disabled="uploading || loading" :before-upload="validateFile">
      <ArtIcon name="upload" />
      <div>
        <h2>{{ uploading ? '正在上传…' : '拖放英文文章到这里' }}</h2>
        <p>支持 UTF-8 编码的 TXT 和文字版 PDF，处理完成后即可选词和提问。</p>
      </div>
      <span class="action">{{ uploading ? '上传中' : '上传 TXT / PDF' }}</span>
    </el-upload>

    <section class="panel library">
      <div class="section-heading">
        <h2>上传历史 <span class="count">{{ filtered.length }} / {{ docs.length }}</span></h2>
        <small v-if="docs.some(doc => ['pending', 'processing'].includes(doc.status))">有文章正在处理，点击「刷新状态」查看进度</small>
      </div>
      <div v-if="docs.length" class="filters">
        <el-input v-model="keyword" placeholder="搜索文件名" clearable aria-label="搜索文件名" />
        <label>上传日期 <input v-model="uploaded" type="date" aria-label="上传日期" /></label>
        <el-button v-if="uploaded || keyword" link @click="keyword='';uploaded=''">清除筛选</el-button>
        <router-link class="icon-link" :to="{path:'/reading',query:{mode:'compare',docs:selected.length ? selected.join(',') : undefined}}">
          {{ selected.length ? '对比所选 ' + selected.length + ' 份' : '全部资料对读' }} →
        </router-link>
      </div>
      <div v-if="failed" class="blank-state" role="alert">
        <ArtIcon name="folder" />
        <h3>暂时无法加载资料</h3>
        <el-button @click="load">重新加载</el-button>
      </div>
      <el-table v-else :data="filtered" v-loading="loading" row-key="id" @selection-change="selectRows">
        <template #empty>
          <div v-if="!loading" class="blank-state">
            <ArtIcon name="folder" /><h3>{{ docs.length ? '没有匹配的文章' : '还没有文章' }}</h3>
            <p v-if="!docs.length">上传一篇英文文章，就能从原句中挑选生词。</p>
          </div>
        </template>
        <el-table-column type="selection" width="44" :selectable="(row:DocumentItem) => row.status === 'completed'" />
        <el-table-column label="文件名" min-width="170">
          <template #default="{ row }">
            <div class="filename">
              <span class="format" :class="{ pdf: row.file_type.toLowerCase() === 'pdf' }">{{ row.file_type.toUpperCase() }}</span>
              <strong>{{ row.filename }}</strong>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="上传日期" width="125">
          <template #default="{ row }">{{ row.created_at?.slice(0,10) }}</template>
        </el-table-column>
        <el-table-column label="状态" width="125">
          <template #default="{ row }">
            <el-tooltip :disabled="row.status !== 'failed' || !row.error_message" :content="row.error_message" placement="top" :show-after="200">
              <el-tag :type="status[row.status]?.type ?? 'info'" :disable-transitions="true" round>
                {{ status[row.status]?.label ?? row.status }}
              </el-tag>
            </el-tooltip>
          </template>
        </el-table-column>
        <!-- @vue-generic {DocumentItem} -->
        <el-table-column label="操作" width="248" align="right">
          <template #default="{ row }">
            <div class="operations">
              <template v-if="row.status === 'completed'">
                <el-button link type="primary" :loading="busy === row.id" :disabled="!!busy" @click="act(row, 'words')">查看词汇</el-button>
                <router-link :to="articleQuestion(row.id)">提问</router-link>
                <router-link :to="{path:'/reading',query:{mode:'sentences',doc:row.id}}">长难句</router-link>
              </template>
              <el-button v-if="row.status === 'failed'" link type="primary" :disabled="!!busy" @click="act(row, 'retry')">重试</el-button>
              <el-popconfirm title="确定删除这篇资料？" confirm-button-text="删除" cancel-button-text="取消"
                width="218" @confirm="act(row, 'remove')">
                <template #reference>
                  <el-button link type="danger" :disabled="!!busy">删除</el-button>
                </template>
              </el-popconfirm>
            </div>
          </template>
        </el-table-column>
      </el-table>
    </section>

    <el-dialog
      v-model="wordsDialog"
      :title="`${currentDoc?.filename} 的候选词汇`"
      width="min(1024px, 92vw)"
      top="7vh"
      destroy-on-close
      :close-on-click-modal="!adding"
      :close-on-press-escape="!adding"
      :show-close="!adding"
    >
      <WordAddTable v-model:adding="adding" :words="candidates" max-height="58vh"
        empty-text="这篇资料暂无候选词汇" @added="markAdded">
        <el-table-column prop="form" label="文中形式" min-width="108" />
        <el-table-column prop="context_meaning" label="语境释义" min-width="120" />
        <el-table-column prop="sentence" label="原文句子" min-width="270" />
      </WordAddTable>
    </el-dialog>
  </div>
</template>

<style scoped>
.filters { display: flex; align-items: center; gap: 12px; margin-bottom: 16px; }
.filters .el-input { width: min(32%, 320px); }
.filters input { border: 2px solid var(--line); padding: 6px 10px; border-radius: 10px; }
.filters a { margin-left: auto; }
.upload :deep(.el-upload-dragger) {
  display: flex;
  align-items: center;
  gap: 23px;
  padding: 33px clamp(24px, 3vw, 46px);
  border: 2px dashed #93dafa;
  background: #f0faff;
  border-radius: var(--round);
  text-align: left;
}
.upload :deep(.el-upload-dragger:hover), .upload :deep(.el-upload-dragger.is-dragover) {
  background: #e5f7ff;
  border-color: var(--blue);
}
.upload .art-icon { width: 74px; }
.upload h2 { color: #235a76; }
.upload p { margin-top: 5px; color: #4a728a; font-size: 14px; }
.upload .action { margin-left: auto; white-space: nowrap; }
.library { padding: 24px; margin-top: 26px; }
.library .blank-state { line-height: 1.6; }
.library .blank-state p { font-size: 14px; }
.filename, .operations { display: flex; align-items: center; gap: 14px; }
.filename strong { font-size: 15px; font-weight: 650; color: var(--ink); }
.format {
  border-radius: 9px;
  background: #e6f6ff;
  border-bottom: 3px solid #c4ecff;
  color: #0f95cd;
  padding: 8px 0 5px;
  font-size: 12px;
  text-align: center;
  font-weight: 800;
  width: 40px;
  flex: none;
}
.pdf { color: #e0524f; background: #fff0f0; border-color: #ffdad9; }
.operations { justify-content: flex-end; }
.operations a { font-weight: 650; }
.operations a:hover { text-decoration: underline; }
.operations .el-button { margin: 0; }
</style>
