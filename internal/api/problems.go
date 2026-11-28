package api

import (
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/problems"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ProblemList is the Problems page: what went wrong in the platform in the
// last 30 days, newest first, and how many problems are open.
type ProblemList struct {
	Open     int             `json:"open"`
	OpenFor  int             `json:"openForHours"` // a problem is open this long after it last happened
	Problems []store.Problem `json:"problems"`
}

// listProblems is the Problems page: warnings and errors the platform
// logged recently (an app's, or all), repeats grouped.
func (s *Server) listProblems(w http.ResponseWriter, r *http.Request, login string) {
	q := r.URL.Query()
	hidden, err := s.platformHidden(r.Context(), login)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	all, err := s.Store.ListProblems(r.Context(), q.Get("app"), time.Now().Add(-problems.Keep), q.Get("dismissed") == "1", 300)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	list := []store.Problem{}
	for _, p := range all {
		if !hidden[p.App] { // an app whose list leaves the person out
			list = append(list, p)
		}
	}
	open, err := s.Store.OpenProblems(r.Context(), slices.Collect(maps.Keys(hidden))...)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, ProblemList{Open: open, OpenFor: int(store.ProblemOpenFor.Hours()), Problems: list})
}

// problemCount is the navigation badge's number.
func (s *Server) problemCount(w http.ResponseWriter, r *http.Request, login string) {
	hidden, err := s.platformHidden(r.Context(), login)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	open, err := s.Store.OpenProblems(r.Context(), slices.Collect(maps.Keys(hidden))...)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, map[string]int{"open": open})
}

// dismissProblem hides a problem until it happens again.
func (s *Server) dismissProblem(w http.ResponseWriter, r *http.Request, login string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpError(w, http.StatusBadRequest, "bad problem id")
		return
	}
	hidden, err := s.platformHidden(r.Context(), login)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if app, err := s.Store.ProblemApp(r.Context(), id); err == nil && hidden[app] {
		httpError(w, http.StatusNotFound, "no such problem")
		return
	}
	if err := s.Store.DismissProblem(r.Context(), id); errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusNotFound, "no such problem")
		return
	} else if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("problem dismissed", "id", id, "by", login)
	w.WriteHeader(http.StatusNoContent)
}

// SeReparaView is one message of the list of problems that repair
// themselves, on the Problems page: where it comes from, whether it is in
// use, and how many problems it closed in the last 30 days.
type SeReparaView struct {
	Mensaje   string     `json:"mensaje"`
	DeSiempre bool       `json:"deSiempre"`
	Quitado   bool       `json:"quitado"`
	Por       string     `json:"por,omitempty"` // who added it, or took it out
	At        *time.Time `json:"at,omitempty"`
	Cerrados  int        `json:"cerrados"`
	Ultimo    *time.Time `json:"ultimo,omitempty"`
}

// seReparan is the list: the built-in messages first (those taken out
// included, to put back), then the ones added, newest first.
func (s *Server) seReparan(w http.ResponseWriter, r *http.Request, _ string) {
	out, err := s.listaSeReparan(r)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, out)
}

func (s *Server) listaSeReparan(r *http.Request) ([]SeReparaView, error) {
	sr, err := s.Store.GetSeReparan(r.Context())
	if err != nil {
		return nil, err
	}
	cerrados, err := s.Store.CerradosPor(r.Context(), problems.ResolvedQuiet)
	if err != nil {
		return nil, err
	}
	con := func(v SeReparaView) SeReparaView {
		if c, ok := cerrados[v.Mensaje]; ok {
			v.Cerrados, v.Ultimo = c.Cuantos, &c.Ultimo
		}
		return v
	}
	quitado := map[string]store.MensajeEditado{}
	for _, q := range sr.Quitados {
		quitado[q.Mensaje] = q
	}
	out := []SeReparaView{}
	for i := len(sr.Agregados) - 1; i >= 0; i-- {
		a := sr.Agregados[i]
		if !problems.DeSiempre(a.Mensaje) {
			at := a.At
			out = append(out, con(SeReparaView{Mensaje: a.Mensaje, Por: a.Por, At: &at}))
		}
	}
	for _, m := range problems.Retried {
		v := SeReparaView{Mensaje: m, DeSiempre: true}
		if q, ok := quitado[m]; ok {
			at := q.At
			v.Quitado, v.Por, v.At = true, q.Por, &at
		}
		out = append(out, con(v))
	}
	return out, nil
}

// putSeRepara puts a message in the list of problems that repair
// themselves (seRepara true) or takes it out. A built-in message taken out
// is kept as taken out, to put back; an added one is simply removed. A
// message put in closes its quiet problems at once.
func (s *Server) putSeRepara(w http.ResponseWriter, r *http.Request, login string) {
	var in struct {
		Mensaje  string `json:"mensaje"`
		SeRepara bool   `json:"seRepara"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	m := strings.TrimSpace(in.Mensaje)
	if m == "" || len(m) > 300 {
		httpError(w, http.StatusBadRequest, "which message? (up to 300 characters)")
		return
	}
	sr, err := s.Store.GetSeReparan(r.Context())
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	sin := func(l []store.MensajeEditado) []store.MensajeEditado {
		return slices.DeleteFunc(slices.Clone(l), func(e store.MensajeEditado) bool { return e.Mensaje == m })
	}
	sr.Agregados, sr.Quitados = sin(sr.Agregados), sin(sr.Quitados)
	ahora := time.Now().UTC()
	switch {
	case in.SeRepara && !problems.DeSiempre(m):
		sr.Agregados = append(sr.Agregados, store.MensajeEditado{Mensaje: m, Por: login, At: ahora})
	case !in.SeRepara && problems.DeSiempre(m):
		sr.Quitados = append(sr.Quitados, store.MensajeEditado{Mensaje: m, Por: login, At: ahora})
	}
	if err := s.Store.SaveSeReparan(r.Context(), sr, login); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if in.SeRepara {
		if _, err := s.Store.ResolveQuietProblems(r.Context(), []string{m}, time.Now().Add(-problems.Quiet), problems.ResolvedQuiet); err != nil {
			httpError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	s.Log.Info("problems that repair themselves changed", "message", m, "repairs", in.SeRepara, "by", login)
	out, err := s.listaSeReparan(r)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, out)
}
