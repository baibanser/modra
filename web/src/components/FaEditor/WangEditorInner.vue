<script setup lang="ts">
import '@wangeditor/editor/dist/css/style.css'
import { Editor, Toolbar } from '@wangeditor/editor-for-vue'
import { onBeforeUnmount, ref, shallowRef, watch } from 'vue'

const props = defineProps<{ modelValue?: string }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: string): void }>()

// eslint-disable-next-line @typescript-eslint/no-explicit-any
const editorRef = shallowRef<any>(null)
const valueHtml = ref(props.modelValue || '')
let lastEmitted = ''

watch(
  () => props.modelValue,
  (v) => {
    if (v !== lastEmitted && v !== valueHtml.value) valueHtml.value = v || ''
  }
)

// eslint-disable-next-line @typescript-eslint/no-explicit-any
function onCreated(editor: any) {
  editorRef.value = editor
}
// eslint-disable-next-line @typescript-eslint/no-explicit-any
function onChange(editor: any) {
  const html = editor.getHtml()
  lastEmitted = html
  emit('update:modelValue', html)
}
onBeforeUnmount(() => {
  const editor = editorRef.value
  if (editor) editor.destroy()
})
</script>

<template>
  <div class="modra-editor">
    <Toolbar :editor="editorRef" :default-config="{}" mode="default" class="modra-editor__toolbar" />
    <Editor
      v-model="valueHtml"
      :default-config="{ placeholder: '请输入内容...' }"
      mode="default"
      class="modra-editor__body"
      @on-created="onCreated"
      @on-change="onChange"
    />
  </div>
</template>
