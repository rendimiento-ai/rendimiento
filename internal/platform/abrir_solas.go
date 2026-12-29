package platform

import (
	"context"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// openPassedPull opens the pull request of a branch that just passed, in an
// app that asks for it (its Settings). Nobody's yes is written and nothing is
// merged. It opens one per branch, ever: a branch that had a pull request in
// any state (a person closed it, or it was merged) keeps the person's word.
// Where any open pull request is the yes (MergeAny) opening one would merge
// it, so none is opened there. It runs before the branch's copy is made
// (deployPreview), which then finds the pull request.
func (p *Platform) openPassedPull(ctx context.Context, app *store.App, run *store.Run) {
	if !app.OpensPulls || p.Forja == nil || run.Deploy || run.Branch == app.DefaultBranch || (app.AutoMerge && app.MergeAny) ||
		kindOf(run.Branch, app.DefaultBranch, nil) == KindDeps {
		return
	}
	log := p.Log.With("app", app.Name, "branch", run.Branch, "run", run.ID)
	if had, err := p.Store.PullOpenedAlone(ctx, app.ID, run.Branch); err != nil || had {
		if err != nil {
			log.Warn("opening its pull request: what was opened before", "err", err)
		}
		return
	}
	repos := p.repos(app)
	recent, err := repos.RecentPullRequests(ctx, app.InstallationID, app.Repo)
	if err != nil {
		log.Warn("opening its pull request: the ones there are", "err", err)
		return // not known: a person may have closed it
	}
	for _, pr := range recent {
		if pr.Head.Ref == run.Branch && (pr.Head.Repo.FullName == "" || strings.EqualFold(pr.Head.Repo.FullName, app.Repo)) {
			return
		}
	}
	title, body := p.pullText(ctx, app, run)
	number, err := repos.CreatePull(ctx, app.InstallationID, app.Repo, app.DefaultBranch, run.Branch, title, body)
	if err != nil {
		log.Info("its pull request was not opened", "why", forja.Says(err)) // the branch is already in the default one, or someone opened it meanwhile
		return
	}
	if err := p.Store.NotePullOpenedAlone(ctx, app.ID, run.Branch, number); err != nil {
		log.Warn("opening its pull request: keeping it", "err", err)
	}
	p.forgetPulls(app.ID)
	log.Info("pull request opened: the branch passed", "pull", number)
}

// forgetPulls makes the next question about the app's pull requests ask its
// forja again.
func (p *Platform) forgetPulls(appID int64) {
	p.branchPullsCache.mu.Lock()
	delete(p.branchPullsCache.byApp, appID)
	p.branchPullsCache.mu.Unlock()
}
