package ruta

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/choques"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// What merging each ready encargo would do (encargo 109), as agents read it
// in encargo_leer, encargo_entregar and app_estado's libreta: whether its
// branch goes into the default branch cleanly, which other ready encargos
// of its app it conflicts with and in which files, and its turn in the
// order to merge them.

// ChoquesOut is what merging a ready encargo would do (decision Ruta 264).
type ChoquesOut struct {
	// Probado: cuándo se probó por última vez contra main, y ContraMain el
	// commit de main contra el que se probó.
	Probado    *time.Time `json:"probado,omitempty"`
	ContraMain string     `json:"contra_main,omitempty"`
	// ConMain: si entra limpio en main y, si no, en qué archivos choca
	// (nil mientras no se sabe).
	ConMain *ConMainOut `json:"con_main,omitempty"`
	// ConListos: los otros encargos listos de la aplicación con los que
	// choca, con su rama y los archivos.
	ConListos []ConListoOut `json:"con_listos"`
	// Turno: su lugar en el orden sugerido para integrar los listos de su
	// aplicación, p. ej. «2 de 4».
	Turno string `json:"turno,omitempty"`
	// OrdenSugerido: los encargos listos de la aplicación en el orden en
	// que conviene integrarlos (en encargo_leer y encargo_entregar).
	OrdenSugerido []int64 `json:"orden_sugerido,omitempty"`
	// Dice: lo mismo en las líneas que ve la persona en la fila: «entra
	// limpio en main y con los otros 2 listos», «choca con el encargo 86
	// en web/a.ts», «choca con main en api/b.go: hay que actualizar la
	// rama», o qué falta saber.
	Dice []string `json:"dice"`
	// Aviso: lo que el agente del encargo debería hacer sin que se lo
	// pidan (actualizar su rama), si algo.
	Aviso string `json:"aviso,omitempty"`
	// AlIntegrarloActualizar: los encargos listos que habrá que actualizar
	// (traer main a su rama) una vez integrado este.
	AlIntegrarloActualizar []int64 `json:"al_integrarlo_actualizar,omitempty"`
}

// ConMainOut is whether a ready encargo's branch goes into main cleanly.
type ConMainOut struct {
	Limpio   bool     `json:"limpio"`
	Archivos []string `json:"archivos,omitempty"`
	// Desde: los encargos integrados desde entonces que trajeron el choque.
	Desde []int64 `json:"desde,omitempty"`
}

// ConListoOut is another ready encargo it conflicts with.
type ConListoOut struct {
	Encargo  int64    `json:"encargo"`
	Rama     string   `json:"rama"`
	Archivos []string `json:"archivos"`
}

// choquesMaxFiles is how many files a line names; the rest are counted.
const choquesMaxFiles = 4

// choquesOut is one encargo of the map in the agents' words.
func choquesOut(m choques.Mapa, c choques.Encargo) *ChoquesOut {
	out := &ChoquesOut{Dice: []string{}, ConListos: []ConListoOut{}, Probado: m.Probado}
	if len(m.MainSHA) >= 7 {
		out.ContraMain = m.MainSHA[:7]
	}
	if c.Of > 0 {
		out.Turno = fmt.Sprintf("%d de %d", c.Turn, c.Of)
	}
	mainKnown := true
	for _, s := range c.Sin {
		if s.Encargo == 0 {
			mainKnown = false
		}
	}
	if mainKnown {
		out.ConMain = &ConMainOut{Limpio: len(c.Main) == 0, Archivos: c.Main, Desde: c.Desde}
	}
	for _, o := range c.Con {
		out.ConListos = append(out.ConListos, ConListoOut{Encargo: o.Encargo, Rama: o.Branch, Archivos: o.Files})
		out.AlIntegrarloActualizar = append(out.AlIntegrarloActualizar, o.Encargo)
	}
	if c.Clean {
		if c.Of > 1 {
			out.Dice = append(out.Dice, fmt.Sprintf("entra limpio en main y con los otros %d listos", c.Of-1))
		} else {
			out.Dice = append(out.Dice, "entra limpio en main")
		}
		return out
	}
	switch {
	case len(c.Main) > 0 && c.EnCola:
		// The queue makes the merge, and asks if it cannot (encargo 184).
		out.Dice = append(out.Dice, fmt.Sprintf("choca con main en %s: está en la cola de integración, que lo atiende; no traiga main por su cuenta", archivos(c.Main)))
	case len(c.Main) > 0:
		line := fmt.Sprintf("choca con main en %s: hay que actualizar la rama", archivos(c.Main))
		if len(c.Desde) > 0 {
			line += fmt.Sprintf(" (main avanzó con el encargo %d)", c.Desde[0])
		}
		out.Dice = append(out.Dice, line)
		out.Aviso = fmt.Sprintf("Su rama %s choca con main en %s. Actualícela sin esperar a que se lo pidan: traiga main a su rama, resuelva el choque, vuelva a correr sus pruebas y empújela.", c.Branch, archivos(c.Main))
		if c.Pedido != nil {
			out.Aviso += " La persona ya se lo pidió en un comentario: respóndalo al terminar."
		}
	case mainKnown:
		out.Dice = append(out.Dice, "entra limpio en main")
	}
	for _, o := range c.Con {
		out.Dice = append(out.Dice, fmt.Sprintf("choca con el encargo %d en %s", o.Encargo, archivos(o.Files)))
	}
	if len(c.Despues) > 0 {
		ns := make([]string, len(c.Despues))
		for i, n := range c.Despues {
			ns[i] = fmt.Sprint(n)
		}
		out.Dice = append(out.Dice, "actualizar después del "+strings.Join(ns, ", "))
	}
	var calculando []string
	for _, s := range c.Sin {
		con := "main"
		if s.Encargo != 0 {
			con = fmt.Sprintf("el encargo %d", s.Encargo)
		}
		switch s.Why {
		case "":
			calculando = append(calculando, con)
		case choques.WhyTooMany:
			out.Dice = append(out.Dice, fmt.Sprintf("con %s no se probó: tocan demasiados archivos en común", con))
		case choques.WhyUnrelated:
			out.Dice = append(out.Dice, fmt.Sprintf("con %s no se probó: no tienen historia en común", con))
		default:
			out.Dice = append(out.Dice, fmt.Sprintf("con %s no se pudo probar (%s)", con, s.Why))
		}
	}
	if len(calculando) > 0 {
		out.Dice = append(out.Dice, "aún se está probando con "+strings.Join(calculando, ", ")+"; vuelva a leerlo en un momento")
	}
	return out
}

// archivos names a conflict's files, the first few.
func archivos(files []string) string {
	if len(files) <= choquesMaxFiles {
		return strings.Join(files, ", ")
	}
	return fmt.Sprintf("%s y %d más", strings.Join(files[:choquesMaxFiles], ", "), len(files)-choquesMaxFiles)
}

// choquesDe is what merging a delivered encargo would do, or nil when it
// is not delivered, has no app, or it is not known (the platform is not
// here, or the forja did not answer: the encargo still reads).
func (s *Server) choquesDe(ctx context.Context, k store.AgentKey, e store.Encargo) *ChoquesOut {
	if s.Plataforma == nil || e.Status != store.EncargoDelivered || e.App == "" || !k.AllowsApp(e.App) {
		return nil
	}
	a, err := s.Plataforma.GetApp(ctx, e.App)
	if err != nil || a.OrgID != e.OrgID {
		return nil
	}
	m, err := s.Plataforma.Choques(ctx, a)
	if err != nil {
		s.Log.Warn("encargo: conflicts", "encargo", e.ID, "app", a.Name, "err", err)
		return nil
	}
	c, ok := m.Of(e.ID)
	if !ok {
		return nil
	}
	out := choquesOut(m, c)
	out.OrdenSugerido = m.Order()
	return out
}

// conChoques adds to the libreta's ready encargos what merging each would
// do, and the order to merge them.
func (l *LibretaOut) conChoques(m choques.Mapa) {
	if l == nil || len(m.Encargos) == 0 {
		return
	}
	for i, p := range l.Abiertos {
		if p.Fuente != "encargo" {
			continue
		}
		if c, ok := m.Of(p.ID); ok {
			l.Abiertos[i].Choques = choquesOut(m, c)
		}
	}
	l.OrdenSugerido = m.Order()
	if len(m.Encargos) > 1 {
		l.OrdenNota = "Integre los encargos listos en este orden: primero los que entran limpios y chocan con menos. Al integrar uno, los que chocaban con él tendrán que actualizarse. Solo se ven los choques de texto: uno que no lo es, como la huella de una prueba, sale al correr las pruebas sobre main ya mezclado."
	}
	for _, a := range m.Avances {
		ns := make([]string, len(a.Ramas))
		for i, n := range a.Ramas {
			ns[i] = fmt.Sprint(n)
		}
		l.Avisos = append(l.Avisos, fmt.Sprintf("Main avanzó con el encargo %d: estas ramas listas ya no entran limpias: %s.", a.Encargo, strings.Join(ns, ", ")))
	}
}
