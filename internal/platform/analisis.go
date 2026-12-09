package platform

import (
	"context"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/paquetes"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- Renovate 4 (encargo 143): what a branch changes in the dependencies ----
//
// A dependency update's report gets the lockfiles' difference (which
// versions moved, the dependencies of dependencies too); a person's branch
// gets its pins: a dependency it lowers, or turns from a range into one
// exact version, in the app's manifests, with no retention that says why.

// Bounds: the files read, and the changes kept.
const (
	maxArchivosPaquetes = 12
	maxCambiosPaquetes  = 60
)

// cambiosPaquetes is what run's commit changes in the app's manifests and
// lockfiles, from where its branch left the default one; nil when it
// cannot be known.
func (p *Platform) cambiosPaquetes(ctx context.Context, app *store.App, run *store.Run) []paquetes.Cambio {
	files, _, ok := p.branchFiles(ctx, app, run)
	if !ok {
		return nil
	}
	var leer []string
	for _, f := range files {
		if paquetes.Lee(f) && len(leer) < maxArchivosPaquetes {
			leer = append(leer, f)
		}
	}
	out := []paquetes.Cambio{}
	if len(leer) == 0 {
		return out // it touches no dependency
	}
	repos := p.repos(app)
	base, _, err := repos.MergeBase(ctx, app.InstallationID, app.Repo, app.DefaultBranch, run.SHA)
	if err != nil || base == "" {
		base = app.DefaultBranch
	}
	for _, f := range leer {
		antes, err := repos.FileAt(ctx, app.InstallationID, app.Repo, f, base)
		if err != nil && !forja.IsNotFound(err) {
			continue
		}
		despues, err := repos.FileAt(ctx, app.InstallationID, app.Repo, f, run.SHA)
		if err != nil && !forja.IsNotFound(err) {
			continue
		}
		out = append(out, paquetes.Diferencia(f, antes, despues)...)
	}
	// The app's own dependencies first, then by name.
	directas := make([]paquetes.Cambio, 0, len(out))
	for _, c := range out {
		if c.Directa {
			directas = append(directas, c)
		}
	}
	for _, c := range out {
		if !c.Directa {
			directas = append(directas, c)
		}
	}
	if len(directas) > maxCambiosPaquetes {
		directas = directas[:maxCambiosPaquetes]
	}
	return directas
}

// Fijadas are the pins among changes: a dependency of the app's own
// manifests lowered, or turned from a range into one exact version,
// that no live retention holds.
func Fijadas(changes []paquetes.Cambio, holds []store.Retencion) []paquetes.Cambio {
	held := map[string]bool{}
	for _, h := range holds {
		if h.Viva() {
			held[nombreComparable(h.Dependencia)] = true
		}
	}
	var out []paquetes.Cambio
	for _, c := range changes {
		if !c.Directa || c.Despues == "" || held[nombreComparable(c.Paquete)] {
			continue
		}
		pinned := c.Antes != "" && paquetes.Exacta(c.Despues) && !paquetes.Exacta(c.Antes)
		if c.Baja() || pinned {
			out = append(out, c)
		}
	}
	return out
}

// nombreComparable is a dependency's name as two spellings of it compare
// (Flask, flask; typing_extensions, typing-extensions).
func nombreComparable(name string) string {
	return strings.NewReplacer("_", "-", ".", "-").Replace(strings.ToLower(strings.TrimSpace(name)))
}

// marcarFijadas keeps the pins a person's branch adds without a
// retention, for its run's page and the agents: «Why is this version
// pinned?». A dependency update's branch pins nothing of its own.
func (p *Platform) marcarFijadas(ctx context.Context, app *store.App, run *store.Run) {
	if p.Store == nil || run.Deploy || run.Branch == app.DefaultBranch || kindOf(run.Branch, app.DefaultBranch, nil) == KindDeps {
		return
	}
	changes := p.cambiosPaquetes(ctx, app, run)
	if changes == nil {
		return
	}
	holds, err := p.Store.RetencionesDe(ctx, app.ID, false)
	if err != nil {
		return
	}
	if err := p.Store.GuardarFijadas(ctx, run.ID, Fijadas(changes, holds)); err != nil {
		p.Log.Warn("pins: keeping a run's", "app", app.Name, "run", run.ID, "err", err)
	}
}
