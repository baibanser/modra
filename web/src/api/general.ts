import request from './request'

function get<T>(url: string, params?: Record<string, unknown>): Promise<T> {
  return request.get(url, { params }).then((res) => res.data as T)
}
function post<T = unknown>(url: string, data?: unknown): Promise<T> {
  return request.post(url, data ?? {}).then((res) => res.data as T)
}

export interface ListResult<T = Record<string, unknown>> {
  total: number
  rows: T[]
}

export interface ConfigOption {
  value: string
  label: string
}

export interface ConfigItem {
  id: number
  name: string
  group_key: string
  title: string
  tip: string
  type: string
  visible: string
  value: string
  content: string
  rule: string
  extend: string
  setting: string
}

export interface ConfigGroup {
  name: string
  title: string
  list: ConfigItem[]
}

export interface ConfigItemPayload {
  name: string
  group_key: string
  title: string
  tip: string
  type: string
  visible: string
  value: string
  content: string
  rule: string
  extend: string
  setting: string
}

export interface AttachmentRow {
  id: number
  category: string
  admin_id: number
  user_id: number
  url: string
  imagewidth: number
  imageheight: number
  imagetype: string
  imageframes: number
  filename: string
  filesize: number
  mimetype: string
  extparam: string
  createtime: number | null
  updatetime: number | null
  uploadtime: number | null
  storage: string
  sha1: string
}

export interface ProfileRow {
  id: number
  username: string
  nickname: string
  email: string
  mobile: string
  avatar: string
}

export interface CategoryRow {
  id: number
  pid: number
  type: string
  name: string
  nickname: string
  flag: string
  image: string
  keywords: string
  description: string
  diyname: string
  weigh: number
  status: string
  children?: CategoryRow[]
}

export interface CategoryPayload {
  pid: number
  type: string
  name: string
  nickname: string
  flag: string
  image: string
  keywords: string
  description: string
  diyname: string
  weigh: number
  status: string
}

export const generalApi = {
  configIndex: () => get<{ group_list: ConfigGroup[]; type_list: ConfigOption[]; rule_list: ConfigOption[] }>('/general/config/index'),
  saveConfig: (row: Record<string, string>) => post('/general/config/index', { row }),
  getConfigItem: (id: number) => get<{ row: ConfigItem }>('/general/config/edit', { id }),
  addConfigItem: (row: ConfigItemPayload) => post<{ id: number }>('/general/config/add', { row }),
  editConfigItem: (id: number, row: ConfigItemPayload) => post<{ id: number }>(`/general/config/edit?id=${id}`, { row }),
  delConfigItems: (ids: number[]) => post('/general/config/del', { ids }),
  checkConfigName: (name: string, id = 0) => get<{ exists: boolean }>('/general/config/check', { name, id }),
  configTables: () => get<{ tables: string[] }>('/general/config/get_table_list'),
  configFields: (table: string) => get<{ fields: string[] }>('/general/config/get_fields_list', { table }),

  listAttachments: (params: Record<string, unknown>) => get<ListResult<AttachmentRow>>('/general/attachment/index', params),
  selectAttachments: (params: Record<string, unknown>) => get<ListResult<AttachmentRow>>('/general/attachment/select', params),
  editAttachment: (id: number, row: { filename: string; category: string; extparam: string }) =>
    post(`/general/attachment/edit?id=${id}`, { id, row }),
  delAttachments: (ids: number[]) => post('/general/attachment/del', { ids }),
  classifyAttachments: (ids: number[], category: string) => post('/general/attachment/classify', { ids, category }),

  profileIndex: (params: Record<string, unknown>) => get<{ profile: ProfileRow; group_names: string[]; logs: ListResult }>('/general/profile/index', params),
  updateProfile: (row: { nickname: string; email: string; mobile: string; avatar: string; password: string; oldpassword: string }) =>
    post<{ password_changed: boolean }>('/general/profile/update', { row }),

  listCategories: (params: Record<string, unknown>) => get<ListResult<CategoryRow>>('/category/index', params),
  getCategory: (id: number) => get<{ row: CategoryRow }>('/category/edit', { id }),
  addCategory: (row: CategoryPayload) => post<{ id: number }>('/category/add', { row }),
  editCategory: (id: number, row: CategoryPayload) => post<{ id: number }>(`/category/edit?id=${id}`, { row }),
  delCategories: (ids: number[]) => post('/category/del', { ids }),
  multiCategories: (ids: number[], params: string) => post('/category/multi', { ids, params }),
  selectCategories: (params: Record<string, unknown>) => get<ListResult<CategoryRow>>('/category/selectpage', params),

  wipeCache: (type: string) => post('/ajax/wipecache', { type })
}
