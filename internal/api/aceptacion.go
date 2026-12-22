package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/ruta"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// frasesDe checks how the person will know an encargo is done, or answers
// 400.
func frasesDe(w http.ResponseWriter, in []string) ([]string, bool) {
	out, ok := store.LimpiarFrases(in)
	switch {
	case !ok:
		httpError(w, http.StatusBadRequest, "how you will know it is done takes up to 8 phrases of up to 200 characters each")
		return nil, false
	case ruta.LooksSecret(strings.Join(out, "\n")):
		httpError(w, http.StatusBadRequest, "this looks like it contains a secret; say where it lives instead of its value")
		return nil, false
	}
	return out, true
}

// setFrases changes how the person will know an open encargo is done.
func (s *Server) setFrases(w http.ResponseWriter, r *http.Request, login string) {
	id, ok := s.encargoID(w, r)
	if !ok {
		return
	}
	var in struct {
		Phrases []string `json:"phrases"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	frases, ok := frasesDe(w, in.Phrases)
	if !ok {
		return
	}
	e, err := s.Store.SetFrases(r.Context(), id, login, frases)
	s.encargoAnswer(w, e, err)
}

// verFrase notes that a person looked at a phrase no test proves (or takes
// it back).
func (s *Server) verFrase(w http.ResponseWriter, r *http.Request, login string) {
	id, ok := s.encargoID(w, r)
	if !ok {
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		httpError(w, http.StatusBadRequest, "bad phrase number")
		return
	}
	var in struct {
		Seen bool `json:"seen"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	e, err := s.Store.VerFrase(r.Context(), id, n, login, in.Seen)
	s.encargoAnswer(w, e, err)
}
