package ruta

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Pasos a pedido (encargo 173, decisión 306): paso_pedir runs a step that
// waits (for its rung, or on request) on a branch's run, and with lista
// climbs the branch to «Lista para integrar» without an approval. Both have
// effects (they run code on the cluster) and need the person's permission;
// climbing is its own action, so a permission to run a step never climbs.

// Pedidor is what the platform does with steps on request; a Plataforma
// without it has no paso_pedir.
type Pedidor interface {
	PedirPaso(ctx context.Context, runID int64, paso, por string) (*store.Run, error)
	ListaRama(ctx context.Context, runID int64, por string) (bool, error)
}

type pasoPedirIn struct {
	Ejecucion int64  `json:"ejecucion" jsonschema:"el número de la ejecución, de una rama (no de la principal)"`
	Paso      string `json:"paso,omitempty" jsonschema:"el paso que espera y quiere correr ahora, p. ej. web:e2e (con los pasos que espera y necesita)"`
	Lista     bool   `json:"lista,omitempty" jsonschema:"true para subir la rama a «Lista para integrar» sin aprobación: corre todo lo que la esperaba, y la persona da un permiso aparte"`
}

// addPedidosTools registers paso_pedir for keys that write, when the
// platform runs steps on request.
func (s *Server) addPedidosTools(srv herramientas) {
	if _, ok := s.Plataforma.(Pedidor); !ok {
		return
	}
	addTool(s, srv, &mcp.Tool{Name: "paso_pedir", Description: "Corre ahora un paso que espera en una ejecución de una rama que pasó: uno «a pedido» (mode: manual) o uno que espera un peldaño más alto. La ejecución vuelve a la cola en el mismo commit y corre solo ese paso (y los que espera y necesita); lo que pasó se conserva. Con lista: true sube la rama a «Lista para integrar» sin aprobación, y corre todo lo que la esperaba. No en la rama principal. Necesita un cargo abierto, y la persona da permiso (una acción con efecto); subir de peldaño es un permiso aparte."}, s.pasoPedir)
}

func (s *Server) pasoPedir(ctx context.Context, k store.AgentKey, in pasoPedirIn) (Corrida, error) {
	if _, err := s.cargoFor(ctx, k); err != nil {
		return Corrida{}, err
	}
	r, a, err := s.runFor(ctx, k, in.Ejecucion)
	if err != nil {
		return Corrida{}, err
	}
	if r.Deploy {
		return Corrida{}, fmt.Errorf("la ejecución %d es de la rama principal de %s: ahí no se piden pasos, y desplegar lo hace una persona", in.Ejecucion, a.Name)
	}
	paso := strings.TrimSpace(in.Paso)
	if paso == "" && !in.Lista {
		return Corrida{}, fmt.Errorf("diga el paso que quiere correr (paso), o lista: true para subir la rama a «Lista para integrar»")
	}
	p := s.Plataforma.(Pedidor)
	if in.Lista {
		if err := s.permitir(ctx, k, store.PermEffects, a, fmt.Sprintf("lista:%d", in.Ejecucion),
			fmt.Sprintf("subir la rama %s a «Lista para integrar» sin aprobación (corre lo que la esperaba)", r.Branch)); err != nil {
			return Corrida{}, err
		}
		if _, err := p.ListaRama(ctx, in.Ejecucion, k.Name); err != nil {
			return Corrida{}, err
		}
	}
	if paso != "" {
		if err := s.permitir(ctx, k, store.PermEffects, a, fmt.Sprintf("paso:%d:%s", in.Ejecucion, paso),
			fmt.Sprintf("correr ahora el paso %s de la ejecución %d (rama %s)", paso, in.Ejecucion, r.Branch)); err != nil {
			return Corrida{}, err
		}
		if _, err := p.PedirPaso(ctx, in.Ejecucion, paso, k.Name); err != nil {
			return Corrida{}, err
		}
	}
	if r, err = s.Plataforma.GetRun(ctx, in.Ejecucion); err != nil {
		return Corrida{}, err
	}
	return corrida(r, a.Name), nil
}
