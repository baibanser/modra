<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import FaTable, { type FaColumn } from '@/components/FaTable/index.vue'
import FaConfirm from '@/components/FaConfirm/index.vue'
import UserEditDialog from './UserEditDialog.vue'
import UserAdjustDialog from './UserAdjustDialog.vue'
import UserLogDialog from './UserLogDialog.vue'
import { userApi, type UserRow } from '@/api/user'
import type { SearchField } from '@/components/FaCommonSearch/index.vue'
import { useAuthStore } from '@/stores/auth'
import { assetUrl, formatDateTime } from '@/utils/format'
import { toast } from '@/utils/toast'

const auth = useAuthStore()
const tableRef = ref<InstanceType<typeof FaTable> | null>(null)
const selected = ref<UserRow[]>([])
const confirmVisible = ref(false)
const confirmMessage = ref('')
const pendingIds = ref<number[]>([])
const busy = ref(false)
const moreOpen = ref(false)

const editVisible = ref(false)
const editingId = ref<number | null>(null)
const adjustVisible = ref(false)
const adjustUser = ref<{ id: number; username: string; nickname: string; money: string; score: number } | null>(null)
const logVisible = ref(false)
const logType = ref<'money' | 'score'>('money')
const logUserId = ref<number | null>(null)
const logLabel = ref('')

const groups = ref<{ id: number; name: string }[]>([])

const canEdit = computed(() => auth.hasAuth('user/user/edit'))
const canDel = computed(() => auth.hasAuth('user/user/del'))
const canMulti = computed(() => auth.hasAuth('user/user/multi'))
const canMoneyLog = computed(() => auth.isSuperAdmin || auth.hasAuth('user/money_log/index'))
const canScoreLog = computed(() => auth.isSuperAdmin || auth.hasAuth('user/score_log/index'))

const columns: FaColumn[] = [
  { field: 'id', title: 'ID', width: 70, sortable: true },
  { field: 'group_name', title: '角色组', slot: 'group', width: 100 },
  { field: 'username', title: '用户名' },
  { field: 'nickname', title: '昵称' },
  { field: 'email', title: '邮箱' },
  { field: 'mobile', title: '手机' },
  { field: 'avatar', title: '头像', slot: 'avatar', width: 60 },
  { field: 'level', title: '等级', width: 60, sortable: true },
  { field: 'score', title: '积分', width: 70, sortable: true },
  { field: 'money', title: '余额', width: 90 },
  { field: 'logintime', title: '登录时间', width: 165, sortable: true, formatter: (row) => formatDateTime(row.logintime as number | null) },
  { field: 'loginip', title: '登录 IP', width: 120 },
  { field: 'jointime', title: '注册时间', width: 165, sortable: true, formatter: (row) => formatDateTime(row.jointime as number | null) },
  { field: 'status', title: '状态', slot: 'status', width: 75 },
  { field: 'operate', title: '操作', slot: 'operate', width: 200 }
]

const searchFields = computed<SearchField[]>(() => [
  { field: 'username', title: '用户名' },
  { field: 'nickname', title: '昵称' },
  { field: 'email', title: '邮箱' },
  { field: 'mobile', title: '手机' },
  {
    field: 'group_id', title: '角色组', type: 'select',
    options: groups.value.map((g) => ({ label: g.name, value: String(g.id) }))
  },
  {
    field: 'status', title: '状态', type: 'select',
    options: [{ label: '正常', value: 'normal' }, { label: '隐藏', value: 'hidden' }]
  },
  { field: 'logintime', title: '登录时间', type: 'daterange' },
  { field: 'jointime', title: '注册时间', type: 'daterange' }
])

async function loadGroups() {
  try {
    const res = await userApi.listUserGroups({ offset: 0, limit: 1000, sort: 'id', order: 'asc' })
    groups.value = (res.rows || []).map((g) => ({ id: g.id, name: g.name }))
  } catch {
    groups.value = []
  }
}

function openEdit(row?: UserRow) {
  const target = row || selected.value[0]
  if (!target) return
  editingId.value = target.id
  editVisible.value = true
}
function openAdjust(row: UserRow) {
  adjustUser.value = { id: row.id, username: row.username, nickname: row.nickname, money: row.money, score: row.score }
  adjustVisible.value = true
}
function openLog(row: UserRow, type: 'money' | 'score') {
  logType.value = type
  logUserId.value = row.id
  logLabel.value = `${row.nickname}（${row.username}）`
  logVisible.value = true
}

function askDelete(targets: UserRow[]) {
  if (!targets.length) return
  pendingIds.value = targets.map((r) => r.id)
  confirmMessage.value = targets.length === 1
    ? `确定要删除会员「${targets[0].nickname || targets[0].username}」吗？\n删除后余额/积分日志仍会保留历史。`
    : `确定要删除选中的 ${targets.length} 个会员吗？`
  confirmVisible.value = true
}
async function doDelete() {
  if (!pendingIds.value.length) return
  busy.value = true
  try {
    await userApi.delUsers(pendingIds.value)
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
    await userApi.multiUsers(selected.value.map((r) => r.id), status)
    toast.success('更新成功')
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

onMounted(loadGroups)
</script>

<template>
  <div class="modra-page">
    <div class="panel panel-default panel-intro">
      <div class="panel-body">
        <div class="widget-body no-padding">
          <FaTable
            ref="tableRef"
            url="/user/user/index"
            :columns="columns"
            :search-fields="searchFields"
            quick-search
            :selectable="() => true"
            default-sort="id"
            default-order="desc"
            export-name="users"
            @selection-change="selected = $event as UserRow[]"
          >
            <template #toolbar>
              <button type="button" class="btn btn-primary btn-refresh" title="刷新" @click="tableRef?.refresh()">
                <i class="fa fa-refresh" />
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
            <template #group="{ row }">
              <span v-if="row.group_name">{{ row.group_name }}</span>
              <span v-else class="text-muted">-</span>
            </template>
            <template #avatar="{ row }">
              <img v-if="row.avatar" :src="assetUrl(row.avatar)" class="modra-admin-thumb" alt="">
              <i v-else class="fa fa-user-circle-o fa-2x text-muted" />
            </template>
            <template #status="{ row }">
              <span :class="row.status === 'normal' ? 'text-success' : 'text-gray'">
                <i class="fa fa-circle" /> {{ row.status === 'normal' ? '正常' : '隐藏' }}
              </span>
            </template>
            <template #operate="{ row }">
              <button v-if="canEdit" type="button" class="btn btn-xs btn-success" title="编辑" @click="openEdit(row as UserRow)">
                <i class="fa fa-pencil" />
              </button>
              <button v-if="canEdit" type="button" class="btn btn-xs btn-info" title="调整余额/积分" @click="openAdjust(row as UserRow)">
                <i class="fa fa-money" />
              </button>
              <button v-if="canMoneyLog" type="button" class="btn btn-xs btn-default" title="余额日志" @click="openLog(row as UserRow, 'money')">
                <i class="fa fa-list-alt" />
              </button>
              <button v-if="canScoreLog" type="button" class="btn btn-xs btn-default" title="积分日志" @click="openLog(row as UserRow, 'score')">
                <i class="fa fa-star" />
              </button>
              <button v-if="canDel" type="button" class="btn btn-xs btn-danger" title="删除" @click="askDelete([row as UserRow])">
                <i class="fa fa-trash" />
              </button>
            </template>
          </FaTable>
        </div>
      </div>
    </div>
    <UserEditDialog v-model="editVisible" :user-id="editingId" @saved="onSaved" />
    <UserAdjustDialog v-model="adjustVisible" :user="adjustUser" @saved="onSaved" />
    <UserLogDialog v-model="logVisible" :user-id="logUserId" :user-label="logLabel" :type="logType" />
    <FaConfirm v-model="confirmVisible" :message="confirmMessage" :loading="busy" @confirm="doDelete" />
  </div>
</template>
