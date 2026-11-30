package pipeline

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

// An image whose favourite daemon is on a node that takes no runs builds on
// another one; with every daemon's node off, the pool is used as it is.
func TestBuildkitSkipsNodesOff(t *testing.T) {
	daemon := func(name, node string) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "devops-tools"}, Spec: corev1.PodSpec{NodeName: node}}
	}
	cs := fake.NewSimpleClientset(daemon("buildkitd-0", "nodo-a"), daemon("buildkitd-1", "nodo-b"), daemon("buildkitd-2", "nodo-c"))
	k := &KubeExecutor{Client: cs, BuildkitPool: "buildkitd-pool.devops-tools.svc.cluster.local",
		Resolver: fakeSRV{targets: []string{"buildkitd-0", "buildkitd-1", "buildkitd-2"}}}
	ctx := context.Background()
	node := map[string]string{"buildkitd-0": "nodo-a", "buildkitd-1": "nodo-b", "buildkitd-2": "nodo-c"}
	key := "reg/rendimiento-ai-platform"
	_, fav := k.favorito(ctx, key)
	off := node[fav]
	k.Limits = func() ([]string, int64) { return []string{off}, 0 }
	if _, d := k.favorito(ctx, key); d == fav || d == "" {
		t.Fatalf("with %s off it still builds on %q", off, d)
	}
	k.Limits = func() ([]string, int64) { return []string{"nodo-a", "nodo-b", "nodo-c"}, 0 }
	if _, d := k.favorito(ctx, key); d != fav {
		t.Fatalf("with every node off it should keep the pool and %s, got %q", fav, d)
	}
}

// favorito picks key's daemon and gives its place back at once: the choice
// a build makes when no other is running.
func (k *KubeExecutor) favorito(ctx context.Context, key string) (string, string) {
	addr, d, soltar := k.buildkitFor(ctx, key)
	soltar()
	return addr, d
}

func hostsDe(n int) []string {
	var hs []string
	for i := range n {
		hs = append(hs, fmt.Sprintf("buildkitd-%d.buildkitd-pool.devops-tools.svc.cluster.local", i))
	}
	return hs
}

func imagenesPrueba(n int) []string {
	var ks []string
	for i := range n {
		ks = append(ks, fmt.Sprintf("registry.example.lan/app-%d", i))
	}
	return ks
}

// hrwSimple is the choice before bounded loads: the highest score.
func hrwSimple(hosts []string, key string) int {
	best := 0
	for i, h := range hosts {
		if hrw(h, key) > hrw(hosts[best], key) {
			best = i
		}
	}
	return best
}

func techo(c float64, n, d int) int { return int(math.Ceil(c * float64(n) / float64(d))) }

// With N builds active no daemon has more than ⌈c·N/D⌉, whatever starts
// and ends in between; and up to D builds (D ≤ 5) never share a daemon.
func TestBuildkitCargaAcotada(t *testing.T) {
	c := float64(cargaNum) / float64(cargaDen)
	rnd := rand.New(rand.NewPCG(63, 1))
	keys := imagenesPrueba(22)
	for d := 1; d <= 6; d++ {
		hosts := hostsDe(d)
		// Only starts: every daemon within the bound after each one.
		carga := map[string]int{}
		for n := 1; n <= 40; n++ {
			carga[hosts[escogerAcotado(hosts, keys[rnd.IntN(len(keys))], carga)]]++
			for _, h := range hosts {
				if carga[h] > techo(c, n, d) {
					t.Fatalf("D=%d N=%d: %s has %d > ⌈c·N/D⌉=%d", d, n, h, carga[h], techo(c, n, d))
				}
			}
			if d <= 5 && n <= d && slices.Max(mapValues(carga)) > 1 {
				t.Fatalf("D=%d: %d builds share a daemon: %v", d, n, carga)
			}
		}
		// Starts and ends at random: the daemon that takes one stays within it.
		carga = map[string]int{}
		var activos []string
		for range 2000 {
			if len(activos) > 0 && rnd.IntN(3) == 0 {
				j := rnd.IntN(len(activos))
				carga[activos[j]]--
				activos = slices.Delete(activos, j, j+1)
				continue
			}
			h := hosts[escogerAcotado(hosts, keys[rnd.IntN(len(keys))], carga)]
			carga[h]++
			activos = append(activos, h)
			if n := len(activos); carga[h] > techo(c, n, d) {
				t.Fatalf("D=%d N=%d: %s took one to %d > %d", d, n, h, carga[h], techo(c, n, d))
			}
		}
	}
}

func mapValues(m map[string]int) []int {
	out := []int{0}
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// Without load each image goes to its favourite of plain rendezvous
// hashing, and taking a daemon away moves only its own images.
func TestBuildkitHRWEstable(t *testing.T) {
	keys := imagenesPrueba(22)
	for d := 2; d <= 5; d++ {
		hosts := hostsDe(d)
		antes := map[string]string{}
		for _, key := range keys {
			i := escogerAcotado(hosts, key, map[string]int{})
			if i != hrwSimple(hosts, key) {
				t.Fatalf("D=%d %s: %s, not its favourite %s", d, key, hosts[i], hosts[hrwSimple(hosts, key)])
			}
			antes[key] = hosts[i]
		}
		for quitar := range hosts {
			menos := slices.Delete(slices.Clone(hosts), quitar, quitar+1)
			for _, key := range keys {
				ahora := menos[escogerAcotado(menos, key, nil)]
				if antes[key] != hosts[quitar] && ahora != antes[key] {
					t.Errorf("D=%d without %s: %s moved from %s to %s", d, hosts[quitar], key, antes[key], ahora)
				}
			}
		}
	}
}

// Two builds of images with the same favourite go to two daemons; once
// they end (soltar, once or twice) the favourite takes the next again and
// no load is left.
func TestBuildkitSoltar(t *testing.T) {
	all := []string{"buildkitd-0", "buildkitd-1", "buildkitd-2"}
	k := &KubeExecutor{BuildkitPool: "buildkitd-pool.devops-tools.svc.cluster.local", Resolver: fakeSRV{targets: all}}
	ctx := context.Background()
	key := "registry.example.lan/shop-api"
	_, fav := k.favorito(ctx, key)
	_, d1, s1 := k.buildkitFor(ctx, key)
	_, d2, s2 := k.buildkitFor(ctx, key)
	if d1 != fav || d2 == fav || d2 == "" {
		t.Fatalf("two builds of %s: %s and %s (favourite %s)", key, d1, d2, fav)
	}
	s1()
	s1()
	if _, d, s3 := k.buildkitFor(ctx, key); d != fav {
		t.Fatalf("after the first ended the next went to %s, not %s", d, fav)
	} else {
		s3()
	}
	s2()
	if len(k.carga) != 0 {
		t.Fatalf("load left after every build ended: %v", k.carga)
	}
	// Without a pool, soltar does nothing.
	_, _, s := (&KubeExecutor{BuildkitAddr: "tcp://single:1234"}).buildkitFor(ctx, key)
	s()
}
