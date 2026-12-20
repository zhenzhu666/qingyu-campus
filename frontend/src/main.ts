import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { createRouter, createWebHistory } from 'vue-router'
import { home, useAuth } from './stores/auth'
import App from './App.vue'
import Access from './views/Access.vue'
import 'element-plus/dist/index.css'
import './style.css'
import './access.css'

const pinia = createPinia()
const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/login', component: Access },
    { path: '/register', component: Access },
    { path: '/resume', component: () => import('./views/Resume.vue'), meta: { role: 'STUDENT' } },
    { path: '/jobs', component: () => import('./views/Jobs.vue'), meta: { role: 'STUDENT' } },
    {
      path: '/jobs/:id',
      component: () => import('./views/JobDetail.vue'),
      meta: { role: 'STUDENT' },
    },
    {
      path: '/applications',
      component: () => import('./views/MyApplications.vue'),
      meta: { role: 'STUDENT' },
    },
    {
      path: '/hr/jobs/:id/applications',
      component: () => import('./views/HrApplications.vue'),
      meta: { role: 'HR' },
    },
    {
      path: '/hr/applications',
      component: () => import('./views/HrApplications.vue'),
      meta: { role: 'HR' },
    },
    { path: '/hr/jobs', component: () => import('./views/HrJobs.vue'), meta: { role: 'HR' } },
    { path: '/:pathMatch(.*)*', redirect: '/login' },
  ],
  scrollBehavior: () => ({ top: 0 }),
})
router.beforeEach((to) => {
  const { user } = useAuth(pinia)
  if (!user) return to.meta.role ? '/login' : true
  if (to.meta.role !== user.role) return home(user.role)
  return true
})
createApp(App).use(pinia).use(router).mount('#app')
