package ruta

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/libreta"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

type informeIn struct {
	Titulos bool   `json:"titulos,omitempty" jsonschema:"solicitar títulos históricos potencialmente privados"`
	App     string `json:"app" jsonschema:"el nombre de la aplicación"`
	Version int64  `json:"version,omitempty" jsonschema:"número de la versión verificada"`
	Mes     string `json:"mes,omitempty" jsonschema:"mes de publicación AAAA-MM en UTC en lugar de versión"`
}

type resumenVersion struct {
	Version         int64 `json:"version"`
	Pedidos         int   `json:"pedidos"`
	Actualizaciones int   `json:"actualizaciones"`
}

type tituloInforme struct {
	Version int64  `json:"version"`
	Titulo  string `json:"titulo"`
}

// Never serialize notebook items. Only explicitly requested titles may accompany counts.
type informeOut struct {
	Titulos []tituloInforme `json:"titulos,omitempty"`
	Parcial bool            `json:"parcial,omitempty"`

	Version         int64            `json:"version,omitempty"`
	Mes             string           `json:"mes,omitempty"`
	Versiones       []resumenVersion `json:"versiones,omitempty"`
	Pedidos         int              `json:"pedidos"`
	Actualizaciones int              `json:"actualizaciones"`
}

func (s *Server) informeLeer(ctx context.Context, k store.AgentKey, in informeIn) (informeOut, error) {
	a, err := s.appFor(ctx, k, in.App)
	if err != nil {
		return informeOut{}, err
	}
	if err := s.permitir(ctx, k, store.PermPlatformRead, a, "", "el informe de cambios"); err != nil {
		return informeOut{}, err
	}
	if in.Version < 0 || (in.Version > 0) == (in.Mes != "") {
		return informeOut{}, errors.New("indique una versión positiva o un mes, solo uno")
	}
	var versions map[int64]*resumenVersion
	if in.Mes != "" {
		month, err := time.Parse("2006-01", in.Mes)
		if err != nil || month.Year() < 1 {
			return informeOut{}, errors.New("indique un mes AAAA-MM")
		}
		rels, err := s.Plataforma.ListReleases(ctx, a.ID, 100)
		if err != nil {
			return informeOut{}, errors.New("no se pudieron consultar las versiones")
		}
		versions = map[int64]*resumenVersion{}
		for _, r := range rels {
			if r.VerifyStatus == store.VerifyPassed && r.RollbackOf == nil && r.CreatedAt.UTC().Format("2006-01") == in.Mes {
				versions[r.Number] = &resumenVersion{Version: r.Number}
			}
		}
	}
	l, err := s.Plataforma.Libreta(ctx, a)
	if err != nil {
		return informeOut{}, errors.New("no se pudo consultar la libreta")
	}
	out := informeOut{Version: in.Version, Mes: in.Mes}
	for _, it := range l.Items {
		if it.Status != libreta.Publicado || it.Release <= 0 || (versions == nil && it.Release != in.Version) || (versions != nil && versions[it.Release] == nil) {
			continue
		}
		out.Pedidos++
		if in.Titulos {
			if len(out.Titulos) >= 100 || it.Title == "" || len([]rune(it.Title)) > 500 {
				out.Parcial = true
			} else {
				out.Titulos = append(out.Titulos, tituloInforme{Version: it.Release, Titulo: it.Title})
			}
		}
		if row := versions[it.Release]; row != nil {
			row.Pedidos++
			if it.Source == libreta.FromRenovate {
				row.Actualizaciones++
			}
		}
		if it.Source == libreta.FromRenovate {
			out.Actualizaciones++
		}
	}
	if out.Pedidos == 0 {
		return informeOut{}, errors.New("la libreta no tiene pedidos publicados para esa versión o mes")
	}
	for _, row := range versions {
		if row.Pedidos > 0 {
			out.Versiones = append(out.Versiones, *row)
		}
	}
	sort.Slice(out.Versiones, func(i, j int) bool { return out.Versiones[i].Version < out.Versiones[j].Version })
	return out, nil
}
