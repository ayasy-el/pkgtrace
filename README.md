# pkgtrace

pkgtrace is a read-only Linux CLI for inspecting installed software. It can identify which Pacman package owns an executable, list local installations, and trace installed Pacman dependencies. It runs without root, a daemon, or a persistent index.

## Quick start

Build with Go 1.23 or later, or extract the archive matching your Linux architecture.

```sh
go build -o pkgtrace ./cmd/pkgtrace
./pkgtrace inspect /usr/bin/bash --verbose
./pkgtrace search firefx --limit 5
./pkgtrace list -o name,source,size --sort size --descending
./pkgtrace list --orphans --plain
./pkgtrace deps pacman:bash --tree
./pkgtrace trace pacman:bash pacman:glibc --json
./pkgtrace sources
```

Use `list -i` or `search QUERY -i` with fzf installed to select an installation. `pkgtrace help` and [pkgtrace(1)](docs/pkgtrace.1) document the command line.

## Coverage in v0.2

| Detector | Evidence and limits |
| --- | --- |
| Pacman | Local package and ownership database, current sync repository membership, installed dependencies, and native orphan candidates. A foreign classification leaves the historical origin unknown. |
| Flatpak | Installed applications and runtimes visible to the user, with remote names and installation scope. Rounded sizes and dependency relationships are unavailable in this version. |
| AppImage | ELF signature in bounded PATH and application-directory scans. Repeat `--root DIR` to include additional locations. The scanner reads the artifact without launching it. |
| Unmanaged executables | Opt in with `list --unmanaged`. Discovery is relative to the configured scan roots and available Pacman ownership information. |

Go, Cargo, npm, uv, pipx, and the other adapters in the [roadmap](docs/06-roadmap.md) are planned for later milestones. Use `pkgtrace list --source aur` to see foreign packages whose name and version match an AUR checkout in the default yay or paru cache. This is inferred provenance. Stale or absent metadata and custom cache locations can leave AUR packages labeled `foreign`. Current repository membership, native orphan candidates, and graph paths describe the current installation.

pkgtrace trusts the host executables it locates through PATH. Discovery and graph queries use local data. JSON may include local paths or application names, so review it before sharing. Use `--strict` to require complete results within the selected discovery or traversal scope.

## Build and release

Run `go test -race ./...` and `go vet ./...`. On Arch, run `sh scripts/smoke-arch.sh "$PWD/pkgtrace"`. See the [release checklist](docs/release.md) for archive creation and verification. The CLI and JSON contract can change during the v0 series, with changes recorded in the [changelog](CHANGELOG.md).

Licensed under [Apache-2.0](LICENSE).
