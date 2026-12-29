package platform

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

const datosYAML = `
services:
  - name: api
    port: 8000
    domain: sembrada.example.com
tasks:
  - name: migrar
    stage: pre-deploy
    service: api
    command: migrar
  - name: datos
    stage: preview
    service: api
    command: sembrar
builds:
  - name: e2e
    path: e2e
tests:
  build: e2e
previews:
  data: seed
  seed: datos
`

// A copy's database is made ready before its tests: its migrations, then
// its sample data, again on each push and each time the copy is made. When
// they fail the comment and the card say so, and the tests run anyway.
func TestDatosDeUnaCopia(t *testing.T) {
	p, fake, _, _, _ := setupParado(t)
	ctx := context.Background()
	sp, err := spec.Parse([]byte(datosYAML))
	if err != nil {
		t.Fatal(err)
	}
	app := &store.App{Name: "sembrada", Repo: "o/sembrada", DefaultBranch: "main", Spec: *sp}
	if err := p.Store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	images := map[string]string{"api": "registry.example.lan:5000/sembrada-api@sha256:1", "build:e2e": "registry.example.lan:5000/sembrada-e2e@sha256:1"}
	var pr forja.Change
	pr.Number, pr.State = 5, "open"
	pr.Head.Ref, pr.Base.Ref = "con-datos", "main"
	fake.mu.Lock()
	fake.recent = []forja.Change{pr}
	fake.mu.Unlock()

	var mu sync.Mutex
	var steps []string
	falla := false
	p.Verify.Rollout = func(context.Context, string, int64) (RolloutState, string, error) { return RolloutHealthy, "", nil }
	p.Verify.RunTask = func(_ context.Context, a *store.App, _ *store.Release, task spec.Task) store.ReleaseTask {
		mu.Lock()
		defer mu.Unlock()
		if a.Name != "sembrada-pr-5" {
			t.Errorf("%s ran in %s", task.Name, a.Name)
		}
		steps = append(steps, task.Name)
		if falla && task.Name == "datos" {
			return store.ReleaseTask{Status: store.TaskFailed, Message: "no hay tabla"}
		}
		return store.ReleaseTask{Status: store.TaskSucceeded, Log: "@@prueba\texpected\tabre\n"}
	}
	push := func(sha, want string) CopiaLive {
		t.Helper()
		run := &store.Run{AppID: app.ID, SHA: strings.Repeat(sha, 40), Branch: "con-datos", Event: "push"}
		if err := p.Store.CreateRun(ctx, run, nil); err != nil {
			t.Fatal(err)
		}
		if err := p.Store.FinishRun(ctx, run.ID, store.RunSucceeded, ""); err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		steps = nil
		mu.Unlock()
		p.deployPreview(ctx, app, run, *sp, images, false, false)
		for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(50 * time.Millisecond) {
			fake.mu.Lock()
			said := fake.said[1]
			fake.mu.Unlock()
			v, err := p.CopiasOf(ctx, app)
			if err != nil {
				t.Fatal(err)
			}
			if len(v.Live) == 1 && v.Live[0].Run == run.ID && v.Live[0].Tests != nil && strings.Contains(said, "1 of 1 passed") && strings.Contains(said, want) {
				mu.Lock()
				got := slices.Clone(steps)
				mu.Unlock()
				if want := []string{"migrar", "datos", spec.TestsTaskName}; !slices.Equal(got, want) {
					t.Errorf("order %q, want %q", got, want)
				}
				if want == "" && strings.Contains(said, "Sample data") {
					t.Errorf("the comment says %q", said)
				}
				return v.Live[0]
			}
			if time.Now().After(deadline) {
				t.Fatalf("the comment says %q and the copies are %+v", said, v.Live)
			}
		}
	}
	if c := push("a", ""); c.DataNote != "" {
		t.Errorf("loaded, and the card says %q", c.DataNote)
	}
	falla = true
	if c := push("b", "**Sample data:** not loaded"); !strings.Contains(c.DataNote, "datos failed: no hay tabla") {
		t.Errorf("the card says %q", c.DataNote)
	}
	falla = false
	if c := push("c", ""); c.DataNote != "" {
		t.Errorf("the next push loaded it, and the card says %q", c.DataNote)
	}

	// Two that come to one copy at once load its data once; a copy made
	// again, with the same run, loads it again.
	copySpec := spec.PreviewOf(*sp, 5)
	rel := &store.Release{Number: 99, Images: images, Spec: copySpec}
	c := copia{App: app.Name, Number: 5}
	mu.Lock()
	steps = nil
	mu.Unlock()
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() { p.prepararCopia(ctx, app, c, copySpec, sp.Previews, rel) })
	}
	wg.Wait()
	if len(steps) != 2 {
		t.Errorf("at once: %q", steps)
	}
	p.datos.olvidar(c.name())
	p.prepararCopia(ctx, app, c, copySpec, sp.Previews, rel)
	if len(steps) != 4 {
		t.Errorf("made again: %q", steps)
	}

	// Never in a release.
	for _, stage := range []string{spec.StagePreDeploy, spec.StagePostDeploy} {
		for _, task := range stageTasks(&store.Release{Spec: *sp}, stage) {
			if task.Name == "datos" {
				t.Errorf("the sample data runs in a release, %s", stage)
			}
		}
	}
}
