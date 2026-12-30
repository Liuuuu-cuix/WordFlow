<script setup lang="ts">
const steps = [
  { title: '阅读选词', path: '/documents', icon: 'article' },
  { title: '积累单词', path: '/words', icon: 'words' },
  { title: '记忆复习', path: '/review', icon: 'review' },
  { title: 'AI 练习', path: '/assistant', icon: 'practice' },
]
</script>

<template>
  <section class="path">
    <h2>学习路线</h2>
    <nav class="nodes" aria-label="学习路线">
      <svg class="trail" viewBox="0 0 600 54" preserveAspectRatio="none" aria-hidden="true">
        <path d="M0 12C104-5 97 60 200 43S290-5 400 12 491 60 600 43"
          vector-effect="non-scaling-stroke" fill="none" stroke="#dde6ea" stroke-width="5"
          stroke-linecap="round" stroke-dasharray="6 11"/>
      </svg>
      <router-link v-for="step in steps" :key="step.icon" :class="step.icon" :to="step.path">
        <span class="disc">
          <svg viewBox="0 0 48 48" aria-hidden="true" fill="white" stroke-linecap="round" stroke-linejoin="round">
            <g v-if="step.icon === 'article'">
              <path d="M9 8q0-4 4-4h14l12 12v23q0 4-4 4H13q-4 0-4-4Z"/>
              <path d="M26 4v9q0 5 5 5h8" fill="var(--tint)"/>
              <path d="M16 24h15m-15 8h10" stroke="var(--color)" stroke-width="3.5"/>
            </g>
            <g v-if="step.icon === 'words'">
              <path d="M3 11q0-3 3-3c7 0 12 1 16 5v29q-6-5-16-5-3 0-3-3Zm42 0q0-3-3-3-10 0-16 5v29q6-5 16-5 3 0 3-3Z"/>
              <path d="M32 10v13l3-3 4 2V8" fill="var(--tint)"/>
            </g>
            <g v-if="step.icon === 'review'" transform="rotate(-38 24 24)">
              <rect x="1" y="21" width="46" height="7" rx="2"/>
              <rect x="5" y="14" width="6" height="21" rx="3"/>
              <rect x="12" y="9" width="7" height="31" rx="3"/>
              <rect x="29" y="9" width="7" height="31" rx="3"/>
              <rect x="37" y="14" width="6" height="21" rx="3"/>
            </g>
            <path v-if="step.icon === 'practice'" d="M19 6q3 16 17 19-14 3-17 18Q16 28 2 25 16 22 19 6Zm17-6q1 9 10 10-9 1-10 10-2-9-10-10Q34 8 36 0Zm1 30q1 7 8 8-7 2-8 8-2-6-8-8 6-1 8-8Z"/>
          </svg>
        </span>
        {{ step.title }}
      </router-link>
    </nav>
  </section>
</template>

<style scoped>
.path { padding: 0 2px; }
.nodes {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  align-items: start;
  position: relative;
  margin-top: 20px;
  padding-bottom: 4px;
}
.trail { position: absolute; width: 75%; left: 12.5%; height: 48px; top: 20px; }
.nodes a {
  display: grid;
  justify-items: center;
  gap: 17px;
  color: var(--body);
  font-weight: 700;
  border-radius: 18px;
  font-size: 16px;
}
.nodes a:nth-of-type(even) { margin-top: 26px; }
.article { --color: #ffb21b; --edge: #e98c0c; --tint: #ffe5ae; }
.words { --color: #24b8fb; --edge: #0797dc; --tint: #aee4ff; }
.review { --color: #65cf12; --edge: #46a706; }
.practice { --color: #ae79fb; --edge: #8c56db; }
.disc {
  position: relative;
  display: grid;
  place-items: center;
  width: clamp(68px, 6.05vw, 88px);
  aspect-ratio: 1.12;
  border-radius: 50%;
  background: var(--color);
  box-shadow: 0 8px 0 var(--edge), 0 11px 0 #3042550c;
  transition: transform .16s, box-shadow .16s, filter .16s;
}
.disc::before {
  content: "";
  position: absolute;
  inset: 6px 7px;
  border-radius: 50%;
  border-top: 4px solid #ffffff42;
  transform: rotate(-30deg);
}
.disc svg { width: 54%; filter: drop-shadow(0 2px 0 #0001); }
.nodes a:hover { color: var(--edge); }
.nodes a:hover .disc { transform: translateY(-4px); filter: brightness(1.04); }
.nodes a:active .disc { transform: translateY(5px); box-shadow: 0 3px 0 var(--edge); }
</style>
