<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import FaDialog from '@/components/FaDialog/index.vue'
import { authApi, type AdminPayload, type GroupRow } from '@/api/auth'
import { toast } from '@/utils/toast'
import { validateFields, type Rule } from '@/utils/validate'

const props = defineProps<{ modelValue: boolean; adminId: number | null }>()
const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'saved', payload: { relogin: boolean }): void
}>()

const isEdit = computed(() => props.adminId !== null)
const loading = ref(false)
const errors = reactive<Record<string, string>>({})
const serverError = ref('')
const groups = ref<GroupRow[]>([])
const selectedGroups = ref<number[]>([])

const form = reactive({
  username: '',
  nickname: '',
  email: '',
  mobile: '',
  password: '',
  status: 'normal',
  loginfailure: 0
})

async function loadGroups() {
  try {
    const res = await authApi.listGroups()
    groups.value = res.rows || []
  } catch {
    groups.value = []
  }
}

async function loadAdmin(id: number) {
  try {
    const res = await authApi.getAdmin(id)
    const row = res.row
    form.username = row.username || ''
    form.nickname = row.nickname || ''
    form.email = row.email || ''
    form.mobile = row.mobile || ''
    form.password = ''
    form.status = row.status || 'normal'
    form.loginfailure = Number(row.loginfailure || 0)
    selectedGroups.value = res.group_ids || row.group_ids || []
  } catch {
    serverError.value = '加载管理员信息失败'
  }
}

watch(
  () => props.modelValue,
  async (open) => {
    if (!open) return
    serverError.value = ''
    for (const k of Object.keys(errors)) delete errors[k]
    form.username = ''
    form.nickname = ''
    form.email = ''
    form.mobile = ''
    form.password = ''
    form.status = 'normal'
    form.loginfailure = 0
    selectedGroups.value = []
    await loadGroups()
    if (props.adminId !== null) await loadAdmin(props.adminId)
  }
)

function toggleGroup(id: number, checked: boolean) {
  if (checked) {
    if (!selectedGroups.value.includes(id)) selectedGroups.value = [...selectedGroups.value, id]
  } else {
    selectedGroups.value = selectedGroups.value.filter((g) => g !== id)
  }
}

async function submit() {
  serverError.value = ''
  for (const k of Object.keys(errors)) delete errors[k]
  const rules: Record<string, { value: unknown; rules: Rule[]; label: string }> = {
    username: { value: form.username, rules: ['required', 'username'], label: '用户名' },
    nickname: { value: form.nickname, rules: ['required'], label: '昵称' },
    email: { value: form.email, rules: ['required', 'email'], label: '邮箱' },
    mobile: { value: form.mobile, rules: ['mobile'], label: '手机号' },
    password: {
      value: form.password,
      rules: isEdit.value ? ['password'] : ['required', 'password'],
      label: '密码'
    }
  }
  const found = validateFields(rules)
  if (selectedGroups.value.length === 0) errors.group = '请选择角色组'
  for (const [k, v] of Object.entries(found)) errors[k] = v
  if (Object.keys(errors).length > 0) return

  const payload: AdminPayload = {
    row: {
      username: form.username.trim(),
      nickname: form.nickname.trim(),
      email: form.email.trim(),
      mobile: form.mobile.trim(),
      password: form.password,
      status: form.status,
      loginfailure: form.loginfailure
    },
    group: selectedGroups.value
  }
  loading.value = true
  try {
    let relogin = false
    if (isEdit.value && props.adminId !== null) {
      const res = await authApi.editAdmin(props.adminId, payload)
      relogin = !!res.relogin
    } else {
      await authApi.addAdmin(payload)
    }
    toast.success('保存成功')
    emit('update:modelValue', false)
    emit('saved', { relogin })
  } catch (e) {
    const err = e as { message?: string; field?: string }
    if (err.field) errors[err.field] = err.message || '参数错误'
    else serverError.value = err.message || '保存失败'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <FaDialog
    :model-value="modelValue"
    :title="isEdit ? '编辑管理员' : '添加管理员'"
    :width="800"
    :height="600"
    :shade-closable="!loading"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <form class="form-horizontal" autocomplete="off" @submit.prevent="submit">
      <div v-if="serverError" class="modra-inline-error">{{ serverError }}</div>
      <div class="form-group" :class="{ 'has-error': errors.group }">
        <label class="control-label col-xs-12 col-sm-2">角色组：</label>
        <div class="col-xs-12 col-sm-8">
          <div class="modra-group-checks">
            <label
              v-for="g in groups"
              :key="g.id"
              class="checkbox-inline"
              :style="{ marginLeft: (Number(g.level || 0) * 16) + 'px' }"
            >
              <input
                type="checkbox"
                :checked="selectedGroups.includes(g.id)"
                @change="toggleGroup(g.id, ($event.target as HTMLInputElement).checked)"
              >
              {{ g.name }}
            </label>
          </div>
          <span v-if="errors.group" class="help-block">{{ errors.group }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.username }">
        <label class="control-label col-xs-12 col-sm-2"><span class="text-danger">*</span> 用户名：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.username" type="text" class="form-control" maxlength="20" autocomplete="off">
          <span v-if="errors.username" class="help-block">{{ errors.username }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.email }">
        <label class="control-label col-xs-12 col-sm-2"><span class="text-danger">*</span> 邮箱：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.email" type="email" class="form-control" maxlength="100" autocomplete="off">
          <span v-if="errors.email" class="help-block">{{ errors.email }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.mobile }">
        <label class="control-label col-xs-12 col-sm-2">手机号：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.mobile" type="text" class="form-control" maxlength="11" autocomplete="off">
          <span v-if="errors.mobile" class="help-block">{{ errors.mobile }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.nickname }">
        <label class="control-label col-xs-12 col-sm-2"><span class="text-danger">*</span> 昵称：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.nickname" type="text" class="form-control" maxlength="50" autocomplete="off">
          <span v-if="errors.nickname" class="help-block">{{ errors.nickname }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.password }">
        <label class="control-label col-xs-12 col-sm-2">
          <span v-if="!isEdit" class="text-danger">*</span> 密码：
        </label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.password" type="password" class="form-control" maxlength="30" autocomplete="new-password" :placeholder="isEdit ? '留空表示不修改密码' : ''">
          <span v-if="errors.password" class="help-block">{{ errors.password }}</span>
        </div>
      </div>
      <div v-if="isEdit" class="form-group">
        <label class="control-label col-xs-12 col-sm-2">登录失败次数：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model.number="form.loginfailure" type="number" class="form-control" min="0">
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">状态：</label>
        <div class="col-xs-12 col-sm-8">
          <label class="radio-inline"><input v-model="form.status" type="radio" value="normal"> 正常</label>
          <label class="radio-inline"><input v-model="form.status" type="radio" value="hidden"> 隐藏</label>
        </div>
      </div>
    </form>
    <template #footer>
      <button type="button" class="btn btn-primary btn-embossed" :disabled="loading" @click="submit">
        {{ loading ? '保存中...' : '确定' }}
      </button>
      <button type="button" class="btn btn-default btn-embossed" :disabled="loading" @click="emit('update:modelValue', false)">
        取消
      </button>
    </template>
  </FaDialog>
</template>
