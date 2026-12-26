<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useTabsStore, type TabItem } from '@/stores/tabs'

withDefaults(defineProps<{ secondary?: boolean }>(), { secondary: false })

const tabs = useTabsStore()
const route = useRoute()
const router = useRouter()

const menuVisible = ref(false)
const menuX = ref(0)
const menuY = ref(0)
const menuTab = ref<TabItem | null>(null)

async function scrollActiveIntoView() {
  await nextTick()
  const el = document.querySelector<HTMLElement>('.nav-addtabs > li.active')
  el?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
}

watch(
  () => route.fullPath,
  () => {
    tabs.addRouteTab(route)
    tabs.activate(route.fullPath)
    void scrollActiveIntoView()
  },
  { immediate: true }
)

function closeTab(tab: TabItem) {
  const next = tabs.closeTab(tab.fullPath)
  if (next) void router.push(next)
}

function openMenu(e: MouseEvent, tab: TabItem) {
  menuVisible.value = true
  menuX.value = e.clientX
  menuY.value = e.clientY
  menuTab.value = tab
}

function refreshTab(tab: TabItem) {
  menuVisible.value = false
  tabs.refresh(tab.fullPath)
  if (route.fullPath !== tab.fullPath) void router.push(tab.fullPath)
}

function closeCurrent(tab: TabItem) {
  menuVisible.value = false
  closeTab(tab)
}

function closeOthers(tab: TabItem) {
  menuVisible.value = false
  tabs.closeOthers(tab.fullPath)
  if (route.fullPath !== tab.fullPath) void router.push(tab.fullPath)
}

function closeAll() {
  menuVisible.value = false
  const next = tabs.closeAll()
  void router.push(next)
}

function onDocClick() {
  menuVisible.value = false
}

onMounted(() => {
  tabs.load()
  document.addEventListener('click', onDocClick)
})
onBeforeUnmount(() => document.removeEventListener('click', onDocClick))
</script>

<template>
  <div class="modra-addtabs" :class="{ 'modra-addtabs--second': secondary }">
    <ul class="nav nav-tabs nav-addtabs" role="tablist">
      <li
        v-for="tab in tabs.tabs"
        :key="tab.fullPath"
        class="modra-addtabs__item"
        :class="{ active: tabs.activePath === tab.fullPath }"
        @contextmenu.prevent="openMenu($event, tab)"
      >
        <router-link :to="tab.fullPath" @click="tabs.activate(tab.fullPath)">
          <i v-if="tab.icon" :class="tab.icon" />
          <span>{{ tab.title }}</span>
        </router-link>
        <i
          v-if="!tab.affix"
          class="fa fa-times-circle modra-addtabs__close"
          title="关闭"
          @click.stop.prevent="closeTab(tab)"
        />
      </li>
    </ul>
    <ul v-if="menuVisible && menuTab" class="modra-tab-context" :style="{ left: menuX + 'px', top: menuY + 'px' }">
      <li><a href="#" @click.prevent="refreshTab(menuTab)">刷新当前</a></li>
      <li :class="{ disabled: menuTab.affix }"><a href="#" @click.prevent="!menuTab.affix && closeCurrent(menuTab)">关闭当前</a></li>
      <li><a href="#" @click.prevent="closeOthers(menuTab)">关闭其他</a></li>
      <li><a href="#" @click.prevent="closeAll">关闭全部</a></li>
    </ul>
  </div>
</template>
