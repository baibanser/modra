<template>
  <div class="modra-error">
    <div class="modra-error__code">404</div>
    <h2>抱歉，您访问的页面不存在</h2>
    <p class="text-muted">请检查地址是否正确，或返回首页继续操作。</p>
    <RouterLink class="btn btn-primary" to="/">返回首页</RouterLink>
  </div>
</template>

<script setup lang="ts">
import { RouterLink } from 'vue-router'
</script>
