<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import FaTable, { type FaColumn } from '@/components/FaTable/index.vue'
import FaConfirm from '@/components/FaConfirm/index.vue'
import AdminFormDialog from './AdminFormDialog.vue'
import { authApi, type AdminRow } from '@/api/auth'
import type { SearchField } from '@/components/FaCommonSearch/index.vue'
import { useAuthStore } from '@/stores/auth'
import { useTabsStore } from '@/stores/tabs'
import { resetDynamicRoutes } from '@/router'
import { formatDateTime } from '@/utils/format'
import { toast } from '@/utils/toast'

const auth = useAuthStore()
const tabs = useTabsStore()
const router = useRouter()

const tableRef = ref<InstanceType<typeof FaTable> | null>(null)
const selected = ref<AdminRow[]>([])
const dialogVisible = ref(false)
const editingId = ref<number | null>(null)
const confirmVisible = ref(false)
const confirmMessage = ref('')
const pendingIds = ref<number[]>([])
const deleting = ref(false)

const canAdd = computed(() => auth.hasAuth('auth/admin/add'))
const canEdit = computed(() => auth.hasAuth('auth/admin/edit'))
const canDel = computed(() => auth.hasAuth('auth/admin/del'))

const columns: FaColumn[] = [
  { field: 'id', title: 'ID', width: 70, sortable: true },
  { field: 'username', title: '用户名', sortable: true },
  { field: 'nickname', title: '昵称' },
  { field: 'groups_text', title: '所属组别', slot: 'groups' },
  { field: 'email', title: '电子邮箱' },
  { field: 'mobile', title: '手机号' },
  { field: 'status', title: '状态', slot: 'status', width: 90 },
  { field: 'logintime', title: '最后登录', sortable: true, formatter: (row) => formatDateTime(row.logintime as number | null) },
  { field: 'operate', title: '操作', slot: 'operate', width: 110 }
]

const searchFields: SearchField[] = [
  { field: 'username', title: '用户名' },
  { field: 'nickname', title: '昵称' },
  {
    field: 'status', title: '状态', type: 'select',
    options: [{ label: '正常', value: 'normal' }, { label: '隐藏', value: 'hidden' }]
  }
]

function selectable(row: Record<string, any>): boolean {
  return Number(row.id) !== auth.admin?.id
}

function openAdd() {
  editingId.value = null
  dialogVisible.value = true
}
function openEdit(row?: AdminRow) {
  const target = row || selected.value[0]
  if (!target) return
  editingId.value = target.id
  dialogVisible.value = true
}
function askDeleteSelected() {
  if (selected.value.length === 0) return
  pendingIds.value = selected.value.map((r) => r.id)
  confirmMessage.value = `确定要删除选中的 ${pendingIds.value.length} 个管理员吗？`
  confirmVisible.value = true
}
function askDeleteRow(row: AdminRow) {
  pendingIds.value = [row.id]
  confirmMessage.value = `确定要删除管理员「${row.username}」吗？`
  confirmVisible.value = true
}
async function doDelete() {
  if (pendingIds.value.length === 0) return
  deleting.value = true
  try {
    await authApi.delAdmins(pendingIds.value)
    toast.success('删除成功')
    confirmVisible.value = false
    tableRef.value?.refresh()
  } catch {
    /* 错误已由请求拦截器提示 */
  } finally {
    deleting.value = false
  }
}
async function onSaved(payload: { relogin: boolean }) {
  tableRef.value?.refresh()
  if (payload.relogin) {
    toast.warning('登录凭据已修改，请重新登录')
    try {
      await auth.logout()
    } catch {
      /* ignore */
    }
    resetDynamicRoutes()
    tabs.clear()
    await router.replace('/login')
  }
}
</script>

<template>
  <div class="modra-page">
    <div class="panel panel-default panel-intro">
      <div class="panel-heading">
        <div class="panel-lead"><em>管理员管理</em>一个管理员可以有多个角色组,左侧的菜单根据管理员所拥有的权限进行生成</div>
      </div>
      <div class="panel-body">
        <div class="widget-body no-padding">
          <FaTable
            ref="tableRef"
            url="/auth/admin/index"
            :columns="columns"
            :search-fields="searchFields"
            quick-search
            :selectable="selectable"
            default-sort="id"
            default-order="desc"
            @selection-change="selected = $event as AdminRow[]"
          >
            <template #toolbar>
              <button type="button" class="btn btn-primary btn-refresh" title="刷新" @click="tableRef?.refresh()">
                <i class="fa fa-refresh" />
              </button>
              <button v-if="canAdd" type="button" class="btn btn-success btn-add" @click="openAdd">
                <i class="fa fa-plus" /> 添加
              </button>
              <button v-if="canDel" type="button" class="btn btn-danger btn-del" :disabled="selected.length === 0" @click="askDeleteSelected">
                <i class="fa fa-trash" /> 删除
              </button>
            </template>
            <template #groups="{ row }">
              <span v-if="row.groups_text" class="label label-primary">{{ row.groups_text }}</span>
              <span v-else class="text-muted">-</span>
            </template>
            <template #status="{ row }">
              <span :class="row.status === 'normal' ? 'text-success' : 'text-gray'">
                <i class="fa fa-circle" /> {{ row.status === 'normal' ? '正常' : '隐藏' }}
              </span>
            </template>
            <template #operate="{ row }">
              <template v-if="Number(row.id) !== auth.admin?.id">
                <button v-if="canEdit" type="button" class="btn btn-xs btn-success" title="编辑" @click="openEdit(row as AdminRow)">
                  <i class="fa fa-pencil" />
                </button>
                <button v-if="canDel" type="button" class="btn btn-xs btn-danger" title="删除" @click="askDeleteRow(row as AdminRow)">
                  <i class="fa fa-trash" />
                </button>
              </template>
              <span v-else class="text-muted">当前账号</span>
            </template>
          </FaTable>
        </div>
      </div>
    </div>
    <AdminFormDialog v-model="dialogVisible" :admin-id="editingId" @saved="onSaved" />
    <FaConfirm v-model="confirmVisible" :message="confirmMessage" :loading="deleting" @confirm="doDelete" />
  </div>
</template>
