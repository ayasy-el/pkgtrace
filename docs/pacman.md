# Install pkgtrace with Pacman

The pkgtrace binary repository serves signed packages and databases for
`x86_64` and `aarch64`. The package name is `pkgtrace-bin`.

## Add the signing key

Download the repository key and verify its full fingerprint before marking it
trusted in Pacman:

```sh
key=$(mktemp)
fingerprint=C63C1A70B7DD07501406E5EAFC341DECDD6A8F39
curl -fsSL https://ayasy-el.github.io/pkgtrace/pacman/pkgtrace.asc -o "$key" &&
  test "$(gpg --batch --with-colons --show-keys "$key" | awk -F: '$1 == "fpr" {print $10; exit}')" = "$fingerprint" &&
  sudo pacman-key --add "$key" &&
  sudo pacman-key --lsign-key "$fingerprint"
unlink "$key"
```

If any step fails, resolve the error before adding the repository.

## Add the repository and install

Append this section to `/etc/pacman.conf`. Keep `$arch` literal so Pacman
can select the correct architecture.

```ini
[pkgtrace]
SigLevel = Required
Server = https://ayasy-el.github.io/pkgtrace/pacman/$arch
```

Install it and synchronize your Arch system:

```sh
sudo pacman -Syu pkgtrace-bin
/usr/bin/pkgtrace --version
```

Future versions from the same repository are installed by `sudo pacman -Syu`.
If an older copy in `~/.local/bin` takes precedence on PATH, use
`command -v pkgtrace` to check which executable your shell is using.

## Publish an update

Update the version and both archive checksums in
[PKGBUILD](../packaging/aur/pkgtrace-bin/PKGBUILD), regenerate
`.SRCINFO` using `makepkg --printsrcinfo`, and publish the GitHub Release
assets first. Run the repository builder on an Arch machine with the
dedicated signing key available:

```sh
PKGTRACE_GPG_HOME="$HOME/.local/share/pkgtrace/repository-signing" \
PKGTRACE_PACMAN_KEY=C63C1A70B7DD07501406E5EAFC341DECDD6A8F39 \
  sh scripts/build-pacman-repo.sh /path/to/gh-pages-checkout/pacman
```

Commit the generated public repository files on `gh-pages` and push that
branch. GitHub Pages publishes the signed indexes and packages. Keep the
private signing key outside the repository.
