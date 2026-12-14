import { createRouter, createWebHistory } from 'vue-router'
import Home from '../views/Home.vue'
import AlbumDetail from '../views/AlbumDetail.vue'
import AdminHome from '../views/AdminHome.vue'
import AlbumManage from '../views/AlbumManage.vue'
import ChapterManage from '../views/ChapterManage.vue'
import AdminLogin from '../views/AdminLogin.vue'
import TTSGenerate from '../views/TTSGenerate.vue'
import Settings from '../views/Settings.vue'
import { accessState, ensureAccessStatus } from '../stores/access'

const routes = [
  {
    path: '/',
    name: 'Home',
    component: Home
  },
  {
    path: '/album/:id',
    name: 'AlbumDetail',
    component: AlbumDetail,
    props: (route) => ({ chapterId: route.query.chapterId })
  },
  {
    path: '/admin/login',
    name: 'AdminLogin',
    component: AdminLogin
  },
  {
    path: '/admin',
    name: 'Admin',
    component: AdminHome,
    meta: { requiresAuth: true }
  },
  {
    path: '/admin/albums',
    name: 'AlbumManage',
    component: AlbumManage,
    meta: { requiresAuth: true }
  },
  {
    path: '/admin/albums/:id/chapters',
    name: 'ChapterManage',
    component: ChapterManage,
    meta: { requiresAuth: true }
  },
  {
    path: '/admin/tts',
    name: 'TTSGenerate',
    component: TTSGenerate,
    meta: { requiresAuth: true }
  },
  {
    path: '/admin/settings',
    name: 'Settings',
    component: Settings,
    meta: { requiresAuth: true }
  },
  {
    // 未匹配的路径回首页，避免刷新深链接时出现空白页
    path: '/:pathMatch(.*)*',
    redirect: '/'
  }
]

const router = createRouter({
  history: createWebHistory(),
  routes
})

router.beforeEach(async (to) => {
  // 访问密码可能已在后台被关闭：先问一次后端状态，关闭时后台直接放行
  if (to.name === 'AdminLogin') {
    await ensureAccessStatus()
    if (!accessState.required) return { path: '/admin' }
    return true
  }

  if (!to.meta.requiresAuth) return true

  await ensureAccessStatus()
  if (!accessState.required) return true

  const token = localStorage.getItem('auth_token')
  if (!token) {
    return { path: '/admin/login', query: { redirect: to.fullPath } }
  }
  return true
})

export default router
