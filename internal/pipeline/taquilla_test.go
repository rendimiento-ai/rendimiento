package pipeline

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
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
	ts := nuevosTurnos(1)
	slot := ts.lugar(false, 0) // this step's slot
	if err := slot.Volver(context.Background()); err != nil {
		t.Fatal(err)
	}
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
		if !slot.tiene() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("waiting, it kept its slot")
		}
		time.Sleep(5 * time.Millisecond)
	}
	largo := ts.lugar(false, 0) // a long step takes the slot it gave back
	if err := largo.Volver(context.Background()); err != nil {
		t.Fatal(err)
	}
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
	if ts.ocupados() != 1 || slot.tiene() || !largo.tiene() {
		t.Fatalf("the long step's slot was given back: %d in use, tiene=%v", ts.ocupados(), slot.tiene())
	}
}

// ejecTaquilla is a Runner's executor for TestTaquillaCancelado: «largo»
// holds its slot until hecho is closed, whatever its context says (a step
// that will not end soon), «rapido» ends at once, and any other step waits
// for room in the taquilla, then fails if it was cancelled meanwhile, as a
// real step's pod would not be made.
type ejecTaquilla struct {
	k      *KubeExecutor
	hecho  chan struct{}
	dentro chan string // the step that got a slot and started
}

func (e *ejecTaquilla) Execute(ctx context.Context, runID string, _ Source, s Step, w io.Writer) StepResult {
	switch s.ID {
	case "largo", "rapido":
		e.dentro <- s.ID
		if s.ID == "largo" {
			<-e.hecho
		}
		return StepResult{Status: StatusSucceeded}
	}
	_, _, lib, err := e.k.colocar(ctx, w, runID+"-"+s.ID, podTaq("2"), nil)
	defer lib()
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return StepResult{Status: StatusFailed, Message: err.Error()}
	}
	return StepResult{Status: StatusSucceeded}
}

// A step cancelled while it waits for room ends at once: it does not wait for
// a Runner slot that a long step of another run holds (pendiente 210), nor
// when it was already waiting for one, to go on without the cluster's lists
// or with room found. And it takes no slot with it: the long step still runs
// alone, and the next one goes only when it ends.
func TestTaquillaCancelado(t *testing.T) {
	defer func(m time.Duration) { taquillaMira = m }(taquillaMira)
	taquillaMira = 20 * time.Millisecond
	// Where the cancel finds it: in line; going on without the cluster's
	// lists, waiting for a slot; or with room found, waiting for a slot.
	for _, cuando := range []string{"en la fila", "sin listas", "con lugar"} {
		t.Run(cuando, func(t *testing.T) { taquillaCancelado(t, cuando) })
	}
}

func taquillaCancelado(t *testing.T, cuando string) {
	// 2 CPU fit on the node when empty, but an app holds 3.9 of its 4.
	cs := fake.NewSimpleClientset(nodoTaq("worker1", "4"),
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "app-1", Namespace: "a"}, Spec: corev1.PodSpec{NodeName: "worker1", Containers: []corev1.Container{{Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("3900m")}}}}}})
	var caido atomic.Bool // the API stops answering the taquilla's lists
	var fallos atomic.Int32
	cs.PrependReactor("list", "nodes", func(k8stesting.Action) (bool, runtime.Object, error) {
		if caido.Load() {
			fallos.Add(1)
			return true, nil, errors.New("the API is not answering")
		}
		return false, nil, nil
	})
	e := &ejecTaquilla{k: &KubeExecutor{Client: cs, Namespace: "builds"}, hecho: make(chan struct{}), dentro: make(chan string, 3)}
	var una sync.Once
	terminar := func() { una.Do(func() { close(e.hecho) }) }
	r := NewRunner(e, nopRecorder{}, 1)
	ctx2, cancel2 := context.WithCancel(context.Background())
	var corren sync.WaitGroup
	correr := func(ctx context.Context, runID, paso string) chan map[string]StepResult {
		res := make(chan map[string]StepResult, 1)
		corren.Add(1)
		go func() {
			defer corren.Done()
			out, _ := r.Run(ctx, runID, Source{}, []Step{{ID: paso}})
			res <- out
		}()
		return res
	}
	// Whatever happens, no run outlives the test.
	defer func() { terminar(); cancel2(); corren.Wait() }()
	esperar := func(que string, ok func() bool) {
		t.Helper()
		for fin := time.Now().Add(2 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(fin) {
				t.Fatal(que)
			}
		}
	}
	enFila := func() int {
		tq := e.k.taq()
		tq.mu.Lock()
		defer tq.mu.Unlock()
		return len(tq.fila)
	}

	// Run 2's step takes the only slot, finds no room and gives the slot back.
	fin2 := correr(ctx2, "run-2", "espera")
	esperar("the step never waited in line without its slot", func() bool { return enFila() == 1 && r.turnos.ocupados() == 0 })
	// Run 1's long step takes it.
	correr(context.Background(), "run-1", "largo")
	if s := <-e.dentro; s != "largo" {
		t.Fatalf("%s started, not the long step", s)
	}
	switch cuando {
	case "sin listas":
		// Without the lists the step goes on as before, and first waits
		// for a slot again.
		caido.Store(true)
		esperar("the taquilla did not look again", func() bool { return fallos.Load() > 0 })
		time.Sleep(50 * time.Millisecond)
	case "con lugar":
		// The app ends: there is room, and the step waits for a slot again.
		if err := cs.CoreV1().Pods("a").Delete(context.Background(), "app-1", metav1.DeleteOptions{}); err != nil {
			t.Fatal(err)
		}
		esperar("the step did not set its room aside", func() bool {
			tq := e.k.taq()
			tq.mu.Lock()
			defer tq.mu.Unlock()
			_, ok := tq.apartados["run-2-espera"]
			return ok
		})
		time.Sleep(50 * time.Millisecond)
	}

	cancel2()
	select {
	case res := <-fin2:
		if got := res["espera"]; got.Status != StatusSkipped || got.Message != "run cancelled" {
			t.Errorf("the cancelled step: %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("the cancelled run did not end: its step waits for a slot")
	}
	if enFila() != 0 {
		t.Error("the cancelled step is still in line")
	}
	tq := e.k.taq()
	tq.mu.Lock()
	if len(tq.apartados) != 0 {
		t.Errorf("the cancelled step kept room set aside: %v", tq.apartados)
	}
	tq.mu.Unlock()

	// One slot, held by the long step: the next step waits for it.
	if n := r.turnos.ocupados(); n != 1 {
		t.Fatalf("%d slots taken, not the long step's one", n)
	}
	correr(context.Background(), "run-3", "rapido")
	select {
	case s := <-e.dentro:
		t.Fatalf("%s started beside the long step, with one slot", s)
	case <-time.After(200 * time.Millisecond):
	}
	terminar()
	select {
	case s := <-e.dentro:
		if s != "rapido" {
			t.Fatalf("%s started, not the next step", s)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the next step never started")
	}
	corren.Wait()
	if n := r.turnos.ocupados(); n != 0 {
		t.Fatalf("%d slots still taken with nothing running", n)
	}
}

// EASY backfilling (pendiente 214): a step that waited past taquillaTurno
// blocks later ones only on the nodes it could use itself. A asks for 6
// CPU, so only the big node could ever take it: a later step goes to a Pi
// at once, but not to the big node, which stays A's; a step that is not
// old yet blocks nobody.
func TestTaquillaBackfilling(t *testing.T) {
	grande := *nodoTaq("p0dxd", "8")
	pi := *nodoTaq("pi1", "4")
	tolerante := podTaq("1")
	f := &foto{nodos: []corev1.Node{grande, pi}, libre: map[string][2]int64{}}
	viejo := &turno{pod: "run-1-a", desde: time.Now().Add(-2 * taquillaTurno), spec: podTaq("6")}
	nuevo := &turno{pod: "run-1-b", desde: time.Now().Add(-taquillaTurno / 2), spec: podTaq("6")}
	for _, c := range []struct {
		name  string
		fila  []*turno
		nodo  string
		turno bool
	}{
		{"a Pi the old step could never use", []*turno{viejo}, "pi1", true},
		{"the big node the old step waits for", []*turno{viejo}, "p0dxd", false},
		{"a step ahead not old yet", []*turno{nuevo}, "p0dxd", true},
		{"an old step with no spec blocks everywhere, as before", []*turno{{pod: "x", desde: viejo.desde}}, "pi1", false},
		{"a node not in the look", []*turno{viejo}, "otro", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			k := &KubeExecutor{}
			yo := &turno{pod: "yo", desde: time.Now(), spec: tolerante}
			k.taq().fila = append(append([]*turno{}, c.fila...), yo)
			if got := k.miTurno(yo, c.nodo, f); got != c.turno {
				t.Fatalf("miTurno on %s = %v", c.nodo, got)
			}
		})
	}
	// A tainted node the old step does not tolerate is not its either.
	rato := *nodoTaq("desktop", "16", corev1.Taint{Key: TaintARatos, Value: "true", Effect: corev1.TaintEffectNoSchedule})
	f.nodos = append(f.nodos, rato)
	k := &KubeExecutor{}
	yo := &turno{pod: "yo", desde: time.Now(), spec: tolerante}
	k.taq().fila = []*turno{viejo, yo}
	if !k.miTurno(yo, "desktop", f) {
		t.Fatal("a node the old step does not tolerate was kept for it")
	}
}

// The same, through colocar: the old step waits for the big node, busy; a
// small step that comes later is placed on the free Pi at once.
func TestTaquillaBackfillingColocar(t *testing.T) {
	defer func(m time.Duration) { taquillaMira = m }(taquillaMira)
	taquillaMira = 20 * time.Millisecond
	cs := fake.NewSimpleClientset(nodoTaq("p0dxd", "8"), nodoTaq("pi1", "4"),
		// Something holds 4 CPU of the big node: 6 do not fit now.
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "app-1", Namespace: "a"}, Spec: corev1.PodSpec{NodeName: "p0dxd", Containers: []corev1.Container{{Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("4")}}}}}},
	)
	k := &KubeExecutor{Client: cs, Namespace: "builds"}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _, _, _, _ = k.colocar(ctx, io.Discard, "run-1-grande", podTaq("6"), nil) }()
	// It is in line; make it old.
	deadline := time.Now().Add(2 * time.Second)
	for {
		k.taq().mu.Lock()
		n := len(k.taq().fila)
		if n == 1 {
			k.taq().fila[0].desde = time.Now().Add(-2 * taquillaTurno)
		}
		k.taq().mu.Unlock()
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the big step never got in line")
		}
		time.Sleep(10 * time.Millisecond)
	}
	done := make(chan string, 1)
	go func() {
		_, n, lib, _ := k.colocar(ctx, io.Discard, "run-2-chico", podTaq("1"), nil)
		lib()
		done <- n
	}()
	select {
	case n := <-done:
		if n != "pi1" {
			t.Fatalf("the small step went to %q", n)
		}
	case <-time.After(time.Second):
		t.Fatal("the small step waited behind the big one for a node the big one cannot use")
	}
}

// With informers (encargo 61), the taquilla reads nodes and pods from
// memory: five steps waiting and one step ending make no LIST at all (each
// look used to make two). What a pod holds still counts, as its informer
// sees it, and the steps that wait go when one ends.
func TestTaquillaVistasSinList(t *testing.T) {
	defer func(m time.Duration) { taquillaMira = m }(taquillaMira)
	taquillaMira = 20 * time.Millisecond
	cs := fake.NewSimpleClientset(nodoTaq("worker1", "4"),
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "app-1", Namespace: "a"}, Spec: corev1.PodSpec{NodeName: "worker1",
			Containers: []corev1.Container{{Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("1")}}}}}})
	var lists atomic.Int32
	cs.PrependReactor("list", "*", func(k8stesting.Action) (bool, runtime.Object, error) {
		lists.Add(1)
		return false, nil, nil
	})
	k := &KubeExecutor{Client: cs, Namespace: "builds", Vistas: true}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// The first look starts the informers; wait for them to sync.
	if _, err := k.mirar(ctx); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !k.taq().vistas.Load() {
		if time.Now().After(deadline) {
			t.Fatal("the informers never synced")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// What app-1 holds is seen: 3 CPU left, so one 2-CPU step fits.
	_, n, libPrimero, err := k.colocar(ctx, io.Discard, "run-1-a", podTaq("2"), nil)
	if err != nil || n != "worker1" {
		t.Fatalf("the first: %q %v", n, err)
	}
	lists.Store(0)
	got := make(chan string, 5)
	for i := range 5 {
		go func() {
			_, n, lib, _ := k.colocar(ctx, io.Discard, "run-2-"+string(rune('a'+i)), podTaq("2"), nil)
			lib()
			got <- n
		}()
	}
	time.Sleep(200 * time.Millisecond) // they all look, wait, look again
	select {
	case n := <-got:
		t.Fatalf("a step went without room: %q", n)
	default:
	}
	libPrimero() // a step ends: one of the five goes, then the next…
	for range 5 {
		select {
		case <-got:
		case <-time.After(3 * time.Second):
			t.Fatal("the waiting steps did not go as room was freed")
		}
	}
	if n := lists.Load(); n != 0 {
		t.Fatalf("%d LIST while steps waited and ended; with informers there should be none", n)
	}
}

// A pod kept by the informer holds only what the taquilla reads.
func TestRecortarPod(t *testing.T) {
	always := corev1.ContainerRestartPolicyAlways
	p := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "x", Namespace: "a", Annotations: map[string]string{"big": strings.Repeat("y", 1000)}},
		Spec: corev1.PodSpec{NodeName: "worker1",
			Containers:     []corev1.Container{{Name: "c", Image: "node:22", Env: []corev1.EnvVar{{Name: "A", Value: "b"}}, Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("500m")}}}},
			InitContainers: []corev1.Container{{Name: "side", RestartPolicy: &always, Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("100m")}}}}},
		Status: corev1.PodStatus{Phase: corev1.PodRunning, Message: "long"}}
	o, _ := recortarPod(p)
	r := o.(*corev1.Pod)
	if r.Annotations != nil || r.Spec.Containers[0].Image != "" || r.Spec.Containers[0].Env != nil || r.Status.Message != "" {
		t.Fatalf("kept too much: %+v", r)
	}
	if c, _ := Pide(r); c != 600 || r.Spec.NodeName != "worker1" || r.Status.Phase != corev1.PodRunning {
		t.Fatalf("lost what counts: %d %+v", c, r)
	}
}

// Two simultaneous runs. Only worker3 can fit the older browser suite
// once its current CI reservation ends. The other workers must stay usable.
func TestTaquillaDosEjecuciones(t *testing.T) {
	k := &KubeExecutor{}
	viejo := &turno{spec: podTaq("2050m"), desde: time.Now().Add(-2 * taquillaTurno)}
	yo := &turno{spec: podTaq("1050m"), desde: time.Now()}
	k.taq().fila = []*turno{viejo, yo}
	f := &foto{nodos: []corev1.Node{*nodoTaq("worker1", "4"), *nodoTaq("worker2", "4"), *nodoTaq("worker3", "4")},
		libre: map[string][2]int64{"worker1": {1897, 3 << 30}, "worker2": {1960, 4 << 30}, "worker3": {275, 3 << 30}},
		finCI: map[string][2]int64{"worker3": {2325, 4 << 30}}}
	if !k.miTurno(yo, "worker2", f) || k.miTurno(yo, "worker3", f) {
		t.Fatal("only worker3 should be protected")
	}
	if got := k.espera(yo, f); !strings.Contains(got, "worker3:275:3221225472:cpu+priority") {
		t.Fatal(got)
	}
	yo.spec = &corev1.Pod{}
	if !k.miTurno(yo, "worker3", f) {
		t.Fatal("a zero request takes nothing from the older step")
	}
	f.libre["worker3"] = [2]int64{2325, 4 << 30}
	yo.spec = podTaq("275m")
	if !k.miTurno(yo, "worker3", f) {
		t.Fatal("the spare 275m should be usable")
	}
	yo.spec = podTaq("276m")
	if k.miTurno(yo, "worker3", f) {
		t.Fatal("must leave 2050m")
	}
	f.libre["worker3"] = [2]int64{3500, 1536 << 20}
	if k.miTurno(yo, "worker3", f) {
		t.Fatal("must also leave memory")
	}
	k.taq().fila = []*turno{yo}
	if !k.miTurno(yo, "worker3", f) {
		t.Fatal("cancelled turn still protected")
	}
}

// EsperanNodo counts the steps that have been in line a while: not one that
// just asked, which the taquilla places at once when there is room.
func TestEsperanNodo(t *testing.T) {
	k := &KubeExecutor{}
	if n := k.EsperanNodo(time.Minute); n != 0 {
		t.Fatalf("%d steps wait with nobody in line", n)
	}
	k.taq().fila = []*turno{{pod: "viejo", desde: time.Now().Add(-2 * time.Minute)}, {pod: "nuevo", desde: time.Now()}}
	if n := k.EsperanNodo(time.Minute); n != 1 {
		t.Fatalf("%d steps wait, want only the old one", n)
	}
}
