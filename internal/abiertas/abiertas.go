// Package abiertas lists what is still open in an app's repository, however
// old: every branch that is not in the default branch yet and every open
// pull request, each with its last run, whether the default branch moved
// since it left, whether it conflicts, its encargo and when it last moved.
//
// The Caminos tab draws only the last two weeks, so a branch that waited
// longer than that, green and ready, no longer showed anywhere (Ruta 263).
package abiertas

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/caminos"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
)

// DormantDays is how long a branch goes without moving before it is called
// dormant.
const DormantDays = 30

// parallel is how many questions are asked of the forja at once.
const parallel = 6

// Source answers Build from the app's forja.
type Source interface {
	// Branches lists the repository's branches.
	Branches(ctx context.Context) ([]forja.Branch, error)
	// BranchSHA is the commit a branch points at.
	BranchSHA(ctx context.Context, branch string) (string, error)
	// OpenPulls lists the open pull requests.
	OpenPulls(ctx context.Context) ([]forja.Change, error)
	// MergeBase is where head left base.
	MergeBase(ctx context.Context, base, head string) (caminos.Fork, error)
	// Mergeable says whether a pull request merges cleanly into its base
	// (nil while the forja has not worked it out).
	Mergeable(ctx context.Context, number int, head, base string) (*bool, error)
}

// Run is a branch's last run.
type Run struct {
	ID     int64     `json:"id"`
	SHA    string    `json:"sha"`
	Status string    `json:"status"`
	Failed []string  `json:"failed,omitempty"`
	At     time.Time `json:"at"`
}

// Rama is one open branch or pull request.
type Rama struct {
	Name     string        `json:"name"`
	SHA      string        `json:"sha"`
	PR       int           `json:"pr,omitempty"`
	Title    string        `json:"title,omitempty"`
	Draft    bool          `json:"draft,omitempty"`
	Fork     bool          `json:"fork,omitempty"`     // its pull request comes from another repository
	Renovate bool          `json:"renovate,omitempty"` // a dependency update
	Base     *caminos.Fork `json:"base,omitempty"`     // where it left the default branch
	// Behind: the default branch has moved since the branch left it.
	Behind bool `json:"behind,omitempty"`
	// Conflicts: its pull request does not merge cleanly (nil: not known).
	Conflicts *bool     `json:"conflicts,omitempty"`
	Encargo   int64     `json:"encargo,omitempty"`
	Run       *Run      `json:"run,omitempty"`
	Moved     time.Time `json:"moved"`
	Dormant   bool      `json:"dormant,omitempty"`
}

// Abiertas is everything open in an app's repository, the longest still
// first.
type Abiertas struct {
	DefaultBranch string `json:"defaultBranch"`
	DormantDays   int    `json:"dormantDays"`
	Ramas         []Rama `json:"ramas"`
	// Partial: the forja did not answer every question; what is missing is
	// left out, not guessed.
	Partial bool `json:"partial,omitempty"`
}

// Input is what Build needs besides the forja.
type Input struct {
	// Repo is the app's repository ("owner/name"): a pull request whose
	// branch lives elsewhere comes from a fork.
	Repo          string
	DefaultBranch string
	// LastRuns is each branch's last run.
	LastRuns map[string]Run
	// Encargo is the encargo a branch was made for (0 for none).
	Encargo func(branch string) int64
	Now     time.Time
}

// Build lists what is open. Only the branch list is required: when it fails
// so does Build; any other question that fails marks the result partial.
func Build(ctx context.Context, src Source, in Input) (*Abiertas, error) {
	branches, err := src.Branches(ctx)
	if err != nil {
		return nil, err
	}
	out := &Abiertas{DefaultBranch: in.DefaultBranch, DormantDays: DormantDays, Ramas: []Rama{}}
	var mu sync.Mutex
	partial := func() { mu.Lock(); out.Partial = true; mu.Unlock() }

	pulls, err := src.OpenPulls(ctx)
	if err != nil {
		partial()
	}
	byBranch := map[string]forja.Change{}
	var fromForks []forja.Change
	for _, p := range pulls {
		if isFork(p, in.Repo) {
			fromForks = append(fromForks, p)
			continue
		}
		byBranch[p.Head.Ref] = p
	}

	defaultSHA := ""
	for _, b := range branches {
		if b.Name == in.DefaultBranch {
			defaultSHA = b.Commit.SHA
		}
	}
	if defaultSHA == "" {
		if defaultSHA, err = src.BranchSHA(ctx, in.DefaultBranch); err != nil {
			partial()
		}
	}

	var ramas []*Rama
	seen := map[string]bool{in.DefaultBranch: true}
	for _, b := range branches {
		if seen[b.Name] {
			continue
		}
		seen[b.Name] = true
		r := &Rama{Name: b.Name, SHA: b.Commit.SHA}
		if p, ok := byBranch[b.Name]; ok {
			withPull(r, p)
		}
		ramas = append(ramas, r)
	}
	// Pull requests whose branch was not listed: from a fork, or past the
	// forja's first page of branches.
	for _, p := range append(fromForks, onlyPulls(byBranch, seen)...) {
		r := &Rama{Name: p.Head.Ref, SHA: p.Head.SHA, Fork: isFork(p, in.Repo)}
		withPull(r, p)
		ramas = append(ramas, r)
	}

	// Ask the forja about each, a few at a time.
	keep := make([]bool, len(ramas))
	sem := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	for i, r := range ramas {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, r *Rama) {
			defer wg.Done()
			defer func() { <-sem }()
			keep[i] = true
			if defaultSHA != "" && r.SHA != "" {
				f, err := src.MergeBase(ctx, defaultSHA, r.SHA)
				switch {
				case err != nil:
					partial()
				case f.SHA == r.SHA && r.PR == 0:
					keep[i] = false // all of it is in the default branch already
					return
				case f.SHA != "":
					r.Base = &f
					r.Behind = f.SHA != defaultSHA
				}
			}
			if r.PR != 0 {
				m, err := src.Mergeable(ctx, r.PR, r.SHA, defaultSHA)
				if err != nil {
					partial()
				} else if m != nil {
					c := !*m
					r.Conflicts = &c
				}
			}
		}(i, r)
	}
	wg.Wait()

	for i, r := range ramas {
		if !keep[i] {
			continue
		}
		if run, ok := in.LastRuns[r.Name]; ok {
			run := run
			r.Run = &run
			if run.At.After(r.Moved) {
				r.Moved = run.At
			}
		}
		if r.Moved.IsZero() && r.Base != nil {
			r.Moved = r.Base.At
		}
		if in.Encargo != nil {
			r.Encargo = in.Encargo(r.Name)
		}
		r.Renovate = r.Renovate || strings.HasPrefix(r.Name, "renovate/")
		r.Dormant = !r.Moved.IsZero() && in.Now.Sub(r.Moved) > DormantDays*24*time.Hour
		out.Ramas = append(out.Ramas, *r)
	}
	sort.SliceStable(out.Ramas, func(i, j int) bool {
		a, b := out.Ramas[i].Moved, out.Ramas[j].Moved
		if a.Equal(b) {
			return out.Ramas[i].Name < out.Ramas[j].Name
		}
		return a.Before(b)
	})
	return out, nil
}

// withPull fills what a branch's pull request says of it.
func withPull(r *Rama, p forja.Change) {
	r.PR, r.Title, r.Draft = p.Number, p.Title, p.Draft
	if r.SHA == "" {
		r.SHA = p.Head.SHA
	}
	if p.CreatedAt.After(r.Moved) {
		r.Moved = p.CreatedAt
	}
	login := strings.ToLower(p.User.Login)
	r.Renovate = strings.Contains(login, "renovate")
}

// isFork reports whether a pull request's branch lives in another
// repository than the app's.
func isFork(p forja.Change, repo string) bool {
	full := p.Head.Repo.FullName
	return full != "" && !strings.EqualFold(full, repo)
}

// onlyPulls are the pull requests whose branch is not among the listed ones.
func onlyPulls(byBranch map[string]forja.Change, seen map[string]bool) []forja.Change {
	var out []forja.Change
	for name, p := range byBranch {
		if !seen[name] {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Number < out[j].Number })
	return out
}
