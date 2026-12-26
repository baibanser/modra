<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import DOMPurify from 'dompurify'
import FaUpload from '@/components/FaUpload/index.vue'
import FaRegion from '@/components/FaRegion/index.vue'
import FaSelectPage from '@/components/FaSelectPage/index.vue'
import FaDateRange from '@/components/FaDateRange/index.vue'
import FaEditor from '@/components/FaEditor/index.vue'
import FaSwitch from '@/components/FaSwitch/index.vue'
import AttachmentPicker from '@/views/general/attachment/AttachmentPicker.vue'
import type { ConfigItem } from '@/api/general'

const props = defineProps<{ item: ConfigItem; modelValue: string }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: string): void }>()

const type = computed(() => props.item.type || 'string')
const value = computed({
  get: () => props.modelValue ?? '',
  set: (v: string) => emit('update:modelValue', v)
})

const options = computed<{ value: string; label: string }[]>(() => {
  const raw = (props.item.content || '').trim()
  if (!raw) return []
  try {
    const j = JSON.parse(raw) as unknown
    if (Array.isArray(j)) return j.map((v, i) => ({ value: String(i), label: String(v) }))
    if (j && typeof j === 'object') {
      return Object.entries(j as Record<string, unknown>).map(([k, v]) => ({ value: k, label: String(v) }))
    }
  } catch {
    /* 历史值无法解析时返回空选项 */
  }
  return []
})

// select / selects / checkbox / radio 用逗号分隔的键集合
const multiValues = computed<string[]>(() => (value.value || '').split(',').filter((s) => s !== ''))
function isMultiSelected(key: string): boolean {
  return multiValues.value.includes(key)
}
function toggleMulti(key: string, checked: boolean) {
  const set = new Set(multiValues.value)
  if (checked) set.add(key)
  else set.delete(key)
  value.value = Array.from(set).join(',')
}

// array 类型：JSON 对象文本 <-> 键值对行
const arrayRows = ref<{ key: string; val: string }[]>([])
let syncingArray = false
function parseArray(raw: string): { key: string; val: string }[] {
  try {
    const obj = JSON.parse(raw || '{}') as Record<string, unknown>
    if (obj && typeof obj === 'object' && !Array.isArray(obj)) {
      return Object.entries(obj).map(([key, val]) => ({ key, val: typeof val === 'string' ? val : JSON.stringify(val) }))
    }
  } catch {
    /* ignore */
  }
  return []
}
watch(
  () => props.modelValue,
  (v) => {
    if (type.value !== 'array' || syncingArray) return
    arrayRows.value = parseArray(v)
  },
  { immediate: true }
)
function addArrayRow() {
  arrayRows.value.push({ key: '', val: '' })
  syncArray()
}
function removeArrayRow(idx: number) {
  arrayRows.value.splice(idx, 1)
  syncArray()
}
function syncArray() {
  const obj: Record<string, string> = {}
  for (const r of arrayRows.value) {
    if (r.key.trim() !== '') obj[r.key.trim()] = r.val
  }
  syncingArray = true
  emit('update:modelValue', JSON.stringify(obj))
  window.setTimeout(() => {
    syncingArray = false
  }, 0)
}

// switch
const switchOn = computed(() => value.value === '1' || value.value === 'true')
function setSwitch(v: boolean) {
  value.value = v ? '1' : '0'
}

// 附件选择
const pickerVisible = ref(false)
const pickerMultiple = computed(() => type.value === 'images' || type.value === 'files')
function openPicker() {
  pickerVisible.value = true
}
function onPicked(urls: string[]) {
  if (!urls.length) return
  if (pickerMultiple.value) {
    const cur = (value.value || '').split(',').filter(Boolean)
    value.value = Array.from(new Set([...cur, ...urls])).join(',')
  } else {
    value.value = urls[urls.length - 1]
  }
}

const isUploadType = computed(() => ['image', 'images', 'file', 'files'].includes(type.value))
const acceptAttr = computed(() => (type.value === 'image' || type.value === 'images' ? 'image/*' : ''))

const sanitizedCustom = computed(() => (type.value === 'custom' ? DOMPurify.sanitize(props.item.extend || '') : ''))
</script>

<template>
  <div class="modra-config-control">
    <!-- 文本类 -->
    <input v-if="type === 'string'" v-model="value" type="text" class="form-control">
    <input v-else-if="type === 'password'" v-model="value" type="password" class="form-control" autocomplete="new-password">
    <input v-else-if="type === 'number'" v-model="value" type="number" class="form-control">
    <input v-else-if="type === 'date'" v-model="value" type="date" class="form-control">
    <input v-else-if="type === 'time'" v-model="value" type="time" step="1" class="form-control">
    <input v-else-if="type === 'datetime'" v-model="value" type="datetime-local" step="1" class="form-control">
    <textarea v-else-if="type === 'text'" v-model="value" class="form-control" rows="3" />
    <FaEditor v-else-if="type === 'editor'" v-model="value" />
    <FaDateRange v-else-if="type === 'datetimerange'" v-model="value" />

    <!-- 单/多选类 -->
    <select v-else-if="type === 'select'" v-model="value" class="form-control">
      <option v-for="o in options" :key="o.value" :value="o.value">{{ o.label }}</option>
    </select>
    <select v-else-if="type === 'selects'" class="form-control" multiple size="4" @change="value = Array.from(($event.target as HTMLSelectElement).selectedOptions).map((o) => o.value).join(',')">
      <option v-for="o in options" :key="o.value" :value="o.value" :selected="isMultiSelected(o.value)">{{ o.label }}</option>
    </select>
    <div v-else-if="type === 'checkbox'" class="checkbox">
      <label v-for="o in options" :key="o.value" class="checkbox-inline">
        <input type="checkbox" :checked="isMultiSelected(o.value)" @change="toggleMulti(o.value, ($event.target as HTMLInputElement).checked)"> {{ o.label }}
      </label>
    </div>
    <div v-else-if="type === 'radio'" class="radio">
      <label v-for="o in options" :key="o.value" class="radio-inline">
        <input type="radio" :checked="value === o.value" @change="value = o.value"> {{ o.label }}
      </label>
    </div>
    <FaSwitch v-else-if="type === 'switch'" :model-value="switchOn" @update:model-value="setSwitch" />
    <div v-else-if="type === 'bool'" class="radio">
      <label class="radio-inline"><input type="radio" :checked="value === '1'" @change="value = '1'"> 是</label>
      <label class="radio-inline"><input type="radio" :checked="value !== '1'" @change="value = '0'"> 否</label>
    </div>

    <!-- 文件/图片 -->
    <div v-else-if="isUploadType">
      <div class="form-inline">
        <input v-model="value" type="text" class="form-control" style="min-width: 280px">
        <button type="button" class="btn btn-primary btn-sm" @click="openPicker"><i class="fa fa-list" /> 选择附件</button>
      </div>
      <div class="modra-config-upload">
        <FaUpload v-model="value" :multiple="pickerMultiple" :accept="acceptAttr" />
      </div>
    </div>

    <!-- 地区 -->
    <FaRegion v-else-if="type === 'city'" v-model="value" />

    <!-- 远程搜索 -->
    <FaSelectPage
      v-else-if="type === 'selectpage' || type === 'selectpages'"
      v-model="value"
      url="/general/config/selectpage"
      :params="{ id: item.id }"
      :multiple="type === 'selectpages'"
    />

    <!-- 键值对 -->
    <div v-else-if="type === 'array'">
      <div v-for="(r, idx) in arrayRows" :key="idx" class="modra-config-array__row">
        <input v-model="r.key" type="text" class="form-control input-sm" placeholder="键" @input="syncArray">
        <input v-model="r.val" type="text" class="form-control input-sm" placeholder="值" @input="syncArray">
        <button type="button" class="btn btn-xs btn-danger" title="删除" @click="removeArrayRow(idx)"><i class="fa fa-times" /></button>
      </div>
      <button type="button" class="btn btn-xs btn-success" @click="addArrayRow"><i class="fa fa-plus" /> 添加键值</button>
      <span v-if="value && arrayRows.length === 0" class="help-block">历史值无法解析为键值对象，保存将被覆盖为空对象。</span>
    </div>

    <!-- 自定义（extend 为受信 HTML，经 DOMPurify 清洗） -->
    <div v-else-if="type === 'custom'">
      <!-- eslint-disable-next-line vue/no-v-html -->
      <div class="modra-config-custom" v-html="sanitizedCustom" />
      <input v-model="value" type="hidden">
    </div>

    <!-- 兜底 -->
    <input v-else v-model="value" type="text" class="form-control">

    <AttachmentPicker v-model="pickerVisible" :multiple="pickerMultiple" @select="onPicked" />
  </div>
</template>
