package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

// A retention is kept with its reason and its review, one live per
// dependency (whatever its case); lifting it keeps it, with who and why,
// and the dependency can be held again.
func TestRetenciones(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "retenciones", Repo: "o/retenciones"}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	run := int64(41)
	day := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	r, err := s.CrearRetencion(ctx, Retencion{AppID: app.ID, Dependencia: "pandas", Permitidas: "<3", Retenida: "3.0.0", Decision: RetencionEsperar,
		Razon: "pandas 3 quita DataFrame.append", Evidencia: "AttributeError: 'DataFrame' object has no attribute 'append'", RunID: &run,
		Revisar: RevisarFecha, RevisarFecha: &day, Quien: "Claude"})
	if err != nil {
		t.Fatal(err)
	}
	if r.ID == 0 || !r.Viva() || r.RunID == nil || *r.RunID != 41 || r.RevisarFecha == nil || !r.RevisarFecha.Equal(day) {
		t.Fatalf("kept %+v", r)
	}
	if _, err := s.CrearRetencion(ctx, Retencion{AppID: app.ID, Dependencia: "Pandas", Permitidas: "<4", Decision: RetencionNoTomar, Razon: "x", Quien: "y"}); !errors.Is(err, ErrRetencionViva) {
		t.Fatalf("a second live one: %v", err)
	}
	numpy, err := s.CrearRetencion(ctx, Retencion{AppID: app.ID, Dependencia: "numpy", Permitidas: "<3", Decision: RetencionNoTomar, Razon: "x", Quien: "y"})
	if err != nil || numpy.Revisar != RevisarAviso {
		t.Fatalf("numpy %+v, %v", numpy, err)
	}
	if err := s.RamaRetencion(ctx, r.ID, "retencion/1-pandas", false); err != nil {
		t.Fatal(err)
	}

	lifted, err := s.LevantarRetencion(ctx, r.ID, "p0dxD", "pandas 3.0.1 regresa append")
	if err != nil || lifted.Viva() || lifted.LevantadaPor != "p0dxD" || lifted.Rama != "retencion/1-pandas" {
		t.Fatalf("lifted %+v, %v", lifted, err)
	}
	if _, err := s.LevantarRetencion(ctx, r.ID, "p0dxD", "otra vez"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("lifting twice: %v", err)
	}
	live, err := s.RetencionesDe(ctx, app.ID, false)
	if err != nil || len(live) != 1 || live[0].Dependencia != "numpy" {
		t.Fatalf("live %+v, %v", live, err)
	}
	all, err := s.RetencionesDe(ctx, app.ID, true)
	if err != nil || len(all) != 2 || all[0].Dependencia != "numpy" {
		t.Fatalf("with lifted %+v, %v", all, err)
	}
	if _, err := s.CrearRetencion(ctx, Retencion{AppID: app.ID, Dependencia: "pandas", Permitidas: "<3.1", Decision: RetencionEsperar, Razon: "otra", Quien: "y"}); err != nil {
		t.Fatalf("holding it again after lifting: %v", err)
	}
}
