package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/paquetes"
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

// A run keeps the pins it adds without a retention, and none forgets them.
func TestFijadas(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "fijadas", Repo: "o/fijadas"}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	run := &Run{AppID: app.ID, SHA: "a", Branch: "fija-fastapi", Event: "branch"}
	if err := s.CreateRun(ctx, run, nil); err != nil {
		t.Fatal(err)
	}
	if got, err := s.FijadasDe(ctx, run.ID); err != nil || len(got) != 0 {
		t.Fatalf("none yet: %v %v", got, err)
	}
	pin := paquetes.Cambio{Paquete: "fastapi", Ecosistema: paquetes.PyPI, Antes: ">=0.110", Despues: "==0.115.0", Archivo: "requirements.txt", Directa: true}
	if err := s.GuardarFijadas(ctx, run.ID, []paquetes.Cambio{pin}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.FijadasDe(ctx, run.ID); err != nil || len(got) != 1 || got[0] != pin {
		t.Fatalf("kept %v %v", got, err)
	}
	if err := s.GuardarFijadas(ctx, run.ID, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.FijadasDe(ctx, run.ID); len(got) != 0 {
		t.Fatalf("forgotten: %v", got)
	}
}

// A report keeps what the lockfiles changed when it is asked for, and the
// analysis once written: the advisories, the decision and its reason, the
// retention it proposes and the one it is about.
func TestAlDiaAnalisis(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "al-dia-analisis", Repo: "o/al-dia-analisis"}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	pandas := paquetes.Cambio{Paquete: "pandas", Ecosistema: paquetes.PyPI, Antes: "==2.2.3", Despues: "==3.0.0", Archivo: "requirements.txt", Directa: true}
	if ok, err := s.PedirAlDia(ctx, AlDia{AppID: app.ID, Pull: 12, Titulo: "Update pandas to v3", Branch: "renovate/pandas-3.x", SHA: "abc", RunID: 9001,
		RunFailed: true, Paquetes: []paquetes.Cambio{pandas}}); err != nil || !ok {
		t.Fatalf("asked %v %v", ok, err)
	}
	pend, err := s.AlDiaPendientes(ctx, 50)
	if err != nil {
		t.Fatal(err)
	}
	var r AlDia
	for _, p := range pend {
		if p.RunID == 9001 {
			r = p
		}
	}
	if r.ID == 0 || len(r.Paquetes) != 1 || r.Paquetes[0] != pandas || len(r.Avisos) != 0 {
		t.Fatalf("pending %+v", r)
	}
	held := int64(7)
	r.Estado, r.Decision, r.Porque, r.RompeAPI = AlDiaListo, RetencionEsperar, "pandas 3 quita append", true
	r.Dependencia, r.Permitidas, r.Retenida, r.RetencionID, r.Corrige = "pandas", "<3", "3.0.0", &held, false
	r.Avisos, r.AvisosNota = []AlDiaAviso{{Paquete: "pandas", Version: "==2.2.3", De: "actual", ID: "PYSEC-1"}}, ""
	if err := s.GuardarInformeAlDia(ctx, r); err != nil {
		t.Fatal(err)
	}
	got, err := s.AlDiaPorID(ctx, r.ID)
	if err != nil || got.Decision != RetencionEsperar || !got.RompeAPI || got.Permitidas != "<3" || got.RetencionID == nil || *got.RetencionID != 7 ||
		len(got.Avisos) != 1 || got.Avisos[0].ID != "PYSEC-1" || got.Porque != "pandas 3 quita append" {
		t.Fatalf("written %+v, %v", got, err)
	}
}
