<script setup lang="ts">
import { computed, ref } from 'vue'
import FaTable, { type FaColumn } from '@/components/FaTable/index.vue'
import FaConfirm from '@/components/FaConfirm/index.vue'
import GroupFormDialog from './GroupFormDialog.vue'
import { authApi, type GroupRow } from '@/api/auth'
import { refreshMenuAndRoutes } from '@/router'
import { useAuthStore } from '@/stores/auth'
import { toast } from '@/utils/toast'

const auth = useAuthStore()
const tableRef = ref<InstanceType<typeof FaTable> | null>(null)
const groups = ref<GroupRow[]>([])
const selected = ref<GroupRow[]>([])
const dialogVisible = ref(false)
const editingId = ref<number | null>(null)
const confirmVisible = ref(false)
const confirmMessage = ref('')
const pendingIds = ref<number[]>([])
const deleting = ref(false)

const ownGroups = computed(() => auth.admin?.group_ids || [])
const canAdd = computed(() => auth.hasAuth('auth/group/add'))
const canEdit = computed(() => auth.hasAuth('auth/group/edit'))
const canDel = computed(() => auth.hasAuth('auth/group/del'))

const columns: FaColumn[] = [
  { field: 'id', title: 'ID', width: 80 },
  { field: 'pid', title: '父级', width: 100 },
  { field: 'name', title: '名称', slot: 'name', align: 'left' },
  { field: 'status', title: '状态', slot: 'status', width: 120 },
  { field: 'operate', title: '操作', slot: 'operate', width: 150 }
]

function selectable(row: Record<string, any>): boolean {
  return !ownGroups.value.includes(Number(row.id))
}

function openAdd() {
  editingId.value = null
  dialogVisible.value = true
}
function openEdit(row?: GroupRow) {
  const target = row || selected.value[0]
  if (!target) return
  editingId.value = target.id
  dialogVisible.value = true
}
function askDeleteSelected() {
  if (selected.value.length === 0) return
  pendingIds.value = selected.value.map((r) => r.id)
  confirmMessage.value = `确定要删除选中的 ${pendingIds.value.length} 个角色组吗？`
  confirmVisible.value = true
}
function askDeleteRow(row: GroupRow) {
  pendingIds.value = [row.id]
  confirmMessage.value = `确定要删除角色组「${row.name}」吗？\n删除前请确认其下没有子角色组与管理员。`
  confirmVisible.value = true
}
async function doDelete() {
  if (pendingIds.value.length === 0) return
  deleting.value = true
  try {
    await authApi.delGroups(pendingIds.value)
    toast.success('删除成功')
    confirmVisible.value = false
    tableRef.value?.refresh()
    void refreshMenuAndRoutes()
  } catch {
    /* 错误已由拦截器提示 */
  } finally {
    deleting.value = false
  }
}
async function onSaved() {
  tableRef.value?.refresh()
  try {
    await refreshMenuAndRoutes()
  } catch {
    /* ignore */
  }
}
function onLoaded(list: Record<string, any>[]) {
  groups.value = list as GroupRow[]
}

function prefixOf(row: GroupRow): string {
  const list = groups.value
  const level = Number((row as unknown as { level?: number }).level || 0)
  if (level <= 0) return ''
  const sibs = list.filter((g) => g.pid === row.pid)
  const idx = sibs.findIndex((g) => g.id === row.id)
  let prefix = ''
  const chain: GroupRow[] = []
  let cur = list.find((g) => g.id === row.pid)
  while (cur && Number((cur as unknown as { level?: number }).level || 0) > 0) {
    chain.unshift(cur)
    cur = list.find((g) => g.id === cur!.pid)
  }
  for (const anc of chain) {
    const asibs = list.filter((g) => g.pid === anc.pid)
    const ai = asibs.findIndex((g) => g.id === anc.id)
    prefix += ai >= 0 && ai < asibs.length - 1 ? '│ ' : '　'
  }
  prefix += idx >= 0 && idx < sibs.length - 1 ? '├ ' : '└ '
  return prefix
}
</script>

<template>
  <div class="modra-page">
    <div class="panel panel-default panel-intro">
      <div class="panel-heading">
        <div class="panel-lead"><em>角色组</em>角色组可以有多个,角色有上下级层级关系,如果子角色有角色组和管理员的权限则可以派生属于自己组别的下级角色组或管理员</div>
      </div>
      <div class="panel-body">
        <div class="widget-body no-padding">
          <FaTable
            ref="tableRef"
            url="/auth/group/index"
            :columns="columns"
            :pagination="false"
            :selectable="selectable"
            default-sort="id"
            default-order="asc"
            @selection-change="selected = $event as GroupRow[]"
            @loaded="onLoaded"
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
            <template #name="{ row }">
              <span class="modra-tree-prefix">{{ prefixOf(row as GroupRow) }}</span>{{ row.name }}
            </template>
            <template #status="{ row }">
              <span :class="row.status === 'normal' ? 'text-success' : 'text-gray'">
                <i class="fa fa-circle" /> {{ row.status === 'normal' ? '正常' : '隐藏' }}
              </span>
            </template>
            <template #operate="{ row }">
              <template v-if="!ownGroups.includes(Number(row.id))">
                <button v-if="canEdit" type="button" class="btn btn-xs btn-success" title="编辑" @click="openEdit(row as GroupRow)">
                  <i class="fa fa-pencil" />
                </button>
                <button v-if="canDel" type="button" class="btn btn-xs btn-danger" title="删除" @click="askDeleteRow(row as GroupRow)">
                  <i class="fa fa-trash" />
                </button>
              </template>
              <span v-else class="text-muted">当前所属</span>
            </template>
          </FaTable>
        </div>
      </div>
    </div>
    <GroupFormDialog v-model="dialogVisible" :group-id="editingId" :groups="groups" @saved="onSaved" />
    <FaConfirm v-model="confirmVisible" :message="confirmMessage" :loading="deleting" @confirm="doDelete" />
  </div>
</template>
