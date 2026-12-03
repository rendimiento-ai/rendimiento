// Package sugerir proposes how much the platform runs at once, and where,
// from what happened in the last days (decision Ruta 273, encargo 128):
// which nodes to take out of CI (their steps fail for the node, not for the
// code), how many runs at once (the free cores, and whether failures grow
// with more at once), and how much CPU a step reserves and when a node
// counts as busy (steps that waited for room, that ran out of time, that
// were evicted). It only proposes, with its numbers: a person applies.
package sugerir

import (
	"regexp"
	"slices"
	"sort"
	"time"
)

// Ventana is how far back it looks.
const Ventana = 14 * 24 * time.Hour

// Paso is one step that ran: its run, the node it ran on, how it ended and
// its message, and when.
type Paso struct {
	Run      int64
	Nodo     string
	Status   string
	Message  string
	Started  time.Time
	Finished time.Time
}

// Corrida is one run that started.
type Corrida struct {
	ID       int64
	Status   string
	Started  time.Time
	Finished time.Time // zero: still going
}

// Actual is the capacity in force: what is saved, or the default when
// nothing is.
type Actual struct {
	ParallelRuns  int
	RunsPerApp    int
	StepCPUMillis int64 // 0: what each app asks
	BusyPercent   int
	NodesOff      []string
	MaxWorkers    int
}

// Entrada is what a suggestion is made from.
type Entrada struct {
	Pasos    []Paso
	Corridas []Corrida
	// Libres is, for each node that takes runs now, the milli-CPU it could
	// give CI under the busy limit (what the other pods leave).
	Libres map[string]int64
	Actual Actual
}

// Kinds of suggestion.
const (
	NodoFuera   = "nodo-fuera" // take the node out of CI
	ALaVez      = "a-la-vez"   // runs at once
	PorApp      = "por-app"    // runs of one app at once
	CPUPaso     = "cpu-paso"   // most CPU a step reserves
	Ocupado     = "ocupado"    // a node is busy from (%)
	PorInfra    = "infra"      // why: the node's own failures
	PorFallas   = "fallas"     // why: it fails more than the rest
	PorNucleos  = "nucleos"    // why: the free cores
	PorChoques  = "choques"    // why: failures grow with more at once
	PorEspera   = "espera"     // why: steps waited for room
	PorTiempo   = "tiempo"     // why: steps ran out of time
	PorDesalojo = "desalojo"   // why: steps evicted, or out of memory
)

// Sugerencia is one change proposed, with the numbers behind it.
type Sugerencia struct {
	Que     string `json:"que"`
	Porque  string `json:"porque"`
	Nodo    string `json:"nodo,omitempty"`
	Ahora   int64  `json:"ahora"`
	Sugiere int64  `json:"sugiere"`
	// The numbers the person reads: of a node, its steps, failures and
	// those for the node, against the others' rate; of runs at once, the
	// cores and what a run uses, or the failures by how many went at once.
	Pasos      int     `json:"pasos,omitempty"`
	Fallas     int     `json:"fallas,omitempty"`
	Infra      int     `json:"infra,omitempty"`
	Tasa       float64 `json:"tasa,omitempty"`
	TasaOtros  float64 `json:"tasaOtros,omitempty"`
	Nucleos    float64 `json:"nucleos,omitempty"`
	PorCorrida float64 `json:"porCorrida,omitempty"`
	HastaN     int     `json:"hastaN,omitempty"`
	TasaHasta  float64 `json:"tasaHasta,omitempty"`
	TasaMas    float64 `json:"tasaMas,omitempty"`
	Veces      int     `json:"veces,omitempty"`
}

// NodoCifras is one node's numbers in the window.
type NodoCifras struct {
	Nodo   string  `json:"nodo"`
	Pasos  int     `json:"pasos"`
	Fallas int     `json:"fallas"`
	Infra  int     `json:"infra"`
	Tasa   float64 `json:"tasa"`
	Fuera  bool    `json:"fuera"`
}

// Resultado is what «Sugerir» shows.
type Resultado struct {
	Desde       time.Time    `json:"desde"`
	Pasos       int          `json:"pasos"`
	Corridas    int          `json:"corridas"`
	Nodos       []NodoCifras `json:"nodos"`
	Sugerencias []Sugerencia `json:"sugerencias"`
}

// The thresholds. A node is taken out for its own failures with at least
// minInfra of them and a rate of them minTasaInfra and factorInfra times
// the others'; for failing more with at least minTasaFallas and
// factorFallas times the others'. Each needs minPasos steps to count.
const (
	minPasos      = 20
	minInfra      = 5
	minTasaInfra  = 0.05
	factorInfra   = 3
	minTasaFallas = 0.08
	factorFallas  = 2
	// Runs at once: a level counts with minCorridas runs on each side, and
	// failures grow when they are factorChoques times those at fewer.
	minCorridas   = 10
	factorChoques = 2
	// Steps that waited for room, ran out of time or were evicted: from
	// minVeces in the window.
	minVeces = 3
)

// The messages of a step that failed for the node or the cluster, not for
// the code: a clone that could not run, a pod that never started, the
// node's kubelet that did not answer, the node out of disk or memory.
var (
	reInfra    = regexp.MustCompile(`(?i)clone exited|code 128|did not start within|evicted|ephemeral-storage|oomkilled|out of memory|pods? "[^"]*" not found|502 bad gateway|connection refused|i/o timeout|no route to host|failed to sync secret|createcontainerconfigerror|imagepullbackoff|errimagepull|node.*not ready|log stream interrupted`)
	reEspera   = regexp.MustCompile(`(?i)did not start within`)
	reTiempo   = regexp.MustCompile(`(?i)step timed out|timed out after`)
	reDesalojo = regexp.MustCompile(`(?i)evicted|oomkilled|out of memory|ephemeral-storage`)
)

// Infra reports whether a failed step's message is the node's or the
// cluster's fault rather than the code's.
func Infra(message string) bool { return reInfra.MatchString(message) }

const failed = "failed"

// Sugerir works out the suggestions.
func Sugerir(in Entrada, now time.Time) Resultado {
	out := Resultado{Desde: now.Add(-Ventana), Pasos: len(in.Pasos), Corridas: len(in.Corridas), Nodos: []NodoCifras{}, Sugerencias: []Sugerencia{}}
	nodos := cifrasPorNodo(in.Pasos, in.Actual.NodesOff)
	out.Nodos = nodos
	fuera := map[string]bool{}
	for _, s := range sugerirNodos(nodos) {
		fuera[s.Nodo] = true
		out.Sugerencias = append(out.Sugerencias, s)
	}
	if s, ok := sugerirALaVez(in, fuera); ok {
		out.Sugerencias = append(out.Sugerencias, s)
		if in.Actual.RunsPerApp > int(s.Sugiere) {
			out.Sugerencias = append(out.Sugerencias, Sugerencia{Que: PorApp, Porque: ALaVez, Ahora: int64(in.Actual.RunsPerApp), Sugiere: s.Sugiere})
		}
	}
	out.Sugerencias = append(out.Sugerencias, sugerirPasos(in)...)
	return out
}

// cifrasPorNodo counts each node's steps, failures and failures of its
// own, most steps first.
func cifrasPorNodo(pasos []Paso, off []string) []NodoCifras {
	by := map[string]*NodoCifras{}
	for _, p := range pasos {
		if p.Nodo == "" {
			continue
		}
		c := by[p.Nodo]
		if c == nil {
			c = &NodoCifras{Nodo: p.Nodo, Fuera: slices.Contains(off, p.Nodo)}
			by[p.Nodo] = c
		}
		c.Pasos++
		if p.Status == failed {
			c.Fallas++
			if Infra(p.Message) {
				c.Infra++
			}
		}
	}
	out := make([]NodoCifras, 0, len(by))
	for _, c := range by {
		c.Tasa = float64(c.Fallas) / float64(c.Pasos)
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Pasos != out[j].Pasos {
			return out[i].Pasos > out[j].Pasos
		}
		return out[i].Nodo < out[j].Nodo
	})
	return out
}

// sugerirNodos proposes taking out of CI the nodes still in it whose steps
// fail for the node much more than the others', or fail much more.
func sugerirNodos(nodos []NodoCifras) []Sugerencia {
	var out []Sugerencia
	for _, n := range nodos {
		if n.Fuera || n.Pasos < minPasos {
			continue
		}
		var infraOtros, fallasOtros []float64
		for _, o := range nodos {
			if o.Nodo != n.Nodo && o.Pasos >= minPasos {
				infraOtros = append(infraOtros, float64(o.Infra)/float64(o.Pasos))
				fallasOtros = append(fallasOtros, o.Tasa)
			}
		}
		if len(infraOtros) == 0 {
			continue // nothing to compare it with
		}
		tasaInfra := float64(n.Infra) / float64(n.Pasos)
		base := mediana(infraOtros)
		if n.Infra >= minInfra && tasaInfra >= minTasaInfra && tasaInfra >= factorInfra*base {
			out = append(out, Sugerencia{Que: NodoFuera, Porque: PorInfra, Nodo: n.Nodo, Ahora: 1, Sugiere: 0,
				Pasos: n.Pasos, Fallas: n.Fallas, Infra: n.Infra, Tasa: tasaInfra, TasaOtros: base})
			continue
		}
		base = mediana(fallasOtros)
		if n.Tasa >= minTasaFallas && n.Tasa >= factorFallas*base {
			out = append(out, Sugerencia{Que: NodoFuera, Porque: PorFallas, Nodo: n.Nodo, Ahora: 1, Sugiere: 0,
				Pasos: n.Pasos, Fallas: n.Fallas, Infra: n.Infra, Tasa: n.Tasa, TasaOtros: base})
		}
	}
	return out
}

// sugerirALaVez proposes how many runs go at once: no more than the free
// cores of the nodes that stay hold (at what a run uses at once), and no
// more than the level past which runs fail more for the cluster.
func sugerirALaVez(in Entrada, fuera map[string]bool) (Sugerencia, bool) {
	ahora := int64(in.Actual.ParallelRuns)
	best := Sugerencia{Que: ALaVez, Ahora: ahora}
	tope := int64(in.Actual.MaxWorkers)
	if tope <= 0 {
		tope = 8
	}
	limite := tope
	// The cores.
	var libres int64
	for n, m := range in.Libres {
		if !fuera[n] && !slices.Contains(in.Actual.NodesOff, n) {
			libres += m
		}
	}
	porCorrida := pasosALaVez(in.Pasos)
	cpu := in.Actual.StepCPUMillis
	if cpu <= 0 {
		cpu = 1000
	}
	if libres > 0 && porCorrida > 0 {
		n := int64(float64(libres) / (porCorrida * float64(cpu)))
		n = min(max(n, 1), tope)
		if n < limite {
			limite = n
			best.Porque, best.Nucleos, best.PorCorrida = PorNucleos, float64(libres)/1000, porCorrida
		}
	}
	// The failures by how many went at once.
	if k, hasta, mas, ok := choques(in.Corridas, in.Pasos); ok && int64(k) < limite {
		limite = int64(k)
		best.Porque, best.HastaN, best.TasaHasta, best.TasaMas = PorChoques, k, hasta, mas
		best.Nucleos, best.PorCorrida = 0, 0
	}
	if best.Porque == "" || limite == ahora {
		return Sugerencia{}, false
	}
	best.Sugiere = limite
	return best, true
}

// pasosALaVez is how many steps a run has going at once, at its busiest:
// the median over the runs, at least 1.
func pasosALaVez(pasos []Paso) float64 {
	by := map[int64][]Paso{}
	for _, p := range pasos {
		if !p.Started.IsZero() && !p.Finished.IsZero() {
			by[p.Run] = append(by[p.Run], p)
		}
	}
	var picos []float64
	for _, ps := range by {
		picos = append(picos, float64(pico(ps)))
	}
	if len(picos) == 0 {
		return 0
	}
	return max(mediana(picos), 1)
}

// pico is the most steps going at the same moment.
func pico(ps []Paso) int {
	type ev struct {
		at time.Time
		d  int
	}
	evs := make([]ev, 0, 2*len(ps))
	for _, p := range ps {
		evs = append(evs, ev{p.Started, 1}, ev{p.Finished, -1})
	}
	sort.Slice(evs, func(i, j int) bool {
		if !evs[i].at.Equal(evs[j].at) {
			return evs[i].at.Before(evs[j].at)
		}
		return evs[i].d < evs[j].d // an end before a start at the same moment
	})
	n, best := 0, 0
	for _, e := range evs {
		n += e.d
		best = max(best, n)
	}
	return best
}

// choques finds the fewest runs at once past which runs fail for the
// cluster factorChoques times as often as at that many or fewer: k, the
// rate up to k and the rate past it. ok is false when failures do not grow,
// or there are too few runs to tell.
func choques(corridas []Corrida, pasos []Paso) (k int, hasta, mas float64, ok bool) {
	infra := map[int64]bool{}
	for _, p := range pasos {
		if p.Status == failed && Infra(p.Message) {
			infra[p.Run] = true
		}
	}
	// How many runs were going when each started (itself included).
	type c struct {
		n    int
		mala bool
	}
	var cs []c
	for _, r := range corridas {
		n := 0
		for _, o := range corridas {
			if !o.Started.After(r.Started) && (o.Finished.IsZero() || o.Finished.After(r.Started)) {
				n++
			}
		}
		cs = append(cs, c{n, infra[r.ID]})
	}
	maxN := 0
	for _, x := range cs {
		maxN = max(maxN, x.n)
	}
	for k = 1; k < maxN; k++ {
		var a, am, b, bm int
		for _, x := range cs {
			if x.n <= k {
				a++
				if x.mala {
					am++
				}
			} else {
				b++
				if x.mala {
					bm++
				}
			}
		}
		if a < minCorridas || b < minCorridas {
			continue
		}
		hasta, mas = float64(am)/float64(a), float64(bm)/float64(b)
		if bm >= minVeces && mas >= factorChoques*hasta && mas-hasta >= 0.05 {
			return k, hasta, mas, true
		}
	}
	return 0, 0, 0, false
}

// sugerirPasos proposes the CPU a step reserves and when a node is busy:
// less CPU when steps waited for room, more when they ran out of time, and
// a lower busy limit when steps were evicted or ran out of memory.
func sugerirPasos(in Entrada) []Sugerencia {
	var espera, tiempo, desalojo int
	for _, p := range in.Pasos {
		if p.Status != failed {
			continue
		}
		switch {
		case reEspera.MatchString(p.Message):
			espera++
		case reTiempo.MatchString(p.Message):
			tiempo++
		}
		if reDesalojo.MatchString(p.Message) {
			desalojo++
		}
	}
	var out []Sugerencia
	cpu := in.Actual.StepCPUMillis
	switch {
	case espera >= minVeces && espera > tiempo:
		base := cpu
		if base <= 0 {
			base = 1333 // from what each app asks: 1 core, under it
		}
		nuevo := max(redondear(base*3/4), 500)
		if cpu <= 0 || nuevo < cpu {
			out = append(out, Sugerencia{Que: CPUPaso, Porque: PorEspera, Ahora: cpu, Sugiere: nuevo, Veces: espera})
		}
	case tiempo >= minVeces && tiempo > espera && cpu > 0:
		out = append(out, Sugerencia{Que: CPUPaso, Porque: PorTiempo, Ahora: cpu, Sugiere: redondear(cpu * 5 / 4), Veces: tiempo})
	}
	if desalojo >= 2 {
		busy := int64(in.Actual.BusyPercent)
		if nuevo := max(busy-10, 60); nuevo < busy {
			out = append(out, Sugerencia{Que: Ocupado, Porque: PorDesalojo, Ahora: busy, Sugiere: nuevo, Veces: desalojo})
		}
	}
	return out
}

// redondear rounds milli-CPU to a quarter core.
func redondear(m int64) int64 { return (m + 125) / 250 * 250 }

// mediana is the middle value (0 of none).
func mediana(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := slices.Clone(xs)
	sort.Float64s(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}
