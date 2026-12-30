<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, reactive, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { isAxiosError } from 'axios'
import { ElAlert, ElOption, ElSelect } from 'element-plus'
import {
  ArrowRight, ChatDotRound, Document, InfoFilled, Reading, Refresh,
} from '@element-plus/icons-vue'
import { api, type DocumentItem, type RAGAnswer, type StudyPreset, type StudyResult } from '../api'
import { articleQuestion } from '../router'
import ArtIcon from '../components/ArtIcon.vue'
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
  { key: 'yesterday', label: '昨天忘记的词', icon: 'calendar' },
  { key: 'recent', label: '近 7 天薄弱词', icon: 'target' },
  { key: 'due', label: '当前到期词', icon: 'bolt' },
  { key: 'notebook', label: '单词本新词', icon: 'book' },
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
    <header class="page-heading">
      <h1><ArtIcon name="bot" />AI 助手</h1>
      <div class="segments modes" role="group" aria-label="助手模式">
        <button type="button" :aria-pressed="!chat" @click="router.replace('/assistant')">
          <el-icon><Reading /></el-icon>词汇练习
        </button>
        <button type="button" :aria-pressed="chat" @click="router.replace(articleQuestion(docId))">
          <el-icon><ChatDotRound /></el-icon>文章问答
        </button>
        <button type="button" @click="router.push('/reading?mode=agent')">跨篇任务 ↗</button>
      </div>
    </header>

    <section v-if="chat || !result" class="composer panel">
      <svg class="sparkles" viewBox="0 0 155 96" fill="none" aria-hidden="true">
        <path d="M61 5q5 30 35 37Q67 48 61 79 55 48 25 42 56 35 61 5" fill="#b68af8"/>
        <path d="M113 36q4 19 23 22-19 4-23 23-3-19-22-23 19-3 22-22" fill="#7dcffe"/>
        <path d="M95 0q2 13 15 15-13 3-15 16-2-13-15-16Q93 13 95 0M15 53q2 12 14 14-12 2-14 14Q13 69 1 67q12-2 14-14" fill="#ffcd43"/>
      </svg>
      <h2>{{ chat ? '想了解文章的哪一部分？' : '今天想练什么？' }}</h2>
      <p class="muted">{{ chat ? '选择一篇文章，短文按全文回答，长文检索相关片段。' : '说说想复习哪些词、练几题，或让我帮你找回文章里的原句。' }}
        <router-link v-if="chat" :to="{path:'/reading',query:{mode:'compare',doc:docId}}">对比其他文章 →</router-link>
      </p>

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
          <span class="muted">{{ chat ? 'Ctrl + Enter 提问' : drafts.study.length + ' / 300　·　Ctrl + Enter 提交' }}</span>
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
        <el-icon aria-hidden="true"><InfoFilled /></el-icon>
        {{ chat ? 'AI 会收到问题和所选文章的全文或相关片段。' : 'AI 会收到学习目标、选中的英文单词和步骤统计。文章原句仅在 WordFlow 内查找。' }}
      </p>
    </section>

    <section v-if="!chat && !result" class="quick">
      <div class="section-heading"><h2>快捷练习</h2><small>每组最多 5 题，无需调用大模型</small></div>
      <div class="presets">
        <button v-for="p in presets" :key="p.key" :disabled="loading" type="button"
          class="panel" @click="run(p.key)">
          <ArtIcon :name="p.icon" />{{ p.label }}
          <el-icon><ArrowRight /></el-icon>
        </button>
      </div>
    </section>

    <!-- 保持练习组件挂载，以便查看原文问答后能接着答题。 -->
    <StudyResults v-if="result" v-show="!chat" :result="result" @restart="result = undefined" />

    <section v-if="chat && answer" ref="reply" class="reply panel" tabindex="-1" aria-label="文章回答">
      <div class="reply-heading">
        <h3>回答</h3>
        <el-button link type="primary" :disabled="loading" @click="editPrompt('')">再问一个问题</el-button>
      </div>
      <p class="muted">{{ answer.question }}</p>
      <p class="answer">{{ answer.answer }}</p>
      <template v-if="answer.sources.length">
        <h4>{{ answer.full_text ? '全文依据' : '参考原文片段' }} · {{ selectedDoc?.filename }}</h4>
        <blockquote v-for="(s, i) in answer.sources" :key="s.chunk_id">
          <span>[{{ i + 1 }}]</span><p lang="en">{{ s.content }}</p>
        </blockquote>
      </template>
    </section>
  </div>
</template>

<style scoped>
.assistant { overflow-wrap: anywhere; }
.modes button { font-size: 15px; padding: 9px 19px; }
.modes .el-icon { font-size: 19px; }
.modes button[aria-pressed=true] { color: #8554d3; }
.composer { position: relative; padding: clamp(24px, 2.3vw, 36px); background: #f7f4ff; border-color: #e7defc; }
.composer h2 { font-size: 25px; margin-bottom: 5px; }
.sparkles { position: absolute; width: 117px; right: 29px; top: 21px; pointer-events: none; }
.muted, .privacy { color: #667889; font-size: 14px; }
.input-box {
  margin-top: 21px;
  padding: 18px 20px;
  border-radius: 16px;
  background: white;
  border: 2px solid #ded6f1;
  box-shadow: 0 3px 0 #e5dff4;
}
.input-box:focus-within { border-color: #bb94ff; box-shadow: 0 3px 0 #d6bcff; }
textarea {
  width: 100%;
  padding: 0;
  background: none;
  font-size: 16px;
  line-height: 1.7;
  display: block;
  resize: vertical;
  min-height: 66px;
  border: 0;
  outline: none;
}
.toolbar, .examples, .presets button, .privacy, .document-picker, .refresh, .reply-heading {
  display: flex;
  align-items: center;
  gap: 10px;
}
.toolbar, .reply-heading { justify-content: space-between; }
.toolbar { margin-top: 9px; }
.toolbar .muted { font-size: 13px; }
.privacy { gap: 7px; align-items: flex-start; font-size: 13px; margin-top: 18px; }
.privacy .el-icon { margin-top: 3px; font-size: 15px; }
.document-picker { margin-bottom: 16px; padding-bottom: 14px; border-bottom: 1px solid var(--line); color: var(--body); font-size: 14px; }
.document-picker > .el-icon { color: var(--purple); font-size: 20px; }
.document-picker .el-select { min-width: 0; flex: 1; }
.doc-error { color: #b83c44; }
.refresh { margin-left: auto; white-space: nowrap; gap: 4px; border: none; color: var(--blue-text); background: none; padding: 6px; font-weight: 650; }
.examples { margin-top: 18px; }
.examples button {
  background: white;
  border: 2px solid #e2dbf1;
  color: #665879;
  border-radius: 12px;
  font-size: 14px;
  padding: 6px 14px;
  font-weight: 600;
}
.examples button[aria-pressed="true"], .examples button:hover { color: #7941bf; background: #eee4ff; border-color: #c9a8f8; }
button:disabled { opacity: .62; }
.progress, .el-alert { margin-top: 16px; }
.progress { color: #7344b3; }
.quick { margin-top: 30px; }
.presets { display: grid; grid-template-columns: repeat(4, minmax(0,1fr)); gap: 16px; }
.presets button {
  padding: 22px 15px;
  color: var(--ink);
  font-weight: 650;
  font-size: 15px;
  border-radius: 16px;
  box-shadow: 0 4px 0 var(--line);
  transition: transform .12s, box-shadow .12s;
}
.presets button:hover { background: #fbf9ff; border-color: #d9c3fb; box-shadow: 0 4px 0 #d9c3fb; }
.presets button:active:not(:disabled) { transform: translateY(4px); box-shadow: none; }
.presets .art-icon { width: clamp(34px, 3vw, 48px); }
.presets .el-icon { font-size: 15px; margin-left: auto; color: #9ca8b3; }
.reply { margin-top: 22px; padding: 26px 32px; scroll-margin-top: 20px; }
.reply:focus { outline: none; }
.reply .muted { margin-top: 6px; }
.answer { margin-top: 16px; font-size: 16px; line-height: 1.85; white-space: pre-wrap; }
.reply h4 { margin-top: 22px; border-top: 2px solid var(--line); padding-top: 18px; }
blockquote {
  margin: 12px 0 0;
  display: flex;
  gap: 12px;
  background: var(--soft);
  color: var(--body);
  border-radius: 12px;
  padding: 14px 16px;
  white-space: pre-wrap;
}
blockquote span { color: var(--blue-text); white-space: nowrap; }
@media (max-width: 1220px) {
  .presets { gap: 10px; }
  .presets button { padding-inline: 10px; font-size: 14px; gap: 8px; justify-content: center; }
  .presets .el-icon { display: none; }
}
</style>
