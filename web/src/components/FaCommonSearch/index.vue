<script setup lang="ts">
import { reactive } from 'vue'
import FaDateRange from '@/components/FaDateRange/index.vue'

export interface SearchField {
  field: string
  title: string
  type?: 'text' | 'select' | 'daterange'
  op?: string
  options?: { label: string; value: string }[]
}

const props = defineProps<{ fields: SearchField[] }>()
const emit = defineEmits<{ (e: 'search', payload: { filter: Record<string, unknown>; op: Record<string, string> }): void }>()

const values = reactive<Record<string, string>>({})

function submit() {
  const filter: Record<string, unknown> = {}
  const op: Record<string, string> = {}
  for (const f of props.fields) {
    const v = (values[f.field] || '').trim()
    if (!v) continue
    filter[f.field] = v
    if (f.op) op[f.field] = f.op
    else if (f.type === 'select') op[f.field] = '='
    else if (f.type === 'daterange') op[f.field] = 'RANGE'
    else op[f.field] = 'LIKE %...%'
  }
  emit('search', { filter, op })
}

function reset() {
  for (const k of Object.keys(values)) delete values[k]
  emit('search', { filter: {}, op: {} })
}
</script>

<template>
  <div class="commonsearch-table modra-commonsearch">
    <form class="form-horizontal form-commonsearch" @submit.prevent="submit">
      <div class="row">
        <div v-for="f in fields" :key="f.field" class="form-group col-xs-12 col-sm-6 col-md-4 col-lg-3">
          <label :for="`cs-${f.field}`" class="control-label col-xs-4">{{ f.title }}</label>
          <div class="col-xs-8">
            <select v-if="f.type === 'select'" :id="`cs-${f.field}`" v-model="values[f.field]" class="form-control input-sm">
              <option value="">全部</option>
              <option v-for="o in f.options || []" :key="o.value" :value="o.value">{{ o.label }}</option>
            </select>
            <FaDateRange v-else-if="f.type === 'daterange'" v-model="values[f.field]" />
            <input v-else :id="`cs-${f.field}`" v-model="values[f.field]" type="text" class="form-control input-sm" :placeholder="f.title">
          </div>
        </div>
      </div>
      <div class="modra-commonsearch__actions">
        <button type="submit" class="btn btn-primary btn-sm"><i class="fa fa-search" /> 搜索</button>
        <button type="button" class="btn btn-default btn-sm" @click="reset"><i class="fa fa-rotate-left" /> 重置</button>
      </div>
    </form>
  </div>
</template>
