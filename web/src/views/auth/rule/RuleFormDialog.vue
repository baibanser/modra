<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import FaDialog from '@/components/FaDialog/index.vue'
import FaIconPicker from '@/components/FaIconPicker/index.vue'
import { authApi, type RulePayload, type RuleRow } from '@/api/auth'
import { toast } from '@/utils/toast'
import { validateFields, type Rule } from '@/utils/validate'

const props = defineProps<{ modelValue: boolean; ruleId: number | null }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void; (e: 'saved'): void }>()

const isEdit = computed(() => props.ruleId !== null)
const loading = ref(false)
const serverError = ref('')
const errors = reactive<Record<string, string>>({})
const parentOptions = ref<{ id: number; title: string; depth: number }[]>([])

const form = reactive({
  pid: 0,
  ismenu: 1,
  name: '',
  title: '',
  icon: 'fa fa-circle-o',
  url: '',
  condition: '',
  menutype: '',
  extend: '',
  py: '',
  pinyin: '',
  weigh: 0,
  status: 'normal',
  remark: ''
})

function flattenRules(nodes: RuleRow[], depth = 0, out: { id: number; title: string; depth: number }[] = []) {
  for (const n of nodes || []) {
    out.push({ id: n.id, title: n.title, depth })
    flattenRules(n.children || [], depth + 1, out)
  }
  return out
}
function collectIDs(nodes: RuleRow[]): number[] {
  return flattenRules(nodes).map((x) => x.id)
}
function descendantIDsOf(nodes: RuleRow[], id: number): number[] {
  let found: RuleRow | null = null
  const find = (list: RuleRow[]) => {
    for (const n of list || []) {
      if (n.id === id) found = n
      find(n.children || [])
    }
  }
  find(nodes)
  return found ? collectIDs((found as RuleRow).children || []) : []
}

async function loadParentOptions() {
  try {
    const res = await authApi.listRules()
    const all = flattenRules(res.rows || [])
    if (props.ruleId !== null) {
      const bad = new Set<number>([props.ruleId, ...descendantIDsOf(res.rows || [], props.ruleId)])
      parentOptions.value = all.filter((o) => !bad.has(o.id))
    } else {
      parentOptions.value = all
    }
  } catch {
    parentOptions.value = []
  }
}

async function loadRule(id: number) {
  try {
    const { row } = await authApi.getRule(id)
    form.pid = row.pid
    form.ismenu = row.ismenu ? 1 : 0
    form.name = row.name || ''
    form.title = row.title || ''
    form.icon = row.icon || 'fa fa-circle-o'
    form.url = row.url || ''
    form.condition = row.condition || ''
    form.menutype = row.menutype || ''
    form.extend = row.extend || ''
    form.py = row.py || ''
    form.pinyin = row.pinyin || ''
    form.weigh = Number(row.weigh || 0)
    form.status = row.status || 'normal'
    form.remark = row.remark || ''
  } catch {
    serverError.value = '加载规则信息失败'
  }
}

watch(
  () => props.modelValue,
  async (open) => {
    if (!open) return
    serverError.value = ''
    for (const k of Object.keys(errors)) delete errors[k]
    form.pid = 1
    form.ismenu = 1
    form.name = ''
    form.title = ''
    form.icon = 'fa fa-circle-o'
    form.url = ''
    form.condition = ''
    form.menutype = ''
    form.extend = ''
    form.py = ''
    form.pinyin = ''
    form.weigh = 0
    form.status = 'normal'
    form.remark = ''
    if (props.ruleId !== null) await loadRule(props.ruleId)
    await loadParentOptions()
  }
)

function onIsMenuChange() {
  if (form.ismenu === 0 && form.pid === 0) form.pid = 1
}

async function submit() {
  serverError.value = ''
  for (const k of Object.keys(errors)) delete errors[k]
  const rules: Record<string, { value: unknown; rules: Rule[]; label: string }> = {
    name: { value: form.name, rules: ['required'], label: '规则名称' },
    title: { value: form.title, rules: ['required'], label: '标题' },
    weigh: { value: form.weigh, rules: ['integer'], label: '权重' }
  }
  Object.assign(errors, validateFields(rules))
  if (form.ismenu === 0 && Number(form.pid) === 0) errors.pid = '非菜单规则必须选择父级'
  if (Object.keys(errors).length > 0) return

  const payload: RulePayload = {
    row: {
      pid: Number(form.pid),
      ismenu: Number(form.ismenu),
      name: form.name.trim(),
      title: form.title.trim(),
      icon: form.icon.trim() || 'fa fa-circle-o',
      url: form.url.trim(),
      condition: form.condition.trim(),
      menutype: form.menutype,
      extend: form.extend.trim(),
      py: form.py.trim(),
      pinyin: form.pinyin.trim(),
      weigh: Number(form.weigh) || 0,
      status: form.status,
      remark: form.remark.trim()
    }
  }
  loading.value = true
  try {
    if (isEdit.value && props.ruleId !== null) await authApi.editRule(props.ruleId, payload)
    else await authApi.addRule(payload)
    toast.success('保存成功')
    emit('update:modelValue', false)
    emit('saved')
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
    :title="isEdit ? '编辑规则' : '添加规则'"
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
          <label class="radio-inline"><input v-model.number="form.ismenu" type="radio" :value="1" @change="onIsMenuChange"> 是</label>
          <label class="radio-inline"><input v-model.number="form.ismenu" type="radio" :value="0" @change="onIsMenuChange"> 否</label>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.pid }">
        <label class="control-label col-xs-12 col-sm-2"><span class="text-danger">*</span> 父级：</label>
        <div class="col-xs-12 col-sm-8">
          <select v-model.number="form.pid" class="form-control">
            <option :value="0">无（顶级菜单）</option>
            <option v-for="o in parentOptions" :key="o.id" :value="o.id">
              {{ '　'.repeat(o.depth) }}{{ o.title }}
            </option>
          </select>
          <span v-if="errors.pid" class="help-block">{{ errors.pid }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.name }">
        <label class="control-label col-xs-12 col-sm-2"><span class="text-danger">*</span> 名称：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.name" type="text" class="form-control" maxlength="100" placeholder="如 auth/admin/index 或菜单名">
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
      <div v-if="form.ismenu === 1" class="form-group">
        <label class="control-label col-xs-12 col-sm-2">URL：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.url" type="text" class="form-control" maxlength="255" placeholder="留空由 name 推导">
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">图标：</label>
        <div class="col-xs-12 col-sm-8">
          <FaIconPicker v-model="form.icon" />
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">条件：</label>
        <div class="col-xs-12 col-sm-8">
          <textarea v-model="form.condition" class="form-control" rows="2" placeholder="首期不参与条件求值（非空按不满足处理）" />
        </div>
      </div>
      <div v-if="form.ismenu === 1" class="form-group">
        <label class="control-label col-xs-12 col-sm-2">菜单类型：</label>
        <div class="col-xs-12 col-sm-8">
          <select v-model="form.menutype" class="form-control">
            <option value="">默认（addtabs）</option>
            <option value="addtabs">addtabs</option>
            <option value="blank">blank</option>
            <option value="dialog">dialog</option>
            <option value="ajax">ajax</option>
          </select>
        </div>
      </div>
      <div v-if="form.ismenu === 1" class="form-group">
        <label class="control-label col-xs-12 col-sm-2">扩展属性：</label>
        <div class="col-xs-12 col-sm-8">
          <textarea v-model="form.extend" class="form-control" rows="2" placeholder="如 badge=hot&color=red" />
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">备注：</label>
        <div class="col-xs-12 col-sm-8">
          <textarea v-model="form.remark" class="form-control" rows="2" />
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">拼音：</label>
        <div class="col-xs-12 col-sm-4">
          <input v-model="form.py" type="text" class="form-control" maxlength="30" placeholder="首字母（留空自动生成）">
        </div>
        <div class="col-xs-12 col-sm-4">
          <input v-model="form.pinyin" type="text" class="form-control" maxlength="100" placeholder="全拼（留空自动生成）">
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.weigh }">
        <label class="control-label col-xs-12 col-sm-2"><span class="text-danger">*</span> 权重：</label>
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
      <button type="button" class="btn btn-default btn-embossed" :disabled="loading" @click="emit('update:modelValue', false)">
        取消
      </button>
    </template>
  </FaDialog>
</template>
