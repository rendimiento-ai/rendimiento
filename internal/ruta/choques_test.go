package ruta

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/choques"
)

// mapaDePrueba: shop's two ready encargos. 2 goes into main cleanly and
// conflicts with 1 in cart.go; 1 conflicts with main in cart.go since
// encargo 7 was merged, and its agent was asked to update it.
func mapaDePrueba() choques.Mapa {
	probado := time.Date(2026, 12, 1, 2, 30, 0, 0, time.UTC)
	return choques.Mapa{MainSHA: "abc1234def5678", Complete: true, Probado: &probado,
		Avances: []choques.Avance{{Encargo: 7, Ramas: []int64{1}}},
		Encargos: []choques.Encargo{
			{Encargo: 2, Branch: "pago", SHA: "s2", Turn: 1, Of: 2, Con: []choques.Choque{{Encargo: 1, Branch: "carrito", Files: []string{"cart.go"}}}},
			{Encargo: 1, Branch: "carrito", SHA: "s1", Turn: 2, Of: 2, Main: []string{"cart.go"}, Desde: []int64{7}, Despues: []int64{2},
				Con: []choques.Choque{{Encargo: 2, Branch: "pago", Files: []string{"cart.go"}}}, Pedido: &choques.Pedido{At: probado}},
		}}
}

// What merging a ready encargo would do, as agents read it: against which
// main and when, whether it goes into main cleanly, the ready ones it
// conflicts with, its turn, the lines the person sees, and what its agent
// should do unasked.
func TestChoquesOut(t *testing.T) {
	m := mapaDePrueba()
	uno, _ := m.Of(1)
	o := choquesOut(m, uno)
	if o.ContraMain != "abc1234" || o.Probado == nil || o.Turno != "2 de 2" || o.ConMain == nil || o.ConMain.Limpio ||
		!reflect.DeepEqual(o.ConMain.Archivos, []string{"cart.go"}) || !reflect.DeepEqual(o.ConMain.Desde, []int64{7}) {
		t.Fatalf("1 = %+v", o)
	}
	if !reflect.DeepEqual(o.ConListos, []ConListoOut{{Encargo: 2, Rama: "pago", Archivos: []string{"cart.go"}}}) || !reflect.DeepEqual(o.AlIntegrarloActualizar, []int64{2}) {
		t.Fatalf("1 with the ready ones = %+v", o.ConListos)
	}
	want := []string{"choca con main en cart.go: hay que actualizar la rama (main avanzó con el encargo 7)", "choca con el encargo 2 en cart.go", "actualizar después del 2"}
	if !reflect.DeepEqual(o.Dice, want) {
		t.Fatalf("1 says %q, want %q", o.Dice, want)
	}
	if !strings.Contains(o.Aviso, "Actualícela sin esperar") || !strings.Contains(o.Aviso, "carrito") || !strings.Contains(o.Aviso, "ya se lo pidió") {
		t.Fatalf("aviso %q", o.Aviso)
	}
	// In the integration queue it is not told to bring main in.
	uno.EnCola = true
	if o := choquesOut(m, uno); o.Aviso != "" || !strings.Contains(o.Dice[0], "está en la cola de integración") {
		t.Fatalf("in the queue: %q, aviso %q", o.Dice, o.Aviso)
	}

	dos, _ := m.Of(2)
	o = choquesOut(m, dos)
	if o.ConMain == nil || !o.ConMain.Limpio || o.Aviso != "" || !reflect.DeepEqual(o.Dice, []string{"entra limpio en main", "choca con el encargo 1 en cart.go"}) {
		t.Fatalf("2 = %+v", o)
	}

	// Clean everywhere; not known yet; and many files.
	limpio := choques.Encargo{Encargo: 3, Clean: true, Turn: 1, Of: 3}
	if o := choquesOut(m, limpio); !reflect.DeepEqual(o.Dice, []string{"entra limpio en main y con los otros 2 listos"}) || !o.ConMain.Limpio || len(o.ConListos) != 0 {
		t.Fatalf("clean = %+v", o)
	}
	sinSaber := choques.Encargo{Encargo: 4, Sin: []choques.Sin{{}, {Encargo: 2, Why: choques.WhyTooMany}}, Turn: 1, Of: 1}
	if o := choquesOut(m, sinSaber); o.ConMain != nil || len(o.Dice) != 2 || !strings.Contains(o.Dice[0], "demasiados archivos") || !strings.Contains(o.Dice[1], "aún se está probando con main") {
		t.Fatalf("not known = %+v", o)
	}
	if got := archivos([]string{"a", "b", "c", "d", "e", "f"}); got != "a, b, c, d y 2 más" {
		t.Fatalf("archivos = %q", got)
	}
}

// The libreta's ready encargos say how each merges, with the order and
// what main brought.
func TestLibretaConChoques(t *testing.T) {
	l := &LibretaOut{Abiertos: []PedidoOut{{Fuente: "ruta", ID: 1}, {Fuente: "encargo", ID: 1}, {Fuente: "encargo", ID: 9}}}
	l.conChoques(mapaDePrueba())
	if l.Abiertos[0].Choques != nil || l.Abiertos[1].Choques == nil || l.Abiertos[2].Choques != nil || l.Abiertos[1].Choques.Turno != "2 de 2" {
		t.Fatalf("lines %+v", l.Abiertos)
	}
	if !reflect.DeepEqual(l.OrdenSugerido, []int64{2, 1}) || l.OrdenNota == "" ||
		!reflect.DeepEqual(l.Avisos, []string{"Main avanzó con el encargo 7: estas ramas listas ya no entran limpias: 1."}) {
		t.Fatalf("libreta %+v", l)
	}
}
