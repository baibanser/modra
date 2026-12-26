import { beforeEach, describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import request from '@/api/request'
import { useAuthStore } from '@/stores/auth'
import ArchiveForm from './ArchiveForm.vue'
import ArchivesIndex from './index.vue'

function response(url: string, data: unknown, config: unknown) {
  return {
    data: { code: 1, msg: '', data, url: null, wait: 3 },
    status: 200,
    statusText: 'OK',
    headers: {},
    config: { ...(config as object), url }
  }
}

beforeEach(() => {
  const pinia = createPinia()
  setActivePinia(pinia)
  const auth = useAuthStore(pinia)
  auth.applyInit({
    csrf: 'csrf',
    logged_in: true,
    is_super_admin: true,
    admin: { id: 1, username: 'admin', nickname: 'Admin', avatar: '', email: '' },
    menus: [],
    rules: ['*'],
    site: { fixedpage: 'dashboard', name: 'Modra' },
    layout: { skin: 'skin-black-blue', multiple_nav: false, multiple_tab: true, show_submenu: false, breadcrumb: false },
    captcha_enabled: false,
    app_debug: false
  })
})

describe('CMS 内容管理回归', () => {
  it('组图上传的数组值在提交时转换为逗号分隔字符串', async () => {
    const payloads: Record<string, unknown>[] = []
    request.defaults.adapter = (async (config: { url?: string; data?: string }) => {
      const url = config.url || ''
      if (url === '/cms/archives/get_channel_model_info') {
        return response(url, { channel: { id: 1 }, model: { id: 1, name: '新闻' }, fields: [] }, config)
      }
      if (url === '/cms/archives/add') {
        payloads.push(JSON.parse(config.data || '{}'))
        return response(url, { id: 1 }, config)
      }
      return response(url, {}, config)
    }) as never

    const wrapper = mount(ArchiveForm, {
      props: { modelValue: false, archiveId: null, defaultChannelId: 1 },
      global: {
        stubs: {
          FaDialog: { template: '<div><slot /></div>' },
          FaEditor: true,
          FaTagInput: true,
          ChannelSelect: true,
          FaDynamicField: true,
          FaUpload: {
            name: 'FaUpload',
            props: ['modelValue', 'multiple', 'accept'],
            emits: ['update:modelValue'],
            template: '<button class="upload-stub" @click="$emit(\'update:modelValue\', [\'/a.png\',\'/b.png\'])">upload</button>'
          }
        }
      }
    })
    await wrapper.setProps({ modelValue: true })
    await flushPromises()
    const uploadButtons = wrapper.findAll('.upload-stub')
    expect(uploadButtons).toHaveLength(2)
    // 第二个上传控件为组图（multiple）
    await uploadButtons[1].trigger('click')
    await flushPromises()

    wrapper.find('input[maxlength="255"]').setValue('测试内容')
    await flushPromises()
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(payloads).toHaveLength(1)
    expect((payloads[0].row as { images: string }).images).toBe('/a.png,/b.png')
    wrapper.unmount()
  })

  it('挂载时加载栏目树，切换回收站立即清空选中态', async () => {
    request.defaults.adapter = (async (config: { url?: string }) => {
      const url = config.url || ''
      if (url === '/cms/modelx/index') {
        return response(url, { total: 1, rows: [{ id: 1, name: '新闻' }] }, config)
      }
      if (url === '/cms/channel/index') {
        return response(url, { total: 2, rows: [
          { id: 1, name: '新闻栏目', type: 'list', children: [] },
          { id: 2, name: '外链栏目', type: 'link', children: [] }
        ] }, config)
      }
      return response(url, { total: 0, rows: [] }, config)
    }) as never

    const wrapper = mount(ArchivesIndex, {
      global: {
        stubs: {
          FaTable: {
            name: 'FaTable',
            props: ['url', 'columns', 'extraParams'],
            emits: ['selection-change'],
            setup: () => ({ refresh: () => undefined }),
            template: '<div class="table-stub"><slot name="toolbar" /></div>'
          },
          ArchiveForm: true,
          ChannelSelect: true,
          FaDialog: true,
          FaConfirm: true
        }
      }
    })
    await flushPromises()
    // 对齐原插件 SimTree：栏目列表 + 展开/多选/联动开关 + 复选框 + 状态页签
    expect(wrapper.text()).toContain('栏目列表')
    expect(wrapper.text()).toContain('展开')
    expect(wrapper.text()).toContain('多选')
    expect(wrapper.text()).toContain('联动')
    expect(wrapper.text()).toContain('新闻栏目')
    expect(wrapper.text()).toContain('外链栏目')
    expect(wrapper.text()).toContain('全部')
    expect(wrapper.text()).toContain('待审')
    expect(wrapper.findAll('.sim-tree-checkbox').length).toBeGreaterThan(0)
    expect(wrapper.findAll('.sim-tree-spread').length).toBeGreaterThan(0)

    const checkboxes = wrapper.findAll('.sim-tree-checkbox')
    await checkboxes[0].trigger('click')
    await flushPromises()
    const tableForTree = wrapper.findComponent({ name: 'FaTable' })
    expect((tableForTree.props('extraParams') as { channel_id?: string }).channel_id).toBe('1')

    const table = wrapper.findComponent({ name: 'FaTable' })
    table.vm.$emit('selection-change', [{ id: 10, title: '旧列表内容' }])
    await flushPromises()
    expect(wrapper.find('.btn-danger').attributes('disabled')).toBeUndefined()

    const recycleBtn = wrapper.findAll('button').find((b) => b.text().includes('回收站'))
    expect(recycleBtn).toBeTruthy()
    await recycleBtn!.trigger('click')
    await flushPromises()
    expect(wrapper.find('.btn-danger').attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })
})
