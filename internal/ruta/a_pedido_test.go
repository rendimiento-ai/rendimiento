package ruta

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// pedidos are the steps paso_pedir asked the fake platform for, and lista
// the runs it climbed (a_pedido.go).
var _ Pedidor = (*fakePlataforma)(nil)

func (f *fakePlataforma) PedirPaso(_ context.Context, runID int64, paso, por string) (*store.Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queued = append(f.queued, "paso "+paso+" "+por)
	f.runs[runID].Status = store.RunQueued
	return f.runs[runID], nil
}

func (f *fakePlataforma) ListaRama(_ context.Context, runID int64, por string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queued = append(f.queued, "lista "+por)
	f.runs[runID].ListaPor = por
	return true, nil
}

// An agent asks for a step with paso_pedir, an action with effect; climbing
// the branch to «Lista para integrar» is a permission of its own, so an
// agent allowed to run a step still cannot climb it (encargo 173).
func TestPasoPedir(t *testing.T) {
	m := &memory{keys: map[string]store.AgentKey{}}
	tok, h, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	k := store.AgentKey{ID: 7, Name: "claude-main", Role: store.RoleCollaborator, CreatedBy: "p0dxD", ExpiresAt: time.Now().Add(time.Hour)}
	m.keys[h] = k
	fp := &fakePlataforma{apps: []*store.App{{ID: 1, Name: "shop", Repo: "o/shop", DefaultBranch: "main", Spec: spec.Spec{Services: []spec.Service{{Name: "web"}}}}},
		runs: map[int64]*store.Run{
			20: {ID: 20, AppID: 1, Branch: "pide", Status: store.RunSucceeded, Peldano: spec.RungPush},
			21: {ID: 21, AppID: 1, Branch: "main", Status: store.RunSucceeded, Deploy: true},
		}}
	perms := &fakePermisos{modos: map[string]string{store.PermEffects: store.ModoAsk}, used: map[int64]bool{}}
	server := &Server{Store: m, Plataforma: fp, Permisos: perms, PausaAprobacion: 20 * time.Millisecond}
	srv := httptest.NewServer(server.Handler())
	defer srv.Close()
	if len(server.faltan) > 0 {
		t.Fatalf("no English for:\n%s", strings.Join(server.faltan, "\n"))
	}
	s, err := connect(t, srv.URL, tok)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	queued := func() string {
		fp.mu.Lock()
		defer fp.mu.Unlock()
		return strings.Join(fp.queued, "|")
	}

	if _, msg := call(t, s, "paso_pedir", map[string]any{"ejecucion": 20, "paso": "carga:task"}); !strings.Contains(msg, "cargo") {
		t.Fatalf("without a cargo: %q", msg)
	}
	call(t, s, "cargo_tomar", map[string]any{"proposito": "Probar la carga de shop"})

	// Without permission: neither a step nor «Lista».
	if _, msg := call(t, s, "paso_pedir", map[string]any{"ejecucion": 20, "lista": true}); !strings.Contains(msg, "necesita permiso") || queued() != "" {
		t.Fatalf("lista without permission: %q %s", msg, queued())
	}
	if _, msg := call(t, s, "paso_pedir", map[string]any{"ejecucion": 20, "paso": "carga:task"}); !strings.Contains(msg, "necesita permiso") || queued() != "" {
		t.Fatalf("a step without permission: %q %s", msg, queued())
	}

	// Allowed to run the step: it runs, but «Lista» still asks.
	perms.dar(store.SujetoLlave(k.ID), store.PermEffects, "shop", store.AlcanceOnce, "paso:20:carga:task")
	if _, msg := call(t, s, "paso_pedir", map[string]any{"ejecucion": 20, "paso": "carga:task"}); msg != "" || queued() != "paso carga:task claude-main" {
		t.Fatalf("a step allowed: %q %s", msg, queued())
	}
	if _, msg := call(t, s, "paso_pedir", map[string]any{"ejecucion": 20, "lista": true}); !strings.Contains(msg, "necesita permiso") || strings.Contains(queued(), "lista") {
		t.Fatalf("lista with the step's permission: %q %s", msg, queued())
	}
	perms.dar(store.SujetoLlave(k.ID), store.PermEffects, "shop", store.AlcanceOnce, "lista:20")
	if _, msg := call(t, s, "paso_pedir", map[string]any{"ejecucion": 20, "lista": true}); msg != "" || !strings.HasSuffix(queued(), "|lista claude-main") {
		t.Fatalf("lista allowed: %q %s", msg, queued())
	}

	// Never on the main branch, nor with nothing to do.
	if _, msg := call(t, s, "paso_pedir", map[string]any{"ejecucion": 21, "paso": "carga:task"}); !strings.Contains(msg, "rama principal") {
		t.Fatalf("main: %q", msg)
	}
	if _, msg := call(t, s, "paso_pedir", map[string]any{"ejecucion": 20}); !strings.Contains(msg, "diga el paso") {
		t.Fatalf("nothing asked: %q", msg)
	}
}
