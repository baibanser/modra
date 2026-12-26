<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import SidebarItem from './SidebarItem.vue'
import type { MenuItem } from '@/api'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { assetUrl } from '@/utils/format'
import { firstLeafPath, flattenMenus, menuPath } from '@/utils/menuRoute'

const auth = useAuthStore()
const app = useAppStore()
const route = useRoute()
const router = useRouter()

const keyword = ref('')
const nickname = computed(() => auth.admin?.nickname || auth.admin?.username || '管理员')
const avatar = computed(() => assetUrl(auth.admin?.avatar || '/assets/img/avatar.png'))

function matches(menu: MenuItem, path: string, name: string): boolean {
  if (menuPath(menu.name) === path || (name && menu.name === name)) return true
  return (menu.children || []).some((child) => matches(child, path, name))
}

// 多级导航：根据当前路由定位所属一级菜单；侧栏仅展示该一级菜单的子菜单。
const activeTop = computed(() => {
  const name = String(route.meta.menuName || '')
  return auth.menus.find((menu) => matches(menu, route.path, name)) || auth.menus[0] || null
})

const displayMenus = computed<MenuItem[]>(() => {
  if (!app.multipleNav) return auth.menus
  const top = activeTop.value
  return top?.children?.length ? top.children : []
})

function goTop(menu: MenuItem) {
  keyword.value = ''
  app.closeMobile()
  const target = menu.children?.length ? firstLeafPath(menu) : menuPath(menu.name)
  if (route.path !== target) void router.push(target)
}

const results = computed(() => {
  const q = keyword.value.trim().toLowerCase()
  if (!q) return []
  return flattenMenus(auth.menus)
    .filter(({ menu }) => {
      return (
        menu.title.toLowerCase().includes(q) ||
        menu.py.toLowerCase().includes(q) ||
        menu.pinyin.toLowerCase().includes(q) ||
        menu.name.toLowerCase().includes(q)
      )
    })
    .slice(0, 12)
})

function go(path: string) {
  keyword.value = ''
  app.closeMobile()
  void router.push(path)
}
</script>

<template>
  <aside class="main-sidebar">
    <section class="sidebar">
      <div class="user-panel">
        <div class="pull-left image">
          <img :src="avatar" class="img-circle" alt="avatar">
        </div>
        <div class="pull-left info">
          <p>{{ nickname }}</p>
          <a href="#"><i class="fa fa-circle text-success" /> 在线</a>
        </div>
      </div>
      <form class="sidebar-form" @submit.prevent>
        <div class="input-group">
          <input v-model="keyword" type="text" class="form-control" placeholder="搜索菜单..." autocomplete="off">
          <span class="input-group-btn">
            <button type="button" class="btn btn-flat"><i class="fa fa-search" /></button>
          </span>
        </div>
        <ul v-if="keyword.trim()" class="modra-menu-search">
          <li v-for="item in results" :key="item.menu.id">
            <a href="#" @click.prevent="go(item.path)">
              <i :class="item.menu.icon || 'fa fa-circle-o fa-fw'" /> {{ item.menu.title }}
            </a>
          </li>
          <li v-if="results.length === 0" class="text-center text-muted">未找到匹配菜单</li>
        </ul>
      </form>
      <div v-if="app.multipleNav" class="modra-mobilenav">
        <a
          v-for="menu in auth.menus"
          :key="menu.id"
          href="#"
          :class="{ active: activeTop?.id === menu.id }"
          :title="menu.title"
          @click.prevent="goTop(menu)"
        >
          <i :class="menu.icon || 'fa fa-circle-o fa-fw'" />
          <span>{{ menu.title }}</span>
        </a>
      </div>
      <ul class="sidebar-menu tree">
        <SidebarItem v-for="menu in displayMenus" :key="menu.id" :menu="menu" />
      </ul>
    </section>
  </aside>
</template>
