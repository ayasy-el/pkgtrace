# Changelog

## 0.2.0

- Report inferred AUR provenance for foreign packages when a local yay or paru checkout has a matching AUR origin, package name, and version.
- Support split packages via the Pacman package base. Preserve existing repository labels and uncorroborated foreign classifications.

## 0.1.0

- Added local inspection, fuzzy search, configurable inventory, and detector coverage reporting.
- Added Pacman ownership, repository membership, native orphan candidates, and dependency traversal.
- Added Flatpak inventory, bounded AppImage discovery, and opt-in unmanaged executable discovery.
- Added JSON, CSV, TSV, optional fzf selection, and reproducible Linux archives for amd64 and arm64.
