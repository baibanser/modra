<script setup lang="ts">
import { computed, ref } from 'vue'
import FaTable, { type FaColumn } from '@/components/FaTable/index.vue'
import FaDialog from '@/components/FaDialog/index.vue'
import ModelForm from './ModelForm.vue'
import FieldList from './FieldList.vue'
import cmsApi, { type CmsModel } from '@/api/cms'
import { useAuthStore } from '@/stores/auth'
import { toast } from '@/utils/toast'

const auth = useAuthStore()
const tableRef = ref<InstanceType<typeof FaTable> | null>(null)
const selected = ref<CmsModel[]>([])
const formVisible = ref(false)
const editingId = ref<number | null>(null)
const fieldVisible = ref(false)
const fieldSource = ref('model')
const fieldSourceId = ref(0)
const fieldTitle = ref('字段管理')

const dupVisible = ref(false)
const dupSourceId = ref(0)
const dupTable = ref('')
const dupName = ref('')
const dupBusy = ref(false)

const confirmVisible = ref(false)
const confirmMessage = ref('')
const confirmDrop = ref(false)
const pendingIds = ref<number[]>([])
const busy = ref(false)

const canAdd = computed(() => auth.hasAuth('cms/modelx/add'))
const canEdit = computed(() => auth.hasAuth('cms/modelx/edit'))
const canDel = computed(() => auth.hasAuth('cms/modelx/del'))
const canDup = computed(() => auth.hasAuth('cms/modelx/duplicate'))
const canFields = computed(() => auth.hasAuth('cms/fields/index'))

const columns: FaColumn[] = [
  { field: 'id', title: 'ID', width: 70 },
  { field: 'name', title: '模型名称', width: 180 },
  { field: 'table', title: '逻辑表名', width: 160 },
  { field: 'channeltpl', title: '栏目页模板' },
  { field: 'listtpl', title: '列表页模板' },
  { field: 'showtpl', title: '详情页模板' },
  { field: 'createtime', title: '创建时间', width: 170 },
  { field: 'operate', title: '操作', slot: 'operate', width: 240 }
]

function openAdd() {
  editingId.value = null
  formVisible.value = true
}
function openEdit(row: CmsModel) {
  editingId.value = row.id
  formVisible.value = true
}
function openFields(row: CmsModel) {
  fieldSource.value = 'model'
  fieldSourceId.value = row.id
  fieldTitle.value = `字段管理 - ${row.name}`
  fieldVisible.value = true
}
function openMainFields(source: string, title: string) {
  fieldSource.value = source
  fieldSourceId.value = 0
  fieldTitle.value = title
  fieldVisible.value = true
}
function onSaved() {
  tableRef.value?.refresh()
}
function openDuplicate(row: CmsModel) {
  dupSourceId.value = row.id
  dupName.value = `${row.name}_copy`.slice(0, 30)
  dupTable.value = `${row.table.slice(0, 15)}_copy`
  dupVisible.value = true
}
async function doDuplicate() {
  const name = dupName.value.trim()
  const table = dupTable.value.trim()
  if (!name || name.length > 30) {
    toast.error('模型名称不能为空且不超过 30 字')
    return
  }
  if (!/^[a-z][a-z0-9_]{0,19}$/.test(table)) {
    toast.error('表名只支持小写字母、数字、下划线（不超过 20 字符）')
    return
  }
  dupBusy.value = true
  try {
    await cmsApi.duplicateModel(dupSourceId.value, { name, table })
    toast.success('复制成功')
    dupVisible.value = false
    tableRef.value?.refresh()
  } catch {
    /* handled */
  } finally {
    dupBusy.value = false
  }
}
function askDelete(rows: CmsModel[]) {
  if (rows.length === 0) return
  pendingIds.value = rows.map((r) => r.id)
  confirmDrop.value = false
  confirmMessage.value = `确定要删除模型「${rows.map((r) => r.name).join('、')}」吗？默认保留物理表；如需同时删除模型表请勾选下方选项。`
  confirmVisible.value = true
}
async function doDelete() {
  busy.value = true
  try {
    await cmsApi.deleteModels(pendingIds.value, confirmDrop.value)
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
  <div class="modra-page">
    <div class="panel panel-default panel-intro">
      <div class="panel-heading">
        <div class="panel-lead"><em>模型管理</em></div>
      </div>
      <div class="panel-body">
        <div class="widget-body no-padding">
          <FaTable
            ref="tableRef"
            url="/cms/modelx/index"
            :columns="columns"
            quick-search
            :pagination="false"
            default-sort="id"
            default-order="asc"
            @selection-change="selected = $event as CmsModel[]"
          >
            <template #toolbar>
              <button type="button" class="btn btn-primary btn-refresh" @click="tableRef?.refresh()">
                <i class="fa fa-refresh" />
              </button>
              <button v-if="canAdd" type="button" class="btn btn-success btn-add" @click="openAdd">
                <i class="fa fa-plus" /> 添加模型
              </button>
              <button v-if="canDel" type="button" class="btn btn-danger btn-del" :disabled="selected.length === 0" @click="askDelete(selected)">
                <i class="fa fa-trash" /> 删除
              </button>
              <button v-if="canFields" type="button" class="btn btn-info" @click="openMainFields('archives', '内容主表自定义字段')">
                <i class="fa fa-gears" /> 内容主表自定义字段
              </button>
              <button v-if="canFields" type="button" class="btn btn-info" @click="openMainFields('channel', '栏目主表自定义字段')">
                <i class="fa fa-gears" /> 栏目主表自定义字段
              </button>
            </template>
            <template #operate="{ row }">
              <button v-if="canEdit" type="button" class="btn btn-xs btn-success" title="编辑" @click="openEdit(row as CmsModel)">
                <i class="fa fa-pencil" />
              </button>
              <button v-if="canFields" type="button" class="btn btn-xs btn-info" title="字段管理" @click="openFields(row as CmsModel)">
                <i class="fa fa-gears" /> 字段
              </button>
              <button v-if="canDup" type="button" class="btn btn-xs btn-warning" title="复制" @click="openDuplicate(row as CmsModel)">
                <i class="fa fa-copy" /> 复制
              </button>
              <button v-if="canDel" type="button" class="btn btn-xs btn-danger" title="删除" @click="askDelete([row as CmsModel])">
                <i class="fa fa-trash" />
              </button>
            </template>
          </FaTable>
        </div>
      </div>
    </div>

    <ModelForm v-model="formVisible" :model-id="editingId" @saved="onSaved" />
    <FieldList v-model="fieldVisible" :source="fieldSource" :source-id="fieldSourceId" :title="fieldTitle" />

    <FaDialog v-model="dupVisible" title="复制模型" :width="560">
      <form class="form-horizontal" @submit.prevent="doDuplicate">
        <div class="form-group">
          <label class="control-label col-sm-3">新模型名称</label>
          <div class="col-sm-8"><input v-model="dupName" type="text" class="form-control" maxlength="30"></div>
        </div>
        <div class="form-group">
          <label class="control-label col-sm-3">新逻辑表名</label>
          <div class="col-sm-8">
            <input v-model="dupTable" type="text" class="form-control" maxlength="20" placeholder="如：news_copy">
            <div class="help-block">物理表为 cms_m_&lt;表名&gt;，会同时复制字段与物理列。</div>
          </div>
        </div>
      </form>
      <template #footer>
        <button type="button" class="btn btn-primary btn-embossed" :disabled="dupBusy" @click="doDuplicate">{{ dupBusy ? '提交中...' : '确定' }}</button>
        <button type="button" class="btn btn-default btn-embossed" :disabled="dupBusy" @click="dupVisible = false">取消</button>
      </template>
    </FaDialog>

    <FaDialog v-model="confirmVisible" title="删除模型" :width="520" :shade-closable="!busy">
      <div class="modra-confirm">
        <i class="fa fa-exclamation-circle modra-confirm__icon" />
        <div class="modra-confirm__message">{{ confirmMessage }}</div>
      </div>
      <div style="margin-top: 12px">
        <label class="checkbox-inline">
          <input v-model="confirmDrop" type="checkbox" :disabled="busy"> 同时删除物理表（不可恢复）
        </label>
      </div>
      <template #footer>
        <button type="button" class="btn btn-danger btn-embossed" :disabled="busy" @click="doDelete">{{ busy ? '处理中...' : '确定删除' }}</button>
        <button type="button" class="btn btn-default btn-embossed" :disabled="busy" @click="confirmVisible = false">取消</button>
      </template>
    </FaDialog>
  </div>
</template>
