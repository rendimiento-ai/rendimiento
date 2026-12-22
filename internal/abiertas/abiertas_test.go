package abiertas

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/caminos"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
)

// fake is a forja with branches, pull requests and merge bases.
type fake struct {
	branches  []forja.Branch
	pulls     []forja.Change
	bases     map[string]caminos.Fork // by head SHA
	mergeable map[int]*bool
	pullsErr  error
	baseErr   map[string]error
}

func (f *fake) Branches(context.Context) ([]forja.Branch, error) { return f.branches, nil }
func (f *fake) BranchSHA(context.Context, string) (string, error) {
	return "", errors.New("not listed")
}
func (f *fake) OpenPulls(context.Context) ([]forja.Change, error) { return f.pulls, f.pullsErr }
func (f *fake) MergeBase(_ context.Context, _, head string) (caminos.Fork, error) {
	if err := f.baseErr[head]; err != nil {
		return caminos.Fork{}, err
	}
	return f.bases[head], nil
}
func (f *fake) Mergeable(_ context.Context, n int, _, _ string) (*bool, error) {
	return f.mergeable[n], nil
}

func branch(name, sha string) forja.Branch {
	var b forja.Branch
	b.Name, b.Commit.SHA = name, sha
	return b
}

func pull(n int, ref, sha, repo, login string, at time.Time) forja.Change {
	var p forja.Change
	p.Number, p.State, p.CreatedAt = n, "open", at
	p.Head.Ref, p.Head.SHA, p.Head.Repo.FullName = ref, sha, repo
	p.Base.Ref = "main"
	p.User.Login = login
	return p
}

func yes(b bool) *bool { return &b }

func TestBuild(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	f := &fake{
		branches: []forja.Branch{
			branch("main", "m9"),
			branch("vieja-y-verde", "a1"),  // 16 days, a PR, main moved since
			branch("ya-integrada", "b1"),   // all of it in main: left out
			branch("renovate/pg-17", "c1"), // 41 days, conflicts: dormant
			branch("al-dia", "d1"),         // no PR, left from main's head
		},
		pulls: []forja.Change{
			pull(367, "vieja-y-verde", "a1", "org/app", "persona", now.Add(-20*day)),
			pull(350, "renovate/pg-17", "c1", "org/app", "renovate[bot]", now.Add(-50*day)),
			pull(400, "de-un-fork", "f1", "alguien/app", "alguien", now.Add(-2*day)),
		},
		bases: map[string]caminos.Fork{
			"a1": {SHA: "m5", At: now.Add(-20 * day)},
			"b1": {SHA: "b1", At: now.Add(-3 * day)},
			"c1": {SHA: "m1", At: now.Add(-60 * day)},
			"d1": {SHA: "m9", At: now.Add(-1 * day)},
			"f1": {SHA: "m8", At: now.Add(-2 * day)},
		},
		mergeable: map[int]*bool{367: yes(true), 350: yes(false)},
	}
	got, err := Build(context.Background(), f, Input{
		Repo:          "org/app",
		DefaultBranch: "main",
		LastRuns: map[string]Run{
			"vieja-y-verde":  {ID: 2131, Status: "succeeded", At: now.Add(-16 * day)},
			"renovate/pg-17": {ID: 1874, Status: "failed", Failed: []string{"platform:test"}, At: now.Add(-41 * day)},
			"al-dia":         {ID: 2206, Status: "succeeded", At: now.Add(-6 * time.Hour)},
		},
		Encargo: func(b string) int64 {
			if b == "vieja-y-verde" {
				return 59
			}
			return 0
		},
		Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Partial {
		t.Error("partial with every answer")
	}
	var names []string
	for _, r := range got.Ramas {
		names = append(names, r.Name)
	}
	// The longest still first; the branch already in main is left out.
	want := []string{"renovate/pg-17", "vieja-y-verde", "de-un-fork", "al-dia"}
	if len(names) != len(want) {
		t.Fatalf("ramas %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("ramas %v, want %v", names, want)
		}
	}
	by := map[string]Rama{}
	for _, r := range got.Ramas {
		by[r.Name] = r
	}
	if r := by["renovate/pg-17"]; !r.Renovate || !r.Dormant || r.Conflicts == nil || !*r.Conflicts || r.Run == nil || r.Run.ID != 1874 || !r.Behind {
		t.Errorf("renovate/pg-17: %+v", r)
	}
	if r := by["vieja-y-verde"]; r.PR != 367 || r.Encargo != 59 || r.Dormant || r.Conflicts == nil || *r.Conflicts || !r.Behind || !r.Moved.Equal(now.Add(-16*day)) {
		t.Errorf("vieja-y-verde: %+v", r)
	}
	if r := by["de-un-fork"]; !r.Fork || r.PR != 400 || r.Conflicts != nil {
		t.Errorf("de-un-fork: %+v", r)
	}
	if r := by["al-dia"]; r.Behind || r.PR != 0 || r.Renovate {
		t.Errorf("al-dia: %+v", r)
	}
}

// A question that fails leaves that answer out and says the list is
// partial; the branch still shows.
func TestBuildPartial(t *testing.T) {
	now := time.Now()
	f := &fake{
		branches: []forja.Branch{branch("main", "m1"), branch("x", "x1")},
		pullsErr: errors.New("rate limited"),
		baseErr:  map[string]error{"x1": errors.New("timeout")},
	}
	got, err := Build(context.Background(), f, Input{Repo: "org/app", DefaultBranch: "main", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Partial || len(got.Ramas) != 1 || got.Ramas[0].Name != "x" || got.Ramas[0].Base != nil {
		t.Fatalf("got %+v", got)
	}
}

// How long each branch has been open, what the list says of it, and which
// branches are not a person's to move (Ruta 363).
func TestEdades(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	ago := func(days int) time.Time { return now.Add(-time.Duration(days)*24*time.Hour - time.Hour) }
	n := 40
	behind := caminos.Fork{SHA: "m1", At: ago(20), Behind: &n}
	current := caminos.Fork{SHA: "m9", At: ago(0)}
	f := &fake{
		branches: []forja.Branch{
			branch("main", "m9"), branch("nueva", "a1"), branch("quedando", "a2"), branch("quieta", "a3"), branch("vieja", "a4"),
			branch("vieja-al-dia", "a5"), branch("sin-fecha", "a6"), branch("de-agente", "a7"), branch("dependabot/npm/x", "a8"),
			branch("aplastada", "a9"), branch("reusada", "b1"), branch("rendimiento-integracion/7-0123456789abcdef", "b2"),
		},
		bases: map[string]caminos.Fork{"a1": behind, "a2": behind, "a3": current, "a4": behind, "a5": current, "a6": behind, "a7": behind, "a8": behind, "a9": behind, "b1": behind, "b2": behind},
		pulls: []forja.Change{pull(5, "vieja", "a4", "org/app", "persona", ago(9))},
	}
	last := map[string]Run{}
	for _, b := range f.branches {
		last[b.Name] = Run{ID: 1, SHA: b.Commit.SHA, Status: "succeeded", At: ago(0)}
	}
	got, err := Build(context.Background(), f, Input{
		Repo: "org/app", DefaultBranch: "main", LastRuns: last, Now: now,
		Since: map[string]time.Time{
			"nueva": ago(1), "quedando": ago(2), "quieta": ago(6), "vieja": ago(3), "vieja-al-dia": ago(7), "de-agente": ago(8),
			"dependabot/npm/x": ago(9), "aplastada": ago(9), "reusada": ago(1),
		},
		Merged: func(b, sha string) bool { return b == "aplastada" && sha == "a9" || b == "reusada" && sha == "otro" },
		Agent:  func(b string) bool { return b == "de-agente" },
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct {
		state string
		days  int
		bring bool
	}{
		"nueva": {Fresh, 1, true}, "quedando": {Falling, 2, true}, "quieta": {Fresh, 6, false},
		"vieja":        {Old, 9, true}, // its pull request came before its first run
		"vieja-al-dia": {Old, 7, false}, "sin-fecha": {"", 0, true}, "de-agente": {Old, 8, false},
		"dependabot/npm/x": {Old, 9, false}, "reusada": {Fresh, 1, true},
	}
	if len(got.Ramas) != len(want) {
		t.Errorf("%d branches, want %d: %+v", len(got.Ramas), len(want), got.Ramas)
	}
	for _, r := range got.Ramas {
		w, ok := want[r.Name]
		if !ok || r.State != w.state || r.Days != w.days || r.Bring != w.bring {
			t.Errorf("%s = %q, %d days, bring %v; want %+v (listed: %v)", r.Name, r.State, r.Days, r.Bring, w, ok)
		}
		if r.Name == "quedando" && (r.Base.Behind == nil || *r.Base.Behind != 40) {
			t.Errorf("how far main moved on = %v", r.Base.Behind)
		}
		if r.Renovate != (r.Name == "dependabot/npm/x") {
			t.Errorf("%s: dependencies = %v", r.Name, r.Renovate)
		}
	}
}
