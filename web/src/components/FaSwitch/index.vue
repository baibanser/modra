<script setup lang="ts">
const props = withDefaults(defineProps<{ modelValue: boolean; disabled?: boolean; labels?: [string, string] }>(), {
  disabled: false,
  labels: () => ['是', '否']
})
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void }>()

function toggle() {
  if (props.disabled) return
  emit('update:modelValue', !props.modelValue)
}
</script>

<template>
  <a
    href="#"
    class="btn-change modra-switch"
    :class="{ disabled: disabled }"
    role="button"
    :title="'点击切换'"
    @click.prevent="toggle"
  >
    <i class="fa fa-2x" :class="modelValue ? 'fa-toggle-on text-success' : 'fa-toggle-off text-gray'" />
  </a>
</template>
