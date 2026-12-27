// 客户端列表导出（对齐 FastAdmin tableexport：默认导出当前选中/已加载数据）。
export type ExportFormat = 'xlsx' | 'csv' | 'json' | 'xml' | 'txt' | 'doc'

export interface ExportColumn {
  field: string
  title: string
  formatter?: (row: Record<string, any>) => string
}

function cell(column: ExportColumn, row: Record<string, any>): string {
  if (column.formatter) return column.formatter(row)
  const v = row[column.field]
  return v === null || v === undefined ? '' : String(v)
}

function escapeCSV(v: string): string {
  // 防 CSV 公式注入：以 = + - @ 或制表符/回车开头的单元格前置单引号。
  const safe = /^[=+\-@\t\r]/.test(v) ? "'" + v : v
  if (/[",\n\r]/.test(safe)) return '"' + safe.replace(/"/g, '""') + '"'
  return safe
}

export function toCSV(rows: Record<string, any>[], columns: ExportColumn[]): string {
  const lines = [columns.map((c) => escapeCSV(c.title)).join(',')]
  for (const row of rows) lines.push(columns.map((c) => escapeCSV(cell(c, row))).join(','))
  return '\uFEFF' + lines.join('\r\n')
}

export function toJSON(rows: Record<string, any>[], columns: ExportColumn[]): string {
  const data = rows.map((row) => {
    const obj: Record<string, string> = {}
    for (const c of columns) obj[c.title] = cell(c, row)
    return obj
  })
  return JSON.stringify(data, null, 2)
}

function escapeXML(v: string): string {
  return v.replace(/[<>&'"]/g, (ch) => ({ '<': '&lt;', '>': '&gt;', '&': '&amp;', "'": '&apos;', '"': '&quot;' }[ch] || ch))
}

export function toXML(rows: Record<string, any>[], columns: ExportColumn[]): string {
  const body = rows
    .map((row) => '  <row>\n' + columns.map((c) => `    <${c.field}>${escapeXML(cell(c, row))}</${c.field}>`).join('\n') + '\n  </row>')
    .join('\n')
  return `<?xml version="1.0" encoding="UTF-8"?>\n<rows>\n${body}\n</rows>`
}

export function toTXT(rows: Record<string, any>[], columns: ExportColumn[]): string {
  const lines = [columns.map((c) => c.title).join('\t')]
  for (const row of rows) lines.push(columns.map((c) => cell(c, row)).join('\t'))
  return lines.join('\r\n')
}

function download(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}

export async function exportRows(format: ExportFormat, rows: Record<string, any>[], columns: ExportColumn[], basename: string): Promise<void> {
  const name = basename.replace(/[\\/:*?"<>|]/g, '_') || 'export'
  if (format === 'xlsx') {
    const XLSX = await import('@e965/xlsx')
    const data = rows.map((row) => {
      const obj: Record<string, string> = {}
      for (const c of columns) obj[c.title] = cell(c, row)
      return obj
    })
    const ws = XLSX.utils.json_to_sheet(data.length ? data : [Object.fromEntries(columns.map((c) => [c.title, '']))])
    const wb = XLSX.utils.book_new()
    XLSX.utils.book_append_sheet(wb, ws, 'Sheet1')
    XLSX.writeFile(wb, `${name}.xlsx`)
    return
  }
  let content = ''
  let mime = 'text/plain;charset=utf-8'
  let ext = format
  if (format === 'csv') {
    content = toCSV(rows, columns)
    mime = 'text/csv;charset=utf-8'
  } else if (format === 'json') {
    content = toJSON(rows, columns)
    mime = 'application/json;charset=utf-8'
  } else if (format === 'xml') {
    content = toXML(rows, columns)
    mime = 'application/xml;charset=utf-8'
  } else if (format === 'txt') {
    content = toTXT(rows, columns)
  } else if (format === 'doc') {
    // 轻量 Word 文档（HTML 表格，Word/WPS 可直接打开）
    const head = columns.map((c) => `<th>${c.title}</th>`).join('')
    const body = rows.map((r) => '<tr>' + columns.map((c) => `<td>${cell(c, r).replace(/[<>&]/g, (ch) => ({ '<': '&lt;', '>': '&gt;', '&': '&amp;' }[ch] || ch))}</td>`).join('') + '</tr>').join('')
    content = `<html><head><meta charset="utf-8"></head><body><table border="1"><thead><tr>${head}</tr></thead><tbody>${body}</tbody></table></body></html>`
    mime = 'application/msword'
  }
  download(new Blob([content], { type: mime }), `${name}.${ext}`)
}
