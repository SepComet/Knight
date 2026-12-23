import { createRouter, createWebHistory } from 'vue-router'
import { getStoredToken } from '@/api/client'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/login',
      name: 'login',
      component: () => import('@/views/LoginView.vue'),
      meta: { public: true, title: '指挥台认证' },
    },
    {
      path: '/',
      component: () => import('@/components/layout/AdminShell.vue'),
      redirect: '/dashboard',
      children: [
        {
          path: 'dashboard',
          name: 'dashboard',
          component: () => import('@/views/DashboardView.vue'),
          meta: { title: '战术总览' },
        },
        {
          path: 'players',
          name: 'players',
          component: () => import('@/views/PlayersView.vue'),
          meta: { title: '玩家档案' },
        },
        {
          path: 'rooms',
          name: 'rooms',
          component: () => import('@/views/RoomsMatchesView.vue'),
          meta: { title: '战局与种子实验室' },
        },
        {
          path: 'netem',
          name: 'netem',
          component: () => import('@/views/NetEmLabView.vue'),
          meta: { title: '弱网实验台' },
        },
        {
          path: 'config',
          name: 'config',
          component: () => import('@/views/RuntimeConfigView.vue'),
          meta: { title: '数值配表与运行参数' },
        },
        {
          path: 'audit',
          name: 'audit',
          component: () => import('@/views/AuditLogsView.vue'),
          meta: { title: '审计日志与并发压测' },
        },
      ],
    },
    {
      path: '/:pathMatch(.*)*',
      redirect: '/dashboard',
    },
  ],
})

router.beforeEach((to) => {
  const token = getStoredToken()
  if (!to.meta.public && !token) {
    return { name: 'login', query: { redirect: to.fullPath } }
  }
  if (to.name === 'login' && token) {
    return { name: 'dashboard' }
  }
  return true
})

router.afterEach((to) => {
  const title = to.meta.title ? `${to.meta.title} · KNIGHT OPS` : 'KNIGHT OPS · 地牢运营战术指挥台'
  document.title = title
})

export default router
