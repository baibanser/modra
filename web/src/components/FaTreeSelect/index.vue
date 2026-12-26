<script setup lang="ts">
export interface TreeSelectOption {
  value: number
  label: string
  level?: number
}

withDefaults(
  defineProps<{
    modelValue: number | null
    options: TreeSelectOption[]
    placeholder?: string
    allowZero?: boolean
  }>(),
  { placeholder: '请选择', allowZero: false }
)
const emit = defineEmits<{ (e: 'update:modelValue', v: number): void }>()

function onChange(e: Event) {
  emit('update:modelValue', Number((e.target as HTMLSelectElement).value))
}
</script>

<template>
  <select class="form-control" :value="modelValue ?? ''" @change="onChange">
    <option value="">{{ placeholder }}</option>
    <option v-if="allowZero" :value="0">无（顶级）</option>
    <option v-for="o in options" :key="o.value" :value="o.value">
      {{ '　'.repeat(o.level || 0) }}{{ o.label }}
    </option>
  </select>
</template>
