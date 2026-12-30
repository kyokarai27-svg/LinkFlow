import { createRouter, createWebHashHistory } from 'vue-router'

const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    {
      path: '/',
      name: 'HomeWebsite',
      component: () => import('@/views/HomeWebsite.vue'),
      meta: { public: true },
    },
    {
      path: '/home',
      redirect: '/',
    },
    {
      path: '/website',
      redirect: '/',
    },
    {
      path: '/install',
      name: 'Install',
      component: () => import('@/admin/views/Install.vue'),
      meta: { public: true },
    },
    {
      path: '/login',
      name: 'Login',
      component: () => import('@/admin/views/Login.vue'),
      meta: { public: true },
    },
    {
      path: '/screen/:token',
      name: 'PublicBigScreen',
      component: () => import('@/views/BigScreen.vue'),
      meta: { public: true },
    },
    {
      path: '/',
      component: () => import('@/admin/views/Layout.vue'),
      children: [
        {
          path: 'dashboard',
          name: 'Dashboard',
          component: () => import('@/admin/views/dashboard/Dashboard.vue'),
        },
        {
          path: 'overview',
          name: 'DataOverviewScreen',
          component: () => import('@/admin/views/screen/DataOverviewScreen.vue'),
        },
        {
          path: 'links',
          name: 'Links',
          component: () => import('@/admin/views/links/LinkManage.vue'),
        },
        {
          path: 'packages',
          name: 'Packages',
          component: () => import('@/admin/views/packages/PackageDistribution.vue'),
        },
        {
          path: 'cloak',
          name: 'Cloak',
          component: () => import('@/admin/views/cloak/CloakRules.vue'),
        },
        {
          path: 'isp',
          name: 'IspClassifications',
          component: () => import('@/admin/views/isp/IspClassifications.vue'),
        },
        {
          path: 'devices',
          name: 'DeviceFingerprints',
          component: () => import('@/admin/views/devices/DeviceFingerprints.vue'),
        },
        {
          path: 'visitors',
          name: 'VisitorLogs',
          component: () => import('@/admin/views/visitors/VisitorLogs.vue'),
        },
        {
          path: 'blocklist',
          name: 'Blocklist',
          component: () => import('@/admin/views/blocklist/BlocklistPage.vue'),
        },
        {
          path: 'analytics',
          name: 'Analytics',
          component: () => import('@/admin/views/analytics/TrafficAnalysis.vue'),
        },
        {
          path: 'pixels',
          name: 'Pixels',
          component: () => import('@/admin/views/pixels/PixelList.vue'),
        },
        {
          path: 'pixels/:id',
          name: 'PixelDetail',
          component: () => import('@/admin/views/pixels/PixelDetail.vue'),
        },
        {
          path: 'conversions',
          name: 'Conversions',
          component: () => import('@/admin/views/conversions/ConversionList.vue'),
        },
        {
          path: 'settings',
          name: 'Settings',
          component: () => import('@/admin/views/settings/SettingsPage.vue'),
        },
      ],
    },
    // 兜底:未知路径一律回概览。
    // 没有这条的话,访问任何不存在的路由(比如授权页移除后残留的 #/license
    // 书签、或用户手敲错地址)会渲染出完全空白的页面 —— 连侧栏都没有,
    // 用户只能看到白屏且无处可点。
    {
      path: '/:pathMatch(.*)*',
      redirect: '/dashboard',
    },
  ],
})

// 安装状态检查(只查一次,结果缓存)。用原生 fetch 避开 http 拦截器的错误弹窗。
let installChecked = false
let installed = true
async function checkInstalled(): Promise<boolean> {
  if (installChecked) return installed
  try {
    const r = await fetch('/api/install/status', { cache: 'no-store' })
    const j = await r.json()
    installed = !!j?.data?.installed
  } catch {
    installed = true // 查询失败不阻塞,按已安装处理
  }
  installChecked = true
  return installed
}

router.beforeEach(async (to, _from, next) => {
  // 安装检查优先于登录/授权:未安装一律去安装页
  const isInstalled = await checkInstalled()
  if (!isInstalled) {
    if (to.path === '/install') next()
    else next('/install')
    return
  }
  if (to.path === '/install') {
    next(localStorage.getItem('token') ? '/dashboard' : '/')
    return
  }

  const token = localStorage.getItem('token')
  if (to.meta.public) {
    if (token && to.path.includes('/login')) {
      next('/dashboard')
    } else {
      next()
    }
    return
  }
  if (!token) {
    next({ path: '/login', query: to.fullPath && to.fullPath !== '/dashboard' ? { redirect: to.fullPath } : undefined })
    return
  }

  next()
})

export default router
