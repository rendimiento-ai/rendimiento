package platform

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- several candidates at once (encargo 184) ----
//
// With one candidate at a time, the last of twelve approved pull requests
// waits for twelve runs. The queue can test up to N at once (the app's
// setting): the first on top of the default branch, the second on top of
// the first's candidate, and so on, betting that the ones ahead pass. The
// default branch still moves one pull request at a time, in order, and only
// to files a run passed:
//
//   - The first one passed, and the default branch has the files it was
//     tested on: it is merged. The next one was tested on those same files,
//     so its test holds (the merge commit is another commit than the
//     candidate, but has its tree: forja.TreeReader).
//   - One that fails with others ahead of it stays, and the ones behind are
//     made again without it. What broke it may be one ahead: when they are
//     in, its failure is its own and it leaves the queue; when one of them
//     leaves instead, it is tested again without it.
//   - One ahead leaves, or the default branch moves some other way: from the
//     first candidate whose base is no longer what it would go on top of,
//     they are made again, and their runs stopped. A default branch that
//     moved to the same files (someone merged the first one by hand) keeps
//     them all.
//
// N is a ceiling. No more are prepared than runs the app may have going at
// once (RUNS_PER_APP: another would only wait, and then take the place of
// the deploy of what was merged), nor, beyond the first, while steps wait
// for a node.

// integracionEsperaNodo is how long a step waits for a node before the
// queue takes the cluster as full.
const integracionEsperaNodo = time.Minute

// especulaRetry is how long a candidate that could not be made on top of
// the ones ahead waits before it is tried again on that same base.
const especulaRetry = 10 * time.Minute

// especulaState remembers the candidates that could not be made on top of
// others ahead: they conflict with one of them, which may not go in.
type especulaState struct {
	mu sync.Mutex
	no map[especulaKey]time.Time
}

type especulaKey struct {
	id   int64
	base string
}

func (e *especulaState) pudo(id int64, base string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	at, ok := e.no[especulaKey{id, base}]
	return !ok || time.Since(at) > especulaRetry
}

func (e *especulaState) noPudo(id int64, base string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.no == nil || len(e.no) > 1000 {
		e.no = map[especulaKey]time.Time{}
	}
	e.no[especulaKey{id, base}] = time.Now()
}

// cupoIntegracion is how many candidates the app's queue may have at once:
// its setting, for an app that merges through its queue and whose forja
// says the tree of a commit; 1 for any other.
func (p *Platform) cupoIntegracion(app *store.App) int {
	if !p.colaIntegra(app) || app.IntegrationQueueSize < 2 {
		return 1
	}
	if _, ok := p.repos(app).(forja.TreeReader); !ok {
		return 1
	}
	return min(app.IntegrationQueueSize, store.MaxIntegrationQueue)
}

// cabenMasCandidatos says whether another candidate can be prepared beyond
// the first, with that many already in CI: the app may have more runs going
// at once, and no step waits for a node.
func (p *Platform) cabenMasCandidatos(corren int) bool {
	l := p.limits()
	if corren >= min(l.perApp, l.workers) {
		return false
	}
	return p.EsperanNodo == nil || p.EsperanNodo(integracionEsperaNodo) == 0
}

// mismosArchivos says whether two commits hold exactly the same files.
func (p *Platform) mismosArchivos(ctx context.Context, app *store.App, a, b string) (bool, error) {
	if a == b {
		return true, nil
	}
	r, ok := p.repos(app).(forja.TreeReader)
	if !ok {
		return false, nil
	}
	ta, err := r.TreeSHA(ctx, app.InstallationID, app.Repo, a)
	if err != nil {
		return false, err
	}
	tb, err := r.TreeSHA(ctx, app.InstallationID, app.Repo, b)
	return err == nil && ta != "" && ta == tb, err
}

// soltarCandidato takes a candidate that no longer serves away from its
// entry (which stays in the queue, or leaves it with outcome) and stops its
// run, which would only hold room the next one needs.
func (p *Platform) soltarCandidato(ctx context.Context, app *store.App, item store.IntegrationRequest, outcome string) error {
	if err := p.Store.RetireIntegrationCandidate(ctx, item, outcome); err != nil {
		return err
	}
	if item.RunID == 0 {
		return nil
	}
	if err := p.CancelRun(ctx, item.RunID); err != nil && !errors.Is(err, ErrNotCancellable) {
		p.Log.Warn("integration queue: stop a candidate's run", "app", app.Name, "run", item.RunID, "err", err)
	}
	return nil
}
