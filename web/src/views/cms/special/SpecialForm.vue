<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import FaDialog from '@/components/FaDialog/index.vue'
import FaUpload from '@/components/FaUpload/index.vue'
import FaSelectPage from '@/components/FaSelectPage/index.vue'
import cmsApi, { type SpecialPayload } from '@/api/cms'
import { toast } from '@/utils/toast'

const props = defineProps<{ modelValue: boolean; specialId: number | null }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void; (e: 'saved'): void }>()

const isEdit = computed(() => props.specialId !== null)
const loading = ref(false)
const error = ref('')
const form = reactive<SpecialPayload>({
  title: '',
  tag_ids: '',
  flag: '',
  label: '',
  image: '',
  banner: '',
  diyname: '',
  seotitle: '',
  keywords: '',
  description: '',
  intro: '',
  template: '',
  status: 'normal'
})

watch(
  () => props.modelValue,
  async (open) => {
    if (!open) return
    error.value = ''
    Object.assign(form, {
      title: '', tag_ids: '', flag: '', label: '', image: '', banner: '', diyname: '', seotitle: '', keywords: '',
      description: '', intro: '', template: '', status: 'normal'
    })
    if (props.specialId !== null) {
      try {
        const { row } = await cmsApi.getSpecial(props.specialId)
        Object.assign(form, {
          title: row.title || '', tag_ids: row.tag_ids || '', flag: row.flag || '', label: row.label || '',
          image: row.image || '', banner: row.banner || '', diyname: row.diyname || '', seotitle: row.seotitle || '',
          keywords: row.keywords || '', description: row.description || '', intro: row.intro || '',
          template: row.template || '', status: row.status || 'normal'
        })
      } catch (e) {
        error.value = (e as { message?: string }).message || '加载专题失败'
      }
    }
  }
)

async function submit() {
  error.value = ''
  if (!form.title.trim()) {
    error.value = '请填写专题标题'
    return
  }
  if (form.title.trim().length > 100) {
    error.value = '专题标题不能超过 100 字'
    return
  }
  loading.value = true
  try {
    const payload: SpecialPayload = { ...form, title: form.title.trim(), diyname: form.diyname.trim() }
    if (isEdit.value && props.specialId !== null) await cmsApi.editSpecial(props.specialId, payload)
    else await cmsApi.addSpecial(payload)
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
  <FaDialog :model-value="modelValue" :title="isEdit ? '编辑专题' : '添加专题'" :width="940" @update:model-value="emit('update:modelValue', $event)">
    <form class="form-horizontal" @submit.prevent="submit">
      <div class="row">
        <div class="col-sm-6">
          <div class="form-group">
            <label class="control-label col-sm-3"><span class="text-danger">*</span> 标题</label>
            <div class="col-sm-9"><input v-model="form.title" type="text" class="form-control" maxlength="100"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">自定义名称</label>
            <div class="col-sm-9"><input v-model="form.diyname" type="text" class="form-control" maxlength="100" placeholder="用于前台 /special/{名称}.html"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">标签</label>
            <div class="col-sm-9">
              <FaSelectPage v-model="form.tag_ids" url="/cms/tag/selectpage" field="name" multiple placeholder="选择关联标签" />
            </div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">标签文字</label>
            <div class="col-sm-9"><input v-model="form.label" type="text" class="form-control" maxlength="50"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">标志</label>
            <div class="col-sm-9"><input v-model="form.flag" type="text" class="form-control" maxlength="100"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">封面图</label>
            <div class="col-sm-9"><FaUpload v-model="form.image" accept="image/*" /></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">横幅图</label>
            <div class="col-sm-9"><FaUpload v-model="form.banner" accept="image/*" /></div>
          </div>
        </div>
        <div class="col-sm-6">
          <div class="form-group">
            <label class="control-label col-sm-3">SEO标题</label>
            <div class="col-sm-9"><input v-model="form.seotitle" type="text" class="form-control" maxlength="255"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">关键字</label>
            <div class="col-sm-9"><input v-model="form.keywords" type="text" class="form-control" maxlength="100"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">描述</label>
            <div class="col-sm-9"><textarea v-model="form.description" class="form-control" rows="2" maxlength="255" /></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">专题介绍</label>
            <div class="col-sm-9"><textarea v-model="form.intro" class="form-control" rows="3" maxlength="255" /></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-3">模板（展示名）</label>
            <div class="col-sm-9"><input v-model="form.template" type="text" class="form-control" maxlength="100" placeholder="仅保存展示名"></div>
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
      <div v-if="error" class="alert alert-danger">{{ error }}</div>
    </form>
    <template #footer>
      <button type="button" class="btn btn-primary btn-embossed" :disabled="loading" @click="submit">{{ loading ? '保存中...' : '确定' }}</button>
      <button type="button" class="btn btn-default btn-embossed" :disabled="loading" @click="emit('update:modelValue', false)">取消</button>
    </template>
  </FaDialog>
</template>
