import request from './request'

export interface ListResult<T = Record<string, unknown>> {
  total: number
  rows: T[]
}

function get<T>(url: string, params?: Record<string, unknown>): Promise<T> {
  return request.get(url, { params }).then((res) => res.data as T)
}

function post<T = unknown>(url: string, data?: unknown): Promise<T> {
  return request.post(url, data ?? {}).then((res) => res.data as T)
}

export interface AdminRow {
  id: number
  username: string
  nickname: string
  email: string
  mobile: string
  status: string
  logintime: number | null
  groups: string
  groups_text: string
  loginfailure?: number
  group_ids?: number[]
}

export interface AdminPayload {
  row: {
    username: string
    nickname: string
    email: string
    mobile: string
    password: string
    status: string
    loginfailure?: number
  }
  group: number[]
}

export interface GroupRow {
  id: number
  pid: number
  name: string
  rules: string
  status: string
  members: number
  level: number
  parent_name: string
}

export interface RuleRow {
  id: number
  pid: number
  type: string
  name: string
  title: string
  icon: string
  url: string
  condition: string
  remark: string
  ismenu: number
  menutype: string | null
  extend: string
  py: string
  pinyin: string
  weigh: number
  status: string
  children?: RuleRow[]
}

export interface RulePayload {
  row: {
    pid: number
    ismenu: number
    name: string
    title: string
    icon: string
    url: string
    condition: string
    menutype: string
    extend: string
    py: string
    pinyin: string
    weigh: number
    status: string
    remark: string
  }
}

export interface LogRow {
  id: number
  admin_id: number
  username: string
  title: string
  url: string
  ip?: string
  useragent?: string
  content?: string
  createtime: number | null
}

export const authApi = {
  listAdmins: (params: Record<string, unknown>) => get<ListResult<AdminRow>>('/auth/admin/index', params),
  getAdmin: (id: number) => get<{ row: AdminRow; group_ids: number[] }>('/auth/admin/edit', { id }),
  addAdmin: (payload: AdminPayload) => post<{ id: number }>('/auth/admin/add', payload),
  editAdmin: (id: number, payload: AdminPayload) => post<{ id: number; relogin: boolean }>(`/auth/admin/edit?id=${id}`, payload),
  delAdmins: (ids: number[]) => post('/auth/admin/del', { ids }),
  adminSelectPage: (params: Record<string, unknown>) => get<ListResult<AdminRow>>('/auth/admin/selectpage', params),

  listGroups: () => get<ListResult<GroupRow>>('/auth/group/index'),
  getGroup: (id: number) => get<{ row: GroupRow }>('/auth/group/edit', { id }),
  addGroup: (payload: { row: { pid: number; name: string; rules: string; status: string } }) => post<{ id: number }>('/auth/group/add', payload),
  editGroup: (id: number, payload: { row: { pid: number; name: string; rules: string; status: string } }) =>
    post<{ id: number }>(`/auth/group/edit?id=${id}`, payload),
  delGroups: (ids: number[]) => post('/auth/group/del', { ids }),
  roleTree: (id: number, pid: number) =>
    post<{ tree: { id: number; title: string; children: { id: number; title: string; children: any[] }[] }[]; checked: number[] }>(
      '/auth/group/roletree', { id, pid }
    ),

  listRules: () => get<ListResult<RuleRow>>('/auth/rule/index'),
  getRule: (id: number) => get<{ row: RuleRow }>('/auth/rule/edit', { id }),
  addRule: (payload: RulePayload) => post<{ id: number }>('/auth/rule/add', payload),
  editRule: (id: number, payload: RulePayload) => post<{ id: number }>(`/auth/rule/edit?id=${id}`, payload),
  delRules: (ids: number[]) => post('/auth/rule/del', { ids }),
  ruleMulti: (ids: number[], params: string | Record<string, unknown>) => post('/auth/rule/multi', { ids, params }),
  weigh: (payload: { table: string; ids: string; field: string; pk: string; pid?: number; orderway?: string }) =>
    post('/ajax/weigh', payload),

  listLogs: (params: Record<string, unknown>) => get<ListResult<LogRow>>('/auth/adminlog/index', params),
  getLogDetail: (id: number) => get<LogRow>('/auth/adminlog/detail', { id }),
  delLogs: (ids: 'all' | number[]) => post('/auth/adminlog/del', { ids })
}
