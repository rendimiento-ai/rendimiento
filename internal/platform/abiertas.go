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
	out, err := abiertas.Build(ctx, src, abiertas.Input{
		Repo: a.Repo, DefaultBranch: a.DefaultBranch, LastRuns: last, Encargo: store.EncargoOfBranch, Now: now,
	})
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
