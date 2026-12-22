package ruta

import (
	"context"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Atrasador says how late an encargo's branch is, in the agents' words ("":
// it is not, or it is not known yet). The platform is one (Ruta 363).
type Atrasador interface {
	Atraso(ctx context.Context, app *store.App, encargo int64) string
}

// atrasoDe is how late the encargo's branch is, for an agent that may see
// its app.
func (s *Server) atrasoDe(ctx context.Context, k store.AgentKey, e store.Encargo) string {
	m, ok := s.Plataforma.(Atrasador)
	if !ok || e.App == "" || !k.AllowsApp(e.App) || (e.Status != store.EncargoTaken && e.Status != store.EncargoWaiting && e.Status != store.EncargoDelivered) {
		return ""
	}
	a, err := s.Plataforma.GetApp(ctx, e.App)
	if err != nil || a.OrgID != e.OrgID {
		return ""
	}
	return m.Atraso(ctx, a, e.ID)
}
