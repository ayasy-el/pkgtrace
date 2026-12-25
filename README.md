# pkgtrace

**Find what owns an executable, where it came from, and why it is installed.**

pkgtrace is a read-only command-line tool for inspecting installed software on Linux. It combines package-manager records, executable paths, and local metadata in one inventory. It runs without root, a daemon, or a persistent index. Network access is opt-in.

## Install

On Linux amd64 or arm64, install the current release to `~/.local/bin`:

```sh
curl -fsSL https://raw.githubusercontent.com/ayasy-el/pkgtrace/v0.3.1/install.sh | sh
pkgtrace --version
```

The installer verifies the archive against the published SHA-256 checksum before replacing the binary. You can [review the installer](install.sh) or download an archive and its checksums from [GitHub Releases](https://github.com/ayasy-el/pkgtrace/releases). Set `PKGTRACE_INSTALL_DIR` to choose a different directory.

### Install with Go

```sh
go install github.com/ayasy-el/pkgtrace/cmd/pkgtrace@v0.3.1
```

The binary goes to `GOBIN`, or to `$(go env GOPATH)/bin` when `GOBIN` is unset.

### Arch Linux package

Install `pkgtrace-bin` from the signed [Pacman repository](docs/pacman.md). Once configured, the package updates through `pacman -Syu`. The [PKGBUILD](packaging/aur/pkgtrace-bin/PKGBUILD) is also available for local builds.

### Build from source

Requires Go 1.23 or newer:

```sh
git clone https://github.com/ayasy-el/pkgtrace.git
cd pkgtrace
mkdir -p "$HOME/.local/bin"
go build -o "$HOME/.local/bin/pkgtrace" ./cmd/pkgtrace
pkgtrace --version
```

Make sure `$HOME/.local/bin` is on your `PATH`. The [release checklist](docs/release.md) covers building Linux amd64 and arm64 archives and verifying their checksums.

## Quick start

```sh
pkgtrace inspect /usr/bin/bash
pkgtrace search firefx --limit 5
pkgtrace list -o name,source,size --sort size --descending
pkgtrace deps pacman:bash --tree
pkgtrace trace pacman:bash pacman:glibc
pkgtrace sources
```

An exact inspection shows the owner, description, installation reason, and provenance when available. Use `--verbose` to see the underlying evidence. Bare targets such as `pkgtrace bash` also run inspection.

| Command | Shortcut | What it does |
| --- | --- | --- |
| `inspect TARGET` | `i` | Inspect a package, application, executable, or file path |
| `list` | `ls` | List and filter installed software |
| `search QUERY` | `s` | Search the local inventory with fuzzy matching |
| `sources` | `src` | Show detector availability and coverage |
| `deps TARGET` | `d` | Show Pacman dependencies or reverse dependencies with `-r` |
| `why TARGET` | `w` | Show the install reason and known paths from explicitly installed packages |
| `trace FROM TO` | `t` | Find an installed dependency path |
| `orphans` | `o` | List native Pacman orphan candidates |

Run `pkgtrace help COMMAND` or `pkgtrace COMMAND --help` for flags and examples. With fzf installed, `pkgtrace list -i` opens interactive selection.

## Detector coverage

| Detector | What pkgtrace reads |
| --- | --- |
| Pacman | Installed package records, file ownership, install reasons, current repository membership, dependencies, and native orphan candidates |
| Flatpak | Local applications and runtimes, configured remote names, and installation scopes |
| uv and pipx | Installed tool environments and executable metadata |
| AppImage | Artifact signatures in bounded application directories and PATH scans. Add roots with `--root DIRECTORY`. |
| Unmanaged executables | Opt-in discovery with `list --unmanaged` within the configured scan roots |

Dependency traversal currently covers Pacman. An installation reason is `unknown` when the available metadata cannot establish it. Coverage diagnostics explain skipped or inaccessible data.

### AUR provenance

An installed Pacman package can be `foreign` when it is absent from the configured sync databases. By default, pkgtrace checks local yay and paru checkout metadata for evidence of AUR provenance.

```sh
pkgtrace list --manager pacman --source aur
pkgtrace inspect pacman:PACKAGE --aur-online
```

`--aur-online` sends candidate package names to the public AUR API. A name match shows that the package is listed in AUR. A matching installed version strengthens the evidence, and `--aur-match version` requires it for online catalog matches.

## Scripting

```sh
pkgtrace list --manager pacman --plain -o name,version --no-header
pkgtrace inspect pacman:bash --json
```

Use `--plain` for escaped TSV, `--csv` for CSV tables, or `--json` for a versioned result envelope with coverage and warnings. Select explicit columns when consuming tables in scripts. `--strict` fails when results are incomplete. Machine-readable output has no terminal color and may contain local paths.

## Development

Run `go test -race ./...` and `go vet ./...`. On Arch Linux, build the executable and run `sh scripts/smoke-arch.sh "$PWD/pkgtrace"`.

- [Contributing](CONTRIBUTING.md)
- [Changelog](CHANGELOG.md)
- [Roadmap](docs/06-roadmap.md)
- [Manual page](docs/pkgtrace.1)
- [Security reporting](SECURITY.md)

Copyright 2026 ayasy-el. Licensed under [Apache-2.0](LICENSE). See [NOTICE](NOTICE).
