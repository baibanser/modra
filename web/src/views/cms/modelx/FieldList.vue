<script setup lang="ts">
import { computed, ref } from 'vue'
import FaTable, { type FaColumn } from '@/components/FaTable/index.vue'
import FaDialog from '@/components/FaDialog/index.vue'
import FaConfirm from '@/components/FaConfirm/index.vue'
import FieldForm from './FieldForm.vue'
import cmsApi, { type CmsField } from '@/api/cms'
import { useAuthStore } from '@/stores/auth'
import { toast } from '@/utils/toast'

const props = defineProps<{
  modelValue: boolean
  source: string
  sourceId: number
  title?: string
}>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void }>()

const auth = useAuthStore()
const tableRef = ref<InstanceType<typeof FaTable> | null>(null)
const formVisible = ref(false)
const editingId = ref<number | null>(null)
const confirmVisible = ref(false)
const confirmMessage = ref('')
const pendingIds = ref<number[]>([])
const busy = ref(false)

const canAdd = computed(() => auth.hasAuth('cms/fields/add'))
const canEdit = computed(() => auth.hasAuth('cms/fields/edit'))
const canDel = computed(() => auth.hasAuth('cms/fields/del'))
const canDuplicate = computed(() => auth.hasAuth('cms/fields/duplicate'))

const columns: FaColumn[] = [
  { field: 'id', title: 'ID', width: 70 },
  { field: 'name', title: '字段名', width: 140 },
  { field: 'title', title: '标题', width: 160 },
  { field: 'type', title: '类型', width: 110 },
  { field: 'rule', title: '校验', width: 100 },
  { field: 'ispublic', title: '前台公开', width: 90 },
  { field: 'weigh', title: '权重', width: 70 },
  { field: 'status', title: '状态', width: 80 },
  { field: 'operate', title: '操作', slot: 'operate', width: 220 }
]

const extraParams = computed(() => ({ source: props.source, source_id: props.sourceId }))
const tableKey = computed(() => `${props.source}-${props.sourceId}`)
const dialogTitle = computed(() => props.title || '字段管理')

function openAdd() {
  editingId.value = null
  formVisible.value = true
}
function openEdit(row: CmsField) {
  editingId.value = row.id
  formVisible.value = true
}
async function onSaved() {
  tableRef.value?.refresh()
}
async function duplicate(row: CmsField) {
  try {
    await cmsApi.duplicateField(row.id)
    toast.success('复制成功')
    tableRef.value?.refresh()
  } catch {
    /* handled */
  }
}
function askDelete(ids: number[], name: string) {
  pendingIds.value = ids
  confirmMessage.value = `确定要删除字段「${name}」吗？物理列也会被删除，且不可恢复。`
  confirmVisible.value = true
}
async function doDelete() {
  busy.value = true
  try {
    await cmsApi.deleteFields(pendingIds.value)
    toast.success('删除成功')
    confirmVisible.value = false
    tableRef.value?.refresh()
  } catch {
    /* handled */
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <FaDialog :model-value="modelValue" :title="dialogTitle" :width="1100" @update:model-value="emit('update:modelValue', $event)">
    <div class="modra-page modra-cms-field-list">
      <FaTable
        :key="tableKey"
        ref="tableRef"
        url="/cms/fields/index"
        :columns="columns"
        :extra-params="extraParams"
        :pagination="false"
        :show-checkbox="false"
        quick-search
        default-sort="weigh"
        default-order="desc"
      >
        <template #toolbar>
          <button type="button" class="btn btn-primary btn-refresh" title="刷新" @click="tableRef?.refresh()">
            <i class="fa fa-refresh" />
          </button>
          <button v-if="canAdd" type="button" class="btn btn-success btn-add" @click="openAdd">
            <i class="fa fa-plus" /> 添加字段
          </button>
        </template>
        <template #operate="{ row }">
          <button v-if="canEdit" type="button" class="btn btn-xs btn-success" title="编辑" @click="openEdit(row as CmsField)">
            <i class="fa fa-pencil" />
          </button>
          <button v-if="canDuplicate" type="button" class="btn btn-xs btn-info" title="复制" @click="duplicate(row as CmsField)">
            <i class="fa fa-copy" />
          </button>
          <button v-if="canDel" type="button" class="btn btn-xs btn-danger" title="删除" @click="askDelete([row.id], row.title || row.name)">
            <i class="fa fa-trash" />
          </button>
        </template>
      </FaTable>
    </div>
    <FieldForm v-model="formVisible" :source="source" :source-id="sourceId" :field-id="editingId" @saved="onSaved" />
    <FaConfirm v-model="confirmVisible" :message="confirmMessage" :loading="busy" @confirm="doDelete" />
  </FaDialog>
</template>
