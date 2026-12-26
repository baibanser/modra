import { describe, expect, it } from 'vitest'
import { toCSV, toJSON, toTXT, toXML, type ExportColumn } from './export'

const columns: ExportColumn[] = [
  { field: 'id', title: 'ID' },
  { field: 'name', title: '名称' },
  { field: 'status', title: '状态', formatter: (r) => (r.status === 'normal' ? '正常' : '隐藏') }
]
const rows = [
  { id: 1, name: 'a,b', status: 'normal' },
  { id: 2, name: 'x"y', status: 'hidden' }
]

describe('列表导出纯函数', () => {
  it('CSV 转义逗号/引号并带 BOM', () => {
    const csv = toCSV(rows, columns)
    expect(csv.startsWith('\uFEFF')).toBe(true)
    expect(csv).toContain('"a,b"')
    expect(csv).toContain('"x""y"')
    expect(csv).toContain('正常')
    expect(csv).toContain('隐藏')
  })
  it('CSV 对公式前导字符做中和处理', () => {
    const danger = [
      { id: 1, name: '=SUM(A1:A2)', status: 'normal' },
      { id: 2, name: '+cmd|calc', status: 'normal' },
      { id: 3, name: '-1+1', status: 'normal' },
      { id: 4, name: '@SUM(1)', status: 'normal' }
    ]
    const csv = toCSV(danger, columns)
    expect(csv).toContain("'=SUM(A1:A2)")
    expect(csv).toContain("'+cmd|calc")
    expect(csv).toContain("'-1+1")
    expect(csv).toContain("'@SUM(1)")
  })
  it('JSON 使用列标题作为键并应用格式化器', () => {
    const data = JSON.parse(toJSON(rows, columns))
    expect(data[0]).toEqual({ ID: '1', 名称: 'a,b', 状态: '正常' })
    expect(data[1]['状态']).toBe('隐藏')
  })
  it('XML 转义特殊字符', () => {
    const xml = toXML(rows, columns)
    expect(xml).toContain('<name>x&quot;y</name>')
    expect(xml).toContain('<status>正常</status>')
  })
  it('TXT 使用制表符分隔', () => {
    const txt = toTXT(rows, columns)
    expect(txt.split('\r\n')[0]).toBe('ID\t名称\t状态')
  })
})
