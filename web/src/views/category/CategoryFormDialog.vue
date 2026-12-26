<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import FaDialog from '@/components/FaDialog/index.vue'
import FaTreeSelect from '@/components/FaTreeSelect/index.vue'
import FaUpload from '@/components/FaUpload/index.vue'
import { generalApi, type CategoryRow } from '@/api/general'
import { toast } from '@/utils/toast'
import { validateFields, type Rule } from '@/utils/validate'

const props = defineProps<{
  modelValue: boolean
  categoryId: number | null
  typeOptions: { value: string; label: string }[]
}>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void; (e: 'saved'): void }>()

const isEdit = computed(() => props.categoryId !== null)
const loading = ref(false)
const serverError = ref('')
const errors = reactive<Record<string, string>>({})
const flat = ref<{ value: number; label: string; level: number }[]>([])

const form = reactive({
  pid: 0,
  type: '',
  name: '',
  nickname: '',
  flag: [] as string[],
  image: '',
  keywords: '',
  description: '',
  diyname: '',
  weigh: 0,
  status: 'normal'
})

const flagOptions = [
  { value: 'hot', label: '热门' },
  { value: 'index', label: '首页' },
  { value: 'recommend', label: '推荐' }
]

function flatten(nodes: CategoryRow[], level = 0, out: { value: number; label: string; level: number }[] = []) {
  for (const n of nodes || []) {
    out.push({ value: n.id, label: n.name, level })
    flatten(n.children || [], level + 1, out)
  }
  return out
}
function descendantsOf(nodes: CategoryRow[], id: number): number[] {
  let found: CategoryRow | null = null
  const find = (list: CategoryRow[]) => {
    for (const n of list || []) {
      if (n.id === id) found = n
      find(n.children || [])
    }
  }
  find(nodes)
  return found ? flatten((found as CategoryRow).children || []).map((x) => x.value) : []
}

async function loadOptions() {
  try {
    const res = await generalApi.listCategories({ limit: 1000 })
    const nodes = res.rows || []
    const all = flatten(nodes)
    if (props.categoryId !== null) {
      const bad = new Set<number>([props.categoryId, ...descendantsOf(nodes, props.categoryId)])
      flat.value = all.filter((o) => !bad.has(o.value))
    } else {
      flat.value = all
    }
  } catch {
    flat.value = []
  }
}

watch(
  () => props.modelValue,
  async (open) => {
    if (!open) return
    serverError.value = ''
    for (const k of Object.keys(errors)) delete errors[k]
    form.pid = 0
    form.type = props.typeOptions[0]?.value || 'page'
    form.name = ''
    form.nickname = ''
    form.flag = []
    form.image = ''
    form.keywords = ''
    form.description = ''
    form.diyname = ''
    form.weigh = 0
    form.status = 'normal'
    await loadOptions()
    if (props.categoryId !== null) {
      try {
        const { row } = await generalApi.getCategory(props.categoryId)
        form.pid = row.pid
        form.type = row.type
        form.name = row.name || ''
        form.nickname = row.nickname || ''
        form.flag = (row.flag || '').split(',').filter(Boolean)
        form.image = row.image || ''
        form.keywords = row.keywords || ''
        form.description = row.description || ''
        form.diyname = row.diyname || ''
        form.weigh = Number(row.weigh || 0)
        form.status = row.status || 'normal'
      } catch {
        serverError.value = '加载分类信息失败'
      }
    }
  }
)

function toggleFlag(v: string, checked: boolean) {
  if (checked) {
    if (!form.flag.includes(v)) form.flag = [...form.flag, v]
  } else {
    form.flag = form.flag.filter((f) => f !== v)
  }
}

async function submit() {
  serverError.value = ''
  for (const k of Object.keys(errors)) delete errors[k]
  const rules: Record<string, { value: unknown; rules: Rule[]; label: string }> = {
    name: { value: form.name, rules: ['required'], label: '分类名称' },
    type: { value: form.type, rules: ['required'], label: '分类类型' },
    weigh: { value: form.weigh, rules: ['integer'], label: '权重' }
  }
  Object.assign(errors, validateFields(rules))
  if (Object.keys(errors).length > 0) return
  const payload = {
    pid: Number(form.pid) || 0,
    type: form.type,
    name: form.name.trim(),
    nickname: form.nickname.trim(),
    flag: form.flag.join(','),
    image: form.image,
    keywords: form.keywords.trim(),
    description: form.description.trim(),
    diyname: form.diyname.trim(),
    weigh: Number(form.weigh) || 0,
    status: form.status
  }
  loading.value = true
  try {
    if (isEdit.value && props.categoryId !== null) await generalApi.editCategory(props.categoryId, payload)
    else await generalApi.addCategory(payload)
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
    :title="isEdit ? '编辑分类' : '添加分类'"
    :width="800"
    :height="600"
    :shade-closable="!loading"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <form class="form-horizontal" autocomplete="off" @submit.prevent="submit">
      <div v-if="serverError" class="modra-inline-error">{{ serverError }}</div>
      <div class="form-group" :class="{ 'has-error': errors.type }">
        <label class="control-label col-xs-12 col-sm-2"><span class="text-danger">*</span> 类型：</label>
        <div class="col-xs-12 col-sm-8">
          <select v-model="form.type" class="form-control">
            <option v-for="t in typeOptions" :key="t.value" :value="t.value">{{ t.label }}</option>
          </select>
          <span v-if="errors.type" class="help-block">{{ errors.type }}</span>
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">父级：</label>
        <div class="col-xs-12 col-sm-8">
          <FaTreeSelect v-model="form.pid" :options="flat" :allow-zero="true" placeholder="无（顶级分类）" />
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.name }">
        <label class="control-label col-xs-12 col-sm-2"><span class="text-danger">*</span> 名称：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.name" type="text" class="form-control" maxlength="30">
          <span v-if="errors.name" class="help-block">{{ errors.name }}</span>
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">别名：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.nickname" type="text" class="form-control" maxlength="50">
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">标志：</label>
        <div class="col-xs-12 col-sm-8">
          <label v-for="f in flagOptions" :key="f.value" class="checkbox-inline">
            <input type="checkbox" :checked="form.flag.includes(f.value)" @change="toggleFlag(f.value, ($event.target as HTMLInputElement).checked)">
            {{ f.label }}
          </label>
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">图片：</label>
        <div class="col-xs-12 col-sm-8">
          <FaUpload v-model="form.image" accept="image/*" />
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">关键词：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.keywords" type="text" class="form-control" maxlength="255">
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">描述：</label>
        <div class="col-xs-12 col-sm-8">
          <textarea v-model="form.description" class="form-control" rows="2" maxlength="255" />
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-xs-12 col-sm-2">自定义名称：</label>
        <div class="col-xs-12 col-sm-8">
          <input v-model="form.diyname" type="text" class="form-control" maxlength="30">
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
      <button type="button" class="btn btn-default btn-embossed" :disabled="loading" @click="emit('update:modelValue', false)">
        取消
      </button>
    </template>
  </FaDialog>
</template>
