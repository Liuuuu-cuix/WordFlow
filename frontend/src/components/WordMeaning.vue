<script setup lang="ts">
import { computed } from 'vue'
import { parseMeaning } from '../meaning'

const props = defineProps<{ meaning?: string }>()
const senses = computed(() => parseMeaning(props.meaning))
</script>

<template>
  <div v-if="senses.length" class="meanings">
    <template v-for="(sense, index) in senses" :key="index">
      <abbr v-if="sense.pos" class="pos" :data-pos="sense.pos" :title="sense.title">
        {{ sense.pos }}
      </abbr>
      <span :class="{ unlabelled: !sense.pos }">{{ sense.text }}</span>
    </template>
  </div>
  <span v-else class="empty">暂无释义</span>
</template>

<style scoped>
.meanings {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  align-items: start;
  gap: 5px 10px;
  color: var(--el-text-color-regular);
  line-height: 1.65;
  word-break: keep-all;
  overflow-wrap: anywhere;
}
.pos {
  min-width: 3.25em;
  box-sizing: border-box;
  margin-top: 0.15em;
  padding: 0 6px;
  border-radius: 5px;
  font: 600 0.82em/1.7 system-ui, sans-serif;
  text-decoration: none;
  text-align: center;
  white-space: nowrap;
  color: #475569;
  background: #f1f5f9;
}
.pos[data-pos^="n."] {
  color: #265db5;
  background: #eaf2ff;
}
.pos[data-pos^="v"], .pos[data-pos^="aux."] {
  color: #087363;
  background: #e3f6f1;
}
.pos[data-pos^="adj."], .pos[data-pos^="a."] {
  color: #7345b2;
  background: #f3edff;
}
.pos[data-pos^="adv."], .pos[data-pos^="ad."] {
  color: #98580e;
  background: #fff3db;
}
.unlabelled {
  grid-column: 1 / -1;
}
.empty {
  color: var(--el-text-color-secondary);
}
@container (max-width: 360px) {
  .pos[data-pos*="&"],
  .pos[data-pos*="&"] + span {
    grid-column: 1 / -1;
    justify-self: start;
  }
}
@container (max-width: 310px) {
  .meanings {
    grid-template-columns: minmax(0, 1fr);
  }
  .pos {
    justify-self: start;
  }
}
</style>
