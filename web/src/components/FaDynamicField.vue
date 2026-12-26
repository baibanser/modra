<script setup lang="ts">
import { computed } from 'vue'
import FaUpload from '@/components/FaUpload/index.vue'
import FaEditor from '@/components/FaEditor/index.vue'
import type { CmsField } from '@/api/cms'

const props = defineProps<{ field: CmsField; modelValue: unknown }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: unknown): void }>()

const options = computed(() => props.field.options || [])
const required = computed(() => String(props.field.rule || '').split(',').map((s) => s.trim()).includes('required'))

const textValue = computed({
  get: () => (props.modelValue === null || props.modelValue === undefined ? '' : String(props.modelValue)),
  set: (v: string) => emit('update:modelValue', v)
})

const dateText = computed({
  get: () => {
    const v = textValue.value
    return v ? v.slice(0, 10) : ''
  },
  set: (v: string) => emit('update:modelValue', v)
})

const dateTimeText = computed({
  get: () => {
    const v = textValue.value
    if (!v) return ''
    const m = v.match(/^(\d{4}-\d{2}-\d{2})[ T](\d{2}:\d{2})(?::(\d{2}))?/)
    return m ? `${m[1]}T${m[2]}${m[3] ? ':' + m[3] : ''}` : v
  },
  set: (v: string) => emit('update:modelValue', v)
})

const timeText = computed({
  get: () => {
    const v = textValue.value
    if (!v) return ''
    return v.slice(0, 5)
  },
  set: (v: string) => emit('update:modelValue', v)
})

const multiValues = computed(() => textValue.value.split(',').map((s) => s.trim()).filter(Boolean))
function isChecked(val: string) {
  return multiValues.value.includes(val)
}
function toggleMulti(val: string, checked: boolean) {
  const list = new Set(multiValues.value)
  if (checked) list.add(val)
  else list.delete(val)
  emit('update:modelValue', Array.from(list).join(','))
}

const uploadValue = computed({
  get: () => textValue.value,
  set: (v: string | string[]) => emit('update:modelValue', Array.isArray(v) ? v.join(',') : v)
})
</script>

<template>
  <div class="form-group">
    <label class="control-label col-xs-12 col-sm-2">
      <span v-if="required" class="text-danger">*</span> {{ field.title }}
    </label>
    <div class="col-xs-12 col-sm-8">
      <FaEditor v-if="field.type === 'editor'" v-model="textValue" />
      <textarea v-else-if="field.type === 'text' || field.type === 'array'" v-model="textValue" class="form-control" rows="4" />
      <select v-else-if="field.type === 'select' || field.type === 'radio'" v-model="textValue" class="form-control">
        <option value="">请选择</option>
        <option v-for="opt in options" :key="opt.value" :value="opt.value">{{ opt.title }}</option>
      </select>
      <div v-else-if="field.type === 'selects' || field.type === 'checkbox'" class="checkbox-list">
        <label v-for="opt in options" :key="opt.value" class="checkbox-inline">
          <input type="checkbox" :checked="isChecked(opt.value)" @change="toggleMulti(opt.value, ($event.target as HTMLInputElement).checked)" />
          {{ opt.title }}
        </label>
      </div>
      <input v-else-if="field.type === 'number'" v-model.number="textValue" type="number" step="any" class="form-control" />
      <input v-else-if="field.type === 'date'" v-model="dateText" type="date" class="form-control" />
      <input v-else-if="field.type === 'datetime'" v-model="dateTimeText" type="datetime-local" step="1" class="form-control" />
      <input v-else-if="field.type === 'time'" v-model="timeText" type="time" class="form-control" />
      <FaUpload v-else-if="field.type === 'image'" v-model="uploadValue" accept="image/*" />
      <FaUpload v-else-if="field.type === 'images'" v-model="uploadValue" accept="image/*" multiple />
      <FaUpload v-else-if="field.type === 'file'" v-model="uploadValue" />
      <FaUpload v-else-if="field.type === 'files'" v-model="uploadValue" multiple />
      <input v-else v-model="textValue" type="text" class="form-control" />
      <div v-if="field.tip" class="help-block">{{ field.tip }}</div>
    </div>
  </div>
</template>
