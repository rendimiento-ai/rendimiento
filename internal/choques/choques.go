// Package choques says, of an app's branches that wait for a person to
// merge them (its delivered encargos'), which go into the default branch
// cleanly and which conflict, with it or with each other, and in which
// order to merge them so the fewest have to be updated on the way.
//
// It happened with goconcalma: three encargos passed on their own and two
// of them conflicted with each other in one file, which showed only once
// the first was merged (encargo 109). Whoever reviews them now sees it
// before marking one reviewed, which merges it.
//
// Merge is git merge-tree's question, asked without git: the platform's
// image has none, so the files come from the forja, as for the merges
// rendimiento already makes by itself (platform.resolveConflict) and the
// coding agent's (internal/mezcla). Build is pure.
package choques

import (
	"bytes"
	"context"
	"slices"
	"sort"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/mezcla"
)

// Repo is what Merge reads of a repository: the platform answers it from
// the app's forja.
type Repo interface {
	// MergeBase is where the two commits' histories meet ("" when they
	// never do).
	MergeBase(ctx context.Context, a, b string) (string, error)
	// ChangedFiles lists the files that differ from base to head; complete
	// is false when the forja cut the list.
	ChangedFiles(ctx context.Context, base, head string) (files []string, complete bool, err error)
	// FileAt is a file at a commit; found is false when it is not there.
	FileAt(ctx context.Context, path, ref string) (b []byte, found bool, err error)
}

// MaxShared is how many files both sides may have changed before the merge
// is not worked out: each costs three reads of the forja.
const MaxShared = 60

// Why a merge could not be worked out. Both stay so for the same two
// commits, so they are kept like an answer.
const (
	WhyTooMany   = "too-many-files" // more files changed than the forja lists, or than MaxShared
	WhyUnrelated = "unrelated"      // the two histories never meet
)

// Result is what merging two commits gives.
type Result struct {
	// Base is their merge base: when it is one of the two, the other
	// already holds it.
	Base string
	// Files are the files where they conflict, sorted; none: the merge is
	// clean.
	Files []string
	// Why is set when it could not be worked out; Files then says nothing.
	Why string
	// At is when it was worked out (kept results only).
	At time.Time
}

// Merge merges a and b as git merge-tree does, touching nothing, and says
// where they conflict: a file both changed whose changes touch, one changed
// and the other deleted, or a binary file both changed differently. Two
// limits differ from git: a file moved on one side and changed on the other
// counts as a conflict (git follows the move), and the lines are compared
// by difflib, not by git's diff, which can draw a change's edges otherwise.
// An error is the forja's: nothing is known.
func Merge(ctx context.Context, r Repo, a, b string) (Result, error) {
	base, err := r.MergeBase(ctx, a, b)
	if err != nil {
		return Result{}, err
	}
	if base == "" {
		return Result{Why: WhyUnrelated}, nil
	}
	if base == a || base == b {
		return Result{Base: base}, nil
	}
	fa, okA, err := r.ChangedFiles(ctx, base, a)
	if err != nil {
		return Result{}, err
	}
	fb, okB, err := r.ChangedFiles(ctx, base, b)
	if err != nil {
		return Result{}, err
	}
	if !okA || !okB {
		return Result{Base: base, Why: WhyTooMany}, nil
	}
	shared := both(fa, fb)
	if len(shared) > MaxShared {
		return Result{Base: base, Why: WhyTooMany}, nil
	}
	out := Result{Base: base, Files: []string{}}
	for _, f := range shared {
		x, inA, err := r.FileAt(ctx, f, a)
		if err != nil {
			return Result{}, err
		}
		y, inB, err := r.FileAt(ctx, f, b)
		if err != nil {
			return Result{}, err
		}
		switch {
		case !inA && !inB:
			continue // both deleted it
		case inA && inB && bytes.Equal(x, y):
			continue // the same change on both sides
		case !inA || !inB:
			out.Files = append(out.Files, f) // one deleted what the other changed
			continue
		}
		o, _, err := r.FileAt(ctx, f, base) // not there: both added it
		if err != nil {
			return Result{}, err
		}
		if conflict, ok := mezcla.Conflicts(o, x, y); conflict || !ok {
			out.Files = append(out.Files, f)
		}
	}
	sort.Strings(out.Files)
	return out, nil
}

// both is the files in both lists, sorted, each once.
func both(a, b []string) []string {
	in := map[string]bool{}
	for _, f := range a {
		in[f] = true
	}
	seen := map[string]bool{}
	var out []string
	for _, f := range b {
		if in[f] && !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

// ---- the map of an app's ready branches ----

// Rama is a delivered encargo's branch at its head commit.
type Rama struct {
	Encargo int64
	Branch  string
	SHA     string
}

// Input is what Build needs: the default branch's head, the ready
// branches, and what is known of merging two commits.
type Input struct {
	MainSHA string
	Ramas   []Rama
	// Known is the kept result of merging two commits (either order);
	// false while it is not worked out.
	Known func(a, b string) (Result, bool)
	// Previos are the kept conflicts of the ready branches' commits with
	// encargos merged since (reviewed): what the default branch brought.
	Previos []Previo
}

// Previo is a kept conflict of a ready branch's commit (SHA) with the
// branch of an encargo merged since, and in which files.
type Previo struct {
	SHA     string
	Encargo int64
	Files   []string
}

// Avance is an encargo merged into the default branch since its branch
// conflicted with ready ones, which now conflict with the default branch.
type Avance struct {
	Encargo int64   `json:"encargo"`
	Ramas   []int64 `json:"ramas"`
}

// Pedido is a person's request that the encargo's agent update its branch
// (a comment on it), for the branch's commit of now.
type Pedido struct {
	At time.Time `json:"at"`
	// Answered: its agent answered the comment.
	Answered bool `json:"answered"`
}

// Choque is another ready encargo a branch conflicts with, and where.
type Choque struct {
	Encargo int64    `json:"encargo"`
	Branch  string   `json:"branch"`
	Files   []string `json:"files"`
}

// Sin is a merge not known: with the default branch (Encargo 0) or with
// another ready encargo. Why is "" while it is being worked out, else why
// it cannot be (WhyTooMany, WhyUnrelated, or the forja's error).
type Sin struct {
	Encargo int64  `json:"encargo,omitempty"`
	Why     string `json:"why,omitempty"`
}

// Encargo is what merging one ready encargo's branch would do.
type Encargo struct {
	Encargo int64  `json:"encargo"`
	Branch  string `json:"branch"`
	SHA     string `json:"sha"`
	// Main are the files where it conflicts with the default branch: it
	// has to be updated before it can go in.
	Main []string `json:"main,omitempty"`
	// Desde are the encargos merged since, that it conflicted with in
	// those files: the default branch brought them.
	Desde []int64 `json:"desde,omitempty"`
	// Con are the other ready encargos it conflicts with: once it is
	// merged, each of them has to be updated.
	Con []Choque `json:"con,omitempty"`
	// Sin are the merges not known yet, or that could not be worked out.
	Sin []Sin `json:"sin,omitempty"`
	// Clean: every merge is known and none conflicts: it goes in cleanly,
	// and merging it makes no other ready one conflict.
	Clean bool `json:"clean"`
	// Turn is its place in the suggested order, from 1, of Of.
	Turn int `json:"turn"`
	Of   int `json:"of"`
	// Despues are the encargos before it in the order that it conflicts
	// with: it has to be updated after each of them is merged.
	Despues []int64 `json:"despues,omitempty"`
	// Pedido: a person asked its agent to update its branch (the
	// platform's, not Build's).
	Pedido *Pedido `json:"pedido,omitempty"`
	// EnCola: its pull request waits in the app's integration queue, which
	// makes the merge itself (encargo 184).
	EnCola bool `json:"enCola,omitempty"`
}

// Mapa is an app's ready encargos in the suggested order to merge them.
type Mapa struct {
	MainSHA  string    `json:"mainSha"`
	Encargos []Encargo `json:"encargos"`
	// Complete: every merge is known (some may not be workable: Sin with
	// a Why).
	Complete bool `json:"complete"`
	// Probado is when the ready branches were last tried against this
	// default branch (nil: none yet).
	Probado *time.Time `json:"probado,omitempty"`
	// Avances: the encargos merged since some ready ones conflicted with
	// them, and those, which now conflict with the default branch.
	Avances []Avance `json:"avances,omitempty"`
}

// Of is what the map says of one encargo (false when it is not there).
func (m Mapa) Of(encargo int64) (Encargo, bool) {
	for _, e := range m.Encargos {
		if e.Encargo == encargo {
			return e, true
		}
	}
	return Encargo{}, false
}

// Order are the encargos' numbers in the suggested order.
func (m Mapa) Order() []int64 {
	out := make([]int64, len(m.Encargos))
	for i, e := range m.Encargos {
		out[i] = e.Encargo
	}
	return out
}

// Build makes the map. A branch the default branch already holds (merged
// some other way) is left out: there is nothing of it left to merge. The
// order: first what goes into the default branch cleanly (then what is not
// known yet, and last what has to be updated first), and among those the
// ones that conflict with the fewest other ready ones, then the ones with
// fewer merges not known, then the oldest encargo.
func Build(in Input) Mapa {
	m := Mapa{MainSHA: in.MainSHA, Encargos: []Encargo{}, Complete: true}
	known := func(a, b string) (Result, bool) {
		if in.Known == nil {
			return Result{}, false
		}
		return in.Known(a, b)
	}
	var ramas []Rama
	seen := map[int64]bool{}
	for _, r := range in.Ramas {
		if r.SHA == "" || seen[r.Encargo] {
			continue
		}
		if res, ok := known(in.MainSHA, r.SHA); ok && res.Why == "" && res.Base == r.SHA {
			continue // already in the default branch
		}
		seen[r.Encargo] = true
		ramas = append(ramas, r)
	}
	mainRank := map[int64]int{}
	for i, r := range ramas {
		e := Encargo{Encargo: r.Encargo, Branch: r.Branch, SHA: r.SHA}
		res, ok := known(in.MainSHA, r.SHA)
		if ok && !res.At.IsZero() && (m.Probado == nil || res.At.After(*m.Probado)) {
			at := res.At
			m.Probado = &at
		}
		switch {
		case !ok:
			e.Sin = append(e.Sin, Sin{})
			m.Complete = false
			mainRank[r.Encargo] = 1
		case res.Why != "":
			e.Sin = append(e.Sin, Sin{Why: res.Why})
			mainRank[r.Encargo] = 1
		case len(res.Files) > 0:
			e.Main = res.Files
			mainRank[r.Encargo] = 2
			for _, p := range in.Previos {
				if p.SHA == r.SHA && !slices.Contains(e.Desde, p.Encargo) && overlap(p.Files, res.Files) {
					e.Desde = append(e.Desde, p.Encargo)
				}
			}
			slices.Sort(e.Desde)
		}
		for j, o := range ramas {
			if i == j {
				continue
			}
			if o.SHA == r.SHA {
				continue // the same commit: nothing between them
			}
			res, ok := known(r.SHA, o.SHA)
			switch {
			case !ok:
				e.Sin = append(e.Sin, Sin{Encargo: o.Encargo})
				m.Complete = false
			case res.Why != "":
				e.Sin = append(e.Sin, Sin{Encargo: o.Encargo, Why: res.Why})
			case len(res.Files) > 0:
				e.Con = append(e.Con, Choque{Encargo: o.Encargo, Branch: o.Branch, Files: res.Files})
			}
		}
		sort.Slice(e.Con, func(a, b int) bool { return e.Con[a].Encargo < e.Con[b].Encargo })
		e.Clean = len(e.Main) == 0 && len(e.Con) == 0 && len(e.Sin) == 0
		m.Encargos = append(m.Encargos, e)
	}
	sort.SliceStable(m.Encargos, func(i, j int) bool {
		a, b := m.Encargos[i], m.Encargos[j]
		if ra, rb := mainRank[a.Encargo], mainRank[b.Encargo]; ra != rb {
			return ra < rb
		}
		if len(a.Con) != len(b.Con) {
			return len(a.Con) < len(b.Con)
		}
		if len(a.Sin) != len(b.Sin) {
			return len(a.Sin) < len(b.Sin)
		}
		return a.Encargo < b.Encargo
	})
	turn := map[int64]int{}
	for i := range m.Encargos {
		m.Encargos[i].Turn, m.Encargos[i].Of = i+1, len(m.Encargos)
		turn[m.Encargos[i].Encargo] = i + 1
	}
	avances := map[int64][]int64{}
	for i, e := range m.Encargos {
		for _, c := range e.Con {
			if turn[c.Encargo] < e.Turn {
				m.Encargos[i].Despues = append(m.Encargos[i].Despues, c.Encargo)
			}
		}
		for _, d := range e.Desde {
			avances[d] = append(avances[d], e.Encargo)
		}
	}
	for n, ramas := range avances {
		m.Avances = append(m.Avances, Avance{Encargo: n, Ramas: ramas})
	}
	sort.Slice(m.Avances, func(i, j int) bool { return m.Avances[i].Encargo > m.Avances[j].Encargo })
	return m
}

// overlap is whether the two sorted lists share a file.
func overlap(a, b []string) bool {
	for _, f := range a {
		if _, ok := slices.BinarySearch(b, f); ok {
			return true
		}
	}
	return false
}

// Key is the kept name of the merge of two commits: the same in either
// order.
func Key(a, b string) (string, string) {
	if b < a {
		return b, a
	}
	return a, b
}
