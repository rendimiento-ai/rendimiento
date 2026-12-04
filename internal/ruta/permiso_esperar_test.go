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

// An agent learns a person's answer to its request without being told
// (encargo 131): permiso_esperar returns within a second of the answer;
// encargo_esperar, waiting on a run, wakes when a request is answered and
// says which; the «needs permission» answer points to permiso_esperar;
// and an action with effect is not asked for by hand (pedido 35 was
// approved and unlocked nothing).
func TestPermisoEsperar(t *testing.T) {
	m := &memory{keys: map[string]store.AgentKey{}}
	tok, h, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	k := store.AgentKey{ID: 7, Name: "claude-main", Role: store.RoleCollaborator, CreatedBy: "p0dxD", ExpiresAt: time.Now().Add(time.Hour)}
	m.keys[h] = k
	otroTok, otroH, _ := NewToken()
	m.keys[otroH] = store.AgentKey{ID: 8, Name: "otro", Role: store.RoleCollaborator, ExpiresAt: time.Now().Add(time.Hour)}
	fe := &fakeEncargos{keys: map[int64]string{7: "claude-main"}}
	if _, err := fe.CreateEncargo(context.Background(), store.Encargo{Title: "Arreglar el carrito", App: "shop", CreatedBy: "p0dxD"}); err != nil {
		t.Fatal(err)
	}
	fp := &fakePlataforma{apps: []*store.App{{ID: 1, Name: "shop", Repo: "o/shop", DefaultBranch: "main", Spec: spec.Spec{Services: []spec.Service{{Name: "web"}}}}},
		runs: map[int64]*store.Run{10: {ID: 10, AppID: 1, Branch: "carrito", Status: store.RunFailed}}}
	perms := &fakePermisos{modos: map[string]string{store.PermEffects: store.ModoAsk}, used: map[int64]bool{}}
	server := &Server{Store: m, Plataforma: fp, Encargos: fe, Permisos: perms, PausaAprobacion: 20 * time.Millisecond}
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
	call(t, s, "cargo_tomar", map[string]any{"proposito": "Arreglar el carrito de shop"})

	// By hand, an action with effect is refused, with what to do instead.
	if _, msg := call(t, s, "permiso_pedir", map[string]any{"permiso": "effects", "app": "shop", "que": "reintentar la 10", "por_que": "falló por la red"}); !strings.Contains(msg, "llame a la herramienta") || len(perms.pedidos) != 0 {
		t.Fatalf("effects by hand: %q %+v", msg, perms.pedidos)
	}
	// The tool asks, and says to wait with permiso_esperar.
	_, msg := call(t, s, "ejecucion_reintentar", map[string]any{"id": 10})
	if !strings.Contains(msg, "necesita permiso") || !strings.Contains(msg, "permiso_esperar (pedido 1)") || len(perms.pedidos) != 1 {
		t.Fatalf("asked: %q %+v", msg, perms.pedidos)
	}

	// Nobody answers: it says so when its time is up.
	out, msg := call(t, s, "permiso_esperar", map[string]any{"pedido": 1, "segundos": 1})
	if msg != "" || out["respondido"] != false || !strings.Contains(out["nota"].(string), "vuelva a llamar permiso_esperar") {
		t.Fatalf("unanswered: %v %q", out, msg)
	}
	// Another key's request is not its.
	otro, _ := connect(t, srv.URL, otroTok)
	defer otro.Close()
	if _, msg := call(t, otro, "permiso_esperar", map[string]any{"pedido": 1, "segundos": 1}); !strings.Contains(msg, "no existe el pedido 1") {
		t.Fatalf("another key's: %q", msg)
	}

	// A person answers while it waits: it returns within a second.
	go func() {
		time.Sleep(200 * time.Millisecond)
		perms.responder(1, store.AlcanceOnce, "p0dxD")
		perms.dar(store.SujetoLlave(k.ID), store.PermEffects, "shop", store.AlcanceOnce, "retry:10")
	}()
	start := time.Now()
	out, msg = call(t, s, "permiso_esperar", map[string]any{"pedido": 1, "segundos": 30})
	if took := time.Since(start); msg != "" || out["respondido"] != true || out["dice"] != "sí, solo esta vez" || out["quien"] != "p0dxD" || took > time.Second {
		t.Fatalf("answered: %v %q after %s", out, msg, time.Since(start))
	}
	if _, msg := call(t, s, "ejecucion_reintentar", map[string]any{"id": 10}); msg != "" {
		t.Fatalf("retry once given: %q", msg)
	}

	// Waiting on a run, an answer to another request wakes encargo_esperar.
	call(t, s, "encargo_tomar", map[string]any{"id": 1})
	fp.mu.Lock()
	fp.runs[11] = &store.Run{ID: 11, AppID: 1, Branch: "carrito", Status: store.RunRunning}
	fp.mu.Unlock()
	if _, msg := call(t, s, "ejecucion_lanzar", map[string]any{"app": "shop", "rama": "otra"}); !strings.Contains(msg, "pedido 2") {
		t.Fatalf("second request: %q", msg)
	}
	go func() {
		time.Sleep(200 * time.Millisecond)
		perms.responder(2, store.PedidoNo, "p0dxD")
	}()
	start = time.Now()
	out, msg = call(t, s, "encargo_esperar", map[string]any{"id": 1, "ejecucion": 11, "segundos": 30})
	got, _ := out["pedidos_respondidos"].([]any)
	if took := time.Since(start); msg != "" || out["terminada"] != false || len(got) != 1 || got[0].(map[string]any)["dice"] != "no" ||
		!strings.Contains(out["nota"].(string), "respondió su pedido 2") || took > 2*time.Second {
		t.Fatalf("woken by an answer: %v %q after %s", out, msg, time.Since(start))
	}
}
