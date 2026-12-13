package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/revision"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// The security review of a run reads from its page and the app's; a
// collaborator lets a branch's finding through with why, an administrator a
// deploy's (it is retried); the bell lists the stopped app until then, and a
// pass is lifted (encargo 167).
func TestSeguridadAPI(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	sp := spec.Spec{Services: []spec.Service{{Name: "web", Port: 8080}}}
	sp.Default()
	app := &store.App{Name: "revisada", Repo: "p0dxD/revisada", DefaultBranch: "main", Spec: sp}
	if err := e.store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := e.store.SetMember(ctx, store.DefaultOrg, "colabora", store.MemberCollaborator, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	admin, colabora := e.session(t, "p0dxD"), e.session(t, "colabora")
	stopped := func(branch string, deploy bool, huella string) *store.Run {
		t.Helper()
		r := &store.Run{AppID: app.ID, SHA: "aaaabbbbcccc", Branch: branch, Event: "push", Deploy: deploy}
		if err := e.store.CreateRun(ctx, r, nil); err != nil {
			t.Fatal(err)
		}
		rev := revision.Revision{Detenida: true, Revisado: []string{"secrets in the code"}, Hallazgos: []revision.Hallazgo{{Huella: huella, Clase: revision.Secreto, OWASP: revision.A07,
			Gravedad: revision.Critica, Title: "A secret in the code: GitHub token", Evidencia: revision.Evidencia{Archivo: "config.py", Linea: 1, Muestra: "ghp_… (40)"}, Detiene: true}}}
		if err := e.store.GuardarRevision(ctx, r.ID, app.ID, rev); err != nil {
			t.Fatal(err)
		}
		if err := e.store.FinishRun(ctx, r.ID, store.RunFailed, "not deployed: the security review stops it"); err != nil {
			t.Fatal(err)
		}
		return r
	}
	deploy := stopped("main", true, "h-deploy")

	var view SeguridadView
	res, body := e.do(t, "GET", fmt.Sprintf("/api/runs/%d/seguridad", deploy.ID), "", colabora, nil)
	if res.StatusCode != 200 || json.Unmarshal([]byte(body), &view) != nil || view.Revision == nil || !view.Revision.Detenida || view.Costos[revision.Secreto] <= 0 {
		t.Fatalf("the run's review: %d %s", res.StatusCode, body)
	}
	if strings.Contains(body, "aB3dE5") {
		t.Fatal("the secret shows")
	}
	// In Spanish: what it looked at, and the finding's title.
	_, body = e.do(t, "GET", fmt.Sprintf("/api/runs/%d/seguridad", deploy.ID), "", colabora, map[string]string{"Accept-Language": "es-MX"})
	if !strings.Contains(body, "secretos en el código") || !strings.Contains(body, "Un secreto en el código: GitHub token") {
		t.Fatalf("in Spanish: %s", body)
	}
	res, body = e.do(t, "GET", "/api/apps/revisada/seguridad", "", colabora, nil)
	if res.StatusCode != 200 || !strings.Contains(body, `"runId":`+fmt.Sprint(deploy.ID)) {
		t.Fatalf("the app's review: %d %s", res.StatusCode, body)
	}
	res, body = e.do(t, "GET", "/api/seguridad/detenidas", "", colabora, nil)
	if res.StatusCode != 200 || !strings.Contains(body, `"app":"revisada"`) {
		t.Fatalf("the bell: %d %s", res.StatusCode, body)
	}

	pass := func(c any, run *store.Run, why string) (int, string) {
		in, _ := json.Marshal(DejarPasarIn{RunID: run.ID, Razon: why})
		cookie := admin
		if c == "colabora" {
			cookie = colabora
		}
		res, body := e.do(t, "POST", "/api/apps/revisada/seguridad/pases", string(in), cookie, map[string]string{"Content-Type": "application/json"})
		return res.StatusCode, body
	}
	if code, body := pass("colabora", deploy, "token de pruebas"); code != 403 {
		t.Fatalf("a collaborator let a deploy through: %d %s", code, body)
	}
	if code, body := pass("admin", deploy, "  "); code != 400 {
		t.Fatalf("a pass without why: %d %s", code, body)
	}
	if code, body := pass("admin", deploy, "token de pruebas, ya revocado"); code != 200 || !strings.Contains(body, `"por":"p0dxD"`) || !strings.Contains(body, `"status":"queued"`) {
		t.Fatalf("the admin's pass: %d %s", code, body)
	}
	branch := stopped("arreglo", false, "h-rama")
	if code, body := pass("colabora", branch, "llave de ejemplo"); code != 200 {
		t.Fatalf("a collaborator's pass on a branch: %d %s", code, body)
	}

	pases, err := e.store.PasesDe(ctx, app.ID, false)
	if err != nil || len(pases) != 2 {
		t.Fatalf("passes %+v, %v", pases, err)
	}
	res, body = e.do(t, "POST", fmt.Sprintf("/api/apps/revisada/seguridad/pases/%d/levantar", pases[0].ID), "", colabora, nil)
	if res.StatusCode != 200 {
		t.Fatalf("lifting: %d %s", res.StatusCode, body)
	}
	res, _ = e.do(t, "POST", fmt.Sprintf("/api/apps/revisada/seguridad/pases/%d/levantar", pases[0].ID), "", colabora, nil)
	if res.StatusCode != 404 {
		t.Fatalf("lifting twice: %d", res.StatusCode)
	}
}
