<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import request from '@/api/request'
import FaTable, { type FaColumn } from '@/components/FaTable/index.vue'
import FaConfirm from '@/components/FaConfirm/index.vue'
import CategoryFormDialog from './CategoryFormDialog.vue'
import { generalApi, type CategoryRow } from '@/api/general'
import type { SearchField } from '@/components/FaCommonSearch/index.vue'
import { useAuthStore } from '@/stores/auth'
import { assetUrl } from '@/utils/format'
import { formatFlags } from '@/utils/formatters'
import { toast } from '@/utils/toast'

const auth = useAuthStore()
const tableRef = ref<InstanceType<typeof FaTable> | null>(null)
const rows = ref<CategoryRow[]>([])
const selected = ref<CategoryRow[]>([])
const dialogVisible = ref(false)
const editingId = ref<number | null>(null)
const confirmVisible = ref(false)
const confirmMessage = ref('')
const pendingIds = ref<number[]>([])
const busy = ref(false)
const dragId = ref<number | null>(null)
const activeType = ref('')
const moreOpen = ref(false)
const moreRef = ref<HTMLElement | null>(null)

const canAdd = computed(() => auth.hasAuth('category/add'))
const canEdit = computed(() => auth.hasAuth('category/edit'))
const canDel = computed(() => auth.hasAuth('category/del'))
const canMulti = computed(() => auth.hasAuth('category/multi'))

function onDocClick(e: MouseEvent) {
  if (moreOpen.value && moreRef.value && !moreRef.value.contains(e.target as Node)) {
    moreOpen.value = false
  }
}
onMounted(() => document.addEventListener('click', onDocClick))
onBeforeUnmount(() => document.removeEventListener('click', onDocClick))

const categoryExtraParams = computed<Record<string, unknown>>(() => {
  return activeType.value ? { type: activeType.value } : {}
})

function setType(type: string) {
  activeType.value = type
}

const flagClass: Record<string, string> = { index: 'success', hot: 'warning', recommend: 'danger', 'new': 'info' }

const prefixMap = ref<Record<number, string>>({})
function buildPrefixes(nodes: CategoryRow[], base: string, isRoot: boolean) {
  nodes.forEach((node, idx) => {
    const isLast = idx === nodes.length - 1
    if (isRoot) {
      prefixMap.value[node.id] = ''
    } else {
      prefixMap.value[node.id] = base + (isLast ? '└ ' : '├ ')
    }
    const childBase = isRoot ? '' : base + (isLast ? '　' : '│ ')
    if (node.children?.length) buildPrefixes(node.children, childBase, false)
  })
}

const typeOptions = computed<{ value: string; label: string }[]>(() => {
  const raw = auth.site.categorytype || ''
  try {
    const obj = JSON.parse(raw) as Record<string, string>
    const list = Object.entries(obj).map(([value, label]) => ({ value, label: String(label) }))
    if (list.length) return list
  } catch {
    /* ignore */
  }
  return [{ value: 'page', label: 'Page' }]
})

const columns: FaColumn[] = [
  { field: 'id', title: 'ID', width: 70 },
  { field: 'type', title: '类型', slot: 'type', width: 100 },
  { field: 'name', title: '名称', slot: 'name', width: 240, align: 'left' },
  { field: 'nickname', title: '别名' },
  { field: 'flag', title: '标志', slot: 'flag' },
  { field: 'image', title: '图片', slot: 'image', width: 90 },
  { field: 'weigh', title: '权重', width: 70 },
  { field: 'status', title: '状态', slot: 'status', width: 90 },
  { field: 'operate', title: '操作', slot: 'operate', width: 150 }
]

async function batchStatus(status: 'normal' | 'hidden') {
  moreOpen.value = false
  if (selected.value.length === 0) return
  busy.value = true
  try {
    await generalApi.multiCategories(selected.value.map((r) => r.id), `status=${status}`)
    toast.success('更新成功')
    tableRef.value?.refresh()
  } catch {
    /* handled */
  } finally {
    busy.value = false
  }
}

const searchFields: SearchField[] = [
  { field: 'type', title: '类型', type: 'select', options: typeOptions.value }
]

function onLoaded(list: Record<string, any>[]) {
  rows.value = list as CategoryRow[]
  prefixMap.value = {}
  buildPrefixes(rows.value, '', true)
}

function findNode(list: CategoryRow[], id: number): CategoryRow | null {
  for (const n of list) {
    if (n.id === id) return n
    const sub = findNode(n.children || [], id)
    if (sub) return sub
  }
  return null
}
function siblingsOf(row: CategoryRow): CategoryRow[] {
  if (row.pid === 0) return rows.value
  return findNode(rows.value, row.pid)?.children || []
}

function openAdd() {
  editingId.value = null
  dialogVisible.value = true
}
function openEdit(row?: CategoryRow) {
  const target = row || selected.value[0]
  if (!target) return
  editingId.value = target.id
  dialogVisible.value = true
}
function askDelete(targets: CategoryRow[]) {
  if (!targets.length) return
  pendingIds.value = targets.map((r) => r.id)
  confirmMessage.value = targets.length === 1
    ? `确定要删除分类「${targets[0].name}」吗？`
    : `确定要删除选中的 ${targets.length} 个分类吗？`
  confirmVisible.value = true
}
async function doDelete() {
  if (!pendingIds.value.length) return
  busy.value = true
  try {
    await generalApi.delCategories(pendingIds.value)
    toast.success('删除成功')
    confirmVisible.value = false
    tableRef.value?.refresh()
  } catch {
    /* handled */
  } finally {
    busy.value = false
  }
}
function onSaved() {
  tableRef.value?.refresh()
}

function onDragStart(e: DragEvent, row: CategoryRow) {
  if (!canEdit.value) return
  dragId.value = row.id
  e.dataTransfer?.setData('text/plain', String(row.id))
  if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move'
}
async function onDrop(e: DragEvent, target: CategoryRow) {
  const id = dragId.value ?? Number(e.dataTransfer?.getData('text/plain'))
  dragId.value = null
  if (!id || id === target.id) return
  const siblings = siblingsOf(target)
  const source = siblings.find((s) => s.id === id)
  if (!source || source.pid !== target.pid) {
    toast.warning('只能在同父级分类之间拖拽排序')
    return
  }
  const ids = siblings.map((s) => s.id)
  ids.splice(ids.indexOf(id), 1)
  ids.splice(ids.indexOf(target.id), 0, id)
  try {
    await request.post('/ajax/weigh', { table: 'category', ids: ids.join(','), field: 'weigh', pk: 'id', pid: target.pid, orderway: 'desc' })
    toast.success('排序已保存')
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
        <div class="panel-lead"><em>分类管理</em>分类类型请在常规管理->系统配置->字典配置中添加</div>
        <ul class="nav nav-tabs modra-category-tabs">
          <li :class="{ active: activeType === '' }"><a href="#all" @click.prevent="setType('')">全部</a></li>
          <li v-for="t in typeOptions" :key="t.value" :class="{ active: activeType === t.value }">
            <a :href="`#${t.value}`" @click.prevent="setType(t.value)">{{ t.label }}</a>
          </li>
        </ul>
      </div>
      <div class="panel-body">
        <div class="widget-body no-padding">
          <FaTable
            ref="tableRef"
            url="/category/index"
            :columns="columns"
            :search-fields="searchFields"
            :extra-params="categoryExtraParams"
            quick-search
            :pagination="false"
            tree
            default-expand-all
            default-sort="weigh"
            default-order="desc"
            @loaded="onLoaded"
            @selection-change="selected = $event as CategoryRow[]"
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
              <div v-if="canMulti" ref="moreRef" class="dropdown btn-group" :class="{ open: moreOpen }">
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
            <template #type="{ row }">
              <span class="label label-primary">{{ typeOptions.find((t) => t.value === row.type)?.label || row.type }}</span>
            </template>
            <template #name="{ row, expanded, hasChildren, toggleExpand }">
              <span class="modra-rule-title">
                <a v-if="hasChildren" href="#" class="modra-tree__toggle" @click.prevent.stop="toggleExpand(row)">
                  <i class="fa" :class="expanded ? 'fa-caret-down' : 'fa-caret-right'" />
                </a>
                <span v-else class="modra-tree__toggle-placeholder" />
                <span class="modra-tree-prefix">{{ prefixMap[row.id] || '' }}</span>{{ row.name }}
              </span>
            </template>
            <template #flag="{ row }">
              <span
                v-for="f in String(row.flag || '').split(',').filter(Boolean)"
                :key="f"
                class="label"
                :class="`label-${flagClass[f] || 'default'}`"
                style="margin-right: 4px"
              >
                {{ formatFlags(f) }}
              </span>
            </template>
            <template #image="{ row }">
              <a v-if="row.image" href="javascript:;">
                <img :src="assetUrl(row.image)" class="modra-admin-thumb" alt="">
              </a>
            </template>
            <template #status="{ row }">
              <span :class="row.status === 'normal' ? 'text-success' : 'text-gray'">
                <i class="fa fa-circle" /> {{ row.status === 'normal' ? '正常' : '隐藏' }}
              </span>
            </template>
            <template #operate="{ row }">
              <span
                v-if="canEdit"
                class="btn btn-xs btn-primary btn-dragsort"
                title="拖动进行排序"
                draggable="true"
                @dragstart="onDragStart($event, row as CategoryRow)"
                @dragover.prevent
                @drop.prevent="onDrop($event, row as CategoryRow)"
              >
                <i class="fa fa-arrows" />
              </span>
              <button v-if="canEdit" type="button" class="btn btn-xs btn-success" title="编辑" @click="openEdit(row as CategoryRow)">
                <i class="fa fa-pencil" />
              </button>
              <button v-if="canDel" type="button" class="btn btn-xs btn-danger" title="删除" @click="askDelete([row as CategoryRow])">
                <i class="fa fa-trash" />
              </button>
            </template>
          </FaTable>
        </div>
      </div>
    </div>
    <CategoryFormDialog v-model="dialogVisible" :category-id="editingId" :type-options="typeOptions" @saved="onSaved" />
    <FaConfirm v-model="confirmVisible" :message="confirmMessage" :loading="busy" @confirm="doDelete" />
  </div>
</template>
