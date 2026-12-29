package platform

import (
	"context"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Peldaños (decision 306, encargo 172): a branch climbs from «Cada envío»
// (a push) to «En revisión» (an open pull request), «Lista para integrar»
// (approved, or in the merge queue) and «Principal» (merged). Each step
// runs from a rung (spec: from:); below it the step waits, and when the
// branch climbs the same run goes back to the queue on the same commit and
// runs only what waited.

// mergeQueuePrefix is the branch GitHub's merge queue tests a commit on.
const mergeQueuePrefix = "gh-readonly-queue/"

// peldanoDe is the rung a run stands on. The default branch is «Principal»;
// the integration queue, GitHub's merge queue and a run a person asked for
// are «Lista para integrar»; a branch is «En revisión» while its pull
// request is open (not a draft) and «Lista» once it is approved. When the
// forja cannot say, the run stands on «Lista»: everything but main runs, as
// before rungs, rather than waiting on an answer that did not come.
//
// alto is the highest rung below «Principal» a step of the run needs: the
// pull request's reviews are only asked for when one waits for «Lista».
func (p *Platform) peldanoDe(ctx context.Context, app *store.App, run *store.Run, alto int) int {
	switch {
	case run.Deploy:
		return spec.RungMain
	case run.ListaPor != "":
		// Someone who may merge it said it is ready (a_pedido.go).
		return spec.RungReady
	case run.Event == store.IntegrationCandidateEvent || run.Event == store.IntegrationPublicationEvent || run.Event == store.JuntasEvent,
		strings.HasPrefix(run.Branch, mergeQueuePrefix), run.Event == "manual":
		return spec.RungReady
	}
	e, ok := p.recentPulls(ctx, app)
	if !ok {
		return spec.RungReady
	}
	pr, has := e.pulls[run.Branch]
	if !has || !pr.open || pr.draft {
		return spec.RungPush
	}
	if a, ok := p.repos(app).(forja.Aprobaciones); ok && alto >= spec.RungReady {
		yes, err := a.Aprobada(ctx, app.InstallationID, app.Repo, pr.number, run.SHA)
		if err != nil {
			p.Log.Warn("rungs: could not read the pull request's reviews", "app", app.Name, "pull", pr.number, "err", err)
		}
		if yes {
			return spec.RungReady
		}
	}
	return spec.RungReview
}

// esperaMensaje is what a step that waits for rung desde says.
func esperaMensaje(desde int) string {
	switch desde {
	case spec.RungReview:
		return M("waits for «In review»: it runs once the branch has an open pull request")
	case spec.RungReady:
		return M("waits for «Ready to integrate»: it runs once the pull request is approved")
	default:
		return M("waits for «On main»: it runs when the change reaches the default branch")
	}
}

// esperaResumen is the run's message when it passed its rung while steps
// (ids) wait for a higher one, espera, below «Principal».
func esperaResumen(peldano, espera int, ids []string) string {
	pasos := strings.Join(ids, ", ")
	switch {
	case peldano == spec.RungPush && espera == spec.RungReview:
		return M("passed «Every push»; waiting for «In review»: %s", pasos)
	case peldano == spec.RungPush:
		return M("passed «Every push»; waiting for «Ready to integrate»: %s", pasos)
	default:
		return M("passed «In review»; waiting for «Ready to integrate»: %s", pasos)
	}
}

// subioMensaje is the run's message when the branch climbed to rung n.
func subioMensaje(n int) string {
	if n == spec.RungReview {
		return M("the branch climbed to «In review»: running what waited for it")
	}
	return M("the branch climbed to «Ready to integrate»: running what waited for it")
}

// subioListaMensaje is the run's message when por climbed the branch to
// «Lista para integrar» without an approval (a_pedido.go).
func subioListaMensaje(por string) string {
	return M("%s climbed the branch to «Ready to integrate»: running what waited for it", por)
}

// esperanAntesDeMain is the lowest rung below «Principal» that waiting
// steps wait for (0: none), with every step that waits below «Principal».
func esperanAntesDeMain(waiting []pipeline.Step) (int, []string) {
	low := 0
	var ids []string
	for _, st := range waiting {
		if st.Desde >= spec.RungMain {
			continue
		}
		if low == 0 || st.Desde < low {
			low = st.Desde
		}
		ids = append(ids, st.ID)
	}
	return low, ids
}

// esperaBuild reports whether a build waits: the run has not every image,
// so nothing that needs them (a copy, a check en seco) can start.
func esperaBuild(waiting []pipeline.Step) bool {
	for _, st := range waiting {
		if st.Kind == pipeline.KindBuild {
			return true
		}
	}
	return false
}

// SubirRama climbs a branch: a pull request was opened, made ready for
// review, asked for a review or approved. The branch's latest run of its
// head goes back to the queue at the new rung when steps of it waited, and
// runs only those. A run still going climbs when it ends (execute asks
// again).
func (p *Platform) SubirRama(ctx context.Context, repo, branch, headRepo string) {
	if p.Store == nil || branch == "" || (headRepo != "" && !strings.EqualFold(headRepo, repo)) {
		return
	}
	apps, err := p.Store.AppsForRepo(ctx, repo)
	if err != nil {
		return
	}
	for _, a := range apps {
		if branch == a.DefaultBranch {
			continue
		}
		// The pull request changed: what the forja said before is old.
		p.branchPullsCache.mu.Lock()
		delete(p.branchPullsCache.byApp, a.ID)
		p.branchPullsCache.mu.Unlock()
		last, err := p.Store.LastRunOf(ctx, a.ID, branch)
		if err != nil || last.Deploy {
			continue
		}
		p.subir(ctx, a, last)
	}
}

// subir puts a run that passed with steps waiting back in the queue when
// its branch now stands on a higher rung.
func (p *Platform) subir(ctx context.Context, app *store.App, run *store.Run) {
	if run.Status != store.RunSucceeded || run.Peldano == 0 || run.Peldano >= spec.RungMain {
		return
	}
	if fresh, err := p.Store.GetRun(ctx, run.ID); err == nil {
		run.ListaPor = fresh.ListaPor // «/rendimiento lista» given while it ran
	}
	n := p.peldanoDe(ctx, app, run, spec.RungReady)
	if n <= run.Peldano {
		return
	}
	msg := subioMensaje(n)
	if n == spec.RungReady && run.ListaPor != "" {
		msg = subioListaMensaje(run.ListaPor)
	}
	ok, err := p.Store.SubirRun(ctx, run.ID, n, msg)
	if err != nil {
		p.Log.Error("rungs: could not queue the run again", "app", app.Name, "run", run.ID, "err", err)
		return
	}
	if ok {
		p.Log.Info("rungs: the branch climbed", "app", app.Name, "run", run.ID, "rung", n)
		p.publishRun(app, run.ID)
		p.despertar()
	}
}
