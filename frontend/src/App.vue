<script setup lang="ts">
import { useRouter } from 'vue-router'
import { ElConfigProvider } from 'element-plus'
import zhCn from 'element-plus/es/locale/lang/zh-cn'
import { SwitchButton } from '@element-plus/icons-vue'
import { useAuthStore } from './stores/auth'
import AppBrand from './components/AppBrand.vue'
import ArtIcon from './components/ArtIcon.vue'

const auth = useAuthStore()
const router = useRouter()
const menus = [
  { path: '/', label: '学习首页', icon: 'home' },
  { path: '/documents', label: '我的资料', icon: 'folder' },
  { path: '/reading', label: '对比阅读', icon: 'stack' },
  { path: '/words', label: '单词本', icon: 'book' },
  { path: '/review', label: '复习', icon: 'dumbbell' },
  { path: '/assistant', label: 'AI 助手', icon: 'bot' },
] as const

function logout() {
  auth.logout()
  router.replace('/login')
}
</script>

<template>
  <el-config-provider :locale="zhCn">
    <div v-if="$route.path !== '/login'" class="app-shell">
      <aside class="sidebar">
        <router-link class="logo" to="/" aria-label="WordFlow 首页"><AppBrand /></router-link>
        <nav aria-label="主导航">
          <router-link v-for="item in menus" :key="item.path" :to="item.path" class="nav-item">
            <ArtIcon :name="item.icon" />
            {{ item.label }}
          </router-link>
        </nav>
        <div class="account">
          <span class="avatar"><ArtIcon name="fox" /></span>
          <strong :title="auth.user?.username">{{ auth.user?.username || '学习者' }}</strong>
          <button type="button" class="quiet-button" title="退出登录" aria-label="退出登录" @click="logout">
            <el-icon :size="21"><SwitchButton /></el-icon>
          </button>
        </div>
      </aside>
      <main class="workspace">
        <router-view />
      </main>
    </div>
    <router-view v-else />
  </el-config-provider>
</template>

<style scoped>
.app-shell {
  --rail: clamp(202px, 17.3vw, 254px);
  --gutter: clamp(32px, 3.8vw, 78px);
  display: grid;
  grid-template-columns: var(--rail) minmax(0, 1fr);
  min-height: 100vh;
}
.sidebar {
  position: sticky;
  top: 0;
  height: 100vh;
  overflow: auto;
  padding: 32px clamp(14px, 1.35vw, 22px) 22px;
  border-right: 2px solid var(--line);
  display: flex;
  flex-direction: column;
  background: #fff;
}
.logo { display: block; width: 92%; max-width: 188px; margin: 0 auto 36px; }
nav { display: grid; gap: 10px; margin-bottom: 28px; }
.nav-item {
  display: flex;
  align-items: center;
  gap: clamp(12px, 1.15vw, 19px);
  padding: 0 clamp(12px, 1.15vw, 20px);
  border: 2px solid transparent;
  border-radius: 15px;
  color: #53616b;
  font-size: 17px;
  font-weight: 700;
  min-height: 58px;
  transition: background .15s, color .15s;
}
.nav-item .art-icon { width: 33px; transition: transform .2s; }
.nav-item:hover { background: var(--soft); }
.nav-item:hover .art-icon { transform: rotate(-6deg) scale(1.06); }
.nav-item.router-link-exact-active { color: #008acb; background: #e5f6ff; border-color: #90dbfa; }
.account {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: auto;
  padding: 21px 6px 0;
  border-top: 2px solid var(--line);
}
.avatar {
  display: grid;
  place-items: center;
  flex: none;
  width: 43px;
  aspect-ratio: 1;
  background: #fff1d3;
  border-radius: 50%;
}
.avatar .art-icon { width: 35px; }
.account strong {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 16px;
}
.workspace {
  min-width: 0;
  width: min(calc(100% - var(--gutter) * 2), 1180px);
  margin: 0 auto;
  padding: clamp(28px, 2.8vw, 52px) 0 48px;
}
@media (max-width: 1130px) {
  .app-shell { --rail: 178px; --gutter: 24px; }
  .sidebar { padding-inline: 10px; }
  .nav-item { gap: 11px; font-size: 16px; }
  .account { gap: 6px; }
}
</style>
