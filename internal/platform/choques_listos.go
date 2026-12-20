package platform

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/choques"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/mesa"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- which ready encargos conflict, and in what order (encargo 109) ----
//
// An app's delivered encargos wait for a person, who merges each by
// marking it reviewed. Each one's branch is merged, touching nothing,
// with the default branch and with every other one's (choques.Merge, git
// merge-tree's question asked of the forja), and the results are kept by
// pair of commits: a push to the default branch or to one of those
// branches asks only for its own new pairs. Whoever reads the map gets
// what is known, and what is not is worked out meanwhile, a little at a
// time, for the next read.

// choquesHeadsTTL is how long the heads of an app's branches are kept: a
// push forgets them sooner.
const choquesHeadsTTL = time.Minute

// choquesParallel is how many merges are worked out at once for an app.
const choquesParallel = 4

// choquesBudget is how long one round of working out an app's merges may
// take; what it leaves goes to the next.
const choquesBudget = 3 * time.Minute

// choquesRetry is how long a merge the forja failed on waits before it is
// asked again.
const choquesRetry = 5 * time.Minute

// choquesState is what the platform keeps of the merges between rounds.
type choquesState struct {
	mu      sync.Mutex
	heads   map[int64]choquesHeads   // app → its branches' heads
	running map[int64]chan struct{}  // app → closed when its round ends
	failed  map[[2]string]choqueFail // pair → the forja's last failure
}

type choquesHeads struct {
	at  time.Time
	sha map[string]string
}

type choqueFail struct {
	at  time.Time
	why string
}

// RamaEntregada is the branch a delivered encargo's work is on, and the
// pull request its links name (0 when none): the branch its links name,
// else its run's, else the one the encargo gives (store.RamaDeEncargo).
func RamaEntregada(e store.Encargo) (string, int) {
	branch, pull := "", 0
	for _, l := range e.Links {
		if b := mesa.LinkBranch(l); b != "" && branch == "" {
			branch = b
		}
		if n := mesa.LinkPull(l); n != 0 && pull == 0 {
			pull = n
		}
	}
	if branch == "" {
		branch = store.RamaDeEncargo(e)
	}
	return branch, pull
}

// Choques is the map of the app's delivered encargos: which go into the
// default branch cleanly, which conflict with it or with each other (and
// in which files), and the order to merge them. What is not known yet is
// worked out in the background; wait is how long to wait for it before
// answering with what is known (0: not at all).
func (p *Platform) Choques(ctx context.Context, a *store.App, wait time.Duration) (choques.Mapa, error) {
	if p.Forja == nil && len(p.Forjas) == 0 {
		return choques.Mapa{Encargos: []choques.Encargo{}}, nil
	}
	encs, err := p.Store.EncargosEntregados(ctx, a.OrgID, a.Name)
	if err != nil || len(encs) == 0 {
		return choques.Mapa{Encargos: []choques.Encargo{}, Complete: true}, err
	}
	heads, err := p.choquesHeads(ctx, a, encs)
	if err != nil {
		return choques.Mapa{}, err
	}
	main := heads[a.DefaultBranch]
	branches := make([]string, len(encs))
	for i, e := range encs {
		branches[i], _ = RamaEntregada(e)
	}
	// A branch whose pull request was merged (by hand, or squashed: its
	// commits are not in the default branch) is in already, and is left out.
	kinds := p.BranchKinds(ctx, a, branches)
	var ramas []choques.Rama
	for i, e := range encs {
		b := branches[i]
		if k := kinds.Branches[b]; k.Merged && !k.Open {
			continue
		}
		if sha := heads[b]; sha != "" && b != a.DefaultBranch {
			ramas = append(ramas, choques.Rama{Encargo: e.ID, Branch: b, SHA: sha})
		}
	}
	if main == "" || len(ramas) == 0 {
		return choques.Mapa{MainSHA: main, Encargos: []choques.Encargo{}, Complete: true}, nil
	}
	pares := choquesPares(main, ramas)
	known, err := p.Store.Choques(ctx, a.ID, pares)
	if err != nil {
		return choques.Mapa{}, err
	}
	var missing [][2]string
	for _, pr := range pares {
		if _, ok := known[pr]; !ok {
			missing = append(missing, pr)
		}
	}
	if len(missing) > 0 {
		quien, ramaDe := map[string]int64{main: 0}, map[string]string{}
		for _, r := range ramas {
			quien[r.SHA], ramaDe[r.SHA] = r.Encargo, r.Branch
		}
		done := p.choquesRound(a, missing, quien, ramaDe)
		if wait > 0 {
			t := time.NewTimer(wait)
			select {
			case <-done:
				if known, err = p.Store.Choques(ctx, a.ID, pares); err != nil {
					return choques.Mapa{}, err
				}
			case <-t.C:
			case <-ctx.Done():
			}
			t.Stop()
		}
	}
	failed := p.choquesFailed(pares)
	shas := make([]string, len(ramas))
	for i, r := range ramas {
		shas[i] = r.SHA
	}
	previos, err := p.Store.ChoquesPrevios(ctx, a.ID, shas)
	if err != nil {
		return choques.Mapa{}, err
	}
	m := choques.Build(choques.Input{MainSHA: main, Ramas: ramas, Previos: previos, Known: func(x, y string) (choques.Result, bool) {
		k := pairKey(x, y)
		if r, ok := known[k]; ok {
			return r, true
		}
		if why, ok := failed[k]; ok {
			return choques.Result{Why: why}, true
		}
		return choques.Result{}, false
	}})
	// A person's request that the agent update its branch holds while the
	// branch is the same commit.
	pedidos, err := p.Store.PedidosActualizar(ctx, m.Order())
	if err != nil {
		return choques.Mapa{}, err
	}
	// The integration queue makes the merge of the ones in it: nobody is
	// asked to bring the default branch in (encargo 184).
	open, err := p.Store.OpenIntegrations(ctx, a.ID)
	if err != nil {
		return choques.Mapa{}, err
	}
	enCola := map[string]bool{}
	for _, r := range open {
		enCola[r.Branch] = r.Publish
	}
	for i, e := range m.Encargos {
		m.Encargos[i].EnCola = enCola[e.Branch]
		if pd, ok := pedidos[e.Encargo]; ok && pd.SHA == e.SHA {
			m.Encargos[i].Pedido = &choques.Pedido{At: pd.At, Answered: pd.AnsweredAt != nil}
		}
	}
	return m, nil
}

// ErrNoChoca is PedirActualizar's answer for a ready encargo whose branch
// goes into the default branch cleanly, or is not known yet.
var ErrNoChoca = errors.New("its branch does not conflict with the default branch")

// ErrEnCola is PedirActualizar's answer for a branch in its app's
// integration queue, which makes the merge itself (encargo 184).
var ErrEnCola = errors.New("its branch is in the integration queue")

// PedirActualizar asks the agent of a ready encargo whose branch conflicts
// with the default branch to update it, in a comment of the person on the
// encargo, which its agent reads (ruta_inicio, encargo_leer).
func (p *Platform) PedirActualizar(ctx context.Context, a *store.App, e store.Encargo, login string) (store.Comentario, error) {
	m, err := p.Choques(ctx, a, 5*time.Second)
	if err != nil {
		return store.Comentario{}, err
	}
	c, ok := m.Of(e.ID)
	if !ok || len(c.Main) == 0 {
		return store.Comentario{}, ErrNoChoca
	}
	if c.EnCola {
		return store.Comentario{}, ErrEnCola
	}
	body := fmt.Sprintf("Su rama %s choca con main en %s. Actualícela: traiga main a su rama, resuelva el choque y vuelva a correr sus pruebas; luego responda este comentario.",
		c.Branch, strings.Join(c.Main, ", "))
	if len(c.Desde) > 0 {
		body += fmt.Sprintf(" (Main avanzó con el encargo %d.)", c.Desde[0])
	}
	return p.Store.PedirActualizar(ctx, a.OrgID, e.ID, c.SHA, login, body)
}

// choquesPares are the merges the map needs: each branch with the default
// branch, and each two branches.
func choquesPares(main string, ramas []choques.Rama) [][2]string {
	seen := map[[2]string]bool{}
	var out [][2]string
	add := func(x, y string) {
		if x == y {
			return
		}
		if k := pairKey(x, y); !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	for i, r := range ramas {
		add(main, r.SHA)
		for _, o := range ramas[i+1:] {
			add(r.SHA, o.SHA)
		}
	}
	return out
}

func pairKey(x, y string) [2]string {
	a, b := choques.Key(x, y)
	return [2]string{a, b}
}

// choquesHeads are the heads of the app's default branch and of its
// delivered encargos' branches, from the forja, kept a minute. A branch
// past the forja's first page of branches is asked for by name.
func (p *Platform) choquesHeads(ctx context.Context, a *store.App, encs []store.Encargo) (map[string]string, error) {
	c := &p.choques
	c.mu.Lock()
	h, ok := c.heads[a.ID]
	c.mu.Unlock()
	if !ok || time.Since(h.at) > choquesHeadsTTL {
		list, err := p.repos(a).Branches(ctx, a.InstallationID, a.Repo)
		if err != nil {
			return nil, err
		}
		h = choquesHeads{at: time.Now(), sha: map[string]string{}}
		for _, b := range list {
			h.sha[b.Name] = b.Commit.SHA
		}
		if len(list) >= 100 { // more than one page: ask for the ones not seen
			want := []string{a.DefaultBranch}
			for _, e := range encs {
				b, _ := RamaEntregada(e)
				want = append(want, b)
			}
			for _, b := range want {
				if _, seen := h.sha[b]; seen {
					continue
				}
				sha, err := p.repos(a).BranchSHA(ctx, a.InstallationID, a.Repo, b)
				if err != nil && !forja.IsNotFound(err) {
					return nil, err
				}
				h.sha[b] = sha // "" when it is gone
			}
		}
		c.mu.Lock()
		if c.heads == nil {
			c.heads = map[int64]choquesHeads{}
		}
		c.heads[a.ID] = h
		c.mu.Unlock()
	}
	return h.sha, nil
}

// choquesFailed are the pairs the forja failed on lately, with its words.
func (p *Platform) choquesFailed(pares [][2]string) map[[2]string]string {
	out := map[[2]string]string{}
	c := &p.choques
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, k := range pares {
		if f, ok := c.failed[k]; ok && time.Since(f.at) < choquesRetry {
			out[k] = f.why
		}
	}
	return out
}

// choquesRound works out the missing merges of an app in the background,
// one round at a time per app: a round already going takes the call, and
// what it leaves is asked again by the next read. The channel closes when
// the round ends.
// quien says on whose branch each commit is (0: the default branch), and
// ramaDe which branch that is (none: the default one).
func (p *Platform) choquesRound(a *store.App, missing [][2]string, quien map[string]int64, ramaDe map[string]string) <-chan struct{} {
	c := &p.choques
	c.mu.Lock()
	if done, ok := c.running[a.ID]; ok {
		c.mu.Unlock()
		return done
	}
	if c.running == nil {
		c.running = map[int64]chan struct{}{}
	}
	done := make(chan struct{})
	c.running[a.ID] = done
	var todo [][2]string
	for _, k := range missing {
		if f, ok := c.failed[k]; ok && time.Since(f.at) < choquesRetry {
			continue
		}
		todo = append(todo, k)
	}
	c.mu.Unlock()

	app := *a
	go func() {
		defer func() {
			c.mu.Lock()
			delete(c.running, app.ID)
			c.mu.Unlock()
			close(done)
		}()
		ctx, cancel := context.WithTimeout(context.Background(), choquesBudget)
		defer cancel()
		repo := forjaRepo{r: p.repos(&app), inst: app.InstallationID, repo: app.Repo}
		sem := make(chan struct{}, choquesParallel)
		var wg sync.WaitGroup
		for _, k := range todo {
			if ctx.Err() != nil {
				break
			}
			wg.Add(1)
			sem <- struct{}{}
			go func(k [2]string) {
				defer wg.Done()
				defer func() { <-sem }()
				res, err := choques.Merge(ctx, repo, k[0], k[1])
				if err == nil {
					err = p.Store.GuardarChoque(ctx, app.ID, k[0], k[1], quien[k[0]], quien[k[1]], res)
				}
				// One side is the default branch: the conflict counts for the
				// app's trend (encargo 183).
				if a, b := ramaDe[k[0]], ramaDe[k[1]]; err == nil && len(res.Files) > 0 && (a == "") != (b == "") {
					if a != "" {
						p.guardarChoqueVisto(ctx, &app, a, k[0], res.Files)
					} else {
						p.guardarChoqueVisto(ctx, &app, b, k[1], res.Files)
					}
				}
				c.mu.Lock()
				defer c.mu.Unlock()
				if err != nil {
					if c.failed == nil || len(c.failed) > 5000 {
						c.failed = map[[2]string]choqueFail{}
					}
					c.failed[k] = choqueFail{at: time.Now(), why: forja.Says(err)}
					p.Log.Warn("conflicts: a merge was not worked out", "app", app.Name, "a", shortSHA(k[0]), "b", shortSHA(k[1]), "err", err)
					return
				}
				delete(c.failed, k)
			}(k)
		}
		wg.Wait()
		if n, err := p.Store.OlvidarChoques(ctx); err == nil && n > 0 {
			p.Log.Info("conflicts: old merges forgotten", "rows", n)
		}
	}()
	return done
}

// choquesPushed forgets the heads kept of an app when its default branch
// or a ready encargo's branch moves, and works out the new merges at once,
// before anyone reads them.
func (p *Platform) choquesPushed(ctx context.Context, app *store.App, branch string) {
	if p.Forja == nil && len(p.Forjas) == 0 {
		return
	}
	encs, err := p.Store.EncargosEntregados(ctx, app.OrgID, app.Name)
	if err != nil || len(encs) == 0 {
		return
	}
	if branch != app.DefaultBranch {
		ready := false
		for _, e := range encs {
			if b, _ := RamaEntregada(e); b == branch {
				ready = true
			}
		}
		if !ready {
			return
		}
	}
	c := &p.choques
	c.mu.Lock()
	delete(c.heads, app.ID)
	c.mu.Unlock()
	a := *app
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if _, err := p.Choques(ctx, &a, 0); err != nil {
			p.Log.Warn("conflicts: after a push", "app", a.Name, "err", err)
		}
	}()
}

// forjaRepo is choques.Repo on an app's forja.
type forjaRepo struct {
	r    forja.Repos
	inst int64
	repo string
}

// MergeBase is the commit a and b last had in common.
func (f forjaRepo) MergeBase(ctx context.Context, a, b string) (string, error) {
	sha, _, err := f.r.MergeBase(ctx, f.inst, f.repo, a, b)
	return sha, err
}

// ChangedFiles are the files head changed since base.
func (f forjaRepo) ChangedFiles(ctx context.Context, base, head string) ([]string, bool, error) {
	return f.r.ChangedFiles(ctx, f.inst, f.repo, base, head)
}

// FileAt is a file at ref; false when ref does not have it.
func (f forjaRepo) FileAt(ctx context.Context, path, ref string) ([]byte, bool, error) {
	b, err := f.r.FileAt(ctx, f.inst, f.repo, path, ref)
	if forja.IsNotFound(err) {
		return nil, false, nil
	}
	return b, err == nil, err
}
