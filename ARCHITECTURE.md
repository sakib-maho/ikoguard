# Architecture

## Scope

IkoGuard verifies source and target data; it does not execute migrations or repair data. It supports MySQL and PostgreSQL through `database/sql`, caller-supplied `Stream` implementations, and a CLI with strict YAML configuration.

## Data flow

```text
MySQL rows ── read-only repeatable-read tx ── numeric ordered Stream ─┐
                                                                    ├─ CompareWithOptions ─ Report
PostgreSQL rows ─ read-only repeatable-read tx ─ numeric ordered Stream ┘
                                │
                         aggregate wrappers
                    counts + exact decimal totals
                                │
                    versioned redacted report
```

Each adapter selects the primary key and explicitly mapped columns only. It converts database values into `Value` cells, preserving SQL NULL. The comparison engine performs a merge walk over both ordered streams. It keeps one current row from each stream and a capped sample of findings; counters continue through the entire input.

## Key and mapping rules

- Database mappings require exactly one integer primary key column per table. The adapter verifies the mapping against database primary-key metadata. Key text is parsed as an arbitrary-precision integer and compared numerically, not lexically.
- Source and target schemas, tables, primary key columns, mapped columns, and each mapped column's kind are explicit.
- Identifier segments must match a restricted ASCII identifier grammar and are quoted with backticks for MySQL or double quotes for PostgreSQL. No unvalidated identifier is interpolated into SQL. No data value is interpolated; the adapter query contains only identifiers.
- Mapped values have one of four explicit kinds: string, decimal, timestamp, or boolean. Both sides of a mapping use the same kind.
- Strings compare exactly as returned after UTF-8 decoding. No trimming, case folding, collation comparison, or Unicode normalization is applied. MySQL connections are configured for `utf8mb4`.
- NULL equals NULL for the same mapped kind and differs from every non-NULL value.
- Decimal values are accepted in ordinary base-ten notation and parsed as exact `big.Rat` values. No binary floating point is used; exponent notation is rejected.
- Timestamp values are parsed and compared as instants. Offset-bearing timestamp text retains its stated offset. Timezone-less text is interpreted in the configured per-side IANA location, UTC by default. MySQL `TIMESTAMP` output uses the server session timezone, which the adapter does not change; configure the matching location or ensure the server session is UTC.
- Boolean values are converted at the adapter boundary, where the dialect is known. MySQL accepts only the text `1` or `0`, and PostgreSQL only `true` or `false`. The comparison engine accepts only canonical `true` or `false`, so custom streams must supply that form. There is no truthiness, case folding, or trimming; any other value returns an invalid-record error that omits the value. Validation applies to the returned value, not the declared column type.

## Transactions, timeouts, and cleanup

Each database connection is pinged with a configurable timeout (10 seconds by default), then opened in a read-only `REPEATABLE READ` transaction. Queries use the caller's context. Rows, transactions, and database handles are closed on success, stream error, or cancellation. The MySQL driver sends `START TRANSACTION READ ONLY`; pgx opens a read-only transaction. The adapter emits no DML and does not log DSNs or row values. Errors intentionally omit driver-provided details that could expose connection strings or data.

## Memory and reporting

The merge engine uses O(1) current-record state, excluding the size of the current row payload. It retains at most `MaxFindings` finding entries per mapping (1,000 by default). `FindingCounts` records all missing rows, unexpected rows, changed row pairs, and extra duplicate occurrences after the first per key group and per side. A multi-mapping report may therefore retain up to `mapping count × MaxFindings` findings; each finding can retain mapped values whose size depends on database content. Drivers and database servers can have their own buffering behavior, so this is not a strict process-wide byte ceiling. Mappings run sequentially, while each mapping has one active read-only transaction per database. Integer keys are parsed once per stream advance and cached in the comparator cursor to avoid repeated arbitrary-precision parsing.

The CLI (`cmd/ikoguard`) provides `init`, `validate --config`, `verify --config`, and `version`. YAML decoding rejects unknown fields and extra documents. Credentials are resolved only from explicitly named environment variables at verification time. A verification plan names multiple mappings and may define record-count rules or exact monetary-total rules. Aggregate wrappers observe the same ordered stream records consumed by the comparison engine. Encountering NULL in a configured monetary aggregate makes the run incomplete.

Reports use the versioned JSON schema `ikoguard.report/v1` or a text summary. They omit keys, row values, DSNs, and monetary totals. Report files are created exclusively with mode 0600. Exit code 0 means every mapping and rule completed and passed; 1 means completed with at least one discrepancy; 2 means configuration or execution failed or verification was incomplete. A capped finding sample does not affect aggregate counts or success status.

## Duplicate semantics

For a key occurring multiple times on one stream, IkoGuard emits one duplicate finding for that key and side. `DuplicateCount` records the number of occurrences beyond the first. That key is not also classified as missing, unexpected, or changed. Primary key constraints normally make duplicates impossible in the supported database tables, but custom streams can contain them.

## Snapshot consistency

Each table mapping opens fresh source and target transactions. Within one mapping, each database transaction has a stable local snapshot under repeatable read, but the source and target transactions begin independently; there is no distributed snapshot or cross-database timestamp coordination. Each subsequent table mapping opens new transactions too, so even tables in the same database can be observed at different local snapshot times. A changing source and target may therefore represent different points in time both across sides and across mappings. Callers must arrange compatible snapshots or quiescence that spans every mapped table before treating a multi-table verification as one consistent cutover view. On MySQL, repeatable-read stability requires transactional tables (for example, InnoDB); nontransactional engines do not honor transaction snapshots. PostgreSQL uses MVCC for ordinary table reads.

## Dependencies

Database access uses `database/sql`, `github.com/go-sql-driver/mysql` v1.10.2, and pgx's `stdlib` adapter from `github.com/jackc/pgx/v5` v5.9.2. The module targets Go 1.25 as required by the selected pgx release. Dependencies are pinned in `go.mod` and checksummed in `go.sum`; CI uses Go 1.27.5 for current standard-library security fixes.

## Fixtures and tests

`compose.yaml` starts isolated MySQL 8.4.6 and PostgreSQL 17.6 fixtures with synthetic Japanese customer, subscription, payment, and flag data. Their data directories are tmpfs-backed. Unit tests exercise duplicates, numeric ordering, exact decimals, NULLs, timestamps, booleans, cancellation, report caps, and 100,000 generated rows. Native Go fuzz targets cover identical-stream invariants, numeric-key ordering, decimal equality, boolean normalization, and YAML parsing. Integration tests exercise mapped table pairs, changed/missing/unexpected rows, Japanese text, monetary differences, timestamp offsets, booleans in both migration directions, rejected boolean values, connection failures, and cancellation. Three synthetic benchmarks compare one million generated records per side with equal, sparse, and dense discrepancies; measured results and commands are in the README.

GoReleaser v2 builds Linux, macOS, and Windows archives for amd64 and arm64 and emits SHA-256 checksums. CI validates the config and builds snapshots only. Snapshot builds do not publish artifacts; see `RELEASING.md`.

## Not implemented

There is no composite or nonnumeric key support, exact typed support for types beyond string/decimal/timestamp/boolean, distributed snapshot coordination, repair functionality, dashboard, or public release pipeline. Record-count and monetary-total rules are the current business rule types; arbitrary predicates and relationship rules are not implemented. No runtime test matrix for every packaged OS/architecture is claimed.
