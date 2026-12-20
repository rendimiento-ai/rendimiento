package platform

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/events"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/pgprueba"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// A branch that conflicts with main, brings it in and is merged, on a forja
// with a history: the app's numbers say one conflict and where, two runs,
// one of them for bringing main in, and the merge.
func TestVueltasDeUnaRama(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, pgprueba.Base(t, migrarStore))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	git := &forjaGit{fakeGitHub: &fakeGitHub{}, commits: map[string]commitGit{}, heads: map[string]string{}}
	p := &Platform{Store: st, Forja: git, Hub: events.NewHub(), Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	app := &store.App{Name: "vueltas-rama", Repo: "example/vueltas-rama", DefaultBranch: "main", AutoMerge: true, MergeAny: true}
	if err := st.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	git.commit("m0", "", map[string]string{"a.go": "uno\n", "b.go": "b\n"})
	git.commit("r1", "m0", map[string]string{"a.go": "dos\n"})
	git.commit("m1", "m0", map[string]string{"a.go": "tres\n", "b.go": "c\n"})
	git.point("main", "m1")
	git.point("f/dos", "r1")

	corre := func(sha string) *store.Run {
		t.Helper()
		r := &store.Run{AppID: app.ID, Branch: "f/dos", SHA: sha, Event: "branch"}
		if err := st.CreateRun(ctx, r, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := st.ClaimRun(ctx, nil); err != nil {
			t.Fatal(err)
		}
		p.anotarBase(ctx, app, r)
		if err := st.FinishRun(ctx, r.ID, store.RunSucceeded, ""); err != nil {
			t.Fatal(err)
		}
		if r, err = st.GetRun(ctx, r.ID); err != nil {
			t.Fatal(err)
		}
		return r
	}
	r1 := corre("r1")
	no := false
	pr := forja.Change{Number: 1, State: "open", Mergeable: &no}
	pr.Base.Ref, pr.Head.Ref, pr.Head.SHA = "main", "f/dos", "r1"
	git.pulls = []forja.Change{pr}
	p.mergePull(ctx, app, r1, 1)
	if r1, _ = st.GetRun(ctx, r1.ID); r1.Merge != store.MergeConflict {
		t.Fatalf("the pull request = %q %s", r1.Merge, r1.Message)
	}

	git.commit("r2", "m1", map[string]string{"a.go": "dos y tres\n"}) // main is brought in
	git.point("f/dos", "r2")
	r2 := corre("r2")
	// Once merged, the forja would name the branch's own commit: it stays.
	git.point("main", "r2")
	p.anotarBase(ctx, app, r2)
	if b, err := st.RunBase(ctx, r2.ID); err != nil || b != "m1" {
		t.Fatalf("base = %q, %v", b, err)
	}
	p.PullMerged(ctx, app.Repo, "f/dos", "r2", time.Now())
	p.PullMerged(ctx, app.Repo, "f/dos", "r2", time.Now().Add(time.Second)) // told twice

	m, err := p.Vueltas(ctx, app, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	total := m.Total
	if total.Choques == nil || *total.Choques != 1 || len(m.Archivos) != 1 || m.Archivos[0].Archivo != "a.go" {
		t.Errorf("conflicts = %v in %+v", total.Choques, m.Archivos)
	}
	if total.Integradas == nil || *total.Integradas != 1 || total.Vueltas == nil || *total.Vueltas != 2 ||
		total.PorTraer == nil || *total.PorTraer != 1 || total.EsperaMin == nil {
		t.Errorf("the month = %+v", total)
	}
}
