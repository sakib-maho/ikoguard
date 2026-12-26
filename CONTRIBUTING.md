# Contributing

Thanks for considering a contribution. IkoGuard is an early-stage verification tool; changes should keep its results explicit and avoid implying guarantees the implementation cannot provide.

## Before opening a change

- Open an issue for broad behavior or API changes so semantics can be discussed.
- Keep pull requests focused and include tests for behavior changes.
- Do not include credentials, production data, or proprietary implementation details.

## Local checks

Use Go 1.27.5 (the CI toolchain) or a compatible newer toolchain:

```sh
gofmt -w .
go vet ./...
go test ./...
go test -race ./...
golangci-lint run # v2.16.0
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
```

Run the five native Go fuzz targets with `go test -run '^$' -fuzz '^FuzzTargetName$' -fuzztime 30s ./...` (one target per command). For the one-million-record benchmarks and measured environment, use the commands in the benchmark section of [README.md](README.md).

Run the real database tests with Docker Compose:

```sh
docker compose up -d --wait
IKOGUARD_MYSQL_DSN='ikoguard_reader:ikoguard-readonly-test@tcp(127.0.0.1:33066)/legacy' \
IKOGUARD_POSTGRES_DSN='postgres://ikoguard_reader:ikoguard-readonly-test@127.0.0.1:55432/modern?sslmode=disable' \
go test -count=1 -run 'TestDatabaseIntegration' ./...
docker compose down
```

The Compose fixtures contain synthetic data and use temporary filesystems. The GitHub Actions workflow runs formatting checks, vet, unit tests, race detection, lint, and real database integration tests. Keep both README files accurate when behavior or limitations change.

The CI workflow also runs CLI success/failure examples, short fuzz smoke tests, a pinned `govulncheck` scan, and a GoReleaser snapshot build with checksum verification. To reproduce the release build locally, install GoReleaser v2.20.6, then run `goreleaser check` and `goreleaser release --snapshot --clean`. This does not publish artifacts. See [RELEASING.md](RELEASING.md).

## Design expectations

- Keep database access read-only when adapters are introduced.
- Make ordering, mapping, numeric, and snapshot assumptions explicit.
- Return errors instead of silently suppressing invalid data or stream failures.
- Do not add a dependency for functionality available in the standard library without a clear reason.
- Do not add migration execution or repair behavior to the verification engine.

## License

By contributing, you agree that your contribution is offered under the repository's MIT License.
