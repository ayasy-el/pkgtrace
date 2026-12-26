#!/bin/sh
set -eu

version=${1:-0.3.2}
case "$version" in v*) version=${version#v} ;; esac
if ! printf '%s\n' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9]+([.-][a-zA-Z0-9]+)*)?$'; then
    printf 'Invalid pkgtrace version: %s\n' "$version" >&2
    exit 2
fi
case "$(uname -s):$(uname -m)" in
    Linux:x86_64) arch=amd64 ;;
    Linux:aarch64|Linux:arm64) arch=arm64 ;;
    *) printf 'pkgtrace supports Linux amd64 and arm64.\n' >&2; exit 1 ;;
esac

destination=${PKGTRACE_INSTALL_DIR:-"$HOME/.local/bin"}
mkdir -p -- "$destination"
stage=$(mktemp -d "$destination/.pkgtrace-install.XXXXXX")
name="pkgtrace_${version}_linux_${arch}"
archive="$name.tar.gz"
cleanup() {
    for file in "$stage/$archive" "$stage/SHA256SUMS" "$stage/selected.sha256" "$stage/pkgtrace"; do
        if [ -f "$file" ]; then unlink "$file"; fi
    done
    rmdir "$stage"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'exit 129' HUP

base="https://github.com/ayasy-el/pkgtrace/releases/download/v$version"
curl --proto '=https' --proto-redir '=https' -fsSL --retry 2 --max-time 120 "$base/SHA256SUMS" -o "$stage/SHA256SUMS"
curl --proto '=https' --proto-redir '=https' -fsSL --retry 2 --max-time 120 "$base/$archive" -o "$stage/$archive"
awk -v archive="$archive" '$2 == archive { print; found++ } END { if (found != 1) exit 1 }' \
    "$stage/SHA256SUMS" > "$stage/selected.sha256"
(cd "$stage" && sha256sum -c selected.sha256)
tar -xOf "$stage/$archive" "$name/pkgtrace" > "$stage/pkgtrace"
chmod 0755 "$stage/pkgtrace"
"$stage/pkgtrace" --version
mv -T -- "$stage/pkgtrace" "$destination/pkgtrace"
printf 'Installed pkgtrace to %s\n' "$destination/pkgtrace"
if ! command -v pkgtrace >/dev/null 2>&1; then
    printf 'Add %s to PATH to run pkgtrace by name.\n' "$destination"
fi
