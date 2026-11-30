package ruta

import (
	"context"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// fakeLecciones keeps lessons in memory, as the store does: a person's holds
// at once, anyone else's waits.
type fakeLecciones struct {
	mu   sync.Mutex
	list []store.Leccion
}

func (f *fakeLecciones) Lecciones(_ context.Context, orgID int64, fl store.LeccionFiltro) ([]store.Leccion, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []store.Leccion{}
	for _, l := range f.list {
		if l.OrgID == orgID && (fl.Parte == "" || l.Parte == fl.Parte) && (fl.Estado == "" || l.Estado == fl.Estado) && (fl.App == "" || l.App == "" || l.App == fl.App) {
			out = append(out, l)
		}
	}
	return out, nil
}

func (f *fakeLecciones) NuevaLeccion(_ context.Context, l store.Leccion) (store.Leccion, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	l.ID, l.Creada, l.Estado = int64(len(f.list)+1), time.Now(), store.LeccionPorConfirmar
	if l.AutorTipo == store.QuienPersona {
		l.Estado = store.LeccionConfirmada
	}
	f.list = append(f.list, l)
	return l, nil
}

// An agent starts with the confirmed lessons, reads a part's (the confirmed
// apart from the proposed, never the paused), and proposes one inside a
// cargo: it waits for a person, signed by its key. A secret or a part that
// is not are refused; a reader key does not propose.
func TestLeccionTools(t *testing.T) {
	m, _, tokens := setup(t)
	fl := &fakeLecciones{}
	ctx := context.Background()
	for _, l := range []store.Leccion{
		{Parte: store.ParteDesplegar, Cuando: "java en arm64", Hace: "sonda de 5 minutos", Autor: "p0dxD", AutorTipo: store.QuienPersona},
		{Parte: store.ParteConstruir, App: "tienda", Cuando: "la imagen base sin arm64", Hace: "esperarla", Autor: "construir", AutorTipo: store.QuienPlataforma},
		{Parte: store.ParteConstruir, App: "blog", Cuando: "x", Hace: "y", Autor: "p0dxD", AutorTipo: store.QuienPersona},
		{Parte: store.ParteConstruir, Cuando: "de otra organización", Hace: "y", Autor: "ana", AutorTipo: store.QuienPersona, OrgID: 2},
	} {
		if _, err := fl.NuevaLeccion(ctx, l); err != nil {
			t.Fatal(err)
		}
	}
	fl.list[2].Estado = store.LeccionPausada

	srv := httptest.NewServer((&Server{Store: m, Lecciones: fl}).Handler())
	defer srv.Close()
	cs, err := connect(t, srv.URL, tokens["escritor"])
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()

	out, msg := call(t, cs, "ruta_inicio", map[string]any{})
	if ls, _ := out["lecciones"].([]any); msg != "" || len(ls) != 1 || ls[0].(map[string]any)["hace"] != "sonda de 5 minutos" {
		t.Fatalf("inicio = %v %q", out["lecciones"], msg)
	}
	out, msg = call(t, cs, "lecciones_leer", map[string]any{"parte": "construir", "app": "tienda"})
	aplican, _ := out["aplican"].([]any)
	porConfirmar, _ := out["por_confirmar"].([]any)
	if msg != "" || len(aplican) != 0 || len(porConfirmar) != 1 || porConfirmar[0].(map[string]any)["app"] != "tienda" {
		t.Fatalf("construir in tienda = %v %q", out, msg)
	}

	proponer := map[string]any{"parte": "pruebas", "cuando": "Playwright en un nodo con la tarjeta SD", "hace": "mandarlo a otro nodo", "de": "2043"}
	if _, msg := call(t, cs, "leccion_proponer", proponer); !strings.Contains(msg, "cargo") {
		t.Fatalf("proposing without a cargo: %q", msg)
	}
	call(t, cs, "cargo_tomar", map[string]any{"proposito": "Aprender de la ejecución 2043"})
	out, msg = call(t, cs, "leccion_proponer", proponer)
	if msg != "" || out["estado"] != store.LeccionPorConfirmar || out["autor"] != "escritor" || out["accion"] != "recomendar" {
		t.Fatalf("proposed = %v %q", out, msg)
	}
	if l := fl.list[len(fl.list)-1]; l.AutorTipo != store.QuienAgente || l.Origen != "agente" || l.OrigenRef != "2043" {
		t.Fatalf("kept = %+v", l)
	}
	if _, msg := call(t, cs, "leccion_proponer", map[string]any{"parte": "pruebas", "cuando": "x", "hace": "usar ghp_abcdefghijklmnopqrstuvwxyz0123456789"}); !strings.Contains(msg, "secreto") {
		t.Fatalf("a secret: %q", msg)
	}
	if _, msg := call(t, cs, "leccion_proponer", map[string]any{"parte": "cocina", "cuando": "x", "hace": "y"}); !strings.Contains(msg, "part") {
		t.Fatalf("a part that is not: %q", msg)
	}

	lector, err := connect(t, srv.URL, tokens["lector"])
	if err != nil {
		t.Fatal(err)
	}
	defer lector.Close()
	tools, err := lector.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	var nombres []string
	for _, tool := range tools.Tools {
		nombres = append(nombres, tool.Name)
	}
	if !slices.Contains(nombres, "lecciones_leer") || slices.Contains(nombres, "leccion_proponer") {
		t.Fatalf("a reader key's tools: %v", nombres)
	}
}
