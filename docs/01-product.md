# Product brief
## Problem
Linux software may come from distribution repositories, AUR, portable files, language toolchains or manual installation. `which` locates a command but does not explain ownership; package-manager queries are fragmented. Users need one consistent interface for installed software, not another installer.

## Users and jobs
Arch desktop users, developers, self-hosters and system administrators: identify an executable before removing/upgrading it; find a package despite misspelling; identify shadowed commands; inspect dependency paths and possible orphan packages.

## Principles
- Local evidence first; no network by default. Never claim provenance beyond evidence.
- Fast exact lookup; bounded inventory scans; predictable output suitable for pipes.
- Explicit distinction between manager, repository, installation mechanism and installer frontend.
- Native fuzzy search; optional external fzf; no custom TUI.
- Partial results are useful, but missing coverage must be visible.

## Non-goals
Package installation, updates, removal, vulnerability scanning, historical audit guarantees, full filesystem crawling, runtime tracing, dependency resolution, GUI, plugin loading at runtime.

## Success criteria
An Arch user can inspect an owned binary, discover installed packages across supported ecosystems, distinguish unknown foreign packages from confirmed AUR evidence, and trace installed dependency relationships without privileged access or network calls.
