package medida

import (
	"testing"
	"time"
)

const (
	gi = int64(1) << 30
	mi = int64(1) << 20
)

// corrida is a good run that asks for one core and 1 GiB, uses cpu
// milli-cores and 500 MiB, and takes ten minutes on the same node.
func corrida(cpu int64) Muestra {
	return Muestra{CPUTipica: cpu * 8 / 10, CPUAlta: cpu, Memoria: 500 * mi, Acabo: Bien, Dura: 10 * time.Minute, Tipo: "=a", PidioCPU: 1000, PidioMemoria: gi}
}

func varias(n int, m Muestra) []Muestra {
	out := make([]Muestra, n)
	for i := range out {
		out[i] = m
	}
	return out
}

func con(m Muestra, f func(*Muestra)) Muestra { f(&m); return m }

func junta(hs ...[]Muestra) []Muestra {
	var out []Muestra
	for _, h := range hs {
		out = append(out, h...)
	}
	return out
}

func quiereCPU(t *testing.T, que string, ms []Muestra, r Reglas, pediria int64, porque string) Recurso {
	t.Helper()
	e := Estimar(ms, r).CPU
	if e.Pediria != pediria || e.Porque != porque {
		t.Errorf("%s: would ask for %dm (%s), want %dm (%s); used %dm", que, e.Pediria, e.Porque, pediria, porque, e.Uso)
	}
	return e
}

// The encargo's own example: asks for 1, used 0.9 in its last 20 runs,
// would ask for 1.1 (1.08).
func TestElEjemploDelEncargo(t *testing.T) {
	e := Estimar(varias(25, corrida(900)), Reglas{})
	if e.Buenas != 20 || e.CPU != (Recurso{Pide: 1000, Uso: 900, Pediria: 1080, Porque: PorUso}) {
		t.Fatalf("%+v", e)
	}
	// The steps measured before the encargo (picos → what they would ask).
	for _, c := range []struct{ pide, pico, pediria int64 }{{2000, 2400, 2880}, {2000, 2200, 2640}, {1000, 1000, 1200}} {
		quiereCPU(t, "measured", varias(20, con(corrida(c.pico), func(m *Muestra) { m.PidioCPU = c.pide })), Reglas{}, c.pediria, PorUso)
	}
}

// Without metrics there is no sample: what is declared stands. The same
// with too few good runs, or with runs that failed by themselves.
func TestSinMetricasLoDeclarado(t *testing.T) {
	if e := Estimar(nil, Reglas{}); e.Buenas != 0 || e.CPU.Pediria != 0 || e.CPU.Porque != Aprendiendo {
		t.Fatalf("nothing measured: %+v", e)
	}
	quiereCPU(t, "few runs", varias(MinBuenas-1, corrida(1800)), Reglas{}, 1000, Aprendiendo)
	e := quiereCPU(t, "failed runs", varias(30, con(corrida(200), func(m *Muestra) { m.Acabo = Falla })), Reglas{}, 1000, Aprendiendo)
	if e.Uso != 0 {
		t.Fatalf("a failed run's use counted: %+v", e)
	}
}

// Tests that grow: the first high run moves nothing, the next ones do.
func TestPruebasQueCrecen(t *testing.T) {
	antes := varias(20, corrida(900))
	quiereCPU(t, "before", antes, Reglas{}, 1080, PorUso)
	quiereCPU(t, "one high run", junta(antes, varias(1, corrida(1600))), Reglas{}, 1080, PorUso)
	quiereCPU(t, "three high runs", junta(antes, varias(3, corrida(1600))), Reglas{}, 1920, PorUso)
}

// Tests removed: it comes down, at most 15 % at a time and every ten good
// runs, until what it uses plus the margin.
func TestPruebasQueSeQuitan(t *testing.T) {
	antes := varias(20, corrida(900)) // asks for 1080
	visto := int64(1080)
	for n := 1; n <= 80; n++ {
		e := Estimar(junta(antes, varias(n, corrida(400))), Reglas{}).CPU
		if e.Pediria > visto {
			t.Fatalf("%d low runs: up to %d from %d", n, e.Pediria, visto)
		}
		if e.Pediria < visto && float64(e.Pediria) < 0.85*float64(visto)-1 {
			t.Fatalf("%d low runs: from %d to %d at once", n, visto, e.Pediria)
		}
		if n <= 5 && e.Pediria != 1080 {
			t.Fatalf("%d low runs already brought it to %d", n, e.Pediria)
		}
		visto = e.Pediria
	}
	if visto != 480 {
		t.Fatalf("it settled at %dm, want 480m (400m and its margin)", visto)
	}
	quiereCPU(t, "uses less than declared, seven runs", varias(7, corrida(400)), Reglas{}, 1000, Esperando)
	quiereCPU(t, "ten runs", varias(10, corrida(400)), Reglas{}, 850, Bajando)
}

// One odd run, high or low, moves nothing, wherever it falls and even with
// the fewest runs that count.
func TestUnaRaraNoMueve(t *testing.T) {
	for _, n := range []int{MinBuenas, 12, 20} {
		for _, raro := range []int64{50, 3500} {
			for donde := range n {
				ms := varias(n, corrida(900))
				ms[donde] = con(corrida(raro), func(m *Muestra) { m.Memoria = raro * mi; m.Dura = time.Hour })
				e := Estimar(ms, Reglas{})
				if e.CPU.Pediria != 1080 && donde >= MinBuenas {
					t.Errorf("%d runs, %dm at %d: %+v", n, raro, donde, e.CPU)
				}
				if igual := Estimar(varias(n, corrida(900)), Reglas{}).Memoria; e.CPU.Uso != 900 || e.Memoria != igual {
					t.Errorf("%d runs, %dm at %d: %+v, want the memory of a history without it, %+v", n, raro, donde, e, igual)
				}
			}
		}
	}
}

// Out of memory: up at once, above its limit, from the first time; several
// in a row do not pile up, and it does not come down while they are recent.
func TestFaltaDeMemoria(t *testing.T) {
	muerta := con(corrida(900), func(m *Muestra) {
		m.Acabo, m.TopeMemoria, m.Memoria, m.LimiteMemoria = SinMemoria, true, 1900*mi, 2*gi
	})
	for _, ms := range [][]Muestra{{muerta}, junta(varias(20, corrida(900)), varias(1, muerta)), varias(4, muerta)} {
		if e := Estimar(ms, Reglas{}).Memoria; e.Pediria != 3*gi || e.Porque != PorMemoria {
			t.Fatalf("out of memory: %+v", e)
		}
	}
	buenas := func(n int) int64 {
		return Estimar(junta(varias(20, corrida(900)), varias(1, muerta), varias(n, corrida(900))), Reglas{}).Memoria.Pediria
	}
	if got := buenas(9); got != 3*gi {
		t.Fatalf("nine good runs later: %d", got)
	}
	if got := buenas(10); got >= 3*gi || got < 5*gi/2 {
		t.Fatalf("ten good runs later: %d", got)
	}
}

// Memory keeps more margin than CPU.
func TestMargenDeMemoria(t *testing.T) {
	e := Estimar(varias(20, con(corrida(1000), func(m *Muestra) { m.Memoria = 1000 * mi })), Reglas{})
	if e.CPU.Pediria != 1200 || e.Memoria.Pediria != 1408*mi {
		t.Fatalf("%+v", e)
	}
}

// At its limit, its real use is more: up at once, and never down by it.
func TestTopaConSuLimite(t *testing.T) {
	topa := con(corrida(500), func(m *Muestra) { m.TopeCPU, m.LimiteCPU = true, 500 })
	quiereCPU(t, "at a limit under what it asks for", varias(30, topa), Reglas{}, 1000, Aprendiendo)
	topa2 := con(corrida(2000), func(m *Muestra) { m.TopeCPU, m.LimiteCPU = true, 2000 })
	quiereCPU(t, "at its limit once", junta(varias(20, corrida(900)), varias(1, topa2)), Reglas{}, 2500, PorTope)
	quiereCPU(t, "at its limit always", varias(12, topa2), Reglas{}, 2500, PorTope)
	// One run in five at its limit: it does not come down.
	var ms []Muestra
	for i := range 40 {
		if i%5 == 0 {
			ms = append(ms, topa)
		} else {
			ms = append(ms, corrida(300))
		}
	}
	if e := Estimar(ms, Reglas{}).CPU; e.Pediria != 1000 {
		t.Fatalf("it came down by runs at their limit: %+v", e)
	}
}

// Out of time with its CPU busy: up at once. With it idle (a hung test),
// more CPU would not have helped.
func TestSeAcabaElTiempo(t *testing.T) {
	base := varias(20, corrida(900))
	tarda := con(corrida(950), func(m *Muestra) { m.Acabo, m.Dura = SinTiempo, 30*time.Minute })
	quiereCPU(t, "busy", junta(base, varias(1, tarda)), Reglas{}, 1250, PorTiempo)
	colgada := con(tarda, func(m *Muestra) { m.CPUAlta = 20 })
	quiereCPU(t, "hung", junta(base, varias(1, colgada)), Reglas{}, 1080, PorUso)
}

// A slow node against a fast one: the same work takes three times as long
// there, and that says nothing. On one kind of node, slower counts only
// when it was short of CPU, and twice in a row.
func TestNodoLentoContraRapido(t *testing.T) {
	espera := func(m *Muestra) { m.EsperaCPU = 0.5 }
	lento := con(corrida(900), func(m *Muestra) { m.Tipo, m.Dura = "=b", 30*time.Minute })
	var mezcla []Muestra
	for i := range 20 {
		if i%2 == 0 {
			mezcla = append(mezcla, con(corrida(900), espera))
		} else {
			mezcla = append(mezcla, con(lento, espera))
		}
	}
	quiereCPU(t, "two nodes", mezcla, Reglas{}, 1080, PorUso)
	quiereCPU(t, "moved to the slow one", junta(varias(20, con(corrida(900), espera)), varias(4, con(lento, espera))), Reglas{}, 1080, PorUso)

	base := varias(20, corrida(900))
	tarda := con(corrida(900), func(m *Muestra) { m.Dura = 20 * time.Minute })
	quiereCPU(t, "slower, not for CPU", junta(base, varias(6, tarda)), Reglas{}, 1080, PorUso)
	quiereCPU(t, "slower and short of CPU, once", junta(base, varias(1, con(tarda, espera))), Reglas{}, 1080, PorUso)
	quiereCPU(t, "slower and short of CPU, twice", junta(base, varias(2, con(tarda, espera))), Reglas{}, 1250, PorTurno)
	quiereCPU(t, "short of CPU, as fast as ever", junta(base, varias(5, con(corrida(900), espera))), Reglas{}, 1080, PorUso)
}

// The bounds: a floor, the largest node, and what a person set over all.
func TestMinimosMaximosYFijado(t *testing.T) {
	quiereCPU(t, "a floor", varias(400, corrida(5)), Reglas{}, 100, PorUso)
	quiereCPU(t, "the largest node", varias(20, corrida(3900)), Reglas{MaxCPU: 4000}, 4000, PorUso)
	muerta := con(corrida(900), func(m *Muestra) { m.Acabo, m.LimiteMemoria = SinMemoria, 6*gi })
	if e := Estimar([]Muestra{muerta}, Reglas{MaxMemoria: 8 * gi}).Memoria; e.Pediria != 8*gi {
		t.Fatalf("memory past the largest node: %+v", e)
	}
	r := Reglas{FijoCPU: 700, FijoMemoria: gi, MaxCPU: 4000}
	e := quiereCPU(t, "set by hand", varias(20, corrida(3900)), r, 700, Fijado)
	if e.Uso != 3900 {
		t.Fatalf("set by hand, its use is still told: %+v", e)
	}
	quiereCPU(t, "set by hand, nothing measured", nil, r, 700, Fijado)
	if m := Estimar([]Muestra{muerta}, r).Memoria; m.Pediria != gi || m.Porque != Fijado {
		t.Fatalf("set by hand, out of memory: %+v", m)
	}
}

// When rendimiento.yaml asks for something else, it starts from there.
func TestCambiaLoDeclarado(t *testing.T) {
	ahora := con(corrida(900), func(m *Muestra) { m.PidioCPU = 3000 })
	quiereCPU(t, "just raised", junta(varias(20, corrida(900)), varias(1, ahora)), Reglas{}, 3000, Esperando)
}
