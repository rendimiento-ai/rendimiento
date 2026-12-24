package ruta

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rendimiento-ai/rendimiento/internal/destino"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// valorSecreto is a secret's value, planted where an app's logs, events
// and messages can carry one.
const valorSecreto = "Zq8xT2mN4vB7kL1pR9sW3yH6"

// conSecreto are the forms a secret takes in a log.
var conSecreto = strings.Join([]string{
	"arrancando",
	"DATABASE_URL=postgresql://shop:" + valorSecreto + "@shop-postgres:5432/shop",
	"STRIPE_SECRET_KEY=" + valorSecreto,
	"DB_PASSWORD=" + valorSecreto,
	"Authorization: Bearer " + valorSecreto,
	`{"access_token": "` + valorSecreto + `"}`,
	"listo",
}, "\n")

// plataformaConSecreto is the fake platform with the secret in a step's
// log, a failed release's evidence, a problem and a run's messages.
type plataformaConSecreto struct{ *fakePlataforma }

func (f plataformaConSecreto) StepLog(context.Context, int64, string) (string, error) {
	return conSecreto, nil
}
func (f plataformaConSecreto) ReleaseEvidence(context.Context, int64, int64) (*store.ReleaseEvidence, error) {
	return &store.ReleaseEvidence{Where: "kubernetes", Services: []store.ServiceEvidence{{Name: "web",
		Pods: []store.PodEvidence{{Name: "web-1", Containers: []store.ContainerEvidence{{Name: "web", State: "waiting", PreviousLog: conSecreto}}}}}},
		Events: []store.EvidenceEvent{{Type: "Warning", Reason: "Failed", Object: "Pod/web-1", Message: conSecreto}}}, nil
}
func (f plataformaConSecreto) ListProblems(context.Context, string, time.Time, bool, int) ([]store.Problem, error) {
	return []store.Problem{{Level: "error", Component: "verify", Message: "web did not answer", Detail: conSecreto, Count: 1}}, nil
}

// infraConSecreto is the fake infrastructure with the secret in the pods'
// logs and in the copies.
type infraConSecreto struct{ fakeInfra }

func (f *infraConSecreto) MirarApp(_ context.Context, app *store.App, _ destino.Mirar) (destino.Mirada, error) {
	return destino.Mirada{Donde: "cluster", Espacio: app.Name, Logs: []destino.LogVisto{{Pod: "web-1", Contenedor: "web", Texto: conSecreto}}}, nil
}
func (f *infraConSecreto) CopiasTexto(context.Context, *store.App) (string, error) {
	return conSecreto, nil
}

func (f *infraConSecreto) CorreTexto(context.Context, *store.App) (string, error) {
	return conSecreto, nil
}

// The tools that read what the platform saw (logs, events, messages) and
// how to call them; every other tool reads only the Ruta, which refuses
// secrets when they are written, or acts.
var leenPlataforma = map[string]map[string]any{
	"apps_listar":        {},
	"informe_leer":       {"app": "shop", "version": 70},
	"app_estado":         {"app": "shop"},
	"ejecucion_leer":     {"id": 10},
	"paso_registro":      {"ejecucion": 10, "paso": "web:test"},
	"solicitudes_listar": {},
	"solicitud_leer":     {"id": "t1"},
	"infra_leer":         {"app": "shop", "que": []string{"logs", "eventos"}},
	"copias_leer":        {"app": "shop"},
	"corre_leer":         {"app": "shop"},
	"mesa_leer":          {"app": "shop"},
}

var noLeenPlataforma = map[string]bool{
	"ruta_inicio": true, "ruta_buscar": true, "ruta_leer": true, "cargo_tomar": true, "ruta_anotar": true, "ruta_actualizar": true,
	"cargo_entregar": true, "ejecucion_lanzar": true, "ejecucion_cancelar": true, "ejecucion_reintentar": true,
	"encargos_listar": true, "encargo_leer": true, "encargo_crear": true, "encargo_tomar": true, "encargo_avance": true,
	"encargo_esperar": true, "encargo_entregar": true, "encargo_soltar": true, "comentarios_leer": true, "comentario_responder": true,
	"produccion_pedir": true, "produccion_esperar": true, "permiso_esperar": true, "permiso_pedir": true,
	"servicio_reiniciar": true, "copia_rehacer": true, "lecciones_leer": true, "leccion_proponer": true,
	"retencion_dejar": true, "retencion_levantar": true, "paso_pedir": true, "platicas_esperando": true, "platica_responder": true,
	// Addresses and settings' names, the bitácora's chains, the Mercado's pages.
	"externos_leer": true, "bitacora_verificar": true, "mercado_puestos": true, "mercado_leer": true, "mercado_editar": true, "mercado_abrir": true,
}

// No tool gives an agent a secret's value (encargo 121): planted in every
// log, event and message the platform keeps, it never comes out, whatever
// form it takes. A new tool must say here whether it reads them.
func TestNingunaHerramientaDaSecretos(t *testing.T) {
	m := &memory{keys: map[string]store.AgentKey{}}
	tok, h, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	m.keys[h] = store.AgentKey{ID: 1, Name: "auditora", Role: store.RoleCollaborator, ExpiresAt: time.Now().Add(time.Hour)}
	fp := &fakePlataforma{
		apps: []*store.App{{ID: 1, Name: "shop", Repo: "o/shop", DefaultBranch: "main", Spec: spec.Spec{Services: []spec.Service{{Name: "web"}}}}},
		runs: map[int64]*store.Run{10: {ID: 10, AppID: 1, Branch: "main", Status: store.RunFailed, Message: conSecreto,
			Steps: []store.Step{{ID: "web:test", Kind: "test", Status: "failed", Message: conSecreto}}}},
		choques: mapaDePrueba(),
	}
	perms := &fakePermisos{modos: map[string]string{store.PermPlatformRead: store.ModoAlways, store.PermInfraRead: store.ModoAlways,
		store.PermCopiesRead: store.ModoAlways}, used: map[int64]bool{}}
	srv := httptest.NewServer((&Server{Store: m, Plataforma: plataformaConSecreto{fp}, Permisos: perms, Infra: &infraConSecreto{}}).Handler())
	defer srv.Close()
	s, err := connect(t, srv.URL, tok)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	tools, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if _, lee := leenPlataforma[tool.Name]; !lee && !noLeenPlataforma[tool.Name] {
			t.Errorf("%s: say in leenPlataforma (with its arguments) or noLeenPlataforma whether it reads what the platform saw", tool.Name)
		}
	}
	for name, args := range leenPlataforma {
		res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		b, _ := json.Marshal(res)
		if strings.Contains(string(b), valorSecreto) {
			t.Errorf("%s gave a secret's value: %s", name, b)
		}
		if res.IsError {
			t.Logf("%s answered an error (still checked): %s", name, b)
		}
	}
}
