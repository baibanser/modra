<script setup lang="ts">
import { computed, ref } from 'vue'
import FaTable, { type FaColumn } from '@/components/FaTable/index.vue'
import FaConfirm from '@/components/FaConfirm/index.vue'
import FaDialog from '@/components/FaDialog/index.vue'
import { authApi, type LogRow } from '@/api/auth'
import type { SearchField } from '@/components/FaCommonSearch/index.vue'
import { useAuthStore } from '@/stores/auth'
import { formatDateTime } from '@/utils/format'
import { toast } from '@/utils/toast'

const auth = useAuthStore()
const tableRef = ref<InstanceType<typeof FaTable> | null>(null)
const selected = ref<LogRow[]>([])
const confirmVisible = ref(false)
const confirmMessage = ref('')
const pending = ref<number[] | 'all'>([])
const busy = ref(false)
const detailVisible = ref(false)
const detail = ref<LogRow | null>(null)

const canDel = computed(() => auth.hasAuth('auth/adminlog/del'))
const canDetail = computed(() => auth.hasAuth('auth/adminlog/detail'))

const columns: FaColumn[] = [
  { field: 'id', title: 'ID', width: 80, sortable: true },
  { field: 'username', title: '用户名' },
  { field: 'title', title: '标题' },
  { field: 'url', title: 'URL', slot: 'url' },
  { field: 'ip', title: 'IP', width: 150 },
  { field: 'createtime', title: '创建时间', sortable: true, width: 180, formatter: (row) => formatDateTime(row.createtime as number | null) },
  { field: 'operate', title: '操作', slot: 'operate', width: 130 }
]

const searchFields: SearchField[] = [
  { field: 'username', title: '管理员' },
  { field: 'title', title: '标题' },
  { field: 'ip', title: 'IP' },
  { field: 'createtime', title: '创建时间', type: 'daterange' }
]

const prettyContent = computed(() => {
  const raw = detail.value?.content || ''
  if (!raw) return ''
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
})

async function onDetail(row: LogRow) {
  try {
    detail.value = await authApi.getLogDetail(row.id)
    detailVisible.value = true
  } catch {
    /* handled */
  }
}

function askDeleteSelected() {
  if (selected.value.length === 0) return
  pending.value = selected.value.map((r) => r.id)
  confirmMessage.value = `确定要删除选中的 ${pending.value.length} 条日志吗？`
  confirmVisible.value = true
}

function askDeleteRow(row: LogRow) {
  pending.value = [row.id]
  confirmMessage.value = `确定要删除日志 #${row.id} 吗？`
  confirmVisible.value = true
}

async function doDelete() {
  busy.value = true
  try {
    await authApi.delLogs(pending.value === 'all' ? 'all' : pending.value)
    toast.success('删除成功')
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
        <div class="panel-lead"><em>管理员日志</em>管理员可以查看自己所拥有的权限的管理员日志</div>
      </div>
      <div class="panel-body">
        <div class="widget-body no-padding">
          <FaTable
            ref="tableRef"
            url="/auth/adminlog/index"
            :columns="columns"
            :search-fields="searchFields"
            quick-search
            default-sort="createtime"
            default-order="desc"
            @selection-change="selected = $event as LogRow[]"
          >
            <template #toolbar>
              <button type="button" class="btn btn-primary btn-refresh" title="刷新" @click="tableRef?.refresh()">
                <i class="fa fa-refresh" />
              </button>
              <button v-if="canDel" type="button" class="btn btn-danger btn-del" :disabled="selected.length === 0" @click="askDeleteSelected">
                <i class="fa fa-trash" /> 删除
              </button>
            </template>
            <template #url="{ row }">
              <div class="input-group input-group-sm modra-log-url">
                <input :value="row.url" type="text" class="form-control" readonly>
                <span class="input-group-addon"><i class="fa fa-link" /></span>
              </div>
            </template>
            <template #operate="{ row }">
              <button v-if="canDetail" type="button" class="btn btn-xs btn-info" title="详情" @click="onDetail(row as LogRow)">
                <i class="fa fa-list" /> 详情
              </button>
              <button v-if="canDel" type="button" class="btn btn-xs btn-danger" title="删除" @click="askDeleteRow(row as LogRow)">
                <i class="fa fa-trash" />
              </button>
            </template>
          </FaTable>
        </div>
      </div>
    </div>

    <FaDialog v-model="detailVisible" title="日志详情" :width="760">
      <table v-if="detail" class="table table-striped table-bordered modra-log-detail">
        <tbody>
          <tr><th>ID</th><td>{{ detail.id }}</td></tr>
          <tr><th>管理员</th><td>{{ detail.username }}（ID: {{ detail.admin_id }}）</td></tr>
          <tr><th>标题</th><td>{{ detail.title }}</td></tr>
          <tr><th>URL</th><td>{{ detail.url }}</td></tr>
          <tr><th>IP</th><td>{{ detail.ip }}</td></tr>
          <tr><th>User-Agent</th><td>{{ detail.useragent }}</td></tr>
          <tr><th>操作时间</th><td>{{ formatDateTime(detail.createtime) }}</td></tr>
          <tr><th>内容</th><td><pre class="modra-json">{{ prettyContent }}</pre></td></tr>
        </tbody>
      </table>
      <template #footer>
        <button type="button" class="btn btn-primary btn-embossed" @click="detailVisible = false">关闭</button>
      </template>
    </FaDialog>

    <FaConfirm v-model="confirmVisible" :message="confirmMessage" :loading="busy" @confirm="doDelete" />
  </div>
</template>
