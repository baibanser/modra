# Modra Agent Guide

This repository is the Modra Go framework. Treat `modra.api.json` as the
machine-readable contract for modules, routes, config schema, migrations,
commands and public API symbols.

## Rules

1. Read `modra.api.json` and `docs/02-http/API_CONVENTIONS.md` before changing
   public API or routes. Do not invent public APIs that are not in the manifest.
2. Keep modules explicitly registered. Do not add runtime directory scanning,
   `init()` global registries, or package-level mutable service locators.
3. Respect package boundaries: do not add forbidden imports (`web` must not
   import `routing`/`view`/`session`/`auth`, `database` must not import `orm`,
   `module` must not import the root package, production code must not import
   `testkit`), and do not add public packages outside `PACKAGE_BOUNDARIES`.
4. Forbidden public names: `Find`, `All`, `Resolve`, `SetConfig`, `App.Run`,
   `Query.Where`, untyped `database.Query.Get`, and `OrderBy` with a raw
   direction string. Use `RunHTTP` / `RunConsole`, `WhereEq` / `WhereOp`, and
   `OrderBy(column, Direction)`.
5. Every public package must keep at least one runnable Example with an
   `// Output:` comment. Update Examples when changing public API.
6. When public API, routes, config schema, migrations or commands change:
   update `modra.api.json` (see contract checks), update documentation, and
   update affected Examples.
7. `docs/` is local architecture material and is intentionally ignored by Git.
   `AGENTS.md` and `modra.api.json` are tracked contract files.
8. Library code must not call `os.Exit`; return errors and let `main` decide the
   exit code.
9. Background workers, schedulers, and relays must honor context cancellation;
   `RunHTTP` starts `modra.Background` components and stops them before module
   shutdown and database close.
10. Do not use global OpenTelemetry providers; pass an explicit
    `*observability.Telemetry` to App, queue workers, scheduler, and DB config.

## Contract checks

Applications own their CLI entrypoint via
`app.RunConsole(ctx, os.Args[1:])`. Useful built-in commands:

- `api:dump --check --root . --out modra.api.json`
- `check packages --root .`
- `check api --root . --out modra.api.json`
- `check api --root . --out modra.api.json --base compat/v0.7.0.json`
- `check agents --root . --file AGENTS.md`
- `check modules`
- `ai:context --json`

For the framework repository itself run:

```bash
go test . -run '^(TestManifestSnapshot|TestRepositoryContract)$' -count=1
go test ./internal/contract ./internal/manifest -count=1
```

The managed block below is generated from the framework version and public
package allowlist. Do not edit it by hand.

<!-- modra:contract:begin -->
Framework: v0.7.0
Public packages:
- github.com/modra-framework/modra
- github.com/modra-framework/modra/auth
- github.com/modra-framework/modra/cache
- github.com/modra-framework/modra/config
- github.com/modra-framework/modra/console
- github.com/modra-framework/modra/database
- github.com/modra-framework/modra/database/migration
- github.com/modra-framework/modra/database/raw
- github.com/modra-framework/modra/database/schema
- github.com/modra-framework/modra/event
- github.com/modra-framework/modra/module
- github.com/modra-framework/modra/observability
- github.com/modra-framework/modra/orm
- github.com/modra-framework/modra/queue
- github.com/modra-framework/modra/queue/outbox
- github.com/modra-framework/modra/queue/postgres
- github.com/modra-framework/modra/routing
- github.com/modra-framework/modra/scheduler
- github.com/modra-framework/modra/session
- github.com/modra-framework/modra/storage
- github.com/modra-framework/modra/testkit
- github.com/modra-framework/modra/validation
- github.com/modra-framework/modra/view
- github.com/modra-framework/modra/web
Contract checks: app.RunConsole(ctx, args) -> "api:dump --check", "check packages", "check api", "check agents", "ai:context --json"
<!-- modra:contract:end -->
