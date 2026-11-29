package ruta

import (
	"context"
	"errors"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Lo aprendido for agents: lecciones_leer reads the lessons of a part (and
// an app), so an agent does not repeat what already went wrong;
// leccion_proponer leaves one a person confirms. An agent's lesson never
// holds by itself. ruta_inicio brings the confirmed ones.

// Lecciones is what the lesson tools need (the store).
type Lecciones interface {
	Lecciones(ctx context.Context, orgID int64, f store.LeccionFiltro) ([]store.Leccion, error)
	NuevaLeccion(ctx context.Context, l store.Leccion) (store.Leccion, error)
}

// LeccionOut is a lesson as agents read it.
type LeccionOut struct {
	ID     int64  `json:"id"`
	Parte  string `json:"parte"`
	App    string `json:"app,omitempty"`
	Cuando string `json:"cuando"`
	Hace   string `json:"hace"`
	Accion string `json:"accion"`
	Estado string `json:"estado"`
	Autor  string `json:"autor"`
	Usos   int    `json:"usos"`
}

func leccionOut(l store.Leccion) LeccionOut {
	return LeccionOut{ID: l.ID, Parte: l.Parte, App: l.App, Cuando: l.Cuando, Hace: l.Hace, Accion: l.Accion, Estado: l.Estado, Autor: l.Autor, Usos: l.Usos}
}

type leccionesIn struct {
	Parte string `json:"parte,omitempty" jsonschema:"construir, desplegar, pruebas, infraestructura, problemas o agentes; vacío para todas"`
	App   string `json:"app,omitempty" jsonschema:"las de esta aplicación y las de todas; vacío para todas"`
}

type leccionesOut struct {
	// Aplican: confirmed by a person, to follow. PorConfirmar: proposed,
	// only to keep in mind.
	Aplican      []LeccionOut `json:"aplican"`
	PorConfirmar []LeccionOut `json:"por_confirmar"`
}

type proponerIn struct {
	Parte  string `json:"parte" jsonschema:"construir, desplegar, pruebas, infraestructura, problemas o agentes"`
	App    string `json:"app,omitempty" jsonschema:"la aplicación, si es de una; vacío para todas"`
	Cuando string `json:"cuando" jsonschema:"cuándo aplica: lo que se ve cuando vuelve a pasar"`
	Hace   string `json:"hace" jsonschema:"qué debe hacer la parte entonces"`
	Accion string `json:"accion,omitempty" jsonschema:"avisar, esperar, recomendar o no-hacerlo (recomendar si se omite)"`
	Origen string `json:"origen,omitempty" jsonschema:"de qué salió: ejecucion, version, diagnostico o agente (agente si se omite)"`
	De     string `json:"de,omitempty" jsonschema:"el número de la ejecución, o app#versión, de donde salió"`
}

func (s *Server) addLeccionTools(srv herramientas, write bool) {
	addTool(s, srv, &mcp.Tool{Name: "lecciones_leer", Description: "Lo aprendido: las lecciones de una parte de rendimiento (y de una aplicación), cada una «cuando pasa esto, hacer aquello». Léalas antes de trabajar en esa parte, para no repetir lo que ya salió mal. Las de «aplican» las confirmó una persona: sígalas, y diga en su entrega cuál usó. Las de «por_confirmar» solo se toman en cuenta."}, s.leccionesLeer)
	if write {
		addTool(s, srv, &mcp.Tool{Name: "leccion_proponer", Description: "Propone una lección que usted aprendió (cuándo aplica y qué hacer entonces), para que una parte de rendimiento no repita un error. Queda por confirmar: una persona la confirma en Lo aprendido, y hasta entonces no se aplica. Nunca incluya secretos. Necesita un cargo abierto."}, s.leccionProponer)
	}
}

// leccionesLeer (lecciones_leer): the confirmed lessons and the proposed
// ones, of a part and an app, without the paused and discarded.
func (s *Server) leccionesLeer(ctx context.Context, k store.AgentKey, in leccionesIn) (leccionesOut, error) {
	out := leccionesOut{Aplican: []LeccionOut{}, PorConfirmar: []LeccionOut{}}
	ls, err := s.Lecciones.Lecciones(ctx, k.OrgID, store.LeccionFiltro{Parte: strings.TrimSpace(in.Parte), App: strings.TrimSpace(in.App)})
	if err != nil {
		return out, err
	}
	for _, l := range ls {
		switch l.Estado {
		case store.LeccionConfirmada:
			out.Aplican = append(out.Aplican, leccionOut(l))
		case store.LeccionPorConfirmar:
			out.PorConfirmar = append(out.PorConfirmar, leccionOut(l))
		}
	}
	return out, nil
}

// leccionProponer (leccion_proponer): a lesson the agent learned, signed by
// its key; it waits for a person's yes on Lo aprendido.
func (s *Server) leccionProponer(ctx context.Context, k store.AgentKey, in proponerIn) (LeccionOut, error) {
	if _, err := s.cargoFor(ctx, k); err != nil {
		return LeccionOut{}, err
	}
	origen := strings.TrimSpace(in.Origen)
	if origen == "" || origen == "persona" {
		origen = "agente"
	}
	l := store.Leccion{OrgID: k.OrgID, Parte: in.Parte, App: in.App, Cuando: in.Cuando, Hace: in.Hace, Accion: in.Accion,
		Origen: origen, OrigenRef: in.De, Autor: k.Name, AutorTipo: store.QuienAgente}
	if msg := store.ValidarLeccion(&l); msg != "" {
		if strings.Contains(msg, "secret") {
			return LeccionOut{}, errSecret
		}
		return LeccionOut{}, errors.New(msg)
	}
	l, err := s.Lecciones.NuevaLeccion(ctx, l)
	if err != nil {
		return LeccionOut{}, err
	}
	return leccionOut(l), nil
}

// leccionesDeInicio are the confirmed lessons ruta_inicio brings, the last
// changed first, at most n.
func (s *Server) leccionesDeInicio(ctx context.Context, k store.AgentKey, n int) ([]LeccionOut, error) {
	ls, err := s.Lecciones.Lecciones(ctx, k.OrgID, store.LeccionFiltro{Estado: store.LeccionConfirmada})
	if err != nil {
		return nil, err
	}
	out := []LeccionOut{}
	for _, l := range ls {
		if len(out) == n {
			break
		}
		out = append(out, leccionOut(l))
	}
	return out, nil
}
