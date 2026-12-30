<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { Lock, User } from '@element-plus/icons-vue'
import { ElInput } from 'element-plus'
import { useAuthStore } from '../stores/auth'
import AppBrand from '../components/AppBrand.vue'

const auth = useAuthStore()
const router = useRouter()
const registering = ref(false)
const username = ref('')
const password = ref('')
const loading = ref(false)
const error = ref('')

function switchMode() {
  registering.value = !registering.value
  error.value = ''
  password.value = ''
}

async function submit() {
  if (loading.value) return
  const name = username.value.trim()
  if (!name || !password.value) {
    error.value = '请输入用户名和密码'
    return
  }
  if (registering.value && !/^[a-zA-Z0-9_]{3,32}$/.test(name)) {
    error.value = '用户名需为 3–32 位字母、数字或下划线'
    return
  }
  if (registering.value && (Array.from(password.value).length < 6 || Array.from(password.value).length > 72)) {
    error.value = '密码长度需为 6–72 位'
    return
  }
  error.value = ''
  loading.value = true
  try {
    if (registering.value) await auth.register(name, password.value)
    else await auth.login(name, password.value)
    await router.replace('/')
  } catch {
    // The HTTP client already displays login and registration errors.
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="login-page">
    <header><AppBrand /></header>
    <main>
      <section class="welcome">
        <div class="scene" aria-hidden="true">
          <img src="/reader.svg" alt="" />
          <svg viewBox="0 0 170 94" class="plane" fill="none">
            <path d="M3 72c52 35 87-12 72-24s-42 23 10 19q31-2 46-27" stroke="#57bcef" stroke-width="3" stroke-linecap="round" stroke-dasharray="5 8" />
            <path d="m94 18 73-15-30 54-9-19-18 6 2-13Z" fill="#18aaf4" />
            <path d="m94 18 73-15-55 28Z" fill="#79d7ff" />
            <path d="m112 31-2 13 11-11 46-30Z" fill="#008ada" />
          </svg>
        </div>
        <h2>在阅读中<span>记住新词</span></h2>
        <p>从四六级文章中选词，结合原句练习，按时复习。</p>
      </section>

      <form class="panel login-form" @submit.prevent="submit">
        <h1>{{ registering ? '创建账号' : '欢迎回来！' }}</h1>
        <p>{{ registering ? '加入 WordFlow，建立自己的单词本。' : '登录 WordFlow，继续今天的学习。' }}</p>
        <label for="username">用户名</label>
        <el-input id="username" v-model="username" :prefix-icon="User" name="username" autocomplete="username"
          :disabled="loading" :placeholder="registering ? '3–32 位字母、数字或下划线' : '请输入用户名'" size="large" />
        <label for="password">密码</label>
        <el-input id="password" v-model="password" type="password" :prefix-icon="Lock" name="password"
          :disabled="loading" :placeholder="registering ? '6–72 位密码' : '请输入密码'" size="large"
          :autocomplete="registering ? 'new-password' : 'current-password'" show-password />
        <div v-if="error" role="alert">{{ error }}</div>
        <el-button type="primary" size="large" native-type="submit" :loading="loading">
          {{ registering ? '注册并登录' : '登录' }}
        </el-button>
        <div class="switch">
          {{ registering ? '已有账号？' : '还没有账号？' }}
          <button type="button" :disabled="loading" @click="switchMode">{{ registering ? '去登录' : '立即注册' }}</button>
        </div>
      </form>
    </main>
  </div>
</template>

<style scoped>
.login-page { width: min(88%, 1150px); margin: 0 auto; }
header { height: clamp(80px, 11vh, 116px); display: flex; align-items: center; }
main {
  min-height: calc(100vh - clamp(80px, 11vh, 116px));
  display: grid;
  grid-template-columns: 1fr minmax(364px, 414px);
  align-items: center;
  gap: clamp(60px, 8vw, 130px);
  max-width: 1024px;
  margin: auto;
  padding: 20px 0 12vh;
}
.welcome { text-align: center; }
.scene { position: relative; isolation: isolate; margin: 0 auto 24px; width: 98%; max-width: 500px; }
.scene::before {
  content: "";
  z-index: -1;
  position: absolute;
  inset: 1% 0 0;
  background: url('/meadow.svg') 74% center / auto 100%;
  border-radius: 55% 45% 40% 45% / 69% 65% 32% 30%;
}
.scene img { display: block; width: 91%; padding-top: 6%; margin: auto; }
.plane { position: absolute; width: 33%; left: -3%; top: 3%; transform: rotate(-9deg); }
.welcome h2 { font-size: clamp(30px, 2.55vw, 40px); letter-spacing: .02em; margin-bottom: 11px; }
.welcome h2 span { color: #4cb508; }
.welcome p { color: var(--muted); font-size: 16px; }
.login-form { padding: 36px 38px 26px; border-radius: 24px; box-shadow: 0 4px 0 #e7edf0; }
.login-form p { color: var(--muted); margin: 7px 0 24px; }
label { display: block; font-weight: 700; margin: 17px 0 8px; }
.el-input { --el-input-bg-color: #f8fafb; }
.el-input :deep(.el-input__wrapper) { min-height: 50px; }
.el-input :deep(.el-icon) { font-size: 19px; }
[role="alert"] { font-size: 14px; color: #c04239; margin-top: 10px; }
.el-button { margin-top: 26px; width: 100%; }
.switch { text-align: center; margin-top: 26px; color: var(--muted); font-size: 14px; }
.switch button { border: 0; background: transparent; color: var(--blue-text); font-weight: 700; padding: 4px; }
.switch button:hover { text-decoration: underline; }
</style>
