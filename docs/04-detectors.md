# Detector specification
Commands are candidate integration mechanisms; verify on supported versions before release. Read-only local calls only.

| Adapter | Inventory / ownership evidence | Limits |
|---|---|---|
| Pacman | `pacman -Q`, `-Qi`, `-Qo`, `-Qn`, `-Qm`, `-Qe`; local DB metadata | foreign != AUR; sync repo match != original origin |
| AUR | foreign package plus an official AUR Git origin and matching package name and version in cached .SRCINFO from the default yay/paru locations | cannot reliably distinguish paru/yay; no default network |
| Flatpak | `flatpak list` with explicit columns, `flatpak info`, user/system scopes | origin is configured remote, not necessarily Flathub |
| AppImage | bounded scan of PATH, desktop Exec references, ~/Applications, ~/AppImages, /opt and explicit roots; ELF/AppImage magic | arbitrary locations and renamed files may be missed |
| Manual | executable in configured roots/PATH without known ownership | unmanaged is relative to supported detectors; not proof of manual install |
| uv | `uv tool list`, tool environment metadata | not every Python environment |
| pipx | `pipx list --json`, environment metadata | custom homes and missing metadata |
| npm/pnpm/bun | global inventory and package manifests per configured prefix | project-local dependencies out of default scope |
| Cargo | `cargo install --list`, cargo install metadata | transitive crate metadata often unavailable |
| Go | `go version -m PATH` or debug/buildinfo on binaries | module metadata does not prove go install |
| Snap | `snap list` | daemon availability and classic confinement |
| Nix | profile metadata and store paths | multiple profiles, generations |
| Homebrew | `brew list --versions`, local receipts | custom prefixes |
| Mise/ASDF | local tool inventory and shim resolution | shim may select version by current directory |
| APT/DNF/Zypper | native installed DB and ownership query | later distro-specific work |

## Pacman implementation details
Prefer machine-readable local database records for dependency metadata after validating format and permissions; use CLI for ownership and inventory. Parse `%NAME%`, `%VERSION%`, `%DEPENDS%`, `%OPTDEPENDS%`, `%PROVIDES%`, `%REASON%` as applicable. Do not mutate DB or lock it for writing. Snapshot consistency: detect changes during scan and warn/retry once. Repository association from local sync DB only; stale or absent DB yields unknown. Pacman log may corroborate installation time but not helper identity. Do not label all foreign packages AUR.

## Portable and manual safety
Never execute an AppImage (including extraction flags) to inspect it. Detect supported signatures via bounded reads; desktop entries parsed as data, never shell commands. No recursive traversal through symlink directories by default. No whole disk scan. Manual binaries are candidates only after ownership checks. AppImage internal dependency inspection deferred; bundled libraries differ from host dependencies.

## Coverage contract
Each detector documents supported scope, inventory, ownership, dependency support and known gaps. Missing command is normal; installed command failing is partial. No detector should silently claim complete coverage outside its roots. Record evidence and avoid fabricated versions or source labels.
