import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import router, { resetDynamicRoutes } from './router'
import { useAuthStore } from './stores/auth'
import { sessionBridge } from './api/session'
import { toast } from './utils/toast'
import './styles/tokens.css'
import './styles/fa-layout.css'
import './styles/fa-components.css'

const pinia = createPinia()
const app = createApp(App).use(pinia)

// 统一处理未登录/登录过期：清空 auth、移除动态路由并跳转登录页（保留原地址）。
sessionBridge.setUnauthorizedHandler((message) => {
  const auth = useAuthStore(pinia)
  auth.reset()
  resetDynamicRoutes()
  const current = router.currentRoute.value
  if (current.path !== '/login') {
    if (message) toast.error(message)
    router.replace({
      path: '/login',
      query: current.fullPath && current.fullPath !== '/' ? { url: current.fullPath } : {}
    })
  }
})

app.use(router).mount('#app')
