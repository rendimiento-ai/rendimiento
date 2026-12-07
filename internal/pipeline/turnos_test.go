package pipeline

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"
)

func TestRangos(t *testing.T) {
	// a → b → c, and a → d; e has no history.
	steps := []Step{
		{ID: "a"},
		{ID: "b", DependsOn: []string{"a"}},
		{ID: "c", DependsOn: []string{"b"}},
		{ID: "d", DependsOn: []string{"a"}},
		{ID: "e"},
	}
	dur := map[string]time.Duration{"a": time.Minute, "b": 2 * time.Minute, "c": 3 * time.Minute, "d": 10 * time.Minute}
	r := rangos(steps, dur, 4*time.Minute)
	want := map[string]time.Duration{"a": 11 * time.Minute, "b": 5 * time.Minute, "c": 3 * time.Minute, "d": 10 * time.Minute, "e": 4 * time.Minute}
	for id, w := range want {
		if r[id] != w {
			t.Errorf("rank of %s = %s, want %s", id, r[id], w)
		}
	}
	// Without history, a step counts as a minute: the rank is the length
	// of its longest chain.
	r = rangos(steps, nil, 0)
	if r["a"] != 3*time.Minute || r["e"] != time.Minute {
		t.Errorf("without history: a = %s, e = %s", r["a"], r["e"])
	}
}

// quien says which of the places holds a slot.
func quien(t *testing.T, ls map[string]*lugar) string {
	t.Helper()
	var con []string
	for n, l := range ls {
		if l.tiene() {
			con = append(con, n)
		}
	}
	if len(con) != 1 {
		t.Fatalf("%d places hold the only slot: %v", len(con), con)
	}
	return con[0]
}

// A free slot goes to a deploy's step first, then to the step of higher
// rank, then to the one that came first, whatever order they asked in.
func TestTurnosPrioridad(t *testing.T) {
	ts := nuevosTurnos(1)
	ocupa := ts.lugar(false, 0)
	if err := ocupa.Volver(context.Background()); err != nil {
		t.Fatal(err)
	}
	ls := map[string]*lugar{
		"rama-baja":   ts.lugar(false, time.Minute),
		"rama-alta":   ts.lugar(false, 5*time.Minute),
		"rama-baja-2": ts.lugar(false, time.Minute),
		"deploy-baja": ts.lugar(true, time.Minute),
	}
	ts.formar(ls["rama-baja"], ls["rama-alta"])
	ts.formar(ls["rama-baja-2"])
	ts.formar(ls["deploy-baja"])
	ocupa.Soltar()
	for _, want := range []string{"deploy-baja", "rama-alta", "rama-baja", "rama-baja-2"} {
		got := quien(t, ls)
		if got != want {
			t.Fatalf("the slot went to %s, want %s", got, want)
		}
		ls[got].Soltar()
		delete(ls, got)
	}
	if n := ts.ocupados(); n != 0 {
		t.Fatalf("%d slots held at the end", n)
	}
}

// A step of low rank does not wait for ever: once it has waited longer
// than envejece, it goes before any step that came after it, deploy or not.
func TestTurnosEnvejecen(t *testing.T) {
	ahora := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	ts := nuevosTurnos(1)
	ts.ahora = func() time.Time { return ahora }
	ocupa := ts.lugar(true, 0)
	if err := ocupa.Volver(context.Background()); err != nil {
		t.Fatal(err)
	}
	viejo := ts.lugar(false, 0)
	ts.formar(viejo)

	// Five minutes on, a deploy's step of high rank goes first.
	ahora = ahora.Add(5 * time.Minute)
	d1 := ts.lugar(true, time.Hour)
	ts.formar(d1)
	ocupa.Soltar()
	if !d1.tiene() || viejo.tiene() {
		t.Fatal("before it aged, the old branch step went before a deploy's")
	}

	// Past ten minutes, the old step goes before the deploy's waiting.
	d2 := ts.lugar(true, time.Hour)
	ts.formar(d2)
	ahora = ahora.Add(6 * time.Minute)
	d1.Soltar()
	if !viejo.tiene() || d2.tiene() {
		t.Fatal("after waiting 11 minutes, the old step still waited behind a deploy's")
	}
	viejo.Soltar()
	if !d2.tiene() {
		t.Fatal("the deploy's step did not get the slot next")
	}
	d2.Soltar()
}

// A step cancelled while it waits for a slot leaves the line, holds no
// slot, and the slot goes to the next one.
func TestTurnosCancelado(t *testing.T) {
	ts := nuevosTurnos(1)
	ocupa := ts.lugar(false, 0)
	if err := ocupa.Volver(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	espera := ts.lugar(true, time.Hour)
	fin := make(chan error, 1)
	go func() { fin <- espera.Volver(ctx) }()
	for enFila := func() bool { ts.mu.Lock(); defer ts.mu.Unlock(); return ts.prio.Len() > 0 }; !enFila(); {
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case err := <-fin:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled, it kept waiting")
	}
	otro := ts.lugar(false, 0)
	ts.formar(otro)
	ocupa.Soltar()
	if espera.tiene() || !otro.tiene() || ts.ocupados() != 1 {
		t.Fatalf("after the cancel: espera=%v otro=%v held=%d", espera.tiene(), otro.tiene(), ts.ocupados())
	}
	otro.Soltar()
	otro.Soltar() // once
	if ts.ocupados() != 0 {
		t.Fatalf("%d slots held", ts.ocupados())
	}
}

// execUnidades runs each step for its duration in units, and notes the
// order the steps started in.
type execUnidades struct {
	unidad time.Duration
	dur    map[string]int
	mu     sync.Mutex
	orden  []string
}

func (e *execUnidades) Execute(ctx context.Context, _ string, _ Source, s Step, _ io.Writer) StepResult {
	e.mu.Lock()
	e.orden = append(e.orden, s.ID)
	e.mu.Unlock()
	select {
	case <-time.After(time.Duration(e.dur[s.ID]) * e.unidad):
		return StepResult{Status: StatusSucceeded}
	case <-ctx.Done():
		return StepResult{Status: StatusFailed}
	}
}

type duracionesFijas map[string]time.Duration

func (d duracionesFijas) DuracionesDePasos(context.Context, string) (map[string]time.Duration, time.Duration, error) {
	return d, time.Minute, nil
}

// Two slots; a long step with a long one after it, and four short ones.
// By arrival (as the Runner did before), the short ones go first and the
// long chain starts late: S1 S2, S3 S4, L, D end at 6 units. By rank, L
// starts at once and D as soon as L ends: 4 units, the shortest possible.
func TestRunnerCaminoCritico(t *testing.T) {
	const u = 60 * time.Millisecond
	e := &execUnidades{unidad: u, dur: map[string]int{"S1": 1, "S2": 1, "S3": 1, "S4": 1, "L": 2, "D": 2}}
	r := NewRunner(e, nopRecorder{}, 2)
	r.Duraciones = duracionesFijas{"S1": time.Minute, "S2": time.Minute, "S3": time.Minute, "S4": time.Minute, "L": 2 * time.Minute, "D": 2 * time.Minute}
	steps := []Step{{ID: "S1"}, {ID: "S2"}, {ID: "S3"}, {ID: "S4"}, {ID: "L"}, {ID: "D", DependsOn: []string{"L"}}}
	inicio := time.Now()
	res, err := r.Run(context.Background(), "1", Source{App: "tienda"}, steps)
	if err != nil {
		t.Fatal(err)
	}
	tardo := time.Since(inicio)
	for id, s := range res {
		if s.Status != StatusSucceeded {
			t.Fatalf("%s = %+v", id, s)
		}
	}
	pos := map[string]int{}
	for i, id := range e.orden {
		pos[id] = i
	}
	if pos["L"] > 1 {
		t.Errorf("L started %d-th, not with the first two: %v", pos["L"]+1, e.orden)
	}
	if pos["D"] > pos["S4"] {
		t.Errorf("D started after S4: %v", e.orden)
	}
	if tardo >= 5*u {
		t.Errorf("the run took %s, %.1f units; by rank it takes 4", tardo, float64(tardo)/float64(u))
	}
	if n := r.turnos.ocupados(); n != 0 {
		t.Fatalf("%d slots held at the end", n)
	}
}

// A deploy's step gets the next free slot before a branch's step that was
// waiting already.
func TestRunnerDeployPrimero(t *testing.T) {
	const u = 40 * time.Millisecond
	e := &execUnidades{unidad: u, dur: map[string]int{"rama-1": 3, "rama-2": 1, "deploy": 1}}
	r := NewRunner(e, nopRecorder{}, 1)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		r.Run(context.Background(), "1", Source{}, []Step{{ID: "rama-1"}, {ID: "rama-2"}})
	}()
	for r.turnos.ocupados() == 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(u)
	r.Run(context.Background(), "2", Source{Deploy: true}, []Step{{ID: "deploy"}})
	wg.Wait()
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.orden) != 3 || e.orden[1] != "deploy" {
		t.Fatalf("started in order %v; the deploy's step should go second", e.orden)
	}
}
