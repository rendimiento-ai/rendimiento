package ruta

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- before starting: is it done already, who has it (Ruta 267) ----
//
// Each agent decides which tools it calls, so reading the Ruta first can
// not be forced; what it must call to write can tell it. cargo_tomar takes
// the to-dos the agent is going to do (entradas) and encargo_tomar the
// ones its encargo names, and both answer, before the work starts, which
// of them look done already (a branch of theirs is merged) and which
// another cargo has. They warn and never refuse: a person may want two on
// the same thing. ruta_leer and ruta_inicio say the same of each to-do.

// RamaOut is a branch an entry is worked on: merged (when) and in which
// release, or neither yet.
type RamaOut struct {
	Rama      string     `json:"rama"`
	Integrada *time.Time `json:"integrada,omitempty"`
	Version   int64      `json:"version,omitempty"`
}

// TieneOut is an open cargo that said it is doing an entry.
type TieneOut struct {
	Llave         string    `json:"llave"`
	Cargo         int64     `json:"cargo"`
	Proposito     string    `json:"proposito"`
	Desde         time.Time `json:"desde"`
	UltimaLlamada time.Time `json:"ultima_llamada"`
}

// AvisoOut is what an agent is told of a to-do before it starts on it.
type AvisoOut struct {
	Entrada int64  `json:"entrada"`
	Titulo  string `json:"titulo,omitempty"`
	// Estado: libre, parece_hecho, lo_tiene, hecho, descartado or
	// no_existe.
	Estado  string     `json:"estado"`
	Aviso   string     `json:"aviso,omitempty"`
	Ramas   []RamaOut  `json:"ramas,omitempty"`
	LoTiene []TieneOut `json:"lo_tiene,omitempty"`
}

// The states of a to-do, before starting on it.
const (
	estadoLibre       = "libre"
	estadoPareceHecho = "parece_hecho"
	estadoLoTiene     = "lo_tiene"
	estadoHecho       = "hecho"
	estadoDescartado  = "descartado"
	estadoNoExiste    = "no_existe"
)

// maxEntradas is how many to-dos one cargo_tomar may name.
const maxEntradas = 20

// avisar says what is known of entry id before an agent of cargo mine
// starts on it (e nil: there is no such entry for it). Another cargo that
// has it comes first; a merged branch next.
func avisar(id int64, e *store.RutaEntry, st store.EstadoEntrada, mine int64, now time.Time) AvisoOut {
	out := AvisoOut{Entrada: id, Estado: estadoLibre}
	if e == nil {
		out.Estado = estadoNoExiste
		out.Aviso = fmt.Sprintf("No existe la entrada %d.", id)
		return out
	}
	out.Titulo = e.Title
	if e.Kind != store.KindPendiente {
		out.Aviso = fmt.Sprintf("La entrada %d no es un pendiente: nadie la toma.", id)
		return out
	}
	for _, r := range st.Ramas {
		out.Ramas = append(out.Ramas, RamaOut{Rama: r.Branch, Integrada: r.MergedAt, Version: r.Release})
	}
	for _, q := range st.Tienen {
		if q.CargoID != mine {
			out.LoTiene = append(out.LoTiene, TieneOut{Llave: q.Llave, Cargo: q.CargoID, Proposito: q.Purpose, Desde: q.Since, UltimaLlamada: q.LastCall})
		}
	}
	switch {
	case e.Done:
		out.Estado = estadoHecho
		out.Aviso = "Ya está marcado como hecho. Escoja otro, o reábralo con ruta_actualizar si no quedó."
		return out
	case e.Discarded != "":
		out.Estado = estadoDescartado
		out.Aviso = fmt.Sprintf("Se dejó de lado: %s. No lo haga sin preguntarle a la persona.", e.Discarded)
		return out
	}
	var dice []string
	if len(out.LoTiene) > 0 {
		out.Estado = estadoLoTiene
		q := out.LoTiene[0]
		dice = append(dice, fmt.Sprintf("Lo tiene %s (cargo %d, desde hace %s, su última llamada hace %s): «%s». No lo haga también: escoja otro, o pregúntele a la persona.",
			q.Llave, q.Cargo, hace(now, q.Desde), hace(now, q.UltimaLlamada), q.Proposito))
	}
	if in := st.Integradas(); len(in) > 0 {
		if out.Estado == estadoLibre {
			out.Estado = estadoPareceHecho
		}
		r := in[0]
		donde := fmt.Sprintf("la rama %s está en main desde el %s", r.Branch, r.MergedAt.Format("2006-01-02"))
		if r.Release > 0 {
			donde += fmt.Sprintf(", en la versión %d", r.Release)
		}
		if len(in) > 1 {
			donde += fmt.Sprintf(" (y %d ramas más que lo nombran)", len(in)-1)
		}
		dice = append(dice, fmt.Sprintf("Parece hecho: %s. Revíselo en main antes de empezar; si quedó, márquelo hecho con ruta_actualizar y escoja otro. Si falta algo, diga qué en su entrega.", donde))
	}
	out.Aviso = strings.Join(dice, " ")
	return out
}

// hace is how long ago at was, in words an agent reads at a glance.
func hace(now, at time.Time) string {
	d := now.Sub(at)
	switch {
	case d < time.Minute:
		return "un momento"
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h", int(d.Hours()))
	default:
		return fmt.Sprintf("%d días", int(d.Hours()/24))
	}
}

// antesDeEmpezar is what the agent of cargo mine is told of each of ids
// (its organization's entries), in their order, each once.
func (s *Server) antesDeEmpezar(ctx context.Context, k store.AgentKey, mine int64, ids []int64) ([]AvisoOut, error) {
	ids = unicos(ids)
	if len(ids) == 0 {
		return nil, nil
	}
	st, err := s.Store.EstadoEntradas(ctx, ids)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]AvisoOut, 0, len(ids))
	for _, id := range ids {
		var ep *store.RutaEntry
		if e, err := s.Store.Ruta(ctx, id); err == nil && e.OrgID == k.OrgID && e.ArchivedAt == nil {
			ep = &e
		}
		out = append(out, avisar(id, ep, st[id], mine, now))
	}
	return out, nil
}

// unicos are ids without repeats or non-positive ones, in order.
func unicos(ids []int64) []int64 {
	seen := map[int64]bool{}
	var out []int64
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// refEntrada is how an encargo names a Ruta entry: «pendiente 211»,
// «Ruta: 211», «entrada #211», «Ruta 150».
var refEntrada = regexp.MustCompile(`(?i)\b(?:pendientes?|ruta:?|entradas?)\s*#?([0-9]{1,7})\b`)

// refsDe are the Ruta entries a text names, in order, each once.
func refsDe(text string) []int64 {
	var ids []int64
	for _, m := range refEntrada.FindAllStringSubmatch(text, -1) {
		if n, err := strconv.ParseInt(m[1], 10, 64); err == nil {
			ids = append(ids, n)
		}
	}
	return unicos(ids)
}

// conAviso are the avisos worth telling: the to-dos that are not free.
func conAviso(as []AvisoOut) []AvisoOut {
	var out []AvisoOut
	for _, a := range as {
		if a.Estado != estadoLibre && a.Estado != estadoNoExiste {
			out = append(out, a)
		}
	}
	return out
}

// estadoDePendientes fills in, on the to-dos of a list, whether they look
// done or another cargo has them (ruta_inicio).
func (s *Server) estadoDePendientes(ctx context.Context, k store.AgentKey, list []Summary, es map[int64]store.RutaEntry) error {
	ids := make([]int64, 0, len(list))
	for _, x := range list {
		ids = append(ids, x.ID)
	}
	st, err := s.Store.EstadoEntradas(ctx, ids)
	if err != nil {
		return err
	}
	mine := int64(0)
	if c, err := s.Store.OpenCargo(ctx, k.ID); err == nil {
		mine = c.ID
	}
	now := time.Now()
	for i, x := range list {
		e := es[x.ID]
		a := avisar(x.ID, &e, st[x.ID], mine, now)
		if a.Estado == estadoPareceHecho || a.Estado == estadoLoTiene {
			list[i].Estado, list[i].Aviso = a.Estado, a.Aviso
		}
	}
	// What looks done or is taken goes last: the free ones are what to take.
	sort.SliceStable(list, func(i, j int) bool { return list[i].Estado == "" && list[j].Estado != "" })
	return nil
}
