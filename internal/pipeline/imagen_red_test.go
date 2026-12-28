package pipeline

import (
	"context"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

const (
	sinNombre   = `failed to pull and unpack image "docker.io/library/python:3": failed to resolve reference "docker.io/library/python:3": failed to authorize: failed to fetch anonymous token: Get "https://auth.docker.io/token": dial tcp: lookup auth.docker.io: Try again`
	noExiste    = `failed to pull and unpack image "docker.io/library/python:99": failed to resolve reference "docker.io/library/python:99": docker.io/library/python:99: not found`
	soloAtras   = `Back-off pulling image "python:3"`
	atrasPorQue = soloAtras + `: ErrImagePull: ` + noExiste
)

// An image the network did not let in is waited for while the kubelet tries
// again: the step starts when it arrives, and fails, saying the network's own
// words, only if it never does. An image that does not exist fails at once.
func TestImagenSinRed(t *testing.T) {
	antes := pullGrace
	t.Cleanup(func() { pullGrace = antes }) // after the parallel subtests, unlike a defer
	pullGrace = 3 * time.Second

	estado := func(razon, msg string) corev1.ContainerState {
		return corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: razon, Message: msg}}
	}
	// Each pod goes through its states, 1.2 seconds in each.
	correr := func(t *testing.T, estados ...corev1.ContainerState) (error, time.Duration) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "b"}, Status: corev1.PodStatus{
			ContainerStatuses: []corev1.ContainerStatus{{Name: "step", State: estados[0]}}}}
		cs := fake.NewSimpleClientset(pod)
		go func() {
			for _, e := range estados[1:] {
				time.Sleep(1200 * time.Millisecond)
				p, err := cs.CoreV1().Pods("b").Get(ctx, "p", metav1.GetOptions{})
				if err != nil {
					return
				}
				p.Status.ContainerStatuses[0].State = e
				_, _ = cs.CoreV1().Pods("b").UpdateStatus(ctx, p, metav1.UpdateOptions{})
			}
		}()
		empezo := time.Now()
		err := (&KubeExecutor{Client: cs, Namespace: "b"}).waitStarted(ctx, "p", "step")
		return err, time.Since(empezo)
	}
	corre := corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}

	t.Run("arrives late", func(t *testing.T) {
		t.Parallel()
		if err, _ := correr(t, estado("ErrImagePull", sinNombre), estado("ImagePullBackOff", soloAtras), corre); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("never arrives", func(t *testing.T) {
		t.Parallel()
		err, tardo := correr(t, estado("ErrImagePull", sinNombre), estado("ImagePullBackOff", soloAtras))
		if err == nil || !strings.Contains(err.Error(), "lookup auth.docker.io") || tardo < 2*time.Second {
			t.Fatalf("%v after %s", err, tardo)
		}
	})
	t.Run("does not exist", func(t *testing.T) {
		t.Parallel()
		for _, e := range []corev1.ContainerState{estado("ErrImagePull", noExiste), estado("ImagePullBackOff", atrasPorQue), estado("ImagePullBackOff", soloAtras)} {
			if err, tardo := correr(t, e); err == nil || tardo > time.Second {
				t.Errorf("%s: %v after %s", e.Waiting.Message, err, tardo)
			}
		}
	})
	t.Run("the network, and then it does not exist", func(t *testing.T) {
		t.Parallel()
		err, tardo := correr(t, estado("ErrImagePull", sinNombre), estado("ErrImagePull", noExiste))
		if err == nil || !strings.Contains(err.Error(), "not found") || tardo > 2900*time.Millisecond {
			t.Fatalf("%v after %s", err, tardo)
		}
	})
}

func TestPalabrasDeLaRed(t *testing.T) {
	for msg, red := range map[string]bool{
		sinNombre: true,
		`failed to do request: Head "https://registry-1.docker.io/v2/x": net/http: TLS handshake timeout`:                       true,
		`failed to copy: httpReadSeeker: failed open: unexpected status code https://example.com/v2/x: 503 Service Unavailable`: true,
		`Get "https://registry.example.lan/v2/": read tcp 10.0.0.1:1->10.0.0.2:443: read: connection reset by peer`:             true,
		`failed to copy: unexpected EOF`: true,
		noExiste:                         false,
		`pull access denied, repository does not exist or may require authorization: server message: insufficient_scope`: false,
		`failed to authorize: unexpected status: 401 Unauthorized`:                                                       false,
		`toomanyrequests: You have reached your pull rate limit`:                                                         false,
		`http: server gave HTTP response to HTTPS client`:                                                                false,
	} {
		if imagenSinRed(msg) != red {
			t.Errorf("%q: the network's fault = %v, want %v", msg, !red, red)
		}
	}
}
