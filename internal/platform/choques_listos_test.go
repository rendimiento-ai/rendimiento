package platform

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/choques"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	gh "github.com/rendimiento-ai/rendimiento/internal/github"
	"github.com/rendimiento-ai/rendimiento/internal/pgprueba"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// forjaGit is a forja with a history: commits with their parent and their
// files, and branches pointing at them. It answers what choques.Merge asks
// as GitHub would (a merge base, a three-dot diff, a file at a commit),
// and counts the diffs it was asked for.
type forjaGit struct {
	*fakeGitHub
	mu      sync.Mutex
	commits map[string]commitGit
	heads   map[string]string
	diffs   int
}

type commitGit struct {
	parent string
	files  map[string]string
}

func (f *forjaGit) commit(sha, parent string, change map[string]string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	files := map[string]string{}
	for k, v := range f.commits[parent].files {
		files[k] = v
	}
	for k, v := range change {
		files[k] = v
	}
	f.commits[sha] = commitGit{parent: parent, files: files}
}

func (f *forjaGit) point(branch, sha string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.heads[branch] = sha
}

func (f *forjaGit) resolve(ref string) string {
	if sha, ok := f.heads[ref]; ok {
		return sha
	}
	return ref
}

func (f *forjaGit) base(a, b string) string {
	seen := map[string]bool{}
	for c := a; c != ""; c = f.commits[c].parent {
		seen[c] = true
	}
	for c := b; c != ""; c = f.commits[c].parent {
		if seen[c] {
			return c
		}
	}
	return ""
}

func (f *forjaGit) MergeBase(_ context.Context, _ int64, _, a, b string) (string, time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.base(f.resolve(a), f.resolve(b)), time.Time{}, nil
}

func (f *forjaGit) ChangedFiles(_ context.Context, _ int64, _, base, head string) ([]string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.diffs++
	head = f.resolve(head)
	from, to := f.commits[f.base(f.resolve(base), head)].files, f.commits[head].files
	var out []string
	for k, v := range to {
		if old, ok := from[k]; !ok || old != v {
			out = append(out, k)
		}
	}
	for k := range from {
		if _, ok := to[k]; !ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out, true, nil
}

func (f *forjaGit) FileAt(_ context.Context, _ int64, _, path, ref string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.commits[f.resolve(ref)]
	if !ok {
		return nil, &gh.APIError{Status: 404}
	}
	v, ok := c.files[path]
	if !ok {
		return nil, &gh.APIError{Status: 404}
	}
	return []byte(v), nil
}

func (f *forjaGit) Branches(context.Context, int64, string) ([]forja.Branch, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []forja.Branch
	for name, sha := range f.heads {
		b := forja.Branch{Name: name}
		b.Commit.SHA = sha
		out = append(out, b)
	}
	return out, nil
}

func (f *forjaGit) BranchSHA(_ context.Context, _ int64, _, branch string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if sha, ok := f.heads[branch]; ok {
		return sha, nil
	}
	return "", &gh.APIError{Status: 404}
}

func (f *forjaGit) diffsAsked() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.diffs
}

// Three ready encargos of an app, two of which change the same line: the
// map says the two conflict, in that file, and the third goes in cleanly
// and first. Their merges are kept: reading again asks the forja nothing.
// Once one of the two is merged (squashed into the default branch, and
// reviewed), the other conflicts with the default branch, and is last.
func TestChoquesListos(t *testing.T) {
	dsn := pgprueba.Base(t, migrarStore)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	st, err := store.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	git := &forjaGit{fakeGitHub: &fakeGitHub{}, commits: map[string]commitGit{}, heads: map[string]string{}}
	p := &Platform{Store: st, Forja: git, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	t.Cleanup(func() { waitChoques(p) })
	app := &store.App{Name: "choques", Repo: "p0dxD/choques", DefaultBranch: "main", InstallationID: 7}
	if err := st.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	key, _ := st.SystemKey(ctx, app.OrgID, "agente de código")
	cg, _ := st.TakeCargo(ctx, key.ID, "choques")
	var encs []store.Encargo
	for _, title := range []string{"Avisar por correo", "Avisar por mensaje", "Ordenar la lista"} {
		e, err := st.CreateEncargo(ctx, store.Encargo{Title: title, App: app.Name, CreatedBy: "p0dxD", OrgID: app.OrgID})
		if err != nil {
			t.Fatal(err)
		}
		encs = append(encs, e)
	}
	alert := "class AlertService {\n  void send() {\n    log(\"alert\");\n  }\n}\n"
	git.commit("m0", "", map[string]string{"AlertService.java": alert, "List.java": "class List {}\n"})
	git.commit("r1", "m0", map[string]string{"AlertService.java": "class AlertService {\n  void send() {\n    mail(\"alert\");\n  }\n}\n"})
	git.commit("r2", "m0", map[string]string{"AlertService.java": "class AlertService {\n  void send() {\n    sms(\"alert\");\n  }\n}\n"})
	git.commit("r3", "m0", map[string]string{"List.java": "class List { void sort() {} }\n"})
	git.point("main", "m0")
	branches := []string{
		"feature/correo",                // named by a link
		store.RamaDeEncargo(encs[1]),    // the encargo's own
		"feature/encargo-ordenar-lista", // named by a link
	}
	links := [][]string{
		{"https://github.com/p0dxD/choques/pull/new/feature/correo"},
		nil,
		{"https://github.com/p0dxD/choques/tree/feature/encargo-ordenar-lista", "https://github.com/p0dxD/choques/pull/12"},
	}
	for i, e := range encs {
		git.point(branches[i], []string{"r1", "r2", "r3"}[i])
		if _, err := st.TakeEncargo(ctx, e.ID, key.ID, cg.ID, "agente de código"); err != nil {
			t.Fatal(err)
		}
		d, err := st.DeliverEncargo(ctx, e.ID, key.ID, "agente de código", "listo", links[i])
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := RamaEntregada(d); b != branches[i] {
			t.Fatalf("encargo %d on %q, want %q", e.ID, b, branches[i])
		}
	}
	if _, pull := RamaEntregada(store.Encargo{Links: links[2]}); pull != 12 {
		t.Fatalf("pull %d", pull)
	}
	e1, e2, e3 := encs[0].ID, encs[1].ID, encs[2].ID

	// Not waiting: what is known (nothing), and it is worked out meanwhile.
	m, err := p.Choques(ctx, app, 0)
	if err != nil || m.Complete || len(m.Encargos) != 3 {
		t.Fatalf("at once %+v (%v)", m, err)
	}
	m, err = p.Choques(ctx, app, 10*time.Second)
	if err != nil || !m.Complete {
		t.Fatalf("waiting %+v (%v)", m, err)
	}
	if !slices.Equal(m.Order(), []int64{e3, e1, e2}) {
		t.Fatalf("order %v, want %v", m.Order(), []int64{e3, e1, e2})
	}
	if c, _ := m.Of(e3); !c.Clean || c.Turn != 1 || c.Of != 3 {
		t.Fatalf("the clean one %+v", c)
	}
	for _, x := range [][2]int64{{e1, e2}, {e2, e1}} {
		c, _ := m.Of(x[0])
		if len(c.Main) != 0 || len(c.Con) != 1 || c.Con[0].Encargo != x[1] || !slices.Equal(c.Con[0].Files, []string{"AlertService.java"}) {
			t.Fatalf("encargo %d %+v, want it to conflict with %d in AlertService.java", x[0], c, x[1])
		}
	}
	asked := git.diffsAsked()
	if again, _ := p.Choques(ctx, app, time.Second); !slices.Equal(again.Order(), m.Order()) || git.diffsAsked() != asked {
		t.Fatalf("read again: asked the forja %d more times", git.diffsAsked()-asked)
	}

	// The first is merged, squashed: its branch stays, its commit is not in
	// the default branch, and the encargo is reviewed.
	git.commit("m1", "m0", map[string]string{"AlertService.java": git.commits["r1"].files["AlertService.java"]})
	git.point("main", "m1")
	if _, err := st.ReviewEncargo(ctx, e1, "p0dxD", true, ""); err != nil {
		t.Fatal(err)
	}
	p.choquesPushed(ctx, app, "main")
	deadline := time.Now().Add(10 * time.Second)
	for {
		m, err = p.Choques(ctx, app, 5*time.Second)
		if c, _ := m.Of(e2); err == nil && m.Complete && len(c.Main) > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !slices.Equal(m.Order(), []int64{e3, e2}) {
		t.Fatalf("after the merge, order %v", m.Order())
	}
	if c, _ := m.Of(e2); !slices.Equal(c.Main, []string{"AlertService.java"}) || len(c.Con) != 0 || c.Clean || c.Turn != 2 ||
		!slices.Equal(c.Desde, []int64{e1}) || c.Pedido != nil {
		t.Fatalf("after the merge %+v, want it to conflict with main since %d", c, e1)
	}
	if len(m.Avances) != 1 || m.Avances[0].Encargo != e1 || !slices.Equal(m.Avances[0].Ramas, []int64{e2}) || m.Probado == nil {
		t.Fatalf("avances %+v, probado %v", m.Avances, m.Probado)
	}

	// In the integration queue, nobody is asked: the queue makes the merge.
	q, err := st.QueueIntegrationToMerge(ctx, app.ID, 11, branches[1], strings.Repeat("e", 40), "p0dxD")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.PedirActualizar(ctx, app, encs[1], "p0dxD"); !errors.Is(err, ErrEnCola) {
		t.Fatalf("asked one in the queue: %v", err)
	}
	if _, err := st.CloseIntegration(ctx, q, "superseded"); err != nil {
		t.Fatal(err)
	}

	// Its agent is asked to update it: a comment that says where it
	// conflicts, and the map says it was asked. One that goes in clean is
	// not asked.
	if _, err := p.PedirActualizar(ctx, app, encs[2], "p0dxD"); !errors.Is(err, ErrNoChoca) {
		t.Fatalf("asked the clean one: %v", err)
	}
	c, err := p.PedirActualizar(ctx, app, encs[1], "p0dxD")
	if err != nil || c.Author != "p0dxD" || !strings.Contains(c.Body, "AlertService.java") || !strings.Contains(c.Body, branches[1]) {
		t.Fatalf("asked %+v (%v)", c, err)
	}
	if m, _ := p.Choques(ctx, app, time.Second); m.Encargos[1].Pedido == nil || m.Encargos[1].Pedido.Answered {
		t.Fatalf("after asking %+v", m.Encargos[1])
	}

	// A branch merged by a pull request on the forja (not yet reviewed
	// here) is in already, and leaves the map.
	merged := time.Now()
	pr := forja.Change{Number: 12, State: "closed", MergedAt: &merged}
	pr.Head.Ref, pr.Base.Ref = branches[2], "main"
	git.fakeGitHub.mu.Lock()
	git.fakeGitHub.recent = []forja.Change{pr}
	git.fakeGitHub.mu.Unlock()
	p.branchPullsCache.mu.Lock()
	p.branchPullsCache.byApp = nil
	p.branchPullsCache.mu.Unlock()
	if m, _ := p.Choques(ctx, app, time.Second); !slices.Equal(m.Order(), []int64{e2}) {
		t.Fatalf("with a merged pull request, order %v", m.Order())
	}
}

// What merging two commits gives, without the forja: each pair the map
// needs once, in one order.
func TestChoquesPares(t *testing.T) {
	ramas := []choques.Rama{{Encargo: 1, SHA: "b"}, {Encargo: 2, SHA: "a"}, {Encargo: 3, SHA: "a"}}
	got := choquesPares("m", ramas)
	want := [][2]string{{"b", "m"}, {"a", "b"}, {"a", "m"}}
	if !slices.Equal(got, want) {
		t.Fatalf("pairs %v, want %v", got, want)
	}
}

// waitChoques waits for the rounds going to end, before the test's
// database goes.
func waitChoques(p *Platform) {
	for range 100 {
		p.choques.mu.Lock()
		n := len(p.choques.running)
		p.choques.mu.Unlock()
		if n == 0 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}
