# IkoGuard（移行ガード）

**Verify your data before migrating with confidence.**<br>
システム移行前のデータ整合性を検証するオープンソースツール。

IkoGuard is an open-source Go project for independently checking whether migrated data satisfies technical and business consistency requirements. It grew from practical legacy modernization, database migration, payment integrity, and production reliability work in Japan. It verifies data and never executes migrations or repairs.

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
- Supports explicit source-to-target table and column mappings with string, exact decimal, timestamp, and boolean comparison kinds.
- Preserves SQL NULL as a distinct value. Strings, including Japanese text, are compared exactly without Unicode normalization.
- Interprets timestamps as instants. Offset-bearing values retain their offset meaning; timezone-less values use the configured side-specific IANA timezone (UTC by default).
- Compares MySQL `1`/`0` with PostgreSQL `true`/`false` in columns mapped as `boolean`, and rejects any other value. See [Boolean columns](#boolean-columns).
- Opens read-only repeatable-read transactions and honors connection timeouts and context cancellation.
- Uses constant input-side working memory and retains at most 1,000 findings by default while reporting exact discrepancy counts.

The Phase 3 CLI supports strict YAML validation, multiple table mappings, record-count rules, exact monetary-total rules, human-readable or versioned JSON reports, and safe output files. It exits 0 only after complete consistent verification, 1 after a complete verification finds an inconsistency, and 2 on configuration or execution failure. Reports redact row keys, row values, DSNs, and monetary totals. Repository CI exercises the CLI against synthetic MySQL/PostgreSQL fixtures.

## Install and use the CLI

Install v1.1.0 with Go 1.25 or later:

```sh
go install github.com/sakib-maho/ikoguard/cmd/ikoguard@v1.1.0
ikoguard version
```

`go install` places the binary in `$(go env GOPATH)/bin` unless `GOBIN` is set; make sure that directory is on your `PATH`.

Prebuilt archives for Linux, macOS, and Windows on amd64 and arm64 are on the [v1.1.0 release page](https://github.com/sakib-maho/ikoguard/releases/tag/v1.1.0). Verify downloads with the accompanying `checksums.txt` (SHA-256); archives include the MIT license and third-party license notices.

To build from source:

```sh
git clone https://github.com/sakib-maho/ikoguard.git
cd ikoguard
go test ./...
go build -o ./bin/ikoguard ./cmd/ikoguard
```

To run the real database integration suite, start Docker Desktop (or another Docker Engine), then:

```sh
docker compose up -d --wait
IKOGUARD_MYSQL_DSN='ikoguard_reader:ikoguard-readonly-test@tcp(127.0.0.1:33066)/legacy' \
IKOGUARD_POSTGRES_DSN='postgres://ikoguard_reader:ikoguard-readonly-test@127.0.0.1:55432/modern?sslmode=disable' \
go test -count=1 -run 'TestDatabaseIntegration' ./...
docker compose down
```

Build the CLI from the repository:

```sh
mkdir -p bin
go build -o ./bin/ikoguard ./cmd/ikoguard
./bin/ikoguard version
./bin/ikoguard init --config migration.yaml
./bin/ikoguard validate --config examples/migration.yaml
```

The reproducible success and failure examples use the Compose fixtures. Start them with `docker compose up -d --wait`, then run:

```sh
export IKOGUARD_MYSQL_DSN='ikoguard_reader:ikoguard-readonly-test@tcp(127.0.0.1:33066)/legacy'
export IKOGUARD_POSTGRES_DSN='postgres://ikoguard_reader:ikoguard-readonly-test@127.0.0.1:55432/modern?sslmode=disable'
./bin/ikoguard verify --config examples/migration.yaml --format json
printf 'successful example exit: %s\n' "$?" # 0
./bin/ikoguard verify --config examples/migration-failing.yaml
printf 'failing example exit: %s\n' "$?" # 1
```

The first command exits 0. The second exits 1 because fixture records and a payment total differ. Both show no row contents or monetary totals. Exit 2 indicates invalid configuration, connection errors, cancellation, or other incomplete execution. `--output report.json` creates a new file with mode 0600 and refuses to overwrite an existing path. Keep real credentials outside YAML and source control; `dsn_env` names the environment variable holding each full driver DSN.

### CI/CD gate example

Build a pinned or checksum-verified CLI artifact in the CI job, then let the verifier’s exit status gate deployment. Keep the JSON report as a restricted job artifact because mapping and rule names may be operationally sensitive:

```sh
set +e
./bin/ikoguard verify --config migration.yaml --format json --output ikoguard-report.json
status=$?
set -e
case "$status" in
  0) echo "verification passed; deployment may continue" ;;
  1) echo "verification found inconsistencies; stop deployment" >&2; exit 1 ;;
  2) echo "verification did not complete; stop deployment" >&2; exit 2 ;;
  *) echo "unexpected IkoGuard exit status: $status" >&2; exit 2 ;;
esac
```

In GitHub Actions, use the same block as a step after loading database credentials from encrypted repository or environment secrets. Do not echo the DSN variables or upload them as artifacts.

### Production database access

Use a dedicated account for each endpoint with only `SELECT` on the mapped tables and the minimum connection/schema access needed to read metadata. Do not grant `INSERT`, `UPDATE`, `DELETE`, DDL, or administrative roles. The adapters start read-only transactions, but database grants remain the enforcement boundary. MySQL tables must use a transactional engine such as InnoDB for repeatable-read snapshots to stabilize table reads; nontransactional engines do not provide that guarantee. PostgreSQL uses MVCC. Configure the database server and account so connections require TLS and fail closed on invalid certificates.

For example, provision each account through your secret-management process, then grant only the mapped objects:

```sql
-- MySQL (repeat for each required table)
GRANT SELECT ON legacy.customers TO 'ikoguard_verify'@'10.20.30.40';

-- PostgreSQL
GRANT CONNECT ON DATABASE modern TO ikoguard_verify;
GRANT USAGE ON SCHEMA modern TO ikoguard_verify;
GRANT SELECT ON TABLE modern.customers, modern.subscriptions, modern.payments TO ikoguard_verify;
```

For MySQL with a publicly trusted certificate and a hostname matching the certificate, use a DSN suffix such as `?tls=true&timeout=5s`; the driver validates the chain and server name. For PostgreSQL, use `sslmode=verify-full` and an explicit `sslrootcert=/secure/path/ca.pem` (or the trusted system roots supported by the deployed pgx version). Use DNS names that match certificate SANs. Never use `skip-verify`, `preferred`, `sslmode=prefer`, or `sslmode=require` as a substitute for hostname and CA verification. Confirm these driver settings against the deployed versions and test that invalid certificates cause connection failure.

## Synthetic benchmark (local, in-memory streams)

One run per case compared one million records on each side on an Apple M3 MacBook Pro, macOS 27.2, Go 1.27.5, darwin/arm64. The streams were generated lazily, keys were numeric, each record carried one string value, and finding retention was capped at 1,000. Throughput counts records consumed across both sides. Peak RSS was measured on the compiled test binary with `/usr/bin/time -l`.

| Dataset | Discrepancies | Time | Throughput | Peak RSS |
| --- | ---: | ---: | ---: | ---: |
| Equal | 0 | 283.2 ms | 7.06 million records/s | 19.5 MiB |
| Sparse | 10 changed rows | 261.3 ms | 7.65 million records/s | 19.5 MiB |
| Dense | 1,000,000 changed rows | 280.3 ms | 7.14 million records/s | 19.5 MiB |

`go test -benchmem` reported about 352 MB of cumulative allocations per comparison (about 12 million allocations); this is allocation volume, not peak resident memory. Compared with the same harness at the Phase 3 commit, cached integer keys reduced measured time from about 843–851 ms to 261–283 ms and cumulative allocation volume from about 688 MB to 352 MB. These are single-run synthetic CPU results, not database benchmarks or production guarantees.

Reproduce on macOS (use `/usr/bin/time -v` on GNU/Linux to collect peak RSS):

```sh
go test -c -o /tmp/ikoguard-bench.test .
/usr/bin/time -l /tmp/ikoguard-bench.test -test.run '^$' -test.bench '^BenchmarkMillionEqual$' -test.benchtime=1x -test.count=1 -test.benchmem
/usr/bin/time -l /tmp/ikoguard-bench.test -test.run '^$' -test.bench '^BenchmarkMillionSparseDiscrepancies$' -test.benchtime=1x -test.count=1 -test.benchmem
/usr/bin/time -l /tmp/ikoguard-bench.test -test.run '^$' -test.bench '^BenchmarkMillionDenseDiscrepancies$' -test.benchtime=1x -test.count=1 -test.benchmem
```

Run `goreleaser check` and `goreleaser release --snapshot --clean` to validate the cross-platform release build locally without publishing. See [RELEASING.md](RELEASING.md).

Configuration uses `version: 1`, `source`, `target`, `mappings`, and optional `rules`. Each mapping names source and target schema/table/key plus an explicit list of columns and comparison types (`string`, `decimal`, `timestamp`, or `boolean`). Rules use `type: record_count` with `expected_count`, or `type: monetary_total` with source/target decimal column names and `expected_total`. Unknown YAML fields and extra documents are rejected. See [examples/migration.yaml](examples/migration.yaml) for a complete config.

### Boolean columns

The `boolean` type requires v1.1.0 or later. The example configs use it, so v1.0.0 rejects them.

MySQL `BOOL` is `TINYINT(1)` and reads back as `1` or `0`, while PostgreSQL `boolean` reads back as `true` or `false`. Map the pair explicitly to compare by meaning:

```yaml
columns:
  - {source: is_active, target: active, type: boolean}
```

| Side | Read as true | Read as false | Anything else |
| --- | --- | --- | --- |
| MySQL | `1` | `0` | Rejected |
| PostgreSQL | `true` | `false` | Rejected |

NULL equals only NULL; it never equals `false`. MySQL `TINYINT(1)` can hold other integers such as `2` or `-1`. Those values, and encodings such as `Y`/`N`, `t`/`f`, MySQL `BIT(1)`, or PostgreSQL integer flags, stop verification with exit code 2. The error names the side but not the column, key, or value. Boolean semantics are never inferred: a column mapped as `string` still compares `1` and `true` as different text. The check applies to the value read, not the declared column type, so a text column that holds only accepted values also passes when mapped as `boolean`.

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

`Stream` implementations must emit non-empty keys in ascending order and return end-of-stream as `(zero, false, nil)`. Set `NumericKey` for integer keys. Values use an explicit `ValueKind`; decimal columns compare as exact base-ten numbers, timestamps must use RFC3339Nano, booleans must be the text `true` or `false` (use `ikoguard.Boolean`), and strings compare exactly. `CompareWithOptions` caps retained findings; zero selects the default limit of 1,000. `SliceStream` is convenient for examples and tests; its input is fully resident in memory.

## Snapshot and safety limits

The comparator sees only the records provided by its streams. It cannot create or coordinate database snapshots. Each table mapping opens a new source and target repeatable-read transaction. Those two snapshots are independent, and later mappings open new transactions again; therefore neither cross-database views nor all tables in one multi-mapping run are guaranteed to share a point in time. Arrange compatible snapshots or quiescence spanning all mapped tables before using a result for a cutover decision. MySQL needs transactional tables such as InnoDB for repeatable-read snapshots to stabilize reads. PostgreSQL uses MVCC. The adapters select data only and never write repairs or execute migrations.

The engine retains one current record from each stream and at most the configured finding sample. Counters continue over the full input. Duplicate counts represent extra occurrences beyond the first within a key group. Duplicates are supported at the stream boundary, although primary-key constraints normally prevent them in database tables.

The adapters select only mapped fields inside read-only repeatable-read transactions. Identifiers are restricted to simple ASCII SQL identifiers and quoted per dialect after validation. Database errors do not include DSNs or row contents. Decimal comparison and monetary aggregation accept ordinary base-ten notation, use exact rational arithmetic, and reject exponent notation. A NULL in a monetary aggregate makes verification incomplete because a total cannot be established. Timestamp columns must be mapped explicitly; timezone-less values use the configured side-specific IANA timezone (UTC by default). MySQL `TIMESTAMP` text depends on the server session timezone, which IkoGuard does not change. Initial database support requires one single-column integer primary key per table; the adapter verifies it against database metadata. Composite and textual keys are not supported.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for local checks and contribution guidance. The project is early and welcomes focused issues and pull requests. See [ARCHITECTURE.md](ARCHITECTURE.md) and [ROADMAP.md](ROADMAP.md) for design and planned work. Security reports belong in [SECURITY.md](SECURITY.md).

## License

IkoGuard is licensed under the MIT License. See [LICENSE](LICENSE).
