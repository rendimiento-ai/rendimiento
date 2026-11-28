package store

import (
	"context"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// A node's drawer counts the steps that ran on it, today and by app this
// week, and the stretches a node «a ratos» was on.
func TestCifrasDeNodo(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	sp := spec.Spec{Services: []spec.Service{{Name: "web", Test: &spec.Test{Image: "node:20", Command: "npm test"}}}}
	sp.Default()
	app := &App{Name: "cifras-a", Repo: "ana/cifras", Spec: sp}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	run := &Run{AppID: app.ID, SHA: "c1f", Branch: "main", Event: "push"}
	if err := s.CreateRun(ctx, run, pipeline.Plan("cifras-a", "reg", sp)); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	aqui := []pipeline.Lugar{{Nodo: "nodo-cifras", Arch: "amd64"}}
	if _, _, err := s.UpdateStepTimes(ctx, run.ID, "web:build", pipeline.StepResult{Status: pipeline.StatusSucceeded, Started: now.Add(-3 * time.Minute), Finished: now.Add(-time.Minute),
		Lugares: []pipeline.Lugar{{Nodo: "nodo-otro", Arch: "arm64"}, aqui[0]}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.UpdateStepTimes(ctx, run.ID, "web:test", pipeline.StepResult{Status: pipeline.StatusFailed, Started: now.Add(-time.Minute), Finished: now, Lugares: aqui}); err != nil {
		t.Fatal(err)
	}
	c, err := s.CifrasDeNodo(ctx, "nodo-cifras", now.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if c.PasosSemana != 2 || c.FallasSemana != 1 || c.MinutosSemana < 2.9 || c.MinutosSemana > 3.1 || len(c.Apps) != 1 || c.Apps[0].App != "cifras-a" || c.Apps[0].Fallas != 1 {
		t.Fatalf("the week: %+v", c)
	}
	if now.UTC().Add(-3*time.Minute).Truncate(24*time.Hour) == now.UTC().Truncate(24*time.Hour) && (c.PasosHoy != 2 || c.ImagenesHoy != 1) {
		t.Fatalf("today: %+v", c)
	}
	if c.PrendidaDesde != nil || c.HorasSemana != 0 {
		t.Fatalf("never on: %+v", c)
	}
	// On twice in a row is one stretch; off closes it.
	for _, on := range []bool{true, true} {
		if err := s.MarcarEncendido(ctx, "nodo-cifras", on); err != nil {
			t.Fatal(err)
		}
	}
	if c, err = s.CifrasDeNodo(ctx, "nodo-cifras", time.Now().Add(time.Hour)); err != nil || c.PrendidaDesde == nil || c.HorasSemana < 0.99 || c.HorasSemana > 1.01 {
		t.Fatalf("on: %+v (%v)", c, err)
	}
	if err := s.MarcarEncendido(ctx, "nodo-cifras", false); err != nil {
		t.Fatal(err)
	}
	if c, err = s.CifrasDeNodo(ctx, "nodo-cifras", time.Now().Add(time.Hour)); err != nil || c.PrendidaDesde != nil || c.HorasSemana > 0.01 {
		t.Fatalf("off: %+v (%v)", c, err)
	}
	if c, _ := s.CifrasDeNodo(ctx, "nodo-otro", now.Add(time.Second)); c.PasosSemana != 1 || c.ImagenesHoy > 1 {
		t.Fatalf("the other half's node: %+v", c)
	}
}

// What a node «a ratos» does is kept with the capacity.
func TestCapacidadARatos(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	if err := s.SaveCapacity(ctx, Capacity{ARatos: map[string]ARatosNodo{"desktop-node": {SinPruebas: true, Esperar: true}}}, "ana"); err != nil {
		t.Fatal(err)
	}
	c, err := s.GetCapacity(ctx)
	if err != nil || c.ARatos["desktop-node"] != (ARatosNodo{SinPruebas: true, Esperar: true}) {
		t.Fatalf("saved: %+v (%v)", c, err)
	}
}

// An app's steps by node, and every node's week to compare.
func TestNodosDeApp(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	sp := spec.Spec{Services: []spec.Service{{Name: "web", Test: &spec.Test{Image: "node:20", Command: "npm test"}}}}
	sp.Default()
	app := &App{Name: "nodos-de-app", Repo: "ana/nodos", Spec: sp}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	paso := func(nodo, step string, st pipeline.Status, min int) int64 {
		t.Helper()
		run := &Run{AppID: app.ID, SHA: "c1f", Branch: "main", Event: "push"}
		if err := s.CreateRun(ctx, run, pipeline.Plan("nodos-de-app", "reg", sp)); err != nil {
			t.Fatal(err)
		}
		if _, _, err := s.UpdateStepTimes(ctx, run.ID, step, pipeline.StepResult{Status: st, Started: now.Add(-time.Duration(min) * time.Minute), Finished: now,
			Lugares: []pipeline.Lugar{{Nodo: nodo, Arch: "arm64"}}}); err != nil {
			t.Fatal(err)
		}
		return run.ID
	}
	paso("nodo-b", "web:test", pipeline.StatusSucceeded, 2)
	paso("nodo-b", "web:test", pipeline.StatusSucceeded, 2)
	paso("nodo-b", "web:build", pipeline.StatusSucceeded, 4)
	f1 := paso("nodo-d", "web:test", pipeline.StatusFailed, 2)
	f2 := paso("nodo-d", "web:test", pipeline.StatusFailed, 2)
	paso("gpu-node", "web:test", pipeline.StatusSucceeded, 20)
	paso("gpu-node", "web:test", pipeline.StatusSucceeded, 20)
	d, err := s.NodosDeApp(ctx, app.ID, now.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if d.Pasos != 7 || len(d.Nodos) != 3 || d.Nodos[0].Nodo != "nodo-b" || d.Nodos[0].Pasos != 3 || d.Nodos[0].MinPrueba < 1.9 || d.Nodos[0].MinPrueba > 2.1 || d.Nodos[0].MinConstruccion < 3.9 {
		t.Fatalf("nodes: %+v", d.Nodos)
	}
	if len(d.Notas) < 2 || d.Notas[0].Tipo != "falla" || d.Notas[0].Nodo != "nodo-d" || d.Notas[0].Fallas != 2 || d.Notas[0].FallasApp != 2 || d.Notas[0].Pasa != 4 ||
		len(d.Notas[0].Ejecuciones) != 2 || d.Notas[0].Ejecuciones[0] != f2 || d.Notas[0].Ejecuciones[1] != f1 {
		t.Fatalf("the failure that stays on one node: %+v", d.Notas)
	}
	if d.Notas[1].Tipo != "lento" || d.Notas[1].Nodo != "gpu-node" || d.Notas[1].Comparado != "nodo-b" || d.Notas[1].Veces != 10 {
		t.Fatalf("the slow node: %+v", d.Notas)
	}
	w, err := s.NodosSemana(ctx, now.Add(time.Second))
	if err != nil || len(w) != 3 || w[0].Nodo != "nodo-b" || w[0].Pasos != 3 || w[1].Fallas+w[2].Fallas != 2 {
		t.Fatalf("the week by node: %+v (%v)", w, err)
	}
}

// The notes compare a step across nodes: noise is not a note.
func TestNotasDeNodos(t *testing.T) {
	f := func(nodo, paso string, pasos, fallas int, min float64) pasoEnNodo {
		return pasoEnNodo{nodo: nodo, paso: paso, kind: "test", pasos: pasos, fallas: fallas, minutos: min}
	}
	// Failing everywhere alike is not one node's.
	if n := notasDeNodos([]pasoEnNodo{f("a", "t", 10, 3, 1), f("b", "t", 10, 3, 1)}); len(n) != 0 {
		t.Fatalf("failing alike: %+v", n)
	}
	// One failure is not a pattern; twice as slow is not "much slower".
	if n := notasDeNodos([]pasoEnNodo{f("a", "t", 10, 1, 1), f("b", "t", 10, 0, 2)}); len(n) != 1 || n[0].Tipo != "sano" {
		t.Fatalf("noise: %+v", n)
	}
	// Ten steps clean on a node, while another fails: that one is "sano".
	n := notasDeNodos([]pasoEnNodo{f("a", "t", 12, 0, 1), f("b", "t", 6, 4, 1)})
	if len(n) != 2 || n[0].Tipo != "falla" || n[0].Nodo != "b" || n[1].Tipo != "sano" || n[1].Nodo != "a" || n[1].Pasos != 12 {
		t.Fatalf("a node clean beside one failing: %+v", n)
	}
}
