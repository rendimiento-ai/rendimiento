package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ---- a BuildKit daemon's own cache: what it holds, and pruning it (Ruta 367) ----
//
// Its records are its own: only the daemon removes them (buildctl prune),
// and it never removes one in use. On top of that, here:
//
//   - a daemon with a build of ours is not pruned, from when the build picks
//     it (entrarBuildkit), nor one some other client builds on, which the
//     daemon itself tells (buildctl debug histories);
//   - while it is pruned, builds go to the pool's other daemons, or wait for
//     it when there is no other;
//   - what was used in the last BuildkitReciente stays, always.

// BuildkitReciente: what a build used this lately is never pruned.
const BuildkitReciente = 24 * time.Hour

// podarPlazo is how long a prune may take, and so how long a build may wait
// for its daemon.
const podarPlazo = 10 * time.Minute

// UsoBuildkit is what a BuildKit daemon says of its own cache.
type UsoBuildkit struct {
	Total       int64 `json:"total"`
	Recuperable int64 `json:"recuperable"` // not in use now
	// Limpiable is what a prune would remove: not in use, not used in the
	// last BuildkitReciente, and nothing that stays is built on it.
	Limpiable int64 `json:"limpiable"`
}

// DemonioBuildkit is a daemon builds go to, and its node ("" when it cannot
// tell).
type DemonioBuildkit struct {
	Nombre, Addr, Nodo string
}

// PodaBuildkit is a prune: what was used after Antes stays. With
// neither limit, everything older goes; with them, the least used first,
// only until the cache is under TopeBytes and its disk has LibreBytes free.
type PodaBuildkit struct {
	Antes      time.Time `json:"antes"`
	TopeBytes  int64     `json:"topeBytes,omitempty"`
	LibreBytes int64     `json:"libreBytes,omitempty"`
}

// PodaHecha is how a prune went. Ocupado: the daemon was building, and
// nothing was removed.
type PodaHecha struct {
	Registros int   `json:"registros"`
	Bytes     int64 `json:"bytes"`
	Ocupado   bool  `json:"ocupado,omitempty"`
}

// buildkitScript asks a daemon, through its own client, for each record of
// its cache. It removes nothing.
const buildkitScript = `set -eu
buildctl --addr "$BUILDKIT_ADDR" du --format '{{range .}}registro	{{.ID}}	{{.InUse}}	{{.Size}}	{{if .LastUsedAt}}{{.LastUsedAt.Unix}}{{end}}	{{.RecordType}}	{{.Shared}}	{{range .Parents}}{{.}},{{end}}
{{end}}'
echo fin
`

// podarScript prunes a daemon that is not building. How old is counted here,
// right before, so what was used after ANTES stays however long the pod took
// to start; a clock that is off stops it instead of removing what is recent.
const podarScript = `set -eu
b() { buildctl --addr "$BUILDKIT_ADDR" "$@"; }
b debug histories --format '{{.Type}}' > /tmp/historia
if grep -q '^STARTED' /tmp/historia; then echo ocupado; echo fin; exit 0; fi
dura=$(($(date +%s) - ANTES))
if [ "$dura" -lt "$MINIMO" ]; then echo "the clocks do not agree: nothing was removed" >&2; exit 1; fi
rc=0
b prune --keep-duration "${dura}s" "$@" --format 'x	{{.Size}}' > /tmp/podado || rc=$?
awk -F'\t' '$1 == "x" { n++; if ($2 > 0) s += $2 } END { printf "podado\t%d\t%.0f\n", n, s }' /tmp/podado
echo fin
exit "$rc"
`

// nombreDemonio is a daemon's name from its address
// (tcp://<daemon>.<service>.…:<port>).
func nombreDemonio(addr string) string {
	host := strings.TrimPrefix(addr, "tcp://")
	if i := strings.LastIndex(host, ":"); i > 0 {
		host = host[:i]
	}
	n, _, _ := strings.Cut(host, ".")
	return n
}

// entrarBuildkit is a build's turn on the daemon at addr: it waits while its
// cache is pruned, and keeps it from being pruned until salir. An error only
// when ctx ends first.
func (k *KubeExecutor) entrarBuildkit(ctx context.Context, w io.Writer, addr string) (salir func(), err error) {
	d := nombreDemonio(addr)
	dicho := false
	for {
		k.podaMu.Lock()
		poda := k.podando[d]
		if poda == nil {
			if k.construyen == nil {
				k.construyen = map[string]int{}
			}
			k.construyen[d]++
			k.podaMu.Unlock()
			return func() {
				k.podaMu.Lock()
				defer k.podaMu.Unlock()
				if k.construyen[d]--; k.construyen[d] <= 0 {
					delete(k.construyen, d)
				}
			}, nil
		}
		k.podaMu.Unlock()
		if !dicho {
			fmt.Fprintf(w, "rendimiento: %s is cleaning its cache; the build waits for it\n", d)
			dicho = true
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-poda:
		}
	}
}

// apartarBuildkit sets a daemon aside to prune it; false while a build of
// this process has it, or it is being pruned.
func (k *KubeExecutor) apartarBuildkit(d string) (soltar func(), ok bool) {
	k.podaMu.Lock()
	defer k.podaMu.Unlock()
	if k.construyen[d] > 0 || k.podando[d] != nil {
		return nil, false
	}
	if k.podando == nil {
		k.podando = map[string]chan struct{}{}
	}
	fin := make(chan struct{})
	k.podando[d] = fin
	return func() {
		k.podaMu.Lock()
		defer k.podaMu.Unlock()
		delete(k.podando, d)
		close(fin)
	}, true
}

// sePoda says whether a daemon's cache is being pruned now.
func (k *KubeExecutor) sePoda(d string) bool {
	k.podaMu.Lock()
	defer k.podaMu.Unlock()
	return k.podando[d] != nil
}

// BuildkitOcupados are the daemons with a build now, by name: those this
// process's builds picked, and those in the spec of a pod that has not ended.
func (k *KubeExecutor) BuildkitOcupados(ctx context.Context) (map[string]bool, error) {
	l, err := k.Client.CoreV1().Pods(k.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for i := range l.Items {
		p := &l.Items[i]
		if termino(p) || p.Labels[LabelMantenimiento] != "" {
			continue
		}
		for _, c := range p.Spec.Containers {
			for _, e := range c.Env {
				if (e.Name == "BUILDKIT_ADDR" || e.Name == "OTHER_ADDR") && e.Value != "" {
					out[nombreDemonio(e.Value)] = true
				}
			}
		}
	}
	k.podaMu.Lock()
	defer k.podaMu.Unlock()
	for d := range k.construyen {
		out[d] = true
	}
	return out, nil
}

// clienteBuildkit is the container that talks to a daemon.
func (k *KubeExecutor) clienteBuildkit(addr, script string) corev1.Container {
	k.defaults()
	return corev1.Container{Name: "buildkit", Image: k.BuildImage, Command: []string{"sh", "-c", script, "buildkit"},
		Env:             []corev1.EnvVar{{Name: "BUILDKIT_ADDR", Value: addr}},
		SecurityContext: &corev1.SecurityContext{Privileged: ptr(false), AllowPrivilegeEscalation: ptr(false), Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}}}
}

// MedirBuildkit asks a daemon what its cache holds and what it could let go.
func (k *KubeExecutor) MedirBuildkit(ctx context.Context, addr string) (UsoBuildkit, error) {
	corte := time.Now().Add(-BuildkitReciente)
	out, err := k.mantener(ctx, "buildkit", "", "", k.clienteBuildkit(addr, buildkitScript), nil, 3*time.Minute)
	if err != nil {
		return UsoBuildkit{}, err
	}
	return leerUsoBuildkit(out, corte)
}

// leerUsoBuildkit adds up what buildkitScript wrote. What a prune leaves is
// what BuildKit's own prune does: a record in use, used after corte, shared
// or internal to it, and whatever one that stays is built on.
func leerUsoBuildkit(out string, corte time.Time) (UsoBuildkit, error) {
	type registro struct {
		bytes  int64
		padres []string
	}
	var u UsoBuildkit
	lineas, fin := campos(out)
	if !fin {
		return u, errors.New("BuildKit did not say what its cache holds")
	}
	todos := map[string]registro{}
	var quedan []string
	for _, f := range lineas {
		if f[0] != "registro" || len(f) != 8 {
			continue
		}
		r := registro{}
		if n, err := strconv.ParseInt(f[3], 10, 64); err == nil && n > 0 {
			r.bytes = n
		}
		for _, p := range strings.Split(f[7], ",") {
			if p != "" {
				r.padres = append(r.padres, p)
			}
		}
		todos[f[1]] = r
		enUso := f[2] != "false"
		u.Total += r.bytes
		if !enUso {
			u.Recuperable += r.bytes
		}
		reciente := false
		if f[4] != "" {
			s, err := strconv.ParseInt(f[4], 10, 64)
			reciente = err != nil || time.Unix(s, 0).After(corte)
		}
		if enUso || reciente || f[5] == "internal" || f[5] == "frontend" || f[6] != "false" {
			quedan = append(quedan, f[1])
		}
	}
	queda := map[string]bool{}
	for len(quedan) > 0 {
		id := quedan[len(quedan)-1]
		quedan = quedan[:len(quedan)-1]
		if !queda[id] {
			queda[id] = true
			quedan = append(quedan, todos[id].padres...)
		}
	}
	for id, r := range todos {
		if !queda[id] {
			u.Limpiable += r.bytes
		}
	}
	return u, nil
}

// PodarBuildkit prunes a daemon's cache, unless something builds on it. No
// build of this process starts there until it ends.
func (k *KubeExecutor) PodarBuildkit(ctx context.Context, addr string, p PodaBuildkit) (PodaHecha, error) {
	d := nombreDemonio(addr)
	soltar, ok := k.apartarBuildkit(d)
	if !ok {
		return PodaHecha{Ocupado: true}, nil
	}
	defer soltar()
	// Looked at after it is set aside, as the caches are.
	ocupados, err := k.BuildkitOcupados(ctx)
	if err != nil {
		return PodaHecha{}, fmt.Errorf("could not tell whether that BuildKit daemon is building: %w", err)
	}
	if ocupados[d] {
		return PodaHecha{Ocupado: true}, nil
	}
	if tope := time.Now().Add(-BuildkitReciente); p.Antes.IsZero() || p.Antes.After(tope) {
		p.Antes = tope
	}
	c := k.clienteBuildkit(addr, podarScript)
	// The client counts in MB (10⁶ bytes).
	mb := func(n int64) string { return strconv.FormatFloat(float64(n)/1e6, 'f', 3, 64) }
	if p.TopeBytes > 0 || p.LibreBytes > 0 {
		// Always with a size to keep: to BuildKit, --free-storage alone on a
		// disk that already has that free means no limit, and all of it goes.
		tope := p.TopeBytes
		if tope <= 0 {
			tope = 1 << 60
		}
		c.Command = append(c.Command, "--keep-storage", mb(tope))
	}
	if p.LibreBytes > 0 {
		c.Command = append(c.Command, "--free-storage", mb(p.LibreBytes))
	}
	c.Env = append(c.Env, corev1.EnvVar{Name: "ANTES", Value: strconv.FormatInt(p.Antes.Unix(), 10)},
		// A little under: the two clocks may differ by seconds.
		corev1.EnvVar{Name: "MINIMO", Value: strconv.FormatInt(int64((BuildkitReciente - 10*time.Minute).Seconds()), 10)})
	out, err := k.mantener(ctx, "podar", "", "", c, nil, podarPlazo)
	r, fin := leerPoda(out)
	if err == nil && !fin {
		err = errors.New("the cleaning pod did not finish")
	}
	return r, err
}

// leerPoda reads what podarScript wrote.
func leerPoda(out string) (PodaHecha, bool) {
	var r PodaHecha
	lineas, fin := campos(out)
	for _, f := range lineas {
		switch {
		case f[0] == "ocupado":
			r.Ocupado = true
		case f[0] == "podado" && len(f) == 3:
			r.Registros, _ = strconv.Atoi(f[1])
			r.Bytes, _ = strconv.ParseInt(f[2], 10, 64)
		}
	}
	return r, fin
}
