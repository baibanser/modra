<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import FaDialog from '@/components/FaDialog/index.vue'
import FaUpload from '@/components/FaUpload/index.vue'
import FaEditor from '@/components/FaEditor/index.vue'
import cmsApi, { type PagePayload } from '@/api/cms'
import { toast } from '@/utils/toast'

const props = defineProps<{ modelValue: boolean; pageId: number | null }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void; (e: 'saved'): void }>()

const isEdit = computed(() => props.pageId !== null)
const loading = ref(false)
const error = ref('')
const form = reactive<PagePayload>({
  category_id: 0,
  type: '',
  title: '',
  seotitle: '',
  keywords: '',
  description: '',
  flag: '',
  image: '',
  content: '',
  icon: '',
  diyname: '',
  showtpl: '',
  weigh: 0,
  status: 'normal'
})

watch(
  () => props.modelValue,
  async (open) => {
    if (!open) return
    error.value = ''
    Object.assign(form, {
      category_id: 0, type: '', title: '', seotitle: '', keywords: '', description: '', flag: '', image: '',
      content: '', icon: '', diyname: '', showtpl: '', weigh: 0, status: 'normal'
    })
    if (props.pageId !== null) {
      try {
        const { row } = await cmsApi.getPage(props.pageId)
        Object.assign(form, {
          category_id: Number(row.category_id || 0), type: row.type || '', title: row.title || '',
          seotitle: row.seotitle || '', keywords: row.keywords || '', description: row.description || '',
          flag: row.flag || '', image: row.image || '', content: row.content || '', icon: row.icon || '',
          diyname: row.diyname || '', showtpl: row.showtpl || '', weigh: Number(row.weigh || 0),
          status: row.status || 'normal'
        })
      } catch (e) {
        error.value = (e as { message?: string }).message || '加载单页失败'
      }
    }
  }
)

async function submit() {
  error.value = ''
  if (!form.title.trim()) {
    error.value = '请填写单页标题'
    return
  }
  if (form.title.trim().length > 50) {
    error.value = '单页标题不能超过 50 字'
    return
  }
  loading.value = true
  try {
    const payload: PagePayload = {
      ...form,
      title: form.title.trim(),
      diyname: form.diyname.trim(),
      weigh: Number(form.weigh) || 0
    }
    if (isEdit.value && props.pageId !== null) await cmsApi.editPage(props.pageId, payload)
    else await cmsApi.addPage(payload)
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
  <FaDialog :model-value="modelValue" :title="isEdit ? '编辑单页' : '添加单页'" :width="960" @update:model-value="emit('update:modelValue', $event)">
    <form class="form-horizontal" @submit.prevent="submit">
      <div class="row">
        <div class="col-sm-6">
          <div class="form-group">
            <label class="control-label col-sm-3"><span class="text-danger">*</span> 标题</label>
            <div class="col-sm-9"><input v-model="form.title" type="text" class="form-control" maxlength="50"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">自定义名称</label>
            <div class="col-sm-9">
              <input v-model="form.diyname" type="text" class="form-control" maxlength="100" placeholder="唯一，用于前台 /page/{名称}.html">
            </div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">类型</label>
            <div class="col-sm-9">
              <input v-model="form.type" type="text" class="form-control" maxlength="50" placeholder="如 about / help">
            </div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">标志</label>
            <div class="col-sm-9"><input v-model="form.flag" type="text" class="form-control" maxlength="100"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">图片</label>
            <div class="col-sm-9"><FaUpload v-model="form.image" accept="image/*" /></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">SEO标题</label>
            <div class="col-sm-9"><input v-model="form.seotitle" type="text" class="form-control" maxlength="255"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">关键字</label>
            <div class="col-sm-9"><input v-model="form.keywords" type="text" class="form-control" maxlength="255"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">描述</label>
            <div class="col-sm-9"><textarea v-model="form.description" class="form-control" rows="2" maxlength="255" /></div>
          </div>
        </div>
        <div class="col-sm-6">
          <div class="form-group">
            <label class="control-label col-sm-3">权重</label>
            <div class="col-sm-9"><input v-model.number="form.weigh" type="number" class="form-control"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">模板（展示名）</label>
            <div class="col-sm-9">
              <input v-model="form.showtpl" type="text" class="form-control" maxlength="50" placeholder="仅保存展示名，不按模板文件路径解析">
            </div>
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
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-sm-2">正文</label>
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
