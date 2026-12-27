#!/bin/sh
# Downloads Mergiraf, the syntax merge the integration queue tries where
# joining added lines is not enough (internal/platform/sintaxis.go), for an
# architecture (amd64, arm64) into a folder, checked against its sha256.
# The image's build uses it (Dockerfile), and the tests (hack/ci-test.sh).
#
# With a Maven mirror (docs: environment/espejos) it looks there first, at
# mergiraf/mergiraf/<version>/<file>, where a person can leave the two
# files once; whatever is missing or does not match comes from its source.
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
archivo=mergiraf_$triple.tar.gz
# A build gets the mirror's address; a test or task, Maven's settings with it.
espejo=${RENDIMIENTO_MAVEN_MIRROR:-$(printf '%s' "${RENDIMIENTO_MAVEN_SETTINGS:-}" | sed -n 's:.*<url>\(.*\)</url>.*:\1:p')}

# baja <address> <curl's options>: the file, only if it is the one expected.
baja() {
  url=$1; shift
  if command -v curl >/dev/null 2>&1; then curl -fsSL "$@" -o "$tar" "$url" || return 1; else wget -T 10 -qO "$tar" "$url" || return 1; fi
  echo "$sha  $tar" | sha256sum -c - >/dev/null 2>&1 || { echo "mergiraf: what $url gave is not $version"; return 1; }
}

if [ -n "$espejo" ] && baja "${espejo%/}/mergiraf/mergiraf/$version/$archivo" --connect-timeout 10 2>/dev/null; then
  echo "mergiraf $version: from the mirror"
else
  [ -z "$espejo" ] || echo "mergiraf $version: not in the mirror; from $fuente"
  baja "$fuente/releases/download/$version/$archivo" --retry 3 || { rm -f "$tar"; exit 1; }
fi
tar -xzf "$tar" -C "$dir" mergiraf
rm -f "$tar"
chmod 755 "$dir/mergiraf"
cat >"$dir/mergiraf.NOTICE" <<N
Mergiraf $version, (c) its authors, GPL-3.0-only (https://www.gnu.org/licenses/gpl-3.0.txt).
Distributed unmodified, as published. Its source: $fuente/src/tag/$version
N
