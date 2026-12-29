<script setup lang="ts">
defineProps<{ compact?: boolean }>()
</script>

<template>
  <h1 class="app-brand" :class="{ compact }">
    <span lang="en">WordFlow</span>
    <span class="app-name">英语四六级阅读AI背词助手</span>
  </h1>
</template>

<style scoped>
.app-brand {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 20px 0;
  font-size: 24px;
  line-height: 1.3;
  text-align: center;
}
.app-name {
  font-size: 16px;
  font-weight: 500;
  color: var(--el-text-color-regular);
}
.compact {
  flex: none;
  gap: 2px;
  margin: 0;
  color: var(--el-color-primary);
  font-size: 19px;
  text-align: left;
}
.compact .app-name {
  font-size: 13px;
}
</style>
