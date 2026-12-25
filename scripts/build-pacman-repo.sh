#!/bin/sh
set -eu

out=${1:?pass a staging directory for the Pacman repository}
: "${PKGTRACE_GPG_HOME:?set PKGTRACE_GPG_HOME to the dedicated signing keyring}"
: "${PKGTRACE_PACMAN_KEY:?set PKGTRACE_PACMAN_KEY to the signing key fingerprint}"
export GNUPGHOME="$PKGTRACE_GPG_HOME"
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
mkdir -p -- "$out"
out=$(CDPATH='' cd -- "$out" && pwd)
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'exit 129' HUP

gpg --batch --armor --export "$PKGTRACE_PACMAN_KEY" > "$stage/pkgtrace.asc"
test -s "$stage/pkgtrace.asc"

for arch in x86_64 aarch64; do
    dir="$stage/$arch"
    mkdir "$dir"
    cp "$root/packaging/aur/pkgtrace-bin/PKGBUILD" "$dir/"
    {
        printf '%s\n' '. /etc/makepkg.conf'
        printf "CARCH='%s'\n" "$arch"
        printf "%s\n" "PKGDEST='$dir'" "SRCDEST='$stage'" "BUILDDIR='$dir'"
        printf '%s\n' "PACKAGER='pkgtrace maintainers <pkgtrace@users.noreply.github.com>'"
    } > "$dir/makepkg.conf"

    (
        cd "$dir"
        makepkg --config "$dir/makepkg.conf" --nodeps --clean --noconfirm
        package=$(makepkg --config "$dir/makepkg.conf" --packagelist)
        test -f "$package"
        gpg --batch --local-user "$PKGTRACE_PACMAN_KEY" --detach-sign "$package"
        repo-add --sign --key "$PKGTRACE_PACMAN_KEY" --include-sigs pkgtrace.db.tar.gz "$package"
        gpg --batch --verify "$package.sig" "$package"
        gpg --batch --verify pkgtrace.db.tar.gz.sig pkgtrace.db.tar.gz
        mkdir -p -- "$out/$arch"
        # Publish regular files so a static host can serve Pacman's conventional URLs.
        cp -L "$package" "$package.sig" pkgtrace.db pkgtrace.db.sig pkgtrace.files pkgtrace.files.sig "$out/$arch/"
    )
done

cp "$stage/pkgtrace.asc" "$out/pkgtrace.asc"
