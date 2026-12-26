import { defineAsyncComponent, type Component } from 'vue'
import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import LoginView from '@/views/Login.vue'
import Layout from '@/layout/index.vue'
import ForbiddenView from '@/views/error/403.vue'
import NotFoundView from '@/views/error/404.vue'
import PlaceholderView from '@/views/placeholder/index.vue'
import { buildMenuRoutes, type ViewResolver } from '@/utils/menuRoute'
import { normalizeFixedpage } from '@/utils/format'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'

// 所有业务页面按约定放在 views/<菜单 name>/index.vue；未实现的菜单落到占位页。
const viewModules = import.meta.glob('../views/**/*.vue')

const resolveView: ViewResolver = (name) => {
  const key = `../views/${name}/index.vue`
  const loader = viewModules[key]
  if (!loader) return PlaceholderView as Component
  return defineAsyncComponent(loader as () => Promise<Component>) as Component
}

const routes: RouteRecordRaw[] = [
  { path: '/login', name: 'Login', component: LoginView, meta: { public: true, title: '登录', tab: false } },
  { path: '/403', name: 'Forbidden', component: ForbiddenView, meta: { public: true, title: '403', tab: false } },
  { path: '/404', name: 'NotFound', component: NotFoundView, meta: { public: true, title: '404', tab: false } },
  {
    path: '/',
    name: 'Layout',
    component: Layout,
    meta: { tab: false },
    children: []
  },
  // 兜底：未匹配路径由组件展示 404；登录后守卫会先补充动态路由再重试导航。
  // 注意不能标记 public：未登录访问深链（如 /auth/admin）应先跳登录并保留原地址。
  { path: '/:pathMatch(.*)*', name: 'CatchAll', component: NotFoundView, meta: { title: '404', tab: false } }
]

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes
})

let addedRouteNames: string[] = []
let dynamicReady = false

export function resetDynamicRoutes(): void {
  for (const name of addedRouteNames) {
    if (router.hasRoute(name)) router.removeRoute(name)
  }
  addedRouteNames = []
  dynamicReady = false
}

// 菜单/规则变更后刷新菜单并重建动态路由，再重新匹配当前地址，避免新增菜单落到 404。
export async function refreshMenuAndRoutes(): Promise<void> {
  const auth = useAuthStore()
  await auth.refreshMenu()
  resetDynamicRoutes()
  await router.replace({ path: router.currentRoute.value.fullPath, force: true })
}

// 根据当前管理员菜单注册动态路由；返回是否本次新增了路由（新增后需要重试当前导航）。
export function ensureDynamicRoutes(): boolean {
  const auth = useAuthStore()
  if (dynamicReady || !auth.loggedIn) return false
  const fixedpage = normalizeFixedpage(auth.site.fixedpage)
  const dynamic = buildMenuRoutes(auth.menus, resolveView, fixedpage)
  for (const r of dynamic) {
    router.addRoute('Layout', r)
    if (r.name) addedRouteNames.push(String(r.name))
  }
  dynamicReady = true
  return dynamic.length > 0
}

router.beforeEach(async (to) => {
  const auth = useAuthStore()
  const app = useAppStore()

  if (!auth.initialized) {
    try {
      await auth.init()
    } catch {
      /* 初始化失败（如网络异常）时按未登录处理，由登录页展示错误 */
    }
    app.applyLayout(auth.layout)
  }

  if (to.path === '/login') {
    return auth.loggedIn ? '/' : true
  }
  if (auth.loggedIn) {
    const added = ensureDynamicRoutes()
    if (added) {
      // 动态路由刚注册，重新匹配当前地址（深链刷新场景）。
      return { path: to.fullPath, replace: true }
    }
    if (to.path === '/') {
      return { path: '/' + normalizeFixedpage(auth.site.fixedpage), replace: true }
    }
    if (to.path.startsWith('/auth/rule') && !auth.isSuperAdmin) {
      return '/403'
    }
  } else if (!to.meta.public) {
    return {
      path: '/login',
      query: to.fullPath && to.fullPath !== '/' ? { url: to.fullPath } : {}
    }
  }
  return true
})

export default router
