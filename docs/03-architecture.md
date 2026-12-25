# Architecture
Go single binary; Cobra proposed for parsing; standard library for process execution, ELF and Go build metadata; small audited fuzzy matching implementation or library. No cgo requirement for MVP. Compile-time adapters, not dynamic plugins.

```mermaid
flowchart TD
 CLI --> Service
 Service --> Inventory
 Service --> Graph
 Service --> Search
 Inventory --> Registry
 Graph --> Registry
 Registry --> Pacman
 Registry --> Flatpak
 Registry --> LanguageAdapters
 Registry --> PortableScanner
 Service --> Formatter
```

## Suggested repository layout
```
cmd/pkgtrace/main.go
internal/cli/
internal/model/
internal/service/
internal/detect/{pacman,flatpak,appimage,manual,uv,pipx,npm,cargo,golang}/
internal/graph/
internal/search/
internal/output/
internal/platform/
internal/testutil/
testdata/fixtures/
docs/
.github/workflows/
```

## Contracts
```go
// Illustrative interfaces; not compiled code.
type Detector interface {
    ID() string
    Probe(ctx context.Context) Capability
    Inventory(ctx context.Context) (InventoryResult, error)
    Inspect(ctx context.Context, target Target) (InspectResult, error)
}
type DependencyProvider interface {
    Edges(ctx context.Context, inventory Inventory) (GraphResult, error)
}
```
Capability distinguishes unavailable, supported, partial, permission denied. Inventory results carry warnings and scope coverage. Adapters use injected command runner and filesystem interface for tests. Runner uses argument arrays, context cancellation, controlled locale, bounded output, no shell. Avoid running executable under inspection.

## Canonical model
Package: stable ID (manager + scope + native ID), name, version (opaque), architecture, scope, kind, executable paths, aliases, install reason (explicit/dependency/unknown), provenance evidence, capabilities. Source fields: manager, mechanism, repository, installer frontend (nullable), confidence (verified/inferred/unknown), evidence type and detail. Current repo match is distinct from historical install origin. Do not conflate package and executable identity.

Edge: from ID, to ID or unresolved requirement, kind (required/optional/runtime/build/embedded), evidence, confidence, constraint, resolution status. Build/embedded edges are not installed runtime dependencies. Graph may contain cycles. Preserve virtual provider ambiguity.

## Execution
Exact inspect probes relevant ownership adapters first; inventory fallback only when needed. List/search gather adapters concurrently with bounded workers (default 4), per-adapter timeout and overall cancellation. Build graph lazily for graph commands. No persistent cache; per-run memoization. Deterministic merging by canonical ID; never merge unrelated packages by name alone. Avoid scanning arbitrary home directories; configurable explicit roots, bounded depth and symlink handling. Report partial results when adapter fails.
