package store

import (
	"context"
	"slices"
	"testing"
)

// When El Pregonero's summary goes out, and each turn claimed once.
func TestPregoneroAjustes(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	antes, err := s.GetPregonero(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.SavePregonero(context.Background(), antes, "p0dxD") })
	if err := s.SavePregonero(ctx, PregoneroAjustes{HorasSet: []string{" 08:30 ", ""}}, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	a, err := s.GetPregonero(ctx)
	if err != nil || !slices.Equal(a.Horas(), []string{"08:30"}) || a.Apagado || a.UpdatedBy != "p0dxD" {
		t.Fatalf("saved %+v (%v)", a, err)
	}
	if got := (PregoneroAjustes{}).Horas(); !slices.Equal(got, DefaultPregonHoras) {
		t.Fatalf("default hours %v", got)
	}
	turno := "2099-01-01 09:00"
	if first, err := s.PregonEnviado(ctx, turno); err != nil || !first {
		t.Fatalf("first claim: %v %v", first, err)
	}
	if again, err := s.PregonEnviado(ctx, turno); err != nil || again {
		t.Fatalf("second claim: %v %v", again, err)
	}
}
