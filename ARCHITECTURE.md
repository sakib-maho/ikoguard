# Architecture

## Phase 1 boundary

The package `github.com/sakib-maho/ikoguard` provides a comparison engine over caller-supplied ordered streams. It has no database drivers, SQL construction, CLI, configuration format, or migration execution path.

## Data flow

```text
source Stream ─┐
               ├─ Compare(ctx) ── Report
target Stream ─┘
```

`Stream.Next` returns one `Record`, an end-of-stream flag, and an error. Keys must be non-empty and ordered ascending; adjacent equal keys are allowed so duplicates can be detected. `Compare` performs a merge walk, validates monotonic ordering, checks record values positionally, and emits findings. Duplicate keys are reported and excluded from ordinary missing/unexpected/changed classification for that key. Errors and cancellation stop comparison and return no partial report.

## Memory and complexity

For `n` source and `m` target records, the merge walk takes O(n + m) comparisons and keeps O(1) current records, excluding record payload size. The returned report uses O(k) memory for `k` findings. The slice adapter itself retains its caller-provided data and is intended for small examples and tests.

## Comparison semantics

Keys are opaque strings and are ordered using Go string bytewise lexical comparison. Callers must choose a canonical key representation that has the same ordering on both sides. Values are normalized strings and compared exactly by position. No collation, null semantics, decimal arithmetic, timezone conversion, or schema mapping is inferred.

## Future extension points

Database adapters can implement `Stream` and normalize rows into `Record`. Such adapters must define their snapshot behavior and remain read-only. Explicit schema mappings, exact typed values, business-rule evaluation, bounded report sinks, and controlled concurrency require separate designs and documented semantics before implementation. The core should remain independent of database packages.

## Snapshot limitation

The engine cannot align independent database snapshots. Comparing streams from changing databases can produce a mixed-time view; callers must provide aligned snapshots or quiescent data when the use case requires a consistent cross-database result.
