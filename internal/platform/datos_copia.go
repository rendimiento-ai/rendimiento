package platform

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
)

// ---- what a copy needs before anyone looks at it: its database made ready ----
//
// A copy's database starts empty. Once the copy is up, the app's pre-deploy
// tasks (its migrations) run in it, and then, with data: seed, the task that
// loads sample data (previews.seed, stage: preview), which runs nowhere else.
// Its tests, its speed, its usability and its checks en seco come after.

// datosCopias keeps each copy from being made ready twice for one run: its
// tests and its checks en seco may come to it at the same time.
type datosCopias struct{ hechas sync.Map } // <copy>#<run> → func() string

// olvidar makes the copy name get its data again: it was made or written
// again, perhaps with a new database and the same run.
func (d *datosCopias) olvidar(name string) {
	d.hechas.Range(func(k, _ any) bool {
		if strings.HasPrefix(k.(string), name+"#") {
			d.hechas.Delete(k)
		}
		return true
	})
}

// copyTasks are the tasks that make a copy's database ready, in order.
func copyTasks(copySpec spec.Spec, previews *spec.Previews) (before []spec.Task, seed *spec.Task) {
	for _, t := range copySpec.Tasks {
		switch {
		case t.PreDeploy():
			before = append(before, t)
		case previews != nil && previews.Data == spec.PreviewSeed && t.Name == previews.Seed && t.Preview():
			seed = &t
		}
	}
	return before, seed
}

// prepararCopia makes the database of the app's copy c ready, once for each
// run it shows, and says why it could not ("": it is, or there was nothing
// to do). previews is the app's, which the copy's own spec does not have.
func (p *Platform) prepararCopia(ctx context.Context, app *store.App, c copia, copySpec spec.Spec, previews *spec.Previews, rel *store.Release) string {
	before, seed := copyTasks(copySpec, previews)
	if len(before) == 0 && seed == nil {
		return ""
	}
	ctx = context.WithoutCancel(ctx) // whoever else waits for it does not stop with this caller
	once := sync.OnceValue(func() string {
		why := p.correrDatos(ctx, app, c.name(), copySpec, rel, before, seed, func() {
			if c.Number != 0 {
				p.pasoCopia(ctx, app.ID, c.Number, rel.Number, PasoDatos)
			}
		})
		log := p.Log.With("app", app.Name, "copy", c.name(), "run", rel.Number)
		if why != "" {
			log.Warn("copy: its database is not ready", "why", why)
		} else {
			log.Info("copy: its database is ready", "seed", seed != nil)
		}
		if c.Number != 0 {
			if err := p.Store.SetCopiaDatos(ctx, app.ID, c.Number, rel.Number, why); err != nil {
				log.Warn("copy: recording its data", "err", err)
			}
			p.pasoCopia(ctx, app.ID, c.Number, rel.Number, "")
		}
		return why
	})
	got, _ := p.datos.hechas.LoadOrStore(fmt.Sprintf("%s#%d", c.name(), rel.Number), once)
	return got.(func() string)()
}

// correrDatos runs those tasks in the copy name, once it is up (empieza says
// it is).
func (p *Platform) correrDatos(ctx context.Context, app *store.App, name string, copySpec spec.Spec, rel *store.Release, before []spec.Task, seed *spec.Task, empieza func()) string {
	if ok, why := p.waitRollout(ctx, name, rel.Number); !ok {
		return M("the copy did not become healthy: %s", why)
	}
	empieza()
	target := &store.App{ID: app.ID, Name: name, Repo: app.Repo, OrgID: app.OrgID, InstallationID: app.InstallationID}
	run := func(tasks []spec.Task, stage string) string {
		for _, r := range p.runTasks(ctx, target, rel, tasks, stage, func(store.ReleaseTask) {}) {
			if r.Status != store.TaskSucceeded && !r.Optional {
				return M("%s failed: %s", r.Name, strings.TrimSpace(r.Message))
			}
		}
		return ""
	}
	if why := run(before, spec.StagePreDeploy); why != "" || seed == nil {
		return why
	}
	return run([]spec.Task{*seed}, spec.StagePreview)
}

// datosSection is the comment's line about data that was not loaded.
func datosSection(why string) string {
	if why == "" {
		return ""
	}
	return M("**Sample data:** not loaded, so what this copy shows may be empty: %s.", strings.TrimSuffix(why, "."))
}
