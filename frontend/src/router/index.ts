import { createRouter, createWebHistory } from 'vue-router'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/login', component: () => import('../views/LoginView.vue') },
    { path: '/', component: () => import('../views/DashboardView.vue'), meta: { requiresAuth: true } },
    { path: '/documents', component: () => import('../views/DocumentsView.vue'), meta: { requiresAuth: true } },
    { path: '/words', component: () => import('../views/WordsView.vue'), meta: { requiresAuth: true } },
    { path: '/review', component: () => import('../views/ReviewView.vue'), meta: { requiresAuth: true } },
    { path: '/chat', component: () => import('../views/ChatView.vue'), meta: { requiresAuth: true } },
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
