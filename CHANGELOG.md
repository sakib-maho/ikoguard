# Changelog

## v1.1.0 — 2026-12-26

- Added the explicit `boolean` comparison type for MySQL `TINYINT(1)` and PostgreSQL `boolean` columns ([#1](https://github.com/sakib-maho/ikoguard/issues/1)). MySQL accepts only `1`/`0` and PostgreSQL only `true`/`false`; NULL stays distinct, and any other value stops verification with an error that omits the value. The Go API adds `BooleanValue` and `Boolean`.
- Existing `string`, `decimal`, and `timestamp` comparisons are unchanged. Boolean semantics are never inferred.

## v1.0.0 — 2026-12-26

First public release. It includes the work listed under Phases 1–3 below, plus:

- Hardened configuration parse errors and comparison validation errors so malformed YAML, keys, and invalid values are not copied into CLI errors.
- Cached parsed integer keys during ordered comparisons; added property-oriented native Go fuzz targets and one-million-record-per-side benchmarks.
- Documented per-table transaction boundaries, snapshot alignment, transactional storage requirements, least-privilege database grants, and verified TLS DSNs.
- Added GoReleaser v2 cross-platform archives and SHA-256 checksums, snapshot build instructions, and release verification in CI.
- Added bundled runtime dependency license texts and a third-party notice manifest for archive distribution.
- Added least-privilege fixture reader accounts and native Linux, macOS, and Windows CLI smoke tests.
- `ikoguard version` now falls back to Go module build information when no linker version is set, so versioned `go install` builds report their module version.
- On an Apple M3 / macOS 27.2 synthetic run of one million records per side, equal/sparse/dense cases took 283.2/261.3/280.3 ms at about 19.5 MiB peak RSS; see README for reproduction and caveats.

## Phase 3 — CLI and business verification

- Added `init`, `validate`, `verify`, and `version`, strict YAML configuration, record-count and exact monetary-total rules, redacted text/JSON reports, and success/inconsistency/failure exit statuses.
- Added reproducible successful and intentionally failing MySQL/PostgreSQL fixture examples.

## Phase 2 — Database integration

- Added read-only MySQL/PostgreSQL adapters, explicit mappings, streaming comparison, decimal/timestamp/NULL handling, and Compose fixtures.

## Phase 1 — Foundation

- Added the Go module, ordered synthetic stream comparison, discrepancy counts, tests, CI, and project documentation.
