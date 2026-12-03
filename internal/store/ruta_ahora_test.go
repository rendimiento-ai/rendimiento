package store

import (
	"context"
	"testing"
	"time"
)

// «Ahora» (Ruta 267): each key that works, with its open cargo, the to-dos
// it said it does, its encargos and its last call; a key that did nothing
// today and a revoked one are left out.
func TestAhora(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	org, err := s.CreateOrg(ctx, "ahora-org", "ahora-org", "p0dxD")
	if err != nil {
		t.Fatal(err)
	}
	pend, _ := s.AddRuta(ctx, RutaEntry{Kind: KindPendiente, Title: "ahora: un pendiente", Author: "p0dxD", OrgID: org.ID})
	trabaja, _ := s.CreateAgentKey(ctx, org.ID, "ahora-trabaja", "ahora-h1", RoleCollaborator, nil, "p0dxD", time.Now().Add(time.Hour))
	callada, _ := s.CreateAgentKey(ctx, org.ID, "ahora-callada", "ahora-h2", RoleCollaborator, nil, "p0dxD", time.Now().Add(time.Hour))
	revocada, _ := s.CreateAgentKey(ctx, org.ID, "ahora-revocada", "ahora-h3", RoleCollaborator, nil, "p0dxD", time.Now().Add(time.Hour))
	c, err := s.TakeCargo(ctx, trabaja.ID, "hacer el pendiente")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeclararEntradas(ctx, c.ID, org.ID, []int64{pend.ID}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordAgentAction(ctx, AgentAction{KeyID: trabaja.ID, CargoID: &c.ID, Tool: "ruta_leer", OK: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordAgentAction(ctx, AgentAction{KeyID: callada.ID, Tool: "ruta_inicio", OK: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE agent_actions SET at = now() - interval '2 days' WHERE key_id = $1`, callada.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TakeCargo(ctx, revocada.ID, "no sale"); err != nil {
		t.Fatal(err)
	}
	if err := s.RevokeAgentKey(ctx, revocada.ID); err != nil {
		t.Fatal(err)
	}
	enc, err := s.CreateEncargo(ctx, Encargo{Title: "ahora: un encargo", Body: "x", CreatedBy: "p0dxD", OrgID: org.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE encargos SET status = 'taken', key_id = $2, cargo_id = $3, doing = 'ruta_leer:la decisión' WHERE id = $1`, enc.ID, trabaja.ID, c.ID); err != nil {
		t.Fatal(err)
	}

	got, err := s.Ahora(ctx, org.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Llave != "ahora-trabaja" {
		t.Fatalf("ahora: %+v", got)
	}
	l := got[0]
	if l.Cargo == nil || l.Cargo.ID != c.ID || len(l.Cargo.Entradas) != 1 || l.Cargo.Entradas[0].ID != pend.ID {
		t.Fatalf("cargo: %+v", l.Cargo)
	}
	if len(l.Encargos) != 1 || l.Encargos[0].ID != enc.ID || l.Encargos[0].Doing != "ruta_leer:la decisión" {
		t.Fatalf("encargos: %+v", l.Encargos)
	}
	if l.Ultima == nil || l.Ultima.Tool != "ruta_leer" || !l.Ultima.OK {
		t.Fatalf("last call: %+v", l.Ultima)
	}
}

// A cargo with no call in six hours is closed, saying why; one in use, or
// whose last call is recent though it started long ago, stays open.
func TestCerrarCargosQuietos(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	olvidada, _ := s.CreateAgentKey(ctx, DefaultOrg, "quieto-olvidado", "quieto-h1", RoleCollaborator, nil, "p0dxD", time.Now().Add(time.Hour))
	usada, _ := s.CreateAgentKey(ctx, DefaultOrg, "quieto-usado", "quieto-h2", RoleCollaborator, nil, "p0dxD", time.Now().Add(time.Hour))
	viejo, _ := s.TakeCargo(ctx, olvidada.ID, "se fue sin entregar")
	vivo, _ := s.TakeCargo(ctx, usada.ID, "lleva días, pero sigue")
	if _, err := s.pool.Exec(ctx, `UPDATE cargos SET started_at = now() - interval '3 days' WHERE id = ANY($1)`, []int64{viejo.ID, vivo.ID}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordAgentAction(ctx, AgentAction{KeyID: olvidada.ID, CargoID: &viejo.ID, Tool: "ruta_leer", OK: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE agent_actions SET at = now() - interval '7 hours' WHERE cargo_id = $1`, viejo.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordAgentAction(ctx, AgentAction{KeyID: usada.ID, CargoID: &vivo.ID, Tool: "ruta_leer", OK: true}); err != nil {
		t.Fatal(err)
	}

	closed, err := s.CerrarCargosQuietos(ctx, CargoActivo)
	if err != nil {
		t.Fatal(err)
	}
	var mine []Cargo
	for _, c := range closed {
		if c.ID == viejo.ID || c.ID == vivo.ID {
			mine = append(mine, c)
		}
	}
	if len(mine) != 1 || mine[0].ID != viejo.ID || mine[0].Entrega != CerradoSolo || mine[0].EndedAt == nil {
		t.Fatalf("closed %+v", mine)
	}
	if _, err := s.OpenCargo(ctx, usada.ID); err != nil {
		t.Fatalf("the cargo in use was closed: %v", err)
	}
	// The key takes another.
	if _, err := s.TakeCargo(ctx, olvidada.ID, "de vuelta"); err != nil {
		t.Fatal(err)
	}
}
