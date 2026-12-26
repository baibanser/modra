# AGENTS.md — Modra 开发规则（AI 代理必读）

本文件适用于 Modra 仓库（模块 `github.com/baibanser/modra`，<!-- risego:version:start v2.1.6 -->框架版本 v2.1.6<!-- risego:version:end -->，依赖 `github.com/baibanser/risego/v2`）。**只约束业务应用开发**：不要修改框架本身或为业务需求改动框架公开 API。

> 说明：`.agents/skills/` 为框架内置通用技能（编译验证示例），但本项目的认证、配置、数据层与模块装配以下文 Modra 自有约定为准（通用模板里的 TokenAuth 默认装配、Laravel 风格时间列、payments 示例等**不适用于本项目**）。

## 1. 技术栈与架构边界

- Go 1.27 + RiseGo v2.1.6（`storage/s3` 对齐快照）+ PostgreSQL 18（RiseGo 支持矩阵仅 PG18，`rise doctor` 对更低版本报错；Compose 使用 `postgres:18-alpine`，数据卷挂 `/var/lib/postgresql`）+ Redis 7（可选，生产强烈建议）+ Vue 3 / Vite 6（`web/` → `public/admin`）。
- **唯一装配点**：`bootstrap/`（`bootstrap/app.go` 的 `New/Execute`、`bootstrap/config.go` 类型化配置与 Schema、`bootstrap/modules_gen.go` 模块注册表）。无全局 DI 容器、无 `init()` 自动注册、无 Facade。
- **目录与四模块边界**（`bootstrap/module_boundary_test.go` 强校验）：
  - `app/admin/` → `/admin/api`（FastAdmin 协议）
  - `app/api/` → `/api/v1`（会员接口与公开 CMS 只读接口）
  - `app/index/` → 根路由（前台 CMS 伪静态页面）
  - `app/common/` 共享层（不得 import admin/api/index）
  - 层内依赖方向：`controller → service/validate/model`、`service → model/settings`、`routes → controller`；跨模块协作通过接口抽象 + bootstrap 注入（`admin.Deps` / `api.Deps` / `index.Deps`）。
- 模块根 `app/<module>/module.go` 只保存 `rise` 生成资源路由（`<rise:resources>` 标记区）；手写路由在 `app/<module>/mount.go`。`modules_gen.go` 的 `registerModules` 通过 `routes.RegisterAdmin/API/Index` 回调在**各模块同一分组内**调用 `mod_<name>.Register(g, db, auth)`，与手写路由共享分组中间件；**禁止在 `Mount` 内再次调用 `Register`**（会重复注册且丢失分组中间件）。
- 生成资源路由的 `auth` 参数必须使用模块专属包装：后台 `routes.RequireAdminIdentity`（检查 `admin/service.IdentityFrom`）、会员 `routes.RequireUserIdentity`（检查 `api/service.IdentityFrom`）、前台 `routes.NoAuth`；**禁止使用 `c.User()` 判定认证**（Modra 从不调用 `SetUser`）。
- `.risego-template` 固定为 `admin`（避免 `minimal` 误判导致 `make:resource --auth=required` 预检拒绝）；`.risego-version` 为 `v2.1.6`。
- `rise make:module` 新增模块由生成器自动登记到 `modules_gen.go` 的扩展落点（默认 `/api/v1` + `RequireUserIdentity`，可直接编译）；如需挂到 `/admin/api` 或根路由，按 `registerModules` 内对应分组手工调整鉴权包装并保持 `doctor` 的 `mod_<name>.Register(g, db, auth)` 约定。

## 2. HTTP 中间件与请求上下文（ADR-102/103）

- **基础设施链**（`app.UseInfrastructure`，`infraMiddlewares`）：`RequestID → AccessLog → Metrics → Trace → Recover → SecurityHeaders（Modra 自定义 CSP）→ BodyLimit(maxsize+1MB) → CORS`。作用于全部请求，含内置 `/healthz`、`/readyz`、自鉴权 `/metrics` 及其 405 响应。
- **业务链**（`app.Use`，`businessMiddlewares`）：`RateLimit → Session → csrfWithAPIExemption`。仅作用于业务路由：`/healthz`、`/readyz`、`/metrics` 不经限流/Session/CSRF，但同样具备日志、指标、Trace、Recover、安全头与请求体限制。
- `/api/v1/healthz` 是业务兼容探针（保留）；`/readyz` 检查数据库与已配置的 Redis（`WithHealthChecks`），Dockerfile `HEALTHCHECK` 使用 `/readyz`；`/metrics` 仅配置 `METRICS_TOKEN` 时注册，内部常量时间校验 `Authorization: Bearer <token>`。
- **上下文写入禁止直接赋值 `c.Context`**：统一用 `c.SetContext(ctx)`（同步 `Request().Context()`）。`WithIdentity` 返回 `restore`，认证中间件在 `defer restore()` 后再 `return next(c)`；`SetOperationTitle` 是内层控制器写、外层 `OperationLog` 在 `next(c)` **之后**读取，不做立即恢复；修复时保持该读取顺序。
- 响应冲突与错误包络：控制器返回 `error` 即丢弃已写缓冲；使用 `c.JSON/c.Success/c.View/c.Stream` 等，不直接写 `c.Writer()`。后台 FastAdmin 协议继续用 `app/common/response`（HTTP 200 + `{code,msg,data}`）。

## 3. 认证与协议

- 后台：`middleware.AdminAuth`（Session `fastadmin_session` + safecode + keeplogin，身份写入 `admin/service.Identity`）→ `AdminPerm`（FastAdmin 规则树）→ `OperationLog`（写请求审计，`SetOperationTitle` 注入标题）。分组仍执行 CSRF。
- 会员 API：`api/middleware.UserAuth`（`Authorization: Bearer <JWT HS256>`，身份写入 `api/service.Identity`）；`/api/v1` 跳过 Cookie CSRF 校验（不读取 Cookie）。会员注册/登录/资料等见 `app/api/routes/user.go`。
- 登录双层限流：后台 `LoginRateLimitDual`（账号+IP / IP），会员登录/注册同款；全局限流 `RATE_LIMIT_PER_MIN` 默认 600。
- 密码：Argon2id PHC（`app/common/password`）；登录密钥 `ADMIN_KEEP_LOGIN_SECRET` → `RISEGO_AUTH_SECRET` → 开发期随机并告警。

## 4. 配置与 .env

- `bootstrap.New()` 第一行调用 `config.LoadDotenv(".env")`：进程环境变量优先、缺失合法、`RISEGO_NO_DOTENV=1` 关闭；`.env` 保持 `0600` 且不入库。
- 类型化配置（`bootstrap/config.go`，全部通过 `config.Load[T](name, config.WithDir("config"))` 严格加载，YAML 未知字段报错）：
  - `app.yaml`：`addr`；优先级 `RISEGO_APP_ADDR` > `app.yaml` > 旧 `APP_ADDR` > `":8080"`。
  - `cache.yaml`：`driver`（`memory` 默认 / `redis`）、`addr`、`password`、`db`；优先级 `RISEGO_CACHE_*` > `cache.yaml` > 旧 `REDIS_ADDR`（仅 addr 回退，触发 `driver=redis`）> 默认 memory。`driver=redis` 缺 addr 启动失败。
  - `session.yaml`：`cookie_name`、`idle_timeout`、`absolute_timeout`；优先级 `RISEGO_SESSION_*` > `session.yaml` > `admin.yaml` 旧 `session_*` 字段（兼容回退）> 默认值（`fastadmin_session` / 30m / 24h）。`session_insecure` 与 `ADMIN_SESSION_INSECURE` 仍在 admin/环境层处理。
  - `queue.yaml`（`driver=postgres`、`concurrency`）与 `index.yaml`（空类型占位）：启动期与 `config:check` 仅做类型化校验，当前无运行时消费方；新增字段须先扩展 `bootstrap/config.go`。
  - 其余：`log.yaml`、`database.yaml`、`admin.yaml`（`app/admin/settings.Config`）、`api.yaml`（`app/api/settings.Config`）、`storage.yaml`（`app/common/storage.Config`）。
- `Execute()` 返回 `error`，由 `main.go` 统一记录并设置退出码；`cli.Options` 固定传 `ConfigDir: "config"` 与 `ConfigSchemas: configSchemas()`（10 个 Schema）。
- 修改配置字段后运行 `go run . config:check --json`。

## 5. 数据层、SQL 与迁移

- 错误包装统一用 `dberr.Wrap(err, msg)`（`app/common/dberr`）：若底层已是 `*errs.Error` 保留 `Code/Status/Meta/cause`，仅替换脱敏文案；未知错误才落 `internal_error`。**禁止**用 `errs.Wrap(err, "internal_error", ...)` 包住 DB/服务层返回的框架错误（会吞掉 409/404/504 等语义）。
- 参数校验错误返回 `errs.NewError("invalid_argument", ...)`（默认 422），例如 `app/common/query/query.go` 的偏移上限、非法 `filter/op` JSON、类型/时间解析失败。
- **每个 `rows.Next()` 迭代都必须检查 `rows.Err()`**：循环结束后检查；单行查询在 `!rows.Next()` 分支内先检查 `rows.Err()` 再返回 not_found，并在 `Scan` 后检查；`if rows.Next()` 存在性查询在 `Close` 前记录 `Err()`。不得把迭代/扫描错误吞成“无记录”或部分结果。
- 事务：`db.Transaction(ctx, func(ctx, tx){...})` 内所有 SQL 只走 `tx`；`app_debug=true` 时启用 `database.WithDebugTxGuard()`，`FOR UPDATE` 等行锁在事务内完成。
- SQL 以参数化手写查询为主（`$n` 占位、白名单字段拼 `WHERE/ORDER BY`，标识符经 `QuoteIdent`/白名单）；简单单表 CRUD 可优先使用框架 `orm`/QueryBuilder 默认路径（不要使用已废弃的 `WithoutRequireQueryLimit`）。金额使用 `shopspring/decimal`（禁止 float 金额）。
- 迁移位于 `database/migrations/`（当前 15 个，**不要修改已应用迁移的 Up/Down 内容**）。v2.1.2+ checksum 为 `v2:<sha256>` 且覆盖 Up+Down，列宽已扩为 128；升级二进制后**先执行一次 `migrate`** 规范化 checksum，再执行 `migrate:status` 或 rollback/fresh（应急才用 `--allow-legacy-checksum`）。集成测试会 `DROP SCHEMA`，只能指向一次性专用库（`RISEGO_TEST_PG_DSN`，如 `modra_test`），严禁指向业务库。

## 6. 本地验证命令（改完代码必须运行）

```bash
gofmt -l main.go bootstrap routes app database
go vet ./...
go test ./... -short -count=1
go run . config:check --json
go run . route:list --json
rise doctor --json
rise doctor --security --json
```

- 集成测试（仅专用测试库）：`RISEGO_TEST_PG_DSN='postgres://.../modra_test?...' go test -tags integration -p 1 ./... -count=1`（或 `make test-integration`）。
- 前端：`cd web && npm run check:deps && npm run build`；E2E 前置 `make e2e-db`（仅 `*_e2e` 库）。
- `make` 已提供 `doctor` / `doctor-security` / `config-check` 目标。

## 7. 按需阅读 Skills（`.agents/skills/`）

写相关模块代码前可按需读对应技能，但与本文件冲突时以本文件（Modra 约定）为准：`risego-routing`、`risego-controller`、`risego-request`、`risego-validation`、`risego-database`、`risego-orm`、`risego-cache-session`、`risego-auth`、`risego-storage-mail`、`risego-observability`、`risego-testing`、`risego-deployment`、`risego-project`、`risego-queue`、`risego-schedule`、`risego-plugin`。

## 8. 同步 / 升级 AI 规则

- 升级框架版本（`go get github.com/baibanser/risego/v2@<version>` 并安装同版 `rise` CLI）后运行 `rise ai:sync` 刷新 `.agents/skills/`；它不会覆盖本文件（除非 `--force`，本项目禁止随意 `--force` 覆盖已校订的 Modra 约定）。
- 查阅框架文档：`rise docs` 或 `https://pkg.go.dev/github.com/baibanser/risego/v2`。
