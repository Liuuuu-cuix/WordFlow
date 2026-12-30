<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { isAxiosError } from 'axios'
import { ElAlert, ElCheckbox, ElDialog, ElInput, ElOption, ElSelect } from 'element-plus'
import { api, type DocumentItem } from '../api'
import { queryReading, type Action, type ReadingRequest, type ReadingResult, type Source } from '../api/reading'
import ArtIcon from '../components/ArtIcon.vue'
import ReadingSource from '../components/ReadingSource.vue'
import ReadingQuiz from '../components/ReadingQuiz.vue'

const tabs = [
  { id: 'word', label: '词频与用法', title: '这个词，我在哪见过？', hint: '输入英文单词，例如 address' },
  { id: 'sentences', label: '长难句', title: '从原文里找一句，拆开读', hint: '可输入英文片段筛选，也可以直接浏览' },
  { id: 'compare', label: '文章对读', title: '同一个话题，不同作者怎么说？', hint: '例如，哪些文章讨论了城市高温？作者主张有什么不同？' },
  { id: 'agent', label: '综合任务', title: '把读过的文章变成一组练习', hint: '例如，找出近 7 天反复忘记的多义词，换篇文章考我 5 题' },
] as const
type Tab = typeof tabs[number]['id']
type Search = Omit<ReadingRequest, 'scope' | 'document_ids'>
type Page = { id: number; request: Search; result: ReadingResult }
const route = useRoute()
const initialTab = tabs.find(t => t.id === route.query.mode)?.id ?? 'word'
const tab = ref<Tab>(initialTab)
const current = computed(() => tabs.find(t => t.id === tab.value)!)
const docs = ref<DocumentItem[]>([])
const ids = ref<number[]>(String(route.query.docs ?? '').split(',').map(Number).filter(n => n > 0))
const selected = ref(route.query.docs !== undefined)
const scopeDocs = computed(() => docs.value.filter(d => !selected.value || ids.value.includes(d.id)))
const doc = ref<number>()
const input = ref(String(route.query.word ?? ''))
const exact = ref(false)
const complex = ref(true)
const loading = ref(true)
const failed = ref(false)
const error = ref('')
const busy = shallowRef<AbortController>()
const section = ref<HTMLElement>()
const pages = shallowRef<Page[]>([])
const page = computed(() => pages.value[pages.value.length - 1])
const result = computed(() => page.value?.result)
const serial = ref(0)
const filter = ref<'article' | 'sense'>('article')
const sortRate = ref(false)
const frequencies = computed(() => {
  const list = [...(result.value?.frequencies ?? [])]
  if (sortRate.value) list.sort((a, b) => b.count / b.words - a.count / a.words)
  return list
})
const groups = computed(() => {
  const r = result.value
  const map = new Map<string, Source[]>()
  for (const row of r?.sources ?? []) {
    const name = r?.frequencies
      ? (filter.value === 'article' ? row.filename + ' · #' + row.document_id : row.sense || '待辨析') : ''
    if (!map.has(name)) map.set(name, [])
    map.get(name)!.push(row)
  }
  return [...map.entries()]
})
const contextRows = ref<Source[]>([])
const focused = ref<Source>()
const contextOpen = ref(false)
const canSearch = computed(() => {
  if (busy.value || !scopeDocs.value.length) return false
  if (tab.value === 'sentences') return true
  if (tab.value === 'compare') return !!input.value.trim() || !!doc.value || (selected.value && ids.value.length >= 2)
  return !!input.value.trim()
})
const title: Record<Action,string> = {
  word:'原文用法', senses:'语境辨义', sentences:'原句列表', syntax:'句子拆解', similar:'句式对比',
  compare:'观点与依据', expressions:'相近表达', practice:'换篇练习', weak:'薄弱词练习', agent:'学习任务',
}
const presets = [
  '找出近 7 天忘记或模糊、在多篇文章中出现的单词，比较用法，出 5 道练习题。',
  '查找近 30 天反复忘记的多义词，分析不同用法，再换篇考我。',
  '比较 address 在不同文章中的意思，用另一篇文章的原句出题。',
  '帮我找出两篇文章里结构相近的让步从句，拆解主干并比较。',
]

function cancel() {
  busy.value?.abort()
  busy.value = undefined
}
function clear() {
  cancel()
  pages.value = []
  error.value = ''
  contextOpen.value = false
}
watch([ids,selected], () => { clear(); doc.value = undefined }, { deep: true, flush: 'sync' })
function change(t: Tab) {
  if (tab.value === t) return
  clear()
  tab.value = t
  input.value = ''
  doc.value = undefined
}
function scope() {
  return selected.value ? { scope:'selected' as const, document_ids:[...ids.value] } : { scope:'all' as const }
}
async function run(request: Search, target: 'new' | 'push' | 'replace' | 'context' = 'new') {
  cancel()
  error.value = ''
  const ctrl = new AbortController()
  busy.value = ctrl
  if (target === 'new') pages.value = []
  try {
    const data = await queryReading({ ...request,...scope() }, ctrl.signal)
    if (ctrl.signal.aborted) return
    if (target === 'context') {
      contextRows.value = data.sources
      contextOpen.value = true
      return
    }
    const history = target === 'push' ? pages.value : target === 'replace' ? pages.value.slice(0,-1) : []
    pages.value = [...history.slice(-6), { id: ++serial.value, request, result:data }]
    if (target !== 'replace') filter.value = 'article'
    await nextTick()
    section.value?.scrollIntoView({block:'nearest'})
  } catch (e) {
    if (!ctrl.signal.aborted) {
      error.value = isAxiosError(e) && e.response?.data?.message || '暂时无法完成查询，请检查网络或重试。'
    }
  } finally {
    if (busy.value === ctrl) busy.value = undefined
  }
}
function search() {
  if (!canSearch.value) return
  const query = input.value.trim()
  if (tab.value === 'word') return run({action:'word',word:query,exact:exact.value})
  if (tab.value === 'agent') return run({action:'agent',question:query})
  return run({action:tab.value,document_id:doc.value || undefined,question:query,complex:tab.value === 'sentences' && complex.value})
}
function inspect(row: Source, action:'syntax'|'similar'|'expressions'|'practice') {
  return run({ action, sentence_id:row.id,occurrence_id:row.occurrence_id,word:row.lemma }, 'push')
}
function lookup(word: string) {
  return run({ action:'word',word }, 'push')
}
function showContext(row: Source) {
  focused.value = row
  return run({action:'sentences',sentence_id:row.id},'context')
}
function nextPage(by: number) {
  if (!page.value) return
  const {request,result:r} = page.value
  const size = r.action === 'sentences' ? 20 : 12
  const req = r.frequencies ? {action:r.action,word:r.word,exact:request.exact} : request
  run({ ...req,offset:Math.max(0,r.offset + by*size) },'replace')
}
function back() {
  pages.value = pages.value.slice(0,-1)
  error.value = ''
  serial.value++
}
const controller = new AbortController()
async function load() {
  loading.value = true
  failed.value = false
  try {
    const list = await api.documents({ signal:controller.signal,silent:true })
    if (controller.signal.aborted) return
    docs.value = (list ?? []).filter(d => d.status === 'completed')
    if (selected.value && ids.value.some(id => !docs.value.some(d => id === d.id))) {
      ids.value = []
      error.value = '原先选择的资料已不可用，请重新指定范围。'
      return
    }
    const focus = Number(route.query.doc)
    if (scopeDocs.value.some(d => d.id === focus)) doc.value = focus
    if (input.value && tab.value === 'word' && canSearch.value) {
      if (route.query.practice) await run({ action:'practice',word:input.value })
      else await search()
    }
    if (tab.value === 'sentences' && canSearch.value) await search()
  } catch {
    if (!controller.signal.aborted) failed.value = true
  } finally { loading.value = false }
}
onMounted(load)
onBeforeUnmount(() => { controller.abort();cancel() })
</script>

<template>
  <div class="reading">
    <header class="page-heading">
      <h1><ArtIcon name="stack" />对比阅读</h1>
      <el-button :tag="RouterLink" to="/documents" type="primary" plain>
        <ArtIcon name="folder" class="folder-icon" />管理资料
      </el-button>
    </header>
    <section v-if="failed" class="panel blank-state"><h3>资料加载失败</h3><el-button @click="load">重试</el-button></section>
    <section v-else-if="!docs.length" class="panel blank-state">
      <ArtIcon name="folder" />
      <h2>{{ loading ? '正在读取资料…' : '从一篇英文文章开始' }}</h2>
      <p v-if="!loading">上传 TXT 或文字版 PDF。准备好两篇，就能对照用法和句式了。</p>
      <router-link v-if="!loading" class="action" to="/documents">去我的资料</router-link>
    </section>
    <template v-else>
      <nav class="segments" aria-label="阅读任务">
        <button v-for="t in tabs" :key="t.id" type="button" :aria-pressed="tab===t.id" @click="change(t.id)">{{ t.label }}</button>
      </nav>
      <section class="panel search">
        <div class="range">
          <strong>资料范围</strong>
          <div class="segments">
            <button type="button" :aria-pressed="!selected" @click="selected=false">全部 {{ docs.length }} 份</button>
            <button type="button" :aria-pressed="selected" @click="selected=true">指定资料</button>
          </div>
          <el-select v-if="selected" v-model="ids" multiple filterable clearable collapse-tags collapse-tags-tooltip
            :multiple-limit="200" aria-label="指定资料" placeholder="搜索并勾选文章" class="picker">
            <el-option v-for="d in docs" :key="d.id" :value="d.id" :label="d.filename" />
          </el-select>
        </div>
        <h2>{{ current.title }}</h2>
        <form @submit.prevent="search">
          <el-select v-if="tab==='compare' || tab==='sentences'" v-model="doc" class="anchor" clearable filterable
            :aria-label="tab==='compare' ? '参照文章' : '浏览文章'" :placeholder="tab==='compare' ? '参照文章（可选）' : '范围内全部文章'">
            <el-option v-for="d in scopeDocs" :key="d.id" :value="d.id" :label="d.filename" />
          </el-select>
          <el-input v-model="input" clearable size="large" :maxlength="tab==='word'?128:400" :aria-label="current.title" :placeholder="current.hint" />
          <el-button native-type="submit" type="primary" size="large" :disabled="!canSearch">
            {{ ({word:'查找用法',sentences:'浏览原句',compare:'开始对读',agent:'开始任务'})[tab] }}
          </el-button>
        </form>
        <div v-if="tab==='word'" class="settings">
          <el-checkbox v-model="exact" @change="clear">只看相同词形</el-checkbox>
          <span>默认合并可识别的屈折变化，忽略大小写。统计不调用模型。</span>
        </div>
        <div v-else-if="tab==='sentences'" class="settings">
          <el-checkbox v-model="complex" @change="search">只看长难句候选</el-checkbox>
          <span>结构标签为初筛线索。选中一句后可找其他文章里的相似结构。</span>
        </div>
        <div v-else-if="tab==='agent'" class="presets">
          <button v-for="(p,i) in presets" :key="p" type="button" @click="input=p">{{ ['近 7 天的薄弱词','反复忘记的多义词','指定词换篇练习','让步从句对比'][i] }}</button>
          <button type="button" :disabled="!!busy || !scopeDocs.length" @click="run({action:'weak'})">直接练近 7 天薄弱词 →</button>
        </div>
        <p v-else class="tip">指定 2–6 份可直接逐篇对读。搜索全部资料时，填写主题或选择参照文章，系统将检索其他相关资料。</p>
        <p class="privacy">辨义、拆句、对读及综合任务会按需向模型发送问题与范围内的相关原文。资料不足时不会扩大范围。</p>
      </section>
      <div v-if="busy" class="pending" role="status">正在查找原文并整理结果…<el-button link type="primary" @click="cancel">取消</el-button></div>
      <el-alert v-if="error" type="error" :title="error" :closable="false" />
      <section v-if="result && page" ref="section" class="results" aria-live="polite">
        <header class="section-heading">
          <h2>{{ title[result.action] }} <span v-if="result.word" lang="en">{{ result.word }}</span></h2>
          <el-button v-if="pages.length>1" :disabled="!!busy" @click="back">返回上一步</el-button>
        </header>
        <div v-if="result.steps.length" class="steps">
          <span v-for="(step,i) in result.steps" :key="i">{{ step }}</span>
        </div>
        <el-alert v-if="result.message" :title="result.message" type="info" :closable="false" />
        <section v-if="result.frequencies?.length" class="stats panel">
          <header class="section-heading">
            <h3>{{ result.frequencies.length }} 份资料 · {{ result.total }} 次</h3>
            <div class="segments">
              <button type="button" :aria-pressed="!sortRate" @click="sortRate=false">次数</button>
              <button type="button" :aria-pressed="sortRate" @click="sortRate=true">每千词</button>
            </div>
          </header>
          <div class="bars">
            <div v-for="d in frequencies" :key="d.document_id">
              <span :title="d.filename">{{ d.filename }}</span>
              <div class="track"><i :style="{ width: (100 * (sortRate ? d.count/d.words : d.count) / (sortRate ? frequencies[0].count/frequencies[0].words : frequencies[0].count))+'%' }" /></div>
              <b>{{ sortRate ? (1000*d.count/d.words).toFixed(2) : d.count+' 次' }}</b>
              <small>共 {{ d.words }} 词</small>
            </div>
          </div>
          <div class="senses">
            <b>已辨析 {{ result.analyzed }} / {{ result.total }}</b>
            <span v-for="s in result.senses" :key="s.sense">{{ s.sense }} · {{ s.count }} 次</span>
          </div>
          <div class="settings">
            <el-button type="primary" plain :disabled="!!busy || result.sources.every(row=>!!row.sense)"
              @click="run({action:'senses',word:result.word,exact:page.request.exact,offset:result.offset},'replace')">辨析本页用法</el-button>
            <div class="segments">
              <button type="button" :aria-pressed="filter==='article'" @click="filter='article'">按文章看</button>
              <button type="button" :aria-pressed="filter==='sense'" @click="filter='sense'">按词义看</button>
            </div>
          </div>
        </section>
        <template v-for="[name,rows] in groups" :key="name">
          <h3 v-if="name" class="group">{{ name }}</h3>
          <div class="examples" :class="{columns:['similar','compare','expressions'].includes(result.action) && rows.length>1}">
            <ReadingSource v-for="row in rows" :key="serial+'-'+row.id+'-'+row.occurrence_id" :row="row" :action="result.action" :disabled="!!busy"
              @lookup="lookup" @context="showContext(row)" @analyze="inspect(row,$event)" />
          </div>
        </template>
        <div v-if="result.more || result.offset" class="pager">
          <el-button :disabled="!!busy || !result.offset" @click="nextPage(-1)">上一页</el-button>
          <span>第 {{ result.offset + 1 }}–{{ result.offset+result.sources.length }} 条</span>
          <el-button :disabled="!!busy || !result.more" @click="nextPage(1)">下一页</el-button>
        </div>
        <!-- 练习中查看原句或句法时保留当前题号、输入及提交标识，退出该次任务后释放。 -->
        <template v-for="p in pages" :key="p.id">
          <ReadingQuiz v-if="p.result.quiz?.length" v-show="p.id === page.id" :questions="p.result.quiz" />
        </template>
      </section>
    </template>
    <el-dialog v-model="contextOpen" :title="focused?.filename" width="min(740px, 85vw)">
      <p v-for="r in contextRows" :key="r.id" lang="en" class="ctx" :class="{ focus:r.id===focused?.id }">{{ r.number }}. {{ r.text }}</p>
    </el-dialog>
  </div>
</template>

<style scoped>
.reading { overflow-wrap: anywhere; }
.page-heading .folder-icon { width: 22px; }
nav.segments { margin-bottom: 18px; }
nav.segments button { padding: 9px 21px; font-size: 16px; }
.search,.stats { padding: 22px clamp(20px,2vw,32px); }
.search { background: #f1faff; border-color: #d1effe; margin-bottom: 20px; }
.range,.settings,.presets,.steps,.senses,form,.pager,.pending { display: flex; align-items: center; flex-wrap: wrap; gap: 10px 15px; }
.range { margin-bottom: 20px; }
.range .segments { background: #deeffa; }
.picker { flex: 1; min-width: 210px; max-width: 420px; }
form { margin-top: 16px; flex-wrap: nowrap; gap: 12px; }
.anchor { width: min(22vw, 230px); flex: none; }
.anchor :deep(.el-select__wrapper) { min-height: 46px; }
.settings,.presets,.tip { margin-top: 13px; font-size: 14px; }
.presets button { padding: 5px 10px; background: #fff; color: var(--blue-text); border: 1px solid #bce3f7; border-radius: 10px; }
.privacy { margin-top: 10px; font-size: 13px; color: #637585; }
.results { margin: 25px 0; }
.results h2 span { color: var(--blue-text); margin-left: 8px; }
.steps,.pending { margin-bottom: 16px; color: #607181; font-size: 14px; }
.steps span + span:before { content: '›'; color: #62bce3; margin-right: 13px; font-weight: 800; }
.stats,.examples,.group { margin-top: 16px; }
.stats { margin-bottom: 20px; }
.group { font-size: 16px; }
.bars { display: grid; gap: 12px; max-height: 260px; overflow: auto; }
.bars > div { display: grid; grid-template-columns: minmax(100px,1fr) minmax(80px,1.6fr) 74px 90px; align-items: center; gap: 12px; }
.bars span { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.bars b { text-align: right; color: var(--blue-text); }
.bars small { color: var(--muted); }
.track { background: #eff4f7; border-radius: 6px; overflow: hidden; }
.track i { display: block; height: 11px; background: #39b4ef; border-radius: 6px; }
.senses { padding-top: 15px; margin-top: 18px; border-top: 1px solid var(--line); font-size: 14px; }
.senses span { border-radius: 9px; padding: 4px 9px; color: #477025; background: var(--green-wash); }
.examples { display:grid; gap: 13px; }
.columns { grid-template-columns: repeat(2,minmax(0,1fr)); }
.pager { justify-content: center; margin-top: 20px; }
.ctx { font: 18px/1.75 Georgia,serif; padding: 8px 12px; }
.focus { background: #fff3c8; color: #5d4118; border-radius: 10px; }
</style>
