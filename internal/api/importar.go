package api

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/importar"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Updating without internet (encargo 122, decisión 271): each version
// also publishes a signed package (images for both architectures, the
// manifests, the migrations and the notes). A person uploads it from the
// Environment page, in pieces (the ingress takes 25 MB per request), or
// puts it in the folder IMPORTAR_DIR; the control service checks its
// signature, loads its images into the cluster's registry, and the version
// is offered to update like any other. In the mode «nothing external» it is
// the only way to update.

// VistaImportar is the imports and how the page can import.
type VistaImportar struct {
	Importaciones []importar.Importacion `json:"importaciones"`
	// Pieza is the largest piece one request takes, in bytes.
	Pieza int `json:"pieza"`
	// Carpeta says the control service also imports from IMPORTAR_DIR.
	Carpeta bool `json:"carpeta"`
	// Registro is where the images go ("": no registry, an image is refused).
	Registro string `json:"registro,omitempty"`
	// NadaExterno: importing is the only way to update.
	NadaExterno bool `json:"nadaExterno"`
}

// getImportar lists the imports.
func (s *Server) getImportar(w http.ResponseWriter, r *http.Request, _ string) {
	imps, err := s.Store.Importaciones(r.Context())
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	v := VistaImportar{Importaciones: imps, Pieza: store.MaxParteImportar, Carpeta: s.ImportarCarpeta, Registro: s.ImportarRegistro}
	if s.Update != nil {
		v.NadaExterno = s.Update.SoloImportadas
	}
	writeJSON(w, v)
}

// putParteImportar keeps one piece of a package; piece 0 starts a new
// upload.
func (s *Server) putParteImportar(w http.ResponseWriter, r *http.Request, _ string) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 0 || n >= store.MaxPartesImportar {
		httpError(w, http.StatusBadRequest, i18n.M("that piece of the package is out of range"))
		return
	}
	datos, err := io.ReadAll(io.LimitReader(r.Body, store.MaxParteImportar+1))
	if err != nil {
		httpError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(datos) == 0 || len(datos) > store.MaxParteImportar {
		httpError(w, http.StatusRequestEntityTooLarge, i18n.M("each piece of the package takes up to 16 MB"))
		return
	}
	anotarDetalle(r, "bytes", len(datos))
	switch err := s.Store.GuardarParteImportacion(r.Context(), n, datos); {
	case errors.Is(err, store.ErrImportacionEnCurso):
		httpError(w, http.StatusConflict, i18n.M("a package is still being imported; wait for it to finish"))
	case err != nil:
		httpError(w, http.StatusInternalServerError, err.Error())
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// pedirImportar asks the control service to read the uploaded pieces.
func (s *Server) pedirImportar(w http.ResponseWriter, r *http.Request, login string) {
	var body struct {
		Partes int `json:"partes"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	anotarDetalle(r, "partes", body.Partes)
	switch _, err := s.Store.PedirImportacion(r.Context(), login, body.Partes); {
	case errors.Is(err, store.ErrPartesImportar):
		httpError(w, http.StatusBadRequest, i18n.M("the upload is incomplete: pieces are missing; upload the package again"))
	case errors.Is(err, store.ErrImportacionEnCurso):
		httpError(w, http.StatusConflict, i18n.M("a package is still being imported; wait for it to finish"))
	case err != nil:
		httpError(w, http.StatusInternalServerError, err.Error())
	default:
		s.getImportar(w, r, login)
	}
}
