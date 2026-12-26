<script setup lang="ts">
import { ref, watch } from 'vue'

const props = withDefaults(defineProps<{ modelValue?: string }>(), { modelValue: '' })
const emit = defineEmits<{ (e: 'update:modelValue', v: string): void }>()

function toInput(value: string): string {
  const s = (value || '').trim()
  if (!s) return ''
  return s.replace(' ', 'T').slice(0, 19)
}
function toValue(input: string): string {
  if (!input) return ''
  return input.replace('T', ' ').slice(0, 19)
}

const start = ref('')
const end = ref('')

function sync(v: string) {
  const parts = (v || '').split(' - ')
  start.value = toInput(parts[0] || '')
  end.value = toInput(parts[1] || parts[0] || '')
}

watch(() => props.modelValue, sync, { immediate: true })

function update() {
  const a = toValue(start.value)
  const b = toValue(end.value) || a
  emit('update:modelValue', a || b ? `${a} - ${b}` : '')
}
</script>

<template>
  <div class="modra-daterange">
    <input v-model="start" type="datetime-local" step="1" class="form-control input-sm" @change="update">
    <span class="modra-daterange__sep">-</span>
    <input v-model="end" type="datetime-local" step="1" class="form-control input-sm" @change="update">
  </div>
</template>
