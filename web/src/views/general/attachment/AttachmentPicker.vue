<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import FaDialog from '@/components/FaDialog/index.vue'
import FaPagination from '@/components/FaPagination/index.vue'
import { generalApi, type AttachmentRow } from '@/api/general'
import { assetUrl, formatDateTime } from '@/utils/format'
import { formatBytes } from '@/utils/formatters'

const props = withDefaults(defineProps<{ modelValue: boolean; multiple?: boolean; category?: string }>(), {
  multiple: false,
  category: ''
})
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void; (e: 'select', urls: string[]): void }>()

const rows = ref<AttachmentRow[]>([])
const total = ref(0)
const offset = ref(0)
const limit = ref(10)
const keyword = ref('')
const loading = ref(false)
const selected = reactive(new Map<number, AttachmentRow>())

function isImage(row: AttachmentRow): boolean {
  return (row.mimetype || '').startsWith('image/')
}

async function load() {
  loading.value = true
  try {
    const params: Record<string, unknown> = { offset: offset.value, limit: limit.value, sort: 'id', order: 'desc' }
    if (keyword.value.trim()) params.search = keyword.value.trim()
    if (props.category) {
      params.filter = JSON.stringify({ category: props.category })
      params.op = JSON.stringify({ category: '=' })
    }
    const res = await generalApi.selectAttachments(params)
    rows.value = res.rows || []
    total.value = res.total || 0
    selected.clear()
  } catch {
    rows.value = []
    total.value = 0
  } finally {
    loading.value = false
  }
}

watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
    offset.value = 0
    keyword.value = ''
    void load()
  }
)

function toggle(row: AttachmentRow) {
  if (props.multiple) {
    if (selected.has(row.id)) selected.delete(row.id)
    else selected.set(row.id, row)
  } else {
    selected.clear()
    selected.set(row.id, row)
  }
}

function confirm() {
  const urls = Array.from(selected.values()).map((r) => r.url).filter(Boolean)
  if (urls.length === 0) return
  emit('select', urls)
  emit('update:modelValue', false)
}

function search() {
  offset.value = 0
  void load()
}
function changeLimit(v: number) {
  limit.value = v
  offset.value = 0
  void load()
}
function changeOffset(v: number) {
  offset.value = v
  void load()
}
</script>

<template>
  <FaDialog :model-value="modelValue" title="选择附件" :width="900" @update:model-value="emit('update:modelValue', $event)">
    <div class="form-inline modra-commonsearch">
      <div class="form-group">
        <label>关键词</label>
        <input v-model="keyword" type="text" class="form-control input-sm" placeholder="文件名" @keyup.enter="search">
      </div>
      <button type="button" class="btn btn-primary btn-sm" @click="search"><i class="fa fa-search" /> 搜索</button>
      <button type="button" class="btn btn-default btn-sm" @click="keyword = ''; search()"><i class="fa fa-refresh" /> 重置</button>
    </div>
    <table class="table table-striped table-bordered table-hover">
      <thead>
        <tr><th width="36">&nbsp;</th><th width="70">预览</th><th>文件名</th><th width="90">大小</th><th width="170">上传时间</th></tr>
      </thead>
      <tbody>
        <tr v-if="!loading && rows.length === 0"><td colspan="5" class="text-center text-muted">没有找到匹配的记录</td></tr>
        <tr v-for="row in rows" :key="row.id" :class="{ 'modra-table__row-selected': selected.has(row.id) }" style="cursor: pointer" @click="toggle(row)">
          <td class="text-center"><input type="checkbox" :checked="selected.has(row.id)" @click.stop="toggle(row)"></td>
          <td>
            <img v-if="isImage(row)" :src="assetUrl(row.url)" class="modra-admin-thumb" alt="">
            <i v-else class="fa fa-file-o fa-2x text-muted" />
          </td>
          <td>{{ row.filename }}</td>
          <td>{{ formatBytes(row.filesize) }}</td>
          <td>{{ formatDateTime(row.createtime) }}</td>
        </tr>
      </tbody>
    </table>
    <FaPagination :total="total" :limit="limit" :offset="offset" @update:limit="changeLimit" @update:offset="changeOffset" />
    <template #footer>
      <button type="button" class="btn btn-primary btn-embossed" :disabled="selected.size === 0" @click="confirm">
        确定选择（{{ selected.size }}）
      </button>
      <button type="button" class="btn btn-default btn-embossed" @click="emit('update:modelValue', false)">取消</button>
    </template>
  </FaDialog>
</template>
