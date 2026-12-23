# Third-party notices

The IkoGuard CLI includes the Go modules below. Their license texts are reproduced unchanged in [`third_party/licenses/`](third_party/licenses/). The module set and SPDX identifiers were checked with `go-licenses v2.0.1` using:

```sh
go-licenses report ./cmd/ikoguard
go-licenses check ./cmd/ikoguard --allowed_licenses=MIT,BSD-3-Clause,MPL-2.0
```

| Module | Version | License | Upstream |
| --- | --- | --- | --- |
| `filippo.io/edwards25519` | `v1.2.0` | BSD-3-Clause | <https://github.com/FiloSottile/edwards25519> |
| `github.com/go-sql-driver/mysql` | `v1.10.2` | MPL-2.0 | <https://github.com/go-sql-driver/mysql> |
| `github.com/jackc/pgpassfile` | `v1.0.0` | MIT | <https://github.com/jackc/pgpassfile> |
| `github.com/jackc/pgservicefile` | `v0.0.0-20240606120523-5a60cdf6a761` | MIT | <https://github.com/jackc/pgservicefile> |
| `github.com/jackc/pgx/v5` | `v5.9.2` | MIT | <https://github.com/jackc/pgx> |
| `github.com/jackc/puddle/v2` | `v2.2.2` | MIT | <https://github.com/jackc/puddle> |
| `go.yaml.in/yaml/v3` | `v3.0.6` | MIT | <https://github.com/yaml/go-yaml> |
| `golang.org/x/sync` | `v0.22.0` | BSD-3-Clause | <https://cs.opensource.google/go/x/sync> |
| `golang.org/x/text` | `v0.41.0` | BSD-3-Clause | <https://cs.opensource.google/go/x/text> |

The MySQL driver is MPL-2.0. IkoGuard does not modify it. Binary archives include the upstream MPL-2.0 license text and this notice; the corresponding source is available from the listed upstream project and the pinned Go module version. Preserve the bundled notices when redistributing an archive. Review upstream license terms before modifying or redistributing covered source files.
