# IkoGuard（移行ガード）

**Verify your data before migrating with confidence.**<br>
システム移行前のデータ整合性を検証するオープンソースツール。

IkoGuard is an open-source Go project for independently checking whether data in a migration satisfies technical and business consistency requirements. Phase 2 adds read-only MySQL and PostgreSQL adapters to the ordered-stream comparison engine. It verifies data and never executes migrations or repairs.

## Why IkoGuard

Modernizing a legacy system means changing schemas, applications, and operating practices while preserving data that the business depends on. In Japan, METI's 2025 Legacy Systems Modernization Committee report describes legacy systems as an obstacle to DX and calls for better visibility and modernization capability. A migration can be technically complete while still violating a business invariant such as an account balance, payment total, or relationship between records.

Migration frameworks and database-native tools help move data and manage change. They do not automatically establish that every organization-specific business rule holds after a migration. A separate, read-only verification step can make discrepancies visible before a cutover decision. Real online migrations also face dual-write races and changing data; a comparison is meaningful only when its input views are suitably aligned. IkoGuard will not claim consistent live cross-database comparison without aligned snapshots.

The design is informed by published migration experiences from [METI](https://www.meti.go.jp/english/press/2025/0528_001.html), [Mercari Engineering](https://engineering.mercari.com/en/blog/entry/20241113-designing-a-zero-downtime-migration-solution-with-strong-data-consistency-part-iv/), and [DMM Developers Blog](https://developersblog.dmm.com/entry/2024/12/22/110000), as well as the capabilities documented by [Reladiff](https://github.com/erezsh/reladiff). IkoGuard is an independent implementation and does not copy their code.

## Who it is for

The intended users are engineers and teams responsible for database migrations, legacy modernization, payment or other data-sensitive systems, and release verification. The project is a verification tool, not a migration execution tool.

## Current functionality

- Compares synthetic streams or mapped MySQL/PostgreSQL table pairs in ascending key order.
- Reports missing, unexpected, changed, and duplicate keys.
- Requires one integer primary key per mapped table; keys are ordered numerically across engines.
- Supports explicit source-to-target table and column mappings with string, exact decimal, and timestamp comparison kinds.
- Preserves SQL NULL as a distinct value. Strings, including Japanese text, are compared exactly without Unicode normalization.
- Interprets timestamps as instants. Offset-bearing values retain their offset meaning; timezone-less values use the configured side-specific IANA timezone (UTC by default).
- Opens read-only repeatable-read transactions and honors connection timeouts and context cancellation.
- Uses constant input-side working memory and retains at most 1,000 findings by default while reporting exact discrepancy counts.

Not implemented yet: business-rule definitions, JSON/CLI reports, configurable concurrency, or a user-facing CI command. Repository CI runs tests against the synthetic MySQL/PostgreSQL fixtures.

## Install and use (library)

The module is not published yet. Clone the repository and run the tests:

```sh
git clone https://github.com/sakib-maho/ikoguard.git
cd ikoguard
go test ./...
```

To run the real database integration suite, start Docker Desktop (or another Docker Engine), then:

```sh
docker compose up -d --wait
IKOGUARD_MYSQL_DSN='root:ikoguard-test-only@tcp(127.0.0.1:33066)/legacy' \
IKOGUARD_POSTGRES_DSN='postgres://ikoguard:ikoguard-test-only@127.0.0.1:55432/modern?sslmode=disable' \
go test -count=1 -run 'TestDatabaseIntegration' ./...
docker compose down
```

Compose uses synthetic fixtures and temporary container filesystems. The credentials above are only for local tests.

Example with synthetic data:

```go
package main

import (
	"context"
	"fmt"

	"github.com/sakib-maho/ikoguard"
)

func main() {
	source := &ikoguard.SliceStream{Records: []ikoguard.Record{
		{Key: "account-1", Values: []ikoguard.Value{ikoguard.Decimal("100.00"), ikoguard.String("active")}},
	}}
	target := &ikoguard.SliceStream{Records: []ikoguard.Record{
		{Key: "account-1", Values: []ikoguard.Value{ikoguard.Decimal("100.00"), ikoguard.String("active")}},
	}}
	report, err := ikoguard.Compare(context.Background(), source, target)
	if err != nil {
		panic(err)
	}
	fmt.Println("equal:", report.Equal())
}
```

`Stream` implementations must emit non-empty keys in ascending order and return end-of-stream as `(zero, false, nil)`. Set `NumericKey` for integer keys. Values use an explicit `ValueKind`; decimal columns compare as exact base-ten numbers, timestamps must use RFC3339Nano, and strings compare exactly. `CompareWithOptions` caps retained findings; zero selects the default limit of 1,000. `SliceStream` is convenient for examples and tests; its input is fully resident in memory.

## Snapshot and safety limits

The comparator sees only the records provided by its streams. It cannot create or coordinate database snapshots. The adapters open independent repeatable-read transactions, which stabilize each database separately but do not align snapshots across servers. Arrange compatible snapshots or quiescence before comparing when a consistent cross-database view is required. The adapters select data only and never write repairs or execute migrations.

The engine retains one current record from each stream and at most the configured finding sample. Counters continue over the full input. Duplicate counts represent extra occurrences beyond the first within a key group. Duplicates are supported at the stream boundary, although primary-key constraints normally prevent them in database tables.

The adapters select only mapped fields inside read-only repeatable-read transactions. Identifiers are restricted to simple ASCII SQL identifiers and quoted per dialect after validation. Database errors do not include DSNs or row contents. Decimal comparison accepts ordinary base-ten notation, uses exact rational arithmetic, and rejects exponent notation. Timestamp columns must be mapped explicitly; timezone-less values use the configured side-specific IANA timezone (UTC by default). MySQL `TIMESTAMP` text depends on the server session timezone, which IkoGuard does not change. Initial database support requires one single-column integer primary key per table; the adapter verifies it against database metadata. Composite and textual keys are not supported.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for local checks and contribution guidance. The project is early and welcomes focused issues and pull requests. See [ARCHITECTURE.md](ARCHITECTURE.md) and [ROADMAP.md](ROADMAP.md) for design and planned work. Security reports belong in [SECURITY.md](SECURITY.md).

## License

IkoGuard is licensed under the MIT License. See [LICENSE](LICENSE).
