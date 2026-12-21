package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/ruta"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

var rutaKinds = map[string]bool{store.KindDecision: true, store.KindManual: true, store.KindPendiente: true, store.KindNota: true, store.KindVivido: true}

// RutaInput is what a person writes or changes on the Ruta page.
type RutaInput struct {
	Kind  string   `json:"kind"`
	Title string   `json:"title"`
	Body  string   `json:"body"`
	Tags  []string `json:"tags"`
	Done  bool     `json:"done"`
	// App is the app the entry is about ("" for none) and Discarded why it
	// was set aside; left out, they stay as they are.
	App       *string `json:"app,omitempty"`
	Discarded *string `json:"discarded,omitempty"`
	// Categoria is its main theme, one of store.Categorias ("" for none);
	// left out, a new entry takes it from its tags and a change keeps it.
	Categoria *string `json:"categoria,omitempty"`
}

// check tidies an entry from the Ruta page (trimmed title, lowercase tags)
// and says what is wrong with it, or "".
func (in *RutaInput) check() string {
	in.Title = strings.TrimSpace(in.Title)
	tags := []string{}
	for _, t := range in.Tags {
		if t = strings.ToLower(strings.TrimSpace(t)); t != "" {
			tags = append(tags, t)
		}
	}
	in.Tags = tags
	switch {
	case !rutaKinds[in.Kind]:
		return "unknown kind"
	case in.Title == "" || len([]rune(in.Title)) > 200:
		return "the title must be 1 to 200 characters"
	case len([]rune(in.Body)) > 50000:
		return "the text is longer than 50,000 characters"
	case len(in.Tags) > 10:
		return "at most 10 tags"
	case ruta.LooksSecret(in.Title + "\n" + in.Body + "\n" + strings.Join(in.Tags, " ")):
		return "this looks like it contains a secret (a password, token or key); the Ruta keeps no secrets"
	case in.Discarded != nil && (len([]rune(*in.Discarded)) > 1000 || ruta.LooksSecret(*in.Discarded)):
		return "why it was set aside must be up to 1,000 characters, with no secrets"
	case in.Categoria != nil && !store.CategoriaValida(*in.Categoria):
		return "unknown category"
	}
	return ""
}

// rutaApp checks the app an entry from the Ruta page is to be about: ""
// for none, else one of the organization's apps the person enters.
func (s *Server) rutaApp(r *http.Request, name string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", true
	}
	a, err := s.Store.GetApp(r.Context(), name)
	if err != nil || accessOf(r).Role(a) == "" {
		return "", false
	}
	return a.Name, true
}

// listRuta is the Ruta page's list: entries by kind and text, and by
// category (?categoria=, "ninguna" for the ones without one).
func (s *Server) listRuta(w http.ResponseWriter, r *http.Request, _ string) {
	q := r.URL.Query()
	kind := q.Get("kind")
	if kind != "" && !rutaKinds[kind] {
		httpError(w, http.StatusBadRequest, "unknown kind")
		return
	}
	cat, ok := categoriaDeConsulta(q.Get("categoria"))
	if !ok {
		httpError(w, http.StatusBadRequest, "unknown category")
		return
	}
	all, err := s.Store.SearchRuta(r.Context(), orgOf(r), kind, strings.TrimSpace(q.Get("q")), 500)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	list := []store.RutaEntry{}
	for _, e := range all {
		if !rutaAboutHidden(accessOf(r), e) && (cat == nil || e.Categoria == *cat) {
			list = append(list, e)
		}
	}
	writeJSON(w, list)
}

// SinCategoria is how a list asks for the entries or encargos without a
// category (?categoria=ninguna).
const SinCategoria = "ninguna"

// categoriaDeConsulta reads a list's ?categoria=: nil for all, else the
// category to keep ("" for the ones without one); false when unknown.
func categoriaDeConsulta(v string) (*string, bool) {
	v = strings.TrimSpace(v)
	switch {
	case v == "":
		return nil, true
	case v == SinCategoria:
		none := ""
		return &none, true
	case store.CategoriaValida(v):
		return &v, true
	}
	return nil, false
}

// addRuta writes an entry from the Ruta page, signed by the person.
func (s *Server) addRuta(w http.ResponseWriter, r *http.Request, login string) {
	var in RutaInput
	if !readJSON(w, r, &in) {
		return
	}
	if msg := in.check(); msg != "" {
		httpError(w, http.StatusBadRequest, msg)
		return
	}
	e := store.RutaEntry{Kind: in.Kind, Title: in.Title, Body: in.Body, Tags: in.Tags, Done: in.Done, Author: login, OrgID: orgOf(r)}
	if in.Categoria != nil {
		e.Categoria = *in.Categoria
	}
	if in.App != nil {
		app, ok := s.rutaApp(r, *in.App)
		if !ok {
			httpError(w, http.StatusBadRequest, "no such app")
			return
		}
		e.App = app
	}
	if in.Discarded != nil {
		e.Discarded = strings.TrimSpace(*in.Discarded)
	}
	e, err := s.Store.AddRuta(r.Context(), e)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSONStatus(w, http.StatusCreated, e)
}

// rutaID reads the entry ID from the URL (400 when it is not a number).
func rutaID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpError(w, http.StatusBadRequest, "bad entry id")
		return 0, false
	}
	return id, true
}

// updateRuta changes an entry from the Ruta page.
func (s *Server) updateRuta(w http.ResponseWriter, r *http.Request, login string) {
	id, ok := rutaID(w, r)
	if !ok {
		return
	}
	var in RutaInput
	if !readJSON(w, r, &in) {
		return
	}
	e, err := s.Store.Ruta(r.Context(), id)
	if err == nil && (e.OrgID != orgOf(r) || rutaAboutHidden(accessOf(r), e)) {
		err = store.ErrNotFound
	}
	if errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusNotFound, "no such entry")
		return
	} else if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	in.Kind = e.Kind // the kind never changes
	if msg := in.check(); msg != "" {
		httpError(w, http.StatusBadRequest, msg)
		return
	}
	e.Title, e.Body, e.Tags, e.Done = in.Title, in.Body, in.Tags, in.Done
	if in.Categoria != nil {
		e.Categoria = *in.Categoria
	}
	if in.App != nil {
		app, ok := s.rutaApp(r, *in.App)
		if !ok {
			httpError(w, http.StatusBadRequest, "no such app")
			return
		}
		e.App = app
	}
	if in.Discarded != nil {
		e.Discarded = strings.TrimSpace(*in.Discarded)
	}
	e, err = s.Store.UpdateRuta(r.Context(), e, login)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, e)
}

// archiveRuta hides an entry from lists; it is kept.
func (s *Server) archiveRuta(w http.ResponseWriter, r *http.Request, login string) {
	id, ok := rutaID(w, r)
	if !ok {
		return
	}
	if e, err := s.Store.Ruta(r.Context(), id); err != nil || e.OrgID != orgOf(r) || rutaAboutHidden(accessOf(r), e) {
		httpError(w, http.StatusNotFound, "no such entry")
		return
	}
	if err := s.Store.ArchiveRuta(r.Context(), id); errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusNotFound, "no such entry")
		return
	} else if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("ruta entry archived", "id", id, "by", login)
	w.WriteHeader(http.StatusNoContent)
}

// RutaActivity is the agents' side of the Ruta page: their turns and what they did.
type RutaActivity struct {
	Cargos  []store.Cargo          `json:"cargos"`
	Actions []store.AgentActionRow `json:"actions"`
}

// rutaActivity is the Ruta's Activity tab: agents' cargos and every tool
// call they made.
func (s *Server) rutaActivity(w http.ResponseWriter, r *http.Request, _ string) {
	cargos, err := s.Store.ListCargos(r.Context(), orgOf(r), 100)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	all, err := s.Store.ListAgentActions(r.Context(), orgOf(r), 200)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	actions := []store.AgentActionRow{}
	for _, a := range all {
		if accessOf(r).Sees(argsApp(a.Args)) { // a call about an app whose list leaves the person out
			actions = append(actions, a)
		}
	}
	writeJSON(w, RutaActivity{Cargos: cargos, Actions: actions})
}

// ---- agent keys ----

// NewAgentKey asks for a key.
type NewAgentKey struct {
	Name string `json:"name"`
	// Role is reader or collaborator (admin is reserved for what will need
	// a person's approval); without it, CanWrite picks one (older clients).
	Role     string   `json:"role"`
	CanWrite bool     `json:"canWrite"`
	Apps     []string `json:"apps"` // empty: every app
	Days     int      `json:"days"` // 1 to 90
	// Modelo is whether the agent's model runs in this installation
	// (interno) or outside it (externo, the default): an external key does
	// not see the apps whose data does not leave (encargo 120).
	Modelo string `json:"modelo"`
}

// CreatedAgentKey is the answer: the token appears here once and never again.
type CreatedAgentKey struct {
	Key      store.AgentKey `json:"key"`
	Token    string         `json:"token"`
	Endpoint string         `json:"endpoint"`
}

// listAgentKeys lists the agents' keys (names and rights; never the keys).
func (s *Server) listAgentKeys(w http.ResponseWriter, r *http.Request, _ string) {
	keys, err := s.Store.ListAgentKeys(r.Context(), orgOf(r))
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, keys)
}

// createAgentKey makes a key for an agent, read-only or able to write, that
// lasts the days asked for. The key is shown once, in this answer; only its
// hash is kept.
func (s *Server) createAgentKey(w http.ResponseWriter, r *http.Request, login string) {
	var in NewAgentKey
	if !readJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 60 {
		httpError(w, http.StatusBadRequest, "the name must be 1 to 60 characters")
		return
	}
	if in.Days < 1 || time.Duration(in.Days)*24*time.Hour > ruta.MaxKeyLifetime {
		httpError(w, http.StatusBadRequest, "a key lives 1 to 90 days")
		return
	}
	if in.Role == "" {
		in.Role = store.RoleReader
		if in.CanWrite {
			in.Role = store.RoleCollaborator
		}
	}
	if in.Role != store.RoleReader && in.Role != store.RoleCollaborator {
		httpError(w, http.StatusBadRequest, "role must be reader or collaborator")
		return
	}
	apps := []string{}
	for _, a := range in.Apps {
		a = strings.TrimSpace(a)
		if a == "" {
			continue
		}
		if app, err := s.Store.GetApp(r.Context(), a); err != nil || app.OrgID != orgOf(r) {
			httpError(w, http.StatusBadRequest, "no such app: "+a)
			return
		}
		apps = append(apps, a)
	}
	token, hash, err := ruta.NewToken()
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if in.Modelo != store.ModeloInterno && in.Modelo != store.ModeloExterno && in.Modelo != "" {
		httpError(w, http.StatusBadRequest, "modelo must be interno or externo")
		return
	}
	k, err := s.Store.CreateAgentKeyModelo(r.Context(), orgOf(r), in.Name, hash, in.Role, apps, login, time.Now().Add(time.Duration(in.Days)*24*time.Hour), in.Modelo)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("agent key created", "id", k.ID, "name", k.Name, "role", k.Role, "apps", k.Apps, "modelo", k.Modelo, "by", login)
	writeJSONStatus(w, http.StatusCreated, CreatedAgentKey{Key: k, Token: token, Endpoint: strings.TrimRight(s.BaseURL, "/") + "/mcp"})
}

// putAgentKeyModelo says whether a key's model runs in this installation
// (interno) or outside it (externo): an external key does not see the apps
// whose data does not leave (encargo 120).
func (s *Server) putAgentKeyModelo(w http.ResponseWriter, r *http.Request, login string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpError(w, http.StatusBadRequest, "bad key id")
		return
	}
	var in struct {
		Modelo string `json:"modelo"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Modelo != store.ModeloInterno && in.Modelo != store.ModeloExterno {
		httpError(w, http.StatusBadRequest, "modelo must be interno or externo")
		return
	}
	if err := s.Store.SetAgentKeyModelo(r.Context(), orgOf(r), id, in.Modelo); errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusNotFound, "no such key")
		return
	} else if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("agent key model set", "id", id, "modelo", in.Modelo, "by", login)
	w.WriteHeader(http.StatusNoContent)
}

// revokeAgentKey stops a key from working.
func (s *Server) revokeAgentKey(w http.ResponseWriter, r *http.Request, login string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpError(w, http.StatusBadRequest, "bad key id")
		return
	}
	if k, err := s.Store.AgentKey(r.Context(), id); err != nil || k.OrgID != orgOf(r) {
		httpError(w, http.StatusNotFound, "no such key, or already revoked")
		return
	}
	if err := s.Store.RevokeAgentKey(r.Context(), id); errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusNotFound, "no such key, or already revoked")
		return
	} else if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("agent key revoked", "id", id, "by", login)
	w.WriteHeader(http.StatusNoContent)
}

// EstadoPendiente is what the Ruta page shows beside an open to-do (Ruta
// 267): its branches, the agents doing it, and the merged branches a
// person has to confirm («¿Ya quedaron?»): none, nothing to confirm.
type EstadoPendiente struct {
	Ramas        []store.RamaDeEntrada `json:"ramas"`
	Tienen       []store.QuienTiene    `json:"tienen"`
	PorConfirmar []store.RamaDeEntrada `json:"porConfirmar"`
}

// rutaEstado is, by entry, what is known of the open to-dos the person
// sees: the ones with no branch and nobody on them are left out.
func (s *Server) rutaEstado(w http.ResponseWriter, r *http.Request, _ string) {
	all, err := s.Store.SearchRuta(r.Context(), orgOf(r), store.KindPendiente, "", 500)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var ids []int64
	for _, e := range all {
		if !e.Done && e.Discarded == "" && !rutaAboutHidden(accessOf(r), e) {
			ids = append(ids, e.ID)
		}
	}
	st, err := s.Store.EstadoEntradas(r.Context(), ids)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := map[int64]EstadoPendiente{}
	for id, e := range st {
		if len(e.Ramas) == 0 && len(e.Tienen) == 0 {
			continue
		}
		p := EstadoPendiente{Ramas: e.Ramas, Tienen: e.Tienen, PorConfirmar: e.Integradas()}
		if p.PorConfirmar == nil {
			p.PorConfirmar = []store.RamaDeEntrada{}
		}
		out[id] = p
	}
	writeJSON(w, out)
}

// sigueAbierto is a person's «Sigue abierto» on a to-do whose branch was
// merged: it leaves «¿Ya quedaron?» until another of its branches is.
func (s *Server) sigueAbierto(w http.ResponseWriter, r *http.Request, login string) {
	id, ok := rutaID(w, r)
	if !ok {
		return
	}
	if e, err := s.Store.Ruta(r.Context(), id); err != nil || e.OrgID != orgOf(r) || e.ArchivedAt != nil || rutaAboutHidden(accessOf(r), e) {
		httpError(w, http.StatusNotFound, "no such entry")
		return
	}
	if err := s.Store.SigueAbierta(r.Context(), id); errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusConflict, "only a to-do stays open")
		return
	} else if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("ruta to-do still open", "id", id, "by", login)
	w.WriteHeader(http.StatusNoContent)
}
