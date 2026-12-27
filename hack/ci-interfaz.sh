#!/usr/bin/env bash
# The browser tests (web/e2e) in the Playwright image: what rendimiento runs
# on every push to its own repository (rendimiento.yaml, tasks: interfaz).
# It builds the UI and the test server (hack/interfaz), starts the server on
# the task's empty Postgres (DATABASE_URL), and drives it with Playwright:
# both languages, or only PROYECTO's (en or es).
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

# Each Playwright opens only its own browsers, the ones in the image of its
# version: said here at once, and not by every test (run 3020).
pw=$(sed -n 's/.*"@playwright\/test": "\([0-9.]*\)".*/\1/p' web/package.json)
otras=$(grep -n 'mcr\.microsoft\.com/playwright:' rendimiento.yaml | grep -vF "playwright:v$pw-" || true)
if [ -z "$pw" ] || [ -n "$otras" ]; then
  echo "web/package.json has @playwright/test ${pw:-without an exact version}; the image must be playwright:v$pw-noble in:"
  echo "$otras"
  exit 1
fi
# The forks' workflow only a person can change (an app pushing without the
# workflows permission is refused): said, without stopping these tests.
if grep -n 'mcr\.microsoft\.com/playwright:' .github/workflows/forks.yml | grep -vF "playwright:v$pw-"; then
  echo "   .github/workflows/forks.yml still has another Playwright image: a person changes it to playwright:v$pw-noble"
fi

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

# Vite alone, without `npm run build`'s tsc: platform:build checks the types
# on the same push (Dockerfile, npm run typecheck), and here it took two
# minutes of a Raspberry Pi in each language.
section 'build the UI'
(cd web && npm ci --no-audit --no-fund && npx vite build)

# Without the debugger's tables (-s -w) it links sooner; a panic still says
# its file and line.
section 'build the test server'
go build -ldflags='-s -w' -o /tmp/interfaz ./hack/interfaz

section 'start the test server'
log=/tmp/interfaz.log
/tmp/interfaz -addr 127.0.0.1:8090 -ui web/dist -estado web/e2e/.estado.json >"$log" 2>&1 &
server=$!
trap 'kill $server 2>/dev/null || true' EXIT
# Three minutes: on a Raspberry Pi that has just compiled the UI for three
# minutes more, the server has taken longer than one to answer.
started=$(date +%s)
for _ in $(seq 180); do
  if curl -fs http://127.0.0.1:8090/healthz >/dev/null; then break; fi
  if ! kill -0 $server 2>/dev/null; then cat "$log"; echo "the test server stopped"; exit 1; fi
  sleep 1
done
curl -fs http://127.0.0.1:8090/healthz >/dev/null || { cat "$log"; echo "the test server did not answer in three minutes"; exit 1; }
echo "the test server answered after $(( $(date +%s) - started ))s"

section 'browser tests'
status=0
# PROYECTO runs one language only (en or es): rendimiento.yaml runs each
# as a task of its own, at once, each with its own server and database.
(cd web && npx playwright test -c e2e ${PROYECTO:+--project=$PROYECTO}) || status=$?
if [ $status -ne 0 ] || [ -s "$log" ]; then
  echo "== the test server's log"
  cat "$log"
fi
section done
exit $status
