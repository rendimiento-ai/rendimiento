package pipeline

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ---- the CI caches on a node's disk: how big, and letting some go (Ruta 358) ----
//
// The caches of tests on a node «a ratos» are folders of its own disk
// (CacheARatosDir). A short pod pinned to the node measures them, reading
// only; another removes the ones it is told to, and nothing else:
//
//   - it mounts CacheARatosDir alone, with no network use, no token of the
//     cluster, and no capability but reading and removing root's files;
//   - it takes names, never paths, and only of the shape cacheName makes
//     (EsCacheCI), checked here and again in the pod;
//   - a name must be a folder in that folder: a symbolic link is left as it
//     is, and so is a folder with another disk mounted inside;
//   - a cache a step has (picked by this process, or in the spec of a pod
//     that has not ended) is not touched, and while one is being removed no
//     step may take it (apartarCache, cacheInUse);
//   - a cache used after the person, or the maintenance, looked at it stays.
//
// A removal first renames the folder aside (.borrando-…), so one cut short
// never leaves half a cache where a test would find it; the next removal
// finishes it.

const (
	// LabelMantenimiento marks the pods that measure and clean caches; its
	// value is what they do.
	LabelMantenimiento = "rendimiento.ai/mantenimiento-cache"
	// anotacionCaches are the caches a cleaning pod may remove, by commas.
	anotacionCaches = "rendimiento.ai/caches"
)

// Why a cache was not removed, or that it was (CacheLimpia.Motivo).
const (
	CacheBorrada   = "borrada"
	CacheEnUso     = "en-uso"     // a step has it
	CacheUsada     = "usada"      // a step used it after it was looked at
	CacheNoEsta    = "no-esta"    // no such folder (or it is a link)
	CacheMontada   = "montada"    // another disk is mounted inside
	CacheNombre    = "nombre"     // not a CI cache's name
	CacheMeta      = "meta"       // the target was reached before its turn
	CacheError     = "error"      // it could not be removed whole
	CacheSinSenal  = "sin-senal"  // the pod ended without saying
	restoPrefijo   = ".borrando-" // what a removal sets aside
	maxPorLimpieza = 200
)

// How long the pods may take. Variables for the tests.
var (
	medirPlazo   = 20 * time.Minute
	limpiarPlazo = 20 * time.Minute
	mantenerMira = 2 * time.Second
)

var nombreCacheCI = regexp.MustCompile(`^cache-([a-z0-9-]*[a-z0-9])$`)

// EsCacheCI says whether name is one cacheName makes: the only names the
// maintenance ever removes.
func EsCacheCI(name string) bool { return len(name) <= 63 && nombreCacheCI.MatchString(name) }

// CacheNames are the caches a step may have kept, by slot, whatever the
// number of caches set now: what tells whose a folder is.
func CacheNames(app, stepID string) []string {
	out := make([]string, MaxCaches)
	for i := range out {
		out[i] = cacheName(Step{App: app, ID: stepID, CacheSlot: i})
	}
	return out
}

// CarpetaCache is a CI cache in a node's folder: how big, and when a test
// last used it (its date: each test touches its own when it starts).
type CarpetaCache struct {
	Nombre string    `json:"nombre"`
	Bytes  int64     `json:"bytes"`
	Usada  time.Time `json:"usada"`
}

// MedidaCaches is what a node's folder of caches and its disk had.
type MedidaCaches struct {
	Total    int64          `json:"total"`
	Libre    int64          `json:"libre"`
	Carpetas []CarpetaCache `json:"carpetas"`
	// Restos is what removals cut short left; Ajenas and AjenasBytes what is
	// there that is not a CI cache, which nobody here removes.
	Restos      int64 `json:"restos,omitempty"`
	Ajenas      int   `json:"ajenas,omitempty"`
	AjenasBytes int64 `json:"ajenasBytes,omitempty"`
}

// CacheLimpia is how a cache's removal went.
type CacheLimpia struct {
	Nombre string `json:"nombre"`
	Bytes  int64  `json:"bytes"`
	Motivo string `json:"motivo"`
}

// Limpieza is how a cleaning went: the disk before and after, and each cache.
type Limpieza struct {
	Total   int64         `json:"total"`
	Antes   int64         `json:"antes"`
	Despues int64         `json:"despues"`
	Caches  []CacheLimpia `json:"caches"`
}

// UsoBuildkit is what a BuildKit daemon says of its own cache.
type UsoBuildkit struct {
	Total       int64 `json:"total"`
	Recuperable int64 `json:"recuperable"`
}

// DemonioBuildkit is a daemon builds go to, and its node ("" when it cannot
// tell).
type DemonioBuildkit struct {
	Nombre, Addr, Nodo string
}

// cachesComun are the shell functions both scripts share. propia is
// EsCacheCI; disco says the size and free KiB of the folder's disk.
const cachesComun = `set -u
LC_ALL=C; export LC_ALL
cd "$RAIZ" || exit 1
propia() {
  [ "${#1}" -le 63 ] || return 1
  case "$1" in
    *[!a-z0-9-]*|*-) return 1 ;;
    cache-*) return 0 ;;
  esac
  return 1
}
carpeta() { [ -d "$1" ] && [ ! -L "$1" ]; }
pesa() { k=$(nice -n 19 du -skx "./$1" 2>/dev/null | cut -f1); echo "${k:-0}"; }
disco() { df -kP . | awk -v q="$1" 'NR == 2 { print "disco-" q "\t" $(NF-4) "\t" $(NF-2) }'; }
`

// medirScript writes a line per thing found, tab-separated. It only reads.
const medirScript = cachesComun + `
disco ahora
for d in * .[!.]*; do
  if [ -L "$d" ]; then echo "ajena	0"; continue; fi
  [ -e "$d" ] || continue
  if ! carpeta "$d"; then echo "ajena	$(pesa "$d")"; continue; fi
  if propia "$d"; then
    echo "cache	$d	$(stat -c %Y "./$d")	$(pesa "$d")"
    continue
  fi
  case "$d" in
    .borrando-*) echo "resto	$(pesa "$d")" ;;
    *) echo "ajena	$(pesa "$d")" ;;
  esac
done
echo fin
`

// limpiarScript removes the caches named in its arguments, <name>:<when it
// was last used, in seconds>, oldest first as given, and stops once the
// disk has META KiB free (0: removes them all). What an earlier removal
// left goes first. rm does not follow the links it finds inside.
const limpiarScript = cachesComun + `
montada() { grep -q " $RAIZ/$1[/ ]" /proc/self/mountinfo 2>/dev/null; }
llego() { [ "$META" -gt 0 ] && [ "$(disco x | cut -f3)" -ge "$META" ]; }
disco antes
for d in .borrando-*; do
  carpeta "$d" || continue
  n=${d#.borrando-*-}
  propia "$n" || continue
  montada "$d" && continue
  rm -rf "./$d"
done
for x in "$@"; do
  n=${x%:*}; visto=${x##*:}
  if ! propia "$n"; then echo "cache	?	nombre"; continue; fi
  if ! carpeta "$n"; then echo "cache	$n	no-esta"; continue; fi
  if montada "$n"; then echo "cache	$n	montada"; continue; fi
  if llego; then echo "cache	$n	meta"; continue; fi
  if [ "$(stat -c %Y "./$n")" -gt "$visto" ]; then echo "cache	$n	usada"; continue; fi
  a=".borrando-$ID-$n"
  if [ -e "$a" ] || [ -L "$a" ] || ! mv "./$n" "./$a"; then echo "cache	$n	error"; continue; fi
  if rm -rf "./$a"; then echo "cache	$n	borrada"; else echo "cache	$n	error"; fi
done
disco despues
echo fin
`

// buildkitScript asks a daemon, through its own client, what its cache
// holds. It removes nothing.
const buildkitScript = `set -eu
buildctl --addr "$BUILDKIT_ADDR" du > /tmp/du
grep -E '^(Reclaimable|Total):' /tmp/du
echo fin
`

// NodosConCaches are the nodes that keep tests' caches on their own disk
// (the nodes «a ratos»), on or off.
func (k *KubeExecutor) NodosConCaches(ctx context.Context) ([]corev1.Node, error) {
	l, err := k.Client.CoreV1().Nodes().List(ctx, metav1.ListOptions{LabelSelector: TaintARatos + "=true"})
	if err != nil {
		return nil, err
	}
	return l.Items, nil
}

// Nodos are the cluster's nodes.
func (k *KubeExecutor) Nodos(ctx context.Context) ([]corev1.Node, error) {
	l, err := k.Client.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	return l.Items, nil
}

// NodoListo says whether a node answers.
func NodoListo(n corev1.Node) bool { return nodoListo(n) }

// PresionDisco says whether the kubelet reports the node's disk nearly
// full: it takes no new pod then, not even one that would clean it.
func PresionDisco(n corev1.Node) bool { return presionDisco(n) }

// CachesEnUso are the caches some pod that has not ended has in its spec,
// placed or not, on any node, and those a cleaning is removing.
func (k *KubeExecutor) CachesEnUso(ctx context.Context) (map[string]bool, error) {
	l, err := k.Client.CoreV1().Pods(k.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for i := range l.Items {
		p := &l.Items[i]
		if termino(p) {
			continue
		}
		for _, v := range p.Spec.Volumes {
			if v.PersistentVolumeClaim != nil {
				out[v.PersistentVolumeClaim.ClaimName] = true
			}
			if v.HostPath != nil && path.Dir(path.Clean(v.HostPath.Path)) == path.Clean(CacheARatosDir) {
				out[path.Base(v.HostPath.Path)] = true
			}
		}
		for _, n := range limpiando(p) {
			out[n] = true
		}
	}
	return out, nil
}

// limpiando are the caches a cleaning pod may be removing.
func limpiando(p *corev1.Pod) []string {
	if p.Labels[LabelMantenimiento] == "" || p.Annotations[anotacionCaches] == "" {
		return nil
	}
	return strings.Split(p.Annotations[anotacionCaches], ",")
}

// MedirCaches measures the caches on a node and its disk.
func (k *KubeExecutor) MedirCaches(ctx context.Context, nodo string) (MedidaCaches, error) {
	c, v := k.mantenedor(medirScript, true)
	out, err := k.mantener(ctx, "medir", nodo, "", c, v, medirPlazo)
	if err != nil {
		return MedidaCaches{}, err
	}
	return leerMedida(out)
}

// leerMedida reads what medirScript wrote. A name that is not a CI cache's
// never gets in, whatever the script said.
func leerMedida(out string) (MedidaCaches, error) {
	m := MedidaCaches{Carpetas: []CarpetaCache{}}
	lineas, fin := campos(out)
	for _, f := range lineas {
		switch {
		case f[0] == "disco-ahora" && len(f) == 3:
			m.Total, m.Libre = kib(f[1]), kib(f[2])
		case f[0] == "cache" && len(f) == 4 && EsCacheCI(f[1]):
			s, err := strconv.ParseInt(f[2], 10, 64)
			if err != nil {
				continue
			}
			m.Carpetas = append(m.Carpetas, CarpetaCache{Nombre: f[1], Usada: time.Unix(s, 0).UTC(), Bytes: kib(f[3])})
		case f[0] == "resto" && len(f) == 2:
			m.Restos += kib(f[1])
		case f[0] == "ajena" && len(f) == 2:
			m.Ajenas++
			m.AjenasBytes += kib(f[1])
		}
	}
	if !fin || m.Total <= 0 {
		return m, errors.New("the measuring pod did not finish")
	}
	return m, nil
}

// campos splits a script's lines by tabs, and says whether it got to its end.
func campos(out string) (lineas [][]string, fin bool) {
	for _, l := range strings.Split(out, "\n") {
		if l == "fin" {
			fin = true
			continue
		}
		lineas = append(lineas, strings.Split(l, "\t"))
	}
	return lineas, fin
}

func kib(s string) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n << 10
}

// LimpiarCaches removes caches of a node's folder, in their order, until
// its disk has meta bytes free (0: all of them). Each is set aside first,
// as a step sets its own: one a step has is left, and no step takes one
// while it goes. What was not removed says why.
func (k *KubeExecutor) LimpiarCaches(ctx context.Context, nodo string, caches []CarpetaCache, meta int64) (Limpieza, error) {
	res := Limpieza{Caches: []CacheLimpia{}}
	quien := "limpieza-" + randSuffix()
	var van []CarpetaCache
	for i, c := range caches {
		motivo := ""
		switch {
		case !EsCacheCI(c.Nombre):
			motivo = CacheNombre
		case i >= maxPorLimpieza:
			motivo = CacheMeta
		case !k.apartarCache(c.Nombre, quien):
			motivo = CacheEnUso
		}
		if motivo != "" {
			res.Caches = append(res.Caches, CacheLimpia{Nombre: c.Nombre, Motivo: motivo})
			continue
		}
		defer k.soltarCache(c.Nombre, quien)
		van = append(van, c)
	}
	// Looked at after they are set aside: a step that takes one now finds it
	// taken, and one that took it before shows here.
	uso, err := k.CachesEnUso(ctx)
	if err != nil {
		return res, fmt.Errorf("could not tell which caches are in use: %w", err)
	}
	var args, nombres []string
	for _, c := range van {
		if uso[c.Nombre] {
			res.Caches = append(res.Caches, CacheLimpia{Nombre: c.Nombre, Motivo: CacheEnUso})
			continue
		}
		args = append(args, fmt.Sprintf("%s:%d", c.Nombre, c.Usada.Unix()))
		nombres = append(nombres, c.Nombre)
	}
	if len(args) == 0 && len(caches) > 0 {
		return res, nil
	}
	c, v := k.mantenedor(limpiarScript, false)
	c.Command = append(c.Command, args...)
	c.Env = append(c.Env, corev1.EnvVar{Name: "META", Value: strconv.FormatInt(meta>>10, 10)}, corev1.EnvVar{Name: "ID", Value: randSuffix()})
	out, err := k.mantener(ctx, "limpiar", nodo, strings.Join(nombres, ","), c, v, limpiarPlazo)
	bytes := map[string]int64{}
	for _, c := range van {
		bytes[c.Nombre] = c.Bytes
	}
	fin := leerLimpieza(out, nombres, bytes, &res)
	if err == nil && !fin {
		err = errors.New("the cleaning pod did not finish")
	}
	return res, err
}

// leerLimpieza adds to res what limpiarScript wrote of the caches asked; one
// it says nothing of was left without a word.
func leerLimpieza(out string, nombres []string, bytes map[string]int64, res *Limpieza) bool {
	lineas, fin := campos(out)
	dicho := map[string]string{}
	for _, f := range lineas {
		switch {
		case f[0] == "disco-antes" && len(f) == 3:
			res.Total, res.Antes = kib(f[1]), kib(f[2])
		case f[0] == "disco-despues" && len(f) == 3:
			res.Despues = kib(f[2])
		case f[0] == "cache" && len(f) == 3:
			dicho[f[1]] = f[2]
		}
	}
	for _, n := range nombres {
		m := dicho[n]
		if !slices.Contains([]string{CacheBorrada, CacheUsada, CacheNoEsta, CacheMontada, CacheMeta, CacheError}, m) {
			m = CacheSinSenal
		}
		c := CacheLimpia{Nombre: n, Motivo: m}
		if m == CacheBorrada {
			c.Bytes = bytes[n]
		}
		res.Caches = append(res.Caches, c)
	}
	return fin
}

// mantenedor is the container both pods run, and its one volume.
func (k *KubeExecutor) mantenedor(script string, soloLee bool) (corev1.Container, []corev1.Volume) {
	k.defaults()
	return corev1.Container{
			Name: "caches", Image: k.GitImage, Command: []string{"sh", "-c", script, "caches"},
			Env:          []corev1.EnvVar{{Name: "RAIZ", Value: "/caches"}},
			VolumeMounts: []corev1.VolumeMount{{Name: "caches-a-ratos", MountPath: "/caches", ReadOnly: soloLee}},
			SecurityContext: &corev1.SecurityContext{
				Privileged: ptr(false), AllowPrivilegeEscalation: ptr(false), ReadOnlyRootFilesystem: ptr(true), RunAsUser: ptr(int64(0)),
				// Root without its powers but these: the steps run as any user,
				// and Go keeps its modules in folders nobody may write.
				Capabilities:   &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}, Add: []corev1.Capability{"DAC_OVERRIDE", "FOWNER"}},
				SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
			}},
		[]corev1.Volume{{Name: "caches-a-ratos", VolumeSource: corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{
			Path: CacheARatosDir, Type: ptr(corev1.HostPathDirectoryOrCreate)}}}}
}

// mantener runs a maintenance pod to its end and answers what it wrote. On
// nodo (not "") it is placed without the scheduler: the node's own taint
// keeps everything else off. However it ends, its pod is deleted; until it
// is gone, the caches in its annotation count as in use.
func (k *KubeExecutor) mantener(ctx context.Context, que, nodo, caches string, c corev1.Container, vols []corev1.Volume, plazo time.Duration) (string, error) {
	segundos, gracia := int64(plazo.Seconds()), int64(5)
	c.Resources = corev1.ResourceRequirements{
		Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("10m"), corev1.ResourceMemory: resource.MustParse("32Mi")},
		Limits:   corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("1"), corev1.ResourceMemory: resource.MustParse("512Mi")},
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "caches-" + que + "-" + randSuffix(), Namespace: k.Namespace,
			Labels: map[string]string{"app.kubernetes.io/managed-by": "rendimiento", LabelMantenimiento: que}},
		Spec: corev1.PodSpec{
			NodeName: nodo, RestartPolicy: corev1.RestartPolicyNever, ActiveDeadlineSeconds: &segundos, TerminationGracePeriodSeconds: &gracia,
			AutomountServiceAccountToken: ptr(false), EnableServiceLinks: ptr(false),
			Containers: []corev1.Container{c}, Volumes: vols,
		},
	}
	if caches != "" {
		pod.Annotations = map[string]string{anotacionCaches: caches}
	}
	if nodo == "" {
		pod.Spec.Affinity = k.affinity()
	}
	if err := k.createPod(ctx, pod); err != nil {
		return "", err
	}
	defer k.quitarMantenedor(context.WithoutCancel(ctx), pod.Name)
	wctx, cancel := context.WithTimeout(ctx, plazo+time.Minute)
	defer cancel()
	for {
		p, err := k.Client.CoreV1().Pods(k.Namespace).Get(wctx, pod.Name, metav1.GetOptions{})
		switch {
		case apierrors.IsNotFound(err):
			return "", errors.New("the maintenance pod is gone")
		case err == nil && termino(p):
			out, errLog := k.dijo(wctx, pod.Name, c.Name)
			if p.Status.Phase == corev1.PodFailed {
				return out, errors.New(terminationSummary(p))
			}
			return out, errLog
		}
		select {
		case <-wctx.Done():
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			return "", fmt.Errorf("the maintenance pod did not end within %s", plazo)
		case <-time.After(mantenerMira):
		}
	}
}

// dijo is an ended container's log.
func (k *KubeExecutor) dijo(ctx context.Context, pod, container string) (string, error) {
	r, err := k.leerLog(ctx, pod, container, false)
	if err != nil {
		return "", err
	}
	defer r.Close()
	var b bytes.Buffer
	_, err = io.Copy(&b, io.LimitReader(r, 1<<20))
	return b.String(), err
}

// quitarMantenedor deletes a maintenance pod and waits a while for it to go.
func (k *KubeExecutor) quitarMantenedor(ctx context.Context, name string) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_ = k.deletePod(ctx, name)
}

// QuitarMantenedores deletes the maintenance pods an earlier process left.
// Only the process that owns the run queue may call it.
func (k *KubeExecutor) QuitarMantenedores(ctx context.Context) error {
	l, err := k.Client.CoreV1().Pods(k.Namespace).List(ctx, metav1.ListOptions{LabelSelector: "app.kubernetes.io/managed-by=rendimiento," + LabelMantenimiento})
	if err != nil {
		return err
	}
	for _, p := range l.Items {
		if err := k.Client.CoreV1().Pods(k.Namespace).Delete(ctx, p.Name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
	}
	return nil
}

// VolumenCache is a test's cache kept in a volume: its size is what it may
// hold, and which node's disk has it is the storage's to say.
type VolumenCache struct {
	Nombre string `json:"nombre"`
	App    string `json:"app"`
	Bytes  int64  `json:"bytes"`
}

// VolumenesCache are the cache volumes of the apps' tests.
func (k *KubeExecutor) VolumenesCache(ctx context.Context) ([]VolumenCache, error) {
	l, err := k.Client.CoreV1().PersistentVolumeClaims(k.Namespace).List(ctx, metav1.ListOptions{LabelSelector: CacheAppLabel})
	if err != nil {
		return nil, err
	}
	out := []VolumenCache{}
	for _, c := range l.Items {
		out = append(out, VolumenCache{Nombre: c.Name, App: c.Labels[CacheAppLabel], Bytes: c.Spec.Resources.Requests.Storage().Value()})
	}
	slices.SortFunc(out, func(a, b VolumenCache) int { return strings.Compare(a.Nombre, b.Nombre) })
	return out, nil
}

// DemoniosBuildkit are the daemons builds go to: the pool's ready ones, or
// the shared one.
func (k *KubeExecutor) DemoniosBuildkit(ctx context.Context) []DemonioBuildkit {
	if k.BuildkitPool != "" {
		res := k.Resolver
		if res == nil {
			res = net.DefaultResolver
		}
		lctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if _, srvs, err := res.LookupSRV(lctx, "buildkit", "tcp", k.BuildkitPool); err == nil && len(srvs) > 0 {
			var out []DemonioBuildkit
			for _, s := range srvs {
				host := strings.TrimSuffix(s.Target, ".")
				nombre, _, _ := strings.Cut(host, ".")
				out = append(out, DemonioBuildkit{Nombre: nombre, Addr: fmt.Sprintf("tcp://%s:%d", host, s.Port), Nodo: k.daemonNode(ctx, host)})
			}
			return out
		}
	}
	if k.BuildkitAddr == "" {
		return nil
	}
	nombre, _, _ := strings.Cut(strings.TrimPrefix(k.BuildkitAddr, "tcp://"), ".")
	return []DemonioBuildkit{{Nombre: nombre, Addr: k.BuildkitAddr, Nodo: k.nodoDe(ctx, k.BuildkitAddr)}}
}

// MedirBuildkit asks a daemon what its cache holds and what it could let
// go. Its records are its own: only it may remove them.
func (k *KubeExecutor) MedirBuildkit(ctx context.Context, addr string) (UsoBuildkit, error) {
	k.defaults()
	c := corev1.Container{Name: "buildkit", Image: k.BuildImage, Command: []string{"sh", "-c", buildkitScript},
		Env:             []corev1.EnvVar{{Name: "BUILDKIT_ADDR", Value: addr}},
		SecurityContext: &corev1.SecurityContext{Privileged: ptr(false), AllowPrivilegeEscalation: ptr(false), Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}}}
	out, err := k.mantener(ctx, "buildkit", "", "", c, nil, 3*time.Minute)
	if err != nil {
		return UsoBuildkit{}, err
	}
	return leerUsoBuildkit(out)
}

var tamanoBuildkit = regexp.MustCompile(`^([0-9.]+)([kKMGTP]?)(i?)B$`)

// leerUsoBuildkit reads the totals at the end of buildctl du ("15.91GB").
func leerUsoBuildkit(out string) (UsoBuildkit, error) {
	var u UsoBuildkit
	lineas, fin := campos(out)
	total := false
	for _, f := range lineas {
		que, v, ok := strings.Cut(strings.Join(f, " "), ":")
		m := tamanoBuildkit.FindStringSubmatch(strings.TrimSpace(v))
		if !ok || m == nil {
			continue
		}
		n, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			continue
		}
		base := 1000.0
		if m[3] == "i" {
			base = 1024
		}
		if m[2] != "" {
			n *= math.Pow(base, float64(1+strings.Index("KMGTP", strings.ToUpper(m[2]))))
		}
		switch que {
		case "Total":
			u.Total, total = int64(n), true
		case "Reclaimable":
			u.Recuperable = int64(n)
		}
	}
	if !fin || !total {
		return u, errors.New("BuildKit did not say what its cache holds")
	}
	return u, nil
}

// Motivos are why a node takes no steps, or not all of them.
type Motivos struct {
	// Fuera are the nodes set to take no runs, SinPruebas those whose drawer
	// turned tests off, Ocupados the ones too full now.
	Fuera, Ocupados []string
	SinPruebas      func(nodo string) bool
	Disco           func(nodo string) (float64, bool)
}

// De are node n's reasons, in the taquilla's own words (the step's wait
// says the same ones): offline, cordoned, excluded, taint, pressure and
// disk (these last two, on a node «a ratos», only for steps with a cache),
// tests (its drawer) and busy.
func (m Motivos) De(n corev1.Node) []string {
	out := []string{}
	pon := func(si bool, que string) {
		if si {
			out = append(out, que)
		}
	}
	pon(!nodoListo(n), "offline")
	pon(n.Spec.Unschedulable, "cordoned")
	pon(slices.Contains(m.Fuera, n.Name) || n.Labels[LabelConstruye] == SinCI, "excluded")
	ratos := n.Labels[TaintARatos] == "true"
	pon(slices.ContainsFunc(n.Spec.Taints, func(t corev1.Taint) bool {
		return t.Effect != corev1.TaintEffectPreferNoSchedule && t.Key != TaintARatos && !strings.HasPrefix(t.Key, "node.kubernetes.io/")
	}), "taint")
	pon(presionDisco(n), "pressure")
	if ratos {
		pon(m.SinPruebas != nil && m.SinPruebas(n.Name), "tests")
		if m.Disco != nil {
			l, ok := m.Disco(n.Name)
			pon(ok && l < DiscoMinimo, "disk")
		}
	}
	pon(slices.Contains(m.Ocupados, n.Name), "busy")
	return out
}
