# Versioning and Compatibility

Modra follows [Semantic Versioning](https://semver.org/): `MAJOR.MINOR.PATCH`.

As of `v0.8.0` (Release Candidate) all public packages and exported symbols
are `frozen`. A future public package introduced before `v1.0.0` must be
declared `provisional` in `internal/manifest/stability.go` by an ADR and
promoted to `frozen` before `v1.0.0`; `modra.api.json` records the stability
of every symbol.

## Pre-1.0 releases

While the major version is `0`:

- `MINOR` releases may add features and may change `provisional` APIs. Breaking
  changes to `frozen` APIs are not allowed in a minor release.
- `PATCH` releases contain bug fixes and documentation/contract updates only.
  They do not add public API or change public API signatures. Security and
  correctness fixes may correct observable buggy behavior (for example input
  validation, error status codes, or SQL grouping) and must be recorded in
  `CHANGELOG.md`.
- Breaking changes to `provisional` APIs must be listed in `CHANGELOG.md`.

`v1.0.0` starts the stable compatibility promise. From then on, breaking
changes require a new major version.

## Stability levels

Every public symbol in `modra.api.json` carries a stability value:

| Value | Meaning |
| --- | --- |
| `frozen` | Covered by the compatibility promise. Only additive changes are allowed. |
| `provisional` | May change or be removed in a minor release. Breaking changes must be documented. |
| `spike` | Experimental; not suitable for application code. |
| `internal` | Must never appear in the public manifest; validation rejects it. |

Stability is assigned per package in `internal/manifest/stability.go`, with
optional symbol-level overrides. Promoting a symbol from `provisional` to
`frozen` is allowed in any release. Demoting `frozen` to `provisional` is a
breaking change and requires a new major version.

## Compatibility rules

The compatibility gate (`check api --base <snapshot>`, run by
`TestAPICompatibility` against the newest file in `compat/`) applies these
rules to the machine-readable API snapshot.

Breaking for a `frozen` symbol (the check fails):

- removing or renaming a package or symbol;
- changing a symbol's kind (func, method, type, interface, const, var);
- changing a function or method signature;
- changing a non-struct, non-interface type declaration;
- removing, renaming, retyping, or retagging an exported struct field;
- changing an embedded field of an exported struct;
- changing any method or embedded interface of an exported interface;
- changing the declared type of a const or var;
- demoting stability from `frozen` to `provisional`.

Allowed additive changes:

- adding a package or symbol;
- adding an exported field to a struct;
- promoting stability from `provisional` to `frozen`.

Breaking changes to a symbol whose effective stability is `provisional` do not
fail the gate, but are printed as a note. They must still be recorded in
`CHANGELOG.md`.

Changes to non-embedded unexported struct fields are ignored.

## Known limits of the gate

The snapshot is produced with `go/parser`/`go/ast`, not a type checker. The
compatibility gate therefore does not detect:

- methods promoted through embedded fields added or removed indirectly;
- constant values (only declared types are compared);
- untyped constants (no declared type in the snapshot);
- behavior changes that keep signatures identical (error text, defaults, HTTP
  semantics, SQL generated, and so on);
- build tags and platform-specific files.

These limits are reviewed during the v0.8 freeze audit. Additive `signature`
content in `modra.api.json` does not change the manifest schema version; the
JSON shape stays on `modra.modules/v1`.

## Manifest schema versioning

`modra.api.json` has a `schema` field (`modra.modules/v1`). Adding optional
fields or richer signature text does not bump the schema version. Removing or
renaming JSON fields, or changing their meaning incompatibly, requires a new
schema version and a parser that keeps reading the previous version for at
least one minor release.

## Release checklist

1. Update `version.go` (`Version`) and `README.md`.
2. Regenerate the snapshot:

   ```bash
   MODRA_UPDATE_MANIFEST=1 go test . -run TestManifestSnapshot -count=1
   ```

3. Regenerate the `AGENTS.md` managed block from
   `contract.RenderAgentsBlock(Version, manifest.PublicPackages())` and confirm
   `go test . -run TestRepositoryContract -count=1` passes.
4. Copy `modra.api.json` to `compat/v<version>.json` and confirm
   `TestAPICompatibility` compares against the new highest baseline.
5. Finalize the `CHANGELOG.md` entry.
6. Run `make ci` (or the equivalent CI jobs) and confirm all checks pass.
7. Commit, tag `v<version>`, and push.
