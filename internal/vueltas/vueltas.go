// Package vueltas measures what an app's branches go through before they
// are merged: how many conflict with the default branch and in which files,
// how many runs each one took and how many of those were for bringing the
// default branch in, how long a ready branch waited, and the machine's
// minutes on branches and on the default branch (encargo 183).
//
// A number is nil when it is not known, which is not zero: part of this was
// not kept before Datos.Desde, and cannot be rebuilt. A period that starts
// before it may hold some of it, kept for other ends; it is then «at least»
// that (Parcial).
//
// Medir is pure: the store reads Datos, the page and app_estado show Medida.
package vueltas

import (
	"math"
	"slices"
	"sort"
	"time"
)

// The periods measured.
const (
	Semanas   = 12
	DiasTotal = 30
)

// Seguida is how soon after another a merge counts as close behind it: about
// what a branch's run takes, so the second could not be tested on top of the
// first without waiting.
const Seguida = 35 * time.Minute

// The longest lists.
const (
	maxArchivos = 10
	maxRamas    = 15
)

// Datos is what is kept of an app.
type Datos struct {
	Desde       time.Time   // since when conflicts, merges and bases are written down
	Creada      time.Time   // when the app was added
	Integradas  []Integrada // every merge known, oldest first
	Ejecuciones []Ejecucion // the merged branches' runs that started, oldest first
	Choques     []Choque    // oldest first
	Resueltos   []Resuelto
	HayMetodos  bool      // whether how a conflict was resolved was ever kept
	Minutos     []Minutos // the days with any
}

// Integrada is a branch that went into the default one.
type Integrada struct {
	Rama, SHA string
	Cuando    time.Time
}

// Ejecucion is a run of a branch. Base is the last commit of the default
// branch it holds ("" when not known).
type Ejecucion struct {
	Rama, SHA string
	Paso      bool // it passed
	Creada    time.Time
	Fin       *time.Time
	Base      string
}

// Choque is a branch's commit that conflicted with the default branch.
type Choque struct {
	Rama     string
	Archivos []string
	Cuando   time.Time
}

// Resuelto is a conflict resolved, and how.
type Resuelto struct {
	Metodo string
	Cuando time.Time
}

// Minutos are a day's machine minutes.
type Minutos struct {
	Dia              string // YYYY-MM-DD
	Ramas, Principal float64
}

// Medida is what is shown. Days and weeks go oldest first.
type Medida struct {
	// Desde is since when conflicts, merges and what each branch holds of the
	// default one are kept: a period before it is not zero, it is not known.
	Desde    time.Time `json:"desde"`
	Total    Periodo   `json:"total" jsonschema:"los últimos 30 días; un número en null no se sabe, no es cero"`
	Semanas  []Periodo `json:"semanas" jsonschema:"doce semanas de siete días, la más vieja primero; un número en null no se sabe, no es cero"`
	Archivos []Archivo `json:"archivos" jsonschema:"los archivos que más chocaron en 30 días"`
	Ramas    []Rama    `json:"ramas" jsonschema:"las ramas integradas en 30 días que más vueltas dieron"`
	Dias     []Dia     `json:"dias" jsonschema:"minutos de máquina por día"`
	Metodos  *Metodos  `json:"metodos" jsonschema:"cómo se resolvieron los choques en 30 días; null si todavía no se guarda"`
}

// Periodo is a week, or the last 30 days.
type Periodo struct {
	Inicio time.Time `json:"inicio"`
	Fin    time.Time `json:"fin"`
	// Parcial: it starts before Desde, so its numbers are «at least».
	Parcial bool `json:"parcial" jsonschema:"empieza antes de que esto se guardara: sus números son «al menos»"`
	// Choques are the branches that conflicted with the default one.
	Choques    *int `json:"choques" jsonschema:"ramas que chocaron con la principal"`
	Integradas *int `json:"integradas" jsonschema:"ramas que entraron a la principal"`
	// Vueltas is the average of runs each merged branch took.
	Vueltas *float64 `json:"vueltas" jsonschema:"ejecuciones por rama antes de integrarse, en promedio"`
	// PorTraer are the runs of the merged branches that came after bringing
	// the default branch in, and ConTraer the branches that did it.
	PorTraer *int `json:"por_traer" jsonschema:"de esas ejecuciones, cuántas fueron por traer la principal a la rama"`
	ConTraer *int `json:"con_traer" jsonschema:"ramas integradas que trajeron la principal al menos una vez"`
	// SinBase are the runs of which it is not known.
	SinBase int `json:"sin_base" jsonschema:"ejecuciones de las que no se sabe si fueron por traer la principal"`
	// EsperaMin is the median of the minutes from ready to merged.
	EsperaMin *float64 `json:"espera_min" jsonschema:"minutos desde que la rama quedó lista hasta que entró, la mediana"`
	// Seguidas are the merges less than 35 minutes after the one before.
	Seguidas *int `json:"seguidas" jsonschema:"integraciones a menos de 35 minutos de la anterior"`
}

// Archivo is a file and how many branches conflicted in it.
type Archivo struct {
	Archivo string `json:"archivo"`
	Ramas   int    `json:"ramas"`
}

// Rama is a merged branch.
type Rama struct {
	Rama      string    `json:"rama"`
	Integrada time.Time `json:"integrada"`
	Vueltas   int       `json:"vueltas"`
	PorTraer  *int      `json:"por_traer"`
	EsperaMin *float64  `json:"espera_min"`
	sinBase   int
}

// Dia are a day's machine minutes; nil before the app was added.
type Dia struct {
	Dia       string   `json:"dia"`
	Ramas     *float64 `json:"ramas"`
	Principal *float64 `json:"principal"`
}

// Metodos are the conflicts resolved, by what resolved them.
type Metodos struct {
	Lineas   int `json:"lineas"`
	Sintaxis int `json:"sintaxis"`
	Agente   int `json:"agente"`
	Persona  int `json:"persona"`
}

// Inicio is from when Medir needs Datos, at now.
func Inicio(now time.Time) time.Time { return now.AddDate(0, 0, -7*Semanas) }

// Medir measures an app at now, with the days of tz.
func Medir(d Datos, now time.Time, tz *time.Location) Medida {
	m := Medida{Desde: d.Desde, Semanas: []Periodo{}, Archivos: []Archivo{}, Ramas: []Rama{}, Dias: []Dia{}}
	ramas := medirRamas(d)
	for i := Semanas - 1; i >= 0; i-- {
		to := now.AddDate(0, 0, -7*i)
		m.Semanas = append(m.Semanas, periodo(d, ramas, to.AddDate(0, 0, -7), to))
	}
	from := now.AddDate(0, 0, -DiasTotal)
	m.Total = periodo(d, ramas, from, now)
	m.Archivos = archivos(d.Choques, from, now)
	for _, r := range ramas {
		if dentro(r.Integrada, from, now) && r.Vueltas > 0 {
			m.Ramas = append(m.Ramas, r)
		}
	}
	slices.Reverse(m.Ramas) // the newest first among equals
	sort.SliceStable(m.Ramas, func(i, j int) bool { return m.Ramas[i].Vueltas > m.Ramas[j].Vueltas })
	m.Ramas = m.Ramas[:min(len(m.Ramas), maxRamas)]
	m.Dias = dias(d, now.In(tz))
	if d.HayMetodos {
		m.Metodos = &Metodos{}
		cuenta := map[string]*int{"lineas": &m.Metodos.Lineas, "sintaxis": &m.Metodos.Sintaxis, "agente": &m.Metodos.Agente, "persona": &m.Metodos.Persona}
		for _, r := range d.Resueltos {
			if n := cuenta[r.Metodo]; n != nil && dentro(r.Cuando, from, now) {
				*n++
			}
		}
	}
	return m
}

// Corta is the measure for an agent's answer: every week, the last seven
// days, and the first of each list.
func (m Medida) Corta() Medida {
	m.Dias = m.Dias[max(0, len(m.Dias)-7):]
	m.Archivos = m.Archivos[:min(len(m.Archivos), 5)]
	m.Ramas = m.Ramas[:min(len(m.Ramas), 5)]
	return m
}

// dentro says whether at is after from and not after to.
func dentro(at, from, to time.Time) bool { return at.After(from) && !at.After(to) }

// medirRamas measures each merge: the runs of its branch since the branch's
// merge before it (a name may be used again), up to when it went in.
func medirRamas(d Datos) []Rama {
	de := map[string][]Ejecucion{}
	for _, e := range d.Ejecuciones {
		de[e.Rama] = append(de[e.Rama], e)
	}
	antes := map[string]time.Time{}
	out := make([]Rama, 0, len(d.Integradas))
	for _, in := range d.Integradas {
		var es []Ejecucion
		for _, e := range de[in.Rama] {
			if dentro(e.Creada, antes[in.Rama], in.Cuando) {
				es = append(es, e)
			}
		}
		antes[in.Rama] = in.Cuando
		r := Rama{Rama: in.Rama, Integrada: in.Cuando, Vueltas: len(es)}
		trajo := make([]bool, len(es))
		n, sabidas := 0, 0
		for i := 1; i < len(es); i++ {
			switch {
			case es[i].SHA == es[i-1].SHA:
				sabidas++ // the same commit again: nothing was brought
			case es[i].Base == "" || es[i-1].Base == "":
				r.sinBase++
			default:
				sabidas++
				if es[i].Base != es[i-1].Base {
					trajo[i] = true
					n++
				}
			}
		}
		if len(es) > 0 && (sabidas > 0 || r.sinBase == 0) {
			r.PorTraer = &n
		}
		r.EsperaMin = espera(es, trajo, in)
		out = append(out, r)
	}
	return out
}

// espera is how long a branch was ready before it went in: since the run of
// the commit merged passed or, when that run was only for bringing the
// default branch in, since the one before it did. nil when it went in
// without a run that passed.
func espera(es []Ejecucion, trajo []bool, in Integrada) *float64 {
	i := len(es) - 1
	for ; i >= 0; i-- {
		if es[i].SHA == in.SHA && es[i].Paso {
			break
		}
	}
	if i < 0 || es[i].Fin == nil || es[i].Fin.After(in.Cuando) {
		return nil
	}
	lista := *es[i].Fin
	for i > 0 && (trajo[i] || es[i].SHA == es[i-1].SHA) {
		i--
		if es[i].Paso && es[i].Fin != nil && es[i].Fin.Before(lista) {
			lista = *es[i].Fin
		}
	}
	m := redondo(in.Cuando.Sub(lista).Minutes())
	return &m
}

// periodo measures what happened after from and up to to.
func periodo(d Datos, ramas []Rama, from, to time.Time) Periodo {
	p := Periodo{Inicio: from, Fin: to, Parcial: from.Before(d.Desde)}
	// Nothing found in a period not kept whole is not a zero.
	cuenta := func(n int) *int {
		if n == 0 && p.Parcial {
			return nil
		}
		return &n
	}
	chocaron := map[string]bool{}
	for _, c := range d.Choques {
		if dentro(c.Cuando, from, to) {
			chocaron[c.Rama] = true
		}
	}
	p.Choques = cuenta(len(chocaron))

	var n, conEjecucion, vueltas, porTraer, conTraer, seguidas int
	var esperas []float64
	sabido := true
	for i, r := range ramas {
		if !dentro(r.Integrada, from, to) {
			continue
		}
		n++
		if i > 0 && r.Integrada.Sub(ramas[i-1].Integrada) < Seguida {
			seguidas++
		}
		if r.Vueltas > 0 {
			conEjecucion++
			vueltas += r.Vueltas
		}
		p.SinBase += r.sinBase
		if r.PorTraer != nil && *r.PorTraer > 0 {
			conTraer++
			porTraer += *r.PorTraer
		}
		if r.EsperaMin != nil {
			esperas = append(esperas, *r.EsperaMin)
		}
	}
	p.Integradas = cuenta(n)
	if n == 0 {
		return p
	}
	p.Seguidas = cuenta(seguidas)
	if conEjecucion > 0 {
		v := redondo(float64(vueltas) / float64(conEjecucion))
		p.Vueltas = &v
		// With runs nobody knows of, none found is not a zero either.
		sabido = p.SinBase == 0 || porTraer > 0
	} else {
		sabido = false
	}
	if sabido {
		p.PorTraer, p.ConTraer = &porTraer, &conTraer
	}
	if len(esperas) > 0 {
		e := mediana(esperas)
		p.EsperaMin = &e
	}
	return p
}

// archivos are the files where most branches conflicted.
func archivos(cs []Choque, from, to time.Time) []Archivo {
	visto := map[[2]string]bool{}
	n := map[string]int{}
	for _, c := range cs {
		if !dentro(c.Cuando, from, to) {
			continue
		}
		for _, f := range c.Archivos {
			if k := [2]string{c.Rama, f}; !visto[k] {
				visto[k] = true
				n[f]++
			}
		}
	}
	out := make([]Archivo, 0, len(n))
	for f, c := range n {
		out = append(out, Archivo{Archivo: f, Ramas: c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Ramas != out[j].Ramas {
			return out[i].Ramas > out[j].Ramas
		}
		return out[i].Archivo < out[j].Archivo
	})
	return out[:min(len(out), maxArchivos)]
}

// dias are the last 30 days, today included. Runs were always kept, so a day
// without any is a zero, unless the app was not here yet.
func dias(d Datos, now time.Time) []Dia {
	de := map[string]Minutos{}
	for _, m := range d.Minutos {
		de[m.Dia] = m
	}
	nacio := d.Creada.In(now.Location()).Format(time.DateOnly)
	out := make([]Dia, 0, DiasTotal)
	for i := DiasTotal - 1; i >= 0; i-- {
		dia := Dia{Dia: time.Date(now.Year(), now.Month(), now.Day()-i, 12, 0, 0, 0, now.Location()).Format(time.DateOnly)}
		if dia.Dia >= nacio {
			r, p := redondo(de[dia.Dia].Ramas), redondo(de[dia.Dia].Principal)
			dia.Ramas, dia.Principal = &r, &p
		}
		out = append(out, dia)
	}
	return out
}

func mediana(v []float64) float64 {
	v = slices.Clone(v)
	slices.Sort(v)
	if n := len(v); n%2 == 0 {
		return redondo((v[n/2-1] + v[n/2]) / 2)
	}
	return v[len(v)/2]
}

// redondo is f to one decimal.
func redondo(f float64) float64 { return math.Round(f*10) / 10 }
