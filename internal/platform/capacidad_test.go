package platform

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// What the Environment page sets wins over the environment's values, up to
// MaxWorkers; a value it leaves at zero keeps the environment's.
func TestLimitsFollowTheEnvironmentPage(t *testing.T) {
	h := &CapacityHolder{}
	p := &Platform{Workers: 3, PerApp: 2, Capacity: h.Runs}
	if l := p.limits(); l.workers != 3 || l.perApp != 2 {
		t.Fatalf("unset: %+v", l)
	}
	h.Set(store.Capacity{ParallelRuns: 20, RunsPerApp: 1})
	if l := p.limits(); l.workers != MaxWorkers || l.perApp != 1 {
		t.Fatalf("set: %+v", l)
	}
	h.Set(store.Capacity{RunsPerApp: 3})
	if l := p.limits(); l.workers != 3 || l.perApp != 3 {
		t.Fatalf("only per app: %+v", l)
	}
	if nodes, cpu := h.Limits(); len(nodes) != 0 || cpu != 0 {
		t.Fatalf("limits %v %d", nodes, cpu)
	}
}

// A node reserved or used at the limit or more is busy; when every node is,
// the least full one still takes work; at 100 nothing is ever busy.
func TestBusyNodes(t *testing.T) {
	loads := []NodeLoad{{Name: "nodo-a", Reserved: 96, Used: 60}, {Name: "nodo-b", Reserved: 50, Used: 90}, {Name: "nodo-c", Reserved: 48, Used: 15}, {Name: "nodo-d", Reserved: 50, Used: -1}}
	if got := BusyNodes(loads, 0); len(got) != 2 || got[0] != "nodo-a" || got[1] != "nodo-b" {
		t.Fatalf("busy at 85: %v", got)
	}
	if got := BusyNodes(loads, 95); len(got) != 1 || got[0] != "nodo-a" {
		t.Fatalf("busy at 95: %v", got)
	}
	if got := BusyNodes(loads, 100); len(got) != 0 {
		t.Fatalf("busy at 100: %v", got)
	}
	all := []NodeLoad{{Name: "a", Reserved: 90}, {Name: "b", Reserved: 99}, {Name: "c", Used: 87}}
	if got := BusyNodes(all, 85); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("all busy: %v, want c left free", got)
	}
	// Memory counts as much as CPU: idle cores with the memory taken (a node
	// with a language model loaded) is busy too, reserved or in use.
	mem := []NodeLoad{{Name: "gpu", Reserved: 30, Used: 5, MemReserved: 97, MemUsed: 80}, {Name: "pi", Reserved: 40, Used: 20, MemReserved: 50, MemUsed: 88}, {Name: "libre", Reserved: 40, Used: 20, MemReserved: 50, MemUsed: -1}}
	if got := BusyNodes(mem, 85); len(got) != 2 || got[0] != "gpu" || got[1] != "pi" {
		t.Fatalf("busy by memory: %v", got)
	}
	h := &CapacityHolder{}
	h.Set(store.Capacity{NodesOff: []string{"nodo-a"}})
	busy := []string{"nodo-a", "nodo-b"}
	h.busy.Store(&busy)
	if off, _ := h.Limits(); len(off) != 1 || off[0] != "nodo-a" {
		t.Fatalf("limits %v: only the node turned off, the busy ones are only avoided", off)
	}
	if b := h.Busy(); len(b) != 2 {
		t.Fatalf("busy %v", b)
	}
}

type marcas struct{ vistas []string }

func (m *marcas) MarcarEncendido(_ context.Context, nodo string, on bool) error {
	m.vistas = append(m.vistas, fmt.Sprintf("%s=%v", nodo, on))
	return nil
}

// A node «a ratos» is written when it comes on and goes off, not at every
// measure; the drawer's switches come out by its name.
func TestEncendidosARatos(t *testing.T) {
	nodo := func(ready bool) corev1.Node {
		st := corev1.ConditionFalse
		if ready {
			st = corev1.ConditionTrue
		}
		return corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "desktop-node", Labels: map[string]string{pipeline.TaintARatos: "true"}},
			Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: st}}}}
	}
	otro := corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "nodo-b"}}
	m := &marcas{}
	h := &CapacityHolder{Encendidos: m}
	ctx := context.Background()
	for _, ready := range []bool{true, true, false, false, true} {
		h.marcar(ctx, []corev1.Node{otro, nodo(ready)})
	}
	if got := strings.Join(m.vistas, " "); got != "desktop-node=true desktop-node=false desktop-node=true" {
		t.Fatalf("written: %s", got)
	}
	h.Set(store.Capacity{ARatos: map[string]store.ARatosNodo{"desktop-node": {SinPruebas: true, Esperar: true}}})
	if a := h.ARatos("desktop-node"); !a.SinPruebas || !a.Esperar || a.SinOtraMitad || h.ARatos("nodo-b") != (pipeline.AjustesARatos{}) {
		t.Fatalf("switches: %+v", a)
	}
}

// Each node's disk comes from node-exporter's numbers, matched by its
// internal IP; a node without them is not known, and a failed read keeps
// the last measure.
func TestDiscoDeLosNodos(t *testing.T) {
	falla := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if falla {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		v := "40"
		if strings.Contains(r.URL.Query().Get("query"), "size") {
			v = "200"
		}
		fmt.Fprintf(w, `{"status":"success","data":{"resultType":"vector","result":[{"metric":{"instance":"10.0.0.5:9100"},"value":[1,"%s"]}]}}`, v)
	}))
	defer srv.Close()
	nodo := func(name, ip string) corev1.Node {
		return corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name}, Status: corev1.NodeStatus{Addresses: []corev1.NodeAddress{{Type: corev1.NodeInternalIP, Address: ip}}}}
	}
	h := &CapacityHolder{MetricsURL: srv.URL}
	ctx := context.Background()
	h.medirDisco(ctx, []corev1.Node{nodo("desktop-node", "10.0.0.5"), nodo("nodo-b", "10.0.0.6")})
	if l, ok := h.Disco("desktop-node"); !ok || l != 0.2 {
		t.Fatalf("desktop-node: %v %v", l, ok)
	}
	if _, ok := h.Disco("nodo-b"); ok {
		t.Error("a node without node-exporter is known")
	}
	falla = true
	h.medirDisco(ctx, []corev1.Node{nodo("desktop-node", "10.0.0.5")})
	if l, ok := h.Disco("desktop-node"); !ok || l != 0.2 {
		t.Fatalf("a failed read lost the last: %v %v", l, ok)
	}
	if _, ok := (&CapacityHolder{}).Disco("desktop-node"); ok {
		t.Error("without METRICS_URL a disk is known")
	}
}

// The busy measure counts pods as the taquilla does (init containers and
// sidecars, and pods pinned but not bound yet), and what the taquilla sets
// aside between two measures makes a node busy at once, so the steps of
// those 15 seconds do not all pile onto it (Ruta 223).
func TestOcupadosCuentanLoApartado(t *testing.T) {
	always := corev1.ContainerRestartPolicyAlways
	req := func(cpu string) corev1.ResourceRequirements {
		return corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(cpu)}}
	}
	conInit := corev1.Pod{Spec: corev1.PodSpec{NodeName: "nodo-a",
		InitContainers: []corev1.Container{{Resources: req("300m"), RestartPolicy: &always}, {Resources: req("2")}},
		Containers:     []corev1.Container{{Resources: req("500m")}}}}
	fijado := corev1.Pod{Spec: corev1.PodSpec{Containers: []corev1.Container{{Resources: req("1")}}}}
	fijado.Spec.Affinity = &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
		NodeSelectorTerms: []corev1.NodeSelectorTerm{{MatchExpressions: []corev1.NodeSelectorRequirement{{Key: "kubernetes.io/hostname", Operator: corev1.NodeSelectorOpIn, Values: []string{"nodo-b"}}}}}}}}
	suelto := corev1.Pod{Spec: corev1.PodSpec{Containers: []corev1.Container{{Resources: req("4")}}}}
	cpu, _ := reservado([]corev1.Pod{conInit, fijado, suelto})
	if cpu["nodo-a"] != 2300 || cpu["nodo-b"] != 1000 || len(cpu) != 2 {
		t.Fatalf("reserved: %v (want the init with its sidecar on nodo-a, the pinned pod on nodo-b, the loose one nowhere)", cpu)
	}

	h := &CapacityHolder{}
	h.mu.Lock()
	h.medida = map[string]carga{
		"nodo-a": {cpu: 2000, allocCPU: 4000, allocMem: 1 << 30, usedCPU: -1, usedMem: -1},
		"nodo-b": {cpu: 1000, allocCPU: 4000, allocMem: 1 << 30, usedCPU: -1, usedMem: -1},
	}
	h.busyPct = 85
	h.rebusy()
	h.mu.Unlock()
	if b := h.Busy(); len(b) != 0 {
		t.Fatalf("busy after the measure: %v", b)
	}
	// Two steps pinned to nodo-a in the same 15 seconds fill it: it is busy
	// now, not at the next measure.
	h.Apartado("nodo-a", 800, 0)
	if b := h.Busy(); len(b) != 0 {
		t.Fatalf("70%%: %v", b)
	}
	h.Apartado("nodo-a", 800, 0)
	if b := h.Busy(); len(b) != 1 || b[0] != "nodo-a" {
		t.Fatalf("90%%: %v", b)
	}
	// A node that takes no runs is not counted.
	h.Apartado("control-plane", 4000, 0)
	if b := h.Busy(); len(b) != 1 {
		t.Fatalf("a node the measure left out: %v", b)
	}
}
