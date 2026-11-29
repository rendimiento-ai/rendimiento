package pipeline

import (
	"bytes"
	"errors"
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

type slotFalso struct {
	mu              sync.Mutex
	soltado, vuelto int
}

func (s *slotFalso) Soltar() { s.mu.Lock(); s.soltado++; s.mu.Unlock() }
func (s *slotFalso) Volver(context.Context) error {
	s.mu.Lock()
	s.vuelto++
	s.mu.Unlock()
	return nil
}

func nodoTaq(name, cpu string, taints ...corev1.Taint) *corev1.Node {
	return &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{"kubernetes.io/arch": archPrincipal}},
		Spec: corev1.NodeSpec{Taints: taints},
		Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}},
			Allocatable: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(cpu), corev1.ResourceMemory: resource.MustParse("8Gi")}}}
}

func podTaq(cpu string) *corev1.Pod {
	return &corev1.Pod{Spec: corev1.PodSpec{Containers: []corev1.Container{{Image: "node:22",
		Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(cpu), corev1.ResourceMemory: resource.MustParse("1Gi")}}}}}}
}

func nodoFijado(p *corev1.Pod) string {
	if p.Spec.Affinity == nil || p.Spec.Affinity.NodeAffinity == nil || p.Spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution == nil {
		return ""
	}
	for _, e := range p.Spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms[0].MatchExpressions {
		if e.Key == "kubernetes.io/hostname" && e.Operator == corev1.NodeSelectorOpIn {
			return e.Values[0]
		}
	}
	return ""
}

// Three steps of 2 CPU and room for two: each is pinned to a node with room
// (the second does not pick the first's), the third waits without its slot
// and goes when one ends; a tainted node and the control plane are passed over.
func TestTaquilla(t *testing.T) {
	defer func(m time.Duration) { taquillaMira = m }(taquillaMira)
	taquillaMira = 20 * time.Millisecond
	cs := fake.NewSimpleClientset(
		nodoTaq("worker1", "4"), nodoTaq("worker2", "4"),
		nodoTaq("plano", "8", corev1.Taint{Key: "node-role.kubernetes.io/control-plane", Effect: corev1.TaintEffectNoSchedule}),
		// An app already holds 1.9 CPU on each worker.
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "app-1", Namespace: "a"}, Spec: corev1.PodSpec{NodeName: "worker1", Containers: []corev1.Container{{Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("1900m")}}}}}},
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "app-2", Namespace: "a"}, Spec: corev1.PodSpec{NodeName: "worker2", Containers: []corev1.Container{{Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("1900m")}}}}}},
	)
	k := &KubeExecutor{Client: cs, Namespace: "builds"}
	ctx := context.Background()
	var w bytes.Buffer
	p1, n1, lib1, err := k.colocar(ctx, &w, "run-1-a", podTaq("2"), nil)
	if err != nil || n1 == "" || nodoFijado(p1) != n1 {
		t.Fatalf("the first: %q %v", n1, err)
	}
	_, n2, lib2, _ := k.colocar(ctx, &w, "run-1-b", podTaq("2"), nil)
	if n2 == "" || n2 == n1 {
		t.Fatalf("the second went to the first's node: %q %q", n1, n2)
	}
	defer lib2()

	// The third waits: no room left, the control plane not for it.
	slot := &slotFalso{}
	var w3 bytes.Buffer
	var mu sync.Mutex
	got := make(chan string, 1)
	go func() {
		_, n, lib, _ := k.colocar(ConSoltador(ctx, slot), &syncWriter{w: &w3, mu: &mu}, "run-2-a", podTaq("2"), nil)
		defer lib()
		got <- n
	}()
	time.Sleep(150 * time.Millisecond)
	select {
	case n := <-got:
		t.Fatalf("the third did not wait: %q", n)
	default:
	}
	mu.Lock()
	log := w3.String()
	mu.Unlock()
	if !strings.Contains(log, "waiting for room: it asks for 2 of CPU") || !strings.Contains(log, "the most free is 100m") {
		t.Fatalf("its log: %s", log)
	}
	slot.mu.Lock()
	if slot.soltado != 1 {
		t.Errorf("waiting, it kept its slot: %+v", slot)
	}
	slot.mu.Unlock()
	lib1() // the first step ends
	select {
	case n := <-got:
		if n != n1 {
			t.Fatalf("the third went to %q, not the freed %q", n, n1)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the third never started")
	}
	slot.mu.Lock()
	if slot.vuelto != 1 {
		t.Errorf("it did not take a slot again: %+v", slot)
	}
	slot.mu.Unlock()

	// A pod no node can ever take is not held: the scheduler says why.
	if _, n, _, _ := k.colocar(ctx, &w, "run-3-a", podTaq("6"), nil); n != "" {
		t.Fatalf("a pod too big for any node was pinned to %q", n)
	}
}

// The matching rules: taints, the node selector, required and preferred affinity.
func TestTaquillaAfinidad(t *testing.T) {
	ratos := *nodoTaq("desktop", "4", corev1.Taint{Key: TaintARatos, Value: "true", Effect: corev1.TaintEffectNoSchedule})
	ratos.Labels[LabelConstruye] = "si"
	sinCI := *nodoTaq("gpu", "4")
	sinCI.Labels[LabelConstruye] = SinCI
	p := podTaq("1")
	if tolera(p, ratos) {
		t.Error("tolerated a taint it does not tolerate")
	}
	p.Spec.Tolerations = []corev1.Toleration{{Key: TaintARatos, Operator: corev1.TolerationOpExists, Effect: corev1.TaintEffectNoSchedule}}
	if !tolera(p, ratos) {
		t.Error("its toleration")
	}
	p.Spec.Affinity = &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{
		RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{NodeSelectorTerms: []corev1.NodeSelectorTerm{{MatchExpressions: []corev1.NodeSelectorRequirement{
			{Key: LabelConstruye, Operator: corev1.NodeSelectorOpNotIn, Values: []string{SinCI}}}}}},
		PreferredDuringSchedulingIgnoredDuringExecution: []corev1.PreferredSchedulingTerm{{Weight: 60, Preference: corev1.NodeSelectorTerm{MatchExpressions: []corev1.NodeSelectorRequirement{
			{Key: LabelConstruye, Operator: corev1.NodeSelectorOpIn, Values: []string{"si"}}}}}},
	}}
	if afin(p, sinCI) || !afin(p, ratos) {
		t.Error("required affinity")
	}
	f := &foto{nodos: []corev1.Node{*nodoTaq("worker1", "4"), ratos}, libre: map[string][2]int64{"worker1": {3000, 8 << 30}, "desktop": {2000, 8 << 30}}}
	if cabe, _ := f.donde(p); len(cabe) != 2 || cabe[0] != "desktop" {
		t.Fatalf("the preferred node first, though it has less room: %v", cabe)
	}
}

// Three steps asking in the same instant for a node with room for two: two
// are pinned there and the third waits, never three on it (run 2035).
func TestTaquillaAlMismoTiempo(t *testing.T) {
	defer func(m time.Duration) { taquillaMira = m }(taquillaMira)
	taquillaMira = 20 * time.Millisecond
	cs := fake.NewSimpleClientset(nodoTaq("desktop", "4"))
	// A real cluster takes a while to answer: without one look at a time,
	// the three looks overlap and all see the node free.
	defer func() { taquillaTrasMirar = nil }()
	taquillaTrasMirar = func() { time.Sleep(50 * time.Millisecond) }
	k := &KubeExecutor{Client: cs, Namespace: "builds"}
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	var mu sync.Mutex
	puestos := 0
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			var w bytes.Buffer
			_, n, _, err := k.colocar(ctx, &syncWriter{w: &w, mu: &sync.Mutex{}}, "run-7-"+string(rune('a'+i)), podTaq("1500m"), nil)
			if err == nil && n != "" {
				mu.Lock()
				puestos++
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	if puestos != 2 {
		t.Fatalf("%d steps were placed on a node with room for two", puestos)
	}
}

// A step waiting for room gave its slot back, and another step took it and
// runs on. Cancelled, the waiting one returns at once, without waiting for
// a slot again, and gives back none of the others'.
func TestTaquillaCanceladaNoEsperaTurno(t *testing.T) {
	defer func(m time.Duration) { taquillaMira = m }(taquillaMira)
	taquillaMira = 20 * time.Millisecond
	cs := fake.NewSimpleClientset(nodoTaq("worker1", "4"),
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "app-1", Namespace: "a"}, Spec: corev1.PodSpec{NodeName: "worker1", Containers: []corev1.Container{{Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("3")}}}}}})
	k := &KubeExecutor{Client: cs, Namespace: "builds"}
	sem := make(chan struct{}, 1)
	sem <- struct{}{} // this step's slot
	slot := &lugar{sem: sem, tiene: true}
	ctx, cancel := context.WithCancel(context.Background())
	var mu sync.Mutex
	var w bytes.Buffer
	fin := make(chan error, 1)
	go func() {
		_, _, lib, err := k.colocar(ConSoltador(ctx, slot), &syncWriter{w: &w, mu: &mu}, "run-1-a", podTaq("2"), nil)
		lib()
		fin <- err
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		slot.mu.Lock()
		tiene := slot.tiene
		slot.mu.Unlock()
		if !tiene {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("waiting, it kept its slot")
		}
		time.Sleep(5 * time.Millisecond)
	}
	sem <- struct{}{} // a long step takes the slot it gave back
	cancel()
	select {
	case err := <-fin:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled, it waited for a slot")
	}
	slot.Soltar() // what the Runner does after Execute
	if len(sem) != 1 || slot.tiene {
		t.Fatalf("the long step's slot was given back: %d in use, tiene=%v", len(sem), slot.tiene)
	}
}
