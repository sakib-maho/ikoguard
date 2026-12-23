# Roadmap

Completed items are implemented and covered by the unit or real database integration tests named below. Future items are plans only.

## Phase 1 — Foundation (complete)

- [x] Go module and ordered stream comparison engine
- [x] Missing, unexpected, changed, and duplicate detection
- [x] Cancellation and invalid-input handling
- [x] Unit tests and GitHub Actions checks
- [x] English and Japanese documentation

## Phase 2 — Database integration (complete)

- [x] Read-only MySQL and PostgreSQL adapters using `database/sql`
- [x] Source/target table and column mappings
- [x] Verified single-column integer primary key and numeric ordering across engines
- [x] Explicit string, exact decimal, timestamp, and NULL semantics
- [x] Per-connection timeout, context cancellation, and cleanup
- [x] Capped finding samples with accurate discrepancy totals
- [x] Synthetic MySQL/PostgreSQL Docker Compose fixtures
- [x] Unit, race, and database integration tests

## Phase 3 — CLI and verification rules (implemented locally)

- [x] Strict, versioned YAML configuration and environment-based DSN resolution
- [x] Multiple table mappings and record-count / exact monetary-total rules
- [x] Aggregates calculated from the same streams as record comparison
- [x] Human-readable and versioned redacted JSON reports
- [x] Exit status distinguishes consistent, inconsistent, and incomplete runs
- [x] Reproducible successful and intentionally failing fixture examples
- [x] CLI tests, database end-to-end tests, race detection, lint, and govulncheck in CI

The checked items describe the current repository. They do not imply cross-database snapshot coordination, support for composite or textual keys, or production adoption.

## Later work

- Evaluate composite keys and additional database types without weakening deterministic ordering.
- Investigate coordinated snapshot workflows that can establish aligned cross-database reads.
- Add user guidance for CI/CD adoption based on the current exit-code contract.
- Consider additional business rules such as relationships only after clear semantics and bounded processing are designed.

IkoGuard remains a verification tool. It will not claim a consistent live comparison across independent databases unless aligned snapshots can be established or required.
