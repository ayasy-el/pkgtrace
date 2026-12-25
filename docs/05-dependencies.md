# Dependency semantics
Model a directed graph of installed package instances and unresolved requirements. Forward edges point from dependent to dependency. Reverse index is derived. Default graph includes required installed package dependencies only; optional edges opt-in. Flatpak runtime edges supported later. ELF, Go build modules and language dependencies are distinct edge kinds, never silently mixed.

## Algorithms
- deps: adjacency lookup; tree via DFS with path-local cycle guard and repeated-node marker; depth default 3 for tree, hard cap configurable.
- reverse: reverse adjacency; direct by default.
- trace: BFS shortest path, deterministic tie break; all paths uses bounded simple-path DFS, default cap 100 and depth 10; indicate truncation.
- why: report native install reason, then reverse traversal to explicit roots; current paths are not historical proof. Unknown reason remains unknown.
- orphans: use native manager semantics (Pacman `-Qdt` for default candidate set); do not equate zero reverse edges with safe removal; optional dependencies and external users may exist.
- duplicates: distinguish exact same executable basename across scopes from possible same app name; label heuristic matches; PATH precedence only for executable resolution, not desktop launches.

## Provider resolution
Parse version constraints; use native version semantics (not generic semver). Exact installed package or valid provides may satisfy requirements. If multiple candidates remain, preserve alternatives; do not invent a unique dependency. Missing provider remains unresolved. Version comparison can use `vercmp` for Arch or verified equivalent. Never resolve by installing anything.

## Cross-ecosystem tracing (later)
ELF DT_NEEDED and interpreter are static requirements, not guaranteed actual loaded paths. Inspect with Go debug/elf, never ldd on untrusted binaries. Account for RPATH/RUNPATH, loader cache and architecture; uncertain resolution stays unresolved. Map resolved library files to package ownership. Dynamic loading, scripts and external commands are out of scope initially. Go module metadata represents build composition, not separately installed dependencies. Python/NPM graph limited to explicitly selected environments.

## Acceptance cases
Cycles terminate; diamond graph preserves both paths; virtual providers remain ambiguous; optional edges excluded by default; missing dependency appears unresolved; reverse edges consistent; no-path result distinguishes incomplete coverage; large graphs obey limits and cancellation.
