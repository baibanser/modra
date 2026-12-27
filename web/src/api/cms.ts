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

export interface CmsModel {
  id: number
  name: string
  table: string
  fields: string
  channeltpl: string
  listtpl: string
  showtpl: string
  createtime?: string
  updatetime?: string
  setting?: string
}

export interface CmsField {
  id: number
  source: string
  source_id: number
  name: string
  type: string
  title: string
  content: string
  filterlist: string
  defaultvalue: string
  rule: string
  msg: string
  ok: string
  tip: string
  decimals: number
  length: number
  minimum: number
  maximum: number
  extend: string
  setting: string
  favisible: string
  weigh: number
  createtime?: string
  updatetime?: string
  isorder: number
  iscontribute: number
  isfilter: number
  ispublic: number
  status: string
  issystem?: boolean
  options?: { value: string; title: string }[]
}

export interface FieldPayload {
  id?: number
  source?: string
  source_id?: number
  name: string
  type: string
  title: string
  content: string
  filterlist: string
  defaultvalue: string
  rule: string
  msg: string
  ok: string
  tip: string
  decimals: number
  length: number
  minimum: number
  maximum: number
  extend: string
  setting: string
  favisible: string
  weigh: number
  isorder: number
  iscontribute: number
  isfilter: number
  ispublic: number
  status: string
}

export interface CmsChannel {
  id: number
  type: string
  model_id: number
  parent_id: number
  name: string
  image: string
  flag: string
  seotitle: string
  keywords: string
  description: string
  diyname: string
  outlink: string
  linktype: string
  linkid: number
  items: number
  weigh: number
  channeltpl: string
  listtpl: string
  showtpl: string
  pagesize: number
  vip: number
  listtype: number
  iscontribute: number
  isnav: number
  isnewtab: number
  createtime?: string
  updatetime?: string
  status: string
  model_name?: string
  children?: CmsChannel[]
}

export interface ChannelPayload {
  id?: number
  type: string
  model_id: number
  parent_id: number
  name: string
  image: string
  flag: string
  seotitle: string
  keywords: string
  description: string
  diyname: string
  outlink: string
  linktype: string
  linkid: number
  weigh: number
  channeltpl: string
  listtpl: string
  showtpl: string
  pagesize: number
  iscontribute: number
  isnav: number
  isnewtab: number
  status: string
}

export interface ChannelAdminRow {
  id: number
  username: string
  nickname: string
  channel_ids: string
  count: number
}

export interface ArchiveRow {
  id: number
  title: string
  channel_id: number
  model_id: number
  channel_name?: string
  model_name?: string
  status: string
  status_text?: string
  weigh: number
  tags: string
  flag: string
  publishtime?: string
  createtime?: string
  deletetime?: string
  [key: string]: any
}

export interface ArchivePayload {
  id?: number
  channel_id: number
  channel_ids?: string
  special_ids?: string
  title: string
  flag: string
  style?: string
  image: string
  images: string
  seotitle: string
  keywords: string
  description: string
  tags: string
  weigh: number
  diyname: string
  outlink: string
  memo?: string
  status: string
  publishtime: string
  iscomment: number
  isguest: number
  content: string
  fields: Record<string, unknown>
}

export interface CmsTag {
  id: number
  name: string
  nums: number
  seotitle: string
  keywords: string
  description: string
  views: number
  autolink: number
  status: string
  createtime?: string
  updatetime?: string
}

export interface TagPayload {
  id?: number
  name: string
  seotitle: string
  keywords: string
  description: string
  autolink: number
  status: string
}

export interface CmsConfigGroup {
  name: string
  title: string
  list: {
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
  }[]
}

export interface ChannelSelectOption {
  id: number
  parent_id: number
  name: string
  type: string
  model_id: number
  disabled: boolean
}


export interface CmsPage {
  id: number
  category_id: number
  admin_id?: number
  type: string
  title: string
  seotitle: string
  keywords: string
  description: string
  flag: string
  image: string
  content?: string
  icon: string
  views?: number
  diyname: string
  showtpl: string
  weigh: number
  status: string
  createtime?: string
  updatetime?: string
  deletetime?: string
}

export interface PagePayload {
  id?: number
  category_id: number
  type: string
  title: string
  seotitle: string
  keywords: string
  description: string
  flag: string
  image: string
  content: string
  icon: string
  diyname: string
  showtpl: string
  weigh: number
  status: string
}

export interface CmsSpecial {
  id: number
  title: string
  tag_ids: string
  flag: string
  label: string
  image: string
  banner: string
  diyname: string
  seotitle: string
  keywords: string
  description: string
  intro: string
  views?: number
  template: string
  status: string
  createtime?: string
  updatetime?: string
  deletetime?: string
}

export interface SpecialPayload {
  id?: number
  title: string
  tag_ids: string
  flag: string
  label: string
  image: string
  banner: string
  diyname: string
  seotitle: string
  keywords: string
  description: string
  intro: string
  template: string
  status: string
}

export interface CmsBlock {
  id: number
  type: string
  name: string
  title: string
  image: string
  url: string
  content?: string
  weigh: number
  begintime: string
  endtime: string
  status: string
  createtime?: string
  updatetime?: string
}

export interface BlockPayload {
  id?: number
  type: string
  name: string
  title: string
  image: string
  url: string
  content: string
  weigh: number
  begintime: string
  endtime: string
  status: string
}

export interface CmsSearchLog {
  id: number
  keywords: string
  nums: number
  createtime: string
  status: string
}

export interface SelectItem {
  id: number
  title?: string
  name?: string
  diyname?: string
  status?: string
}

export const cmsApi = {
  // 模型
  listModels: (params?: Record<string, unknown>) => get<ListResult<CmsModel>>('/cms/modelx/index', params),
  addModel: (row: Record<string, unknown>) => post('/cms/modelx/add', { row }),
  editModel: (id: number, row: Record<string, unknown>) => post('/cms/modelx/edit', { id, row }),
  getModel: (id: number) => get<{ row: CmsModel }>('/cms/modelx/edit', { id }),
  deleteModels: (ids: number[], dropTable = false) => post('/cms/modelx/del', { ids, drop_table: dropTable }),
  multiModels: (ids: number[], params: string) => post('/cms/modelx/multi', { ids, params }),
  duplicateModel: (id: number, row: Record<string, unknown>) => post<{ id: number }>('/cms/modelx/duplicate', { id, row }),

  // 字段
  listFields: (params: Record<string, unknown>) => get<ListResult<CmsField>>('/cms/fields/index', params),
  getField: (id: number) => get<{ row: CmsField }>('/cms/fields/edit', { id }),
  addField: (row: FieldPayload) => post('/cms/fields/add', { row }),
  editField: (id: number, row: FieldPayload) => post('/cms/fields/edit', { id, row }),
  deleteFields: (ids: number[]) => post('/cms/fields/del', { ids }),
  duplicateField: (id: number) => post('/cms/fields/duplicate', { id }),
  fieldRules: () => get<{ rules: { name: string; title: string }[]; types: { type: string; title: string }[] }>('/cms/fields/rulelist'),

  // 栏目
  listChannels: (params?: Record<string, unknown>) => get<ListResult<CmsChannel>>('/cms/channel/index', params),
  getChannel: (id: number) => get<{ row: CmsChannel }>('/cms/channel/edit', { id }),
  addChannel: (row: ChannelPayload) => post<{ id: number }>('/cms/channel/add', { row }),
  editChannel: (id: number, row: ChannelPayload) => post('/cms/channel/edit', { id, row }),
  deleteChannels: (ids: number[]) => post('/cms/channel/del', { ids }),
  multiChannels: (ids: number[], params: string) => post('/cms/channel/multi', { ids, params }),
  channelAdmin: (adminId?: number) =>
    get<{ admins: ChannelAdminRow[]; channels: CmsChannel[]; selected: number[] }>('/cms/channel/admin', adminId ? { admin_id: adminId } : undefined),
  saveChannelAdmin: (adminId: number, channelIds: number[]) => post('/cms/channel/admin', { admin_id: adminId, channel_ids: channelIds }),
  removeChannelAdmin: (adminIds: number[]) => post('/cms/channel/admin', { act: 'remove', admin_ids: adminIds }),
  channelSelectPage: (params?: Record<string, unknown>) => get<ListResult<ChannelSelectOption & { name: string }>>('/cms/channel/selectpage', params),

  // 内容
  listArchives: (params?: Record<string, unknown>) => get<ListResult<ArchiveRow>>('/cms/archives/index', params),
  recycleArchives: (params?: Record<string, unknown>) => get<ListResult<ArchiveRow>>('/cms/archives/recyclebin', params),
  addArchive: (row: ArchivePayload) => post<{ id: number }>('/cms/archives/add', { row }),
  editArchive: (id: number, row: ArchivePayload) => post('/cms/archives/edit', { id, row }),
  getArchive: (id: number) => get<{ row: ArchiveRow & { content: string; fields: Record<string, unknown> }; fields: CmsField[] }>('/cms/archives/edit', { id }),
  deleteArchives: (ids: number[]) => post('/cms/archives/del', { ids }),
  restoreArchives: (ids: number[]) => post('/cms/archives/restore', { ids }),
  destroyArchives: (ids: number[]) => post('/cms/archives/destroy', { ids }),
  multiArchives: (ids: number[], params: string) => post('/cms/archives/multi', { ids, params }),
  moveArchives: (ids: number[], channelId: number) => post('/cms/archives/move', { ids, channel_id: channelId }),
  copyArchives: (ids: number[]) => post<{ ids: number[] }>('/cms/archives/copy', { ids }),
  setArchivesTags: (ids: number[], tags: string) => post('/cms/archives/tags', { ids, tags }),
  setArchivesSpecial: (ids: number[], specialIds: string) => post('/cms/archives/special', { ids, special_ids: specialIds }),
  setArchivesFlag: (ids: number[], flag: string) => post('/cms/archives/flag', { ids, flag }),
  channelModelInfo: (channelId: number) =>
    get<{ channel: CmsChannel; model: CmsModel | null; fields: CmsField[] }>('/cms/archives/get_channel_model_info', { channel_id: channelId }),
  archiveSuggestion: (params?: Record<string, unknown>) => get<{ id: number; title: string }[]>('/cms/archives/suggestion', params),

  // 标签
  listTags: (params?: Record<string, unknown>) => get<ListResult<CmsTag>>('/cms/tag/index', params),
  addTag: (row: TagPayload) => post('/cms/tag/add', { row }),
  editTag: (id: number, row: TagPayload) => post('/cms/tag/edit', { id, row }),
  deleteTags: (ids: number[]) => post('/cms/tag/del', { ids }),
  multiTags: (ids: number[], params: string) => post('/cms/tag/multi', { ids, params }),
  tagSelectPage: (params?: Record<string, unknown>) => get<ListResult<{ id: number; name: string; nums: number }>>('/cms/tag/selectpage', params),
  tagAutocomplete: (q: string) => get<{ list: { id: number; name: string; nums: number }[] }>('/cms/tag/autocomplete', { q }),


  // P2 单页
  listPages: (params?: Record<string, unknown>) => get<ListResult<CmsPage>>('/cms/page/index', params),
  recyclePages: (params?: Record<string, unknown>) => get<ListResult<CmsPage>>('/cms/page/recyclebin', params),
  getPage: (id: number) => get<{ row: CmsPage }>('/cms/page/edit', { id }),
  addPage: (row: PagePayload) => post<{ id: number }>('/cms/page/add', { row }),
  editPage: (id: number, row: PagePayload) => post('/cms/page/edit', { id, row }),
  deletePages: (ids: number[]) => post('/cms/page/del', { ids }),
  restorePages: (ids: number[]) => post('/cms/page/restore', { ids }),
  destroyPages: (ids: number[]) => post('/cms/page/destroy', { ids }),
  multiPages: (ids: number[], params: string) => post('/cms/page/multi', { ids, params }),
  pageSelect: (keyword = '') => get<{ list: SelectItem[] }>('/cms/page/select', { keyword }),

  // P2 专题
  listSpecials: (params?: Record<string, unknown>) => get<ListResult<CmsSpecial>>('/cms/special/index', params),
  recycleSpecials: (params?: Record<string, unknown>) => get<ListResult<CmsSpecial>>('/cms/special/recyclebin', params),
  getSpecial: (id: number) => get<{ row: CmsSpecial }>('/cms/special/edit', { id }),
  addSpecial: (row: SpecialPayload) => post<{ id: number }>('/cms/special/add', { row }),
  editSpecial: (id: number, row: SpecialPayload) => post('/cms/special/edit', { id, row }),
  deleteSpecials: (ids: number[]) => post('/cms/special/del', { ids }),
  restoreSpecials: (ids: number[]) => post('/cms/special/restore', { ids }),
  destroySpecials: (ids: number[]) => post('/cms/special/destroy', { ids }),
  multiSpecials: (ids: number[], params: string) => post('/cms/special/multi', { ids, params }),
  specialSelect: (keyword = '') => get<{ list: SelectItem[] }>('/cms/special/select', { keyword }),

  // P2 区块
  listBlocks: (params?: Record<string, unknown>) => get<ListResult<CmsBlock>>('/cms/block/index', params),
  getBlock: (id: number) => get<{ row: CmsBlock }>('/cms/block/edit', { id }),
  addBlock: (row: BlockPayload) => post<{ id: number }>('/cms/block/add', { row }),
  editBlock: (id: number, row: BlockPayload) => post('/cms/block/edit', { id, row }),
  deleteBlocks: (ids: number[]) => post('/cms/block/del', { ids }),
  multiBlocks: (ids: number[], params: string) => post('/cms/block/multi', { ids, params }),
  blockTypes: () => get<{ list: string[] }>('/cms/block/selectpage_type'),

  // P2 搜索记录
  listSearchLogs: (params?: Record<string, unknown>) => get<ListResult<CmsSearchLog>>('/cms/search_log/index', params),
  deleteSearchLogs: (ids: number[]) => post('/cms/search_log/del', { ids }),
  clearSearchLogs: () => post('/cms/search_log/clear'),

  // 配置
  configIndex: () => get<{ groups: CmsConfigGroup[] }>('/cms/config/index'),
  saveConfig: (row: Record<string, string>) => post('/cms/config/index', { row }),
  clearConfig: () => post('/cms/config/clear'),

  // 辅助
  ajaxFields: (params: Record<string, unknown>) =>
    get<{ fields: CmsField[] }>('/cms/ajax/get_fields_list', params),
  ajaxFieldsHtml: (modelId: number) => get<{ fields: CmsField[] }>('/cms/ajax/get_fields_html', { model_id: modelId }),
  titlePinyin: (title: string) => get<{ py: string; pinyin: string }>('/cms/ajax/get_title_pinyin', { title }),
  templateList: () => get<Record<string, string[]>>('/cms/ajax/get_template_list'),
  checkElement: (params: Record<string, unknown>) =>
    get<{ available: boolean }>('/cms/ajax/check_element_available', params)
}

export default cmsApi
