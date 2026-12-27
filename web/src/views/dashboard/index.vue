<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { userApi, type DashboardData } from '@/api/user'
import { formatBytes } from '@/utils/formatters'

const loading = ref(false)
const error = ref('')
const data = ref<DashboardData | null>(null)
const activeTab = ref<'one' | 'two'>('one')
const chartEl = ref<HTMLDivElement | null>(null)
// eslint-disable-next-line @typescript-eslint/no-explicit-any
let chart: any = null
let resizeHandler: (() => void) | null = null

const cards = computed(() => {
  const d = data.value
  if (!d) return []
  return [
    { title: '会员总数', value: d.totaluser, icon: 'fa-users', cls: 'st-red' },
    { title: '管理员总数', value: d.totaladmin, icon: 'fa-user', cls: 'st-violet' },
    { title: '附件总数', value: d.attachmentnums, icon: 'fa-leaf', cls: 'st-blue' },
    { title: '分类总数', value: d.totalcategory, icon: 'fa-sitemap', cls: 'st-green' }
  ]
})

const miniStats = computed(() => {
  const d = data.value
  if (!d) return []
  return [
    { value: d.todayusersignup, name: '今日注册', icon: 'fa-rocket' },
    { value: d.todayuserlogin, name: '今日登录', icon: 'fa-vcard' },
    { value: d.threednu, name: '3 日新增', icon: 'fa-calendar' },
    { value: d.sevendnu, name: '7 日新增', icon: 'fa-calendar-plus-o' },
    { value: d.sevendau, name: '7 日活跃', icon: 'fa-user-circle' },
    { value: d.thirtydau, name: '30 日活跃', icon: 'fa-user-circle-o' }
  ]
})

async function renderChart() {
  if (!chartEl.value || !data.value) return
  const { echarts } = await import('@/utils/dashboardChart')
  if (!chartEl.value) return
  if (!chart) chart = echarts.init(chartEl.value)
  chart.setOption({
    color: ['#18d1b1', '#3fb1e3', '#626c91', '#a0a7e6', '#c4ebad', '#96dee8'],
    tooltip: { trigger: 'axis' },
    grid: [{ left: 40, top: 30, right: 40, bottom: 30, containLabel: false }],
    xAxis: { type: 'category', boundaryGap: false, data: data.value.column },
    yAxis: { type: 'value', minInterval: 1 },
    series: [
      {
        name: '注册用户',
        type: 'line',
        smooth: true,
        areaStyle: {},
        lineStyle: { width: 1.5 },
        data: data.value.userdata
      }
    ]
  })
  chart.resize()
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    data.value = await userApi.dashboard()
    await nextTick()
    await renderChart()
  } catch (e) {
    error.value = e instanceof Error ? e.message : '加载仪表盘数据失败'
  } finally {
    loading.value = false
  }
}

onMounted(async () => {
  await load()
  resizeHandler = () => {
    if (chart) chart.resize()
  }
  window.addEventListener('resize', resizeHandler)
})

onBeforeUnmount(() => {
  if (resizeHandler) window.removeEventListener('resize', resizeHandler)
  if (chart) {
    chart.dispose()
    chart = null
  }
})
</script>

<template>
  <div class="modra-dashboard">
    <div class="panel panel-default panel-intro">
      <div class="panel-heading">
        <div class="panel-lead"><em>控制台</em>用于展示当前系统中的统计数据、统计报表及重要实时数据</div>
        <ul class="nav nav-tabs">
          <li :class="{ active: activeTab === 'one' }">
            <a href="#one" @click.prevent="activeTab = 'one'">控制台</a>
          </li>
          <li :class="{ active: activeTab === 'two' }">
            <a href="#two" @click.prevent="activeTab = 'two'">自定义</a>
          </li>
        </ul>
      </div>
      <div class="panel-body">
        <div class="tab-content">
          <div v-show="activeTab === 'one'" class="tab-pane fade in" :class="{ active: activeTab === 'one' }">
            <div v-if="error" class="alert alert-danger">
              {{ error }}
              <button type="button" class="btn btn-default btn-xs" style="margin-left: 10px" @click="load">重试</button>
            </div>

            <div class="row">
              <div v-for="c in cards" :key="c.title" class="col-sm-3 col-xs-6">
                <div class="sm-st clearfix">
                  <span class="sm-st-icon" :class="c.cls"><i class="fa" :class="c.icon" /></span>
                  <div class="sm-st-info">
                    <span>{{ c.value }}</span>
                    {{ c.title }}
                  </div>
                </div>
              </div>
            </div>

            <div class="row">
              <div class="col-lg-8">
                <div
                  id="echart"
                  ref="chartEl"
                  class="modra-dashboard__chart btn-refresh"
                  title="点击刷新数据"
                  @click="load"
                />
              </div>
              <div class="col-lg-4">
                <div class="card sameheight-item stats">
                  <div class="card-block">
                    <div class="row row-sm stats-container">
                      <div v-for="s in miniStats" :key="s.name" class="col-xs-6 stat-col">
                        <div class="stat-icon"><i class="fa" :class="s.icon" /></div>
                        <div class="stat">
                          <div class="value">{{ s.value }}</div>
                          <div class="name">{{ s.name }}</div>
                        </div>
                        <div class="progress">
                          <div class="progress-bar progress-bar-success" style="width: 20%" />
                        </div>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </div>

            <div id="statistics" class="row" style="margin-top: 15px">
              <div class="col-xs-6 col-md-3">
                <div class="panel bg-blue-gradient no-border">
                  <div class="panel-body">
                    <div class="panel-title">
                      <span class="label label-primary pull-right">实时</span>
                      <h5>会员概览</h5>
                    </div>
                    <div class="panel-content">
                      <div class="row">
                        <div class="col-md-6">
                          <h1 class="no-margins">{{ data?.totaluser ?? 0 }}</h1>
                          <div class="font-bold"><i class="fa fa-users" /> <small>会员总数</small></div>
                        </div>
                        <div class="col-md-6">
                          <h1 class="no-margins">{{ data?.sevendnu ?? 0 }}</h1>
                          <div class="font-bold"><i class="fa fa-calendar-plus-o" /> <small>7 日新增</small></div>
                        </div>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
              <div class="col-xs-6 col-md-3">
                <div class="panel bg-teal-gradient no-border">
                  <div class="panel-body">
                    <div class="ibox-title">
                      <span class="label label-primary pull-right">实时</span>
                      <h5>数据库统计</h5>
                    </div>
                    <div class="ibox-content">
                      <div class="row">
                        <div class="col-md-6">
                          <h1 class="no-margins">{{ data?.dbtablenums ?? 0 }}</h1>
                          <div class="font-bold"><i class="fa fa-database" /> <small>数据表数量</small></div>
                        </div>
                        <div class="col-md-6">
                          <h1 class="no-margins">{{ formatBytes(data?.dbsize ?? 0) }}</h1>
                          <div class="font-bold"><i class="fa fa-filter" /> <small>数据库大小</small></div>
                        </div>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
              <div class="col-xs-6 col-md-3">
                <div class="panel bg-purple-gradient no-border">
                  <div class="panel-body">
                    <div class="ibox-title">
                      <span class="label label-primary pull-right">实时</span>
                      <h5>附件统计</h5>
                    </div>
                    <div class="ibox-content">
                      <div class="row">
                        <div class="col-md-6">
                          <h1 class="no-margins">{{ data?.attachmentnums ?? 0 }}</h1>
                          <div class="font-bold"><i class="fa fa-files-o" /> <small>附件数量</small></div>
                        </div>
                        <div class="col-md-6">
                          <h1 class="no-margins">{{ formatBytes(data?.attachmentsize ?? 0) }}</h1>
                          <div class="font-bold"><i class="fa fa-filter" /> <small>附件大小</small></div>
                        </div>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
              <div class="col-xs-6 col-md-3">
                <div class="panel bg-green-gradient no-border">
                  <div class="panel-body">
                    <div class="ibox-title">
                      <span class="label label-primary pull-right">实时</span>
                      <h5>系统概览</h5>
                    </div>
                    <div class="ibox-content">
                      <div class="row">
                        <div class="col-md-6">
                          <h1 class="no-margins">{{ data?.totaladmin ?? 0 }}</h1>
                          <div class="font-bold"><i class="fa fa-user" /> <small>管理员数量</small></div>
                        </div>
                        <div class="col-md-6">
                          <h1 class="no-margins">{{ data?.totalcategory ?? 0 }}</h1>
                          <div class="font-bold"><i class="fa fa-leaf" /> <small>分类数量</small></div>
                        </div>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </div>
            <div v-if="loading && !data" class="text-muted"><i class="fa fa-spinner fa-spin" /> 加载中...</div>
          </div>
          <div v-show="activeTab === 'two'" class="tab-pane fade" :class="{ active: activeTab === 'two' }">
            <div class="row">
              <div class="col-xs-12">自定义区域</div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
