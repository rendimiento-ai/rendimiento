package platform

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// historialEjemplo is a history like rendimiento-ai's (decision 306): 213
// branch runs of the UI tests over 110 branches, 9 failures, 13.8 minutes;
// the Spanish texts task fails when a branch touches web/src/i18n/.
func historialEjemplo() []store.PasoHist {
	var rows []store.PasoHist
	for i := 0; i < 213; i++ {
		branch := fmt.Sprintf("rama-%d", i%110)
		files := []string{"internal/platform/x.go"}
		falloUI := i < 9
		falloES := false
		if i%20 == 0 { // 11 runs touch the translations
			files = append(files, "web/src/i18n/es.ts")
			falloES = i < 160 // 8 of them fail
		}
		rows = append(rows,
			store.PasoHist{RunID: int64(i), Branch: branch, Paso: "web:test", Kind: "test", Fallo: falloUI, Seg: 828, Archivos: files, ConArchivos: true, Leido: true},
			store.PasoHist{RunID: int64(i), Branch: branch, Paso: "interfaz-es:task", Kind: "task", Fallo: falloES, Seg: 90, Archivos: files, ConArchivos: true, Leido: true},
			store.PasoHist{RunID: int64(i), Branch: branch, Paso: "api:build", Kind: "build", Seg: 120, Archivos: files, ConArchivos: true, Leido: true},
		)
	}
	// The default branch counts for the medians only.
	rows = append(rows, store.PasoHist{RunID: 999, Branch: "main", Deploy: true, Paso: "web:test", Kind: "test", Seg: 800})
	return rows
}

func pasosEjemplo() []pipeline.Step {
	return []pipeline.Step{
		{ID: "api:build", Service: "api", Kind: pipeline.KindBuild, Desde: spec.RungReview},
		{ID: "web:test", Service: "web", Kind: pipeline.KindTest, Desde: spec.RungPush},
		{ID: "interfaz-es:task", Service: "interfaz-es", Kind: pipeline.KindTask, Desde: spec.RungReady, DependsOn: []string{"api:build"}},
	}
}

func TestHistorialYOlfato(t *testing.T) {
	h := calcularHistorial(historialEjemplo())
	if h.Ejecuciones != 213 || h.Ramas != 110 || h.SinArchivos != 0 {
		t.Fatalf("historial = %d runs, %d ramas, %d sin archivos", h.Ejecuciones, h.Ramas, h.SinArchivos)
	}
	ui := h.Pasos["web:test"]
	if ui.Corridas != 213 || ui.Fallas != 9 || ui.Ramas != 110 || ui.MedianaSeg != 828 {
		t.Fatalf("web:test = %+v", ui)
	}
	if len(ui.Rutas) != 0 {
		t.Errorf("web:test olfato = %+v, want none (its failures follow no folder)", ui.Rutas)
	}
	es := h.Pasos["interfaz-es:task"]
	if len(es.Rutas) != 1 || es.Rutas[0].Ruta != "web/src/i18n/" || es.Rutas[0].Fallas != 8 {
		t.Fatalf("interfaz-es olfato = %+v, want web/src/i18n/ (the deepest, 8 failures)", es.Rutas)
	}
}

func TestAplicarOlfato(t *testing.T) {
	h := calcularHistorial(historialEjemplo())
	steps, bajan := aplicarOlfato(pasosEjemplo(), h, []string{"web/src/i18n/es.ts"})
	if len(bajan) != 2 || bajan[0].Paso != "api:build" || bajan[1].Paso != "interfaz-es:task" {
		t.Fatalf("bajan = %+v", bajan)
	}
	if bajan[1].Desde != spec.RungReady || len(bajan[1].Rutas) != 1 || bajan[1].Rutas[0].Ruta != "web/src/i18n/" {
		t.Errorf("interfaz-es = %+v", bajan[1])
	}
	for _, st := range steps {
		if st.Desde != spec.RungPush {
			t.Errorf("%s from %d, want every push", st.ID, st.Desde)
		}
	}
	// api:build comes down because interfaz-es waits for it.
	if bajan[0].Desde != spec.RungReview || bajan[0].Por != "interfaz-es:task" {
		t.Errorf("api:build = %+v", bajan[0])
	}
	// A branch that does not touch the translations leaves it waiting.
	steps, bajan = aplicarOlfato(pasosEjemplo(), h, []string{"internal/x.go"})
	if len(bajan) != 0 || steps[2].Desde != spec.RungReady {
		t.Errorf("sin tocar: bajan = %+v, desde %d", bajan, steps[2].Desde)
	}
	// The original plan is left as it was.
	if pasosEjemplo()[2].Desde != spec.RungReady {
		t.Fatal("el plan cambió")
	}
}

func TestSugerencias(t *testing.T) {
	h := calcularHistorial(historialEjemplo())
	sug := sugerencias(pasosEjemplo(), h)
	if len(sug) != 1 {
		t.Fatalf("sugerencias = %+v", sug)
	}
	s := sug[0]
	if s.Tipo != SugerenciaSubir || s.Paso != "web:test" || s.Hacia != spec.RungReady {
		t.Fatalf("primera = %+v", s)
	}
	if want := (213 - 110) * 828; s.AhorroSeg != want {
		t.Errorf("ahorro = %d, want %d", s.AhorroSeg, want)
	}
	// interfaz-es fails rarely overall (its olfato covers it): no bajar.
	// A step that fails a lot from «Ready» is suggested down.
	pasos := pasosEjemplo()
	h.Pasos["interfaz-es:task"].Fallas = 60
	sug = sugerencias(pasos, h)
	if len(sug) != 2 || sug[1].Tipo != SugerenciaBajar || sug[1].Paso != "interfaz-es:task" || sug[1].AhorroSeg >= 0 {
		t.Errorf("con muchas fallas = %+v", sug)
	}
	// Builds are never suggested.
	for _, s := range sug {
		if s.Paso == "api:build" {
			t.Errorf("build sugerido: %+v", s)
		}
	}
}

func TestAhorroDe(t *testing.T) {
	h := calcularHistorial(historialEjemplo())
	t0 := time.Now()
	t1 := t0.Add(2 * time.Minute)
	steps := []store.Step{
		{ID: "api:build", Status: string(pipeline.StatusSucceeded), StartedAt: &t0, FinishedAt: &t1},
		{ID: "web:test", Status: "waiting"},
		{ID: "interfaz-es:task", Status: "skipped"},
	}
	a := ahorroDe(steps, h)
	if a.Corridos != 120 || a.Todo != 120+828+90 {
		t.Errorf("ahorro = %+v", a)
	}
}

func TestSimular(t *testing.T) {
	h := calcularHistorial(historialEjemplo())
	sp := spec.Spec{Tasks: []spec.Task{{Name: "interfaz-es", Path: "web"}}}
	steps := pasosEjemplo()
	sim := simular(sp, steps, h, true, []string{"web/src/i18n"}, spec.RungPush)
	estados := map[string]string{}
	for _, f := range sim.Filas {
		estados[f.Paso] = f.Estado
	}
	if estados["interfaz-es:task"] != SimCorre {
		t.Errorf("con olfato: %v", estados)
	}
	sim = simular(sp, steps, h, false, []string{"web/src/i18n"}, spec.RungPush)
	for _, f := range sim.Filas {
		if f.Paso == "interfaz-es:task" && f.Estado != SimEspera {
			t.Errorf("sin olfato: %+v", f)
		}
	}
	if sim.SegTodo != 120+828+90 || sim.SegCorre != 828 {
		t.Errorf("minutos = %d de %d", sim.SegCorre, sim.SegTodo)
	}
	// At «Ready» a change outside web skips the task.
	sim = simular(sp, steps, h, true, []string{"internal"}, spec.RungReady)
	for _, f := range sim.Filas {
		if f.Paso == "interfaz-es:task" && f.Estado != SimSinCambios {
			t.Errorf("fuera de web: %+v", f)
		}
	}
}

func TestRutasDe(t *testing.T) {
	got := rutasDe([]string{"go.mod", "web/src/i18n/es.ts", "web/src/a/b/c.ts"})
	want := []string{"go.mod", "web/", "web/src/", "web/src/i18n/", "web/src/a/"}
	if !slices.Equal(got, want) {
		t.Errorf("rutas = %v", got)
	}
	if !tocaRuta([]string{"web/src"}, "web/src/i18n/") || tocaRuta([]string{"web/srcx/a"}, "web/src/") {
		t.Error("tocaRuta")
	}
}

// A branch that touches the folders whose changes preceded a step's
// failures runs that step from the first push, though it waits for «Lista»,
// and the run says why (encargo 174). A branch that does not leaves it
// waiting.
func TestOlfatoEnRama(t *testing.T) {
	// The workers start after the history is written: one could claim a
	// run of it, still queued, and run it again (it ran web:build twice).
	p, fake, exec, _, trabajar := setupParado(t)
	ctx := context.Background()
	yaml := `services:
  - name: web
    path: web
tasks:
  - name: interfaz-es
    image: node:20
    command: npm run typecheck
    path: web
    from: ready
`
	sha := func(c byte) string { return strings.Repeat(string(c), 40) }
	tree := fstest.MapFS{"rendimiento.yaml": {Data: []byte(yaml)}}
	fake.files[sha('f')] = tree
	fake.files[sha('a')] = tree
	fake.files["main"] = tree
	fake.mu.Lock()
	fake.changed = map[string][]string{
		"main..." + sha('f'): {"web/src/i18n/es.ts"},
		"main..." + sha('a'): {"web/src/app.tsx"},
	}
	fake.mu.Unlock()
	sp, err := spec.Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	const repo = "p0dxD/olfato"
	if _, err := p.Onboard(ctx, OnboardRequest{Installation: 7, Repo: repo, DefaultBranch: "main", Name: "olfato", Spec: *sp}, false); err != nil {
		t.Fatal(err)
	}
	app, err := p.Store.GetApp(ctx, "olfato")
	if err != nil {
		t.Fatal(err)
	}
	// The history: the task failed twice on branches that touched the
	// translations, and passed on two that did not.
	t0 := time.Now().Add(-time.Hour)
	steps := []pipeline.Step{{ID: "interfaz-es:task", Service: "interfaz-es", Kind: pipeline.KindTask}}
	for i, c := range []struct {
		file  string
		fallo bool
	}{{"web/src/i18n/es.ts", true}, {"web/src/i18n/es.ts", true}, {"web/src/a.tsx", false}, {"internal/x.go", false}} {
		r := &store.Run{AppID: app.ID, SHA: strings.Repeat(fmt.Sprint(i), 40), Branch: fmt.Sprintf("antes-%d", i), Event: "push"}
		if err := p.Store.CreateRun(ctx, r, steps); err != nil {
			t.Fatal(err)
		}
		res := pipeline.StepResult{Status: pipeline.StatusSucceeded, Started: t0, Finished: t0.Add(time.Minute)}
		status := store.RunSucceeded
		if c.fallo {
			res.Status, status = pipeline.StatusFailed, store.RunFailed
		}
		if err := p.Store.UpdateStep(ctx, r.ID, "interfaz-es:task", res); err != nil {
			t.Fatal(err)
		}
		if err := p.Store.FinishRun(ctx, r.ID, status, ""); err != nil {
			t.Fatal(err)
		}
		if err := p.Store.GuardarArchivos(ctx, r.ID, []string{c.file}, true); err != nil {
			t.Fatal(err)
		}
	}
	trabajar()
	ran := func() string {
		exec.mu.Lock()
		defer exec.mu.Unlock()
		r := append([]string(nil), exec.ran...)
		sort.Strings(r)
		exec.ran = nil
		return strings.Join(r, ",")
	}

	runs, err := p.HandlePush(ctx, PushEvent{Installation: 7, Repo: repo, Branch: "traduce", SHA: sha('f')})
	if err != nil || len(runs) != 1 {
		t.Fatalf("push: %v %v", runs, err)
	}
	r := waitRun(t, p, runs[0].ID)
	if got := ran(); got != "interfaz-es:task,web:build" {
		t.Fatalf("touching the translations ran %s", got)
	}
	if len(r.Olfato) != 1 || r.Olfato[0].Paso != "interfaz-es:task" || r.Olfato[0].Desde != spec.RungReady ||
		len(r.Olfato[0].Rutas) != 1 || r.Olfato[0].Rutas[0].Ruta != "web/src/i18n/" {
		t.Fatalf("why: %+v", r.Olfato)
	}

	runs, err = p.HandlePush(ctx, PushEvent{Installation: 7, Repo: repo, Branch: "pantalla", SHA: sha('a')})
	if err != nil || len(runs) != 1 {
		t.Fatalf("push: %v %v", runs, err)
	}
	r = waitRun(t, p, runs[0].ID)
	if got := ran(); got != "web:build" {
		t.Fatalf("not touching them ran %s", got)
	}
	if len(r.Olfato) != 0 {
		t.Fatalf("why: %+v", r.Olfato)
	}
	// What did not run counts at its median (a minute) in what running
	// all of it would have taken.
	if r.Ahorro == nil || r.Ahorro.Todo < 60 || r.Ahorro.Corridos >= r.Ahorro.Todo {
		t.Errorf("ahorro = %+v", r.Ahorro)
	}

	// Turned off, the translations wait for «Lista» again.
	if err := p.Store.PonerOlfato(ctx, app.ID, false, "ana"); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	fake.changed["main..."+sha('b')] = []string{"web/src/i18n/es.ts"}
	fake.mu.Unlock()
	fake.files[sha('b')] = tree
	runs, err = p.HandlePush(ctx, PushEvent{Installation: 7, Repo: repo, Branch: "apagado", SHA: sha('b')})
	if err != nil || len(runs) != 1 {
		t.Fatalf("push: %v %v", runs, err)
	}
	waitRun(t, p, runs[0].ID)
	if got := ran(); got != "web:build" {
		t.Fatalf("with the olfato off ran %s", got)
	}
}
