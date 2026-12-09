package ruta

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- Retenciones (encargo 143, Renovate 4) ----
//
// Agents read an app's retentions in app_estado: before reverting or
// pinning a dependency, they see whether it is held and why. With a cargo
// and the effects permission (it opens a branch in the app's repository),
// retencion_dejar holds an update back with its reason and
// retencion_levantar lifts one.

// Retenedor is what the platform does with retentions; a Plataforma
// without it shows none.
type Retenedor interface {
	Retenciones(ctx context.Context, appID int64, lifted bool) ([]store.Retencion, error)
	Retener(ctx context.Context, app *store.App, r store.Retencion) (store.RetencionHecha, error)
	LevantarRetencion(ctx context.Context, app *store.App, id int64, who, why string) (store.RetencionHecha, error)
}

// RetencionOut is a retention as agents see it.
type RetencionOut struct {
	ID          int64  `json:"id"`
	Dependencia string `json:"dependencia"`
	// Permitidas: las versiones que Renovate todavía puede proponer.
	Permitidas string `json:"permitidas"`
	Retenida   string `json:"retenida,omitempty"`
	// Decision: esperar o no_tomar.
	Decision  string `json:"decision"`
	Razon     string `json:"razon"`
	Evidencia string `json:"evidencia,omitempty"`
	Ejecucion int64  `json:"ejecucion,omitempty"`
	// Revisar: cuándo se vuelve a ver (aviso, fecha o version).
	Revisar string `json:"revisar"`
	Fecha   string `json:"fecha,omitempty"`
	Version string `json:"version,omitempty"`
	Quien   string `json:"quien"`
	Cuando  string `json:"cuando"`
	// Rama: la que escribe su regla en la configuración de Renovate.
	Rama string `json:"rama,omitempty"`
	// Enlace y Nota: al dejarla o levantarla, la rama para integrar, o qué
	// hacer a mano.
	Enlace string `json:"enlace,omitempty"`
	Nota   string `json:"nota,omitempty"`
}

func retencionOut(r store.Retencion) RetencionOut {
	o := RetencionOut{ID: r.ID, Dependencia: r.Dependencia, Permitidas: r.Permitidas, Retenida: r.Retenida, Decision: r.Decision, Razon: r.Razon,
		Evidencia: r.Evidencia, Revisar: r.Revisar, Version: r.RevisarVersion, Quien: r.Quien, Cuando: r.CreatedAt.Format(time.DateOnly), Rama: r.Rama}
	if r.RunID != nil {
		o.Ejecucion = *r.RunID
	}
	if r.RevisarFecha != nil {
		o.Fecha = r.RevisarFecha.Format(time.DateOnly)
	}
	if !r.Viva() {
		o.Rama = r.RamaLevantar
	}
	return o
}

// retencionesDe are an app's live retentions, for app_estado (nil when the
// platform keeps none).
func (s *Server) retencionesDe(ctx context.Context, a *store.App) []RetencionOut {
	rt, ok := s.Plataforma.(Retenedor)
	if !ok {
		return nil
	}
	list, err := rt.Retenciones(ctx, a.ID, false)
	if err != nil {
		s.Log.Warn("app_estado: retentions", "app", a.Name, "err", err)
		return nil
	}
	out := []RetencionOut{}
	for _, r := range list {
		out = append(out, retencionOut(r))
	}
	return out
}

type retenerIn struct {
	App            string `json:"app" jsonschema:"el nombre de la aplicación"`
	Dependencia    string `json:"dependencia" jsonschema:"el nombre de la dependencia como lo ve Renovate (pandas, @types/node, golang.org/x/net)"`
	Permitidas     string `json:"permitidas" jsonschema:"las versiones que Renovate todavía puede proponer, como su allowedVersions (<3, 2.x)"`
	Retenida       string `json:"retenida,omitempty" jsonschema:"la versión que se retiene (3.0.0), si hay una"`
	Decision       string `json:"decision" jsonschema:"esperar (se toma después) o no_tomar"`
	Razon          string `json:"razon" jsonschema:"por qué: qué rompe o qué costaría, en una o dos oraciones"`
	Evidencia      string `json:"evidencia,omitempty" jsonschema:"lo que lo muestra: la línea del registro, la ejecución, el aviso"`
	Ejecucion      int64  `json:"ejecucion,omitempty" jsonschema:"la ejecución que lo muestra, si hay una"`
	Revisar        string `json:"revisar,omitempty" jsonschema:"cuándo se vuelve a ver: aviso (un aviso de seguridad sobre la versión que se queda; el de siempre), fecha o version"`
	RevisarFecha   string `json:"revisar_fecha,omitempty" jsonschema:"con revisar fecha: el día, como 2027-03-01"`
	RevisarVersion string `json:"revisar_version,omitempty" jsonschema:"con revisar version: la versión que diga corregirlo"`
}

type levantarIn struct {
	App   string `json:"app" jsonschema:"el nombre de la aplicación"`
	ID    int64  `json:"id" jsonschema:"el número de la retención (app_estado las muestra)"`
	Razon string `json:"razon" jsonschema:"por qué se levanta: qué cambió"`
}

// addRetencionesTools registers retencion_dejar and retencion_levantar for
// keys that write, when the platform keeps retentions.
func (s *Server) addRetencionesTools(srv herramientas) {
	if _, ok := s.Plataforma.(Retenedor); !ok {
		return
	}
	addTool(s, srv, &mcp.Tool{Name: "retencion_dejar", Description: "Retiene una actualización de una dependencia que la app decidió esperar o no tomar, con su porqué: rendimiento la guarda y abre una rama que pone su regla en la configuración de Renovate (para que deje de proponerla); dé el enlace a la persona para que la integre. Úsela en vez de revertir o fijar la versión en la rama principal. Necesita un cargo abierto, y la persona da permiso (una acción con efecto)."}, s.retencionDejar)
	addTool(s, srv, &mcp.Tool{Name: "retencion_levantar", Description: "Levanta una retención (cuando se arregló lo que la detenía, o ya no aplica): rendimiento abre la rama que quita su regla de la configuración de Renovate; dé el enlace a la persona. Necesita un cargo abierto, y la persona da permiso (una acción con efecto)."}, s.retencionLevantar)
}

func (s *Server) retencionDejar(ctx context.Context, k store.AgentKey, in retenerIn) (RetencionOut, error) {
	if _, err := s.cargoFor(ctx, k); err != nil {
		return RetencionOut{}, err
	}
	a, err := s.appFor(ctx, k, in.App)
	if err != nil {
		return RetencionOut{}, err
	}
	dep := strings.TrimSpace(in.Dependencia)
	if dep == "" {
		return RetencionOut{}, errors.New("falta la dependencia")
	}
	if err := s.permitir(ctx, k, store.PermEffects, a, "retener:"+dep, "retener "+dep+" (abre una rama con su regla de Renovate)"); err != nil {
		return RetencionOut{}, err
	}
	r := store.Retencion{Dependencia: dep, Permitidas: in.Permitidas, Retenida: in.Retenida, Decision: in.Decision, Razon: in.Razon,
		Evidencia: in.Evidencia, Revisar: strings.TrimSpace(in.Revisar), RevisarVersion: in.RevisarVersion, Quien: k.Name}
	if in.Ejecucion > 0 {
		id := in.Ejecucion
		r.RunID = &id
	}
	if r.Revisar == store.RevisarFecha {
		t, err := time.Parse(time.DateOnly, strings.TrimSpace(in.RevisarFecha))
		if err != nil {
			return RetencionOut{}, errors.New("revisar_fecha debe ser un día como 2027-03-01")
		}
		r.RevisarFecha = &t
	}
	done, err := s.Plataforma.(Retenedor).Retener(ctx, a, r)
	if errors.Is(err, store.ErrRetencionViva) {
		return RetencionOut{}, fmt.Errorf("%s ya está retenida en %s: levante esa retención primero (retencion_levantar)", dep, a.Name)
	}
	if err != nil {
		return RetencionOut{}, err
	}
	o := retencionOut(done.Retencion)
	o.Enlace, o.Nota = done.Enlace, done.Nota
	return o, nil
}

func (s *Server) retencionLevantar(ctx context.Context, k store.AgentKey, in levantarIn) (RetencionOut, error) {
	if _, err := s.cargoFor(ctx, k); err != nil {
		return RetencionOut{}, err
	}
	a, err := s.appFor(ctx, k, in.App)
	if err != nil {
		return RetencionOut{}, err
	}
	if strings.TrimSpace(in.Razon) == "" {
		return RetencionOut{}, errors.New("diga por qué se levanta")
	}
	if err := s.permitir(ctx, k, store.PermEffects, a, fmt.Sprintf("levantar:%d", in.ID), fmt.Sprintf("levantar la retención %d (abre una rama que quita su regla de Renovate)", in.ID)); err != nil {
		return RetencionOut{}, err
	}
	done, err := s.Plataforma.(Retenedor).LevantarRetencion(ctx, a, in.ID, k.Name, in.Razon)
	if errors.Is(err, store.ErrNotFound) {
		return RetencionOut{}, fmt.Errorf("%s no tiene una retención viva con el número %d", a.Name, in.ID)
	}
	if err != nil {
		return RetencionOut{}, err
	}
	o := retencionOut(done.Retencion)
	o.Enlace, o.Nota = done.Enlace, done.Nota
	return o, nil
}
