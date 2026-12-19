# Go's module cache and its mirror, for hack/ci-test.sh (Ruta 312, encargo
# 114). Sourced, not run: it defines functions and changes nothing by itself.
#
# A download cut halfway (a pod deleted or stopped, a node that turns off, a
# step that reaches its limit) leaves a module in the kept cache with its
# .zip but without its .ziphash, which Go writes last. From then on Go takes
# the module as unusable and fails with «module X found, but does not
# contain package X», always in the same cache, while an empty cache passes.
#
# GOMODCACHE must be set (ci-test.sh sets it from go env).

# curar_modulos removes every module with a .zip and no .ziphash, and its
# unpacked directory, so the next go command downloads it again. It prints
# one line per module and says how many it removed.
curar_modulos() {
  local dl="$GOMODCACHE/cache/download" zip base ver mod n=0
  [ -d "$dl" ] || return 0
  while IFS= read -r zip; do
    base=${zip%.zip}
    [ -e "$base.ziphash" ] && continue
    ver=${base##*/}
    mod=${zip#"$dl"/}
    mod=${mod%/@v/*}
    echo "   $mod@$ver was cut halfway (a .zip without its .ziphash): it will be downloaded again"
    # Go leaves the modules read-only.
    chmod -R u+w "$GOMODCACHE/$mod@$ver" 2>/dev/null || true
    rm -rf "${GOMODCACHE:?}/$mod@$ver" "$base.zip" "$base.ziphash"
    n=$((n + 1))
  done < <(find "$dl" -path '*/@v/*.zip' -type f 2>/dev/null)
  [ "$n" -eq 0 ] || echo "   removed $n module(s) cut halfway from Go's cache"
}

# con_cura runs a go command; if it fails, it heals the module cache and
# tries again, and if it fails again it empties the module cache for a last
# try. The tools (GOBIN) and the build cache stay.
con_cura() {
  "$@" && return 0
  echo "   failed: looking in Go's module cache for downloads cut halfway, then one more try"
  curar_modulos
  "$@" && return 0
  echo "   failed again: emptying Go's module cache (go clean -modcache) for a last try"
  go clean -modcache 2>/dev/null || { chmod -R u+w "$GOMODCACHE" 2>/dev/null || true; rm -rf "${GOMODCACHE:?}"; }
  "$@"
}

# espejo_de_go looks at GOPROXY when it is one address (the cluster's mirror, which
# rendimiento passes to every step: ESPEJO_GO). If it does not answer, it
# says so in one line and goes to the public proxy; if it answers, the
# public proxy stays behind it for any error ("|"), so one mirror that
# fails halfway does not fail the step. GO_SOLO_ESPEJO=1 keeps GOPROXY as
# it is: to prove that a build passes from the mirror alone (the internet
# closed), where falling back would only hide it.
espejo_de_go() {
  local primero=${GOPROXY:-}
  # A list already says where to fall back: it is left as it is.
  case "$primero" in
    *,*|*"|"*) return 0 ;;
  esac
  case "$primero" in
    http://*|https://*) ;;
    *) return 0 ;;
  esac
  case "$primero" in
    *://proxy.golang.org*) return 0 ;;
  esac
  if [ -n "${GO_SOLO_ESPEJO:-}" ]; then
    echo "   Go's mirror: $primero alone (GO_SOLO_ESPEJO)"
    return 0
  fi
  if command -v curl >/dev/null 2>&1 && ! curl -s -m 10 -o /dev/null "$primero/"; then
    echo "   Go's mirror $primero does not answer (connection refused or no answer in 10s): this step downloads from proxy.golang.org"
    export GOPROXY="https://proxy.golang.org,direct"
    return 0
  fi
  export GOPROXY="$primero|https://proxy.golang.org|direct"
}
