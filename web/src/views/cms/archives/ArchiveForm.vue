<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import FaDialog from '@/components/FaDialog/index.vue'
import FaUpload from '@/components/FaUpload/index.vue'
import FaEditor from '@/components/FaEditor/index.vue'
import FaTagInput from '@/components/FaTagInput.vue'
import FaDynamicField from '@/components/FaDynamicField.vue'
import ChannelSelect from '@/components/ChannelSelect.vue'
import cmsApi, { type ArchivePayload, type CmsField } from '@/api/cms'
import { toast } from '@/utils/toast'

const props = defineProps<{ modelValue: boolean; archiveId: number | null; defaultChannelId?: number }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void; (e: 'saved'): void }>()

const isEdit = computed(() => props.archiveId !== null)
const loading = ref(false)
const error = ref('')
const fields = ref<CmsField[]>([])
const fieldValues = reactive<Record<string, unknown>>({})
const modelName = ref('')
let loadSeq = 0

const flagOptions = [
  { value: 'index', label: '首页' },
  { value: 'recommend', label: '推荐' },
  { value: 'hot', label: '热门' },
  { value: 'top', label: '置顶' }
]

const form = reactive({
  channel_id: 0,
  title: '',
  flags: [] as string[],
  image: '',
  images: '',
  tags: '',
  seotitle: '',
  keywords: '',
  description: '',
  weigh: 0,
  diyname: '',
  outlink: '',
  status: 'normal',
  publishtime: '',
  iscomment: 1,
  isguest: 1,
  content: ''
})

const imagesUpload = computed({
  get: () => form.images,
  set: (v: string | string[]) => {
    form.images = Array.isArray(v) ? v.join(',') : v
  }
})

function toLocalInput(v: string) {
  if (!v) return ''
  const m = v.match(/^(\d{4}-\d{2}-\d{2})[ T](\d{2}:\d{2})/)
  return m ? `${m[1]}T${m[2]}` : v
}

async function loadFields(channelId: number, keepValues: boolean, seq = loadSeq) {
  fields.value = []
  if (channelId <= 0) return
  try {
    const res = await cmsApi.channelModelInfo(channelId)
    if (seq !== loadSeq) return
    fields.value = res.fields || []
    modelName.value = res.model?.name || ''
    if (!keepValues) {
      for (const k of Object.keys(fieldValues)) delete fieldValues[k]
      for (const f of fields.value) fieldValues[f.name] = f.defaultvalue ?? ''
    }
  } catch {
    if (seq === loadSeq) fields.value = []
  }
}

async function onChannelChange(v: number | null) {
  if (typeof v === 'number') form.channel_id = v
  await loadFields(Number(form.channel_id) || 0, false)
}

watch(
  () => props.modelValue,
  async (open) => {
    const seq = ++loadSeq
    if (!open) return
    error.value = ''
    fields.value = []
    modelName.value = ''
    for (const k of Object.keys(fieldValues)) delete fieldValues[k]
    Object.assign(form, {
      channel_id: Number(props.defaultChannelId || 0), title: '', flags: [], image: '', images: '', tags: '',
      seotitle: '', keywords: '', description: '', weigh: 0, diyname: '', outlink: '', status: 'normal',
      publishtime: '', iscomment: 1, isguest: 1, content: ''
    })
    if (props.archiveId !== null) {
      loading.value = true
      try {
        const res = await cmsApi.getArchive(props.archiveId)
        if (seq !== loadSeq) return
        const row = res.row
        fields.value = res.fields || []
        form.channel_id = Number(row.channel_id || 0)
        form.title = row.title || ''
        form.flags = String(row.flag || '').split(',').filter(Boolean)
        form.image = row.image || ''
        form.images = row.images || ''
        form.tags = row.tags || ''
        form.seotitle = row.seotitle || ''
        form.keywords = row.keywords || ''
        form.description = row.description || ''
        form.weigh = Number(row.weigh || 0)
        form.diyname = row.diyname || ''
        form.outlink = row.outlink || ''
        form.status = row.status || 'normal'
        form.publishtime = toLocalInput(row.publishtime || '')
        form.iscomment = Number(row.iscomment ?? 1)
        form.isguest = Number(row.isguest ?? 1)
        form.content = row.content || ''
        for (const k of Object.keys(fieldValues)) delete fieldValues[k]
        for (const f of fields.value) fieldValues[f.name] = (row.fields || {})[f.name] ?? ''
        const info = await cmsApi.channelModelInfo(form.channel_id)
        if (seq === loadSeq) modelName.value = info.model?.name || ''
      } catch {
        if (seq === loadSeq) error.value = '加载内容失败'
      } finally {
        if (seq === loadSeq) loading.value = false
      }
    } else if (form.channel_id > 0) {
      await loadFields(form.channel_id, false, seq)
    }
  }
)

function toggleFlag(v: string, checked: boolean) {
  if (checked) {
    if (!form.flags.includes(v)) form.flags = [...form.flags, v]
  } else {
    form.flags = form.flags.filter((f) => f !== v)
  }
}

async function submit() {
  error.value = ''
  if (!form.channel_id) {
    error.value = '请选择栏目'
    return
  }
  if (!form.title.trim()) {
    error.value = '请填写标题'
    return
  }
  loading.value = true
  try {
    const payload: ArchivePayload = {
      channel_id: Number(form.channel_id),
      title: form.title.trim(),
      flag: form.flags.join(','),
      image: form.image,
      images: form.images,
      tags: form.tags,
      seotitle: form.seotitle.trim(),
      keywords: form.keywords.trim(),
      description: form.description.trim(),
      weigh: Number(form.weigh) || 0,
      diyname: form.diyname.trim(),
      outlink: form.outlink.trim(),
      status: form.status,
      publishtime: form.publishtime,
      iscomment: form.iscomment,
      isguest: form.isguest,
      content: form.content,
      fields: { ...fieldValues }
    }
    if (isEdit.value && props.archiveId !== null) await cmsApi.editArchive(props.archiveId, payload)
    else await cmsApi.addArchive(payload)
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
  <FaDialog :model-value="modelValue" :title="isEdit ? '编辑内容' : '添加内容'" :width="1080" @update:model-value="emit('update:modelValue', $event)">
    <div v-if="loading && fields.length === 0" class="text-muted"><i class="fa fa-spinner fa-spin" /> 加载中...</div>
    <form v-else class="form-horizontal" @submit.prevent="submit">
      <div class="row">
        <div class="col-sm-6">
          <div class="form-group">
            <label class="control-label col-sm-3"><span class="text-danger">*</span> 栏目</label>
            <div class="col-sm-9">
              <ChannelSelect v-model="form.channel_id" only-list placeholder="请选择栏目" @update:model-value="onChannelChange" />
              <div v-if="modelName" class="help-block">模型：{{ modelName }}</div>
            </div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3"><span class="text-danger">*</span> 标题</label>
            <div class="col-sm-9"><input v-model="form.title" type="text" class="form-control" maxlength="255"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">标志</label>
            <div class="col-sm-9">
              <label v-for="f in flagOptions" :key="f.value" class="checkbox-inline">
                <input type="checkbox" :checked="form.flags.includes(f.value)" @change="toggleFlag(f.value, ($event.target as HTMLInputElement).checked)">
                {{ f.label }}
              </label>
            </div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">缩略图</label>
            <div class="col-sm-9"><FaUpload v-model="form.image" accept="image/*" /></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">组图</label>
            <div class="col-sm-9"><FaUpload v-model="imagesUpload" accept="image/*" multiple /></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">标签</label>
            <div class="col-sm-9"><FaTagInput v-model="form.tags" /></div>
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
            <label class="control-label col-sm-3">状态</label>
            <div class="col-sm-9">
              <select v-model="form.status" class="form-control">
                <option value="normal">正常</option>
                <option value="hidden">隐藏</option>
                <option value="draft">草稿</option>
                <option value="pulloff">下架</option>
                <option value="prepare">待审</option>
                <option value="rejected">驳回</option>
              </select>
            </div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">发布时间</label>
            <div class="col-sm-9"><input v-model="form.publishtime" type="datetime-local" class="form-control"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">权重</label>
            <div class="col-sm-9"><input v-model.number="form.weigh" type="number" class="form-control"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">自定义URL</label>
            <div class="col-sm-9"><input v-model="form.diyname" type="text" class="form-control" maxlength="100"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">外部链接</label>
            <div class="col-sm-9"><input v-model="form.outlink" type="text" class="form-control" maxlength="255"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">开关</label>
            <div class="col-sm-9">
              <label class="checkbox-inline"><input v-model="form.iscomment" type="checkbox" :true-value="1" :false-value="0"> 允许评论</label>
              <label class="checkbox-inline"><input v-model="form.isguest" type="checkbox" :true-value="1" :false-value="0"> 访客可访问</label>
            </div>
          </div>

          <!-- 动态字段区：主表自定义字段 + 模型字段 -->
          <div v-if="fields.length" class="cms-dynamic-fields">
            <h5 style="margin-top: 0; border-bottom: 1px solid #eee; padding-bottom: 6px">自定义字段</h5>
            <FaDynamicField v-for="f in fields" :key="f.id" v-model="fieldValues[f.name]" :field="f" />
          </div>
        </div>
      </div>
      <div class="form-group">
        <label class="control-label col-sm-2 col-xs-12">正文</label>
        <div class="col-sm-10 col-xs-12">
          <FaEditor v-model="form.content" />
        </div>
      </div>
      <div v-if="error" class="alert alert-danger">{{ error }}</div>
    </form>
    <template #footer>
      <button type="button" class="btn btn-primary btn-embossed" :disabled="loading" @click="submit">{{ loading ? '保存中...' : '确定' }}</button>
      <button type="button" class="btn btn-default btn-embossed" :disabled="loading" @click="emit('update:modelValue', false)">取消</button>
    </template>
  </FaDialog>
</template>

<style scoped>
.cms-dynamic-fields {
  border-top: 1px solid #eee;
  margin-top: 10px;
  padding-top: 10px;
}
</style>
