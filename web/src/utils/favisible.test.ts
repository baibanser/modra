import { describe, expect, it } from 'vitest'
import { evaluateFavisible } from './favisible'

describe('favisible 表达式', () => {
  const row = { type: 'select', ismenu: 1, title: '系统配置', count: 12 }

  it('空表达式与未知表达式默认显示', () => {
    expect(evaluateFavisible('', row)).toBe(true)
    expect(evaluateFavisible(undefined, row)).toBe(true)
    expect(evaluateFavisible('row[type] unknown syntax !!', row)).toBe(true)
  })

  it('支持各种字段引用写法', () => {
    expect(evaluateFavisible("row[type] == 'select'", row)).toBe(true)
    expect(evaluateFavisible("row.type = 'select'", row)).toBe(true)
    expect(evaluateFavisible("type != 'string'", row)).toBe(true)
    expect(evaluateFavisible("row[type] == 'string'", row)).toBe(false)
  })

  it('支持 && || ! 与数字比较', () => {
    expect(evaluateFavisible("row[type]=='select' && row[ismenu] == 1", row)).toBe(true)
    expect(evaluateFavisible("row[type]=='string' || row[ismenu] >= 1", row)).toBe(true)
    expect(evaluateFavisible("row[type]=='string' || row[ismenu] > 5", row)).toBe(false)
    expect(evaluateFavisible("!(row[type] == 'select')", row)).toBe(false)
    expect(evaluateFavisible('row[count] >= 10 && row[count] < 15', row)).toBe(true)
  })

  it('支持 in 列表', () => {
    expect(evaluateFavisible("row[type] in ['select','radio']", row)).toBe(true)
    expect(evaluateFavisible("row[type] in ['radio','checkbox']", row)).toBe(false)
  })
})
