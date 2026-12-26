<script setup lang="ts">
import { computed, ref } from 'vue'
import request from '@/api/request'
import { useAuthStore } from '@/stores/auth'
import { assetUrl } from '@/utils/format'
import { toast } from '@/utils/toast'

const auth = useAuthStore()

const props = withDefaults(
  defineProps<{
    modelValue?: string | string[]
    multiple?: boolean
    accept?: string
    chunked?: boolean
    maxSize?: number
  }>(),
  { modelValue: '', multiple: false, accept: '', chunked: false, maxSize: 0 }
)
const emit = defineEmits<{ (e: 'update:modelValue', v: string | string[]): void }>()

const inputRef = ref<HTMLInputElement | null>(null)
const uploading = ref(false)
const progress = ref('')

const urls = computed<string[]>(() => {
  if (Array.isArray(props.modelValue)) return props.modelValue.filter(Boolean)
  return (props.modelValue || '').split(',').map((s) => s.trim()).filter(Boolean)
})

const maxSize = computed(() => (props.maxSize > 0 ? props.maxSize : auth.upload.maxsize))
const acceptAttr = computed(() => {
  if (props.accept) return props.accept
  return auth.upload.mimetype
    .split(',')
    .map((s) => s.trim().replace(/^\./, ''))
    .filter(Boolean)
    .map((ext) => '.' + ext)
    .join(',')
})

function isImage(url: string): boolean {
  return /\.(png|jpe?g|gif|webp|bmp)(\?.*)?$/i.test(url)
}

function emitUrls(list: string[]) {
  emit('update:modelValue', props.multiple ? list : list[0] || '')
}

function pick() {
  inputRef.value?.click()
}

async function uploadSingle(file: File): Promise<string> {
  const fd = new FormData()
  fd.append('file', file)
  const res = await request.post('/ajax/upload', fd)
  const data = res.data as { url?: string }
  return data?.url || ''
}

async function cleanChunks(chunkid: string): Promise<void> {
  const fd = new FormData()
  fd.append('chunkid', chunkid)
  fd.append('action', 'clean')
  try {
    await request.post('/ajax/upload', fd)
  } catch {
    /* 清理失败不覆盖原始上传错误，服务端仍有 24h 惰性清理兜底 */
  }
}

async function uploadChunked(file: File): Promise<string> {
  const chunkSize = auth.upload.chunksize > 0 ? auth.upload.chunksize : 2 * 1024 * 1024
  const total = Math.max(1, Math.ceil(file.size / chunkSize))
  const chunkid = 'c' + Date.now().toString(36) + Math.random().toString(36).slice(2, 12)
  try {
    for (let i = 0; i < total; i++) {
      const blob = file.slice(i * chunkSize, Math.min(file.size, (i + 1) * chunkSize))
      const fd = new FormData()
      fd.append('chunkid', chunkid)
      fd.append('chunkindex', String(i))
      fd.append('chunkcount', String(total))
      fd.append('filename', file.name)
      fd.append('action', '')
      fd.append('file', blob, file.name)
      progress.value = `上传中 ${i + 1}/${total}`
      await request.post('/ajax/upload', fd)
    }
    const merge = new FormData()
    merge.append('chunkid', chunkid)
    merge.append('chunkindex', String(total - 1))
    merge.append('chunkcount', String(total))
    merge.append('filename', file.name)
    merge.append('action', 'merge')
    merge.append('file', new Blob([]), file.name)
    progress.value = '合并分片中...'
    const res = await request.post('/ajax/upload', merge)
    return (res.data as { url?: string })?.url || ''
  } catch (err) {
    await cleanChunks(chunkid)
    throw err
  }
}

async function onFiles(e: Event) {
  const input = e.target as HTMLInputElement
  const files = Array.from(input.files || [])
  input.value = ''
  if (files.length === 0) return
  uploading.value = true
  try {
    const added: string[] = []
    for (const file of files) {
      if (maxSize.value > 0 && file.size > maxSize.value) {
        toast.error(`${file.name} 超出大小限制`)
        continue
      }
      // 显式 chunked 时始终分片；否则按服务端 chunking + chunksize 阈值决定是否分片。
      const chunked = props.chunked ||
        (auth.upload.chunking && auth.upload.chunksize > 0 && file.size > auth.upload.chunksize)
      progress.value = `上传中：${file.name}`
      try {
        const url = chunked ? await uploadChunked(file) : await uploadSingle(file)
        if (url) added.push(url)
      } catch {
        /* 失败信息已由请求层提示 */
      }
    }
    if (added.length) {
      if (props.multiple) {
        emitUrls(Array.from(new Set([...urls.value, ...added])))
      } else {
        emitUrls([added[added.length - 1]])
      }
    }
  } finally {
    uploading.value = false
    progress.value = ''
  }
}

function removeAt(index: number) {
  const next = urls.value.slice()
  next.splice(index, 1)
  emitUrls(next)
}
</script>

<template>
  <div class="modra-upload">
    <input ref="inputRef" type="file" class="modra-upload__input" :accept="acceptAttr" :multiple="multiple" @change="onFiles">
    <ul v-if="urls.length" class="modra-upload__list">
      <li v-for="(url, idx) in urls" :key="url + idx" class="modra-upload__item">
        <a :href="assetUrl(url)" target="_blank" rel="noopener">
          <img v-if="isImage(url)" :src="assetUrl(url)" class="modra-upload__thumb" alt="">
          <span v-else class="modra-upload__file"><i class="fa fa-file-o" /> {{ url.split('/').pop() }}</span>
        </a>
        <button type="button" class="btn btn-xs btn-danger modra-upload__remove" title="移除" @click="removeAt(idx)">
          <i class="fa fa-times" />
        </button>
      </li>
    </ul>
    <button type="button" class="btn btn-default btn-sm" :disabled="uploading" @click="pick">
      <i class="fa" :class="uploading ? 'fa-spinner fa-spin' : 'fa-upload'" />
      {{ uploading ? progress || '上传中...' : (urls.length && !multiple ? '重新上传' : '上传') }}
    </button>
  </div>
</template>
