# Release process

IkoGuard release artifacts are built from a reviewed commit and a reviewed version tag. Release publication is not automated in CI. Complete the checks below before each release; publishing is a deliberate maintainer action.

## Local verification without publishing

Use Go 1.27.5 and GoReleaser v2.20.6:

```sh
go test ./...
go test -race ./...
go vet ./...
golangci-lint run
govulncheck ./...
goreleaser check
goreleaser release --snapshot --clean
```

Snapshot mode builds archives and `dist/checksums.txt` locally without uploading release assets. It does not create a tag or GitHub release. Inspect the six platform archives and verify the checksum file before removing `dist/`:

```sh
(cd dist && shasum -a 256 -c checksums.txt)
dist/ikoguard_darwin_arm64_v8.0/ikoguard version
```

## Supported build targets

GoReleaser builds `linux`, `darwin`, and `windows` for `amd64` and `arm64`. Archives are `.tar.gz` except Windows `.zip`. `checksums.txt` contains SHA-256 checksums. Builds disable CGO so the CLI has no C runtime dependency. This is a cross-build matrix, not a claim of runtime testing on each operating system.

## Maintainer release steps

1. Confirm the release decision with the project owner.
2. Review the changelog, security notes, supported Go version, and CI result for the exact commit.
3. Create and push an annotated semantic version tag only after explicit project approval. Never move or overwrite a published tag.
4. In a clean checkout of that tag, rerun the checks above and inspect a snapshot build.
5. Publish with GoReleaser and a narrowly scoped GitHub token only after artifact names, checksums, and release notes are reviewed:

   ```sh
   goreleaser release --clean --release-notes release-notes/vX.Y.Z.md
   ```

6. Verify downloaded checksums, the published release page, and `go install` of the tagged version from a clean environment.

CI builds snapshots only. It has no publish workflow.
