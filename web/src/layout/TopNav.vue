<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { MenuItem } from '@/api'
import { useAuthStore } from '@/stores/auth'
import { firstLeafPath, menuPath } from '@/utils/menuRoute'

const auth = useAuthStore()
const route = useRoute()
const router = useRouter()

function matches(menu: MenuItem, path: string, name: string): boolean {
  if (menuPath(menu.name) === path || (name && menu.name === name)) return true
  return (menu.children || []).some((child) => matches(child, path, name))
}

const activeId = computed(() => {
  const name = String(route.meta.menuName || '')
  const found = auth.menus.find((menu) => matches(menu, route.path, name))
  return found?.id ?? 0
})

function go(menu: MenuItem) {
  const target = menu.children?.length ? firstLeafPath(menu) : menuPath(menu.name)
  if (route.path !== target) void router.push(target)
}
</script>

<template>
  <div class="modra-topnav">
    <ul class="nav nav-tabs modra-topnav__list" role="tablist">
      <li
        v-for="menu in auth.menus"
        :key="menu.id"
        class="modra-topnav__item"
        :class="{ active: activeId === menu.id }"
      >
        <a href="#" :title="menu.title" @click.prevent="go(menu)">
          <i :class="menu.icon || 'fa fa-circle-o fa-fw'" />
          <span>{{ menu.title }}</span>
        </a>
      </li>
    </ul>
  </div>
</template>
