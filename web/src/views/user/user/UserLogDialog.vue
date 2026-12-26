<script setup lang="ts">
import { computed } from 'vue'
import FaDialog from '@/components/FaDialog/index.vue'
import FaTable, { type FaColumn } from '@/components/FaTable/index.vue'
import { formatDateTime } from '@/utils/format'

const props = defineProps<{
  modelValue: boolean
  userId: number | null
  userLabel: string
  type: 'money' | 'score'
}>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void }>()

const url = computed(() => (props.type === 'money' ? '/user/money_log/index' : '/user/score_log/index'))
const title = computed(() => (props.type === 'money' ? '余额变动日志' : '积分变动日志'))
const extraParams = computed(() => ({
  filter: JSON.stringify({ user_id: props.userId }),
  op: JSON.stringify({ user_id: '=' })
}))
const columns = computed<FaColumn[]>(() => {
  if (props.type === 'money') {
    return [
      { field: 'id', title: 'ID', width: 70 },
      { field: 'money', title: '变动金额', width: 110 },
      { field: 'before', title: '变动前', width: 110 },
      { field: 'after', title: '变动后', width: 110 },
      { field: 'memo', title: '备注' },
      { field: 'createtime', title: '时间', width: 170, formatter: (row) => formatDateTime(row.createtime as number | null) }
    ]
  }
  return [
    { field: 'id', title: 'ID', width: 70 },
    { field: 'score', title: '变动积分', width: 100 },
    { field: 'before', title: '变动前', width: 100 },
    { field: 'after', title: '变动后', width: 100 },
    { field: 'memo', title: '备注' },
    { field: 'createtime', title: '时间', width: 170, formatter: (row) => formatDateTime(row.createtime as number | null) }
  ]
})
</script>

<template>
  <FaDialog
    :model-value="modelValue"
    :title="`${title} - ${userLabel}`"
    :width="900"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <FaTable
      v-if="modelValue && userId !== null"
      :key="`${type}-${userId}`"
      :url="url"
      :columns="columns"
      :extra-params="extraParams"
      :show-checkbox="false"
      :search-fields="[{ field: 'createtime', title: '时间', type: 'daterange' }]"
      default-sort="createtime"
      default-order="desc"
    />
    <template #footer>
      <button type="button" class="btn btn-primary btn-embossed" @click="emit('update:modelValue', false)">关闭</button>
    </template>
  </FaDialog>
</template>
