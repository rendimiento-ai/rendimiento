package pipeline

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

// Only the names cacheName makes are a CI cache's: never a path, a hidden
// folder or someone else's.
func TestEsCacheCI(t *testing.T) {
	for _, s := range []Step{{App: "tienda", ID: "web:test"}, {App: "tienda", ID: "web:test", CacheSlot: 3}, {App: strings.Repeat("larga", 20), ID: "api:test"}, {App: "Ñandú X", ID: "tarea"}} {
		if n := cacheName(s); !EsCacheCI(n) {
			t.Errorf("%q is a CI cache's name", n)
		}
	}
	for _, n := range []string{"", "cache", "cache-", "cache-a-", "cache-../etc", "cache-a/b", "..", "/", "otra", "Cache-a", "cache-a b", "cache-a\n", "cache-a:1", ".borrando-x-cache-a", "cache-" + strings.Repeat("a", 60), "sandbox-cache-tienda"} {
		if EsCacheCI(n) {
			t.Errorf("%q is not a CI cache's name", n)
		}
	}
	if n := CacheNames("tienda", "web:test"); len(n) != MaxCaches || n[0] != "cache-tienda-web" || n[1] != cacheName(Step{App: "tienda", ID: "web:test", CacheSlot: 1}) {
		t.Errorf("names: %v", n)
	}
}

// carpetaDePrueba is a node's folder with a bit of everything, beside things
// that are not its own.
func carpetaDePrueba(t *testing.T) (raiz, fuera string) {
	t.Helper()
	dir := t.TempDir()
	raiz, fuera = filepath.Join(dir, "caches"), filepath.Join(dir, "fuera")
	escribe := func(p string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, 20<<10), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	escribe(filepath.Join(fuera, "valioso"))
	for i, n := range []string{"cache-vieja-web", "cache-media-web", "cache-nueva-web"} {
		escribe(filepath.Join(raiz, n, "go-build", "f"))
		if i == 0 {
			// Links inside a cache, to a folder and a file that are not its own.
			for de, a := range map[string]string{"carpeta": fuera, "archivo": filepath.Join(fuera, "valioso")} {
				if err := os.Symlink(a, filepath.Join(raiz, n, de)); err != nil {
					t.Fatal(err)
				}
			}
		}
		at := time.Unix(int64(1000*(i+1)), 0)
		if err := os.Chtimes(filepath.Join(raiz, n), at, at); err != nil {
			t.Fatal(err)
		}
	}
	escribe(filepath.Join(raiz, "otra-cosa", "valioso"))
	escribe(filepath.Join(raiz, "con espacio", "valioso"))
	escribe(filepath.Join(raiz, ".oculta", "valioso"))
	escribe(filepath.Join(raiz, ".borrando-abcde-cache-resto-web", "f"))
	// A link with a CI cache's name.
	if err := os.Symlink(fuera, filepath.Join(raiz, "cache-enlace-web")); err != nil {
		t.Fatal(err)
	}
	return raiz, fuera
}

func correrCaches(t *testing.T, script, raiz string, meta int64, args ...string) string {
	t.Helper()
	cmd := exec.Command("sh", append([]string{"-c", script, "caches"}, args...)...)
	cmd.Env = append(os.Environ(), "RAIZ="+raiz, "ID=f0f0f", "META="+strconv.FormatInt(meta, 10))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return string(out)
}

func existe(t *testing.T, p string) bool {
	t.Helper()
	_, err := os.Lstat(p)
	return err == nil
}

// The measure sees each CI cache with its size and its date, counts what is
// not one without naming it, and changes nothing.
func TestMedirCachesScript(t *testing.T) {
	raiz, _ := carpetaDePrueba(t)
	m, err := leerMedida(correrCaches(t, medirScript, raiz, 0))
	if err != nil {
		t.Fatal(err)
	}
	var nombres []string
	for _, c := range m.Carpetas {
		nombres = append(nombres, c.Nombre)
		if c.Bytes < 20<<10 {
			t.Errorf("%s: %d bytes", c.Nombre, c.Bytes)
		}
	}
	slices.Sort(nombres)
	if !slices.Equal(nombres, []string{"cache-media-web", "cache-nueva-web", "cache-vieja-web"}) {
		t.Fatalf("caches: %v", nombres)
	}
	if i := slices.IndexFunc(m.Carpetas, func(c CarpetaCache) bool { return c.Nombre == "cache-media-web" }); !m.Carpetas[i].Usada.Equal(time.Unix(2000, 0)) {
		t.Errorf("last used: %v", m.Carpetas[i].Usada)
	}
	if m.Ajenas != 4 || m.Restos < 20<<10 || m.Total <= m.Libre || m.Libre <= 0 {
		t.Errorf("measure: %+v", m)
	}
	if _, err := leerMedida("disco-ahora\t100\t50\ncache\tcache-a\t1\t1\n"); err == nil {
		t.Error("a measure cut short was taken as whole")
	}
	if m, _ := leerMedida("disco-ahora\t100\t50\ncache\t../etc\t1\t1\nfin\n"); len(m.Carpetas) != 0 {
		t.Errorf("a name that is not a cache's got in: %v", m.Carpetas)
	}
}

// The cleaning removes the caches it is told to and what an earlier one
// left, and nothing else: not through a link, not a path, not a cache used
// since, not once the target is reached.
func TestLimpiarCachesScript(t *testing.T) {
	raiz, fuera := carpetaDePrueba(t)
	out := correrCaches(t, limpiarScript, raiz, 0, "cache-vieja-web:1000", "cache-media-web:1999", "cache-enlace-web:9999999999", "../fuera:9999999999",
		fuera+":9999999999", "otra-cosa:9999999999", ".oculta:9999999999", "cache-no-hay:1", ".:9999999999", "..:9999999999", "*:9999999999")
	for _, quiere := range []string{"cache-vieja-web\tborrada", "cache-media-web\tusada", "cache-enlace-web\tno-esta", "cache-no-hay\tno-esta"} {
		if !strings.Contains(out, "cache\t"+quiere+"\n") {
			t.Errorf("missing %q in:\n%s", quiere, out)
		}
	}
	if n := strings.Count(out, "cache\t?\tnombre\n"); n != 7 {
		t.Errorf("%d names refused, want 7:\n%s", n, out)
	}
	for _, p := range []string{"cache-media-web/go-build/f", "cache-nueva-web/go-build/f", "cache-enlace-web", "otra-cosa/valioso", "con espacio/valioso", ".oculta/valioso", "../fuera/valioso"} {
		if !existe(t, filepath.Join(raiz, p)) {
			t.Errorf("%s was removed", p)
		}
	}
	for _, p := range []string{"cache-vieja-web", ".borrando-abcde-cache-resto-web", ".borrando-f0f0f-cache-vieja-web"} {
		if existe(t, filepath.Join(raiz, p)) {
			t.Errorf("%s is still there", p)
		}
	}
	// One KiB free is reached already: nothing goes.
	if out := correrCaches(t, limpiarScript, raiz, 1, "cache-nueva-web:3000"); !strings.Contains(out, "cache-nueva-web\tmeta") || !existe(t, filepath.Join(raiz, "cache-nueva-web")) {
		t.Errorf("removed past the target:\n%s", out)
	}
}

// clusterDeCaches is a fake cluster whose maintenance pods end at once with
// what dice says; it keeps the pods made.
func clusterDeCaches(dice func(p *corev1.Pod) (string, corev1.PodPhase), objs ...runtime.Object) (*KubeExecutor, *[]*corev1.Pod) {
	cs := fake.NewSimpleClientset(objs...)
	hechos := &[]*corev1.Pod{}
	dicho := map[string]string{}
	cs.PrependReactor("create", "pods", func(a ktesting.Action) (bool, runtime.Object, error) {
		p := a.(ktesting.CreateAction).GetObject().(*corev1.Pod)
		*hechos = append(*hechos, p.DeepCopy())
		dicho[p.Name], p.Status.Phase = dice(p)
		return false, nil, nil
	})
	k := &KubeExecutor{Client: cs, Namespace: "caches-nodos", logFuente: func(_ context.Context, pod, _ string, _ bool) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(dicho[pod])), nil
	}}
	return k, hechos
}

func motivoDe(r Limpieza, nombre string) string {
	for _, c := range r.Caches {
		if c.Nombre == nombre {
			return c.Motivo
		}
	}
	return ""
}

// A cache a step has (picked by this process, or in a pod of another) is
// never sent to the pod that removes; the pod reaches one folder, as few
// rights as it needs, and no step may pick a cache while it goes.
func TestLimpiarCachesProtege(t *testing.T) {
	conCache := func(name, cache string, phase corev1.PodPhase) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "caches-nodos"}, Status: corev1.PodStatus{Phase: phase},
			Spec: corev1.PodSpec{Volumes: []corev1.Volume{{Name: "cache", VolumeSource: corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{Path: CacheARatosDir + "/" + cache}}}}}}
	}
	k, hechos := clusterDeCaches(func(*corev1.Pod) (string, corev1.PodPhase) {
		return "disco-antes\t1000\t100\ncache\tcache-libre-web\tborrada\ndisco-despues\t1000\t300\nfin\n", corev1.PodSucceeded
	}, conCache("run-1", "cache-montada-web", corev1.PodRunning), conCache("run-2", "cache-espera-web", corev1.PodPending), conCache("run-3", "cache-libre-web", corev1.PodSucceeded))
	libreEnMedio, dijo := true, k.logFuente
	k.logFuente = func(ctx context.Context, pod, c string, follow bool) (io.ReadCloser, error) {
		_, libreEnMedio = k.freeCache(ctx, "run-9", Step{App: "libre", ID: "web:test"}, 1)
		return dijo(ctx, pod, c, follow)
	}
	if !k.apartarCache("cache-apartada-web", "run-4") {
		t.Fatal("could not set it aside")
	}
	var caches []CarpetaCache
	for _, n := range []string{"cache-montada-web", "cache-espera-web", "cache-apartada-web", "cache-libre-web", "../etc"} {
		caches = append(caches, CarpetaCache{Nombre: n, Bytes: 7, Usada: time.Unix(50, 0)})
	}
	r, err := k.LimpiarCaches(context.Background(), "desktop-node", caches, 0)
	if err != nil {
		t.Fatal(err)
	}
	for n, quiere := range map[string]string{"cache-montada-web": CacheEnUso, "cache-espera-web": CacheEnUso, "cache-apartada-web": CacheEnUso, "cache-libre-web": CacheBorrada, "../etc": CacheNombre} {
		if got := motivoDe(r, n); got != quiere {
			t.Errorf("%s: %q, want %q", n, got, quiere)
		}
	}
	if r.Antes != 100<<10 || r.Despues != 300<<10 {
		t.Errorf("disk: %+v", r)
	}
	if len(*hechos) != 1 {
		t.Fatalf("%d pods", len(*hechos))
	}
	p := (*hechos)[0]
	c := p.Spec.Containers[0]
	if args := c.Command[4:]; !slices.Equal(args, []string{"cache-libre-web:50"}) {
		t.Errorf("asked to remove %v", args)
	}
	if len(p.Spec.Volumes) != 1 || p.Spec.Volumes[0].HostPath.Path != CacheARatosDir || p.Spec.NodeName != "desktop-node" || *p.Spec.AutomountServiceAccountToken {
		t.Errorf("the pod: %+v", p.Spec)
	}
	if sc := c.SecurityContext; *sc.Privileged || !*sc.ReadOnlyRootFilesystem || !slices.Equal(sc.Capabilities.Drop, []corev1.Capability{"ALL"}) {
		t.Errorf("its rights: %+v", sc)
	}
	if libreEnMedio {
		t.Error("a step picked the cache while it was being removed")
	}
	if _, ok := k.freeCache(context.Background(), "run-9", Step{App: "libre", ID: "web:test"}, 1); !ok {
		t.Error("the cache was not given back")
	}
	if l, _ := k.Client.CoreV1().Pods("caches-nodos").List(context.Background(), metav1.ListOptions{LabelSelector: LabelMantenimiento}); len(l.Items) != 0 {
		t.Error("the maintenance pod was left")
	}
}

// With the cluster not answering which caches are in use, nothing goes; and
// a cleaning pod an earlier process left keeps its caches from the steps
// until it is gone, even before its node takes it.
func TestLimpiarCachesSinSaber(t *testing.T) {
	k, hechos := clusterDeCaches(func(*corev1.Pod) (string, corev1.PodPhase) { return "fin\n", corev1.PodSucceeded })
	k.Client.(*fake.Clientset).PrependReactor("list", "pods", func(ktesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("no answer") })
	if _, err := k.LimpiarCaches(context.Background(), "desktop-node", []CarpetaCache{{Nombre: "cache-a"}}, 0); err == nil || len(*hechos) != 0 {
		t.Fatalf("err %v, %d pods", err, len(*hechos))
	}
	viejo := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "caches-limpiar-viejo", Namespace: "caches-nodos",
		Labels: map[string]string{"app.kubernetes.io/managed-by": "rendimiento", LabelMantenimiento: "limpiar"}, Annotations: map[string]string{anotacionCaches: "cache-otra,cache-tienda-web"}}}
	k, _ = clusterDeCaches(nil, viejo)
	if _, ok := k.freeCache(context.Background(), "run-1", Step{App: "tienda", ID: "web:test"}, 1); ok {
		t.Error("a step took a cache that is being removed")
	}
	if err := k.QuitarMantenedores(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, ok := k.freeCache(context.Background(), "run-1", Step{App: "tienda", ID: "web:test"}, 1); !ok {
		t.Error("still taken after its pod is gone")
	}
}

// A cancelled cleaning takes its pod away and gives the caches back; one
// that ends without saying says so of each cache.
func TestLimpiarCachesCortada(t *testing.T) {
	viejo := mantenerMira
	mantenerMira = 10 * time.Millisecond
	t.Cleanup(func() { mantenerMira = viejo })
	k, _ := clusterDeCaches(func(*corev1.Pod) (string, corev1.PodPhase) { return "", corev1.PodRunning })
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	r, err := k.LimpiarCaches(ctx, "desktop-node", []CarpetaCache{{Nombre: "cache-tienda-web", Bytes: 5}}, 0)
	if err == nil || motivoDe(r, "cache-tienda-web") != CacheSinSenal || r.Caches[0].Bytes != 0 {
		t.Fatalf("%+v (%v)", r, err)
	}
	if l, _ := k.Client.CoreV1().Pods("caches-nodos").List(context.Background(), metav1.ListOptions{}); len(l.Items) != 0 {
		t.Error("its pod was left")
	}
	if !k.apartarCache("cache-tienda-web", "run-1") {
		t.Error("the cache was not given back")
	}
}

func TestUsoBuildkit(t *testing.T) {
	u, err := leerUsoBuildkit("Reclaimable:\t15.91GB\nTotal:\t\t17.5GB\nfin\n")
	if err != nil || u.Recuperable != 15_910_000_000 || u.Total != 17_500_000_000 {
		t.Fatalf("%+v %v", u, err)
	}
	if u, err := leerUsoBuildkit("Reclaimable:\t0B\nTotal:\t4.10kB\nfin\n"); err != nil || u.Recuperable != 0 || u.Total != 4100 {
		t.Fatalf("%+v %v", u, err)
	}
	if _, err := leerUsoBuildkit("error\n"); err == nil {
		t.Fatal("no totals, and no error")
	}
}

func TestMotivosDeNodo(t *testing.T) {
	nodo := func(name string, listo bool, f func(*corev1.Node)) corev1.Node {
		st := corev1.ConditionFalse
		if listo {
			st = corev1.ConditionTrue
		}
		n := corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{}}, Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: st}}}}
		if f != nil {
			f(&n)
		}
		return n
	}
	ratos := func(n *corev1.Node) {
		n.Labels[TaintARatos] = "true"
		n.Spec.Taints = []corev1.Taint{{Key: TaintARatos, Effect: corev1.TaintEffectNoSchedule}}
	}
	m := Motivos{Fuera: []string{"fuera"}, Ocupados: []string{"lleno"}, SinPruebas: func(n string) bool { return n == "sin-pruebas" },
		Disco: func(n string) (float64, bool) { return 0.14, n != "sin-metricas" }}
	for _, c := range []struct {
		n      corev1.Node
		quiere []string
	}{
		{nodo("bien", true, nil), []string{}}, // its disk under the floor matters only where caches are folders
		{nodo("fuera", true, nil), []string{"excluded"}},
		{nodo("lleno", true, nil), []string{"busy"}},
		{nodo("mando", true, func(n *corev1.Node) {
			n.Spec.Taints = []corev1.Taint{{Key: "node-role.kubernetes.io/control-plane", Effect: corev1.TaintEffectNoSchedule}}
		}), []string{"taint"}},
		{nodo("acordonado", true, func(n *corev1.Node) {
			n.Spec.Unschedulable = true
			n.Spec.Taints = []corev1.Taint{{Key: corev1.TaintNodeUnschedulable, Effect: corev1.TaintEffectNoSchedule}}
		}), []string{"cordoned"}},
		{nodo("disco", true, ratos), []string{"disk"}},
		{nodo("sin-metricas", true, ratos), []string{}},
		{nodo("sin-pruebas", false, ratos), []string{"offline", "tests", "disk"}},
	} {
		if got := m.De(c.n); !slices.Equal(got, c.quiere) {
			t.Errorf("%s: %v, want %v", c.n.Name, got, c.quiere)
		}
	}
}
