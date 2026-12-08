package store

import (
	"context"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// A look is kept per app; one that failed keeps the look before it, with
// why (encargo 141).
func TestProteccion(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "proteccion-tienda", Repo: "o/proteccion-tienda", InstallationID: 1, DefaultBranch: "main", Spec: spec.Spec{Services: []spec.Service{{Name: "web", Port: 8080}}}}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Proteccion(ctx, app.ID); err != ErrNotFound {
		t.Fatalf("before the first look: %v", err)
	}
	if err := s.GuardarProteccion(ctx, Proteccion{AppID: app.ID, Pull: true, NoForzar: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.ProteccionFallo(ctx, app.ID, "the forja did not answer"); err != nil {
		t.Fatal(err)
	}
	p, err := s.Proteccion(ctx, app.ID)
	if err != nil || !p.Pull || !p.NoForzar || p.Check || p.Error != "the forja did not answer" || p.Completa() {
		t.Fatalf("after a failed look: %+v %v", p, err)
	}
	if err := s.GuardarProteccion(ctx, Proteccion{AppID: app.ID, Pull: true, Check: true, NoForzar: true, NoBorrar: true}); err != nil {
		t.Fatal(err)
	}
	all, err := s.Protecciones(ctx)
	if err != nil || !all[app.ID].Completa() || all[app.ID].Error != "" {
		t.Fatalf("all: %+v %v", all, err)
	}
	// A plan with no rules clears the look before; a later look clears it.
	if err := s.ProteccionSinReglas(ctx, app.ID); err != nil {
		t.Fatal(err)
	}
	if p, err := s.Proteccion(ctx, app.ID); err != nil || !p.SinReglas || p.Pull || p.Completa() {
		t.Fatalf("with no rules: %+v %v", p, err)
	}
	if err := s.GuardarProteccion(ctx, Proteccion{AppID: app.ID, Pull: true}); err != nil {
		t.Fatal(err)
	}
	if p, err := s.Proteccion(ctx, app.ID); err != nil || p.SinReglas || !p.Pull {
		t.Fatalf("after rules came: %+v %v", p, err)
	}
}
