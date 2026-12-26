<script setup lang="ts">
import { computed, ref } from 'vue'
import FaTable, { type FaColumn } from '@/components/FaTable/index.vue'
import FaConfirm from '@/components/FaConfirm/index.vue'
import cmsApi, { type CmsSearchLog } from '@/api/cms'
import { useAuthStore } from '@/stores/auth'
import { toast } from '@/utils/toast'

const auth = useAuthStore()
const tableRef = ref<InstanceType<typeof FaTable> | null>(null)
const selected = ref<CmsSearchLog[]>([])

const confirmVisible = ref(false)
const confirmMessage = ref('')
const confirmAction = ref<'del' | 'clear'>('del')
const pendingIds = ref<number[]>([])
const busy = ref(false)

const canDel = computed(() => auth.hasAuth('cms/search_log/del'))
const canClear = computed(() => auth.hasAuth('cms/search_log/clear'))

const columns: FaColumn[] = [
  { field: 'id', title: 'ID', width: 80 },
  { field: 'keywords', title: '关键词', width: 260 },
  { field: 'nums', title: '搜索次数', width: 110 },
  { field: 'status', title: '状态', width: 100 },
  { field: 'createtime', title: '最近搜索时间', width: 180 },
  { field: 'operate', title: '操作', slot: 'operate', width: 100 }
]

function askDelete(rows: CmsSearchLog[]) {
  if (rows.length === 0) return
  pendingIds.value = rows.map((r) => r.id)
  confirmAction.value = 'del'
  confirmMessage.value = `确定要删除选中的 ${rows.length} 条搜索记录吗？`
  confirmVisible.value = true
}
function askClear() {
  confirmAction.value = 'clear'
  confirmMessage.value = '确定要清空全部搜索记录吗？该操作不可恢复。'
  confirmVisible.value = true
}
async function doConfirm() {
  busy.value = true
  try {
    if (confirmAction.value === 'del') await cmsApi.deleteSearchLogs(pendingIds.value)
    else await cmsApi.clearSearchLogs()
    toast.success('操作成功')
    confirmVisible.value = false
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
      <div class="panel-heading">
        <div class="panel-lead"><em>搜索记录管理</em>记录前台站内搜索关键词与次数</div>
      </div>
      <div class="panel-body">
        <div class="widget-body no-padding">
          <FaTable
            ref="tableRef"
            url="/cms/search_log/index"
            :columns="columns"
            quick-search
            default-sort="nums"
            default-order="desc"
            @selection-change="selected = $event as CmsSearchLog[]"
          >
            <template #toolbar>
              <button type="button" class="btn btn-primary btn-refresh" @click="tableRef?.refresh()"><i class="fa fa-refresh" /></button>
              <button v-if="canDel" type="button" class="btn btn-danger" :disabled="selected.length === 0" @click="askDelete(selected)"><i class="fa fa-trash" /> 删除</button>
              <button v-if="canClear" type="button" class="btn btn-danger" @click="askClear"><i class="fa fa-times" /> 清空记录</button>
            </template>
            <template #operate="{ row }">
              <button v-if="canDel" type="button" class="btn btn-xs btn-danger" title="删除" @click="askDelete([row as CmsSearchLog])"><i class="fa fa-trash" /></button>
            </template>
          </FaTable>
        </div>
      </div>
    </div>
    <FaConfirm v-model="confirmVisible" :message="confirmMessage" :loading="busy" @confirm="doConfirm" />
  </div>
</template>
