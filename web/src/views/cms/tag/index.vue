<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import FaTable, { type FaColumn } from '@/components/FaTable/index.vue'
import FaDialog from '@/components/FaDialog/index.vue'
import FaConfirm from '@/components/FaConfirm/index.vue'
import cmsApi, { type CmsTag, type TagPayload } from '@/api/cms'
import { useAuthStore } from '@/stores/auth'
import { toast } from '@/utils/toast'

const auth = useAuthStore()
const tableRef = ref<InstanceType<typeof FaTable> | null>(null)
const selected = ref<CmsTag[]>([])

const formVisible = ref(false)
const editingId = ref<number | null>(null)
const saving = ref(false)
const error = ref('')
const form = reactive<TagPayload>({ name: '', seotitle: '', keywords: '', description: '', autolink: 0, status: 'normal' })

const confirmVisible = ref(false)
const confirmMessage = ref('')
const pendingIds = ref<number[]>([])
const busy = ref(false)

const canAdd = computed(() => auth.hasAuth('cms/tag/add'))
const canEdit = computed(() => auth.hasAuth('cms/tag/edit'))
const canMulti = computed(() => auth.hasAuth('cms/tag/multi'))
const canDel = computed(() => auth.hasAuth('cms/tag/del'))

const columns: FaColumn[] = [
  { field: 'id', title: 'ID', width: 70 },
  { field: 'name', title: '标签名称', width: 180 },
  { field: 'nums', title: '文档数量', width: 90 },
  { field: 'seotitle', title: 'SEO标题' },
  { field: 'autolink', title: '自动内链', slot: 'autolink', width: 90 },
  { field: 'status', title: '状态', slot: 'status', width: 80 },
  { field: 'createtime', title: '创建时间', width: 170 },
  { field: 'operate', title: '操作', slot: 'operate', width: 160 }
]

function openAdd() {
  editingId.value = null
  Object.assign(form, { name: '', seotitle: '', keywords: '', description: '', autolink: 0, status: 'normal' })
  error.value = ''
  formVisible.value = true
}
function openEdit(row: CmsTag) {
  editingId.value = row.id
  Object.assign(form, {
    name: row.name || '', seotitle: row.seotitle || '', keywords: row.keywords || '',
    description: row.description || '', autolink: Number(row.autolink || 0), status: row.status || 'normal'
  })
  error.value = ''
  formVisible.value = true
}
async function submit() {
  error.value = ''
  if (!form.name.trim()) {
    error.value = '请填写标签名称'
    return
  }
  saving.value = true
  try {
    if (editingId.value !== null) await cmsApi.editTag(editingId.value, { ...form })
    else await cmsApi.addTag({ ...form })
    toast.success('保存成功')
    formVisible.value = false
    tableRef.value?.refresh()
  } catch (e) {
    error.value = (e as { message?: string }).message || '保存失败'
  } finally {
    saving.value = false
  }
}
function askDelete(rows: CmsTag[]) {
  if (rows.length === 0) return
  pendingIds.value = rows.map((r) => r.id)
  confirmMessage.value = `确定要删除标签「${rows.map((r) => r.name).join('、')}」吗？关联关系会一并清理。`
  confirmVisible.value = true
}
async function doDelete() {
  busy.value = true
  try {
    await cmsApi.deleteTags(pendingIds.value)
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
    await cmsApi.multiTags(selected.value.map((r) => r.id), `status=${status}`)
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
        <div class="panel-lead"><em>标签管理</em>标签会在保存内容时自动维护</div>
      </div>
      <div class="panel-body">
        <div class="widget-body no-padding">
          <FaTable
            ref="tableRef"
            url="/cms/tag/index"
            :columns="columns"
            quick-search
            @selection-change="selected = $event as CmsTag[]"
          >
            <template #toolbar>
              <button type="button" class="btn btn-primary btn-refresh" @click="tableRef?.refresh()">
                <i class="fa fa-refresh" />
              </button>
              <button v-if="canAdd" type="button" class="btn btn-success" @click="openAdd">
                <i class="fa fa-plus" /> 添加标签
              </button>
              <button v-if="canMulti" type="button" class="btn btn-default" :disabled="selected.length === 0" @click="batchStatus('normal')">
                设为正常
              </button>
              <button v-if="canMulti" type="button" class="btn btn-default" :disabled="selected.length === 0" @click="batchStatus('hidden')">
                设为隐藏
              </button>
              <button v-if="canDel" type="button" class="btn btn-danger" :disabled="selected.length === 0" @click="askDelete(selected)">
                <i class="fa fa-trash" /> 删除
              </button>
            </template>
            <template #autolink="{ row }">
              <span :class="row.autolink ? 'text-success' : 'text-muted'">{{ row.autolink ? '是' : '否' }}</span>
            </template>
            <template #status="{ row }">
              <span>{{ row.status === 'normal' ? '正常' : '隐藏' }}</span>
            </template>
            <template #operate="{ row }">
              <button v-if="canEdit" type="button" class="btn btn-xs btn-success" title="编辑" @click="openEdit(row as CmsTag)">
                <i class="fa fa-pencil" />
              </button>
              <button v-if="canDel" type="button" class="btn btn-xs btn-danger" title="删除" @click="askDelete([row as CmsTag])">
                <i class="fa fa-trash" />
              </button>
            </template>
          </FaTable>
        </div>
      </div>
    </div>

    <FaDialog v-model="formVisible" :title="editingId !== null ? '编辑标签' : '添加标签'" :width="620">
      <form class="form-horizontal" @submit.prevent="submit">
        <div class="form-group">
          <label class="control-label col-sm-3"><span class="text-danger">*</span> 标签名称</label>
          <div class="col-sm-8"><input v-model="form.name" type="text" class="form-control" maxlength="50"></div>
        </div>
        <div class="form-group">
          <label class="control-label col-sm-3">SEO标题</label>
          <div class="col-sm-8"><input v-model="form.seotitle" type="text" class="form-control" maxlength="100"></div>
        </div>
        <div class="form-group">
          <label class="control-label col-sm-3">关键字</label>
          <div class="col-sm-8"><input v-model="form.keywords" type="text" class="form-control" maxlength="255"></div>
        </div>
        <div class="form-group">
          <label class="control-label col-sm-3">描述</label>
          <div class="col-sm-8"><textarea v-model="form.description" class="form-control" rows="2" maxlength="255" /></div>
        </div>
        <div class="form-group">
          <label class="control-label col-sm-3">状态</label>
          <div class="col-sm-8">
            <select v-model="form.status" class="form-control">
              <option value="normal">正常</option>
              <option value="hidden">隐藏</option>
            </select>
          </div>
        </div>
        <div class="form-group">
          <label class="control-label col-sm-3">自动内链</label>
          <div class="col-sm-8">
            <label class="checkbox-inline"><input v-model="form.autolink" type="checkbox" :true-value="1" :false-value="0"> 启用</label>
          </div>
        </div>
        <div v-if="error" class="alert alert-danger">{{ error }}</div>
      </form>
      <template #footer>
        <button type="button" class="btn btn-primary btn-embossed" :disabled="saving" @click="submit">{{ saving ? '保存中...' : '确定' }}</button>
        <button type="button" class="btn btn-default btn-embossed" :disabled="saving" @click="formVisible = false">取消</button>
      </template>
    </FaDialog>

    <FaConfirm v-model="confirmVisible" :message="confirmMessage" :loading="busy" @confirm="doDelete" />
  </div>
</template>
