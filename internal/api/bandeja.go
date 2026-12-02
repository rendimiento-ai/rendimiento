package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/bandeja"
	"github.com/rendimiento-ai/rendimiento/internal/platform"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- the inbox «Para integrar» (Ruta 272) ----

// puedeIntegrar says whether a role on an app may merge from the inbox:
// the same people as «Merge this branch».
func puedeIntegrar(role string) bool {
	return role == store.MemberCollaborator || role == store.MemberAdmin
}

// getBandeja is the inbox: what is ready to merge in every app the person
// sees, in order, and how many of each app's deliveries wait for a person.
func (s *Server) getBandeja(w http.ResponseWriter, r *http.Request, _ string) {
	all, err := s.Store.ListApps(r.Context())
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	acc := accessOf(r)
	var apps []*store.App
	for _, a := range all {
		if acc.Role(a) != "" {
			apps = append(apps, a)
		}
	}
	if s.Platform == nil {
		writeJSON(w, bandeja.Bandeja{Items: []bandeja.Item{}, Topes: []bandeja.Tope{}})
		return
	}
	b := s.Platform.Bandeja(r.Context(), apps)
	// A guest of an app sees its branches but merges none of them.
	b.Limpias = 0
	for i, it := range b.Items {
		if !puedeIntegrar(acc.RoleOn(it.App)) {
			b.Items[i].Merges = false
		}
		if b.Items[i].Merges && it.Clean {
			b.Limpias++
		}
	}
	writeJSON(w, b)
}

// bandejaIntegrar merges one ready branch from the inbox: its last run is
// approved («Merge this branch»), and the encargo delivered on it, if any,
// is marked reviewed.
func (s *Server) bandejaIntegrar(w http.ResponseWriter, r *http.Request, login string) {
	var in struct {
		App    string `json:"app"`
		Branch string `json:"branch"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Branch = strings.TrimSpace(in.Branch)
	a, err := s.Store.GetApp(r.Context(), in.App)
	if err == nil && !puedeIntegrar(accessOf(r).Role(a)) {
		err = store.ErrNotFound
	}
	if err != nil || in.Branch == "" || s.Platform == nil {
		httpError(w, http.StatusNotFound, "no such app")
		return
	}
	run, err := s.Platform.Integrar(r.Context(), a, in.Branch, login)
	var no *platform.NotApprovable
	switch {
	case errors.As(err, &no):
		httpError(w, http.StatusConflict, no.Why)
	case errors.Is(err, store.ErrNotFound):
		httpError(w, http.StatusNotFound, "no run of that branch")
	case err != nil:
		httpError(w, http.StatusInternalServerError, err.Error())
	default:
		s.Log.Info("merged from the inbox", "app", a.Name, "branch", in.Branch, "run", run.ID, "by", login)
		writeJSON(w, run)
	}
}
