<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from './stores/auth'
import AppBrand from './components/AppBrand.vue'

const auth = useAuthStore()
const route = useRoute()
const router = useRouter()

const showNav = computed(() => route.path !== '/login')

const menus = [
  { path: '/', label: '仪表盘' },
  { path: '/documents', label: '我的资料' },
  { path: '/words', label: '单词本' },
  { path: '/review', label: '复习' },
  { path: '/assistant', label: 'AI助手' },
]

function logout() {
  auth.logout()
  router.push('/login')
}
</script>

<template>
  <el-container v-if="showNav" class="layout">
    <el-header class="header">
      <AppBrand compact />
      <el-menu mode="horizontal" :default-active="route.path" router :ellipsis="false" class="menu">
        <el-menu-item v-for="m in menus" :key="m.path" :index="m.path">{{ m.label }}</el-menu-item>
      </el-menu>
      <div class="user">
        <span v-if="auth.user">{{ auth.user.username }}</span>
        <el-button link type="primary" @click="logout">退出</el-button>
      </div>
    </el-header>
    <el-main>
      <router-view />
    </el-main>
  </el-container>
  <router-view v-else />
</template>

<style>
html,
body,
#app {
  margin: 0;
  height: 100%;
}
.layout {
  min-height: 100vh;
}
.header {
  display: flex;
  align-items: center;
  gap: 24px;
  border-bottom: 1px solid var(--el-border-color);
}
.menu {
  flex: 1;
  border-bottom: none;
}
.user {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}
.user span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
@media (max-width: 960px) {
  .header {
    height: auto;
    flex-wrap: wrap;
    justify-content: space-between;
    padding: 12px 12px 0;
    gap: 6px;
  }
  .header .menu {
    order: 1;
    flex: 0 0 100%;
    min-width: 0;
    justify-content: space-between;
    overflow-x: auto;
    --el-menu-horizontal-height: 44px;
  }
  .menu .el-menu-item {
    padding-inline: 6px;
    line-height: 1.5;
  }
  .layout .el-main {
    padding: 12px;
  }
  .layout .el-card {
    --el-card-padding: 12px;
  }
}
</style>
