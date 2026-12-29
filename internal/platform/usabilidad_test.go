package platform

import (
	"context"
	"encoding/base64"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
	"github.com/rendimiento-ai/rendimiento/internal/usable"
)

const usableYAML = `
services:
  - name: web
    port: 3000
    domain: comoda.example.com
    secretEnv: {CLAVE: comoda/clave}
builds:
  - name: e2e
    path: e2e
tests:
  build: e2e
  secretEnv: {E2E_CLAVE: comoda-e2e/clave}
previews:
  usability: [/, /precios]
`

// A pull request's copy is looked at after its tests, then the published
// release's, once: the comment and the card tell only what the branch
// brought, with its picture, and the run does not change.
func TestUsabilidadDeUnaCopia(t *testing.T) {
	p, fake, _, kube, _ := setupParado(t)
	ctx := context.Background()
	sp, err := spec.Parse([]byte(usableYAML))
	if err != nil {
		t.Fatal(err)
	}
	app := &store.App{Name: "comoda", Repo: "o/comoda", DefaultBranch: "main", Spec: *sp}
	if err := p.Store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	images := map[string]string{"web": "registry.example.lan:5000/comoda-web@sha256:1", "build:e2e": "registry.example.lan:5000/comoda-e2e@sha256:1"}
	newRun := func(sha, branch string) *store.Run {
		t.Helper()
		r := &store.Run{AppID: app.ID, SHA: strings.Repeat(sha, 40), Branch: branch, Event: "push"}
		if err := p.Store.CreateRun(ctx, r, nil); err != nil {
			t.Fatal(err)
		}
		if err := p.Store.FinishRun(ctx, r.ID, store.RunSucceeded, ""); err != nil {
			t.Fatal(err)
		}
		return r
	}
	mainRun := newRun("a", "main")
	if err := p.Store.CreateRelease(ctx, &store.Release{AppID: app.ID, RunID: &mainRun.ID, SHA: mainRun.SHA, Spec: *sp, Images: images}); err != nil {
		t.Fatal(err)
	}
	var pr forja.Change
	pr.Number, pr.State = 4, "open"
	pr.Head.Ref, pr.Base.Ref = "boton", "main"
	fake.mu.Lock()
	fake.recent = []forja.Change{pr}
	fake.mu.Unlock()

	short := ShortCopyName("comoda", mainRun.ID)
	jpg := base64.StdEncoding.EncodeToString([]byte{0xff, 0xd8, 0xff, 1})
	const menu = `{"rule":"small","what":"Menú","detail":"30×30"}`
	var mu sync.Mutex
	var steps []string
	p.Verify.Rollout = func(context.Context, string, int64) (RolloutState, string, error) { return RolloutHealthy, "", nil }
	p.Verify.RunTask = func(_ context.Context, a *store.App, _ *store.Release, task spec.Task) store.ReleaseTask {
		mu.Lock()
		steps = append(steps, task.Name+" "+a.Name)
		mu.Unlock()
		if task.Name != UsabilityTask {
			return store.ReleaseTask{Status: store.TaskSucceeded, Log: "@@prueba\texpected\tabre\n"}
		}
		if u := task.Env["BASE_URL"]; u != "https://comoda-pr-4.example.com" && !strings.HasPrefix(u, "https://comoda-seco-") {
			t.Errorf("the browser of %s goes to %q", a.Name, u)
		}
		if len(task.SecretEnv) != 0 || task.Image != images["build:e2e"] || task.Env[usable.PathsEnv] != `["/","/precios"]` {
			t.Errorf("the task %+v", task)
		}
		found := menu
		if a.Name == "comoda-pr-4" {
			found += `,{"rule":"contrast","what":"Pagar @alguien","detail":"2.8/4.5"}`
		}
		return store.ReleaseTask{Status: store.TaskSucceeded, Log: `@@usable	{"path":"/","width":390,"height":900,"findings":[` + found + "]}\n@@captura\t" + jpg +
			"\n" + `@@usable	{"path":"/precios","width":390,"findings":[],"error":"HTTP 404"}` + "\n@@usable-fin\n"}
	}
	run := newRun("c", "boton")
	p.deployPreview(ctx, app, run, *sp, images, false, false)
	want := "new and hard to use, that main does not have: 1."
	for deadline := time.Now().Add(60 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		fake.mu.Lock()
		said := fake.said[1]
		fake.mu.Unlock()
		if strings.Contains(said, want) {
			for _, part := range []string{"**Tests:** 1 of 1 passed", "main already had 1", "contrast 2.8", "HTTP 404"} {
				if !strings.Contains(said, part) {
					t.Errorf("the comment lacks %q: %q", part, said)
				}
			}
			if strings.Contains(said, "@alguien") || strings.Contains(said, "Menú") {
				t.Errorf("the comment calls someone, or tells what main had: %q", said)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the comment says %q, not %q", said, want)
		}
	}
	mu.Lock()
	got := slices.Clone(steps)
	mu.Unlock()
	if want := []string{spec.TestsTaskName + " comoda-pr-4", "usabilidad comoda-pr-4", spec.TestsTaskName + " " + short, "usabilidad " + short}; !slices.Equal(got, want) {
		t.Errorf("order %q, want %q", got, want)
	}
	for deadline := time.Now().Add(10 * time.Second); !gone(ctx, kube, short); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the default branch's copy stayed")
		}
	}

	// The release was looked at: another push does not make its copy again.
	if p.medirPrincipal(ctx, app, nil, sp.Previews.UsabilityPaths(), 3) {
		t.Error("the same release was looked at twice")
	}
	v, err := p.CopiasOf(ctx, app)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(v.Live, func(c CopiaLive) bool { return c.Pull == 4 })
	if i < 0 || v.Live[i].Usability == nil || len(v.Live[i].Usability.Pages) != 2 {
		t.Fatalf("the card %+v", v.Live)
	}
	u := v.Live[i].Usability
	if pg := u.Pages[0]; !pg.Known || pg.Old != 1 || len(pg.Findings) != 1 || !pg.Picture {
		t.Errorf("the page %+v", pg)
	}
	if b, err := p.Store.Captura(ctx, app.ID, 4, u.Look, "/", 390); err != nil || len(b) != 4 {
		t.Errorf("its picture: %v %v", b, err)
	}
	if r, err := p.Store.GetRun(ctx, run.ID); err != nil || r.Status != store.RunSucceeded || r.DryFailed() {
		t.Errorf("the run changed: %+v %v", r, err)
	}
}

func TestUsabilitySection(t *testing.T) {
	if got := usabilitySection(nil, "main"); got != "" {
		t.Errorf("without a look: %q", got)
	}
	if got := usabilitySection(&CopiaUsability{Note: "no hubo imagen"}, "main"); !strings.Contains(got, "not looked at: no hubo imagen") {
		t.Errorf("one that failed: %q", got)
	}
	pg := CopiaUsablePage{PageDiff: usable.PageDiff{Page: usable.Page{Path: "/", Width: 390}, Known: true}}
	if got := usabilitySection(&CopiaUsability{Pages: []CopiaUsablePage{pg}}, "main"); !strings.Contains(got, "nothing new") || strings.Contains(got, "stop merging") {
		t.Errorf("a clean one: %q", got)
	}
	pg.Known = false
	for range 10 {
		pg.Findings = append(pg.Findings, usable.Finding{Rule: usable.Wide, What: "tabla", Detail: "318"})
	}
	if got := usabilitySection(&CopiaUsability{Pages: []CopiaUsablePage{pg}}, "main"); !strings.Contains(got, "not known yet") || !strings.Contains(got, "And 2 more") {
		t.Errorf("many: %q", got)
	}
}
