// Package infra is the infrastructure agent (Ruta 203): every hour it reads
// what this installation has connected (its nodes, their memory and disks,
// the BuildKit daemons of its pool, the CI's steps on each node) and says
// what it would do and why. Its rules know labels and settings any cluster
// has, never a node's name. What it does has effect: a person says yes to
// each action, or, in «fix what is safe», it does by itself the safe ones.
package infra

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// What a finding is about.
const (
	TipoDemonio = "demonio" // a BuildKit daemon of the pool does not start
	TipoNodo    = "nodo"    // a node is not ready
	TipoDisco   = "disco"   // a node's disk is almost full, or getting there
	TipoMemoria = "memoria" // a node's memory is almost all taken
	TipoPresion = "presion" // the kubelet says a node is under pressure
)

// The actions.
const (
	// AccionReiniciarDemonio deletes a daemon's pod so its StatefulSet or
	// Deployment makes it again: safe, its cache is on a volume.
	AccionReiniciarDemonio = "reiniciar-demonio"
	// AccionSinCI labels a node rendimiento.ai/construye=no: the CI's steps
	// and builds go elsewhere. Never by itself: it changes where work goes.
	AccionSinCI = "sin-ci"
)

// The thresholds.
const (
	// DiscoLibreMin: under 15 % free the kubelet starts deleting images
	// (its default image GC starts at 85 % used), and the builds there lose
	// their warm cache.
	DiscoLibreMin = 0.15
	// DiscoAvisoPct is the percent free under which it warns before that, when
	// the CI caches' maintenance does not say its own.
	DiscoAvisoPct = store.CachesDisparoDefault
	// DiscoHolgura: a warning goes only this many points over the percent it
	// came at, so a disk right at the edge does not warn again and again.
	DiscoHolgura = 2
	// MemoriaMax: over 90 % used, a new step's pod is the first to go.
	MemoriaMax = 0.90
	// Lento: a node's steps take this many times the others' (by median)
	// before the agent says the CI is slower there.
	Lento = 3.0
	// PasosMin: fewer steps than this on a node in a week say nothing.
	PasosMin = 5
	// DemonioEspera: a daemon not ready this long (its node ready) is stuck,
	// not starting.
	DemonioEspera = 10 * time.Minute
)

// Nodo is what the agent reads of a node.
type Nodo struct {
	Nombre string
	Listo  bool
	// ARatos: on only sometimes (rendimiento.ai/a-ratos=true); off is normal.
	ARatos bool
	// SinCI: labeled rendimiento.ai/construye=no already.
	SinCI    bool
	Presion  []string
	MemTotal int64
	MemUsada *int64 // nil without metrics-server
	// DiscoTotal and DiscoLibre are its root filesystem's (nil without a
	// metrics store with node-exporter).
	DiscoTotal, DiscoLibre *int64
	// Pasos and MinPorPaso are the CI's steps on it this week.
	Pasos      int
	MinPorPaso float64
}

// Demonio is a pod of the BuildKit pool.
type Demonio struct {
	Namespace, Pod, Nodo string
	Listo                bool
	Reinicios            int32
	// Razon is why its container waits (CrashLoopBackOff, ImagePullBackOff…).
	Razon string
	// Desde is when it stopped being ready (or was made).
	Desde time.Time
}

// Senales is everything one look read.
type Senales struct {
	Ahora    time.Time
	Nodos    []Nodo
	Demonios []Demonio
	// AvisoDiscoPct is the percent of free disk under which it warns (0:
	// only under DiscoLibreMin), and ConAvisoDisco the nodes whose disk
	// already has a finding open.
	AvisoDiscoPct int
	ConAvisoDisco map[string]bool
}

// Revisar is what the rules see in one look, the most urgent first: the
// daemons that do not start, the nodes down, the disks, the memory, the
// pressure the kubelet reports.
func Revisar(s Senales) []store.HallazgoInfra {
	nodos := map[string]Nodo{}
	for _, n := range s.Nodos {
		nodos[n.Nombre] = n
	}
	var out []store.HallazgoInfra
	for _, d := range s.Demonios {
		n, ok := nodos[d.Nodo]
		if d.Listo || d.Nodo == "" || !ok || !n.Listo {
			continue // ready, not placed yet, or its node is off: nothing to fix here
		}
		parado := s.Ahora.Sub(d.Desde)
		if d.Razon != "CrashLoopBackOff" && parado < DemonioEspera {
			continue // still starting
		}
		out = append(out, store.HallazgoInfra{
			Clave: TipoDemonio + "/" + d.Namespace + "/" + d.Pod, Tipo: TipoDemonio, Nodo: d.Nodo,
			Datos:  map[string]any{"pod": d.Pod, "reinicios": d.Reinicios, "razon": d.Razon, "minutos": int(parado.Minutes())},
			Accion: AccionReiniciarDemonio, Objetivo: d.Namespace + "/" + d.Pod, Segura: true,
		})
	}
	medianas := medianaOtros(s.Nodos)
	for _, n := range s.Nodos {
		if !n.Listo {
			if !n.ARatos {
				out = append(out, store.HallazgoInfra{Clave: TipoNodo + "/" + n.Nombre, Tipo: TipoNodo, Nodo: n.Nombre, Datos: map[string]any{}})
			}
			continue
		}
		if n.DiscoTotal != nil && n.DiscoLibre != nil && *n.DiscoTotal > 0 {
			libre := float64(*n.DiscoLibre) / float64(*n.DiscoTotal)
			aviso := s.AvisoDiscoPct
			if aviso > 0 && s.ConAvisoDisco[n.Nombre] {
				aviso += DiscoHolgura
			}
			// One finding for both, the same clave: the warning becomes the
			// other when the disk goes on filling.
			if poco := libreMinimo(n); poco || libre*100 < float64(aviso) {
				h := store.HallazgoInfra{Clave: TipoDisco + "/" + n.Nombre, Tipo: TipoDisco, Nodo: n.Nombre,
					Datos: map[string]any{"libreGB": gb(*n.DiscoLibre), "totalGB": gb(*n.DiscoTotal), "librePct": pct(libre)}}
				if !poco {
					h.Datos["aviso"] = s.AvisoDiscoPct
				}
				out = append(out, h)
			}
		}
		if n.MemUsada != nil && n.MemTotal > 0 {
			usada := float64(*n.MemUsada) / float64(n.MemTotal)
			if usada >= MemoriaMax {
				h := store.HallazgoInfra{Clave: TipoMemoria + "/" + n.Nombre, Tipo: TipoMemoria, Nodo: n.Nombre,
					Datos: map[string]any{"usadaPct": pct(usada), "usadaGB": gb(*n.MemUsada), "totalGB": gb(n.MemTotal)}}
				// Where the CI is slower too, the agent proposes taking it out.
				if otros, ok := medianas[n.Nombre]; ok && n.Pasos >= PasosMin && n.MinPorPaso >= Lento*otros {
					h.Datos["minAqui"], h.Datos["minOtros"], h.Datos["veces"] = redondo(n.MinPorPaso), redondo(otros), redondo(n.MinPorPaso/otros)
					if !n.SinCI && !n.ARatos {
						h.Accion, h.Objetivo = AccionSinCI, n.Nombre
					}
				}
				out = append(out, h)
			}
		}
		var presion []string
		for _, p := range n.Presion {
			// The disk and memory findings above already say it with numbers.
			if (p == "DiskPressure" && libreMinimo(n)) || (p == "MemoryPressure" && hay(out, TipoMemoria, n.Nombre)) {
				continue
			}
			presion = append(presion, p)
		}
		if len(presion) > 0 {
			sort.Strings(presion)
			out = append(out, store.HallazgoInfra{Clave: TipoPresion + "/" + n.Nombre, Tipo: TipoPresion, Nodo: n.Nombre,
				Datos: map[string]any{"presion": presion}})
		}
	}
	return out
}

// libreMinimo says whether the node's disk is under DiscoLibreMin.
func libreMinimo(n Nodo) bool {
	return n.DiscoTotal != nil && n.DiscoLibre != nil && *n.DiscoTotal > 0 && float64(*n.DiscoLibre)/float64(*n.DiscoTotal) < DiscoLibreMin
}

func hay(hs []store.HallazgoInfra, tipo, nodo string) bool {
	for _, h := range hs {
		if h.Tipo == tipo && h.Nodo == nodo {
			return true
		}
	}
	return false
}

// medianaOtros is, for each node with enough steps, the median minutes per
// step of the other nodes with enough steps (none when it is the only one).
func medianaOtros(nodos []Nodo) map[string]float64 {
	out := map[string]float64{}
	for _, n := range nodos {
		if n.Pasos < PasosMin {
			continue
		}
		var otros []float64
		for _, o := range nodos {
			if o.Nombre != n.Nombre && o.Pasos >= PasosMin && o.MinPorPaso > 0 {
				otros = append(otros, o.MinPorPaso)
			}
		}
		if len(otros) == 0 {
			continue
		}
		sort.Float64s(otros)
		m := otros[len(otros)/2]
		if len(otros)%2 == 0 {
			m = (otros[len(otros)/2-1] + otros[len(otros)/2]) / 2
		}
		out[n.Nombre] = m
	}
	return out
}

func gb(b int64) float64        { return redondo(float64(b) / (1 << 30)) }
func pct(f float64) int         { return int(math.Round(f * 100)) }
func redondo(f float64) float64 { return math.Round(f*10) / 10 }

// Describir is a finding in one line of English, for the log.
func Describir(h store.HallazgoInfra) string {
	return fmt.Sprintf("%s on %s: %v", h.Tipo, h.Nodo, h.Datos)
}
