#!/usr/bin/env bash
# Tests hack/modulos-go.sh without the network: a fake module cache with one
# module cut halfway (its .zip without its .ziphash) and one whole, and a
# GOPROXY pointing at a port where nothing listens.
set -euo pipefail
cd "$(dirname "$0")/.."
dir=$(mktemp -d)
trap 'chmod -R u+w "$dir" 2>/dev/null || true; rm -rf "$dir"' EXIT
export GOMODCACHE="$dir/mod"
. hack/modulos-go.sh

fail() { echo "FAIL: $*"; exit 1; }

# Cut halfway: Go escapes capitals in both paths (!e for E) the same way.
cortado="$GOMODCACHE/cache/download/github.com/!burnt!sushi/toml/@v"
mkdir -p "$cortado" "$GOMODCACHE/github.com/!burnt!sushi/toml@v1.5.0"
touch "$cortado/v1.5.0.info" "$cortado/v1.5.0.mod" "$cortado/v1.5.0.zip" "$cortado/v1.5.0.lock"
touch "$GOMODCACHE/github.com/!burnt!sushi/toml@v1.5.0/main.go"
chmod -R a-w "$GOMODCACHE/github.com"
# Whole.
entero="$GOMODCACHE/cache/download/example.com/entero/@v"
mkdir -p "$entero" "$GOMODCACHE/example.com/entero@v1.0.0"
touch "$entero/v1.0.0.zip" "$entero/v1.0.0.ziphash" "$GOMODCACHE/example.com/entero@v1.0.0/a.go"

out=$(curar_modulos)
echo "$out" | grep -q 'toml@v1.5.0 was cut halfway' || fail "the cut module was not named: $out"
echo "$out" | grep -q 'removed 1 module' || fail "the count is wrong: $out"
[ ! -e "$cortado/v1.5.0.zip" ] || fail "the cut .zip is still there"
[ ! -e "$GOMODCACHE/github.com/!burnt!sushi/toml@v1.5.0" ] || fail "the cut module's directory is still there"
[ -e "$cortado/v1.5.0.mod" ] || fail "the .mod went too"
[ -e "$entero/v1.0.0.zip" ] && [ -e "$GOMODCACHE/example.com/entero@v1.0.0/a.go" ] || fail "the whole module was touched"
[ -z "$(curar_modulos)" ] || fail "a cache with nothing cut is not silent"

# con_cura: a command that fails until the cache is healed.
intentos=0
falla_si_cortado() { intentos=$((intentos + 1)); [ ! -e "$GOMODCACHE/cache/download/x/@v/v1.zip" ]; }
mkdir -p "$GOMODCACHE/cache/download/x/@v"
touch "$GOMODCACHE/cache/download/x/@v/v1.zip"
con_cura falla_si_cortado >/dev/null || fail "con_cura did not pass after healing"
[ "$intentos" -eq 2 ] || fail "con_cura tried $intentos times, not 2"

# espejo_de_go
export GOPROXY="http://127.0.0.1:9"
espejo_de_go >"$dir/espejo.log"
if command -v curl >/dev/null; then
  [ "$GOPROXY" = "https://proxy.golang.org,direct" ] || fail "a mirror that does not answer kept GOPROXY=$GOPROXY"
  grep -q 'does not answer' "$dir/espejo.log" || fail "a mirror that does not answer was not said"
fi
export GOPROXY="http://127.0.0.1:9" GO_SOLO_ESPEJO=1
espejo_de_go >/dev/null
[ "$GOPROXY" = "http://127.0.0.1:9" ] || fail "GO_SOLO_ESPEJO did not keep the mirror alone"
unset GO_SOLO_ESPEJO
export GOPROXY="http://espejo.example.lan,https://proxy.golang.org,direct"
espejo_de_go >/dev/null
[ "$GOPROXY" = "http://espejo.example.lan,https://proxy.golang.org,direct" ] || fail "a list was changed"
export GOPROXY="https://proxy.golang.org"
espejo_de_go >/dev/null
[ "$GOPROXY" = "https://proxy.golang.org" ] || fail "the public proxy was changed"
echo "ok: modulos-go"
