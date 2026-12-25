# Quality, security and releases
## Testing
Unit: parser fixtures, fuzzy ranking, graph cycles, provider constraints, symlink ownership, path normalization, output escaping. Golden: CLI stdout/stderr and JSON. Integration: disposable Arch container with known packages; Flatpak and portable fixtures; actual host smoke test for desktop-specific behavior. CI must not assume container coverage proves desktop coverage. Fuzz parsers and desktop entry parsing. Race tests and cancellation tests. Verify no writes to package databases, no network, no execution of inspected files.

## Performance targets (proposed, not measured)
Exact Pacman inspect p95 < 150 ms warm; inventory/search p95 < 1 s for 2,000 records on a documented reference machine excluding slow external managers; graph traversal O(V+E) for BFS; bounded scan memory and subprocess output. Benchmark cold/warm separately and publish machine/versions. Slow adapters may yield partial results rather than hang. Initial default overall timeout 10 s, per adapter 3 s; configurable.

## Security
No root required. Never shell interpolate input; validate target arguments and option boundaries. Treat filenames, package metadata, desktop Exec and fzf output as untrusted; escape terminal control sequences. Use trusted system command paths where possible; document PATH trust and never run target binaries. Bound file reads, subprocess output, graph traversal, scan depth and workers. Avoid following directory symlinks. No telemetry or network by default. JSON may contain private local paths; warn users before sharing diagnostic output. Use Go vulnerability scanning and dependency review.

## CI and release
GitHub Actions proposed: gofmt, go vet, go test, race, fuzz smoke, govulncheck, staticcheck, Arch integration. Pin third-party actions to reviewed commit SHAs. Build Linux amd64/arm64 with CGO_ENABLED=0 where supported; verify reproducibility and smoke test binaries. Publish tarballs, SHA256 checksums, SBOM, provenance/signature when configured, changelog. GoReleaser optional. No package-manager publishing until packaging tested. AUR PKGBUILD later; no automatic publication without maintainer authorization.

## Governance
README quickstart, man page, examples, CONTRIBUTING, CODE_OF_CONDUCT, SECURITY, CHANGELOG, issue templates, PR checklist, license after approval. Semantic versioning; pre-1.0 changes documented, v1 stable CLI/JSON schema with deprecation policy. Security reports via private repository reporting once enabled. Supported OS/architecture and adapter versions published per release. No invented support SLA.
