package pipeline

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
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
