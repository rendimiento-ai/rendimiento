package store

import (
	"context"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/medida"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// What the steps used is kept by app, step and architecture, the newest
// medidasPorPaso of each; a run that does not exist keeps nothing.
func TestMedidasDePasos(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	sp := spec.Spec{Services: []spec.Service{{Name: "web"}}}
	sp.Default()
	app := &App{Name: "medidas-a", Repo: "ana/medidas", Spec: sp}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	run := &Run{AppID: app.ID, SHA: "ed1da", Branch: "main", Event: "push"}
	if err := s.CreateRun(ctx, run, nil); err != nil {
		t.Fatal(err)
	}
	t0 := time.Now().Add(-24 * time.Hour).Truncate(time.Second)
	m := medida.Medida{RunID: run.ID, Paso: "web:test", Arch: "arm64", Nodo: "nodo-a", Cuando: t0, NodoCPU: 4000, NodoMemoria: 8 << 30,
		Muestra: medida.Muestra{CPUTipica: 700, CPUAlta: 900, Memoria: 1 << 30, EsperaCPU: 0.25, TopeMemoria: true, Acabo: medida.Bien, Dura: 90 * time.Second, Tipo: "=nodo-a",
			PidioCPU: 1000, PidioMemoria: 2 << 30, LimiteMemoria: 4 << 30}}
	otra := m
	otra.Arch, otra.Cuando = "amd64", t0.Add(time.Hour)
	vieja := m
	vieja.Cuando = t0.Add(-100 * 24 * time.Hour)
	perdida := m
	perdida.RunID = 1 << 40
	for _, x := range []medida.Medida{otra, m, vieja, perdida} {
		if err := s.GuardarMedida(ctx, x); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.MedidasDeApp(ctx, app.ID, t0.Add(-time.Hour))
	if err != nil || len(got) != 2 || got[0].Arch != "arm64" || got[1].Arch != "amd64" {
		t.Fatalf("%v %+v", err, got)
	}
	got[0].Cuando = got[0].Cuando.In(t0.Location())
	if got[0] != m {
		t.Fatalf("kept %+v\nwant %+v", got[0], m)
	}
	for i := range medidasPorPaso + 5 {
		m.Cuando = t0.Add(time.Duration(i+1) * time.Second)
		if err := s.GuardarMedida(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	got, err = s.MedidasDeApp(ctx, app.ID, time.Time{})
	if err != nil || len(got) != medidasPorPaso+1 || got[0].Cuando.Before(t0.Add(5*time.Second)) {
		t.Fatalf("%v: %d kept, the first of %v", err, len(got), got[0].Cuando)
	}
}
