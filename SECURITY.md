# Security Policy

## Supported versions

Security fixes are made on the default branch and shipped in a new release of the latest major version.

| Version | Supported |
| --- | --- |
| v1.x (latest release) | Yes |
| Untagged development builds | No |

## Reporting a vulnerability

Please do not disclose suspected vulnerabilities in a public issue. Use GitHub's private vulnerability reporting for `sakib-maho/ikoguard` when available. If it is unavailable, contact the repository owner privately through a verified channel listed on the GitHub profile and include a concise description and reproduction steps. Do not send credentials or production records.

## Operational guidance

- Keep database DSNs in environment variables named by the YAML config. Do not put passwords, tokens, or private key contents in YAML, shell command arguments, CI logs, or reports. Restrict environment-secret access to the verification job.
- Use separate, dedicated accounts for source and target. Grant only connection, schema/metadata lookup, and `SELECT` on the mapped tables. Do not grant writes, DDL, or administrative privileges. Keep database-side grants as the enforcement boundary even though IkoGuard uses read-only transactions.
- Require TLS and certificate verification. For MySQL use `tls=true` with system trust roots and a matching DNS name, or an explicitly reviewed private-CA setup. For PostgreSQL use `sslmode=verify-full` and a trusted root certificate. Do not use `skip-verify`, `preferred`, or `sslmode=require` as server identity verification.
- Arrange stable snapshots externally. MySQL tables must use a transactional storage engine such as InnoDB. A successful read-only transaction does not make nontransactional table reads stable.
- Treat generated JSON reports as restricted artifacts. Row keys, row contents, DSNs, and monetary totals are omitted, but mapping and rule names and discrepancy counts remain.
- Config files are capped at 1 MiB. YAML parser failures use generic messages because parser diagnostics can echo malformed scalar contents. Comparison validation errors also avoid copying keys and invalid values into error text.

The CLI and adapters never intentionally log credentials or row values. Error messages from the CLI should remain safe for CI logs; users should still avoid enabling driver-level debug logging outside controlled environments.

The CI workflow runs `govulncheck` on the module and builds release snapshots without publishing them. GoReleaser snapshot mode writes artifacts under `dist/` only. Releases are published manually by the maintainer from a reviewed tag; see [RELEASING.md](RELEASING.md).
