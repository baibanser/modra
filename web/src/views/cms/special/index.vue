<script setup lang="ts">
import { computed, ref } from 'vue'
import FaTable, { type FaColumn } from '@/components/FaTable/index.vue'
import FaConfirm from '@/components/FaConfirm/index.vue'
import SpecialForm from './SpecialForm.vue'
import cmsApi, { type CmsSpecial } from '@/api/cms'
import { useAuthStore } from '@/stores/auth'
import { toast } from '@/utils/toast'

const auth = useAuthStore()
const tableRef = ref<InstanceType<typeof FaTable> | null>(null)
const selected = ref<CmsSpecial[]>([])
const recycle = ref(false)
const formVisible = ref(false)
const editingId = ref<number | null>(null)

const confirmVisible = ref(false)
const confirmMessage = ref('')
const confirmAction = ref<'del' | 'restore' | 'destroy'>('del')
const pendingIds = ref<number[]>([])
const busy = ref(false)

const canAdd = computed(() => auth.hasAuth('cms/special/add'))
const canEdit = computed(() => auth.hasAuth('cms/special/edit'))
const canDel = computed(() => auth.hasAuth('cms/special/del'))
const canRecycle = computed(() => auth.hasAuth('cms/special/recyclebin'))
const canRestore = computed(() => auth.hasAuth('cms/special/restore'))
const canDestroy = computed(() => auth.hasAuth('cms/special/destroy'))

const columns: FaColumn[] = [
  { field: 'id', title: 'ID', width: 70 },
  { field: 'title', title: '专题标题', width: 220 },
  { field: 'diyname', title: '自定义名称', width: 150 },
  { field: 'label', title: '标签文字', width: 110 },
  { field: 'views', title: '浏览', width: 80 },
  { field: 'status', title: '状态', slot: 'status', width: 90 },
  { field: 'createtime', title: '创建时间', width: 170 },
  { field: 'operate', title: '操作', slot: 'operate', width: 150 }
]

function openAdd() {
  editingId.value = null
  formVisible.value = true
}
function openEdit(row: CmsSpecial) {
  editingId.value = row.id
  formVisible.value = true
}
function onSaved() {
  tableRef.value?.refresh()
}
function askAction(action: 'del' | 'restore' | 'destroy', rows: CmsSpecial[]) {
  if (rows.length === 0) return
  pendingIds.value = rows.map((r) => r.id)
  confirmAction.value = action
  const label = action === 'del' ? '删除' : action === 'restore' ? '还原' : '真实删除'
  confirmMessage.value = `确定要${label}选中的 ${rows.length} 个专题吗？${action === 'destroy' ? '真实删除会同时清理内容上的专题关联且不可恢复。' : ''}`
  confirmVisible.value = true
}
async function doConfirm() {
  busy.value = true
  try {
    if (confirmAction.value === 'del') await cmsApi.deleteSpecials(pendingIds.value)
    else if (confirmAction.value === 'restore') await cmsApi.restoreSpecials(pendingIds.value)
    else await cmsApi.destroySpecials(pendingIds.value)
    toast.success('操作成功')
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
    await cmsApi.multiSpecials(selected.value.map((r) => r.id), `status=${status}`)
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
        <div class="panel-lead"><em>专题管理</em>专题关联标签，前台展示专题及关联内容</div>
      </div>
      <div class="panel-body">
        <div class="widget-body no-padding">
          <FaTable
            ref="tableRef"
            :key="recycle ? 'recycle' : 'normal'"
            :url="recycle ? '/cms/special/recyclebin' : '/cms/special/index'"
            :columns="columns"
            quick-search
            default-sort="id"
            default-order="desc"
            @selection-change="selected = $event as CmsSpecial[]"
          >
            <template #toolbar>
              <button type="button" class="btn btn-primary btn-refresh" @click="tableRef?.refresh()"><i class="fa fa-refresh" /></button>
              <button v-if="canAdd && !recycle" type="button" class="btn btn-success" @click="openAdd"><i class="fa fa-plus" /> 添加专题</button>
              <button v-if="canRecycle" type="button" class="btn btn-info" @click="recycle = !recycle">
                <i class="fa fa-trash-o" /> {{ recycle ? '返回列表' : '回收站' }}
              </button>
              <template v-if="!recycle">
                <button v-if="canEdit" type="button" class="btn btn-default" :disabled="selected.length === 0" @click="batchStatus('normal')">设为正常</button>
                <button v-if="canEdit" type="button" class="btn btn-default" :disabled="selected.length === 0" @click="batchStatus('hidden')">设为隐藏</button>
                <button v-if="canDel" type="button" class="btn btn-danger" :disabled="selected.length === 0" @click="askAction('del', selected)"><i class="fa fa-trash" /> 删除</button>
              </template>
              <template v-else>
                <button v-if="canRestore" type="button" class="btn btn-success" :disabled="selected.length === 0" @click="askAction('restore', selected)"><i class="fa fa-undo" /> 还原</button>
                <button v-if="canDestroy" type="button" class="btn btn-danger" :disabled="selected.length === 0" @click="askAction('destroy', selected)"><i class="fa fa-times" /> 真实删除</button>
              </template>
            </template>
            <template #status="{ row }">
              <span :class="row.status === 'normal' ? 'text-success' : 'text-muted'">{{ row.status === 'normal' ? '正常' : '隐藏' }}</span>
            </template>
            <template #operate="{ row }">
              <template v-if="!recycle">
                <button v-if="canEdit" type="button" class="btn btn-xs btn-success" title="编辑" @click="openEdit(row as CmsSpecial)"><i class="fa fa-pencil" /></button>
                <button v-if="canDel" type="button" class="btn btn-xs btn-danger" title="删除" @click="askAction('del', [row as CmsSpecial])"><i class="fa fa-trash" /></button>
              </template>
              <template v-else>
                <button v-if="canRestore" type="button" class="btn btn-xs btn-success" title="还原" @click="askAction('restore', [row as CmsSpecial])"><i class="fa fa-undo" /></button>
                <button v-if="canDestroy" type="button" class="btn btn-xs btn-danger" title="真实删除" @click="askAction('destroy', [row as CmsSpecial])"><i class="fa fa-times" /></button>
              </template>
            </template>
          </FaTable>
        </div>
      </div>
    </div>
    <SpecialForm v-model="formVisible" :special-id="editingId" @saved="onSaved" />
    <FaConfirm v-model="confirmVisible" :message="confirmMessage" :loading="busy" @confirm="doConfirm" />
  </div>
</template>
