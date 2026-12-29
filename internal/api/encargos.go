package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/choques"
	"github.com/rendimiento-ai/rendimiento/internal/platform"
	"github.com/rendimiento-ai/rendimiento/internal/ruta"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// NewEncargo asks agents for something: what, the detail, and the app or
// run it is about.
type NewEncargo struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	App   string `json:"app"`
	// Infra, instead of an app: it is about the infrastructure.
	Infra bool   `json:"infra"`
	RunID *int64 `json:"runId"`
	// Categoria is its main theme ("" leaves it to the estimator).
	Categoria string `json:"categoria"`
	// Acceptance is how the person will know it is done (aceptacion.go).
	Acceptance []string `json:"acceptance"`
}

// EncargoEnLista is an encargo as the Ruta's list shows it: a delivered one
// also says where its work is, so a person sees what is not merged yet.
type EncargoEnLista struct {
	store.Encargo
	Delivery *EncargoDelivery `json:"delivery,omitempty"`
	// Atraso is how late its branch is, when it waited too long while the
	// default one moved on (Ruta 363).
	Atraso *platform.Atraso `json:"atraso,omitempty"`
}

// EncargoDelivery is the branch of a delivered encargo and its pull request:
// Pull 0 when it has none. Known is whether the forja said how it stands
// (Open, Merged; or that there is none); false when it did not answer, or
// spoke of another pull request than the one the links name. Repo and Forja
// make its links.
type EncargoDelivery struct {
	Branch string `json:"branch"`
	Pull   int    `json:"pull,omitempty"`
	Open   bool   `json:"open,omitempty"`
	Merged bool   `json:"merged,omitempty"`
	Known  bool   `json:"known"`
	Repo   string `json:"repo"`
	Forja  string `json:"forja,omitempty"`
	// Choques is whether its branch goes into the default branch cleanly,
	// and with which other ready encargos of its app it conflicts, and its
	// turn among them (nil: not known, as when the forja did not answer).
	Choques *choques.Encargo `json:"choques,omitempty"`
	// Cola is where its pull request stands in the app's integration queue
	// (encargo 118): waiting its turn, tested on top of the default branch,
	// or taken out because that failed. Accepting the encargo is what puts
	// it there, so a reviewed one shows it too.
	Cola *store.IntegrationTurn `json:"cola,omitempty"`
}

// choquesWait is how long the list waits for merges not worked out yet; the
// page asks again soon and gets the rest.
const choquesWait = 2 * time.Second

// listEncargos lists the open encargos, the most recently changed first
// (?all=1: also reviewed and cancelled; ?limit=: how many, 100 when it
// says none, so the page can ask for more; ?entregas=1: where the work of
// each delivered one is, which may ask the forja; ?categoria=: only the
// ones of a category, "ninguna" for those without one).
func (s *Server) listEncargos(w http.ResponseWriter, r *http.Request, _ string) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > store.MaxEncargos {
		limit = 100
	}
	cat, ok := categoriaDeConsulta(r.URL.Query().Get("categoria"))
	if !ok {
		httpError(w, http.StatusBadRequest, "unknown category")
		return
	}
	list, err := s.Store.ListEncargos(r.Context(), orgOf(r), r.URL.Query().Get("all") != "1", limit)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := []EncargoEnLista{}
	for _, e := range list {
		if cat != nil && e.Categoria != *cat {
			continue
		}
		if accessOf(r).Sees(e.App) { // an app whose list leaves the person out
			out = append(out, EncargoEnLista{Encargo: e})
		}
	}
	if r.URL.Query().Get("entregas") == "1" {
		s.entregas(r, out)
	}
	writeJSON(w, out)
}

// entregas says, of each delivered encargo of an app, its branch and its
// pull request: the one its links name, else the branch's on the forja
// (asked once per app, and kept two minutes, platform.BranchKinds).
func (s *Server) entregas(r *http.Request, list []EncargoEnLista) {
	if s.Platform == nil {
		return
	}
	porApp := map[string][]int{}
	for i, e := range list {
		if e.Status == store.EncargoDelivered && e.App != "" {
			porApp[e.App] = append(porApp[e.App], i)
		}
	}
	for name, is := range porApp {
		a, err := s.Store.GetApp(r.Context(), name)
		if err != nil || a.OrgID != orgOf(r) {
			continue
		}
		branches := make([]string, len(is))
		pulls := make([]int, len(is))
		for j, i := range is {
			branches[j], pulls[j] = ramaEntregada(list[i].Encargo)
		}
		kinds := s.Platform.BranchKinds(r.Context(), a, branches)
		for j, i := range is {
			d := &EncargoDelivery{Branch: branches[j], Pull: pulls[j], Repo: a.Repo, Forja: a.ForjaOf()}
			// What the forja says, when it answered and speaks of the same pull
			// request (or of none, and the links name none either). It knows the
			// recently updated ones, which a delivery's is.
			if k, ok := kinds.Branches[d.Branch]; ok && kinds.GitHub {
				switch {
				case k.Pull != 0 && (d.Pull == 0 || d.Pull == k.Pull):
					d.Pull, d.Open, d.Merged, d.Known = k.Pull, k.Open, k.Merged, true
				case k.Pull == 0 && d.Pull == 0:
					d.Known = true
				}
			}
			list[i].Delivery = d
		}
		mapa, err := s.Platform.Choques(r.Context(), a, choquesWait)
		if err != nil {
			continue // the rows still say where the work is
		}
		for _, i := range is {
			if c, ok := mapa.Of(list[i].ID); ok {
				list[i].Delivery.Choques = &c
			}
		}
	}
	s.colaDeEncargos(r, list)
	s.atrasos(r, list)
}

// atrasos says, of each encargo an agent has or handed over, how late its
// branch is, as the app's list of open branches last said: it waits for no
// forja, and a list not built yet is there the next time the page asks.
func (s *Server) atrasos(r *http.Request, list []EncargoEnLista) {
	porApp := map[string]map[int64]platform.Atraso{}
	for i, e := range list {
		if e.App == "" || (e.Status != store.EncargoTaken && e.Status != store.EncargoWaiting && e.Status != store.EncargoDelivered) {
			continue
		}
		m, ok := porApp[e.App]
		if !ok {
			if a, err := s.Store.GetApp(r.Context(), e.App); err == nil && a.OrgID == orgOf(r) {
				m = s.Platform.Atrasos(r.Context(), a)
			}
			porApp[e.App] = m
		}
		if t, ok := m[e.ID]; ok {
			list[i].Atraso = &t
		}
	}
}

// colaDeEncargos says, of each delivered or reviewed encargo whose branch is
// in its app's integration queue (or just left it because its test on top
// of the default branch failed), where it stands (encargo 118).
func (s *Server) colaDeEncargos(r *http.Request, list []EncargoEnLista) {
	porApp := map[string][]int{}
	for i, e := range list {
		if (e.Status == store.EncargoDelivered || e.Status == store.EncargoReviewed) && e.App != "" {
			porApp[e.App] = append(porApp[e.App], i)
		}
	}
	for name, is := range porApp {
		a, err := s.Store.GetApp(r.Context(), name)
		if err != nil || a.OrgID != orgOf(r) {
			continue
		}
		cola, err := s.Store.IntegrationQueue(r.Context(), a.ID)
		if err != nil || len(cola) == 0 {
			continue
		}
		byBranch := map[string]store.IntegrationTurn{}
		for _, t := range cola {
			if _, seen := byBranch[t.Branch]; !seen { // the open one comes first
				byBranch[t.Branch] = t
			}
		}
		for _, i := range is {
			branch, _ := ramaEntregada(list[i].Encargo)
			t, ok := byBranch[branch]
			if !ok {
				continue
			}
			if list[i].Delivery == nil {
				list[i].Delivery = &EncargoDelivery{Branch: branch, Pull: t.Pull, Repo: a.Repo, Forja: a.ForjaOf()}
			}
			list[i].Delivery.Cola = &t
		}
	}
}

// ramaEntregada is the branch a delivered encargo's work is on, and the pull
// request its links name (platform.RamaEntregada).
func ramaEntregada(e store.Encargo) (string, int) { return platform.RamaEntregada(e) }

// createEncargo leaves work for agents, pending until one takes it.
func (s *Server) createEncargo(w http.ResponseWriter, r *http.Request, login string) {
	var in NewEncargo
	if !readJSON(w, r, &in) {
		return
	}
	in.Title, in.App = strings.TrimSpace(in.Title), strings.TrimSpace(in.App)
	if in.Title == "" || len([]rune(in.Title)) > 200 || len([]rune(in.Body)) > 20000 {
		httpError(w, http.StatusBadRequest, "the title must be 1 to 200 characters, and the detail up to 20,000")
		return
	}
	if ruta.LooksSecret(in.Title) || ruta.LooksSecret(in.Body) {
		httpError(w, http.StatusBadRequest, "this looks like it contains a secret; say where it lives instead of its value")
		return
	}
	if !store.CategoriaValida(in.Categoria) {
		httpError(w, http.StatusBadRequest, "unknown category")
		return
	}
	frases, ok := frasesDe(w, in.Acceptance)
	if !ok {
		return
	}
	if in.Infra {
		if in.App != "" || in.RunID != nil {
			httpError(w, http.StatusBadRequest, "say an app or the infrastructure, not both")
			return
		}
		if !mayInfra(r) {
			httpError(w, http.StatusForbidden, "your role here does not allow this; ask an administrator")
			return
		}
	}
	var run *store.Run
	if in.RunID != nil {
		var err error
		run, err = s.Store.GetRun(r.Context(), *in.RunID)
		if err != nil {
			httpError(w, http.StatusBadRequest, "no such run")
			return
		}
		a, err := s.Store.GetAppByID(r.Context(), run.AppID)
		if err != nil || accessOf(r).Role(a) == "" {
			httpError(w, http.StatusBadRequest, "no such run")
			return
		}
		if in.App == "" {
			in.App = a.Name
		}
	}
	if in.App != "" {
		a, err := s.Store.GetApp(r.Context(), in.App)
		if err != nil || accessOf(r).Role(a) == "" {
			httpError(w, http.StatusBadRequest, "no such app: "+in.App)
			return
		}
		if store.RoleRank(accessOf(r).Role(a)) < store.RoleRank(store.MemberCollaborator) {
			httpError(w, http.StatusForbidden, "your role here does not allow this; ask an administrator")
			return
		}
	}
	// One open encargo per branch: a run of a branch that already has one
	// (the encargo it was made for, or one about another of its runs) is
	// added to that one, for whoever has it to read.
	if run != nil {
		if a, err := s.Store.GetAppByID(r.Context(), run.AppID); err == nil && run.Branch != a.DefaultBranch {
			if open, err := s.Store.OpenEncargoOnBranch(r.Context(), a, run.Branch); err == nil {
				note := in.Title
				if strings.TrimSpace(in.Body) != "" {
					note += "\n\n" + in.Body
				}
				for i, f := range frases {
					if i == 0 {
						note += "\n"
					}
					note += "\n- " + f
				}
				e, err := s.Store.NoteEncargo(r.Context(), open.ID, login, note)
				if err != nil {
					httpError(w, http.StatusInternalServerError, err.Error())
					return
				}
				s.Log.Info("encargo noted", "id", e.ID, "app", e.App, "run", run.ID, "by", login)
				writeJSON(w, e)
				return
			}
		}
	}
	e, err := s.Store.CreateEncargo(r.Context(), store.Encargo{Title: in.Title, Body: in.Body, App: in.App, Infra: in.Infra, RunID: in.RunID, CreatedBy: login, OrgID: orgOf(r), Categoria: in.Categoria, Acceptance: store.Frases(frases)})
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("encargo created", "id", e.ID, "app", e.App, "by", login)
	writeJSONStatus(w, http.StatusCreated, e)
}

// encargoID reads {id} of an encargo of the person's organization, or
// answers 400 or 404 (403 when it is about the infrastructure and the
// person, who may read it, may not change it).
func (s *Server) encargoID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpError(w, http.StatusBadRequest, "bad encargo id")
		return 0, false
	}
	if e, err := s.Store.Encargo(r.Context(), id); err == nil && (e.OrgID != orgOf(r) || !accessOf(r).Sees(e.App)) {
		httpError(w, http.StatusNotFound, "no such encargo")
		return 0, false
	} else if err == nil && e.Infra && r.Method != http.MethodGet && !mayInfra(r) {
		httpError(w, http.StatusForbidden, "your role here does not allow this; ask an administrator")
		return 0, false
	}
	return id, true
}

// getEncargo is one encargo with its history (?entregas=1: also where its
// work is once delivered, as in the list; its own page asks).
func (s *Server) getEncargo(w http.ResponseWriter, r *http.Request, _ string) {
	id, ok := s.encargoID(w, r)
	if !ok {
		return
	}
	e, err := s.Store.Encargo(r.Context(), id)
	if err == nil && r.URL.Query().Get("entregas") == "1" {
		una := []EncargoEnLista{{Encargo: e}}
		s.entregas(r, una)
		writeJSON(w, una[0])
		return
	}
	s.encargoAnswer(w, e, err)
}

// reviewEncargo is the person's answer to a delivered encargo: accepted,
// or sent back with a comment for the next agent.
func (s *Server) reviewEncargo(w http.ResponseWriter, r *http.Request, login string) {
	id, ok := s.encargoID(w, r)
	if !ok {
		return
	}
	var in struct {
		Accept  bool   `json:"accept"`
		Comment string `json:"comment"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Comment = strings.TrimSpace(in.Comment)
	if !in.Accept && in.Comment == "" {
		httpError(w, http.StatusBadRequest, "say what is missing, for the agent that takes it next")
		return
	}
	e, err := s.Store.ReviewEncargo(r.Context(), id, login, in.Accept, in.Comment)
	if err == nil && in.Accept && s.Platform != nil {
		// Accepting the work is the yes to merging the branch it delivered.
		s.Platform.ApproveLinks(r.Context(), e.Links, login)
	}
	s.encargoAnswer(w, e, err)
}

// routeEncargo is who does a pending encargo: the platform's AI, or the
// person's own agent.
func (s *Server) routeEncargo(w http.ResponseWriter, r *http.Request, login string) {
	id, ok := s.encargoID(w, r)
	if !ok {
		return
	}
	var in struct {
		Route string `json:"route"`
		Note  string `json:"note"` // what the person tells the agent that does it (optional)
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Route != store.RoutePlatform && in.Route != store.RouteLocal {
		httpError(w, http.StatusBadRequest, "route must be platform or local")
		return
	}
	note, ok := tellNote(w, in.Note)
	if !ok {
		return
	}
	e, err := s.Store.RouteEncargo(r.Context(), id, login, in.Route)
	if err == nil && note != "" {
		e, err = s.Store.TellEncargo(r.Context(), id, login, note)
	}
	s.encargoAnswer(w, e, err)
}

// tellNote checks what a person tells the agent when sending an encargo
// (again): trimmed, up to 4,000 characters, no secrets. It answers 400
// otherwise.
func tellNote(w http.ResponseWriter, note string) (string, bool) {
	note = strings.TrimSpace(note)
	switch {
	case len([]rune(note)) > 4000:
		httpError(w, http.StatusBadRequest, "the note is too long: up to 4,000 characters")
		return "", false
	case ruta.LooksSecret(note):
		httpError(w, http.StatusBadRequest, "this looks like it contains a secret; say where it lives instead of its value")
		return "", false
	}
	return note, true
}

// doEncargos sends pending encargos to the platform's coding agent.
func (s *Server) doEncargos(w http.ResponseWriter, r *http.Request, login string) {
	var in struct {
		IDs []int64 `json:"ids"`
		// Notes is what the person tells the agent about each one, by id
		// (optional): when sending again one it gave back, say.
		Notes map[int64]string `json:"notes"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if len(in.IDs) == 0 || len(in.IDs) > 100 {
		httpError(w, http.StatusBadRequest, "send 1 to 100 encargos")
		return
	}
	notes := map[int64]string{}
	for id, n := range in.Notes {
		note, ok := tellNote(w, n)
		if !ok {
			return
		}
		notes[id] = note
	}
	set, err := s.Store.AISettingsOf(r.Context(), orgOf(r))
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if set.CodeAgent == store.CodeAgentOff {
		httpError(w, http.StatusConflict, "the coding agent is off; an administrator turns it on on the AI page")
		return
	}
	// Only encargos of apps the person may act on (collaborator there).
	ids := in.IDs[:0:0]
	for _, id := range in.IDs {
		e, err := s.Store.Encargo(r.Context(), id)
		if err != nil || e.OrgID != orgOf(r) {
			continue
		}
		if e.Infra {
			if !mayInfra(r) {
				httpError(w, http.StatusForbidden, "your role here does not allow this; ask an administrator")
				return
			}
			if _, err := s.Store.InfraRepoOf(r.Context(), orgOf(r)); errors.Is(err, store.ErrNotFound) {
				httpError(w, http.StatusConflict, "the infrastructure has no repository yet; an administrator chooses it on the AI page")
				return
			} else if err != nil {
				httpError(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
		if e.App != "" {
			if a, err := s.Store.GetApp(r.Context(), e.App); err != nil ||
				store.RoleRank(accessOf(r).Role(a)) < store.RoleRank(store.MemberCollaborator) {
				continue
			}
		}
		ids = append(ids, id)
	}
	n, err := s.Store.DoEncargosTold(r.Context(), orgOf(r), ids, notes, login)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("encargos sent to the coding agent", "n", n, "by", login)
	writeJSON(w, map[string]int{"sent": n})
}

// reestimateEncargo asks the estimator to rate an encargo again.
func (s *Server) reestimateEncargo(w http.ResponseWriter, r *http.Request, login string) {
	id, ok := s.encargoID(w, r)
	if !ok {
		return
	}
	e, err := s.Store.ReestimateEncargo(r.Context(), id, login)
	s.encargoAnswer(w, e, err)
}

// cancelEncargo cancels an encargo that is not finished, with why when
// the person says it ({"reason": ...}, optional).
func (s *Server) cancelEncargo(w http.ResponseWriter, r *http.Request, login string) {
	id, ok := s.encargoID(w, r)
	if !ok {
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if r.ContentLength != 0 && !readJSON(w, r, &in) {
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if len([]rune(in.Reason)) > 2000 {
		httpError(w, http.StatusBadRequest, "the reason must be up to 2,000 characters")
		return
	}
	e, err := s.Store.CancelEncargo(r.Context(), id, login, in.Reason)
	s.encargoAnswer(w, e, err)
}

// soltarEncargo is a person letting go of an encargo an agent took (one with
// no news, say): pending again for any agent, with the reason in its history.
func (s *Server) soltarEncargo(w http.ResponseWriter, r *http.Request, login string) {
	id, ok := s.encargoID(w, r)
	if !ok {
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if r.ContentLength != 0 && !readJSON(w, r, &in) {
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if len([]rune(in.Reason)) > 2000 {
		httpError(w, http.StatusBadRequest, "the reason must be up to 2,000 characters")
		return
	}
	e, err := s.Store.SoltarPorPersona(r.Context(), id, login, in.Reason)
	s.encargoAnswer(w, e, err)
}

func (s *Server) encargoAnswer(w http.ResponseWriter, e store.Encargo, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		httpError(w, http.StatusNotFound, "no such encargo")
	case errors.Is(err, store.ErrEncargoState):
		httpError(w, http.StatusConflict, "the encargo is not in a state that allows this")
	case err != nil:
		httpError(w, http.StatusInternalServerError, err.Error())
	default:
		writeJSON(w, e)
	}
}

// appChoques is the map of an app's ready encargos (encargo 109): which go
// into the default branch cleanly, which conflict and where, the order to
// merge them, and what the default branch brought since.
func (s *Server) appChoques(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	m, err := s.Platform.Choques(r.Context(), a, choquesWait)
	if err != nil {
		httpError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, m)
}

// pedirActualizar asks the agent of a ready encargo whose branch conflicts
// with the default branch to update it (a comment of the person, which its
// agent reads).
func (s *Server) pedirActualizar(w http.ResponseWriter, r *http.Request, login string) {
	id, ok := s.encargoID(w, r)
	if !ok {
		return
	}
	e, err := s.Store.Encargo(r.Context(), id)
	if err != nil {
		s.encargoAnswer(w, e, err)
		return
	}
	if e.Status != store.EncargoDelivered || e.App == "" || s.Platform == nil {
		httpError(w, http.StatusConflict, "only a delivered encargo's branch is updated")
		return
	}
	a, err := s.Store.GetApp(r.Context(), e.App)
	if err != nil || a.OrgID != e.OrgID {
		httpError(w, http.StatusNotFound, "no such app")
		return
	}
	c, err := s.Platform.PedirActualizar(r.Context(), a, e, login)
	if errors.Is(err, platform.ErrNoChoca) {
		httpError(w, http.StatusConflict, "its branch goes into the default branch cleanly")
		return
	}
	if errors.Is(err, platform.ErrEnCola) {
		httpError(w, http.StatusConflict, "its branch is in the integration queue, which merges it with the default branch itself")
		return
	}
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("asked to update a branch", "encargo", e.ID, "by", login)
	writeJSONStatus(w, http.StatusCreated, c)
}
