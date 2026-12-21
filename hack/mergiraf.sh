#!/bin/sh
# Downloads Mergiraf, the syntax merge the integration queue tries where
# joining added lines is not enough (internal/platform/sintaxis.go), for an
# architecture (amd64, arm64) into a folder, checked against its sha256.
# The image's build uses it (Dockerfile), and the tests (hack/ci-test.sh).
#
# It is a program of its own, run as a command, under GPL-3.0-only (the
# image's git is GPL too): the notice beside it says where its source is.
set -eu
version=v0.20.0
fuente=https://codeberg.org/mergiraf/mergiraf
arch=$1 dir=$2
case "$arch" in
  amd64) triple=x86_64-unknown-linux-musl sha=fc77469be936b02ab9021b984a3aebc9250a21ae3d264f2ef2198eb8b31b2a7b ;;
  arm64) triple=aarch64-unknown-linux-musl sha=0f153dfa85a799c0d05ee7a21834d049b3595e367ed411a56f007bdb5de8c19d ;;
  *) echo "mergiraf: no binary for $arch"; exit 1 ;;
esac
mkdir -p "$dir"
tar=$dir/mergiraf.tar.gz
url=$fuente/releases/download/$version/mergiraf_$triple.tar.gz
if command -v curl >/dev/null 2>&1; then curl -fsSL --retry 3 -o "$tar" "$url"; else wget -qO "$tar" "$url"; fi
echo "$sha  $tar" | sha256sum -c - >/dev/null || { rm -f "$tar"; echo "mergiraf: what $url gave is not $version"; exit 1; }
tar -xzf "$tar" -C "$dir" mergiraf
rm -f "$tar"
chmod 755 "$dir/mergiraf"
cat >"$dir/mergiraf.NOTICE" <<N
Mergiraf $version, (c) its authors, GPL-3.0-only (https://www.gnu.org/licenses/gpl-3.0.txt).
Distributed unmodified, as published. Its source: $fuente/src/tag/$version
N
