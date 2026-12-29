package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/api/v1alpha1"
	"github.com/rendimiento-ai/rendimiento/internal/render"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Whoever may merge asks to explore a copy, with its time and its most
// money, stops it and makes an encargo of what it found; a guest only reads.
func TestExplorarUnaCopia(t *testing.T) {
	e := newEnv(t, false)
	ctx := context.Background()
	e.s.Platform.Forja = &fakeCopiasForja{said: map[int64]string{}}
	e.s.Platform.Direccion = func(context.Context, string, string, int64, int) (string, error) { return "", nil }
	sp, err := spec.Parse([]byte("services:\n  - name: web\n    port: 3000\n    domain: explorada.example.com\nbuilds:\n  - name: e2e\n    path: e2e\ntests: {build: e2e}\npreviews: {}\n"))
	if err != nil {
		t.Fatal(err)
	}
	app := &store.App{Name: "explorada", Repo: "o/explorada", DefaultBranch: "main", Spec: *sp}
	if err := e.store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	for login, role := range map[string]string{"invitada-ex": store.MemberGuest, "colabora-ex": store.MemberCollaborator} {
		if err := e.store.SetMember(ctx, store.DefaultOrg, login, role, "p0dxD"); err != nil {
			t.Fatal(err)
		}
	}
	guest, collab := e.session(t, "invitada-ex"), e.session(t, "colabora-ex")
	run := &store.Run{AppID: app.ID, SHA: strings.Repeat("a", 40), Branch: "carrito", Event: "push"}
	if err := e.store.CreateRun(ctx, run, nil); err != nil {
		t.Fatal(err)
	}
	const base = "/api/apps/explorada/copias/7"
	leer := func() (v ExploracionView) {
		t.Helper()
		r, body := e.do(t, "GET", base+"/exploracion", "", guest, nil)
		if r.StatusCode != 200 || json.Unmarshal([]byte(body), &v) != nil {
			t.Fatalf("%d %s", r.StatusCode, body)
		}
		return v
	}
	const pide = `{"objetivo":"Comprar con cantidades raras","minutos":20,"topeMicros":1000000}`
	if v := leer(); v.Reason != "this pull request has no live copy" {
		t.Errorf("with no copy: %+v", v)
	}
	if r, _ := e.do(t, "POST", base+"/exploracion", pide, collab, nil); r.StatusCode != 409 {
		t.Errorf("asked with no copy: %d", r.StatusCode)
	}
	cp := &v1alpha1.App{}
	cp.Name = "explorada-pr-7"
	cp.Labels = map[string]string{"rendimiento.ai/preview-of": "explorada", render.LabelPreview: "7"}
	cp.Spec = v1alpha1.AppSpec{Repo: app.Repo, Preview: 7, Release: run.ID}
	if err := e.kube.Create(ctx, cp); err != nil {
		t.Fatal(err)
	}
	if v := leer(); v.Reason != "" || v.URL != "https://explorada-pr-7.example.com" || v.Exploracion != nil {
		t.Errorf("with its copy: %+v", v)
	}
	for body, want := range map[string]int{
		`{"objetivo":"","minutos":20,"topeMicros":1000000}`:               400,
		`{"objetivo":"Comprar algo","minutos":600,"topeMicros":1000000}`:  400,
		`{"objetivo":"Comprar algo","minutos":10,"topeMicros":900000000}`: 400,
		`{"objetivo":"Comprar algo","minutos":10,"topeMicros":-1}`:        400,
	} {
		if r, _ := e.do(t, "POST", base+"/exploracion", body, collab, nil); r.StatusCode != want {
			t.Errorf("%s: %d", body, r.StatusCode)
		}
	}
	if r, _ := e.do(t, "POST", base+"/exploracion", pide, guest, nil); r.StatusCode != 403 {
		t.Errorf("a guest asked: %d", r.StatusCode)
	}
	if r, body := e.do(t, "POST", base+"/exploracion", pide, collab, nil); r.StatusCode != 201 {
		t.Fatalf("%d %s", r.StatusCode, body)
	}
	if r, _ := e.do(t, "POST", base+"/exploracion", pide, collab, nil); r.StatusCode != 409 {
		t.Errorf("asked twice: %d", r.StatusCode)
	}
	x := leer().Exploracion
	if x == nil || x.Estado != store.ExploraCola || x.PedidaPor != "colabora-ex" || x.TopeMicros != 1_000_000 {
		t.Fatalf("%+v", x)
	}

	// The explorer finds something, in the run the copy shows.
	if err := e.store.ExploracionEn(ctx, x.ID, run.ID, run.SHA); err != nil {
		t.Fatal(err)
	}
	if err := e.store.ExploracionHallo(ctx, x.ID, store.ExploracionHallazgo{Gravedad: "grave", Clase: "cuentas", Titulo: "El total sale negativo", Que: "Acepta menos dos.",
		Pasos: []string{"Ponga -2", "Mire el total"}, Veces: 2, Ruta: "/carrito", Aparato: "phone", JPG: []byte{0xff, 0xd8}}); err != nil {
		t.Fatal(err)
	}
	if r, _ := e.do(t, "POST", fmt.Sprintf("%s/exploracion/%d/detener", base, x.ID), "", collab, nil); r.StatusCode != 204 {
		t.Errorf("stopping it: %d", r.StatusCode)
	}
	x = leer().Exploracion
	if x.Estado != store.ExploraTerminada || x.Fin != store.FinPersona || len(x.Hallazgos) != 1 {
		t.Fatalf("%+v", x)
	}
	h := fmt.Sprintf("%s/hallazgos/%d", base, x.Hallazgos[0].ID)
	if r, body := e.do(t, "GET", h+"/foto", "", guest, nil); r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/jpeg" || len(body) != 2 {
		t.Errorf("its picture: %d", r.StatusCode)
	}
	if r, _ := e.do(t, "POST", h+"/encargo", "", guest, nil); r.StatusCode != 403 {
		t.Errorf("a guest made an encargo: %d", r.StatusCode)
	}
	if r, _ := e.do(t, "POST", h+"/no-es", `{"noEs":true}`, collab, nil); r.StatusCode != 204 {
		t.Errorf("no problem: %d", r.StatusCode)
	}
	var made struct{ Encargo int64 }
	for range 2 {
		r, body := e.do(t, "POST", h+"/encargo", "", collab, map[string]string{"Accept-Language": "es"})
		if r.StatusCode != 200 || json.Unmarshal([]byte(body), &made) != nil || made.Encargo == 0 {
			t.Fatalf("%d %s", r.StatusCode, body)
		}
	}
	enc, err := e.store.Encargo(ctx, made.Encargo)
	if err != nil || enc.Title != "El total sale negativo" || enc.App != "explorada" || enc.RunID == nil || *enc.RunID != run.ID ||
		!strings.Contains(enc.Body, "1. Ponga -2") || !strings.Contains(enc.Body, "en /carrito (teléfono)") {
		t.Errorf("%+v %v", enc, err)
	}
	if got := leer().Exploracion.Hallazgos[0]; got.NoEs || got.EncargoID == nil || *got.EncargoID != made.Encargo {
		t.Errorf("%+v", got)
	}

	// The published site is number 0, apart from the copies; nothing else of
	// the copies takes that number.
	const sitio = "/api/apps/explorada/copias/0"
	if r, body := e.do(t, "GET", sitio+"/exploracion", "", guest, nil); r.StatusCode != 200 || !strings.Contains(body, "not published") {
		t.Errorf("not published: %d %s", r.StatusCode, body)
	}
	if err := e.store.CreateRelease(ctx, &store.Release{AppID: app.ID, RunID: &run.ID, SHA: run.SHA, Spec: *sp, Images: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	var v ExploracionView
	if r, body := e.do(t, "GET", sitio+"/exploracion", "", guest, nil); r.StatusCode != 200 || json.Unmarshal([]byte(body), &v) != nil ||
		v.Reason != "" || v.URL != "https://explorada.example.com" || v.Version != 1 || v.Exploracion != nil {
		t.Errorf("the site: %d %s", r.StatusCode, body)
	}
	if r, _ := e.do(t, "POST", sitio+"/exploracion", pide, guest, nil); r.StatusCode != 403 {
		t.Errorf("a guest asked for the site: %d", r.StatusCode)
	}
	if r, body := e.do(t, "POST", sitio+"/exploracion", pide, collab, nil); r.StatusCode != 201 {
		t.Errorf("the site: %d %s", r.StatusCode, body)
	}
	if r, body := e.do(t, "POST", sitio+"/exploracion", pide, collab, nil); r.StatusCode != 409 || !strings.Contains(body, "the site is already") {
		t.Errorf("the site twice: %d %s", r.StatusCode, body)
	}
	if r, _ := e.do(t, "POST", sitio+"/borrar", "", collab, nil); r.StatusCode == 200 || r.StatusCode == 204 {
		t.Errorf("a copy numbered 0: %d", r.StatusCode)
	}
	if got := cuerpoDeHallazgo(store.ExploracionHallazgo{Ruta: "/x", Aparato: "phone", Veces: 2}, 0, true); !strings.Contains(got, "En el sitio publicado, en /x (teléfono)") {
		t.Errorf("an encargo of the site: %s", got)
	}
}
