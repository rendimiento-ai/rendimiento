package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

// A person's lesson holds at once; an agent's waits for a person's yes.
// The list leaves another organization's out, takes an app's and every
// app's, puts the confirmed first and counts each use.
func TestLecciones(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	otra, err := s.CreateOrg(ctx, "otra-leccion", "Otra", "alguien")
	if err != nil {
		t.Fatal(err)
	}
	ensenada, err := s.NuevaLeccion(ctx, Leccion{OrgID: DefaultOrg, Parte: ParteDesplegar, Cuando: "una app con language: java en arm64",
		Hace: "darle 5 minutos a su sonda de arranque", Accion: "recomendar", Autor: "p0dxD"})
	if err != nil {
		t.Fatal(err)
	}
	if !ensenada.Aplica() || ensenada.ConfirmadaPor != "p0dxD" || ensenada.ConfirmadaAt == nil || ensenada.AutorTipo != QuienPersona || ensenada.Origen != "persona" {
		t.Fatalf("a person's lesson: %+v", ensenada)
	}
	propuesta, err := s.NuevaLeccion(ctx, Leccion{OrgID: DefaultOrg, Parte: ParteConstruir, App: "tienda", Cuando: "la imagen base no tiene arm64",
		Hace: "esperarla", Accion: "esperar", Origen: "ejecucion", OrigenRef: "1976", Autor: "Claude main", AutorTipo: QuienAgente})
	if err != nil {
		t.Fatal(err)
	}
	if propuesta.Aplica() || propuesta.Estado != LeccionPorConfirmar || propuesta.ConfirmadaAt != nil {
		t.Fatalf("an agent's lesson waits: %+v", propuesta)
	}
	if _, err := s.NuevaLeccion(ctx, Leccion{OrgID: otra.ID, Parte: ParteConstruir, Cuando: "x", Hace: "y", Autor: "alguien"}); err != nil {
		t.Fatal(err)
	}
	otraApp, err := s.NuevaLeccion(ctx, Leccion{OrgID: DefaultOrg, Parte: ParteConstruir, App: "blog", Cuando: "x", Hace: "y", Autor: "p0dxD"})
	if err != nil {
		t.Fatal(err)
	}

	todas, err := s.Lecciones(ctx, DefaultOrg, LeccionFiltro{})
	if err != nil {
		t.Fatal(err)
	}
	if len(todas) != 3 || !todas[0].Aplica() || todas[2].ID != propuesta.ID {
		t.Fatalf("the confirmed first, this organization's only: %+v", todas)
	}
	deTienda, _ := s.Lecciones(ctx, DefaultOrg, LeccionFiltro{App: "tienda"})
	for _, l := range deTienda {
		if l.ID == otraApp.ID {
			t.Fatal("another app's lesson in tienda's")
		}
	}
	if len(deTienda) != 2 {
		t.Fatalf("tienda's and every app's: %+v", deTienda)
	}

	// Confirmed, it says by whom; paused, it keeps that; discarded, it leaves the page's list.
	l, err := s.EstadoLeccion(ctx, propuesta.ID, LeccionConfirmada, "p0dxD")
	if err != nil || !l.Aplica() || l.ConfirmadaPor != "p0dxD" {
		t.Fatalf("confirmed: %+v %v", l, err)
	}
	if l, _ = s.EstadoLeccion(ctx, propuesta.ID, LeccionPausada, "otro"); l.Aplica() || l.ConfirmadaPor != "p0dxD" {
		t.Fatalf("paused: %+v", l)
	}
	if _, err := s.EstadoLeccion(ctx, propuesta.ID, "olvidada", "p0dxD"); err == nil {
		t.Error("an unknown state")
	}
	if _, err := s.EstadoLeccion(ctx, 999999, LeccionPausada, "p0dxD"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a lesson that is not: %v", err)
	}
	if _, err := s.EstadoLeccion(ctx, otraApp.ID, LeccionDescartada, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	if lista, _ := s.Lecciones(ctx, DefaultOrg, LeccionFiltro{SinDescartadas: true}); len(lista) != 2 {
		t.Fatalf("without the discarded: %+v", lista)
	}

	// An edit changes only what it gives.
	hace := "darle 6 minutos"
	if l, err = s.EditarLeccion(ctx, ensenada.ID, LeccionCambio{Hace: &hace}, "p0dxD"); err != nil || l.Hace != hace || l.Cuando != ensenada.Cuando {
		t.Fatalf("edited: %+v %v", l, err)
	}

	// Each use counts.
	antes := time.Now().Add(-time.Minute)
	for _, donde := range []string{"run 2041", "run 2042"} {
		if err := s.UsarLeccion(ctx, ensenada.ID, donde, "construir"); err != nil {
			t.Fatal(err)
		}
	}
	if l, _ = s.Leccion(ctx, ensenada.ID); l.Usos != 2 || l.UltimoUso == nil {
		t.Fatalf("used twice: %+v", l)
	}
	usos, err := s.UsosLeccion(ctx, ensenada.ID, 10)
	if err != nil || len(usos) != 2 || usos[0].Donde != "run 2042" {
		t.Fatalf("uses: %+v %v", usos, err)
	}
	if n, err := s.UsosDesde(ctx, DefaultOrg, antes); err != nil || n != 2 {
		t.Fatalf("uses since: %d %v", n, err)
	}
	if n, _ := s.UsosDesde(ctx, otra.ID, antes); n != 0 {
		t.Fatalf("another organization's uses: %d", n)
	}
}
