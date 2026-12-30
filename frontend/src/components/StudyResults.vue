<script setup lang="ts">
import { CircleCheckFilled } from '@element-plus/icons-vue'
import type { StudyResult } from '../api'
import { articleQuestion } from '../router'
import StudyQuiz from './StudyQuiz.vue'
import WordMeaning from './WordMeaning.vue'

defineProps<{ result: StudyResult }>()
defineEmits<{ restart: [] }>()
</script>

<template>
  <div class="results">
    <section class="surface main-result">
      <div class="heading">
        <h3>{{ result.scope || '学习目标需要调整' }}</h3>
        <el-button v-if="result.status === 'quiz' || result.status === 'words'" plain @click="$emit('restart')">换个任务</el-button>
      </div>
      <p v-if="result.message" class="note" role="status">{{ result.message }}</p>
      <StudyQuiz v-if="result.status === 'quiz'" :questions="result.items" @restart="$emit('restart')" />
      <template v-else-if="result.status === 'words'">
        <article v-for="item in result.items" :key="item.word">
          <strong lang="en">{{ item.word }}</strong>
          <WordMeaning :meaning="item.meaning" />
          <template v-if="item.source">
            <p lang="en">{{ item.source.sentence }}</p>
            <small>
              {{ item.source.filename }} {{ item.source.context_meaning }}
              <router-link replace :to="articleQuestion(item.source.document_id)">问这篇文章</router-link>
            </small>
          </template>
          <small v-else-if="result.steps.some(s => s.tool === 'find_sentences')">暂无对应原句</small>
        </article>
      </template>
      <div v-else class="no-data">
        <el-button type="primary" @click="$emit('restart')">调整学习目标</el-button>
        <router-link to="/words">去单词本</router-link>
        <router-link to="/review">去复习</router-link>
      </div>
    </section>
    <aside class="surface">
      <h4>{{ result.local ? '快捷练习' : '任务记录' }}</h4>
      <div v-for="step in result.steps" :key="step.tool" class="step">
        <el-icon><CircleCheckFilled /></el-icon><span>{{ step.detail }}</span>
      </div>
      <p class="privacy">本次练习不会改动复习计划或统计。</p>
    </aside>
  </div>
</template>

<style scoped>
.surface { border: 1px solid #dce5ef; border-radius: 16px; background: white; }
.heading, .no-data, .step { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
.heading { justify-content: space-between; }
h3, h4, p { margin: 0; }
h3 { font-size: 19px; }
h4 { font-size: 16px; }
small, .privacy { color: #60738d; font-size: 14px; }
.privacy { font-size: 13px; margin-top: 18px; }
.no-data { margin-top: 16px; gap: 18px; }
a { color: #1466bd; }
small a { margin-left: 8px; white-space: nowrap; }
.results { display: grid; grid-template-columns: minmax(0,1fr) 260px; gap: 18px; align-items: start; }
.main-result { padding: 26px; }
.note { margin-top: 12px; color: #76520d; background: #fff8e9; padding: 10px 14px; border-radius: 8px; font-size: 14px; }
aside { padding: 21px; }
.step { flex-wrap: nowrap; margin-top: 16px; gap: 8px; font-size: 14px; color: #36506e; align-items: flex-start; }
.step .el-icon { color: #168075; margin-top: 4px; }
article { padding: 18px 0; display: grid; gap: 8px; border-bottom: 1px solid #edf1f5; }
article strong { font-size: 20px; }
@media (max-width: 780px) {
  .results { grid-template-columns: minmax(0,1fr); }
  .main-result { padding: 18px; }
}
</style>
