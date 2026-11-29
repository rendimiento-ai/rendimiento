package api

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Lo aprendido, in the Ruta: the lessons each part of rendimiento learned
// and the ones people teach it. Reading is for everyone in the
// organization; teaching, editing, confirming, pausing and discarding are a
// collaborator's. A lesson about an app the person does not enter is not
// shown to them, as the Ruta's entries.

// LeccionesVista is the page's list and what its filters and form offer.
type LeccionesVista struct {
	Lecciones []store.Leccion `json:"lecciones"`
	Partes    []string        `json:"partes"`
	Acciones  []string        `json:"acciones"`
	// UsosMes: how many times a lesson avoided something in the last 30 days.
	UsosMes int `json:"usosMes"`
}

// LeccionDetalle is one lesson with its last uses.
type LeccionDetalle struct {
	store.Leccion
	UltimosUsos []store.LeccionUso `json:"ultimosUsos"`
}

// leccionVisible says whether the person may see the lesson.
func leccionVisible(r *http.Request, l store.Leccion) bool {
	return l.OrgID == orgOf(r) && !rutaAboutHidden(accessOf(r), store.RutaEntry{App: l.App})
}

func (s *Server) listLecciones(w http.ResponseWriter, r *http.Request, _ string) {
	q := r.URL.Query()
	f := store.LeccionFiltro{Parte: q.Get("parte"), Estado: q.Get("estado"), App: q.Get("app"), SinDescartadas: q.Get("estado") == ""}
	all, err := s.Store.Lecciones(r.Context(), orgOf(r), f)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	v := LeccionesVista{Lecciones: []store.Leccion{}, Partes: store.LeccionPartes, Acciones: store.LeccionAcciones}
	for _, l := range all {
		if leccionVisible(r, l) {
			v.Lecciones = append(v.Lecciones, l)
		}
	}
	if v.UsosMes, err = s.Store.UsosDesde(r.Context(), orgOf(r), time.Now().Add(-30*24*time.Hour)); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, v)
}

// leccionDe reads the lesson of the URL, if the person may see it.
func (s *Server) leccionDe(w http.ResponseWriter, r *http.Request) (store.Leccion, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpError(w, http.StatusBadRequest, "which lesson?")
		return store.Leccion{}, false
	}
	l, err := s.Store.Leccion(r.Context(), id)
	if err == nil && !leccionVisible(r, l) {
		err = store.ErrNotFound
	}
	if errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusNotFound, "no such lesson")
		return l, false
	}
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return l, false
	}
	return l, true
}

func (s *Server) getLeccion(w http.ResponseWriter, r *http.Request, _ string) {
	l, ok := s.leccionDe(w, r)
	if !ok {
		return
	}
	usos, err := s.Store.UsosLeccion(r.Context(), l.ID, 20)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, LeccionDetalle{Leccion: l, UltimosUsos: usos})
}

// LeccionInput is what the form sends: the person's lesson, or an edit.
type LeccionInput struct {
	Parte  *string `json:"parte"`
	App    *string `json:"app"`
	Cuando *string `json:"cuando"`
	Hace   *string `json:"hace"`
	Accion *string `json:"accion"`
}

// ensenarLeccion is a person teaching rendimiento something: it holds at once.
func (s *Server) ensenarLeccion(w http.ResponseWriter, r *http.Request, login string) {
	var in LeccionInput
	if !readJSON(w, r, &in) {
		return
	}
	l := store.Leccion{OrgID: orgOf(r), Autor: login, AutorTipo: store.QuienPersona, Origen: "persona",
		Parte: deref(in.Parte), App: deref(in.App), Cuando: deref(in.Cuando), Hace: deref(in.Hace), Accion: deref(in.Accion)}
	if msg := store.ValidarLeccion(&l); msg != "" {
		httpError(w, http.StatusBadRequest, msg)
		return
	}
	app, ok := s.rutaApp(r, l.App)
	if !ok {
		httpError(w, http.StatusBadRequest, "no such app")
		return
	}
	l.App = app
	l, err := s.Store.NuevaLeccion(r.Context(), l)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("a lesson was taught", "id", l.ID, "parte", l.Parte, "by", login)
	writeJSONStatus(w, http.StatusCreated, l)
}

// editarLeccion changes what a lesson says (any lesson: a proposed one too,
// before confirming it).
func (s *Server) editarLeccion(w http.ResponseWriter, r *http.Request, login string) {
	actual, ok := s.leccionDe(w, r)
	if !ok {
		return
	}
	var in LeccionInput
	if !readJSON(w, r, &in) {
		return
	}
	nueva := actual
	for _, c := range []struct {
		dst *string
		src *string
	}{{&nueva.Parte, in.Parte}, {&nueva.App, in.App}, {&nueva.Cuando, in.Cuando}, {&nueva.Hace, in.Hace}, {&nueva.Accion, in.Accion}} {
		if c.src != nil {
			*c.dst = *c.src
		}
	}
	if msg := store.ValidarLeccion(&nueva); msg != "" {
		httpError(w, http.StatusBadRequest, msg)
		return
	}
	app, ok := s.rutaApp(r, nueva.App)
	if !ok {
		httpError(w, http.StatusBadRequest, "no such app")
		return
	}
	nueva.App = app
	l, err := s.Store.EditarLeccion(r.Context(), actual.ID, store.LeccionCambio{
		Parte: &nueva.Parte, App: &nueva.App, Cuando: &nueva.Cuando, Hace: &nueva.Hace, Accion: &nueva.Accion}, login)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, l)
}

// estadoLeccion confirms a proposed lesson («Yes, learn this»), pauses or
// resumes one, or discards it («No, it was something else»).
func (s *Server) estadoLeccion(w http.ResponseWriter, r *http.Request, login string) {
	actual, ok := s.leccionDe(w, r)
	if !ok {
		return
	}
	var in struct {
		Estado string `json:"estado"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Estado = strings.TrimSpace(in.Estado)
	if !slices.Contains([]string{store.LeccionConfirmada, store.LeccionPausada, store.LeccionDescartada}, in.Estado) {
		httpError(w, http.StatusBadRequest, "a lesson is confirmed, paused or discarded")
		return
	}
	l, err := s.Store.EstadoLeccion(r.Context(), actual.ID, in.Estado, login)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("a lesson changed state", "id", l.ID, "estado", l.Estado, "by", login)
	writeJSON(w, l)
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
