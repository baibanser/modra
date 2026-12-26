<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import FaDialog from '@/components/FaDialog/index.vue'
import cmsApi from '@/api/cms'
import { toast } from '@/utils/toast'

const props = defineProps<{ modelValue: boolean; modelId: number | null }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void; (e: 'saved'): void }>()

const isEdit = computed(() => props.modelId !== null)
const loading = ref(false)
const error = ref('')
let loadSeq = 0
const form = reactive({
  name: '',
  table: '',
  channeltpl: '',
  listtpl: '',
  showtpl: ''
})

watch(
  () => props.modelValue,
  async (open) => {
    const seq = ++loadSeq
    if (!open) return
    error.value = ''
    form.name = ''
    form.table = ''
    form.channeltpl = ''
    form.listtpl = ''
    form.showtpl = ''
    if (props.modelId !== null) {
      try {
        const { row } = await cmsApi.getModel(props.modelId)
        if (seq !== loadSeq) return
        form.name = row.name || ''
        form.table = row.table || ''
        form.channeltpl = row.channeltpl || ''
        form.listtpl = row.listtpl || ''
        form.showtpl = row.showtpl || ''
      } catch {
        if (seq === loadSeq) error.value = '加载模型信息失败'
      }
    }
  }
)

async function submit() {
  error.value = ''
  if (!form.name.trim()) {
    error.value = '请填写模型名称'
    return
  }
  if (!isEdit.value && !form.table.trim()) {
    error.value = '请填写表名'
    return
  }
  if (!isEdit.value && !/^[a-z][a-z0-9_]{0,20}$/.test(form.table.trim())) {
    error.value = '表名只支持小写字母、数字、下划线（字母开头，不超过 20 字符）'
    return
  }
  loading.value = true
  try {
    const row = {
      name: form.name.trim(),
      table: form.table.trim(),
      channeltpl: form.channeltpl.trim(),
      listtpl: form.listtpl.trim(),
      showtpl: form.showtpl.trim()
    }
    if (isEdit.value && props.modelId !== null) await cmsApi.editModel(props.modelId, row)
    else await cmsApi.addModel(row)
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
  <FaDialog :model-value="modelValue" :title="isEdit ? '编辑模型' : '添加模型'" :width="600" @update:model-value="emit('update:modelValue', $event)">
    <form class="form-horizontal" @submit.prevent="submit">
      <div class="form-group">
        <label class="control-label col-sm-2"><span class="text-danger">*</span> 模型名称</label>
        <div class="col-sm-8"><input v-model="form.name" type="text" class="form-control" maxlength="30" placeholder="如：新闻"></div>
      </div>
      <div class="form-group">
        <label class="control-label col-sm-2"><span class="text-danger">*</span> 表名</label>
        <div class="col-sm-8">
          <input v-model="form.table" type="text" class="form-control" maxlength="20" :disabled="isEdit" placeholder="如：news">
          <div class="help-block">物理表名固定为 cms_m_&lt;表名&gt;，创建后不可修改。</div>
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-sm-2">栏目页模板</label>
        <div class="col-sm-8"><input v-model="form.channeltpl" type="text" class="form-control" placeholder="channel.html"></div>
      </div>
      <div class="form-group">
        <label class="control-label col-sm-2">列表页模板</label>
        <div class="col-sm-8"><input v-model="form.listtpl" type="text" class="form-control" placeholder="list.html"></div>
      </div>
      <div class="form-group">
        <label class="control-label col-sm-2">详情页模板</label>
        <div class="col-sm-8"><input v-model="form.showtpl" type="text" class="form-control" placeholder="show.html"></div>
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
