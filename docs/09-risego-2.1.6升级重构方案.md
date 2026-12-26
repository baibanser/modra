# Modra 升级 RiseGo v2.1.6 全面重构方案

> 状态：**已按本方案实施（决策：方案 A 对齐生成器闭环、Compose 同步 PG18、5 份占位配置类型化接线、git init 分阶段提交；2026-12-26）**
>
> 调研日期：2026-12-26
> 框架参考路径：`/Volumes/Development/website/Modra/risego`（HEAD = 正式标签 `v2.1.6`，提交 `988b8c5`）
> Modra 当前依赖：`github.com/baibanser/risego/v2 v2.0.2`，`storage/s3` 锁定在 v2.0.2 对应提交 `66f57bc`

---

## 一、实测结论与当前基线

本地 risego 仓库 HEAD 即正式标签 `v2.1.6`（`988b8c5`）。`storage/s3` 没有独立 semver 标签，与 v2.1.6 对应的最新代码快照提交为 `cc91428167d1`。

在 `/tmp` 临时副本中将依赖切到本地 risego `v2.1.6`（含本地 `storage/s3`）做了完整验证，验证完成后临时副本已清理，原项目 `go.mod`、配置与业务代码均未改动：

| 验证项（v2.1.6 临时副本） | 结果 | 说明 |
| --- | --- | --- |
| `go build ./...` / `go vet ./...` | ✅ 全部通过 | 含测试文件类型检查，v2.0.2 → v2.1.6 **公开 API 签名零破坏** |
| `go test ./... -short -count=1` | ✅ 全部通过 | 单测全绿，但覆盖不到本次升级的主要运行时行为收紧 |
| `rise doctor`（更新 `.risego-version` 后） | ❌ 1 项失败 | `模块注册表` 检查失败：`modules_gen.go` 被手工改过，不符合 `mod_<name>` 约定 |
| `rise make:module` / `make:resource` | ❌ 预检拒绝 | 报 `生成文件标记区缺失或重复: // <rise:module-imports>`（原子拦截，未落盘文件） |
| `rise make:resource --auth=required` | ❌ 预检拒绝 | 缺 `.risego-template` 且无 `middleware.TokenAuth`，被 `ProjectTemplate` 误判为 `minimal` |
| `rise doctor --security` | ❌ 1 项失败 | 当前 `.env` 文件权限为 `0644`，框架要求 `0600` |
| `config.LoadDotenv` 解析现有 `.env` | ✅ 通过 | 启用自动加载 `.env` 无语法障碍 |

### 重要前提说明

1. **未运行 `-tags integration` 测试**：现有集成测试包含 `DROP SCHEMA public CASCADE`、`DROP TABLE` 等破坏性操作，必须在**专用一次性 PostgreSQL 测试库**上执行，严禁指向业务库。
2. **当前 Modra 目录不是 git 仓库**：正式重构前必须先 `git init` 建立基线提交（或做完整目录备份），否则无法进行阶段 diff 与回滚。
3. **核心判断**：这次重构不是修编译错误，而是解决**“编译和单测全绿，但升级到 v2.1.6 后运行时行为、运维探针、迁移 checksum、CLI 工具链已悄悄改变”**的问题。

---

## 二、行为差异与代码映射（按优先级）

### P0-1：中间件双链拆分（ADR-102/103，最容易踩坑）

- **框架变化**：新增 `app.UseInfrastructure(...)`。`/healthz`、`/readyz`、`/metrics` 这三个精确路径（含它们的 405 响应）**只走基础设施链，不再走 `app.Use` 业务链**。
- **Modra 现状与风险**：`bootstrap/app.go:218-254` 把所有中间件（含 `RequestID/AccessLog/Metrics/Trace/Recover/SecurityHeaders/BodyLimit/CORS`）全部塞进了 `app.Use`。直接升级后，这三个端点会丢失日志、指标、Trace、panic 恢复、安全头和请求体限制。
- **重构动作**（对齐官方 `starter` 模板）：
  - `app.UseInfrastructure`：`RequestID` → `AccessLog` → `Metrics` → `Trace` → `Recover` → `SecurityHeaders`（保留 Modra 自定义 CSP）→ `BodyLimit` → `CORS`。
  - `app.Use`：`RateLimit` → `Session` → `csrfWithAPIExemption()`。放在业务链后，`BodyLimit` 仍先于 CSRF/表单解析执行，且 `SetBodyLimit` 统一由框架管控。
  - `/metrics` 保留处理器内部的 `METRICS_TOKEN` 常量时间 Bearer 校验（Modra 已做，符合框架“自鉴权”要求）。
  - 补充 httptest 回归测试：验证 `/healthz`、`/readyz` 不经 Session/CSRF/RateLimit 但具备安全头；`/metrics` 无 token 返回 401、有正确 token 返回 200。

### P0-2：请求上下文写入改用 `Context.SetContext`（ADR-102/103）

- **框架变化**：`Request().Context()` 改为按版本号惰性物化；文档明确**禁止直接赋值 `c.Context` 字段**，否则 `c.Request().Context()` 不会同步。新增 `c.SetContext(ctx) (restore func())`。
- **Modra 触发点（共 3 处直接赋值）**：
  - `app/admin/service/session.go:32`（`WithIdentity`）
  - `app/admin/service/session.go:49`（`SetOperationTitle`）
  - `app/api/service/session.go:26`（会员 `WithIdentity`）
- **重构动作**：
  - 认证中间件里的 `WithIdentity` 改为 `restore := c.SetContext(context.WithValue(c.Context, key, id)); defer restore()`，确保下游 `c.Request().Context()` 和 `c.Context` 都能读到身份，请求结束后再恢复。
  - `SetOperationTitle` 属于“内层 handler 写给外层日志中间件”的值，**不能在 handler 返回时 defer 恢复**，需使用请求级上下文写入。
  - **顺带修复存量 bug**：`app/admin/middleware/operation_log.go:36` 在 `next(c)`（第 40 行）**之前**就读取了 `title`，导致控制器调用 `SetOperationTitle` 一直不生效。重构时修正为在 `next(c)` 之后再读取 `OperationTitle(c)`。

### P0-3：健康检查与探针收敛

- 框架 `WithDB` 会让 `/readyz` 自动 Ping 数据库；`risego.WithHealthChecks(map[string]risego.HealthCheck{...})` 可补 Redis Ping。当前 Modra 使用 Redis 时 `/readyz` 并不检查 Redis。
- `Dockerfile` 的 `HEALTHCHECK` 目前打 `/api/v1/healthz`——那是业务分组路由（仍过 RateLimit/Session/CSRF，且只返回 `up` 不查依赖）。
- 建议：`risego.WithHealthChecks` 增加 `redis` 检查；Docker `HEALTHCHECK` 改为 `/readyz`（或 `/healthz`）；`/api/v1/healthz` 保留兼容现有外部调用。

### P1-1：数据层错误契约、行迭代收尾与事务护栏

- **行迭代错误上浮（ADR-099/100）**：`Rows.Err()` 现在统一返回迭代期的约束/死锁/超时错误并收尾 span 指标。脚本粗扫 Modra 有 **27 处 `rows.Next()` 循环附近未检查 `.Err()`**（需逐处人工复核），不补检查会把“中途报错的部分结果”当正常结果返回。
- **错误码默认状态统一（ADR-101）**：`invalid_argument`→422、`not_found`→404、`unauthorized`→401、`forbidden`→403、`conflict`→409、`timeout`→504、`client_closed`→499（未显式 `WithStatus` 时不再一律 500）。
  - Modra 服务层大量使用 `errs.Wrap(err, "internal_error", ...)` 包住框架已标准化的 DB 错误，会把 409 唯一冲突、504 超时重新压成 `internal_error`。建议新增统一 `dbError(err, msg)` helper：若底层已是 `*errs.Error` 则保留其 `Code/Status`（只补充脱敏文案），未知错误才落 `internal_error`。
  - `app/common/query/query.go` 对非法分页偏移、非法 JSON `filter/op` 返回裸 `fmt.Errorf/errors.New`，会被框架当 500 `internal_error` 处理，`response.MessageFor` 还会把文案吞成“操作失败”。应改为 `errs.NewError("invalid_argument", ...)`。
  - 后台 FastAdmin 协议 `{code:0, msg...}` + HTTP 200（`app/common/response`）不受影响，继续保持；主要影响直接 `return err` 给框架默认错误处理器的 `/api/v1` 和中间件短路响应。
- **事务守卫**：Modra 的 `FOR UPDATE` 均在 `tx.Query` 内、事务闭包扫描未发现用 `s.db` 替代 `tx` 的问题（现状良好）。建议在 `app_debug=true` 时用 `database.New(pool, database.WithDebugTxGuard())` 开启守卫（v2.1.6 已覆盖 `Raw/QueryRaw/Query/Exec`），防未来回归。
- **QueryBuilder 收紧项对 Modra 风险低**：Modra 业务查询以手写参数化 SQL（`db.Query/Exec`）为主，默认严格 `LIMIT` 范围（v2.0.2 起）、写路径拒绝 `Limit/OrderBy`、Upsert 42P10 部分唯一索引谓词（`UpsertWithOptions(..., WithConflictWhere(...))`）、`WhereJSONPath` 数值语义、`Column` 键名限制主要约束 QueryBuilder。
  - `WithoutRequireQueryLimit` 已被框架标记 Deprecated，**不要**用它做兼容开关（它只会恢复 `LIMIT 0` 空集）。
- **数据访问分层收敛（结构重构，可选分步做）**：框架注释将 `DB.Query/Exec` 定位为 ORM 上层通道，`QueryRaw/Raw` 定位为 Repository/migrate 内部通道。鉴于 CMS 有动态物理表和字段 DDL，**不建议一次性把所有 SQL 重写成 `orm`**；建议抽取窄接口 `Querier`（兼容 `*database.DB` 与 `*database.Tx`）+ 统一行扫描/错误归一 helper 收敛 service 重复代码，新增简单单表 CRUD 优先用 `orm`/QueryBuilder 默认路径。
- **缓存键安全**：Modra 现有 key（`admin:menu:*`、`cms:config` 等）均未触碰 v2.1.2 新增的 `__risego:` 保留前缀，也未使用 `cache.Lock`，无迁移负担。

### P1-2：迁移 checksum v2 与回滚预检（ADR-099）

- v2.1.2 起 checksum 升级为 `v2:<sha256>`（同时覆盖 Up+Down，列宽扩为 `VARCHAR(128)`）；`Rollback/Fresh` 会在执行任何 `Down` 前一次性校验目标批次 checksum。
- **上线顺序要求**：升级到 v2.1.6 后，**先执行一次 `migrate`** 把已应用迁移记录升级为 v2 checksum，再执行 `migrate:status` 或任何 rollback/fresh；若旧记录尚未升级，`rollback/fresh` 会被预检拒绝（应急才用 `--allow-legacy-checksum`）。
- 已应用的 15 个迁移文件**不要改动 Up/Down 内容**；`Column.Default` 新数字规则不影响现有 `"0.00"`、`0`、`"normal"` 等写法。`migrate:status` 改为纯只读（不建表、不拿排他锁）可直接受益。

### P1-3：配置、`.env` 自动加载与 CLI 选项（ADR-098 / v2.1.6 示例）

- 在 `New()` 第一行调用 `config.LoadDotenv(".env")`（已实测现有 `.env` 解析通过；进程 OS 环境变量优先，`RISEGO_NO_DOTENV=1` 可关，缺失 `.env` 合法，非法行启动即报错）。同步修改 `.env` 第 2 行“应用不会自动加载 .env”的注释和 `bootstrap/app.go:317` 的错误提示。
- `config/*.yaml` 中 `app/cache/index/queue/session.yaml` 目前全部注明“占位未加载”，实际读的是裸环境变量 `REDIS_ADDR`、`APP_ADDR`。建议收敛：
  - 方案：新增类型化 `AppConfig`（addr）、`CacheConfig`（driver/addr/password/db）并在 bootstrap 显式 `config.Load`；保留 `RISEGO_APP_ADDR`、`REDIS_ADDR` 作为兼容回退并写清优先级；不用的占位 yaml 删除或真正接线，避免误导运维。
  - `config.Load` 严格拒绝未知 YAML 字段，加载前先核对字段标签。
- `bootstrap/app.go:320` 的 `cli.Options` 补齐：
  - `ConfigDir: "config"` + `ConfigSchemas`（为 `log`、`database`、`admin`、`api`、`storage` 及新增配置注册 `config.Load[T]` 校验闭包），让 `config:check`（支持 `--json`）真正做类型化校验而非只查 YAML 语法。
  - 参照 `examples/blog-api` 把 `Execute()` 改为返回 `error`，由 `main` 统一记录退出；`Migrate` 关闭钩子、OTel `StageFlush`、DB/Redis `StageClose` 保持现状（已符合生命周期契约）。

### P1-4：模块注册表、生成器与 AI 资产闭环

当前 `app/admin/module.go` 等 3 个文件是只有空 `<rise:resources>` 的 `Register` 桩，真正路由在 `mount.go` 的 `Mount`，且 `admin/mount.go:207`、`api/mount.go:65` 内部还调用了 `Register`。`bootstrap/modules_gen.go` 手工重写后丢失了官方标记。有两条路线（见第四节决策项 1）：

#### 方案 A：对齐官方生成器闭环（推荐，工具链完全可用）

1. 重建 `bootstrap/modules_gen.go`，恢复 `// <rise:module-imports>` / `// <rise:modules>` 标记区、`<rise:module-imports>` 内 `mod_admin` / `mod_api` / `mod_index` 别名导入，并让标记区在各自的 `g` 分组里调用 `mod_<name>.Register(g, db, auth)`（满足 `doctor` 的正则与固定字符串检查）。
2. `module.go` 保持官方固定签名 `Register(g, db, auth)`，只放 `<rise:resources>` 自动生成路由；**删除 `mount.go` 内对 `Register` 的内部调用**，避免 `Mount` 与 `modules_gen.go` 双调用重复注册路由。手写路由继续由 `routes.RegisterAdmin/API/Index` 走 `Mount(g, deps)` 注入完整 `Deps`。
3. **认证包装必须替换**：生成路由的 `auth` 参数不能传现在的 `routes.RequireAuth`（`routes/auth.go` 检查 `c.User() != nil`，而 Modra 后台/会员登录把身份存在自定义 `Identity` 中、从不调 `SetUser`，传它会 100% 返回 401）。应在 `modules_gen.go` 各模块分组内用局部变量 `auth` 传入该模块真实的登录鉴权包装（后台 Session 守卫 / 会员 `userAuth` 对应包装）。
4. 新增 `.risego-template`（建议 `admin` 或 `api`，避免被识别为 `minimal` 拦截 `make:resource`）；`.risego-version` 更新为 `v2.1.6`。注意 `make:resource` 生成的 `RegisterXRoutes` 是相对路径 `/<table>`，会拼在所在 `g` 的分组前缀下（如 `/admin/api/<table>`），符合预期；但它生成的 Service 构造调用是 `NewXService(db)`，新资源生成后需人工核对接口。

#### 方案 B：明确纯手写装配，放弃生成器接管

- 将 `bootstrap/modules_gen.go` 改名为非 `_gen` 文件名（如 `modules.go`）。`doctor` 的 `checkModuleRegistry` 只在 `bootstrap/modules_gen.go` 存在时检查，改名后自动按“非生成式项目”跳过；同时清理 3 个无用的空 `module.go` 桩。
- 成本最小、不改编译结构，但以后 `make:module` / `make:resource` 不能直接用（只能在临时目录生成后手工搬运路由）。如果 Modra 后续基本不做单表标准 CRUD，这条路线更诚实干净。

#### AI 资产与 doctor 收尾（A/B 都要做）

- 安装严格匹配的 CLI：`go install github.com/baibanser/risego/v2/cmd/rise@v2.1.6`（`ai:sync` 会强制校验 CLI 版本与 `go.mod` 依赖版本完全一致）。
- 执行 `rise ai:sync`（**不加 `--force`**）：它会补齐 `.agents/skills/`、`AGENTS.md`、`CLAUDE.md` 及受管版本块。由于 Modra 没有 `TokenAuth`，模板自动识别出的 `AGENTS.md` 可能按 minimal/api 描述认证——但 `ai:sync` **只在 `AGENTS.md` 缺失时创建，后续同步不会覆盖已有文件**，所以第一次生成后应立即人工改写成 Modra 的真实约定（四模块边界、`/admin/api` 前缀、Session+CSRF 与 Bearer 会员认证、自定义 `Deps` 装配等），并把 Modra 特有事实补进受管块之外。
- `chmod 600 .env`（并把 `.env` 保持在 `.gitignore` 内）消除 `doctor --security` 报错。

### P2：顺手可用的 v2.1.x 新能力与收紧项

- **错误响应与压缩修复（免费收益）**：v2.1.4 起错误包络覆盖成功响应时会清理残留 `Content-Length`/`ETag`/`Content-Encoding`（修复错误体截断）；`Compress` 会压缩映射后的 JSON 错误体，且**不再压缩 `206 Partial Content`**（对 Modra 音视频/下载 Range 请求有利）。若后续引入 `Compress` 中间件，注意避开 SSE/流式接口。
- **405/Where 行为微调**：`GET` 路由的 405 `Allow` 头现在包含 `HEAD`；`Where` 约束不匹配统一返回 404 而非 405。若有断言 `405` 的旧路由测试需同步更新。
- **`Context.SetBodyLimit(n)`**：可用于在分片上传、地区数据 CSV 导入等特定路由单独收紧或放宽请求体上限，替代单纯依赖全局 `MaxSize + 1MB`。
- **分页死代码清理**：`bootstrap/app.go:196` 注册了 `pagination` 模板函数（内部 `paginate.Links` 在 v2.0.3 起对 `BaseURL` 强制站内路径校验），但 `view/cms/partials/pagination.html` 实际是手写 `<nav>` 分页、并未调用该函数。建议删除无用函数注册，或统一改造为 `paginate.PageInfo + Links`。
- **PG 18 运维门槛（重要）**：risego 自 v2.0.1 起支持矩阵收窄为 **PostgreSQL 18**，`rise doctor` 遇到 PG < 18 会直接报错。Modra `docker-compose.yml` 仍是 `postgres:16-alpine`，`.env.example` 写的是 PG 16+。建议升级到 `postgres:18-alpine` 并同步文档；**注意官方 PG18 镜像数据目录结构变更，数据卷应挂载到 `/var/lib/postgresql` 而非旧 `/var/lib/postgresql/data`，已有 `modra_pgdata` 不能不改配置直接挂新镜像启动，须用逻辑备份/`pg_dump` 恢复或 `pg_upgrade` 迁移**。
- **S3 与依赖版本**：`go.mod` 升 `github.com/baibanser/risego/v2 v2.1.6`，`github.com/baibanser/risego/storage/s3` 用 `go get github.com/baibanser/risego/storage/s3@cc91428167d1` 对齐到 v2.1.6 对应代码快照。临时 tidy 验证会联动升级 AWS SDK v2（S3 `v1.119.2` 等）、`x/crypto v0.62.0`、`klauspost/compress v1.21.0`。**正式提交的 `go.mod` 不要保留指向 `/Volumes/...` 本地路径的 `replace`**（本地联调可用临时 `go.work` 或不入库的临时 replace）。

---

## 三、分阶段实施步骤（每阶段独立验证、独立提交）

| 阶段 | 核心工作 | 验收门禁（通过后才进下一阶段） |
| --- | --- | --- |
| **0. 基线保护** | `git init` 提交基线（确认 `.gitignore` 排除 `.env`）、`chmod 600 .env`；准备**专用一次性 PG18 测试库**（与业务库隔离）和测试 Redis | `git status` 干净；确认测试环境变量 `RISEGO_TEST_PG_DSN` 指向专用库 |
| **1. 依赖最小升级** | `go.mod` 升 `v2.1.6` + S3 pin 对齐提交 `cc91428167d1`，`.risego-version` 改 `v2.1.6`；暂不改业务代码 | `go mod tidy`、`go build ./...`、`go vet ./...`、`go test ./... -short -count=1` 全绿 |
| **2. HTTP 与上下文契约** | `UseInfrastructure` / `Use` 双链拆分；3 处 `SetContext` 改造；修 `operation_log.go` 标题读取时机；`WithHealthChecks` 加 Redis；Docker `HEALTHCHECK` 改 `/readyz` | 新增中间件链测试全过：`/healthz`/`/readyz` 不经 Session/CSRF/RateLimit 且有安全头；`/metrics` 无 token 401、有 token 200；`IdentityFrom` 与 `c.Request().Context()` 同步一致；后台 CSRF/登录限流行为不变 |
| **3. 配置、CLI 与模块注册** | `LoadDotenv`；收敛/清理占位 yaml；接 `ConfigDir`+`ConfigSchemas`；`Execute() error`；按选定方案 A 或 B 落地 `modules_gen.go`/`module.go`/`Mount` 去重与模块专属 `auth`；补 `.risego-template` | `go run . config:check --json`、`rise doctor`、`rise doctor --security` 全过（`ok:true`）；`route:list --json` 路由数量与前缀与升级前基线 diff 一致（除刻意调整项） |
| **4. 数据层与迁移加固** | DB 错误保留 Code/Status helper；逐处补齐 `rows.Err()`；`query.go` 参数错误改 `invalid_argument`；debug 开 `WithDebugTxGuard`；按需引入 `Executor` 接口收敛 DB/Tx helper | 在**专用测试库**先跑 `go run . migrate` 升级 checksum v2；再跑 `RISEGO_TEST_PG_DSN=... go test -tags integration -p 1 ./... -count=1`（与 Makefile 一致）全绿；`migrate:status` 只读检查正常 |
| **5. PG18、AI 资产与总回归** | compose 升 PG18（按新卷路径并做数据迁移演练）；安装 v2.1.6 CLI 跑 `rise ai:sync`（无 `--force`）并人工校订 `AGENTS.md`；`Makefile` 增加 `doctor`/`config-check` 目标 | `gofmt -l`、`go vet ./...`、`go test -race ./... -count=1`（单测）+ 集成测试；`rise doctor --json` 全绿；前端 `npm run check:deps`/`npm run build` 与现有 e2e 流程通过 |

### 回滚原则

每阶段一个独立 git commit；`v2.1.6` 对 schema 的改动只是 `rise_migrations.checksum` 扩宽（向后兼容）和 checksum 值升级，回滚**应用二进制/镜像**不影响 `serve` 运行；但回退到旧版二进制后不要再执行旧版 `migrate:rollback`，以免对 `v2:` checksum 误判。

---

## 四、实施前待确认的 3 个决策项

1. **模块与生成器路线**：选 **A（对齐官方标记与 `module.go` 注册闭环，恢复 `make:resource` 与 doctor 检查）** 还是 **B（改名为手写 `modules.go` 彻底脱离生成器，改动最小）**？
   - 建议：**A**，让工具链完整可用；若后续几乎不新增单表标准 CRUD，也可选 B。
2. **PostgreSQL 18**：生产/本地数据库是否具备升到 PG18 的条件？
   - 如果业务库暂时留在 PG16，框架核心 SQL 和单测虽可跑，但官方支持矩阵和 `rise doctor` 都按 PG18 卡线，需明确作为已知风险记录。
3. **占位配置 yaml**：`app.yaml`/`cache.yaml`/`session.yaml` 等 5 份当前未加载的占位文件，是**接线成真正的类型化配置**（推荐，消除裸 `REDIS_ADDR` 等散落 env）还是**直接删除**、维持环境变量控制？
