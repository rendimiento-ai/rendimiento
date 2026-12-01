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
