#!/bin/sh
set -eu

version=${1:?pass a version such as 0.1.0}
out=${2:-dist}
if ! printf '%s\n' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9]+([.-][a-zA-Z0-9]+)*)?$'; then
    printf 'invalid version: %s\n' "$version" >&2
    exit 2
fi

cd "$(dirname "$0")/.."
mkdir -p "$out"
out=$(cd "$out" && pwd)
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT HUP INT TERM

for arch in amd64 arm64; do
    name="pkgtrace_${version}_linux_${arch}"
    dir="$stage/$name"
    mkdir "$dir"
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" GOAMD64=v1 GOARM64=v8.0 \
        go build -trimpath -buildvcs=false -ldflags="-s -w -X github.com/ayasy-el/pkgtrace/internal/pkgtrace.version=$version" \
        -o "$dir/pkgtrace" ./cmd/pkgtrace
    cp README.md CHANGELOG.md docs/pkgtrace.1 "$dir/"
    cp LICENSE NOTICE "$dir/"
    python3 scripts/sbom.py "$dir/pkgtrace" "$version" "$arch" > "$dir/SBOM.spdx.json"
    tar --sort=name --format=ustar --mtime=@0 --owner=0 --group=0 --numeric-owner \
        -C "$stage" -cf "$stage/$name.tar" "$name"
    gzip -n -c "$stage/$name.tar" > "$stage/$name.tar.gz"
done

(
    cd "$stage"
    sha256sum "pkgtrace_${version}_linux_amd64.tar.gz" "pkgtrace_${version}_linux_arm64.tar.gz" > SHA256SUMS
)
for file in "$stage"/*.tar.gz "$stage/SHA256SUMS"; do mv "$file" "$out/"; done
printf 'Release archives written to %s\n' "$out"
