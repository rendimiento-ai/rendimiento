package platform

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// An app that asks for it gets the pull request of each branch that passes
// its run: once per branch, nothing merged, and never again after a person
// closed it. Off, or where any open one would be merged, none is opened.
func TestOpenPassedPull(t *testing.T) {
	p, fake, _, _ := setup(t)
	ctx := context.Background()
	yaml := "tasks:\n  - name: test\n    image: node:20\n    command: npm test\n    when: always\n"
	fake.files["main"] = fstest.MapFS{"rendimiento.yaml": {Data: []byte(yaml)}}
	sp, err := spec.Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Onboard(ctx, OnboardRequest{Installation: 7, Repo: "p0dxD/solitas", DefaultBranch: "main", Name: "solitas", Spec: *sp}, false); err != nil {
		t.Fatal(err)
	}
	app, err := p.Store.GetApp(ctx, "solitas")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	push := func(branch string) *store.Run {
		t.Helper()
		n++
		sha := strings.Repeat(string(rune('0'+n)), 40)
		fake.mu.Lock()
		fake.files[sha] = fake.files["main"]
		fake.mu.Unlock()
		runs, err := p.HandlePush(ctx, PushEvent{Installation: 7, Repo: "p0dxD/solitas", Branch: branch, SHA: sha})
		if err != nil || len(runs) != 1 {
			t.Fatalf("push to %s: %v %v", branch, runs, err)
		}
		r := waitRun(t, p, runs[0].ID)
		if r.Status != store.RunSucceeded {
			t.Fatalf("run of %s: %s %q", branch, r.Status, r.Message)
		}
		return r
	}
	want := func(when string, branches ...string) {
		t.Helper()
		fake.mu.Lock()
		defer fake.mu.Unlock()
		var got []string
		for _, o := range fake.opened {
			b, _, _ := strings.Cut(o, ":")
			got = append(got, b)
		}
		if strings.Join(got, " ") != strings.Join(branches, " ") || len(fake.merged) != 0 {
			t.Fatalf("%s: opened %v, merged %v; want %v opened and none merged", when, got, fake.merged, branches)
		}
	}

	push("apagada")
	want("off")
	if err := p.Store.SetAppOpensPulls(ctx, app.ID, true); err != nil {
		t.Fatal(err)
	}
	if a, err := p.Store.GetApp(ctx, "solitas"); err != nil || !a.OpensPulls {
		t.Fatalf("the setting was not kept: %+v %v", a, err)
	}
	r := push("lista")
	want("a branch that passed", "lista")
	if r.ApprovedBy != "" || r.Merge != "" {
		t.Fatalf("opening it approved it: %q %q", r.ApprovedBy, r.Merge)
	}
	// A person closed it; the branch is pushed again. The forja's recent list
	// no longer has it: what was opened is kept here.
	push("lista")
	want("pushed again after closing it", "lista")
	// One a person opened and closed by hand is left alone too; a fork's of the same name is not this branch's.
	closed := forja.Change{Number: 3, State: "closed"}
	closed.Head.Ref, closed.Base.Ref = "cerrada", "main"
	fork := forja.Change{Number: 4, State: "open"}
	fork.Head.Ref, fork.Head.Repo.FullName, fork.Base.Ref = "tocaya", "otra/solitas", "main"
	fake.mu.Lock()
	fake.recent = []forja.Change{closed, fork}
	fake.mu.Unlock()
	push("cerrada")
	push("renovate/react-19.x")
	push("main")
	want("closed by hand, a dependency update and the default branch", "lista")
	push("tocaya")
	want("a fork's namesake", "lista", "tocaya")
	// Any open pull request is the yes there: opening it would merge it.
	if err := p.Store.SetAppAutoMerge(ctx, app.ID, true, true); err != nil {
		t.Fatal(err)
	}
	push("se-integraria")
	want("where an open one is the yes", "lista", "tocaya")
}

// "Just open the pull request" makes the copy at once, without the forja's
// event; and the event, when it comes, does not make it again.
func TestOpenPullMakesItsCopy(t *testing.T) {
	p, fake, _, _ := setup(t)
	ctx := context.Background()
	copias := &fakeCopias{copies: map[string]copia{}, images: map[string]map[string]string{}}
	p.Copias = copias
	yaml := "services:\n  - name: web\n    port: 3000\n    domain: enseguida.example.com\npreviews: {}\n"
	sp, err := spec.Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	app := &store.App{Name: "enseguida", Repo: "o/enseguida", DefaultBranch: "main", Spec: *sp}
	if err := p.Store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	sha := strings.Repeat("c", 40)
	fake.files[sha] = fstest.MapFS{spec.FileName: {Data: []byte(yaml)}}
	run := passedRun(t, p, app, sp, sha, "nueva")
	got, err := p.OpenPull(ctx, run.ID, "ana")
	if err != nil {
		t.Fatal(err)
	}
	var made copia
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(30 * time.Millisecond) {
		if c, ok := copias.Get(ctx, app.Name, got.Number); ok {
			made = c
			break
		}
	}
	if made.Number != got.Number {
		t.Fatalf("no copy of #%d without the forja's event", got.Number)
	}
	p.OpenedPreview(ctx, app.Repo, got.Number, "nueva", app.Repo)
	if again, ok := copias.Get(ctx, app.Name, got.Number); !ok || !again.PushedAt.Equal(made.PushedAt) {
		t.Fatalf("the event made the copy again: %+v, then %+v", made, again)
	}
}
