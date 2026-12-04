package api

import (
	"net/http"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// trampasVista is the Environment page's honeytokens section (decision
// 276): how many, where, the last look, what was caught. The strings
// themselves never leave the server: only their first characters.
type trampasVista struct {
	store.EstadoTrampas
	Revisando bool `json:"revisando"` // the gateway checks every call to a model
	Llave     bool `json:"llave"`     // /mcp catches the decoy agent key
}

func (s *Server) getTrampas(w http.ResponseWriter, r *http.Request, _ string) {
	e, err := s.Store.EstadoDeTrampas(r.Context(), store.DefaultOrg)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, trampasVista{EstadoTrampas: e, Revisando: s.Trampas != nil, Llave: s.Trampas != nil})
}

// probarTrampas sends a conversation holding one of the trampas through
// the same check every call to a model goes through, without reaching any
// model, and says how long the cut took.
func (s *Server) probarTrampas(w http.ResponseWriter, r *http.Request, _ string) {
	if s.Trampas == nil {
		httpError(w, http.StatusServiceUnavailable, "the honeytokens are off on this platform")
		return
	}
	took, t, err := s.Trampas.Probar(r.Context(), store.DefaultOrg)
	if err != nil {
		httpError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, map[string]any{"cortada": true, "micros": max(took.Microseconds(), 1), "lugar": t.Lugar, "asomo": t.Asomo(), "at": time.Now()})
}

// rotarTrampas retires the platform's trampas and seeds new ones (one may
// have leaked: a person saw it, or it was pasted somewhere).
func (s *Server) rotarTrampas(w http.ResponseWriter, r *http.Request, _ string) {
	if s.Trampas == nil || s.Sembrador == nil {
		httpError(w, http.StatusServiceUnavailable, "the honeytokens are off on this platform")
		return
	}
	if err := s.Store.RetirarTrampas(r.Context(), store.DefaultOrg); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Trampas.Olvidar()
	if err := s.Sembrador.Sembrar(r.Context()); err != nil {
		httpError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.getTrampas(w, r, "")
}
