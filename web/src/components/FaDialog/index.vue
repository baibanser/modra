<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    title?: string
    width?: number
    height?: number
    shadeClosable?: boolean
  }>(),
  { title: '', width: 800, height: 0, shadeClosable: true }
)
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void; (e: 'close'): void }>()

const maximized = ref(false)
const minimized = ref(false)

const dialogStyle = computed(() => {
  if (minimized.value) {
    return { width: `${props.width}px`, maxWidth: '95vw', height: '45px' }
  }
  if (maximized.value) {
    return { width: '100vw', height: '100vh', maxWidth: '100vw', maxHeight: '100vh' }
  }
  const style: Record<string, string> = {
    width: `${props.width}px`,
    maxWidth: '95vw',
    maxHeight: '95vh'
  }
  if (props.height && props.height > 0) style.height = `${props.height}px`
  return style
})

function close() {
  minimized.value = false
  emit('update:modelValue', false)
  emit('close')
}

function toggleMaximize() {
  minimized.value = false
  maximized.value = !maximized.value
}

function toggleMinimize() {
  if (maximized.value) return
  minimized.value = !minimized.value
}

function onShade() {
  if (props.shadeClosable) close()
}

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape' && props.modelValue) close()
}

onMounted(() => document.addEventListener('keydown', onKey))
onBeforeUnmount(() => document.removeEventListener('keydown', onKey))
</script>

<template>
  <Teleport to="body">
    <div v-if="modelValue" class="modra-layer">
      <div class="modra-layer__shade" @click="onShade" />
      <div
        class="modra-layer__dialog"
        :class="{ 'is-maximized': maximized, 'is-minimized': minimized, 'is-confirm': width <= 500 }"
        :style="dialogStyle"
        role="dialog"
        aria-modal="true"
      >
        <div class="modra-layer__title">
          <span class="modra-layer__title-text">{{ title }}</span>
          <span class="modra-layer__actions">
            <a href="#" title="最小化" @click.prevent="toggleMinimize">
              <i class="fa fa-minus" />
            </a>
            <a href="#" title="最大化" @click.prevent="toggleMaximize">
              <i class="fa" :class="maximized ? 'fa-window-restore' : 'fa-window-maximize'" />
            </a>
            <a href="#" class="modra-layer__close" title="关闭" @click.prevent="close">
              <i class="fa fa-times" />
            </a>
          </span>
        </div>
        <div v-if="!minimized" class="modra-layer__body">
          <slot />
        </div>
        <div v-if="!minimized && $slots.footer" class="modra-layer__footer layer-footer">
          <slot name="footer" />
        </div>
      </div>
    </div>
  </Teleport>
</template>
