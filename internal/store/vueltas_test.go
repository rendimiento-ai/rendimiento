package store

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/vueltas"
)

// What is kept to measure an app's merges is read back as it was written:
// the first merge and the first base stay, a conflict gathers its files, and
// the steps' minutes go to branches or to the default branch, by day.
func TestDatosVueltas(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "vueltas-datos", Repo: "o/vueltas-datos", DefaultBranch: "main"}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	run := func(branch, sha, event string, deploy bool, min int) *Run {
		t.Helper()
		r := &Run{AppID: app.ID, Branch: branch, SHA: sha, Event: event, Deploy: deploy}
		must(s.CreateRun(ctx, r, []pipeline.Step{{ID: "api:test", Service: "api", Kind: pipeline.KindTest}}))
		if min == 0 {
			return r // it never started: a newer push took its place
		}
		_, err := s.ClaimRun(ctx, nil)
		must(err)
		_, err = s.pool.Exec(ctx, `UPDATE steps SET started_at = now() - make_interval(mins => $2), finished_at = now(), status = 'succeeded' WHERE run_id = $1`, r.ID, min)
		must(err)
		must(s.FinishRun(ctx, r.ID, RunSucceeded, ""))
		return r
	}
	r := run("f/uno", "a1", "branch", false, 20)
	run("main", "p1", "push", true, 5)
	run("f/abierta", "z1", "branch", false, 10)
	must(s.SetRunBase(ctx, r.ID, "p0"))
	must(s.SetRunBase(ctx, r.ID, "p9"))
	if b, err := s.RunBase(ctx, r.ID); err != nil || b != "p0" {
		t.Fatalf("base = %q, %v", b, err)
	}
	run("f/uno", "a2", "branch", false, 0)
	when := time.Now().Truncate(time.Second)
	must(s.GuardarIntegrada(ctx, app.ID, "f/uno", "a1", when))
	must(s.GuardarIntegrada(ctx, app.ID, "f/uno", "a1", when.Add(time.Minute)))
	must(s.GuardarChoqueVisto(ctx, app.ID, "f/uno", "a1", nil))
	must(s.GuardarChoqueVisto(ctx, app.ID, "f/uno", "a1", []string{"b.go", "a.go"}))
	must(s.GuardarChoqueVisto(ctx, app.ID, "f/uno", "a1", []string{"a.go"}))

	inicio := vueltas.Inicio(time.Now())
	d, err := s.DatosVueltas(ctx, app.ID, inicio, time.UTC)
	must(err)
	if d.HayMetodos || time.Since(d.Desde) > time.Hour || d.Desde.Before(d.Creada) {
		t.Errorf("since = %v, created %v, methods %v", d.Desde, d.Creada, d.HayMetodos)
	}
	if len(d.Integradas) != 1 || !d.Integradas[0].Cuando.Equal(when) {
		t.Errorf("merged = %+v", d.Integradas)
	}
	if len(d.Ejecuciones) != 1 || d.Ejecuciones[0].SHA != "a1" || d.Ejecuciones[0].Base != "p0" || !d.Ejecuciones[0].Paso || d.Ejecuciones[0].Fin == nil {
		t.Errorf("runs = %+v", d.Ejecuciones)
	}
	if len(d.Choques) != 1 || !slices.Equal(d.Choques[0].Archivos, []string{"a.go", "b.go"}) {
		t.Errorf("conflicts = %+v", d.Choques)
	}
	var ramas, principal float64
	for _, m := range d.Minutos {
		ramas, principal = ramas+m.Ramas, principal+m.Principal
	}
	if ramas < 29.9 || ramas > 30.1 || principal < 4.9 || principal > 5.1 {
		t.Errorf("minutes = %+v", d.Minutos)
	}

	// How a conflict was resolved: only the known ways, the last one said.
	if err := s.GuardarChoqueResuelto(ctx, app.ID, "f/uno", "a1", "magia", nil); err == nil {
		t.Error("an unknown way was kept")
	}
	must(s.GuardarChoqueResuelto(ctx, app.ID, "f/uno", "a1", ResueltoLineas, nil))
	must(s.GuardarChoqueResuelto(ctx, app.ID, "f/uno", "a1", ResueltoSintaxis, []string{"a.go"}))
	must(s.GuardarChoqueResuelto(ctx, app.ID, "f/uno", "a3", ResueltoPersona, nil))
	d, err = s.DatosVueltas(ctx, app.ID, inicio, time.UTC)
	must(err)
	if m := vueltas.Medir(d, time.Now(), time.UTC).Metodos; m == nil || *m != (vueltas.Metodos{Sintaxis: 1, Persona: 1}) {
		t.Errorf("resolved = %+v", m)
	}
}
