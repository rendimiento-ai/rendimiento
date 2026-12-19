package api

import (
	"errors"
	"net/http"

	"github.com/rendimiento-ai/rendimiento/internal/platform"
	"github.com/rendimiento-ai/rendimiento/internal/servidor"
)

// Servers of one's own (encargo 163): the Environment page keeps them, and
// an environment's rendimiento.yaml names one with `server: <name>`.

type servidoresVista struct {
	// Disponible: this platform can keep servers (it has the sealed store
	// of secrets for their keys).
	Disponible bool                     `json:"disponible"`
	Servidores []platform.ServidorVista `json:"servidores"`
}

func (s *Server) servidorError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, platform.ErrSinServidores):
		httpError(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, servidor.ErrNoExiste):
		httpError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, servidor.ErrYaExiste), errors.Is(err, platform.ErrServidorEnUso), errors.Is(err, platform.ErrHuellaDistinta):
		httpError(w, http.StatusConflict, err.Error())
	default:
		httpError(w, http.StatusBadRequest, err.Error())
	}
}

func (s *Server) listarServidores(w http.ResponseWriter, r *http.Request, _ string) {
	lista, err := s.Platform.ListarServidores(r.Context())
	if errors.Is(err, platform.ErrSinServidores) {
		writeJSON(w, servidoresVista{Servidores: []platform.ServidorVista{}})
		return
	}
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, servidoresVista{Disponible: true, Servidores: lista})
}

// servidorEntrada is what a person gives for a server; the key is made here.
type servidorEntrada struct {
	Nombre   string `json:"nombre"`
	Host     string `json:"host"`
	Puerto   int    `json:"puerto"`
	Usuario  string `json:"usuario"`
	Publicar bool   `json:"publicar"`
}

func (s *Server) crearServidor(w http.ResponseWriter, r *http.Request, _ string) {
	var in servidorEntrada
	if !readJSON(w, r, &in) {
		return
	}
	anotarDetalle(r, "servidor", in.Nombre)
	srv, err := s.Platform.CrearServidor(r.Context(), servidor.Servidor{Nombre: in.Nombre, Host: in.Host, Puerto: in.Puerto, Usuario: in.Usuario, Publicar: in.Publicar})
	if err != nil {
		s.servidorError(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, platform.ServidorVista{Servidor: srv})
}

func (s *Server) cambiarServidor(w http.ResponseWriter, r *http.Request, _ string) {
	var in servidorEntrada
	if !readJSON(w, r, &in) {
		return
	}
	srv, err := s.Platform.CambiarServidor(r.Context(), r.PathValue("nombre"), servidor.Servidor{Host: in.Host, Puerto: in.Puerto, Usuario: in.Usuario, Publicar: in.Publicar})
	if err != nil {
		s.servidorError(w, err)
		return
	}
	writeJSON(w, platform.ServidorVista{Servidor: srv})
}

func (s *Server) borrarServidor(w http.ResponseWriter, r *http.Request, _ string) {
	if err := s.Platform.BorrarServidor(r.Context(), r.PathValue("nombre")); err != nil {
		s.servidorError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) probarServidor(w http.ResponseWriter, r *http.Request, _ string) {
	p, err := s.Platform.ProbarServidor(r.Context(), r.PathValue("nombre"))
	if err != nil {
		s.servidorError(w, err)
		return
	}
	anotarDetalle(r, "estado", p.Estado)
	anotarDetalle(r, "huella", p.Huella)
	writeJSON(w, p)
}

// confirmarHuella keeps the fingerprint a person compared with the one the
// server shows, the first time or after it changed. The bitácora keeps it,
// and who confirmed it.
func (s *Server) confirmarHuella(w http.ResponseWriter, r *http.Request, login string) {
	var in struct {
		Huella string `json:"huella"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	anotarDetalle(r, "huella", in.Huella)
	srv, err := s.Platform.ConfirmarHuella(r.Context(), r.PathValue("nombre"), in.Huella, login)
	if err != nil {
		s.servidorError(w, err)
		return
	}
	writeJSON(w, platform.ServidorVista{Servidor: srv})
}

func (s *Server) correServidor(w http.ResponseWriter, r *http.Request, _ string) {
	c, err := s.Platform.CorreServidor(r.Context(), r.PathValue("nombre"))
	if err != nil {
		s.servidorError(w, err)
		return
	}
	writeJSON(w, c)
}
