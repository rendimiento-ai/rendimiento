package pipeline

import (
	"context"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ---- a test's cache on a node «a ratos» (Ruta pendiente 199) ----
//
// A test's cache is a volume (Longhorn's, ReadWriteOnce) the cluster's
// nodes mount; a node «a ratos» has none of it: it is on only sometimes,
// and a volume's replica there would leave it degraded each time it goes
// off. So a test with a cache stayed off those nodes, however idle they
// were. Now, when one is on and has room for it, the test goes there and
// its cache is a folder of that node's own disk (CacheARatosDir), kept
// between runs like the BuildKit daemon's there. When none has room, it
// goes as before, with its volume.

// CacheARatosDir is where the caches of tests live on a node «a ratos».
var CacheARatosDir = "/var/lib/rendimiento-cache"

// cacheARatosWait is how long a test placed on a node «a ratos» waits to
// be scheduled before it goes with its volume instead.
var cacheARatosWait = 2 * time.Minute

// DiscoMinimo is the share of its disk a node «a ratos» keeps free: with
// less (or with the kubelet's DiskPressure), no test's cache goes there.
// A full disk makes the kubelet evict every pod on it, the BuildKit daemon
// included.
const DiscoMinimo = 0.15

// cacheARatosDias is how many days a cache folder on a node «a ratos» is
// kept without a test using it: each test there touches its own and
// removes the others older than that (limpiarCaches).
var cacheARatosDias = 7

// cacheARatos moves a test's or task's pod with a cache to the first node
// of nodosDeCache: its cache becomes that node's folder, and it is pinned
// there. It says which node ("" when none fits: the pod is left as it was).
func (k *KubeExecutor) cacheARatos(ctx context.Context, pod *corev1.Pod, step Step, f *foto) string {
	if k.Client == nil || !step.Cache {
		return ""
	}
	if f == nil {
		var err error
		if f, err = k.mirar(ctx); err != nil {
			return ""
		}
	}
	cabe, _ := k.nodosDeCache(ctx, pod, step, f)
	if len(cabe) == 0 {
		return ""
	}
	k.ponerCache(pod, step, cabe[0])
	return cabe[0]
}

// nodosDeCache are the nodes with room now for a pod whose cache is a
// folder of the node's own disk, the best first: one that has this cache
// already, then a node «a ratos», then the one with the most room, and the
// ones that ask to be left alone (PreferNoSchedule) at the end. Without
// CacheEnNodos only the nodes «a ratos» count. espera says that one of the
// cluster's own could take it once its steps end: better to wait in line
// for it than to go with a volume.
func (k *KubeExecutor) nodosDeCache(ctx context.Context, pod *corev1.Pod, step Step, f *foto) (cabe []string, espera bool) {
	off := append(k.nodesOff(), step.evitar...)
	tibia := map[string]time.Time{}
	if k.CacheEnNodos {
		tibia = k.cachesTibias(cacheName(step))
	}
	var ops []candidato
	f.motivos = map[string]string{}
	c, m := Pide(pod)
	for _, n := range f.nodos {
		aRatos := n.Labels[TaintARatos] == "true"
		if !aRatos && !k.CacheEnNodos {
			continue
		}
		// The pod's own rules count too (afin): a step that keeps a node
		// out (nodes that do not build, a drawer with tests off) pinned
		// there would ask for that node and not that node at once, and
		// wait for ever.
		if n.Spec.Unschedulable || !nodoListo(n) || (!aRatos && !tolera(pod, n)) {
			continue
		}
		if (aRatos && k.ajustesDe(n.Name).SinPruebas) || slicesContains(off, n.Name) || !afin(pod, n) {
			f.motivos[n.Name] = "excluded"
			continue
		}
		if presionDisco(n) {
			f.motivos[n.Name] = "pressure"
			continue
		}
		if k.sinDisco(n.Name) {
			f.motivos[n.Name] = "disk"
			continue
		}
		if a := n.Labels["kubernetes.io/arch"]; a != archPrincipal && a != "" && !k.imagenesDe(ctx, pod, a) {
			f.motivos[n.Name] = "arch"
			continue
		}
		if !aRatos && podriaEn(pod, n) {
			espera = true
		}
		if l := f.libre[n.Name]; l[0] >= c && l[1] >= m {
			_, t := tibia[n.Name]
			t = t && n.Name != step.mejorNo // its first try failed there
			ops = append(ops, candidato{nodo: n.Name, libre: l[0] - c, tibia: t, aRatos: aRatos, aparte: pideQueNo(n), peso: prefiere(pod, n)})
		} else {
			var why []string
			if l[0] < c {
				why = append(why, "cpu")
			}
			if l[1] < m {
				why = append(why, "memory")
			}
			f.motivos[n.Name] = strings.Join(why, "+")
		}
	}
	sort.SliceStable(ops, func(i, j int) bool {
		a, b := ops[i], ops[j]
		switch {
		case a.tibia != b.tibia:
			return a.tibia
		case a.aRatos != b.aRatos:
			return a.aRatos
		case a.peso != b.peso:
			return a.peso > b.peso // busy nodes, and the one a first try failed on, later
		case a.aparte != b.aparte:
			return b.aparte
		}
		return a.libre > b.libre
	})
	for _, o := range ops {
		cabe = append(cabe, o.nodo)
	}
	return cabe, espera
}

// pideQueNo says whether the node asks for pods to go elsewhere when they
// can (a PreferNoSchedule taint).
func pideQueNo(n corev1.Node) bool {
	for _, t := range n.Spec.Taints {
		if t.Effect == corev1.TaintEffectPreferNoSchedule {
			return true
		}
	}
	return false
}

// ponerCache pins the pod to the node, its cache a folder of that node's disk.
func (k *KubeExecutor) ponerCache(pod *corev1.Pod, step Step, nodo string) {
	for i, v := range pod.Spec.Volumes {
		if v.Name == "cache" {
			pod.Spec.Volumes[i].VolumeSource = corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{
				Path: path.Join(CacheARatosDir, cacheName(step)), Type: ptr(corev1.HostPathDirectoryOrCreate)}}
		}
	}
	pod.Spec.InitContainers = append([]corev1.Container{k.limpiarCaches(step)}, pod.Spec.InitContainers...)
	pod.Spec.Volumes = append(pod.Spec.Volumes, corev1.Volume{Name: "caches-a-ratos", VolumeSource: corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{
		Path: CacheARatosDir, Type: ptr(corev1.HostPathDirectoryOrCreate)}}})
	pod.Spec.Tolerations = append(pod.Spec.Tolerations, corev1.Toleration{Key: TaintARatos, Operator: corev1.TolerationOpExists, Effect: corev1.TaintEffectNoSchedule})
	fijarNodo(pod, nodo)
}

// cachesTibias are the nodes known to have this cache's folder, with when a
// step last used it there: what this process saw end, and what the
// maintenance measured (Tibias) before it started.
func (k *KubeExecutor) cachesTibias(cache string) map[string]time.Time {
	r := map[string]time.Time{}
	if k.Tibias != nil {
		for n, t := range k.Tibias(cache) {
			r[n] = t
		}
	}
	k.cacheMu.Lock()
	defer k.cacheMu.Unlock()
	for n, t := range k.cachesVistas[cache] {
		if t.After(r[n]) {
			r[n] = t
		}
	}
	return r
}

// vioCache notes that a step filled this cache on the node.
func (k *KubeExecutor) vioCache(cache, nodo string) {
	k.cacheMu.Lock()
	defer k.cacheMu.Unlock()
	if k.cachesVistas == nil {
		k.cachesVistas = map[string]map[string]time.Time{}
	}
	if k.cachesVistas[cache] == nil {
		k.cachesVistas[cache] = map[string]time.Time{}
	}
	k.cachesVistas[cache][nodo] = time.Now()
}

// limpiarCaches is the first container of a test placed on a node «a
// ratos»: it touches the test's own cache folder (its date is when a test
// last used it) and removes the folders no test has used in
// cacheARatosDias days, so the caches of apps gone or renamed do not fill
// the node's disk. A folder in use was touched when its test started.
func (k *KubeExecutor) limpiarCaches(step Step) corev1.Container {
	return corev1.Container{
		Name:    "limpiar-caches",
		Image:   k.GitImage,
		Command: []string{"sh", "-c", limpiarCachesScript},
		Env: []corev1.EnvVar{{Name: "PROPIA", Value: cacheName(step)},
			{Name: "DIAS", Value: strconv.Itoa(cacheARatosDias)}},
		VolumeMounts: []corev1.VolumeMount{{Name: "caches-a-ratos", MountPath: "/caches"}},
		Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{
			corev1.ResourceCPU: resource.MustParse("10m"), corev1.ResourceMemory: resource.MustParse("16Mi")}},
	}
}

// limpiarCachesScript never fails the step: a folder it cannot remove
// stays for the next test.
const limpiarCachesScript = `mkdir -p "/caches/$PROPIA" && touch "/caches/$PROPIA"
find /caches -mindepth 1 -maxdepth 1 -type d -name 'cache-*' ! -name "$PROPIA" -mtime +"$DIAS" -print -exec rm -rf {} \; 2>&1 || true
exit 0`

// presionDisco says whether the kubelet reports the node's disk nearly full.
func presionDisco(n corev1.Node) bool {
	for _, c := range n.Status.Conditions {
		if c.Type == corev1.NodeDiskPressure {
			return c.Status == corev1.ConditionTrue
		}
	}
	return false
}

// sinDisco says whether the node had less than DiscoMinimo of its disk free
// at the last measure (false when it is not known).
func (k *KubeExecutor) sinDisco(node string) bool {
	if k.Disco == nil {
		return false
	}
	libre, ok := k.Disco(node)
	return ok && libre < DiscoMinimo
}

type candidato struct {
	nodo   string
	libre  int64 // milli-CPU left after this pod
	tibia  bool  // it has the step's cache already
	aRatos bool
	aparte bool  // it asks for pods to go elsewhere when they can
	peso   int32 // what the pod prefers (prefiere)
}

func slicesContains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func nodoListo(n corev1.Node) bool {
	for _, c := range n.Status.Conditions {
		if c.Type == corev1.NodeReady {
			return c.Status == corev1.ConditionTrue
		}
	}
	return false
}

// imagenesDe says whether every image of the pod has arch: only the other
// architecture is asked of the registry (tieneOtra); the cluster's own
// every image has.
func (k *KubeExecutor) imagenesDe(ctx context.Context, pod *corev1.Pod, arch string) bool {
	if arch != archOtra(archPrincipal) {
		return false
	}
	for _, c := range append(append([]corev1.Container{}, pod.Spec.InitContainers...), pod.Spec.Containers...) {
		if !k.tieneOtra(ctx, c.Image) {
			return false
		}
	}
	return true
}

// fijarNodo requires the pod to run on node.
func fijarNodo(pod *corev1.Pod, node string) {
	req := corev1.NodeSelectorRequirement{Key: "kubernetes.io/hostname", Operator: corev1.NodeSelectorOpIn, Values: []string{node}}
	if pod.Spec.Affinity == nil {
		pod.Spec.Affinity = &corev1.Affinity{}
	}
	if pod.Spec.Affinity.NodeAffinity == nil {
		pod.Spec.Affinity.NodeAffinity = &corev1.NodeAffinity{}
	}
	na := pod.Spec.Affinity.NodeAffinity
	if na.RequiredDuringSchedulingIgnoredDuringExecution == nil {
		na.RequiredDuringSchedulingIgnoredDuringExecution = &corev1.NodeSelector{NodeSelectorTerms: []corev1.NodeSelectorTerm{{}}}
	}
	terms := na.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms
	for i := range terms {
		terms[i].MatchExpressions = append(terms[i].MatchExpressions, req)
	}
}

// programado waits up to wait for the pod to have a node; false when it
// still has none.
func (k *KubeExecutor) programado(ctx context.Context, pod string, wait time.Duration) (bool, error) {
	deadline := time.Now().Add(wait)
	for {
		p, err := k.Client.CoreV1().Pods(k.Namespace).Get(ctx, pod, metav1.GetOptions{})
		if err != nil {
			return false, err
		}
		if p.Spec.NodeName != "" {
			return true, nil
		}
		if !time.Now().Before(deadline) {
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// usaCache says whether a pod's cache volume is the step's: its volume, or
// its folder on a node «a ratos».
func usaCache(v corev1.Volume, step Step) bool {
	if v.PersistentVolumeClaim != nil {
		return v.PersistentVolumeClaim.ClaimName == cacheName(step)
	}
	return v.Name == "cache" && v.HostPath != nil && strings.HasSuffix(v.HostPath.Path, "/"+cacheName(step))
}
