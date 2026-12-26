# Changelog

## 0.5.0

- Add read-only detectors and executable path ownership for `dpkg`/`apt` (Debian, Ubuntu, Termux), `rpm` (Fedora, RHEL, openSUSE), `apk` (Alpine Linux), and `pkg` (FreeBSD).
- Add `snap` (direct archive + `snap.yaml` parsing without invoking `snapd`), `nix` (`manifest.json` + `/nix/store` symlinks), `brew` (`Cellar` + `INSTALL_RECEIPT.json` + `Caskroom`), `pnpm`, `yarn`, `bun` (filtered to top-level globals), and `mise` detectors.
- Enrich `rpm` records with `libdnf5` install reasons from `/usr/lib/sysimage/libdnf5/packages.toml` when readable.
- Extend `deps`, `why`, and `trace` dependency graph traversal to `dpkg`, `rpm` (with self-edge and target deduplication), and `apk`.
- Treat empty `/var/lib/dpkg/status` files as `unavailable` and resolve `Active` status using `os.SameFile` for unified-dir symlinks (such as Fedora 42's `/usr/sbin -> bin`).

## 0.4.0

- Add Go (`GOBIN`/`GOPATH/bin` buildinfo), Cargo (`.crates2.json` and `.crates.toml`), and npm (global `node_modules`) detectors with read-only metadata inspection and executable ownership.
- Add `-f` (`--full`) to run all local detectors, unmanaged discovery (on `list`), and opt-in online AUR checks in one scan.
- Compare online AUR catalog versions against installed Pacman versions using `vercmp` when available.
- Remove the `-a` shorthand in favor of `-f` (`--full`). Keep `--aur-online` for targeted AUR-only checks.
- Sync the manual page with `-v`, `-V`, `-f`, `--aur-online`, interactive `fzf`, and the new developer-tool detectors.

## 0.3.2

- Add `-v` (`--verbose`), `-V` (`--version`), and `-a` (`--aur-online`) shorthand flags.
- Fix interactive `fzf` search dropping package names when combining `--with-nth=2..` with `--nth=2..`.
- Align interactive `fzf` columns with a pinned header, reverse layout, optional ANSI colors, and `NAME`, `VERSION`, `MANAGER`, `SOURCE`, `REASON`, and `SCOPE` defaults.
- Pre-fill `fzf` with `--query` on `pkgtrace search QUERY -i` without trimming the inventory (unless `--exact` is passed), and defer `enrichPaths` until a package is selected.
- Refresh the README with real usage examples and badges, and skip CI on documentation-only changes.

## 0.3.1

- Enable versioned installs through the public Go module path.
- Add an Arch Linux package recipe for the release binaries.

## 0.3.0

- Discover installed uv tools and pipx environments and resolve their executables by path.
- Skip Pacman repository enrichment for dependency traces that request neither source labels nor JSON.

## 0.2.9

- Recognize Pacman local records without a reason field as explicitly installed.

## 0.2.8

- Add command-specific help for long command names and their aliases.

## 0.2.7

- Add short subcommand aliases and terminal colors for inspection and tables.

## 0.2.6

- Match AUR packages by name by default, including when a local AUR checkout has a different version. Keep version matches as stronger evidence.

## 0.2.5

- Add name-only AUR catalog matching for an installed-package list equivalent to the Paru AUR filter.

## 0.2.4

- Add an opt-in AUR catalog check for installed foreign packages when local checkout evidence is unavailable.

## 0.2.3

- Show available package descriptions in inspect output.

## 0.2.2

- Move permission warnings for default portable scan roots to verbose, strict, and JSON modes. Keep regular warnings for explicit roots.

## 0.2.1

- Accept official AUR checkout URLs with or without the optional `.git` suffix.

## 0.2.0

- Report inferred AUR provenance for foreign packages when a local yay or paru checkout has a matching AUR origin, package name, and version.
- Support split packages via the Pacman package base. Preserve existing repository labels and uncorroborated foreign classifications.

## 0.1.0

- Added local inspection, fuzzy search, configurable inventory, and detector coverage reporting.
- Added Pacman ownership, repository membership, native orphan candidates, and dependency traversal.
- Added Flatpak inventory, bounded AppImage discovery, and opt-in unmanaged executable discovery.
- Added JSON, CSV, TSV, optional fzf selection, and reproducible Linux archives for amd64 and arm64.
