package platform

import (
	"context"
	"strings"
	"time"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/revision"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// The security review of a branch's running copy (encargo 168, decision
// 303's «Seguridad 3»). Once the copy runs the commit, internal/revision
// looks at it from outside, as anyone could, with GET and OPTIONS requests
// only: its headers, TLS, what answers without signing in, cookies, errors
// and CORS. It never reaches production: only the copy's address and its
// service inside the cluster. A critical finding (an open .env, a
// debugger's console) fails the copy, so the branch is not merged by
// itself; a person lets it through with a pass, as in the code review, or
// merges it anyway.

// revisionCopiaTiempo is the most the review of a copy may take.
const revisionCopiaTiempo = 3 * time.Minute

// revisarCopia reviews the running copy and records it on the run's copy:
// a review that stops it fails the copy (PorSeguridad says it was only
// that).
func (p *Platform) revisarCopia(ctx context.Context, app *store.App, run *store.Run, c copia, copySpec spec.Spec, copias Copias, set func(func(*store.DryCopy))) {
	revisar := p.RevisarCopia
	if revisar == nil {
		return // this server does not review copies (tests)
	}
	in := p.entradaViva(ctx, app, run, c, copySpec, copias)
	rctx, cancel := context.WithTimeout(ctx, revisionCopiaTiempo)
	defer cancel()
	rev := revisar(rctx, in)
	p.Log.Info("en seco: security review of the copy", "app", app.Name, "run", run.ID, "copy", c.name(),
		"findings", len(rev.Hallazgos), "stops", rev.Detenida)
	set(func(dc *store.DryCopy) {
		dc.Seguridad = &rev
		if rev.Detenida && !dc.Failed {
			dc.Failed, dc.PorSeguridad = true, true
			dc.Note = copyReviewNote(&store.Run{Dry: &store.DryRun{Copy: dc}})
		}
	})
}

// entradaViva is what the review of a copy reads: its address, its service
// inside the cluster, the headers the platform puts on it, the routes its
// code marks private and the app's passes.
func (p *Platform) entradaViva(ctx context.Context, app *store.App, run *store.Run, c copia, copySpec spec.Spec, copias Copias) revision.EntradaViva {
	in := revision.EntradaViva{Publica: copias.URL(copySpec, c), Interna: servicioInterno(copySpec, c.name()), Hoy: time.Now()}
	if p.Config.Encabezados {
		in.Encabezados = copySpec.SecurityHeaders(strings.HasPrefix(in.Publica, "https://"))
	}
	if p.Store != nil {
		pases, err := p.Store.PasesVivos(ctx, app.ID)
		if err != nil {
			p.Log.Warn("security review of the copy: reading the passes", "app", app.Name, "err", err)
		}
		in.Pases = pases
	}
	if files, err := p.repos(app).Files(ctx, app.InstallationID, app.Repo, run.SHA, maxRevisado); err == nil {
		in.Privadas = revision.RutasPrivadas(files)
	} else {
		p.Log.Warn("security review of the copy: reading the code for its private routes", "app", app.Name, "err", err)
	}
	return in
}

// servicioInterno is the copy's service with an address inside the cluster
// (the one with a domain first), "" when it has none.
func servicioInterno(copySpec spec.Spec, ns string) string {
	var elegido *spec.Service
	for i := range copySpec.Services {
		s := &copySpec.Services[i]
		if s.Replicas == 0 || s.Port == 0 {
			continue
		}
		if elegido == nil || s.Domain != "" && elegido.Domain == "" {
			elegido = s
		}
	}
	if elegido == nil {
		return ""
	}
	// The Service's port 80 forwards to the app's port (render).
	return "http://" + elegido.Name + "." + ns + ".svc.cluster.local"
}

// dejarPasarCopia: once no finding of the copy's review stops it, and the
// review was the only reason the copy failed, the copy passes and the
// branch may merge by itself again. True when it changed.
func (p *Platform) dejarPasarCopia(ctx context.Context, runID int64, live []revision.Pase) (bool, error) {
	pases := map[string]revision.Pase{}
	for _, l := range live {
		pases[l.Huella] = l
	}
	run, err := p.Store.GetRun(ctx, runID)
	if err != nil || run.Dry == nil || run.Dry.Copy == nil {
		return false, err
	}
	dc := *run.Dry.Copy
	if dc.Seguridad == nil || !dc.PorSeguridad || !dc.Failed {
		return false, nil
	}
	for _, h := range dc.Seguridad.Detienen() {
		if _, ok := pases[h.Huella]; !ok {
			return false, nil
		}
	}
	rev := *dc.Seguridad
	rev.Hallazgos = append([]revision.Hallazgo(nil), rev.Hallazgos...)
	rev.Detenida = false
	for i := range rev.Hallazgos {
		if pase, ok := pases[rev.Hallazgos[i].Huella]; ok && rev.Hallazgos[i].Detiene && rev.Hallazgos[i].Pase == nil {
			rev.Hallazgos[i].Pase = &pase
		}
	}
	dc.Seguridad, dc.Failed, dc.PorSeguridad, dc.Note = &rev, false, false, ""
	pubFailed := false
	for _, t := range run.Dry.Tasks {
		pubFailed = pubFailed || t.Status != store.TaskSucceeded
	}
	return true, p.Store.SetRunDryCopy(ctx, runID, dc, pubFailed)
}

// copyReviewStops are the findings of the copy's review that stop it.
func copyReviewStops(run *store.Run) []revision.Hallazgo {
	if c := dryCopyOf(run); c != nil && c.Seguridad != nil {
		return c.Seguridad.Detienen()
	}
	return nil
}

// copyReviewNote is how a run's page and the Ruta say what the copy's
// review found that stops it.
func copyReviewNote(run *store.Run) string {
	stops := copyReviewStops(run)
	if len(stops) == 0 {
		return ""
	}
	what := stops[0].Title
	if where := stops[0].Evidencia.Donde(); where != "" {
		what = M("%s (%s)", what, where)
	}
	if len(stops) > 1 {
		what = M("%s and %d more", what, len(stops)-1)
	}
	return M("the security review of the running copy stops it: %s", what)
}
