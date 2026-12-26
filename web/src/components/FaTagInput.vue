<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import cmsApi from '@/api/cms'

const props = defineProps<{ modelValue?: string; placeholder?: string }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: string): void }>()

const input = ref('')
const suggestions = ref<{ id: number; name: string; nums: number }[]>([])
let timer: number | undefined
let reqSeq = 0

onBeforeUnmount(() => window.clearTimeout(timer))

const tags = computed(() => (props.modelValue || '').split(',').map((s) => s.trim()).filter(Boolean))

function update(list: string[]) {
  emit('update:modelValue', Array.from(new Set(list.map((s) => s.trim()).filter(Boolean))).join(','))
}
function addTag(name: string) {
  const n = name.trim()
  if (!n) return
  update([...tags.value, n])
  input.value = ''
  suggestions.value = []
}
function removeTag(name: string) {
  update(tags.value.filter((t) => t !== name))
}
function onInput() {
  window.clearTimeout(timer)
  const kw = input.value.trim()
  if (!kw) {
    suggestions.value = []
    return
  }
  const seq = ++reqSeq
  timer = window.setTimeout(async () => {
    try {
      const res = await cmsApi.tagAutocomplete(kw)
      if (seq === reqSeq) suggestions.value = res.list || []
    } catch {
      if (seq === reqSeq) suggestions.value = []
    }
  }, 200)
}
function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Enter' || e.key === ',') {
    e.preventDefault()
    addTag(input.value)
  } else if (e.key === 'Backspace' && input.value === '' && tags.value.length > 0) {
    removeTag(tags.value[tags.value.length - 1])
  }
}
</script>

<template>
  <div class="fa-tag-input">
    <div class="fa-tag-input__box">
      <span v-for="t in tags" :key="t" class="label label-info fa-tag-input__chip">
        {{ t }}
        <a href="#" @click.prevent="removeTag(t)"><i class="fa fa-times" /></a>
      </span>
      <input
        v-model="input"
        type="text"
        class="fa-tag-input__field"
        :placeholder="placeholder || '输入标签后回车，或点击下方候选'"
        @input="onInput"
        @keydown="onKeydown"
        @blur="addTag(input)"
      />
    </div>
    <div v-if="suggestions.length" class="fa-tag-input__suggest">
      <a v-for="s in suggestions" :key="s.id" href="#" class="label label-default" @mousedown.prevent="addTag(s.name)">{{ s.name }}</a>
    </div>
  </div>
</template>

<style scoped>
.fa-tag-input__box {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  padding: 4px 6px;
  border: 1px solid #d2d6de;
  border-radius: 2px;
  background: #fff;
  min-height: 34px;
  align-items: center;
}
.fa-tag-input__chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.fa-tag-input__field {
  border: none;
  outline: none;
  flex: 1;
  min-width: 120px;
  padding: 2px;
}
.fa-tag-input__suggest {
  margin-top: 4px;
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}
</style>
