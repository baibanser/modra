<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import FaTable, { type FaColumn } from '@/components/FaTable/index.vue'
import FaConfirm from '@/components/FaConfirm/index.vue'
import FaDialog from '@/components/FaDialog/index.vue'
import FaUpload from '@/components/FaUpload/index.vue'
import { generalApi, type AttachmentRow } from '@/api/general'
import type { SearchField } from '@/components/FaCommonSearch/index.vue'
import { useAuthStore } from '@/stores/auth'
import { assetUrl, formatDateTime } from '@/utils/format'
import { formatBytes } from '@/utils/formatters'
import { toast } from '@/utils/toast'

const auth = useAuthStore()
const tableRef = ref<InstanceType<typeof FaTable> | null>(null)
const selected = ref<AttachmentRow[]>([])
const confirmVisible = ref(false)
const confirmMessage = ref('')
const pendingIds = ref<number[]>([])
const busy = ref(false)

// 上传弹窗
const uploadVisible = ref(false)
const uploadCategory = ref('')
const uploadModel = ref<string[]>([])

// 编辑弹窗
const editVisible = ref(false)
const editId = ref(0)
const editForm = reactive({ filename: '', category: '', extparam: '' })

// 移动分类弹窗
const classifyVisible = ref(false)
const classifyTarget = ref('')

const canEdit = computed(() => auth.hasAuth('general/attachment/edit'))
const canDel = computed(() => auth.hasAuth('general/attachment/del'))

interface CategoryOption { value: string; label: string }
const categoryOptions = computed<CategoryOption[]>(() => {
  const raw = auth.site.attachmentcategory || ''
  try {
    const obj = JSON.parse(raw) as Record<string, string>
    const list = Object.entries(obj).map(([value, label]) => ({ value, label: String(label) }))
    if (list.length) return list
  } catch {
    /* ignore */
  }
  return []
})

const columns: FaColumn[] = [
  { field: 'id', title: 'ID', width: 70, sortable: true },
  { field: 'category', title: '类别', slot: 'category', width: 110 },
  { field: 'preview', title: '预览', slot: 'preview', width: 100 },
  { field: 'filename', title: '文件名', slot: 'filename', width: 170, sortable: true },
  { field: 'filesize', title: '文件大小', sortable: true, width: 100, formatter: (row) => formatBytes(row.filesize as number) },
  { field: 'imagewidth', title: '宽度', width: 70, sortable: true },
  { field: 'imageheight', title: '高度', width: 70, sortable: true },
  { field: 'imagetype', title: '图片类型', width: 90 },
  { field: 'storage', title: '存储引擎', width: 90 },
  { field: 'mimetype', title: 'Mime类型', width: 120 },
  { field: 'createtime', title: '上传时间', sortable: true, width: 170, formatter: (row) => formatDateTime(row.createtime as number | null) },
  { field: 'operate', title: '操作', slot: 'operate', width: 110 }
]

const activeCategory = ref('')
const filterType = ref('')
const filterTypeOpen = ref(false)
const filterTypeRef = ref<HTMLElement | null>(null)
const filterTypes = [
  { value: '', label: '全部' },
  { value: 'image', label: '图片' },
  { value: 'file', label: '文件' },
  { value: 'video', label: '视频' },
  { value: 'audio', label: '音频' }
]

const extraParams = computed<Record<string, unknown>>(() => {
  const filter: Record<string, unknown> = {}
  const op: Record<string, string> = {}
  if (activeCategory.value) {
    filter.category = activeCategory.value
    op.category = '='
  }
  if (filterType.value) {
    filter.mimetype = filterType.value
    op.mimetype = 'LIKE'
  }
  if (Object.keys(filter).length === 0) return {}
  return { filter: JSON.stringify(filter), op: JSON.stringify(op) }
})

function setCategory(value: string) {
  activeCategory.value = value
}
function setFilterType(value: string) {
  filterTypeOpen.value = false
  filterType.value = value
}
function onFilterDocClick(e: MouseEvent) {
  if (filterTypeOpen.value && filterTypeRef.value && !filterTypeRef.value.contains(e.target as Node)) {
    filterTypeOpen.value = false
  }
}
onMounted(() => document.addEventListener('click', onFilterDocClick))
onBeforeUnmount(() => document.removeEventListener('click', onFilterDocClick))

function openEditSelected() {
  if (selected.value.length === 1) openEdit(selected.value[0])
}

const searchFields: SearchField[] = [
  { field: 'filename', title: '文件名' },
  {
    field: 'category', title: '分类', type: 'select',
    options: categoryOptions.value.map((c) => ({ label: c.label, value: c.value }))
  },
  { field: 'mimetype', title: 'MIME' },
  { field: 'createtime', title: '上传时间', type: 'daterange' }
]

function isImage(row: Record<string, any>): boolean {
  return String(row.mimetype || '').startsWith('image/')
}
function categoryLabel(value: string): string {
  return categoryOptions.value.find((c) => c.value === value)?.label || value || '-'
}

function openUpload() {
  uploadCategory.value = ''
  uploadModel.value = []
  uploadVisible.value = true
}
function onUploadModel() {
  // FaUpload 上传完成后立即刷新列表，稍作延迟等待多个文件全部完成
  window.setTimeout(() => tableRef.value?.refresh(), 300)
}
function closeUpload() {
  uploadVisible.value = false
  tableRef.value?.refresh()
}

function openEdit(row: AttachmentRow) {
  editId.value = row.id
  editForm.filename = row.filename || ''
  editForm.category = row.category || ''
  editForm.extparam = row.extparam || ''
  editVisible.value = true
}
async function saveEdit() {
  if (!editForm.filename.trim()) {
    toast.error('文件名不能为空')
    return
  }
  try {
    await generalApi.editAttachment(editId.value, {
      filename: editForm.filename.trim(), category: editForm.category, extparam: editForm.extparam.trim()
    })
    toast.success('保存成功')
    editVisible.value = false
    tableRef.value?.refresh()
  } catch {
    /* handled */
  }
}

function askDelete(targets: AttachmentRow[]) {
  if (!targets.length) return
  pendingIds.value = targets.map((r) => r.id)
  confirmMessage.value = targets.length === 1
    ? `确定要删除附件「${targets[0].filename}」吗？`
    : `确定要删除选中的 ${targets.length} 个附件吗？`
  confirmVisible.value = true
}
async function doDelete() {
  if (!pendingIds.value.length) return
  busy.value = true
  try {
    await generalApi.delAttachments(pendingIds.value)
    toast.success('删除成功')
    confirmVisible.value = false
    tableRef.value?.refresh()
  } catch {
    /* handled */
  } finally {
    busy.value = false
  }
}

function openClassify() {
  if (selected.value.length === 0) return
  classifyTarget.value = ''
  classifyVisible.value = true
}
async function doClassify() {
  try {
    await generalApi.classifyAttachments(selected.value.map((r) => r.id), classifyTarget.value)
    toast.success('移动成功')
    classifyVisible.value = false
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
        <div class="panel-lead"><em>附件管理</em>主要用于管理上传到服务器或第三方存储的数据</div>
        <ul class="nav nav-tabs modra-attachment-tabs">
          <li :class="{ active: activeCategory === '' }">
            <a href="#t-all" @click.prevent="setCategory('')">全部</a>
          </li>
          <li v-for="c in categoryOptions" :key="c.value" :class="{ active: activeCategory === c.value }">
            <a :href="`#t-${c.value}`" @click.prevent="setCategory(c.value)">{{ c.label }}</a>
          </li>
          <li ref="filterTypeRef" class="pull-right dropdown filter-type" :class="{ open: filterTypeOpen }">
            <a href="#" class="dropdown-toggle" @click.prevent.stop="filterTypeOpen = !filterTypeOpen">
              <i class="fa fa-filter" /> 筛选类型
            </a>
            <ul class="dropdown-menu text-left" role="menu">
              <li v-for="t in filterTypes" :key="t.value" :class="{ active: filterType === t.value }">
                <a href="#" @click.prevent="setFilterType(t.value)">{{ t.label }}</a>
              </li>
            </ul>
          </li>
        </ul>
      </div>
      <div class="panel-body">
        <div class="widget-body no-padding">
          <FaTable
            ref="tableRef"
            url="/general/attachment/index"
            :columns="columns"
            :search-fields="searchFields"
            :extra-params="extraParams"
            quick-search
            default-sort="id"
            default-order="desc"
            @selection-change="selected = $event as AttachmentRow[]"
          >
            <template #toolbar>
              <button type="button" class="btn btn-primary btn-refresh" title="刷新" @click="tableRef?.refresh()">
                <i class="fa fa-refresh" />
              </button>
              <button v-if="canEdit" type="button" class="btn btn-success btn-add" title="添加" @click="openUpload">
                <i class="fa fa-plus" /> 添加
              </button>
              <button v-if="canEdit" type="button" class="btn btn-success btn-edit" title="编辑" :disabled="selected.length !== 1" @click="openEditSelected">
                <i class="fa fa-pencil" /> 编辑
              </button>
              <button v-if="canDel" type="button" class="btn btn-danger btn-del" title="删除" :disabled="selected.length === 0" @click="askDelete(selected)">
                <i class="fa fa-trash" /> 删除
              </button>
              <button v-if="canEdit" type="button" class="btn btn-info btn-classify" title="移动分类" :disabled="selected.length === 0" @click="openClassify">
                <i class="fa fa-arrow-right" /> 移动分类
              </button>
            </template>
            <template #preview="{ row }">
              <a :href="assetUrl(row.url)" target="_blank" rel="noopener">
                <img v-if="isImage(row)" :src="assetUrl(row.url)" class="modra-attachment-preview" alt="">
                <i v-else class="fa fa-file-o fa-2x text-muted" />
              </a>
            </template>
            <template #filename="{ row }">
              <div class="modra-attachment-name">
                <a :href="assetUrl(row.url)" target="_blank" rel="noopener">{{ row.filename }}</a>
              </div>
            </template>
            <template #category="{ row }">
              <span v-if="row.category" class="label label-info">{{ categoryLabel(row.category) }}</span>
              <span v-else class="text-muted">未归类</span>
            </template>
            <template #operate="{ row }">
              <button v-if="canEdit" type="button" class="btn btn-xs btn-success" title="编辑" @click="openEdit(row as AttachmentRow)">
                <i class="fa fa-pencil" />
              </button>
              <button v-if="canDel" type="button" class="btn btn-xs btn-danger" title="删除" @click="askDelete([row as AttachmentRow])">
                <i class="fa fa-trash" />
              </button>
            </template>
          </FaTable>
        </div>
      </div>
    </div>

    <FaDialog v-model="uploadVisible" title="上传附件" :width="800"
      :height="600" @close="closeUpload">
      <div class="form-horizontal">
        <div class="form-group">
          <label class="control-label col-xs-12 col-sm-2">分类：</label>
          <div class="col-xs-12 col-sm-8">
            <select v-model="uploadCategory" class="form-control">
              <option value="">未分类</option>
              <option v-for="c in categoryOptions" :key="c.value" :value="c.value">{{ c.label }}</option>
            </select>
          </div>
        </div>
        <div class="form-group">
          <label class="control-label col-xs-12 col-sm-2">文件：</label>
          <div class="col-xs-12 col-sm-8">
            <FaUpload v-model="uploadModel" multiple @update:model-value="onUploadModel" />
            <span class="help-block">支持图片、压缩包、音视频等；单文件不超过 10MB。选择后立即上传。</span>
          </div>
        </div>
      </div>
      <template #footer>
        <button type="button" class="btn btn-primary btn-embossed" @click="closeUpload">完成</button>
      </template>
    </FaDialog>

    <FaDialog v-model="editVisible" title="编辑附件" :width="800"
      :height="600">
      <div class="form-horizontal">
        <div class="form-group">
          <label class="control-label col-xs-12 col-sm-2">文件名：</label>
          <div class="col-xs-12 col-sm-8">
            <input v-model="editForm.filename" type="text" class="form-control" maxlength="100">
          </div>
        </div>
        <div class="form-group">
          <label class="control-label col-xs-12 col-sm-2">分类：</label>
          <div class="col-xs-12 col-sm-8">
            <select v-model="editForm.category" class="form-control">
              <option value="">未分类</option>
              <option v-for="c in categoryOptions" :key="c.value" :value="c.value">{{ c.label }}</option>
            </select>
          </div>
        </div>
        <div class="form-group">
          <label class="control-label col-xs-12 col-sm-2">透传数据：</label>
          <div class="col-xs-12 col-sm-8">
            <input v-model="editForm.extparam" type="text" class="form-control" maxlength="255">
          </div>
        </div>
      </div>
      <template #footer>
        <button type="button" class="btn btn-primary btn-embossed" @click="saveEdit">保存</button>
        <button type="button" class="btn btn-default btn-embossed" @click="editVisible = false">取消</button>
      </template>
    </FaDialog>

    <FaDialog v-model="classifyVisible" title="移动分类" :width="480">
      <div class="form-horizontal">
        <div class="form-group">
          <label class="control-label col-xs-12 col-sm-3">目标分类：</label>
          <div class="col-xs-12 col-sm-8">
            <select v-model="classifyTarget" class="form-control">
              <option value="">未分类</option>
              <option v-for="c in categoryOptions" :key="c.value" :value="c.value">{{ c.label }}</option>
            </select>
          </div>
        </div>
      </div>
      <template #footer>
        <button type="button" class="btn btn-primary btn-embossed" @click="doClassify">确定</button>
        <button type="button" class="btn btn-default btn-embossed" @click="classifyVisible = false">取消</button>
      </template>
    </FaDialog>

    <FaConfirm v-model="confirmVisible" :message="confirmMessage" :loading="busy" @confirm="doDelete" />
  </div>
</template>
