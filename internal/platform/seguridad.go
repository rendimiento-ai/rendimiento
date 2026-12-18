package platform

import (
	"context"
	"errors"
	"strings"
	"time"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/revision"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// The security review of each run (encargo 167, decision 303's
// «Seguridad 2»): the run's code, at its commit, is read whole (every
// lockfile, not only what changed) and reviewed by internal/revision. A
// critical advisory or a secret in the code stops it: a deploy is not made,
// and a branch's check fails. A person lets a finding through with a pass,
// saying why (pases_seguridad, like a retention); the rest only warns.

// maxRevisado is the largest file the review reads (lockfiles run large).
const maxRevisado = 8 << 20

// revisarSeguridad reviews a run's code and keeps the review with the run;
// nil when there is no store to keep it in.
func (p *Platform) revisarSeguridad(ctx context.Context, app *store.App, run *store.Run, sp spec.Spec) *revision.Revision {
	if p.Store == nil {
		return nil
	}
	pases, err := p.Store.PasesVivos(ctx, app.ID)
	if err != nil {
		p.Log.Warn("security review: reading the passes", "app", app.Name, "err", err)
	}
	var rev revision.Revision
	files, err := p.repos(app).Files(ctx, app.InstallationID, app.Repo, run.SHA, maxRevisado)
	if err != nil {
		// Unread code is said, never taken for clean; it does not stop the
		// run (the forja's trouble is not the code's).
		rev = revision.Revision{NoRevisado: []string{M("the code: it could not be read at %s: %s", short(run.SHA), err.Error())}, Cuando: time.Now().UTC()}
	} else {
		var osv revision.Consultor
		if p.OSV != nil {
			osv = p.OSV
		}
		rev = revision.Revisar(ctx, revision.Entrada{Archivos: files, Spec: sp, OSV: osv, Pases: pases, Hoy: time.Now()})
		// What the default branch runs is what the security agent crosses
		// with each new advisory (encargo 170).
		if run.Branch == app.DefaultBranch {
			if err := p.Store.GuardarInventario(ctx, app.ID, run.ID, run.SHA, revision.Inventario(files, sp)); err != nil {
				p.Log.Warn("security review: keeping what the app runs", "app", app.Name, "run", run.ID, "err", err)
			}
		}
	}
	if err := p.Store.GuardarRevision(ctx, run.ID, app.ID, rev); err != nil {
		p.Log.Warn("security review: keeping it", "app", app.Name, "run", run.ID, "err", err)
	}
	return &rev
}

// short is a commit's first characters.
func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

// mensajeDetenida is the message of a run the review stopped: what stops
// it, and how a person lets it through.
func mensajeDetenida(rev revision.Revision, deploy bool) string {
	stops := rev.Detienen()
	what := M("a finding")
	if len(stops) > 0 {
		h := stops[0]
		what = h.Title
		if where := h.Evidencia.Donde(); where != "" {
			what = M("%s (%s)", what, where)
		}
		if len(stops) > 1 {
			what = M("%s and %d more", what, len(stops)-1)
		}
	}
	if deploy {
		return M("not deployed: the security review stops it: %s. A person can let it through on the run's page, saying why", what)
	}
	return M("the security review stops it: %s. A person can let it through on the run's page, saying why", what)
}

// ErrSinRazon is a pass with no why.
var ErrSinRazon = errors.New("say why it may pass")

// ErrSinHallazgo is a pass asked for a finding the run's review does not
// have, or one that does not stop it.
var ErrSinHallazgo = errors.New("the run's review has no finding that stops it with that fingerprint")

// DejarPasarSeguridad keeps a person's pass, with why, on the findings of a
// run's review that stop it (all of them when huellas is empty); when none
// is left without one and the run failed for them, it runs again (what
// passed keeps its result), and this time it is deployed. The retried run
// comes back nil when it could not be retried (why, in its error).
func (p *Platform) DejarPasarSeguridad(ctx context.Context, app *store.App, runID int64, huellas []string, razon, por string) ([]revision.Pase, *store.Run, error) {
	if strings.TrimSpace(razon) == "" {
		return nil, nil, ErrSinRazon
	}
	rev, err := p.Store.RevisionDe(ctx, runID)
	sinRevision := errors.Is(err, store.ErrNotFound)
	if sinRevision {
		rev, err = &revision.Revision{}, nil // the copy's review may still stop it
	}
	if err != nil {
		return nil, nil, err
	}
	stops := map[string]revision.Hallazgo{}
	for _, h := range rev.Detienen() {
		stops[h.Huella] = h
	}
	// The review of the running copy (seguridad_viva.go) stops it too.
	copyStops := map[string]bool{}
	if dc, err := p.Store.RunDryCopy(ctx, runID); err == nil && dc.Seguridad != nil {
		for _, h := range dc.Seguridad.Detienen() {
			stops[h.Huella], copyStops[h.Huella] = h, true
		}
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, nil, err
	}
	if sinRevision && len(copyStops) == 0 {
		return nil, nil, store.ErrNotFound
	}
	if len(huellas) == 0 {
		for h := range stops {
			huellas = append(huellas, h)
		}
	}
	var made []revision.Pase
	for _, hu := range huellas {
		h, ok := stops[hu]
		if !ok {
			return made, nil, ErrSinHallazgo
		}
		pase, err := p.Store.DejarPasar(ctx, app.ID, &runID, hu, h.Title, razon, por)
		if errors.Is(err, store.ErrPaseVivo) {
			continue // let through already
		}
		if err != nil {
			return made, nil, err
		}
		made = append(made, pase)
	}
	live, err := p.Store.PasesVivos(ctx, app.ID)
	if err != nil {
		return made, nil, err
	}
	passed := map[string]bool{}
	for _, l := range live {
		passed[l.Huella] = true
	}
	for h := range stops {
		if !passed[h] {
			return made, nil, nil // others still stop it
		}
	}
	run, err := p.Store.GetRun(ctx, runID)
	if err != nil {
		return made, nil, err
	}
	if len(copyStops) > 0 {
		// Only the copy's review kept the branch from merging by itself:
		// the copy passes, and the run's check turns green.
		changed, err := p.dejarPasarCopia(ctx, runID, live)
		if err != nil || !changed {
			return made, nil, err
		}
		p.approveUntested(ctx, app, run, por)
		return made, nil, nil
	}
	if run.Status != store.RunFailed {
		return made, nil, nil
	}
	again, err := p.RetryRun(ctx, runID)
	return made, again, err
}

// LevantarPaseSeguridad lifts a pass: the finding stops runs again.
func (p *Platform) LevantarPaseSeguridad(ctx context.Context, app *store.App, id int64, por string) error {
	return p.Store.LevantarPase(ctx, app.ID, id, por)
}
