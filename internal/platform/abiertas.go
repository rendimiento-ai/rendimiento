package platform

import (
	"context"
	"sync"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/abiertas"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// abiertasTTL is how long an app's list of open branches is served before
// it is built again.
const abiertasTTL = 2 * time.Minute

// abiertasCache keeps each app's last list, and whether a pull request
// merged cleanly at a pair of commits, which never changes.
type abiertasCache struct {
	mu        sync.Mutex
	byApp     map[int64]abiertasEntry
	doing     map[int64]bool // lists being built behind a page (AbiertasDeAntes)
	mergeable map[string]bool
}

type abiertasEntry struct {
	at time.Time
	a  *abiertas.Abiertas
}

// Abiertas is everything still open in an app's repository, however old:
// its branches not yet in the default branch and its open pull requests.
func (p *Platform) Abiertas(ctx context.Context, a *store.App) (*abiertas.Abiertas, error) {
	now := time.Now()
	c := &p.abiertas
	c.mu.Lock()
	if e, ok := c.byApp[a.ID]; ok && now.Sub(e.at) < abiertasTTL {
		c.mu.Unlock()
		return e.a, nil
	}
	c.mu.Unlock()

	runs, err := p.Store.LastRunByBranch(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	last := make(map[string]abiertas.Run, len(runs))
	for b, r := range runs {
		last[b] = abiertas.Run{ID: r.ID, SHA: r.SHA, Status: r.Status, Failed: r.Failed, At: r.CreatedAt}
	}
	src := &abiertasSource{ghSource{p: p, f: p.repos(a), inst: a.InstallationID, repo: a.Repo}}
	in := abiertas.Input{Repo: a.Repo, DefaultBranch: a.DefaultBranch, LastRuns: last, Encargo: store.EncargoOfBranch, Now: now}
	if in.Since, err = p.Store.BranchesSince(ctx, a.ID); err != nil {
		return nil, err
	}
	merged, err := p.Store.MergedHeads(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	in.Merged = func(branch, sha string) bool { return merged[branch+"@"+sha] }
	if in.Agent, err = p.conAgente(ctx, a); err != nil {
		return nil, err
	}
	out, err := abiertas.Build(ctx, src, in)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	if c.byApp == nil {
		c.byApp = map[int64]abiertasEntry{}
	}
	c.byApp[a.ID] = abiertasEntry{at: now, a: out}
	c.mu.Unlock()
	return out, nil
}

// conAgente says which of the app's branches an agent is working on now.
func (p *Platform) conAgente(ctx context.Context, a *store.App) (func(branch string) bool, error) {
	ids, err := p.Store.EncargosWithAgent(ctx, a)
	if err != nil {
		return nil, err
	}
	names, err := p.Store.BranchesWithAgent(ctx, a)
	if err != nil {
		return nil, err
	}
	return func(b string) bool { return names[b] || ids[store.EncargoOfBranch(b)] }, nil
}

// abiertasDeAntesMax is how old a list may be to say how late an encargo's
// branch is.
const abiertasDeAntesMax = 30 * time.Minute

// AbiertasDeAntes is the last list of the app's open branches, without
// waiting for the forja: nil when there is none yet. One that is not recent
// is built again behind, for whoever asks next.
func (p *Platform) AbiertasDeAntes(ctx context.Context, a *store.App) *abiertas.Abiertas {
	c := &p.abiertas
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.byApp[a.ID]
	age := time.Since(e.at)
	if (!ok || age >= abiertasTTL) && !c.doing[a.ID] {
		if c.doing == nil {
			c.doing = map[int64]bool{}
		}
		c.doing[a.ID] = true
		go func() {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
			defer cancel()
			defer func() {
				if v := recover(); v != nil { // a line on a row is not worth the platform
					p.Log.Error("open branches: the list broke", "app", a.Name, "panic", v)
				}
				c.mu.Lock()
				delete(c.doing, a.ID)
				c.mu.Unlock()
			}()
			if _, err := p.Abiertas(ctx, a); err != nil {
				p.Log.Info("open branches: not known", "app", a.Name, "err", forja.Says(err))
			}
		}()
	}
	if !ok || age > abiertasDeAntesMax {
		return nil
	}
	return e.a
}

// Atraso is how late an encargo's branch is.
type Atraso struct {
	Rama   string `json:"rama"`
	Dias   int    `json:"dias"`
	Behind *int   `json:"behind,omitempty"` // nil: the forja does not say
	Vieja  bool   `json:"vieja,omitempty"`
}

// Atrasos are the app's encargos whose branch waited too long while the
// default one moved on, by number, as last seen.
func (p *Platform) Atrasos(ctx context.Context, a *store.App) map[int64]Atraso {
	out := map[int64]Atraso{}
	l := p.AbiertasDeAntes(ctx, a)
	if l == nil {
		return out
	}
	for _, r := range l.Ramas {
		if r.Encargo != 0 && r.Late() && r.Behind && !r.Fork {
			out[r.Encargo] = Atraso{Rama: r.Name, Dias: r.Days, Behind: r.Base.Behind, Vieja: r.State == abiertas.Old}
		}
	}
	return out
}

// abiertasSource answers abiertas.Build from the app's forja, with the
// Caminos tab's memory of merge bases.
type abiertasSource struct{ ghSource }

func (s *abiertasSource) Branches(ctx context.Context) ([]forja.Branch, error) {
	return s.f.Branches(ctx, s.inst, s.repo)
}

func (s *abiertasSource) BranchSHA(ctx context.Context, branch string) (string, error) {
	return s.f.BranchSHA(ctx, s.inst, s.repo, branch)
}

func (s *abiertasSource) OpenPulls(ctx context.Context) ([]forja.Change, error) {
	return s.f.OpenPulls(ctx, s.inst, s.repo)
}

// Mergeable asks the forja whether a pull request merges cleanly, and keeps
// the answer for that head and that default branch.
func (s *abiertasSource) Mergeable(ctx context.Context, number int, head, base string) (*bool, error) {
	c := &s.p.abiertas
	key := s.repo + "#" + head + "@" + base
	c.mu.Lock()
	if m, ok := c.mergeable[key]; ok {
		c.mu.Unlock()
		return &m, nil
	}
	c.mu.Unlock()
	pr, err := s.f.Pull(ctx, s.inst, s.repo, number)
	if err != nil || pr.Mergeable == nil {
		return nil, err
	}
	m := *pr.Mergeable
	if pr.Head.SHA == head && base != "" {
		c.mu.Lock()
		if c.mergeable == nil || len(c.mergeable) > 20000 {
			c.mergeable = map[string]bool{}
		}
		c.mergeable[key] = m
		c.mu.Unlock()
	}
	return &m, nil
}
