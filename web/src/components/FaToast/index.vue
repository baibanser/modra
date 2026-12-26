<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { toast, toastState, type ToastItem } from '@/utils/toast'
import { useAuthStore } from '@/stores/auth'
import { normalizeFixedpage } from '@/utils/format'

const route = useRoute()
const auth = useAuthStore()

const isIndex = computed(() => route.path === '/' + normalizeFixedpage(auth.site.fixedpage))
const containerClass = computed(() => (isIndex.value ? 'toast-top-right-index' : 'toast-top-right'))

const icons: Record<string, string> = {
  success: 'fa-check-circle',
  error: 'fa-times-circle',
  info: 'fa-info-circle',
  warning: 'fa-exclamation-circle'
}

function iconClass(item: ToastItem): string {
  return icons[item.type] || 'fa-info-circle'
}
</script>

<template>
  <div id="toast-container" :class="containerClass" aria-live="polite">
    <div v-for="item in toastState.items" :key="item.id" class="toast" :class="`toast-${item.type}`" role="alert">
      <button type="button" class="toast-close-button" title="关闭" @click="toast.remove(item.id)">&times;</button>
      <div class="toast-message"><i class="fa" :class="iconClass(item)" /> {{ item.message }}</div>
    </div>
  </div>
</template>
