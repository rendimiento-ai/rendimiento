package medida

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
)

// Medida is one sample with where and when it was taken, as it is kept.
type Medida struct {
	Muestra
	RunID  int64
	Paso   string
	Arch   string
	Nodo   string
	Cuando time.Time
	// What the node can give its pods.
	NodoCPU, NodoMemoria int64
}

// Metricas reads a range query's one series (universe.Metrics).
type Metricas interface {
	Serie(ctx context.Context, q string, start, end time.Time, step time.Duration) ([]float64, error)
}

// Medidor keeps what each step used once it ended, apart from the runs: a
// step hands itself over (Anotar) and goes on, and one goroutine (Run)
// reads its numbers later. When anything is missing (no metrics, a store
// that does not answer, a full queue), that step keeps no measure.
type Medidor struct {
	metricas Metricas
	guardar  interface {
		GuardarMedida(ctx context.Context, m Medida) error
	}
	kube   kubernetes.Interface
	log    *slog.Logger
	cola   chan pipeline.PasoTerminado
	espera time.Duration
}

const (
	// reposo is how long after a step ends its numbers are read: they are
	// collected every 30 or 60 seconds, and stored a little later.
	reposo = 2 * time.Minute
	// enCola is how many ended steps may wait for that.
	enCola = 256
	// cadaCuanto is how far apart the points of a step are, and minPuntos
	// how many it needs: a step of a few seconds is not measured.
	cadaCuanto = 15 * time.Second
	minPuntos  = 3
	// tocado is how near its limit counts as reaching it.
	tocado = 0.95
)

// NuevoMedidor returns a Medidor; Run must be running for it to measure.
func NuevoMedidor(m Metricas, guardar interface {
	GuardarMedida(ctx context.Context, m Medida) error
}, kube kubernetes.Interface, log *slog.Logger) *Medidor {
	return &Medidor{metricas: m, guardar: guardar, kube: kube, log: log, cola: make(chan pipeline.PasoTerminado, enCola), espera: reposo}
}

// Anotar takes a step that ended. It never waits: with the queue full the
// step is left without a measure.
func (m *Medidor) Anotar(p pipeline.PasoTerminado) {
	select {
	case m.cola <- p:
	default:
	}
}

// Run measures the steps handed over until ctx ends.
func (m *Medidor) Run(ctx context.Context) {
	for {
		var p pipeline.PasoTerminado
		select {
		case <-ctx.Done():
			return
		case p = <-m.cola:
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(p.Fin.Add(m.espera))):
		}
		m.uno(ctx, p)
	}
}

// uno measures one step and keeps it.
func (m *Medidor) uno(ctx context.Context, p pipeline.PasoTerminado) {
	defer func() {
		if v := recover(); v != nil {
			m.log.Error("measure a step: panic", "run", p.RunID, "step", p.StepID, "panic", v)
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	d, err := m.medir(ctx, p)
	if err == nil {
		err = m.guardar.GuardarMedida(ctx, d)
	}
	if err != nil {
		m.log.Debug("a step was not measured", "run", p.RunID, "step", p.StepID, "err", err)
	}
}

func (m *Medidor) medir(ctx context.Context, p pipeline.PasoTerminado) (Medida, error) {
	run, err := strconv.ParseInt(p.RunID, 10, 64)
	if err != nil {
		return Medida{}, err
	}
	nodo, err := m.kube.CoreV1().Nodes().Get(ctx, p.Nodo, metav1.GetOptions{})
	if err != nil {
		return Medida{}, fmt.Errorf("its node: %w", err)
	}
	// More than a thousand points tell no more (a step of over four hours).
	paso := max(cadaCuanto, p.Fin.Sub(p.Inicio)/1000)
	sel := fmt.Sprintf(`{namespace=%q,pod=%q,container="step"}`, p.Namespace, p.Pod)
	// The kubelet gives the same counter at two of its addresses, with
	// different labels: max by (pod, container) counts it once, a sum twice.
	una := func(q string) string { return `max by (pod, container) (` + q + `)` }
	ritmo := func(metrica string) string { return una(`rate(` + metrica + sel + `[2m])`) }
	cpu, err := m.metricas.Serie(ctx, ritmo("container_cpu_usage_seconds_total"), p.Inicio, p.Fin, paso)
	if err != nil {
		return Medida{}, err
	}
	mem, err := m.metricas.Serie(ctx, una(`container_memory_working_set_bytes`+sel), p.Inicio, p.Fin, paso)
	if err != nil {
		return Medida{}, err
	}
	if len(cpu) < minPuntos || len(mem) == 0 {
		return Medida{}, fmt.Errorf("no metrics: %d points of CPU, %d of memory", len(cpu), len(mem))
	}
	// Short of CPU: the kernel's pressure (cgroup v2, recent kubelets) or
	// the time its limit held it back. Either may not be there.
	presion, _ := m.metricas.Serie(ctx, ritmo("container_pressure_cpu_waiting_seconds_total"), p.Inicio, p.Fin, paso)
	frenado, _ := m.metricas.Serie(ctx, ritmo("container_cpu_cfs_throttled_periods_total")+` / `+ritmo("container_cpu_cfs_periods_total"), p.Inicio, p.Fin, paso)

	d := Medida{RunID: run, Paso: p.StepID, Nodo: p.Nodo, Cuando: p.Fin, Arch: nodo.Labels[corev1.LabelArchStable],
		NodoCPU: nodo.Status.Allocatable.Cpu().MilliValue(), NodoMemoria: nodo.Status.Allocatable.Memory().Value(),
		Muestra: Muestra{
			CPUTipica: int64(cuantil(cpu, 0.5) * 1000), CPUAlta: int64(cuantil(cpu, 0.95) * 1000), Memoria: int64(slices.Max(mem)),
			EsperaCPU: min(max(media(presion), media(frenado)), 1),
			Dura:      p.Fin.Sub(p.Inicio), Tipo: TipoDeNodo(nodo), Acabo: acabo(p),
			PidioCPU: p.PidioCPU, PidioMemoria: p.PidioMemoria, LimiteCPU: p.LimiteCPU, LimiteMemoria: p.LimiteMemoria,
		}}
	d.TopeCPU = toca(d.CPUAlta, p.LimiteCPU, d.NodoCPU)
	d.TopeMemoria = p.SinMemoria || toca(d.Memoria, p.LimiteMemoria, d.NodoMemoria)
	return d, nil
}

// toca says whether a use reached the smaller of its limit and its node.
func toca(uso, limite, nodo int64) bool {
	if limite <= 0 || (nodo > 0 && nodo < limite) {
		limite = nodo
	}
	return limite > 0 && float64(uso) >= tocado*float64(limite)
}

func acabo(p pipeline.PasoTerminado) string {
	switch {
	case p.SinMemoria:
		return SinMemoria
	case p.SinTiempo:
		return SinTiempo
	case p.Status == pipeline.StatusSucceeded:
		return Bien
	}
	return Falla
}

// TipoDeNodo is what a step's time is compared within: the cloud's kind of
// machine (node.kubernetes.io/instance-type) when the node says one. A
// distribution that puts its own name there (k3s, rke2) says nothing of the
// machine, and neither do the architecture and the cores: two boards with
// four arm64 cores can be one twice as fast as the other. Then each node is
// compared only with itself.
func TipoDeNodo(n *corev1.Node) string {
	if t := n.Labels[corev1.LabelInstanceTypeStable]; t != "" && !slices.Contains([]string{"k3s", "k3d", "rke2", "k0s"}, strings.ToLower(t)) {
		return t
	}
	return "=" + n.Name
}

// cuantil is the q quantile of vs (nearest rank).
func cuantil(vs []float64, q float64) float64 {
	s := slices.Sorted(slices.Values(vs))
	return s[min(int(q*float64(len(s))), len(s)-1)]
}

func media(vs []float64) float64 {
	if len(vs) == 0 {
		return 0
	}
	t := 0.0
	for _, v := range vs {
		t += v
	}
	return t / float64(len(vs))
}
