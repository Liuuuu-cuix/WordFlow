<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, reactive, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { isAxiosError } from 'axios'
import {
  ArrowRight, Calendar, ChatDotRound, Clock, Collection, Document, Lock, Reading, Refresh,
} from '@element-plus/icons-vue'
import { api, type DocumentItem, type RAGAnswer, type StudyPreset, type StudyResult } from '../api'
import { articleQuestion } from '../router'
import StudyResults from '../components/StudyResults.vue'

const examples = {
  study: [
    { label: '昨天的错词', text: '找出我昨天忘记的单词，结合上传文章里的原句，出 5 道练习题。' },
    { label: '近 7 天的原句', text: '列出近 7 天我忘记或记得模糊的 8 个单词，附上对应原句，不出题。' },
    { label: '到期词拼写', text: '用当前到期的单词出 5 道看中文写英文的拼写题。' },
  ],
  chat: [
    { label: '概括主旨', text: '这篇文章主要讲了什么？请用中文概括。' },
    { label: '梳理论据', text: '作者用了哪些例子来支持自己的观点？请引用原文。' },
    { label: '解释长难句', text: '请选出文中一个长难句，拆解句子结构并给出中文翻译。' },
  ],
}
const presets = [
  { key: 'yesterday', label: '昨天忘记的词', icon: Calendar },
  { key: 'recent', label: '近 7 天薄弱词', icon: Reading },
  { key: 'due', label: '当前到期词', icon: Clock },
  { key: 'notebook', label: '单词本新词', icon: Collection },
] as const

const route = useRoute()
const router = useRouter()
const mode = computed(() => route.query.mode === 'chat' ? 'chat' : 'study')
const chat = computed(() => mode.value === 'chat')
const drafts = reactive({ study: examples.study[0].text, chat: '' })
const result = ref<StudyResult>()
const answer = ref<(RAGAnswer & { question: string })>()
const input = ref<HTMLTextAreaElement>()
const reply = ref<HTMLElement>()
const error = ref('')
const pending = ref('')
const controller = shallowRef<AbortController>()
const loading = computed(() => !!controller.value)

const docs = ref<DocumentItem[]>([])
const docId = ref<number>()
const selectedDoc = computed(() => docs.value.find(d => d.id === docId.value))
const docError = ref('')
const docRequest = shallowRef<AbortController>()
const canSubmit = computed(() =>
  !!drafts[mode.value].trim() && (!chat.value || (!!selectedDoc.value && !docRequest.value && !docError.value)),
)

function describeError(err: unknown) {
  if (!isAxiosError(err)) return err instanceof Error ? err.message : '请求失败，请重试。'
  if (err.response?.data?.message) return err.response.data.message
  if (err.code === 'ECONNABORTED') return '请求超时，请重试。'
  if (!err.response) return '连接失败，请检查网络后重试。'
  if (err.response.status === 404) return '未找到助手接口，请检查 WordFlow 后端是否已更新。'
  return `服务暂时不可用（HTTP ${err.response.status}），请稍后重试。`
}

async function loadDocuments() {
  if (docRequest.value) return
  const task = new AbortController()
  docRequest.value = task
  docError.value = ''
  try {
    const list = await api.documents({ signal: task.signal, silent: true })
    if (task.signal.aborted) return
    docs.value = (list ?? []).filter(d => d.status === 'completed')
    if (!selectedDoc.value) answer.value = undefined
  } catch (err) {
    if (!task.signal.aborted) docError.value = describeError(err)
  } finally {
    if (docRequest.value === task) docRequest.value = undefined
  }
}

function cancel() {
  controller.value?.abort()
  controller.value = undefined
}

watch([mode, () => route.query.doc], ([next, id]) => {
  cancel()
  error.value = ''
  if (next !== 'chat') return
  const requested = typeof id === 'string' && /^\d+$/.test(id) ? Number(id) : undefined
  if (requested !== docId.value) {
    docId.value = requested
    answer.value = undefined
  }
  if (docError.value || !docs.value.length || (requested && !selectedDoc.value)) loadDocuments()
}, { immediate: true })

onBeforeUnmount(() => {
  cancel()
  docRequest.value?.abort()
})

async function run(preset?: StudyPreset) {
  if (loading.value || (preset ? chat.value : !canSubmit.value)) return
  const task = new AbortController()
  controller.value = task
  error.value = ''
  try {
    if (chat.value) {
      const doc = selectedDoc.value
      if (!doc) return
      const question = drafts.chat.trim()
      pending.value = '正在查找原文并整理回答…'
      const data = await api.chat(doc.id, question, task.signal)
      if (task.signal.aborted) return
      answer.value = { ...data, question }
      await nextTick()
      reply.value?.focus()
    } else {
      pending.value = preset ? '正在整理你的单词…' : '正在分析学习目标，选择练习材料…'
      const data = await api.study(preset ? { preset } : { goal: drafts.study.trim() }, task.signal)
      if (!task.signal.aborted) result.value = data
    }
  } catch (err) {
    if (!task.signal.aborted) error.value = describeError(err)
  } finally {
    if (controller.value === task) controller.value = undefined
  }
}

async function editPrompt(text: string) {
  drafts[mode.value] = text
  error.value = ''
  await nextTick()
  input.value?.focus()
}
</script>

<template>
  <div class="assistant">
    <div class="heading">
      <h2>
        <svg class="mark" viewBox="0 0 32 32" fill="currentColor" aria-hidden="true">
          <path d="M13 4C14.6 12.8 16.2 14.4 25 16c-8.8 1.6-10.4 3.2-12 12C11.4 19.2 9.8 17.6 1 16 9.8 14.4 11.4 12.8 13 4Z"/>
          <path d="M24 0c.8 4.5 1.5 5.2 6 6-4.5.8-5.2 1.5-6 6-.8-4.5-1.5-5.2-6-6 4.5-.8 5.2-1.5 6-6Zm2 20c.6 3.6 1.4 4.4 5 5-3.6.6-4.4 1.4-5 5-.6-3.6-1.4-4.4-5-5 3.6-.6 4.4-1.4 5-5Z"/>
        </svg>
        AI助手
      </h2>
      <div class="modes" role="group" aria-label="助手模式">
        <button type="button" :aria-pressed="!chat" @click="router.replace('/assistant')">
          <el-icon><Reading /></el-icon>词汇练习
        </button>
        <button type="button" :aria-pressed="chat" @click="router.replace(articleQuestion(docId))">
          <el-icon><ChatDotRound /></el-icon>文章问答
        </button>
      </div>
    </div>

    <section v-if="chat || !result" class="composer surface">
      <h3>{{ chat ? '想了解文章的哪一部分？' : '今天想练什么？' }}</h3>
      <p class="muted">{{ chat ? '选择一篇已处理的文章，回答会附上相关的原文片段。' : '说说想复习哪些词、练几题，或让我帮你找回文章里的原句。' }}</p>

      <div class="input-box">
        <div v-if="chat" class="document-picker">
          <el-icon><Document /></el-icon>
          <span v-if="docRequest" role="status">正在加载文章…</span>
          <span v-else-if="docError" class="doc-error" role="alert">文章加载失败。{{ docError }}</span>
          <span v-else-if="!docs.length">暂无已处理完成的文章，<router-link to="/documents">去我的资料</router-link></span>
          <el-select v-else :model-value="selectedDoc?.id" :disabled="loading" filterable
            aria-label="选择文章" :placeholder="docId ? '原文章已不可用，请重新选择' : '选择一篇文章'"
            @change="(id: number) => router.replace(articleQuestion(id))">
            <el-option v-for="d in docs" :key="d.id" :label="d.filename" :value="d.id" />
          </el-select>
          <button type="button" class="refresh" :disabled="loading || !!docRequest" @click="loadDocuments">
            <el-icon><Refresh /></el-icon>刷新
          </button>
        </div>
        <textarea ref="input" v-model="drafts[mode]" :maxlength="chat ? undefined : 300" :disabled="loading" rows="3"
          :aria-label="chat ? '文章问题' : '学习目标'"
          :placeholder="chat ? '针对所选文章提问，例如，作者是怎样得出结论的？' : '例如，结合原句考考我今天忘记的单词'"
          @keydown.ctrl.enter.prevent="run()" @keydown.meta.enter.prevent="run()" />
        <div class="toolbar">
          <span class="muted">{{ chat ? 'Ctrl + Enter 提问' : drafts.study.length + ' / 300' }}</span>
          <el-button v-if="loading" size="large" @click="cancel">取消</el-button>
          <el-button v-else type="primary" size="large" :disabled="!canSubmit" @click="run()">
            {{ chat ? '提问' : '开始任务' }} <el-icon><ArrowRight /></el-icon>
          </el-button>
        </div>
      </div>
      <div class="examples" role="group" aria-label="示例">
        <button v-for="s in examples[mode]" :key="s.label" type="button" :disabled="loading"
          :aria-pressed="drafts[mode] === s.text" @click="editPrompt(s.text)">{{ s.label }}</button>
      </div>
      <p v-if="loading" class="progress" role="status">{{ pending }}</p>
      <el-alert v-if="error" type="error" :title="error" show-icon :closable="false" />
      <p class="privacy">
        <el-icon><Lock /></el-icon>
        {{ chat ? 'AI 会收到你的问题和所选文章中检索到的相关片段。' : 'AI 会收到学习目标、选中的英文单词和步骤统计。文章原句仅在 WordFlow 内查找。' }}
      </p>
    </section>

    <section v-if="!chat && !result" class="quick">
      <h3>快捷练习</h3>
      <p class="muted">直接出题，每组最多 5 题，不调用大模型。</p>
      <div class="presets">
        <button v-for="p in presets" :key="p.key" :disabled="loading" type="button"
          class="surface" @click="run(p.key)">
          <el-icon><component :is="p.icon" /></el-icon>{{ p.label }}
        </button>
      </div>
    </section>

    <!-- 保持练习组件挂载，以便查看原文问答后能接着答题。 -->
    <StudyResults v-if="result" v-show="!chat" :result="result" @restart="result = undefined" />

    <section v-if="chat && answer" ref="reply" class="reply surface" tabindex="-1" aria-label="文章回答">
      <div class="reply-heading">
        <h3>回答</h3>
        <el-button link type="primary" :disabled="loading" @click="editPrompt('')">再问一个问题</el-button>
      </div>
      <p class="muted">{{ answer.question }}</p>
      <p class="answer">{{ answer.answer }}</p>
      <template v-if="answer.sources.length">
        <h4>参考原文片段 · {{ selectedDoc?.filename }}</h4>
        <blockquote v-for="(s, i) in answer.sources" :key="s.chunk_id">
          <span>[{{ i + 1 }}]</span><p lang="en">{{ s.content }}</p>
        </blockquote>
      </template>
    </section>
  </div>
</template>

<style scoped>
.assistant {
  max-width: 956px;
  margin: 12px auto 48px;
  color: #1a304c;
  font: 15px/1.65 system-ui, "Microsoft YaHei", sans-serif;
  overflow-wrap: anywhere;
}
.heading, h2, .modes, .modes button, .toolbar, .examples, .presets button, .privacy,
.document-picker, .refresh, .reply-heading {
  display: flex;
  align-items: center;
  gap: 10px;
}
.heading, .toolbar, .reply-heading { justify-content: space-between; }
.heading { margin-bottom: 20px; }
h2, h3, h4, p { margin: 0; }
h2 { font-size: 22px; }
h3 { font-size: 19px; }
h4 { font-size: 15px; }
.mark { color: #1768d3; background: #e6f2ff; width: 25px; height: 25px; padding: 7px; border-radius: 12px; }
button { cursor: pointer; font: inherit; }
button:disabled { cursor: default; opacity: .6; }
.modes { gap: 4px; padding: 4px; border-radius: 12px; background: #f0f4f9; }
.modes button {
  flex: 1;
  justify-content: center;
  white-space: nowrap;
  border: none;
  color: #516783;
  background: transparent;
  gap: 7px;
  border-radius: 9px;
  padding: 8px 18px;
  font-size: 14px;
  font-weight: 600;
}
.modes .el-icon { font-size: 17px; }
.modes button:hover { color: #115fae; }
.modes button[aria-pressed="true"] { background: #fff; color: #1466cb; box-shadow: 0 1px 5px #18396920; }
.surface { border: 1px solid #dce5ef; border-radius: 16px; background: white; }
.composer { padding: 26px 32px; background: linear-gradient(115deg, #f4f9ff, #fff 80%); }
.composer h3 { font-size: 25px; }
.muted, .privacy { color: #60738d; font-size: 14px; }
.privacy { gap: 6px; align-items: flex-start; font-size: 13px; margin-top: 18px; }
.input-box {
  margin-top: 18px;
  padding: 18px;
  border-radius: 12px;
  background: white;
  border: 1px solid #c7d6e9;
  box-shadow: 0 4px 14px #1d4a800a;
}
.input-box:focus-within { border-color: #4191ec; box-shadow: 0 0 0 3px #e3effd; }
textarea {
  width: 100%;
  box-sizing: border-box;
  padding: 0;
  color: inherit;
  background: none;
  font: inherit;
  font-size: 16px;
  display: block;
  resize: vertical;
  border: 0;
  outline: none;
}
.toolbar { margin-top: 8px; }
.toolbar .el-button { border-radius: 9px; }
.privacy .el-icon { margin-top: 3px; font-size: 15px; }
.document-picker { margin-bottom: 16px; padding-bottom: 14px; border-bottom: 1px solid #e5edf6; color: #536985; font-size: 14px; }
.document-picker > .el-icon { color: #2776cd; font-size: 20px; }
.document-picker .el-select { min-width: 0; flex: 1; }
.document-picker a { color: #1466bd; }
.doc-error { color: #b83c44; }
.refresh { margin-left: auto; white-space: nowrap; gap: 4px; border: none; color: #1466bd; background: none; padding: 6px 0 6px 6px; }
.examples { flex-wrap: wrap; margin-top: 16px; gap: 8px; }
.examples button {
  background: white;
  border: 1px solid #d7e1ed;
  color: #465e7a;
  border-radius: 18px;
  font-size: 13px;
  padding: 5px 12px;
}
.examples button[aria-pressed="true"], .examples button:hover, .presets button:hover {
  color: #115fae;
  background: #eaf4ff;
  border-color: #b1d5ff;
}
.progress, .el-alert { margin-top: 16px; }
.progress { color: #1466bd; }
.quick { margin: 22px 0; }
.presets { margin-top: 14px; display: grid; grid-template-columns: repeat(4,1fr); gap: 12px; }
.presets button { padding: 16px; color: #233955; font-weight: 500; }
.presets .el-icon { font-size: 21px; color: #2776cd; }
.reply { margin-top: 20px; padding: 26px 34px; scroll-margin-top: 16px; }
.reply:focus { outline: none; }
.reply .muted { margin-top: 6px; }
.answer { margin: 16px 0 0; font-size: 16px; line-height: 1.85; white-space: pre-wrap; }
.reply h4 { margin-top: 22px; border-top: 1px solid #e5edf6; padding-top: 18px; }
blockquote {
  margin: 10px 0 0;
  display: flex;
  gap: 12px;
  background: #f6f9fd;
  color: #405979;
  border-radius: 10px;
  padding: 14px 16px;
  white-space: pre-wrap;
}
blockquote span { color: #1466bd; }
@media (max-width: 780px) {
  .composer, .reply { padding: 18px; }
  .presets { grid-template-columns: repeat(2,1fr); gap: 8px; }
  .presets button { padding: 16px 10px; gap: 6px; font-size: 14px; }
  .composer h3 { font-size: 22px; }
  .input-box { padding: 12px; }
  .examples button { padding-inline: 8px; }
}
@media (max-width: 520px) {
  .heading { flex-direction: column; align-items: stretch; margin-bottom: 14px; }
  .modes button { padding-inline: 6px; }
  .document-picker > .el-icon { display: none; }
  .toolbar .muted { font-size: 12px; }
  .presets button { justify-content: center; }
  .toolbar .el-button { padding-inline: 14px; }
}
</style>
