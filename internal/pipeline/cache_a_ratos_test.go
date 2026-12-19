package pipeline

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

// A test with a cache goes to the node «a ratos» with the most room, its
// cache a folder of that node's disk; a node off, full, or whose drawer
// turned tests off is passed over, and with none it stays as it was.
func TestCacheARatos(t *testing.T) {
	nodo := func(name string, ready bool, cpu string) *corev1.Node {
		st := corev1.ConditionFalse
		if ready {
			st = corev1.ConditionTrue
		}
		return &corev1.Node{
			ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{TaintARatos: "true", "kubernetes.io/arch": archPrincipal}},
			Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: st}},
				Allocatable: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(cpu), corev1.ResourceMemory: resource.MustParse("8Gi")}},
		}
	}
	ocupa := func(name, node, cpu string) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "otro"}, Spec: corev1.PodSpec{NodeName: node,
			Containers: []corev1.Container{{Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(cpu)}}}}}}
	}
	cs := fake.NewSimpleClientset(
		nodo("desktop-node", true, "4"), nodo("laptop-node", true, "4"), nodo("apagado", false, "16"), nodo("chico", true, "1"),
		ocupa("modelo", "desktop-node", "2500m"), // the desktop has 1.5 CPU left, the laptop 4
	)
	ajustes := map[string]AjustesARatos{}
	k := &KubeExecutor{Client: cs, Namespace: "builds", ARatos: func(n string) AjustesARatos { return ajustes[n] }}
	step := Step{App: "tienda", ID: "web:test", Kind: KindTest, Cache: true}
	pod := func() *corev1.Pod {
		return &corev1.Pod{Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Image: "node:22", Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("2"), corev1.ResourceMemory: resource.MustParse("1Gi")}}}},
			Volumes:    []corev1.Volume{{Name: "cache", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: cacheName(step)}}}},
		}}
	}
	ctx := context.Background()
	p := pod()
	if n := k.cacheARatos(ctx, p, step, nil); n != "laptop-node" {
		t.Fatalf("the node with room: %q", n)
	}
	if hp := p.Spec.Volumes[0].HostPath; hp == nil || hp.Path != CacheARatosDir+"/cache-tienda-web" {
		t.Fatalf("its cache: %+v", p.Spec.Volumes[0])
	}
	if len(p.Spec.Tolerations) != 1 || p.Spec.Tolerations[0].Key != TaintARatos {
		t.Fatalf("tolerations: %+v", p.Spec.Tolerations)
	}
	e := p.Spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms[0].MatchExpressions[0]
	if e.Operator != corev1.NodeSelectorOpIn || e.Values[0] != "laptop-node" {
		t.Fatalf("pinned: %+v", e)
	}
	// Another run's test on that node has this cache's folder: in use.
	otro := p.DeepCopy()
	otro.Name, otro.Namespace, otro.Spec.NodeName = "run-9-web-test", "builds", "laptop-node"
	if _, err := cs.CoreV1().Pods("builds").Create(ctx, otro, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if !k.cacheInUse(ctx, "run-10-web-test", step) {
		t.Error("a cache folder in use was taken for free")
	}

	// The laptop's drawer says no tests, and the desktop is too full: none.
	ajustes["laptop-node"] = AjustesARatos{SinPruebas: true}
	if p := pod(); k.cacheARatos(ctx, p, step, nil) != "" || p.Spec.Volumes[0].PersistentVolumeClaim == nil || len(p.Spec.Tolerations) != 0 {
		t.Fatalf("with no node for it, it stays as it was: %+v", p.Spec)
	}
	// A pod that keeps a node out by its own affinity is never pinned
	// there, though that node has the most room: it would ask for that
	// node and not that node at once, and wait for ever.
	ajustes["laptop-node"] = AjustesARatos{}
	fuera := pod()
	evitarNodos(fuera, []string{"laptop-node"})
	if n := k.cacheARatos(ctx, fuera, step, nil); n == "laptop-node" {
		t.Fatalf("pinned to a node its own affinity keeps out: %+v", fuera.Spec.Affinity)
	}
	// A step without a cache is not this function's.
	if k.cacheARatos(ctx, pod(), Step{Kind: KindTest}, nil) != "" {
		t.Error("a step without a cache")
	}
}

// A node «a ratos» whose disk is nearly full (the kubelet's DiskPressure,
// or under DiscoMinimo free at the last measure) keeps no cache, though it
// has the most room; the test placed there cleans the old caches first.
func TestCacheARatosDisco(t *testing.T) {
	nodo := func(name, cpu string, presion bool) *corev1.Node {
		disco := corev1.ConditionFalse
		if presion {
			disco = corev1.ConditionTrue
		}
		return &corev1.Node{
			ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{TaintARatos: "true", "kubernetes.io/arch": archPrincipal}},
			Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}, {Type: corev1.NodeDiskPressure, Status: disco}},
				Allocatable: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(cpu), corev1.ResourceMemory: resource.MustParse("8Gi")}},
		}
	}
	cs := fake.NewSimpleClientset(nodo("presion", "16", true), nodo("lleno", "12", false), nodo("bueno", "4", false), nodo("sin-medir", "3", false))
	discos := map[string]float64{"lleno": 0.10, "bueno": 0.40}
	k := &KubeExecutor{Client: cs, Namespace: "builds", GitImage: "alpine/git:2.45.2", Disco: func(n string) (float64, bool) {
		l, ok := discos[n]
		return l, ok
	}}
	step := Step{App: "tienda", ID: "web:test", Kind: KindTest, Cache: true}
	pod := func() *corev1.Pod {
		return &corev1.Pod{Spec: corev1.PodSpec{
			InitContainers: []corev1.Container{{Name: "clone"}},
			Containers:     []corev1.Container{{Image: "node:22", Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("2"), corev1.ResourceMemory: resource.MustParse("1Gi")}}}},
			Volumes:        []corev1.Volume{{Name: "cache", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: cacheName(step)}}}},
		}}
	}
	ctx := context.Background()
	p := pod()
	f, err := k.mirar(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n := k.cacheARatos(ctx, p, step, f); n != "bueno" {
		t.Fatalf("the node with disk: %q", n)
	}
	if f.motivos["presion"] != "pressure" || f.motivos["lleno"] != "disk" {
		t.Fatalf("disk exclusions: %v", f.motivos)
	}
	if len(p.Spec.InitContainers) != 2 || p.Spec.InitContainers[0].Name != "limpiar-caches" || p.Spec.InitContainers[1].Name != "clone" {
		t.Fatalf("the cleaning goes first: %+v", p.Spec.InitContainers)
	}
	var raiz *corev1.Volume
	for i, v := range p.Spec.Volumes {
		if v.Name == "caches-a-ratos" {
			raiz = &p.Spec.Volumes[i]
		}
	}
	if raiz == nil || raiz.HostPath == nil || raiz.HostPath.Path != CacheARatosDir {
		t.Fatalf("the caches' folder: %+v", p.Spec.Volumes)
	}
	// With no measure at all (no METRICS_URL), only DiskPressure counts.
	k.Disco = nil
	if n := k.cacheARatos(ctx, pod(), step, nil); n != "lleno" {
		t.Fatalf("without a measure: %q", n)
	}
}

// The cleaning touches the test's own folder and removes the others no
// test used in cacheARatosDias days, never a file beside them.
func TestLimpiarCaches(t *testing.T) {
	if _, err := exec.LookPath("find"); err != nil {
		t.Skip("no find")
	}
	dir := t.TempDir()
	viejo := time.Now().AddDate(0, 0, -(cacheARatosDias + 2))
	for _, d := range []string{"cache-tienda-web", "cache-vieja", "cache-reciente"} {
		if err := os.MkdirAll(filepath.Join(dir, d, "node_modules"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "nota"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"cache-tienda-web", "cache-vieja", "nota"} {
		if err := os.Chtimes(filepath.Join(dir, d), viejo, viejo); err != nil {
			t.Fatal(err)
		}
	}
	c := (&KubeExecutor{}).limpiarCaches(Step{App: "tienda", ID: "web:test"})
	cmd := exec.Command("sh", "-c", strings.ReplaceAll(c.Command[2], "/caches", dir))
	for _, e := range c.Env {
		cmd.Env = append(cmd.Env, e.Name+"="+e.Value)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	quedan := map[string]bool{}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		quedan[e.Name()] = true
	}
	if !quedan["cache-tienda-web"] || !quedan["cache-reciente"] || !quedan["nota"] || quedan["cache-vieja"] {
		t.Fatalf("left: %v", quedan)
	}
}
