<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { ArrowRight, Check, Close, Hide, Minus, View } from '@element-plus/icons-vue'
import { ElProgress } from 'element-plus'
import { api, type ReviewEntry } from '../api'
import ArtIcon from '../components/ArtIcon.vue'
import WordMeaning from '../components/WordMeaning.vue'

const choices = [
  { label: '忘记了', value: 'FORGOT', icon: Close },
  { label: '模糊', value: 'VAGUE', icon: Minus },
  { label: '记住了', value: 'REMEMBERED', icon: Check },
] as const

const words = ref<ReviewEntry[]>([])
const loading = ref(true)
const failed = ref(false)
const saving = ref(false)
const selected = ref(0)
const revealed = ref(false)
const completed = ref(0)
const current = computed(() => words.value[selected.value])
const total = computed(() => completed.value + words.value.length)
const flashcard = ref<HTMLElement>()
const queue = ref<HTMLElement>()

function select(index: number) {
  if (saving.value) return
  selected.value = index
  revealed.value = false
  flashcard.value?.focus({ preventScroll: true })
}

async function load() {
  loading.value = true
  try {
    words.value = await api.reviewsToday() ?? []
    failed.value = false
    revealed.value = false
    selected.value = 0
    if (queue.value) queue.value.scrollTop = 0
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}

async function submit(feedback: typeof choices[number]['value']) {
  if (!current.value || saving.value || loading.value || failed.value) return
  saving.value = true
  try {
    const requestId = `${Date.now()}-${Math.random().toString(36).slice(2)}`
    await api.submitReview(current.value.id, feedback, requestId)
    completed.value++
    await load()
    await nextTick()
    flashcard.value?.focus({ preventScroll: true })
  } catch {
    // The HTTP client reports failures. Keep the current card open for another attempt.
  } finally {
    saving.value = false
  }
}

function keydown(event: KeyboardEvent) {
  if (event.defaultPrevented || event.isComposing || event.altKey || event.ctrlKey || event.metaKey ||
      event.shiftKey || !current.value || failed.value || loading.value || saving.value) return
  const target = event.target
  if (!(target instanceof HTMLElement) || target.closest('input, textarea, select, [contenteditable], [role=dialog]')) return
  if (target !== document.body && !flashcard.value?.contains(target)) return
  if (event.code === 'Space') {
    if (target.closest('button, a')) return
    event.preventDefault()
    if (!event.repeat) revealed.value = !revealed.value
  } else if (['1', '2', '3'].includes(event.key) && !event.repeat) {
    event.preventDefault()
    submit(choices[Number(event.key) - 1].value)
  }
}

onMounted(() => {
  load()
  window.addEventListener('keydown', keydown)
})
onBeforeUnmount(() => window.removeEventListener('keydown', keydown))
</script>

<template>
  <div>
    <header class="page-heading">
      <h1><ArtIcon name="dumbbell" />今日复习</h1>
      <router-link to="/assistant" class="icon-link">用错词练习 <el-icon><ArrowRight /></el-icon></router-link>
    </header>
    <div v-if="failed" class="panel blank-state" role="alert">
      <ArtIcon name="calendar" /><h2>暂时无法加载复习列表</h2>
      <el-button :loading="loading" @click="load">重新加载</el-button>
    </div>
    <div v-else-if="!words.length && loading" class="panel blank-state" role="status">正在加载复习列表…</div>
    <section v-else-if="!current" class="panel blank-state finished" aria-live="polite">
      <ArtIcon :name="completed ? 'trophy' : 'check'" />
      <h2>{{ completed ? '本轮复习完成！' : '今天没有到期的单词' }}</h2>
      <p>{{ completed ? `你已完成 ${completed} 次复习。可以用错词再练一轮。` : '去单词本添加新词，或用已学的单词做练习。' }}</p>
      <div>
        <router-link to="/words" class="action">学习新词</router-link>
        <router-link to="/assistant" class="icon-link">去练习 <el-icon><ArrowRight /></el-icon></router-link>
      </div>
    </section>

    <div v-else class="practice">
      <section ref="flashcard" class="panel flashcard" tabindex="-1" aria-label="复习卡片" :aria-busy="saving">
        <div class="meter">
          <span>本轮进度</span>
          <el-progress :percentage="Math.round(completed / total * 100)" :show-text="false" :stroke-width="15" color="#70d329" />
          <span><b>{{ completed }}</b> / {{ total }}</span>
        </div>

        <div class="study-word" aria-live="polite" :key="current.id">
          <span v-if="current.level" class="level">{{ current.level.toUpperCase().replace(/^CET([46])$/, 'CET-$1') }}</span>
          <h2 lang="en">{{ current.word }}</h2>
          <router-link v-if="!saving" :to="{ path: '/reading', query: { word: current.word, practice: '1' } }">换篇考我 →</router-link>
          <div v-if="revealed" class="meaning"><WordMeaning :meaning="current.meaning" /></div>
          <button type="button" class="reveal" :aria-expanded="revealed" :disabled="saving" @click="revealed = !revealed">
            <el-icon :size="19"><Hide v-if="revealed" /><View v-else /></el-icon>
            {{ revealed ? '收起释义' : '查看释义' }}
            <kbd>空格</kbd>
          </button>
        </div>

        <div class="ratings" role="group" aria-label="反馈记忆情况">
          <button v-for="(choice, index) in choices" :key="choice.value" type="button"
            :class="choice.value" :disabled="saving" :aria-keyshortcuts="String(index + 1)" @click="submit(choice.value)">
            <el-icon :size="20"><component :is="choice.icon" /></el-icon>
            {{ choice.label }}
            <kbd>{{ index + 1 }}</kbd>
          </button>
        </div>
      </section>

      <aside class="panel pending">
        <div class="section-heading"><h2>待复习 <span class="count">{{ words.length }}</span></h2></div>
        <div ref="queue" class="queue">
          <button v-for="(word, index) in words" :key="word.id" type="button" :aria-current="index === selected"
            :disabled="saving" @click="select(index)">
            <span>{{ index + 1 }}</span><strong lang="en">{{ word.word }}</strong>
            <el-icon v-if="index === selected"><ArrowRight /></el-icon>
          </button>
        </div>
      </aside>
    </div>
  </div>
</template>

<style scoped>
.practice { display: grid; grid-template-columns: minmax(0,1fr) clamp(236px, 21vw, 320px); align-items: start; gap: var(--gap); }
.flashcard {
  display: flex;
  flex-direction: column;
  min-height: clamp(460px, 65vh, 660px);
  outline: none;
  box-shadow: 0 4px 0 var(--line);
  padding: clamp(22px, 2.4vw, 40px);
}
.meter { display: flex; gap: 16px; align-items: center; color: var(--body); font-weight: 650; }
.meter b { color: var(--green-text); }
.el-progress { flex: 1; }
.study-word {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 30px 0 36px;
}
.level { color: var(--blue-text); background: var(--blue-wash); padding: 3px 11px; border-radius: 9px; font-weight: 700; font-size: 14px; }
.study-word h2 { font-size: clamp(38px, 3.8vw, 64px); letter-spacing: -.02em; max-width: 100%; overflow-wrap: anywhere; margin: 6px 0 18px; }
.meaning { font-size: 18px; margin: 0 0 16px; max-width: 90%; }
.reveal { display: flex; align-items: center; gap: 7px; color: var(--blue-text); font-weight: 650; background: none; border: 0; border-radius: 10px; padding: 6px 10px; }
.reveal:hover { background: var(--blue-wash); }
kbd { display: inline-block; border: 1px solid currentColor; padding: 2px 5px; min-width: 20px; opacity: .75; border-radius: 5px; font: 600 12px/1.3 var(--font); margin-left: 3px; }
.ratings { display: grid; grid-template-columns: repeat(3,1fr); gap: clamp(12px, 1.3vw, 22px); border-top: 2px solid var(--line); padding: 25px 0 4px; }
.ratings button {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  border: 2px solid var(--edge);
  box-shadow: 0 4px 0 var(--edge);
  border-radius: 14px;
  height: 52px;
  font-weight: 700;
  font-size: 16px;
  transition: transform .12s, box-shadow .12s, filter .12s;
}
.FORGOT { background: #fff2f2; color: #d64444; --edge: #ffc5c4; }
.VAGUE { background: #fff8e6; color: #ab6600; --edge: #ffda84; }
.REMEMBERED { background: var(--green); color: white; --edge: var(--green-deep); }
button.REMEMBERED { border-color: var(--green); }
.ratings button:hover { filter: saturate(1.35) brightness(.98); transform: translateY(-2px); }
.ratings button:active { transform: translateY(4px); box-shadow: none; }
.ratings :deep(path) { stroke: currentColor; stroke-width: 52; }
.pending { padding: 22px 14px 14px; }
.pending .section-heading { margin: 0 8px 14px; }
.queue { max-height: clamp(380px, 65vh - 86px, 574px); overflow-y: auto; padding: 4px; }
.queue button { display: flex; align-items: center; gap: 12px; background: white; border-radius: 11px; border: 2px solid transparent; padding: 10px 12px; width: 100%; color: var(--body); text-align: left; }
.queue button:hover { background: var(--soft); }
.queue button[aria-current=true] { border-color: #a6def8; background: var(--blue-wash); color: var(--blue-text); }
.queue span { text-align: center; width: 22px; flex: none; font-size: 13px; font-weight: 600; opacity: .76; }
.queue strong { flex: 1; font-size: 16px; overflow-wrap: anywhere; }
.finished { min-height: 430px; }
.finished .art-icon { width: 97px; }
.finished h2 { font-size: 25px; }
.finished > div { display: flex; gap: 28px; margin-top: 16px; }
</style>
