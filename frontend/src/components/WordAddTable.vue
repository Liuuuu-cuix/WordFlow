<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { ElCheckbox, ElMessage, ElTable, ElTableColumn, ElTag } from 'element-plus'
import { api } from '../api'

interface WordRow {
  word_id: number
  word: string
  in_notebook?: boolean
}

const props = defineProps<{
  words: WordRow[]
  notebookIds?: Set<number>
  disabled?: boolean
  height?: number
  maxHeight?: string
  emptyText: string
}>()
const emit = defineEmits<{ added: [ids: number[]] }>()
const adding = defineModel<boolean>('adding', { default: false })
const selected = ref(new Set<number>())
const available = computed(() => [...new Set(props.words.filter(w => !isAdded(w)).map(w => w.word_id))])
const selectedIds = computed(() => available.value.filter(id => selected.value.has(id)))
const busy = computed(() => props.disabled || adding.value)
const progress = ref(0)
const total = ref(0)
let disposed = false

watch(() => props.words, () => selected.value.clear())
onUnmounted(() => { disposed = true })

function isAdded(word: WordRow) {
  return word.in_notebook || props.notebookIds?.has(word.word_id)
}

function toggle(id: number) {
  if (selected.value.has(id)) selected.value.delete(id)
  else selected.value.add(id)
}

async function add(ids: number[]) {
  if (busy.value || !ids.length) return
  adding.value = true
  total.value = ids.length
  progress.value = 0
  const added: number[] = []
  let created = 0
  try {
    // 后端按词添加。限制并发，长文章也不会一次发出所有请求。
    const batchSize = 5
    for (let i = 0; i < ids.length; i += batchSize) {
      const batch = ids.slice(i, i + batchSize)
      const results = await Promise.allSettled(batch.map(id => api.learnWord(id, ids.length > 1)))
      if (disposed) return
      results.forEach((result, index) => {
        const id = batch[index]
        if (result.status === 'fulfilled') {
          if (result.value.created) created++
          added.push(id)
          selected.value.delete(id)
        } else {
          selected.value.add(id)
        }
      })
      progress.value += batch.length
    }
    if (added.length) emit('added', added)
    const failed = ids.length - added.length
    if (failed) {
      // 单个请求的错误由 HTTP 拦截器提示。
      if (ids.length > 1) ElMessage.warning(`新增 ${created} 个单词，${failed} 个添加失败，已保留勾选`)
    } else {
      ElMessage.success(created ? `已将 ${created} 个单词加入单词本` : '所选单词已在单词本中')
    }
  } finally {
    adding.value = false
  }
}
</script>

<template>
  <div v-if="words.length" class="toolbar">
    <span class="summary" role="status">
      <template v-if="adding">正在添加 {{ progress }} / {{ total }}</template>
      <template v-else-if="available.length">可添加 {{ available.length }} 个单词</template>
      <template v-else>已全部加入单词本</template>
    </span>
    <div class="buttons">
      <el-button type="primary" :disabled="busy || !selectedIds.length" @click="add(selectedIds)">
        添加所选（{{ selectedIds.length }}）
      </el-button>
      <el-button type="primary" plain :disabled="busy || !available.length" @click="add(available)">
        一键添加全部
      </el-button>
    </div>
  </div>
  <el-table :data="words" :height="height" :max-height="maxHeight" :empty-text="emptyText">
    <!-- @vue-generic {WordRow} -->
    <el-table-column width="44" align="center" fixed="left">
      <template #header>
        <el-checkbox
          aria-label="全选可添加的单词"
          :disabled="busy || !available.length"
          :model-value="available.length > 0 && selectedIds.length === available.length"
          :indeterminate="selectedIds.length > 0 && selectedIds.length < available.length"
          @change="selected = new Set($event ? available : [])"
        />
      </template>
      <template #default="{ row }">
        <el-checkbox
          :aria-label="`选择 ${row.word}`"
          :disabled="busy || isAdded(row)"
          :model-value="!isAdded(row) && selected.has(row.word_id)"
          @change="toggle(row.word_id)"
        />
      </template>
    </el-table-column>
    <slot name="word">
      <el-table-column label="单词" min-width="116">
        <template #default="{ row }"><strong lang="en">{{ row.word }}</strong></template>
      </el-table-column>
    </slot>
    <slot />
    <!-- @vue-generic {WordRow} -->
    <el-table-column label="操作" width="90" align="center" fixed="right">
      <template #default="{ row }">
        <el-tag v-if="isAdded(row)" type="success" size="small">已加入</el-tag>
        <el-button v-else link type="primary" :disabled="busy" @click="add([row.word_id])">加入</el-button>
      </template>
    </el-table-column>
  </el-table>
</template>

<style scoped>
.toolbar, .buttons {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}
.toolbar {
  justify-content: space-between;
  margin-bottom: 19px;
}
.summary {
  color: var(--el-text-color-regular);
  font-size: 14px;
}
.buttons .el-button {
  margin: 0;
}
strong { font-size: 16px; color: var(--ink); }
</style>
