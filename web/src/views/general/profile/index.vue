<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import FaDateRange from '@/components/FaDateRange/index.vue'
import FaPagination from '@/components/FaPagination/index.vue'
import request from '@/api/request'
import { generalApi } from '@/api/general'
import type { LogRow } from '@/api/auth'
import { useAuthStore } from '@/stores/auth'
import { assetUrl, formatDateTime } from '@/utils/format'
import { toast } from '@/utils/toast'
import { validateFields, type Rule } from '@/utils/validate'

const auth = useAuthStore()
const loading = ref(false)
const saving = ref(false)
const errors = reactive<Record<string, string>>({})
const groupNames = ref<string[]>([])
const avatarInput = ref<HTMLInputElement | null>(null)

const form = reactive({
  username: '',
  nickname: '',
  email: '',
  mobile: '',
  avatar: '',
  oldpassword: '',
  password: ''
})

const avatarSrc = () => assetUrl(form.avatar || '/assets/img/avatar.png')

function pickAvatar() {
  avatarInput.value?.click()
}

async function onAvatarChange(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  const fd = new FormData()
  fd.append('file', file)
  try {
    const res = await request.post('/ajax/upload', fd)
    const data = res.data as { url?: string }
    if (data?.url) {
      form.avatar = data.url
      toast.success('头像上传成功')
    }
  } catch {
    /* 失败信息已由请求层提示 */
  }
}

async function loadProfile() {
  loading.value = true
  try {
    const res = await generalApi.profileIndex({ offset: 0, limit: 10 })
    const p = res.profile
    form.username = p.username
    form.nickname = p.nickname
    form.email = p.email
    form.mobile = p.mobile
    form.avatar = p.avatar
    groupNames.value = res.group_names || []
  } catch {
    /* handled */
  } finally {
    loading.value = false
  }
}

async function resetProfile() {
  form.oldpassword = ''
  form.password = ''
  for (const k of Object.keys(errors)) delete errors[k]
  await loadProfile()
}

async function save() {
  for (const k of Object.keys(errors)) delete errors[k]
  const rules: Record<string, { value: unknown; rules: Rule[]; label: string }> = {
    nickname: { value: form.nickname, rules: ['required'], label: '昵称' },
    email: { value: form.email, rules: ['required', 'email'], label: '邮箱' },
    mobile: { value: form.mobile, rules: ['mobile'], label: '手机号' },
    oldpassword: { value: form.oldpassword, rules: form.password ? ['required'] : [], label: '当前密码' },
    password: { value: form.password, rules: ['password'], label: '密码' }
  }
  Object.assign(errors, validateFields(rules))
  if (Object.keys(errors).length > 0) return
  saving.value = true
  try {
    const res = await generalApi.updateProfile({
      nickname: form.nickname.trim(),
      email: form.email.trim(),
      mobile: form.mobile.trim(),
      avatar: form.avatar,
      password: form.password,
      oldpassword: form.oldpassword
    })
    form.oldpassword = ''
    form.password = ''
    toast.success('保存成功')
    if (res.password_changed) toast.warning('密码已修改，其他设备需重新登录')
    await auth.init(true)
  } catch (e) {
    const err = e as { field?: string; message?: string }
    if (err.field) errors[err.field] = err.message || '参数错误'
  } finally {
    saving.value = false
  }
}

// ---- 我的操作日志 ----
const logs = ref<LogRow[]>([])
const logTotal = ref(0)
const logOffset = ref(0)
const logLimit = ref(10)
const logSearch = ref('')
const logRange = ref('')
const showLogSearch = ref(false)

async function loadLogs() {
  const params: Record<string, unknown> = { offset: logOffset.value, limit: logLimit.value }
  if (logSearch.value.trim()) params.search = logSearch.value.trim()
  if (logRange.value.trim()) {
    params.filter = JSON.stringify({ createtime: logRange.value.trim() })
    params.op = JSON.stringify({ createtime: 'RANGE' })
  }
  try {
    const res = await generalApi.profileIndex(params)
    logs.value = res.logs.rows as unknown as LogRow[]
    logTotal.value = res.logs.total
  } catch {
    logs.value = []
    logTotal.value = 0
  }
}
function searchLogs() {
  logOffset.value = 0
  void loadLogs()
}
function resetLogs() {
  logSearch.value = ''
  logRange.value = ''
  logOffset.value = 0
  void loadLogs()
}
function changeLimit(v: number) {
  logLimit.value = v
  logOffset.value = 0
  void loadLogs()
}
function changeOffset(v: number) {
  logOffset.value = v
  void loadLogs()
}

onMounted(async () => {
  await loadProfile()
  await loadLogs()
})
</script>

<template>
  <div class="modra-page">
    <div class="row">
      <div class="col-md-4">
        <div class="box box-primary modra-profile-box">
          <div class="panel-heading">个人资料</div>
          <div class="panel-body">
            <form id="update-form" role="form" autocomplete="off" @submit.prevent="save">
              <div class="box-body box-profile">
                <div class="profile-avatar-container modra-profile-avatar" title="点击编辑" @click="pickAvatar">
                  <img class="profile-user-img img-responsive img-circle" :src="avatarSrc()" alt="">
                  <div class="profile-avatar-text img-circle">点击编辑</div>
                  <input ref="avatarInput" type="file" accept="image/*" @change="onAvatarChange">
                </div>
                <h3 class="profile-username text-center">{{ form.nickname || form.username }}</h3>

                <div class="form-group">
                  <label for="username" class="control-label">用户名：</label>
                  <input id="username" :value="form.username" type="text" class="form-control" disabled>
                  <span class="help-block" style="margin-bottom: 0">所属角色组：{{ groupNames.join('、') || '-' }}</span>
                </div>
                <div class="form-group" :class="{ 'has-error': errors.mobile }">
                  <label for="mobile" class="control-label">手机：</label>
                  <input id="mobile" v-model="form.mobile" type="text" class="form-control" maxlength="11">
                  <span v-if="errors.mobile" class="help-block">{{ errors.mobile }}</span>
                </div>
                <div class="form-group" :class="{ 'has-error': errors.email }">
                  <label for="email" class="control-label"><span class="text-danger">*</span> 邮箱：</label>
                  <input id="email" v-model="form.email" type="email" class="form-control" maxlength="100">
                  <span v-if="errors.email" class="help-block">{{ errors.email }}</span>
                </div>
                <div class="form-group" :class="{ 'has-error': errors.nickname }">
                  <label for="nickname" class="control-label"><span class="text-danger">*</span> 昵称：</label>
                  <input id="nickname" v-model="form.nickname" type="text" class="form-control" maxlength="50">
                  <span v-if="errors.nickname" class="help-block">{{ errors.nickname }}</span>
                </div>
                <div class="form-group" :class="{ 'has-error': errors.oldpassword }">
                  <label for="oldpassword" class="control-label">当前密码：</label>
                  <input id="oldpassword" v-model="form.oldpassword" type="password" class="form-control" maxlength="30" autocomplete="current-password" placeholder="修改密码时必填">
                  <span v-if="errors.oldpassword" class="help-block">{{ errors.oldpassword }}</span>
                </div>
                <div class="form-group" :class="{ 'has-error': errors.password }">
                  <label for="password" class="control-label">新密码：</label>
                  <input id="password" v-model="form.password" type="password" class="form-control" maxlength="30" autocomplete="new-password" placeholder="留空表示不修改密码">
                  <span v-if="errors.password" class="help-block">{{ errors.password }}</span>
                </div>
                <div class="form-group">
                  <button type="submit" class="btn btn-primary" :disabled="saving || loading">
                    {{ saving ? '保存中...' : '提交' }}
                  </button>
                  <button type="button" class="btn btn-default" :disabled="saving || loading" @click="resetProfile">重置</button>
                </div>
              </div>
            </form>
          </div>
        </div>
      </div>

      <div class="col-md-8">
        <div class="panel panel-default panel-intro panel-nav">
          <div class="panel-heading">
            <ul class="nav nav-tabs">
              <li class="active"><a href="#one" @click.prevent><i class="fa fa-list" /> 操作日志</a></li>
            </ul>
          </div>
          <div class="panel-body">
            <div class="tab-content">
              <div id="one" class="tab-pane fade active in">
                <div class="widget-body no-padding">
                  <div class="fixed-table-toolbar">
                    <div class="bs-bars pull-left">
                      <div class="toolbar">
                        <button type="button" class="btn btn-primary btn-refresh" title="刷新" @click="searchLogs">
                          <i class="fa fa-refresh" />
                        </button>
                      </div>
                    </div>
                    <div class="columns-right pull-right modra-table__searchtoggle">
                      <button type="button" class="btn btn-default" title="普通搜索" :class="{ active: showLogSearch }" @click="showLogSearch = !showLogSearch">
                        <i class="glyphicon glyphicon-search" />
                      </button>
                    </div>
                    <div class="pull-right search modra-table__search">
                      <input v-model="logSearch" type="text" class="form-control" placeholder="搜索" @keyup.enter="searchLogs">
                    </div>
                  </div>
                  <form v-if="showLogSearch" class="form-horizontal modra-commonsearch" @submit.prevent="searchLogs">
                    <div class="row">
                      <div class="form-group col-xs-12">
                        <label class="control-label col-xs-2">关键词：</label>
                        <div class="col-xs-10">
                          <input v-model="logSearch" type="text" class="form-control input-sm" placeholder="标题 / URL / IP">
                        </div>
                      </div>
                      <div class="form-group col-xs-12">
                        <label class="control-label col-xs-2">操作时间：</label>
                        <div class="col-xs-10">
                          <FaDateRange v-model="logRange" />
                        </div>
                      </div>
                    </div>
                    <div class="modra-commonsearch__actions">
                      <button type="submit" class="btn btn-primary btn-sm"><i class="fa fa-search" /> 搜索</button>
                      <button type="button" class="btn btn-default btn-sm" @click="resetLogs"><i class="fa fa-rotate-left" /> 重置</button>
                    </div>
                  </form>
                  <div class="bootstrap-table modra-table modra-profile-logs">
                    <div class="fixed-table-container">
                      <table class="table table-striped table-bordered table-hover table-nowrap">
                        <thead>
                          <tr><th width="70">ID</th><th width="100">标题</th><th>链接</th><th width="150">IP</th><th width="180">操作时间</th></tr>
                        </thead>
                        <tbody>
                          <tr v-if="logs.length === 0"><td colspan="5" class="text-center text-muted">没有找到匹配的记录</td></tr>
                          <tr v-for="row in logs" :key="row.id">
                            <td>{{ row.id }}</td>
                            <td>{{ row.title }}</td>
                            <td>
                              <div class="input-group input-group-sm modra-log-url">
                                <input :value="row.url" type="text" class="form-control" readonly>
                                <span class="input-group-addon"><i class="fa fa-link" /></span>
                              </div>
                            </td>
                            <td>{{ row.ip || '' }}</td>
                            <td>{{ formatDateTime(row.createtime) }}</td>
                          </tr>
                        </tbody>
                      </table>
                    </div>
                    <FaPagination :total="logTotal" :limit="logLimit" :offset="logOffset" @update:limit="changeLimit" @update:offset="changeOffset" />
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
