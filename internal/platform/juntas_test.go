package platform

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Three branches that passed and one place: two go together and one
// conflicts with the first. The two are tested and get one copy, which
// sleeps, wakes and goes with its temporary branch; no branch, pull request
// or default branch is touched.
func TestVariasRamasJuntas(t *testing.T) {
	p, _, _, _, trabajar := setupParado(t)
	ctx := context.Background()
	g := &gitFalso{refs: map[string]string{}, commits: map[string]map[string]bool{}, parents: map[string][]string{}, chocan: [2]string{"a", "c"}}
	yaml := "services:\n  - name: web\n    port: 3000\npreviews:\n  max: 1\n"
	g.checks = map[int64]forja.Check{}
	g.files = map[string]fstest.MapFS{"main": {spec.FileName: {Data: []byte(yaml)}}}
	p.Forja = g
	copias := &copiasQueDuermen{fakeCopias: &fakeCopias{copies: map[string]copia{}, images: map[string]map[string]string{}}}
	p.Copias = copias
	sp, err := spec.Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	app := &store.App{Name: "juntitas", Repo: "o/juntitas", DefaultBranch: "main", Spec: *sp, OpensPulls: true}
	if err := p.Store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	base := g.commit(map[string]bool{"inicio": true})
	g.refs["main"] = base
	branches := []string{"una", "dos", "tres", "sin-pasar"}
	lista := func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.listed = nil
		for name, sha := range g.refs {
			b := forja.Branch{Name: name}
			b.Commit.SHA = sha
			g.listed = append(g.listed, b)
		}
		p.abiertas.mu.Lock()
		p.abiertas.byApp = nil
		p.abiertas.mu.Unlock()
	}
	for i, b := range branches {
		g.refs[b] = g.commit(map[string]bool{"inicio": true, string(rune('a' + i)): true}, base)
	}
	antes := map[string]string{}
	for b, sha := range g.refs {
		antes[b] = sha
	}
	trabajar()
	for _, b := range branches[:3] {
		passedRun(t, p, app, sp, g.refs[b], b)
	}
	lista()

	temporales := func() (out []string) {
		g.mu.Lock()
		defer g.mu.Unlock()
		for b := range g.refs {
			if forja.ReservedIntegrationBranch(b) {
				out = append(out, b)
			}
		}
		return out
	}
	v, err := p.JuntasOf(ctx, app)
	if err != nil || len(v.Can) != 3 || v.Now != nil {
		t.Fatalf("what may be joined: %+v %v", v, err)
	}

	var no *CopiaNo
	if _, err := p.JoinBranches(ctx, app, []string{"una", "sin-pasar"}, "ana"); !errors.As(err, &no) {
		t.Fatalf("a branch that did not pass was joined: %v", err)
	}
	if _, err := p.JoinBranches(ctx, app, []string{"una", "tres"}, "ana"); !errors.As(err, &no) || !strings.Contains(no.Why, "una") || len(temporales()) != 0 {
		t.Fatalf("two that conflict: %v, left %v", err, temporales())
	}

	got, err := p.JoinBranches(ctx, app, []string{"una", "dos", "tres"}, "ana")
	if err != nil {
		t.Fatal(err)
	}
	if b := got.Branches; b[0].Out != "" || b[1].Out != "" || b[2].Out != store.JuntasChocaOtra || b[2].With != "una" {
		t.Fatalf("which are in: %+v", b)
	}
	if ts := temporales(); len(ts) != 1 {
		t.Fatalf("temporary branches: %v", ts)
	}
	run := waitRun(t, p, got.Run)
	if run.Status != store.RunSucceeded || !g.commits[run.SHA]["a"] || !g.commits[run.SHA]["b"] || g.commits[run.SHA]["c"] {
		t.Fatalf("their run: %+v, with %v", run, g.commits[run.SHA])
	}
	cv, err := p.CopiasOf(ctx, app)
	if err != nil || len(cv.Live) != 1 || cv.Live[0].Pull != got.Pull || len(cv.Live[0].Together) != 2 || cv.Live[0].Run != got.Run {
		t.Fatalf("their copy: %+v %v", cv, err)
	}
	if h, err := p.Caminos(ctx, app); err != nil {
		t.Fatal(err)
	} else {
		for _, b := range h.Branches {
			if forja.ReservedIntegrationBranch(b.Name) {
				t.Fatal("the temporary branch is on the Roads tab as somebody's")
			}
		}
	}
	if len(g.said) != 0 {
		t.Fatalf("it commented on a pull request that does not exist: %v", g.said)
	}
	for _, o := range g.opened {
		if strings.Contains(o, "rendimiento-integracion/") {
			t.Fatalf("a pull request was opened of the temporary branch: %v", o)
		}
	}

	// It sleeps and wakes as any other, and the sweep leaves it.
	if err := p.SleepCopy(ctx, app, got.Pull, "ana"); err != nil {
		t.Fatal(err)
	}
	if tried, err := p.TryCopy(ctx, app, got.Pull, "ana"); err != nil || !tried.Woke {
		t.Fatalf("waking it: %+v %v", tried, err)
	}
	p.sweepPreviews(ctx, time.Now())
	if v, err = p.JuntasOf(ctx, app); err != nil || v.Now == nil || v.Now.Status != store.RunSucceeded || len(v.Now.Moved) != 0 {
		t.Fatalf("after the sweep: %+v %v", v, err)
	}

	// One of them got a new commit: it is said.
	vieja := g.refs["dos"]
	g.refs["dos"] = g.commit(map[string]bool{"inicio": true, "b": true, "b2": true}, vieja)
	lista()
	if v, err = p.JuntasOf(ctx, app); err != nil || len(v.Now.Moved) != 1 || v.Now.Moved[0] != "dos" {
		t.Fatalf("a branch that moved: %+v %v", v, err)
	}
	passedRun(t, p, app, sp, g.refs["dos"], "dos")
	antes["dos"] = g.refs["dos"]
	lista()

	// Joined again: the copy and the branch of the first ones go.
	otra, err := p.JoinBranches(ctx, app, []string{"dos", "tres"}, "ana")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := copias.Get(ctx, app.Name, got.Pull); ok || len(temporales()) != 1 {
		t.Fatalf("the first ones stay: %v %v", ok, temporales())
	}
	if _, err := p.RetryRun(ctx, got.Run); err == nil {
		t.Fatal("a run of branches no longer joined was retried")
	}
	waitRun(t, p, otra.Run)
	if _, ok := copias.Get(ctx, app.Name, otra.Pull); !ok {
		t.Fatal("the second ones have no copy")
	}

	// Deleting the copy ends it all, and nothing of anybody's changed.
	if err := p.DeleteCopy(ctx, app, otra.Pull, "ana"); err != nil {
		t.Fatal(err)
	}
	if _, ok := copias.Get(ctx, app.Name, otra.Pull); ok || len(temporales()) != 0 {
		t.Fatalf("something stays: %v %v", ok, temporales())
	}
	if v, err = p.JuntasOf(ctx, app); err != nil || v.Now != nil {
		t.Fatalf("still joined: %+v %v", v, err)
	}
	for b, sha := range antes {
		if g.refs[b] != sha {
			t.Errorf("%s moved", b)
		}
	}
	if len(g.merged) != 0 {
		t.Errorf("merged: %v", g.merged)
	}
}

// Those that did not pass stay a day, and those whose branches were all
// merged go by themselves.
func TestJuntasQueSobran(t *testing.T) {
	p, _, _, _, _ := setupParado(t)
	ctx := context.Background()
	g := &gitFalso{refs: map[string]string{}, commits: map[string]map[string]bool{}, parents: map[string][]string{}}
	p.Forja, p.Copias = g, &fakeCopias{copies: map[string]copia{}, images: map[string]map[string]string{}}
	app := &store.App{Name: "juntadas", Repo: "o/juntadas", DefaultBranch: "main"}
	if err := p.Store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	rama := "rendimiento-integracion/0-0123456789abcdef"
	g.refs[rama] = strings.Repeat("f", 40)
	run := &store.Run{AppID: app.ID, SHA: g.refs[rama], Branch: rama, Event: store.JuntasEvent}
	j := store.Juntas{AppID: app.ID, Rama: rama, SHA: g.refs[rama], Por: "ana", Ramas: []store.JuntasRama{
		{Branch: "una", SHA: strings.Repeat("1", 40)}, {Branch: "fuera", SHA: strings.Repeat("2", 40), Out: store.JuntasChocaMain}}}
	if err := p.Store.CrearJuntas(ctx, &j, run, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.Store.FinishRun(ctx, run.ID, store.RunFailed, ""); err != nil {
		t.Fatal(err)
	}
	p.barrerJuntas(ctx, time.Now())
	if _, err := p.Store.JuntasDe(ctx, app.ID); err != nil {
		t.Fatalf("gone too soon: %v", err)
	}
	p.barrerJuntas(ctx, time.Now().Add(25*time.Hour))
	if _, err := p.Store.JuntasDe(ctx, app.ID); !errors.Is(err, store.ErrNotFound) || g.refs[rama] != "" {
		t.Fatalf("a day later: %v, branch %q", err, g.refs[rama])
	}

	g.refs[rama] = strings.Repeat("f", 40)
	run = &store.Run{AppID: app.ID, SHA: g.refs[rama], Branch: rama, Event: store.JuntasEvent}
	j = store.Juntas{AppID: app.ID, Rama: rama, SHA: g.refs[rama], Por: "ana", Ramas: j.Ramas}
	if err := p.Store.CrearJuntas(ctx, &j, run, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.Store.FinishRun(ctx, run.ID, store.RunSucceeded, ""); err != nil {
		t.Fatal(err)
	}
	p.barrerJuntas(ctx, time.Now())
	if _, err := p.Store.JuntasDe(ctx, app.ID); err != nil {
		t.Fatalf("closed with its branches open: %v", err)
	}
	// The one left out does not count: it was never in the copy.
	if err := p.Store.GuardarIntegrada(ctx, app.ID, "una", strings.Repeat("1", 40), time.Now()); err != nil {
		t.Fatal(err)
	}
	p.barrerJuntas(ctx, time.Now())
	if _, err := p.Store.JuntasDe(ctx, app.ID); !errors.Is(err, store.ErrNotFound) || g.refs[rama] != "" {
		t.Fatalf("its branches merged: %v, branch %q", err, g.refs[rama])
	}
}
