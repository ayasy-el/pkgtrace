# CLI Contract

Proposed stable CLI interface for `pkgtrace`.

The CLI follows Unix utility conventions: table-first, composable, deterministic, customizable, read-only, and script-friendly.

All examples in this document are synthetic.

## 1. Design Principles

- Human-readable tabular output by default.
- Consistent columns across inventory and search commands.
- Machine-readable output for scripting and automation.
- Native fuzzy search without external dependencies.
- Optional interactive selection through `fzf`.
- No custom TUI, daemon, or persistent database.
- No package installation, modification, or removal.
- Unknown metadata must never be fabricated.
- Graceful degradation when detectors provide incomplete information.
- Stable command, flag, and output contracts after v1.0.

## 2. Command Surface

| Command | Meaning |
|---|---|
| `pkgtrace NAME_OR_PATH` | Shorthand for inspect |
| `pkgtrace inspect TARGET` | Exact identity, ownership, provenance, and evidence |
| `pkgtrace search QUERY` | Ranked fuzzy search across installed software |
| `pkgtrace list` | Installed software inventory |
| `pkgtrace sources` | Detector availability, package counts, and coverage |
| `pkgtrace deps TARGET` | Direct dependencies |
| `pkgtrace deps TARGET -r` | Reverse dependencies |
| `pkgtrace why TARGET` | Installation reason and dependency paths from explicit roots |
| `pkgtrace trace FROM TO` | Shortest known dependency path |
| `pkgtrace -i` | Interactive package selection followed by inspection |
| `pkgtrace version` | Build and version information |
| `pkgtrace help` | Command documentation |

Subcommand names are reserved. Use `pkgtrace inspect list` to inspect a package named `list`.

## 3. Default Output Design

Inventory and search commands share the same default column layout.

```text
UPDATED     NAME           SOURCE     REASON      SIZE
2025-04-01  firefox        extra      explicit    238.4 MB
2025-04-02  google-chrome   AUR        explicit    345.2 MB
2025-04-03  cursor         AppImage   manual      182.6 MB
2025-04-04  obsidian       Flathub    explicit    124.8 MB
2025-04-05  ruff           uv         explicit     24.3 MB
2025-04-06  glibc          core       dependency   48.2 MB
2025-04-07  lazydocker     Go         unknown      18.5 MB
```

Default column order:

```text
UPDATED,NAME,SOURCE,REASON,SIZE
```

Formatting rules:

- Dates use ISO 8601 calendar format: `YYYY-MM-DD`.
- Sizes use human-readable decimal units by default.
- Numeric columns are right-aligned.
- Text columns are left-aligned.
- Column headers are uppercase.
- Unknown values are displayed as `—`.
- No decorative borders, icons, or excessive formatting.
- No summary footer in inventory or search output by default.
- Color is optional and must not convey information unavailable in plain text.
- Names and identifiers must not be silently truncated.

## 4. Commands

### 4.1 Inspect

Inspect an installed package, executable, application, or filesystem path.

```bash
pkgtrace firefox
pkgtrace inspect firefox
pkgtrace inspect pacman:firefox
pkgtrace inspect /usr/bin/firefox
pkgtrace inspect ~/Applications/Cursor.AppImage
pkgtrace inspect "$(which ruff)"
```

Example:

```text
$ pkgtrace inspect firefox

Name          firefox
Version       137.0
Manager       pacman
Source        extra
Source Basis  current repository match
Reason        explicit
Installed     —
Updated       2025-04-01
Size          238.4 MB
Size Basis    installed package size
Scope         system
Executable    /usr/bin/firefox
Active        yes
```

Verbose inspection includes provenance evidence.

```bash
pkgtrace inspect firefox --verbose
```

```text
Evidence
  Package owner    pacman local database
  Repository       current sync database
  Install reason   explicit
  Updated date     local package metadata
  Executable       PATH resolution
```

Inspect returns all exact candidates.

If multiple installations exist, display each separately and mark the active PATH executable where applicable.

Never silently select an ambiguous package for dependency queries.

### 4.2 Search

Search locally installed software using native fuzzy matching.

```bash
pkgtrace search firefox
pkgtrace search firfox
pkgtrace search chrom
pkgtrace search nvim
pkgtrace search chrome --source aur
pkgtrace search docker --exact
```

Example:

```text
$ pkgtrace search fire

UPDATED     NAME                       SOURCE  REASON       SIZE
2025-04-01  firefox                    extra   explicit     238.4 MB
2025-04-02  firefox-developer-edition  extra   explicit     256.2 MB
2025-04-03  firewalld                  extra   explicit       4.8 MB
```

Searchable fields:

- Package name.
- Executable basename.
- Desktop application display name.
- Known aliases.

Ranking priority:

1. Exact match.
2. Prefix match.
3. Substring match.
4. Subsequence match.
5. Bounded edit-distance match.

Matching is case-insensitive by default.

Tie-breaking must be deterministic using name, manager, scope, and canonical package identity.

Search defaults to relevance ordering and a maximum of 50 results.

`--limit 0` disables the result limit.

`--exact` disables fuzzy matching.

Empty queries are rejected unless interactive mode is enabled.

Search is strictly local. No remote package registry or repository search is performed.

### 4.3 List

Display installed software inventory across supported detectors.

```bash
pkgtrace list
pkgtrace list --explicit
pkgtrace list --source aur
pkgtrace list --manager pacman
pkgtrace list --scope user
pkgtrace list --duplicates
pkgtrace list --unmanaged
pkgtrace list --orphans
```

The default inventory includes both explicitly installed packages and dependencies.

Unmanaged executable discovery is opt-in because filesystem scanning may be expensive and incomplete.

Duplicate detection identifies candidate installations of the same software across different managers, scopes, or paths. A matching name alone is not proof of identical software.

Orphan detection uses ecosystem-specific dependency semantics. Unsupported orphan status must remain unknown.

### 4.4 Sources

Display available installation detectors, inventory counts, and coverage.

```bash
pkgtrace sources
```

```text
DETECTOR   STATUS       PACKAGES  COVERAGE
pacman     available        1248  complete
flatpak    available           8  complete
appimage   available           4  partial
npm        available          12  partial
cargo      available           6  complete
uv         available           5  complete
go         available           3  partial
snap       unavailable         —  none
```

Detector status:

| Status | Meaning |
|---|---|
| `available` | Detector can execute |
| `unavailable` | Required command or metadata is unavailable |
| `failed` | Detector execution failed |
| `disabled` | Detector was excluded by configuration or filters |

Coverage is relative to the detector's documented discovery scope.

`complete` does not imply complete knowledge of every installation on the host.

Counts represent detected installation records, not globally unique applications.

### 4.5 Dependencies

Display direct dependencies of a package.

```bash
pkgtrace deps firefox
```

```text
NAME       SOURCE  RELATION  STATUS
gtk3       extra   required  installed
glibc      core    required  installed
nss        core    required  installed
alsa-lib   extra   required  installed
```

Recursive dependency tree:

```bash
pkgtrace deps firefox --tree
pkgtrace deps firefox --tree --depth 3
pkgtrace deps firefox --tree --show-source
```

```text
firefox [extra]
├── gtk3 [extra]
│   ├── glib2 [core]
│   └── cairo [extra]
├── glibc [core]
└── nss [core]
```

Reverse dependencies:

```bash
pkgtrace deps openssl -r
pkgtrace deps openssl --reverse --tree
```

```text
NAME     SOURCE  RELATION
curl     core    required
openssh  core    required
git      extra   required
python   core    required
```

Optional dependencies:

```bash
pkgtrace deps firefox --optional
```

Required dependencies are included by default.

`--optional` additionally includes known optional dependencies.

Missing dependencies, unresolved virtual providers, and unknown relationships must be represented explicitly.

Tree traversal must detect cycles and avoid infinite recursion.

Repeated nodes may be collapsed with a reference marker.

Default recursive depth: 5.

### 4.6 Why

Explain the current installation reason and known dependency paths from explicitly installed packages.

```bash
pkgtrace why cairo
```

```text
Name      cairo
Manager   pacman
Source    extra
Reason    dependency

Dependency paths
  firefox -> gtk3 -> cairo
  inkscape -> cairo
```

```bash
pkgtrace why cairo --depth 5
pkgtrace why cairo --limit 10
```

For explicitly installed packages:

```text
$ pkgtrace why firefox

Name      firefox
Manager   pacman
Reason    explicit

Marked as explicitly installed.
```

For orphan candidates:

```text
$ pkgtrace why libexample

Name      libexample
Reason    dependency
Status    orphan candidate

No known installed package requires this dependency.
```

Current dependency paths must not be presented as proof of the original historical installation event.

If dependency coverage is incomplete, report that the reason or orphan status cannot be established conclusively.

### 4.7 Trace

Find a dependency path between two installed packages.

```bash
pkgtrace trace firefox cairo
```

```text
firefox -> gtk3 -> cairo
```

Additional options:

```bash
pkgtrace trace firefox cairo --all-paths
pkgtrace trace firefox cairo --depth 10
pkgtrace trace firefox cairo --limit 20
pkgtrace trace firefox cairo --show-source
```

```text
firefox [extra] -> gtk3 [extra] -> cairo [extra]
```

Default behavior returns one deterministic shortest path.

`--all-paths` returns bounded simple paths without cycles.

Default trace depth: 10.

Default all-paths limit: 20.

Path enumeration must be bounded to prevent combinatorial explosion.

If a traversal limit is reached, report truncation explicitly.

Distinguish between:

- Path found.
- No path found within complete relevant coverage.
- No path found within traversal bounds.
- Path existence unknown due to incomplete coverage.

## 5. Customizable Columns

Following conventions established by utilities such as `lsblk` and `ps`, table columns are configurable using `-o/--output`.

```bash
pkgtrace list -o name,source,size
```

```text
NAME           SOURCE     SIZE
firefox        extra      238.4 MB
google-chrome  AUR        345.2 MB
cursor         AppImage   182.6 MB
```

```bash
pkgtrace list -o name
pkgtrace list -o name,version,manager,source
pkgtrace search chrome -o name,source,path
pkgtrace list -o all
pkgtrace list --list-columns
```

### 5.1 Available Inventory Columns

| Column | Description |
|---|---|
| `NAME` | Canonical package name |
| `VERSION` | Installed version |
| `MANAGER` | Owning package manager |
| `SOURCE` | Human-readable installation source |
| `ORIGIN` | Known upstream registry or repository |
| `REASON` | Installation reason |
| `SIZE` | Reported installation or artifact size |
| `SIZE_BASIS` | Meaning of the reported size |
| `INSTALLED` | Original installation date, if known |
| `UPDATED` | Latest known installation or update date |
| `PATH` | Primary executable or artifact path |
| `DESCRIPTION` | Package description |
| `SCOPE` | Installation scope |
| `ACTIVE` | Whether the executable takes precedence in PATH |
| `DEPENDENCIES` | Number of known direct dependencies |
| `REQUIRED_BY` | Number of known reverse dependencies |
| `CONFIDENCE` | Provenance confidence |
| `ID` | Canonical installation identity |

### 5.2 Column Rules

- Column identifiers are case-insensitive.
- Requested column order is preserved.
- Unknown column names produce a usage error.
- Duplicate columns are rejected.
- `-o all` expands to the documented column registry.
- `--list-columns` displays supported columns without running discovery.
- Expensive metadata should be collected only when required.
- Unsupported metadata is represented as unknown.
- Each table-producing command has its own supported column registry.
- Column selection is not applicable to inspect key-value output or dependency trees.
- JSON output always uses the canonical schema; `-o` is rejected with `--json`.

## 6. Sorting

```bash
pkgtrace list --sort name
pkgtrace list --sort updated --descending
pkgtrace list --sort size --descending
pkgtrace list --sort source,name
pkgtrace list --sort size --descending --limit 10
```

Supported inventory sort fields:

```text
name
version
source
manager
reason
size
installed
updated
scope
dependencies
required_by
```

Search additionally supports `relevance`.

Sorting rules:

- Inventory defaults to name ascending.
- Search defaults to relevance descending.
- Multiple sort fields are evaluated from left to right.
- `--descending` reverses the specified sort fields.
- Unknown values are always placed last.
- Sizes are sorted numerically, not lexicographically.
- Dates are sorted chronologically.
- Version ordering uses ecosystem-specific comparison where available; otherwise deterministic lexical ordering.
- Canonical identity is the final tie-breaker.
- Sorting occurs before result limiting.
- Sorting by a field does not require that field to be displayed.

`--reverse` is reserved for dependency traversal, not inventory sorting.

## 7. Filtering

```bash
pkgtrace list --source aur
pkgtrace list --source extra --source core
pkgtrace list --manager pacman --explicit
pkgtrace list --scope user
pkgtrace list --since 7d
pkgtrace list --since 2025-04-01
pkgtrace list --min-size 100MB
pkgtrace list --max-size 1GB
pkgtrace list --orphans
pkgtrace list --duplicates
pkgtrace list --unmanaged
```

Repeated filters use OR semantics within the same field and AND semantics across different fields.

For example:

```bash
pkgtrace list \
  --source core \
  --source extra \
  --explicit \
  --min-size 100MB
```

Equivalent logical expression:

```text
(source = core OR source = extra)
AND reason = explicit
AND size >= 100000000 bytes
```

Rules:

- Unknown install reasons are excluded by `--explicit`.
- Unknown dates are excluded by date filters.
- Unknown sizes are excluded by size filters.
- `--since` operates on the `UPDATED` field.
- Relative dates are evaluated against the current local time.
- Absolute dates are interpreted in the local timezone.
- Size filters accept decimal and binary units.
- `MB` and `MiB` have distinct meanings.
- Invalid ranges or malformed values produce usage errors.
- Filters are applied before sorting and limiting.

## 8. Interactive Mode

Interactive selection uses an optional external `fzf` installation.

```bash
pkgtrace -i
pkgtrace search chrome -i
pkgtrace list -i
pkgtrace list --source aur -i
```

Example:

```text
UPDATED     NAME           SOURCE  REASON      SIZE
2025-04-01  firefox        extra   explicit    238.4 MB
2025-04-02  google-chrome   AUR     explicit    345.2 MB

> chrom
```

Interactive behavior:

- Requires `fzf` and an interactive terminal.
- Uses the same inventory and filtering pipeline.
- Selecting an item opens its detailed inspection.
- Selection uses canonical identity rather than parsing the displayed package name.
- Cancellation exits successfully without inspection.
- Missing `fzf` produces a clear operational error.
- No custom interactive UI is implemented.
- Native non-interactive fuzzy search remains available without `fzf`.

Unix pipelines remain supported:

```bash
pkgtrace list --plain | fzf
pkgtrace list -o name --no-header | fzf
```

## 9. Output Formats

### 9.1 Human-readable Table

Default for inventory, search, sources, and direct dependency listings.

```bash
pkgtrace list
```

### 9.2 Plain TSV

```bash
pkgtrace list --plain
```

Tab-separated values with a header by default.

Embedded tabs, newlines, and backslashes are escaped.

ANSI formatting is disabled.

### 9.3 CSV

```bash
pkgtrace list --csv
```

CSV output follows standard CSV quoting rules.

Headers are included by default.

### 9.4 JSON

```bash
pkgtrace list --json
pkgtrace inspect firefox --json
pkgtrace deps firefox --tree --json
```

Versioned output envelope:

```json
{
  "schema_version": "1.0",
  "results": [],
  "warnings": [],
  "coverage": {},
  "partial": false
}
```

JSON requirements:

- Stable field names and data types.
- Unknown metadata represented as `null`.
- Sizes represented as integer bytes.
- Timestamps represented using RFC 3339.
- Date-only values must preserve their original precision.
- No fabricated timestamp precision.
- No ANSI escape sequences.
- No human-readable size strings as canonical numeric values.
- Graph results contain nodes and edges rather than duplicated tree structures.
- Coverage and partial-result status are machine-readable.
- Schema versioning is independent of application versioning.

### 9.5 Headerless Output

```bash
pkgtrace list -o name --no-header
pkgtrace list --plain --no-header
pkgtrace list --csv --no-header
```

Useful for shell pipelines and automation.

### 9.6 Raw Sizes

```bash
pkgtrace list --bytes
```

```text
NAME       SIZE
firefox    238400000
```

Human-readable decimal units remain the default.

`--bytes` affects textual output only. JSON always reports raw bytes.

## 10. Metadata Semantics

Metadata availability differs between package ecosystems.

### 10.1 Source and Manager

`MANAGER` identifies the owning package manager.

`SOURCE` provides a concise human-readable provenance label.

`ORIGIN` identifies the upstream repository or registry when known.

Examples:

| Manager | Source | Origin |
|---|---|---|
| pacman | extra | Arch Linux repository |
| pacman | AUR | AUR, when supported by evidence |
| pacman | foreign | unknown |
| flatpak | Flathub | flathub |
| uv | uv | PyPI, if known |
| cargo | cargo | crates.io, if known |
| go | Go | module path |
| none | AppImage | unknown |
| none | manual | unknown |

Pacman foreign packages must not automatically be classified as AUR packages.

Paru and Yay are installation frontends, not distinct package ownership databases.

The original installation frontend is reported only when supported by reliable evidence.

Current repository membership does not necessarily establish historical installation origin.

### 10.2 Installation Reason

Canonical values:

```text
explicit
dependency
manual
unknown
```

`explicit` and `dependency` are used when supported by package metadata or equivalent reliable evidence.

`manual` describes installations known to exist outside package manager ownership.

Unknown ownership alone is not sufficient to establish manual installation.

### 10.3 Installation Dates

`INSTALLED` represents the earliest reliably known installation event.

`UPDATED` represents the latest reliably known installation or update event.

Pacman local installation timestamps may be used for `UPDATED`.

Original installation dates may require historical logs.

Filesystem modification times must not silently substitute for installation dates.

Unknown dates are displayed as `—`.

### 10.4 Size

Supported size bases:

```text
installed
artifact
directory
estimated
unknown
```

Examples:

- Pacman: reported installed package size.
- AppImage: artifact file size.
- Manual binary: executable file size.
- Language package: reported or measured installation size.
- Flatpak: reported installation size where available.

Sizes with different bases are not necessarily directly comparable.

Reported size does not imply reclaimable disk space.

Shared files, runtimes, hard links, and deduplicated storage may affect actual disk usage.

Recursive directory measurement must be bounded and must not follow arbitrary symlink trees.

### 10.5 Provenance Confidence

Canonical confidence levels:

```text
verified
inferred
unknown
```

Every inferred provenance claim should retain its evidence.

A missing value is preferable to an unsupported claim.

## 11. Flag Reference

### 11.1 Global Flags

| Flag | Description |
|---|---|
| `--json` | Versioned JSON output |
| `--plain` | Plain textual output; TSV for tables |
| `--no-color` | Disable ANSI colors |
| `--timeout DURATION` | Bound command execution time |
| `--verbose` | Include additional diagnostic information |
| `--strict` | Fail when relevant results are incomplete |
| `-h, --help` | Display help |
| `--version` | Display application version |

### 11.2 Inventory and Search Flags

| Flag | Description |
|---|---|
| `-o, --output COLUMNS` | Select output columns |
| `--list-columns` | Display available columns |
| `-s, --source SOURCE` | Filter installation source |
| `-m, --manager MANAGER` | Filter package manager |
| `-e, --explicit` | Only explicitly installed packages |
| `--scope SCOPE` | Filter installation scope |
| `--sort FIELDS` | Sort results |
| `--descending` | Descending sort order |
| `--limit N` | Maximum result count; zero means unlimited |
| `--since DATE_OR_DURATION` | Filter by update date |
| `--min-size SIZE` | Minimum reported size |
| `--max-size SIZE` | Maximum reported size |
| `--no-header` | Suppress table header |
| `--bytes` | Display raw size values |
| `--csv` | CSV output |
| `-i, --interactive` | Interactive selection through fzf |

### 11.3 List-specific Flags

| Flag | Description |
|---|---|
| `--duplicates` | Show duplicate installation candidates |
| `--unmanaged` | Discover executables without known package ownership |
| `--orphans` | Show orphan candidates |

### 11.4 Search-specific Flags

| Flag | Description |
|---|---|
| `--exact` | Disable fuzzy matching |

### 11.5 Dependency Flags

| Flag | Description |
|---|---|
| `-r, --reverse` | Reverse dependency traversal |
| `--tree` | Recursive tree output |
| `--depth N` | Maximum traversal depth |
| `--optional` | Include optional dependencies |
| `--show-source` | Include provenance labels |
| `-o, --output COLUMNS` | Select direct dependency table columns |

### 11.6 Why and Trace Flags

| Flag | Description |
|---|---|
| `--depth N` | Maximum traversal depth |
| `--limit N` | Maximum number of returned paths |
| `--all-paths` | Enumerate bounded simple paths; trace only |
| `--show-source` | Include provenance labels |
| `--optional` | Include optional dependency relationships |

Graph commands and inspect also accept `--scope` for target disambiguation.

### 11.7 Flag Compatibility

Reject incompatible combinations, including:

- JSON with interactive mode.
- JSON with plain or CSV output.
- Plain with CSV output.
- JSON with custom columns.
- JSON with header suppression or byte-formatting flags.
- CSV with tree output.
- Custom columns with tree output.
- Interactive mode with machine-readable output.
- Dependency depth without recursive traversal where depth has no effect.
- Flags that do not apply to the selected command.

`--duplicates`, `--unmanaged`, and `--orphans` are mutually exclusive inventory views.

Unsupported flags must never be silently ignored.

## 12. Package Identity and Resolution

Supported target forms:

```text
firefox
pacman:firefox
/usr/bin/firefox
/home/user/Applications/Cursor.AppImage
```

Resolution rules:

1. Recognize explicit filesystem paths.
2. Recognize qualified package identities.
3. Resolve exact package names.
4. Resolve executable names through PATH.
5. Resolve exact known application names and aliases.

Inspect returns all exact candidates.

Graph commands require unambiguous canonical identities.

Use qualified IDs or `--scope` to disambiguate installations.

```bash
pkgtrace inspect pacman:firefox
pkgtrace inspect flatpak:org.mozilla.firefox --scope user
```

Canonical internal identity must distinguish manager, package identifier, installation scope, and installation instance where necessary.

If ambiguity remains after scope filtering, require a more specific identity or path.

Additional rules:

- Paths containing spaces are supported.
- Symlinks are resolved while preserving the original path.
- Symlink ownership and target ownership are recorded separately when different.
- PATH precedence is reported independently from package ownership.
- No internal shell expansion or shell command evaluation.
- No fuzzy target resolution for dependency graph operations.

## 13. Execution Pipeline

Inventory and search commands follow a shared processing pipeline.

```text
Parse arguments
       |
Validate flags
       |
Select relevant detectors
       |
Discover installed software
       |
Normalize metadata
       |
Resolve canonical identities
       |
Apply inventory view
       |
Apply filters
       |
Rank search matches
       |
Sort results
       |
Apply result limit
       |
Enrich requested metadata
       |
Render output
```

Metadata required for filtering, ranking, or sorting must be collected before those operations.

Output-only enrichment should be deferred until after result limiting where possible.

Independent detectors may execute concurrently.

Concurrency must not affect deterministic result ordering.

Detector failures must not automatically invalidate successful results from other detectors.

## 14. Output and Diagnostic Contract

- Primary results are written to stdout.
- Diagnostics and warnings are written to stderr.
- JSON warnings are additionally represented in the output envelope.
- Never mix diagnostic logs into stdout.
- No ANSI formatting when stdout is not a terminal.
- Respect the `NO_COLOR` environment variable.
- Empty inventory and search results are valid.
- Empty tables may contain headers only.
- Partial results must be identified explicitly.
- Output ordering must remain deterministic.
- Do not silently discard ambiguous identities.
- Broken pipes must terminate cleanly.
- Commands must support cancellation and bounded execution.

## 15. Exit Codes

| Code | Meaning |
|---|---|
| `0` | Success, including empty inventory or search |
| `1` | Operational error |
| `2` | Invalid command usage or incompatible flags |
| `3` | Exact target not found or confirmed dependency path absence |
| `4` | Ambiguous graph target |
| `5` | Incomplete results in strict mode |
| `130` | Interrupted execution |

Partial results are permitted in non-strict mode when meaningful results can still be returned.

A missing target or dependency path must not be reported as confirmed absent when relevant detector coverage is incomplete.

If trace cannot establish a path due to incomplete coverage or traversal bounds, report an unknown or truncated result.

In strict mode, incomplete relevant results return exit code `5`.

## 16. Performance Expectations

- No persistent database required.
- No background indexing process.
- No network access during normal inspection.
- Avoid full filesystem scans by default.
- Discover only relevant detectors when filters permit.
- Collect expensive metadata lazily.
- Use bounded concurrency and command timeouts.
- Build dependency graphs in memory on demand.
- Bound recursive traversal and path enumeration.
- Support large inventories without excessive memory allocation.

Performance targets must be established through reproducible benchmarks on representative Linux systems rather than assumed.

## 17. Compatibility Policy

Before v1.0:

- CLI changes are permitted with documented migration notes.
- Experimental detectors and metadata fields may evolve.
- Breaking changes must be recorded in the changelog.

Starting with v1.0:

- Existing stable commands and flags must remain compatible.
- Existing JSON fields must retain their documented semantics and types.
- Default table column changes are considered user-visible compatibility changes.
- New columns may be introduced without changing the default column set.
- Deprecated flags must follow a documented migration period.
- Breaking schema changes require a new schema major version.

Human-readable tables are intended for humans.

Scripts should use JSON, CSV, or explicitly selected plain output columns.

## 18. Non-goals

The CLI must not become:

- A universal package manager.
- A package installer or updater.
- A dependency resolver.
- A package removal utility.
- A vulnerability scanner.
- A software supply-chain verification platform.
- A full filesystem indexing service.
- A custom terminal user interface.
- A persistent software inventory database.

`pkgtrace` remains a lightweight, read-only utility for discovering installed software, identifying installation provenance, and tracing dependency relationships.
