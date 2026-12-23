package infra

import (
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

func i64(v int64) *int64 { return &v }

const gib = int64(1 << 30)

func porClave(hs []store.HallazgoInfra) map[string]store.HallazgoInfra {
	out := map[string]store.HallazgoInfra{}
	for _, h := range hs {
		out[h.Clave] = h
	}
	return out
}

// Each rule, on nodes and daemons any cluster can have.
func TestRevisar(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	s := Senales{Ahora: now, Nodos: []Nodo{
		{Nombre: "nodo-a", Listo: true, MemTotal: 8 * gib, MemUsada: i64(2 * gib), DiscoTotal: i64(64 * gib), DiscoLibre: i64(30 * gib), Pasos: 40, MinPorPaso: 1.2},
		{Nombre: "nodo-b", Listo: true, MemTotal: 8 * gib, MemUsada: i64(3 * gib), DiscoTotal: i64(64 * gib), DiscoLibre: i64(6 * gib), Pasos: 30, MinPorPaso: 1.0,
			Presion: []string{"DiskPressure", "PIDPressure"}},
		// A model holds its memory, and its steps take ten times the others'.
		{Nombre: "nodo-gpu", Listo: true, MemTotal: 8 * gib, MemUsada: i64(7*gib + gib/2), Pasos: 10, MinPorPaso: 11},
		// Full memory but CI as fast as elsewhere: said, nothing proposed.
		{Nombre: "nodo-lleno", Listo: true, MemTotal: 4 * gib, MemUsada: i64(4 * gib), Pasos: 20, MinPorPaso: 1.1},
		{Nombre: "nodo-caido"},
		// Off is a node «a ratos»'s normal state, and its daemon waits for it.
		{Nombre: "nodo-ratos", ARatos: true},
	}, Demonios: []Demonio{
		{Namespace: "bk", Pod: "buildkitd-0", Nodo: "nodo-a", Listo: true},
		{Namespace: "bk", Pod: "buildkitd-1", Nodo: "nodo-b", Reinicios: 14, Razon: "CrashLoopBackOff", Desde: now.Add(-3 * time.Minute)},
		{Namespace: "bk", Pod: "buildkitd-2", Nodo: "nodo-a", Desde: now.Add(-2 * time.Minute)}, // starting
		{Namespace: "bk", Pod: "buildkitd-3", Nodo: "nodo-a", Desde: now.Add(-25 * time.Minute)},
		{Namespace: "bk", Pod: "buildkitd-ratos-0", Nodo: "nodo-ratos", Desde: now.Add(-5 * time.Hour)},
	}}
	got := porClave(Revisar(s))

	d := got["demonio/bk/buildkitd-1"]
	if d.Accion != AccionReiniciarDemonio || !d.Segura || d.Objetivo != "bk/buildkitd-1" || d.Datos["reinicios"] != int32(14) {
		t.Errorf("crash-looping daemon: %+v", d)
	}
	if d := got["demonio/bk/buildkitd-3"]; d.Accion != AccionReiniciarDemonio || d.Datos["minutos"] != 25 {
		t.Errorf("daemon not ready for 25 min: %+v", d)
	}
	for _, k := range []string{"demonio/bk/buildkitd-0", "demonio/bk/buildkitd-2", "demonio/bk/buildkitd-ratos-0", "nodo/nodo-ratos", "nodo/nodo-a"} {
		if _, ok := got[k]; ok {
			t.Errorf("%s should say nothing", k)
		}
	}
	if _, ok := got["nodo/nodo-caido"]; !ok {
		t.Error("a node down says so")
	}
	if h := got["disco/nodo-b"]; h.Datos["librePct"] != 9 || h.Datos["libreGB"] != 6.0 || h.Accion != "" {
		t.Errorf("disk: %+v", h)
	}
	if _, ok := got["disco/nodo-a"]; ok {
		t.Error("47 % free is fine")
	}
	// DiskPressure is in the disk finding already; PIDPressure is not.
	if p := got["presion/nodo-b"]; len(p.Datos["presion"].([]string)) != 1 || p.Datos["presion"].([]string)[0] != "PIDPressure" {
		t.Errorf("pressure: %+v", p)
	}
	g := got["memoria/nodo-gpu"]
	if g.Accion != AccionSinCI || g.Segura || g.Objetivo != "nodo-gpu" || g.Datos["usadaPct"] != 94 || g.Datos["minOtros"] != 1.1 || g.Datos["veces"] != 10.0 {
		t.Errorf("memory with slow CI: %+v", g)
	}
	if l := got["memoria/nodo-lleno"]; l.Accion != "" || l.Datos["usadaPct"] != 100 || l.Datos["veces"] != nil {
		t.Errorf("memory with CI as fast: %+v", l)
	}
	// The most urgent first: the daemons.
	if hs := Revisar(s); hs[0].Tipo != TipoDemonio {
		t.Errorf("order: %v", hs[0].Tipo)
	}
}

// A node already out of the CI, or «a ratos», is not offered the label.
func TestRevisarSinCIYa(t *testing.T) {
	s := Senales{Ahora: time.Now(), Nodos: []Nodo{
		{Nombre: "rapido", Listo: true, Pasos: 10, MinPorPaso: 1},
		{Nombre: "fuera", Listo: true, SinCI: true, MemTotal: gib, MemUsada: i64(gib), Pasos: 10, MinPorPaso: 9},
		{Nombre: "escritorio", Listo: true, ARatos: true, MemTotal: gib, MemUsada: i64(gib), Pasos: 10, MinPorPaso: 9},
	}}
	for _, h := range Revisar(s) {
		if h.Accion != "" {
			t.Errorf("%s: %s", h.Clave, h.Accion)
		}
	}
}

func TestServicio(t *testing.T) {
	for addr, want := range map[string][2]string{
		"tcp://buildkitd.devops-tools.svc.cluster.local:1234": {"buildkitd", "devops-tools"},
		"buildkitd-pool.bk.svc.cluster.local":                 {"buildkitd-pool", "bk"},
		"tcp://10.0.0.5:1234":                                 {"", ""},
		"localhost":                                           {"", ""},
	} {
		n, ns, _ := servicio(addr)
		if n != want[0] || ns != want[1] {
			t.Errorf("%s: %s %s", addr, n, ns)
		}
	}
}

// A disk warns once at the percent the caches' cleaning starts at, says so,
// and becomes the other finding under 15 %: always one, with one clave.
func TestRevisarAvisoDisco(t *testing.T) {
	con := func(libre int64, abierto bool) []store.HallazgoInfra {
		return Revisar(Senales{Ahora: time.Now(), AvisoDiscoPct: 20, ConAvisoDisco: map[string]bool{"nodo-a": abierto},
			Nodos: []Nodo{{Nombre: "nodo-a", Listo: true, DiscoTotal: i64(100 * gib), DiscoLibre: i64(libre * gib), Presion: []string{"DiskPressure"}}}})
	}
	for _, c := range []struct {
		libre    int64
		abierto  bool
		hay      bool
		aviso    any
		pressure bool // DiskPressure on its own card
	}{{20, false, false, nil, true}, {19, false, true, 20, true}, {21, true, true, 20, true}, {22, true, false, nil, true}, {15, true, true, 20, true}, {14, true, true, nil, false}} {
		got := porClave(con(c.libre, c.abierto))
		h, hay := got["disco/nodo-a"]
		_, presion := got["presion/nodo-a"]
		if hay != c.hay || h.Datos["aviso"] != c.aviso || presion != c.pressure {
			t.Errorf("%d %% free (open %v): %+v", c.libre, c.abierto, got)
		}
	}
}
