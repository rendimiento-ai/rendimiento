package pipeline

import (
	"context"
	"errors"
	"time"

	corev1 "k8s.io/api/core/v1"
)

// ---- what a step used, once it ended (encargo 189) ----

// PasoTerminado is a test or task whose command ended, with what is needed
// to look up later what it used. Builds are left out: their work happens in
// the BuildKit daemon, not in their pod.
type PasoTerminado struct {
	RunID, StepID string
	Namespace     string
	Pod           string // its container is always "step"
	Nodo          string
	Inicio, Fin   time.Time // of its command: not the wait, nor the clone
	Status        Status
	// SinMemoria: killed for lack of memory. SinTiempo: its time ran out.
	SinMemoria, SinTiempo bool
	// What its container asked for and its limits (milli-CPU and bytes; 0: none).
	PidioCPU, PidioMemoria, LimiteCPU, LimiteMemoria int64
}

// medicion follows a step's command from its start to its end.
type medicion struct {
	k             *KubeExecutor
	runID, stepID string
	kind          Kind
	pod           *corev1.Pod
	empezo        time.Time   // zero: its command never started
	final         *corev1.Pod // nil: it did not end by itself
	limite        time.Duration
}

// avisar hands the step to k.Medir, when there is one. A step that never
// started, was cancelled or lost its node is not told. It never fails the
// step: a panic below stays here, and Medir returns at once.
func (m *medicion) avisar(ctx context.Context, res *StepResult) {
	defer func() { _ = recover() }()
	if m.k.Medir == nil || (m.kind != KindTest && m.kind != KindTask) || m.empezo.IsZero() || errors.Is(ctx.Err(), context.Canceled) || res.seApago != "" || res.tropiezo != "" {
		return
	}
	p := PasoTerminado{RunID: m.runID, StepID: m.stepID, Namespace: m.pod.Namespace, Pod: m.pod.Name, Nodo: NodoFijado(m.pod),
		Inicio: m.empezo, Fin: res.Finished, Status: res.Status}
	r := m.pod.Spec.Containers[0].Resources
	p.PidioCPU, p.PidioMemoria = r.Requests.Cpu().MilliValue(), r.Requests.Memory().Value()
	p.LimiteCPU, p.LimiteMemoria = r.Limits.Cpu().MilliValue(), r.Limits.Memory().Value()
	if m.final == nil {
		if p.SinTiempo = time.Since(m.empezo) >= m.limite; !p.SinTiempo {
			return // the cluster did not answer: nobody knows how it ended
		}
	} else {
		p.Nodo = m.final.Spec.NodeName
		p.SinTiempo = m.final.Status.Reason == "DeadlineExceeded"
		for _, cs := range m.final.Status.ContainerStatuses {
			t := cs.State.Terminated
			if cs.Name != "step" || t == nil {
				continue
			}
			p.SinMemoria = t.Reason == "OOMKilled"
			if !t.StartedAt.IsZero() && t.FinishedAt.After(t.StartedAt.Time) {
				p.Inicio, p.Fin = t.StartedAt.Time, t.FinishedAt.Time
			}
		}
	}
	m.k.Medir(p)
}
