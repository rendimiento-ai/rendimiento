package api

import (
	"net/http"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// rutaAhora is «Ahora» on the Ruta's front page (Ruta 267): each agent
// key that works, what it does (its open cargo, the to-dos it said it
// does, its encargos) and its last call. What is about an app the person
// may not see is left out.
func (s *Server) rutaAhora(w http.ResponseWriter, r *http.Request, _ string) {
	all, err := s.Store.Ahora(r.Context(), orgOf(r))
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	acc := accessOf(r)
	for i := range all {
		if c := all[i].Cargo; c != nil {
			entradas := []store.AhoraEntrada{}
			for _, e := range c.Entradas {
				if !rutaAboutHidden(acc, store.RutaEntry{App: e.App, Tags: e.Tags}) {
					entradas = append(entradas, e)
				}
			}
			c.Entradas = entradas
		}
		encargos := []store.AhoraEncargo{}
		for _, e := range all[i].Encargos {
			if acc.Sees(e.App) {
				encargos = append(encargos, e)
			}
		}
		all[i].Encargos = encargos
	}
	writeJSON(w, all)
}
