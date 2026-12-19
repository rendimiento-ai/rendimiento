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

// fakeReglas answers whole questions (encargo 125) with the store's own
// evaluator over rules in memory, and fakePermisos for the rest; the key's
// own branch is the one named in propia.
type fakeReglas struct {
	*fakePermisos
	reglas []store.PermisoRegla
	propia string
}

func (f *fakeReglas) PermisoDecideCon(ctx context.Context, c store.PermisoConsulta) (store.Decision, error) {
	if r := store.EvaluarReglas(f.reglas, c, store.Hechos{CargoAbierto: true, RamaPropia: c.Rama != "" && c.Rama == f.propia}); r != nil {
		return store.Decision{Modo: store.ModoDeEfecto(r.Efecto), Regla: r.Ref(), Personas: max(r.Personas, 1)}, nil
	}
	d, err := f.PermisoDecide(ctx, c.OrgID, c.Sujeto, c.Permiso, c.App, c.Accion, c.EncargoID)
	d.Regla, d.Personas = &store.ReglaRef{Omision: true, Permiso: c.Permiso, Modo: d.Modo}, 1
	return d, err
}

// With the encargo's example rule, a key retries its own branch's run
// without asking; restarting still asks and says the default rule decided;
// a rule that denies says its name; and the branch reaches the rules.
func TestReglasDeLlave(t *testing.T) {
	m := &memory{keys: map[string]store.AgentKey{}}
	tok, h, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	k := store.AgentKey{ID: 42, Name: "claude-de-ana", Role: store.RoleCollaborator, CreatedBy: "p0dxD", ExpiresAt: time.Now().Add(time.Hour)}
	m.keys[h] = k
	fp := &fakePlataforma{apps: []*store.App{{ID: 1, Name: "shop", Repo: "o/shop", DefaultBranch: "main", Spec: spec.Spec{Services: []spec.Service{{Name: "web"}}}}},
		runs: map[int64]*store.Run{
			10: {ID: 10, AppID: 1, Branch: "feature/encargo-7-carrito", Status: store.RunFailed},
			11: {ID: 11, AppID: 1, Branch: "ajena", Status: store.RunFailed},
		}}
	perms := &fakeReglas{fakePermisos: &fakePermisos{modos: map[string]string{store.PermEffects: store.ModoAsk}, used: map[int64]bool{}}, propia: "feature/encargo-7-carrito",
		reglas: []store.PermisoRegla{{ID: 3, Nombre: "Reintentar su propia rama", QuienTipo: store.ReglaLlaves, Acciones: []string{store.AccReintentar},
			RamaPropia: true, Efecto: store.EfectoPermitir, Personas: 1, Activa: true, HoraDesde: -1, HoraHasta: -1}}}
	srv := httptest.NewServer((&Server{Store: m, Plataforma: fp, Permisos: perms, Infra: &fakeInfra{}}).Handler())
	defer srv.Close()
	s, err := connect(t, srv.URL, tok)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	call(t, s, "cargo_tomar", map[string]any{"proposito": "Arreglar el carrito de shop"})

	if _, msg := call(t, s, "ejecucion_reintentar", map[string]any{"id": 10}); msg != "" || len(perms.pedidos) != 0 {
		t.Fatalf("retry of its own branch: %q %+v", msg, perms.pedidos)
	}
	if _, msg := call(t, s, "ejecucion_reintentar", map[string]any{"id": 11}); !strings.Contains(msg, "necesita permiso") || !strings.Contains(msg, "regla por omisión") {
		t.Fatalf("retry of another branch: %q", msg)
	}
	_, msg := call(t, s, "servicio_reiniciar", map[string]any{"app": "shop", "servicio": "web"})
	if !strings.Contains(msg, "necesita permiso") || !strings.Contains(msg, "regla por omisión") {
		t.Fatalf("restart: %q", msg)
	}
	perms.reglas = append([]store.PermisoRegla{{ID: 4, Nombre: "Nada de reinicios", Porque: "es viernes", QuienTipo: store.ReglaTodos,
		Acciones: []string{store.AccReiniciar}, Efecto: store.EfectoNegar, Personas: 1, Activa: true, HoraDesde: -1, HoraHasta: -1}}, perms.reglas...)
	if _, msg := call(t, s, "servicio_reiniciar", map[string]any{"app": "shop", "servicio": "web"}); !strings.Contains(msg, "«Nada de reinicios»") || !strings.Contains(msg, "es viernes") || strings.Contains(msg, "necesita permiso") {
		t.Fatalf("denied restart: %q", msg)
	}
	perms.reglas[0].Efecto, perms.reglas[0].Personas = store.EfectoPedir, 2
	_, msg = call(t, s, "servicio_reiniciar", map[string]any{"app": "shop", "servicio": "cola"})
	if !strings.Contains(msg, "dos personas") || !strings.Contains(msg, "«Nada de reinicios»") {
		t.Fatalf("two people: %q", msg)
	}
	last := perms.pedidos[len(perms.pedidos)-1]
	if last.Personas != 2 || last.Regla != "Nada de reinicios" {
		t.Fatalf("the request: %+v", last)
	}
}
