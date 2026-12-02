package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/agentes"
	"github.com/rendimiento-ai/rendimiento/internal/bandeja"
	"github.com/rendimiento-ai/rendimiento/internal/i18n"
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
		b := bandeja.Bandeja{Items: []bandeja.Item{}, Topes: []bandeja.Tope{}}
		writeJSON(w, BandejaView{Bandeja: b, Pregon: agentes.Cifras(b)})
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
	writeJSON(w, BandejaView{Bandeja: b, Pregon: s.Pregonero.Pregon(orgOf(r), b, i18n.FromRequest(r))})
}

// BandejaView is the inbox with what El Pregonero says of it: the numbers
// always, and its words once written for this same inbox.
type BandejaView struct {
	bandeja.Bandeja
	Pregon agentes.Pregon `json:"pregon"`
}

// PregoneroView is when the summary of the day goes out, and whether it
// can (emails are set up).
type PregoneroView struct {
	store.PregoneroAjustes
	Horas    []string `json:"horasEfectivas"`
	TimeZone string   `json:"timeZone"`
	Correo   bool     `json:"correo"`
}

func (s *Server) pregoneroView(w http.ResponseWriter, r *http.Request) {
	a, err := s.Store.GetPregonero(r.Context())
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, PregoneroView{PregoneroAjustes: a, Horas: a.Horas(), TimeZone: s.summaryTZ().String(), Correo: s.Notify.Enabled()})
}

// getPregonero is when El Pregonero's summary of the day goes out.
func (s *Server) getPregonero(w http.ResponseWriter, r *http.Request, _ string) {
	s.pregoneroView(w, r)
}

// putPregonero sets when the summary of the day goes out: at most two
// hours a day, as «15:04», or off.
func (s *Server) putPregonero(w http.ResponseWriter, r *http.Request, login string) {
	var in store.PregoneroAjustes
	if !readJSON(w, r, &in) {
		return
	}
	if len(in.HorasSet) > 2 {
		httpError(w, http.StatusBadRequest, "the summary of the day goes out at most twice a day, at hours like 09:00")
		return
	}
	for _, h := range in.HorasSet {
		if _, err := time.Parse("15:04", strings.TrimSpace(h)); err != nil {
			httpError(w, http.StatusBadRequest, "the summary of the day goes out at most twice a day, at hours like 09:00")
			return
		}
	}
	if err := s.Store.SavePregonero(r.Context(), in, login); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("el pregonero's hours saved", "hours", in.HorasSet, "off", in.Apagado, "by", login)
	s.pregoneroView(w, r)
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
