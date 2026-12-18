package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/destino"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/platform"
)

// getCorre is «Lo que corre ahí» (encargo 162): what runs where the app's
// environments deploy and git does not describe, and what asks for
// attention. Read-only.
func (s *Server) getCorre(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil || !s.platformHere(w) {
		return
	}
	v, err := s.Platform.LoQueCorre(r.Context(), a)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, v)
}

// adoptarCorre opens the pull request that adds one object found outside
// git to the app's rendimiento.yaml («Adoptar al proyecto»).
func (s *Server) adoptarCorre(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil || !s.platformHere(w) {
		return
	}
	var body struct {
		Ambiente string `json:"ambiente"`
		Tipo     string `json:"tipo"`
		Nombre   string `json:"nombre"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Tipo) == "" || strings.TrimSpace(body.Nombre) == "" {
		httpError(w, http.StatusBadRequest, M("say which object to adopt: its kind and its name"))
		return
	}
	ad, err := s.Platform.AdoptarCorre(r.Context(), a, body.Ambiente, body.Tipo, body.Nombre, login)
	switch {
	case err == nil:
	case errors.Is(err, platform.ErrNoEnvironment):
		httpError(w, http.StatusNotFound, err.Error())
		return
	case errors.Is(err, platform.ErrNoAdoptable), errors.Is(err, platform.ErrYaEsNuestro), errors.Is(err, platform.ErrAdoptando):
		httpError(w, http.StatusConflict, err.Error())
		return
	case errors.Is(err, destino.ErrSinMirar):
		httpError(w, http.StatusServiceUnavailable, err.Error())
		return
	default:
		httpError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.Log.Info("lo que corre: adopt", "app", a.Name, "ambiente", body.Ambiente, "tipo", body.Tipo, "nombre", body.Nombre, "by", login, "url", ad.URL)
	writeJSON(w, ad)
}

// quitarSuelto removes a container of no project on this computer («Adoptar
// o quitar»). The person confirms by typing its name.
func (s *Server) quitarSuelto(w http.ResponseWriter, r *http.Request, login string) {
	if !s.platformHere(w) {
		return
	}
	nombre := r.PathValue("nombre")
	var body struct {
		Confirmar string `json:"confirmar"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Confirmar != nombre {
		httpError(w, http.StatusBadRequest, M("type the container's name, %s, to confirm", nombre))
		return
	}
	if err := s.Platform.QuitarSuelto(r.Context(), nombre); err != nil {
		httpError(w, http.StatusConflict, err.Error())
		return
	}
	s.Log.Info("lo que corre: removed a container of no project", "contenedor", nombre, "by", login)
	w.WriteHeader(http.StatusNoContent)
}
