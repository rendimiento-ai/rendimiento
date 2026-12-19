#!/usr/bin/env bash
# The browser tests (web/e2e) in the Playwright image: what rendimiento runs
# on every push to its own repository (rendimiento.yaml, tasks: interfaz).
# It builds the UI and the test server (hack/interfaz), starts the server on
# the task's empty Postgres (DATABASE_URL), and drives it with Playwright.
# Both languages run at the same time, each with a server and a database of
# its own (the tests of one share them); PROYECTO (en or es) runs only one.
# They are one task and not two because Go, npm and the builds take as long
# as half the tests, and two tasks did them twice.
#
# The image has Node and the browsers; Go is installed under /cache (the
# task's cache) the first time, with the version in GO_VERSION.
set -euo pipefail

GO_VERSION=${GO_VERSION:-1.27.3}
: "${DATABASE_URL:?an empty Postgres database}"
cd "$(dirname "$0")/.."
git config --global --add safe.directory "$PWD" 2>/dev/null || true
start=$(date +%s)
section() { echo "== $1 ($(($(date +%s) - start))s)"; }

section go
GOROOT_DIR=/cache/go-$GO_VERSION
if [ ! -x "$GOROOT_DIR/bin/go" ]; then
  arch=$(dpkg --print-architecture)
  echo "   installing Go $GO_VERSION ($arch); the cache keeps it for the next runs"
  rm -rf "$GOROOT_DIR.tmp" && mkdir -p "$GOROOT_DIR.tmp"
  curl -fsSL "https://go.dev/dl/go$GO_VERSION.linux-$arch.tar.gz" | tar -xz -C "$GOROOT_DIR.tmp" --strip-components=1
  mv "$GOROOT_DIR.tmp" "$GOROOT_DIR"
fi
export PATH=$GOROOT_DIR/bin:$PATH GOTOOLCHAIN=local
go version

section 'build the UI'
(cd web && npm ci --no-audit --no-fund && npm run build)

section 'build the test server'
go build -o /tmp/interfaz ./hack/interfaz

idiomas=${PROYECTO:-en es}
trap 'kill $(jobs -p) 2>/dev/null || true' EXIT

# idioma runs one language's server and tests; its output goes to a file.
idioma() {
  local l=$1 puerto=$2 log=/tmp/interfaz-$1.log estado=resultados/estado-$1 empezo status=0
  mkdir -p "web/e2e/$estado"
  /tmp/interfaz -addr "127.0.0.1:$puerto" -base "interfaz_$l" -ui web/dist -estado "web/e2e/$estado/.estado.json" >"$log" 2>&1 &
  local server=$!
  # Three minutes: on a Raspberry Pi that has just compiled the UI for three
  # minutes more, the server has taken longer than one to answer.
  empezo=$(date +%s)
  until curl -fs "http://127.0.0.1:$puerto/healthz" >/dev/null; do
    if ! kill -0 $server 2>/dev/null; then cat "$log"; echo "the test server ($l) stopped"; return 1; fi
    if [ $(($(date +%s) - empezo)) -ge 180 ]; then cat "$log"; echo "the test server ($l) did not answer in three minutes"; return 1; fi
    sleep 1
  done
  echo "the test server ($l) answered after $(($(date +%s) - empezo))s"
  (cd web && INTERFAZ_URL="http://127.0.0.1:$puerto" INTERFAZ_ESTADO="$estado" INTERFAZ_RESULTADOS="resultados/$l" \
    npx playwright test -c e2e --project="$l") || status=$?
  kill $server 2>/dev/null || true
  return $status
}

section 'browser tests'
status=0 puerto=8090 pids=()
for l in $idiomas; do
  # Each line as it comes, so a person watching sees both move.
  (idioma "$l" $puerto 2>&1 | tee "/tmp/pruebas-$l.txt") &
  pids+=($!)
  puerto=$((puerto + 1))
done
for p in "${pids[@]}"; do wait "$p" || status=1; done
for l in $idiomas; do
  # The two ran mixed: how each ended, and what failed, together at the end.
  echo "== $l"
  sed -n '/^  1) /,$p' "/tmp/pruebas-$l.txt"
  grep -E '^ +[0-9]+ (passed|failed|flaky|skipped|did not run)' "/tmp/pruebas-$l.txt" || echo "the tests did not finish"
  if [ $status -ne 0 ] || [ -s "/tmp/interfaz-$l.log" ]; then
    echo "== the test server's log ($l)"
    cat "/tmp/interfaz-$l.log"
  fi
done
section done
exit $status
