# Contributing

Use Go 1.23 or later and run `gofmt`, `go vet ./...`, and `go test -race ./...` before submitting a change. Use synthetic fixture metadata and include an Arch smoke test when changing native integration. See [the release checklist](docs/release.md).

Keep evidence local and explicit. Adapters should use read-only queries with bounded execution and avoid executing inspected files. For CLI and JSON changes, update [the contract](docs/02-cli.md), the man page, and the changelog alongside tests.
