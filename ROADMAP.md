# Roadmap

Completed items are implemented and covered by the unit or real database integration tests named below. Future items are plans only.

## Phase 1 — Foundation (complete)

- [x] Go module and ordered stream comparison engine
- [x] Missing, unexpected, changed, and duplicate detection
- [x] Cancellation and invalid-input handling
- [x] Unit tests and GitHub Actions checks
- [x] English and Japanese documentation

## Phase 2 — Database integration (implemented locally)

- [x] Read-only MySQL and PostgreSQL adapters using `database/sql`
- [x] Source/target table and column mappings
- [x] Verified single-column integer primary key and numeric ordering across engines
- [x] Explicit string, exact decimal, timestamp, and NULL semantics
- [x] Per-connection timeout, context cancellation, and cleanup
- [x] Capped finding samples with accurate discrepancy totals
- [x] Synthetic MySQL/PostgreSQL Docker Compose fixtures
- [x] Unit, race, and database integration tests

The checked items describe the current repository. They do not imply cross-database snapshot coordination, support for composite or textual keys, or production adoption.

## Later work

- Define a stable machine-readable report format and final CLI behavior.
- Add documented business-level consistency rule interfaces.
- Evaluate composite keys and additional database types without weakening deterministic ordering.
- Investigate coordinated snapshot workflows that can establish aligned cross-database reads.
- Add deployment guidance for CI/CD as a user-facing migration verification step.

IkoGuard remains a verification tool. It will not claim a consistent live comparison across independent databases unless aligned snapshots can be established or required.
