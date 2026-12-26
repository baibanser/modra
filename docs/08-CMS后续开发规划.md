# CMS 后续开发规划（P2 内容闭环与前台完善）

> 状态：规划稿
> 前置文档：`docs/07-CMS内容管理移植规划.md`
> 规划基线：当前代码已完成 CMS 后台 P1（模型/字段/栏目/内容/标签/配置）、公共只读层 `app/common/cms/front.go`、公开 API `/api/v1/cms/*`、SSR 伪静态前台 `app/index`（首页/栏目/详情/标签/搜索/404）。
> 结论先行：后续按 **Phase A 后台 P2 内容类型 → Phase B 前台/API P2 闭环 → Phase C SEO/搜索/缓存/运维质量 → Phase D 按需扩展** 推进。继续裁剪前台投稿、评论、支付、VIP、会员中心，不做 ThinkPHP 模板/taglib 兼容。

---

## 1. 现状基线

### 1.1 已完成

| 模块 | 现状 |
| --- | --- |
| 后台 P1 | `app/admin/controller/cms`：模型、字段、栏目（含授权）、内容（回收站/移动/复制/标签/专题/状态）、标签、站点配置；`app/common/cms` 负责领域逻辑与动态 DDL |
| 公开只读层 | `app/common/cms/front.go`：公开 DTO、可见性硬过滤、栏目树、内容分页/筛选/详情/上一篇下一篇、标签、搜索词统计、浏览量、HTML 清洗（bluemonday）、伪静态 URL 生成 |
| 公开 API | `app/api`：`/api/v1/cms/site`、`/channels`、`/channels/{slug}`、`/archives`、`/archives/{id}`、`/tags`、`/search`；沿用 RiseGo `{code:"ok",message,data}` 包络 |
| 前台 SSR | `app/index` + `view/cms/*`：`/`、`/index.html`、`/c/{slug}.html`、`/c/{slug}/{page}.html`、`/article/{id}.html`、`/tag/{name}.html`、`/tag/{name}/{page}.html`、`/search.html`；静态资源 `/cms-assets`；未匹配路径 HTML 404（API/后台仍 JSON） |
| 配置 | `cms_config` 仅保留 6 项：`sitename/sitelogo/title/keywords/description/channelallocate`；审核/投稿/评论/伪静态/主题/缓存等配置已裁剪并由迁移 0015 清理 |
| 其他已落地 | `publish` 时间窗过滤（草稿/隐藏/下架/未来发布时间不可见）、栏目隐藏父链不可见、外链协议校验、旧 `/index` 301、`views` 自增、`cms_search_log` 写入、迁移 0001–0015 |

### 1.2 当前缺口

1. **内容类型缺口**：`cms_page`（单页）、`cms_special`（专题）、`cms_block`（区块）、`cms_search_log`（搜索记录）只有数据表，没有后台管理控制器、页面、权限节点和公开 API/前台页面。
2. **栏目 `type=page`**：当前前台只显示“单页内容暂未启用”占位；后台栏目表单尚未暴露“绑定单页”选择（底层已有 `cms_channel.linktype/linkid` 语义，`GetPageContent` 已按 `linkid` 查询）。
3. **P2 字段来源**：`validFieldSource` 目前只开放 `model/archives/channel`；`page/special/block` 的字段来源需随 P2 开放（`SourceTable` 已支持对应固定表）。
4. **SEO/搜索/运维**：无 sitemap/robots；搜索目前为 `ILIKE` 无 trigram 索引；前台无缓存层；缺 `cms:schema-check` 等维护命令；前台遗留占位文件与文档未清理。
5. **测试**：已有公共只读层/API/Index 服务集成测试与手工 HTTP 冒烟，但缺 P2 后台/前台自动化测试与页面模板路由级自动化测试。

### 1.3 明确不做

| 项 | 说明 |
| --- | --- |
| 前台会员投稿/会员中心 | 项目定位不支持 |
| 文章/单页评论、评论审核、评论开关 | 项目定位不支持，`cms_comment` 及 comment 字段保留结构但不做 UI/API；不新增评论相关配置与权限节点 |
| 收藏、订单、支付、VIP、打赏、积分分成 | 依赖支付/会员资金体系，已裁剪 |
| 自定义表单 `cms_diyform`/`cms_diydata` | 与“无前台会员提交”定位冲突，放入 Phase D 按需评估 |
| 自动链接 `cms_autolink`、蜘蛛访问日志 `cms_spider_log`、会员消息/友链/导航后台 | 配置已裁剪、缺少数据来源/产品需求，仅保留表；如后续恢复需求再单独立项（`cms_search_log` 例外，因搜索已写入） |
| ThinkPHP 模板、taglib、Builder、`/index` 旧 URL 兼容 | 不兼容，前台统一 SSR `.html` 伪静态 |

---

## 2. 总体路线图

| 阶段 | 目标 | 主要内容 | 预估 |
| --- | --- | --- | --- |
| **Phase A** | 后台 P2 内容类型闭环 | 单页、专题、区块、搜索记录管理页 + 菜单权限 + 种子 + 测试 | 8–12 人日 |
| **Phase B** | 前台/API 消费 P2 数据 | pages/specials/blocks 公开查询与 API、伪静态页面、栏目单页绑定、首页/频道区块位、模板与测试 | 6–10 人日 |
| **Phase C** | 体验与运维质量 | sitemap/robots、canonical/301、搜索索引、缓存失效、`cms:schema-check`、清理与文档补齐 | 4–8 人日 |
| **Phase D** | 按需扩展 | MySQL 导入工具、演示数据命令、自定义表单、全文检索增强等 | 按需 |

依赖关系：A 为 B 的数据管理前提；B 依赖 A 的表字段/权限约定；C 可在 A/B 后独立推进，其中缓存需等 A/B 写入口稳定；D 最后评估。

---

## 3. Phase A：后台 P2 内容类型

### 3.1 单页管理 `cms_page`

**数据与规则**
- 表已有：`id,category_id,admin_id,type,title,seotitle,keywords,description,flag,image,content,icon,views,likes,dislikes,comments,diyname,showtpl,parsetpl,createtime,updatetime,deletetime,weigh,status`。
- 管理字段：`title`（必填）、`diyname`（唯一、非空时校验）、`type`/`category_id`（可结构化选择，`category` 或轻量分类字典）、`flag`、`image`、`seotitle/keywords/description`、`content`（`FaEditor`）、`showtpl`（仅保存展示名，前台不按 PHP 模板名解析）、`weigh`、`status`。
- **不暴露** `iscomment/parsetpl` 等与已裁剪功能无关的项；`parsetpl` 固定入库为 0；`iscomment/likes/dislikes/comments/views` 只作为历史字段保留，`views` 由前台详情累加。
- 软删除回收站：`deletetime`，支持还原、真实删除；`diyname` 唯一性按“非空唯一”校验。
- 公共字段不在单页表单直接编辑：`admin_id/createtime/updatetime` 由服务写入。

**后端落点**
- `app/common/cms/page_service.go`：后台列表（复用 `query.Build` 白名单：id/title/diyname/status/weigh/createtime）、详情、增改、批量（status/weigh）、软删/还原/真实删除、`ElementAvailable` 校验（`cms_page.diyname` 已在 0014 有部分唯一索引）。
- `app/admin/controller/cms/page.go`：`index|add|edit|del|multi|recyclebin|restore|destroy|select|check_element_available`（`select` 返回下拉数据，`check_element_available` 校验 diyname）。
- 路由注册 `app/admin/mount_cms.go`；权限动作按现有 `menu_service.go` 的 `noNeedRight`/`cmsNodeAliases` 约定处理（`check_element_available` 映射到 `cms/page/index` 或独立权限节点）。

**前端**
- `web/src/views/cms/page/index.vue`：`FaTable` + 搜索 + 批量状态/权重 + 回收站切换 + 新增/编辑弹窗。
- `web/src/views/cms/page/PageForm.vue`：标题、自定义名称、类型/分类、图片 `FaUpload`、SEO、正文 `FaEditor`、权重、状态。

### 3.2 专题管理 `cms_special`

**数据与规则**
- 表已有：`id,admin_id,title,tag_ids,flag,label,image,banner,diyname,seotitle,keywords,description,intro,views,comments,iscomment,createtime,updatetime,deletetime,template,status`。
- 表单字段：`title`、`diyname`（唯一校验）、`seotitle/keywords/description/intro`、`image/banner`、`label/flag`、`template`、`status`，**不暴露**评论/`iscomment` 项。
- `tag_ids`：使用标签多选（复用标签下拉/选择器），保存为校验后的逗号 ID；与内容 `special_ids` 的关联沿用现有 `POST /cms/archives/special`（批量设置专题）机制；专题页面关联内容列表现行 `special_ids` 字段筛选。
- 软删/还原/真实删除；`diyname` 非空唯一（0014 已建部分唯一索引）。

**后端落点**
- `app/common/cms/special_service.go`：列表/详情/增改/批量（status）/回收站/`tag_ids` 校验；专题关联内容查看（按 `special_ids` 包含专题 ID 过滤）。
- `app/admin/controller/cms/special.go`：`index|add|edit|del|multi|recyclebin|restore|destroy|check_element_available`；可增加 `select` 供内容管理选择专题。
- 在现有 `ArchiveList` 增加按 `special_id` 过滤能力（工具栏/专题详情关联内容使用），等价条件 `$id = ANY(string_to_array("special_ids", ','))`，注意数值化与索引策略。

**前端**
- `views/cms/special/index.vue` + `SpecialForm.vue`；专题编辑页可展示/跳转关联内容（优先用已有“内容管理按专题筛选”，不在本期新增复杂拖拽关联器）。

### 3.3 区块管理 `cms_block`

**数据与规则**
- 表已有：`id,type,name,title,image,url,content,parsetpl,weigh,createtime,updatetime,begintime,endtime,status`。
- 表单：`type`（文本/预设类型，建议固定建议值如 `banner`/`notice`/`ad`/`html`/`links`，允许自定义）、`name`（区块位标识，非空唯一部分索引已存在）、`title`、`image`、`url`、`content`、`weigh`、`begintime/endtime`、`status`。
- 时间窗：仅 `status='normal'` 且 (`begintime IS NULL OR begintime<=now()`) 且 (`endtime IS NULL OR endtime>=now()`) 的区块对前台可见。
- `content` 前台按干净 HTML 渲染：服务端清洗后输出；**默认不解析模板/不执行脚本**（`parsetpl` 固定 0 或忽略），避免后台区块成为任意 JS 注入点。若未来需要广告脚本/嵌入视频，需单独立项“可信区块白名单”，并提供单独权限节点。

**后端落点**
- `app/common/cms/block_service.go`：CRUD/批量/时间窗校验/`selectpage_type`（去重类型列表）。
- `app/admin/controller/cms/block.go`：`index|add|edit|del|multi|recyclebin?（可选，先软删）|restore|destroy|selectpage_type`。
- 路由注册、权限节点、测试。

### 3.4 搜索记录 `cms_search_log`

- 当前前台搜索已写入 `cms_search_log`（`keywords` 唯一，`nums` 累加，`createtime` 更新，`status` 默认 hidden）。
- 后台仅需只读/清理：列表（关键词、次数、时间排序；支持搜索）、批量删除、清空/删除单条；不做 add/edit。
- 后端 `search_log_service.go` + `controller/cms/search_log.go`；路由 `index|del|multi|clear`；权限节点 `cms/search_log/index|del|multi`。
- 前端 `views/cms/search_log/index.vue`。
- 与 `status` 字段：可保留不展示或展示为默认状态，不新增“审核”语义。

### 3.5 菜单权限种子与模块接线

- `database/seeders/cms_rules.go`：当前 CMS 规则 39 条，最大 ID **125**；P2 新节点从 **126** 起顺延，或改用 `max(id)+1`/`RETURNING` 回填父节点；新增节点：
  - `cms/page` 及其 `index/add/edit/del/multi/recyclebin/restore/destroy/select`（按实际控制器动作生成）
  - `cms/special` 及其 `index/add/edit/del/multi/recyclebin/restore/destroy`
  - `cms/block` 及其 `index/add/edit/del/multi/selectpage_type`
  - `cms/search_log` 及其 `index/del/multi/clear`
  - 顶级 `cms` 下挂菜单权重按现有 `weigh` 递减顺序排（当前 config 22 / channel 20 / archives 19 / modelx 18 / tag 17；page 15、block 16、special 14、search_log 13 等可沿用原插件权重）。
- 提醒：种子写入是 `ON CONFLICT DO NOTHING`，务必在种子测试中校验 P2 节点按 `name` 全部可查、父节点存在、无 ID 冲突；`seeders_integration_test.go` 的 `CMSRules` 数量同步更新。
- `app/admin/service/menu_service.go`：更新 `noNeedRight`/`cmsNodeAliases`（例如 `cms/page/select` 映射查看节点、`cms/block/selectpage_type` 映射查看节点、`cms/search_log/clear` 映射 `cms/search_log/del` 等），禁止把写动作放入 `noNeedRight`。
- `app/admin/mount_cms.go`：注册 P2 组路由。
- 后台测试：每个控制器动作的权限/参数/软删/唯一校验集成测试；种子幂等与数量测试同步。

### 3.6 P2 字段来源开放

- `app/common/cms/field_service.go`：`validFieldSource` 扩展 `SourcePage/SourceSpecial/SourceBlock`（`SourceTable` 已支持）；`app/admin/controller/cms/fields.go` 允许传入对应来源。
- 动态 DDL 仍走 `SchemaService`：这些来源直接修改固定表；`cms_page` 已有 `content` 列，字段名冲突校验沿用现有规则。
- 模型管理页“字段管理”入口可增加单页/专题/区块主表自定义字段入口（后续可选，不阻塞 P2 CRUD）。
- 页面表单可渲染对应来源字段描述（与 archives 的 `ArchiveFormFields` 类似，新增 `PageFormFields` 等）。

### Phase A 验收

- 管理员不写代码即可新增/编辑/删除（含回收站/还原/真实删除）单页、专题、区块，搜索记录可查看/清理。
- 权限节点生效：非授权管理员不能访问未授权后台动作；种子幂等，规则数与父节点测试通过。
- 不出现评论/投稿/支付相关入口与配置项。

---

## 4. Phase B：前台 API 与 SSR P2 闭环

### 4.1 公共只读层 `app/common/cms/front.go` 扩展

- 新增公开 DTO 与查询：
  - `PublicPageBySlug(ctx, slug)` / `PublicPages(ctx)`：仅 `deletetime IS NULL && status='normal'`，`content` 经 `SanitizeHTML`，返回 `FrontPage`（id/title/diyname/SEO/content/summary/视图等）。
  - `PublicSpecials(ctx)` / `PublicSpecialBySlug(ctx, slug)`：仅可见 status/deletetime；返回 `FrontSpecial`；关联内容查询按 `special_ids` 过滤可见内容。
  - `PublicBlocks(ctx, filter)`：参数 `type`/`name`/`limit`；硬过滤状态与时间窗；`content` 清洗；返回 `FrontBlock`。
  - `FrontChannel` 增加 `type=page` 关联单页查询：按现有 `cms_channel.type='page'` + `cms_channel.linkid = cms_page.id`（与后台 `GetPageContent` 约定一致），返回 `Page *FrontPage`（外链仍走 `outlink` 校验；避免暴露后台 `linkid` 内部字段或仅返回公开 page 对象）。
  - `FrontArchiveDetail` 可选输出 `specials`（该内容所属专题的公开引用列表），用于详情页专题链接；`PublicArchives` 支持 `SpecialSlug` 过滤（供专题详情/列表复用）。
  - 文章详情/专题/页面浏览量：新增 `IncrementPageViews`/`IncrementSpecialViews`（仅前台 SSR 调用，API 保持只读）。
- 公共可见性统一约束在 `front.go`：新增类型同样只返回 normal/未删除/时间窗内数据；不可见一律 `errs.ErrNotFound`。

### 4.2 API 扩展（`/api/v1/cms/*`）

沿用现有 `{code:"ok",message,data}` 包络与错误映射：

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/v1/cms/pages` | 可见单页列表（轻量：id/title/diyname/url），可选 |
| GET | `/api/v1/cms/pages/{slug}` | 单页详情（清洗后的 content、SEO） |
| GET | `/api/v1/cms/specials` | 可见专题列表（分页/limit） |
| GET | `/api/v1/cms/specials/{slug}` | 专题详情（SEO/封面/标签/关联内容分页参数） |
| GET | `/api/v1/cms/blocks` | 按 `type`/`name` 查询有效区块（仅清洗后的安全 HTML） |
| GET | `/api/v1/cms/archives?special={slug}` | 现有内容列表增加专题过滤 |
| GET | `/api/v1/cms/channels/{slug}` | `type=page` 栏目返回 `page` 对象；`type=link` 返回校验后的 `outlink` 等公开字段 |

- 对应 `app/api/service/cms_service.go`、`controller/cms.go`、`routes/cms.go` 增量；路由无认证、只读。
- 单元/集成测试补充：隐藏/删除/未来时间窗过滤、非可见 `diyname` 404、区块时间窗、专题关联内容分页、HTML 清洗与不泄漏内部字段。

### 4.3 前台 Index 扩展（全部 `.html` 伪静态）

新增/补齐路由（`app/index/routes/cms.go`）：

| 路由 | 页面 |
| --- | --- |
| `/page/{slug}.html` | 单页详情（标题/正文/出入链接/SEO） |
| `/special/{slug}.html` | 专题详情首页（封面/介绍/关联内容分页） |
| `/special/{slug}/{page}.html` | 专题内容分页 |
| `/c/{slug}.html`（`type=page` 栏目） | 渲染该栏目 `linkid` 绑定的单页内容；未绑定或不可见返回 404/占位提示 |
| `/c/{slug}/{page}.html`（`type=page`） | 单页无分页，301 到 `/c/{slug}.html` 或 404（建议 301 首条） |

页面与模板改造：
- 新增 `view/cms/page.html`、`view/cms/special.html`；扩展 `home.html`、`channel.html`、`archive.html` 的区块位与专题/单页链接。
- 区块渲染：由 index service 预加载指定区块位数据（按 `type`/`name` 约定，例如 `home_banner`、`home_notice`、`channel_sidebar`、`special_banner`、`archive_bottom`），模板遍历渲染；不在模板层直接查询 DB，也不允许从数据库读取任意模板文件名。
- 后台栏目表单 `ChannelForm.vue` 增加“绑定单页”选择（`type=page` 时显示；由 `cms/page/select` 提供）；`cms_channel.linktype/linkid` 保持 `page` + page id 约定；保存时服务层校验单页存在且 `page` 类型才允许绑定。
- `ShowTpl/ListTpl/ChannelTpl/Template` 字段统一视为后台元信息，不在前台按路径加载任意模板文件；如未来需要模板切换，再设计 `view/cms/themes/` 白名单映射。
- 专题详情浏览量/单页浏览量自增（同 archive 约定：SSR 自增、API 不自增）；专题/单页详情走同一 HTML 404/错误渲染 helper。

### 4.4 前台导航与关联入口

- 顶部导航保持栏目树；单页可作为特殊栏目 `type=page` 进入导航，也可在模板页脚/侧栏增加“单页列表/专题列表”区（按需，不新增配置项）。
- 专题页展示标签（`tag_ids` 关联的标签）及关联文章列表；文章详情展示所属专题链接（字段 `special_ids` 对应）。

### Phase B 验收

- 后台建单页/专题/区块 → 前台 `/page/*.html`、`/special/*.html`、栏目 `type=page`、区块位即时展示；API 同步返回。
- 隐藏/回收站/未开始或已过期区块不可见；HTML 内容无脚本/事件属性；分页 URL 全部 `.html`。
- 新增测试全部通过，前后端构建/类型检查通过，现有 P1 API/Index 无回归。

---

## 5. Phase C：SEO、搜索、缓存与运维质量

### 5.1 伪静态与 SEO 完整化

- `sitemap.xml`：动态输出可见首页、栏目（含分页？通常只首页与详情）、文章、标签、单页、专题（`/sitemap.xml` 仍为静态伪静态路径，不改用 `.html` 后缀约定，作为站点地图标准保留；在文档中明确例外）；可加 `/robots.txt` 指向 sitemap。
- canonical 与重复 URL 归一：
  - 首页 canonical `/`；`/index.html` 可 301 到 `/`（或 canonical `/`，二选一固定）。
  - 栏目第 1 页 `/c/slug/1.html` 301 到 `/c/slug.html`；分页 canonical 指向当前页。
  - 文章继续 `/article/{id}.html`；若后续支持 `/article/{diyname}.html`，必须 301 到 canonical 或反之，避免重复内容。
  - 搜索页 `<meta name="robots" content="noindex,follow">`。
- 文章/单页/专题 SEO 回退链：自有 `seotitle/keywords/description` → `title/name` → 站点配置；canonical 由 `front_links.go` 统一生成。

### 5.2 搜索增强

- 在数据量验证后新增迁移（`0016` 起）：为 `cms_archives` 的 `title/keywords/description/tags` 建 `pg_trgm` GIN 索引（项目已使用 trgm 模式，可复用 0008 风格）；必要时扩展搜索覆盖单页/专题（通过统一搜索接口返回类型与 URL）。
- 搜索排序策略：默认发布时间；可增加 `relevance`（按 `ts_rank` 或多次匹配权重）作为后续增强；当前先保持白名单排序。
- 搜索日志已是 `cms_search_log` 累加，Phase A 后台可查；后续可加“热门搜索”展示（按 `nums DESC`）。

### 5.3 前台缓存与 HTTP 优化

- 二期再引入可选公共读缓存（依赖 `cache.Store`）：缓存键建议 `cms:front:<version>:<site>:<channel/list>`，版本键由 CMS 写操作（内容保存/删除/栏目变更/标签/配置/页面/专题/区块）统一 `bump`；先做 Redis/内存同构实现与失效测试，不改变默认行为。
- HTTP 缓存：静态资源长缓存（当前 `/cms-assets`）、页面 `Cache-Control: no-cache` 保持或按需升级 ETag；保证后台保存后前台可见不因缓存滞后。
- 性能检查：文章/专题/页面详情单次查询次数与 N+1（导航/区块/标签/关联文章）检查；列表分页深分页上限与计数策略。

### 5.4 运维工具与清理

- 新增命令 `cms:schema-check`（`app/command`）：
  - 按 `cms_fields` 元数据核对物理列（模型表/archives/channel/page/special/block）存在性与类型，报告漂移；支持只读检查（默认）与显式修复缺列；不擅自删列。
- 可选 `cms:fix-counts`：重算 `cms_tag.nums`、`cms_channel.items`、`cms_archives.comments/views` 若有异常（先只读报告或修复）。
- 清理：
  - 删除已不再使用的 `app/index/controller/index.go` 占位页与 `view/index/index.html`（或保留但不再注册；建议清理避免误用）。
  - 更新 `docs/07-CMS内容管理移植规划.md` 中仍提到评论/审核/投稿/订单的 P2/P3 描述，使其与当前裁剪决策一致；如有 API 文档，补充 `/api/v1/cms/*` 接口清单与包络示例。
  - 更新 `database/seeders` 说明/测试中的规则数量注释。

### 5.5 测试与质量门禁

- 增加路由级 HTTP 测试（或集成测试启动 app + view 模板）：覆盖 `.html` 路由状态码、301/404、HTML 转义、清洗、分页链接、API 包络与隐藏内容。
- 回归范围：现有 `go test ./...`、`go test -tags integration -p 1 ./...`、`gofmt -l`、`go vet ./...`、`cd web && npm run typecheck && npm run build`、`npm run test:unit`。
- 文档同步：接口文档、数据库变更（若 0016 索引）、部署说明（缓存/静态目录）。

### Phase C 验收

- sitemap/robots 可访问且只含可见内容；重复 URL 归一规则生效。
- 搜索有索引支撑且无回归；缓存开关下后台保存后前台可见（失效测试通过）。
- `cms:schema-check` 能发现人为制造的列漂移并支持安全修复；无用占位文件/旧文档描述清理完成。

---

## 6. Phase D：按需扩展（不默认投入）

1. **自定义表单**：若产品重新需要前台提交，再评估 `cms_diyform` + `cms_diydata` 动态表、SchemaService 复用、提交校验与后台数据管理。
2. **旧数据迁移**：`cms:import-mysql`（MySQL → PostgreSQL，动态字段先建列再导数，映射 `cms_m_<table>`）。
3. **演示数据**：`cms:seed-demo`（从 `testdata.sql` 转换，默认不执行）。
4. **第三方搜索/敏感词**：仅在明确引入外部服务时评估，不做 Xunsearch/Meilisearch/百度 AI 兼容。
5. **模板主题系统**：如需要多套前台皮肤，先设计 `view/cms/themes/<name>` 白名单与配置项，再实现，不在当前 P2/P3 内。

---

## 7. 关键风险与待确认决策

| # | 事项 | 建议 |
| --- | --- | --- |
| 1 | 区块 `content` 是否允许脚本/iframe（广告、统计代码） | 默认 HTML 白名单清洗、不执行脚本；如确需可信脚本，设立独立“可信HTML”开关 + 超管权限，不做全局放开 |
| 2 | 单页与栏目的绑定字段 | 沿用 `cms_channel.linktype='page'` + `linkid=page.id`，与现有 `GetPageContent` 一致；后台表单明确“绑定单页” |
| 3 | 专题关联内容方式 | 复用 `cms_archives.special_ids`（现有 `archives/special` 批量动作），专题页按 `special_ids` 过滤；不新增第三张关联表 |
| 4 | 模板字段 `channeltpl/listtpl/showtpl/template/showtpl` | 仅保存展示，不按数据库值加载 Go 模板文件；防止任意路径/模板注入 |
| 5 | Phase C `pg_trgm` 索引迁移 | 先用实际数据量验证（`EXPLAIN`），再决定 0016 是否创建 GIN 索引 |
| 6 | 搜索覆盖范围 | Phase B 先保持文章搜索；是否纳入单页/专题/区块放在 Phase C 评估 |
| 7 | 种子规则 ID 冲突 | 当前 CMS 最大 125；P2 从 126 起，但建议统一种子测试校验 max(id)/父节点，防止后续人工加规则冲突 |
| 8 | 缓存开关 | 等 Phase A/B 所有写入口接入统一失效后再启用，避免脏读 |

---

## 8. 里程碑排期建议

| 里程碑 | 范围 | 验收重点 |
| --- | --- | --- |
| **M1**（Phase A） | 4 个后台模块 + 权限/种子 + 测试 | 单页/专题/区块/搜索记录 CRUD 与回收站完整，权限正确 |
| **M2**（Phase B） | 公共只读层 + API + SSR 页面 + 栏目绑定 | 后台新建类型→前台/API 全链路展示，`.html` 分页正确 |
| **M3**（Phase C） | SEO/sitemap、搜索索引、缓存、`cms:schema-check`、清理 | 运维可观测、前台质量与文档一致 |
| **M4**（可选） | Phase D 按需项 | 单独评审后再排期 |
