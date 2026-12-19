package ruta

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Comments that are always answered (encargo 177): avisos_esperar is how
// an agent at work hears, without asking again and again, that a person
// commented on its work or that a run of one of its encargos ended. A
// comment it does not answer in time goes to the coding agent
// (agentes.Coder.passComments).

// ComentariosNuevos is what avisos_esperar reads of the comments (the
// store): people's comments on a key's work no agent answered.
type ComentariosNuevos interface {
	ComentariosNuevosPara(ctx context.Context, orgID, keyID, desde int64) ([]store.Comentario, error)
}

const (
	avisosWait    = 300 * time.Second
	avisosMaxWait = 900 * time.Second
)

type avisosIn struct {
	Segundos int   `json:"segundos,omitempty" jsonschema:"cuánto esperar como máximo, hasta 900 (300 si se omite)"`
	Desde    int64 `json:"desde,omitempty" jsonschema:"el último comentario que ya vio (ultimo de la llamada anterior): solo despiertan los más nuevos"`
}

type avisosOut struct {
	// Comentarios are people's comments on the key's work no agent has
	// answered, newer than desde; Ejecuciones the runs of its encargos that
	// ended while it waited.
	Comentarios []ComentarioOut `json:"comentarios"`
	Ejecuciones []Corrida       `json:"ejecuciones,omitempty"`
	// Ultimo is the newest comment seen: pass it as desde next time.
	Ultimo int64  `json:"ultimo"`
	Nota   string `json:"nota"`
}

// addAvisosTool registers avisos_esperar, for any key whose comments can
// be read.
func (s *Server) addAvisosTool(srv herramientas) {
	if _, ok := s.Comentarios.(ComentariosNuevos); !ok {
		return
	}
	addTool(s, srv, &mcp.Tool{Name: "avisos_esperar", Description: "Espera (hasta 900 segundos) a que una persona comente su trabajo (sus encargos o sus entregas) o a que termine una ejecución de uno de sus encargos, y regresa en cuanto pasa. Déjela corriendo mientras trabaja: así se entera sin preguntar. Un comentario que no responda a tiempo se le pasa al agente de código."}, s.avisosEsperar)
}

// avisosEsperar (avisos_esperar) waits for a comment on the key's work
// newer than desde, or for a run of one of its open encargos to end.
func (s *Server) avisosEsperar(ctx context.Context, k store.AgentKey, in avisosIn) (avisosOut, error) {
	cn, ok := s.Comentarios.(ComentariosNuevos)
	if !ok {
		return avisosOut{}, errors.New("los comentarios no están disponibles")
	}
	wait := avisosWait
	if in.Segundos > 0 {
		wait = min(time.Duration(in.Segundos)*time.Second, avisosMaxWait)
	}
	watched := s.corriendo(ctx, k)
	wctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	out := avisosOut{Comentarios: []ComentarioOut{}, Ultimo: in.Desde}
	for {
		list, err := cn.ComentariosNuevosPara(ctx, k.OrgID, k.ID, in.Desde)
		if err != nil {
			return avisosOut{}, err
		}
		for _, c := range list {
			if visible(c, k) {
				out.Comentarios = append(out.Comentarios, comentarioOut(c, k))
			}
			out.Ultimo = max(out.Ultimo, c.ID)
		}
		for id, app := range watched {
			if run, err := s.Plataforma.GetRun(ctx, id); err == nil && finished(run.Status) {
				out.Ejecuciones = append(out.Ejecuciones, corrida(run, app))
				delete(watched, id)
			}
		}
		if len(out.Comentarios) > 0 || len(out.Ejecuciones) > 0 {
			out.Nota = avisosNota(out)
			return out, nil
		}
		select {
		case <-ctx.Done():
			return avisosOut{}, ctx.Err()
		case <-wctx.Done():
			out.Nota = "nada nuevo; vuelva a llamar avisos_esperar (con desde) para seguir esperando"
			return out, nil
		case <-time.After(s.pausaPermiso()):
		}
	}
}

func avisosNota(out avisosOut) string {
	switch {
	case len(out.Comentarios) > 0 && len(out.Ejecuciones) > 0:
		return fmt.Sprintf("%d comentario(s) nuevo(s) y %d ejecución(es) terminada(s); atienda los comentarios y respóndalos con comentario_responder", len(out.Comentarios), len(out.Ejecuciones))
	case len(out.Comentarios) > 0:
		return fmt.Sprintf("%d comentario(s) nuevo(s) sobre su trabajo: atiéndalos y respóndalos con comentario_responder; si no responde a tiempo, pasan al agente de código", len(out.Comentarios))
	}
	return fmt.Sprintf("%d ejecución(es) de sus encargos terminó(aron)", len(out.Ejecuciones))
}

// corriendo are the runs of the key's open encargos that have not ended
// yet, by run, with their app's name.
func (s *Server) corriendo(ctx context.Context, k store.AgentKey) map[int64]string {
	out := map[int64]string{}
	if s.Encargos == nil || s.Plataforma == nil {
		return out
	}
	list, err := s.Encargos.ListEncargos(ctx, k.OrgID, true, 200)
	if err != nil {
		return out
	}
	ramas := map[string]map[string]bool{} // app → its branches
	for _, e := range list {
		if e.KeyID == nil || *e.KeyID != k.ID || e.App == "" || !k.AllowsApp(e.App) {
			continue
		}
		if ramas[e.App] == nil {
			ramas[e.App] = map[string]bool{}
		}
		ramas[e.App][store.RamaDeEncargo(e)] = true
	}
	for name, branches := range ramas {
		app, err := s.Plataforma.GetApp(ctx, name)
		if err != nil {
			continue
		}
		runs, err := s.Plataforma.ListRuns(ctx, app.ID, 30)
		if err != nil {
			continue
		}
		for _, r := range runs {
			if branches[r.Branch] && !finished(r.Status) {
				out[r.ID] = name
			}
		}
	}
	return out
}
