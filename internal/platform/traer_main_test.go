package platform

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/abiertas"
	"github.com/rendimiento-ai/rendimiento/internal/caminos"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// gitMezcla is gitTextos with a forja that merges as git does.
type gitMezcla struct{ *gitTextos }

func (g gitMezcla) MergeInto(ctx context.Context, inst int64, repo, branch, head, other, message string) (string, error) {
	g.mu.Lock()
	tree, ok := g.merge(head, other)
	moved := g.refs[branch] != head
	g.mu.Unlock()
	switch {
	case moved:
		return "", forja.ErrMoved
	case !ok:
		return "", forja.ErrConflict
	}
	files := map[string][]byte{}
	for f, v := range tree {
		files[f] = []byte(v)
	}
	return g.CommitMerge(ctx, inst, repo, branch, head, other, message, files, nil)
}

// A person asks to bring main into a branch that waits: it gets a merge
// commit and a run, without the yes given before; a conflict, a branch that
// moved, the queue's and an agent's are left as they were.
func TestTraerMain(t *testing.T) {
	for _, native := range []bool{true, false} {
		name := "traer-a-mano"
		if native {
			name = "traer-nativa"
		}
		t.Run(name, func(t *testing.T) { probarTraerMain(t, name, native) })
	}
}

func probarTraerMain(t *testing.T, name string, native bool) {
	c := nuevaCola(t, name, "limpia", "choca", "de-agente", "en-cola")
	g := &gitTextos{gitFalso: c.g, textos: map[string]map[string]string{}, mensajes: map[string]string{}}
	c.p.Forja = g
	if native {
		c.p.Forja = gitMezcla{g}
	}
	arbol := func(precio, otro string) map[string]string {
		return map[string]string{spec.FileName: "tasks:\n  - name: check\n    image: alpine:3\n    command: echo checked\n", "precio.go": precio, "otro.md": otro}
	}
	base := g.refs["main"]
	g.textos[base] = arbol("uno\n", "otro\n")
	g.textos[g.refs["limpia"]] = arbol("uno\n", "mío\n")
	g.textos[g.refs["choca"]] = arbol("dos\n", "otro\n")
	g.textos[g.refs["de-agente"]] = arbol("uno\n", "mío\n")
	g.textos[g.refs["en-cola"]] = arbol("uno\n", "mío\n")

	no := func(branch, sha, why string) *TraerNo {
		t.Helper()
		before := g.refs[branch]
		_, err := c.p.TraerMain(c.ctx, c.app, branch, sha)
		var no *TraerNo
		if !errors.As(err, &no) || !strings.Contains(no.Why, why) {
			t.Fatalf("%s: %v, want %q", branch, err, why)
		}
		if g.refs[branch] != before {
			t.Fatalf("%s was written", branch)
		}
		return no
	}
	no("limpia", g.refs["limpia"], "already has everything")

	g.refs["main"] = g.con(arbol("tres\n", "otro\n"), base)
	no("main", g.refs["main"], "is not a branch to bring")
	no("dependabot/npm/x", "x", "updates it by itself")
	no("no-hay", "x", "not in the repository")
	no("limpia", strings.Repeat("0", 40), "moved meanwhile")
	if n := no("choca", g.refs["choca"], "both sides changed precio.go"); !slices.Equal(n.Files, []string{"precio.go"}) {
		t.Errorf("files = %v", n.Files)
	}

	key, err := c.db.CreateAgentKey(c.ctx, c.app.OrgID, "agente", "h-"+name, store.RoleCollaborator, nil, "ana", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	cargo, err := c.db.TakeCargo(c.ctx, key.ID, "precio")
	if err != nil {
		t.Fatal(err)
	}
	about := c.runs["de-agente"].ID
	e, err := c.db.CreateEncargo(c.ctx, store.Encargo{OrgID: c.app.OrgID, Title: "precio", App: c.app.Name, CreatedBy: "ana", RunID: &about})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.TakeEncargo(c.ctx, e.ID, key.ID, cargo.ID, "agente"); err != nil {
		t.Fatal(err)
	}
	no("de-agente", g.refs["de-agente"], "an agent has this branch")

	head := g.refs["limpia"]
	got, err := c.p.TraerMain(c.ctx, c.app, "limpia", head)
	if err != nil {
		t.Fatal(err)
	}
	if got.SHA != g.refs["limpia"] || g.parents[got.SHA][0] != head || g.parents[got.SHA][1] != g.refs["main"] {
		t.Errorf("not a merge of the two: %+v, %v", got, g.parents[got.SHA])
	}
	if tree := g.textos[got.SHA]; tree["precio.go"] != "tres\n" || tree["otro.md"] != "mío\n" {
		t.Errorf("the merge has %v", tree)
	}
	if m := g.mensajes[got.SHA]; m != "Merge main into limpia\n" {
		t.Errorf("its message = %q", m)
	}
	r, err := c.db.GetRun(c.ctx, got.Run)
	if err != nil || r.SHA != got.SHA || r.Branch != "limpia" || r.Deploy || r.ApprovedBy != "" {
		t.Errorf("its run = %+v, %v", r, err)
	}

	// One in the queue is the queue's.
	c.p.MergeReady(c.ctx, c.app)
	if q, err := c.db.IntegrationQueue(c.ctx, c.app.ID); err != nil || !slices.ContainsFunc(q, func(t store.IntegrationTurn) bool { return t.Branch == "en-cola" }) {
		t.Fatalf("the queue = %+v, %v", q, err)
	}
	no("en-cola", g.refs["en-cola"], "integration queue")
}

// A branch's age counts from its first run since it was last merged, not
// from the last one.
func TestEdadDeUnaRama(t *testing.T) {
	c := nuevaCola(t, "edad-ramas", "una")
	at, err := c.db.BranchesSince(c.ctx, c.app.ID)
	if err != nil || !at["una"].Equal(c.runs["una"].CreatedAt) {
		t.Fatalf("since = %v, %v; want %v", at, err, c.runs["una"].CreatedAt)
	}
	if err := c.db.GuardarIntegrada(c.ctx, c.app.ID, "una", "s1", time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if at, err = c.db.BranchesSince(c.ctx, c.app.ID); err != nil || len(at) != 0 {
		t.Errorf("after its merge = %v, %v", at, err)
	}
	if m, err := c.db.MergedHeads(c.ctx, c.app.ID); err != nil || !m["una@s1"] {
		t.Errorf("merged = %v, %v", m, err)
	}
}

// An encargo whose branch waited too long says so, from the list as last
// seen; one that is current, not behind or from a fork does not. A list too
// old says nothing, and a forja that breaks does not take the platform down.
func TestAtrasos(t *testing.T) {
	c := nuevaCola(t, "atrasos", "una")
	n := 23
	base := &caminos.Fork{SHA: "m1", Behind: &n}
	pon := func(at time.Time) {
		c.p.abiertas.mu.Lock()
		defer c.p.abiertas.mu.Unlock()
		c.p.abiertas.byApp = map[int64]abiertasEntry{c.app.ID: {at: at, a: &abiertas.Abiertas{Ramas: []abiertas.Rama{
			{Name: "a", Encargo: 1, State: abiertas.Old, Days: 8, Behind: true, Base: base},
			{Name: "b", Encargo: 2, State: abiertas.Fresh, Days: 1, Behind: true, Base: base},
			{Name: "c", Encargo: 3, State: abiertas.Old, Days: 9, Base: base},
			{Name: "d", Encargo: 4, State: abiertas.Old, Days: 9, Behind: true, Fork: true, Base: base},
		}}}}
	}
	pon(time.Now())
	got := c.p.Atrasos(c.ctx, c.app)
	if a := got[1]; len(got) != 1 || a.Rama != "a" || a.Dias != 8 || *a.Behind != 23 || !a.Vieja {
		t.Errorf("late = %+v", got)
	}
	c.p.Forja = nil // asking it panics
	pon(time.Now().Add(-time.Hour))
	if got := c.p.Atrasos(c.ctx, c.app); len(got) != 0 {
		t.Errorf("from an old list = %+v", got)
	}
	for range 100 {
		c.p.abiertas.mu.Lock()
		doing := c.p.abiertas.doing[c.app.ID]
		c.p.abiertas.mu.Unlock()
		if !doing {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("the list behind never ended")
}
