# Changelog

All notable changes to Modra are documented in this file. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.8.3] - 2026-12-15

Patch release focused on scheduler, event, cache, storage, web/view/validation
hardening and contract-check accuracy. Public API signatures remain compatible
with `v0.8.2`.

### Fixed

- Scheduler supports tasks added after `Run` starts (including from an empty
  task set), advances interval schedules from their planned time instead of
  drifting, recovers task panics as errors, and bounds shutdown waits for
  stuck handlers using the task timeout.
- Event bus `Names()` keeps registration order across event types; `Dispatch`
  checks context cancellation between listeners and isolates listener panics
  as errors while continuing remaining listeners.
- Cache `Memory` works from its zero value, shares concurrent `Remember`
  loads per key (singleflight), honors waiter context cancellation, and
  periodically removes expired entries on writes.
- `cache.WithPrefix` normalizes a missing `:`/`/` delimiter so sibling
  prefixes can be cleared without deleting each other's keys.
- Local storage `Put` fsyncs temp files and best-effort syncs the destination
  directory before returning; user paths with `.modra-` basenames are rejected.
- Web response writers track writes through `c.Response()` directly, cache
  parsed query values, avoid duplicate error logging for already-written
  responses, and sanitize all 5xx response messages/codes.
- View copies caller `Funcs` maps, enables `missingkey=error`, resolves the
  root and template paths through symlinks, and rejects symlink escapes.
- Validation `in=` lists no longer swallow following bare rule names such as
  `required` or `email` as list values.
- Contract checks cover interface methods, type/var expressions and import
  aliases for forbidden `httpx.Context`; package boundary checks match nested
  paths and fail closed for unregistered framework packages; recursive config
  types return an error instead of overflowing the stack; `check agents` uses
  the framework public package allowlist.
- `examples/web` verifies passwords with bcrypt via `auth.PasswordHasher`,
  reads `SESSION_SECURE`, and includes all template keys; `examples/cli` uses
  signal-aware context.

## [0.8.2] - 2026-12-15

Patch release focused on queue, outbox, migration, and ORM reliability.
Public API signatures remain compatible with `v0.8.1`.

### Added

- `queue/postgres.Migrations()` migration `002_add_job_lease_fencing` adds
  `worker_id`, `lease_token`, and a lease lookup index for existing databases.
- `queue/outbox.Migrations()` migration `002_add_outbox_relay_state` adds
  claim/backoff columns and indexes for existing databases.

### Fixed

- PostgreSQL queue reservations compute leases from the database clock using
  `max(configured lease, job timeout + 30s)`, preventing long-running jobs from
  being reclaimed after the default 30s lease.
- Queue lease fencing: stale workers can no longer Ack, Retry, DeadLetter, or
  Release a job reclaimed by another worker; terminal transitions use the
  per-reservation lease token.
- Worker passes a deep copy of the job to handlers, recovers handler panics as
  errors, does not cancel in-flight handlers on unrelated worker errors, and
  only Releases jobs on shutdown cancellation (business errors still count as
  attempts).
- Outbox relays claim rows in a short transaction, publish outside it, then
  mark rows individually; rows without an idempotency key use the outbox row ID
  so duplicate relays converge to a single job.
- Outbox failures now record exponential backoff, cap retries, stop poisoning
  normal rows, keep `Run` alive across transient publish errors, and clean up
  published rows in bounded batches.
- Migration `Up` validates all sources/migrations (including Down checksums and
  duplicate keys) before applying anything.
- Migration `Status` is read-only (no advisory lock/DDL), works on fresh or
  legacy version tables, and CLI status reports Down checksum drift; version
  table names support `schema.table`.
- ORM preloading normalizes pointer/interface keys and time values, relation
  tables honour child `TableName()`, and default `localKey` resolves after the
  final primary key is known.
- Soft-deleted ORM rows cannot be updated with `Save`; soft delete advances
  `updated_at`; `Delete(ctx, id)` runs delete hooks for hook models.
- ORM `Create`/`Save`/`Delete` writes run in a transaction when bound to a
  database so failing After hooks roll back; timestamps are set before Before
  hooks.
- `examples/jobs` runs its deferred shutdown even on error exit; its test uses
  a 30s lease instead of 30ns.

## [0.8.1] - 2026-12-15

Patch release focused on lifecycle concurrency, security, and correctness
fixes. Public API signatures remain compatible with `v0.8.0`.

### Fixed

- Lifecycle Boot/Shutdown callers now all receive the shared result; repeated
  Shutdown calls return the first error instead of nil.
- Configure is gated until completion so concurrent Boot/Shutdown cannot see a
  half-initialized App; failed Configure moves directly to failed state.
- RunHTTP registers the server and background handles atomically and aggregates
  cleanup errors from every exit path.
- Shutdown cancels background components before draining HTTP and skips closing
  modules/databases when a background component fails to stop before the
  deadline.
- RunConsole rejects stopped/stopping apps and no longer mistakes an option
  value such as `--out --help` for a help flag.
- HTTP observability records per-request duration (previously time since
  middleware construction), uses an `unmatched` route label instead of raw URL
  paths, and passes through Flusher/Hijacker/Pusher/ReaderFrom/Unwrap on
  response writers. Zero-value Telemetry is safe.
- `database.Config.QueryTracer` is applied to pgx connections.
- SQL OR conditions are parenthesized into groups, preventing ORM soft-delete
  filters (and other appended filters) from being bypassed by OR precedence.
- `DB.Transaction` rolls back on panic and uses a cancellation-independent
  timeout for rollback; `Tx` commit/rollback state is mutex-protected and no
  longer reports failed or duplicate operations as success.
- Migration advisory-lock handling resets `lock_timeout` even when lock
  acquisition fails and discards connections whose lock state cannot be reset.
- CSRF form tokens are read only from the request body (query-string tokens are
  rejected) and multipart requests require the `X-CSRF-Token` header.
- Cookie sessions only emit `Set-Cookie` when changed, reject oversized inbound
  cookies, and return an explicit 500 instead of silently succeeding when the
  cookie cannot be encoded.

### Security

- `auth.Require` rejects guards returning a nil user or empty user ID and maps
  `auth.ErrForbidden` to HTTP 403.
- Route `Where` constraints match the entire parameter value and empty path
  parameters no longer match parameter routes.

## [0.8.0] - 2026-12-15

Release candidate: the entire public API is frozen and the security audit
follow-ups are included.

### Added

- `web.SecurityHeaders()` opt-in middleware setting `X-Content-Type-Options`,
  `Referrer-Policy`, and `X-Frame-Options`.
- `auth.UserLoader` and `auth.WithUserLoader` so `SessionGuard` can reload the
  user and roles on each request instead of trusting stale session claims.
- `make vuln` and a CI `vuln` job pinned to `govulncheck` v1.11.0; `gosec` is
  enabled in `.golangci.yml`.

### Changed

- All 24 public packages and every exported symbol are now `frozen`; future
  releases only accept additive changes. The `database/migration` symbol
  overrides for `Runner.Down` and `RunCLI` were removed.
- HTTP server defaults now include `ReadTimeout` (30s), `IdleTimeout` (120s),
  and `MaxHeaderBytes` (1 MiB); `WriteTimeout` remains unlimited.
- Inbound `X-Request-ID` values are only accepted when they are 1-128
  characters from `[A-Za-z0-9._-]`; otherwise a new ID is generated.
- CSRF Bearer exemption requires a non-empty token, and form bodies parsed for
  CSRF tokens are limited to 1 MiB.
- SQL placeholder rebinding now skips comments, escape strings, and
  dollar-quoted strings, and rejects unterminated constructs.
- `examples/web` fails fast when `SESSION_KEY` is missing instead of using a
  fixed development key, and enables the security headers middleware.

### Security

- `database.Open` no longer includes the DSN in parse errors, avoiding
  credential leakage in logs.
- Audited logging and error paths across web, auth, session, database,
  migrations, queue/outbox, observability, and console for secret leakage.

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

[Unreleased]: https://github.com/baibanser/modra/compare/v0.8.3...HEAD
[0.8.3]: https://github.com/baibanser/modra/releases/tag/v0.8.3
[0.8.2]: https://github.com/baibanser/modra/releases/tag/v0.8.2
[0.8.1]: https://github.com/baibanser/modra/releases/tag/v0.8.1
[0.8.0]: https://github.com/baibanser/modra/releases/tag/v0.8.0
[0.7.0]: https://github.com/baibanser/modra/releases/tag/v0.7.0
[0.6.0]: https://github.com/baibanser/modra/releases/tag/v0.6.0
[0.5.0]: https://github.com/baibanser/modra/releases/tag/v0.5.0
[0.4.0]: https://github.com/baibanser/modra/releases/tag/v0.4.0
[0.3.0]: https://github.com/baibanser/modra/releases/tag/v0.3.0
[0.2.0]: https://github.com/baibanser/modra/releases/tag/v0.2.0
[0.1.0]: https://github.com/baibanser/modra/releases/tag/v0.1.0
