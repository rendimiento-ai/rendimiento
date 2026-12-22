package platform

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/events"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/generate"
	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/pgprueba"
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// registroFalso answers whether an image has the cluster's architecture.
type registroFalso struct {
	mu    sync.Mutex
	falta map[string]bool
	falla map[string]bool
	vio   []string
}

func (r *registroFalso) tiene(_ context.Context, image, arch string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if arch != pipeline.Arquitectura() {
		return false, errors.New("asked for " + arch)
	}
	r.vio = append(r.vio, image)
	if r.falla[image] {
		return false, errors.New("429 Too Many Requests")
	}
	return !r.falta[image], nil
}

func (r *registroFalso) poner(f func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f()
}

// setupBases is a platform without a cluster, whose one app builds two
// images; the runs are executed by hand, one at a time.
func setupBases(t *testing.T) (*Platform, *fakeGitHub, *fakeExec, *registroFalso, *store.App) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, pgprueba.Base(t, migrarStore))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	yaml := `builds:
  - name: whois
    path: whois
  - name: ui
    path: ui
tasks:
  - name: lint
    image: node:20
    command: npm run lint
    when: always
`
	gh := &fakeGitHub{checks: map[int64]forja.Check{}, files: map[string]fstest.MapFS{"main": {
		"rendimiento.yaml": {Data: []byte(yaml)},
		"whois/Dockerfile": {Data: []byte("# maven\nFROM maven:3.10.2 AS build\nFROM eclipse-temurin:25-jre\nCOPY --from=build /a /a\n")},
		"ui/Dockerfile":    {Data: []byte("FROM node:26\n")},
	}}}
	p := &Platform{
		Store: st, Forja: gh, Generator: generate.Templates{}, Hub: events.NewHub(), Destino: destinoLocal{},
		Config: Config{Registry: "registry.example.lan:5000", BaseURL: "http://localhost:8080"},
		Log:    slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	exec := &fakeExec{p: p}
	p.Runner = pipeline.NewRunner(exec, p, 4)
	reg := &registroFalso{falta: map[string]bool{}, falla: map[string]bool{}}
	p.ImagenBase = reg.tiene
	app := &store.App{Name: "bases", Repo: "p0dxD/bases", DefaultBranch: "main", InstallationID: 7}
	if err := st.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	return p, gh, exec, reg, app
}

// correrBase queues a run of branch at sha and executes it.
func correrBase(t *testing.T, p *Platform, app *store.App, branch, sha string) *store.Run {
	t.Helper()
	run, err := p.QueueRun(context.Background(), app, branch, sha, "branch")
	if err != nil {
		t.Fatal(err)
	}
	return ejecutarBase(t, p, run.ID)
}

func ejecutarBase(t *testing.T, p *Platform, id int64) *store.Run {
	t.Helper()
	ctx := context.Background()
	run, err := p.Store.GetRun(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	p.execute(ctx, run)
	if run, err = p.Store.GetRun(ctx, id); err != nil {
		t.Fatal(err)
	}
	return run
}

func pasoDe(r *store.Run, id string) store.Step {
	for _, s := range r.Steps {
		if s.ID == id {
			return s
		}
	}
	return store.Step{}
}

func esperasDe(t *testing.T, p *Platform) []store.EsperaImagen {
	t.Helper()
	e, err := p.Store.EsperasDeImagen(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// The fake forja's branches all stand at this commit.
var shaDeRama = strings.Repeat("9", 40)

// A build whose base image lacks the architecture is not started: the run
// says which image, waits, and runs again by itself once it is there.
func TestImagenBaseEspera(t *testing.T) {
	p, _, exec, reg, app := setupBases(t)
	ctx := context.Background()
	reg.poner(func() { reg.falta["maven:3.10.2"] = true })

	run := correrBase(t, p, app, "renovate/maven-3.x", shaDeRama)
	if run.Status != store.RunFailed || !strings.Contains(run.Message, "maven:3.10.2") || !strings.Contains(run.Message, "looked at again by itself") {
		t.Fatalf("run: %s %q", run.Status, run.Message)
	}
	if len(exec.ran) != 0 {
		t.Fatalf("steps ran: %v", exec.ran)
	}
	w := pasoDe(run, "whois:build")
	if w.Status != string(pipeline.StatusWaiting) || !strings.Contains(w.Message, "whois/Dockerfile, line 2") {
		t.Fatalf("the step: %+v", w)
	}
	if u := pasoDe(run, "ui:build"); u.Status != string(pipeline.StatusSkipped) || !strings.Contains(u.Message, "whois:build waits") {
		t.Fatalf("the other build: %+v", u)
	}
	for _, m := range []string{run.Message, w.Message, pasoDe(run, "ui:build").Message} {
		if es := i18n.Translate(i18n.Spanish, m); es == m {
			t.Errorf("not in Spanish: %q", m)
		}
	}

	// Still missing: nothing runs, and it keeps waiting.
	p.revisarBases(ctx, time.Now())
	if r, _ := p.Store.GetRun(ctx, run.ID); r.Status != store.RunFailed || len(esperasDe(t, p)) != 1 {
		t.Fatalf("looked at while missing: %s, %d waiting", r.Status, len(esperasDe(t, p)))
	}
	// Nor when the registry does not answer.
	reg.poner(func() { reg.falta["maven:3.10.2"], reg.falla["maven:3.10.2"] = false, true })
	p.revisarBases(ctx, time.Now())
	if len(esperasDe(t, p)) != 1 {
		t.Fatal("a registry that does not answer ended the wait")
	}

	// It is there: the same run goes again, once, and passes.
	reg.poner(func() { reg.falla["maven:3.10.2"] = false })
	p.revisarBases(ctx, time.Now())
	r, _ := p.Store.GetRun(ctx, run.ID)
	if r.Status != store.RunQueued || r.Retries != 1 || len(esperasDe(t, p)) != 0 {
		t.Fatalf("it is there: %s, %d retries, %d waiting", r.Status, r.Retries, len(esperasDe(t, p)))
	}
	r = ejecutarBase(t, p, run.ID)
	if r.Status != store.RunSucceeded || len(exec.ran) != 3 {
		t.Fatalf("the second time: %s %q, ran %v", r.Status, r.Message, exec.ran)
	}
	// Waiting is not a stumble: the step did not fail and then pass.
	if n, err := p.Store.Stumbles(ctx, app.ID); err != nil || len(n) != 0 {
		t.Fatalf("stumbles: %v %v", n, err)
	}
}

// What cannot be told starts as before, and so does an app whose images
// are all there; and only the builds that run are looked at.
func TestImagenBaseSinSaber(t *testing.T) {
	p, _, exec, reg, app := setupBases(t)
	reg.poner(func() { reg.falla["maven:3.10.2"] = true })
	if r := correrBase(t, p, app, "una", shaDeRama); r.Status != store.RunSucceeded || len(exec.ran) != 3 {
		t.Fatalf("%s %q, ran %v", r.Status, r.Message, exec.ran)
	}
	if want := []string{"maven:3.10.2", "eclipse-temurin:25-jre", "node:26"}; !reflect.DeepEqual(reg.vio, want) {
		t.Fatalf("asked about %v, want %v", reg.vio, want)
	}
	if len(esperasDe(t, p)) != 0 {
		t.Fatal("a run that passed waits")
	}
}

// A run its branch left behind stops waiting, and so does one that waited
// a week: neither runs again.
func TestImagenBaseDejaDeEsperar(t *testing.T) {
	p, _, _, reg, app := setupBases(t)
	ctx := context.Background()
	reg.poner(func() { reg.falta["maven:3.10.2"] = true })

	vieja := correrBase(t, p, app, "a", strings.Repeat("1", 40)) // the branch stands at another commit
	seguida := correrBase(t, p, app, "b", shaDeRama)
	ultima := correrBase(t, p, app, "b", shaDeRama)
	if n := len(esperasDe(t, p)); n != 3 {
		t.Fatalf("%d waiting", n)
	}
	p.revisarBases(ctx, time.Now())
	if e := esperasDe(t, p); len(e) != 1 || e[0].RunID != ultima.ID {
		t.Fatalf("left waiting: %+v (runs %d, %d, %d)", e, vieja.ID, seguida.ID, ultima.ID)
	}
	p.revisarBases(ctx, time.Now().Add(basesPlazo+time.Minute))
	if len(esperasDe(t, p)) != 0 {
		t.Fatal("it waits for ever")
	}
	reg.poner(func() { reg.falta["maven:3.10.2"] = false })
	p.revisarBases(ctx, time.Now())
	for _, id := range []int64{vieja.ID, seguida.ID, ultima.ID} {
		if r, _ := p.Store.GetRun(ctx, id); r.Status != store.RunFailed {
			t.Errorf("run %d ran again: %s", id, r.Status)
		}
	}
}
