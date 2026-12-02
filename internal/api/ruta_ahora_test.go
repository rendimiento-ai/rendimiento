package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// «Ahora» (Ruta 267): the key that works, with its cargo, the to-dos it
// said it does and its last call.
func TestRutaAhoraAPI(t *testing.T) {
	e := newEnv(t, false)
	srv := httptest.NewServer(e.s.Handler())
	t.Cleanup(srv.Close)
	e.srv = srv
	me := e.session(t, "p0dxD")
	ctx := context.Background()

	p, _ := e.store.AddRuta(ctx, store.RutaEntry{Kind: store.KindPendiente, Title: "ahora: el pendiente", Author: "p0dxD"})
	k, err := e.store.CreateAgentKey(ctx, store.DefaultOrg, "ahora-api", "ahora-api-h", store.RoleCollaborator, nil, "p0dxD", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	c, _ := e.store.TakeCargo(ctx, k.ID, "hacer el pendiente")
	if _, err := e.store.DeclararEntradas(ctx, c.ID, store.DefaultOrg, []int64{p.ID}); err != nil {
		t.Fatal(err)
	}
	if err := e.store.RecordAgentAction(ctx, store.AgentAction{KeyID: k.ID, CargoID: &c.ID, Tool: "cargo_tomar", OK: true}); err != nil {
		t.Fatal(err)
	}

	r, body := e.do(t, "GET", "/api/ruta/ahora", "", me, nil)
	var out []store.AhoraLlave
	if r.StatusCode != 200 || json.Unmarshal([]byte(body), &out) != nil {
		t.Fatalf("ahora: %d %s", r.StatusCode, body)
	}
	var mine *store.AhoraLlave
	for i := range out {
		if out[i].KeyID == k.ID {
			mine = &out[i]
		}
	}
	if mine == nil || mine.Cargo == nil || mine.Cargo.Purpose != "hacer el pendiente" || len(mine.Cargo.Entradas) != 1 || mine.Ultima == nil || mine.Ultima.Tool != "cargo_tomar" {
		t.Fatalf("ahora: %s", body)
	}
}
