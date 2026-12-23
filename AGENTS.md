# stogarr

Self-hosted media acquisition engine in Go. Trackers are read through Jackett's indexer definitions, run by the `cardigann` package.

## Layout

- `cmd/stogarr/` wiring only (`main.go`).
- `cardigann/` public package: loads and runs Jackett definitions. Knows nothing about Torznab or config files.
- `torznab/` public package: Torznab types and HTTP handler.
- `internal/` all other code.

## Commands

- `make test`
- `make lint`
- `make build`
- `make vuln`

## Rules

- `gofmt`, `go vet` and `golangci-lint` must be clean.
- Wrap errors with context (`fmt.Errorf("...: %w", err)`). `ctx context.Context` is the first parameter of anything doing I/O.
- Stdlib first; no new dependency without a reason.
- The repo is public. No secrets, tracker credentials, cookies, passkeys, internal hostnames or IPs, or real user data in code, tests, fixtures or examples. Recorded tracker replies have every secret replaced before they are committed.
- Never log or return passwords, cookies, passkeys or API keys in logs, errors or HTTP responses. URLs that carry a key are logged with it redacted.
- Trackers are protected in code: every request to a tracker goes through its rate limit, and failed logins back off. No code path may bypass them.
- A failing tracker is reported as an error, never as an empty result.
- Definitions are data from Jackett (GPL-2.0). They are never embedded in the binary; they ship as separate files and are read at runtime.
- An indexer only talks to the hosts its definition names.
- Every package has tests: table tests for filters, templates and selectors; fake HTTP servers for trackers; a check that no secret appears in output or logs.
- Conventional commits (`feat:`, `fix:`, `chore:`, ...).
