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

// An app's policies decide what rendimiento merges by itself and what
// waits for how many people's yes, with its Settings' merging off; the
// author's yes never counts; a release says what let each merge out, or
// that it came out another way (encargo 116).
func TestPoliticasFlujo(t *testing.T) {
	p, fake, _, _ := setup(t)
	ctx := context.Background()
	yaml := `tasks:
  - name: test
    image: node:20
    command: npm test
    when: always
policies:
  - name: docs-solas
    when:
      author: person
      files: ["docs/"]
    release: auto
  - name: lo-delicado
    when:
      files: ["**/migrations/**"]
    people: 2
  - name: lo-demas
    people: 1
`
	fake.files["main"] = fstest.MapFS{"rendimiento.yaml": {Data: []byte(yaml)}}
	sp, err := spec.Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Onboard(ctx, OnboardRequest{Installation: 7, Repo: "p0dxD/politicas-flujo", DefaultBranch: "main", Name: "politicas-flujo", Spec: *sp}, false); err != nil {
		t.Fatalf("onboarding: %v", err)
	}
	app, err := p.Store.GetApp(ctx, "politicas-flujo")
	if err != nil {
		t.Fatal(err)
	}
	if app.AutoMerge {
		t.Fatal("merging by itself is on: the test is about policies alone")
	}
	yes := true
	sha := func(c byte) string { return strings.Repeat(string(c), 40) }
	pull := func(number int, branch, head, opener string) forja.Change {
		pr := forja.Change{Number: number, State: "open", Mergeable: &yes, MergeableState: "clean"}
		pr.Head.Ref, pr.Head.SHA, pr.Base.Ref = branch, head, "main"
		pr.User.Login = opener
		return pr
	}
	fake.mu.Lock()
	fake.changed = map[string][]string{
		"main..." + sha('1'): {"docs/uso.md"},
		"main..." + sha('2'): {"api/migrations/0002_mas.sql", "api/modelo.py"},
		"main..." + sha('3'): {"api/rutas.py"},
	}
	fake.pulls = []forja.Change{
		pull(21, "docs-nuevas", sha('1'), "carla"),
		pull(22, "encargo-9-migracion", sha('2'), "rendimiento-agente"),
		pull(23, "arreglo-de-carla", sha('3'), "carla"),
	}
	fake.mu.Unlock()
	// push runs the branch and waits for its run to pass.
	push := func(branch, head string) *store.Run {
		t.Helper()
		fake.mu.Lock()
		fake.files[head] = fake.files["main"]
		if fake.heads == nil {
			fake.heads = map[string]string{}
		}
		fake.heads[branch] = head
		fake.mu.Unlock()
		runs, err := p.HandlePush(ctx, PushEvent{Installation: 7, Repo: "p0dxD/politicas-flujo", Branch: branch, SHA: head})
		if err != nil || len(runs) != 1 {
			t.Fatalf("push to %s: %v %v", branch, runs, err)
		}
		r := waitRun(t, p, runs[0].ID)
		if r.Status != store.RunSucceeded {
			t.Fatalf("run of %s: %s %q", branch, r.Status, r.Message)
		}
		return r
	}
	mergeOf := func(r *store.Run, want string) *store.Run {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); r.Merge != want && time.Now().Before(deadline); {
			time.Sleep(50 * time.Millisecond)
			r, _ = p.Store.GetRun(ctx, r.ID)
		}
		if r.Merge != want {
			t.Fatalf("%s: merge %q, want %q (%s)", r.Branch, r.Merge, want, r.Message)
		}
		return r
	}
	// decisionOf waits for the policies' decision of a run: the run says
	// it passed a moment before rendimiento keeps what they decided.
	decisionOf := func(r *store.Run) (store.RunPolitica, bool) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
			if rp, ok, err := p.Store.PoliticaDeRun(ctx, r.ID); err == nil && ok || time.Now().After(deadline) {
				return rp, ok
			}
		}
	}
	merged := func() []int {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return append([]int(nil), fake.merged...)
	}

	// A person's change to docs/ goes out by itself.
	docs := mergeOf(push("docs-nuevas", sha('1')), store.MergeMerged)
	if rp, ok, err := p.Store.PoliticaDeRun(ctx, docs.ID); err != nil || !ok || rp.Policy != "docs-solas" || !rp.Auto {
		t.Fatalf("the docs' decision: %+v %v %v", rp, ok, err)
	}

	// An agent's migration waits for two people.
	mig := push("encargo-9-migracion", sha('2'))
	if rp, ok := decisionOf(mig); !ok || rp.Policy != "lo-delicado" || rp.People != 2 || rp.Auto {
		t.Fatalf("the migration's decision: %+v %v", rp, ok)
	}
	if _, err := p.ApproveMerge(ctx, mig.ID, "ana"); err != nil {
		t.Fatalf("ana's yes: %v", err)
	}
	if _, err := p.ApproveMerge(ctx, mig.ID, "ana"); err != nil {
		t.Fatalf("ana's yes again: %v", err)
	}
	p.MergeReady(ctx, app)
	time.Sleep(300 * time.Millisecond)
	if got := merged(); len(got) != 1 {
		t.Fatalf("merged with one person's yes (twice): %v", got)
	}
	if _, err := p.ApproveMerge(ctx, mig.ID, "beto"); err != nil {
		t.Fatalf("beto's yes: %v", err)
	}
	mig = mergeOf(mig, store.MergeMerged)
	if yeses, _ := p.Store.AprobacionesDe(ctx, mig.ID); len(yeses) != 2 {
		t.Fatalf("the migration's yeses: %v", yeses)
	}

	// The author's yes does not count: carla opened her pull request, and
	// beto's linked account did not.
	own := push("arreglo-de-carla", sha('3'))
	if _, err := p.ApproveMerge(ctx, own.ID, "carla"); err != nil {
		t.Fatalf("carla's yes: %v", err)
	}
	p.MergeReady(ctx, app)
	time.Sleep(300 * time.Millisecond)
	if got := merged(); len(got) != 2 {
		t.Fatalf("merged on its author's yes: %v", got)
	}
	if err := p.Store.LinkIdentity(ctx, store.Identity{Login: "beto", Forja: store.ForjaGitHub, BaseURL: "https://github.com", ExternalID: "77", Username: "beto-gh"}); err != nil {
		t.Fatal(err)
	}
	if !p.esAutor(ctx, app, "beto", "Beto-GH") || p.esAutor(ctx, app, "beto", "carla") {
		t.Fatal("a linked account is its person's")
	}
	if _, err := p.ApproveMerge(ctx, own.ID, "beto"); err != nil {
		t.Fatalf("beto's yes: %v", err)
	}
	mergeOf(own, store.MergeMerged)

	// The release of main says what let each merge out.
	run := &store.Run{AppID: app.ID, CreatedAt: time.Now().Add(time.Minute), SHA: sha('4')}
	rel := &store.Release{AppID: app.ID, SHA: sha('4'), Spec: *sp}
	if err := p.Store.CreateRelease(ctx, rel); err != nil {
		t.Fatal(err)
	}
	p.politicasDeVersion(ctx, app, run, *sp, rel)
	got, err := p.Store.ReleasePoliticas(ctx, rel.ID)
	if err != nil || len(got) != 3 {
		t.Fatalf("the release's policies: %+v %v", got, err)
	}
	by := map[string]store.ReleasePolitica{}
	for _, g := range got {
		by[g.Branch] = g
	}
	if d := by["docs-nuevas"]; !d.Auto || d.Policy != "docs-solas" {
		t.Errorf("docs: %+v", d)
	}
	if d := by["encargo-9-migracion"]; d.Policy != "lo-delicado" || len(d.ApprovedBy) != 2 {
		t.Errorf("the migration: %+v", d)
	}

	// The next one carries no merge of rendimiento's: it came out another way.
	rel2 := &store.Release{AppID: app.ID, SHA: sha('5'), Spec: *sp}
	if err := p.Store.CreateRelease(ctx, rel2); err != nil {
		t.Fatal(err)
	}
	p.politicasDeVersion(ctx, app, &store.Run{AppID: app.ID, CreatedAt: time.Now().Add(2 * time.Minute), SHA: sha('5')}, *sp, rel2)
	if got, _ := p.Store.ReleasePoliticas(ctx, rel2.ID); len(got) != 1 || !got[0].Outside {
		t.Fatalf("a release outside its policies: %+v", got)
	}
	notes, err := p.Store.SearchRuta(ctx, app.OrgID, "", "fuera-de-politica", 10)
	if err != nil || len(notes) == 0 {
		t.Fatalf("no note of the release outside its policies: %v", err)
	}
}
