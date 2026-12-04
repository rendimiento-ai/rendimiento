package store

import (
	"context"
	"testing"
)

// Trampas are made once per place, caught with a note of what and who, and
// the Environment page sees how many, where (only their first
// characters), the last look and what was caught, tests apart; retired,
// new ones are made.
func TestTrampas(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	hechas := 0
	nuevas := func() []Trampa {
		hechas++
		return []Trampa{{Tipo: TrampaTexto, Valor: "bk20261103Xq7mR2pa" + string(rune('a'+hechas))}, {Tipo: TrampaLlave, Valor: "rnd_decoy" + string(rune('a'+hechas))}}
	}
	ts, err := s.AsegurarTrampas(ctx, DefaultOrg, "Secret rendimiento-builds/credenciales-respaldo", nuevas)
	if err != nil || len(ts) != 2 || ts[0].ID == 0 {
		t.Fatalf("made: %+v %v", ts, err)
	}
	if again, _ := s.AsegurarTrampas(ctx, DefaultOrg, "Secret rendimiento-builds/credenciales-respaldo", nuevas); len(again) != 2 || hechas != 1 {
		t.Fatalf("made twice: %d", hechas)
	}
	if _, err := s.DispararTrampa(ctx, DisparoTrampa{OrgID: DefaultOrg, TrampaID: ts[0].ID, Fuente: "agent: coder", Detalle: "a call to the model held it"}); err != nil {
		t.Fatal(err)
	}
	d, err := s.DispararTrampa(ctx, DisparoTrampa{OrgID: DefaultOrg, TrampaID: ts[0].ID, Fuente: "test", Prueba: true})
	if err != nil || d.Lugar != "Secret rendimiento-builds/credenciales-respaldo" {
		t.Fatalf("test caught: %+v %v", d, err)
	}
	if err := s.RevisarTrampas(ctx, DefaultOrg, true, ""); err != nil {
		t.Fatal(err)
	}
	e, err := s.EstadoDeTrampas(ctx, DefaultOrg)
	if err != nil || e.Activas != 2 || len(e.Lugares) != 1 || e.Lugares[0].Cuenta != 2 || e.Lugares[0].Asomos[0] != "bk2026…" ||
		e.Revisada == nil || !e.EnSuLugar || e.Disparos != 1 || len(e.Ultimos) != 2 || !e.Ultimos[0].Prueba {
		t.Fatalf("estado: %+v %v", e, err)
	}
	if err := s.RetirarTrampas(ctx, DefaultOrg); err != nil {
		t.Fatal(err)
	}
	if act, _ := s.TrampasActivas(ctx); len(act) != 0 {
		t.Fatalf("retired still active: %+v", act)
	}
	if ts, _ := s.AsegurarTrampas(ctx, DefaultOrg, "Secret rendimiento-builds/credenciales-respaldo", nuevas); len(ts) != 2 || hechas != 2 {
		t.Fatalf("new ones after retiring: %d", hechas)
	}
}
