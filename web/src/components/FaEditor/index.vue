<script setup lang="ts">
import { defineAsyncComponent } from 'vue'

const Inner = defineAsyncComponent(() => import('./WangEditorInner.vue'))

defineProps<{ modelValue?: string }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: string): void }>()
</script>

<template>
  <div class="modra-editor-wrap">
    <Inner :model-value="modelValue || ''" @update:model-value="emit('update:modelValue', $event)" />
  </div>
</template>
