package sugerir

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

// pasos makes n steps on a node, the first fallan failed with msg.
func pasos(nodo string, n, fallan int, msg string) []Paso {
	var out []Paso
	for i := range n {
		p := Paso{Run: int64(1000 + i), Nodo: nodo, Status: "succeeded", Started: t0, Finished: t0.Add(time.Minute)}
		if i < fallan {
			p.Status, p.Message = "failed", msg
		}
		out = append(out, p)
	}
	return out
}

func buscar(r Resultado, que, nodo string) *Sugerencia {
	for i := range r.Sugerencias {
		if r.Sugerencias[i].Que == que && r.Sugerencias[i].Nodo == nodo {
			return &r.Sugerencias[i]
		}
	}
	return nil
}

// A node whose steps fail for the node (clones that cannot run) is taken
// out; a healthy one, and one whose failures are the code's like the
// others', stay; one already out is not proposed again.
func TestNodos(t *testing.T) {
	var ps []Paso
	ps = append(ps, pasos("macbook", 246, 35, "step failed: clone exited with code 128")...)
	ps = append(ps, pasos("worker1", 243, 7, "step failed: step exited with code 1")...)
	ps = append(ps, pasos("worker2", 316, 16, "step failed: step exited with code 1")...)
	ps = append(ps, pasos("worker3", 341, 5, "step failed: step exited with code 1")...)
	ps = append(ps, pasos("colorpi", 144, 16, "step failed: step exited with code 1")...)
	ps = append(ps, pasos("apagado", 100, 50, "step failed: clone exited with code 128")...)
	r := Sugerir(Entrada{Pasos: ps, Actual: Actual{ParallelRuns: 3, NodesOff: []string{"apagado"}}}, t0)

	mb := buscar(r, NodoFuera, "macbook")
	if mb == nil || mb.Porque != PorInfra || mb.Infra != 35 {
		t.Fatalf("macbook: %+v", r.Sugerencias)
	}
	cp := buscar(r, NodoFuera, "colorpi")
	if cp == nil || cp.Porque != PorFallas || cp.Tasa < 0.11 {
		t.Fatalf("colorpi fails twice as much as the rest: %+v", r.Sugerencias)
	}
	for _, n := range []string{"worker1", "worker2", "worker3", "apagado"} {
		if s := buscar(r, NodoFuera, n); s != nil {
			t.Errorf("%s taken out: %+v", n, s)
		}
	}
	if len(r.Nodos) != 6 || r.Nodos[0].Nodo != "worker3" || !r.Nodos[5].Fuera {
		t.Fatalf("the nodes' numbers: %+v", r.Nodos)
	}
}

// Few steps say nothing: a node with less than minPasos is left alone.
func TestNodoConPocosPasos(t *testing.T) {
	ps := append(pasos("nuevo", 10, 8, "clone exited with code 128"), pasos("worker1", 100, 1, "exit 1")...)
	if r := Sugerir(Entrada{Pasos: ps}, t0); len(r.Sugerencias) != 0 {
		t.Fatalf("%+v", r.Sugerencias)
	}
}

// Runs at once: no more than the free cores hold, at what a run uses at
// its busiest (here two steps of one core each).
func TestALaVezPorNucleos(t *testing.T) {
	var ps []Paso
	for r := range 20 {
		start := t0.Add(time.Duration(r) * time.Hour)
		ps = append(ps,
			Paso{Run: int64(r), Nodo: "w1", Status: "succeeded", Started: start, Finished: start.Add(10 * time.Minute)},
			Paso{Run: int64(r), Nodo: "w1", Status: "succeeded", Started: start.Add(time.Minute), Finished: start.Add(5 * time.Minute)},
			Paso{Run: int64(r), Nodo: "w1", Status: "succeeded", Started: start.Add(10 * time.Minute), Finished: start.Add(12 * time.Minute)})
	}
	in := Entrada{Pasos: ps, Libres: map[string]int64{"w1": 3000, "w2": 3500, "fuera": 8000}, Actual: Actual{ParallelRuns: 6, StepCPUMillis: 1000, MaxWorkers: 8, NodesOff: []string{"fuera"}}}
	r := Sugerir(in, t0)
	s := buscar(r, ALaVez, "")
	if s == nil || s.Porque != PorNucleos || s.Sugiere != 3 || s.PorCorrida != 2 || s.Nucleos != 6.5 {
		t.Fatalf("at once: %+v", r.Sugerencias)
	}
	// Already that: nothing to say.
	in.Actual.ParallelRuns = 3
	if s := buscar(Sugerir(in, t0), ALaVez, ""); s != nil {
		t.Fatalf("same as now: %+v", s)
	}
	// Per app above it comes down with it.
	in.Actual.ParallelRuns, in.Actual.RunsPerApp = 6, 4
	if s := buscar(Sugerir(in, t0), PorApp, ""); s == nil || s.Sugiere != 3 {
		t.Fatalf("per app: %+v", s)
	}
}

// Runs at once: when runs fail for the cluster far more often with more
// than k going, no more than k.
func TestALaVezPorChoques(t *testing.T) {
	var cs []Corrida
	var ps []Paso
	id := int64(0)
	add := func(at time.Time, n int, malas int) {
		for i := range n {
			id++
			cs = append(cs, Corrida{ID: id, Status: "succeeded", Started: at, Finished: at.Add(30 * time.Minute)})
			p := Paso{Run: id, Nodo: "w1", Status: "succeeded", Started: at, Finished: at.Add(time.Minute)}
			if i < malas {
				p.Status, p.Message = "failed", "clone exited with code 128"
			}
			ps = append(ps, p)
		}
	}
	// Twelve hours with two at once and none failing; six with five at
	// once and half failing for the cluster.
	for h := range 12 {
		add(t0.Add(time.Duration(h)*time.Hour), 2, 0)
	}
	for h := range 6 {
		add(t0.Add(time.Duration(20+h)*time.Hour), 5, 3)
	}
	r := Sugerir(Entrada{Corridas: cs, Pasos: ps, Actual: Actual{ParallelRuns: 6, MaxWorkers: 8}}, t0)
	s := buscar(r, ALaVez, "")
	if s == nil || s.Porque != PorChoques || s.Sugiere != 2 || s.TasaHasta != 0 || s.TasaMas < 0.5 {
		t.Fatalf("at once: %+v", r.Sugerencias)
	}
}

// Steps that waited for room: less CPU each. Out of time: more. Evicted:
// a node counts as busy sooner.
func TestPasos(t *testing.T) {
	espera := pasos("w1", 30, 4, "step: did not start within 45m0s (waiting for a node with room and its images): timed out")
	r := Sugerir(Entrada{Pasos: espera, Actual: Actual{StepCPUMillis: 2000, BusyPercent: 85}}, t0)
	if s := buscar(r, CPUPaso, ""); s == nil || s.Porque != PorEspera || s.Sugiere != 1500 || s.Veces != 4 {
		t.Fatalf("waited: %+v", r.Sugerencias)
	}
	tiempo := pasos("w1", 30, 3, "step timed out after 45m0s")
	r = Sugerir(Entrada{Pasos: tiempo, Actual: Actual{StepCPUMillis: 1000, BusyPercent: 85}}, t0)
	if s := buscar(r, CPUPaso, ""); s == nil || s.Porque != PorTiempo || s.Sugiere != 1250 {
		t.Fatalf("out of time: %+v", r.Sugerencias)
	}
	desalojo := pasos("w1", 30, 2, "step failed: Evicted: The node was low on resource: ephemeral-storage.")
	r = Sugerir(Entrada{Pasos: desalojo, Actual: Actual{BusyPercent: 85}}, t0)
	if s := buscar(r, Ocupado, ""); s == nil || s.Sugiere != 75 {
		t.Fatalf("evicted: %+v", r.Sugerencias)
	}
	// Nothing of that: nothing proposed.
	if r := Sugerir(Entrada{Pasos: pasos("w1", 30, 2, "exit 1"), Actual: Actual{BusyPercent: 85}}, t0); len(r.Sugerencias) != 0 {
		t.Fatalf("%+v", r.Sugerencias)
	}
}

func TestInfra(t *testing.T) {
	for msg, want := range map[string]bool{
		"step failed: clone exited with code 128":                               true,
		"step failed: step exited with code 1":                                  false,
		`pods "run-2152-web-build-c3e14" not found`:                             true,
		"step failed: Evicted: The node was low on resource: ephemeral-storage": true,
		"tests failed: expected 2, got 3":                                       false,
	} {
		if Infra(msg) != want {
			t.Errorf("%q: %v", msg, !want)
		}
	}
}
