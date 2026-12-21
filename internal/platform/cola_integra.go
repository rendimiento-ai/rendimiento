package platform

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- testing on top of the default branch before merging (encargo 118) ----
//
// A branch that passes alone can still break the default branch once it
// is merged next to another one that also passed alone: a test's golden
// file, two changes that only fail together (Ruta 266). An app that merges
// by itself can ask for its integration queue (Settings): when a person,
// or a policy, says merge, the pull request does not go in at once. It
// enters the app's queue at the head that was approved; the worker
// (integration.go) merges the default branch with it on a temporary branch,
// runs the app's steps on that commit, and merges the pull request only if
// they pass and the default branch is still the commit it was tested on.
// If the default branch moved meanwhile, the candidate is made again on
// top of the new one. If the tests fail, the pull request leaves the queue,
// its run says so, and the agent of the encargo that delivered the branch
// is asked, in a comment on its encargo, to bring the default branch in and
// fix it, the way "Ask it to update it" does (encargo 109). The default
// branch only ever gets what passed on top of it.
//
// They go in the order they were approved; the ones approved in the same
// minute, in the order the conflicts box suggests (encargo 109). How several
// are tested at once, each on top of the ones ahead of it, is in
// cola_especula.go (encargo 184).

// colaIntegra says whether the app merges through its integration queue:
// it merges by itself, it asked for the queue, and its forja can make a
// candidate (GitHub today).
func (p *Platform) colaIntegra(app *store.App) bool {
	if app == nil || !app.IntegrationQueue || !mergesItself(app) {
		return false
	}
	_, ok := p.repos(app).(forja.IntegrationMerger)
	return ok
}

// PuedeColaIntegra says whether the app's forja can test a candidate on top
// of the default branch, which the queue needs.
func (p *Platform) PuedeColaIntegra(app *store.App) bool {
	_, ok := p.repos(app).(forja.IntegrationMerger)
	return ok
}

// encolarIntegracion puts a pull request rendimiento was going to merge in
// the app's integration queue, at the head whose run passed, and says so on
// the run.
func (p *Platform) encolarIntegracion(ctx context.Context, app *store.App, run *store.Run, number int, branch string) {
	who := run.ApprovedBy
	if who == "" {
		who = "rendimiento" // the app's rule (any open pull request) or its policy
	}
	if _, err := p.Store.QueueIntegrationToMerge(ctx, app.ID, int64(number), branch, run.SHA, who); err != nil {
		if !errors.Is(err, store.ErrIntegrationQueueOpen) {
			p.Log.Warn("integration queue: could not queue", "app", app.Name, "pull", number, "err", err)
		}
		// An entry for an older head is still open: the worker retires it,
		// and the next look queues this one.
		return
	}
	msg := inForjaWords(app, M("pull request #%d waits in the integration queue: it is tested on top of %s before it is merged", number, app.DefaultBranch))
	if err := p.Store.SetRunMerge(ctx, run.ID, number, store.MergeQueued, msg); err != nil {
		p.Log.Error("integration queue: record", "run", run.ID, "err", err)
		return
	}
	p.publishRun(app, run.ID)
	p.Log.Info("integration queue: queued", "app", app.Name, "branch", branch, "pull", number, "sha", shortSHA(run.SHA))
}

// ordenSugerido sorts the pull requests about to be queued in the order the
// conflicts box suggests for their encargos (encargo 109): what is known of
// it now, without waiting. The ones it does not name keep their order,
// after the ones it does.
func (p *Platform) ordenSugerido(ctx context.Context, app *store.App, listos []listoParaIntegrar) {
	if len(listos) < 2 {
		return
	}
	m, err := p.Choques(ctx, app, 0)
	if err != nil {
		return
	}
	turno := map[int64]int{}
	for i, e := range m.Order() {
		turno[e] = i
	}
	pos := func(l listoParaIntegrar) int {
		if t, ok := turno[store.EncargoOfBranch(l.branch)]; ok {
			return t
		}
		return len(turno)
	}
	sort.SliceStable(listos, func(i, j int) bool { return pos(listos[i]) < pos(listos[j]) })
}

// listoParaIntegrar is a pull request MergeReady is about to merge (or to
// queue), with its run.
type listoParaIntegrar struct {
	run    *store.Run
	number int
	branch string
}

// integrarCandidato merges a queued pull request whose candidate passed on
// top of the default branch, which is at main and holds the files of its
// base: GitHub merges the head that was approved, never a newer one.
func (p *Platform) integrarCandidato(ctx context.Context, app *store.App, repo forja.Repos, item store.IntegrationRequest, main string) error {
	if !mergesItself(app) {
		// Nobody merges by itself any more: the pull request waits for a person.
		return p.Store.RetireIntegrationCandidate(ctx, item, "superseded")
	}
	source, err := p.Store.RunAt(ctx, app.ID, item.Branch, item.Head)
	if err != nil {
		return err
	}
	if err := repo.MergePull(ctx, app.InstallationID, app.Repo, item.Pull, item.Head); err != nil {
		if errors.Is(err, forja.ErrConflict) {
			return nil // the head moved while merging: the next look takes it out
		}
		// GitHub refuses it (a review, a check it asks for): it leaves the
		// queue so the ones behind it are not held up, and the run says why.
		if rerr := p.Store.RetireIntegrationCandidate(ctx, item, "failed"); rerr != nil {
			return rerr
		}
		p.anotarFusion(ctx, app, source, item.Pull, store.MergeBlocked,
			M("pull request #%d passed on top of %s but was not merged: %s", item.Pull, app.DefaultBranch, forja.Says(err)))
		return nil
	}
	now := time.Now()
	if err := p.Store.RetireIntegrationCandidate(ctx, item, "merged"); err != nil {
		p.Log.Error("integration queue: record the merge", "app", app.Name, "pull", item.Pull, "err", err)
	}
	p.noteMerged(ctx, app, item.Branch, item.Head, now)
	p.choqueResueltoEnLaRama(ctx, app, item.Pull, item.Branch, item.Head)
	p.integradaConPolitica(ctx, app, source, now)
	if err := repo.DeleteBranch(ctx, app.InstallationID, app.Repo, item.Branch); err != nil {
		p.Log.Warn("merge: delete the branch", "app", app.Name, "branch", item.Branch, "err", err)
	}
	p.anotarFusion(ctx, app, source, item.Pull, store.MergeMerged,
		M("merged pull request #%d after its tests passed on top of %s (run #%d)", item.Pull, app.DefaultBranch, item.RunID))
	// The tested commit and the merged one have the same files only if
	// nothing else went into the default branch in between.
	if head, err := repo.BranchSHA(ctx, app.InstallationID, app.Repo, app.DefaultBranch); err == nil {
		if parent, err := repo.FirstParent(ctx, app.InstallationID, app.Repo, head); err == nil && parent != "" && parent != main && head != item.Head {
			p.Log.Warn("integration queue: the default branch moved while merging", "app", app.Name, "pull", item.Pull, "tested_on", shortSHA(main), "parent", shortSHA(parent))
		}
	}
	p.Log.Info("integration queue: merged", "app", app.Name, "branch", item.Branch, "pull", item.Pull, "candidate_run", item.RunID)
	return nil
}

// integracionFallida takes a pull request out of the queue because its
// candidate failed on top of the default branch (candidate is its run), or
// because it no longer merges with it (candidate nil). A conflict is
// resolved if rendimiento can (resolveConflict): the merge is committed on
// the branch, tested as any of its commits, and comes back to the queue when
// it passes, with what its app asks for to go in. Else the run says so, and
// an agent is asked to update the branch; the queue goes on either way.
func (p *Platform) integracionFallida(ctx context.Context, app *store.App, item store.IntegrationRequest, candidate *store.Run) error {
	if candidate == nil && item.Publish {
		return p.integracionChoca(ctx, app, item)
	}
	if err := p.Store.RetireIntegrationCandidate(ctx, item, "failed"); err != nil {
		return err
	}
	if !item.Publish || candidate == nil {
		return nil // a test a person asked for: its page says how it went
	}
	source, err := p.Store.RunAt(ctx, app.ID, item.Branch, item.Head)
	if err != nil {
		return err
	}
	failed, _ := p.Store.FailedSteps(ctx, candidate.ID)
	steps := strings.Join(failed, ", ")
	if steps == "" {
		steps = string(candidate.Status)
	}
	state, msg := store.MergeBroke, M("pull request #%d passed alone, but its tests failed on top of %s in run #%d (%s): not merged", item.Pull, app.DefaultBranch, candidate.ID, steps)
	p.anotarFusion(ctx, app, source, item.Pull, state, msg)
	p.avisarAgente(ctx, app, item, candidate, failed)
	p.Log.Info("integration queue: left the queue", "app", app.Name, "branch", item.Branch, "pull", item.Pull, "state", state)
	return nil
}

// integracionChoca takes out of the queue a pull request that does not merge
// with the default branch, resolved by rendimiento or handed to an agent.
func (p *Platform) integracionChoca(ctx context.Context, app *store.App, item store.IntegrationRequest) error {
	p.choqueVisto(ctx, app, item.Branch, item.Head) // for the app's trend (encargo 183)
	source, err := p.Store.RunAt(ctx, app.ID, item.Branch, item.Head)
	if err != nil {
		return err
	}
	if !mergesItself(app) {
		// Nobody merges by itself any more: its branch is not touched.
		if err := p.Store.RetireIntegrationCandidate(ctx, item, "failed"); err != nil {
			return err
		}
		p.anotarFusion(ctx, app, source, item.Pull, store.MergeConflict, M("pull request #%d conflicts with %s: not merged", item.Pull, app.DefaultBranch))
		return nil
	}
	sha, joined, conflicts, err := p.resolveConflict(ctx, app, source, item.Branch)
	if err == nil && sha != "" {
		if err := p.Store.RetireIntegrationCandidate(ctx, item, "superseded"); err != nil {
			return err
		}
		p.anotarFusion(ctx, app, source, item.Pull, store.MergeResolved, joined.mensaje(item.Pull, app.DefaultBranch, sha))
		p.resuelto(ctx, app, source, item.Branch, sha, joined)
		p.Log.Info("integration queue: conflict resolved", "app", app.Name, "branch", item.Branch, "pull", item.Pull, "sha", shortSHA(sha))
		return nil
	}
	if errors.Is(err, forja.ErrConflict) {
		return nil // the branch moved meanwhile: the next look takes it out
	}
	if err != nil {
		p.Log.Info("integration queue: could not join the conflict", "app", app.Name, "pull", item.Pull, "err", err)
	}
	if err := p.Store.RetireIntegrationCandidate(ctx, item, "failed"); err != nil {
		return err
	}
	p.anotarFusion(ctx, app, source, item.Pull, store.MergeConflict, p.choca(ctx, app, source, item.Pull, item.Branch, conflicts))
	p.Log.Info("integration queue: left the queue", "app", app.Name, "branch", item.Branch, "pull", item.Pull, "state", store.MergeConflict, "files", conflicts)
	return nil
}

// anotarFusion writes on a run what became of its pull request in the
// queue, in the words of the app's forja, and tells whoever watches it.
func (p *Platform) anotarFusion(ctx context.Context, app *store.App, run *store.Run, pull int, state, msg string) {
	if err := p.Store.SetRunMerge(ctx, run.ID, pull, state, inForjaWords(app, msg)); err != nil {
		p.Log.Error("integration queue: record", "run", run.ID, "err", err)
		return
	}
	p.publishRun(app, run.ID)
}

// avisarAgente asks the agent of the encargo that delivered the branch, in
// a comment on it, to bring the default branch in and fix what broke (it
// reads it in ruta_inicio and encargo_leer). A person's branch has no
// encargo: its run says it.
func (p *Platform) avisarAgente(ctx context.Context, app *store.App, item store.IntegrationRequest, candidate *store.Run, failed []string) {
	n := store.EncargoOfBranch(item.Branch)
	if n == 0 {
		return
	}
	e, err := p.Store.Encargo(ctx, n)
	if err != nil || e.App != app.Name || e.OrgID != app.OrgID {
		return
	}
	steps := strings.Join(failed, ", ")
	if steps == "" {
		steps = "sin paso marcado"
	}
	body := fmt.Sprintf("Su rama %s pasó sola, pero al probarla encima de %s falló en la ejecución %d (%s), así que salió de la cola de integración y no se integró. "+
		"Traiga %s a su rama, corrija lo que se rompe al juntarlas y vuelva a correr sus pruebas. Cuando pase, una persona la aprueba otra vez y vuelve a la cola. Luego responda este comentario.",
		item.Branch, app.DefaultBranch, candidate.ID, steps, app.DefaultBranch)
	if _, err := p.Store.ComentarEncargo(ctx, app.OrgID, n, "rendimiento", body); err != nil {
		p.Log.Warn("integration queue: could not tell the agent", "app", app.Name, "encargo", n, "err", err)
	}
}
