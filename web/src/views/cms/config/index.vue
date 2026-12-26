<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import ConfigControl from '@/views/general/config/ConfigControl.vue'
import cmsApi, { type CmsConfigGroup } from '@/api/cms'
import { useAuthStore } from '@/stores/auth'
import { toast } from '@/utils/toast'

const auth = useAuthStore()
const loading = ref(false)
const saving = ref(false)
const groups = ref<CmsConfigGroup[]>([])
const activeTab = ref('')
const values = reactive<Record<string, string>>({})
const loadedValues = ref<Record<string, string>>({})

const canSave = computed(() => auth.hasAuth('cms/config/index'))
const visibleGroups = computed(() =>
  activeTab.value === 'all' ? groups.value : groups.value.filter((g) => g.name === activeTab.value)
)

async function load() {
  loading.value = true
  try {
    const res = await cmsApi.configIndex()
    groups.value = res.groups || []
    for (const k of Object.keys(values)) delete values[k]
    const origin: Record<string, string> = {}
    for (const g of groups.value) {
      for (const item of g.list) {
        values[item.name] = item.value || ''
        origin[item.name] = item.value || ''
      }
    }
    loadedValues.value = origin
    if (activeTab.value !== 'all' && !groups.value.some((g) => g.name === activeTab.value)) {
      activeTab.value = groups.value[0]?.name || 'all'
    }
  } catch {
    groups.value = []
  } finally {
    loading.value = false
  }
}

function resetTab() {
  for (const g of visibleGroups.value) {
    for (const item of g.list) {
      values[item.name] = loadedValues.value[item.name] ?? item.value ?? ''
    }
  }
}

async function saveTab() {
  const row: Record<string, string> = {}
  for (const g of visibleGroups.value) {
    for (const item of g.list) {
      row[item.name] = values[item.name] ?? item.value ?? ''
    }
  }
  if (Object.keys(row).length === 0) return
  saving.value = true
  try {
    await cmsApi.saveConfig(row)
    toast.success('保存成功')
    await load()
  } catch {
    /* handled */
  } finally {
    saving.value = false
  }
}

async function clearCache() {
  try {
    await cmsApi.clearConfig()
    toast.success('CMS 缓存已清除')
  } catch {
    /* handled */
  }
}

onMounted(load)
</script>

<template>
  <div class="modra-page">
    <div class="alert alert-info clearfix" style="margin-bottom: 8px">
      <div class="pull-right">
        <button v-if="canSave" type="button" class="btn btn-danger btn-ajax" @click="clearCache">
          <i class="fa fa-trash-o" /> 清除CMS缓存
        </button>
      </div>
      <span>站点配置保存后自动清理缓存；如需立即生效可手动清除。</span>
    </div>
    <div class="panel panel-default panel-intro">
      <div class="panel-heading">
        <div class="panel-lead"><em>CMS 站点配置</em></div>
        <ul class="nav nav-tabs modra-config-tabs">
          <li :class="{ active: activeTab === 'all' }">
            <a href="#tab-all" @click.prevent="activeTab = 'all'">全部</a>
          </li>
          <li v-for="g in groups" :key="g.name" :class="{ active: activeTab === g.name }">
            <a :href="`#tab-${g.name}`" @click.prevent="activeTab = g.name">{{ g.title }}</a>
          </li>
        </ul>
      </div>
      <div class="panel-body">
        <div v-if="loading && groups.length === 0" class="text-muted"><i class="fa fa-spinner fa-spin" /> 加载中...</div>
        <div class="tab-content">
          <div
            v-for="g in visibleGroups"
            :id="`tab-${g.name}`"
            :key="g.name"
            class="tab-pane fade active in"
          >
            <div class="widget-body no-padding">
              <form class="edit-form form-horizontal" autocomplete="off" @submit.prevent="saveTab">
                <table class="table table-striped modra-config-table">
                  <thead>
                    <tr>
                      <th width="18%">变量标题</th>
                      <th width="82%">变量值</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-if="g.list.length === 0"><td colspan="2" class="text-center text-muted">该分组暂无配置项</td></tr>
                    <tr v-for="item in g.list" :key="item.name" :data-name="item.name">
                      <td :title="item.tip || undefined">{{ item.title }}</td>
                      <td>
                        <div class="row">
                          <div class="col-sm-8 col-xs-12">
                            <ConfigControl :item="item" v-model="values[item.name]" />
                          </div>
                          <div class="col-sm-4">
                            <div v-if="item.tip" class="help-block" style="margin-top: 4px">{{ item.tip }}</div>
                          </div>
                        </div>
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
                    </tr>
                  </tfoot>
                </table>
              </form>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
