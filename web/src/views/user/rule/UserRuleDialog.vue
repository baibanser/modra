<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import FaDialog from '@/components/FaDialog/index.vue'
import FaTreeSelect from '@/components/FaTreeSelect/index.vue'
import { userApi, type UserRuleRow } from '@/api/user'
import { toast } from '@/utils/toast'
import { validateFields, type Rule } from '@/utils/validate'

const props = defineProps<{ modelValue: boolean; ruleId: number | null }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void; (e: 'saved'): void }>()

const isEdit = computed(() => props.ruleId !== null)
const loading = ref(false)
const serverError = ref('')
const errors = reactive<Record<string, string>>({})
const parentOptions = ref<{ value: number; label: string; level: number }[]>([])

const form = reactive({ pid: 0, name: '', title: '', remark: '', ismenu: 1, weigh: 0, status: 'normal' })

function flatten(list: UserRuleRow[], level = 0, out: { value: number; label: string; level: number }[] = []) {
  for (const n of list || []) {
    out.push({ value: n.id, label: n.title || n.name || String(n.id), level })
    flatten(n.children || [], level + 1, out)
  }
  return out
}
function descendants(list: UserRuleRow[], id: number): number[] {
  let found: UserRuleRow | null = null
  const find = (items: UserRuleRow[]) => {
    for (const n of items || []) {
      if (n.id === id) found = n
      find(n.children || [])
    }
  }
  find(list)
  return found ? flatten((found as UserRuleRow).children || []).map((x) => x.value) : []
}

async function loadParents() {
  try {
    const res = await userApi.listUserRules()
    const all = flatten(res.rows || [])
    if (props.ruleId !== null) {
      const bad = new Set<number>([props.ruleId, ...descendants(res.rows || [], props.ruleId)])
      parentOptions.value = all.filter((o) => !bad.has(o.value))
    } else {
      parentOptions.value = all
    }
  } catch {
    parentOptions.value = []
  }
}

watch(
  () => props.modelValue,
  async (open) => {
    if (!open) return
    serverError.value = ''
    for (const k of Object.keys(errors)) delete errors[k]
    form.pid = 0
    form.name = ''
    form.title = ''
    form.remark = ''
    form.ismenu = 1
    form.weigh = 0
    form.status = 'normal'
    if (props.ruleId !== null) {
      try {
        const { row } = await userApi.getUserRule(props.ruleId)
        form.pid = row.pid || 0
        form.name = row.name || ''
        form.title = row.title || ''
        form.remark = row.remark || ''
        form.ismenu = row.ismenu ? 1 : 0
        form.weigh = Number(row.weigh || 0)
        form.status = row.status || 'normal'
      } catch {
        serverError.value = '加载会员规则信息失败'
      }
    }
    await loadParents()
  }
)

async function submit() {
  serverError.value = ''
  for (const k of Object.keys(errors)) delete errors[k]
  const rules: Record<string, { value: unknown; rules: Rule[]; label: string }> = {
    title: { value: form.title, rules: ['required'], label: '标题' },
    weigh: { value: form.weigh, rules: ['integer'], label: '权重' }
  }
  Object.assign(errors, validateFields(rules))
  if (form.title.length > 50) errors.title = '标题不超过50个字符'
  if (form.name.length > 50) errors.name = '名称不超过50个字符'
  if (form.remark.length > 100) errors.remark = '备注不超过100个字符'
  if (form.ismenu === 0 && Number(form.pid) === 0) errors.pid = '非菜单规则必须选择父级'
  if (Object.keys(errors).length > 0) return
  const payload = {
    pid: Number(form.pid) || 0,
    name: form.name.trim(),
    title: form.title.trim(),
    remark: form.remark.trim(),
    ismenu: Number(form.ismenu),
    weigh: Number(form.weigh) || 0,
    status: form.status
  }
  loading.value = true
  try {
    if (isEdit.value && props.ruleId !== null) await userApi.editUserRule(props.ruleId, payload)
    else await userApi.addUserRule(payload)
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
    :title="isEdit ? '编辑会员规则' : '添加会员规则'"
    :width="800"
    :height="600"
    :shade-closable="!loading"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <form class="form-horizontal" autocomplete="off" @submit.prevent="submit">
      <div v-if="serverError" class="modra-inline-error">{{ serverError }}</div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">是否菜单：</label>
        <div class="col-xs-12 col-sm-8">
          <label class="radio-inline"><input v-model.number="form.ismenu" type="radio" :value="1"> 是</label>
          <label class="radio-inline"><input v-model.number="form.ismenu" type="radio" :value="0"> 否</label>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.pid }">
        <label class="control-label col-xs-12 col-sm-2">父级：</label>
        <div class="col-xs-12 col-sm-8">
          <FaTreeSelect v-model="form.pid" :options="parentOptions" :allow-zero="true" placeholder="无（顶级）" />
          <span v-if="errors.pid" class="help-block">{{ errors.pid }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.name }">
        <label class="control-label col-xs-12 col-sm-2">名称：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.name" type="text" class="form-control" maxlength="50" placeholder="规则路径/标识，如 index/user/login">
          <span v-if="errors.name" class="help-block">{{ errors.name }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.title }">
        <label class="control-label col-xs-12 col-sm-2"><span class="text-danger">*</span> 标题：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.title" type="text" class="form-control" maxlength="50">
          <span v-if="errors.title" class="help-block">{{ errors.title }}</span>
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">备注：</label>
        <div class="col-xs-12 col-sm-8">
          <textarea v-model="form.remark" class="form-control" rows="2" maxlength="100" />
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.weigh }">
        <label class="control-label col-xs-12 col-sm-2">权重：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model.number="form.weigh" type="number" class="form-control">
          <span v-if="errors.weigh" class="help-block">{{ errors.weigh }}</span>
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
      <button type="button" class="btn btn-default btn-embossed" :disabled="loading" @click="emit('update:modelValue', false)">取消</button>
    </template>
  </FaDialog>
</template>
