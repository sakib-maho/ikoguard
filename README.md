# IkoGuard（移行ガード）

**Verify your data before migrating with confidence.**<br>
システム移行前のデータ整合性を検証するオープンソースツール。

IkoGuard is an open-source Go project for independently checking whether data in a migration satisfies technical and business consistency requirements. Phase 1 establishes a small comparison engine over synthetic ordered record streams. It does not connect to databases or execute migrations.

## Why IkoGuard

Modernizing a legacy system means changing schemas, applications, and operating practices while preserving data that the business depends on. In Japan, METI's 2025 Legacy Systems Modernization Committee report describes legacy systems as an obstacle to DX and calls for better visibility and modernization capability. A migration can be technically complete while still violating a business invariant such as an account balance, payment total, or relationship between records.

Migration frameworks and database-native tools help move data and manage change. They do not automatically establish that every organization-specific business rule holds after a migration. A separate, read-only verification step can make discrepancies visible before a cutover decision. Real online migrations also face dual-write races and changing data; a comparison is meaningful only when its input views are suitably aligned. IkoGuard will not claim consistent live cross-database comparison without aligned snapshots.

The design is informed by published migration experiences from [METI](https://www.meti.go.jp/english/press/2025/0528_001.html), [Mercari Engineering](https://engineering.mercari.com/en/blog/entry/20241113-designing-a-zero-downtime-migration-solution-with-strong-data-consistency-part-iv/), and [DMM Developers Blog](https://developersblog.dmm.com/entry/2024/12/22/110000), as well as the capabilities documented by [Reladiff](https://github.com/erezsh/reladiff). IkoGuard is an independent implementation and does not copy their code.

## Who it is for

The intended users are engineers and teams responsible for database migrations, legacy modernization, payment or other data-sensitive systems, and release verification. The project is a verification tool, not a migration execution tool.

## Current functionality

- Compares two caller-provided streams in ascending key order.
- Reports missing, unexpected, changed, and duplicate keys.
- Compares normalized string values exactly and positionally.
- Stops with an error for empty keys, descending input, stream errors, or context cancellation.
- Uses constant input-side working memory; the returned report retains every finding.

Not implemented yet: MySQL/PostgreSQL readers, schema/column mapping, business-rule definitions, exact decimal types, JSON/CLI reports, bounded report output, configurable concurrency, and CI usage as a user-facing command. The CI in this repository checks the project itself.

## Install and use (library)

The module is not published yet. Clone the repository and import its local module, or run the tests:

```sh
git clone https://github.com/sakib-maho/ikoguard.git
cd ikoguard
go test ./...
```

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
		{Key: "account-1", Values: []string{"100.00", "active"}},
	}}
	target := &ikoguard.SliceStream{Records: []ikoguard.Record{
		{Key: "account-1", Values: []string{"100.00", "active"}},
	}}
	report, err := ikoguard.Compare(context.Background(), source, target)
	if err != nil {
		panic(err)
	}
	fmt.Println("equal:", report.Equal())
}
```

`Stream` implementations must emit non-empty keys in ascending order (equal adjacent keys are allowed and reported as duplicates) and return end-of-stream as `(zero, false, nil)`. Values must already be normalized into a common representation. `Compare` does not infer schema mappings or numeric equivalence. `SliceStream` is convenient for examples and tests; its input is fully resident in memory.

## Snapshot and safety limits

The comparator sees only the records provided by its streams. It cannot create or coordinate database snapshots. If source and target change while separate readers run, the result can reflect different points in time. For production verification, arrange compatible snapshots or quiescence outside IkoGuard. Database adapters, when added, are intended to be read-only. Do not use this project to write repair queries or perform a migration.

The engine retains only one current record from each stream, but its `Report` grows with the number of findings. Phase 1 therefore does not claim bounded total memory for highly divergent datasets. It also does not yet provide exact-decimal or domain-rule semantics.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for local checks and contribution guidance. The project is early and welcomes focused issues and pull requests. See [ARCHITECTURE.md](ARCHITECTURE.md) and [ROADMAP.md](ROADMAP.md) for design and planned work. Security reports belong in [SECURITY.md](SECURITY.md).

## License

IkoGuard is licensed under the MIT License. See [LICENSE](LICENSE).
