<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  ElDescriptions, ElDescriptionsItem, ElDialog, ElInput, ElMessage, ElOption,
  ElPopconfirm, ElSelect, ElTable, ElTableColumn, vLoading,
} from 'element-plus'
import { ArrowRight, Search, Close } from '@element-plus/icons-vue'
import ArtIcon from '../components/ArtIcon.vue'
import WordAddTable from '../components/WordAddTable.vue'
import WordMeaning from '../components/WordMeaning.vue'
import {
  api,
  type CompareResult,
  type ExamplesResult,
  type ExplainResult,
  type MnemonicResult,
  type NotebookEntry,
} from '../api'

const notebook = ref<NotebookEntry[]>([])
const notebookIds = computed(() => new Set(notebook.value.map(w => w.word_id)))
const loading = ref(false)
const failed = ref(false)
const searched = ref(false)
const status = ref('')
const labels: Record<string, string> = {
  NEW: '新学', LEARNING: '学习中', REVIEWING: '复习中', MASTERED: '已掌握',
}
const filtered = computed(() => status.value
  ? notebook.value.filter(word => word.status === status.value)
  : notebook.value)

const searchQuery = ref('')
const searchLevel = ref('')
const searchResults = ref<{ word_id: number; word: string; meaning: string; level: string }[]>([])
const searching = ref(false)
const adding = ref(false)

const detailWord = ref<NotebookEntry>()
const detailDialog = ref(false)
const aiLoading = ref('')
const explain = ref<ExplainResult | null>(null)
const examples = ref<ExamplesResult | null>(null)
const compare = ref<CompareResult | null>(null)
const mnemonic = ref<MnemonicResult | null>(null)
const sentenceInput = ref('')

async function load() {
  loading.value = true
  try {
    notebook.value = await api.notebook('') ?? []
    failed.value = false
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}

onMounted(load)

async function search() {
  if (adding.value || searching.value) return
  searching.value = true
  try {
    const results = await api.searchWords(searchQuery.value.trim(), searchLevel.value)
    searchResults.value = (results ?? []).map(({ id, ...word }) => ({ word_id: id, ...word }))
    searched.value = true
  } catch {
    searched.value = false
  } finally {
    searching.value = false
  }
}

async function unlearn(id: number) {
  try {
    await api.unlearnWord(id)
    ElMessage.success('已移出单词本')
    await load()
  } catch {
    // The HTTP client reports removal errors.
  }
}

function openDetail(word: NotebookEntry) {
  detailWord.value = word
  aiLoading.value = ''
  explain.value = null
  examples.value = null
  compare.value = null
  mnemonic.value = null
  sentenceInput.value = ''
  detailDialog.value = true
}

async function runAI(kind: 'explain' | 'examples' | 'compare' | 'mnemonic') {
  const word = detailWord.value
  if (!word || aiLoading.value) return
  aiLoading.value = kind
  try {
    // A user may already have opened a different word when the response arrives.
    const assign = async <T,>(request: Promise<T>, dest: { value: T | null }) => {
      const data = await request
      if (detailWord.value === word) dest.value = data
    }
    if (kind === 'explain') await assign(api.explain(word.word_id, sentenceInput.value || undefined), explain)
    if (kind === 'examples') await assign(api.examples(word.word_id), examples)
    if (kind === 'compare') await assign(api.compare(word.word_id), compare)
    if (kind === 'mnemonic') await assign(api.mnemonic(word.word_id), mnemonic)
  } catch {
    // Keep previous results available when one request fails.
  } finally {
    if (detailWord.value === word) aiLoading.value = ''
  }
}

function levelName(level: string) {
  return level?.toUpperCase().replace(/^CET([46])$/, 'CET-$1') || '—'
}
</script>

<template>
  <div>
    <header class="page-heading">
      <h1><ArtIcon name="book" />单词本</h1>
      <router-link class="icon-link" to="/review">去复习 <el-icon><ArrowRight /></el-icon></router-link>
    </header>

    <section class="panel lookup" aria-label="公共词库">
      <form @submit.prevent="search">
        <el-input v-model="searchQuery" size="large" placeholder="输入英文单词或前缀，搜索四六级词库"
          :prefix-icon="Search" clearable :disabled="adding || searching" aria-label="搜索单词"
          @clear="searched = false" />
        <el-select v-model="searchLevel" :disabled="adding || searching" aria-label="词库等级"
          placeholder="全部等级" clearable size="large">
          <el-option label="四级 · CET-4" value="cet4" />
          <el-option label="六级 · CET-6" value="cet6" />
        </el-select>
        <el-button type="primary" size="large" native-type="submit" :loading="searching" :disabled="adding">搜索词库</el-button>
      </form>
      <div v-if="searched" class="search-results">
        <div class="section-heading">
          <h2>搜索结果 <span class="count">{{ searchResults.length }}</span></h2>
          <el-button link type="primary" :icon="Close" :disabled="adding || searching" @click="searched = false">收起结果</el-button>
        </div>
        <WordAddTable v-model:adding="adding" :words="searchResults" :notebook-ids="notebookIds"
          :disabled="loading || searching || failed" max-height="40vh" empty-text="没有匹配的单词，试试其他前缀或等级。" @added="load">
          <el-table-column label="释义" min-width="215">
            <template #default="{ row }"><WordMeaning :meaning="row.meaning" /></template>
          </el-table-column>
          <el-table-column label="等级" width="110">
            <template #default="{ row }">{{ levelName(row.level) }}</template>
          </el-table-column>
        </WordAddTable>
      </div>
    </section>
    <section class="panel notebook">
      <div class="section-heading">
        <h2>我的单词 <span class="count">{{ filtered.length }}</span></h2>
        <div class="segments" role="group" aria-label="学习状态">
          <button :aria-pressed="!status" type="button" @click="status = ''">全部</button>
          <button v-for="(label, key) in labels" :key="key" :aria-pressed="status === key" type="button"
            @click="status = key">{{ label }}</button>
        </div>
      </div>
      <div v-if="failed" class="blank-state" role="alert">
        <ArtIcon name="book" /><h3>暂时无法加载单词本</h3><el-button @click="load">重新加载</el-button>
      </div>
      <el-table v-else :data="filtered" v-loading="loading" row-key="word_id" max-height="max(390px, 100vh - 350px)">
        <template #empty>
          <div v-if="!loading" class="blank-state">
            <ArtIcon name="book" />
            <h3>{{ status ? '暂无这个学习状态的单词' : '单词本还是空的' }}</h3>
            <el-button v-if="status" @click="status = ''">查看全部</el-button>
            <p v-else>在上方查词并加入单词本，或<router-link to="/documents">从文章中选词</router-link>。</p>
          </div>
        </template>
        <!-- @vue-generic {NotebookEntry} -->
        <el-table-column label="单词" min-width="135">
          <template #default="{ row }">
            <button type="button" class="term" lang="en" @click="openDetail(row)">{{ row.word }}</button>
          </template>
        </el-table-column>
        <el-table-column label="释义" min-width="200">
          <template #default="{ row }"><WordMeaning :meaning="row.meaning" /></template>
        </el-table-column>
        <el-table-column label="等级" width="95">
          <template #default="{ row }"><span class="level">{{ levelName(row.level) }}</span></template>
        </el-table-column>
        <el-table-column label="学习状态" width="100">
          <template #default="{ row }"><span class="status" :class="row.status">{{ labels[row.status] ?? row.status }}</span></template>
        </el-table-column>
        <!-- @vue-generic {NotebookEntry} -->
        <el-table-column label="操作" width="159" align="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openDetail(row)">详情 / AI</el-button>
            <el-popconfirm title="移出后将清除该词的学习状态，确定移出？" confirm-button-text="移出" cancel-button-text="取消"
              width="245" @confirm="unlearn(row.word_id)">
              <template #reference><el-button link type="danger" :disabled="adding">移出</el-button></template>
            </el-popconfirm>
          </template>
        </el-table-column>
      </el-table>
    </section>

    <el-dialog v-model="detailDialog" :title="detailWord?.word" width="730px" top="9vh">
      <div v-if="detailWord">
        <div class="definition">
          <WordMeaning :meaning="detailWord.meaning" />
          <router-link :to="{ path: '/reading', query: { word: detailWord.word } }">我在哪见过 · 跨篇查用法 →</router-link>
        </div>
        <el-input
          v-model="sentenceInput"
          type="textarea"
          aria-label="包含这个单词的原文句子"
          :rows="2"
          placeholder="（可选）输入包含该单词的原文句子，用于语境释义"
        />
        <div class="ai-buttons">
          <el-button :disabled="!!aiLoading" :loading="aiLoading === 'explain'" @click="runAI('explain')">语境释义</el-button>
          <el-button :disabled="!!aiLoading" :loading="aiLoading === 'examples'" @click="runAI('examples')">例句</el-button>
          <el-button :disabled="!!aiLoading" :loading="aiLoading === 'compare'" @click="runAI('compare')">近义词辨析</el-button>
          <el-button :disabled="!!aiLoading" :loading="aiLoading === 'mnemonic'" @click="runAI('mnemonic')">记忆技巧</el-button>
        </div>

        <el-descriptions v-if="explain" title="语境释义" :column="1" border class="ai-block">
          <el-descriptions-item label="含义">{{ explain.context_meaning }}</el-descriptions-item>
          <el-descriptions-item label="词性">{{ explain.part_of_speech }}</el-descriptions-item>
          <el-descriptions-item label="解释">{{ explain.explanation }}</el-descriptions-item>
          <el-descriptions-item label="用法">{{ explain.usage }}</el-descriptions-item>
        </el-descriptions>

        <div v-if="examples" class="ai-block">
          <h4>例句</h4>
          <ul>
            <li v-for="(e, i) in examples.examples" :key="i">
              <p>{{ e.en }}</p>
              <p class="zh">{{ e.zh }}</p>
            </li>
          </ul>
          <p v-if="examples.usage" class="zh">用法：{{ examples.usage }}</p>
        </div>

        <div v-if="compare" class="ai-block">
          <h4>近义词辨析</h4>
          <el-table :data="compare.differences">
            <el-table-column prop="word" label="单词" width="120" />
            <el-table-column prop="meaning" label="词义区别" show-overflow-tooltip />
            <el-table-column prop="usage" label="场景" show-overflow-tooltip />
          </el-table>
        </div>

        <div v-if="mnemonic" class="ai-block">
          <h4>记忆技巧</h4>
          <p>{{ mnemonic.roots }}</p>
          <p>{{ mnemonic.tips }}</p>
          <p v-if="mnemonic.caveat" class="zh">注意：{{ mnemonic.caveat }}</p>
        </div>
      </div>
    </el-dialog>
  </div>
</template>

<style scoped>
.lookup, .notebook { padding: 22px 24px; }
.lookup { margin-bottom: 24px; background: #f1faff; border-color: #d1effe; }
.lookup form { display: grid; grid-template-columns: minmax(0,1fr) 165px auto; gap: 14px; align-items: center; }
.lookup :deep(.el-input__prefix .el-icon) { font-size: 20px; }
.search-results { background: #fff; margin: 24px -24px -22px; padding: 22px 24px; border-radius: 0 0 18px 18px; }
.notebook .section-heading { margin-bottom: 16px; }
.term { background: transparent; padding: 4px 0; border: none; text-align: left; word-break: normal; overflow-wrap: anywhere; font-weight: 700; color: var(--ink); font-size: 17px; }
.term:hover { color: var(--blue-text); }
.blank-state { line-height: 1.6; }
.level { color: var(--muted); font-weight: 650; }
.status { display: inline-block; padding: 2px 10px; border-radius: 9px; font-weight: 600; font-size: 13px; color: var(--blue-text); background: var(--blue-wash); }
.LEARNING { color: #ac6400; background: #fff5db; }
.REVIEWING { color: #8553c0; background: #f5edff; }
.MASTERED { color: var(--green-text); background: var(--green-wash); }
.definition { margin: 0 0 21px; font-size: 16px; }
.ai-buttons { display: flex; gap: 12px; margin-top: 15px; }
.ai-buttons .el-button { margin: 0; }
.ai-block { margin-top: 24px; line-height: 1.75; overflow-wrap: anywhere; }
.ai-block h4 { font-size: 16px; margin-bottom: 7px; }
.ai-block li { margin-bottom: 10px; }
.zh { color: var(--muted); }
</style>
