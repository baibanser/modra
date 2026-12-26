<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import FaDialog from '@/components/FaDialog/index.vue'
import {
  generalApi,
  type ConfigItemPayload,
  type ConfigOption
} from '@/api/general'
import { toast } from '@/utils/toast'
import { validateFields, type Rule } from '@/utils/validate'

const props = defineProps<{
  modelValue: boolean
  itemId: number | null
  groups: { name: string; title: string }[]
  typeOptions: ConfigOption[]
  ruleOptions: ConfigOption[]
}>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void; (e: 'saved'): void }>()

const isEdit = computed(() => props.itemId !== null)
const loading = ref(false)
const serverError = ref('')
const errors = reactive<Record<string, string>>({})
const tables = ref<string[]>([])
const fields = ref<string[]>([])

const form = reactive({
  name: '',
  group_key: 'basic',
  title: '',
  tip: '',
  type: 'string',
  visible: '',
  value: '',
  content: '',
  rule: '',
  extend: '',
  setting: ''
})
const sp = reactive({ table: '', primarykey: 'id', field: 'name' })

const isSelectPageType = computed(() => form.type === 'selectpage' || form.type === 'selectpages')

async function loadTables() {
  if (tables.value.length) return
  try {
    const res = await generalApi.configTables()
    tables.value = res.tables || []
  } catch {
    tables.value = []
  }
}
async function loadFields() {
  if (!sp.table) {
    fields.value = []
    return
  }
  try {
    const res = await generalApi.configFields(sp.table)
    fields.value = res.fields || []
  } catch {
    fields.value = []
  }
}

watch(
  () => form.type,
  async (t) => {
    if (t === 'selectpage' || t === 'selectpages') {
      await loadTables()
      if (sp.table) await loadFields()
    }
  }
)
watch(
  () => sp.table,
  async (t) => {
    if (t && tables.value.length) await loadFields()
  }
)

watch(
  () => props.modelValue,
  async (open) => {
    if (!open) return
    serverError.value = ''
    for (const k of Object.keys(errors)) delete errors[k]
    form.name = ''
    form.group_key = props.groups[0]?.name || 'basic'
    form.title = ''
    form.tip = ''
    form.type = props.typeOptions[0]?.value || 'string'
    form.visible = ''
    form.value = ''
    form.content = ''
    form.rule = ''
    form.extend = ''
    form.setting = ''
    sp.table = ''
    sp.primarykey = 'id'
    sp.field = 'name'
    fields.value = []
    if (props.itemId !== null) {
      try {
        const { row } = await generalApi.getConfigItem(props.itemId)
        form.name = row.name
        form.group_key = row.group_key
        form.title = row.title || ''
        form.tip = row.tip || ''
        form.type = row.type || 'string'
        form.visible = row.visible || ''
        form.value = row.value || ''
        form.content = row.content || ''
        form.rule = row.rule || ''
        form.extend = row.extend || ''
        form.setting = row.setting || ''
        if (form.type === 'selectpage' || form.type === 'selectpages') {
          await loadTables()
          try {
            const s = JSON.parse(form.setting || '{}') as { table?: string; primarykey?: string; field?: string }
            sp.table = s.table || ''
            sp.primarykey = s.primarykey || 'id'
            sp.field = s.field || 'name'
          } catch {
            /* 保留原始 setting 文本 */
          }
          if (sp.table) await loadFields()
        }
      } catch {
        serverError.value = '加载配置信息失败'
      }
    }
  }
)

async function checkName() {
  if (!form.name.trim()) return
  try {
    const res = await generalApi.checkConfigName(form.name.trim(), props.itemId || 0)
    if (res.exists) errors.name = '变量名已存在'
  } catch {
    /* ignore */
  }
}

async function submit() {
  serverError.value = ''
  for (const k of Object.keys(errors)) delete errors[k]
  const rules: Record<string, { value: unknown; rules: Rule[]; label: string }> = {
    name: { value: form.name, rules: ['required'], label: '变量名' },
    title: { value: form.title, rules: ['required'], label: '配置标题' }
  }
  Object.assign(errors, validateFields(rules))
  if (!/^[a-zA-Z_][a-zA-Z0-9_]{0,29}$/.test(form.name.trim())) {
    errors.name = '变量名必须以字母/下划线开头，仅含字母数字下划线且不超过30个字符'
  }
  if (Object.keys(errors).length > 0) return
  try {
    const exists = await generalApi.checkConfigName(form.name.trim(), props.itemId || 0)
    if (exists.exists) {
      errors.name = '变量名已存在'
      return
    }
  } catch {
    /* ignore */
  }
  let setting = form.setting.trim()
  if (isSelectPageType.value && tables.value.length > 0) {
    setting = JSON.stringify({ table: sp.table, primarykey: sp.primarykey, field: sp.field })
  }
  const payload: ConfigItemPayload = {
    name: form.name.trim(),
    group_key: form.group_key,
    title: form.title.trim(),
    tip: form.tip.trim(),
    type: form.type,
    visible: form.visible.trim(),
    value: form.value,
    content: form.content,
    rule: form.rule.trim(),
    extend: form.extend.trim(),
    setting
  }
  loading.value = true
  try {
    if (isEdit.value && props.itemId !== null) await generalApi.editConfigItem(props.itemId, payload)
    else await generalApi.addConfigItem(payload)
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
    :title="isEdit ? '编辑配置项' : '新增配置项'"
    :width="800"
    :height="600"
    :shade-closable="!loading"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <form class="form-horizontal" autocomplete="off" @submit.prevent="submit">
      <div v-if="serverError" class="modra-inline-error">{{ serverError }}</div>
      <div class="form-group" :class="{ 'has-error': errors.group_key }">
        <label class="control-label col-xs-12 col-sm-2">分组：</label>
        <div class="col-xs-12 col-sm-8">
          <select v-model="form.group_key" class="form-control">
            <option v-for="g in groups" :key="g.name" :value="g.name">{{ g.title }}（{{ g.name }}）</option>
          </select>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.name }">
        <label class="control-label col-xs-12 col-sm-2"><span class="text-danger">*</span> 变量名：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.name" type="text" class="form-control" maxlength="30" placeholder="如 site_name" @blur="checkName">
          <span v-if="errors.name" class="help-block">{{ errors.name }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.title }">
        <label class="control-label col-xs-12 col-sm-2"><span class="text-danger">*</span> 标题：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.title" type="text" class="form-control" maxlength="100">
          <span v-if="errors.title" class="help-block">{{ errors.title }}</span>
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">提示：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.tip" type="text" class="form-control" maxlength="100">
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">类型：</label>
        <div class="col-xs-12 col-sm-8">
          <select v-model="form.type" class="form-control">
            <option v-for="t in typeOptions" :key="t.value" :value="t.value">{{ t.label }}（{{ t.value }}）</option>
            <option value="bool">布尔单选（bool，内部类型）</option>
          </select>
        </div>
      </div>
      <template v-if="isSelectPageType">
        <div class="form-group">
          <label class="control-label col-xs-12 col-sm-2">数据表：</label>
          <div class="col-xs-12 col-sm-8">
            <select v-if="tables.length" v-model="sp.table" class="form-control">
              <option value="">请选择数据表</option>
              <option v-for="t in tables" :key="t" :value="t">{{ t }}</option>
            </select>
            <input v-else v-model="sp.table" type="text" class="form-control" placeholder="仅超管可选表；此处输入已授权表名">
          </div>
        </div>
        <div class="form-group">
          <label class="control-label col-xs-12 col-sm-2">主键：</label>
          <div class="col-xs-12 col-sm-4">
            <select v-if="fields.length" v-model="sp.primarykey" class="form-control">
              <option v-for="f in fields" :key="f" :value="f">{{ f }}</option>
            </select>
            <input v-else v-model="sp.primarykey" type="text" class="form-control">
          </div>
          <label class="control-label col-xs-12 col-sm-1">显示字段：</label>
          <div class="col-xs-12 col-sm-3">
            <select v-if="fields.length" v-model="sp.field" class="form-control">
              <option v-for="f in fields" :key="f" :value="f">{{ f }}</option>
            </select>
            <input v-else v-model="sp.field" type="text" class="form-control">
          </div>
        </div>
      </template>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">字典内容：</label>
        <div class="col-xs-12 col-sm-8">
          <textarea v-model="form.content" class="form-control" rows="2" placeholder='select/radio/checkbox 使用，如 ["请选择","SMTP"] 或 {"a":"A"}' />
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">默认值：</label>
        <div class="col-xs-12 col-sm-8">
          <textarea v-model="form.value" class="form-control" rows="2" />
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">校验规则：</label>
        <div class="col-xs-12 col-sm-8">
          <select v-model="form.rule" class="form-control">
            <option value="">无</option>
            <option v-for="r in ruleOptions" :key="r.value" :value="r.value">{{ r.label }}（{{ r.value }}）</option>
          </select>
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">可见条件：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.visible" type="text" class="form-control" maxlength="255" placeholder="favisible 表达式，如 row[type] == 'select'">
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">扩展属性：</label>
        <div class="col-xs-12 col-sm-8">
          <textarea v-model="form.extend" class="form-control" rows="2" placeholder="custom 类型时作为可信 HTML 展示（仅超管可编辑）" />
        </div>
      </div>
      <div v-if="!isSelectPageType" class="form-group">
        <label class="control-label col-xs-12 col-sm-2">预留设置：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.setting" type="text" class="form-control" maxlength="255" placeholder="JSON 对象（预留）">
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
