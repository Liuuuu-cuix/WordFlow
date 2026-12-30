<script setup lang="ts">
import { computed, ref } from 'vue'
import { ElInput } from 'element-plus'
import { submitReading, type ReadingQuestion } from '../api/reading'
const props = defineProps<{ questions: ReadingQuestion[] }>()
const index = ref(0)
const item = computed(() => props.questions[index.value])
const value = ref('')
const saving = ref(false)
const result = ref<boolean>()
const correct = ref(0)
const done = ref(false)
const newID = () => Array.from(crypto.getRandomValues(new Uint32Array(4)), n => n.toString(16).padStart(8,'0')).join('')
let requestId = newID()
async function submit() {
  if (!item.value || result.value !== undefined || !value.value.trim() || saving.value) return
  saving.value = true
  try {
    const data = await submitReading(item.value, value.value.trim(), requestId)
    result.value = data.correct
    if (data.correct) correct.value++
  } catch {
    // Keep both input and request ID for a safe retry.
  } finally {
    saving.value = false
  }
}
function next() {
  if (index.value + 1 === props.questions.length) { done.value = true; return }
  index.value++
  value.value = ''
  result.value = undefined
  requestId = newID()
}
</script>
<template>
  <section class="quiz panel" aria-label="换篇练习">
    <header class="section-heading">
      <h2>换篇练习</h2>
      <span class="count">{{ done ? '已完成' : (index + 1) + ' / ' + questions.length }}</span>
    </header>
    <div v-if="done" role="status">
      <h3>答对 {{ correct }} / {{ questions.length }} 题</h3>
      <p>已记录本次练习。下次会优先选你练得较少的原句，单词本的复习时间保持不变。</p>
    </div>
    <form v-else @submit.prevent="submit">
      <p>{{ item.kind === 'sense' ? '加亮的单词在这里是什么意思？' : '请填入 ' + item.source.lemma + ' 在原文中的实际词形。' }}</p>
      <blockquote v-if="item.kind === 'sense'" lang="en">{{ item.source.before }}<mark>{{ item.source.form }}</mark>{{ item.source.after }}</blockquote>
      <blockquote v-else lang="en">{{ item.question }}</blockquote>
      <div v-if="item.options" class="choices">
        <label v-for="opt in item.options" :key="opt" :class="{ picked: value === opt }">
          <input v-model="value" type="radio" name="meaning" :value="opt" :disabled="saving || result !== undefined" /> {{ opt }}
        </label>
      </div>
      <el-input v-else v-model="value" aria-label="原文词形" autocomplete="off" :disabled="saving || result !== undefined" />
      <div v-if="result !== undefined" role="status" class="feedback">
        <b>{{ result ? '答对了' : '再看一下原句' }} · {{ item.kind === 'sense' ? item.source.sense : item.source.form }}</b>
        <p v-if="item.kind === 'cloze'" lang="en">{{ item.source.text }}</p>
        <p>{{ item.source.clue }}</p>
        <small>{{ item.source.filename }} · 第 {{ item.source.number }} 句</small>
      </div>
      <footer>
        <span>练习记录独立保存，不改变复习计划。</span>
        <el-button v-if="result === undefined" type="primary" native-type="submit" :loading="saving" :disabled="!value.trim()">核对答案</el-button>
        <el-button v-else type="primary" native-type="button" @click="next">{{ index + 1 === questions.length ? '查看成绩' : '下一题' }}</el-button>
      </footer>
    </form>
  </section>
</template>
<style scoped>
.quiz { padding: 23px 26px; margin: 20px 0; border-color: #c6e9b1; }
blockquote { margin: 12px 0 18px; font: 19px/1.7 Georgia, serif; }
mark { color: #754b00; background: #ffedb2; border-radius: 4px; }
.choices, footer { display: flex; flex-wrap: wrap; gap: 10px; align-items: center; }
.choices label { padding: 8px 15px; border: 2px solid var(--line); border-radius: 12px; cursor: pointer; }
.picked { background: var(--blue-wash); border-color: #82d7fa !important; }
.feedback { margin-top: 14px; padding: 15px; background: var(--soft); border-radius: 12px; }
footer { margin-top: 17px; justify-content: space-between; font-size: 14px; color: var(--muted); }
</style>
