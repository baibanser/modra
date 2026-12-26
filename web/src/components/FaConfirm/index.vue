<script setup lang="ts">
import FaDialog from '@/components/FaDialog/index.vue'

withDefaults(
  defineProps<{
    modelValue: boolean
    title?: string
    message?: string
    loading?: boolean
  }>(),
  { title: '温馨提示', message: '', loading: false }
)
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void; (e: 'confirm'): void }>()
</script>

<template>
  <FaDialog
    :model-value="modelValue"
    :title="title"
    :width="420"
    :shade-closable="!loading"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <div class="modra-confirm">
      <i class="fa fa-exclamation-circle modra-confirm__icon" />
      <div class="modra-confirm__message">{{ message }}</div>
    </div>
    <template #footer>
      <button type="button" class="btn btn-primary btn-embossed" :disabled="loading" @click="emit('confirm')">
        {{ loading ? '处理中...' : '确定' }}
      </button>
      <button type="button" class="btn btn-default btn-embossed" :disabled="loading" @click="emit('update:modelValue', false)">
        取消
      </button>
    </template>
  </FaDialog>
</template>
