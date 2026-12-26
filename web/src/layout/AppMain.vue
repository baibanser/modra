<script setup lang="ts">
import { useTabsStore } from '@/stores/tabs'

const tabs = useTabsStore()
</script>

<template>
  <router-view v-slot="{ Component, route: current }">
    <keep-alive :include="tabs.cachedNames">
      <component
        :is="Component"
        :key="`${current.fullPath}:${tabs.refreshTicks[current.fullPath] || 0}`"
      />
    </keep-alive>
  </router-view>
</template>
