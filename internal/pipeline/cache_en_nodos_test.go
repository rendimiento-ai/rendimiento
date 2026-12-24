package pipeline

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func podConCache(step Step, cpu string) *corev1.Pod {
	p := podTaq(cpu)
	p.Spec.Volumes = []corev1.Volume{{Name: "cache", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: cacheName(step)}}}}
	return p
}

// With CacheEnNodos a step goes first to the node that has its cache, though
// another has more room; with that one full, to another, without waiting; and
// a node that asks to be left alone is the last one.
func TestCacheEnNodosPrefiereLaTibia(t *testing.T) {
	aparte := nodoTaq("aparte", "16", corev1.Taint{Key: "solo-ia", Effect: corev1.TaintEffectPreferNoSchedule})
	cs := fake.NewSimpleClientset(nodoTaq("amplio", "8"), nodoTaq("tibio", "3"), nodoTaq("medio", "4"), aparte,
		nodoTaq("cerrado", "32", corev1.Taint{Key: "base", Effect: corev1.TaintEffectNoSchedule}))
	k := &KubeExecutor{Client: cs, Namespace: "builds", CacheEnNodos: true}
	step := Step{App: "tienda", ID: "web:test", Kind: KindTest, Cache: true}
	ctx := context.Background()
	orden := func() string {
		f, err := k.mirar(ctx)
		if err != nil {
			t.Fatal(err)
		}
		cabe, espera := k.nodosDeCache(ctx, podConCache(step, "2"), step, f)
		if !espera {
			t.Error("a node of the cluster could take it: worth waiting for")
		}
		return strings.Join(cabe, " ")
	}
	if got := orden(); got != "amplio medio tibio aparte" {
		t.Fatalf("with no cache known, by room: %s", got)
	}
	// What the maintenance measured, and what this process saw, count alike.
	k.Tibias = func(c string) map[string]time.Time {
		if c != cacheName(step) {
			t.Errorf("asked about %q", c)
		}
		return map[string]time.Time{"tibio": time.Now().Add(-time.Hour)}
	}
	if got := orden(); got != "tibio amplio medio aparte" {
		t.Fatalf("the node that has its cache goes first: %s", got)
	}
	k.Tibias = nil
	k.vioCache(cacheName(step), "medio")
	if got := orden(); got != "medio amplio tibio aparte" {
		t.Fatalf("what this process saw: %s", got)
	}
	// A second try does not go back for the cache to where the first failed.
	otra := step
	otra.mejorNo = "medio"
	f0, _ := k.mirar(ctx)
	if cabe, _ := k.nodosDeCache(ctx, podConCache(otra, "2"), otra, f0); cabe[0] != "amplio" {
		t.Fatalf("a second try: %v", cabe)
	}
	// Full disk: that node is passed over, its cache and all.
	k.Disco = func(n string) (float64, bool) { return map[string]float64{"medio": 0.1}[n], n == "medio" }
	if got := orden(); got != "amplio tibio aparte" {
		t.Fatalf("a full disk: %s", got)
	}
	// Without the setting only the nodes «a ratos» keep caches, as before.
	k.CacheEnNodos = false
	f, _ := k.mirar(ctx)
	if cabe, espera := k.nodosDeCache(ctx, podConCache(step, "2"), step, f); len(cabe) != 0 || espera {
		t.Fatalf("off: %v %v", cabe, espera)
	}
}

// With every node busy the step waits in line for one, and does not go with
// a volume; with every disk full it goes with its volume.
func TestCacheEnNodosEspera(t *testing.T) {
	antes := taquillaMira
	taquillaMira = 20 * time.Millisecond
	t.Cleanup(func() { taquillaMira = antes })
	ocupa := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "otro", Namespace: "x"}, Spec: corev1.PodSpec{NodeName: "uno",
		Containers: []corev1.Container{{Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("3")}}}}}}
	cs := fake.NewSimpleClientset(nodoTaq("uno", "4"), ocupa)
	k := &KubeExecutor{Client: cs, Namespace: "builds", CacheEnNodos: true}
	step := Step{App: "tienda", ID: "web:test", Kind: KindTest, Cache: true}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pod := podConCache(step, "2")
	alt := func(f *foto, toca func(string) bool) (*corev1.Pod, string, bool) {
		cabe, espera := k.nodosDeCache(ctx, pod, step, f)
		for _, n := range cabe {
			if toca(n) {
				p := pod.DeepCopy()
				k.ponerCache(p, step, n)
				return p, n, false
			}
		}
		return nil, "", espera
	}
	type fin struct {
		p *corev1.Pod
		n string
	}
	ch := make(chan fin, 1)
	go func() {
		p, n, lib, _ := k.colocar(ctx, io.Discard, "run-1-web-test", pod, alt)
		lib()
		ch <- fin{p, n}
	}()
	select {
	case r := <-ch:
		t.Fatalf("it did not wait: %q", r.n)
	case <-time.After(200 * time.Millisecond):
	}
	if err := cs.CoreV1().Pods("x").Delete(ctx, "otro", metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	if r := <-ch; r.n != "uno" || r.p.Spec.Volumes[0].HostPath == nil {
		t.Fatalf("its turn: %q %+v", r.n, r.p.Spec.Volumes)
	}
	k.Disco = func(string) (float64, bool) { return 0.05, true }
	p, n, lib, err := k.colocar(ctx, io.Discard, "run-2-web-test", pod, alt)
	if err != nil {
		t.Fatal(err)
	}
	defer lib()
	if n != "uno" || p.Spec.Volumes[0].PersistentVolumeClaim == nil {
		t.Fatalf("with no disk for it, its volume: %q %+v", n, p.Spec.Volumes)
	}
}

// Which nodes keep caches on their disk: those «a ratos» always; the rest
// with the setting, but for the ones that take no steps.
func TestGuardaCaches(t *testing.T) {
	aRatos := nodoTaq("a", "4", corev1.Taint{Key: TaintARatos, Effect: corev1.TaintEffectNoSchedule})
	aRatos.Labels = map[string]string{TaintARatos: "true"}
	no := nodoTaq("no", "4")
	no.Labels = map[string]string{LabelConstruye: "no"}
	for _, c := range []struct {
		n           *corev1.Node
		sin, conEso bool
	}{
		{aRatos, true, true},
		{nodoTaq("b", "4"), false, true},
		{nodoTaq("caido", "4", corev1.Taint{Key: "node.kubernetes.io/unreachable", Effect: corev1.TaintEffectNoExecute}), false, true},
		{nodoTaq("base", "4", corev1.Taint{Key: "node-role.kubernetes.io/control-plane", Effect: corev1.TaintEffectNoSchedule}), false, false},
		{no, false, false},
	} {
		if got := (&KubeExecutor{}).GuardaCaches(*c.n); got != c.sin {
			t.Errorf("%s without the setting: %v", c.n.Name, got)
		}
		if got := (&KubeExecutor{CacheEnNodos: true}).GuardaCaches(*c.n); got != c.conEso {
			t.Errorf("%s with the setting: %v", c.n.Name, got)
		}
	}
}
