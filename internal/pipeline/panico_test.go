package pipeline

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes/fake"
)

// execPanico panics on the steps it is told to; the others succeed, or
// (lento) run until the run is stopped.
type execPanico struct {
	panico map[string]bool
	lento  map[string]bool
}

func (e execPanico) Execute(ctx context.Context, _ string, _ Source, s Step, w io.Writer) StepResult {
	if e.lento[s.ID] {
		<-ctx.Done()
		return StepResult{Status: StatusFailed, Message: "pod deleted"}
	}
	if e.panico[s.ID] {
		var m map[string]int
		m["boom"]++ // a nil map: a panic of the runtime's
	}
	io.WriteString(w, "ok "+s.ID)
	return StepResult{Status: StatusSucceeded}
}

// recorderGuarda keeps each step's log and last result; its StepLog
// panics for the steps in rompe.
type recorderGuarda struct {
	mu    sync.Mutex
	logs  map[string]*bytes.Buffer
	res   map[string]StepResult
	rompe map[string]bool
}

func (g *recorderGuarda) StepUpdate(_ string, id string, r StepResult) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.res == nil {
		g.res = map[string]StepResult{}
	}
	g.res[id] = r
}

func (g *recorderGuarda) StepLog(_ string, id string) io.WriteCloser {
	if g.rompe[id] {
		panic("the log store went away")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.logs == nil {
		g.logs = map[string]*bytes.Buffer{}
	}
	b := &bytes.Buffer{}
	g.logs[id] = b
	return nopCloser{&syncWriter{w: b, mu: &g.mu}}
}

func (g *recorderGuarda) log(id string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if b := g.logs[id]; b != nil {
		return b.String()
	}
	return ""
}

func correr(t *testing.T, r *Runner, steps []Step) map[string]StepResult {
	t.Helper()
	got := make(chan map[string]StepResult, 1)
	go func() {
		res, err := r.Run(context.Background(), "1", Source{}, steps)
		if err != nil {
			t.Error(err)
		}
		got <- res
	}()
	select {
	case res := <-got:
		return res
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return after a step panicked")
		return nil
	}
}

// A step whose executor panics fails, with the panic and its stack in its
// log; the step after it is skipped, the one beside it stopped, and every
// slot of the Runner is free again.
func TestPanicoEnUnPaso(t *testing.T) {
	rec := &recorderGuarda{}
	r := NewRunner(execPanico{panico: map[string]bool{"b": true}, lento: map[string]bool{"a": true}}, rec, 2)
	r.Log = slog.New(slog.DiscardHandler)
	res := correr(t, r, []Step{{ID: "a"}, {ID: "b"}, {ID: "c", DependsOn: []string{"b"}}})
	if b := res["b"]; b.Status != StatusFailed || !strings.Contains(b.Message, "the step panicked") || !strings.Contains(b.Message, "nil map") {
		t.Fatalf("b = %+v", b)
	}
	if c := res["c"]; c.Status != StatusSkipped {
		t.Errorf("c = %+v", c)
	}
	if a := res["a"]; a.Status != StatusSkipped || !strings.Contains(a.Message, "b failed") {
		t.Errorf("a = %+v", a)
	}
	if log := rec.log("b"); !strings.Contains(log, "rendimiento: the step panicked") || !strings.Contains(log, "goroutine") {
		t.Errorf("b's log has no stack: %q", log)
	}
	if got := rec.res["b"]; got.Status != StatusFailed {
		t.Errorf("b was recorded as %+v", got)
	}
	if n := r.turnos.ocupados(); n != 0 {
		t.Fatalf("%d slots left taken", n)
	}
	// The Runner goes on: a run after it has both its slots.
	r.Exec = execPanico{}
	res = correr(t, r, []Step{{ID: "x"}, {ID: "y"}})
	if res["x"].Status != StatusSucceeded || res["y"].Status != StatusSucceeded {
		t.Fatalf("the next run: %+v", res)
	}
}

// A panic in the Recorder, outside the executor, fails the step and
// stops the run the same way, and gives its slot back.
func TestPanicoEnElRecorder(t *testing.T) {
	rec := &recorderGuarda{rompe: map[string]bool{"b": true}}
	r := NewRunner(execPanico{lento: map[string]bool{"a": true}}, rec, 2)
	r.Log = slog.New(slog.DiscardHandler)
	r.Log = slog.New(slog.DiscardHandler)
	res := correr(t, r, []Step{{ID: "a"}, {ID: "b"}, {ID: "c", DependsOn: []string{"b"}}})
	if b := res["b"]; b.Status != StatusFailed || !strings.Contains(b.Message, "log store went away") {
		t.Fatalf("b = %+v", b)
	}
	if res["a"].Status != StatusSkipped || res["c"].Status != StatusSkipped {
		t.Errorf("a, c = %+v, %+v", res["a"], res["c"])
	}
	if n := r.turnos.ocupados(); n != 0 {
		t.Fatalf("%d slots left taken", n)
	}
}

// panicaAlEmpezar is a step's log that panics when the taquilla says the
// step starts.
type panicaAlEmpezar struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (p *panicaAlEmpezar) Write(b []byte) (int, error) {
	if strings.Contains(string(b), "the step starts") {
		panic("the log went away")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.b.Write(b)
}

// A panic in the taquilla neither keeps its decision locked nor the room
// it set aside: the next step gets both.
func TestPanicoEnLaTaquilla(t *testing.T) {
	defer func(m time.Duration) { taquillaMira = m }(taquillaMira)
	taquillaMira = 20 * time.Millisecond
	k := &KubeExecutor{Client: fake.NewSimpleClientset(nodoTaq("worker1", "4")), Namespace: "builds"}
	ctx := context.Background()

	// A look that panics, with the decision held.
	func() {
		defer func() { _ = recover() }()
		k.colocar(ctx, io.Discard, "run-p-a", podTaq("1"), func(*foto, func(string) bool) (*corev1.Pod, string, bool) { panic("alt") })
	}()
	if !k.taq().decide.TryLock() {
		t.Fatal("the decision stayed locked after a panic")
	}
	k.taq().decide.Unlock()

	// A log that panics after the room was set aside.
	_, _, lib1, _ := k.colocar(ctx, io.Discard, "run-p-b", podTaq("3"), nil)
	paniqueo := make(chan any, 1)
	go func() {
		defer func() { paniqueo <- recover() }()
		k.colocar(ConSoltador(ctx, &slotFalso{}), &panicaAlEmpezar{}, "run-p-c", podTaq("2"), nil)
	}()
	time.Sleep(100 * time.Millisecond) // it waits for the room run-p-b holds
	lib1()
	select {
	case v := <-paniqueo:
		if v == nil {
			t.Fatal("the log did not panic")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the waiting step never got the room")
	}
	k.taq().mu.Lock()
	n := len(k.taq().apartados)
	k.taq().mu.Unlock()
	if n != 0 {
		t.Fatalf("%d rooms left set aside after the panic", n)
	}
	// All 4 CPU are free again.
	_, nodo, lib, err := k.colocar(ctx, io.Discard, "run-p-d", podTaq("4"), nil)
	if err != nil || nodo != "worker1" {
		t.Fatalf("the next step: %q %v", nodo, err)
	}
	lib()
}
