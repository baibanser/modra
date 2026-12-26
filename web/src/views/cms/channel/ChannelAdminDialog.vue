<script setup lang="ts">
import { ref, watch } from 'vue'
import FaDialog from '@/components/FaDialog/index.vue'
import FaConfirm from '@/components/FaConfirm/index.vue'
import cmsApi, { type ChannelAdminRow, type CmsChannel } from '@/api/cms'
import { toast } from '@/utils/toast'

const props = defineProps<{ modelValue: boolean }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void }>()

const loading = ref(false)
const saving = ref(false)
const admins = ref<ChannelAdminRow[]>([])
const channels = ref<CmsChannel[]>([])
const selectedAdmin = ref<ChannelAdminRow | null>(null)
const checked = ref<Set<number>>(new Set())
const confirmVisible = ref(false)
const confirmMessage = ref('')
const pendingRemove = ref<ChannelAdminRow | null>(null)
const removing = ref(false)
let loadSeq = 0

interface FlatChannel {
  id: number
  name: string
  type: string
  level: number
}
const flat = ref<FlatChannel[]>([])

function flatten(nodes: CmsChannel[], level = 0, out: FlatChannel[] = []) {
  for (const n of nodes || []) {
    out.push({ id: n.id, name: n.name, type: n.type, level })
    flatten(n.children || [], level + 1, out)
  }
  return out
}

async function load(adminId?: number) {
  const seq = ++loadSeq
  loading.value = true
  try {
    const res = await cmsApi.channelAdmin(adminId)
    if (seq !== loadSeq) return
    admins.value = res.admins || []
    channels.value = res.channels || []
    flat.value = flatten(channels.value)
    if (typeof adminId === 'number') {
      checked.value = new Set(res.selected || [])
    } else {
      checked.value = new Set()
    }
  } catch {
    if (seq !== loadSeq) return
    admins.value = []
    channels.value = []
    flat.value = []
  } finally {
    if (seq === loadSeq) loading.value = false
  }
}

async function selectAdmin(row: ChannelAdminRow) {
  const seq = ++loadSeq
  selectedAdmin.value = row
  checked.value = new Set()
  try {
    const res = await cmsApi.channelAdmin(row.id)
    if (seq !== loadSeq) return
    checked.value = new Set(res.selected || [])
  } catch {
    if (seq === loadSeq) checked.value = new Set()
  }
}

function toggle(id: number, on: boolean) {
  const next = new Set(checked.value)
  if (on) next.add(id)
  else next.delete(id)
  checked.value = next
}

async function save() {
  if (!selectedAdmin.value) return
  saving.value = true
  try {
    await cmsApi.saveChannelAdmin(selectedAdmin.value.id, Array.from(checked.value))
    toast.success('授权已保存')
    await load(selectedAdmin.value.id)
  } catch {
    /* handled */
  } finally {
    saving.value = false
  }
}

function askRemove(row: ChannelAdminRow) {
  pendingRemove.value = row
  confirmMessage.value = `确定移除「${row.nickname || row.username}」的全部栏目授权吗？`
  confirmVisible.value = true
}

async function doRemove() {
  const row = pendingRemove.value
  if (!row) return
  removing.value = true
  try {
    await cmsApi.removeChannelAdmin([row.id])
    toast.success('已移除该管理员的栏目授权')
    if (selectedAdmin.value?.id === row.id) {
      selectedAdmin.value = null
      checked.value = new Set()
    }
    confirmVisible.value = false
    await load()
  } catch {
    /* handled */
  } finally {
    removing.value = false
  }
}

watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
    selectedAdmin.value = null
    checked.value = new Set()
    void load()
  }
)
</script>

<template>
  <FaDialog :model-value="modelValue" title="栏目授权" :width="920" @update:model-value="emit('update:modelValue', $event)">
    <div v-if="loading" class="text-muted"><i class="fa fa-spinner fa-spin" /> 加载中...</div>
    <div v-else class="row">
      <div class="col-sm-5">
        <table class="table table-striped table-condensed">
          <thead>
            <tr><th>管理员</th><th width="70">已授权</th><th width="130">操作</th></tr>
          </thead>
          <tbody>
            <tr v-for="a in admins" :key="a.id" :class="{ 'info': selectedAdmin?.id === a.id }">
              <td>{{ a.nickname || a.username }} <span class="text-muted">({{ a.username }})</span></td>
              <td>{{ a.count }}</td>
              <td>
                <button type="button" class="btn btn-xs btn-primary" @click="selectAdmin(a)">授权</button>
                <button type="button" class="btn btn-xs btn-danger" :disabled="a.count === 0" @click="askRemove(a)">移除</button>
              </td>
            </tr>
            <tr v-if="admins.length === 0"><td colspan="3" class="text-center text-muted">暂无管理员</td></tr>
          </tbody>
        </table>
      </div>
      <div class="col-sm-7">
        <div v-if="!selectedAdmin" class="text-muted">请先在左侧选择管理员，再勾选授权栏目。</div>
        <div v-else style="max-height: 60vh; overflow: auto">
          <div class="alert alert-info">当前授权对象：{{ selectedAdmin.nickname || selectedAdmin.username }}（{{ selectedAdmin.username }}）</div>
          <div v-for="c in flat" :key="c.id" style="padding: 2px 0">
            <label class="checkbox-inline" style="margin-left: 0; padding-left: 16px; text-indent: -16px">
              <input
                type="checkbox"
                :checked="checked.has(c.id)"
                :disabled="c.type === 'link' || c.type === 'page'"
                @change="toggle(c.id, ($event.target as HTMLInputElement).checked)"
              >
              {{ '　'.repeat(c.level) }}{{ c.name }}
              <span class="text-muted">({{ c.type }})</span>
            </label>
          </div>
        </div>
      </div>
    </div>
    <template #footer>
      <button type="button" class="btn btn-primary btn-embossed" :disabled="!selectedAdmin || saving" @click="save">
        {{ saving ? '保存中...' : '保存授权' }}
      </button>
      <button type="button" class="btn btn-default btn-embossed" @click="emit('update:modelValue', false)">关闭</button>
    </template>
  </FaDialog>
  <FaConfirm v-model="confirmVisible" :message="confirmMessage" :loading="removing" @confirm="doRemove" />
</template>
