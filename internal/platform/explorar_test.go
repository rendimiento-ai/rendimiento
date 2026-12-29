package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/explora"
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

const exploraYAML = `
services:
  - name: web
    port: 3000
    domain: curiosa.example.com
builds:
  - name: e2e
    path: e2e
tests:
  build: e2e
  secretEnv: {E2E_CLAVE: curiosa-e2e/clave}
previews: {}
`

// A browser opens in a pull request's copy, as a task of it: at the copy's
// address, with a key of its own, and without a test secret the copy lacks,
// which would keep it from starting. Why it could not is said.
func TestNavegadorDeUnaCopia(t *testing.T) {
	p, _, _, _, _ := setupParado(t)
	ctx := context.Background()
	sp, err := spec.Parse([]byte(exploraYAML))
	if err != nil {
		t.Fatal(err)
	}
	app := &store.App{Name: "curiosa", Repo: "o/curiosa", DefaultBranch: "main", Spec: *sp}
	if err := p.Store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	run := &store.Run{AppID: app.ID, SHA: strings.Repeat("c", 40), Branch: "carrito", Event: "push"}
	if err := p.Store.CreateRun(ctx, run, []pipeline.Step{{ID: "e2e:build", Service: "build:e2e", Kind: pipeline.KindBuild}}); err != nil {
		t.Fatal(err)
	}
	if err := p.Store.FinishRun(ctx, run.ID, store.RunSucceeded, ""); err != nil {
		t.Fatal(err)
	}
	images := map[string]string{"web": "registry.example.lan:5000/curiosa-web@sha256:1", "build:e2e": "registry.example.lan:5000/curiosa-e2e@sha256:1"}
	if err := p.Store.CreateRelease(ctx, &store.Release{AppID: app.ID, RunID: &run.ID, SHA: run.SHA, Spec: *sp, Images: images}); err != nil {
		t.Fatal(err) // the branch did not change the tests' image: it is the release's
	}
	copias := &fakeCopias{copies: map[string]copia{}, images: map[string]map[string]string{}}
	p.Copias = copias
	p.Verify.Rollout = func(context.Context, string, int64) (RolloutState, string, error) { return RolloutHealthy, "", nil }

	var key string
	nav := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Explora") != key || key == "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_ = json.NewEncoder(w).Encode(explora.Page{Path: "/"})
	}))
	defer nav.Close()
	tareas := make(chan spec.Task, 2)
	p.Direccion = func(_ context.Context, name, task string, release int64, port int) (string, error) {
		if name != "curiosa-pr-4" || task != ExploreTask || release != run.ID || port != explora.Port {
			t.Errorf("looked for %s of %s, release %d, at %d", task, name, release, port)
		}
		if key == "" {
			select {
			case task := <-tareas:
				key = task.Env[explora.KeyEnv]
				if len(key) < 32 || len(task.SecretEnv) != 0 || task.Env[explora.SecretsEnv] != "" || task.Env["LOOK_SCRIPT"] != explora.Script || task.Timeout != 600 {
					t.Errorf("the task: %+v", task)
				}
			default:
			}
		}
		return nav.URL, nil
	}
	termina := make(chan string)
	p.Verify.RunTask = func(ctx context.Context, _ *store.App, _ *store.Release, task spec.Task) store.ReleaseTask {
		tareas <- task
		select {
		case <-ctx.Done():
			return store.ReleaseTask{Status: store.TaskFailed}
		case log := <-termina:
			return store.ReleaseTask{Status: store.TaskFailed, Log: log}
		}
	}

	if _, err := p.AbrirNavegador(ctx, app, 4, 10*time.Minute); err == nil || !strings.Contains(err.Error(), "no live copy") {
		t.Errorf("with no copy: %v", err)
	}
	if err := copias.Put(ctx, app, "principal", spec.PreviewOf(*sp, 4), images, run, 4, 0); err != nil {
		t.Fatal(err)
	}
	n, err := p.AbrirNavegador(ctx, app, 4, 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if n.Run != run.ID || n.SHA != run.SHA || len(n.Secrets) != 0 || !n.Vigente(ctx, app, 4) || n.Vigente(ctx, app, 5) {
		t.Errorf("%+v", n)
	}
	n.Cerrar()

	// The published site: a task of the app itself, at its address, that only
	// looks and gets no Secret, though the app's tests have one.
	key = ""
	p.Direccion = func(_ context.Context, name, task string, release int64, port int) (string, error) {
		if name != "curiosa" || task != ExploreTask || release != 1 || port != explora.Port {
			t.Errorf("looked for %s of %s, release %d, at %d", task, name, release, port)
		}
		if key == "" {
			select {
			case task := <-tareas:
				key = task.Env[explora.KeyEnv]
				if task.Env[explora.LookOnlyEnv] != "1" || task.Env["BASE_URL"] != "https://curiosa.example.com" || len(task.SecretEnv) != 0 ||
					task.Env[explora.SecretsEnv] != "" || task.Image != images["build:e2e"] {
					t.Errorf("the site's task: %+v", task)
				}
			default:
			}
		}
		return nav.URL, nil
	}
	if v, err := p.PorExplorar(ctx, app, SitioVivo); err != nil || v.Reason != "" || v.URL != "https://curiosa.example.com" || v.Version != 1 || v.Cuenta {
		t.Errorf("the site: %+v %v", v, err)
	}
	s, err := p.AbrirNavegador(ctx, app, SitioVivo, 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if s.Run != run.ID || len(s.Secrets) != 0 || !s.Vigente(ctx, app, SitioVivo) {
		t.Errorf("%+v", s)
	}
	if err := p.Store.CreateRelease(ctx, &store.Release{AppID: app.ID, RunID: &run.ID, SHA: run.SHA, Spec: *sp, Images: images}); err != nil {
		t.Fatal(err)
	}
	if s.Vigente(ctx, app, SitioVivo) {
		t.Error("a new release went live, and it goes on")
	}
	s.Cerrar()
	nueva := &store.App{Name: "curiosa-nueva", Repo: "o/curiosa-nueva", DefaultBranch: "main", Spec: *sp}
	if err := p.Store.CreateApp(ctx, nueva); err != nil {
		t.Fatal(err)
	}
	if v, err := p.PorExplorar(ctx, nueva, SitioVivo); err != nil || !strings.Contains(v.Reason, "not published") {
		t.Errorf("an app never published: %+v %v", v, err)
	}

	// The tests' image brings no browser: it says so at once.
	p.Direccion = func(context.Context, string, string, int64, int) (string, error) { return "", nil }
	go func() { <-tareas; termina <- "@@sin-navegador\n" }()
	if _, err := p.AbrirNavegador(ctx, app, 4, 10*time.Minute); err == nil || !strings.Contains(err.Error(), "no Playwright") {
		t.Errorf("with no browser: %v", err)
	}
	sin := *app
	sin.Spec.Tests = nil
	if why := p.PuedeExplorarse(&sin); !strings.Contains(why, "tests:") {
		t.Errorf("an app with no tests: %q", why)
	}
}
