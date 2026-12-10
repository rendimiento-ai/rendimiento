package platform

import (
	"context"
	"strings"
	"time"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- tested once ----
//
// A push to the default branch is often the very files a branch's run (or
// an integration candidate's) already tested: a branch that was up to date
// with it, merged. Its tests are not run again then: its test steps and
// the tasks a branch runs are skipped, saying which run passed them; the
// builds, the tasks of deploys only and the deploy go on as always.

// Within how long, and among how many of an app's latest passed runs, a
// push to the default branch looks for the same files.
const (
	yaProbadoDias = 7
	yaProbadoRuns = 5
)

// yaProbado is a run that passed off the default branch with exactly the
// files of the deploy run's commit, or nil (a push's only). The files are the same when
// the forja lists no change between the two commits either way: one way
// alone, read from where the two meet, could hide a commit that went back.
func (p *Platform) yaProbado(ctx context.Context, app *store.App, run *store.Run) *store.Run {
	if !run.Deploy || run.Event != "push" || !fullSHA.MatchString(run.SHA) {
		// A run by hand runs everything, as asked.
		return nil
	}
	runs, err := p.Store.PassedBranchRuns(ctx, app.ID, app.DefaultBranch, time.Now().AddDate(0, 0, -yaProbadoDias), yaProbadoRuns)
	if err != nil {
		p.Log.Warn("tested once: the runs that passed", "app", app.Name, "err", err)
		return nil
	}
	repo := p.repos(app)
	same := func(base, head string) bool {
		files, complete, err := repo.ChangedFiles(ctx, app.InstallationID, app.Repo, base, head)
		return err == nil && complete && len(files) == 0
	}
	for _, r := range runs {
		if !fullSHA.MatchString(r.SHA) {
			continue
		}
		if r.SHA == run.SHA || (same(r.SHA, run.SHA) && same(run.SHA, r.SHA)) {
			return r
		}
	}
	return nil
}

// probadoAntes are the steps of a deploy run that an earlier run of the
// same files passed, by step, with why they are skipped: its test steps
// and the tasks a branch runs too (not those of deploys only).
func probadoAntes(sp spec.Spec, steps []pipeline.Step, before *store.Run) map[string]string {
	if before == nil {
		return nil
	}
	soloDespliegue := map[string]bool{}
	for _, t := range sp.Tasks {
		if t.When == spec.TaskOnDeploy {
			soloDespliegue[pipeline.TaskStepID(t.Name)] = true
		}
	}
	why := M("passed on run #%d (%s), with the same files as this commit", before.ID, before.Branch)
	skip := map[string]string{}
	for _, st := range steps {
		if st.Kind == pipeline.KindTest || (st.Kind == pipeline.KindTask && !soloDespliegue[st.ID]) {
			skip[st.ID] = why
		}
	}
	return skip
}

// tareasSinTocar are the tasks a branch's run skips, with why: those whose
// folder and watch paths the branch does not change against the default
// branch, as a push to it skips those unchanged since the last release.
// None when the branch changes rendimiento.yaml, its files are not all
// known, or the app has no release yet (the default branch never passed
// them).
func (p *Platform) tareasSinTocar(ctx context.Context, app *store.App, run *store.Run, sp spec.Spec) map[string]string {
	if run.Deploy || run.Event == store.IntegrationCandidateEvent {
		return nil
	}
	if _, err := p.Store.LatestRelease(ctx, app.ID); err != nil {
		return nil
	}
	files, complete, ok := p.branchFiles(ctx, app, run)
	if !ok || !complete {
		return nil
	}
	for _, f := range files {
		if f == spec.FileName {
			return nil
		}
	}
	skip := map[string]string{}
	for _, t := range sp.Tasks {
		if t.Deploys() || t.When == spec.TaskOnDeploy || touched(files, t.Path, t.Watch) {
			continue
		}
		skip[pipeline.TaskStepID(t.Name)] = M("nothing under %s changed on this branch", strings.Join(append([]string{t.Path}, t.Watch...), ", "))
	}
	return skip
}
