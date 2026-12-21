package vueltas

import (
	"testing"
	"time"
)

var ahora = time.Date(2026, 5, 31, 18, 0, 0, 0, time.UTC)

// hace is h hours before ahora.
func hace(h float64) time.Time { return ahora.Add(-time.Duration(h * float64(time.Hour))) }

func corrida(rama, sha, base string, paso bool, inicio, fin float64) Ejecucion {
	f := hace(fin)
	return Ejecucion{Rama: rama, SHA: sha, Base: base, Paso: paso, Creada: hace(inicio), Fin: &f}
}

func igual[T comparable](t *testing.T, que string, got *T, want T) {
	t.Helper()
	if got == nil {
		t.Errorf("%s is not known, want %v", que, want)
	} else if *got != want {
		t.Errorf("%s = %v, want %v", que, *got, want)
	}
}

func nada[T any](t *testing.T, que string, got *T) {
	t.Helper()
	if got != nil {
		t.Errorf("%s = %v, want not known", que, *got)
	}
}

func datos() Datos {
	return Datos{
		Desde: ahora.AddDate(0, 0, -60), Creada: ahora.AddDate(-1, 0, 0),
		Integradas: []Integrada{
			{"directa", "d1", hace(50)},
			{"chocona", "c4", hace(49.75)}, // 15 minutes later
			{"a-mano", "m1", hace(20)},
		},
		Ejecuciones: []Ejecucion{
			corrida("directa", "d1", "p1", true, 52, 51.5),
			// Ready at 56 h; then two runs only for bringing main in, one red.
			corrida("chocona", "c1", "p1", false, 60, 59),
			corrida("chocona", "c2", "p1", true, 57, 56),
			corrida("chocona", "c3", "p2", false, 54, 53),
			corrida("chocona", "c4", "p3", true, 51, 50.5),
			corrida("chocona", "c5", "p3", true, 10, 9),  // after its merge
			corrida("a-mano", "m1", "p3", false, 22, 21), // merged red
		},
		Choques: []Choque{
			{"chocona", []string{"es.ts", "api.ts"}, hace(55)},
			{"chocona", []string{"es.ts"}, hace(52)}, // the same branch again
			{"otra", []string{"es.ts"}, hace(30)},
			{"vieja", []string{"viejo.go"}, ahora.AddDate(0, 0, -40)},
		},
		Minutos: []Minutos{{"2026-05-30", 120.04, 30}},
	}
}

func TestMedir(t *testing.T) {
	m := Medir(datos(), ahora, time.UTC)
	p := m.Total
	if p.Parcial {
		t.Error("the last 30 days were kept whole")
	}
	igual(t, "conflicts", p.Choques, 2)
	igual(t, "merged", p.Integradas, 3)
	igual(t, "rounds", p.Vueltas, 2) // 1, 4 and 1
	igual(t, "for bringing main", p.PorTraer, 2)
	igual(t, "branches that brought main", p.ConTraer, 1)
	igual(t, "close behind", p.Seguidas, 1)
	// directa waited 90 minutes; chocona 375, since it first passed.
	igual(t, "wait", p.EsperaMin, 232.5)

	if len(m.Archivos) != 2 || m.Archivos[0] != (Archivo{"es.ts", 2}) || m.Archivos[1] != (Archivo{"api.ts", 1}) {
		t.Errorf("files = %+v", m.Archivos)
	}
	if len(m.Ramas) != 3 || m.Ramas[0].Rama != "chocona" || m.Ramas[0].Vueltas != 4 || m.Ramas[1].Rama != "a-mano" {
		t.Fatalf("branches = %+v", m.Ramas)
	}
	nada(t, "the wait of a branch merged red", m.Ramas[1].EsperaMin)

	if len(m.Semanas) != Semanas || len(m.Dias) != DiasTotal {
		t.Fatalf("%d weeks, %d days", len(m.Semanas), len(m.Dias))
	}
	last, quiet := m.Semanas[Semanas-1], m.Semanas[Semanas-2]
	igual(t, "this week's conflicts", last.Choques, 2)
	igual(t, "a quiet week's conflicts", quiet.Choques, 0) // a true zero
	igual(t, "a quiet week's merges", quiet.Integradas, 0)
	nada(t, "a quiet week's rounds", quiet.Vueltas)
	nada(t, "a quiet week's bringing main", quiet.PorTraer)
	nada(t, "conflicts before they were kept", m.Semanas[0].Choques)
	if !m.Semanas[0].Parcial {
		t.Error("the oldest week was not kept whole")
	}
	hoy, ayer := m.Dias[DiasTotal-1], m.Dias[DiasTotal-2]
	if hoy.Dia != "2026-05-31" {
		t.Errorf("today = %s", hoy.Dia)
	}
	igual(t, "today's minutes", hoy.Ramas, 0)
	igual(t, "yesterday's on branches", ayer.Ramas, 120)
	igual(t, "yesterday's on main", ayer.Principal, 30)
	nada(t, "how conflicts were resolved", m.Metodos)
}

// Just updated: what was kept for other ends shows, as «at least», and the
// rest is not known, never zero.
func TestMedirSinDatos(t *testing.T) {
	d := datos()
	d.Desde = hace(1)
	for i := range d.Ejecuciones {
		d.Ejecuciones[i].Base = ""
	}
	m := Medir(d, ahora, time.UTC)
	if !m.Total.Parcial {
		t.Error("the period is not whole")
	}
	igual(t, "merges kept before", m.Total.Integradas, 3)
	igual(t, "rounds, from the runs", m.Total.Vueltas, 2)
	nada(t, "for bringing main", m.Total.PorTraer)
	nada(t, "branches that brought main", m.Total.ConTraer)
	if m.Total.SinBase != 3 {
		t.Errorf("runs not known of = %d", m.Total.SinBase)
	}
	nada(t, "a quiet week's conflicts", m.Semanas[Semanas-2].Choques)

	vacia := Medir(Datos{Desde: hace(1), Creada: hace(1), HayMetodos: true, Resueltos: []Resuelto{{"agente", hace(0.5)}}}, ahora, time.UTC)
	nada(t, "a new app's conflicts", vacia.Total.Choques)
	nada(t, "a new app's merges", vacia.Total.Integradas)
	nada(t, "minutes before the app was here", vacia.Dias[0].Ramas)
	igual(t, "its first day's minutes", vacia.Dias[DiasTotal-1].Ramas, 0)
	if vacia.Metodos == nil || *vacia.Metodos != (Metodos{Agente: 1}) {
		t.Errorf("resolved = %+v", vacia.Metodos)
	}
	if c := vacia.Corta(); len(c.Dias) != 7 || c.Dias[6] != vacia.Dias[29] || len(c.Semanas) != Semanas {
		t.Errorf("short = %+v", c)
	}
}

// A branch name used again starts its count again.
func TestMedirNombreRepetido(t *testing.T) {
	m := Medir(Datos{Desde: ahora.AddDate(0, 0, -90), Integradas: []Integrada{{"r", "a", hace(40)}, {"r", "b", hace(10)}},
		Ejecuciones: []Ejecucion{corrida("r", "a", "p1", true, 42, 41), corrida("r", "b", "p2", true, 12, 11)}}, ahora, time.UTC)
	if len(m.Ramas) != 2 || m.Ramas[0].Vueltas != 1 || m.Ramas[1].Vueltas != 1 {
		t.Errorf("branches = %+v", m.Ramas)
	}
	igual(t, "for bringing main", m.Total.PorTraer, 0)
}
