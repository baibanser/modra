# Changelog

All notable changes to Modra are documented in this file. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.7.0] - 2026-12-15

### Added

- API compatibility gate: `check api --base <snapshot>`, `internal/manifest`
  compatibility comparison, and the `compat/` release baseline.
- Field-level API snapshots: full struct and interface definitions, declared
  const/var types, type aliases, and generic type parameters in
  `modra.api.json`.
- `VERSIONING.md`, `SECURITY.md`, `CHANGELOG.md`, and MIT `LICENSE`.
- CI quality gates: unit-only job, build check, coverage threshold,
  `golangci-lint`, and short smoke fuzz runs.
- Benchmarks for routing, validation, scheduler, database SQL building, and
  web JSON handling; fuzz targets for scheduler, routing, console, and
  validation parsers.

### Changed

- The repository and Go module path moved to `github.com/baibanser/modra`
  (previously `github.com/modra-framework/modra`); all imports, manifest paths,
  and compatibility baselines now use the new path.
- `signature` text in `modra.api.json` now contains complete type definitions
  instead of `type X struct` / `type X interface` placeholders.

## [0.6.0] - 2026-12-15

### Added

- `event`: typed synchronous event bus, module listeners, trace propagation.
- `observability`: explicit OpenTelemetry tracer/meter providers, HTTP and pgx
  instrumentation, W3C trace context propagation. No global providers.
- `queue`: job envelope, driver contract, worker with concurrency, timeout,
  retry/backoff, dead-letter, graceful release, idempotency and tracing.
- `queue/postgres`: PostgreSQL driver using `FOR UPDATE SKIP LOCKED`.
- `queue/outbox`: transactional outbox writes and relay.
- `scheduler`: 5-field cron parser and single-process scheduler.
- App background supervision (`modra.Background`) and `database.Config.QueryTracer`.

## [0.5.0] - 2026-12-15

### Added

- `console` package and `App.RunConsole` as the application CLI entrypoint.
- Deterministic `modra.api.json` manifest, `api:dump`, `check modules`,
  `ai:context`, and the `AGENTS.md` managed contract block.
- Package-boundary, Example, and API-rule checks in `internal/contract`.
- `cache`, `storage`, and `auth` packages (v0.5b), and full data-layer
  foundations for migration rollback and ORM preloading (v0.5a).

## [0.4.0] - 2026-12-14

### Added

- `validation`, `session` (AES-GCM cookie sessions and CSRF), and `view`
  (`html/template` layout/content/partials).
- Web Alpha capabilities on top of the P0 HTTP/routing core.

## [0.3.0] - 2026-12-14

### Added

- `orm` typed models and relations, migration CLI/rollback, and the P0 API
  freeze (ADR-015).

## [0.2.0] - 2026-12-14

### Added

- PostgreSQL database layer: pool, transactions, query builder, scanning,
  migrations with checksum and advisory lock, and `database/raw`.

## [0.1.0] - 2026-12-14

### Added

- Core runtime: `App` lifecycle, modules, config, routing, `web` context,
  middleware, and `testkit`.

[Unreleased]: https://github.com/baibanser/modra/compare/v0.7.0...HEAD
[0.7.0]: https://github.com/baibanser/modra/releases/tag/v0.7.0
[0.6.0]: https://github.com/baibanser/modra/releases/tag/v0.6.0
[0.5.0]: https://github.com/baibanser/modra/releases/tag/v0.5.0
[0.4.0]: https://github.com/baibanser/modra/releases/tag/v0.4.0
[0.3.0]: https://github.com/baibanser/modra/releases/tag/v0.3.0
[0.2.0]: https://github.com/baibanser/modra/releases/tag/v0.2.0
[0.1.0]: https://github.com/baibanser/modra/releases/tag/v0.1.0
