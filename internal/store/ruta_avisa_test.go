package store

import (
	"context"
	"testing"
	"time"
)

// Before taking a to-do (Ruta 267): its branches and whether they were
// merged, the open cargos in use that said they are doing it, and a
// person's «Sigue abierto», which holds until another branch is merged.
func TestEstadoEntradas(t *testing.T) {
	s := open(t)
	ctx := context.Background()

	hecho, _ := s.AddRuta(ctx, RutaEntry{Kind: KindPendiente, Title: "avisa: ya integrado", Author: "p0dxD", App: "avisa-app"})
	libre, _ := s.AddRuta(ctx, RutaEntry{Kind: KindPendiente, Title: "avisa: libre", Author: "p0dxD", App: "avisa-app"})
	nota, _ := s.AddRuta(ctx, RutaEntry{Kind: KindNota, Title: "avisa: una nota", Author: "p0dxD"})

	if err := s.LinkRutaBranch(ctx, hecho.ID, "avisa-rama", "github"); err != nil {
		t.Fatal(err)
	}
	if err := s.LinkRutaBranch(ctx, hecho.ID, "avisa-otra", "github"); err != nil {
		t.Fatal(err)
	}
	merged := time.Now().Add(-time.Hour).Truncate(time.Second)
	if _, err := s.MarkRutaMerged(ctx, DefaultOrg, "avisa-app", "avisa-rama", "abc123", merged); err != nil {
		t.Fatal(err)
	}

	k1, err := s.CreateAgentKey(ctx, DefaultOrg, "avisa-uno", "avisa-h1", RoleCollaborator, nil, "p0dxD", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	k2, _ := s.CreateAgentKey(ctx, DefaultOrg, "avisa-dos", "avisa-h2", RoleCollaborator, nil, "p0dxD", time.Now().Add(time.Hour))
	c1, err := s.TakeCargo(ctx, k1.ID, "hacer el libre")
	if err != nil {
		t.Fatal(err)
	}
	c2, _ := s.TakeCargo(ctx, k2.ID, "un cargo olvidado")

	// Only to-dos are declared: the note is left out.
	if n, err := s.DeclararEntradas(ctx, c1.ID, DefaultOrg, []int64{libre.ID, nota.ID, libre.ID}); err != nil || n != 1 {
		t.Fatalf("declared: %d %v", n, err)
	}
	if _, err := s.DeclararEntradas(ctx, c2.ID, DefaultOrg, []int64{libre.ID}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordAgentAction(ctx, AgentAction{KeyID: k1.ID, CargoID: &c1.ID, Tool: "ruta_leer", OK: true}); err != nil {
		t.Fatal(err)
	}
	// The second cargo was left open long ago: it no longer counts.
	if _, err := s.pool.Exec(ctx, `UPDATE cargos SET started_at = now() - interval '7 hours' WHERE id = $1`, c2.ID); err != nil {
		t.Fatal(err)
	}

	st, err := s.EstadoEntradas(ctx, []int64{hecho.ID, libre.ID, nota.ID})
	if err != nil {
		t.Fatal(err)
	}
	h := st[hecho.ID]
	if len(h.Ramas) != 2 || h.Ramas[0].Branch != "avisa-rama" || h.Ramas[0].MergedAt == nil || h.Ramas[1].MergedAt != nil {
		t.Fatalf("branches: %+v", h.Ramas)
	}
	if in := h.Integradas(); len(in) != 1 || in[0].Branch != "avisa-rama" || len(h.Tienen) != 0 {
		t.Fatalf("merged: %+v, who: %+v", in, h.Tienen)
	}
	l := st[libre.ID]
	if len(l.Tienen) != 1 || l.Tienen[0].CargoID != c1.ID || l.Tienen[0].Llave != "avisa-uno" || l.Tienen[0].Purpose != "hacer el libre" {
		t.Fatalf("who has it: %+v", l.Tienen)
	}
	if len(l.Integradas()) != 0 {
		t.Fatalf("nothing merged: %+v", l.Ramas)
	}

	// «Sigue abierto» takes it out of «¿Ya quedaron?» …
	if err := s.SigueAbierta(ctx, hecho.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.SigueAbierta(ctx, nota.ID); err != ErrNotFound {
		t.Fatalf("a note is not a to-do: %v", err)
	}
	st, _ = s.EstadoEntradas(ctx, []int64{hecho.ID})
	if st[hecho.ID].SigueAbierto == nil || len(st[hecho.ID].Integradas()) != 0 {
		t.Fatalf("still open: %+v", st[hecho.ID])
	}
	// … until another branch of it is merged.
	if _, err := s.MarkRutaMerged(ctx, DefaultOrg, "avisa-app", "avisa-otra", "def456", time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	st, _ = s.EstadoEntradas(ctx, []int64{hecho.ID})
	if in := st[hecho.ID].Integradas(); len(in) != 1 || in[0].Branch != "avisa-otra" {
		t.Fatalf("merged again: %+v", in)
	}

	// A handed-over cargo no longer has it.
	if err := s.HandOver(ctx, c1.ID, "listo", ""); err != nil {
		t.Fatal(err)
	}
	st, _ = s.EstadoEntradas(ctx, []int64{libre.ID})
	if len(st[libre.ID].Tienen) != 0 {
		t.Fatalf("handed over: %+v", st[libre.ID].Tienen)
	}
}
