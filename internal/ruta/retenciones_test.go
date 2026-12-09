package ruta

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// fakePlataforma keeps retentions in memory.
func (f *fakePlataforma) Retenciones(_ context.Context, appID int64, lifted bool) ([]store.Retencion, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.Retencion
	for _, r := range f.retenciones {
		if r.AppID == appID && (lifted || r.Viva()) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakePlataforma) Retener(_ context.Context, app *store.App, r store.Retencion) (store.RetencionHecha, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, x := range f.retenciones {
		if x.AppID == app.ID && x.Viva() && strings.EqualFold(x.Dependencia, r.Dependencia) {
			return store.RetencionHecha{}, store.ErrRetencionViva
		}
	}
	r.ID, r.AppID, r.CreatedAt = int64(len(f.retenciones)+1), app.ID, time.Now()
	r.Rama = "retencion/" + r.Dependencia
	f.retenciones = append(f.retenciones, r)
	return store.RetencionHecha{Retencion: r, Enlace: "https://example.com/pull/new/" + r.Rama}, nil
}

func (f *fakePlataforma) LevantarRetencion(_ context.Context, app *store.App, id int64, who, why string) (store.RetencionHecha, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, r := range f.retenciones {
		if r.ID == id && r.AppID == app.ID && r.Viva() {
			now := time.Now()
			r.LevantadaAt, r.LevantadaPor, r.LevantadaRazon, r.RamaLevantar = &now, who, why, "retencion/levantar-"+r.Dependencia
			f.retenciones[i] = r
			return store.RetencionHecha{Retencion: r, Enlace: "https://example.com/pull/new/" + r.RamaLevantar}, nil
		}
	}
	return store.RetencionHecha{}, store.ErrNotFound
}

// An agent holds an update back instead of pinning it on main: app_estado
// shows it with its reason, a second one for the same dependency is
// refused, and lifting it gives the branch that takes the rule out.
func TestRetencionesTools(t *testing.T) {
	m := &memory{keys: map[string]store.AgentKey{}}
	tok, h, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	m.keys[h] = store.AgentKey{ID: 1, Name: "colaborador", Role: store.RoleCollaborator, ExpiresAt: time.Now().Add(time.Hour)}
	fp := &fakePlataforma{apps: []*store.App{{ID: 1, Name: "stocks", Repo: "o/stocks", DefaultBranch: "main"}}, runs: map[int64]*store.Run{}}
	srv := httptest.NewServer((&Server{Store: m, Plataforma: fp}).Handler())
	defer srv.Close()
	col, err := connect(t, srv.URL, tok)
	if err != nil {
		t.Fatal(err)
	}
	defer col.Close()

	dejar := map[string]any{"app": "stocks", "dependencia": "pandas", "permitidas": "<3", "retenida": "3.0.0", "decision": "esperar",
		"razon": "pandas 3 quita DataFrame.append, que usa la app", "ejecucion": 2601}
	if _, msg := call(t, col, "retencion_dejar", dejar); !strings.Contains(msg, "cargo") {
		t.Fatalf("without a cargo: %q", msg)
	}
	call(t, col, "cargo_tomar", map[string]any{"proposito": "Retener pandas 3 en stocks"})
	out, msg := call(t, col, "retencion_dejar", dejar)
	if msg != "" || out["enlace"] != "https://example.com/pull/new/retencion/pandas" || out["ejecucion"] != float64(2601) {
		t.Fatalf("retencion_dejar = %v %q", out, msg)
	}
	if _, msg := call(t, col, "retencion_dejar", dejar); !strings.Contains(msg, "ya está retenida") {
		t.Fatalf("a second one: %q", msg)
	}
	fecha := map[string]any{"app": "stocks", "dependencia": "numpy", "permitidas": "<3", "decision": "esperar", "razon": "x", "revisar": "fecha", "revisar_fecha": "marzo"}
	if _, msg := call(t, col, "retencion_dejar", fecha); !strings.Contains(msg, "revisar_fecha") {
		t.Fatalf("a bad date: %q", msg)
	}

	out, msg = call(t, col, "app_estado", map[string]any{"app": "stocks"})
	ret, _ := out["retenciones"].([]any)
	if msg != "" || len(ret) != 1 || ret[0].(map[string]any)["razon"] != "pandas 3 quita DataFrame.append, que usa la app" {
		t.Fatalf("app_estado retenciones = %v %q", out["retenciones"], msg)
	}

	if _, msg := call(t, col, "retencion_levantar", map[string]any{"app": "stocks", "id": 1}); !strings.Contains(msg, "por qué") {
		t.Fatalf("lifting without a reason: %q", msg)
	}
	out, msg = call(t, col, "retencion_levantar", map[string]any{"app": "stocks", "id": 1, "razon": "pandas 3.0.1 regresa append"})
	if msg != "" || out["rama"] != "retencion/levantar-pandas" {
		t.Fatalf("retencion_levantar = %v %q", out, msg)
	}
	if _, msg := call(t, col, "retencion_levantar", map[string]any{"app": "stocks", "id": 1, "razon": "otra vez"}); !strings.Contains(msg, "no tiene una retención viva") {
		t.Fatalf("lifting twice: %q", msg)
	}
	out, _ = call(t, col, "app_estado", map[string]any{"app": "stocks"})
	if ret, _ := out["retenciones"].([]any); len(ret) != 0 {
		t.Fatalf("lifted still shows: %v", ret)
	}
}
