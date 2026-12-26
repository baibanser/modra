<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import request from '@/api/request'
import AddTabs from './AddTabs.vue'
import TopNav from './TopNav.vue'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { useTabsStore } from '@/stores/tabs'
import { resetDynamicRoutes } from '@/router'
import { assetUrl, firstChars } from '@/utils/format'
import { toast } from '@/utils/toast'

const auth = useAuthStore()
const app = useAppStore()
const tabs = useTabsStore()
const router = useRouter()

const userOpen = ref(false)
const userMenuRef = ref<HTMLElement | null>(null)
const wipeOpen = ref(false)
const wipeMenuRef = ref<HTMLElement | null>(null)

const siteName = computed(() => auth.site.name || 'Modra')
const logoMini = computed(() => firstChars(siteName.value, 4))
const nickname = computed(() => auth.admin?.nickname || auth.admin?.username || '管理员')
const avatar = computed(() => assetUrl(auth.admin?.avatar || '/assets/img/avatar.png'))

function toggleSidebar() {
  if (window.innerWidth < 768) {
    if (app.mobileOpen) app.closeMobile()
    else app.openMobile()
  } else {
    app.toggleSidebar()
  }
}

function toggleFullscreen() {
  if (document.fullscreenElement) {
    void document.exitFullscreen()
  } else {
    void document.documentElement.requestFullscreen?.()
  }
}

function onProfile() {
  userOpen.value = false
  if (auth.hasAuth('general/profile/index')) {
    void router.push('/general/profile')
  } else {
    toast.info('暂无个人资料页面权限')
  }
}

async function wipeCache(type: 'all' | 'browser') {
  wipeOpen.value = false
  try {
    await request.post('/ajax/wipecache', { type })
    if (type === 'browser') {
      try {
        localStorage.clear()
        sessionStorage.clear()
      } catch {
        /* ignore */
      }
      window.location.reload()
      return
    }
    toast.success('清除缓存成功')
  } catch (e) {
    toast.error(e instanceof Error ? e.message : '清除缓存失败')
  }
}

async function onLogout() {
  userOpen.value = false
  try {
    await auth.logout()
  } catch {
    /* 即使接口失败也清理本地状态 */
  }
  resetDynamicRoutes()
  tabs.clear()
  toast.success('退出成功')
  await router.replace('/login')
}

function onDocClick(e: MouseEvent) {
  const target = e.target as Node
  if (userOpen.value && userMenuRef.value && !userMenuRef.value.contains(target)) {
    userOpen.value = false
  }
  if (wipeOpen.value && wipeMenuRef.value && !wipeMenuRef.value.contains(target)) {
    wipeOpen.value = false
  }
}

onMounted(() => document.addEventListener('click', onDocClick))
onBeforeUnmount(() => document.removeEventListener('click', onDocClick))
</script>

<template>
  <header class="main-header">
    <router-link to="/" class="logo">
      <span class="logo-mini">{{ logoMini }}</span>
      <span class="logo-lg"><b>{{ siteName }}</b></span>
    </router-link>
    <nav class="navbar navbar-static-top">
      <a href="#" class="sidebar-toggle" role="button" title="切换导航" @click.prevent="toggleSidebar">
        <span class="sr-only">切换导航</span>
      </a>
      <TopNav v-if="app.multipleNav" />
      <AddTabs v-else-if="app.multipleTab" />
      <div class="navbar-custom-menu modra-header-right">
        <ul class="nav navbar-nav">
          <li class="hidden-xs">
            <a href="/" target="_blank" title="首页"><i class="fa fa-home" style="font-size: 14px" /></a>
          </li>
          <li v-if="auth.hasAuth('general/config/index')" ref="wipeMenuRef" class="dropdown hidden-xs wipe-menu" :class="{ open: wipeOpen }">
            <a href="#" class="dropdown-toggle" title="清除缓存" @click.prevent.stop="wipeOpen = !wipeOpen">
              <i class="fa fa-trash" /> 清除缓存
            </a>
            <ul class="dropdown-menu">
              <li><a href="#" @click.prevent="wipeCache('all')"><i class="fa fa-trash fa-fw" /> 清除全部缓存</a></li>
              <li class="divider" />
              <li><a href="#" @click.prevent="wipeCache('browser')"><i class="fa fa-chrome fa-fw" /> 清除浏览器缓存</a></li>
            </ul>
          </li>
          <li class="hidden-xs">
            <a href="#" title="全屏" @click.prevent="toggleFullscreen"><i class="fa fa-arrows-alt" /></a>
          </li>
          <li ref="userMenuRef" class="dropdown user user-menu" :class="{ open: userOpen }">
            <a href="#" class="dropdown-toggle" title="账号" @click.prevent.stop="userOpen = !userOpen">
              <img :src="avatar" class="user-image" alt="avatar">
              <span class="hidden-xs">{{ nickname }}</span>
            </a>
            <ul class="dropdown-menu">
              <li class="user-header">
                <img :src="avatar" class="img-circle" alt="avatar">
                <p>{{ nickname }}<small>{{ auth.admin?.email || '' }}</small></p>
              </li>
              <li class="user-footer">
                <a href="#" class="btn btn-primary btn-flat" @click.prevent="onProfile"><i class="fa fa-user" /> 个人资料</a>
                <a href="#" class="btn btn-danger btn-flat pull-right" @click.prevent="onLogout"><i class="fa fa-sign-out" /> 退出登录</a>
              </li>
            </ul>
          </li>
          <li class="hidden-xs">
            <a href="#" title="右侧控制栏" @click.prevent="app.toggleControlSidebar()"><i class="fa fa-gears" /></a>
          </li>
        </ul>
      </div>
    </nav>
  </header>
</template>
