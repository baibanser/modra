import { describe, expect, it } from 'vitest'
import { buildListParams, loadPageSize, savePageSize } from './tableParams'

describe('tableParams', () => {
  it('组装分页/排序/过滤/搜索参数并跳过空值', () => {
    const p = buildListParams({
      offset: 20,
      limit: 15,
      sort: 'id',
      order: 'desc',
      filter: { username: 'ad', status: '' },
      op: { username: 'LIKE %...%', status: '=' },
      search: '  abc '
    })
    expect(p).toMatchObject({ offset: 20, limit: 15, sort: 'id', order: 'desc', search: 'abc' })
    expect(JSON.parse(String(p.filter))).toEqual({ username: 'ad' })
    expect(JSON.parse(String(p.op))).toEqual({ username: 'LIKE %...%' })
  })

  it('空 filter/op 不发送', () => {
    const p = buildListParams({ offset: 0, limit: 10, filter: {}, op: { a: '' } })
    expect(p.filter).toBeUndefined()
    expect(p.op).toBeUndefined()
    expect(p.sort).toBeUndefined()
  })

  it('每页条数记忆', () => {
    savePageSize('/unit-x', 25)
    expect(loadPageSize('/unit-x')).toBe(25)
    expect(loadPageSize('/unit-unknown', 10)).toBe(10)
  })
})
