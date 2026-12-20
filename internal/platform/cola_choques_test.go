package platform

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	gh "github.com/rendimiento-ai/rendimiento/internal/github"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// gitTextos is gitFalso with files in its commits, and a merge that
// conflicts, a little more readily than git's, when both sides changed the
// same file.
type gitTextos struct {
	*gitFalso
	textos   map[string]map[string]string // commit → its files
	mensajes map[string]string            // the commits rendimiento made on a branch → their message
}

func (g *gitTextos) con(tree map[string]string, parents ...string) string {
	sha := g.commit(map[string]bool{"inicio": true}, parents...)
	g.textos[sha] = tree
	return sha
}

func (g *gitTextos) antes(sha string) map[string]bool {
	seen, left := map[string]bool{}, []string{sha}
	for len(left) > 0 {
		s := left[0]
		left = left[1:]
		if !seen[s] {
			seen[s] = true
			left = append(left, g.parents[s]...)
		}
	}
	return seen
}

// base is the merge base: the common ancestor no other common one has behind.
func (g *gitTextos) base(a, b string) string {
	de, best := g.antes(a), ""
	for s := range g.antes(b) {
		if de[s] && (best == "" || g.antes(s)[best]) {
			best = s
		}
	}
	return best
}

func (g *gitTextos) merge(a, b string) (map[string]string, bool) {
	base, ta, tb := g.textos[g.base(a, b)], g.textos[a], g.textos[b]
	out := maps.Clone(ta)
	for f, v := range tb {
		switch {
		case v == base[f] || v == ta[f]:
		case ta[f] == base[f]:
			out[f] = v
		default:
			return nil, false
		}
	}
	return out, true
}

func (g *gitTextos) MergeBase(_ context.Context, _ int64, _, a, b string) (string, time.Time, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.base(a, b), time.Time{}, nil
}

func (g *gitTextos) ChangedFiles(_ context.Context, _ int64, _, a, b string) ([]string, bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []string
	from := g.textos[g.base(a, b)]
	for f, v := range g.textos[b] {
		if from[f] != v {
			out = append(out, f)
		}
	}
	slices.Sort(out)
	return out, true, nil
}

func (g *gitTextos) FileAt(_ context.Context, _ int64, _, path, ref string) ([]byte, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if sha, ok := g.refs[ref]; ok {
		ref = sha
	}
	v, ok := g.textos[ref][path]
	if !ok {
		return nil, &gh.APIError{Status: 404}
	}
	return []byte(v), nil
}

func (g *gitTextos) TreeSHA(_ context.Context, _ int64, _, sha string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return fmt.Sprint(g.textos[sha]), nil // fmt prints a map in order
}

func (g *gitTextos) CreateIntegrationCandidate(_ context.Context, _ int64, _, branch, base, head string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	tree, ok := g.merge(base, head)
	if !ok {
		return "", forja.ErrConflict
	}
	g.refs[branch] = g.con(tree, base, head)
	return g.refs[branch], nil
}

func (g *gitTextos) CommitMerge(_ context.Context, _ int64, _, branch, head, other, msg string, files map[string][]byte, remove []string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.refs[branch] != head {
		return "", forja.ErrConflict
	}
	tree := maps.Clone(g.textos[head])
	for f, b := range files {
		tree[f] = string(b)
	}
	for _, f := range remove {
		delete(tree, f)
	}
	sha := g.con(tree, head, other)
	g.refs[branch], g.mensajes[sha] = sha, msg
	for i := range g.pulls {
		if g.pulls[i].Head.Ref == branch {
			g.pulls[i].Head.SHA = sha
		}
	}
	return sha, nil
}

func (g *gitTextos) MergePull(_ context.Context, _ int64, _ string, number int, sha string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	for i, pr := range g.pulls {
		if pr.Number != number {
			continue
		}
		tree, ok := g.merge(g.refs["main"], sha)
		if !ok || pr.Head.SHA != sha {
			return forja.ErrConflict
		}
		g.refs["main"] = g.con(tree, g.refs["main"], sha)
		g.merged = append(g.merged, number)
		g.pulls = append(g.pulls[:i], g.pulls[i+1:]...)
		return nil
	}
	return forja.ErrNotFound
}

// Encargo 185's «how to know it is done»: once the first branch is in, one
// conflicts where both only added lines, one where only the syntax merge
// can, and one for real. The first two end in main, tested again whole on
// their branch and on top of main; the third goes to the agent with its
// files, and the queue does not stop for it.
func TestColaResuelveChoques(t *testing.T) {
	c := nuevaCola(t, "cola-choques", "primera", "lineas", "sintaxis", "de-verdad", "aparte")
	g := &gitTextos{gitFalso: c.g, textos: map[string]map[string]string{}, mensajes: map[string]string{}}
	var log bytes.Buffer
	c.p.Forja, c.p.Log = g, slog.New(slog.NewTextHandler(&log, nil))
	inicio := map[string]string{
		spec.FileName: "tasks:\n  - name: check\n    image: alpine:3\n    command: echo checked\n",
		"menu.yml":    "menu:\n  - inicio\n", "es.go": mapaBase, "precio.go": "package a\n\nvar precio = 1\n", "otro.md": "otro\n",
	}
	cambia := func(files ...string) map[string]string {
		tree := maps.Clone(inicio)
		for i := 0; i < len(files); i += 2 {
			tree[files[i]] = files[i+1]
		}
		return tree
	}
	g.textos[g.refs["main"]] = inicio
	for b, tree := range map[string]map[string]string{
		"primera":   cambia("menu.yml", "menu:\n  - inicio\n  - cola\n", "es.go", conClave("the integration queue", "la cola"), "precio.go", "package a\n\nvar precio = 2\n"),
		"lineas":    cambia("menu.yml", "menu:\n  - inicio\n  - choques\n"),
		"sintaxis":  cambia("es.go", conClave("the branch", "la rama")),
		"de-verdad": cambia("precio.go", "package a\n\nvar precio = 3\n"),
		"aparte":    cambia("otro.md", "otro\nmás\n"),
	} {
		g.textos[g.refs[b]] = tree
	}
	juntos := strings.Replace(mapaBase, "\t\"zeta\"", "\t\"the branch\": \"la rama\",\n\t\"the integration queue\": \"la cola\",\n\t\"zeta\"", 1)
	if bin, err := exec.LookPath("mergiraf"); err == nil {
		c.p.Sintaxis = ConMergiraf(bin)
	} else {
		// In its place: what it gives for the map (TestRevisarSintaxis).
		c.p.Sintaxis = func(_ context.Context, path string, base, ours, theirs []byte) ([]byte, bool) {
			if path != "es.go" {
				return nil, false
			}
			return revisarSintaxis(".go", base, ours, theirs, []byte(juntos))
		}
	}

	probadas := map[string]int{} // branch → the runs of its own commits after the first
	for range 14 {
		c.tick()
		open, err := c.db.OpenIntegrations(c.ctx, c.app.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range open {
			if e.RunID != 0 && c.status(e.RunID) == string(store.RunQueued) {
				c.ci(e.Branch)
			}
		}
		for _, b := range []string{"lineas", "sintaxis", "de-verdad"} {
			r, err := c.db.LastRunOf(c.ctx, c.app.ID, b)
			if err != nil {
				t.Fatal(err)
			}
			if r.Status != store.RunQueued {
				continue
			}
			probadas[b]++
			if r.ApprovedBy != "ana" {
				t.Fatalf("%s's resolved commit lost the yes: %+v", b, r)
			}
			if err := c.db.FinishRun(c.ctx, r.ID, store.RunSucceeded, ""); err != nil {
				t.Fatal(err)
			}
		}
	}
	slices.Sort(g.merged)
	if !slices.Equal(g.merged, []int{1, 2, 3, 5}) {
		t.Fatalf("merged = %v\n%s", g.merged, log.String())
	}
	main := g.textos[g.refs["main"]]
	if main["menu.yml"] != "menu:\n  - inicio\n  - cola\n  - choques\n" || main["precio.go"] != "package a\n\nvar precio = 2\n" || main["otro.md"] != "otro\nmás\n" {
		t.Fatalf("main = %q", main)
	}
	if m := main["es.go"]; !conGofmt([]byte(m)) || !strings.Contains(m, "the branch") || !strings.Contains(m, "the integration queue") {
		t.Fatalf("the map in main =\n%s", m)
	}
	if probadas["lineas"] != 1 || probadas["sintaxis"] != 1 || probadas["de-verdad"] != 0 {
		t.Fatalf("tested again on their branch: %v", probadas)
	}

	// Each resolved one says how and where, on its run and in its commit.
	for b, want := range map[string][3]string{
		"lineas":   {store.MergeResolved, "added lines", "in:\n- menu.yml\n"},
		"sintaxis": {store.MergeResolved, "by its syntax", "by their syntax (Mergiraf) in:\n- es.go\n"},
	} {
		r, _ := c.db.GetRun(c.ctx, c.runs[b].ID)
		said := false
		for _, m := range g.mensajes {
			said = said || strings.Contains(m, "Merge main into "+b) && strings.Contains(m, want[2])
		}
		if r.Merge != want[0] || !strings.Contains(r.Message, want[1]) || !said {
			t.Errorf("%s: %q %q, commits %q", b, r.Merge, r.Message, g.mensajes)
		}
		if !strings.Contains(log.String(), "how="+b) {
			t.Errorf("%s was not told to choqueResuelto", b)
		}
	}
	if len(g.mensajes) != 2 {
		t.Errorf("%d commits on the branches: %q", len(g.mensajes), g.mensajes)
	}

	// The real one is an encargo about its run, with the files.
	r, _ := c.db.GetRun(c.ctx, c.runs["de-verdad"].ID)
	e, err := c.db.EncargoForRun(c.ctx, r.ID)
	if err != nil || e.Status != store.EncargoPending || store.RamaDeEncargo(e) != "de-verdad" || !strings.Contains(e.Body, "- precio.go") {
		t.Fatalf("its encargo = %+v, %v", e, err)
	}
	if r.Merge != store.MergeConflict || !strings.Contains(r.Message, "precio.go") || !strings.Contains(r.Message, fmt.Sprintf("encargo #%d", e.ID)) {
		t.Fatalf("its run = %q %q", r.Merge, r.Message)
	}

	// Its agent brings main in: a person approves it, and it goes in.
	sha, err := g.CommitMerge(c.ctx, 0, "", "de-verdad", g.refs["de-verdad"], g.refs["main"], "el agente", map[string][]byte{
		"precio.go": []byte("package a\n\nvar precio = 5\n"), "menu.yml": []byte(main["menu.yml"]), "es.go": []byte(main["es.go"]), "otro.md": []byte(main["otro.md"]),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	nuevo := &store.Run{AppID: c.app.ID, Branch: "de-verdad", SHA: sha, Event: "push"}
	if err := c.db.CreateRun(c.ctx, nuevo, nil); err != nil {
		t.Fatal(err)
	}
	_ = c.db.FinishRun(c.ctx, nuevo.ID, store.RunSucceeded, "")
	c.tick()
	if _, err := c.db.NextIntegrationCandidate(c.ctx, c.app.ID); err == nil {
		t.Fatal("it came back to the queue without a person's yes")
	}
	_ = c.db.ApproveRun(c.ctx, nuevo.ID, "ana")
	c.tick()
	c.ci("de-verdad")
	c.tick()
	if len(g.merged) != 5 || !strings.Contains(log.String(), "how=agente") {
		t.Fatalf("merged = %v\n%s", g.merged, log.String())
	}
}

// A conflict goes to the open encargo of its branch, not to a second one; a
// dependency update's is left to its tool, and an app without the queue
// merges as it did.
func TestEntregarChoque(t *testing.T) {
	c := nuevaCola(t, "cola-entrega", "renovate/x")
	enc, err := c.db.CreateEncargo(c.ctx, store.Encargo{Title: "Cambiar el precio", App: c.app.Name, CreatedBy: "ana", OrgID: c.app.OrgID})
	if err != nil {
		t.Fatal(err)
	}
	branch := store.RamaDeEncargo(enc)
	r := &store.Run{AppID: c.app.ID, Branch: branch, SHA: strings.Repeat("e", 40), Event: "push"}
	if err := c.db.CreateRun(c.ctx, r, nil); err != nil {
		t.Fatal(err)
	}
	if n := c.p.entregarChoque(c.ctx, c.app, r, 7, branch, []string{"precio.go"}); n != enc.ID {
		t.Fatalf("handed to %d, want %d", n, enc.ID)
	}
	if enc, _ = c.db.Encargo(c.ctx, enc.ID); !strings.Contains(enc.Body, "- precio.go") {
		t.Fatalf("it says %q", enc.Body)
	}
	if n := c.p.entregarChoque(c.ctx, c.app, c.runs["renovate/x"], 1, "renovate/x", nil); n != 0 {
		t.Fatalf("a dependency update was handed to %d", n)
	}
	c.app.IntegrationQueue = false
	if n := c.p.entregarChoque(c.ctx, c.app, r, 7, branch, nil); n != 0 {
		t.Fatalf("without the queue, handed to %d", n)
	}
}
