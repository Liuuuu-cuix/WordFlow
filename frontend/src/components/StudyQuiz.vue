<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { ElProgress } from 'element-plus'
import type { StudyQuestion } from '../api'
import { articleQuestion } from '../router'
import ArtIcon from './ArtIcon.vue'
import WordMeaning from './WordMeaning.vue'

const props = defineProps<{ questions: StudyQuestion[] }>()
defineEmits<{ restart: [] }>()
const round = ref(props.questions)
const index = ref(0)
const answer = ref('')
const hint = ref(false)
const checked = ref(false)
const attempts = ref<{ question: StudyQuestion; correct: boolean; input: string }[]>([])
const input = ref<HTMLInputElement>()
const current = computed(() => round.value[index.value])
const mistakes = computed(() => attempts.value.filter(a => !a.correct))
const progress = computed(() => Math.round(attempts.value.length / round.value.length * 100))

onMounted(() => input.value?.focus())

function grade(skip = false) {
  if (!current.value || checked.value || (!skip && !answer.value.trim())) return
  const input = skip ? '' : answer.value.trim()
  const correct = input.toLowerCase() === current.value.answer.trim().toLowerCase()
  attempts.value.push({ question: current.value, input, correct })
  checked.value = true
}

function advance(repeat?: StudyQuestion[]) {
  if (repeat) {
    round.value = repeat
    attempts.value = []
    index.value = 0
  } else {
    index.value++
  }
  checked.value = false
  answer.value = ''
  hint.value = false
  nextTick(() => input.value?.focus())
}
</script>

<template>
  <section v-if="current" class="quiz">
    <div class="status">
      <span>{{ current.kind === 'cloze' ? '原句填空' : '释义拼写' }}</span>
      <span>第 {{ index + 1 }} / {{ round.length }} 题</span>
    </div>
    <el-progress :percentage="progress" :show-text="false" :stroke-width="14" color="#71d22c" />
    <div v-if="current.kind === 'cloze'" class="prompt">
      <p>根据语境填入原文中的英文词形。</p>
      <div lang="en">{{ current.question }}</div>
    </div>
    <div v-else class="prompt">
      <p>写出对应的英文单词。</p>
      <WordMeaning :meaning="current.question" />
    </div>
    <form v-if="!checked" @submit.prevent="grade()">
      <input v-model="answer" ref="input" aria-label="英文答案" autocomplete="off" autocapitalize="none"
        maxlength="64" :spellcheck="false" lang="en" placeholder="输入英文答案" />
      <p v-if="hint" class="hint" role="status">首字母 {{ current.answer[0] }}，共 {{ current.answer.length }} 个字符。</p>
      <div class="controls">
        <el-button link type="primary" native-type="button" :disabled="hint" @click="hint = true">看提示</el-button>
        <div>
          <el-button native-type="button" @click="grade(true)">不会</el-button>
          <el-button native-type="submit" type="primary" :disabled="!answer.trim()">核对答案</el-button>
        </div>
      </div>
    </form>
    <div v-else aria-live="polite">
      <div class="feedback" :class="{ correct: attempts[index].correct }">
        <strong>{{ attempts[index].correct ? '回答正确' : '参考答案' }} · {{ current.answer }}</strong>
        <p v-if="!attempts[index].correct && attempts[index].input">你的答案为 {{ attempts[index].input }}</p>
      </div>
      <div class="explanation">
        <strong v-if="current.word !== current.answer.toLowerCase()">原形 {{ current.word }}</strong>
        <WordMeaning v-if="current.question !== current.meaning" :meaning="current.meaning" />
        <template v-if="current.source">
          <p lang="en">{{ current.source.sentence }}</p>
          <small>
            来自 {{ current.source.filename }}
            <span v-if="current.source.context_meaning"> · 文中义 {{ current.source.context_meaning }}</span>
            <router-link replace :to="articleQuestion(current.source.document_id)">问这篇文章</router-link>
          </small>
        </template>
        <p v-if="current.tip" class="tip">AI 助记 · {{ current.tip }}</p>
      </div>
      <el-button type="primary" @click="advance()">
        {{ index + 1 === round.length ? '查看本轮结果' : '下一题' }}
      </el-button>
    </div>
  </section>
  <section v-else class="summary" aria-live="polite">
    <ArtIcon :name="mistakes.length ? 'target' : 'trophy'" />
    <h4>本轮答对 {{ round.length - mistakes.length }} / {{ round.length }} 题</h4>
    <ul v-if="mistakes.length">
      <li v-for="a in mistakes" :key="a.question.word">
        <strong>{{ a.question.answer }}</strong>
        <span>{{ a.input ? '你填写了 ' + a.input : '本题跳过' }}</span>
        <p>{{ a.question.source?.sentence || a.question.meaning }}</p>
      </li>
    </ul>
    <p v-else>本轮全部答对了。</p>
    <div class="controls">
      <el-button @click="$emit('restart')">换个任务</el-button>
      <el-button v-if="mistakes.length" type="primary" @click="advance(mistakes.map(a => a.question))">
        重练错题（{{ mistakes.length }}）
      </el-button>
      <el-button v-else type="primary" @click="advance(props.questions)">再练整组</el-button>
    </div>
  </section>
</template>

<style scoped>
.quiz, .summary { margin-top: 26px; }
.summary .art-icon { width: 76px; margin: 0 auto 12px; }
.summary > h4, .summary > p { text-align: center; }
.status, .controls { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 12px; }
.status, .hint, .prompt > p, small, li span { font-size: 14px; color: var(--muted); }
.status { margin-bottom: 10px; }
.status span:first-child { color: var(--blue-text); font-weight: 600; }
.prompt { margin: 32px 0; font-size: 20px; }
.prompt [lang="en"] { font-size: 22px; line-height: 1.6; }
p, h4 { margin: 0; }
.prompt p { margin-bottom: 8px; }
form input {
  width: 100%;
  padding: 12px 14px;
  border-radius: 12px;
  border: 2px solid var(--el-border-color);
  background: var(--soft);
  color: inherit;
  font: inherit;
  font-size: 18px;
  box-sizing: border-box;
}
input:focus { outline: 3px solid var(--blue-wash); border-color: var(--blue); background: white; }
.hint { margin-top: 10px; }
.controls { margin-top: 20px; }
.el-button { margin: 0; }
.controls .el-button + .el-button { margin-left: 8px; }
.feedback, .tip { padding: 12px 16px; border-radius: 10px; }
.feedback { background: #fff3ea; color: #9c4c16; }
.correct { background: var(--green-wash); color: var(--green-text); }
.explanation { display: grid; gap: 10px; margin: 16px 0; }
.explanation a { color: var(--blue-text); margin-left: 8px; white-space: nowrap; }
.tip { background: #f0f6ff; color: #275694; }
.summary h4 { font-size: 22px; margin-bottom: 10px; }
ul { list-style: none; padding: 0; }
li { padding: 12px 0; border-top: 1px solid #e6edf4; }
li span { margin-left: 12px; }
</style>
