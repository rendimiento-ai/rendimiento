package ruta

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- seguridad_sugerir (encargo 170, Seguridad 5) ----
//
// Any agent may suggest, with a cargo, an update for a vulnerability: which
// package (or runtime), which versions are affected, to what, in which
// apps, why and how urgently. It is a suggestion, not an order: the
// platform crosses it with what each app runs, marks the apps it affects,
// and a person decides from the security page. Each app the agent names
// needs its permission to see the platform; with none named, every app that
// runs it is marked and the agent learns only how many.

// SugerenciaSeguridad is what an agent suggests.
type SugerenciaSeguridad struct {
	Aviso       string
	Ecosistema  string
	Paquete     string
	Afectadas   string
	ActualizarA string
	Apps        []string
	Razon       string
	Urgencia    string
}

// Sugeridor keeps an agent's suggestion, crossed with what the apps run
// (agentes.Seguridad).
type Sugeridor interface {
	SugerirSeguridad(ctx context.Context, org int64, s SugerenciaSeguridad, quien string) (store.SegAviso, error)
}

type sugerirIn struct {
	Ecosistema  string   `json:"ecosistema" jsonschema:"npm, PyPI, Go, crates.io, o runtime para un lenguaje o imagen (java, python, node, golang, ruby, php, postgres)"`
	Paquete     string   `json:"paquete" jsonschema:"el paquete (log4j-core, lodash) o, con runtime, el lenguaje (java)"`
	Afectadas   string   `json:"afectadas,omitempty" jsonschema:"las versiones afectadas: 10 (esa y sus parches), <2.17.1, >=1.4,<1.4.9; vacío: todas"`
	ActualizarA string   `json:"actualizar_a,omitempty" jsonschema:"a qué versión actualizar (2.17.1, 21)"`
	Apps        []string `json:"apps,omitempty" jsonschema:"en qué aplicaciones; vacío: en todas las que lo corran"`
	Razon       string   `json:"razon" jsonschema:"por qué: el aviso (CVE, GHSA), qué permite y de dónde lo sabe"`
	Urgencia    string   `json:"urgencia,omitempty" jsonschema:"critica, alta, media o baja"`
	Aviso       string   `json:"aviso,omitempty" jsonschema:"el identificador del aviso, si hay uno (CVE-2021-44228, GHSA-...)"`
}

// SugerenciaOut is what the platform made of a suggestion.
type SugerenciaOut struct {
	ID       int64  `json:"id"`
	Aviso    string `json:"aviso"`
	Estado   string `json:"estado"`
	Gravedad string `json:"gravedad"`
	// Afectadas is how many apps run it in the affected versions; Apps the
	// ones among those you named, with the version each runs.
	Afectadas int         `json:"afectadas"`
	Apps      []AppSegOut `json:"apps"`
	Nota      string      `json:"nota"`
}

// AppSegOut is an app a suggestion affects.
type AppSegOut struct {
	App     string `json:"app"`
	Version string `json:"version"`
	Estado  string `json:"estado"`
}

func (s *Server) addSeguridadTools(srv herramientas) {
	if s.Seguridad == nil {
		return
	}
	addTool(s, srv, &mcp.Tool{Name: "seguridad_sugerir", Description: "Sugiere una actualización por una vulnerabilidad: qué paquete (o lenguaje, con ecosistema runtime), qué versiones están afectadas, a qué actualizar, en qué aplicaciones, por qué y con qué urgencia. Es una sugerencia, no una orden: la plataforma la cruza con lo que corre cada app, marca las afectadas con el costo de arreglarlas todas, y una persona decide en la página de seguridad. Necesita un cargo abierto, y permiso para ver la plataforma en cada app que nombre."}, s.seguridadSugerir)
}

func (s *Server) seguridadSugerir(ctx context.Context, k store.AgentKey, in sugerirIn) (SugerenciaOut, error) {
	if _, err := s.cargoFor(ctx, k); err != nil {
		return SugerenciaOut{}, err
	}
	in.Ecosistema, in.Paquete, in.Razon = strings.TrimSpace(in.Ecosistema), strings.TrimSpace(in.Paquete), strings.TrimSpace(in.Razon)
	if in.Ecosistema == "" || in.Paquete == "" || in.Razon == "" {
		return SugerenciaOut{}, errors.New("faltan el ecosistema, el paquete o la razón")
	}
	if LooksSecret(in.Razon) || LooksSecret(in.Aviso) {
		return SugerenciaOut{}, errSecret
	}
	nombradas := map[string]bool{}
	var apps []string
	for _, n := range in.Apps {
		a, err := s.appFor(ctx, k, n)
		if err != nil {
			return SugerenciaOut{}, err
		}
		if err := s.permitir(ctx, k, store.PermPlatformRead, a, "seguridad:"+in.Paquete, "cruzar la sugerencia sobre "+in.Paquete+" con lo que corre"); err != nil {
			return SugerenciaOut{}, err
		}
		if !nombradas[a.Name] {
			nombradas[a.Name] = true
			apps = append(apps, a.Name)
		}
	}
	a, err := s.Seguridad.SugerirSeguridad(ctx, k.OrgID, SugerenciaSeguridad{Aviso: in.Aviso, Ecosistema: in.Ecosistema, Paquete: in.Paquete,
		Afectadas: in.Afectadas, ActualizarA: in.ActualizarA, Apps: apps, Razon: in.Razon, Urgencia: in.Urgencia}, k.Name)
	if err != nil {
		return SugerenciaOut{}, err
	}
	out := SugerenciaOut{ID: a.ID, Aviso: a.Aviso, Estado: a.Estado, Gravedad: a.Gravedad, Afectadas: len(a.Apps), Apps: []AppSegOut{}}
	for _, x := range a.Apps {
		if nombradas[x.App] {
			out.Apps = append(out.Apps, AppSegOut{App: x.App, Version: x.Version, Estado: x.Estado})
		}
	}
	switch {
	case len(a.Apps) == 0:
		out.Nota = "ninguna aplicación corre esa versión según lo que la plataforma leyó de su rama principal: no se marcó ninguna"
	case a.Estado == store.SegDescartado:
		out.Nota = "una persona ya descartó este aviso"
	default:
		out.Nota = fmt.Sprintf("se marcaron %d aplicaciones afectadas; una persona decide en la página de seguridad si manda un agente a arreglarlas", len(a.Apps))
	}
	return out, nil
}
