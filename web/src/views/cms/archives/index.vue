<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import FaTable, { type FaColumn } from '@/components/FaTable/index.vue'
import FaConfirm from '@/components/FaConfirm/index.vue'
import FaDialog from '@/components/FaDialog/index.vue'
import FaTagInput from '@/components/FaTagInput.vue'
import ChannelSelect from '@/components/ChannelSelect.vue'
import ArchiveForm from './ArchiveForm.vue'
import ChannelTree, { type ChannelTreeState } from './ChannelTree.vue'
import cmsApi, { type ArchiveRow, type CmsChannel, type CmsField, type CmsModel } from '@/api/cms'
import { useAuthStore } from '@/stores/auth'
import { assetUrl } from '@/utils/format'
import { toast } from '@/utils/toast'

const auth = useAuthStore()
const tableRef = ref<InstanceType<typeof FaTable> | null>(null)
const selected = ref<ArchiveRow[]>([])
const models = ref<CmsModel[]>([])
const channelTree = ref<CmsChannel[]>([])
const channelIds = ref<number[]>([])
const activeModelId = ref(0)
const modelId = ref(0)
const activeStatus = ref('')
const recycle = ref(false)
const dynamicFields = ref<CmsField[]>([])
const channelbarVisible = ref(true)

const treeState = reactive<ChannelTreeState>({ expanded: {}, checked: [] })
function readBool(key: string, fallback = true): boolean {
  try {
    const v = localStorage.getItem(key)
    return v === null ? fallback : v === 'true'
  } catch {
    return fallback
  }
}
function saveBool(key: string, v: boolean) {
  try {
    localStorage.setItem(key, String(v))
  } catch {
    /* ignored */
  }
}
const expandAll = ref(readBool('cms-expandall', true))
const multiselect = ref(readBool('cms-multiselect', true))
const linkParent = ref(readBool('cms-linkselect', true))
function onExpandAllChange() {
  saveBool('cms-expandall', expandAll.value)
  if (expandAll.value) {
    const collect = (nodes: CmsChannel[]) => {
      for (const n of nodes || []) {
        treeState.expanded[n.id] = true
        collect(n.children || [])
      }
    }
    collect(channelTree.value)
  } else {
    treeState.expanded = {}
  }
}
function onMultiselectChange() {
  treeState.checked = []
  channelIds.value = []
  selected.value = []
  saveBool('cms-multiselect', multiselect.value)
}
function onLinkParentChange() {
  saveBool('cms-linkselect', linkParent.value)
}
function toggleChannel() {
  channelbarVisible.value = !channelbarVisible.value
}

const formVisible = ref(false)
const editingId = ref<number | null>(null)

const confirmVisible = ref(false)
const confirmMessage = ref('')
const confirmAction = ref<'' | 'del' | 'destroy' | 'restore'>('')
const pendingIds = ref<number[]>([])
const busy = ref(false)

const moveVisible = ref(false)
const moveChannelId = ref(0)
const moveTargets = ref<ArchiveRow[]>([])

const tagVisible = ref(false)
const tagValue = ref('')
const moreOpen = ref(false)
const moreRef = ref<HTMLElement | null>(null)
function onDocClick(e: MouseEvent) {
  if (moreOpen.value && moreRef.value && !moreRef.value.contains(e.target as Node)) moreOpen.value = false
}
onMounted(() => document.addEventListener('click', onDocClick))
onBeforeUnmount(() => document.removeEventListener('click', onDocClick))

const canAdd = computed(() => auth.hasAuth('cms/archives/add'))
const canEdit = computed(() => auth.hasAuth('cms/archives/edit'))
const canMulti = computed(() => auth.hasAuth('cms/archives/multi'))
const canDel = computed(() => auth.hasAuth('cms/archives/del'))
const canRecycle = computed(() => auth.hasAuth('cms/archives/recyclebin'))
const canRestore = computed(() => auth.hasAuth('cms/archives/restore'))
const canDestroy = computed(() => auth.hasAuth('cms/archives/destroy'))

const statusTabs = [
  { value: '', label: '全部' },
  { value: 'normal', label: '正常' },
  { value: 'hidden', label: '隐藏' },
  { value: 'draft', label: '草稿' },
  { value: 'prepare', label: '待审' },
  { value: 'rejected', label: '驳回' },
  { value: 'pulloff', label: '下架' }
]
const statusLabels: Record<string, string> = {
  normal: '正常', hidden: '隐藏', draft: '草稿', prepare: '待审', rejected: '驳回', pulloff: '下架'
}
const statusColors: Record<string, string> = {
  normal: 'success', hidden: 'default', draft: 'info', prepare: 'warning', rejected: 'danger', pulloff: 'warning'
}
const flagLabels: Record<string, string> = {
  index: '首页', hot: '热门', recommend: '推荐', top: '置顶'
}
function splitFlags(flag: unknown): string[] {
  return String(flag || '').split(',').map((s) => s.trim()).filter(Boolean)
}
function titleStyle(row: ArchiveRow) {
  const r = row as ArchiveRow & { style_color?: string; style_bold?: number }
  return { color: r.style_color || 'inherit', fontWeight: r.style_bold ? 'bold' : 'normal' }
}

const baseColumns: FaColumn[] = [
  { field: 'id', title: 'ID', width: 70 },
  { field: 'channel_name', title: '栏目', width: 120 },
  { field: 'title', title: '标题', slot: 'title', width: 280, align: 'left' },
  { field: 'image', title: '缩略图', slot: 'image', width: 90 },
  { field: 'tags', title: '标签', width: 140 },
  { field: 'weigh', title: '权重', width: 70 },
  { field: 'publishtime', title: '发布时间', width: 160 },
  { field: 'status', title: '状态', slot: 'status', width: 80 },
  { field: 'operate', title: '操作', slot: 'operate', width: 140 }
]

const columns = computed<FaColumn[]>(() => {
  const extra: FaColumn[] = dynamicFields.value
    .filter((f) => f.type !== 'editor' && f.type !== 'text' && f.type !== 'array')
    .map((f) => ({ field: f.name, title: f.title, width: 120 }))
  return [...baseColumns.slice(0, 4), ...extra, ...baseColumns.slice(4)]
})

const extraParams = computed<Record<string, unknown>>(() => {
  const p: Record<string, unknown> = {}
  if (channelIds.value.length > 0) p.channel_id = channelIds.value.join(',')
  if (activeStatus.value && !recycle.value) p.status = activeStatus.value
  const mid = modelId.value > 0 ? modelId.value : activeModelId.value
  if (mid > 0) p.model_id = mid
  return p
})

async function loadMeta() {
  try {
    const [mres, cres] = await Promise.all([cmsApi.listModels(), cmsApi.listChannels()])
    models.value = mres.rows || []
    channelTree.value = cres.rows || []
    if (expandAll.value) onExpandAllChange()
  } catch {
    toast.error('加载栏目与模型失败')
  }
}

async function loadDynamicFields(channelId: number) {
  dynamicFields.value = []
  activeModelId.value = 0
  if (channelId <= 0) return
  try {
    const res = await cmsApi.channelModelInfo(channelId)
    activeModelId.value = Number(res.model?.id || 0)
    dynamicFields.value = res.fields || []
  } catch {
    dynamicFields.value = []
    activeModelId.value = 0
  }
}

function onTreeChange(ids: number[]) {
  selected.value = []
  channelIds.value = [...ids]
  void loadDynamicFields(ids.length === 1 ? ids[0] : 0)
}
function onModelChange() {
  selected.value = []
}
function onStatusChange(status: string) {
  selected.value = []
  activeStatus.value = status
}
function toggleRecycle() {
  selected.value = []
  recycle.value = !recycle.value
}
onMounted(() => {
  channelbarVisible.value = window.innerWidth >= 768
  void loadMeta()
})
function onSaved() {
  tableRef.value?.refresh()
}

function openAdd() {
  editingId.value = null
  formVisible.value = true
}
function openEdit(row: ArchiveRow) {
  editingId.value = row.id
  formVisible.value = true
}

function askAction(action: 'del' | 'destroy' | 'restore', rows: ArchiveRow[]) {
  if (rows.length === 0) return
  pendingIds.value = rows.map((r) => r.id)
  confirmAction.value = action
  const label = action === 'del' ? '移入回收站' : action === 'restore' ? '还原' : '真实删除'
  confirmMessage.value = `确定要${label}选中的 ${rows.length} 条内容吗？${action === 'destroy' ? '真实删除不可恢复。' : ''}`
  confirmVisible.value = true
}
async function doConfirm() {
  busy.value = true
  try {
    if (confirmAction.value === 'del') await cmsApi.deleteArchives(pendingIds.value)
    else if (confirmAction.value === 'restore') await cmsApi.restoreArchives(pendingIds.value)
    else if (confirmAction.value === 'destroy') await cmsApi.destroyArchives(pendingIds.value)
    toast.success('操作成功')
    confirmVisible.value = false
    tableRef.value?.refresh()
  } catch {
    /* handled */
  } finally {
    busy.value = false
  }
}

async function doCopy() {
  if (selected.value.length === 0) return
  try {
    await cmsApi.copyArchives(selected.value.map((r) => r.id))
    toast.success('复制成功')
    tableRef.value?.refresh()
  } catch {
    /* handled */
  }
}

function openMove() {
  if (selected.value.length === 0) return
  moveTargets.value = selected.value
  moveChannelId.value = selected.value[0].channel_id
  moveVisible.value = true
}
async function doMove() {
  if (!moveChannelId.value || moveTargets.value.length === 0) return
  busy.value = true
  try {
    await cmsApi.moveArchives(moveTargets.value.map((r) => r.id), moveChannelId.value)
    toast.success('移动成功')
    moveVisible.value = false
    tableRef.value?.refresh()
  } catch {
    /* handled */
  } finally {
    busy.value = false
  }
}

function openTags() {
  if (selected.value.length === 0) return
  tagValue.value = ''
  tagVisible.value = true
}
async function doSetTags() {
  busy.value = true
  try {
    await cmsApi.setArchivesTags(selected.value.map((r) => r.id), tagValue.value)
    toast.success('标签已更新')
    tagVisible.value = false
    tableRef.value?.refresh()
  } catch {
    /* handled */
  } finally {
    busy.value = false
  }
}

async function batchStatus(status: 'normal' | 'hidden' | 'draft') {
  if (selected.value.length === 0) return
  try {
    await cmsApi.multiArchives(selected.value.map((r) => r.id), `status=${status}`)
    toast.success('更新成功')
    tableRef.value?.refresh()
  } catch {
    /* handled */
  }
}

const showRecycle = computed(() => recycle.value)
</script>

<template>
  <div class="modra-page modra-cms-archives row-eq-height">
    <div class="row row-eq-height">
      <div v-show="channelbarVisible" id="channelbar" class="col-md-2 pr-0">
        <div class="panel panel-default panel-intro" style="height: 100%">
          <div class="panel-heading">
            <div class="panel-lead">
              <div class="pull-left"><em>栏目列表</em></div>
              <div class="pull-right">
                <a href="#" class="btn btn-link btn-xs btn-channel hidden-xs hidden-sm" title="收起栏目列表" @click.prevent="toggleChannel">
                  <i class="fa fa-bars" />
                </a>
              </div>
            </div>
          </div>
          <div class="panel-body">
            <div id="channeloperate">
              <span class="mr-1">
                <input id="expandall" v-model="expandAll" type="checkbox" @change="onExpandAllChange">
                <label for="expandall">展开</label>
              </span>
              <span class="mr-1">
                <input id="multiselect" v-model="multiselect" type="checkbox" @change="onMultiselectChange">
                <label for="multiselect">多选</label>
              </span>
              <span>
                <input id="linkselect" v-model="linkParent" type="checkbox" :disabled="!multiselect" @change="onLinkParentChange">
                <label for="linkselect">联动</label>
              </span>
            </div>
            <div id="channeltree">
              <ChannelTree
                :channels="channelTree"
                :all-channels="channelTree"
                :state="treeState"
                :expand-all="expandAll"
                :check="multiselect"
                :link-parent="linkParent"
                @change="onTreeChange"
              />
            </div>
          </div>
        </div>
      </div>

      <div id="archivespanel" :class="channelbarVisible ? 'col-md-10' : 'col-md-12 col-full-width'">
        <div class="panel panel-default panel-intro">
          <div class="panel-heading">
            <div class="panel-lead"><em>{{ recycle ? '回收站' : '内容管理' }}</em></div>
            <ul class="nav nav-tabs" data-field="status">
              <li class="toggle-channel">
                <a href="#" class="btn-channel" @click.prevent="toggleChannel"><i class="fa fa-bars" /></a>
              </li>
              <template v-if="!recycle">
                <li v-for="t in statusTabs" :key="t.value" :class="{ active: activeStatus === t.value }">
                  <a href="#" @click.prevent="onStatusChange(t.value)">{{ t.label }}</a>
                </li>
              </template>
            </ul>
          </div>
          <div id="myTabContent" class="tab-content">
            <div class="tab-pane fade active in">
              <div class="widget-body no-padding">
                <div id="toolbar" class="toolbar">
                  <button type="button" class="btn btn-primary btn-refresh" @click="tableRef?.refresh()">
                    <i class="fa fa-refresh" />
                  </button>
                  <button v-if="canAdd && !recycle" type="button" class="btn btn-success btn-add" @click="openAdd">
                    <i class="fa fa-plus" /> 添加内容
                  </button>
                  <button v-if="canDel && !recycle" type="button" class="btn btn-danger btn-del" :disabled="selected.length === 0" @click="askAction('del', selected)">
                    <i class="fa fa-trash" /> 删除
                  </button>
                  <button v-if="canEdit && !recycle" type="button" class="btn btn-info btn-move" :disabled="selected.length === 0" @click="openMove">
                    <i class="fa fa-arrow-right" /> 移动
                  </button>
                  <div v-if="!recycle && (canEdit || canMulti)" ref="moreRef" class="dropdown btn-group" :class="{ open: moreOpen }">
                    <button
                      type="button"
                      class="btn btn-primary btn-more dropdown-toggle"
                      :disabled="selected.length === 0"
                      @click.stop="moreOpen = !moreOpen"
                    >
                      <i class="fa fa-cog" /> 更多
                    </button>
                    <ul class="dropdown-menu text-left" role="menu">
                      <li v-if="canEdit"><a class="btn btn-link" href="#" @click.prevent="moreOpen = false; doCopy()"><i class="fa fa-copy" /> 复制选中</a></li>
                      <li v-if="canEdit"><a class="btn btn-link" href="#" @click.prevent="moreOpen = false; openTags()"><i class="fa fa-tags" /> 设置标签</a></li>
                      <li v-if="canMulti"><a class="btn btn-link" href="#" @click.prevent="moreOpen = false; batchStatus('normal')"><i class="fa fa-eye" /> 设为正常</a></li>
                      <li v-if="canMulti"><a class="btn btn-link" href="#" @click.prevent="moreOpen = false; batchStatus('hidden')"><i class="fa fa-eye-slash" /> 设为隐藏</a></li>
                      <li v-if="canMulti"><a class="btn btn-link" href="#" @click.prevent="moreOpen = false; batchStatus('draft')"><i class="fa fa-file-o" /> 设为草稿</a></li>
                    </ul>
                  </div>
                  <button v-if="canRecycle || recycle" type="button" class="btn btn-success btn-recyclebin" @click="toggleRecycle">
                    <i class="fa fa-recycle" /> {{ recycle ? '返回内容列表' : '回收站' }}
                  </button>
                  <template v-if="recycle">
                    <button v-if="canRestore" type="button" class="btn btn-success" :disabled="selected.length === 0" @click="askAction('restore', selected)">
                      <i class="fa fa-undo" /> 还原
                    </button>
                    <button v-if="canDestroy" type="button" class="btn btn-danger" :disabled="selected.length === 0" @click="askAction('destroy', selected)">
                      <i class="fa fa-times" /> 真实删除
                    </button>
                  </template>
                  <div class="cms-archive-model-select">
                    <select v-model.number="modelId" class="form-control input-sm" @change="onModelChange">
                      <option :value="0">全部模型</option>
                      <option v-for="m in models" :key="m.id" :value="m.id">{{ m.name }}</option>
                    </select>
                  </div>
                </div>
                <FaTable
                  ref="tableRef"
                  :url="recycle ? '/cms/archives/recyclebin' : '/cms/archives/index'"
                  :key="recycle ? 'recycle' : 'normal'"
                  :columns="columns"
                  :extra-params="extraParams"
                  quick-search
                  default-sort="weigh"
                  default-order="desc"
                  @selection-change="selected = $event as ArchiveRow[]"
                >
                  <template #title="{ row }">
                    <div class="archives-title">
                      <span :style="titleStyle(row as ArchiveRow)">
                        {{ (row as ArchiveRow).title }}
                      </span>
                    </div>
                    <div class="archives-label">
                      <span v-for="f in splitFlags((row as ArchiveRow).flag)" :key="f" class="label label-primary">{{ flagLabels[f] || f }}</span>
                    </div>
                  </template>
                  <template #image="{ row }">
                    <img v-if="(row as ArchiveRow).image" class="img-sm img-center" :src="assetUrl((row as ArchiveRow).image || '')" alt="">
                    <span v-else class="cms-noimage"><i class="fa fa-picture-o" /></span>
                  </template>
                  <template #status="{ row }">
                    <span class="label" :class="'label-' + (statusColors[String((row as ArchiveRow).status)] || 'default')">
                      {{ statusLabels[String((row as ArchiveRow).status)] || (row as ArchiveRow).status }}
                    </span>
                  </template>
                  <template #operate="{ row }">
                    <template v-if="!showRecycle">
                      <button v-if="canEdit" type="button" class="btn btn-xs btn-success" title="编辑" @click="openEdit(row as ArchiveRow)">
                        <i class="fa fa-pencil" />
                      </button>
                      <button v-if="canDel" type="button" class="btn btn-xs btn-danger" title="删除" @click="askAction('del', [row as ArchiveRow])">
                        <i class="fa fa-trash" />
                      </button>
                    </template>
                    <template v-else>
                      <button v-if="canRestore" type="button" class="btn btn-xs btn-success" title="还原" @click="askAction('restore', [row as ArchiveRow])">
                        <i class="fa fa-undo" />
                      </button>
                      <button v-if="canDestroy" type="button" class="btn btn-xs btn-danger" title="真实删除" @click="askAction('destroy', [row as ArchiveRow])">
                        <i class="fa fa-times" />
                      </button>
                    </template>
                  </template>
                </FaTable>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <ArchiveForm v-model="formVisible" :archive-id="editingId" :default-channel-id="channelIds.length === 1 ? channelIds[0] : 0" @saved="onSaved" />

    <FaDialog v-model="moveVisible" title="移动内容" :width="520">
      <div class="alert alert-warning-light">
        <b>提示</b><br>
        移动后内容将归属目标栏目，请确保目标栏目与当前内容属于同一模型。
      </div>
      <div class="form-group">
        <label class="control-label">目标栏目（仅同模型列表/频道栏目）</label>
        <ChannelSelect v-model="moveChannelId" only-list :model-id="moveTargets[0]?.model_id || 0" />
      </div>
      <template #footer>
        <button type="button" class="btn btn-primary btn-embossed" :disabled="busy || !moveChannelId" @click="doMove">{{ busy ? '处理中...' : '确定' }}</button>
        <button type="button" class="btn btn-default btn-embossed" @click="moveVisible = false">取消</button>
      </template>
    </FaDialog>

    <FaDialog v-model="tagVisible" title="设置标签" :width="560">
      <div class="form-group">
        <label class="control-label">请输入一个或多个标签（将覆盖所选内容原有标签）</label>
        <FaTagInput v-model="tagValue" />
      </div>
      <template #footer>
        <button type="button" class="btn btn-primary btn-embossed" :disabled="busy" @click="doSetTags">{{ busy ? '处理中...' : '确定' }}</button>
        <button type="button" class="btn btn-default btn-embossed" @click="tagVisible = false">取消</button>
      </template>
    </FaDialog>

    <FaConfirm v-model="confirmVisible" :message="confirmMessage" :loading="busy" @confirm="doConfirm" />
  </div>
</template>

<style scoped>
/* 对齐 FastAdmin CMS 插件 application/admin/view/cms/archives/index.html */
.row-eq-height {
  display: -webkit-box;
  display: -webkit-flex;
  display: -ms-flexbox;
  display: flex;
}
#channelbar .panel-heading {
  height: 55px;
  line-height: 25px;
  font-size: 14px;
}
#channeltree {
  margin-left: -6px;
}
#channeloperate > span {
  font-size: 14px;
  color: #777;
}
#channeloperate > span:first-child {
  margin-right: 10px;
}
#channeloperate > span label {
  font-weight: 400;
}
#archivespanel > .panel {
  background: #f1f4f6;
  padding-top: 0;
  padding-bottom: 0;
  box-shadow: none;
}
#myTabContent {
  background-color: #fff;
  padding: 15px;
}
.nav > li.toggle-channel {
  display: none;
}
.col-full-width .nav > li.toggle-channel {
  display: inline-block;
}
#toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
  margin-bottom: 8px;
}
#toolbar .btn-group {
  display: inline-flex;
}
#toolbar .btn {
  margin-right: 0;
}
.cms-archive-model-select {
  margin-left: auto;
}
.cms-archive-model-select select {
  width: auto;
  min-width: 140px;
}
.archives-title {
  max-width: 400px;
  min-width: 200px;
  overflow: hidden;
  text-overflow: ellipsis;
}
.archives-label span.label {
  font-weight: normal;
  margin-right: 3px;
}
.img-sm {
  max-width: 50px;
  max-height: 50px;
}
.img-center {
  display: block;
  margin: 0 auto;
}
.cms-noimage {
  display: inline-block;
  width: 50px;
  height: 50px;
  line-height: 50px;
  text-align: center;
  color: #bbb;
  border: 1px dashed #ddd;
  background: #fafafa;
}
</style>
