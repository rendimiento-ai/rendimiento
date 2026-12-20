package ruta

import "github.com/rendimiento-ai/rendimiento/internal/store"

// The decision that guides every change and its integration (Ruta 319,
// «Un pueblo vivo»), as an agent meets it while it works on an encargo
// (Ruta 320). Only its number and two short questions live here: the
// decision itself stays in the Ruta, its one source, and is never copied.
// The same two questions are in AGENTS.md and the pull request template,
// so they hold when the Ruta cannot be read.

// DecisionPuebloVivo is the Ruta entry with the decision.
const DecisionPuebloVivo = 319

// PuebloVivoOut is what encargo_tomar and encargo_leer bring of it, on an
// encargo still open: what to answer when starting and when delivering.
type PuebloVivoOut struct {
	Decision   int    `json:"decision"`
	AlEmpezar  string `json:"al_empezar"`
	AlEntregar string `json:"al_entregar"`
}

// puebloVivo is the decision's questions for an encargo, or nil once it was
// delivered, reviewed or dropped.
func puebloVivo(e store.Encargo) *PuebloVivoOut {
	switch e.Status {
	case store.EncargoPending, store.EncargoTaken, store.EncargoWaiting:
		return &PuebloVivoOut{
			Decision:   DecisionPuebloVivo,
			AlEmpezar:  "¿Qué necesita entender o hacer la persona? Dígalo en su plan (encargo_avance).",
			AlEntregar: "Al entregar: qué cambió, cómo se comprobó y qué puede hacer la persona si falla. Si es interno, qué garantía se conserva o mejora y qué prueba lo demuestra. La decisión completa: ruta_leer 319.",
		}
	}
	return nil
}
