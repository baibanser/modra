<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'

const route = useRoute()
const title = computed(() => String(route.meta.title || route.meta.menuName || '页面'))
</script>

<template>
  <div class="modra-page">
    <div class="panel panel-default panel-intro">
      <div class="panel-heading">
        <div class="panel-lead"><em>{{ title }}</em></div>
      </div>
      <div class="panel-body">
        <div class="well well-sm">
          <p>该页面将在后续阶段（P2–P4）实现。</p>
          <p class="text-muted">当前已完成 P1 后台框架，菜单、路由与权限已打通。</p>
        </div>
      </div>
    </div>
  </div>
</template>
