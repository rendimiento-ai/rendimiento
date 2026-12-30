package platform

import (
	"context"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- what a copy is doing now, for its card and its encargo's page ----
//
// A copy answers long before it is finished with: its data is loaded, its
// tests run, its paths are measured. Whoever does each says so in the
// copy's row, and the pages show it as steps.

// The steps of a copy (CopiaLive.Step), in order.
const (
	PasoArranca = "starting"
	// PasoCertificado: its pods are ready, its certificate is not
	// (certificado_copia.go). It is still at its first step.
	PasoCertificado = "certificate"
	PasoDatos       = "data"      // its migrations and its sample data
	PasoPruebas     = "tests"     // the app's own tests
	PasoMide        = "measuring" // its speed and its usability
	PasoCompara     = "comparing" // the same, of the default branch
	PasoLista       = "ready"
	// PasoParada: it was left halfway, by a rendimiento that restarted.
	PasoParada = "stopped"
)

// pasoVence is how long a step may take before its copy counts as left
// halfway: longer than any of them.
const pasoVence = 45 * time.Minute

// pasoCopia records what pull request number's copy of run does now ("":
// nothing more). It only informs: a failure is logged.
func (p *Platform) pasoCopia(ctx context.Context, appID int64, number int, run int64, paso string) {
	if err := p.Store.SetCopiaPaso(context.WithoutCancel(ctx), appID, number, run, paso); err != nil {
		p.Log.Warn("preview: recording its step", "pull", number, "step", paso, "err", err)
	}
}

// venceDe is how long that step may take.
func venceDe(paso string) time.Duration {
	if paso == PasoCertificado {
		return certParada
	}
	return pasoVence
}

// pasosDe are the steps the app's pull requests' copies go through.
func pasosDe(sp spec.Spec) []string {
	if sp.Previews == nil {
		return nil
	}
	out := []string{PasoArranca}
	if before, seed := copyTasks(sp, sp.Previews); len(before) > 0 || seed != nil {
		out = append(out, PasoDatos)
	}
	if sp.Tests != nil {
		out = append(out, PasoPruebas)
	}
	if len(sp.Previews.SpeedPaths())+len(sp.Previews.UsabilityPaths()) > 0 {
		out = append(out, PasoMide)
	}
	return append(out, PasoLista)
}

// pasoDeCopia is the step a copy is at, from its row, its health and its run's
// checks en seco ("": it is not healthy, and does nothing).
func pasoDeCopia(row store.Copia, health string, dry *CopiaDry, now time.Time) string {
	switch {
	case row.Paso != "" && row.PasoAt != nil && now.Sub(*row.PasoAt) > venceDe(row.Paso):
		return PasoParada
	case row.Paso != "":
		return row.Paso
	case health == "Progressing" || health == "Waiting" || health == "WaitingForBuild":
		return PasoArranca
	case dry != nil && dry.Running:
		return PasoPruebas
	case health == "Healthy" || health == "Suspended":
		return PasoLista
	}
	return ""
}
