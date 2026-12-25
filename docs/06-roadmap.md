# Implementation roadmap
Estimates intentionally omitted until a baseline prototype exists. Each milestone requires tests and documentation before merge.

| ID | Work | Depends on | Acceptance |
|---|---|---|---|
| P0 | Bootstrap Go module, CLI skeleton, CI, fixtures | none | build/test/lint clean; help and version work |
| P1 | Canonical model, runner, registry, output | P0 | fake adapters; deterministic JSON/TSV; cancellation |
| P2 | Pacman inventory and ownership | P1 | native vs foreign; paths, scopes, unknown evidence tested |
| P3 | Inspect/list/search/sources | P2 | exact and typo search, filters, ambiguity, partial coverage |
| P4 | Pacman graph and deps/why/trace/orphans | P2,P3 | graph acceptance cases; native orphan parity |
| P5 | Flatpak, AppImage, manual detectors | P3 | safe bounded scans, user/system scopes, no execution |
| P6 | Release v0.1 | P4,P5 | Arch integration, docs, release artifacts, checksums |
| P7 | uv/pipx/npm/cargo/go adapters | P6 | fixture + integration per adapter, honest coverage |
| P8 | fzf, duplicates, PATH precedence | P6 | selection/cancel, shadowed binaries, no mandatory fzf |
| P9 | additional managers and dependency types | P7 | capability matrix and graph semantics maintained |
| P10 | v1.0 stabilization | P8,P9 | stable contract, compatibility policy, release checklist |

## First vertical slice
Implement `pkgtrace inspect /usr/bin/bash` on Arch using native ownership, then inventory and fuzzy search, then graph. Do not build all adapters before proving end-to-end output.

## Pull request boundaries
One adapter or feature per PR; include fixtures, unit tests, documentation, and error behavior. No speculative framework or database. Agent-friendly tasks: read CLI contract and model first; do not change public schema without ADR; run checks and report gaps.

## Definition of done
Acceptance cases pass, read-only behavior verified, unsupported cases documented, help/man page updated, JSON schema compatibility checked, no secrets or machine-specific paths in fixtures, reviewer can reproduce tests.
