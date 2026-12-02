package ruta

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

func (m *memory) EstadoEntradas(_ context.Context, ids []int64) (map[int64]store.EstadoEntrada, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[int64]store.EstadoEntrada{}
	for _, id := range ids {
		st := store.EstadoEntrada{Ramas: []store.RamaDeEntrada{}, Tienen: []store.QuienTiene{}}
		for _, b := range m.ramas[id] {
			r := store.RamaDeEntrada{Branch: b}
			if at, ok := m.merged[id][b]; ok {
				r.MergedAt = &at
			}
			st.Ramas = append(st.Ramas, r)
		}
		for _, c := range m.cargos {
			if c.EndedAt != nil {
				continue
			}
			for _, e := range m.declared[c.ID] {
				if e == id {
					st.Tienen = append(st.Tienen, store.QuienTiene{CargoID: c.ID, KeyID: c.KeyID, Llave: c.KeyName, Purpose: c.Purpose, Since: c.StartedAt, LastCall: c.StartedAt})
				}
			}
		}
		out[id] = st
	}
	return out, nil
}

func (m *memory) DeclararEntradas(_ context.Context, cargo, _ int64, ids []int64) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.declared == nil {
		m.declared = map[int64][]int64{}
	}
	n := int64(0)
	for _, id := range ids {
		if id < 1 || int(id) > len(m.entries) || m.entries[id-1].Kind != store.KindPendiente {
			continue
		}
		m.declared[cargo] = append(m.declared[cargo], id)
		n++
	}
	return n, nil
}

// What an agent is told of a to-do before it starts on it (Ruta 267).
func TestAvisar(t *testing.T) {
	now := time.Date(2026, 12, 1, 22, 0, 0, 0, time.UTC)
	merged := now.Add(-30 * time.Hour)
	before := now.Add(-40 * time.Hour)
	p := store.RutaEntry{ID: 211, Kind: store.KindPendiente, Title: "La caché de etiquetas nunca caduca"}
	rama := store.RamaDeEntrada{Branch: "feature/encargo-59-etiquetas", MergedAt: &merged, Release: 367}
	otro := store.QuienTiene{CargoID: 268, Llave: "Claude duet", Purpose: "Arreglar la caché", Since: now.Add(-20 * time.Minute), LastCall: now.Add(-3 * time.Minute)}
	mio := store.QuienTiene{CargoID: 270, Llave: "Claude main", Purpose: "lo mío", Since: now, LastCall: now}
	done, discarded, decision := p, p, p
	done.Done = true
	discarded.Discarded = "ya no hace falta"
	decision.Kind = store.KindDecision

	cases := []struct {
		name   string
		e      *store.RutaEntry
		st     store.EstadoEntrada
		estado string
		dice   []string
	}{
		{"none", nil, store.EstadoEntrada{}, estadoNoExiste, []string{"No existe la entrada 211"}},
		{"free", &p, store.EstadoEntrada{Ramas: []store.RamaDeEntrada{{Branch: "abierta"}}}, estadoLibre, nil},
		{"merged", &p, store.EstadoEntrada{Ramas: []store.RamaDeEntrada{rama}}, estadoPareceHecho,
			[]string{"Parece hecho", "feature/encargo-59-etiquetas", "2026-11-30", "versión 367", "ruta_actualizar"}},
		{"still open", &p, store.EstadoEntrada{Ramas: []store.RamaDeEntrada{rama}, SigueAbierto: &now}, estadoLibre, nil},
		{"still open, merged again", &p, store.EstadoEntrada{Ramas: []store.RamaDeEntrada{rama}, SigueAbierto: &before}, estadoPareceHecho, []string{"Parece hecho"}},
		{"another has it", &p, store.EstadoEntrada{Tienen: []store.QuienTiene{otro}}, estadoLoTiene,
			[]string{"Lo tiene Claude duet", "cargo 268", "20 min", "3 min", "«Arreglar la caché»"}},
		{"mine", &p, store.EstadoEntrada{Tienen: []store.QuienTiene{mio}}, estadoLibre, nil},
		{"has it and merged", &p, store.EstadoEntrada{Ramas: []store.RamaDeEntrada{rama}, Tienen: []store.QuienTiene{otro}}, estadoLoTiene,
			[]string{"Lo tiene Claude duet", "Parece hecho"}},
		{"done", &done, store.EstadoEntrada{Ramas: []store.RamaDeEntrada{rama}}, estadoHecho, []string{"marcado como hecho"}},
		{"set aside", &discarded, store.EstadoEntrada{}, estadoDescartado, []string{"ya no hace falta"}},
		{"not a to-do", &decision, store.EstadoEntrada{Ramas: []store.RamaDeEntrada{rama}}, estadoLibre, []string{"no es un pendiente"}},
	}
	for _, c := range cases {
		a := avisar(211, c.e, c.st, 270, now)
		if a.Estado != c.estado {
			t.Errorf("%s: estado %q, want %q (%s)", c.name, a.Estado, c.estado, a.Aviso)
		}
		if len(c.dice) == 0 && a.Aviso != "" {
			t.Errorf("%s: says %q, want nothing", c.name, a.Aviso)
		}
		for _, d := range c.dice {
			if !strings.Contains(a.Aviso, d) {
				t.Errorf("%s: %q does not say %q", c.name, a.Aviso, d)
			}
		}
	}
}

// How an encargo names the to-dos it does.
func TestRefsDe(t *testing.T) {
	got := refsDe("Hacer el pendiente 211 (Ruta: 209). Ver la entrada #150, y otra vez el pendiente 211; no el 2026 ni la versión 367.")
	if len(got) != 3 || got[0] != 211 || got[1] != 209 || got[2] != 150 {
		t.Errorf("refs = %v", got)
	}
}

// cargo_tomar with the to-dos it is going to do answers what is known of
// each; ruta_leer and ruta_inicio say it too.
func TestAntesDeEmpezar(t *testing.T) {
	m, url, tokens := setup(t)
	tok, h, _ := NewToken()
	m.keys[h] = store.AgentKey{ID: 5, Name: "Claude duet", Role: store.RoleCollaborator, ExpiresAt: time.Now().Add(time.Hour)}
	add := func(kind, title string) {
		m.entries = append(m.entries, store.RutaEntry{ID: int64(len(m.entries) + 1), Kind: kind, Title: title, Author: "p0dxD", Tags: []string{}, UpdatedAt: time.Now()})
	}
	add(store.KindPendiente, "ya integrado")  // 1
	add(store.KindPendiente, "lo tiene otro") // 2
	add(store.KindPendiente, "libre")         // 3
	add(store.KindDecision, "una decisión")   // 4
	merged := time.Now().Add(-24 * time.Hour)
	m.ramas = map[int64][]string{1: {"feature/encargo-59-ya"}}
	m.merged = map[int64]map[string]time.Time{1: {"feature/encargo-59-ya": merged}}

	duet, err := connect(t, url, tok)
	if err != nil {
		t.Fatal(err)
	}
	defer duet.Close()
	if _, msg := call(t, duet, "cargo_tomar", map[string]any{"proposito": "hacer el 2", "entradas": []int64{2}}); msg != "" {
		t.Fatal(msg)
	}

	s, err := connect(t, url, tokens["escritor"])
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	out, msg := call(t, s, "cargo_tomar", map[string]any{"proposito": "hacer varios", "entradas": []int64{1, 2, 3, 4, 99, 3}})
	if msg != "" {
		t.Fatal(msg)
	}
	antes, _ := out["antes_de_empezar"].([]any)
	want := []string{estadoPareceHecho, estadoLoTiene, estadoLibre, estadoLibre, estadoNoExiste}
	if len(antes) != len(want) {
		t.Fatalf("antes_de_empezar: %v", out["antes_de_empezar"])
	}
	for i, w := range want {
		a := antes[i].(map[string]any)
		if a["estado"] != w {
			t.Errorf("entrada %v: %v, want %s (%v)", a["entrada"], a["estado"], w, a["aviso"])
		}
	}
	if a := antes[1].(map[string]any); !strings.Contains(a["aviso"].(string), "Claude duet") {
		t.Errorf("who has it: %v", a["aviso"])
	}

	leido, msg := call(t, s, "ruta_leer", map[string]any{"id": 1})
	if msg != "" || leido["estado"] != estadoPareceHecho || len(leido["ramas"].([]any)) != 1 {
		t.Fatalf("ruta_leer: %v %s", leido, msg)
	}

	inicio, msg := call(t, s, "ruta_inicio", map[string]any{})
	if msg != "" {
		t.Fatal(msg)
	}
	var orden []string
	for _, p := range inicio["pendientes"].([]any) {
		x := p.(map[string]any)
		e, _ := x["estado"].(string)
		orden = append(orden, x["titulo"].(string)+":"+e)
	}
	// This key's own cargo has 1, 2 and 3 too, but only the other's counts:
	// the free one comes first.
	got := strings.Join(orden, ",")
	if !strings.HasPrefix(got, "libre:,") || !strings.Contains(got, "ya integrado:parece_hecho") || !strings.Contains(got, "lo tiene otro:lo_tiene") {
		t.Errorf("ruta_inicio's to-dos: %s", got)
	}
}
