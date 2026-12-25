# Architecture decisions and open questions
| Decision | Rationale | Status |
|---|---|---|
| Go single binary | easy distribution, standard ELF/buildinfo | proposed |
| Arch first | immediate use case; avoid broad untested support | proposed |
| Read-only stateless | small utility, low operational burden | agreed scope |
| Compile-time adapters | extensibility without plugin runtime complexity | proposed |
| Native fuzzy + optional fzf | no TUI or mandatory dependency | agreed direction |
| Local evidence only | privacy, offline operation, honest provenance | proposed |
| Separate graph edge kinds | avoid conflating build and runtime dependency | proposed |

## Open questions
- Final project name and namespace availability.
- Whether v0.1 should include uv/pipx before release; roadmap currently defers them.
- Default scan roots and configuration format; prefer repeatable `--root` flags initially, no config file required.
- Whether native local DB parser or CLI-only Pacman adapter best meets performance and maintenance needs; prototype both where necessary.
- Exact supported Arch/Pacman versions and reference benchmark machine.
- Optional future online AUR corroboration must be opt-in and still cannot prove historical installation source.

## Risks
Incomplete provenance, stale sync DB, changing CLI output, environment-specific package scopes, graph ambiguity, excessive scan cost, name collisions. Mitigate with capability reporting, fixtures, bounded work, explicit evidence and conservative unknown labels.
