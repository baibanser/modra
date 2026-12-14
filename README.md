# Modra

Modern Go application framework with a ThinkPHP 5.1-style developer experience, a Laravel-inspired architecture, and AI-native contracts.

## Status

`v0.5c` — CLI & Manifest (contract closeout). `console`, module commands, `App.RunConsole`, route introspection, `modra.api.json` generation (modules/routes/config/migrations/commands plus AST-scanned public API), `module:list` / `route:list` / `api:dump` / `check` (`modules`/`packages`/`api`/`agents`), `ai:context`, and root `AGENTS.md` contract checks are implemented. P0 APIs remain frozen; provisional packages remain provisional until a later freeze audit.

Implemented:

- `modra`: App lifecycle (`New` / `Configure` / `Boot` / `RunHTTP` / `RunConsole` / `Shutdown`), `Handler`, state, `Config`, global middleware, validator/renderer injection, registered DB lifecycle (`DB` option, `App.DB`, `App.NamedDB`), and console output (`ConsoleOutput`).
- `module`: application modules with prefix, dependencies, middleware, migrations, commands, config targets, boot/shutdown.
- `web`: `Context` (including request-scoped `SetValue`/`Value`), JSON/HTML/Redirect/NoContent, strict `BindJSON`, `Validate`, cookies, session access, unified errors, request ID, recovery, `ErrNoRows` → 404.
- `routing`: methods, groups, params, wildcards, `Where`, 404/405, route names, conflict detection, and read-only route snapshots (`Routes` / `RouteInfo`).
- `config`: programmatic config view, typed `Get[T]`/`Decode`, module config whitelist.
- `validation`: `validate` tags, field errors, 422.
- `session`: AES-GCM cookie sessions, regenerate/destroy, CSRF.
- `view`: `html/template` layout/content/partials with auto-escaping.
- `database`: PostgreSQL pool, `Rows/Row`, `Tx`, Query Builder, scanning, pagination, `InsertGet`.
- `database/raw`: raw SQL / raw order types.
- `database/migration`: SQL migrations, version table, advisory lock, checksum, `Down`/rollback, `RunCLI` (`migrate`/`status`/`rollback`).
- `database/schema`: single-statement `Create`/`Drop` with a small `Blueprint`.
- `orm`: typed `Model[T]`/`Query[T]`, CRUD, timestamps, hooks, soft delete, HasOne/HasMany/BelongsTo preloading, `WithTx`.
- `cache`: JSON values with TTL, thread-safe `Memory` store, `Namespace`/`WithPrefix`, `Remember`.
- `storage`: `Disk` interface and `Local` disk (path confinement via `os.Root`, atomic writes, public URLs).
- `auth`: bcrypt password hashing, `User`/`Guard`, `SessionGuard`/`TokenGuard`, `Require` middleware, `Policy`/`Gate`/`RBAC`.
- `console`: stdlib command definitions (`Command`/`Argument`/`Option`/`Invocation`/`Run`), parsing, validation and help; `App.RunConsole` dispatches built-in and module commands without calling `os.Exit`.
- `internal/manifest` + `internal/contract` + `modra.api.json`: deterministic `modra.modules/v1` manifest, strict decode, package-boundary/Example/API-rule checks, `ai:context`, and `AGENTS.md` managed-block verification; enforced by `TestManifestSnapshot` and `TestRepositoryContract` in CI.
- `testkit`: isolated test Apps, schema-per-test DBs, App options.

Not yet: Redis/PostgreSQL cache drivers, S3/COS storage, OAuth2/OIDC and password-reset flows; BelongsToMany/polymorphic relations, schema alter/drift/index builder, migration `fresh`/generator, import-boundary analyzer, universal `cmd/modra` binary, and event/queue features (v0.6+).

## Quick start

### Login / form / template example

```bash
make web
# or
SESSION_KEY=$(openssl rand -hex 32) go run ./examples/web
```

Open `http://localhost:8080/login` and sign in with `admin@example.com` / `secret`.
The example demonstrates form validation, CSRF, encrypted cookie sessions, session fixation rotation, logout, and auto-escaped templates.

### HTTP example

```bash
go run ./examples/hello
```

```bash
curl -i http://localhost:8080/
curl -i http://localhost:8080/hello/Modra
curl -i -X POST http://localhost:8080/echo \
  -H 'Content-Type: application/json' \
  -d '{"message":"hi"}'
```

### Multi-module example (admin + api)

The example uses local PostgreSQL 18; override with `MODRA_DB_DSN`.

```bash
make multi
```

```bash
curl -i http://localhost:8080/admin/users   # X-Module: admin, page_size=10
curl -i http://localhost:8080/api/ping      # X-Module: api, version=v1
curl -i http://localhost:8080/api/users     # 404
curl -i http://localhost:8080/admin/ping    # 404
```

### PostgreSQL blog example

```bash
make blog
```

```bash
curl -i http://localhost:8080/posts
curl -i -X POST http://localhost:8080/posts \
  -H 'Content-Type: application/json' \
  -d '{"title":"hello","body":"world"}'
curl -i http://localhost:8080/posts/1
curl -i -X PUT http://localhost:8080/posts/1 \
  -H 'Content-Type: application/json' \
  -d '{"title":"updated","body":"body","published":true}'
curl -i -X DELETE http://localhost:8080/posts/1
```

Migrations run automatically on startup through `migration.RunCLI` and are idempotent. The example uses the ORM (`orm.NewModel[Post]`) and registers the database with `modra.DB`; the App closes the pool on shutdown.

### CLI / manifest example

```bash
go run ./examples/cli module:list --json
go run ./examples/cli route:list --json
go run ./examples/cli demo:ping
go run ./examples/cli api:dump --out /tmp/modra.api.json --root .
```

Applications own their CLI entrypoint by calling `app.RunConsole(ctx, os.Args[1:])` (with `modra.ConsoleOutput` for tests/custom writers). Built-in commands: `module:list`, `route:list`, `api:dump` (`--check`, `--out`, `--root`), `check [modules|packages|api|agents]`, `ai:context --json`, `migrate`, `migrate:status`, `migrate:rollback`, and `help`. Contract reference: `AGENTS.md`; public snapshot: `modra.api.json`.

## Test

Unit tests do not need PostgreSQL:

```bash
go test ./...
go test -race ./...
go vet ./...
gofmt -l .
```

Integration tests use `MODRA_TEST_DSN` and create a unique schema per test:

```bash
make test-db
# or
MODRA_TEST_DSN='postgres://root:root@127.0.0.1:5432/postgres?sslmode=disable' \
  go test -race ./...
```

If `MODRA_TEST_DSN` is empty, DB integration tests skip.

## Repository scope

Architecture notes and planning documents are intentionally kept outside this repository. Runnable examples live under `examples/`:

- `examples/hello` — minimal HTTP app.
- `examples/multi` — admin/api modules with config and migrations.
- `examples/blog` — PostgreSQL CRUD with the ORM.
- `examples/web` — login, form validation, session, CSRF, templates.
- `examples/cli` — console commands, route/module listing and manifest dump without a database.
- `AGENTS.md` — agent rules plus a generated contract block (`check agents` verifies it).

## License

TBD.
