package store

import (
	"context"
	"testing"
)

// An adoption's pull request is kept once per object: a second one
// replaces the first, and it is forgotten when the object is
// rendimiento's.
func TestAdopciones(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "adop-tienda", Repo: "o/adop-tienda", InstallationID: 1, DefaultBranch: "main"}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	a := &Adopcion{AppID: app.ID, Ambiente: "production", Tipo: "CronJob", Nombre: "limpieza", Entrada: "limpieza", Numero: 7, URL: "https://example.com/pr/7", Por: "ana"}
	if err := s.GuardarAdopcion(ctx, a); err != nil || a.ID == 0 {
		t.Fatalf("kept: %v", err)
	}
	b := &Adopcion{AppID: app.ID, Ambiente: "production", Tipo: "CronJob", Nombre: "limpieza", Entrada: "limpieza", Numero: 8, URL: "https://example.com/pr/8", Por: "beto"}
	if err := s.GuardarAdopcion(ctx, b); err != nil {
		t.Fatal(err)
	}
	l, err := s.Adopciones(ctx, app.ID)
	if err != nil || len(l) != 1 || l[0].Numero != 8 || l[0].Por != "beto" {
		t.Fatalf("open adoptions: %+v %v", l, err)
	}
	if err := s.TerminarAdopcion(ctx, l[0].ID); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.Adopciones(ctx, app.ID); len(l) != 0 {
		t.Fatalf("still open: %+v", l)
	}
}
