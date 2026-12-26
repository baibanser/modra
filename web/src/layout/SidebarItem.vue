<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import type { MenuItem } from '@/api'
import { useAppStore } from '@/stores/app'
import { menuPath } from '@/utils/menuRoute'

const props = withDefaults(defineProps<{ menu: MenuItem; depth?: number }>(), { depth: 0 })
const app = useAppStore()
const route = useRoute()

const hasChildren = computed(() => (props.menu.children?.length || 0) > 0)
const path = computed(() => menuPath(props.menu.name))
const icon = computed(() => props.menu.icon || (hasChildren.value ? 'fa fa-folder-o fa-fw' : 'fa fa-circle-o fa-fw'))
const isActive = computed(() => route.path === path.value || route.meta.menuName === props.menu.name)
const isAncestor = computed(() => route.path.startsWith(path.value + '/'))
const open = ref(app.showSubmenu || isAncestor.value)

watch(isAncestor, (v) => {
  if (v) open.value = true
})
watch(
  () => app.showSubmenu,
  (v) => {
    if (v) open.value = true
  }
)

function toggle() {
  open.value = !open.value
}
</script>

<template>
  <li v-if="hasChildren" class="treeview" :class="{ active: isAncestor, 'menu-open': open || app.showSubmenu }">
    <a href="#" :title="menu.title" @click.prevent="toggle">
      <i :class="icon" /> <span>{{ menu.title }}</span>
      <span class="pull-right-container"><i class="fa fa-angle-left pull-right" /></span>
    </a>
    <ul v-show="open || app.showSubmenu" class="treeview-menu">
      <SidebarItem v-for="child in menu.children" :key="child.id" :menu="child" :depth="depth + 1" />
    </ul>
  </li>
  <li v-else :class="{ active: isActive }">
    <router-link :to="path" :title="menu.title" @click="app.closeMobile()">
      <i :class="icon" /> <span>{{ menu.title }}</span>
    </router-link>
  </li>
</template>
