# Modra — FastAdmin 风格后台管理系统（P5 交付版）

RiseGo v2.1.6 + PostgreSQL 18 + Vue 3 / TypeScript。规划文档见 `docs/01-开发方案.md` 与 `docs/02-数据库字典.md`。

当前已完成 P0–P5 及评审整改：四模块骨架、14 张业务表迁移（0001–0010，含压测补齐的会员时间索引、会员唯一索引与查询索引）与 CMS 21 张表迁移（0011–0016，含字段前台公开标记 `ispublic`）、后台种子与 `admin:seed`、登录/验证码/会话/keeplogin、AdminAuth/AdminPerm/操作日志、`init` 与菜单树、后台布局（Header/Sidebar/AddTabs/ControlSidebar）、18 套皮肤切换、动态路由与守卫；权限管理（管理员、角色组树形授权、菜单规则树/拖拽/图标、管理员日志）；常规管理（配置中心 23 种控件、附件上传/管理/选择器、个人资料、清除缓存、分类管理）；会员管理（列表/编辑/删除/批量、会员组、会员规则、余额/积分事务调整与变动日志）与仪表盘（统计卡片 + ECharts 7 日注册趋势 + 系统信息）；以及 P5 的视觉回归与修复、18 皮肤/布局/响应式走查、Playwright E2E（22 用例）、安全用例、压测索引优化、运维命令、Docker 交付文件与接口/部署/验收文档。复审整改已完成：服务端 zh-cn 中文化（菜单/规则/配置/角色树）、`/index/init` 站点配置白名单（不再泄露 SMTP 密码等敏感项）、管理员范围收紧（全部所属组可见才可管理）、配置保存值校验、验证码常量时间比较、分片上传限额与过期清理、余额/积分日志权限节点、HTTP 403 不再误登出；FastAdmin Demo 对照截图见 `docs/screenshots/demo/`。

> `go.mod` 使用发布模块版本 `github.com/baibanser/risego/v2 v2.1.6` 与 `github.com/baibanser/risego/storage/s3` 对齐快照，已移除本地 `replace`。
> 如需重建带 `make:module`/`make:resource` 的 `rise` CLI，可在框架源码目录执行 `GOBIN=$PWD/.bin go install ./cmd/rise`。

## 文档索引

| 文档 | 内容 |
| --- | --- |
| `docs/01-开发方案.md` | 总体规划与架构设计（已校对 P5 实现差异） |
| `docs/02-数据库字典.md` | 14 张核心业务表字段/索引/种子数据字典（已补充 0008–0010 索引与种子校对） |
| [`docs/10-全维度代码评审报告.md`](docs/10-全维度代码评审报告.md) | 全维度评审问题清单（C/S/P/M）与分阶段治理路线 |
| [`docs/03-接口文档.md`](docs/03-接口文档.md) | 全部 `/admin/api` 接口、响应协议、查询引擎、上传协议、权限节点与 FastAdmin 差异 |
| [`docs/04-部署与运维手册.md`](docs/04-部署与运维手册.md) | 环境变量、Docker/裸机/Nginx 部署、迁移种子、运维命令、备份升级、排障 |
| [`docs/05-P5-验收报告.md`](docs/05-P5-验收报告.md) | 视觉回归、皮肤/响应式走查、E2E/安全/性能结果、DoD 核对与未验证项 |
| [`docs/06-代码审查报告-性能与Bug.md`](docs/06-代码审查报告-性能与Bug.md) | 代码审查问题清单、修复记录与验证说明 |
| `docs/screenshots/after/`、`docs/screenshots/skins/`、`docs/screenshots/demo/` | 8 页关键页面截图、18 套皮肤截图与 FastAdmin Demo 对照截图 |

## 快速开始

```bash
cp .env.example .env
# 配置 .env：
#   RISEGO_DATABASE_DSN=postgres://...
#   ADMIN_SESSION_INSECURE=true        # 仅本地 HTTP 开发
#   ADMIN_KEEP_LOGIN_SECRET=<≥32 字节随机串>
#   ADMIN_INIT_PASSWORD=Admin@123456   # 仅首次 admin:seed 使用
# 启动时框架会自动加载 .env（进程环境变量优先；RISEGO_NO_DOTENV=1 可关闭）
# 无需手动 source；也可继续用 systemd EnvironmentFile / Compose environment 注入
go run . migrate
go run . admin:seed
go run . serve

# 前端（另开终端）
cd web && npm install && npm run build   # 输出 ../public/admin；若服务已启动需重启以加载新静态目录
# 开发模式：npm run dev（http://localhost:5173/admin/，代理 /admin/api 到 :8080）
```

访问 `http://localhost:8080/admin/login`，使用 `admin` / `ADMIN_INIT_PASSWORD` 登录。

> 演示账号默认密码为 `Admin@123456`（由 `ADMIN_INIT_PASSWORD` 控制）；与 FastAdmin 在线 Demo 的 `admin` / `123456` 不同，生产环境请务必修改。

- 登录默认开启图形验证码（`config/admin.yaml` 的 `login.captcha`）；本机自动化验证可临时 `RISEGO_ADMIN_LOGIN_CAPTCHA=false`，生产保持默认 true。
- 默认 `login.ip_check=true`，反向代理部署时需配置受信代理（`config/app.yaml` 的 `trusted_proxies` 或 `RISEGO_TRUSTED_PROXIES`，如 `127.0.0.1/32`；默认空表示直连并忽略 `X-Forwarded-For`），否则登录 IP 变化会掉线且全站共享代理 IP 限流桶（与 FastAdmin 一致）。
- 非调试模式（`APP_DEBUG=false`）必须配置 ≥32 字节的 `ADMIN_KEEP_LOGIN_SECRET`（或 `RISEGO_AUTH_SECRET`），缺失或过短会启动失败。
- 会话/缓存由 `config/cache.yaml`（`driver: redis` + `addr`，或 `RISEGO_CACHE_*`）配置；旧变量 `REDIS_ADDR` 仍兼容。未配置 Redis 时为单实例内存实现，多实例部署必须配置 Redis。

## 云存储 S3（可选，前后台共享）

对象存储是全局共享基础设施（`app/common/storage`），由 `bootstrap` 按 `config/storage.yaml` 构造一次后同时注入前台 `index`、API `api` 与后台 `admin` 模块（`/uploads` 也由它支撑）。上传文件默认保存到本地 `storage/uploads`（`driver=local`）。需要写入 S3 兼容对象存储（AWS S3 / MinIO / Cloudflare R2）时，在部署环境（或 `.env` 导入 shell）设置：

```bash
RISEGO_STORAGE_DRIVER=s3
RISEGO_STORAGE_S3_BUCKET=modra-uploads
RISEGO_STORAGE_S3_REGION=us-east-1
# 可选：MinIO/R2 等兼容端点与路径风格
# RISEGO_STORAGE_S3_ENDPOINT=http://127.0.0.1:9000
# RISEGO_STORAGE_S3_PATHSTYLE=true
# RISEGO_STORAGE_S3_PREFIX=uploads
# RISEGO_STORAGE_S3_PUBLICBASEURL=https://cdn.example.com
# 凭证走 AWS 默认链（环境变量 / AWS_PROFILE / IRSA / 实例角色）
AWS_ACCESS_KEY_ID=...
AWS_SECRET_ACCESS_KEY=...
```

- 也可直接修改全局配置 `config/storage.yaml`（环境变量优先；嵌套结构体环境变量按 Go 字段名大写，如 `RISEGO_STORAGE_S3_PATHSTYLE`、`RISEGO_STORAGE_S3_PUBLICBASEURL`）；`config/admin.yaml` 不保存存储配置。
- 上传对象键为 `{yyyyMMdd}/{sha1}.{ext}`，附件表 `storage` 记录实际驱动；`attachment.url` 仍为 `/uploads/...`。
- `driver=s3` 时 `/uploads/{key}` 由应用从对象存储同源流式输出（CSP 无需放宽；S3 未命中回退本地 `storage/uploads` 兼容历史附件）；`fullurl` 在未配置 `cdnurl` 时按 `public_base_url` 拼接或生成预签名 URL。
- `driver=s3` 但未配置 bucket 时启动失败（不静默降级）；完整配置、备份与排障见 `docs/04-部署与运维手册.md`。

## 接口与协议（P1）

前缀 `/admin/api`，响应包络为 FastAdmin 风格 `{code:1|0,msg,data,url,wait}`（业务失败 HTTP 200）：

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/index/init` | CSRF、站点配置、登录态、管理员、菜单树、权限列表、布局默认值 |
| POST | `/index/login` | 登录（验证码 + 双层限流 + 失败锁定 + keeplogin） |
| GET | `/index/captcha` | 图形验证码（同一会话 60 秒最多 10 次） |
| POST | `/index/logout` | 退出（清 token、销毁会话、清 keeplogin Cookie） |
| POST | `/index/refreshmenu` | 清规则缓存并返回最新菜单/权限 |
| GET | `/index/lang` | zh-cn 语言字典（对齐 FastAdmin 语言包） |

## 会员接口 `/api/v1/user/*`（API 模块）

RiseGo 原生包络 `{"code":"ok","message":"...","data":...}`；错误返回业务码与 HTTP 状态（401/403/422 等）。认证使用 `Authorization: Bearer <token>`（HS256 JWT，默认 24h，`config/api.yaml` 可配），不读取 Cookie；退出/刷新通过缓存吊销，改密后旧 Token 因 safecode 变化自动失效：

| 方法 | 路径 | 认证 | 说明 |
| --- | --- | --- | --- |
| POST | `/api/v1/user/register` | 公开 + IP 限流 | 注册（用户名/密码/邮箱/手机号可选/昵称） |
| POST | `/api/v1/user/login` | 公开 + 双层限流 | 登录（`account` 支持用户名/邮箱/手机号），返回 Token 与资料；失败计数与锁定 |
| POST | `/api/v1/user/logout` | Bearer | 退出并吊销当前 Token |
| GET | `/api/v1/user/index` | Bearer | 会员中心：当前资料 + 会员组规则名 |
| GET / POST | `/api/v1/user/profile` | Bearer | 获取 / 更新资料（昵称、邮箱、手机号、头像、性别、生日、签名） |
| POST | `/api/v1/user/changepassword` | Bearer | 修改密码（`old_password/new_password/confirm_password`），返回新 Token |
| POST | `/api/v1/user/refresh` | Bearer | 刷新 Token（新 Token 生效、旧 Token 吊销） |
| GET | `/api/v1/user/check` | 公开 | 检查 `username/email/mobile` 是否可用 |

## 工程结构

| 路径 | 说明 |
| --- | --- |
| `bootstrap/app.go` | 唯一装配点：配置、DB、Redis/内存 Session 与缓存、签名密钥、CSP/限流/BodyLimit、目录预建与路由 |
| `bootstrap/modules_gen.go` | 模块挂载：admin → `/admin/api`、api → `/api/v1`、index → 根路由 |
| `routes/*.go` | 薄接线：`admin.go` 挂载 admin 模块，`api.go` 挂载 api 模块与 `/api/v1/healthz`，`web.go` 管静态与 SPA 回退 |
| `app/common/{response,password,captcha,pinyin,query,model,service}` | FastAdmin 包络、Argon2id、验证码、拼音、查询引擎、会员域模型与服务 |
| `app/common/storage` | 全局对象存储装配：`local`（`storage/uploads`）与 `s3`（独立模块 `github.com/baibanser/risego/storage/s3`，AWS 默认凭证链），由 bootstrap 注入前台 `index`、API `api` 与后台 `admin` 模块，上传/附件删除/`/uploads` 统一经 `storage.Provider` |
| `config/storage.yaml` | 全局对象存储配置（`driver` 与 `s3.*`；env `RISEGO_STORAGE_*`），前后台共用 |
| `app/admin/{settings,model,service,middleware,controller,routes}` | 后台配置、认证/菜单/权限/配置/日志/上传/附件/分类/仪表盘服务、中间件与全部控制器 |
| `app/admin/mount.go` | 后台模块装配：服务构造、中间件链、`/admin/api/*` 全部路由 |
| `app/api/{settings,service,middleware,controller,routes}` | 会员 API：配置、注册/登录/资料/改密服务、Bearer 鉴权中间件、控制器与 `/api/v1/user/*` 路由；Token 签发/吊销在 `app/common/service/user_token_service.go` |
| `database/migrations/` | 0001–0016 迁移（0001–0010 核心 14 表 / 163 字段与索引；0011–0016 CMS 21 张表、唯一约束与字段公开标记）与集成测试 |
| `database/seeders/` | 74 条规则（FastAdmin 非插件 72 + 本项目日志节点 2）、5 角色组、18 配置、13 分类、会员组/会员规则/示例会员/附件种子（幂等 + setval）与集成测试 |
| `app/command/` | `admin:seed`、`admin:import-area`、`admin:reset-password`、`admin:clean-temp`、`admin:clean-logs`、`cms:seed-demo` |
| `scripts/{e2e-db,loadtest}/` | E2E 库重建与 10 万行压测工具 |
| `web/src/{api,stores,router,layout,views,components,utils}` | 请求层、auth/app/tabs store、动态路由守卫、布局、页面与 `Fa*` 组件 |
| `web/e2e/`、`web/playwright.config.ts` | Playwright E2E/安全/皮肤/截图用例与双服务配置 |
| `web/public/fa-assets/` | FastAdmin 原 `backend.min.css`、18 套皮肤、字体与图片 |
| `public/admin/` | 前端构建产物（不入库，`npm run build` 生成） |
| `Dockerfile`、`.dockerignore`、`docker-compose.yml` | 多阶段构建（非 root、健康检查）与 postgres/redis/app 编排 |
| `docs/` | 规划、数据库字典、接口文档、部署运维手册、P5 验收报告与截图 |

## 常用命令

```bash
make build            # 编译后端
make test             # go test ./... -race -count=1
make lint             # gofmt / go vet / 前端依赖守门（check:deps）
make migrate          # go run . migrate
make web-build        # cd web && npm run build
(cd web && npm run test:unit)   # Vitest 前端单测（12 文件 / 49 用例）
RISEGO_TEST_PG_DSN='postgres://root@localhost:5432/modra_test?sslmode=disable' make test-integration

make e2e              # 重建 modra_e2e → Playwright 全部 E2E（22 用例；需本机 PostgreSQL + Chrome）
make screenshots      # 生成 8 页 docs/screenshots/after 与 18 皮肤 docs/screenshots/skins
make perf-db          # 重建 modra_perf（100,001 会员 + 100,000 admin_log）用于压测
go run ./scripts/loadtest -mode run -base http://127.0.0.1:18090   # 压测基线

# 运维命令（均需先配置 RISEGO_DATABASE_DSN）
go run . admin:seed
go run . admin:import-area --file ./data/area.csv
go run . admin:reset-password --username admin            # 可用 --password 或 ADMIN_RESET_PASSWORD；留空随机生成并打印
go run . admin:clean-temp --root storage --days 1         # 清理过期分片与 .tmp 文件
go run . admin:clean-logs --days 30                       # 清理 N 天前管理员日志
go run . cms:seed-demo [--force]                          # 写入 FastAdmin CMS 演示数据（模型/栏目/内容/标签/专题/单页/区块）
```

> 集成测试会清理并重建 `modra_test` 中的业务表；多个集成测试包共用该库，`make test-integration` 已用 `-p 1` 串行执行，请勿指向非测试库。
> E2E 默认使用系统 Chrome（`playwright.config.ts` 的 `channel: 'chrome'`，可用 `PW_CHANNEL` 覆盖）；无 Chrome 时先 `npx playwright install chromium`。`scripts/e2e-db` 只允许 `_e2e` 结尾库名，`scripts/loadtest -mode seed` 只允许 `_perf` 结尾库名。

## Docker 部署

```bash
docker compose up -d --build
# 后台：http://localhost:8080/admin/login（默认演示账号 admin / Admin@123456）
# 健康检查：http://localhost:8080/api/v1/healthz
docker compose logs -f app
```

`app` 服务启动时自动执行 `migrate && admin:seed && serve`；数据卷 `modra_pgdata`、`modra_redisdata`、`modra_storage`。Compose 仅供本地演示（端口仅绑定 `127.0.0.1`，弱默认密码/密钥仅限演示）；生产上线前请按 `docs/04-部署与运维手册.md` 修改默认密码与 `ADMIN_KEEP_LOGIN_SECRET`（≥32 字节，非调试模式缺失会启动失败）、关闭 `ADMIN_SESSION_INSECURE` 并启用 HTTPS。本机验证环境无 Docker，Compose 一键启动未在本机实测（详见验收报告 §8）。

## P5 验收摘要

- 质量门：`gofmt` 无差异、`go vet` 通过、`go test ./... -race` 通过（当前 14 个有测试的包）、前端 typecheck/Vitest 12 文件 49 用例/`check:deps`/build 通过、`make lint` 通过；P5 复审时 E2E 22 通过，集成测试需配置 `RISEGO_TEST_PG_DSN` 后在真实 PostgreSQL 上执行。
- 性能（10 并发、10 万数据、本机 PG）：日志列表 P95 14.03ms、会员列表按 `id` P95 15.07ms、按 `logintime` P95 19.11ms（新增 0008 索引前约 303ms）；登录（Argon2id 默认参数）P50 64.94ms。
- 视觉：修复验证码 CSP、图表日期裁切、头像原生 file input、侧栏菜单展开、配置操作列宽、分类菜单种子等问题；8 页 after 截图与 18 皮肤截图已生成。
- 未验证项：Docker Compose 一键启动（本机无 Docker）与 FastAdmin Demo 像素级并排对照（未保留 before 截图）。

## P4 边界（会员管理与仪表盘）

- 已完成：`app/common/{model,service}` 会员域模型与共享服务（`UserService` 含 `List/EditGet/EditSave/Del/Multi/Adjust/MoneyLogList/ScoreLogList/SelectPage`、`UserGroupService`、`UserRuleService`）；余额/积分调整在事务内 `SELECT ... FOR UPDATE` 行锁 + `shopspring/decimal` 计算，负值拒绝并整体回滚，编辑页直接改 money/score 也会补写变动日志；后台接口 `user/user/{index,edit,del,multi,adjust}`（**不提供 user/user/add**）、`user/group/*`、`user/rule/*`、`user/money_log/index`、`user/score_log/index`；`GET /dashboard/index` 统计卡片、7 日注册趋势（Asia/Shanghai 自然日）与系统信息。
- 权限：`user/user/adjust` 复用 `user/user/edit` 节点；余额/积分日志接口未写入 `noNeedRight`（默认超管可用，其他角色需在“菜单规则”新增 `user/money_log` / `user/score_log` 节点并授权，独立页面 `views/user/money_log/index.vue`、`views/user/score_log/index.vue` 随之生效）。
- 前端：会员管理页（列表/通用搜索/无新增按钮/编辑长表单/批量启停/调整弹窗/余额与积分日志弹窗）、会员组页（权限树来自会员规则树）、会员规则页（嵌套树表、ismenu 开关、级联删除）、仪表盘页（统计卡片、ECharts 懒加载趋势图、系统信息、刷新）；`api/user.ts`。
- 未包含（P5 已完成）：视觉精修与截图回归、18 套皮肤/响应式专项走查、Playwright E2E、压测与索引优化、部署文档/镜像/Docker Compose 一键验证（Docker 本机未实测）→ 见 `docs/05-P5-验收报告.md`。

## P3 边界（通用 CRUD 与常规管理）

- 已完成：`app/common/query` 新增 `FINDIN/FINDINSET/FIND_IN_SET`；上传服务（普通上传 + 分片上传 `chunkid/chunkindex/chunkcount/filename/action=merge|clean`、SHA-1 去重命名、扩展名/MIME/图片校验、大小限制）与 `ajax/upload`；附件 `general/attachment/{index,select,edit,del,classify}`（无 add/multi，classify 内部校验 `general/attachment/edit`）；配置中心 `general/config/{index,add,edit,del,check,rulelist,selectpage,get_table_list,get_fields_list,emailtest}`（`add` 仅 `app_debug=true`，selectpage 数据表白名单）；个人资料 `general/profile/{index,update}`（改密后当前会话保持有效）；`ajax/{wipecache,category,area,icon,iconlist}` 与 `ajax/weigh` 支持 `category`；分类 `category/{index,add,edit,del,multi,selectpage}`；`admin:import-area --file <csv>` 导入地区数据。
- 前端：配置中心页面（按 `configgroup` 分组 Tab、23 种控件 + 内部 `bool`、`favisible` 行显隐、`cdnurl` 只读、开发环境新增/编辑/删除配置项）；附件管理页面（列表/通用搜索/上传/移动分类/编辑/删除/预览）与可复用 `AttachmentPicker`；个人资料页（资料/改密/头像/我的操作日志）；分类管理页（嵌套树表、拖拽排序、类型筛选、图片上传）；`FaTable` 列显隐/导出（xlsx/csv/json/xml/txt）、`FaUpload`、`FaEditor`（wangEditor 5 懒加载）、`FaSelectPage`、`FaRegion`、`FaTreeSelect`；配置自定义控件 `v-html` 内容经 DOMPurify 清洗。
- 配置说明：`config/admin.yaml` 新增 `app_debug` 与 `upload`（`maxsize/mimetype/chunking/chunksize`）；全局 BodyLimit 提升至 `upload.maxsize + 1MB`。
- 未包含（P4 起）：会员管理（`user/*`）、余额/积分日志、仪表盘统计与 ECharts；P5 的样式精修/E2E/压测/部署镜像。

## P2 边界（权限管理）

- 已完成：`auth/admin/{index,add,edit,del,multi,selectpage}`、`auth/group/{index,add,edit,del,multi,roletree}`、`auth/rule/{index,add,edit,del,multi}`、`auth/adminlog/{index,detail,del}`、`POST /admin/api/ajax/weigh`（仅 `auth_rule`）；可见角色范围约束（非超管只能管理自己所属组及后代组/成员，且不能授出超出父组与自身范围的规则）、`auth/rule/*` 仅超管、`auth/admin/multi` 与 `auth/group/multi` 恒拒绝；`app/common/query` 白名单查询核心、`app/common/pinyin` 拼音生成。
- 前端：`views/auth/{admin,group,rule,adminlog}` 四个页面与表单弹窗；`FaTable/FaPagination/FaCommonSearch/FaDialog/FaConfirm/FaTree/FaSwitch/FaIconPicker/FaDateRange` 与 `utils/validate.ts`、`utils/tableParams.ts`；规则同级拖拽排序（原生 DnD，调 `ajax/weigh`）、行内 ismenu 开关、批量启用/禁用、日志详情 JSON 格式化。
- 未包含（P3 起）：配置中心、附件/上传、个人资料、分类管理；查询引擎完整操作符（`FINDIN` 等）与导出；P4 会员与仪表盘。
