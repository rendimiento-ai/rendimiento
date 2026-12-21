package platform

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rendimiento-ai/rendimiento/internal/events"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/pgprueba"
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// gitFalso is a forja with real commits, just small: each commit is the
// set of changes it carries, a merge is the union of its parents', and the
// default branch only moves when a pull request is merged. It is how the
// queue is shown to keep main green: two branches that pass alone, and
// break a test together.
type gitFalso struct {
	fakeGitHub
	refs    map[string]string          // branch → commit
	commits map[string]map[string]bool // commit → the changes in it
	parents map[string][]string
	chocan  [2]string // two changes that do not merge with each other
}

func (g *gitFalso) commit(changes map[string]bool, parents ...string) string {
	keys := make([]string, 0, len(changes))
	for k := range changes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	sum := sha1.Sum([]byte(strings.Join(keys, ",") + "|" + strings.Join(parents, ",") + "|" + fmt.Sprint(len(g.commits)))) // no two are the same commit
	sha := hex.EncodeToString(sum[:])
	g.commits[sha], g.parents[sha] = changes, parents
	return sha
}

func union(a, b map[string]bool) map[string]bool {
	out := map[string]bool{}
	for k := range a {
		out[k] = true
	}
	for k := range b {
		out[k] = true
	}
	return out
}

func (g *gitFalso) BranchSHA(_ context.Context, _ int64, _, branch string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	sha, ok := g.refs[branch]
	if !ok {
		return "", forja.ErrNotFound
	}
	return sha, nil
}

func (g *gitFalso) FirstParent(_ context.Context, _ int64, _, sha string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if ps := g.parents[sha]; len(ps) > 0 {
		return ps[0], nil
	}
	return "", nil
}

// TreeSHA: two commits with the same changes have the same files.
func (g *gitFalso) TreeSHA(_ context.Context, _ int64, _, sha string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	keys := make([]string, 0, len(g.commits[sha]))
	for k := range g.commits[sha] {
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		return "", forja.ErrNotFound
	}
	sort.Strings(keys)
	return strings.Join(keys, ","), nil
}

func (g *gitFalso) CreateIntegrationCandidate(_ context.Context, _ int64, _, branch, base, head string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !forja.ReservedIntegrationBranch(branch) || g.commits[base] == nil || g.commits[head] == nil {
		return "", errors.New("unexpected integration refs")
	}
	juntos := union(g.commits[base], g.commits[head])
	if juntos[g.chocan[0]] && juntos[g.chocan[1]] {
		return "", forja.ErrConflict
	}
	sha := g.commit(juntos, base, head)
	g.refs[branch] = sha
	return sha, nil
}

func (g *gitFalso) MergePull(_ context.Context, _ int64, _ string, number int, sha string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	for i, pr := range g.pulls {
		if pr.Number != number {
			continue
		}
		if pr.Head.SHA != sha {
			return forja.ErrConflict
		}
		main := g.refs["main"]
		g.refs["main"] = g.commit(union(g.commits[main], g.commits[sha]), main, sha)
		g.merged = append(g.merged, number)
		g.pulls = append(g.pulls[:i], g.pulls[i+1:]...)
		return nil
	}
	return forja.ErrNotFound
}

func (g *gitFalso) DeleteBranch(_ context.Context, _ int64, _, branch string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.refs, branch)
	g.deleted = append(g.deleted, branch)
	return nil
}

// TestColaIntegraKeepsMainGreen is encargo 118's «how to know it is done»:
// two branches pass alone but break a test together. The first is merged
// once it passes on top of main; the second is tested on top of the new
// main, fails, leaves the queue with its run's record, its agent is told
// on its encargo, and main never has both.
func TestColaIntegraKeepsMainGreen(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, pgprueba.Base(t, migrarStore))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	app := &store.App{Name: "cola-integra", Repo: "example/cola-integra", DefaultBranch: "main", AutoMerge: true}
	if err := db.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := db.SetAppAutoMerge(ctx, app.ID, true, false); err != nil {
		t.Fatal(err)
	}
	if err := db.SetAppIntegrationQueue(ctx, app.ID, true); err != nil {
		t.Fatal(err)
	}
	if app, err = db.GetAppByID(ctx, app.ID); err != nil || !app.IntegrationQueue {
		t.Fatalf("the setting was not kept: %+v, %v", app, err)
	}
	encA, err := db.CreateEncargo(ctx, store.Encargo{Title: "Cambiar la huella", App: app.Name, CreatedBy: "p0dxD", OrgID: app.OrgID})
	if err != nil {
		t.Fatal(err)
	}
	encB, err := db.CreateEncargo(ctx, store.Encargo{Title: "Usar la huella", App: app.Name, CreatedBy: "p0dxD", OrgID: app.OrgID})
	if err != nil {
		t.Fatal(err)
	}

	g := &gitFalso{refs: map[string]string{}, commits: map[string]map[string]bool{}, parents: map[string][]string{}}
	g.files = map[string]fstest.MapFS{"main": {
		spec.FileName: {Data: []byte("tasks:\n  - name: check\n    image: alpine:3\n    command: echo checked\n")},
	}}
	base := g.commit(map[string]bool{"inicio": true})
	g.refs["main"] = base
	branchA := fmt.Sprintf("feature/encargo-%d-huella", encA.ID)
	branchB := fmt.Sprintf("feature/encargo-%d-usar-huella", encB.ID)
	headA := g.commit(map[string]bool{"inicio": true, "huella-nueva": true}, base)
	headB := g.commit(map[string]bool{"inicio": true, "prueba-huella-vieja": true}, base)
	g.refs[branchA], g.refs[branchB] = headA, headB
	yes := true
	for i, b := range []struct{ branch, head string }{{branchA, headA}, {branchB, headB}} {
		pr := forja.Change{Number: i + 1, State: "open", Mergeable: &yes, MergeableState: "clean"}
		pr.Base.Ref = "main"
		pr.Head.Ref, pr.Head.SHA, pr.Head.Repo.FullName = b.branch, b.head, app.Repo
		g.pulls = append(g.pulls, pr)
	}
	p := &Platform{Store: db, Forja: g, Hub: events.NewHub(), Log: slog.New(slog.NewTextHandler(io.Discard, nil))}

	// Each branch passed alone, and a person approved both.
	sources := map[string]*store.Run{}
	for _, b := range []struct{ branch, head string }{{branchA, headA}, {branchB, headB}} {
		r := &store.Run{AppID: app.ID, Branch: b.branch, SHA: b.head, Event: "push"}
		if err := db.CreateRun(ctx, r, nil); err != nil {
			t.Fatal(err)
		}
		if err := db.FinishRun(ctx, r.ID, store.RunSucceeded, ""); err != nil {
			t.Fatal(err)
		}
		if err := db.ApproveRun(ctx, r.ID, "p0dxD"); err != nil {
			t.Fatal(err)
		}
		sources[b.branch] = r
	}

	// ci plays the app's steps on a candidate: the test breaks only when the
	// new golden file and the test still expecting the old one meet.
	ci := func() (int64, bool) {
		t.Helper()
		item, err := db.NextIntegrationCandidate(ctx, app.ID)
		if err != nil || item.RunID == 0 {
			t.Fatalf("no candidate in CI: %+v, %v", item, err)
		}
		r, err := db.GetRun(ctx, item.RunID)
		if err != nil {
			t.Fatal(err)
		}
		changes := g.commits[r.SHA]
		broken := changes["huella-nueva"] && changes["prueba-huella-vieja"]
		status, step := store.RunSucceeded, pipeline.StatusSucceeded
		if broken {
			status, step = store.RunFailed, pipeline.StatusFailed
		}
		if err := db.UpdateStep(ctx, r.ID, "check:task", pipeline.StepResult{Status: step}); err != nil {
			t.Fatal(err)
		}
		if err := db.FinishRun(ctx, r.ID, status, ""); err != nil {
			t.Fatal(err)
		}
		return r.ID, !broken
	}
	tick := func() {
		t.Helper()
		p.MergeReady(ctx, app)
		if err := p.advanceIntegrationQueue(ctx, app); err != nil {
			t.Fatal(err)
		}
	}
	mainGreen := func() {
		t.Helper()
		c := g.commits[g.refs["main"]]
		if c["huella-nueva"] && c["prueba-huella-vieja"] {
			t.Fatal("main has both branches: it is broken")
		}
	}

	tick() // both queue; A's candidate is made on top of main
	for _, b := range []string{branchA, branchB} {
		r, _ := db.GetRun(ctx, sources[b].ID)
		if r.Merge != store.MergeQueued {
			t.Fatalf("%s was not queued: %q %q", b, r.Merge, r.Message)
		}
	}
	if len(g.merged) != 0 {
		t.Fatalf("merged before testing on top of main: %v", g.merged)
	}
	cola, err := db.IntegrationQueue(ctx, app.ID)
	if err != nil || len(cola) != 2 || cola[0].Branch != branchA || cola[0].State != "testing" || cola[1].Turn != 2 || cola[1].State != "queued" {
		t.Fatalf("queue = %+v, %v", cola, err)
	}
	if st, err := db.IntegrationStatusForRun(ctx, sources[branchB].ID); err != nil || st.Turn != 2 || st.State != "queued" || !st.Merges {
		t.Fatalf("B's status = %+v, %v", st, err)
	}

	runA, passed := ci()
	if !passed {
		t.Fatal("A alone should pass on top of main")
	}
	tick() // A merged
	tick() // B's candidate is made on top of the new main
	if len(g.merged) != 1 || g.merged[0] != 1 {
		t.Fatalf("merged = %v", g.merged)
	}
	mainGreen()
	if r, _ := db.GetRun(ctx, sources[branchA].ID); r.Merge != store.MergeMerged {
		t.Fatalf("A's run = %q %q", r.Merge, r.Message)
	}
	if st, _ := db.IntegrationStatusForRun(ctx, sources[branchA].ID); st.State != "merged" || st.CandidateID != runA {
		t.Fatalf("A's status = %+v", st)
	}

	runB, passed := ci()
	if passed {
		t.Fatal("A and B together should break the test")
	}
	tick() // B leaves the queue
	tick() // and nothing brings it back
	if len(g.merged) != 1 {
		t.Fatalf("B was merged though it broke main's tests: %v", g.merged)
	}
	mainGreen()
	r, _ := db.GetRun(ctx, sources[branchB].ID)
	if r.Merge != store.MergeBroke || !strings.Contains(r.Message, fmt.Sprintf("run #%d", runB)) || !strings.Contains(r.Message, "check:task") {
		t.Fatalf("B's run = %q %q", r.Merge, r.Message)
	}
	if _, err := db.NextIntegrationCandidate(ctx, app.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the queue is not empty: %v", err)
	}
	cola, _ = db.IntegrationQueue(ctx, app.ID)
	if len(cola) != 1 || cola[0].Branch != branchB || cola[0].State != "failed" || cola[0].Run != runB || len(cola[0].Failed) != 1 {
		t.Fatalf("queue after the failure = %+v", cola)
	}
	sin, err := db.ComentariosSinResponder(ctx, app.OrgID, 10)
	if err != nil {
		t.Fatal(err)
	}
	told := false
	for _, c := range sin {
		if c.EncargoID != nil && *c.EncargoID == encB.ID && strings.Contains(c.Body, branchB) && strings.Contains(c.Body, fmt.Sprint(runB)) {
			told = true
		}
		if c.EncargoID != nil && *c.EncargoID == encA.ID {
			t.Fatalf("A's agent was told something: %q", c.Body)
		}
	}
	if !told {
		t.Fatalf("B's agent was not told: %+v", sin)
	}
	// The scratch branches go once their runs are over.
	for b := range g.refs {
		if forja.ReservedIntegrationBranch(b) {
			t.Fatalf("scratch branch %s was left", b)
		}
	}
}

// TestColaIntegraOffMergesAtOnce: without the queue an app that merges by
// itself merges as before, and a forja that cannot make a candidate never
// queues.
func TestColaIntegraOffMergesAtOnce(t *testing.T) {
	g := &fakeGitHub{}
	p := &Platform{Forja: g}
	app := &store.App{AutoMerge: true, IntegrationQueue: true}
	if p.colaIntegra(app) {
		t.Fatal("a forja without candidates queued")
	}
	gf := &gitFalso{}
	p = &Platform{Forja: gf}
	if !p.colaIntegra(app) {
		t.Fatal("the queue was not used")
	}
	app.AutoMerge = false
	if p.colaIntegra(app) {
		t.Fatal("an app a person merges used the merging queue")
	}
	app.AutoMerge, app.IntegrationQueue = true, false
	if p.colaIntegra(app) {
		t.Fatal("the queue was used while off")
	}
}
