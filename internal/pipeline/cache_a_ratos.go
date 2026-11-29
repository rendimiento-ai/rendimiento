package pipeline

import (
	"context"
	"path"
	"sort"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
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

// cacheARatos moves a test's or task's pod with a cache to a node «a ratos»
// that is ready, takes tests, has its images' architecture and has room
// for it now: its cache becomes that node's folder, and it is pinned there.
// It says which node ("" when none fits: the pod is left as it was).
func (k *KubeExecutor) cacheARatos(ctx context.Context, pod *corev1.Pod, step Step) string {
	if k.Client == nil || !step.Cache {
		return ""
	}
	off := append(k.nodesOff(), step.evitar...)
	var cabe []candidato
	for _, n := range k.nodosARatos(ctx) {
		if n.Spec.Unschedulable || !nodoListo(n) || k.ajustesDe(n.Name).SinPruebas || slicesContains(off, n.Name) {
			continue
		}
		if a := n.Labels["kubernetes.io/arch"]; a != archPrincipal && !k.imagenesDe(ctx, pod, a) {
			continue
		}
		if libre, ok := k.lugarEn(ctx, n, pod); ok {
			cabe = append(cabe, candidato{n.Name, libre})
		}
	}
	if len(cabe) == 0 {
		return ""
	}
	// The one with the most room.
	sort.Slice(cabe, func(i, j int) bool { return cabe[i].libre > cabe[j].libre })
	nodo := cabe[0].nodo
	for i, v := range pod.Spec.Volumes {
		if v.Name == "cache" {
			pod.Spec.Volumes[i].VolumeSource = corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{
				Path: path.Join(CacheARatosDir, cacheName(step)), Type: ptr(corev1.HostPathDirectoryOrCreate)}}
		}
	}
	pod.Spec.Tolerations = append(pod.Spec.Tolerations, corev1.Toleration{Key: TaintARatos, Operator: corev1.TolerationOpExists, Effect: corev1.TaintEffectNoSchedule})
	fijarNodo(pod, nodo)
	return nodo
}

type candidato struct {
	nodo  string
	libre int64 // milli-CPU left after this pod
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

// lugarEn says whether the node has room now for the pod's requests (CPU
// and memory, as the scheduler counts them), and how much CPU is left.
func (k *KubeExecutor) lugarEn(ctx context.Context, n corev1.Node, pod *corev1.Pod) (int64, bool) {
	pods, err := k.Client.CoreV1().Pods("").List(ctx, metav1.ListOptions{FieldSelector: "spec.nodeName=" + n.Name})
	if err != nil {
		return 0, false
	}
	cpu, mem := n.Status.Allocatable.Cpu().MilliValue(), n.Status.Allocatable.Memory().Value()
	for _, p := range pods.Items {
		if p.Spec.NodeName != n.Name || p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed {
			continue
		}
		c, m := pide(&p)
		cpu, mem = cpu-c, mem-m
	}
	c, m := pide(pod)
	return cpu - c, cpu >= c && mem >= m
}

// pide is what a pod asks for: its containers and its sidecars (init
// containers that keep running) together, or its largest init container
// when that is more.
func pide(p *corev1.Pod) (int64, int64) {
	var cpu, mem, initCPU, initMem int64
	suma := func(r corev1.ResourceList) (int64, int64) {
		c, m := r[corev1.ResourceCPU], r[corev1.ResourceMemory]
		return c.MilliValue(), m.Value()
	}
	for _, c := range p.Spec.Containers {
		a, b := suma(c.Resources.Requests)
		cpu, mem = cpu+a, mem+b
	}
	for _, c := range p.Spec.InitContainers {
		a, b := suma(c.Resources.Requests)
		if c.RestartPolicy != nil && *c.RestartPolicy == corev1.ContainerRestartPolicyAlways {
			cpu, mem = cpu+a, mem+b
			continue
		}
		initCPU, initMem = max(initCPU, a), max(initMem, b)
	}
	return max(cpu, initCPU), max(mem, initMem)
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
