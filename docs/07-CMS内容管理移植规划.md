# CMS 内容管理移植规划（FastAdmin cms 2.4.3 basic → Modra 原生模块）

> 状态：规划稿（已按可行性评审修订；未改动任何代码）
> 输入：当前项目 `Modra`（Go 1.27 / RiseGo v2.0.2 / PostgreSQL 16 / Vue 3 + TS）、插件源码 `/Volumes/Development/123456/cms-2.4.3-basic`
> 结论先行：CMS 以**原生内置模块**落地（不引入插件机制），**功能等价重写**而非代码搬运；一期只做后台内容管理闭环，前台展示/会员投稿列后续阶段。

---

## 1. 结论摘要

1. **形态**：CMS 不做插件，直接作为 `admin` 模块下的 `cms` 子域；领域模型与服务下沉到 `app/common/cms`，供后续 `index`/`api` 复用，符合项目"admin/api/index → common 单向依赖"的边界。
2. **技术路线**：PHP/ThinkPHP + MySQL + bootstrap-table/layer 的前后端一体插件，改写为 Go 服务端 + Vue 3 SPA（复用现有 `Fa*` 组件与 FastAdmin 样式层），数据库改为 PostgreSQL 16。
3. **核心难点是"动态模型/动态字段"**：原插件通过运行时 `ALTER TABLE` 给主表加列、为每个模型建独立物理表。建议保留物理列方案，但把 DDL 收敛到唯一的 `SchemaService`（标识符白名单、类型映射、`pg_advisory_xact_lock` 串行化、事务内执行、操作审计），并明确模型表强制 `cms_m_` 前缀。
4. **规模**：原插件 20 张表、19 个后台控制器、102 个菜单/权限节点、78 项站点配置；依赖 `vip`、`xunsearch`/`meilisearch`、支付、百度 AI、通知等**未随包提供的付费/第三方能力**，规划中逐项裁剪或本地替代。
5. **分期**：P0 地基（表/种子/领域层/路由骨架）→ P1 核心内容链路（模型→字段→栏目→内容→标签，含动态字段与栏目授权）→ P2 运营模块（单页/专题/区块/评论/自动链接/日志/统计/配置页）→ P3 可选（自定义表单、前台只读 API、会员投稿等）。
6. **需要拍板的 9 个决策点**见 §11（范围、动态字段方案、模型表命名、Builder、付费依赖、配置存储、演示数据、字段管理入口、模型删除是否删表）。

---

## 2. 输入盘点

### 2.1 CMS 插件（cms 2.4.3 basic）

| 维度 | 现状 |
| --- | --- |
| 后台控制器（19） | Archives(649 行)、Fields(529)、Statistics(398)、Channel(351)、Ajax(318)、Page(208)、Diydata(156)、Comment(143)、Special(128)、Modelx(121)、Diyform(118)、Builder(109)、Block(105)、Tag(94)、Config(70)、Order(65)、SpiderLog(41)、SearchLog(35)、Autolink(30) |
| 数据表（20） | `cms_archives`、`cms_channel`、`cms_channel_admin`、`cms_model`、`cms_fields`、`cms_tag`、`cms_taggable`、`cms_special`、`cms_page`、`cms_block`、`cms_autolink`、`cms_comment`、`cms_diyform`、`cms_collection`、`cms_order`、`cms_message`、`cms_friendlink`、`cms_navigation`、`cms_search_log`、`cms_spider_log`；另加每模型动态表（演示：`cms_addonnews`/`cms_addonproduct`/`cms_addondownload`） |
| 菜单/权限节点（102） | 顶级 `cms` + 站点配置、统计控制台、栏目管理、内容管理、模型管理、字段管理（隐藏菜单）、标签、区块、单页、搜索记录、评论、自定义表单、表单数据、订单、专题、标签生成器、自动链接、蜘蛛来访 |
| 站点配置（78 项） | 7 个分组页签：全部/基础/缩略图/伪静态/审核/字典/其它；类型含 string、text、number、radio、checkbox、select、selects、image、array |
| 前台部分 | `index` 控制器（投稿 post/my/delete、收藏、评论、订单）、`taglib/Cms.php`（约 25 个模板标签）、`view/default/*.html` 模板、`library/Service.php`（806 行：过滤/排序/分页/缓存/自动内链/审核） |
| 外部依赖 | `vip` 插件（Channel.php 直接引用）、Xunsearch/Meilisearch、支付模块、百度 AI 内容审核、短信/公众号通知、敏感词库 `data/dict.json`(5.6MB)/`words.dic`、Hashids |

### 2.2 当前项目（Modra）

| 能力 | 现状（可直接复用） |
| --- | --- |
| 后台协议 | `/admin/api`，FastAdmin 包络 `{code,msg,data,url,wait}`；权限按 `auth_rule` 节点 + URL 路径判定（`AdminPerm`）；操作日志中间件 |
| 菜单/路由 | 菜单种子 → `/index/init` 返回菜单树 → 前端按 `views/<菜单 name>/index.vue` 动态注册路由（未实现落占位页） |
| 公共组件 | `FaTable`、`FaTree`/`FaTreeSelect`、`FaSelectPage`、`FaUpload`（含多图）、`FaEditor`（WangEditor）、`FaRegion`、`FaCommonSearch`、`FaExport`、`FaDialog`、`FaConfirm` 等 |
| 通用能力 | 查询引擎 `app/common/query`（白名单、操作符、`find_in_set` 已适配 PG）、附件/对象存储 `storage.Provider`（local/S3）、配置中心（多控件）、分类树、会员域、ECharts 仪表盘 |
| 迁移/种子 | `database/migrations/0001–0010`（14 表）+ `database/seeders`（74 条规则、角色组、配置、分类等，幂等） |
| 缺失项 | 无 addon/插件机制；无 CMS 相关表/路由/页面；`app/index` 仅有占位页 |

---

## 3. 范围与取舍

### 3.1 纳入范围（按阶段）

**P1 核心内容管理（必须）**

- 模型管理：`cms_model` CRUD、复制、批量；创建模型时建物理表；删除前校验栏目引用。删除模型默认只清理元数据与字段定义、**保留物理表**（对齐原插件 `beforeDelete/afterDelete`），仅当显式勾选“同时删除模型表”并二次确认时由 `SchemaService` DROP；模型 `table` 创建后不可编辑。
- 字段管理：`cms_fields` CRUD、复制、批量、规则列表；按字段类型对目标表做加列/改列/删列/改名；一期字段来源限定 `model`、`archives`、`channel`，`page`/`special`/`block` 随 P2 对应模块开放，`diyform` 随 P3。字段管理页在模型管理页内以全屏弹窗/面板承载（不注册独立菜单路由）。
- 栏目管理：无限级树、4 种类型（`channel` 频道页 / `list` 列表 / `page` 单页 / `link` 外链）、绑定模型、模板名、分页大小、导航显示、投稿开关、批量更新、栏目授权（`cms_channel_admin`）。
- 内容管理：按模型动态字段的列表/搜索/筛选/排序；添加/编辑（含富文本、组图、标签、专题、副栏目、SEO、权重、定时发布）；回收站（软删/还原/真实删除）；批量更新、移动栏目、复制、置顶标志、改标签、改专题；非超管按栏目范围过滤。
- 标签管理：CRUD、批量、自动维护 `nums` 与 `cms_taggable`；内容保存时同步标签。
- 站点配置页：仅保留裁剪后的配置项集合（基础信息 + 栏目授权，保存后清缓存）。
- 复用现有上传/附件/操作日志/权限体系；前端完成对应页面。

**P2 运营内容模块**

- 单页管理（`cms_page`，含分类/标志/模板/评论开关）、专题管理（`cms_special`，标签集合/模板/审核字段）、区块管理（`cms_block`，类型/时间窗/解析模板开关）。
- 评论审核（列表/编辑/删除/回收站/还原，审核状态）。
- 自动链接（`cms_autolink`）、搜索记录（`cms_search_log`）、蜘蛛来访（`cms_spider_log`）。
- 统计控制台（发文/订单/会员统计，复用 ECharts；订单相关图表在裁剪支付后降级为内容与会员维度）。
- 站点配置清理（仅保留站点基础信息与栏目授权；原审核/投稿/评论/伪静态/缓存/字典等配置随功能裁剪一并移除）。

**P3 可选/后续**

- 自定义表单（`cms_diyform`/`cms_diydata`，动态建表，机制同模型字段）。
- 后台补齐 `cms_message`/`cms_friendlink`/`cms_navigation` 管理页（原插件无后台控制器，仅前台/会员提交）。
- 前台只读 API（`/api/v1/cms/*`：栏目树、内容列表/详情、标签、专题、单页、区块），供 Vue 前台或第三方消费。
- 会员中心：投稿、我的文章、收藏、评论、订单（依赖前台展示与会员体系）。
- 数据导入命令 `cms:import-mysql`（MySQL 旧站 → PG，含动态字段先建列再导数）。

### 3.2 明确裁剪（不移植）

| 项 | 原因 / 替代 |
| --- | --- |
| ThinkPHP 模板引擎、`view/default/*.html`、`taglib/Cms.php` | Go 无法直接运行；不做模板兼容层。前台展示改为 Vue/独立前端 + 只读 API（P3） |
| 标签生成器 `cms/builder`（含 `parse`） | 依赖模板文件读写与模板解析，安全面大、价值低；建议不移植 |
| VIP 插件（`Channel.php` 引用 `addons\vip`、`vip` 字段/列表） | basic 包不含该插件；`cms_channel.vip` 列保留但后台不启用 |
| Xunsearch / Meilisearch | 用 PostgreSQL 全文检索（`tsvector` + GIN）或 `pg_trgm` ILIKE 替代；搜索配置项裁剪 |
| 支付/订单前台、打赏、积分分成、付费文章 | 依赖支付插件与会员资金体系；`cms_order` 表保留（P2 可只读展示），后台不提供支付配置 |
| 百度 AI 内容审核、敏感词云服务、短信/公众号通知 | 依赖外部密钥与服务；替换为可插拔本地敏感词过滤（可选），配置项裁剪 |
| Hashids 文档 ID 加密、二级域名绑定、会员中心边栏钩子 | 依赖前台路由/多域名；列与配置项保留但不实现 |
| `cms_collection`/`cms_order`/`cms_message` 等前台写入口 | 随会员中心二期；表先建，后台不暴露 |

### 3.3 非目标

- 不引入 FastAdmin 式 addon 目录/安装卸载/钩子体系；CMS 是内置模块，随主版本迁移与发布。
- 不逐行翻译 PHP；以接口/交互/数据模型等价为目标，沿用本项目已有的响应包络、查询参数与页面风格。
- 不保证与旧站 ThinkPHP 模板、插件钩子、第三方搜索语法二进制兼容。

---

## 4. 总体架构与代码落点

```
app/
  common/cms/                 # 新增：CMS 领域层（不 import admin/index/api）
    config.go                 #   配置读取/缓存/裁剪后的默认项
    model.go                  #   模型/字段/栏目/内容/标签/专题/单页/区块 等结构体
    schema_service.go         #   动态 DDL：建模型表、字段加/改/删列、类型映射、标识符校验
    field_service.go          #   字段元数据、类型清单、默认值/校验规则、JS 字段描述
    channel_service.go        #   栏目树、面包屑、子栏目集合、类型校验
    archives_service.go       #   内容 CRUD、标签同步、回收站、批量/移动/复制/置顶/专题
    scope.go                  #   栏目授权范围计算（超管/授权开关/父子栏目）
    query.go                  #   内容列表查询构造（复用 app/common/query）
  admin/
    controller/cms/           # 新增：薄控制器（权限、参数校验、协议封装）
      archives.go channel.go modelx.go fields.go tag.go
      special.go page.go block.go comment.go autolink.go
      search_log.go spider_log.go statistics.go config.go ajax.go
    service/cms_*.go          # 或复用 common/cms（admin 侧仅编排）
    mount_cms.go              # 新增：/cms/* 路由注册（由 mount.go 调用，避免主文件膨胀）
  admin/mount.go              # 仅加一行 registerCMS(g, deps)
  admin/service/menu_service.go  # noNeedRight 增补 CMS 免权限节点（见 §7.2）
database/
  migrations/0011_create_cms_core.go        # 核心 11 表 + cms_config
  migrations/0012_create_cms_interaction.go # 评论/自动链接/搜索日志/蜘蛛日志
  migrations/0013_create_cms_form_order.go  # 表单/收藏/订单/留言/友链/导航（P2/P3 用，先建表）
  migrations/migrations.go                  # All() 注册 0011–0013
  seeders/cms_rules.go                      # CMS 菜单/权限节点种子
  seeders/cms_data.go                       # 默认配置项（裁剪后）+ 可选演示数据
  seeders/seeders.go                        # Run() 内追加 CMS 规则/配置写入（幂等）
web/src/
  api/cms.ts                                # CMS 接口封装
  views/cms/archives/index.vue + ArchiveForm.vue
  views/cms/channel/index.vue + ChannelForm.vue + ChannelAdminDialog.vue
  views/cms/modelx/index.vue + ModelForm.vue
  views/cms/modelx/FieldList.vue + FieldForm.vue   # 字段管理：模型管理页内全屏弹窗/面板承载，不注册菜单路由
  views/cms/tag/index.vue | special | page | block | comment | autolink
  views/cms/search_log/index.vue | spider_log | statistics | config
  components/FaDynamicField.vue             # 按字段类型渲染表单控件（核心复用组件）
  components/FaTagInput.vue / FaImagesUpload.vue（若现有 FaUpload 多图/排序不满足再补）
```

**依赖方向**：`admin/controller/cms` → `app/common/cms`；`app/common/cms` → `app/common/query`、`app/common/storage`、框架包。前端菜单名 `cms/xxx` 自动映射到 `web/src/views/cms/xxx/index.vue`，无需改路由表；但 `cms/fields` 节点为 `ismenu=0`（不产生菜单树和动态路由），其页面由 `modelx` 内嵌承载，不走菜单路由。

---

## 5. 数据库设计

### 5.1 表清单与迁移拆分

| 迁移 | 表 | 说明 |
| --- | --- | --- |
| 0011 core | `cms_model`、`cms_fields`、`cms_channel`、`cms_channel_admin`、`cms_archives`、`cms_tag`、`cms_taggable`、`cms_special`、`cms_page`、`cms_block`、`cms_config`(新增) | P1 依赖；`cms_config` 存 78 项裁剪后的配置（key/value） |
| 0012 interaction | `cms_comment`、`cms_autolink`、`cms_search_log`、`cms_spider_log` | P2 |
| 0013 form/order | `cms_diyform`、`cms_collection`、`cms_order`、`cms_message`、`cms_friendlink`、`cms_navigation` | P2 只读/后台管理，P3 写入口 |
| 动态表 | `cms_m_<table>`（每模型一张） | 由 `SchemaService` 创建/删除；含 `id`、`content` + 自定义字段列。`cms_archives` 本身无 `content` 列：正文与模型自定义字段都存模型表，按 `cms_m_<table>.id = cms_archives.id` 对应，由内容服务同步维护。`cms_model.table` 存逻辑名（不含前缀），建后不可修改；物理名固定为 `cms_m_` + table |

### 5.2 MySQL → PostgreSQL 类型映射

| MySQL | PostgreSQL | 备注 |
| --- | --- | --- |
| `int unsigned AUTO_INCREMENT` | `bigint generated by default as identity`（项目 `BigIncrements`） | 与现有表一致 |
| `tinyint(1)`（0/1 开关） | `smallint DEFAULT 0` + `CHECK (col IN (0,1))` | 保持 0/1 语义，前端按布尔展示 |
| `enum('a','b')` | `varchar(30)` + `CHECK (col IN (...))` | 避免 PG 枚举类型迁移麻烦；状态类统一 varchar |
| `set('a','b')` | `varchar(255)` | 逗号分隔，沿用原语义 |
| `decimal(10,2)` | `numeric(10,2)` | 金额/价格 |
| `bigint(16)` 时间戳 | `timestamptz` | 对齐项目现有表；API 层统一格式化；导入旧数据时 `to_timestamp(秒)` |
| `text/mediumtext/longtext` | `text` | |
| `varchar(n)` | `varchar(n)` | 超长文本（组图/标签集合）保持 varchar(1500) 或改 text |
| JSON 语义字段：`cms_fields.content/setting/favisible/filterlist`、`cms_model.setting`、`cms_diyform.setting` | `jsonb` | 校验由服务层负责；空值统一 `'{}'`/`'[]'`。原插件这些列是 text/varchar 存 `Config::decode` 结果，迁移/导入时需先归一化为合法 JSON 再写入；`cms_fields.name` 规则收紧为“小写字母开头”，导入旧库需 `lower()` 映射并同步字段元数据与物理列 |

**约束与索引注意点**

- `cms_channel.diyname` 原为 `UNIQUE` 且默认 `''`：PG 用部分唯一索引 `CREATE UNIQUE INDEX ... ON cms_channel (diyname) WHERE diyname <> ''`，否则多个空值冲突。
- `cms_tag.name` 唯一；`cms_search_log.keywords` 唯一；`cms_collection (type,aid,user_id)` 唯一；`cms_channel_admin (admin_id,channel_id)` 唯一；建议 `cms_taggable (tag_id,archives_id)` 加唯一（原表只有普通索引，易产生重复）。
- `cms_archives` 索引：`(channel_id)`、`(model_id)`、`(weigh, publishtime)`、`(diyname)`；补部分索引 `WHERE deletetime IS NULL` 与 `(status)`；`channel_ids`/`special_ids` 保持逗号文本，查询走 `find_in_set` 等价表达式（`= ANY(string_to_array(...))`）。
- `cms_archives.status` 取值 `normal/hidden/draft/prepare/rejected/pulloff`（2.0 新增），CHECK 约束保留全集，但一期只启用 `normal/hidden/draft/pulloff`。
- 原 `install.sql` 末尾的 1.3.5–2.3.0 增量 `ALTER` 已在建表语句中合并，不重复执行。

### 5.3 动态字段与模型表（核心方案）

**原机制**（按 `Fields::refreshTable` 核对）：

- `source=model`：字段列加到该模型自己的物理表 `Modelx.table`（模型表初始只有 `id`、`content`）；但字段命名校验会同时对照 `cms_archives` 主表，禁止与主表列冲突。
- `source=archives|channel|page|special|block`：字段列直接加到对应的 `cms_<source>` 主表（如 `cms_archives`）。
- `source=diyform`：字段列加到 `Diyform.table` 指定的表单表。
- 列表查询时按 `model_id` 将模型表 `LEFT JOIN` 到 `cms_archives`，模型字段的筛选/排序走该表列；模型/表单的 `fields` 字段仅保存字段名清单，`setting` 保存投稿/发布/筛选/排序字段配置。

**方案 A（推荐）：物理列 + 受控 DDL**

- 字段类型 → PG 列类型映射（`SchemaService.typeToPG`）：
  - `string` → `varchar(length)`（默认 255）
  - `text`/`editor`/`array` → `text`
  - `number` → `integer` 或 `numeric(p,s)`（按 `decimals>0`）
  - `date`/`datetime`/`time` → `date` / `timestamptz` / `time`（已确认采用原生类型；API 层统一格式化，导入旧库秒级时间戳用 `to_timestamp(秒)`，`time` 列按 `HH:MM:SS` 传入）
  - `select`/`radio`/`selects`/`checkbox`/`selectpage`/`selectpages` → `varchar(length)`（原插件为兼容性也按 string 存）
  - `image`/`images`/`file`/`files` → `varchar(length)`（默认 1500，与原提示一致）
- **标识符校验**（DDL 只能由白名单拼接）：
  - 字段名：`^[a-z][a-z0-9_]{0,30}$`（强制小写，避免 PG 大小写折叠；原插件校验为 `[a-zA-Z0-9_]+` 且禁止数字开头，导入旧库时需 `lower()` 并同步 `cms_fields.name`），排除目标表已有列、`id/content`、保留字（`url/orderby/orderway/filter/q/multiple` 及框架保留名），PG 标识符统一 `quoteIdent` 双引号。
  - 表名：模型 `table` 强制 `^[a-z][a-z0-9_]{0,20}$`（存逻辑名，不含前缀），物理表名固定 `cms_m_` + table；禁止与系统表（`auth_*`、`cms_*`、`users`、`config`、`storage`、`category`、`area`、迁移记录表）重名；`table` 创建后不可编辑，改名需走重建/迁移；导入旧库按 `cms_m_` + 原表名映射。
  - 长度/小数位/默认值：数值范围校验后再拼入；默认值用参数化/字面量转义，禁止原始字符串拼接。
- **执行保护**：所有 DDL 在单事务内执行，事务开始先 `SELECT pg_advisory_xact_lock(<固定 key>)` 串行化，并设置 `lock_timeout` / `statement_timeout` 避免 `ALTER TABLE` 长时间阻塞在线查询；失败整体回滚（PG 支持事务内 DDL，这是相对 MySQL 的优势）；成功后清字段元数据缓存并写管理员操作日志（记录动作、表、列、类型）。
- **改名/改类型/删列**：改类型仅允许安全转换（如 varchar 扩容、varchar→text），其余拒绝或要求先清空数据；删列前二次确认并记录旧定义（可选写入审计表或日志），提供 `cms:schema-check` 命令按 `cms_fields` 元数据核对/修复物理列，解决"动态 DDL 不在版本化迁移里"的漂移问题。
- **模型表删除策略**：删除模型默认只删 `cms_fields` 元数据、**不 DROP 物理表**（与原插件一致）；仅当显式勾选“同时删除模型表”且二次确认后执行 DROP，并写入审计日志/操作日志，删除前校验无栏目引用。物理表数据仍可通过 `cms:schema-check`/备份恢复策略兜底。
- **查询侧**：列表按 `model_id` 选择模型表 `LEFT JOIN cms_m_<table> m ON m.id = a.id`，动态字段白名单来自该模型字段元数据，可筛选/排序的字段由 `setting.filterfields/orderfields` 决定。新增/编辑/复制/移动/真实删除均须同步维护模型表行：`copy` 复制模型表行（`content` + 自定义字段）；`destroy` 删除模型表行与 `cms_taggable`；`move` 一期限制为同一模型栏目间移动，跨模型移动留待后续（需迁移模型表行）。

**方案 B（备选）：JSONB 扩展字段**

- 自定义字段值统一存 `cms_archives.extra jsonb`（模型表取消），字段元数据仍由 `cms_fields` 描述；筛选/排序用 `extra->>'field'` 表达式或按需建表达式索引。
- 优点：零运行时 DDL、天然安全、迁移简单；缺点：与原插件数据模型差异大、每字段索引/唯一约束需额外设计、导入旧库需转换。
- 建议：一期用方案 A；若评审认为运行时 DDL 风险不可接受，可在 P0 阶段切换为 B，影响面集中在 `SchemaService` 与列表查询构造。

### 5.4 配置存储（`cms_config`）

- 新建 `cms_config (key varchar(64) PRIMARY KEY, value jsonb, updated_at timestamptz)`，**不放入全局 `config` 表**：避免污染 `/index/init` 白名单与配置中心，也便于整组缓存/清空。
- 种子写入裁剪后的默认值；服务层按 key 读取并缓存（`cache.Store`，key `cms:config`，保存/清缓存时失效）。
- 类型沿用配置中心控件：`string/text/number/radio/checkbox/select/selects/image/array`；`array` 以 JSONB 对象存（字典项）。
- 元数据来源：`name/title/type/content/rule/msg/tip/group/extend` 以 Go 种子/代码常量为单一来源（`cms_config` 只存 key/value）；API 返回时组装为配置中心的 `ConfigItem` 形状（`value` 转字符串、选项 `content` 转 JSON 串、分组用 `group_key`）以复用 `ConfigControl.vue`，保存时反向转回 JSONB。
- 分组页签仅保留：基础（原缩略图/伪静态/审核/字典/其它分组因无对应实现或功能裁剪而移除）；裁剪项不写入种子，页面不展示，已存在库由迁移 `0015_cms_config_prune` 清理。
- 当前保留 6 项：站点名称、站点Logo、首页标题、首页关键字、首页描述、栏目授权。本项目不支持前台会员投稿与文章评论，故审核/投稿/评论相关配置全部移除。

### 5.5 种子数据

- `cms_rules.go`：CMS 顶级 `cms`（`fa fa-file-text`，`ismenu=1`）+ 各模块与动作节点。**注意现有规则虽为 74 行，但 ID 已到 86（75–86 被占用、51–65 空缺）**：新节点 ID 从 `max(id)+1 = 87` 起，或不写显式 ID 改用 `RETURNING id` 回填 `pid`；`ON CONFLICT DO NOTHING` 会静默跳过 ID 冲突，种子测试须校验“按 name 能查到全部 CMS 节点且父节点存在”。`seeders.go` 的 setval 校正列表若新增显式 ID 的 CMS 表需同步补上。超管组 `rules='*'` 自动获得，其他角色组不变。
- 节点范围与阶段对应：P1 只种核心节点（modelx/fields/channel/archives/tag/config），P2 增补其余；裁剪模块（builder/order/diyform/diydata）不种。
- 默认数据：内置 1 个示例模型（如"新闻"）+ 默认栏目 + 默认配置，保证首次进入可发文章；默认模型的物理表需经 `SchemaService` 建表（与种子元数据在同一流程或由初始化命令补齐，避免 `cms_model` 与物理表不一致）。演示内容（转换自 `testdata.sql`）放独立命令 `cms:seed-demo`，默认不执行。
- 栏目授权、内容范围等配置默认关闭（超管不受限），与 FastAdmin 默认一致。

---

## 6. 后端接口规划（`/admin/api/cms/*`）

统一沿用现有约定：GET 列表/详情、POST 写操作；`row[...]` JSON 体或表单；`multi` 批量；响应包络 `{code,msg,data,url,wait}`。

| 模块 | 路由（P1 标记为 ★） | 说明 |
| --- | --- | --- |
| 模型 | ★`modelx/index|add|edit|del|multi|duplicate` | 新增建表、删除校验栏目引用、复制模型（建新表+复制字段） |
| 字段 | ★`fields/index|add|edit|del|multi|rulelist` | 动态列 DDL、类型/长度/默认值/筛选/排序配置；`rulelist` 返回校验规则 |
| 栏目 | ★`channel/index|add|edit|del|multi|admin|selectpage|check_element_available|get_page_content` | 树形列表、类型切换联动（page 类型取单页内容）、栏目授权（`admin` 列表/授权树/保存/移除） |
| 内容 | ★`archives/index|add|edit|del|multi|recyclebin|restore|destroy`、`move|copy|special|tags|flag`、`get_fields_html|get_channel_model_info|check_element_available|suggestion` | 动态字段列表/表单、回收站、批量操作；`move/copy/special/tags/flag` 按原逻辑复用 `cms/archives/edit` 权限 |
| 标签 | ★`tag/index|add|edit|del|multi|selectpage|autocomplete` | `nums` 自动统计、`taggable` 维护 |
| 站点配置 | ★`config/index`（GET/POST） | 读取/保存裁剪配置，清缓存 |
| 单页 | P2 `page/index|add|edit|del|multi|select|selectpage_type|check_element_available` | 支持被栏目 `page` 类型引用 |
| 专题 | P2 `special/index|add|edit|del|multi|check_element_available` | |
| 区块 | P2 `block/index|add|edit|del|multi|selectpage_type` | 按类型/时间窗展示 |
| 评论 | P2 `comment/index|add|edit|del|multi|recyclebin|restore` | 审核/隐藏/删除 |
| 自动链接 | P2 `autolink/index|add|edit|del|multi` | |
| 搜索记录 | P2 `search_log/index|add|edit|del|multi` | |
| 蜘蛛来访 | P2 `spider_log/index|add|edit|del|multi` | |
| 统计 | P2 `statistics/index`（GET 页面数据 / POST 按 `type` 返回图表数据） | 维度：发文、会员、订单（订单降级）；复用 ECharts |
| 辅助 | ★`ajax/get_fields_list|get_fields_html|get_title_pinyin|get_template_list|check_element_available|get_link_list` | 模板列表 P1 可返回内置占位模板名；`get_title_pinyin` 复用 `app/common/pinyin` |
| 不实现 | `builder/*`、`diydata/*`、`diyform/*`、`order/*`、`import/*` | 见 §3.2/§3.1 |

**接口细节**：列表返回 `{total, rows}`，字段包含 `channel_name`、`model_name`、动态字段值、`status_text`、`createby` 等；详情/编辑回填动态字段；`add/edit` 校验规则按字段元数据（`rule/msg`）+ 必填；标签/专题/副栏目以逗号串提交与存储。

---

## 7. 关键机制设计

### 7.1 列表查询（复用并小幅扩展 `app/common/query`）

- 现状能力已覆盖：白名单字段、`=`/`like`/`in`/`between`/`find_in_set`（PG `string_to_array @>`）、排序、分页、大整数过滤。
- CMS 需要的增量：
  1. **限定列支持（必须扩展 `app/common/query`）**：当前 `identRe` 只接受 `^[a-zA-Z_][a-zA-Z0-9_]*$`，且所有列固定 `quote(field)`，在 `allowed` 里映射 `a.title` 会被拒绝。需为 `Field` 增加限定列/表别名来源（或给 `Build` 增加别名参数），统一生成 `a."title"`、`m."<custom>"`，限定名同样走白名单校验。
  2. **固定条件拼接（必须扩展 `query` 或新增 CMS 专用构造器）**：现有 `Build` 只产出 `filter/op/search` 条件，需增加固定条件/前置 WHERE 参数，支持 `a.deletetime IS NULL`、栏目范围 `a.channel_id = ANY($n)`、非超管过滤，并与搜索条件加括号组合，避免 `OR` 优先级错误。
  3. 动态白名单：按当前 `model_id` 从 `cms_fields` 读取字段清单并映射类型。
  4. 关联展示：栏目名、模型名用二次查询映射（避免复杂 JOIN），模型自定义字段按需 `LEFT JOIN cms_m_<table>`（表名来自白名单模型表清单，禁止拼接用户输入）。
  5. `status` 多选、时间范围（`publishtime/createtime`）、`flag`/`channel_ids` 的 `find_in_set` 保持与源码一致语义。
- 回收站列表：`deletetime IS NOT NULL`，其余同上。

### 7.2 权限、菜单与免权限节点

- 权限中间件按路径自动匹配 `auth_rule.name`，CMS 路由 `/cms/archives/index` 对应节点 `cms/archives/index`，无需改鉴权逻辑。
- `menu_service.go` 的 `noNeedRight` 增补（对齐原 `$noNeedRight`）：`cms/archives/get_fields_html`、`cms/archives/check_element_available`、`cms/archives/suggestion`、`cms/archives/get_channel_model_info`、`cms/channel/check_element_available`、`cms/channel/get_page_content`、`cms/channel/selectpage`、`cms/tag/selectpage`、`cms/tag/autocomplete`、`cms/fields/rulelist`、`cms/block/selectpage_type`、`cms/page/selectpage_type` 等；`move/copy/special/tags/flag` 在控制器内按 `cms/archives/edit` 二次校验（与源码一致）。
- 菜单可见性：`cms/fields` 保持 `ismenu=0`，仅作权限节点（`/index/init` 的 `menus` 只含 `ismenu=1`，`rules` 包含隐藏节点，可用 `hasAuth('cms/fields/index')` 做前端守卫）。**隐藏菜单不会生成前端动态路由**，字段管理页由模型管理页内全屏弹窗/面板承载（对齐原插件 `btn-dialog` 交互，不注册 `/cms/fields` 路由）；若后续需要深链，再静态注册 `/cms/fields` 路由并由 `hasAuth('cms/fields/index')` 守卫。
- `noNeedRight` 语义为“登录即放行”：仅放行只读辅助接口；`suggestion`/`get_link_list`/`get_fields_html`/`get_page_content` 等读取接口在开启 `channelallocate` 后仍须按授权栏目范围过滤，不得返回未授权栏目的内容或链接。字段增删/改列（DDL）等写节点只授予可信管理员角色，不与只读节点合并授权。
- 操作日志：写操作经现有中间件自动记录；动态 DDL 与批量操作补充结构化日志（表/列/影响行数）。

### 7.3 栏目授权与数据范围

- `channelallocate` 关闭或超管 → 全部栏目；开启且非超管 → 读取 `cms_channel_admin` 授权栏目 + 其所有祖先节点（保证树可展开），可操作集合为授权栏目本身。
- 列表查询追加 `channel_id IN (允许集合)`；编辑/删除/移动/复制/置顶等校验目标内容当前栏目与目标栏目均在允许集合；栏目下拉/树仅展示允许范围并禁用 `link` 类型与不可投稿频道（对齐源码）。
- 配置项 `archivesdatalimit/specialdatalimit/pagedatalimit` 等数据范围（all/mine）可在 P2 支持，一期默认 all。

### 7.4 内容生命周期与状态

- 状态：`normal` 正常、`hidden` 隐藏、`draft` 草稿、`pulloff` 下架（一期）；`prepare` 待审、`rejected` 驳回 保留字段，随会员投稿/审核流（P3）启用。
- 定时发布：`publishtime` 为空或 `<= now()` 视为已发布；列表/前台查询按配置 `publishcheckmode` 处理（后台可只提示不拦截）。
- 回收站：`deletetime` 软删；`restore` 清空；`destroy` 物理删除 `cms_archives` 行，同时删除模型表行（`cms_m_<table>` where `id`）与 `cms_taggable`、重算标签 `nums`；附件引用不自动删（与原逻辑一致）。`copy` 内容时需复制模型表行（正文 + 自定义字段）；`move` 一期限制在同一模型栏目间进行。
- 标签同步：保存内容时解析 `tags` 字符串，自动创建不存在的标签（`status=normal`），重建 `taggable` 并重算 `nums`（事务内）。

### 7.5 上传与富文本

- 图片/文件字段只存 URL 字符串（与原插件一致），选择器复用附件库 `general/attachment/select`；上传走现有 `/admin/api/ajax/upload`。
- 富文本复用 `FaEditor`（WangEditor），图片上传指向同一接口；原插件支持 wangEditor/UEditor 切换，一期固定 WangEditor（`archiveseditmode` 配置项裁剪或只保留默认）。
- 组图/多图字段用现有 `FaUpload multiple`；如缺拖拽排序/回显尺寸，再补 `FaImagesUpload` 包装组件。
- 下载/音视频字段先按普通 URL 处理，不做付费下载/权限校验。

### 7.6 缓存

- CMS 配置、栏目树、字段元数据可缓存（`cache.Store`）；写操作后按前缀失效（`cms:config`、`cms:channel`、`cms:fields:<source>:<id>`）；对应原插件 `Ajax/clearcache` 与全局清除缓存联动。

---

## 8. 前端页面与组件规划

| 页面（`web/src/views/cms/`） | 要点 |
| --- | --- |
| `archives/index.vue` | 左侧栏目树（可折叠/搜索、按模型联动）+ 顶部模型切换/筛选；`FaTable` 动态列（由 `fields` 配置生成，`editor` 类型不展示）；批量操作栏（删除/移动/复制/置顶/标签/专题/状态）；回收站切换；新增/编辑以全屏表单视图或大尺寸弹窗承载（避免新增非菜单路由） |
| `archives/ArchiveForm.vue` | 基础信息（栏目、模型、标题、副栏目、专题、标志、缩略图/组图、SEO、标签、权重、状态、发布时间）+ 动态字段区（`FaDynamicField`）+ 富文本正文；栏目切换时按模型重新拉取字段定义 |
| `channel/index.vue` | 树形表格（复用分类页拖拽排序/展开模式）、类型标签、模型名、批量更新、栏目授权入口（管理员列表 + 栏目勾选树） |
| `modelx/index.vue` | 模型列表、添加/编辑、复制、字段管理入口（跳转字段页并带 `source=model&source_id=`） |
| `modelx/FieldList.vue`（模型管理内全屏弹窗/面板） | 字段列表（按来源过滤）、按类型动态显示表单（长度/小数/默认值/字典项/校验规则/筛选/排序/投稿开关）、`favisible` 条件编辑（P2）；不注册独立菜单路由，节点 `cms/fields` 仅作权限控制 |
| `tag/index.vue` | 列表 + 批量更新 + 自动完成 |
| `special`/`page`/`block`/`comment`/`autolink`/`search_log`/`spider_log` | 标准 `FaTable` + 表单弹窗；单页与栏目 `page` 类型联动 |
| `statistics/index.vue` | ECharts 卡片/图表（复用仪表盘实现方式），POST 拉取分维度数据 |
| `config/index.vue` | 复用配置中心 `ConfigControl` 动态控件 + 页签分组；API 需返回与配置中心一致的 `ConfigItem` 元数据（`name/title/type/content/value/rule/group_key...`，值为字符串），保存调用 `POST /cms/config/index` 后转回 `cms_config` JSONB |

**新增通用组件**

- `FaDynamicField.vue`：按字段 `type` 渲染（string/text/number/date/datetime/time/select/selects/radio/checkbox/image/images/file/files/editor/array/selectpage），支持默认值、必填/规则提示、`favisible` 条件显隐（P2）。
- `FaTagInput.vue`：标签多选/输入（远程 `autocomplete` + 创建）。
- `ChannelSelect.vue`：栏目树选择（带模型过滤、禁用状态）。
- 列表列配置：沿用 `FaTable` 的列显隐/导出/分页能力。

---

## 9. 分期实施计划

### P0 地基（约 3–5 人日）

- 迁移 0011–0013 与 `All()` 注册；类型/索引/约束评审（含部分唯一索引）。
- 种子：CMS 规则节点（P1 范围，ID 从 `max(id)+1=87` 起或用 `RETURNING` 回填 `pid`；校验无静默冲突）、裁剪后的默认配置、默认模型/栏目（默认模型物理表由 `SchemaService` 建立，保证元数据与表一致）。
- `app/common/cms`：配置（含 `ConfigItem` 元数据组装）、模型/字段元数据、`SchemaService`（DDL 校验 + 事务 + advisory lock + `lock_timeout` + 类型映射）、栏目树、权限范围骨架。
- `mount_cms.go` 路由骨架 + 空控制器；`noNeedRight` 增补（仅放行只读辅助接口并按栏目范围过滤）。
- 前端目录/占位页 + `api/cms.ts` 骨架。

**验收**：`migrate` 上/下/重放成功；`admin:seed` 幂等且 `/index/init` 返回 CMS 菜单；空页面可打开；`go test ./...` 通过。

### P1 核心内容链路（约 25–40 人日，建议拆三个纵向里程碑：模型+字段 → 栏目+授权 → 内容+标签）

- 前置：扩展 `app/common/query`（限定列/固定条件/别名表）并补单测，内容列表与回收站依赖该改造。
- 模型管理（含建表/复制；删表需显式勾选并二次确认）→ 字段管理（动态列 DDL、18 类控件、校验；页面内嵌模型管理弹窗）→ 栏目管理（树、类型、模型绑定、批量、栏目授权）→ 内容管理（列表/动态表单/回收站/批量/移动/复制/置顶/标签/专题/状态/定时发布，同步维护 `cms_m_<table>` 行）→ 标签管理 → 配置页（`ConfigItem` 元数据组装）→ 上传/附件集成。
- 前端：栏目、模型（含字段管理弹窗）、内容（列表+表单）、标签、配置页面与动态字段组件。
- 测试：字段类型映射/标识符校验/DDL 回滚/限定列查询单测；迁移+种子集成测试；核心 E2E（建模型→加字段→建栏目→发内容→回收站→还原→删除）。

**验收**：管理员可不写代码完成"建模型→配字段→建栏目→发布带自定义字段和标签的内容→回收站还原"全流程；非超管仅能操作授权栏目；动态字段注入用例被拒绝；操作日志有记录。

### P2 运营模块（约 12–18 人日）

- 单页、专题、区块、评论审核、自动链接、搜索记录、蜘蛛来访、统计控制台、配置补全。
- 前端对应页面；统计图表。
- **验收**：各模块 CRUD 与权限节点生效；专题/单页可被栏目引用；评论审核流（隐藏/正常）可用；统计接口返回正确聚合。

### P3 可选（约 10–15 人日，按需启动）

- 自定义表单与数据（动态建表复用 `SchemaService`）、留言/友链/导航后台、前台只读 API、会员投稿/收藏/评论、MySQL 数据导入工具、PG 全文检索、敏感词本地过滤。
- 明确不做：Builder、ThinkPHP 模板兼容、支付/VIP/第三方搜索/百度 AI 接入。

---

## 10. 测试与验收要点

- **单元测试**：类型映射表（含非法类型/长度/小数位拒绝）、标识符与保留字校验、DDL 生成 SQL 快照、查询条件构造（限定列 `a."title"`/`m."<custom>"`、固定条件与 `OR` 括号、动态字段、`find_in_set`、栏目范围）、标签同步 `nums` 计算、配置 `string ↔ jsonb` 与 `ConfigItem` 组装。
- **集成测试**：迁移 up/down/重复执行；种子幂等且 CMS 规则按 name 全部可查、父节点存在（防 ID 冲突静默跳过）；模型表/列增删改后 `cms_fields` 与物理表一致；事务回滚不留半成品列；内容新增/复制/删除后模型表行同步；栏目授权范围过滤。
- **E2E**：模型→字段→栏目→内容→回收站全链路；动态字段必填/校验/回显；非超管越权访问未授权栏目被拒；批量操作；配置保存后生效。
- **安全**：字段名/表名注入、保留字、跨模型字段冲突；上传类型/大小限制沿用现有策略；`editor` 内容 XSS 由前端/输出侧策略处理（后台仅存原文）。
- **回归**：`go test ./...`、现有 Playwright 用例不受影响；`/index/init` 不泄露 CMS 敏感配置。

---

## 11. 风险与待确认决策

| # | 决策点 | 建议 | 影响 |
| --- | --- | --- | --- |
| 1 | 一期范围是否只做后台内容管理 | 是；前台展示/会员投稿/评论提交列 P3 | 决定工期与是否需要前台路由/会员鉴权改造 |
| 2 | 动态字段实现 | 方案 A 物理列 + 受控 DDL（贴近原插件，查询/排序直接可用）；备选 B JSONB | A 有运行时 DDL 风险但可控；B 更安全但查询/索引复杂、导入改造大 |
| 3 | 模型表命名 | 强制 `cms_m_` 前缀，禁止任意表名；`cms_model.table` 存逻辑名且建后不可改 | 降低误删/冲突风险；与原插件表名不同，导入时按 `cms_m_` + 原表名映射 |
| 4 | 标签生成器 Builder | 不移植 | 去掉模板文件读写与解析，减少安全面 |
| 5 | 付费/第三方依赖 | VIP、支付、Xunsearch/Meilisearch、百度 AI、通知全部裁剪；搜索用 PG 全文/ILIKE | 配置项从 78 项裁剪到 6 项；统计/订单页降级 |
| 6 | 配置存储 | 独立 `cms_config` 表 + 复用配置控件 | 不污染全局 config 与 `/index/init` 白名单 |
| 7 | 演示数据 | 仅提供 `cms:seed-demo` 命令（转换自 `testdata.sql`），默认不导入 | 保持生产干净；开发可一键体验 |
| 8 | 字段管理页入口 | 模型管理页内全屏弹窗/面板承载（对齐原插件 btn-dialog），`cms/fields` 仅作权限节点 | 隐藏菜单不产生前端动态路由，避免 404；如要深链再静态注册受 `hasAuth` 守卫的路由 |
| 9 | 删除模型是否删物理表 | 默认保留物理表（对齐原插件），显式勾选并二次确认才 DROP | 防误删数据；避免与"模型=元数据"的认知冲突 |

**其他风险**

- 动态 DDL 与版本化迁移漂移：用 `cms:schema-check` 核对/修复 + 部署前备份；生产环境限制字段增删/DDL 权限到可信管理员角色；DDL 事务设置 `lock_timeout`/`statement_timeout` 防止阻塞在线查询。
- 现有 `auth_rule` ID 已到 86（74 行），种子 ID 若从 75 起会与既有规则冲突且 `ON CONFLICT DO NOTHING` 静默跳过；必须从 `max(id)+1` 起或用 `RETURNING` 回填并在种子测试中断言。
- 查询引擎扩展（限定列、固定条件、别名表）是 P1 硬前置，需先于内容列表完成并配单测；不能只靠 `allowed` 映射绕过 `identRe` 与 `quote(field)`。
- 栏目 `diyname` 唯一性与空串处理、`channel_ids` 逗号集合查询性能（数据量大时考虑 `taggable`/关联表或 GIN 索引）。
- 原插件大量逻辑耦合前台/会员/支付，裁剪后需逐控制器核对残留引用（如 `Channel.php` 的 `addons\vip`），避免"表在功能不在"的误解。
- `noNeedRight` 为登录即放行，辅助读取接口在栏目授权开启时仍须做数据范围过滤，避免泄露未授权栏目内容。
- 旧库导入需处理字段名大小写映射与 JSON 文本归一化（`cms_fields.content/filterlist/setting/favisible`、`cms_model.setting`），否则会与 PG 约束/JSONB 列冲突。
- 前端动态表单复杂度高（字段类型 × 显隐条件 × 校验），需在 P1 预留组件迭代时间；P1 工期按 25–40 人日评估更稳妥。

---

## 12. 附：源码裁剪速查

| 原插件资源 | 处理 |
| --- | --- |
| `install.sql` 20 张表 | 合并为 0011–0013 迁移（PG 类型映射，见 §5.2） |
| `data/menu.php` 102 节点 | 按阶段裁剪后写入 `cms_rules.go`（P1 约 45 个核心节点，P2 补齐；builder/order/diyform/diydata 不种） |
| `config.php` 78 项 / `config.html` 7 页签 | 裁剪为 6 项（基础组）写入 `cms_config` 种子；迁移 0015 清理旧库中已裁剪配置 |
| `application/admin/controller/cms/*` 19 个 | P1 移植 6 个（Archives/Fields/Channel/Modelx/Tag/Config）+ Ajax 子集；P2 移植 9 个（Page/Special/Block/Comment/Autolink/SearchLog/SpiderLog/Statistics + 其余）；Builder/Diyform/Diydata/Order 不移植或 P3 |
| `application/index/controller/cms/*`、`view/default/*`、`taglib/Cms.php` | 不移植；P3 以只读 API + Vue 前台替代 |
| `library/*` | `Service.php` 的筛选/排序/分页/自动内链/审核拆入 `app/common/cms`；`Alter.php` → `SchemaService`；`Hashids`/`aip`/`SensitiveHelper`/`search` 不移植或本地替代 |
| `testdata.sql` | 转换为 PG 版 `cms:seed-demo` 种子（默认模型/栏目/示例内容），默认不执行 |
