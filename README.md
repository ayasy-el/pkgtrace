# pkgtrace

[![Release](https://img.shields.io/github/v/release/ayasy-el/pkgtrace)](https://github.com/ayasy-el/pkgtrace/releases)
[![CI](https://github.com/ayasy-el/pkgtrace/actions/workflows/ci.yml/badge.svg)](https://github.com/ayasy-el/pkgtrace/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/github/go-mod/go-version/ayasy-el/pkgtrace)](go.mod)
[![License](https://img.shields.io/github/license/ayasy-el/pkgtrace)](LICENSE)
![Platform](https://img.shields.io/badge/platform-linux%20amd64%20%7C%20arm64-blue)

**Find out what owns an executable, where it came from, and why it is installed.**

`pkgtrace` is a read-only CLI for inspecting installed software on Linux. It brings Pacman, dpkg/apt, RPM, apk, FreeBSD pkg, Snap, Nix, Homebrew, Flatpak, uv, pipx, Go, Cargo, npm, pnpm, Yarn, Bun, mise, and AppImages into one searchable inventory — no root required, no daemon, no persistent index, and network access is strictly opt-in.

```console
$ pkgtrace inspect /usr/bin/bash
Name          bash
Description   The GNU Bourne Again shell
Version       5.3.20-1
Manager       pacman
Source        core
Source Basis  current repository match in local sync database
Reason        dependency
Installed     —
Updated       2026-10-28
Size          10.1 MB
Size Basis    installed
Scope         system
Executable    /usr/bin/bash
Active        yes
ID            pacman:system:bash
```

[Why pkgtrace](#why-pkgtrace) · [Install](#install) · [Features & examples](#features--examples) · [Commands](#command-reference) · [Scripting](#scripting--machine-readable-output) · [Detectors](#detector-coverage)

---

## Why pkgtrace?

- **One view across managers** — query Pacman packages, Flatpak apps/runtimes, uv/pipx Python tools, and AppImages without remembering five different CLIs.
- **Read-only by design** — never needs `sudo`, never runs discovered executables, and never modifies package state or local databases.
- **Honest provenance** — shows the evidence behind each match and reports `unknown` or `partial` coverage rather than guessing.
- **Built for both humans and scripts** — clean terminal tables with colors and shortcuts, plus `--plain` (TSV), `--csv`, and versioned `--json` output.

## Install

### Quick install (Linux amd64 / arm64)

Installs the latest release to `~/.local/bin` after verifying its SHA-256 checksum:

```sh
curl -fsSL https://raw.githubusercontent.com/ayasy-el/pkgtrace/v0.5.0/install.sh | sh
pkgtrace --version
```

You can [review `install.sh`](install.sh) or download release archives and checksums manually from [GitHub Releases](https://github.com/ayasy-el/pkgtrace/releases). Set `PKGTRACE_INSTALL_DIR` to install somewhere else.

### Install with Go

```sh
go install github.com/ayasy-el/pkgtrace/cmd/pkgtrace@v0.5.0
```

Installs to `GOBIN`, or `$(go env GOPATH)/bin` if `GOBIN` is unset.

### Arch Linux package

A [`PKGBUILD` for `pkgtrace-bin`](packaging/aur/pkgtrace-bin/PKGBUILD) is included in this repository. Build and install it with Pacman:

```sh
git clone https://github.com/ayasy-el/pkgtrace.git
cd pkgtrace/packaging/aur/pkgtrace-bin
makepkg -si
```

### Build from source

Requires Go 1.23 or newer:

```sh
git clone https://github.com/ayasy-el/pkgtrace.git
cd pkgtrace
mkdir -p "$HOME/.local/bin"
go build -o "$HOME/.local/bin/pkgtrace" ./cmd/pkgtrace
pkgtrace --version
```

Make sure `$HOME/.local/bin` is on your `PATH`. See the [release checklist](docs/release.md) for cross-compiling release archives and verifying checksums.

---

## Features & examples

> Tip: run `pkgtrace help COMMAND` (or `pkgtrace COMMAND --help`) anytime for flags and examples. You can also omit `inspect` for bare targets — `pkgtrace bash` works just like `pkgtrace inspect bash`.

### 1. Inspect any package, app, or executable path

Pass a package name, a qualified ID (like `pacman:bash`), or a file path. Add `--verbose` to see the underlying evidence behind the result.

```console
$ pkgtrace inspect /usr/bin/bash --verbose
Name          bash
Description   The GNU Bourne Again shell
Version       5.3.20-1
Manager       pacman
Source        core
Source Basis  current repository match in local sync database
Reason        dependency
Installed     —
Updated       2026-10-28
Size          10.1 MB
Size Basis    installed
Scope         system
Executable    /usr/bin/bash
Active        yes
ID            pacman:system:bash

Evidence
  pacman local database
  current repository match in local sync database
  requested or PATH path: /usr/bin/bash
```

### 2. Fuzzy search your local software

Don't remember the exact package name? `search` uses fuzzy matching across every enabled detector. Use `--exact` when you only want exact name matches.

```console
$ pkgtrace search bsh --limit 5
UPDATED     NAME      SOURCE  REASON          SIZE
2025-12-31  libshout  extra   dependency  206.6 kB
2026-07-24  zsh       extra   explicit      7.3 MB
2026-10-28  bash      core    dependency   10.1 MB
2026-08-27  libssh    extra   dependency  785.5 kB
2026-08-27  libssh2   core    dependency  514.6 kB
```

### 3. List, filter, and sort everything installed

Pick exactly the columns you care about with `-o`, filter by manager/source/scope/date/size, and sort by size, name, update date, and more.

```console
$ pkgtrace list --manager pacman --source core -o name,version,source,size --sort size --descending --limit 5
NAME                   VERSION                     SOURCE      SIZE
linux-headers          7.2.11.arch1-1              core    337.0 MB
gcc                    16.2.1+r23+gd564253eb6c8-1  core    231.6 MB
linux                  7.2.11.arch1-1              core    169.5 MB
linux-firmware-intel   20260916-1                  core    144.7 MB
linux-firmware-nvidia  20260916-1                  core    108.6 MB
```

Useful quick filters:

```sh
pkgtrace list --explicit --sort updated --descending --limit 10   # recently updated explicit packages
pkgtrace list --min-size 500MB --sort size --descending           # biggest installs
pkgtrace list --since 7d                                          # updated in the last 7 days
pkgtrace list --list-columns                                      # see all available columns
pkgtrace list -i                                                  # browse interactively with fzf
```

### 4. Spot orphans, duplicates, and unmanaged binaries

Find native Pacman orphan candidates right away with `orphans` (shorthand for `list --orphans`):

```console
$ pkgtrace orphans -o name,version,source,size --limit 5
NAME                 VERSION    SOURCE      SIZE
dpkg                 1.23.11-1  extra     7.6 MB
extra-cmake-modules  6.32.0-1   extra     2.3 MB
help2man             1.49.3-2   extra   396.1 kB
httpdirfs            1.3.3-1    AUR     178.0 kB
meson                1.12.1-2   extra    17.7 MB
```

You can also check for duplicate installations across managers or opt into scanning for unmanaged executables:

```sh
pkgtrace list --duplicates
pkgtrace list --unmanaged --root "$HOME/.local/bin"
```

### 5. Explore dependencies and ask "why is this installed?"

Visualize a Pacman dependency tree (use `--show-source` to include repo labels, `-r` for reverse dependencies, and `--optional` to include optional deps):

```console
$ pkgtrace deps pacman:bash --tree
bash
├── glibc
│   ├── filesystem
│   ├── linux-api-headers
│   └── tzdata
├── ncurses
│   ├── glibc (reference)
│   ├── libgcc
│   └── libstdc++
├── readline
│   ├── glibc (reference)
│   ├── ncurses (reference)
│   └── ncurses (reference)
└── readline (reference)
```

Trace which explicitly installed packages pull in a dependency with `why`:

```console
$ pkgtrace why pacman:readline --limit 5
pkgtrace: dependency graph has unresolved or ambiguous relationships
pkgtrace: dependency traversal reached its bounds
Name      readline
Manager   pacman
Reason    dependency
Source    core

Dependency paths
7zip -> bash -> readline
alsa-utils -> bash -> readline
snapd -> apparmor -> bash -> readline
appmenu-gtk-module -> bash -> readline
inkscape -> gtkmm3 -> atkmm -> at-spi2-core -> bash -> readline
```

Or check the shortest dependency path between any two packages with `trace` (add `--all-paths` to enumerate bounded simple paths):

```console
$ pkgtrace trace pacman:podman pacman:glibc --show-source
pkgtrace: dependency graph has unresolved or ambiguous relationships
podman [extra] -> glibc [core]
```

> Dependency traversal (`deps`, `why`, and `trace`) supports Pacman, dpkg/apt, RPM, and apk. Native orphan discovery (`orphans`) currently covers Pacman.

### 6. Check detector availability and coverage

See which software sources `pkgtrace` found on your machine, how many entries each returned, and whether coverage is `complete`, `partial`, or `none`:

```console
$ pkgtrace sources
DETECTOR  STATUS     PACKAGES  COVERAGE
appimage  available         6  partial
flatpak   available        17  complete
manual    disabled          —  none
pacman    available      1961  complete
pipx      available         4  complete
uv        available         1  complete
```

### 7. Verify AUR provenance

On Arch, a Pacman package is marked `foreign` when it isn't in your configured sync databases. By default, `pkgtrace` checks local `yay` and `paru` checkout metadata for AUR evidence — no network calls.

```sh
pkgtrace list --manager pacman --source aur
pkgtrace inspect pacman:PACKAGE -f
```

Passing `-f` / `--full` runs all local detectors, includes unmanaged executables on `list`, and opts into sending candidate foreign package names to the public AUR API (comparing the online version against the installed version via `vercmp` when available). Use `--aur-online` if you only want the AUR check without enabling unmanaged discovery. Add `--aur-match version` to require an exact version match for online lookups.

---

## Command reference

| Command | Shortcut | What it does |
| --- | --- | --- |
| `inspect TARGET` | `i` | Inspect a package, application, executable, or file path |
| `list` | `ls` | List, filter, and sort installed software |
| `search QUERY` | `s` | Fuzzy-search the local inventory (`--exact` for exact matches) |
| `sources` | `src` | Show detector availability, package counts, and coverage |
| `deps TARGET` | `d` | Show Pacman dependencies (or reverse deps with `-r`) |
| `why TARGET` | `w` | Explain why a package is installed with paths from explicit packages |
| `trace FROM TO` | `t` | Find dependency path(s) between two installed packages |
| `orphans` | `o` | List native Pacman orphan candidates (shorthand for `list --orphans`) |
| `version` | `v` | Show the `pkgtrace` version and build platform |
| `help [COMMAND]` | — | Show general help or help for a specific command |

With `fzf` installed, `pkgtrace -i` (or `pkgtrace list -i` / `pkgtrace search QUERY -i`) opens interactive selection with aligned columns and a header. Passing a query pre-fills `fzf` so you can edit or clear it to browse everything.

<details>
<summary><strong>Common flags & available columns</strong></summary>

**Global output & diagnostics**

- `--json` — versioned JSON envelope with results, warnings, and coverage
- `--plain` — plain text or escaped TSV (great for `awk` / `cut`)
- `--no-color` — disable terminal colors
- `-v, --verbose` — include extra diagnostic evidence
- `-V, --version` — show version and build platform
- `--strict` — exit non-zero when results are incomplete
- `--timeout DURATION` — overall deadline (default `10s`)

**Inventory filters & presentation (`list`, `search`, `orphans`)**

- `-m, --manager NAME` · `-s, --source NAME` · `--scope user|system`
- `-e, --explicit` · `--since DATE|DURATION` · `--min-size SIZE` · `--max-size SIZE`
- `--sort FIELDS` · `--descending` · `--limit N`
- `-o, --output COLUMNS` · `--list-columns` · `--csv` · `--no-header` · `--bytes`
- `-i, --interactive` (requires `fzf`) · `--root DIRECTORY` (repeatable)
- `-f, --full` · `--aur-online` · `--aur-match name|version`

**Inventory columns** (`-o all` selects all):

`name`, `version`, `manager`, `source`, `origin`, `reason`, `size`, `size_basis`, `installed`, `updated`, `path`, `description`, `scope`, `active`, `dependencies`, `required_by`, `confidence`, `id`

**Dependency listing columns** (`deps -o ...`):

`name`, `source`, `relation`, `status`, `constraint`, `id`

</details>

---

## Scripting & machine-readable output

Machine-readable modes automatically disable terminal color and may include local filesystem paths. Pass `--strict` in automation if you want partial coverage to fail.

### Escaped TSV (`--plain`) or CSV (`--csv`)

```console
$ pkgtrace list --manager pacman --source core --plain -o name,version,source --no-header --limit 4
acl	2.4.0-1	core
archlinux-keyring	20260909-1	core
attr	2.6.0-1	core
audit	4.2.1-1	core
```

### Versioned JSON (`--json`)

`pkgtrace inspect pacman:bash --json` emits a single-line JSON envelope (formatted here for readability):

```json
{
  "schema_version": "1.0",
  "results": [
    {
      "id": "pacman:system:bash",
      "name": "bash",
      "version": "5.3.20-1",
      "manager": "pacman",
      "source": "core",
      "origin": "core",
      "reason": "dependency",
      "size": 10055840,
      "size_basis": "installed",
      "installed": null,
      "updated": "2026-10-28T23:43:58+07:00",
      "path": null,
      "description": "The GNU Bourne Again shell",
      "architecture": "x86_64",
      "scope": "system",
      "active": null,
      "dependencies": null,
      "required_by": null,
      "confidence": "verified",
      "mechanism": "pacman",
      "frontend": null,
      "evidence": [
        "pacman local database",
        "current repository match in local sync database"
      ],
      "paths": []
    }
  ],
  "warnings": [],
  "coverage": {
    "appimage": { "detector": "appimage", "status": "disabled", "packages": null, "coverage": "none" },
    "flatpak":  { "detector": "flatpak",  "status": "disabled", "packages": null, "coverage": "none" },
    "manual":   { "detector": "manual",   "status": "disabled", "packages": null, "coverage": "none" },
    "pacman":   { "detector": "pacman",   "status": "available", "packages": 1, "coverage": "complete" },
    "pipx":     { "detector": "pipx",     "status": "disabled", "packages": null, "coverage": "none" },
    "uv":       { "detector": "uv",       "status": "disabled", "packages": null, "coverage": "none" }
  },
  "partial": false
}
```

---

## Detector coverage

| Detector | What `pkgtrace` reads |
| --- | --- |
| **Pacman** | Installed package records, file ownership, install reasons, current repository membership, dependencies, and native orphan candidates |
| **dpkg / apt** | Debian/Ubuntu/Termux status database, `apt` extended states (`explicit` vs `dependency`), and `dpkg-query -S` path ownership |
| **RPM** | Fedora/RHEL/openSUSE installed packages via `rpm -qa`, `libdnf5` install reasons when available, dependencies, and `rpm -qf` path ownership |
| **apk** | Alpine Linux `/lib/apk/db/installed`, `/etc/apk/world` install reasons, dependencies, and built-in path ownership |
| **pkg** | FreeBSD `pkg query` (including repo and automatic flag) and `pkg which` path ownership |
| **Snap** | Local `.snap` archives, mounted `meta/snap.yaml` metadata, and `/snap/bin` ownership without talking to `snapd` |
| **Nix** | User and system profile manifests (`manifest.json`) and `/nix/store` symlink targets |
| **Homebrew** | Linuxbrew `Cellar` (with `INSTALL_RECEIPT.json` reasons and taps) and `Caskroom` |
| **Flatpak** | Local applications and runtimes, configured remote names, and installation scopes |
| **uv and pipx** | Installed tool environments and executable metadata |
| **Go, Cargo, and npm** | Go binary `buildinfo` (`GOBIN`/`GOPATH/bin`), Cargo manifests (`.crates2.json`/`.crates.toml`), and global npm `package.json` entries (including scoped packages) |
| **pnpm, Yarn, Bun, and mise** | Global `pnpm`/`yarn`/`bun` packages (top-level `package.json` filtering for `bun`/`yarn`) and `mise` tool installs |
| **AppImage** | Artifact signatures in bounded application directories and `PATH` scans (add custom paths with `--root DIRECTORY`) |
| **Unmanaged executables** | Opt-in discovery via `list --unmanaged` within the configured scan roots |

When available metadata cannot prove why something was installed, `pkgtrace` reports `unknown` instead of guessing. Coverage diagnostics explain any skipped or inaccessible roots.

---

## Development

```sh
go test -race ./...
go vet ./...
```

On Arch Linux, build the binary and run the smoke test:

```sh
sh scripts/smoke-arch.sh "$PWD/pkgtrace"
```

### More documentation

- [Contributing](CONTRIBUTING.md)
- [Changelog](CHANGELOG.md)
- [Roadmap](docs/06-roadmap.md)
- [Manual page](docs/pkgtrace.1)
- [Security reporting](SECURITY.md)

---

Copyright 2026 ayasy-el. Licensed under [Apache-2.0](LICENSE). See [NOTICE](NOTICE).
