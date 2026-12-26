<script setup lang="ts">
import { computed, ref } from 'vue'
import FaTable, { type FaColumn } from '@/components/FaTable/index.vue'
import FaConfirm from '@/components/FaConfirm/index.vue'
import UserGroupDialog from './UserGroupDialog.vue'
import { userApi, type UserGroupRow } from '@/api/user'
import type { SearchField } from '@/components/FaCommonSearch/index.vue'
import { useAuthStore } from '@/stores/auth'
import { formatDateTime } from '@/utils/format'
import { toast } from '@/utils/toast'

const auth = useAuthStore()
const tableRef = ref<InstanceType<typeof FaTable> | null>(null)
const selected = ref<UserGroupRow[]>([])
const confirmVisible = ref(false)
const confirmMessage = ref('')
const pendingIds = ref<number[]>([])
const busy = ref(false)
const dialogVisible = ref(false)
const editingId = ref<number | null>(null)
const moreOpen = ref(false)

const canAdd = computed(() => auth.hasAuth('user/group/add'))
const canEdit = computed(() => auth.hasAuth('user/group/edit'))
const canDel = computed(() => auth.hasAuth('user/group/del'))
const canMulti = computed(() => auth.hasAuth('user/group/multi'))

const columns: FaColumn[] = [
  { field: 'id', title: 'Id', width: 80, sortable: true },
  { field: 'name', title: '组名', align: 'left' },
  { field: 'createtime', title: '添加时间', width: 200, sortable: true, formatter: (row) => formatDateTime(row.createtime as number | null) },
  { field: 'updatetime', title: '更新时间', width: 200, sortable: true, formatter: (row) => formatDateTime(row.updatetime as number | null) },
  { field: 'status', title: '状态', slot: 'status', width: 120 },
  { field: 'operate', title: '操作', slot: 'operate', width: 130 }
]

const searchFields: SearchField[] = [
  { field: 'name', title: '名称' },
  {
    field: 'status', title: '状态', type: 'select',
    options: [{ label: '正常', value: 'normal' }, { label: '隐藏', value: 'hidden' }]
  }
]

function openAdd() {
  editingId.value = null
  dialogVisible.value = true
}
function openEdit(row?: UserGroupRow) {
  const target = row || selected.value[0]
  if (!target) return
  editingId.value = target.id
  dialogVisible.value = true
}
function askDelete(targets: UserGroupRow[]) {
  if (!targets.length) return
  pendingIds.value = targets.map((r) => r.id)
  confirmMessage.value = targets.length === 1
    ? `确定要删除会员组「${targets[0].name}」吗？`
    : `确定要删除选中的 ${targets.length} 个会员组吗？`
  confirmVisible.value = true
}
async function doDelete() {
  if (!pendingIds.value.length) return
  busy.value = true
  try {
    await userApi.delUserGroups(pendingIds.value)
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
  moreOpen.value = false
  if (selected.value.length === 0) return
  busy.value = true
  try {
    await userApi.multiUserGroups(selected.value.map((r) => r.id), status)
    toast.success('更新成功')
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
      <div class="panel-body">
        <div class="widget-body no-padding">
          <FaTable
            ref="tableRef"
            url="/user/group/index"
            :columns="columns"
            :search-fields="searchFields"
            quick-search
            default-sort="id"
            default-order="asc"
            export-name="user-groups"
            @selection-change="selected = $event as UserGroupRow[]"
          >
            <template #toolbar>
              <button type="button" class="btn btn-primary btn-refresh" title="刷新" @click="tableRef?.refresh()">
                <i class="fa fa-refresh" />
              </button>
              <button v-if="canAdd" type="button" class="btn btn-success btn-add" title="添加" @click="openAdd">
                <i class="fa fa-plus" /> 添加
              </button>
              <button v-if="canEdit" type="button" class="btn btn-success btn-edit" title="编辑" :disabled="selected.length !== 1" @click="openEdit()">
                <i class="fa fa-pencil" /> 编辑
              </button>
              <button v-if="canDel" type="button" class="btn btn-danger btn-del" title="删除" :disabled="selected.length === 0" @click="askDelete(selected)">
                <i class="fa fa-trash" /> 删除
              </button>
              <div v-if="canMulti" class="dropdown btn-group" :class="{ open: moreOpen }">
                <button
                  type="button"
                  class="btn btn-primary btn-more dropdown-toggle"
                  :disabled="selected.length === 0 || busy"
                  @click.stop="moreOpen = !moreOpen"
                >
                  <i class="fa fa-cog" /> 更多
                </button>
                <ul class="dropdown-menu text-left" role="menu">
                  <li><a class="btn btn-link" href="#" @click.prevent="batchStatus('normal')"><i class="fa fa-eye" /> 设为正常</a></li>
                  <li><a class="btn btn-link" href="#" @click.prevent="batchStatus('hidden')"><i class="fa fa-eye-slash" /> 设为隐藏</a></li>
                </ul>
              </div>
            </template>
            <template #status="{ row }">
              <span :class="row.status === 'normal' ? 'text-success' : 'text-gray'">
                <i class="fa fa-circle" /> {{ row.status === 'normal' ? '正常' : '隐藏' }}
              </span>
            </template>
            <template #operate="{ row }">
              <button v-if="canEdit" type="button" class="btn btn-xs btn-success" title="编辑" @click="openEdit(row as UserGroupRow)">
                <i class="fa fa-pencil" />
              </button>
              <button v-if="canDel" type="button" class="btn btn-xs btn-danger" title="删除" @click="askDelete([row as UserGroupRow])">
                <i class="fa fa-trash" />
              </button>
            </template>
          </FaTable>
        </div>
      </div>
    </div>
    <UserGroupDialog v-model="dialogVisible" :group-id="editingId" @saved="tableRef?.refresh()" />
    <FaConfirm v-model="confirmVisible" :message="confirmMessage" :loading="busy" @confirm="doDelete" />
  </div>
</template>
