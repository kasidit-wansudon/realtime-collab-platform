import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import LoginView from '@/views/LoginView.vue'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'home', component: () => import('@/views/HomeView.vue') },
    // Not loaded later like the others: signing out has to work without a connection.
    { path: '/login', name: 'login', component: LoginView },
    { path: '/recover', name: 'recover', component: () => import('@/views/RecoverView.vue') },
    {
      path: '/join/:token',
      name: 'join',
      component: () => import('@/views/JoinView.vue'),
      meta: { requiresAuth: true },
    },
    {
      path: '/rooms/:roomId/:documentId?',
      name: 'room',
      component: () => import('@/views/RoomView.vue'),
      props: true,
      meta: { requiresAuth: true },
    },
    { path: '/:path(.*)*', redirect: '/' },
  ],
})

router.beforeEach((to) => {
  if (to.meta.requiresAuth && !useAuthStore().isAuthenticated) {
    return { name: 'login', query: { redirect: to.fullPath } }
  }
})

export default router
