package platform

import (
	"context"
	"strings"
	"sync"

	"github.com/rendimiento-ai/rendimiento/internal/bandeja"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- the inbox «Para integrar» (Ruta 272) ----

// bandejaCache keeps what never changes for a commit: the files a branch's
// head changed since it left the default branch, and what its
// cambios/<branch>.md says.
type bandejaCache struct {
	mu      sync.Mutex
	files   map[string][]string // base..head → files
	resumen map[string]string   // head → its cambios file, as text
}

func (c *bandejaCache) get(m map[string][]string, k string) ([]string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := m[k]
	return v, ok
}

// Bandeja is the inbox of these apps: their branches ready to merge, in the
// order to merge them, and how many of each app's deliveries wait. An app
// whose branches could not be read is left out, and the inbox says so.
func (p *Platform) Bandeja(ctx context.Context, apps []*store.App) bandeja.Bandeja {
	var mu sync.Mutex
	var in []bandeja.App
	var topes []bandeja.Tope
	partial := false
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, a := range apps {
		wg.Add(1)
		sem <- struct{}{}
		go func(a *store.App) {
			defer wg.Done()
			defer func() { <-sem }()
			ba, tope, ok := p.bandejaDe(ctx, a)
			mu.Lock()
			defer mu.Unlock()
			if !ok {
				partial = true
				return
			}
			if ba != nil {
				in = append(in, *ba)
			}
			if tope.Esperando > 0 {
				topes = append(topes, tope)
			}
		}(a)
	}
	wg.Wait()
	b := bandeja.Build(in)
	b.Partial = partial
	if topes != nil {
		b.Topes = topes
	}
	return b
}

// bandejaDe is what the inbox needs of one app (nil when nothing of it is
// ready), and how many of its deliveries wait; false when its branches
// could not be read.
func (p *Platform) bandejaDe(ctx context.Context, a *store.App) (*bandeja.App, bandeja.Tope, bool) {
	tope := bandeja.Tope{App: a.Name}
	if esperando, t, err := p.Store.TopeDeApp(ctx, a.OrgID, a.Name); err == nil {
		tope.Esperando, tope.Tope = esperando, t
	}
	ab, err := p.Abiertas(ctx, a)
	if err != nil {
		p.Log.Warn("inbox: open branches", "app", a.Name, "err", err)
		return nil, tope, false
	}
	listas := bandeja.Listas(ab)
	if len(listas) == 0 {
		return nil, tope, true
	}
	out := &bandeja.App{Name: a.Name, Merges: a.AutoMerge, Abiertas: ab, Files: map[string][]string{}, Summary: map[string]string{}, Titles: map[int64]string{}, Unproven: map[int64]int{}}
	hayEncargos := false
	for _, r := range listas {
		if r.Encargo != 0 {
			hayEncargos = true
			if e, err := p.Store.Encargo(ctx, r.Encargo); err == nil && e.OrgID == a.OrgID {
				out.Titles[r.Encargo] = e.Title
				out.Unproven[r.Encargo] = e.FrasesPendientes()
				if e.Result != "" {
					out.Summary[r.Name] = bandeja.ResumenDeEncargo(e.Result, 280)
				}
			}
		}
		if r.Base != nil && r.Base.SHA != "" {
			if files, ok := p.bandejaFiles(ctx, a, r.Base.SHA, r.SHA); ok {
				out.Files[r.SHA] = files
			}
		}
		if s := p.bandejaResumen(ctx, a, r.Name, r.SHA); s != "" {
			out.Summary[r.Name] = s
		}
	}
	if hayEncargos {
		if m, err := p.Choques(ctx, a, 0); err == nil {
			out.Choques = &m
		}
	}
	return out, tope, true
}

// bandejaFiles are the files head changed since base (kept: a pair of
// commits never changes); false when the forja did not say, or cut the
// list.
func (p *Platform) bandejaFiles(ctx context.Context, a *store.App, base, head string) ([]string, bool) {
	c := &p.bandeja
	k := base + ".." + head
	if f, ok := c.get(c.files, k); ok {
		return f, true
	}
	files, complete, err := p.repos(a).ChangedFiles(ctx, a.InstallationID, a.Repo, base, head)
	if err != nil || !complete {
		return nil, false
	}
	c.mu.Lock()
	if c.files == nil || len(c.files) > 5000 {
		c.files = map[string][]string{}
	}
	c.files[k] = files
	c.mu.Unlock()
	return files, true
}

// bandejaResumen is what the branch says it changes in its cambios file
// (cambios/<branch>.md, with the branch's slashes as dashes, or as they
// are), at its head; "" when it has none.
func (p *Platform) bandejaResumen(ctx context.Context, a *store.App, branch, head string) string {
	c := &p.bandeja
	c.mu.Lock()
	s, ok := c.resumen[head]
	c.mu.Unlock()
	if ok {
		return s
	}
	for _, name := range []string{strings.ReplaceAll(branch, "/", "-"), branch} {
		b, err := p.repos(a).FileAt(ctx, a.InstallationID, a.Repo, "cambios/"+name+".md", head)
		if err == nil && len(b) > 0 {
			s = bandeja.Resumen(string(b), 280)
			break
		}
	}
	c.mu.Lock()
	if c.resumen == nil || len(c.resumen) > 5000 {
		c.resumen = map[string]string{}
	}
	c.resumen[head] = s
	c.mu.Unlock()
	return s
}

// Integrar merges a ready branch from the inbox: its last run is approved
// as «Merge this branch» does, and an encargo delivered on it is marked
// reviewed, which is the same yes. Only an app that merges by itself.
func (p *Platform) Integrar(ctx context.Context, a *store.App, branch, who string) (*store.Run, error) {
	if !a.AutoMerge {
		return nil, &NotApprovable{Why: M("this app does not merge by itself (its Settings say who merges)")}
	}
	run, err := p.Store.LastRunOf(ctx, a.ID, branch)
	if err != nil {
		return nil, err
	}
	out, err := p.ApproveMerge(ctx, run.ID, who)
	if err != nil {
		return nil, err
	}
	if n := store.EncargoOfBranch(branch); n != 0 {
		if e, err := p.Store.Encargo(ctx, n); err == nil && e.OrgID == a.OrgID && e.App == a.Name && e.Status == store.EncargoDelivered {
			if _, err := p.Store.ReviewEncargo(ctx, e.ID, who, true, ""); err != nil {
				p.Log.Warn("inbox: mark the encargo reviewed", "encargo", e.ID, "err", err)
			}
		}
	}
	return out, nil
}
