package platform

import (
	"context"

	"github.com/rendimiento-ai/rendimiento/internal/pruebas"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// recordFrases keeps, on the encargo whose work is on the run's branch, what
// the copy's tests said of each thing the person asked for (Ruta 294). Only
// that branch speaks for it: once merged, the same tests run in every other
// pull request's copy, and those say nothing of this encargo.
func (p *Platform) recordFrases(ctx context.Context, app *store.App, run *store.Run, pull int, got []pruebas.Result) {
	list, err := p.Store.EncargosConFrases(ctx, app.OrgID, app.Name)
	if err != nil {
		p.Log.Warn("preview: the encargos its tests prove", "app", app.Name, "pull", pull, "err", err)
		return
	}
	for _, e := range list {
		if !esDeEncargo(e, run.Branch, pull) {
			continue
		}
		if err := p.Store.SaveFrasesTests(ctx, e.ID, app.ID, pull, run.ID, pruebas.DeEncargo(got, e.ID)); err != nil {
			p.Log.Warn("preview: what its tests prove of an encargo", "encargo", e.ID, "err", err)
		}
	}
}

// esDeEncargo says whether the encargo's work is on branch, or in pull
// request pull: the one its links or its last avance name, or the one the
// encargo gives.
func esDeEncargo(e store.Encargo, branch string, pull int) bool {
	b, n := RamaEntregada(e)
	if n != 0 {
		return n == pull
	}
	if b == branch {
		return true
	}
	for i := len(e.Log) - 1; i >= 0; i-- {
		if e.Log[i].Rama != "" {
			return e.Log[i].Rama == branch
		}
	}
	return false
}
