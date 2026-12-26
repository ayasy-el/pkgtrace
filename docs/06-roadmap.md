# Release roadmap

## Shipped

| Release | Scope |
|---|---|
| v0.1 | Pacman ownership, inventory, and dependency graph. Flatpak, AppImage, and unmanaged discovery. Fuzzy search, optional fzf, duplicate candidates, PATH precedence, and Linux amd64/arm64 artifacts. |
| v0.2 | AUR catalog and local checkout evidence, split-package support, terminal aliases and colors, command-specific help, and Pacman install-reason parity. |

## v0.3 release scope and verification

v0.3 extends inventory to Python CLI tools managed by uv and pipx.

| Order | Work | Acceptance |
|---|---|---|
| 1 | uv and pipx inventory | Add a small internal detector contract at the first new adapter. Return normalized records plus coverage for `list`, `search`, `inspect`, and `sources`. Test installed metadata, configured locations, missing managers, and damaged environments. Verify that reading metadata does not run discovered entry points or perform maintenance. |
| 2 | Exact executable ownership for Python tools | Inspect by name, canonical ID, or executable path. Keep separate records when uv and pipx install the same tool. Test a shadowed binary, a moved environment, a broken symlink, and an injected pipx package with an exposed entry point. Keep launcher and resolved-target evidence separate. |
| 3 | Operation-specific Pacman work | Profile local DB scan, sync DB lookup, and graph construction separately. Reduce work for exact ownership and direct `deps` when repository data is unnecessary. Verify owner, reason, and provider parity against native tools. Re-run the 150 ms warm p95 exact-lookup target and record the measured gap. Preserve static builds and avoid requiring another system utility. |
| 4 | Portable coverage and output contracts | Distinguish inaccessible default roots from explicit roots and test `--strict` plus verbose and JSON reporting. Check an AppImage renamed without its suffix, a wrapper desktop entry, and malformed launcher data. Add fixed CLI contract tests for typed JSON, TSV, and terminal versus pipe rendering. |
| 5 | Release verification | Run unit, race, fuzz, lint, and vulnerability checks. Smoke test Pacman on desktop Arch and in a disposable Arch container. Exercise uv and pipx with preinstalled fixture tools. Verify reproducible Linux amd64/arm64 archives, checksums, and SBOMs. Update the man page, compatibility notes, and changelog. |

The Python adapters cover installed CLI tools managed by uv and pipx. Python environment graphs, dependency resolution, and package installation remain outside this milestone.

The core v0.3 features and release archives were verified on the Arch host and in a disposable Arch container. The Python fixtures cover damaged metadata, stale executable paths, a broken symlink, an injected package, and PATH shadowing. The [release checklist](release.md) records the measured exact-lookup gap. Profiling the remaining sync database overhead continues after v0.3.

## v0.4 shipped

- Add Go (`GOBIN`/`GOPATH/bin` buildinfo), Cargo (`.crates2.json`/`.crates.toml`), and npm (global `node_modules`) detectors with read-only inspection and executable ownership.
- Add `-f` / `--full` for full scans (all local detectors, unmanaged discovery on `list`, and opt-in online AUR checks with `vercmp` version comparison).
- Remove the `-a` shorthand in favor of `-f` / `--full` (keeping `--aur-online`).
- Sync the manual page with `-v`, `-V`, `-f`, `--aur-online`, interactive `fzf`, and the new detectors.

## v0.5 shipped

- Add `dpkg`/`apt`, `rpm` (with `libdnf5` reasons), `apk`, `pkg` (FreeBSD), `snap`, `nix`, `brew`, `pnpm`, `yarn`, `bun`, and `mise` detectors (20 total detectors).
- Extend `deps`, `why`, and `trace` dependency graph traversal to `dpkg`, `rpm`, and `apk`.
- Resolve `Active` status with `os.SameFile` for unified-dir symlinks and treat empty `/var/lib/dpkg/status` files as `unavailable`.

## Later releases

- Add desktop-launcher ownership, symlink/PATH shadowing explanations, and Flatpak app/runtime typing.
- Extend AUR discovery to configured cache roots. Test stale checkouts, version freshness, and catalog matches independently of installation provenance.
- Evaluate a shared column registry and shell completion after the v0.3 output contracts are covered by tests.
- Add managers and dependency types after documenting their native semantics and testing their coverage.
- Stabilize the CLI and JSON schema for v1.0, with a documented compatibility and deprecation policy.

## Contribution and release checks

Keep each pull request focused on one adapter or feature. Include fixtures, error cases, and documentation. Record public schema changes in the architecture decisions.

Before declaring a release ready, verify the acceptance cases, read-only behavior, help and man page, JSON compatibility, and artifacts. Use synthetic fixture data and follow the [release checklist](release.md).
