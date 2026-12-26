<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import FaDialog from '@/components/FaDialog/index.vue'
import FaTree from '@/components/FaTree/index.vue'
import type { TreeNode } from '@/components/FaTree/tree'
import { authApi, type GroupRow } from '@/api/auth'
import { useAuthStore } from '@/stores/auth'
import { toast } from '@/utils/toast'
import { validateFields, type Rule } from '@/utils/validate'

const props = defineProps<{ modelValue: boolean; groupId: number | null; groups: GroupRow[] }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void; (e: 'saved'): void }>()
const auth = useAuthStore()

const isEdit = computed(() => props.groupId !== null)
const loading = ref(false)
const treeLoading = ref(false)
const serverError = ref('')
const errors = reactive<Record<string, string>>({})
const options = ref<GroupRow[]>([])
const tree = ref<TreeNode[]>([])
const checkedIds = ref<number[]>([])

const form = reactive({ pid: 0, name: '', status: 'normal' })

function descendantSet(rootId: number): Set<number> {
  const out = new Set<number>()
  const queue = [rootId]
  while (queue.length) {
    const cur = queue.shift() as number
    for (const g of props.groups) {
      if (g.pid === cur && !out.has(g.id)) {
        out.add(g.id)
        queue.push(g.id)
      }
    }
  }
  return out
}

function buildOptions() {
  if (props.groupId !== null) {
    const bad = descendantSet(props.groupId)
    bad.add(props.groupId)
    options.value = props.groups.filter((g) => !bad.has(g.id))
  } else {
    options.value = [...props.groups]
  }
}

async function loadTree() {
  if (form.pid < 0) return
  treeLoading.value = true
  try {
    const res = await authApi.roleTree(props.groupId || 0, form.pid)
    tree.value = (res.tree || []) as unknown as TreeNode[]
    checkedIds.value = res.checked || []
  } catch {
    tree.value = []
    checkedIds.value = []
  } finally {
    treeLoading.value = false
  }
}

watch(
  () => props.modelValue,
  async (open) => {
    if (!open) return
    serverError.value = ''
    for (const k of Object.keys(errors)) delete errors[k]
    buildOptions()
    form.name = ''
    form.status = 'normal'
    tree.value = []
    checkedIds.value = []
    if (props.groupId !== null) {
      try {
        const res = await authApi.getGroup(props.groupId)
        form.pid = res.row.pid
        form.name = res.row.name
        form.status = res.row.status || 'normal'
      } catch {
        serverError.value = '加载角色组信息失败'
        return
      }
    } else {
      form.pid = options.value.length ? options.value[0].id : 0
    }
    await loadTree()
  }
)

async function onPidChange() {
  await loadTree()
}

async function submit() {
  serverError.value = ''
  for (const k of Object.keys(errors)) delete errors[k]
  const rules: Record<string, { value: unknown; rules: Rule[]; label: string }> = {
    name: { value: form.name, rules: ['required'], label: '角色组名称' }
  }
  Object.assign(errors, validateFields(rules))
  if (form.pid < 0 || (form.pid === 0 && !auth.isSuperAdmin)) {
    errors.pid = '请选择父级角色组'
  }
  if (Object.keys(errors).length > 0) return
  const payload = {
    row: {
      pid: Number(form.pid),
      name: form.name.trim(),
      rules: checkedIds.value.join(','),
      status: form.status
    }
  }
  loading.value = true
  try {
    if (isEdit.value && props.groupId !== null) await authApi.editGroup(props.groupId, payload)
    else await authApi.addGroup(payload)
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
    :title="isEdit ? '编辑角色组' : '添加角色组'"
    :width="800"
    :height="600"
    :shade-closable="!loading"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <form class="form-horizontal modra-role-form" autocomplete="off" @submit.prevent="submit">
      <div v-if="serverError" class="modra-inline-error">{{ serverError }}</div>
      <div class="form-group" :class="{ 'has-error': errors.pid }">
        <label class="control-label col-xs-12 col-sm-2"><span class="text-danger">*</span> 父级：</label>
        <div class="col-xs-12 col-sm-8">
          <select v-model.number="form.pid" class="form-control" @change="onPidChange">
            <option v-if="auth.isSuperAdmin || (isEdit && form.pid === 0)" :value="0">顶级角色组</option>
            <option v-for="g in options" :key="g.id" :value="g.id">
              {{ '　'.repeat(g.level || 0) }}{{ g.name }}
            </option>
          </select>
          <span v-if="errors.pid" class="help-block">{{ errors.pid }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.name }">
        <label class="control-label col-xs-12 col-sm-2"><span class="text-danger">*</span> 名称：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.name" type="text" class="form-control" maxlength="100" autocomplete="off">
          <span v-if="errors.name" class="help-block">{{ errors.name }}</span>
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">权限：</label>
        <div class="col-xs-12 col-sm-8">
          <div v-if="treeLoading" class="text-muted"><i class="fa fa-spinner fa-spin" /> 正在加载权限树...</div>
          <FaTree v-else v-model="checkedIds" :nodes="tree" />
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
      <button type="button" class="btn btn-primary btn-embossed" :disabled="loading || treeLoading" @click="submit">
        {{ loading ? '保存中...' : '确定' }}
      </button>
      <button type="button" class="btn btn-default btn-embossed" :disabled="loading" @click="emit('update:modelValue', false)">
        取消
      </button>
    </template>
  </FaDialog>
</template>
