package api

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Lo aprendido: a guest reads the lessons; a collaborator teaches one (it
// holds at once), edits it, and confirms, pauses or discards one a part
// proposed. What a lesson says is checked, secrets included; another
// organization's lessons are not seen.
func TestLeccionesAPI(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	for login, role := range map[string]string{"colabora-leccion": store.MemberCollaborator, "mira-leccion": store.MemberGuest} {
		if err := e.store.SetMember(ctx, store.DefaultOrg, login, role, "p0dxD"); err != nil {
			t.Fatal(err)
		}
	}
	colabora, mira := e.session(t, "colabora-leccion"), e.session(t, "mira-leccion")
	leccion := func(body string) store.Leccion {
		t.Helper()
		var l store.Leccion
		if err := json.Unmarshal([]byte(body), &l); err != nil {
			t.Fatalf("%v: %s", err, body)
		}
		return l
	}

	ensenar := `{"parte":"desplegar","cuando":"una app con language: java en nodos arm64","hace":"darle 5 minutos a su sonda de arranque","accion":"recomendar"}`
	if r, _ := e.do(t, "POST", "/api/lecciones", ensenar, mira, nil); r.StatusCode != 403 {
		t.Fatalf("a guest taught: %d", r.StatusCode)
	}
	r, body := e.do(t, "POST", "/api/lecciones", ensenar, colabora, nil)
	l := leccion(body)
	if r.StatusCode != 201 || !l.Aplica() || l.Autor != "colabora-leccion" || l.ConfirmadaPor != "colabora-leccion" || l.Origen != "persona" {
		t.Fatalf("taught: %d %s", r.StatusCode, body)
	}
	for _, mal := range []string{
		`{"parte":"cocina","cuando":"x","hace":"y"}`,
		`{"parte":"pruebas","cuando":"","hace":"y"}`,
		`{"parte":"pruebas","cuando":"x","hace":"y","accion":"gritar"}`,
		`{"parte":"pruebas","cuando":"x","hace":"y","app":"no-existe"}`,
		`{"parte":"pruebas","cuando":"x","hace":"usar ghp_0123456789abcdefghijklmnopqrstuvwxyz"}`,
	} {
		if r, body := e.do(t, "POST", "/api/lecciones", mal, colabora, nil); r.StatusCode != 400 {
			t.Errorf("%s: %d %s", mal, r.StatusCode, body)
		}
	}

	// A part proposed one: it waits; a collaborator says yes, then pauses it.
	propuesta, err := e.store.NuevaLeccion(ctx, store.Leccion{OrgID: store.DefaultOrg, Parte: store.ParteConstruir, Cuando: "la imagen base no tiene arm64",
		Hace: "esperarla", Accion: "esperar", Origen: "ejecucion", OrigenRef: "1976", Autor: "construir", AutorTipo: store.QuienPlataforma})
	if err != nil {
		t.Fatal(err)
	}
	url := fmt.Sprintf("/api/lecciones/%d", propuesta.ID)
	if r, body = e.do(t, "POST", url+"/estado", `{"estado":"confirmada"}`, colabora, nil); r.StatusCode != 200 || !leccion(body).Aplica() || leccion(body).ConfirmadaPor != "colabora-leccion" {
		t.Fatalf("yes, learn this: %d %s", r.StatusCode, body)
	}
	if r, body = e.do(t, "POST", url+"/estado", `{"estado":"pausada"}`, colabora, nil); r.StatusCode != 200 || leccion(body).Aplica() {
		t.Fatalf("paused: %d %s", r.StatusCode, body)
	}
	if r, _ = e.do(t, "POST", url+"/estado", `{"estado":"por-confirmar"}`, colabora, nil); r.StatusCode != 400 {
		t.Fatalf("back to proposed: %d", r.StatusCode)
	}
	if r, body = e.do(t, "PUT", url, `{"hace":"esperarla y revisar cada hora"}`, colabora, nil); r.StatusCode != 200 || leccion(body).Hace != "esperarla y revisar cada hora" || leccion(body).Cuando != propuesta.Cuando {
		t.Fatalf("edited: %d %s", r.StatusCode, body)
	}
	if r, _ = e.do(t, "PUT", url, `{"hace":""}`, colabora, nil); r.StatusCode != 400 {
		t.Fatalf("emptied: %d", r.StatusCode)
	}
	if err := e.store.UsarLeccion(ctx, propuesta.ID, "run 2041", "construir"); err != nil {
		t.Fatal(err)
	}

	// The list and one lesson, as a guest reads them; another organization's are not there.
	otra, err := e.store.CreateOrg(ctx, "otra-leccion", "Otra", "vecina-leccion")
	if err != nil {
		t.Fatal(err)
	}
	ajena, err := e.store.NuevaLeccion(ctx, store.Leccion{OrgID: otra.ID, Parte: store.PartePruebas, Cuando: "x", Hace: "y", Autor: "vecina-leccion"})
	if err != nil {
		t.Fatal(err)
	}
	r, body = e.do(t, "GET", "/api/lecciones", "", mira, nil)
	var v LeccionesVista
	if err := json.Unmarshal([]byte(body), &v); err != nil || r.StatusCode != 200 || len(v.Lecciones) != 2 || v.UsosMes != 1 || len(v.Partes) != 6 {
		t.Fatalf("the list: %d %s", r.StatusCode, body)
	}
	r, body = e.do(t, "GET", url, "", mira, nil)
	var d LeccionDetalle
	if err := json.Unmarshal([]byte(body), &d); err != nil || r.StatusCode != 200 || d.Usos != 1 || len(d.UltimosUsos) != 1 || d.UltimosUsos[0].Donde != "run 2041" {
		t.Fatalf("one lesson: %d %s", r.StatusCode, body)
	}
	if r, _ = e.do(t, "GET", fmt.Sprintf("/api/lecciones/%d", ajena.ID), "", mira, nil); r.StatusCode != 404 {
		t.Fatalf("another organization's lesson: %d", r.StatusCode)
	}
	if r, _ = e.do(t, "POST", fmt.Sprintf("/api/lecciones/%d/estado", ajena.ID), `{"estado":"descartada"}`, colabora, nil); r.StatusCode != 404 {
		t.Fatalf("another organization's lesson discarded: %d", r.StatusCode)
	}
	if r, body = e.do(t, "GET", "/api/lecciones?parte=construir", "", mira, nil); json.Unmarshal([]byte(body), &v) != nil || len(v.Lecciones) != 1 {
		t.Fatalf("by part: %s", body)
	}
}
