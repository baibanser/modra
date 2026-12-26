<script setup lang="ts">
import { onBeforeUnmount, onMounted, watch } from 'vue'
import { useRoute } from 'vue-router'
import Header from './Header.vue'
import Sidebar from './Sidebar.vue'
import AppMain from './AppMain.vue'
import AddTabs from './AddTabs.vue'
import ControlSidebar from './ControlSidebar.vue'
import { useAppStore } from '@/stores/app'

const app = useAppStore()
const route = useRoute()

onMounted(() => {
  document.body.classList.add('hold-transition', 'sidebar-mini', 'fixed')
  app.syncBody()
})

onBeforeUnmount(() => {
  document.body.classList.remove(
    'hold-transition', 'sidebar-mini', 'fixed', 'sidebar-collapse', 'sidebar-open',
    'control-sidebar-open', 'multiplenav', 'multipletab'
  )
})

watch(
  () => route.fullPath,
  () => app.closeMobile()
)
</script>

<template>
  <div class="wrapper modra-admin">
    <Header />
    <div v-if="app.multipleNav && app.multipleTab" id="secondnav" class="modra-secondnav">
      <AddTabs secondary />
    </div>
    <Sidebar />
    <div class="content-wrapper">
      <section class="content">
        <AppMain />
      </section>
    </div>
    <ControlSidebar />
    <div class="control-sidebar-bg" />
    <div v-if="app.mobileOpen" class="modra-sidebar-mask" @click="app.closeMobile()" />
  </div>
</template>
