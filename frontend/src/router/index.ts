import { createRouter, createWebHistory } from 'vue-router'

export function articleQuestion(doc?: number) {
  return { path: '/assistant', query: { mode: 'chat', doc } }
}

const router = createRouter({
  history: createWebHistory(),
  scrollBehavior(to, from, savedPosition) {
    if (savedPosition) return savedPosition
    if (to.path !== from.path) return { top: 0 }
  },
  routes: [
    { path: '/login', component: () => import('../views/LoginView.vue') },
    { path: '/', component: () => import('../views/DashboardView.vue'), meta: { requiresAuth: true } },
    { path: '/documents', component: () => import('../views/DocumentsView.vue'), meta: { requiresAuth: true } },
    { path: '/reading', component: () => import('../views/ReadingView.vue'), meta: { requiresAuth: true } },
    { path: '/words', component: () => import('../views/WordsView.vue'), meta: { requiresAuth: true } },
    { path: '/review', component: () => import('../views/ReviewView.vue'), meta: { requiresAuth: true } },
    { path: '/assistant', component: () => import('../views/AssistantView.vue'), meta: { requiresAuth: true } },
    { path: '/agent', redirect: '/assistant' },
    { path: '/chat', redirect: articleQuestion() },
  ],
})

router.beforeEach((to) => {
  const token = localStorage.getItem('token')
  if (to.meta.requiresAuth && !token) {
    return '/login'
  }
  if (to.path === '/login' && token) {
    return '/'
  }
  return true
})

export default router
