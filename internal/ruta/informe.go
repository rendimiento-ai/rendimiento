package ruta

import (
	"context"
	"errors"

	"github.com/rendimiento-ai/rendimiento/internal/libreta"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

type informeIn struct {
	App     string `json:"app" jsonschema:"el nombre de la aplicación"`
	Version int64  `json:"version" jsonschema:"número de la versión verificada"`
}

// Only counts leave the notebook. Do not serialize the underlying items:
// titles, branch names and links may contain private information.
type informeOut struct {
	Version         int64 `json:"version"`
	Pedidos         int   `json:"pedidos"`
	Actualizaciones int   `json:"actualizaciones"`
}

func (s *Server) informeLeer(ctx context.Context, k store.AgentKey, in informeIn) (informeOut, error) {
	a, err := s.appFor(ctx, k, in.App)
	if err != nil {
		return informeOut{}, err
	}
	if err := s.permitir(ctx, k, store.PermPlatformRead, a, "", "el informe de cambios"); err != nil {
		return informeOut{}, err
	}
	if in.Version <= 0 {
		return informeOut{}, errors.New("indique una versión positiva")
	}
	l, err := s.Plataforma.Libreta(ctx, a)
	if err != nil {
		return informeOut{}, errors.New("no se pudo consultar la libreta")
	}
	out := informeOut{Version: in.Version}
	for _, it := range l.Items {
		if it.Status != libreta.Publicado || it.Release != in.Version {
			continue
		}
		out.Pedidos++
		if it.Source == libreta.FromRenovate {
			out.Actualizaciones++
		}
	}
	if out.Pedidos == 0 {
		return informeOut{}, errors.New("la libreta no tiene pedidos publicados para esa versión")
	}
	return out, nil
}
