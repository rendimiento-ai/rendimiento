package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// The Ruta page's «¿Ya quedaron?» (Ruta 267): an open to-do with a merged
// branch is to be confirmed, until a person says it is still open.
func TestRutaEstadoAPI(t *testing.T) {
	e := newEnv(t, false)
	srv := httptest.NewServer(e.s.Handler())
	t.Cleanup(srv.Close)
	e.srv = srv
	me := e.session(t, "p0dxD")
	ctx := context.Background()

	p, err := e.store.AddRuta(ctx, store.RutaEntry{Kind: store.KindPendiente, Title: "quedaron: con rama", Author: "p0dxD", App: "quedaron-app"})
	if err != nil {
		t.Fatal(err)
	}
	libre, _ := e.store.AddRuta(ctx, store.RutaEntry{Kind: store.KindPendiente, Title: "quedaron: sin nada", Author: "p0dxD"})
	nota, _ := e.store.AddRuta(ctx, store.RutaEntry{Kind: store.KindNota, Title: "quedaron: nota", Author: "p0dxD"})
	if err := e.store.LinkRutaBranch(ctx, p.ID, "quedaron-rama", "github"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.MarkRutaMerged(ctx, store.DefaultOrg, "quedaron-app", "quedaron-rama", "abc", time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}

	estado := func() map[string]EstadoPendiente {
		r, body := e.do(t, "GET", "/api/ruta/estado", "", me, nil)
		var out map[string]EstadoPendiente
		if r.StatusCode != 200 || json.Unmarshal([]byte(body), &out) != nil {
			t.Fatalf("estado: %d %s", r.StatusCode, body)
		}
		return out
	}
	st := estado()
	got, ok := st[strconv.FormatInt(p.ID, 10)]
	if !ok || len(got.PorConfirmar) != 1 || got.PorConfirmar[0].Branch != "quedaron-rama" {
		t.Fatalf("to confirm: %+v", st)
	}
	if _, ok := st[strconv.FormatInt(libre.ID, 10)]; ok {
		t.Fatalf("one with nothing known is left out: %+v", st)
	}

	if r, body := e.do(t, "POST", fmt.Sprintf("/api/ruta/%d/sigue-abierto", p.ID), "", me, nil); r.StatusCode != 204 {
		t.Fatalf("still open: %d %s", r.StatusCode, body)
	}
	if got := estado()[strconv.FormatInt(p.ID, 10)]; len(got.PorConfirmar) != 0 || len(got.Ramas) != 1 {
		t.Fatalf("after «Sigue abierto»: %+v", got)
	}
	if r, _ := e.do(t, "POST", fmt.Sprintf("/api/ruta/%d/sigue-abierto", nota.ID), "", me, nil); r.StatusCode != 409 {
		t.Fatalf("a note: %d", r.StatusCode)
	}
	if r, _ := e.do(t, "POST", "/api/ruta/999999/sigue-abierto", "", me, nil); r.StatusCode != 404 {
		t.Fatalf("no such entry: %d", r.StatusCode)
	}
}
