<script setup lang="ts">
import { ref } from 'vue'
import type { Action, Source } from '../api/reading'

defineProps<{ row: Source; action: Action; disabled: boolean }>()
defineEmits<{ context: []; analyze: [action: 'syntax' | 'similar' | 'expressions' | 'practice']; lookup: [word: string] }>()
const show = ref(false)
function selected(text: string) {
  const selection = window.getSelection()?.toString().trim()
  return selection && text.includes(selection) && /^[a-z]+(?:'[a-z]+)?$/i.test(selection) ? selection : ''
}
const word = ref('')
</script>

<template>
  <article>
    <div class="meta">
      <button type="button" class="origin" :disabled="disabled" @click="$emit('context')">{{ row.filename }} · 第 {{ row.number }} 句 ↗</button>
      <b v-if="row.title">{{ row.title }}</b>
      <b v-else-if="row.sense">{{ row.sense }}</b>
    </div>
    <p class="sentence" lang="en" @mouseup="word = selected(row.text)">
      <template v-if="row.form">{{ row.before }}<mark>{{ row.form }}</mark>{{ row.after }}</template>
      <template v-else>{{ row.text }}</template>
    </p>
    <div v-if="row.tags?.length && ['sentences', 'syntax', 'similar'].includes(action)" class="tags">
      <span v-for="tag in row.tags" :key="tag">{{ tag }}</span>
    </div>
    <p v-if="row.clue">{{ row.clue }}</p>
    <button v-if="row.parts?.length" type="button" class="toggle" @click="show = !show">
      {{ show ? '收起拆解' : '先自己找主干，再展开拆解与翻译' }} {{ show ? '↑' : '↓' }}
    </button>
    <dl v-if="show && row.parts">
      <template v-for="(p, i) in row.parts" :key="i">
        <dt>{{ p.label }}</dt><dd lang="en">{{ p.text }}</dd>
      </template>
    </dl>
    <p v-if="row.note && (!row.parts?.length || show)" class="note">{{ row.note }}</p>
    <div class="tools">
      <el-button v-if="word" link type="primary" :disabled="disabled" @click="$emit('lookup', word)">查 {{ word }}</el-button>
      <el-button v-if="row.occurrence_id && action !== 'expressions'" link type="primary" :disabled="disabled" @click="$emit('analyze', 'expressions')">其他说法</el-button>
      <el-button v-if="row.occurrence_id && ['word','senses'].includes(action)" link type="primary" :disabled="disabled" @click="$emit('analyze','practice')">换篇考我</el-button>
      <el-button v-if="!row.parts?.length" link type="primary" :disabled="disabled" @click="$emit('analyze','syntax')">拆解句子</el-button>
      <el-button v-if="action !== 'similar'" link type="primary" :disabled="disabled" @click="$emit('analyze','similar')">相似句式</el-button>
    </div>
  </article>
</template>
<style scoped>
article { min-width: 0; padding: 19px 21px; border-radius: 16px; border: 2px solid var(--line); overflow-wrap: anywhere; }
.meta,.tools,.tags { display: flex; align-items: center; gap: 8px 14px; flex-wrap: wrap; }
.meta { justify-content: space-between; font-size: 14px; }
.meta b { color: #63702b; background: #f0f8dc; border-radius: 8px; padding: 3px 9px; }
.origin,.toggle { background: none; border: 0; padding: 0; font-size: 14px; color: var(--blue-text); text-align: left; font-weight: 650; }
.sentence { margin: 12px 0; font: 19px/1.65 Georgia, 'Times New Roman', serif; color: var(--ink); }
mark { background: #ffedb2; color: #744100; padding: 1px 3px; border-radius: 4px; }
.tags { gap: 6px; margin: 10px 0; }
.tags span { font-size: 13px; color: #764aa8; background: #f7f0ff; border-radius: 7px; padding: 2px 8px; }
dl { display: grid; grid-template-columns: minmax(75px, 24%) 1fr; gap: 6px 10px; padding: 12px; background: var(--soft); border-radius: 12px; }
dt { color: #6e4c99; font-size: 14px; font-weight: 650; }
dd { margin: 0; }
.note { margin-top: 10px; }
.tools:not(:empty) { margin-top: 14px; }
.tools .el-button { margin: 0; }
</style>
