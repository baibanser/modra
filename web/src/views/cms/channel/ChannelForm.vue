<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import FaDialog from '@/components/FaDialog/index.vue'
import FaTreeSelect from '@/components/FaTreeSelect/index.vue'
import FaUpload from '@/components/FaUpload/index.vue'
import cmsApi, { type ChannelPayload, type CmsChannel, type CmsModel } from '@/api/cms'
import { toast } from '@/utils/toast'

const props = defineProps<{ modelValue: boolean; channelId: number | null; parentId?: number }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void; (e: 'saved'): void }>()

const isEdit = computed(() => props.channelId !== null)
const loading = ref(false)
const error = ref('')
let loadSeq = 0
const models = ref<CmsModel[]>([])
const treeOptions = ref<{ value: number; label: string; level: number }[]>([])
const pageOptions = ref<{ id: number; title: string }[]>([])

const form = reactive<ChannelPayload>({
  type: 'list',
  model_id: 0,
  parent_id: 0,
  name: '',
  image: '',
  flag: '',
  seotitle: '',
  keywords: '',
  description: '',
  diyname: '',
  outlink: '',
  linktype: '',
  linkid: 0,
  weigh: 0,
  channeltpl: '',
  listtpl: '',
  showtpl: '',
  pagesize: 10,
  iscontribute: 0,
  isnav: 1,
  isnewtab: 0,
  status: 'normal'
})

function flatten(nodes: CmsChannel[], level = 0, out: { value: number; label: string; level: number }[] = []) {
  for (const n of nodes || []) {
    out.push({ value: n.id, label: n.name, level })
    flatten(n.children || [], level + 1, out)
  }
  return out
}
function descendantIds(nodes: CmsChannel[], id: number): number[] {
  let target: CmsChannel | null = null
  const find = (list: CmsChannel[]) => {
    for (const n of list || []) {
      if (n.id === id) target = n
      find(n.children || [])
    }
  }
  find(nodes)
  const out: number[] = []
  if (target) {
    const walk = (list: CmsChannel[]) => {
      for (const n of list || []) {
        out.push(n.id)
        walk(n.children || [])
      }
    }
    walk((target as CmsChannel).children || [])
  }
  return out
}

async function loadOptions() {
  try {
    const [mres, cres, pres] = await Promise.all([cmsApi.listModels(), cmsApi.listChannels(), cmsApi.pageSelect()])
    models.value = mres.rows || []
    pageOptions.value = (pres.list || []).map((p) => ({ id: p.id, title: p.title || p.name || `#${p.id}` }))
    const all = flatten(cres.rows || [])
    if (props.channelId !== null) {
      const bad = new Set<number>([props.channelId, ...descendantIds(cres.rows || [], props.channelId)])
      treeOptions.value = all.filter((o) => !bad.has(o.value))
    } else {
      treeOptions.value = all
    }
  } catch {
    treeOptions.value = []
  }
}

watch(
  () => props.modelValue,
  async (open) => {
    const seq = ++loadSeq
    if (!open) return
    error.value = ''
    Object.assign(form, {
      type: 'list', model_id: 0, parent_id: Number(props.parentId || 0), name: '', image: '', flag: '', seotitle: '', keywords: '',
      description: '', diyname: '', outlink: '', linktype: '', linkid: 0, weigh: 0, channeltpl: '', listtpl: '',
      showtpl: '', pagesize: 10, iscontribute: 0, isnav: 1, isnewtab: 0, status: 'normal'
    })
    await loadOptions()
    if (seq !== loadSeq) return
    if (props.channelId !== null) {
      try {
        const { row } = await cmsApi.getChannel(props.channelId)
        if (seq !== loadSeq) return
        Object.assign(form, {
          type: row.type || 'list', model_id: Number(row.model_id || 0), parent_id: Number(row.parent_id || 0),
          name: row.name || '', image: row.image || '', flag: row.flag || '', seotitle: row.seotitle || '',
          keywords: row.keywords || '', description: row.description || '', diyname: row.diyname || '',
          outlink: row.outlink || '', linktype: row.linktype || '', linkid: Number(row.linkid || 0),
          weigh: Number(row.weigh || 0), channeltpl: row.channeltpl || '', listtpl: row.listtpl || '',
          showtpl: row.showtpl || '', pagesize: Number(row.pagesize || 0), iscontribute: Number(row.iscontribute || 0),
          isnav: Number(row.isnav ?? 1), isnewtab: Number(row.isnewtab || 0), status: row.status || 'normal'
        })
      } catch {
        if (seq === loadSeq) error.value = '加载栏目失败'
      }
    }
  }
)

const needModel = computed(() => form.type === 'list' || form.type === 'channel')

async function submit() {
  error.value = ''
  if (!form.name.trim()) {
    error.value = '请填写栏目名称'
    return
  }
  if (needModel.value && !form.model_id) {
    error.value = '列表/频道类型必须选择模型'
    return
  }
  if (form.type === 'link' && !form.outlink.trim()) {
    error.value = '外链类型必须填写链接地址'
    return
  }
  loading.value = true
  try {
    const payload: ChannelPayload = {
      ...form,
      name: form.name.trim(),
      model_id: needModel.value ? Number(form.model_id) : 0,
      parent_id: Number(form.parent_id) || 0,
      weigh: Number(form.weigh) || 0,
      pagesize: Number(form.pagesize) || 0
    }
    if (isEdit.value && props.channelId !== null) await cmsApi.editChannel(props.channelId, payload)
    else await cmsApi.addChannel(payload)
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
  <FaDialog :model-value="modelValue" :title="isEdit ? '编辑栏目' : '添加栏目'" :width="900" @update:model-value="emit('update:modelValue', $event)">
    <form class="form-horizontal" @submit.prevent="submit">
      <div class="row">
        <div class="col-sm-6">
          <div class="form-group">
            <label class="control-label col-sm-4">上级栏目</label>
            <div class="col-sm-8">
              <FaTreeSelect v-model="form.parent_id" :options="treeOptions" allow-zero placeholder="无（顶级栏目）" />
            </div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4"><span class="text-danger">*</span> 类型</label>
            <div class="col-sm-8">
              <select v-model="form.type" class="form-control">
                <option value="list">列表 (list)</option>
                <option value="channel">频道 (channel)</option>
                <option value="page">单页 (page)</option>
                <option value="link">外链 (link)</option>
              </select>
            </div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4"><span v-if="needModel" class="text-danger">*</span> 绑定模型</label>
            <div class="col-sm-8">
              <select v-model.number="form.model_id" class="form-control" :disabled="!needModel">
                <option :value="0">请选择模型</option>
                <option v-for="m in models" :key="m.id" :value="m.id">{{ m.name }}（{{ m.table }}）</option>
              </select>
            </div>
          </div>
          <div v-if="form.type === 'page'" class="form-group">
            <label class="control-label col-sm-4">绑定单页</label>
            <div class="col-sm-8">
              <select v-model.number="form.linkid" class="form-control">
                <option :value="0">请选择单页</option>
                <option v-for="p in pageOptions" :key="p.id" :value="p.id">{{ p.title }}</option>
              </select>
              <div class="help-block">单页栏目前台展示此单页内容；未绑定则显示占位提示。</div>
            </div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4"><span class="text-danger">*</span> 名称</label>
            <div class="col-sm-8"><input v-model="form.name" type="text" class="form-control" maxlength="30"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4">自定义名称</label>
            <div class="col-sm-8">
              <input v-model="form.diyname" type="text" class="form-control" maxlength="100" placeholder="唯一，留空不启用">
            </div>
          </div>
          <div v-if="form.type === 'link'" class="form-group">
            <label class="control-label col-sm-4"><span class="text-danger">*</span> 链接地址</label>
            <div class="col-sm-8"><input v-model="form.outlink" type="text" class="form-control" maxlength="255" placeholder="https://"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4">图片</label>
            <div class="col-sm-8"><FaUpload v-model="form.image" accept="image/*" /></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4">SEO标题</label>
            <div class="col-sm-8"><input v-model="form.seotitle" type="text" class="form-control" maxlength="255"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4">关键字</label>
            <div class="col-sm-8"><input v-model="form.keywords" type="text" class="form-control" maxlength="255"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4">描述</label>
            <div class="col-sm-8"><textarea v-model="form.description" class="form-control" rows="2" maxlength="255" /></div>
          </div>
        </div>
        <div class="col-sm-6">
          <div class="form-group">
            <label class="control-label col-sm-4">权重</label>
            <div class="col-sm-8"><input v-model.number="form.weigh" type="number" class="form-control"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4">分页大小</label>
            <div class="col-sm-8"><input v-model.number="form.pagesize" type="number" class="form-control" min="0"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4">栏目页模板</label>
            <div class="col-sm-8"><input v-model="form.channeltpl" type="text" class="form-control" maxlength="100"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4">列表页模板</label>
            <div class="col-sm-8"><input v-model="form.listtpl" type="text" class="form-control" maxlength="100"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4">详情页模板</label>
            <div class="col-sm-8"><input v-model="form.showtpl" type="text" class="form-control" maxlength="100"></div>
          </div>
          <div class="form-group">
            <label class="control-label col-sm-4">开关</label>
            <div class="col-sm-8">
              <label class="checkbox-inline"><input v-model="form.isnav" type="checkbox" :true-value="1" :false-value="0"> 导航显示</label>
              <label class="checkbox-inline"><input v-model="form.iscontribute" type="checkbox" :true-value="1" :false-value="0"> 允许投稿</label>
              <label class="checkbox-inline"><input v-model="form.isnewtab" type="checkbox" :true-value="1" :false-value="0"> 新窗口打开</label>
            </div>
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
