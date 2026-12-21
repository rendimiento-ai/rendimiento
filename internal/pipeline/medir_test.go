package pipeline

import (
	"context"
	"io"
	"reflect"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// correMedido runs a step in a cluster without nodes whose pod ends as fin
// says, and returns its result, the pod it made and what Medir was told.
func correMedido(t *testing.T, step Step, medir bool, rompe bool, fin corev1.ContainerStateTerminated) (StepResult, *corev1.Pod, []PasoTerminado) {
	t.Helper()
	ctx := context.Background()
	cs := fake.NewSimpleClientset()
	hecho := make(chan *corev1.Pod, 1)
	go func() {
		for {
			time.Sleep(20 * time.Millisecond)
			l, _ := cs.CoreV1().Pods("b").List(ctx, metav1.ListOptions{})
			if len(l.Items) == 0 {
				continue
			}
			p := &l.Items[0]
			hecho <- p.DeepCopy()
			p.Spec.NodeName = "nodo-medido"
			p.Status.InitContainerStatuses = []corev1.ContainerStatus{{Name: "clone", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{}}}}
			p.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "step", State: corev1.ContainerState{Terminated: &fin}}}
			p.Status.Phase = corev1.PodSucceeded
			if fin.ExitCode != 0 {
				p.Status.Phase = corev1.PodFailed
			}
			_, _ = cs.CoreV1().Pods("b").Update(ctx, p, metav1.UpdateOptions{})
			return
		}
	}()
	var dichos []PasoTerminado
	k := &KubeExecutor{Client: cs, Namespace: "b", Timeout: 20 * time.Second, StartWait: 20 * time.Second,
		Limits: func() ([]string, int64) { return nil, 1500 }}
	if medir {
		k.Medir = func(p PasoTerminado) {
			dichos = append(dichos, p)
			if rompe {
				panic("the measure broke")
			}
		}
	}
	res := k.Execute(ctx, "41", Source{Repo: "o/r", SHA: "s"}, step, io.Discard)
	return res, <-hecho, dichos
}

// The first stage of encargo 189 only looks: with or without measuring, a
// step's pod is the same and asks for what rendimiento.yaml declares (with
// the capacity's cap, as before). And a measure that breaks does not fail
// the step. The estimate itself cannot reach this package: medida imports it.
func TestMedirNoCambiaLoQuePide(t *testing.T) {
	inicio := time.Now().Add(-5 * time.Minute).Truncate(time.Second)
	fin := corev1.ContainerStateTerminated{StartedAt: metav1.NewTime(inicio), FinishedAt: metav1.NewTime(inicio.Add(4 * time.Minute))}
	for _, kind := range []Kind{KindTest, KindTask} {
		step := Step{ID: "medida:" + string(kind), Kind: kind, App: "medida-pide", Path: ".", Image: "i", Command: "c", Postgres: true,
			Resources: spec.Resources{CPURequest: "2", MemRequest: "1Gi", CPULimit: "3", MemLimit: "2Gi"}}
		_, sin, dichos := correMedido(t, step, false, false, fin)
		if len(dichos) != 0 {
			t.Fatalf("told without Medir: %+v", dichos)
		}
		for _, rompe := range []bool{false, true} {
			res, pod, dichos := correMedido(t, step, true, rompe, fin)
			if res.Status != StatusSucceeded {
				t.Fatalf("%s (breaks: %v): %s %s", kind, rompe, res.Status, res.Message)
			}
			if !reflect.DeepEqual(sin.Spec.Containers[0].Resources, pod.Spec.Containers[0].Resources) {
				t.Fatalf("%s: measuring changed what it asks for: %+v, was %+v", kind, pod.Spec.Containers[0].Resources, sin.Spec.Containers[0].Resources)
			}
			c0, m0 := Pide(sin)
			if c, m := Pide(pod); c != c0 || m != m0 || c != 1500+50 {
				t.Fatalf("%s: the pod asks for %dm and %d, was %dm and %d", kind, c, m, c0, m0)
			}
			if len(dichos) != 1 {
				t.Fatalf("%s: told %d times", kind, len(dichos))
			}
			d := dichos[0]
			if d.RunID != "41" || d.StepID != step.ID || d.Namespace != "b" || d.Pod != pod.Name || d.Nodo != "nodo-medido" || d.Status != StatusSucceeded ||
				!d.Inicio.Equal(inicio) || d.Fin.Sub(d.Inicio) != 4*time.Minute ||
				d.PidioCPU != 1500 || d.LimiteCPU != 3000 || d.PidioMemoria != 1<<30 || d.LimiteMemoria != 2<<30 {
				t.Fatalf("%s: told %+v", kind, d)
			}
		}
	}
}

// How it ended: out of memory, as the kubelet says. A build is not told:
// its work is in the BuildKit daemon.
func TestMedirComoAcabo(t *testing.T) {
	_, _, d := correMedido(t, Step{ID: "m:test", Kind: KindTest, Path: ".", Image: "i", Command: "c"}, true, false, corev1.ContainerStateTerminated{ExitCode: 137, Reason: "OOMKilled"})
	if len(d) != 1 || !d[0].SinMemoria || d[0].SinTiempo || d[0].Status != StatusFailed {
		t.Fatalf("out of memory: %+v", d)
	}
	_, _, d = correMedido(t, Step{ID: "m:build", Kind: KindBuild, Path: ".", Target: "reg/m"}, true, false, corev1.ContainerStateTerminated{ExitCode: 1})
	if len(d) != 0 {
		t.Fatalf("a build was told: %+v", d)
	}
	// Its time ran out: the pod never ended.
	cs := fake.NewSimpleClientset()
	var dichos []PasoTerminado
	m := &medicion{k: &KubeExecutor{Client: cs, Medir: func(p PasoTerminado) { dichos = append(dichos, p) }}, runID: "1", stepID: "m:test", kind: KindTest,
		pod: &corev1.Pod{Spec: corev1.PodSpec{NodeName: "n", Containers: []corev1.Container{{}}}}, empezo: time.Now().Add(-time.Minute), limite: time.Minute}
	m.avisar(context.Background(), &StepResult{Status: StatusFailed, Finished: time.Now()})
	if len(dichos) != 1 || !dichos[0].SinTiempo {
		t.Fatalf("out of time: %+v", dichos)
	}
	// Cancelled, or lost: nothing to learn.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	m.avisar(ctx, &StepResult{Status: StatusFailed})
	m.limite = time.Hour
	m.avisar(context.Background(), &StepResult{Status: StatusFailed})
	if len(dichos) != 1 {
		t.Fatalf("cancelled or lost: %+v", dichos[1:])
	}
}
