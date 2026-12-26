<script setup lang="ts">
import { computed, ref } from 'vue'
import FaTable, { type FaColumn } from '@/components/FaTable/index.vue'
import FaConfirm from '@/components/FaConfirm/index.vue'
import UserRuleDialog from './UserRuleDialog.vue'
import { userApi, type UserRuleRow } from '@/api/user'
import { useAuthStore } from '@/stores/auth'
import { toast } from '@/utils/toast'

const auth = useAuthStore()
const tableRef = ref<InstanceType<typeof FaTable> | null>(null)
const selected = ref<UserRuleRow[]>([])
const confirmVisible = ref(false)
const confirmMessage = ref('')
const pendingIds = ref<number[]>([])
const busy = ref(false)
const dialogVisible = ref(false)
const editingId = ref<number | null>(null)
const moreOpen = ref(false)
const treeExpanded = ref(false)

const canAdd = computed(() => auth.hasAuth('user/rule/add'))
const canEdit = computed(() => auth.hasAuth('user/rule/edit'))
const canDel = computed(() => auth.hasAuth('user/rule/del'))
const canMulti = computed(() => auth.hasAuth('user/rule/multi'))

const columns: FaColumn[] = [
  { field: 'id', title: 'Id', width: 80 },
  { field: 'title', title: '标题', slot: 'title', width: 260, align: 'left' },
  { field: 'name', title: '规则', align: 'left' },
  { field: 'remark', title: '备注' },
  { field: 'weigh', title: '权重', width: 80 },
  { field: 'status', title: '状态', slot: 'status', width: 120 },
  { field: 'operate', title: '操作', slot: 'operate', width: 150 }
]

function toggleAllTree() {
  if (treeExpanded.value) tableRef.value?.collapseAll()
  else tableRef.value?.expandAll()
  treeExpanded.value = !treeExpanded.value
}

function openAdd() {
  editingId.value = null
  dialogVisible.value = true
}
function openEdit(row?: UserRuleRow) {
  const target = row || selected.value[0]
  if (!target) return
  editingId.value = target.id
  dialogVisible.value = true
}
function askDelete(targets: UserRuleRow[]) {
  if (!targets.length) return
  pendingIds.value = targets.map((r) => r.id)
  confirmMessage.value = targets.length === 1
    ? `确定要删除会员规则「${targets[0].title || targets[0].name}」吗？\n其所有子节点也会被一并删除。`
    : `确定要删除选中的 ${targets.length} 条规则吗？\n其所有子节点也会被一并删除。`
  confirmVisible.value = true
}
async function doDelete() {
  if (!pendingIds.value.length) return
  busy.value = true
  try {
    await userApi.delUserRules(pendingIds.value)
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
  if (!selected.value.length) return
  busy.value = true
  try {
    await userApi.multiUserRules(selected.value.map((r) => r.id), `status=${status}`)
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
            url="/user/rule/index"
            :columns="columns"
            :pagination="false"
            tree
            default-sort="id"
            default-order="asc"
            @selection-change="selected = $event as UserRuleRow[]"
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
              <button type="button" class="btn btn-danger btn-toggle-all" @click="toggleAllTree">
                <i class="fa" :class="treeExpanded ? 'fa-minus' : 'fa-plus'" /> {{ treeExpanded ? '收起全部' : '显示全部' }}
              </button>
            </template>
            <template #title="{ row, expanded, hasChildren, toggleExpand }">
              <span class="modra-rule-title">
                <a
                  href="#"
                  class="modra-rule-link"
                  :class="{ 'text-primary': hasChildren }"
                  @click.prevent="hasChildren ? toggleExpand(row) : openEdit(row as UserRuleRow)"
                >
                  <i v-if="hasChildren" class="fa" :class="expanded ? 'fa-caret-down' : 'fa-caret-right'" />
                  {{ row.title || row.name }}
                </a>
              </span>
            </template>
            <template #status="{ row }">
              <span :class="row.status === 'normal' ? 'text-success' : 'text-gray'">
                <i class="fa fa-circle" /> {{ row.status === 'normal' ? '正常' : '隐藏' }}
              </span>
            </template>
            <template #operate="{ row }">
              <button v-if="canEdit" type="button" class="btn btn-xs btn-success" title="编辑" @click="openEdit(row as UserRuleRow)">
                <i class="fa fa-pencil" />
              </button>
              <button v-if="canDel" type="button" class="btn btn-xs btn-danger" title="删除" @click="askDelete([row as UserRuleRow])">
                <i class="fa fa-trash" />
              </button>
            </template>
          </FaTable>
        </div>
      </div>
    </div>
    <UserRuleDialog v-model="dialogVisible" :rule-id="editingId" @saved="tableRef?.refresh()" />
    <FaConfirm v-model="confirmVisible" :message="confirmMessage" :loading="busy" @confirm="doDelete" />
  </div>
</template>
