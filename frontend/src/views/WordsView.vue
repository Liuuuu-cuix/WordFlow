<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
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

const searchQuery = ref('')
const searchLevel = ref('')
const searchResults = ref<{ word_id: number; word: string; meaning: string }[]>([])
const searching = ref(false)
const adding = ref(false)

const detailWord = ref<{ id: number; word: string; sentence?: string } | null>(null)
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
    notebook.value = await api.notebook('')
  } finally {
    loading.value = false
  }
}

onMounted(load)

async function search() {
  if (adding.value || searching.value) return
  searching.value = true
  try {
    const results = await api.searchWords(searchQuery.value, searchLevel.value)
    searchResults.value = results.map(({ id, word, meaning }) => ({ word_id: id, word, meaning }))
  } finally {
    searching.value = false
  }
}

async function unlearn(id: number) {
  await api.unlearnWord(id)
  ElMessage.success('已移出单词本')
  await load()
}

function openDetail(wordId: number, word: string) {
  detailWord.value = { id: wordId, word }
  explain.value = null
  examples.value = null
  compare.value = null
  mnemonic.value = null
  sentenceInput.value = ''
  detailDialog.value = true
}

async function runAI(kind: 'explain' | 'examples' | 'compare' | 'mnemonic') {
  if (!detailWord.value) return
  aiLoading.value = kind
  try {
    if (kind === 'explain') explain.value = await api.explain(detailWord.value.id, sentenceInput.value || undefined)
    if (kind === 'examples') examples.value = await api.examples(detailWord.value.id)
    if (kind === 'compare') compare.value = await api.compare(detailWord.value.id)
    if (kind === 'mnemonic') mnemonic.value = await api.mnemonic(detailWord.value.id)
  } finally {
    aiLoading.value = ''
  }
}

function statusLabel(s: string) {
  const map: Record<string, string> = {
    NEW: '新学',
    LEARNING: '学习中',
    REVIEWING: '复习中',
    MASTERED: '已掌握',
  }
  return map[s] || s
}
</script>

<template>
  <div>
    <el-row :gutter="16" class="word-panels">
      <el-col :xs="24" :sm="24" :md="10">
        <el-card>
          <template #header>查词并加入单词本</template>
          <el-input v-model="searchQuery" placeholder="输入单词前缀" clearable @keyup.enter="search">
            <template #append>
              <el-button :loading="searching" :disabled="adding" @click="search">搜索</el-button>
            </template>
          </el-input>
          <el-select v-model="searchLevel" placeholder="等级" clearable style="margin: 12px 0; width: 100%">
            <el-option label="四级" value="cet4" />
            <el-option label="六级" value="cet6" />
          </el-select>
          <WordAddTable
            v-model:adding="adding"
            :words="searchResults"
            :notebook-ids="notebookIds"
            :disabled="loading || searching"
            :height="420"
            empty-text="暂无搜索结果"
            @added="load"
          >
            <template #word>
              <el-table-column label="单词与释义" min-width="112">
                <template #default="{ row }">
                  <div class="entry">
                    <strong>{{ row.word }}</strong>
                    <WordMeaning :meaning="row.meaning" />
                  </div>
                </template>
              </el-table-column>
            </template>
          </WordAddTable>
        </el-card>
      </el-col>

      <el-col :xs="24" :sm="24" :md="14">
        <el-card>
          <template #header>我的单词本</template>
          <el-table :data="notebook" v-loading="loading" height="560">
            <el-table-column label="单词与释义">
              <template #default="{ row }">
                <div class="entry notebook">
                  <div class="term">
                    <strong>{{ row.word }}</strong>
                    <span class="status">{{ statusLabel(row.status) }}</span>
                  </div>
                  <WordMeaning :meaning="row.meaning" />
                  <div class="actions">
                    <el-button link type="primary" @click="openDetail(row.word_id, row.word)">详情 / AI</el-button>
                    <el-button link type="danger" :disabled="adding" @click="unlearn(row.word_id)">移出</el-button>
                  </div>
                </div>
              </template>
            </el-table-column>
          </el-table>
        </el-card>
      </el-col>
    </el-row>

    <el-dialog v-model="detailDialog" :title="detailWord?.word" width="720px">
      <div v-if="detailWord">
        <el-input
          v-model="sentenceInput"
          type="textarea"
          :rows="2"
          placeholder="（可选）输入包含该单词的原文句子，用于语境释义"
        />
        <div class="ai-buttons">
          <el-button :loading="aiLoading === 'explain'" @click="runAI('explain')">语境释义</el-button>
          <el-button :loading="aiLoading === 'examples'" @click="runAI('examples')">例句</el-button>
          <el-button :loading="aiLoading === 'compare'" @click="runAI('compare')">近义词辨析</el-button>
          <el-button :loading="aiLoading === 'mnemonic'" @click="runAI('mnemonic')">记忆技巧</el-button>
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
.word-panels {
  row-gap: 16px;
}
.word-panels .el-card {
  container-type: inline-size;
}
.entry {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 6px 12px;
  align-items: center;
  padding-block: 3px;
  font-family: system-ui, "Microsoft YaHei", sans-serif;
}
.entry strong {
  color: var(--el-text-color-primary);
  font-size: 16px;
  word-break: normal;
  overflow-wrap: anywhere;
}
.term {
  display: flex;
  flex-wrap: wrap;
  gap: 2px 10px;
  align-items: baseline;
}
.status {
  color: var(--el-text-color-regular);
  font-size: 12px;
}
.actions {
  white-space: nowrap;
}
@container (380px <= width < 530px) {
  .notebook {
    grid-template-columns: minmax(0, 1fr) auto;
  }
  .notebook .actions {
    grid-column: 2;
    grid-row: 1 / 3;
  }
}
@container (min-width: 530px) {
  .entry {
    grid-template-columns: 105px minmax(0, 1fr);
  }
  .notebook {
    grid-template-columns: 112px minmax(0, 1fr) auto;
  }
}
.ai-buttons {
  margin: 12px 0;
}
.ai-block {
  margin-top: 16px;
}
.zh {
  color: var(--el-text-color-secondary);
}
</style>
