import { describe, expect, it } from 'vitest'
import { flushPromises, shallowMount } from '@vue/test-utils'
import FaTable from './index.vue'
import request from '@/api/request'

interface Pending {
  config: { url?: string }
  resolve: (value: unknown) => void
}

function ok(rows: unknown[], total: number, config: unknown) {
  return {
    data: { code: 1, msg: '', data: { total, rows }, url: null, wait: 3 },
    status: 200,
    statusText: 'OK',
    headers: {},
    config
  }
}

describe('FaTable 请求竞态', () => {
  it('旧响应晚到时不覆盖新请求数据', async () => {
    const pending: Pending[] = []
    request.defaults.adapter = ((config: { url?: string }) =>
      new Promise((resolve) => {
        pending.push({ config, resolve })
      })) as never

    const wrapper = shallowMount(FaTable, {
      props: { url: '/unit-table-race', columns: [{ field: 'id', title: 'ID' }] }
    })
    await flushPromises()
    expect(pending).toHaveLength(1)

    const vm = wrapper.vm as unknown as { refresh: () => void }
    vm.refresh()
    await flushPromises()
    expect(pending).toHaveLength(2)

    pending[1].resolve(ok([{ id: 2 }], 1, pending[1].config))
    await flushPromises()
    expect(wrapper.find('tbody').text()).toContain('2')

    pending[0].resolve(ok([{ id: 1 }], 1, pending[0].config))
    await flushPromises()
    expect(wrapper.find('tbody').text()).toContain('2')
    expect(wrapper.find('tbody').text()).not.toContain('1')
    wrapper.unmount()
  })
})
