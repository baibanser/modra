// FaTable 列表请求参数组装（可单测）。
export interface TableQueryState {
  offset: number
  limit: number
  sort?: string
  order?: string
  filter?: Record<string, unknown>
  op?: Record<string, string>
  search?: string
}

export function buildListParams(state: TableQueryState): Record<string, string | number> {
  const params: Record<string, string | number> = {
    offset: Math.max(0, state.offset),
    limit: state.limit
  }
  if (state.sort) {
    params.sort = state.sort
    params.order = state.order || 'desc'
  }
  const filter = cleanObject(state.filter)
  if (Object.keys(filter).length > 0) params.filter = JSON.stringify(filter)
  const op: Record<string, unknown> = {}
  for (const [k, v] of Object.entries(cleanObject(state.op))) {
    if (k in filter) op[k] = v
  }
  if (Object.keys(op).length > 0) params.op = JSON.stringify(op)
  if (state.search && state.search.trim()) params.search = state.search.trim()
  return params
}

function cleanObject<T extends Record<string, unknown>>(obj?: T): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  if (!obj) return out
  for (const [k, v] of Object.entries(obj)) {
    if (v === '' || v === null || v === undefined) continue
    if (Array.isArray(v) && v.length === 0) continue
    out[k] = v
  }
  return out
}

export function pageSizeKey(url: string): string {
  return `modra:pagesize:${url}`
}

export function loadPageSize(url: string, fallback = 10): number {
  try {
    const v = Number(localStorage.getItem(pageSizeKey(url)))
    if (v === 10 || v === 15 || v === 20 || v === 25 || v === 50 || v === 1000) return v
  } catch {
    /* ignore */
  }
  return fallback
}

export function savePageSize(url: string, limit: number): void {
  try {
    localStorage.setItem(pageSizeKey(url), String(limit))
  } catch {
    /* ignore */
  }
}
