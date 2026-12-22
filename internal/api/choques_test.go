package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/choques"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/platform"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// gitChoques is a forja with a history, for the merges of ready encargos:
// commits with their parent and files, and branches. The rest of
// forja.Repos is nil: a call to it fails the test loudly.
type gitChoques struct {
	forja.Repos
	mu      sync.Mutex
	commits map[string]commitChoques
	heads   map[string]string
}

type commitChoques struct {
	parent string
	files  map[string]string
}

func (g *gitChoques) commit(sha, parent string, change map[string]string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	files := map[string]string{}
	for k, v := range g.commits[parent].files {
		files[k] = v
	}
	for k, v := range change {
		files[k] = v
	}
	g.commits[sha] = commitChoques{parent: parent, files: files}
}

func (g *gitChoques) OpenPulls(context.Context, int64, string) ([]forja.Change, error) {
	return nil, nil
}

func (g *gitChoques) point(branch, sha string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.heads[branch] = sha
}

func (g *gitChoques) base(a, b string) string {
	seen := map[string]bool{}
	for c := a; c != ""; c = g.commits[c].parent {
		seen[c] = true
	}
	for c := b; c != ""; c = g.commits[c].parent {
		if seen[c] {
			return c
		}
	}
	return ""
}

func (g *gitChoques) MergeBase(_ context.Context, _ int64, _, a, b string) (string, time.Time, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.base(a, b), time.Time{}, nil
}

func (g *gitChoques) ChangedFiles(_ context.Context, _ int64, _, base, head string) ([]string, bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	from, to := g.commits[g.base(base, head)].files, g.commits[head].files
	var out []string
	for k, v := range to {
		if old, ok := from[k]; !ok || old != v {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out, true, nil
}

func (g *gitChoques) FileAt(_ context.Context, _ int64, _, path, ref string) ([]byte, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if v, ok := g.commits[ref].files[path]; ok {
		return []byte(v), nil
	}
	return nil, fmt.Errorf("%s at %s: %w", path, ref, forja.ErrNotFound)
}

func (g *gitChoques) Branches(context.Context, int64, string) ([]forja.Branch, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []forja.Branch
	for name, sha := range g.heads {
		b := forja.Branch{Name: name}
		b.Commit.SHA = sha
		out = append(out, b)
	}
	return out, nil
}

func (g *gitChoques) RecentPullRequests(context.Context, int64, string) ([]forja.Change, error) {
	return nil, nil
}

// The ready encargos' merges, as the page reads them: the app's map with
// the order, each delivered encargo's row in the list, and asking the agent
// of one that conflicts with main to update its branch (a collaborator's
// comment on it; not for one that goes in cleanly, nor for a guest).
func TestChoquesEnLaPagina(t *testing.T) {
	e := newEnv(t, false)
	ctx := context.Background()
	git := &gitChoques{commits: map[string]commitChoques{}, heads: map[string]string{}}
	e.s.Platform.Forja = git
	sp := &spec.Spec{}
	sp.Default()
	app := &store.App{Name: "choquesapi", Repo: "o/choquesapi", DefaultBranch: "main", Spec: *sp}
	if err := e.store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := e.store.SetMember(ctx, store.DefaultOrg, "invitada-ch", store.MemberGuest, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	admin, guest := e.session(t, "p0dxD"), e.session(t, "invitada-ch")
	key, _ := e.store.SystemKey(ctx, store.DefaultOrg, "agente de código")
	cg, _ := e.store.TakeCargo(ctx, key.ID, "choques")
	git.commit("m0", "", map[string]string{"cart.go": "a\nb\nc\n", "README.md": "hola\n"})
	git.point("main", "m0")
	var ids []int64
	for i, change := range []map[string]string{{"cart.go": "a\nuno\nc\n"}, {"cart.go": "a\ndos\nc\n"}} {
		enc, err := e.store.CreateEncargo(ctx, store.Encargo{Title: fmt.Sprintf("Carrito %d", i), App: app.Name, CreatedBy: "p0dxD"})
		if err != nil {
			t.Fatal(err)
		}
		sha := fmt.Sprintf("r%d", i)
		git.commit(sha, "m0", change)
		git.point(store.RamaDeEncargo(enc), sha)
		if _, err := e.store.TakeEncargo(ctx, enc.ID, key.ID, cg.ID, "agente de código"); err != nil {
			t.Fatal(err)
		}
		if _, err := e.store.DeliverEncargo(ctx, enc.ID, key.ID, "agente de código", "listo", nil); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, enc.ID)
	}

	mapa := func() choques.Mapa {
		t.Helper()
		var m choques.Mapa
		for range 50 {
			r, body := e.do(t, "GET", "/api/apps/choquesapi/choques", "", guest, nil)
			if r.StatusCode != http.StatusOK || json.Unmarshal([]byte(body), &m) != nil {
				t.Fatalf("map: %d %s", r.StatusCode, body)
			}
			if m.Complete {
				return m
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("never complete: %+v", m)
		return m
	}
	m := mapa()
	if !slices.Equal(m.Order(), ids) || m.Probado == nil {
		t.Fatalf("order %v (%+v)", m.Order(), m)
	}
	for i, id := range ids {
		c, _ := m.Of(id)
		if len(c.Con) != 1 || c.Con[0].Encargo != ids[1-i] || !slices.Equal(c.Con[0].Files, []string{"cart.go"}) || len(c.Main) != 0 {
			t.Fatalf("encargo %d: %+v", id, c)
		}
	}
	if c, _ := m.Of(ids[1]); !slices.Equal(c.Despues, []int64{ids[0]}) {
		t.Fatalf("the second after the first: %+v", c)
	}

	// Each delivered row in the list says it too.
	r, body := e.do(t, "GET", "/api/encargos?entregas=1", "", guest, nil)
	var list []EncargoEnLista
	if r.StatusCode != http.StatusOK || json.Unmarshal([]byte(body), &list) != nil {
		t.Fatalf("list: %d %s", r.StatusCode, body)
	}
	for _, x := range list {
		if slices.Contains(ids, x.ID) && (x.Delivery == nil || x.Delivery.Choques == nil || len(x.Delivery.Choques.Con) != 1) {
			t.Fatalf("row %d: %+v", x.ID, x.Delivery)
		}
	}

	// And so does an encargo's own page; without asking, it does not carry it.
	var una EncargoEnLista
	if r, body = e.do(t, "GET", fmt.Sprintf("/api/encargos/%d?entregas=1", ids[0]), "", guest, nil); r.StatusCode != http.StatusOK || json.Unmarshal([]byte(body), &una) != nil ||
		una.ID != ids[0] || len(una.Log) == 0 || una.Delivery == nil || una.Delivery.Choques == nil || len(una.Delivery.Choques.Con) != 1 {
		t.Fatalf("its page: %d %s", r.StatusCode, body)
	}
	if r, body = e.do(t, "GET", fmt.Sprintf("/api/encargos/%d", ids[0]), "", guest, nil); r.StatusCode != http.StatusOK || strings.Contains(body, `"delivery"`) {
		t.Fatalf("without its delivery: %d %s", r.StatusCode, body)
	}

	// Goes into main cleanly: nothing to ask; a guest may not ask.
	if r, body := e.do(t, "POST", fmt.Sprintf("/api/encargos/%d/actualizar", ids[1]), "", admin, nil); r.StatusCode != http.StatusConflict {
		t.Fatalf("asked a clean one: %d %s", r.StatusCode, body)
	}

	// The first is merged (squashed) and reviewed: the second conflicts
	// with main since then, and its agent is asked to update it.
	git.commit("m1", "m0", map[string]string{"cart.go": "a\nuno\nc\n"})
	git.point("main", "m1")
	if _, err := e.s.Platform.HandlePush(ctx, platform.PushEvent{Repo: "o/choquesapi", Branch: "main", SHA: "m1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.ReviewEncargo(ctx, ids[0], "p0dxD", true, ""); err != nil {
		t.Fatal(err)
	}
	var c choques.Encargo
	for range 50 {
		time.Sleep(time.Second / 5)
		if m = mapa(); len(m.Encargos) == 1 {
			c = m.Encargos[0]
			if len(c.Main) > 0 {
				break
			}
		}
	}
	if c.Encargo != ids[1] || !slices.Equal(c.Main, []string{"cart.go"}) || !slices.Equal(c.Desde, []int64{ids[0]}) ||
		len(m.Avances) != 1 || m.Avances[0].Encargo != ids[0] {
		t.Fatalf("after the merge %+v (%+v)", c, m.Avances)
	}
	if r, _ := e.do(t, "POST", fmt.Sprintf("/api/encargos/%d/actualizar", ids[1]), "", guest, nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("a guest asked: %d", r.StatusCode)
	}
	r, body = e.do(t, "POST", fmt.Sprintf("/api/encargos/%d/actualizar", ids[1]), "", admin, nil)
	var com store.Comentario
	if r.StatusCode != http.StatusCreated || json.Unmarshal([]byte(body), &com) != nil || com.EncargoID == nil || *com.EncargoID != ids[1] {
		t.Fatalf("asked: %d %s", r.StatusCode, body)
	}
	if m = mapa(); m.Encargos[0].Pedido == nil || m.Encargos[0].Pedido.Answered {
		t.Fatalf("after asking %+v", m.Encargos[0])
	}
}
