<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import FaDialog from '@/components/FaDialog/index.vue'
import cmsApi, { type FieldPayload } from '@/api/cms'
import { toast } from '@/utils/toast'

const props = defineProps<{ modelValue: boolean; source: string; sourceId: number; fieldId: number | null }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void; (e: 'saved'): void }>()

const isEdit = computed(() => props.fieldId !== null)
const loading = ref(false)
const error = ref('')
let loadSeq = 0
const types = ref<{ type: string; title: string }[]>([])
const rules = ref<{ name: string; title: string }[]>([])

const form = reactive<FieldPayload>({
  name: '',
  type: 'string',
  title: '',
  content: '{}',
  filterlist: '{}',
  defaultvalue: '',
  rule: '',
  msg: '',
  ok: '',
  tip: '',
  decimals: 0,
  length: 0,
  minimum: 0,
  maximum: 0,
  extend: '',
  setting: '{}',
  favisible: '{}',
  weigh: 0,
  isorder: 0,
  iscontribute: 0,
  isfilter: 0,
  ispublic: 0,
  status: 'normal'
})

const isDictType = computed(() => ['select', 'selects', 'radio', 'checkbox'].includes(form.type))
const isNumberType = computed(() => form.type === 'number')

async function loadMeta() {
  if (types.value.length > 0) return
  try {
    const res = await cmsApi.fieldRules()
    types.value = res.types || []
    rules.value = res.rules || []
  } catch {
    types.value = []
  }
}

watch(
  () => props.modelValue,
  async (open) => {
    const seq = ++loadSeq
    if (!open) return
    error.value = ''
    await loadMeta()
    if (seq !== loadSeq) return
    Object.assign(form, {
      name: '', type: 'string', title: '', content: '{}', filterlist: '{}', defaultvalue: '', rule: '', msg: '', ok: '',
      tip: '', decimals: 0, length: 0, minimum: 0, maximum: 0, extend: '', setting: '{}', favisible: '{}', weigh: 0,
      isorder: 0, iscontribute: 0, isfilter: 0, ispublic: 0, status: 'normal'
    })
    if (props.fieldId !== null) {
      try {
        const { row } = await cmsApi.getField(props.fieldId)
        if (seq !== loadSeq) return
        Object.assign(form, {
          name: row.name || '', type: row.type || 'string', title: row.title || '',
          content: row.content || '{}', filterlist: row.filterlist || '{}', defaultvalue: row.defaultvalue || '',
          rule: row.rule || '', msg: row.msg || '', ok: row.ok || '', tip: row.tip || '',
          decimals: Number(row.decimals || 0), length: Number(row.length || 0), minimum: Number(row.minimum || 0),
          maximum: Number(row.maximum || 0), extend: row.extend || '', setting: row.setting || '{}',
          favisible: row.favisible || '{}', weigh: Number(row.weigh || 0), isorder: Number(row.isorder || 0),
          iscontribute: Number(row.iscontribute || 0), isfilter: Number(row.isfilter || 0),
          ispublic: Number(row.ispublic || 0), status: row.status || 'normal'
        })
      } catch {
        if (seq === loadSeq) error.value = '加载字段失败'
      }
    }
  }
)

async function submit() {
  error.value = ''
  if (!/^[a-z][a-z0-9_]{0,29}$/.test(form.name)) {
    error.value = '字段名只支持小写字母、数字、下划线，且字母开头（不含保留字）'
    return
  }
  if (!form.title.trim()) {
    error.value = '请填写字段标题'
    return
  }
  for (const k of ['content', 'filterlist', 'setting', 'favisible'] as const) {
    const v = String(form[k] || '').trim()
    if (v) {
      try {
        JSON.parse(v)
      } catch {
        error.value = `${k} 必须是合法 JSON`
        return
      }
    } else {
      form[k] = '{}'
    }
  }
  loading.value = true
  try {
    const row: FieldPayload = { ...form }
    if (isEdit.value && props.fieldId !== null) await cmsApi.editField(props.fieldId, row)
    else await cmsApi.addField({ ...row, source: props.source, source_id: props.sourceId })
    toast.success('保存成功')
    emit('update:modelValue', false)
    emit('saved')
  } catch (e) {
    error.value = (e as { message?: string }).message || '保存失败'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <FaDialog :model-value="modelValue" :title="isEdit ? '编辑字段' : '添加字段'" :width="760" @update:model-value="emit('update:modelValue', $event)">
    <form class="form-horizontal" @submit.prevent="submit">
      <div class="row">
        <div class="col-sm-6">
          <div class="form-group">
            <label class="control-label col-sm-4"><span class="text-danger">*</span> 字段名</label>
            <div class="col-sm-8">
              <input v-model="form.name" type="text" class="form-control" maxlength="30" :disabled="isEdit" placeholder="英文小写，如 hits">
              <div v-if="isEdit" class="help-block">字段名修改会触发物理列改名。</div>
            </div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4"><span class="text-danger">*</span> 标题</label>
            <div class="col-sm-8"><input v-model="form.title" type="text" class="form-control" maxlength="30" placeholder="如：点击量"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4">类型</label>
            <div class="col-sm-8">
              <select v-model="form.type" class="form-control">
                <option v-for="t in types" :key="t.type" :value="t.type">{{ t.title }}（{{ t.type }}）</option>
              </select>
            </div>
          </div>
          <div v-if="!isNumberType" class="form-group">
            <label class="control-label col-sm-4">长度</label>
            <div class="col-sm-8">
              <input v-model.number="form.length" type="number" class="form-control" min="0" max="4000" placeholder="0 使用默认长度">
              <div class="help-block">文本类字段最大长度；图片/文件类默认 1500。</div>
            </div>
          </div>
          <div v-if="isNumberType" class="form-group">
            <label class="control-label col-sm-4">小数位</label>
            <div class="col-sm-8">
              <input v-model.number="form.decimals" type="number" class="form-control" min="0" max="6">
              <div class="help-block">0 表示整数，大于 0 使用 numeric(18,小数位)。</div>
            </div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4">默认值</label>
            <div class="col-sm-8"><input v-model="form.defaultvalue" type="text" class="form-control" maxlength="100"></div>
          </div>
        </div>
        <div class="col-sm-6">
          <div class="form-group">
            <label class="control-label col-sm-4">校验规则</label>
            <div class="col-sm-8">
              <select v-model="form.rule" class="form-control">
                <option value="">无</option>
                <option v-for="r in rules" :key="r.name" :value="r.name">{{ r.title }}（{{ r.name }}）</option>
              </select>
            </div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4">错误消息</label>
            <div class="col-sm-8"><input v-model="form.msg" type="text" class="form-control" maxlength="100"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4">提示信息</label>
            <div class="col-sm-8"><input v-model="form.tip" type="text" class="form-control" maxlength="100"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4">权重</label>
            <div class="col-sm-8"><input v-model.number="form.weigh" type="number" class="form-control"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4">状态</label>
            <div class="col-sm-8">
              <select v-model="form.status" class="form-control">
                <option value="normal">正常</option>
                <option value="hidden">隐藏</option>
              </select>
            </div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4">开关</label>
            <div class="col-sm-8">
              <label class="checkbox-inline"><input v-model="form.isfilter" type="checkbox" :true-value="1" :false-value="0"> 可筛选</label>
              <label class="checkbox-inline"><input v-model="form.isorder" type="checkbox" :true-value="1" :false-value="0"> 可排序</label>
              <label class="checkbox-inline"><input v-model="form.iscontribute" type="checkbox" :true-value="1" :false-value="0"> 可投稿</label>
              <label class="checkbox-inline"><input v-model="form.ispublic" type="checkbox" :true-value="1" :false-value="0"> 前台公开</label>
            </div>
          </div>
          <div v-if="isDictType" class="form-group">
            <label class="control-label col-sm-4">字典（JSON）</label>
            <div class="col-sm-8">
              <textarea v-model="form.content" class="form-control" rows="3" placeholder='{"a":"选项A","b":"选项B"}'></textarea>
              <div class="help-block">对象形式 {"值":"名称"} 或数组 ["A","B"]。</div>
            </div>
          </div>
        </div>
      </div>
      <div v-if="error" class="alert alert-danger">{{ error }}</div>
    </form>
    <template #footer>
      <button type="button" class="btn btn-primary btn-embossed" :disabled="loading" @click="submit">
        {{ loading ? '保存中...' : '确定' }}
      </button>
      <button type="button" class="btn btn-default btn-embossed" :disabled="loading" @click="emit('update:modelValue', false)">取消</button>
    </template>
  </FaDialog>
</template>
