<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import FaTable, { type FaColumn } from '@/components/FaTable/index.vue'
import FaConfirm from '@/components/FaConfirm/index.vue'
import FaSwitch from '@/components/FaSwitch/index.vue'
import RuleFormDialog from './RuleFormDialog.vue'
import { authApi, type RuleRow } from '@/api/auth'
import { refreshMenuAndRoutes } from '@/router'
import { useAuthStore } from '@/stores/auth'
import { toast } from '@/utils/toast'

const auth = useAuthStore()
const tableRef = ref<InstanceType<typeof FaTable> | null>(null)
const rows = ref<RuleRow[]>([])
const selected = ref<RuleRow[]>([])
const dialogVisible = ref(false)
const editingId = ref<number | null>(null)
const confirmVisible = ref(false)
const confirmMessage = ref('')
const pendingIds = ref<number[]>([])
const busy = ref(false)
const dragId = ref<number | null>(null)
const moreOpen = ref(false)
const moreRef = ref<HTMLElement | null>(null)
const treeExpanded = ref(false)

const isSuper = computed(() => auth.isSuperAdmin)

const columns: FaColumn[] = [
  { field: 'id', title: 'ID', width: 60, sortable: true },
  { field: 'title', title: '标题', slot: 'title', width: 260, align: 'left' },
  { field: 'icon', title: '图标', slot: 'icon', width: 70 },
  { field: 'name', title: '名称', align: 'left' },
  { field: 'weigh', title: '权重', width: 70 },
  { field: 'status', title: '状态', slot: 'status', width: 100 },
  { field: 'ismenu', title: '是否菜单', slot: 'ismenu', width: 90 },
  { field: 'operate', title: '操作', slot: 'operate', width: 160 }
]

function onDocClick(e: MouseEvent) {
  if (moreOpen.value && moreRef.value && !moreRef.value.contains(e.target as Node)) {
    moreOpen.value = false
  }
}
onMounted(() => document.addEventListener('click', onDocClick))
onBeforeUnmount(() => document.removeEventListener('click', onDocClick))

function toggleAllTree() {
  if (treeExpanded.value) tableRef.value?.collapseAll()
  else tableRef.value?.expandAll()
  treeExpanded.value = !treeExpanded.value
}

function onLoaded(list: Record<string, any>[]) {
  rows.value = list as RuleRow[]
}

function findNode(list: RuleRow[], id: number): RuleRow | null {
  for (const n of list) {
    if (n.id === id) return n
    const sub = findNode(n.children || [], id)
    if (sub) return sub
  }
  return null
}

function siblingsOf(row: RuleRow): RuleRow[] {
  if (row.pid === 0) return rows.value
  const parent = findNode(rows.value, row.pid)
  return parent?.children || []
}

function openAdd() {
  editingId.value = null
  dialogVisible.value = true
}
function openEdit(row?: RuleRow) {
  const target = row || selected.value[0]
  if (!target) return
  editingId.value = target.id
  dialogVisible.value = true
}

function askDelete(targets: RuleRow[]) {
  if (targets.length === 0) return
  pendingIds.value = targets.map((r) => r.id)
  confirmMessage.value = targets.length === 1
    ? `确定要删除规则「${targets[0].title}」吗？\n其所有子节点也会被一并删除。`
    : `确定要删除选中的 ${targets.length} 条规则吗？\n其所有子节点也会被一并删除。`
  confirmVisible.value = true
}

async function doDelete() {
  if (pendingIds.value.length === 0) return
  busy.value = true
  try {
    await authApi.delRules(pendingIds.value)
    toast.success('删除成功')
    confirmVisible.value = false
    tableRef.value?.refresh()
    await refreshMenuAndRoutes()
  } catch {
    /* handled */
  } finally {
    busy.value = false
  }
}

async function toggleIsMenu(row: RuleRow, value: boolean) {
  try {
    await authApi.ruleMulti([row.id], `ismenu=${value ? 1 : 0}`)
    toast.success('更新成功')
    tableRef.value?.refresh()
    await refreshMenuAndRoutes()
  } catch {
    /* handled */
  }
}

async function batchStatus(status: 'normal' | 'hidden') {
  moreOpen.value = false
  if (selected.value.length === 0) return
  busy.value = true
  try {
    await authApi.ruleMulti(selected.value.map((r) => r.id), `status=${status}`)
    toast.success('更新成功')
    tableRef.value?.refresh()
    await refreshMenuAndRoutes()
  } catch {
    /* handled */
  } finally {
    busy.value = false
  }
}

async function onSaved() {
  tableRef.value?.refresh()
  await refreshMenuAndRoutes()
}

function onDragStart(e: DragEvent, row: RuleRow) {
  if (!isSuper.value) return
  dragId.value = row.id
  e.dataTransfer?.setData('text/plain', String(row.id))
  if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move'
}

async function onDrop(e: DragEvent, target: RuleRow) {
  const id = dragId.value ?? Number(e.dataTransfer?.getData('text/plain'))
  dragId.value = null
  if (!id || id === target.id) return
  const siblings = siblingsOf(target)
  const source = siblings.find((s) => s.id === id)
  if (!source || source.pid !== target.pid) {
    toast.warning('只能在同父级节点之间拖拽排序')
    return
  }
  const ids = siblings.map((s) => s.id)
  ids.splice(ids.indexOf(id), 1)
  ids.splice(ids.indexOf(target.id), 0, id)
  try {
    await authApi.weigh({
      table: 'auth_rule', ids: ids.join(','), field: 'weigh', pk: 'id', pid: target.pid, orderway: 'desc'
    })
    toast.success('排序已保存')
    tableRef.value?.refresh()
    await refreshMenuAndRoutes()
  } catch {
    /* handled */
  }
}
</script>

<template>
  <div class="modra-page">
    <div class="panel panel-default panel-intro">
      <div class="panel-heading">
        <div class="panel-lead"><em>菜单规则</em>菜单规则通常对应一个控制器的方法,同时菜单栏数据也从规则中获取</div>
      </div>
      <div class="panel-body">
        <div class="widget-body no-padding">
          <FaTable
            ref="tableRef"
            url="/auth/rule/index"
            :columns="columns"
            :pagination="false"
            tree
            default-sort="id"
            default-order="asc"
            @loaded="onLoaded"
            @selection-change="selected = $event as RuleRow[]"
          >
            <template #toolbar>
              <button type="button" class="btn btn-primary btn-refresh" title="刷新" @click="tableRef?.refresh()">
                <i class="fa fa-refresh" />
              </button>
              <button type="button" class="btn btn-success btn-add" title="添加" @click="openAdd">
                <i class="fa fa-plus" /> 添加
              </button>
              <button type="button" class="btn btn-success btn-edit" title="编辑" :disabled="selected.length !== 1" @click="openEdit()">
                <i class="fa fa-pencil" /> 编辑
              </button>
              <button type="button" class="btn btn-danger btn-del" title="删除" :disabled="selected.length === 0" @click="askDelete(selected)">
                <i class="fa fa-trash" /> 删除
              </button>
              <div ref="moreRef" class="dropdown btn-group" :class="{ open: moreOpen }">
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
            <template #title="{ row, depth, expanded, hasChildren, toggleExpand }">
              <span class="modra-rule-title" :style="{ paddingLeft: Number(depth) * 18 + 'px' }">
                <a
                  href="#"
                  class="modra-rule-link"
                  :class="{ 'text-primary': hasChildren || Number(row.ismenu) === 1 }"
                  @click.prevent="hasChildren ? toggleExpand(row) : openEdit(row as RuleRow)"
                >
                  <i v-if="hasChildren" class="fa" :class="expanded ? 'fa-caret-down' : 'fa-caret-right'" />
                  {{ row.title }}
                </a>
              </span>
            </template>
            <template #icon="{ row }">
              <i :class="row.icon || 'fa fa-circle-o'" />
            </template>
            <template #status="{ row }">
              <span :class="row.status === 'normal' ? 'text-success' : 'text-gray'">
                <i class="fa fa-circle" /> {{ row.status === 'normal' ? '正常' : '隐藏' }}
              </span>
            </template>
            <template #ismenu="{ row }">
              <FaSwitch :model-value="row.ismenu === 1" @update:model-value="toggleIsMenu(row as RuleRow, $event)" />
            </template>
            <template #operate="{ row }">
              <span
                v-if="isSuper"
                class="btn btn-xs btn-primary btn-dragsort"
                title="拖动进行排序"
                draggable="true"
                @dragstart="onDragStart($event, row as RuleRow)"
                @dragover.prevent
                @drop.prevent="onDrop($event, row as RuleRow)"
              >
                <i class="fa fa-arrows" />
              </span>
              <button type="button" class="btn btn-xs btn-success" title="编辑" @click="openEdit(row as RuleRow)">
                <i class="fa fa-pencil" />
              </button>
              <button type="button" class="btn btn-xs btn-danger" title="删除" @click="askDelete([row as RuleRow])">
                <i class="fa fa-trash" />
              </button>
            </template>
          </FaTable>
        </div>
      </div>
    </div>
    <RuleFormDialog v-model="dialogVisible" :rule-id="editingId" @saved="onSaved" />
    <FaConfirm v-model="confirmVisible" :message="confirmMessage" :loading="busy" @confirm="doDelete" />
  </div>
</template>
