package platform

import (
	"context"
	"errors"
	"path"
	"strconv"
	"strings"
	"time"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/imagen"
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- Base images without this architecture (Ruta 204) ----
//
// A new version of a public image is sometimes published for amd64 first,
// and for arm64 hours later. A Renovate branch that moves to it in between
// failed half way through its build, with BuildKit's «no match for platform
// in manifest». The run's Dockerfiles are read before anything is built,
// and the registry asked about each base image: when one lacks the
// cluster's architecture, the run says which, where it is named, and waits.
// It is looked at again by itself, and runs again once the image is there.
//
// Only a clear no stops a build. An image that could not be asked about (a
// registry that does not answer, that wants a password or that limits how
// often it is asked) is built as before, and BuildKit has the last word.

// basesEvery is how often the images runs wait for are asked about again,
// and basesPlazo how long a run waits for one before it stops.
const (
	basesEvery = 30 * time.Minute
	basesPlazo = 7 * 24 * time.Hour
)

// baseQueFalta is a base image a build step needs and cannot have yet.
type baseQueFalta struct {
	Paso    string
	Archivo string // the Dockerfile, from the repository's root
	imagen.Base
}

// basesQueFaltan are the base images of the builds about to run that their
// registry does not have for the architecture they need, a step's first.
func (p *Platform) basesQueFaltan(ctx context.Context, app *store.App, run *store.Run, steps []pipeline.Step) []baseQueFalta {
	if p.ImagenBase == nil {
		return nil
	}
	var out []baseQueFalta
	for _, st := range steps {
		if st.Kind != pipeline.KindBuild || st.Builder == spec.BuilderRailpack {
			continue
		}
		archivo := path.Join(st.Path, st.Dockerfile)
		raw, err := p.repos(app).FileAt(ctx, app.InstallationID, app.Repo, archivo, run.SHA)
		if err != nil {
			continue // Railpack builds it, or the build says what is wrong
		}
		for _, b := range imagen.Bases(string(raw), st.BuildArgs, pipeline.Arquitectura()) {
			tiene, err := p.ImagenBase(ctx, b.Imagen, b.Arch)
			if err != nil {
				p.Log.Info("base image: could not tell its architectures; building anyway", "app", app.Name, "run", run.ID, "image", b.Imagen, "err", err)
				continue
			}
			if !tiene {
				out = append(out, baseQueFalta{Paso: st.ID, Archivo: archivo, Base: b})
				break
			}
		}
	}
	return out
}

// esperarBases leaves a run's steps as they stay while it waits: the builds
// without their base image waiting, saying for which, and the others not
// run.
func (p *Platform) esperarBases(run *store.Run, steps []pipeline.Step, bases []baseQueFalta) map[string]pipeline.StepResult {
	falta := map[string]baseQueFalta{}
	for _, b := range bases {
		falta[b.Paso] = b
	}
	results := map[string]pipeline.StepResult{}
	for _, st := range steps {
		now := time.Now()
		r := pipeline.StepResult{Status: pipeline.StatusSkipped, Started: now, Finished: now,
			Message: M("not run: %s waits for its base image", bases[0].Paso)}
		if b, ok := falta[st.ID]; ok {
			r = pipeline.StepResult{Status: pipeline.StatusWaiting,
				Message: M("waits for %s: it is not published for %s yet (%s, line %d)", b.Imagen, b.Arch, b.Archivo, b.Linea)}
		}
		results[st.ID] = r
		p.StepUpdate(strconv.FormatInt(run.ID, 10), st.ID, r)
	}
	return results
}

// baseMensaje is the message of a run that waits for its base images; sola
// says that it runs again by itself.
func baseMensaje(bases []baseQueFalta, sola bool) string {
	var que []string
	visto := map[string]bool{}
	for _, b := range bases {
		if !visto[b.Imagen] {
			visto[b.Imagen] = true
			que = append(que, b.Imagen)
		}
	}
	if sola {
		return M("waiting for a base image not published for %s yet: %s. It is looked at again by itself and runs when it is there; to go on now, use an earlier version", bases[0].Arch, strings.Join(que, ", "))
	}
	return M("a base image is not published for %s yet: %s. Use an earlier version, or try again later", bases[0].Arch, strings.Join(que, ", "))
}

// guardarEspera keeps that a run waits for its base images, so it runs
// again by itself (revisarBases); false when it could not be kept.
func (p *Platform) guardarEspera(ctx context.Context, run *store.Run, bases []baseQueFalta) bool {
	e := store.EsperaImagen{RunID: run.ID, Desde: time.Now()}
	for _, b := range bases {
		e.Imagenes = append(e.Imagenes, store.ImagenQueFalta{Imagen: b.Imagen, Arch: b.Arch})
	}
	if err := p.Store.EsperarImagen(ctx, e); err != nil {
		p.Log.Error("base image: keeping that the run waits", "run", run.ID, "err", err)
		return false
	}
	return true
}

// imagenBaseLoop looks at the runs that wait for a base image until ctx
// ends.
func (p *Platform) imagenBaseLoop(ctx context.Context) {
	if p.ImagenBase == nil {
		return
	}
	every := p.BaseEvery
	if every <= 0 {
		every = basesEvery
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		p.revisarBases(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// revisarBases asks again about the images runs wait for: a run whose
// images are all there runs again what it had left. A run its branch left
// behind (a newer commit or run, or someone retried it) no longer waits,
// and neither does one that waited basesPlazo: then its dependency update
// gets its report, for a person to decide.
func (p *Platform) revisarBases(ctx context.Context, now time.Time) {
	esperas, err := p.Store.EsperasDeImagen(ctx)
	if err != nil {
		if ctx.Err() == nil {
			p.Log.Warn("base image: the runs that wait", "err", err)
		}
		return
	}
	for _, e := range esperas {
		run, err := p.Store.GetRun(ctx, e.RunID)
		if err != nil {
			continue // gone with its app, or asked again next time
		}
		if run.Status == store.RunQueued || run.Status == store.RunRunning {
			continue // someone retried it: how it ends decides
		}
		app, err := p.Store.GetAppByID(ctx, run.AppID)
		if err != nil {
			continue
		}
		if run.Status != store.RunFailed || p.quedoAtras(ctx, app, run) {
			_, _ = p.Store.DejarDeEsperarImagen(ctx, run.ID)
			continue
		}
		if !p.yaEstan(ctx, e.Imagenes) {
			if now.Sub(e.Desde) < basesPlazo {
				continue
			}
			if mia, err := p.Store.DejarDeEsperarImagen(ctx, run.ID); err == nil && mia {
				p.Log.Info("base image: waited long enough", "app", app.Name, "run", run.ID)
				p.pedirAlDia(ctx, app, run, true)
			}
			continue
		}
		// Forgotten first: a run that starts and waits again keeps its own.
		if mia, err := p.Store.DejarDeEsperarImagen(ctx, run.ID); err != nil || !mia {
			continue
		}
		_, err = p.retryRun(ctx, run.ID, MaxRetries+1)
		var no *NotRetryable
		switch {
		case err == nil:
			p.Log.Info("base image: it is there; the run goes again", "app", app.Name, "run", run.ID)
		case errors.As(err, &no):
			p.Log.Info("base image: it is there, and the run cannot be retried", "app", app.Name, "run", run.ID, "why", no.Why)
		default:
			p.Log.Warn("base image: running again", "app", app.Name, "run", run.ID, "err", err)
			if err := p.Store.EsperarImagen(ctx, e); err != nil {
				p.Log.Error("base image: keeping that the run waits", "run", run.ID, "err", err)
			}
		}
	}
}

// quedoAtras says whether a run is no longer the last of its branch, or
// its branch moved on without one. A branch that cannot be read counts as
// where it was.
func (p *Platform) quedoAtras(ctx context.Context, app *store.App, run *store.Run) bool {
	if last, err := p.Store.LastRunOf(ctx, app.ID, run.Branch); err == nil && last.ID != run.ID {
		return true
	}
	sha, err := p.repos(app).BranchSHA(ctx, app.InstallationID, app.Repo, run.Branch)
	return err == nil && sha != run.SHA
}

// yaEstan says whether every image has the architecture it lacked.
func (p *Platform) yaEstan(ctx context.Context, faltaban []store.ImagenQueFalta) bool {
	for _, f := range faltaban {
		if tiene, err := p.ImagenBase(ctx, f.Imagen, f.Arch); err != nil || !tiene {
			return false
		}
	}
	return true
}
