<script setup lang="ts">
import { computed, ref } from 'vue'
import FaTable, { type FaColumn } from '@/components/FaTable/index.vue'
import FaConfirm from '@/components/FaConfirm/index.vue'
import PageForm from './PageForm.vue'
import cmsApi, { type CmsPage } from '@/api/cms'
import { useAuthStore } from '@/stores/auth'
import { toast } from '@/utils/toast'

const auth = useAuthStore()
const tableRef = ref<InstanceType<typeof FaTable> | null>(null)
const selected = ref<CmsPage[]>([])
const recycle = ref(false)
const formVisible = ref(false)
const editingId = ref<number | null>(null)

const confirmVisible = ref(false)
const confirmMessage = ref('')
const confirmAction = ref<'del' | 'restore' | 'destroy'>('del')
const pendingIds = ref<number[]>([])
const busy = ref(false)

const canAdd = computed(() => auth.hasAuth('cms/page/add'))
const canEdit = computed(() => auth.hasAuth('cms/page/edit'))
const canDel = computed(() => auth.hasAuth('cms/page/del'))
const canMulti = computed(() => auth.hasAuth('cms/page/multi'))
const canRecycle = computed(() => auth.hasAuth('cms/page/recyclebin'))
const canRestore = computed(() => auth.hasAuth('cms/page/restore'))
const canDestroy = computed(() => auth.hasAuth('cms/page/destroy'))

const columns: FaColumn[] = [
  { field: 'id', title: 'ID', width: 70 },
  { field: 'title', title: '标题', width: 240 },
  { field: 'diyname', title: '自定义名称', width: 160 },
  { field: 'type', title: '类型', width: 100 },
  { field: 'weigh', title: '权重', width: 70 },
  { field: 'status', title: '状态', slot: 'status', width: 90 },
  { field: 'createtime', title: '创建时间', width: 170 },
  { field: 'operate', title: '操作', slot: 'operate', width: 150 }
]

function openAdd() {
  editingId.value = null
  formVisible.value = true
}
function openEdit(row: CmsPage) {
  editingId.value = row.id
  formVisible.value = true
}
function onSaved() {
  tableRef.value?.refresh()
}
function askAction(action: 'del' | 'restore' | 'destroy', rows: CmsPage[]) {
  if (rows.length === 0) return
  pendingIds.value = rows.map((r) => r.id)
  confirmAction.value = action
  const label = action === 'del' ? '删除' : action === 'restore' ? '还原' : '真实删除'
  confirmMessage.value = `确定要${label}选中的 ${rows.length} 个单页吗？${action === 'destroy' ? '真实删除不可恢复。' : ''}`
  confirmVisible.value = true
}
async function doConfirm() {
  busy.value = true
  try {
    if (confirmAction.value === 'del') await cmsApi.deletePages(pendingIds.value)
    else if (confirmAction.value === 'restore') await cmsApi.restorePages(pendingIds.value)
    else await cmsApi.destroyPages(pendingIds.value)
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
    await cmsApi.multiPages(selected.value.map((r) => r.id), `status=${status}`)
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
        <div class="panel-lead"><em>单页管理</em>管理网站独立页面内容，栏目类型为 page 时可绑定单页</div>
      </div>
      <div class="panel-body">
        <div class="widget-body no-padding">
          <FaTable
            ref="tableRef"
            :key="recycle ? 'recycle' : 'normal'"
            :url="recycle ? '/cms/page/recyclebin' : '/cms/page/index'"
            :columns="columns"
            quick-search
            default-sort="weigh"
            default-order="desc"
            @selection-change="selected = $event as CmsPage[]"
          >
            <template #toolbar>
              <button type="button" class="btn btn-primary btn-refresh" @click="tableRef?.refresh()"><i class="fa fa-refresh" /></button>
              <button v-if="canAdd && !recycle" type="button" class="btn btn-success" @click="openAdd"><i class="fa fa-plus" /> 添加单页</button>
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
                <button v-if="canEdit" type="button" class="btn btn-xs btn-success" title="编辑" @click="openEdit(row as CmsPage)"><i class="fa fa-pencil" /></button>
                <button v-if="canDel" type="button" class="btn btn-xs btn-danger" title="删除" @click="askAction('del', [row as CmsPage])"><i class="fa fa-trash" /></button>
              </template>
              <template v-else>
                <button v-if="canRestore" type="button" class="btn btn-xs btn-success" title="还原" @click="askAction('restore', [row as CmsPage])"><i class="fa fa-undo" /></button>
                <button v-if="canDestroy" type="button" class="btn btn-xs btn-danger" title="真实删除" @click="askAction('destroy', [row as CmsPage])"><i class="fa fa-times" /></button>
              </template>
            </template>
          </FaTable>
        </div>
      </div>
    </div>
    <PageForm v-model="formVisible" :page-id="editingId" @saved="onSaved" />
    <FaConfirm v-model="confirmVisible" :message="confirmMessage" :loading="busy" @confirm="doConfirm" />
  </div>
</template>
