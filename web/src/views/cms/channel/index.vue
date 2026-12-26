<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import FaTable, { type FaColumn } from '@/components/FaTable/index.vue'
import FaConfirm from '@/components/FaConfirm/index.vue'
import ChannelForm from './ChannelForm.vue'
import ChannelAdminDialog from './ChannelAdminDialog.vue'
import FieldList from '../modelx/FieldList.vue'
import cmsApi, { type CmsChannel, type CmsModel } from '@/api/cms'
import { useAuthStore } from '@/stores/auth'
import { toast } from '@/utils/toast'

const auth = useAuthStore()
const tableRef = ref<InstanceType<typeof FaTable> | null>(null)
const selected = ref<CmsChannel[]>([])
const models = ref<CmsModel[]>([])
const activeModel = ref(0)
const formVisible = ref(false)
const editingId = ref<number | null>(null)
const defaultParentId = ref(0)
const adminVisible = ref(false)
const fieldVisible = ref(false)
const confirmVisible = ref(false)
const confirmMessage = ref('')
const pendingIds = ref<number[]>([])
const busy = ref(false)
const moreOpen = ref(false)
const moreRef = ref<HTMLElement | null>(null)
function onDocClick(e: MouseEvent) {
  if (moreOpen.value && moreRef.value && !moreRef.value.contains(e.target as Node)) moreOpen.value = false
}
onMounted(() => document.addEventListener('click', onDocClick))
onBeforeUnmount(() => document.removeEventListener('click', onDocClick))

const canAdd = computed(() => auth.hasAuth('cms/channel/add'))
const canEdit = computed(() => auth.hasAuth('cms/channel/edit'))
const canMulti = computed(() => auth.hasAuth('cms/channel/multi'))
const canDel = computed(() => auth.hasAuth('cms/channel/del'))
const canAdmin = computed(() => auth.hasAuth('cms/channel/admin'))
const canFields = computed(() => auth.hasAuth('cms/fields/index'))

// 对齐原插件 channel.js:29 custom：channel=info / list=success / link=primary / 其它 default
const typeLabels: Record<string, { label: string; color: string }> = {
  channel: { label: '频道', color: 'info' },
  list: { label: '列表', color: 'success' },
  page: { label: '单页', color: 'default' },
  link: { label: '外链', color: 'primary' }
}

const columns: FaColumn[] = [
  { field: 'id', title: 'ID', width: 70 },
  { field: 'name', title: '栏目名称', width: 260, align: 'left' },
  { field: 'type', title: '类型', slot: 'type', width: 90 },
  { field: 'model_name', title: '绑定模型', width: 140 },
  { field: 'diyname', title: '自定义名称', width: 140 },
  { field: 'items', title: '内容数', width: 80 },
  { field: 'weigh', title: '权重', width: 70 },
  { field: 'status', title: '状态', slot: 'status', width: 90 },
  { field: 'operate', title: '操作', slot: 'operate', width: 180 }
]

const extraParams = computed<Record<string, unknown>>(() => (activeModel.value > 0 ? { model_id: activeModel.value } : {}))

onMounted(async () => {
  try {
    const res = await cmsApi.listModels()
    models.value = res.rows || []
  } catch {
    models.value = []
  }
})

function openAdd(parentId = 0) {
  editingId.value = null
  defaultParentId.value = parentId
  formVisible.value = true
}
function openEdit(row: CmsChannel) {
  editingId.value = row.id
  defaultParentId.value = 0
  formVisible.value = true
}
function onSaved() {
  tableRef.value?.refresh()
}
async function batchStatus(status: 'normal' | 'hidden') {
  if (selected.value.length === 0) return
  try {
    await cmsApi.multiChannels(selected.value.map((r) => r.id), `status=${status}`)
    toast.success('更新成功')
    tableRef.value?.refresh()
  } catch {
    /* handled */
  }
}
function askDelete(rows: CmsChannel[]) {
  if (rows.length === 0) return
  pendingIds.value = rows.map((r) => r.id)
  confirmMessage.value = `确定要删除栏目「${rows.map((r) => r.name).join('、')}」吗？`
  confirmVisible.value = true
}
async function doDelete() {
  busy.value = true
  try {
    await cmsApi.deleteChannels(pendingIds.value)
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
        <div class="panel-lead"><em>栏目管理</em></div>
        <ul class="nav nav-tabs" data-field="model_id">
          <li :class="{ active: activeModel === 0 }">
            <a href="#" @click.prevent="activeModel = 0">全部</a>
          </li>
          <li v-for="m in models" :key="m.id" :class="{ active: activeModel === m.id }">
            <a href="#" @click.prevent="activeModel = m.id">{{ m.name }}</a>
          </li>
        </ul>
      </div>
      <div class="panel-body">
        <div class="widget-body no-padding">
          <FaTable
            ref="tableRef"
            url="/cms/channel/index"
            :columns="columns"
            :extra-params="extraParams"
            quick-search
            :pagination="false"
            tree
            default-expand-all
            default-sort="weigh"
            default-order="desc"
            @selection-change="selected = $event as CmsChannel[]"
          >
            <template #toolbar>
              <button type="button" class="btn btn-primary btn-refresh" @click="tableRef?.refresh()">
                <i class="fa fa-refresh" />
              </button>
              <button v-if="canAdd" type="button" class="btn btn-success btn-add" @click="openAdd()">
                <i class="fa fa-plus" /> 添加栏目
              </button>
              <button v-if="canEdit" type="button" class="btn btn-primary btn-edit" :disabled="selected.length !== 1" @click="openEdit(selected[0])">
                <i class="fa fa-pencil" /> 编辑
              </button>
              <button v-if="canDel" type="button" class="btn btn-danger btn-del" :disabled="selected.length === 0" @click="askDelete(selected)">
                <i class="fa fa-trash" /> 删除
              </button>
              <div v-if="canMulti" ref="moreRef" class="dropdown btn-group" :class="{ open: moreOpen }">
                <button
                  type="button"
                  class="btn btn-primary btn-more dropdown-toggle"
                  :disabled="selected.length === 0"
                  @click.stop="moreOpen = !moreOpen"
                >
                  <i class="fa fa-cog" /> 更多
                </button>
                <ul class="dropdown-menu text-left" role="menu">
                  <li><a class="btn btn-link" href="#" @click.prevent="moreOpen = false; batchStatus('normal')"><i class="fa fa-eye" /> 设为正常</a></li>
                  <li><a class="btn btn-link" href="#" @click.prevent="moreOpen = false; batchStatus('hidden')"><i class="fa fa-eye-slash" /> 设为隐藏</a></li>
                </ul>
              </div>
              <button v-if="canAdmin" type="button" class="btn btn-warning" @click="adminVisible = true">
                <i class="fa fa-user" /> 栏目授权
              </button>
              <button v-if="canFields" type="button" class="btn btn-info" @click="fieldVisible = true">
                <i class="fa fa-fields" /> 栏目自定义字段
              </button>
            </template>
            <template #type="{ row }">
              <span class="label" :class="'label-' + (typeLabels[row.type]?.color || 'default')" style="font-size: 16px">
                {{ typeLabels[row.type]?.label || row.type }}
              </span>
            </template>
            <template #status="{ row }">
              <span class="label" :class="row.status === 'normal' ? 'label-success' : 'label-default'">
                {{ row.status === 'normal' ? '正常' : '隐藏' }}
              </span>
            </template>
            <template #operate="{ row }">
              <button v-if="canAdd" type="button" class="btn btn-xs btn-info" title="添加子栏目" @click="openAdd((row as CmsChannel).id)">
                <i class="fa fa-plus" />
              </button>
              <button v-if="canEdit" type="button" class="btn btn-xs btn-success" title="编辑" @click="openEdit(row as CmsChannel)">
                <i class="fa fa-pencil" />
              </button>
              <button v-if="canDel" type="button" class="btn btn-xs btn-danger" title="删除" @click="askDelete([row as CmsChannel])">
                <i class="fa fa-trash" />
              </button>
            </template>
          </FaTable>
        </div>
      </div>
    </div>
    <ChannelForm v-model="formVisible" :channel-id="editingId" :parent-id="defaultParentId" @saved="onSaved" />
    <ChannelAdminDialog v-model="adminVisible" />
    <FieldList v-model="fieldVisible" source="channel" :source-id="0" title="栏目主表自定义字段" />
    <FaConfirm v-model="confirmVisible" :message="confirmMessage" :loading="busy" @confirm="doDelete" />
  </div>
</template>
