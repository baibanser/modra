<script setup lang="ts">
import { ref } from 'vue'
import FaTable, { type FaColumn } from '@/components/FaTable/index.vue'
import type { SearchField } from '@/components/FaCommonSearch/index.vue'
import { formatDateTime } from '@/utils/format'

const tableRef = ref<InstanceType<typeof FaTable> | null>(null)
const columns: FaColumn[] = [
  { field: 'id', title: 'ID', width: 70, sortable: true },
  { field: 'user_id', title: '会员 ID', width: 90 },
  { field: 'username', title: '用户名' },
  { field: 'nickname', title: '昵称' },
  { field: 'score', title: '变动积分', width: 100 },
  { field: 'before', title: '变动前', width: 100 },
  { field: 'after', title: '变动后', width: 100 },
  { field: 'memo', title: '备注' },
  { field: 'createtime', title: '时间', width: 170, sortable: true, formatter: (row) => formatDateTime(row.createtime as number | null) }
]
const searchFields: SearchField[] = [
  { field: 'user_id', title: '会员 ID', op: '=' },
  { field: 'memo', title: '备注' },
  { field: 'createtime', title: '时间', type: 'daterange' }
]
</script>

<template>
  <div class="modra-page">
    <div class="panel panel-default panel-intro">
      <div class="panel-heading"><div class="panel-lead"><em>积分变动日志</em></div></div>
      <div class="panel-body">
        <div class="widget-body no-padding">
          <FaTable
            ref="tableRef"
            url="/user/score_log/index"
            :columns="columns"
            :search-fields="searchFields"
            default-sort="createtime"
            default-order="desc"
            export-name="user-score-logs"
          >
            <template #toolbar>
              <button type="button" class="btn btn-primary btn-refresh" title="刷新" @click="tableRef?.refresh()">
                <i class="fa fa-refresh" />
              </button>
            </template>
          </FaTable>
        </div>
      </div>
    </div>
  </div>
</template>
