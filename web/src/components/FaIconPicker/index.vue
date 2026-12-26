<script setup lang="ts">
import { computed, ref } from 'vue'
import FaDialog from '@/components/FaDialog/index.vue'
import { FA_ICONS } from '@/utils/fa-icons'

const props = withDefaults(defineProps<{ modelValue?: string }>(), { modelValue: '' })
const emit = defineEmits<{ (e: 'update:modelValue', v: string): void }>()

const visible = ref(false)
const keyword = ref('')

const currentName = computed(() => (props.modelValue || '').replace(/^fa\s+/, '').trim())
const icons = computed(() => {
  const q = keyword.value.trim().toLowerCase()
  if (!q) return FA_ICONS
  return FA_ICONS.filter((n) => n.includes(q))
})

function open() {
  keyword.value = ''
  visible.value = true
}
function choose(name: string) {
  emit('update:modelValue', `fa fa-${name}`)
  visible.value = false
}
</script>

<template>
  <div class="modra-iconpicker">
    <span class="input-group">
      <span class="input-group-addon"><i :class="modelValue || 'fa fa-circle-o'" /></span>
      <input
        class="form-control"
        :value="modelValue"
        placeholder="fa fa-circle-o"
        @input="emit('update:modelValue', ($event.target as HTMLInputElement).value)"
      >
      <span class="input-group-btn">
        <button type="button" class="btn btn-default" @click="open">选择图标</button>
      </span>
    </span>
    <FaDialog v-model="visible" title="选择图标" :width="720">
      <div class="modra-iconpicker__search">
        <input v-model="keyword" class="form-control" placeholder="搜索图标名（如 dashboard / user）" autocomplete="off">
      </div>
      <div class="modra-iconpicker__grid">
        <a
          v-for="name in icons"
          :key="name"
          href="#"
          class="modra-iconpicker__item"
          :class="{ active: currentName === name }"
          :title="name"
          @click.prevent="choose(name)"
        >
          <i class="fa" :class="`fa-${name}`" />
          <span>{{ name }}</span>
        </a>
      </div>
      <div v-if="icons.length === 0" class="text-muted">未找到匹配图标</div>
    </FaDialog>
  </div>
</template>
