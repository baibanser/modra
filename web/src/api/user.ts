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

export interface UserRow {
  id: number
  group_id: number
  group_name: string
  username: string
  nickname: string
  email: string
  mobile: string
  avatar: string
  level: number
  gender: number
  money: string
  score: number
  logintime: number | null
  prevtime: number | null
  loginip: string
  jointime: number | null
  joinip: string
  loginfailure: number
  status: string
  successions: number
  maxsuccessions: number
}

export interface UserEditRow {
  id: number
  group_id: number
  username: string
  nickname: string
  email: string
  mobile: string
  avatar: string
  level: number
  gender: number
  birthday: string
  bio: string
  money: string
  score: number
  successions: number
  maxsuccessions: number
  prevtime: string
  logintime: string
  loginip: string
  loginfailure: number
  joinip: string
  jointime: string
  status: string
}

export interface UserSaveRow {
  group_id: number
  username: string
  nickname: string
  password: string
  email: string
  mobile: string
  avatar: string
  level: number
  gender: number
  birthday: string
  bio: string
  money: string
  score: number
  successions: number
  maxsuccessions: number
  prevtime: string
  logintime: string
  loginip: string
  loginfailure: number
  joinip: string
  jointime: string
  status: string
}

export interface AdjustResult {
  id: number
  money: string
  score: number
  money_log_id: number
  score_log_id: number
}

export interface UserGroupRow {
  id: number
  name: string
  rules: string
  status: string
  members: number
  createtime: number | null
  updatetime: number | null
}

export interface UserRuleRow {
  id: number
  pid: number
  name: string
  title: string
  remark: string
  ismenu: number
  weigh: number
  status: string
  children?: UserRuleRow[]
}

export interface MoneyLogRow {
  id: number
  user_id: number
  username: string
  nickname: string
  money: string
  before: string
  after: string
  memo: string
  createtime: number | null
}

export interface ScoreLogRow {
  id: number
  user_id: number
  username: string
  nickname: string
  score: number
  before: number
  after: number
  memo: string
  createtime: number | null
}

export interface DashboardData {
  totaluser: number
  totaladmin: number
  totalcategory: number
  attachmentnums: number
  attachmentsize: number
  todayusersignup: number
  todayuserlogin: number
  sevendau: number
  thirtydau: number
  threednu: number
  sevendnu: number
  dbtablenums: number
  dbsize: number
  column: string[]
  userdata: number[]
  go_version: string
  server_time: string
}

export const userApi = {
  listUsers: (params: Record<string, unknown>) => get<ListResult<UserRow>>('/user/user/index', params),
  getUserEdit: (id: number) => get<{ row: UserEditRow; groups: { id: number; name: string }[] }>('/user/user/edit', { id }),
  saveUser: (id: number, row: UserSaveRow) => post<{ id: number }>(`/user/user/edit?id=${id}`, { id, row }),
  delUsers: (ids: number[]) => post('/user/user/del', { ids }),
  multiUsers: (ids: number[], status: 'normal' | 'hidden') => post('/user/user/multi', { ids, params: `status=${status}` }),
  adjustUser: (id: number, money: string, score: number, memo: string) =>
    post<AdjustResult>('/user/user/adjust', { id, money, score, memo }),

  listUserGroups: (params: Record<string, unknown>) => get<ListResult<UserGroupRow>>('/user/group/index', params),
  getUserGroup: (id: number) => get<{ row: UserGroupRow }>('/user/group/edit', { id }),
  addUserGroup: (row: { name: string; rules: string; status: string }) => post<{ id: number }>('/user/group/add', { row }),
  editUserGroup: (id: number, row: { name: string; rules: string; status: string }) =>
    post<{ id: number }>(`/user/group/edit?id=${id}`, { id, row }),
  delUserGroups: (ids: number[]) => post('/user/group/del', { ids }),
  multiUserGroups: (ids: number[], status: 'normal' | 'hidden') => post('/user/group/multi', { ids, params: `status=${status}` }),

  listUserRules: () => get<ListResult<UserRuleRow>>('/user/rule/index'),
  getUserRule: (id: number) => get<{ row: UserRuleRow }>('/user/rule/edit', { id }),
  addUserRule: (row: { pid: number; name: string; title: string; remark: string; ismenu: number; weigh: number; status: string }) =>
    post<{ id: number }>('/user/rule/add', { row }),
  editUserRule: (id: number, row: { pid: number; name: string; title: string; remark: string; ismenu: number; weigh: number; status: string }) =>
    post<{ id: number }>(`/user/rule/edit?id=${id}`, { id, row }),
  delUserRules: (ids: number[]) => post('/user/rule/del', { ids }),
  multiUserRules: (ids: number[], params: string) => post('/user/rule/multi', { ids, params }),

  listMoneyLogs: (params: Record<string, unknown>) => get<ListResult<MoneyLogRow>>('/user/money_log/index', params),
  listScoreLogs: (params: Record<string, unknown>) => get<ListResult<ScoreLogRow>>('/user/score_log/index', params),

  dashboard: () => get<DashboardData>('/dashboard/index')
}
