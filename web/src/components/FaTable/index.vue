<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import request from '@/api/request'
import FaPagination from '@/components/FaPagination/index.vue'
import FaCommonSearch, { type SearchField } from '@/components/FaCommonSearch/index.vue'
import FaExport from '@/components/FaExport/index.vue'
import { buildListParams, loadPageSize, savePageSize } from '@/utils/tableParams'

export interface FaColumn {
  field: string
  title: string
  sortable?: boolean
  width?: string | number
  align?: 'left' | 'center' | 'right'
  formatter?: (row: Record<string, any>) => string
  slot?: string
}
type Row = Record<string, any>
interface DisplayRow {
  row: Row
  depth: number
  hasChildren: boolean
  expanded: boolean
  index: number
}

const props = withDefaults(
  defineProps<{
    url: string
    columns: FaColumn[]
    primaryKey?: string
    pagination?: boolean
    tree?: boolean
    defaultExpandAll?: boolean
    searchFields?: SearchField[]
    quickSearch?: boolean
    showCheckbox?: boolean
    defaultSort?: string
    defaultOrder?: string
    extraParams?: Record<string, unknown>
    selectable?: (row: Row) => boolean
    exportable?: boolean
    exportName?: string
  }>(),
  {
    primaryKey: 'id',
    pagination: true,
    tree: false,
    defaultExpandAll: false,
    searchFields: () => [],
    quickSearch: false,
    showCheckbox: true,
    defaultSort: 'id',
    defaultOrder: 'desc',
    extraParams: () => ({}),
    selectable: () => true,
    exportable: true,
    exportName: ''
  }
)
const emit = defineEmits<{ (e: 'selection-change', rows: Row[]): void; (e: 'loaded', rows: Row[], total: number): void }>()

const rows = ref<Row[]>([])
const total = ref(0)
const loading = ref(false)
const offset = ref(0)
const limit = ref(loadPageSize(props.url, 10))
const sort = ref(props.defaultSort)
const order = ref(props.defaultOrder)
const filter = ref<Record<string, unknown>>({})
const op = ref<Record<string, string>>({})
const search = ref('')
const showSearch = ref(false)
const showColPick = ref(false)
const compact = ref(false)
const hiddenCols = ref<Set<string>>(loadHiddenCols(props.url))
const visibleColumns = computed(() => props.columns.filter((c) => !hiddenCols.value.has(c.field)))
const selected = reactive(new Map<number, Row>())
const expanded = ref<Set<number>>(new Set())

function loadHiddenCols(url: string): Set<string> {
  try {
    const raw = localStorage.getItem(`modra:cols:${url}`)
    const arr = raw ? (JSON.parse(raw) as string[]) : []
    return new Set(Array.isArray(arr) ? arr : [])
  } catch {
    return new Set()
  }
}

function toggleColumn(field: string, visible: boolean) {
  const next = new Set(hiddenCols.value)
  if (visible) next.delete(field)
  else next.add(field)
  hiddenCols.value = next
  try {
    localStorage.setItem(`modra:cols:${props.url}`, JSON.stringify(Array.from(next)))
  } catch {
    /* ignore */
  }
}

function columnStyle(col: FaColumn) {
  const style: Record<string, string> = {}
  if (col.width) style.width = typeof col.width === 'number' ? col.width + 'px' : col.width
  if (col.align) style.textAlign = col.align
  return Object.keys(style).length ? style : undefined
}

function rowKey(row: Row): number {
  return Number(row[props.primaryKey])
}

const selectedRows = computed(() => Array.from(selected.values()))

let loadSeq = 0
let loadAbort: AbortController | null = null

async function load() {
  const seq = ++loadSeq
  loadAbort?.abort()
  loadAbort = typeof AbortController !== 'undefined' ? new AbortController() : null
  loading.value = true
  try {
    const params = buildListParams({
      offset: offset.value, limit: limit.value, sort: sort.value, order: order.value,
      filter: filter.value, op: op.value, search: search.value
    })
    const res = await request.get(props.url, {
      params: { ...params, ...props.extraParams },
      signal: loadAbort?.signal
    })
    if (seq !== loadSeq) return
    const data = res.data as { total?: number; rows?: Row[] } | Row[]
    if (Array.isArray(data)) {
      rows.value = data
      total.value = data.length
    } else {
      rows.value = Array.isArray(data?.rows) ? data.rows! : []
      total.value = Number(data?.total || 0)
    }
    if (props.tree && props.defaultExpandAll) expandAll()
    selected.clear()
    emit('selection-change', [])
    emit('loaded', rows.value, total.value)
  } catch (err) {
    if (seq !== loadSeq) return
    if ((err as { code?: string })?.code === 'ERR_CANCELED') return
    rows.value = []
    total.value = 0
  } finally {
    if (seq === loadSeq) {
      loading.value = false
      loadAbort = null
    }
  }
}

function refresh() {
  void load()
}

function onQuickSearch() {
  offset.value = 0
  void load()
}

function onSearch(payload: { filter: Record<string, unknown>; op: Record<string, string> }) {
  filter.value = payload.filter
  op.value = payload.op
  offset.value = 0
  void load()
}

function onPageSize(value: number) {
  limit.value = value
  savePageSize(props.url, value)
  offset.value = 0
  void load()
}

function onOffset(value: number) {
  offset.value = value
  void load()
}

function toggleSort(col: FaColumn) {
  if (!col.sortable) return
  if (sort.value === col.field) {
    order.value = order.value === 'asc' ? 'desc' : 'asc'
  } else {
    sort.value = col.field
    order.value = 'desc'
  }
  offset.value = 0
  void load()
}

const displayRows = computed<DisplayRow[]>(() => {
  if (!props.tree) {
    return rows.value.map((row, index) => ({ row, depth: 0, hasChildren: false, expanded: false, index }))
  }
  const out: DisplayRow[] = []
  let index = 0
  const walk = (list: Row[], depth: number) => {
    for (const row of list) {
      const children = Array.isArray(row.children) ? (row.children as Row[]) : []
      const isExpanded = expanded.value.has(rowKey(row))
      out.push({ row, depth, hasChildren: children.length > 0, expanded: isExpanded, index: index++ })
      if (children.length && isExpanded) walk(children, depth + 1)
    }
  }
  walk(rows.value, 0)
  return out
})

function toggleExpand(row: Row) {
  const key = rowKey(row)
  const next = new Set(expanded.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  expanded.value = next
}

function expandableKeys(): number[] {
  const keys: number[] = []
  const walk = (list: Row[]) => {
    for (const r of list) {
      const children = Array.isArray(r.children) ? (r.children as Row[]) : []
      if (children.length) {
        keys.push(rowKey(r))
        walk(children)
      }
    }
  }
  walk(rows.value)
  return keys
}

const allExpanded = computed(() => {
  const keys = expandableKeys()
  return keys.length > 0 && keys.every((k) => expanded.value.has(k))
})

function expandAll() {
  expanded.value = new Set(expandableKeys())
}

function collapseAll() {
  expanded.value = new Set()
}

function toggleExpandAll() {
  if (allExpanded.value) collapseAll()
  else expandAll()
}

watch(
  () => props.extraParams,
  () => {
    offset.value = 0
    void load()
  },
  { deep: true }
)

const selectableRows = computed(() => displayRows.value.filter((r) => props.selectable(r.row)))
const allChecked = computed(() => selectableRows.value.length > 0 && selectableRows.value.every((r) => selected.has(rowKey(r.row))))
const someChecked = computed(() => selectableRows.value.some((r) => selected.has(rowKey(r.row))))

function emitSelection() {
  emit('selection-change', Array.from(selected.values()))
}

function toggleRow(row: Row, checked: boolean) {
  if (!props.selectable(row)) return
  const key = rowKey(row)
  if (checked) selected.set(key, row)
  else selected.delete(key)
  emitSelection()
}

function toggleAll(checked: boolean) {
  selected.clear()
  if (checked) {
    for (const r of selectableRows.value) selected.set(rowKey(r.row), r.row)
  }
  emitSelection()
}

function cellValue(row: Row, col: FaColumn): string {
  const v = row[col.field]
  if (col.formatter) return col.formatter(row)
  if (v === null || v === undefined) return ''
  return String(v)
}

onMounted(() => {
  void load()
})

defineExpose({ refresh, load, toggleExpand, expandAll, collapseAll, toggleExpandAll, allExpanded, selectedRows })
</script>

<template>
  <div class="bootstrap-table modra-table" :class="{ 'modra-table--compact': compact }">
    <div class="fixed-table-toolbar">
      <div class="bs-bars pull-left">
        <div class="toolbar modra-table__toolbar">
          <slot name="toolbar" :selected="selectedRows" :refresh="refresh" />
        </div>
      </div>
      <div v-if="searchFields.length" class="columns-right pull-right modra-table__searchtoggle">
        <button
          type="button"
          class="btn btn-default"
          name="commonSearch"
          title="普通搜索"
          :class="{ active: showSearch }"
          @click="showSearch = !showSearch"
        >
          <i class="glyphicon glyphicon-search" />
        </button>
      </div>
      <div class="columns columns-right btn-group pull-right modra-table__tools">
        <button type="button" class="btn btn-default" name="toggle" title="切换" @click="compact = !compact">
          <i class="glyphicon glyphicon-list-alt icon-list-alt" />
        </button>
        <div class="keep-open btn-group" title="列">
          <button
            type="button"
            class="btn btn-default dropdown-toggle"
            title="显示/隐藏列"
            @click.stop="showColPick = !showColPick"
          >
            <i class="glyphicon glyphicon-th icon-th" /> <span class="caret" />
          </button>
          <ul v-if="showColPick" class="dropdown-menu dropdown-menu-right modra-colpick" role="menu">
            <li v-for="col in columns" :key="col.field" role="menuitem">
              <label class="checkbox">
                <input
                  type="checkbox"
                  :checked="!hiddenCols.has(col.field)"
                  @change="toggleColumn(col.field, ($event.target as HTMLInputElement).checked)"
                > {{ col.title }}
              </label>
            </li>
          </ul>
        </div>
        <FaExport
          v-if="exportable"
          :rows="selectedRows.length ? selectedRows : rows"
          :columns="visibleColumns.map((c) => ({ field: c.field, title: c.title, formatter: c.formatter }))"
          :filename="exportName || url.split('/').filter(Boolean).pop() || 'export'"
        />
      </div>
      <div v-if="quickSearch" class="pull-right search modra-table__search">
        <input
          v-model="search"
          type="text"
          class="form-control modra-table__quicksearch"
          placeholder="搜索"
          @keyup.enter="onQuickSearch"
        >
      </div>
    </div>
    <FaCommonSearch v-if="showSearch && searchFields.length" :fields="searchFields" @search="onSearch" />
    <div class="fixed-table-container">
      <table class="table table-striped table-bordered table-hover table-nowrap">
        <thead>
          <tr>
            <th v-if="showCheckbox" class="bs-checkbox">
              <input
                type="checkbox"
                :checked="allChecked"
                :indeterminate.prop="someChecked && !allChecked"
                @change="toggleAll(($event.target as HTMLInputElement).checked)"
              >
            </th>
            <th
              v-for="col in visibleColumns"
              :key="col.field"
              :style="columnStyle(col)"
            >
              <span :class="{ 'modra-table__sortable': col.sortable }" @click="toggleSort(col)">
                {{ col.title }}
                <i v-if="col.sortable" class="fa" :class="sort === col.field ? (order === 'asc' ? 'fa-sort-asc' : 'fa-sort-desc') : 'fa-sort'" />
              </span>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="!loading && displayRows.length === 0">
            <td :colspan="visibleColumns.length + (showCheckbox ? 1 : 0)" class="text-center text-muted">没有找到匹配的记录</td>
          </tr>
          <tr v-for="r in displayRows" :key="rowKey(r.row)" :class="{ 'modra-table__row-selected': selected.has(rowKey(r.row)) }">
            <td v-if="showCheckbox" class="bs-checkbox">
              <input
                type="checkbox"
                :checked="selected.has(rowKey(r.row))"
                :disabled="!selectable(r.row)"
                @change="toggleRow(r.row, ($event.target as HTMLInputElement).checked)"
              >
            </td>
            <td v-for="col in visibleColumns" :key="col.field" :style="columnStyle(col)">
              <slot
                v-if="col.slot"
                :name="col.slot"
                :row="r.row"
                :value="r.row[col.field]"
                :depth="r.depth"
                :index="r.index"
                :expanded="r.expanded"
                :hasChildren="r.hasChildren"
                :toggleExpand="toggleExpand"
              />
              <template v-else>{{ cellValue(r.row, col) }}</template>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <FaPagination
      v-if="pagination"
      :total="total"
      :limit="limit"
      :offset="offset"
      @update:limit="onPageSize"
      @update:offset="onOffset"
    />
  </div>
</template>
