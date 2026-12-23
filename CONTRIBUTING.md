# Contributing

Thanks for considering a contribution. IkoGuard is an early-stage verification tool; changes should keep its results explicit and avoid implying guarantees the implementation cannot provide.

## Before opening a change

- Open an issue for broad behavior or API changes so semantics can be discussed.
- Keep pull requests focused and include tests for behavior changes.
- Do not include credentials, production data, or proprietary implementation details.

## Local checks

Use the Go version declared by `go.mod` or a compatible newer toolchain:

```sh
gofmt -w .
go vet ./...
go test ./...
go test -race ./...
golangci-lint run
```

The GitHub Actions workflow runs formatting checks, vet, unit tests, race detection, and golangci-lint. Keep both README files accurate when behavior or limitations change.

## Design expectations

- Keep database access read-only when adapters are introduced.
- Make ordering, mapping, numeric, and snapshot assumptions explicit.
- Return errors instead of silently suppressing invalid data or stream failures.
- Do not add a dependency for functionality available in the standard library without a clear reason.
- Do not add migration execution or repair behavior to the verification engine.

## License

By contributing, you agree that your contribution is offered under the repository's MIT License.
