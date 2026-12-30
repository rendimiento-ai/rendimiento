package api

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/osv"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// The mirror of OSV at home (encargo 169): in the mode «nothing external»
// the security advisories come from dumps of osv.dev that a person
// downloads on a computer with internet (one all.zip per ecosystem) and
// uploads here, in pieces (the ingress takes 25 MB per request). The
// control service reads a dump once all its pieces are in.

// VistaOSV is the mirror's dumps and the ecosystems it can take.
type VistaOSV struct {
	Volcados    []osv.Volcado `json:"volcados"`
	Ecosistemas []string      `json:"ecosistemas"`
	// Pieza is the largest piece one request takes, in bytes.
	Pieza int `json:"pieza"`
	// Dias is how many days old a dump is said old.
	Dias int `json:"dias"`
	// EnUso: the mirror answers the advisories; when not, osv.dev (or
	// OSV_URL) does, and the dumps are only kept.
	EnUso bool `json:"en_uso"`
}

// getVolcadosOSV lists the mirror's dumps.
func (s *Server) getVolcadosOSV(w http.ResponseWriter, r *http.Request, _ string) {
	vs, err := s.Store.VolcadosOSV(r.Context())
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if vs == nil {
		vs = []osv.Volcado{}
	}
	dias := s.DiasOSV
	if dias <= 0 {
		dias = osv.DiasViejo
	}
	writeJSON(w, VistaOSV{Volcados: vs, Ecosistemas: osv.Ecosistemas, Pieza: store.MaxParteOSV, Dias: dias, EnUso: s.OSVEnCasa})
}

// ecosistemaOSV is the path's ecosystem, or false with the answer written.
func ecosistemaOSV(w http.ResponseWriter, r *http.Request) (string, bool) {
	eco := r.PathValue("eco")
	if !osv.EcosistemaValido(eco) {
		httpError(w, http.StatusBadRequest, i18n.M("the mirror of OSV does not take that ecosystem"))
		return "", false
	}
	return eco, true
}

// putParteOSV keeps one piece of an ecosystem's dump; piece 0 starts a new
// upload.
func (s *Server) putParteOSV(w http.ResponseWriter, r *http.Request, _ string) {
	eco, ok := ecosistemaOSV(w, r)
	if !ok {
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 0 || n >= store.MaxPartesOSV {
		httpError(w, http.StatusBadRequest, i18n.M("that piece of the dump is out of range"))
		return
	}
	datos, err := io.ReadAll(io.LimitReader(r.Body, store.MaxParteOSV+1))
	if err != nil {
		httpError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(datos) == 0 || len(datos) > store.MaxParteOSV {
		httpError(w, http.StatusRequestEntityTooLarge, i18n.M("each piece of the dump takes up to 16 MB"))
		return
	}
	anotarDetalle(r, "bytes", len(datos))
	switch err := s.Store.GuardarParteOSV(r.Context(), eco, n, datos); {
	case errors.Is(err, store.ErrCargaOSVEnCurso):
		httpError(w, http.StatusConflict, i18n.M("a dump of this ecosystem is still being loaded; wait for it to finish"))
	case err != nil:
		httpError(w, http.StatusInternalServerError, err.Error())
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// cargarVolcadoOSV asks the control service to read the uploaded pieces.
func (s *Server) cargarVolcadoOSV(w http.ResponseWriter, r *http.Request, login string) {
	eco, ok := ecosistemaOSV(w, r)
	if !ok {
		return
	}
	var body struct {
		Partes int `json:"partes"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	anotarDetalle(r, "partes", body.Partes)
	switch err := s.Store.PedirCargaOSV(r.Context(), eco, login, body.Partes); {
	case errors.Is(err, store.ErrPartesOSV):
		httpError(w, http.StatusBadRequest, i18n.M("the upload is incomplete: pieces are missing; upload the file again"))
	case errors.Is(err, store.ErrCargaOSVEnCurso):
		httpError(w, http.StatusConflict, i18n.M("a dump of this ecosystem is still being loaded; wait for it to finish"))
	case err != nil:
		httpError(w, http.StatusInternalServerError, err.Error())
	default:
		s.getVolcadosOSV(w, r, login)
	}
}

// borrarVolcadoOSV removes an ecosystem's dump: its dependencies are said
// not looked at from then on.
func (s *Server) borrarVolcadoOSV(w http.ResponseWriter, r *http.Request, login string) {
	eco, ok := ecosistemaOSV(w, r)
	if !ok {
		return
	}
	if err := s.Store.BorrarVolcadoOSV(r.Context(), eco); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.getVolcadosOSV(w, r, login)
}
