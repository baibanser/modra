<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import FaDialog from '@/components/FaDialog/index.vue'
import FaUpload from '@/components/FaUpload/index.vue'
import { userApi, type UserSaveRow } from '@/api/user'
import { toast } from '@/utils/toast'
import { validateFields, type Rule } from '@/utils/validate'

const props = defineProps<{ modelValue: boolean; userId: number | null }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void; (e: 'saved'): void }>()

const loading = ref(false)
const serverError = ref('')
const errors = reactive<Record<string, string>>({})
const groups = ref<{ id: number; name: string }[]>([])

const form = reactive<UserSaveRow>({
  group_id: 0, username: '', nickname: '', password: '', email: '', mobile: '', avatar: '',
  level: 0, gender: 0, birthday: '', bio: '', money: '0.00', score: 0, successions: 1, maxsuccessions: 1,
  prevtime: '', logintime: '', loginip: '', loginfailure: 0, joinip: '', jointime: '', status: 'normal'
})

const timeRe = /^(\d{10,13}|\d{4}-\d{2}-\d{2}( \d{2}:\d{2}:\d{2})?)$/
const moneyRe = /^\d+(\.\d{1,2})?$/
const canSubmit = computed(() => props.userId !== null)

watch(
  () => props.modelValue,
  async (open) => {
    if (!open || props.userId === null) return
    serverError.value = ''
    for (const k of Object.keys(errors)) delete errors[k]
    loading.value = true
    try {
      const res = await userApi.getUserEdit(props.userId)
      groups.value = res.groups || []
      const r = res.row
      form.group_id = r.group_id
      form.username = r.username || ''
      form.nickname = r.nickname || ''
      form.password = ''
      form.email = r.email || ''
      form.mobile = r.mobile || ''
      form.avatar = r.avatar || ''
      form.level = Number(r.level || 0)
      form.gender = Number(r.gender || 0)
      form.birthday = r.birthday || ''
      form.bio = r.bio || ''
      form.money = r.money || '0.00'
      form.score = Number(r.score || 0)
      form.successions = Number(r.successions || 0)
      form.maxsuccessions = Number(r.maxsuccessions || 0)
      form.prevtime = r.prevtime || ''
      form.logintime = r.logintime || ''
      form.loginip = r.loginip || ''
      form.loginfailure = Number(r.loginfailure || 0)
      form.joinip = r.joinip || ''
      form.jointime = r.jointime || ''
      form.status = r.status || 'normal'
    } catch {
      serverError.value = '加载会员信息失败'
    } finally {
      loading.value = false
    }
  }
)

async function submit() {
  serverError.value = ''
  for (const k of Object.keys(errors)) delete errors[k]
  const rules: Record<string, { value: unknown; rules: Rule[]; label: string }> = {
    username: { value: form.username, rules: ['required'], label: '用户名' },
    nickname: { value: form.nickname, rules: ['required'], label: '昵称' },
    email: { value: form.email, rules: ['required', 'email'], label: '邮箱' },
    mobile: { value: form.mobile, rules: ['mobile'], label: '手机号' },
    password: { value: form.password, rules: ['password'], label: '密码' },
    score: { value: form.score, rules: ['integer'], label: '积分' },
    level: { value: form.level, rules: ['integer'], label: '等级' },
    successions: { value: form.successions, rules: ['integer'], label: '连续登录天数' },
    maxsuccessions: { value: form.maxsuccessions, rules: ['integer'], label: '最大连续登录天数' },
    loginfailure: { value: form.loginfailure, rules: ['integer'], label: '登录失败次数' }
  }
  Object.assign(errors, validateFields(rules))
  if (form.username.length > 32) errors.username = '用户名不超过32个字符'
  if (form.nickname.length > 50) errors.nickname = '昵称不超过50个字符'
  if (!moneyRe.test(form.money.trim())) errors.money = '余额必须为非负数字，最多两位小数'
  if (form.birthday && !/^\d{4}-\d{2}-\d{2}$/.test(form.birthday)) errors.birthday = '生日格式应为 YYYY-MM-DD'
  for (const k of ['prevtime', 'logintime', 'jointime'] as const) {
    if (form[k] && !timeRe.test(form[k].trim())) errors[k] = '时间格式应为 YYYY-MM-DD HH:mm:ss 或 Unix 秒'
  }
  if (Number(form.group_id) <= 0) errors.group_id = '请选择会员组'
  if (form.level < 0 || form.score < 0 || form.successions < 0 || form.maxsuccessions < 0 || form.loginfailure < 0) {
    errors.score = '数值字段不能为负数'
  }
  if (Object.keys(errors).length > 0) return
  if (props.userId === null) return
  loading.value = true
  try {
    const payload: UserSaveRow = {
      ...form,
      group_id: Number(form.group_id),
      username: form.username.trim(),
      nickname: form.nickname.trim(),
      email: form.email.trim(),
      mobile: form.mobile.trim(),
      avatar: form.avatar.trim(),
      birthday: form.birthday.trim(),
      bio: form.bio.trim(),
      money: form.money.trim(),
      prevtime: form.prevtime.trim(),
      logintime: form.logintime.trim(),
      loginip: form.loginip.trim(),
      joinip: form.joinip.trim(),
      jointime: form.jointime.trim()
    }
    await userApi.saveUser(props.userId, payload)
    toast.success('保存成功')
    emit('update:modelValue', false)
    emit('saved')
  } catch (e) {
    const err = e as { field?: string; message?: string }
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
    title="编辑会员"
    :width="800"
    :height="600"
    :shade-closable="!loading"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <form class="form-horizontal" autocomplete="off" @submit.prevent="submit">
      <div v-if="serverError" class="modra-inline-error">{{ serverError }}</div>
      <div class="form-group" :class="{ 'has-error': errors.group_id }">
        <label class="control-label col-xs-12 col-sm-2">会员组：</label>
        <div class="col-xs-12 col-sm-4">
          <select v-model.number="form.group_id" class="form-control">
            <option v-for="g in groups" :key="g.id" :value="g.id">{{ g.name }}</option>
          </select>
          <span v-if="errors.group_id" class="help-block">{{ errors.group_id }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.username }">
        <label class="control-label col-xs-12 col-sm-2"><span class="text-danger">*</span> 用户名：</label>
        <div class="col-xs-12 col-sm-4">
          <input v-model="form.username" type="text" class="form-control" maxlength="32">
          <span v-if="errors.username" class="help-block">{{ errors.username }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.nickname }">
        <label class="control-label col-xs-12 col-sm-2"><span class="text-danger">*</span> 昵称：</label>
        <div class="col-xs-12 col-sm-4">
          <input v-model="form.nickname" type="text" class="form-control" maxlength="50">
          <span v-if="errors.nickname" class="help-block">{{ errors.nickname }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.password }">
        <label class="control-label col-xs-12 col-sm-2">密码：</label>
        <div class="col-xs-12 col-sm-4">
          <input v-model="form.password" type="password" class="form-control" maxlength="30" autocomplete="new-password" placeholder="留空表示不修改密码">
          <span v-if="errors.password" class="help-block">{{ errors.password }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.email }">
        <label class="control-label col-xs-12 col-sm-2"><span class="text-danger">*</span> 电子邮箱：</label>
        <div class="col-xs-12 col-sm-4">
          <input v-model="form.email" type="email" class="form-control" maxlength="100">
          <span v-if="errors.email" class="help-block">{{ errors.email }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.mobile }">
        <label class="control-label col-xs-12 col-sm-2">手机号：</label>
        <div class="col-xs-12 col-sm-4">
          <input v-model="form.mobile" type="text" class="form-control" maxlength="11">
          <span v-if="errors.mobile" class="help-block">{{ errors.mobile }}</span>
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">头像：</label>
        <div class="col-xs-12 col-sm-8">
          <FaUpload v-model="form.avatar" accept="image/*" />
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.level }">
        <label class="control-label col-xs-12 col-sm-2">等级：</label>
        <div class="col-xs-12 col-sm-4">
          <input v-model.number="form.level" type="number" class="form-control" min="0">
          <span v-if="errors.level" class="help-block">{{ errors.level }}</span>
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">性别：</label>
        <div class="col-xs-12 col-sm-8">
          <label class="radio-inline"><input v-model.number="form.gender" type="radio" :value="0"> 保密</label>
          <label class="radio-inline"><input v-model.number="form.gender" type="radio" :value="1"> 男</label>
          <label class="radio-inline"><input v-model.number="form.gender" type="radio" :value="2"> 女</label>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.birthday }">
        <label class="control-label col-xs-12 col-sm-2">生日：</label>
        <div class="col-xs-12 col-sm-4">
          <input v-model="form.birthday" type="date" class="form-control">
          <span v-if="errors.birthday" class="help-block">{{ errors.birthday }}</span>
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">格言：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.bio" type="text" class="form-control" maxlength="100">
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.money }">
        <label class="control-label col-xs-12 col-sm-2">余额：</label>
        <div class="col-xs-12 col-sm-4">
          <input v-model="form.money" type="text" class="form-control" placeholder="0.00">
          <span v-if="errors.money" class="help-block">{{ errors.money }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.score }">
        <label class="control-label col-xs-12 col-sm-2">积分：</label>
        <div class="col-xs-12 col-sm-4">
          <input v-model.number="form.score" type="number" class="form-control" min="0">
          <span v-if="errors.score" class="help-block">{{ errors.score }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.successions }">
        <label class="control-label col-xs-12 col-sm-2">连续登录天数：</label>
        <div class="col-xs-12 col-sm-4">
          <input v-model.number="form.successions" type="number" class="form-control" min="0">
          <span v-if="errors.successions" class="help-block">{{ errors.successions }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.maxsuccessions }">
        <label class="control-label col-xs-12 col-sm-2">最大连续登录天数：</label>
        <div class="col-xs-12 col-sm-4">
          <input v-model.number="form.maxsuccessions" type="number" class="form-control" min="0">
          <span v-if="errors.maxsuccessions" class="help-block">{{ errors.maxsuccessions }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.prevtime }">
        <label class="control-label col-xs-12 col-sm-2">上次登录时间：</label>
        <div class="col-xs-12 col-sm-4">
          <input v-model="form.prevtime" type="text" class="form-control" placeholder="YYYY-MM-DD HH:mm:ss">
          <span v-if="errors.prevtime" class="help-block">{{ errors.prevtime }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.logintime }">
        <label class="control-label col-xs-12 col-sm-2">本次登录时间：</label>
        <div class="col-xs-12 col-sm-4">
          <input v-model="form.logintime" type="text" class="form-control" placeholder="YYYY-MM-DD HH:mm:ss">
          <span v-if="errors.logintime" class="help-block">{{ errors.logintime }}</span>
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">登录 IP：</label>
        <div class="col-xs-12 col-sm-4">
          <input v-model="form.loginip" type="text" class="form-control" maxlength="50">
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.loginfailure }">
        <label class="control-label col-xs-12 col-sm-2">登录失败次数：</label>
        <div class="col-xs-12 col-sm-4">
          <input v-model.number="form.loginfailure" type="number" class="form-control" min="0">
          <span v-if="errors.loginfailure" class="help-block">{{ errors.loginfailure }}</span>
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">注册 IP：</label>
        <div class="col-xs-12 col-sm-4">
          <input v-model="form.joinip" type="text" class="form-control" maxlength="50">
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.jointime }">
        <label class="control-label col-xs-12 col-sm-2">注册时间：</label>
        <div class="col-xs-12 col-sm-4">
          <input v-model="form.jointime" type="text" class="form-control" placeholder="YYYY-MM-DD HH:mm:ss">
          <span v-if="errors.jointime" class="help-block">{{ errors.jointime }}</span>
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
      <button type="button" class="btn btn-primary btn-embossed" :disabled="loading || !canSubmit" @click="submit">
        {{ loading ? '保存中...' : '确定' }}
      </button>
      <button type="button" class="btn btn-default btn-embossed" :disabled="loading" @click="emit('update:modelValue', false)">取消</button>
    </template>
  </FaDialog>
</template>
