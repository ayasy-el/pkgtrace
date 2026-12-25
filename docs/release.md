# Release checklist

1. Update the changelog and confirm the CLI help, man page, and adapter coverage match the shipped version.
2. Run formatting, vet, unit, race, fuzz, Staticcheck, and govulncheck checks. The versions used in CI are recorded in [.github/workflows/ci.yml](../.github/workflows/ci.yml).
3. Build and run `scripts/smoke-arch.sh` with a disposable Arch base image. Also run it on an Arch desktop with representative package sources. Check Flatpak installations and fzf behavior on the desktop separately.
4. Run `sh scripts/release.sh 0.1.0 dist` from a clean checkout. This builds static Linux amd64 and arm64 executables, includes LICENSE, NOTICE, and an SPDX SBOM in each archive, and writes SHA-256 checksums. It requires Go, Python 3, GNU tar, gzip, and sha256sum.
5. Repeat with the same Go toolchain into a second directory and use `diff -r` to verify identical archives. Run `sha256sum -c SHA256SUMS` inside the artifact directory, then smoke test the extracted binaries. The arm64 CLI can also be smoke tested with `qemu-aarch64`.
6. The release workflow uploads archives for review when manually dispatched or when a version tag is pushed. Publish reviewed archives, checksums, and changelog through the maintainer's release process. Enable private security reporting and attach provenance or signatures if the publishing repository is configured for them.

The performance targets in [Quality, security and releases](07-quality.md) are aspirational. Timings depend on filesystem caches, package databases, and PATH contents. Report the machine and command with each measurement. A container smoke test does not validate desktop discovery.

## v0.1 host measurements

On an Intel Core i7-11800H Linux amd64 host with Pacman 7.1.0 and 1,961 Pacman
records, ten repeated runs of each command, following one warm-up, measured
approximately 0.28 s p95 for `inspect /usr/bin/bash`, 0.75 s for
`list -m pacman`, and 0.71 s for `search bash -m pacman`. These are warm-cache,
single-machine samples. The 150 ms exact-lookup target remains open.

## v0.3 host verification

On the reference Arch desktop, `inspect /usr/bin/bash --json`
measured 211.7 ms median and 217.6 ms p95 after one warm-up and 12 timed runs.
The 150 ms warm lookup target remains an optimization item. A confirmed
owner of the requested path bypasses Python-tool discovery during exact
Pacman path inspection. Python executables were checked separately using
the host's installed uv and pipx tools.
