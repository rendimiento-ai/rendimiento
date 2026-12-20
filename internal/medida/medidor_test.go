package medida

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
)

type guardadas chan Medida

func (g guardadas) GuardarMedida(_ context.Context, m Medida) error { g <- m; return nil }

func nodoDePrueba(nombre string) *corev1.Node {
	return &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: nombre, Labels: map[string]string{"kubernetes.io/arch": "arm64", "node.kubernetes.io/instance-type": "k3s"}},
		Status: corev1.NodeStatus{Allocatable: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("4"), corev1.ResourceMemory: resource.MustParse("8Gi")}}}
}

var callado = slog.New(slog.NewTextHandler(io.Discard, nil))

func pasoDePrueba() pipeline.PasoTerminado {
	fin := time.Now().Add(-time.Hour)
	return pipeline.PasoTerminado{RunID: "7", StepID: "web:test", Namespace: "builds", Pod: "run-7-web-test-ab", Nodo: "nodo-a", Inicio: fin.Add(-10 * time.Minute), Fin: fin,
		Status: pipeline.StatusSucceeded, PidioCPU: 1000, PidioMemoria: 1 << 30, LimiteMemoria: 2 << 30}
}

// A step's numbers come from the metrics store, each counter once whatever
// its duplicates (max by, never a sum), and are kept.
func TestMedidor(t *testing.T) {
	var consultas []string
	metricas := segun(func(q string) []float64 {
		consultas = append(consultas, q)
		switch {
		case strings.Contains(q, "cpu_usage"):
			return []float64{0.1, 0.5, 0.6, 0.7, 0.9}
		case strings.Contains(q, "working_set"):
			return []float64{1000, 2100000000, 500}
		case strings.Contains(q, "pressure"):
			return []float64{0.2, 0.4}
		}
		return nil // no limit on its CPU: nothing held it back
	})
	g := make(guardadas, 1)
	m := NuevoMedidor(metricas, g, fake.NewSimpleClientset(nodoDePrueba("nodo-a")), callado)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go m.Run(ctx)
	m.Anotar(pasoDePrueba())
	var d Medida
	select {
	case d = <-g:
	case <-time.After(10 * time.Second):
		t.Fatal("nothing was kept")
	}
	if d.RunID != 7 || d.Paso != "web:test" || d.Arch != "arm64" || d.Nodo != "nodo-a" || d.Tipo != "=nodo-a" || d.NodoCPU != 4000 ||
		d.CPUTipica != 600 || d.CPUAlta != 900 || d.Memoria != 2100000000 || d.Dura != 10*time.Minute || d.Acabo != Bien {
		t.Fatalf("kept: %+v", d)
	}
	if d.EsperaCPU < 0.29 || d.EsperaCPU > 0.31 || d.TopeCPU || !d.TopeMemoria {
		t.Fatalf("short of CPU, limits: %+v", d)
	}
	for _, q := range consultas {
		if !strings.HasPrefix(q, "max by (pod, container) (") || strings.Contains(q, "sum") || !strings.Contains(q, `pod="run-7-web-test-ab",container="step"`) {
			t.Errorf("query: %s", q)
		}
	}
}

// segun answers each query with its own values.
type segun func(q string) []float64

func (f segun) Serie(_ context.Context, q string, _, _ time.Time, _ time.Duration) ([]float64, error) {
	return f(q), nil
}

type fija struct {
	v   []float64
	err error
}

func (f fija) Serie(context.Context, string, time.Time, time.Time, time.Duration) ([]float64, error) {
	return f.v, f.err
}

// Without metrics (a store that fails or has nothing, a step too short, a
// node that is gone) nothing is kept.
func TestSinMetricasNoSeGuarda(t *testing.T) {
	for que, f := range map[string]fija{"fails": {err: errors.New("down")}, "empty": {}, "too short": {v: []float64{1, 1}}} {
		g := make(guardadas, 1)
		m := NuevoMedidor(f, g, fake.NewSimpleClientset(nodoDePrueba("nodo-a")), callado)
		m.uno(context.Background(), pasoDePrueba())
		if len(g) != 0 {
			t.Errorf("%s: kept %+v", que, <-g)
		}
	}
	g := make(guardadas, 1)
	m := NuevoMedidor(fija{v: []float64{1, 1, 1, 1}}, g, fake.NewSimpleClientset(), callado)
	if m.uno(context.Background(), pasoDePrueba()); len(g) != 0 {
		t.Errorf("a node that is gone: kept %+v", <-g)
	}
}

// Handing a step over never waits, even when nobody reads them.
func TestAnotarNoEspera(t *testing.T) {
	m := NuevoMedidor(fija{}, make(guardadas), fake.NewSimpleClientset(), callado)
	listo := make(chan struct{})
	go func() {
		for range 3 * enCola {
			m.Anotar(pasoDePrueba())
		}
		close(listo)
	}()
	select {
	case <-listo:
	case <-time.After(5 * time.Second):
		t.Fatal("a step waited for its measure")
	}
}

// The kind of node: the cloud's own name for it, or the node itself.
func TestTipoDeNodo(t *testing.T) {
	n := nodoDePrueba("nodo-a")
	if got := TipoDeNodo(n); got != "=nodo-a" {
		t.Fatalf("k3s's label: %q", got)
	}
	n.Labels["node.kubernetes.io/instance-type"] = "m5.large"
	if got := TipoDeNodo(n); got != "m5.large" {
		t.Fatalf("a cloud's: %q", got)
	}
}
