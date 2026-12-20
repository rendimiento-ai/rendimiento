package platform

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/events"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/pgprueba"
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// colaDePrueba is an app whose queue tests several candidates at once, on
// a forja with commits (gitFalso): branch n carries the change of its name,
// passed alone and has a person's yes.
type colaDePrueba struct {
	t    *testing.T
	ctx  context.Context
	p    *Platform
	g    *gitFalso
	db   *store.Store
	app  *store.App
	runs map[string]*store.Run // branch → the run a person approved
	// rompe says whether a candidate with these changes breaks a test.
	rompe func(c map[string]bool) bool
}

func nuevaCola(t *testing.T, name string, branches ...string) *colaDePrueba {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, pgprueba.Base(t, migrarStore))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	app := &store.App{Name: name, Repo: "example/" + name, DefaultBranch: "main"}
	if err := db.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := db.SetAppAutoMerge(ctx, app.ID, true, false); err != nil {
		t.Fatal(err)
	}
	if err := db.SetAppIntegrationQueue(ctx, app.ID, true); err != nil {
		t.Fatal(err)
	}
	if app, err = db.GetAppByID(ctx, app.ID); err != nil || app.IntegrationQueueSize != 3 {
		t.Fatalf("an app's queue should test 3 at once unless it says otherwise: %+v, %v", app, err)
	}
	g := &gitFalso{refs: map[string]string{}, commits: map[string]map[string]bool{}, parents: map[string][]string{}}
	g.files = map[string]fstest.MapFS{"main": {
		spec.FileName: {Data: []byte("tasks:\n  - name: check\n    image: alpine:3\n    command: echo checked\n")},
	}}
	c := &colaDePrueba{t: t, ctx: ctx, g: g, db: db, app: app, runs: map[string]*store.Run{}, rompe: func(map[string]bool) bool { return false },
		p: &Platform{Store: db, Forja: g, Hub: events.NewHub(), Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Workers: 3, PerApp: 3}}
	base := g.commit(map[string]bool{"inicio": true})
	g.refs["main"] = base
	yes := true
	for i, b := range branches {
		head := g.commit(map[string]bool{"inicio": true, b: true}, base)
		g.refs[b] = head
		pr := forja.Change{Number: i + 1, State: "open", Mergeable: &yes, MergeableState: "clean"}
		pr.Base.Ref = "main"
		pr.Head.Ref, pr.Head.SHA, pr.Head.Repo.FullName = b, head, app.Repo
		g.pulls = append(g.pulls, pr)
		r := &store.Run{AppID: app.ID, Branch: b, SHA: head, Event: "push"}
		if err := db.CreateRun(ctx, r, nil); err != nil {
			t.Fatal(err)
		}
		if err := db.FinishRun(ctx, r.ID, store.RunSucceeded, ""); err != nil {
			t.Fatal(err)
		}
		if err := db.ApproveRun(ctx, r.ID, "ana"); err != nil {
			t.Fatal(err)
		}
		c.runs[b] = r
	}
	return c
}

// tick is one look of the merge loop.
func (c *colaDePrueba) tick() {
	c.t.Helper()
	c.p.MergeReady(c.ctx, c.app)
	if err := c.p.advanceIntegrationQueue(c.ctx, c.app); err != nil {
		c.t.Fatal(err)
	}
	if c.rompe(c.g.commits[c.g.refs["main"]]) {
		c.t.Fatalf("main is broken: %v", c.g.commits[c.g.refs["main"]])
	}
}

// entrada is a branch's open entry, with its candidate.
func (c *colaDePrueba) entrada(branch string) store.IntegrationRequest {
	c.t.Helper()
	open, err := c.db.OpenIntegrations(c.ctx, c.app.ID)
	if err != nil {
		c.t.Fatal(err)
	}
	for _, r := range open {
		if r.Branch == branch {
			return r
		}
	}
	c.t.Fatalf("%s is not in the queue", branch)
	return store.IntegrationRequest{}
}

// ci plays the app's steps on a branch's candidate.
func (c *colaDePrueba) ci(branch string) bool {
	c.t.Helper()
	item := c.entrada(branch)
	if item.RunID == 0 {
		c.t.Fatalf("%s has no candidate in CI", branch)
	}
	status, step := store.RunSucceeded, pipeline.StatusSucceeded
	if c.rompe(c.g.commits[item.Candidate]) {
		status, step = store.RunFailed, pipeline.StatusFailed
	}
	if err := c.db.UpdateStep(c.ctx, item.RunID, "check:task", pipeline.StepResult{Status: step}); err != nil {
		c.t.Fatal(err)
	}
	if err := c.db.FinishRun(c.ctx, item.RunID, status, ""); err != nil {
		c.t.Fatal(err)
	}
	return status == store.RunSucceeded
}

// lleva checks the changes of a branch's candidate, besides the start's.
func (c *colaDePrueba) lleva(branch string, want ...string) {
	c.t.Helper()
	got := c.g.commits[c.entrada(branch).Candidate]
	if len(got) != len(want)+1 {
		c.t.Fatalf("%s's candidate has %v, want %v", branch, got, want)
	}
	for _, w := range want {
		if !got[w] {
			c.t.Fatalf("%s's candidate has %v, want %v", branch, got, want)
		}
	}
}

func (c *colaDePrueba) estado(branch string) store.IntegrationTurn {
	c.t.Helper()
	cola, err := c.db.IntegrationQueue(c.ctx, c.app.ID)
	if err != nil {
		c.t.Fatal(err)
	}
	for _, e := range cola {
		if e.Branch == branch {
			return e
		}
	}
	return store.IntegrationTurn{}
}

func (c *colaDePrueba) status(run int64) string {
	c.t.Helper()
	r, err := c.db.GetRun(c.ctx, run)
	if err != nil {
		c.t.Fatal(err)
	}
	return string(r.Status)
}

// Encargo 184's «how to know it is done»: three branches in the queue, the
// middle one fails; the first and the third go in, the third tested again
// without the second, and main is never broken.
func TestColaEspeculaLaDeEnMedioFalla(t *testing.T) {
	c := nuevaCola(t, "cola-tres", "uno", "dos", "tres")
	c.rompe = func(ch map[string]bool) bool { return ch["dos"] }
	c.tick()
	c.lleva("uno", "uno")
	c.lleva("dos", "uno", "dos")
	c.lleva("tres", "uno", "dos", "tres")
	if e := c.estado("tres"); e.Turn != 3 || e.State != "testing" || !slices.Equal(e.Ahead, []int{1, 2}) {
		t.Fatalf("the third in the queue = %+v", e)
	}
	if s, err := c.db.IntegrationStatusForRun(c.ctx, c.runs["tres"].ID); err != nil || s.Turn != 3 || !slices.Equal(s.Ahead, []int{1, 2}) {
		t.Fatalf("the third's run says %+v, %v", s, err)
	}
	if len(c.g.merged) != 0 {
		t.Fatalf("merged before any passed: %v", c.g.merged)
	}

	// The second fails while the first is still in CI: it stays, since it
	// may be the first's doing, and the third is made again without it.
	primero := c.entrada("tres").RunID
	if c.ci("dos") {
		t.Fatal("the second should fail")
	}
	c.tick()
	c.lleva("tres", "uno", "tres")
	if s := c.status(primero); s != string(store.RunCancelled) {
		t.Fatalf("the third's old run is %s: it goes on for nothing", s)
	}
	if e := c.estado("dos"); e.State != "unsure" || !slices.Equal(e.Ahead, []int{1}) {
		t.Fatalf("the second = %+v", e)
	}
	if s, _ := c.db.IntegrationStatusForRun(c.ctx, c.runs["dos"].ID); s.State != "unsure" {
		t.Fatalf("the second's run says %+v", s)
	}

	// The third passes before the first: it waits for it.
	segundo := c.entrada("tres").RunID
	c.ci("tres")
	c.tick()
	if len(c.g.merged) != 0 {
		t.Fatalf("merged out of order: %v", c.g.merged)
	}
	if e := c.estado("tres"); e.State != "passed" {
		t.Fatalf("the third = %+v", e)
	}
	c.ci("uno")
	c.tick()
	if !slices.Equal(c.g.merged, []int{1}) {
		t.Fatalf("merged = %v", c.g.merged)
	}
	// The first is in: the second's failure is its own, and the third's
	// test was on the files main has now.
	c.tick()
	c.tick()
	if !slices.Equal(c.g.merged, []int{1, 3}) {
		t.Fatalf("merged = %v", c.g.merged)
	}
	if st, _ := c.db.IntegrationStatusForRun(c.ctx, c.runs["tres"].ID); st.State != "merged" || st.CandidateID != segundo {
		t.Fatalf("the third was tested again for nothing: %+v", st)
	}
	r, _ := c.db.GetRun(c.ctx, c.runs["dos"].ID)
	if r.Merge != store.MergeBroke || !strings.Contains(r.Message, "check:task") {
		t.Fatalf("the second's run = %q %q", r.Merge, r.Message)
	}
	if m := c.g.commits[c.g.refs["main"]]; !m["uno"] || !m["tres"] || m["dos"] {
		t.Fatalf("main = %v", m)
	}
	c.tick()
	for b := range c.g.refs {
		if forja.ReservedIntegrationBranch(b) {
			t.Fatalf("the scratch branch %s was left", b)
		}
	}
}

// The first breaks what the ones behind it were tested with: it leaves, and
// the second, which failed only because of it, is tested again and goes in.
func TestColaEspeculaLaPrimeraRompe(t *testing.T) {
	c := nuevaCola(t, "cola-primera", "uno", "dos")
	c.rompe = func(ch map[string]bool) bool { return ch["uno"] }
	c.tick()
	c.ci("dos")
	c.tick()
	if r, _ := c.db.GetRun(c.ctx, c.runs["dos"].ID); r.Merge != store.MergeQueued {
		t.Fatalf("the second left the queue for what the first broke: %q %q", r.Merge, r.Message)
	}
	c.ci("uno")
	c.tick()
	c.lleva("dos", "dos")
	c.ci("dos")
	c.tick()
	if !slices.Equal(c.g.merged, []int{2}) {
		t.Fatalf("merged = %v", c.g.merged)
	}
	if r, _ := c.db.GetRun(c.ctx, c.runs["uno"].ID); r.Merge != store.MergeBroke {
		t.Fatalf("the first's run = %q %q", r.Merge, r.Message)
	}
}

// Main moves by hand halfway: the queue is made again on top of it. When it
// moves to the very files the first was tested on (a person merged it),
// what the ones behind passed still holds.
func TestColaEspeculaMainAvanzaAMano(t *testing.T) {
	c := nuevaCola(t, "cola-a-mano", "uno", "dos", "tres")
	c.tick()
	c.ci("uno")
	antes := map[string]int64{"uno": c.entrada("uno").RunID, "dos": c.entrada("dos").RunID, "tres": c.entrada("tres").RunID}
	main := c.g.refs["main"]
	c.g.refs["main"] = c.g.commit(map[string]bool{"inicio": true, "a-mano": true}, main)
	c.tick()
	if len(c.g.merged) != 0 {
		t.Fatalf("merged what was tested on another main: %v", c.g.merged)
	}
	c.lleva("uno", "a-mano", "uno")
	c.lleva("dos", "a-mano", "uno", "dos")
	c.lleva("tres", "a-mano", "uno", "dos", "tres")
	for b, run := range antes {
		if c.entrada(b).RunID == run {
			t.Fatalf("%s kept the candidate of the old main", b)
		}
		if b != "uno" && c.status(run) != string(store.RunCancelled) {
			t.Fatalf("%s's old run goes on", b)
		}
	}

	c.ci("dos")
	dos, tres := c.entrada("dos").RunID, c.entrada("tres").RunID
	if err := c.g.MergePull(c.ctx, 0, "", 1, c.entrada("uno").Head); err != nil {
		t.Fatal(err)
	}
	c.g.pulls = append(c.g.pulls, forja.Change{Number: 1, State: "closed"})
	c.tick()
	if !slices.Equal(c.g.merged, []int{1, 2}) {
		t.Fatalf("merged = %v: the second passed on the files main has", c.g.merged)
	}
	if c.entrada("tres").RunID != tres {
		t.Fatal("the third was tested again though no file changed")
	}
	if st, _ := c.db.IntegrationStatusForRun(c.ctx, c.runs["dos"].ID); st.CandidateID != dos {
		t.Fatalf("the second was tested again: %+v", st)
	}
	c.ci("tres")
	c.tick()
	if !slices.Equal(c.g.merged, []int{1, 2, 3}) {
		t.Fatalf("merged = %v", c.g.merged)
	}
}

// One that does not merge with one ahead of it waits for it, and the ones
// behind go on; it is decided when it is the first.
func TestColaEspeculaChoqueConLaDeAdelante(t *testing.T) {
	c := nuevaCola(t, "cola-choque", "uno", "dos", "tres")
	c.g.chocan = [2]string{"uno", "dos"}
	c.tick()
	if e := c.entrada("dos"); e.RunID != 0 {
		t.Fatalf("the second has a candidate: %+v", e)
	}
	c.lleva("tres", "uno", "tres")
	c.ci("uno")
	c.ci("tres")
	c.tick() // the first goes in
	c.tick() // the second conflicts with main now: out; the third's test holds
	if r, _ := c.db.GetRun(c.ctx, c.runs["dos"].ID); r.Merge != store.MergeConflict {
		t.Fatalf("the second's run = %q %q", r.Merge, r.Message)
	}
	c.tick()
	if !slices.Equal(c.g.merged, []int{1, 3}) {
		t.Fatalf("merged = %v", c.g.merged)
	}
}

// N is a ceiling: one at a time with N=1, when steps wait for a node, and
// never more than the runs the app may have going at once.
func TestColaEspeculaCupo(t *testing.T) {
	c := nuevaCola(t, "cola-cupo", "uno", "dos", "tres")
	enCI := func() int {
		n := 0
		for _, b := range []string{"uno", "dos", "tres"} {
			if c.entrada(b).RunID != 0 {
				n++
			}
		}
		return n
	}
	esperan := 1
	c.p.EsperanNodo = func(d time.Duration) int { return esperan }
	c.tick()
	if n := enCI(); n != 1 {
		t.Fatalf("%d candidates while steps wait for a node", n)
	}
	esperan, c.p.PerApp = 0, 2
	c.tick()
	if n := enCI(); n != 2 {
		t.Fatalf("%d candidates with 2 runs per app", n)
	}
	c.p.PerApp = 3
	if err := c.db.SetAppIntegrationQueueSize(c.ctx, c.app.ID, 1); err != nil {
		t.Fatal(err)
	}
	if c.app, _ = c.db.GetAppByID(c.ctx, c.app.ID); c.p.cupoIntegracion(c.app) != 1 {
		t.Fatal("the setting was not kept")
	}
	c.tick()
	if n := enCI(); n != 2 {
		t.Fatalf("%d candidates after lowering N: the one already there stays", n)
	}
	if err := c.db.SetAppIntegrationQueueSize(c.ctx, c.app.ID, 9); err == nil {
		t.Fatal("took 9 at once")
	}
	// A forja that does not say the tree of a commit tests one at a time.
	c.app.IntegrationQueueSize = 3
	if n := (&Platform{Forja: &integrationForge{}}).cupoIntegracion(c.app); n != 1 {
		t.Fatalf("%d at once without trees", n)
	}
}

// With N=1 the queue is the one of encargo 118: one candidate, made again
// when main moves, whatever the files, and its old run left to end.
func TestColaEspeculaDeUnaEnUna(t *testing.T) {
	c := nuevaCola(t, "cola-una", "uno", "dos")
	if err := c.db.SetAppIntegrationQueueSize(c.ctx, c.app.ID, 1); err != nil {
		t.Fatal(err)
	}
	c.app, _ = c.db.GetAppByID(c.ctx, c.app.ID)
	c.tick()
	if c.entrada("dos").RunID != 0 {
		t.Fatal("two candidates at once")
	}
	viejo := c.entrada("uno").RunID
	c.g.refs["main"] = c.g.commit(map[string]bool{"inicio": true}, c.g.refs["main"])
	c.tick()
	if c.entrada("uno").RunID != 0 || c.status(viejo) != string(store.RunQueued) {
		t.Fatalf("the candidate of the old main: run %d, %s", c.entrada("uno").RunID, c.status(viejo))
	}
	for _, b := range []string{"uno", "dos"} {
		c.tick()
		c.lleva(b, map[string][]string{"uno": {"uno"}, "dos": {"uno", "dos"}}[b]...)
		c.ci(b)
		c.tick()
	}
	if fmt.Sprint(c.g.merged) != "[1 2]" {
		t.Fatalf("merged = %v", c.g.merged)
	}
}
