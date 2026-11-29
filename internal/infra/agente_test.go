package infra

import (
	"context"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// memStore keeps the agent's findings in memory, as the store does.
type memStore struct {
	aj       store.AjusteInfra
	abiertos map[string]store.HallazgoInfra
	hechos   []store.HechoInfra
	n        int64
}

func newMem(modo string) *memStore {
	return &memStore{aj: store.AjusteInfra{Modo: modo}, abiertos: map[string]store.HallazgoInfra{}}
}

func (m *memStore) GetAjusteInfra(context.Context) (store.AjusteInfra, error) { return m.aj, nil }
func (m *memStore) MarcarMiradaInfra(_ context.Context, at time.Time, p string) error {
	m.aj.Ultima, m.aj.Error = &at, p
	return nil
}
func (m *memStore) GuardarMiradaInfra(_ context.Context, vistos []store.HallazgoInfra, now time.Time) error {
	ahora := map[string]bool{}
	for _, h := range vistos {
		ahora[h.Clave] = true
		if old, ok := m.abiertos[h.Clave]; ok {
			h.ID, h.Primera, h.NoAhoraHasta = old.ID, old.Primera, old.NoAhoraHasta
		} else {
			m.n++
			h.ID, h.Primera = m.n, now
		}
		h.Ultima = now
		m.abiertos[h.Clave] = h
	}
	for k := range m.abiertos {
		if !ahora[k] {
			delete(m.abiertos, k)
		}
	}
	return nil
}
func (m *memStore) HallazgosInfra(context.Context) ([]store.HallazgoInfra, error) {
	var out []store.HallazgoInfra
	for _, h := range m.abiertos {
		out = append(out, h)
	}
	return out, nil
}
func (m *memStore) HallazgoInfraDe(_ context.Context, id int64) (store.HallazgoInfra, error) {
	for _, h := range m.abiertos {
		if h.ID == id {
			return h, nil
		}
	}
	return store.HallazgoInfra{}, store.ErrNotFound
}
func (m *memStore) CerrarHallazgoInfra(_ context.Context, id int64) error {
	for k, h := range m.abiertos {
		if h.ID == id {
			delete(m.abiertos, k)
		}
	}
	return nil
}
func (m *memStore) AnotarHechoInfra(_ context.Context, h store.HechoInfra) (store.HechoInfra, error) {
	h.ID = int64(len(m.hechos) + 1)
	m.hechos = append(m.hechos, h)
	return h, nil
}

func nodo(name string, ready bool, lbl map[string]string) *corev1.Node {
	st := corev1.ConditionFalse
	if ready {
		st = corev1.ConditionTrue
	}
	return &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: lbl},
		Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: st}}}}
}

func demonioPod(name, node string, ready bool, reason string) *corev1.Pod {
	st := corev1.ConditionFalse
	if ready {
		st = corev1.ConditionTrue
	}
	p := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "bk", Labels: map[string]string{"app": "buildkitd"}},
		Spec:   corev1.PodSpec{NodeName: node},
		Status: corev1.PodStatus{Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: st, LastTransitionTime: metav1.NewTime(time.Now().Add(-time.Hour))}}}}
	if reason != "" {
		p.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "buildkitd", RestartCount: 9, State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: reason}}}}
	}
	return p
}

func cluster() *fake.Clientset {
	return fake.NewSimpleClientset(
		nodo("nodo-a", true, nil), nodo("nodo-b", true, nil),
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: "buildkitd-pool", Namespace: "bk"}, Spec: corev1.ServiceSpec{Selector: map[string]string{"app": "buildkitd"}}},
		demonioPod("buildkitd-0", "nodo-a", true, ""),
		demonioPod("buildkitd-1", "nodo-b", false, "CrashLoopBackOff"),
		// Another app's pod in the namespace: never the agent's to touch.
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "otro", Namespace: "bk", Labels: map[string]string{"app": "otro"}}, Spec: corev1.PodSpec{NodeName: "nodo-b"}},
	)
}

func fuentes(k *fake.Clientset) Fuentes {
	return Fuentes{Kube: k, Buildkit: []string{"tcp://buildkitd-pool.bk.svc.cluster.local:1234", "buildkitd-pool.bk.svc.cluster.local"}}
}

// Asking (the default): it sees the stuck daemon and offers to restart it,
// and only a person's yes does it.
func TestAgentePide(t *testing.T) {
	ctx := context.Background()
	k := cluster()
	m := newMem(store.InfraPedir)
	a := &Agente{Fuentes: fuentes(k), Store: m}
	if err := a.Mirar(ctx); err != nil {
		t.Fatal(err)
	}
	if m.aj.Ultima == nil || m.aj.Error != "" {
		t.Fatalf("its look: %+v", m.aj)
	}
	h, ok := m.abiertos["demonio/bk/buildkitd-1"]
	if !ok || len(m.abiertos) != 1 {
		t.Fatalf("findings: %+v", m.abiertos)
	}
	if _, err := k.CoreV1().Pods("bk").Get(ctx, "buildkitd-1", metav1.GetOptions{}); err != nil {
		t.Fatal("asking, it must not restart it by itself")
	}
	hecho, err := a.Hacer(ctx, h.ID, "ana")
	if err != nil || !hecho.OK || hecho.Por != "ana" {
		t.Fatalf("%+v %v", hecho, err)
	}
	if _, err := k.CoreV1().Pods("bk").Get(ctx, "buildkitd-1", metav1.GetOptions{}); err == nil {
		t.Error("the stuck daemon's pod should be gone")
	}
	if len(m.abiertos) != 0 {
		t.Error("done, the finding closes")
	}
}

// «Fix what is safe»: it restarts the daemon by itself, and a node's label
// still waits for a person.
func TestAgenteSolo(t *testing.T) {
	ctx := context.Background()
	k := cluster()
	m := newMem(store.InfraSolo)
	a := &Agente{Fuentes: fuentes(k), Store: m}
	if err := a.Mirar(ctx); err != nil {
		t.Fatal(err)
	}
	if len(m.hechos) != 1 || m.hechos[0].Por != "" || !m.hechos[0].OK || m.hechos[0].Accion != AccionReiniciarDemonio {
		t.Fatalf("what it did: %+v", m.hechos)
	}
	if _, err := k.CoreV1().Pods("bk").Get(ctx, "otro", metav1.GetOptions{}); err != nil {
		t.Error("another pod of the namespace must stay")
	}
	// The label: not safe, so by itself it is refused.
	m.abiertos["memoria/nodo-b"] = store.HallazgoInfra{ID: 99, Clave: "memoria/nodo-b", Tipo: TipoMemoria, Nodo: "nodo-b", Accion: AccionSinCI, Objetivo: "nodo-b"}
	if _, err := a.Hacer(ctx, 99, ""); err != ErrSinAccion {
		t.Fatalf("by itself: %v", err)
	}
	if _, err := a.Hacer(ctx, 99, "ana"); err != nil {
		t.Fatal(err)
	}
	n, _ := k.CoreV1().Nodes().Get(ctx, "nodo-b", metav1.GetOptions{})
	if n.Labels[LabelConstruye] != SinCI {
		t.Errorf("labels: %v", n.Labels)
	}
}

// A finding whose pod is no longer the pool's is not acted on.
func TestAgenteNoTocaOtros(t *testing.T) {
	ctx := context.Background()
	k := cluster()
	m := newMem(store.InfraPedir)
	m.abiertos["demonio/bk/otro"] = store.HallazgoInfra{ID: 7, Clave: "demonio/bk/otro", Tipo: TipoDemonio, Accion: AccionReiniciarDemonio, Objetivo: "bk/otro", Segura: true}
	a := &Agente{Fuentes: fuentes(k), Store: m}
	hecho, err := a.Hacer(ctx, 7, "ana")
	if err == nil || !strings.Contains(err.Error(), "no longer") || hecho.OK {
		t.Fatalf("%+v %v", hecho, err)
	}
	if _, err := k.CoreV1().Pods("bk").Get(ctx, "otro", metav1.GetOptions{}); err != nil {
		t.Error("it deleted a pod that is not a daemon")
	}
	if len(m.hechos) != 1 || m.hechos[0].OK {
		t.Error("a failed action is kept too")
	}
}

// Only looking: no action is taken, even the safe ones.
func TestAgenteMira(t *testing.T) {
	ctx := context.Background()
	k := cluster()
	m := newMem(store.InfraMirar)
	a := &Agente{Fuentes: fuentes(k), Store: m}
	if err := a.Mirar(ctx); err != nil {
		t.Fatal(err)
	}
	if len(m.hechos) != 0 || len(m.abiertos) != 1 {
		t.Fatalf("%+v %+v", m.hechos, m.abiertos)
	}
}
