<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import ConfigControl from './ConfigControl.vue'
import ConfigItemDialog from './ConfigItemDialog.vue'
import FaConfirm from '@/components/FaConfirm/index.vue'
import { generalApi, type ConfigGroup, type ConfigItem, type ConfigOption } from '@/api/general'
import { useAuthStore } from '@/stores/auth'
import { evaluateFavisible } from '@/utils/favisible'
import { toast } from '@/utils/toast'

const auth = useAuthStore()
const loading = ref(false)
const saving = ref(false)
const groups = ref<ConfigGroup[]>([])
const typeOptions = ref<ConfigOption[]>([])
const ruleOptions = ref<ConfigOption[]>([])
const activeTab = ref('')
const values = reactive<Record<string, string>>({})
const loadedValues = ref<Record<string, string>>({})

const dialogVisible = ref(false)
const editingId = ref<number | null>(null)
const confirmVisible = ref(false)
const confirmMessage = ref('')
const pendingId = ref(0)
const deleting = ref(false)

const canSave = computed(() => auth.hasAuth('general/config/index'))
const activeGroup = computed(() => groups.value.find((g) => g.name === activeTab.value) || groups.value[0])
const groupOptions = computed(() => groups.value.map((g) => ({ name: g.name, title: g.title })))

function visible(item: ConfigItem): boolean {
  return evaluateFavisible(item.visible, values)
}

async function load() {
  loading.value = true
  try {
    const res = await generalApi.configIndex()
    groups.value = res.group_list || []
    typeOptions.value = res.type_list || []
    ruleOptions.value = res.rule_list || []
    for (const k of Object.keys(values)) delete values[k]
    const origin: Record<string, string> = {}
    for (const g of groups.value) {
      for (const item of g.list) {
        values[item.name] = item.value || ''
        origin[item.name] = item.value || ''
      }
    }
    loadedValues.value = origin
    if (!groups.value.some((g) => g.name === activeTab.value)) {
      activeTab.value = groups.value[0]?.name || ''
    }
  } catch {
    groups.value = []
  } finally {
    loading.value = false
  }
}

function resetTab() {
  const g = activeGroup.value
  if (!g) return
  for (const item of g.list) {
    values[item.name] = loadedValues.value[item.name] ?? item.value ?? ''
  }
}

async function saveTab() {
  const g = activeGroup.value
  if (!g) return
  const row: Record<string, string> = {}
  for (const item of g.list) {
    if (item.name === 'cdnurl') continue
    row[item.name] = values[item.name] ?? item.value ?? ''
  }
  saving.value = true
  try {
    await generalApi.saveConfig(row)
    toast.success('保存成功')
    await auth.init(true)
    await load()
  } catch {
    /* handled */
  } finally {
    saving.value = false
  }
}

function openAdd() {
  editingId.value = null
  dialogVisible.value = true
}
function openEdit(item: ConfigItem) {
  editingId.value = item.id
  dialogVisible.value = true
}
function askDelete(item: ConfigItem) {
  pendingId.value = item.id
  confirmMessage.value = `确定要删除配置项「${item.title}（${item.name}）」吗？`
  confirmVisible.value = true
}
async function doDelete() {
  if (!pendingId.value) return
  deleting.value = true
  try {
    await generalApi.delConfigItems([pendingId.value])
    toast.success('删除成功')
    confirmVisible.value = false
    await load()
    await auth.init(true)
  } catch {
    /* handled */
  } finally {
    deleting.value = false
  }
}
async function onSaved() {
  await load()
  await auth.init(true)
}

onMounted(load)
</script>

<template>
  <div class="modra-page">
    <div class="panel panel-default panel-intro">
      <div class="panel-heading">
        <div class="panel-lead"><em>系统配置</em>可以在此增改系统的变量和分组,也可以自定义分组和变量</div>
        <ul class="nav nav-tabs modra-config-tabs">
          <li v-for="g in groups" :key="g.name" :class="{ active: activeGroup && activeGroup.name === g.name }">
            <a :href="`#tab-${g.name}`" @click.prevent="activeTab = g.name">{{ g.title }}</a>
          </li>
          <li v-if="auth.appDebug && auth.hasAuth('general/config/add')" title="新增配置项（仅开发环境）">
            <a href="#addcfg" title="新增配置项（仅开发环境）" aria-label="新增配置项" @click.prevent="openAdd"><i class="fa fa-plus" /></a>
          </li>
        </ul>
      </div>
      <div class="panel-body">
        <div v-if="loading && groups.length === 0" class="text-muted"><i class="fa fa-spinner fa-spin" /> 加载中...</div>
        <div class="tab-content">
          <div
            v-for="g in groups"
            v-show="activeGroup && activeGroup.name === g.name"
            :id="`tab-${g.name}`"
            :key="g.name"
            class="tab-pane fade"
            :class="{ active: activeGroup && activeGroup.name === g.name, in: activeGroup && activeGroup.name === g.name }"
          >
            <div class="widget-body no-padding">
              <form class="edit-form form-horizontal" autocomplete="off" @submit.prevent="saveTab">
                <table class="table table-striped modra-config-table">
                  <thead>
                    <tr>
                      <th width="15%">变量标题</th>
                      <th width="68%">变量值</th>
                      <th v-if="auth.appDebug" width="15%">变量名</th>
                      <th v-if="auth.appDebug" width="2%" />
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-if="g.list.length === 0"><td :colspan="auth.appDebug ? 4 : 2" class="text-center text-muted">该分组暂无配置项</td></tr>
                    <tr v-for="item in g.list" v-show="visible(item)" :key="item.id" :data-name="item.name">
                      <td :title="item.tip || undefined">{{ item.title }}</td>
                      <td>
                        <div class="row">
                          <div class="col-sm-8 col-xs-12">
                            <div v-if="item.name === 'cdnurl'" class="form-control modra-config-readonly">{{ values[item.name] || '（未配置）' }}</div>
                            <ConfigControl v-else :item="item" v-model="values[item.name]" />
                          </div>
                          <div class="col-sm-4" />
                        </div>
                        <div v-if="item.name === 'cdnurl'" class="help-block">CDN 地址不允许在后台在线修改（只读）。</div>
                      </td>
                      <td v-if="auth.appDebug">{{ '{' + '$site.' + item.name + '}' }}</td>
                      <td v-if="auth.appDebug" class="text-nowrap">
                        <button type="button" class="btn-editcfg text-muted" title="编辑" @click="openEdit(item)"><i class="fa fa-pencil" /></button>
                        <button type="button" class="btn-delcfg text-muted" title="删除" @click="askDelete(item)"><i class="fa fa-times" /></button>
                      </td>
                    </tr>
                  </tbody>
                  <tfoot>
                    <tr>
                      <td />
                      <td>
                        <div v-if="g.list.length > 0" class="modra-form-actions modra-config-footer">
                          <button v-if="canSave" type="submit" class="btn btn-primary btn-embossed" :disabled="saving">
                            {{ saving ? '保存中...' : '确定' }}
                          </button>
                          <button type="button" class="btn btn-default btn-embossed" :disabled="saving" @click="resetTab">重置</button>
                        </div>
                      </td>
                      <td v-if="auth.appDebug" />
                      <td v-if="auth.appDebug" />
                    </tr>
                  </tfoot>
                </table>
              </form>
            </div>
          </div>
        </div>
      </div>
    </div>
    <ConfigItemDialog
      v-model="dialogVisible"
      :item-id="editingId"
      :groups="groupOptions"
      :type-options="typeOptions"
      :rule-options="ruleOptions"
      @saved="onSaved"
    />
    <FaConfirm v-model="confirmVisible" :message="confirmMessage" :loading="deleting" @confirm="doDelete" />
  </div>
</template>
