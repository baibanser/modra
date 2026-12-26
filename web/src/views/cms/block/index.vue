<script setup lang="ts">
import { computed, ref } from 'vue'
import FaTable, { type FaColumn } from '@/components/FaTable/index.vue'
import FaConfirm from '@/components/FaConfirm/index.vue'
import BlockForm from './BlockForm.vue'
import cmsApi, { type CmsBlock } from '@/api/cms'
import { useAuthStore } from '@/stores/auth'
import { toast } from '@/utils/toast'

const auth = useAuthStore()
const tableRef = ref<InstanceType<typeof FaTable> | null>(null)
const selected = ref<CmsBlock[]>([])
const formVisible = ref(false)
const editingId = ref<number | null>(null)

const confirmVisible = ref(false)
const confirmMessage = ref('')
const pendingIds = ref<number[]>([])
const busy = ref(false)

const canAdd = computed(() => auth.hasAuth('cms/block/add'))
const canEdit = computed(() => auth.hasAuth('cms/block/edit'))
const canDel = computed(() => auth.hasAuth('cms/block/del'))

const columns: FaColumn[] = [
  { field: 'id', title: 'ID', width: 70 },
  { field: 'type', title: '类型', width: 120 },
  { field: 'name', title: '区块标识', width: 170 },
  { field: 'title', title: '标题', width: 180 },
  { field: 'weigh', title: '权重', width: 70 },
  { field: 'begintime', title: '开始时间', width: 150 },
  { field: 'endtime', title: '结束时间', width: 150 },
  { field: 'status', title: '状态', slot: 'status', width: 90 },
  { field: 'operate', title: '操作', slot: 'operate', width: 150 }
]

function openAdd() {
  editingId.value = null
  formVisible.value = true
}
function openEdit(row: CmsBlock) {
  editingId.value = row.id
  formVisible.value = true
}
function onSaved() {
  tableRef.value?.refresh()
}
function askDelete(rows: CmsBlock[]) {
  if (rows.length === 0) return
  pendingIds.value = rows.map((r) => r.id)
  confirmMessage.value = `确定要删除区块「${rows.map((r) => r.title || r.name).join('、')}」吗？删除后不可恢复。`
  confirmVisible.value = true
}
async function doDelete() {
  busy.value = true
  try {
    await cmsApi.deleteBlocks(pendingIds.value)
    toast.success('删除成功')
    confirmVisible.value = false
    tableRef.value?.refresh()
  } catch {
    /* handled */
  } finally {
    busy.value = false
  }
}
async function batchStatus(status: 'normal' | 'hidden') {
  if (selected.value.length === 0) return
  try {
    await cmsApi.multiBlocks(selected.value.map((r) => r.id), `status=${status}`)
    toast.success('更新成功')
    tableRef.value?.refresh()
  } catch {
    /* handled */
  }
}
</script>

<template>
  <div class="modra-page">
    <div class="panel panel-default panel-intro">
      <div class="panel-heading">
        <div class="panel-lead"><em>区块管理</em>管理站点区块内容与投放时间窗</div>
      </div>
      <div class="panel-body">
        <div class="widget-body no-padding">
          <FaTable
            ref="tableRef"
            url="/cms/block/index"
            :columns="columns"
            quick-search
            default-sort="weigh"
            default-order="desc"
            @selection-change="selected = $event as CmsBlock[]"
          >
            <template #toolbar>
              <button type="button" class="btn btn-primary btn-refresh" @click="tableRef?.refresh()"><i class="fa fa-refresh" /></button>
              <button v-if="canAdd" type="button" class="btn btn-success" @click="openAdd"><i class="fa fa-plus" /> 添加区块</button>
              <button v-if="canEdit" type="button" class="btn btn-default" :disabled="selected.length === 0" @click="batchStatus('normal')">设为正常</button>
              <button v-if="canEdit" type="button" class="btn btn-default" :disabled="selected.length === 0" @click="batchStatus('hidden')">设为隐藏</button>
              <button v-if="canDel" type="button" class="btn btn-danger" :disabled="selected.length === 0" @click="askDelete(selected)"><i class="fa fa-trash" /> 删除</button>
            </template>
            <template #status="{ row }">
              <span :class="row.status === 'normal' ? 'text-success' : 'text-muted'">{{ row.status === 'normal' ? '正常' : '隐藏' }}</span>
            </template>
            <template #operate="{ row }">
              <button v-if="canEdit" type="button" class="btn btn-xs btn-success" title="编辑" @click="openEdit(row as CmsBlock)"><i class="fa fa-pencil" /></button>
              <button v-if="canDel" type="button" class="btn btn-xs btn-danger" title="删除" @click="askDelete([row as CmsBlock])"><i class="fa fa-trash" /></button>
            </template>
          </FaTable>
        </div>
      </div>
    </div>
    <BlockForm v-model="formVisible" :block-id="editingId" @saved="onSaved" />
    <FaConfirm v-model="confirmVisible" :message="confirmMessage" :loading="busy" @confirm="doDelete" />
  </div>
</template>
