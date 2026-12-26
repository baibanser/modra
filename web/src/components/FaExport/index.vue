<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { exportRows, type ExportColumn, type ExportFormat } from '@/utils/export'

const props = withDefaults(
  defineProps<{
    rows: Record<string, any>[]
    columns: ExportColumn[]
    filename?: string
  }>(),
  { filename: 'export' }
)
const open = ref(false)
const busy = ref(false)
const root = ref<HTMLElement | null>(null)

const formats: { key: ExportFormat; label: string }[] = [
  { key: 'xlsx', label: 'Excel (xlsx)' },
  { key: 'csv', label: 'CSV' },
  { key: 'json', label: 'JSON' },
  { key: 'xml', label: 'XML' },
  { key: 'txt', label: 'TXT' },
  { key: 'doc', label: 'Word (doc)' }
]

async function doExport(fmt: ExportFormat) {
  open.value = false
  busy.value = true
  try {
    await exportRows(fmt, props.rows, props.columns, props.filename)
  } finally {
    busy.value = false
  }
}

function onDoc(e: MouseEvent) {
  if (open.value && root.value && !root.value.contains(e.target as Node)) open.value = false
}
onMounted(() => document.addEventListener('click', onDoc))
onBeforeUnmount(() => document.removeEventListener('click', onDoc))
</script>

<template>
  <div ref="root" class="export btn-group modra-export" :class="{ open }">
    <button type="button" class="btn btn-default dropdown-toggle" :disabled="busy" title="导出数据" aria-label="export type" @click="open = !open">
      <i class="glyphicon" :class="busy ? 'glyphicon-refresh' : 'glyphicon-export icon-share'" /> <span class="caret" />
    </button>
    <ul class="dropdown-menu dropdown-menu-right" role="menu">
      <li v-for="f in formats" :key="f.key" role="menuitem">
        <a href="#" @click.prevent="doExport(f.key)">{{ f.label }}</a>
      </li>
    </ul>
  </div>
</template>
