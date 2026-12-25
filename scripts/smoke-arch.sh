#!/bin/sh
set -eu

bin=${1:?pass the path to the pkgtrace executable}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

"$bin" --version
"$bin" inspect /usr/bin/bash --json > "$tmp/bash.json"
grep -Fq '"id":"pacman:system:bash"' "$tmp/bash.json"
grep -Fq '"path":"/usr/bin/bash"' "$tmp/bash.json"
"$bin" inspect /bin/sh --verbose > "$tmp/sh"
grep -Fq 'owned symlink: /bin/sh' "$tmp/sh"

"$bin" search bsah --manager pacman --plain -o name --no-header > "$tmp/search"
grep -Fxq bash "$tmp/search"
"$bin" deps pacman:bash --json > "$tmp/deps.json"
grep -Fq '"to":"pacman:system:glibc"' "$tmp/deps.json"
"$bin" trace pacman:bash pacman:glibc > "$tmp/trace"
grep -Fxq 'bash -> glibc' "$tmp/trace"

rc=0
pacman -Qdtq > "$tmp/native" || rc=$?
test "$rc" -le 1
"$bin" list --orphans --plain --no-header -o name > "$tmp/orphans"
LC_ALL=C sort "$tmp/native" > "$tmp/native.sorted"
LC_ALL=C sort "$tmp/orphans" > "$tmp/orphans.sorted"
test "$(cat "$tmp/native.sorted")" = "$(cat "$tmp/orphans.sorted")"

printf '\177ELF\002\001\001\000AI\002' > "$tmp/Example App.AppImage"
chmod 700 "$tmp/Example App.AppImage"
"$bin" inspect "$tmp/Example App.AppImage" --json > "$tmp/appimage.json"
grep -Fq '"mechanism":"appimage"' "$tmp/appimage.json"
