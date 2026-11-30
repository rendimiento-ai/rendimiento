package api

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// The queue shows what agents outside the platform work on, with their last
// avance; a collaborator lets one go (a guest does not), and it is pending
// again with who let it go in its history.
func TestColaDeFuera(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	if err := e.store.SetMember(ctx, store.DefaultOrg, "mira-fuera", store.MemberGuest, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	me, mira := e.session(t, "p0dxD"), e.session(t, "mira-fuera")
	sp := &spec.Spec{}
	sp.Default()
	if err := e.store.CreateApp(ctx, &store.App{Name: "fuera-api", Repo: "p0dxD/fuera-api", DefaultBranch: "main", Spec: *sp}); err != nil {
		t.Fatal(err)
	}
	k, err := e.store.CreateAgentKey(ctx, store.DefaultOrg, "Claude en la laptop", hashToken(randomToken()), store.RoleCollaborator, nil, "p0dxD", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	c, _ := e.store.TakeCargo(ctx, k.ID, "trabajar de fuera")
	enc, err := e.store.CreateEncargo(ctx, store.Encargo{Title: "Arreglar la ranura", App: "fuera-api", CreatedBy: "p0dxD", OrgID: store.DefaultOrg})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.TakeEncargo(ctx, enc.ID, k.ID, c.ID, k.Name); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.AvanceEncargo(ctx, enc.ID, k.ID, k.Name, "Plan: leer freeCache y apartar la ranura.", ""); err != nil {
		t.Fatal(err)
	}

	r, body := e.do(t, "GET", "/api/encargos/cola", "", mira, nil)
	var cola Cola
	if err := json.Unmarshal([]byte(body), &cola); err != nil || r.StatusCode != 200 {
		t.Fatalf("queue: %d %s", r.StatusCode, body)
	}
	var w *store.EncargoTrabajo
	for i := range cola.Fuera {
		if cola.Fuera[i].ID == enc.ID {
			w = &cola.Fuera[i]
		}
	}
	if w == nil || w.KeyName != "Claude en la laptop" || w.Avances != 1 || w.UltimoAvance.Note != "Plan: leer freeCache y apartar la ranura." || w.SinNoticias || w.Rama == "" {
		t.Fatalf("outside work: %s", body)
	}

	url := fmt.Sprintf("/api/encargos/%d/soltar", enc.ID)
	if r, _ := e.do(t, "POST", url, `{}`, mira, nil); r.StatusCode != 403 {
		t.Fatalf("a guest let it go: %d", r.StatusCode)
	}
	r, body = e.do(t, "POST", url, `{"reason":"sin noticias hace una hora"}`, me, nil)
	var out store.Encargo
	if err := json.Unmarshal([]byte(body), &out); err != nil || r.StatusCode != 200 || out.Status != store.EncargoPending || out.KeyID != nil {
		t.Fatalf("let go: %d %s", r.StatusCode, body)
	}
	if l := out.Log[len(out.Log)-1]; l.What != "released" || l.Who != "p0dxD" || l.Note != "sin noticias hace una hora" {
		t.Fatalf("its history: %+v", l)
	}
	if r, _ := e.do(t, "POST", url, `{}`, me, nil); r.StatusCode != 409 {
		t.Fatalf("let go twice: %d", r.StatusCode)
	}
}
