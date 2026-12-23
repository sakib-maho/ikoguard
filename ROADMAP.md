# Roadmap

This roadmap describes intended work, not implemented functionality. Priorities may change based on design review and contributor input.

## Phase 1 — Foundation (current)

- [x] Go module and small ordered-stream comparison engine
- [x] Missing, unexpected, changed, and duplicate key findings
- [x] Cancellation and invalid-input handling
- [x] Unit tests, lint configuration, and GitHub Actions checks
- [x] English and Japanese project documentation

## Later phases

- Define a stable machine-readable report format and CLI exit behavior.
- Add explicit column mapping and typed normalization rules.
- Design exact decimal comparison for monetary values.
- Add read-only MySQL and PostgreSQL stream adapters with documented snapshot requirements.
- Add business-level consistency rule interfaces with clear failure reporting.
- Support bounded report sinks and configurable concurrency without weakening ordering guarantees.
- Document CI/CD integration and operational guidance.

No phase will claim a consistent live comparison across independent databases unless the tool can establish or require aligned snapshots.
