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

// A step's time counts from when its command starts: a step that waited
// longer than its timeout for a node with room (or for its image) still gets
// all of it. The wait has its own bound, and says so when it runs out.
func TestRelojDelPaso(t *testing.T) {
	// avanza moves the step's pod along: after espera its command starts,
	// and after corre it ends (never, when corre is 0).
	avanza := func(cs *fake.Clientset, espera, corre time.Duration) {
		ctx := context.Background()
		var p *corev1.Pod
		for p == nil {
			time.Sleep(50 * time.Millisecond)
			if l, _ := cs.CoreV1().Pods("b").List(ctx, metav1.ListOptions{}); len(l.Items) > 0 {
				p = &l.Items[0]
			}
		}
		time.Sleep(espera)
		p.Status.InitContainerStatuses = []corev1.ContainerStatus{{Name: "clone", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{}}}}
		p.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "step", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}
		p.Status.Phase = corev1.PodRunning
		_, _ = cs.CoreV1().Pods("b").UpdateStatus(ctx, p, metav1.UpdateOptions{})
		if corre == 0 {
			return
		}
		time.Sleep(corre)
		p.Status.ContainerStatuses[0].State = corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{}}
		p.Status.Phase = corev1.PodSucceeded
		_, _ = cs.CoreV1().Pods("b").UpdateStatus(ctx, p, metav1.UpdateOptions{})
	}
	step := Step{ID: "web:test", Kind: KindTest, Path: ".", Image: "i", Command: "c"}
	corre := func(espera, corre, startWait time.Duration) (StepResult, string) {
		cs := fake.NewSimpleClientset()
		k := &KubeExecutor{Client: cs, Namespace: "b", Timeout: 2 * time.Second, StartWait: startWait}
		go avanza(cs, espera, corre)
		var log strings.Builder
		res := k.ejecutar(context.Background(), "1", Source{Repo: "o/r", SHA: "s"}, step, &log)
		return res, log.String()
	}

	if res, log := corre(3*time.Second, 500*time.Millisecond, 10*time.Second); res.Status != StatusSucceeded {
		t.Fatalf("a step that waited longer than its timeout to start: %s %q\n%s", res.Status, res.Message, log)
	}
	if res, log := corre(time.Hour, 0, time.Second); res.Status != StatusFailed || !strings.Contains(res.Message, "did not start within 1s") {
		t.Fatalf("a step that never started: %s %q\n%s", res.Status, res.Message, log)
	}
	start := time.Now()
	if res, log := corre(0, 0, 10*time.Second); res.Status != StatusFailed || res.Message != "tests timed out after 2s" || time.Since(start) > 6*time.Second {
		t.Fatalf("a step that never ended: %s %q after %s\n%s", res.Status, res.Message, time.Since(start), log)
	}
}
