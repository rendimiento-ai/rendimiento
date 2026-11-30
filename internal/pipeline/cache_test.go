package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

// A test that goes without its cache gets an empty folder at /cache, and
// keeps its other volumes.
func TestWithoutCache(t *testing.T) {
	pod := &corev1.Pod{Spec: corev1.PodSpec{Volumes: []corev1.Volume{
		{Name: "src", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
		{Name: "cache", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "cache-ai-platform"}}},
	}}}
	withoutCache(pod)
	if v := pod.Spec.Volumes[1]; v.PersistentVolumeClaim != nil || v.EmptyDir == nil {
		t.Fatalf("cache volume %+v", v)
	}
	if pod.Spec.Volumes[0].EmptyDir == nil {
		t.Fatal("the other volume changed")
	}
}

// A test waits for another run's test to let the cache go, up to a limit.
func TestWaitCacheFree(t *testing.T) {
	ctx := context.Background()
	step := Step{ID: "platform:test", App: "ai"}
	other := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "otra", Namespace: "b"},
		Spec: corev1.PodSpec{NodeName: "nodo-b", Volumes: []corev1.Volume{{Name: "cache", VolumeSource: corev1.VolumeSource{
			PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: cacheName(step)}}}}},
		Status: corev1.PodStatus{Phase: corev1.PodRunning}}
	cs := fake.NewSimpleClientset(other)
	k := &KubeExecutor{Client: cs, Namespace: "b"}
	if _, free := k.waitCacheFree(ctx, "esta", step, 1, 0); free {
		t.Fatal("free while another test has it")
	}
	// With a second cache, the test takes that one instead of waiting.
	if slot, free := k.waitCacheFree(ctx, "esta", step, 2, 0); !free || slot != 1 {
		t.Fatalf("second cache: slot %d, free %v", slot, free)
	}
	_ = cs.CoreV1().Pods("b").Delete(ctx, "otra", metav1.DeleteOptions{})
	if slot, free := k.waitCacheFree(ctx, "esta", step, 1, 0); !free || slot != 0 {
		t.Fatal("still in use once the other test is gone")
	}
}

// The first cache keeps the name it always had when it fits; one cut to
// fit, or of another slot, adds a hash of the whole: two long names that
// begin alike, and web's second slot and web-2's first, get volumes of
// their own, all valid names of 63 characters or less.
func TestCacheNameOfSlot(t *testing.T) {
	largo := strings.Repeat("a", 80)
	nombres := map[string]Step{}
	for _, c := range []struct {
		step Step
		want string // "" when only its shape is known
	}{
		{Step{ID: "platform:test", App: "ai"}, "cache-ai-platform"},
		{Step{ID: "web:test", App: "Shop_Online"}, "cache-shop-online-web"},
		{Step{ID: "platform:test", App: "ai", CacheSlot: 1}, ""},
		{Step{ID: "web:test", App: "shop", CacheSlot: 1}, ""},
		{Step{ID: "web-2:test", App: "shop"}, "cache-shop-web-2"},
		{Step{ID: "uno:test", App: largo}, ""},
		{Step{ID: "dos:test", App: largo}, ""},
		{Step{ID: "uno:test", App: largo, CacheSlot: 2}, ""},
	} {
		n := cacheName(c.step)
		if c.want != "" && n != c.want {
			t.Errorf("%+v: %s, not %s", c.step, n, c.want)
		}
		if len(n) > 63 || !regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`).MatchString(n) {
			t.Errorf("%+v: %q is not a volume's name", c.step, n)
		}
		if c.step.CacheSlot > 0 && !regexp.MustCompile(fmt.Sprintf(`-%d-[0-9a-f]{8}$`, c.step.CacheSlot+1)).MatchString(n) {
			t.Errorf("%+v: %s does not end with its slot and the hash", c.step, n)
		}
		if otro, ok := nombres[n]; ok {
			t.Errorf("%+v and %+v share %s", c.step, otro, n)
		}
		nombres[n] = c.step
		if cacheName(c.step) != n {
			t.Errorf("%+v: not the same name twice", c.step)
		}
	}
}

// Without a number from the Environment page a test keeps DefaultCaches,
// and never more than MaxCaches.
func TestCachesCount(t *testing.T) {
	k := &KubeExecutor{}
	if k.caches() != DefaultCaches {
		t.Fatalf("default: %d", k.caches())
	}
	n := 0
	k.Caches = func() int { return n }
	if k.caches() != DefaultCaches {
		t.Fatalf("zero: %d", k.caches())
	}
	n = 1
	if k.caches() != 1 {
		t.Fatalf("one: %d", k.caches())
	}
	n = 99
	if k.caches() != MaxCaches {
		t.Fatalf("too many: %d", k.caches())
	}
}

// Two runs' tests that pick a cache in the same instant get different ones,
// and a third, with both taken, gets none: their pods are made later, so
// the cluster alone shows every cache free to all of them (pendiente 209).
func TestFreeCacheAlMismoTiempo(t *testing.T) {
	cs := fake.NewSimpleClientset()
	// A real cluster takes a while to answer: the three looks overlap.
	cs.PrependReactor("list", "pods", func(k8stesting.Action) (bool, runtime.Object, error) {
		time.Sleep(30 * time.Millisecond)
		return false, nil, nil
	})
	k := &KubeExecutor{Client: cs, Namespace: "b"}
	step := Step{ID: "platform:test", App: "ai", Cache: true}
	type toma struct {
		slot int
		free bool
	}
	var (
		wg      sync.WaitGroup
		empiece = make(chan struct{})
		tomas   = make([]toma, 3)
	)
	for i := range tomas {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-empiece
			slot, free := k.freeCache(context.Background(), "run-"+string(rune('a'+i))+"-test", step, 2)
			tomas[i] = toma{slot, free}
		}(i)
	}
	close(empiece)
	wg.Wait()
	tomadas := map[int]int{}
	sinCache := 0
	for _, x := range tomas {
		if x.free {
			tomadas[x.slot]++
		} else {
			sinCache++
		}
	}
	if len(tomadas) != 2 || tomadas[0] != 1 || tomadas[1] != 1 || sinCache != 1 {
		t.Fatalf("three tests and two caches: %+v", tomas)
	}
	// Once one is given back, the next test takes it.
	for i, x := range tomas {
		if x.free {
			step.CacheSlot = x.slot
			k.soltarCache(cacheName(step), "run-"+string(rune('a'+i))+"-test")
			if slot, free := k.freeCache(context.Background(), "run-d-test", Step{ID: "platform:test", App: "ai", Cache: true}, 2); !free || slot != x.slot {
				t.Fatalf("after cache %d was given back: slot %d, free %v", x.slot, slot, free)
			}
			break
		}
	}
}

// When the pods cannot be listed, a cache counts as in use: better a test
// without its cache than two on one.
func TestCacheInUseSinLista(t *testing.T) {
	cs := fake.NewSimpleClientset()
	cs.PrependReactor("list", "pods", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("the API server is restarting")
	})
	k := &KubeExecutor{Client: cs, Namespace: "b"}
	step := Step{ID: "platform:test", App: "ai", Cache: true}
	if !k.cacheInUse(context.Background(), "esta", step) {
		t.Fatal("free without a list of the pods")
	}
	if _, free := k.freeCache(context.Background(), "esta", step, 2); free {
		t.Fatal("a cache was taken without a list of the pods")
	}
	if len(k.cachesTomadas) != 0 {
		t.Fatalf("caches left set aside: %v", k.cachesTomadas)
	}
}

// A test's cache is set aside while its step runs, and given back however
// the step ends: passing, failing or cancelled.
func TestCacheSeSuelta(t *testing.T) {
	step := Step{ID: "web:test", App: "ai", Kind: KindTest, Path: ".", Image: "i", Command: "c", Cache: true}
	for _, c := range []struct {
		nombre   string
		fase     corev1.PodPhase
		codigo   int32
		cancelar bool
	}{
		{"pasa", corev1.PodSucceeded, 0, false},
		{"falla", corev1.PodFailed, 1, false},
		{"se cancela", corev1.PodRunning, 0, true},
	} {
		t.Run(c.nombre, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			cs := fake.NewSimpleClientset()
			k := &KubeExecutor{Client: cs, Namespace: "b", Timeout: 5 * time.Second, StartWait: 5 * time.Second}
			apartada := ""
			// The fake API server places the pod at once, and ends it (or
			// leaves it running, and the run is cancelled).
			cs.PrependReactor("create", "pods", func(a k8stesting.Action) (bool, runtime.Object, error) {
				p := a.(k8stesting.CreateAction).GetObject().(*corev1.Pod)
				k.cacheMu.Lock()
				apartada = k.cachesTomadas[cacheName(step)]
				k.cacheMu.Unlock()
				p.Spec.NodeName = "nodo-a"
				p.Status.Phase = c.fase
				p.Status.InitContainerStatuses = []corev1.ContainerStatus{{Name: "clone", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{}}}}
				estado := corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: c.codigo}}
				if c.cancelar {
					estado = corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}
					cancel()
				}
				p.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "step", State: estado}}
				return false, nil, nil
			})
			res := k.ejecutar(ctx, "1", Source{Repo: "o/r", SHA: "s"}, step, io.Discard)
			if !strings.HasPrefix(apartada, podName("1", step.ID)+"-") {
				t.Fatalf("while the step ran, its cache was not set aside for it: %q", apartada)
			}
			if quiere := c.fase == corev1.PodSucceeded; (res.Status == StatusSucceeded) != quiere {
				t.Fatalf("the step: %s %q", res.Status, res.Message)
			}
			k.cacheMu.Lock()
			defer k.cacheMu.Unlock()
			if len(k.cachesTomadas) != 0 {
				t.Fatalf("its cache was still set aside after it ended: %v", k.cachesTomadas)
			}
		})
	}
}
