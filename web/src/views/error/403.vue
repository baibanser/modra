<template>
  <div class="modra-error">
    <div class="modra-error__code">403</div>
    <h2>抱歉，您没有权限访问该页面</h2>
    <p class="text-muted">如需访问，请联系管理员分配对应角色组权限。</p>
    <RouterLink class="btn btn-primary" to="/">返回首页</RouterLink>
  </div>
</template>

<script setup lang="ts">
import { RouterLink } from 'vue-router'
</script>
