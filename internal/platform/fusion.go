package platform

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- merging by itself ----
//
// An app may ask for it (Settings): a branch with an open pull request into
// the default branch is merged by rendimiento once the branch's run passes.
// The yes is a person's: they approve the run in rendimiento (its page, or
// by accepting the encargo that delivered the branch), which opens the pull
// request when there is none. An app may instead take any open pull request
// as the yes (MergeAny), except a dependency update's: Renovate merges what
// its rules allow and leaves the rest for a person. Nor is it the yes for a
// run whose change touches what no step builds or tests (run.Untested,
// cobertura.go), or whose checks failed en seco (run.Dry, enseco.go): only
// a person's approval merges that. With its integration queue on, what
// would be merged is first tested on top of the default branch
// (cola_integra.go). A fork's pull request is
// never merged, and a branch
// nobody approved is only tested. What is merged is the commit that was
// tested and approved, never a newer one.
// The merged branch is deleted, as GitHub's own button offers.

// mergeEvery is how often open pull requests are looked at again: one
// opened after its branch passed is merged within this time.
const mergeEvery = time.Minute

// mergeLoop looks at the open pull requests of the apps that merge by
// themselves, every minute until ctx ends.
func (p *Platform) mergeLoop(ctx context.Context) {
	tick := time.NewTicker(mergeEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if p.Dormido() {
			continue // asleep: nothing is merged until it wakes
		}
		apps, err := p.Store.ListApps(ctx)
		if err != nil {
			continue
		}
		for _, app := range apps {
			if ctx.Err() != nil {
				return
			}
			if err := p.advanceIntegrationQueue(ctx, app); err != nil {
				p.Log.Warn("advance integration queue", "app", app.Name, "err", err)
			}
			if mergesItself(app) {
				p.MergeReady(ctx, app)
			}
		}
	}
}

// MergeReady merges each open pull request of the app whose head passed its
// run, and records on that run what became of it: merged, in conflict with
// the default branch, or refused by GitHub (a review or a check it asks for).
func (p *Platform) MergeReady(ctx context.Context, app *store.App) {
	if !mergesItself(app) {
		return
	}
	pulls, err := p.repos(app).OpenPulls(ctx, app.InstallationID, app.Repo)
	if err != nil {
		p.Log.Warn("merge: list pull requests", "app", app.Name, "err", err)
		return
	}
	cola := p.colaIntegra(app)
	var listos []listoParaIntegrar
	for _, pr := range pulls {
		if pr.Base.Ref != app.DefaultBranch || pr.Head.Ref == app.DefaultBranch || forja.ReservedIntegrationBranch(pr.Head.Ref) || pr.Draft {
			continue
		}
		if fork := pr.Head.Repo.FullName; fork != "" && !strings.EqualFold(fork, app.Repo) {
			continue // a fork's branch may share a name and a commit with ours
		}
		run, err := p.Store.RunAt(ctx, app.ID, pr.Head.Ref, pr.Head.SHA)
		if err != nil || run.Status != store.RunSucceeded || run.Deploy {
			continue // not tested yet
		}
		if run.Merge == store.MergeMerged || run.Merge == store.MergeConflict || run.Merge == store.MergeResolved || run.Merge == store.MergeBroke {
			continue // a conflict only goes away with a new commit, which runs again
		}
		if run.Merge == store.MergeQueued && cola {
			continue // the integration queue has it (cola_integra.go)
		}
		if rp, ok := p.politicaDe(ctx, app, run, &pr); ok {
			if !p.dejaSalir(ctx, app, run, &pr, rp) {
				continue // its policy asks for more people's yes (politicas.go)
			}
		} else if run.ApprovedBy == "" && (!app.MergeAny || depsPull(pr, app) || len(run.Untested) > 0 || run.DryFailed()) {
			continue // nobody said yes in rendimiento; an open pull request is not one for what no step tested, nor for a check that failed en seco
		}
		if !p.othersPassed(ctx, app, pr.Head.Ref, pr.Head.SHA) {
			continue
		}
		listos = append(listos, listoParaIntegrar{run: run, number: pr.Number, branch: pr.Head.Ref})
	}
	if cola {
		p.ordenSugerido(ctx, app, listos) // the order the conflicts box suggests (encargo 109)
	}
	for _, l := range listos {
		p.mergePull(ctx, app, l.run, l.number)
	}
}

// depsPull says whether a pull request is a dependency update (Renovate's,
// Dependabot's). Those tools merge the updates their rules allow by
// themselves; one they left open waits for a person, so an open one is
// never taken as the yes.
func depsPull(pr forja.Change, app *store.App) bool {
	labels := make([]string, 0, len(pr.Labels))
	for _, l := range pr.Labels {
		labels = append(labels, l.Name)
	}
	return kindOf(pr.Head.Ref, app.DefaultBranch, labels) == KindDeps
}

// othersPassed says whether the commit passed in every other app of the
// same repository that ran it: one pull request, all of its apps.
func (p *Platform) othersPassed(ctx context.Context, app *store.App, branch, sha string) bool {
	apps, err := p.Store.AppsForRepo(ctx, app.Repo)
	if err != nil {
		return false
	}
	for _, other := range apps {
		if other.ID == app.ID {
			continue
		}
		if r, err := p.Store.RunAt(ctx, other.ID, branch, sha); err == nil && r.Status != store.RunSucceeded {
			return false
		} else if err != nil && !errors.Is(err, store.ErrNotFound) {
			return false
		}
	}
	return true
}

// mergePull asks GitHub whether the pull request can be merged, merges it
// when it can, and writes the outcome on the run.
func (p *Platform) mergePull(ctx context.Context, app *store.App, run *store.Run, number int) {
	pr, err := p.repos(app).Pull(ctx, app.InstallationID, app.Repo, number)
	if err != nil {
		p.Log.Warn("merge: read pull request", "app", app.Name, "pull", number, "err", err)
		return
	}
	if pr.State != "open" || pr.Head.SHA != run.SHA {
		return // merged or closed by someone, or a newer commit: its own run decides
	}
	state, msg := store.MergeMerged, M("merged pull request #%d", number)
	switch {
	case pr.Mergeable != nil && !*pr.Mergeable:
		// Where both sides only added lines, rendimiento joins them itself
		// and tests the merge; anything else is a person's (or their agent's).
		p.choqueVisto(ctx, app, pr.Head.Ref, run.SHA)
		sha, joined, conflicts, err := p.resolveAddOnly(ctx, app, run, pr.Head.Ref)
		switch {
		case err == nil && sha != "":
			state, msg = store.MergeResolved, M("pull request #%d conflicted with %s only where both sides added lines: rendimiento joined them in %s (%s), and tests it now", number, app.DefaultBranch, shortSHA(sha), strings.Join(joined, ", "))
			p.queueResolved(ctx, app, run, pr.Head.Ref, sha)
		case len(conflicts) > 0:
			state, msg = store.MergeConflict, M("pull request #%d conflicts with %s in %s: not merged", number, app.DefaultBranch, strings.Join(conflicts, ", "))
		default:
			if err != nil {
				p.Log.Info("merge: could not join the conflict", "app", app.Name, "pull", number, "err", err)
			}
			state, msg = store.MergeConflict, M("pull request #%d conflicts with %s: not merged", number, app.DefaultBranch)
		}
	case pr.Mergeable == nil:
		return // GitHub is still working it out: the next look decides
	case pr.MergeableState == "blocked":
		state, msg = store.MergeBlocked, M("pull request #%d waits for what GitHub asks of it (a review, a check): not merged", number)
	case p.colaIntegra(app):
		// It goes in only once it passes on top of the default branch.
		p.encolarIntegracion(ctx, app, run, number, pr.Head.Ref)
		return
	default:
		if err := p.repos(app).MergePull(ctx, app.InstallationID, app.Repo, number, run.SHA); err != nil {
			if errors.Is(err, forja.ErrConflict) {
				return // the branch moved while merging
			}
			state, msg = store.MergeBlocked, M("pull request #%d not merged: %s", number, forja.Says(err))
		} else {
			p.noteMerged(ctx, app, pr.Head.Ref, run.SHA, time.Now())
			p.integradaConPolitica(ctx, app, run, time.Now())
			// The branch did its work.
			if err := p.repos(app).DeleteBranch(ctx, app.InstallationID, app.Repo, pr.Head.Ref); err != nil {
				p.Log.Warn("merge: delete the branch", "app", app.Name, "branch", pr.Head.Ref, "err", err)
			}
		}
	}
	msg = inForjaWords(app, msg)
	if state == run.Merge && state == store.MergeBlocked {
		return // still waiting: nothing new to tell
	}
	if err := p.Store.SetRunMerge(ctx, run.ID, number, state, msg); err != nil {
		p.Log.Error("merge: record", "run", run.ID, "err", err)
		return
	}
	p.publishRun(app, run.ID)
	p.Log.Info("merge", "app", app.Name, "branch", run.Branch, "pull", number, "state", state)
}

// NotApprovable is ApproveMerge's answer for a run whose commit rendimiento
// cannot merge: it says why, for the person.
type NotApprovable struct{ Why string }

func (e *NotApprovable) Error() string { return e.Why }

// ApproveMerge is a person's yes to merging a run's commit: it is written
// on the run, the branch gets a pull request when it has none, and it is
// merged now when the run already passed, or when it does.
func (p *Platform) ApproveMerge(ctx context.Context, runID int64, who string) (*store.Run, error) {
	run, err := p.Store.GetRun(ctx, runID)
	if err != nil {
		return nil, err
	}
	app, err := p.Store.GetAppByID(ctx, run.AppID)
	if err != nil {
		return nil, err
	}
	switch {
	case !mergesItself(app):
		return nil, &NotApprovable{Why: M("this app does not merge by itself (its Settings say who merges)")}
	case forja.ReservedIntegrationBranch(run.Branch):
		return nil, &NotApprovable{Why: M("an integration candidate is only for testing")}
	case run.Deploy || run.Branch == app.DefaultBranch:
		return nil, &NotApprovable{Why: M("a run of the default branch has nothing to merge")}
	case run.Status == store.RunFailed || run.Status == store.RunCancelled:
		return nil, &NotApprovable{Why: M("only a run that passed is merged")}
	case run.Merge == store.MergeMerged:
		return run, nil
	}
	if last, err := p.Store.LastRunOf(ctx, app.ID, run.Branch); err == nil && last.SHA != run.SHA {
		return nil, &NotApprovable{Why: M("the branch has a newer commit: approve its run")}
	}
	title, body := p.pullText(ctx, app, run)
	number, err := p.repos(app).CreatePull(ctx, app.InstallationID, app.Repo, app.DefaultBranch, run.Branch, title, body)
	if err != nil {
		says := forja.Says(err)
		if strings.Contains(says, "No commits between") {
			// Another branch built on this one brought its commits in.
			return nil, &NotApprovable{Why: M("the branch is already in %s: there is nothing left to merge", app.DefaultBranch)}
		}
		return nil, &NotApprovable{Why: inForjaWords(app, M("GitHub did not open the pull request: %s", says))}
	}
	if err := p.Store.AprobarRun(ctx, run.ID, who); err != nil {
		return nil, err
	}
	p.Log.Info("merge approved", "app", app.Name, "branch", run.Branch, "run", run.ID, "pull", number, "by", who)
	p.approveUntested(ctx, app, run, who)
	p.noteMergedDespiteDry(ctx, app, run, who)
	p.publishRun(app, run.ID)
	if run.Status == store.RunSucceeded {
		// GitHub takes a few seconds to say whether a new pull request can
		// be merged: not on the person's request.
		go p.MergeReady(context.WithoutCancel(ctx), app)
	}
	return p.Store.GetRun(ctx, run.ID)
}

// pullText is the title and body of the pull request rendimiento opens for
// a run's branch: the commit's subject (or the branch's name), and what the
// change says of itself in cambios/<branch>.md, when it follows the custom.
func (p *Platform) pullText(ctx context.Context, app *store.App, run *store.Run) (title, body string) {
	title, err := p.repos(app).CommitSubject(ctx, app.InstallationID, app.Repo, run.SHA)
	if err != nil || title == "" {
		title = run.Branch
	}
	b, _ := p.repos(app).FileAt(ctx, app.InstallationID, app.Repo, "cambios/"+run.Branch+".md", run.SHA)
	return title, string(b)
}

// ApproveLinks approves what an accepted encargo delivered: each link to a
// branch of an app that merges by itself (github.com/<repo>/pull/new/<branch>
// or /tree/<branch>) approves that branch's last run. What cannot be merged
// is left as it is.
func (p *Platform) ApproveLinks(ctx context.Context, links []string, who string) {
	for _, link := range links {
		repo, branch, ok := branchLink(link)
		if !ok {
			continue
		}
		apps, err := p.Store.AppsForRepo(ctx, repo)
		if err != nil {
			continue
		}
		for _, app := range apps {
			if !mergesItself(app) {
				continue
			}
			run, err := p.Store.LastRunOf(ctx, app.ID, branch)
			if err != nil {
				continue
			}
			if _, err := p.ApproveMerge(ctx, run.ID, who); err != nil {
				p.Log.Info("merge: encargo's branch not approved", "app", app.Name, "branch", branch, "err", err)
			}
			break // one pull request, all of the repository's apps
		}
	}
}

// branchLink reads the repository and branch out of a link to a branch on
// any forja (see forja.BranchOfLink).
func branchLink(link string) (repo, branch string, ok bool) { return forja.BranchOfLink(link) }

// inForjaWords says a message about a change in the words of the app's
// forja: on GitLab, merge request !7 where GitHub says pull request #7 (and
// a preview of !7); on Bitbucket, the same pull request #7 but Bitbucket's
// name (the Spanish catalog has them all).
func inForjaWords(app *store.App, msg string) string {
	switch app.ForjaOf() {
	case "gitlab":
		return strings.NewReplacer("pull request #", "merge request !", "the pull request", "the merge request", "GitHub", "GitLab",
			"**Preview of #", "**Preview of !", "pull request", "merge request").Replace(msg)
	case "bitbucket":
		return strings.ReplaceAll(msg, "GitHub", "Bitbucket")
	case "forgejo":
		return strings.ReplaceAll(msg, "GitHub", "Forgejo")
	}
	return msg
}
