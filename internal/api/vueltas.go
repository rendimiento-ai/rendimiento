package api

import (
	"context"
	"net/http"

	"github.com/rendimiento-ai/rendimiento/internal/store"
	"github.com/rendimiento-ai/rendimiento/internal/vueltas"
)

// VueltasDe measures an app's conflicts and the rounds its branches take
// before they are merged (encargo 183), in the platform's time zone: the
// page and app_estado show the same.
func (s *Server) VueltasDe(ctx context.Context, a *store.App) (vueltas.Medida, error) {
	return s.Platform.Vueltas(ctx, a, s.summaryTZ())
}

// appVueltas serves the app's Merging section.
func (s *Server) appVueltas(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	m, err := s.VueltasDe(r.Context(), a)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, m)
}
