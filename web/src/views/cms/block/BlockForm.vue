<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import FaDialog from '@/components/FaDialog/index.vue'
import FaUpload from '@/components/FaUpload/index.vue'
import FaEditor from '@/components/FaEditor/index.vue'
import cmsApi, { type BlockPayload } from '@/api/cms'
import { toast } from '@/utils/toast'

const props = defineProps<{ modelValue: boolean; blockId: number | null }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void; (e: 'saved'): void }>()

const isEdit = computed(() => props.blockId !== null)
const loading = ref(false)
const error = ref('')
const form = reactive<BlockPayload>({
  type: '',
  name: '',
  title: '',
  image: '',
  url: '',
  content: '',
  weigh: 0,
  begintime: '',
  endtime: '',
  status: 'normal'
})

function toLocalInput(v: string) {
  if (!v) return ''
  const m = v.match(/^(\d{4}-\d{2}-\d{2})[ T](\d{2}:\d{2})/)
  return m ? `${m[1]}T${m[2]}` : v
}

watch(
  () => props.modelValue,
  async (open) => {
    if (!open) return
    error.value = ''
    Object.assign(form, { type: '', name: '', title: '', image: '', url: '', content: '', weigh: 0, begintime: '', endtime: '', status: 'normal' })
    if (props.blockId !== null) {
      try {
        const { row } = await cmsApi.getBlock(props.blockId)
        Object.assign(form, {
          type: row.type || '', name: row.name || '', title: row.title || '', image: row.image || '', url: row.url || '',
          content: row.content || '', weigh: Number(row.weigh || 0), begintime: toLocalInput(row.begintime || ''),
          endtime: toLocalInput(row.endtime || ''), status: row.status || 'normal'
        })
      } catch (e) {
        error.value = (e as { message?: string }).message || '加载区块失败'
      }
    }
  }
)

async function submit() {
  error.value = ''
  if (!form.name.trim()) {
    error.value = '请填写区块标识'
    return
  }
  loading.value = true
  try {
    const payload: BlockPayload = {
      ...form,
      type: form.type.trim(),
      name: form.name.trim(),
      title: form.title.trim(),
      weigh: Number(form.weigh) || 0
    }
    if (isEdit.value && props.blockId !== null) await cmsApi.editBlock(props.blockId, payload)
    else await cmsApi.addBlock(payload)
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
  <FaDialog :model-value="modelValue" :title="isEdit ? '编辑区块' : '添加区块'" :width="900" @update:model-value="emit('update:modelValue', $event)">
    <form class="form-horizontal" @submit.prevent="submit">
      <div class="row">
        <div class="col-sm-6">
          <div class="form-group">
            <label class="control-label col-sm-3">类型</label>
            <div class="col-sm-9"><input v-model="form.type" type="text" class="form-control" maxlength="30" placeholder="如 home_banner / notice"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3"><span class="text-danger">*</span> 区块标识</label>
            <div class="col-sm-9">
              <input v-model="form.name" type="text" class="form-control" maxlength="50" placeholder="唯一，用于前台区块位，如 home_notice">
            </div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">标题</label>
            <div class="col-sm-9"><input v-model="form.title" type="text" class="form-control" maxlength="100" placeholder="留空使用区块标识"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">图片</label>
            <div class="col-sm-9"><FaUpload v-model="form.image" accept="image/*" /></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">链接</label>
            <div class="col-sm-9"><input v-model="form.url" type="text" class="form-control" maxlength="255" placeholder="https://"></div>
          </div>
        </div>
        <div class="col-sm-6">
          <div class="form-group">
            <label class="control-label col-sm-3">权重</label>
            <div class="col-sm-9"><input v-model.number="form.weigh" type="number" class="form-control"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">开始时间</label>
            <div class="col-sm-9"><input v-model="form.begintime" type="datetime-local" class="form-control"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">结束时间</label>
            <div class="col-sm-9"><input v-model="form.endtime" type="datetime-local" class="form-control"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">状态</label>
            <div class="col-sm-9">
              <select v-model="form.status" class="form-control">
                <option value="normal">正常</option>
                <option value="hidden">隐藏</option>
              </select>
            </div>
          </div>
          <div class="help-block col-sm-9 col-sm-offset-3" style="margin-top: 0">
            区块时间窗内且状态正常时前台可见；前台输出会按 HTML 白名单清洗，不解析模板标签、不执行脚本。
          </div>
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-sm-2">内容</label>
        <div class="col-sm-10"><FaEditor v-model="form.content" /></div>
      </div>
      <div v-if="error" class="alert alert-danger">{{ error }}</div>
    </form>
    <template #footer>
      <button type="button" class="btn btn-primary btn-embossed" :disabled="loading" @click="submit">{{ loading ? '保存中...' : '确定' }}</button>
      <button type="button" class="btn btn-default btn-embossed" :disabled="loading" @click="emit('update:modelValue', false)">取消</button>
    </template>
  </FaDialog>
</template>
