package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/platform"
	"github.com/rendimiento-ai/rendimiento/internal/revision"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- The security review of each run (encargo 167, Seguridad 2) ----
//
// Whoever can see an app reads its runs' reviews (the run's page and the
// app's Security section) and the bell's stopped apps; a person who may
// merge lets a finding that stops a branch through, saying why, and an
// administrator one that stops a deploy (the run is retried, and deploys).

// seguridadRoutes adds the routes of the security review.
func (s *Server) seguridadRoutes(auth func(role, pattern string, h func(http.ResponseWriter, *http.Request, string))) {
	auth(store.MemberGuest, "GET /api/runs/{id}/seguridad", s.runSeguridad)
	auth(store.MemberGuest, "GET /api/apps/{app}/seguridad", s.appSeguridad)
	auth(store.MemberCollaborator, "POST /api/apps/{app}/seguridad/pases", s.dejarPasar)
	auth(store.MemberCollaborator, "POST /api/apps/{app}/seguridad/pases/{id}/levantar", s.levantarPase)
	auth(store.MemberGuest, "GET /api/seguridad/detenidas", s.seguridadDetenidas)
}

// SeguridadView is a review as its pages show it: the passes beside it,
// and what an agent would cost to fix a finding of each kind.
type SeguridadView struct {
	Revision *revision.Revision       `json:"revision"`
	RunID    int64                    `json:"runId,omitempty"`
	Pases    []store.PaseSeguridad    `json:"pases"`
	Costos   map[revision.Clase]int64 `json:"costos"`
}

// dificultadArreglo is how hard an agent's fix of a finding of each kind
// is, on the estimator's 1 to 10: a dependency or a setting is a small
// change; a secret is taken out of the code and read from a Secret.
var dificultadArreglo = map[revision.Clase]int{
	revision.Dependencia: 2, revision.Imagen: 3, revision.Secreto: 3, revision.Configuracion: 2, revision.Plataforma: 2,
}

func (s *Server) seguridadView(r *http.Request, app *store.App, rev *revision.Revision, runID int64, lifted bool) SeguridadView {
	v := SeguridadView{Revision: rev, RunID: runID, Pases: []store.PaseSeguridad{}, Costos: map[revision.Clase]int64{}}
	if list, err := s.Store.PasesDe(r.Context(), app.ID, lifted); err == nil {
		v.Pases = list
	}
	if set, err := s.Store.AISettingsOf(r.Context(), app.OrgID); err == nil {
		est := s.estimador()
		for c, d := range dificultadArreglo {
			v.Costos[c], _ = est.Precio(r.Context(), set, d)
		}
	}
	return v
}

// runSeguridad is a run's review (null when it has none: an older run, or
// one that failed before it).
func (s *Server) runSeguridad(w http.ResponseWriter, r *http.Request, _ string) {
	run, app, ok := s.fixRunApp(w, r)
	if !ok {
		return
	}
	rev, err := s.Store.RevisionDe(r.Context(), run.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, s.seguridadView(r, app, rev, run.ID, false))
}

// appSeguridad is the newest review of the app's default branch, and every
// pass, lifted ones too.
func (s *Server) appSeguridad(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	rev, runID, err := s.Store.RevisionReciente(r.Context(), a.ID, a.DefaultBranch)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, s.seguridadView(r, a, rev, runID, true))
}

// DejarPasarIn is a person's pass: the run whose review stops, the
// findings (all that stop it when empty) and why.
type DejarPasarIn struct {
	RunID   int64    `json:"runId"`
	Huellas []string `json:"huellas"`
	Razon   string   `json:"razon"`
}

func (s *Server) dejarPasar(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	var in DejarPasarIn
	if !readJSON(w, r, &in) {
		return
	}
	run, err := s.Store.GetRun(r.Context(), in.RunID)
	if err != nil || run.AppID != a.ID {
		httpError(w, http.StatusBadRequest, i18n.M("no such run of this app"))
		return
	}
	if run.Deploy && accessOf(r).Role(a) != store.MemberAdmin {
		httpError(w, http.StatusForbidden, i18n.M("only administrators let a deploy through: it is deployed"))
		return
	}
	pases, again, err := s.Platform.DejarPasarSeguridad(r.Context(), a, run.ID, in.Huellas, in.Razon, login)
	var no *platform.NotRetryable
	out := map[string]any{"pases": pases, "run": again}
	switch {
	case errors.Is(err, platform.ErrSinHallazgo), errors.Is(err, store.ErrNotFound):
		httpError(w, http.StatusBadRequest, i18n.M("the run's review has no finding that stops it like that"))
		return
	case errors.Is(err, platform.ErrSinRazon):
		httpError(w, http.StatusBadRequest, i18n.M("say why it may pass"))
		return
	case errors.As(err, &no):
		// The passes are kept; the run could not go again (say why).
		out["note"] = no.Why
	case err != nil:
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	anotarDetalle(r, "pases", len(pases))
	writeJSON(w, out)
}

func (s *Server) levantarPase(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err == nil && id > 0 {
		err = s.Platform.LevantarPaseSeguridad(r.Context(), a, id, login)
	}
	switch {
	case err == nil:
		writeJSON(w, map[string]any{"ok": true})
	case errors.Is(err, store.ErrNotFound), id <= 0:
		httpError(w, http.StatusNotFound, i18n.M("this app has no such pass, or it was lifted already"))
	default:
		httpError(w, http.StatusInternalServerError, err.Error())
	}
}

// seguridadDetenidas are the apps the person sees whose default branch's
// newest review stops the deploy, for the bell.
func (s *Server) seguridadDetenidas(w http.ResponseWriter, r *http.Request, _ string) {
	list, err := s.Store.AppsDetenidas(r.Context(), orgOf(r))
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := []store.Detenida{}
	for _, d := range list {
		if a, err := s.Store.GetApp(r.Context(), d.App); err == nil && accessOf(r).Role(a) != "" {
			out = append(out, d)
		}
	}
	writeJSON(w, map[string]any{"detenidas": out})
}
