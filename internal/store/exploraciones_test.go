package store

import (
	"context"
	"errors"
	"testing"
)

// One exploration at a time for each copy; what it did and found stays with
// its copy, and a finding makes one encargo however many times it is asked.
func TestExploraciones(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app, otra := &App{Name: "exploradas", Repo: "ejemplo/exploradas", DefaultBranch: "main"}, &App{Name: "exploradas-otra", Repo: "ejemplo/exploradas-otra", DefaultBranch: "main"}
	for _, a := range []*App{app, otra} {
		if err := s.CreateApp(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	pide := Exploracion{AppID: app.ID, Pull: 7, Objetivo: "Comprar", Minutos: 10, TopeMicros: 500_000, Idioma: "es", PedidaPor: "ana"}
	e, err := s.PedirExploracion(ctx, pide)
	if err != nil || e.Estado != ExploraCola {
		t.Fatalf("%+v %v", e, err)
	}
	if _, err := s.PedirExploracion(ctx, pide); !errors.Is(err, ErrExplorando) {
		t.Errorf("two at once: %v", err)
	}
	for { // others' tests may have left one
		got, err := s.TomarExploracion(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if got.ID == e.ID {
			break
		}
	}
	if err := s.ExploracionEn(ctx, e.ID, 41, "abc"); err != nil {
		t.Fatal(err)
	}
	if parar, err := s.ExploracionGasto(ctx, e.ID, 1200); parar || err != nil {
		t.Errorf("%v %v", parar, err)
	}
	if err := s.ExploracionHizo(ctx, e.ID, "press", "Actualiza"); err != nil {
		t.Fatal(err)
	}
	for _, g := range []string{"confirmar", "grave"} {
		if err := s.ExploracionHallo(ctx, e.ID, ExploracionHallazgo{Gravedad: g, Clase: "cuentas", Titulo: g, Que: "x", Pasos: []string{"uno"}, Veces: 2, JPG: []byte{1}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DetenerExploracion(ctx, app.ID, 7, e.ID); err != nil {
		t.Fatal(err)
	}
	if parar, _ := s.ExploracionGasto(ctx, e.ID, 1500); !parar {
		t.Error("it did not hear the person")
	}
	if err := s.ExploracionAcabo(ctx, e.ID, ExploraTerminada, FinTiempo, "", []string{"pagar"}, nil); err != nil {
		t.Fatal(err)
	}
	got, err := s.UltimaExploracion(ctx, app.ID, 7)
	if err != nil || got.GastoMicros != 1500 || got.SHA != "abc" || got.Empezo == nil || len(got.Pasos) != 1 || len(got.Hallazgos) != 2 || got.Hallazgos[0].Gravedad != "grave" || !got.Hallazgos[0].Foto || len(got.Funciono) != 1 || got.Falto == nil {
		t.Fatalf("%+v %v", got, err)
	}
	id := got.Hallazgos[0].ID
	if b, err := s.FotoDeHallazgo(ctx, app.ID, 7, id); err != nil || len(b) != 1 {
		t.Errorf("%v %v", b, err)
	}
	if _, err := s.FotoDeHallazgo(ctx, otra.ID, 7, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("another app read it: %v", err)
	}
	if err := s.HallazgoNoEs(ctx, app.ID, 8, id, true, "ana"); !errors.Is(err, ErrNotFound) {
		t.Errorf("another copy's: %v", err)
	}
	hechos := 0
	hacer := func(_ context.Context, h ExploracionHallazgo, run int64) (int64, error) {
		if hechos++; h.Titulo != "grave" || run != 41 {
			t.Errorf("%+v of run %d", h, run)
		}
		if hechos == 1 {
			return 0, errors.New("no")
		}
		return 77, nil
	}
	if _, _, err := s.EncargoDeHallazgo(ctx, app.ID, 7, id, "ana", hacer); err == nil {
		t.Error("its failure was not said")
	}
	for i := range 2 {
		if n, nuevo, err := s.EncargoDeHallazgo(ctx, app.ID, 7, id, "ana", hacer); err != nil || n != 77 || nuevo != (i == 0) {
			t.Errorf("%d: %d %v %v", i, n, nuevo, err)
		}
	}
	if hechos != 2 {
		t.Errorf("made %d times", hechos)
	}
	listas := func(who string) int {
		l, err := s.ExploracionesListas(ctx, app.OrgID, who)
		if err != nil {
			t.Fatal(err)
		}
		return len(l)
	}
	if listas("ana") != 1 || listas("beto") != 0 {
		t.Error("the bell tells whoever asked, and nobody else")
	}
	if err := s.ExploracionVista(ctx, e.ID, "ana"); err != nil || listas("ana") != 0 {
		t.Errorf("seen: %v", err)
	}
	// One that waits ends at once; one left halfway says so.
	e2, err := s.PedirExploracion(ctx, pide)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DetenerExploracion(ctx, app.ID, 7, e2.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.UltimaExploracion(ctx, app.ID, 7); got.Estado != ExploraTerminada || got.Fin != FinPersona {
		t.Errorf("%+v", got)
	}
}
