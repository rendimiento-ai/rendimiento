// Package medida works out how much CPU and memory each step would ask for,
// from what it used in its last runs (encargo 189). This is its first stage:
// the estimate is only shown next to what the step asks for today, and
// nothing a step asks for changes with it.
//
// Estimar is a pure function: the same samples always give the same
// estimate. Medidor, apart, reads the samples from the metrics store.
package medida

import (
	"slices"
	"time"
)

// How a step ended.
const (
	Bien       = "bien"        // it passed
	Falla      = "falla"       // it failed by itself (a test that does not pass)
	SinMemoria = "sin-memoria" // killed for lack of memory
	SinTiempo  = "sin-tiempo"  // its time ran out
)

// Muestra is what one execution of a step used. CPU is in milli-cores and
// memory in bytes.
type Muestra struct {
	CPUTipica int64 // the median over the execution
	CPUAlta   int64 // its 95th percentile
	Memoria   int64 // the most it had
	// EsperaCPU is the share of its time (0 to 1) it had work ready and no
	// turn of the CPU: the kernel's pressure, or its limit holding it back.
	EsperaCPU float64
	// TopeCPU and TopeMemoria: it reached its limit (or the whole node), so
	// what it really needs is more than what was measured.
	TopeCPU, TopeMemoria bool
	Acabo                string
	Dura                 time.Duration
	// Tipo is the kind of node it ran on: how long it took is compared only
	// with others of the same (TipoDeNodo).
	Tipo string
	// What it asked for and its limit then (0: none).
	PidioCPU, PidioMemoria   int64
	LimiteCPU, LimiteMemoria int64
}

// Reglas bound an estimate from outside.
type Reglas struct {
	// FijoCPU and FijoMemoria are a measure a person set by hand: it always
	// wins (0: none). Nothing sets them in the first stage.
	FijoCPU, FijoMemoria int64
	// MaxCPU and MaxMemoria are the largest node it may run on (0: unknown).
	MaxCPU, MaxMemoria int64
}

// Why a step would ask for what Recurso says.
const (
	Aprendiendo = "aprendiendo" // too few good runs: what it asks for today
	PorUso      = "uso"         // what it uses, plus the margin
	Esperando   = "esperando"   // it uses less: coming down waits for more runs
	Bajando     = "bajando"     // on its way down, a step at a time
	PorTope     = "tope"        // it reached its limit
	PorMemoria  = "memoria"     // it ran out of memory
	PorTiempo   = "tiempo"      // it ran out of time with its CPU busy
	PorTurno    = "turno"       // slower on the same kind of node, short of CPU
	Fijado      = "fijado"      // a person set it
)

// Recurso is the estimate of the CPU or the memory.
type Recurso struct {
	Pide    int64  `json:"pide"`    // what the last execution asked for
	Uso     int64  `json:"uso"`     // what it used (0: no good run yet)
	Pediria int64  `json:"pediria"` // what it would ask for
	Porque  string `json:"porque"`
}

// Estimado is what a step would ask for.
type Estimado struct {
	// Buenas is how many good runs it looked at, Ventana at most.
	Buenas  int     `json:"buenas"`
	CPU     Recurso `json:"cpu"`
	Memoria Recurso `json:"memoria"`
}

// The rules' numbers.
const (
	// Ventana is how many good runs it looks at; MinBuenas, how many it
	// needs before it moves by use.
	Ventana   = 20
	MinBuenas = 6
	// Each run weighs half as much as the one mediaVida after it, and the
	// use is the weighted alto quantile: one odd run never reaches it (it
	// weighs under a quarter from MinBuenas on), the second high one in a
	// row does, and it takes about ten low ones to bring it down.
	alto = 0.75
	// Coming down: at most bajada of what it is at, after paraBajar good
	// runs, with no limit reached in the last paraBajar.
	bajada    = 0.15
	paraBajar = 10
	// Slower: lento times the median of at least minTipo runs on the same
	// kind of node; short of CPU: sinTurno of its time waiting for it.
	lento    = 1.3
	minTipo  = 3
	sinTurno = 0.2
	// Out of time with at least ocupada of what it asked for in use.
	ocupada = 0.8
)

// pesos are 2^(-i/5), the weight of a run by its age: half every five.
var pesos = func() [Ventana]float64 {
	var p [Ventana]float64
	const quintaRaizDeMedio = 0.8705505632961241
	w := 1.0
	for i := range p {
		p[i] = w
		w *= quintaRaizDeMedio
	}
	return p
}()

// recurso is how the same rules apply to the CPU and to the memory.
type recurso struct {
	usa, pidio func(Muestra) int64
	tope       func(Muestra) bool
	// urgente is what the newest sample asks for at once, and why (0: nothing).
	urgente          func([]Muestra) (int64, string)
	margen           float64
	minimo, redondeo int64
	fijo, maximo     int64
}

// Estimar works out what a step would ask for from its samples on one
// architecture, oldest first. It starts from what the step asked for and
// goes through them in order, as it would have as they came.
func Estimar(ms []Muestra, r Reglas) Estimado {
	cpu, mem := porCPU, porMemoria
	cpu.fijo, cpu.maximo = r.FijoCPU, r.MaxCPU
	mem.fijo, mem.maximo = r.FijoMemoria, r.MaxMemoria
	out := Estimado{CPU: cpu.estimar(ms), Memoria: mem.estimar(ms)}
	for _, m := range ms {
		if m.Acabo == Bien && out.Buenas < Ventana {
			out.Buenas++
		}
	}
	return out
}

var porCPU = recurso{
	usa:    func(m Muestra) int64 { return m.CPUAlta },
	pidio:  func(m Muestra) int64 { return m.PidioCPU },
	tope:   func(m Muestra) bool { return m.TopeCPU },
	margen: 0.2, minimo: 100, redondeo: 10,
	urgente: func(ms []Muestra) (int64, string) {
		m := ms[len(ms)-1]
		const sube = 1.25
		switch {
		case m.TopeCPU:
			return mas(max(m.CPUAlta, m.LimiteCPU), sube), PorTope
		case m.Acabo == SinTiempo && float64(m.CPUAlta) >= ocupada*float64(m.PidioCPU):
			// With its CPU idle, the time went somewhere else (a hung
			// test): more CPU would not have helped.
			return mas(max(m.CPUAlta, m.PidioCPU), sube), PorTiempo
		case lentoSinTurno(ms):
			return mas(max(m.CPUAlta, m.PidioCPU), sube), PorTurno
		}
		return 0, ""
	},
}

// Memory keeps more margin than the CPU: short of CPU a step is slower,
// short of memory it dies.
var porMemoria = recurso{
	usa:    func(m Muestra) int64 { return m.Memoria },
	pidio:  func(m Muestra) int64 { return m.PidioMemoria },
	tope:   func(m Muestra) bool { return m.TopeMemoria || m.Acabo == SinMemoria },
	margen: 0.4, minimo: 128 << 20, redondeo: 16 << 20,
	urgente: func(ms []Muestra) (int64, string) {
		m := ms[len(ms)-1]
		const sube = 1.5
		switch {
		case m.Acabo == SinMemoria:
			return mas(max(m.Memoria, m.LimiteMemoria, m.PidioMemoria), sube), PorMemoria
		case m.TopeMemoria:
			return mas(max(m.Memoria, m.LimiteMemoria), sube), PorTope
		}
		return 0, ""
	},
}

func mas(v int64, factor float64) int64 { return int64(float64(v) * factor) }

func (r recurso) estimar(ms []Muestra) Recurso {
	if len(ms) == 0 {
		return Recurso{Pediria: r.fijo, Porque: porqueVacio(r.fijo)}
	}
	actual, porque, desde := r.pidio(ms[0]), Aprendiendo, 0
	var buenas []int64
	for i, m := range ms {
		if i > 0 && r.pidio(m) != r.pidio(ms[i-1]) {
			// Someone changed what it asks for: start again from there.
			actual, porque, desde = r.pidio(m), Aprendiendo, 0
		}
		if m.Acabo == Bien {
			buenas = append(buenas, r.usa(m))
			desde++
		}
		if v, por := r.urgente(ms[:i+1]); v > 0 {
			if v = r.cabe(v); v > actual {
				actual, porque, desde = v, por, 0
			}
			continue
		}
		if m.Acabo != Bien || len(buenas) < MinBuenas {
			continue
		}
		objetivo := r.cabe(mas(usoAlto(buenas), 1+r.margen))
		switch {
		case objetivo > actual:
			actual, porque, desde = objetivo, PorUso, 0
		case objetivo == actual:
			porque = PorUso
		case desde >= paraBajar && !slices.ContainsFunc(ms[max(0, i+1-paraBajar):i+1], r.tope):
			actual, porque, desde = max(objetivo, r.cabe(mas(actual, 1-bajada))), Bajando, 0
			if actual == objetivo {
				porque = PorUso
			}
		case porque == Aprendiendo:
			porque = Esperando
		}
	}
	out := Recurso{Pide: r.pidio(ms[len(ms)-1]), Uso: usoAlto(buenas), Pediria: actual, Porque: porque}
	if r.fijo > 0 {
		out.Pediria, out.Porque = r.fijo, Fijado
	}
	return out
}

func porqueVacio(fijo int64) string {
	if fijo > 0 {
		return Fijado
	}
	return Aprendiendo
}

// cabe rounds v up and keeps it between the smallest a step asks for and
// the largest node it may run on.
func (r recurso) cabe(v int64) int64 {
	v = max((v+r.redondeo-1)/r.redondeo*r.redondeo, r.minimo)
	if r.maximo > 0 {
		v = min(v, r.maximo)
	}
	return v
}

// usoAlto is the weighted alto quantile of the last Ventana values, the
// newest (the last) weighing most; 0 without values.
func usoAlto(vs []int64) int64 {
	type par struct {
		v int64
		w float64
	}
	var ps []par
	total := 0.0
	for i := 0; i < Ventana && i < len(vs); i++ {
		ps = append(ps, par{vs[len(vs)-1-i], pesos[i]})
		total += pesos[i]
	}
	slices.SortFunc(ps, func(a, b par) int {
		switch {
		case a.v < b.v:
			return -1
		case a.v > b.v:
			return 1
		}
		return 0
	})
	suma := 0.0
	for _, p := range ps {
		if suma += p.w; suma >= alto*total {
			return p.v
		}
	}
	if len(ps) == 0 {
		return 0
	}
	return ps[len(ps)-1].v
}

// lentoSinTurno says whether the last two good runs, the newest sample
// among them, were both slower than the ones before on their kind of node
// and short of CPU. Slower alone is not for lack of CPU; one alone is an
// odd run.
func lentoSinTurno(ms []Muestra) bool {
	if ms[len(ms)-1].Acabo != Bien {
		return false
	}
	seguidas := 0
	for i := len(ms) - 1; i >= 0 && seguidas < 2; i-- {
		if ms[i].Acabo != Bien {
			continue
		}
		if ms[i].EsperaCPU < sinTurno || !tardoMas(ms[:i], ms[i]) {
			return false
		}
		seguidas++
	}
	return seguidas == 2
}

// tardoMas compares how long m took with the good runs before it on the
// same kind of node; with too few to compare, it did not.
func tardoMas(antes []Muestra, m Muestra) bool {
	var ds []time.Duration
	for i := len(antes) - 1; i >= 0 && len(ds) < Ventana; i-- {
		if antes[i].Acabo == Bien && antes[i].Tipo == m.Tipo {
			ds = append(ds, antes[i].Dura)
		}
	}
	if m.Tipo == "" || len(ds) < minTipo {
		return false
	}
	slices.Sort(ds)
	return float64(m.Dura) > lento*float64(ds[len(ds)/2])
}
