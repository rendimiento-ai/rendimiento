package platform

import (
	"context"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/choques"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/store"
	"github.com/rendimiento-ai/rendimiento/internal/vueltas"
)

// ---- conflicts and rounds before a merge (encargo 183) ----
//
// What is written down here is only to be measured: failing to write it is
// said in the log and stops nothing.

// baseEspera is how long a run waits for the forja to say what of the
// default branch it holds.
const baseEspera = 10 * time.Second

// Vueltas measures what the app's branches go through before they are
// merged, with the days of tz.
func (p *Platform) Vueltas(ctx context.Context, app *store.App, tz *time.Location) (vueltas.Medida, error) {
	now := time.Now()
	d, err := p.Store.DatosVueltas(ctx, app.ID, vueltas.Inicio(now), tz)
	if err != nil {
		return vueltas.Medida{}, err
	}
	return vueltas.Medir(d, now, tz), nil
}

// anotarBase keeps the last commit of the default branch a branch's run
// holds, the first time it runs: when it changes from one run of the branch
// to the next, the default branch was brought in, merged or rebased onto.
func (p *Platform) anotarBase(ctx context.Context, app *store.App, run *store.Run) {
	if run.Deploy || run.Branch == app.DefaultBranch || run.Event == store.IntegrationCandidateEvent || run.Event == store.JuntasEvent {
		return
	}
	if sha, err := p.Store.RunBase(ctx, run.ID); err != nil || sha != "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, baseEspera)
	defer cancel()
	base, _, err := p.repos(app).MergeBase(ctx, app.InstallationID, app.Repo, app.DefaultBranch, run.SHA)
	if err == nil && base != "" {
		err = p.Store.SetRunBase(ctx, run.ID, base)
	}
	if err != nil {
		p.Log.Warn("rounds: what the run holds of the default branch is not known", "app", app.Name, "run", run.ID, "err", err)
	}
}

// choqueVisto keeps that the forja would not merge a branch's commit into
// the default branch, with the files where they conflict as git would say:
// not the ones rendimiento could not join, which may merge cleanly.
func (p *Platform) choqueVisto(ctx context.Context, app *store.App, branch, sha string) {
	var files []string
	repos := p.repos(app)
	if main, err := repos.BranchSHA(ctx, app.InstallationID, app.Repo, app.DefaultBranch); err == nil && main != "" && main != sha {
		res, err := choques.Merge(ctx, forjaRepo{r: repos, inst: app.InstallationID, repo: app.Repo}, main, sha)
		if err != nil {
			p.Log.Info("conflicts: the files are not known", "app", app.Name, "branch", branch, "err", forja.Says(err))
		}
		files = res.Files
	}
	p.guardarChoqueVisto(ctx, app, branch, sha, files)
}

func (p *Platform) guardarChoqueVisto(ctx context.Context, app *store.App, branch, sha string, files []string) {
	if err := p.Store.GuardarChoqueVisto(ctx, app.ID, branch, sha, files); err != nil {
		p.Log.Warn("conflicts: could not keep it for the trend", "app", app.Name, "branch", branch, "err", err)
	}
}
