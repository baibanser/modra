<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import FaDialog from '@/components/FaDialog/index.vue'
import FaTree from '@/components/FaTree/index.vue'
import type { TreeNode } from '@/components/FaTree/tree'
import { userApi, type UserRuleRow } from '@/api/user'
import { toast } from '@/utils/toast'
import { validateFields, type Rule } from '@/utils/validate'

const props = defineProps<{ modelValue: boolean; groupId: number | null }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void; (e: 'saved'): void }>()

const loading = ref(false)
const serverError = ref('')
const errors = reactive<Record<string, string>>({})
const nodes = ref<TreeNode[]>([])
const checked = ref<number[]>([])
const form = reactive({ name: '', status: 'normal' })

function toTree(list: UserRuleRow[]): TreeNode[] {
  return (list || []).map((n) => ({ id: n.id, title: n.title || n.name || String(n.id), children: toTree(n.children || []) }))
}

async function loadRules() {
  try {
    const res = await userApi.listUserRules()
    nodes.value = toTree(res.rows || [])
  } catch {
    nodes.value = []
  }
}

watch(
  () => props.modelValue,
  async (open) => {
    if (!open) return
    serverError.value = ''
    for (const k of Object.keys(errors)) delete errors[k]
    form.name = ''
    form.status = 'normal'
    checked.value = []
    await loadRules()
    if (props.groupId !== null) {
      try {
        const res = await userApi.getUserGroup(props.groupId)
        form.name = res.row.name || ''
        form.status = res.row.status || 'normal'
        checked.value = (res.row.rules || '').split(',').map((s) => Number(s.trim())).filter((n) => n > 0)
      } catch {
        serverError.value = '加载会员组信息失败'
      }
    }
  }
)

async function submit() {
  serverError.value = ''
  for (const k of Object.keys(errors)) delete errors[k]
  const rules: Record<string, { value: unknown; rules: Rule[]; label: string }> = {
    name: { value: form.name, rules: ['required'], label: '会员组名称' }
  }
  Object.assign(errors, validateFields(rules))
  if (form.name.length > 50) errors.name = '名称不超过50个字符'
  if (Object.keys(errors).length > 0) return
  const payload = { name: form.name.trim(), rules: checked.value.join(','), status: form.status }
  loading.value = true
  try {
    if (props.groupId !== null) await userApi.editUserGroup(props.groupId, payload)
    else await userApi.addUserGroup(payload)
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
    :title="groupId !== null ? '编辑会员组' : '添加会员组'"
    :width="800"
    :height="600"
    :shade-closable="!loading"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <form class="form-horizontal" autocomplete="off" @submit.prevent="submit">
      <div v-if="serverError" class="modra-inline-error">{{ serverError }}</div>
      <div class="form-group" :class="{ 'has-error': errors.name }">
        <label class="control-label col-xs-12 col-sm-2"><span class="text-danger">*</span> 名称：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.name" type="text" class="form-control" maxlength="50">
          <span v-if="errors.name" class="help-block">{{ errors.name }}</span>
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">权限：</label>
        <div class="col-xs-12 col-sm-8">
          <FaTree v-model="checked" :nodes="nodes" />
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
