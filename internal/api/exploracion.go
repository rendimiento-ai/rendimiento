package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/platform"
	"github.com/rendimiento-ai/rendimiento/internal/ruta"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- exploratory tests of a pull request's copy (Ruta 294 and 400) ----
//
// {n} is the pull request's number, or 0 for the published site, where the
// explorer only looks (Ruta 409).
//
// Whoever can see the app reads what an exploration did and found; whoever
// may merge asks for one, with its time and the most it may cost, stops it,
// and decides what to do with each finding. An agent's key can do none.

// What one may be asked for.
var exploraMinutos = map[int]bool{10: true, 20: true, 40: true}

const (
	exploraTopeMin = 100_000    // $0.10
	exploraTopeMax = 10_000_000 // $10.00
)

func (s *Server) exploracionRoutes(r *rutas) {
	r.auth(store.MemberGuest, "GET /api/apps/{app}/copias/{n}/exploracion", s.verExploracion)
	r.auth(store.MemberCollaborator, "POST /api/apps/{app}/copias/{n}/exploracion", s.pedirExploracion)
	r.auth(store.MemberCollaborator, "POST /api/apps/{app}/copias/{n}/exploracion/{id}/detener", s.detenerExploracion)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/copias/{n}/hallazgos/{id}/foto", s.fotoDeHallazgo)
	r.auth(store.MemberCollaborator, "POST /api/apps/{app}/copias/{n}/hallazgos/{id}/encargo", s.encargoDeHallazgo)
	r.auth(store.MemberCollaborator, "POST /api/apps/{app}/copias/{n}/hallazgos/{id}/no-es", s.hallazgoNoEs)
	r.auth(store.MemberGuest, "GET /api/exploraciones/listas", s.exploracionesListas)
}

// exploraTarget reads the app and {n} of the URL: a pull request's copy, or
// the published site.
func (s *Server) exploraTarget(w http.ResponseWriter, r *http.Request) (*store.App, int) {
	if r.PathValue("n") == strconv.Itoa(platform.SitioVivo) {
		return s.app(w, r), platform.SitioVivo
	}
	return s.copiaTarget(w, r)
}

// ExploracionView is a copy's exploration page.
type ExploracionView struct {
	platform.CopiaPorExplorar
	Exploracion *store.Exploracion `json:"exploracion,omitempty"`
}

func (s *Server) verExploracion(w http.ResponseWriter, r *http.Request, login string) {
	a, n := s.exploraTarget(w, r)
	if a == nil {
		return
	}
	c, err := s.Platform.PorExplorar(r.Context(), a, n)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	e, err := s.Store.UltimaExploracion(r.Context(), a.ID, n)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if e != nil && e.PedidaPor == login {
		if err := s.Store.ExploracionVista(r.Context(), e.ID, login); err != nil {
			s.Log.Warn("exploration: seen", "id", e.ID, "err", err)
		}
	}
	writeJSON(w, ExploracionView{CopiaPorExplorar: c, Exploracion: e})
}

func (s *Server) pedirExploracion(w http.ResponseWriter, r *http.Request, login string) {
	a, n := s.exploraTarget(w, r)
	if a == nil {
		return
	}
	var in struct {
		Objetivo   string `json:"objetivo"`
		Minutos    int    `json:"minutos"`
		TopeMicros int64  `json:"topeMicros"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Objetivo = strings.TrimSpace(in.Objetivo)
	switch l := utf8.RuneCountInString(in.Objetivo); {
	case l < 5 || l > 1000:
		httpError(w, http.StatusBadRequest, i18n.M("say what it should try, in 5 to 1,000 characters"))
		return
	case !exploraMinutos[in.Minutos]:
		httpError(w, http.StatusBadRequest, i18n.M("the time must be 10, 20 or 40 minutes"))
		return
	case in.TopeMicros < exploraTopeMin || in.TopeMicros > exploraTopeMax:
		httpError(w, http.StatusBadRequest, i18n.M("the most it may spend must be between $0.10 and $10.00"))
		return
	case ruta.LooksSecret(in.Objetivo):
		httpError(w, http.StatusBadRequest, i18n.M("this looks like it contains a secret; say where it lives instead of its value"))
		return
	}
	c, err := s.Platform.PorExplorar(r.Context(), a, n)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if c.Reason != "" {
		httpError(w, http.StatusConflict, c.Reason)
		return
	}
	e, err := s.Store.PedirExploracion(r.Context(), store.Exploracion{AppID: a.ID, Pull: n, Objetivo: in.Objetivo, Minutos: in.Minutos,
		TopeMicros: in.TopeMicros, Idioma: string(i18n.FromRequest(r)), PedidaPor: login})
	if errors.Is(err, store.ErrExplorando) {
		why := i18n.M("this copy is already being explored")
		if n == platform.SitioVivo {
			why = i18n.M("the site is already being explored")
		}
		httpError(w, http.StatusConflict, why)
		return
	}
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	anotarDetalle(r, "tope", in.TopeMicros)
	writeJSONStatus(w, http.StatusCreated, e)
}

// delaExploracion reads the app, the pull request and {id} of the URL.
func (s *Server) delaExploracion(w http.ResponseWriter, r *http.Request) (*store.App, int, int64) {
	a, n := s.exploraTarget(w, r)
	if a == nil {
		return nil, 0, 0
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpError(w, http.StatusBadRequest, i18n.M("bad number"))
		return nil, 0, 0
	}
	return a, n, id
}

// exploracionError answers a failed action on one.
func exploracionError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusNotFound, i18n.M("this exploration is no longer there"))
		return
	}
	httpError(w, http.StatusInternalServerError, err.Error())
}

func (s *Server) detenerExploracion(w http.ResponseWriter, r *http.Request, _ string) {
	a, n, id := s.delaExploracion(w, r)
	if a == nil {
		return
	}
	if err := s.Store.DetenerExploracion(r.Context(), a.ID, n, id); err != nil {
		exploracionError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) fotoDeHallazgo(w http.ResponseWriter, r *http.Request, _ string) {
	a, n, id := s.delaExploracion(w, r)
	if a == nil {
		return
	}
	jpg, err := s.Store.FotoDeHallazgo(r.Context(), a.ID, n, id)
	if err != nil {
		exploracionError(w, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "image/jpeg")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "private, max-age=86400, immutable")
	_, _ = w.Write(jpg)
}

func (s *Server) hallazgoNoEs(w http.ResponseWriter, r *http.Request, login string) {
	a, n, id := s.delaExploracion(w, r)
	if a == nil {
		return
	}
	var in struct {
		NoEs bool `json:"noEs"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.Store.HallazgoNoEs(r.Context(), a.ID, n, id, in.NoEs, login); err != nil {
		exploracionError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// encargoDeHallazgo makes an encargo of a finding, about the run whose copy
// it was seen in; when that branch has an encargo open, the finding is
// added to it, as any other about the branch is.
func (s *Server) encargoDeHallazgo(w http.ResponseWriter, r *http.Request, login string) {
	a, n, id := s.delaExploracion(w, r)
	if a == nil {
		return
	}
	es := i18n.FromRequest(r) == i18n.Spanish
	num, made, err := s.Store.EncargoDeHallazgo(r.Context(), a.ID, n, id, login, func(ctx context.Context, h store.ExploracionHallazgo, run int64) (int64, error) {
		title, body := recortarTitulo(h.Titulo), cuerpoDeHallazgo(h, n, es)
		e := store.Encargo{Title: title, Body: body, App: a.Name, CreatedBy: login, OrgID: a.OrgID}
		if rn, err := s.Store.GetRun(ctx, run); err == nil && rn.AppID == a.ID && rn.Event == store.JuntasEvent {
			// Its temporary branch goes with the copy: the encargo names
			// the branches it had, and is about none of them.
			if j, err := s.Store.JuntasDeRun(ctx, rn.ID); err == nil {
				e.Body += ramasJuntas(j, es)
			}
		} else if err == nil && rn.AppID == a.ID {
			e.RunID = &rn.ID
			if rn.Branch != a.DefaultBranch {
				if open, err := s.Store.OpenEncargoOnBranch(ctx, a, rn.Branch); err == nil {
					got, err := s.Store.NoteEncargo(ctx, open.ID, login, title+"\n\n"+body)
					return got.ID, err
				}
			}
		}
		got, err := s.Store.CreateEncargo(ctx, e)
		return got.ID, err
	})
	if err != nil {
		exploracionError(w, err)
		return
	}
	anotarDetalle(r, "encargo", num)
	writeJSON(w, map[string]any{"encargo": num, "nuevo": made})
}

func recortarTitulo(s string) string {
	if r := []rune(s); len(r) > 200 {
		return string(r[:199]) + "…"
	}
	return s
}

// ramasJuntas says which branches a copy of several had.
func ramasJuntas(j store.Juntas, es bool) string {
	var names []string
	for _, r := range j.Dentro() {
		names = append(names, "`"+r.Branch+"`")
	}
	if es {
		return "\nLa copia tenía juntas estas ramas; puede venir de una de ellas o de su mezcla: " + strings.Join(names, ", ") + ".\n"
	}
	return "\nThe copy had these branches together; it may come from one of them or from their mix: " + strings.Join(names, ", ") + ".\n"
}

// sitioDe names where a finding was seen.
func sitioDe(pull int, es bool) string {
	switch {
	case pull == platform.SitioVivo && es:
		return "el sitio publicado"
	case pull == platform.SitioVivo:
		return "the published site"
	case store.EsJuntas(pull) && es:
		return "la copia de varias ramas juntas"
	case store.EsJuntas(pull):
		return "the copy of several branches together"
	case es:
		return fmt.Sprintf("la copia de la solicitud n.º %d", pull)
	}
	return fmt.Sprintf("the copy of pull request #%d", pull)
}

// cuerpoDeHallazgo is what an encargo says of a finding.
func cuerpoDeHallazgo(h store.ExploracionHallazgo, pull int, es bool) string {
	para, donde, visto := "To see it:", "In "+sitioDe(pull, false)+", at %s (%s).", "The explorer saw it %d times."
	aparato := map[string]string{"phone": "phone", "computer": "computer"}[h.Aparato]
	if es {
		para, donde, visto = "Para verlo:", "En "+sitioDe(pull, true)+", en %s (%s).", "El explorador lo vio %d veces."
		aparato = map[string]string{"phone": "teléfono", "computer": "computadora"}[h.Aparato]
	}
	var b strings.Builder
	b.WriteString(h.Que + "\n\n" + para + "\n")
	for i, p := range h.Pasos {
		fmt.Fprintf(&b, "%d. %s\n", i+1, p)
	}
	fmt.Fprintf(&b, "\n"+donde+" "+visto+"\n", h.Ruta, aparato, h.Veces)
	return b.String()
}

// exploracionesListas are those the person asked for that ended and were
// not seen yet, for the bell.
func (s *Server) exploracionesListas(w http.ResponseWriter, r *http.Request, login string) {
	list, err := s.Store.ExploracionesListas(r.Context(), orgOf(r), login)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := []store.ExploracionLista{}
	for _, e := range list {
		if a, err := s.Store.GetApp(r.Context(), e.App); err == nil && accessOf(r).Role(a) != "" {
			out = append(out, e)
		}
	}
	writeJSON(w, out)
}
