package main

import (
	"cmp"
	"context"
	"log/slog"
	"os"

	"github.com/rendimiento-ai/rendimiento/internal/actualizar"
	"github.com/rendimiento-ai/rendimiento/internal/agentes"
	"github.com/rendimiento-ai/rendimiento/internal/api"
	"github.com/rendimiento-ai/rendimiento/internal/externos"
	gh "github.com/rendimiento-ai/rendimiento/internal/github"
	"github.com/rendimiento-ai/rendimiento/internal/osv"
	"github.com/rendimiento-ai/rendimiento/internal/senales"
)

// nadaExterno is the mode «nothing external» (NADA_EXTERNO=1, encargo 111,
// decision 269) for this process: the Guardia every dependency asks before
// it is set up, and the same as a func for the parts that ask on each use
// (the AI gateway, the forjas connected, the keys changed on the
// Environment page). Off, it refuses nothing.
func nadaExterno(log *slog.Logger) (*externos.Guardia, func(ctx context.Context, id, address, variable string) error) {
	g := &externos.Guardia{On: externos.NadaExterno(os.Getenv("NADA_EXTERNO")), Log: log.With("component", "nada-externo")}
	if g.Activa() {
		log.Info("NADA_EXTERNO=1: rendimiento uses nothing outside; each refusal is logged once and shown on the Environment page (What leaves here)")
	}
	fuera := func(ctx context.Context, id, address, variable string) error {
		if r := g.Revisar(ctx, id, address, variable); r != nil {
			return r
		}
		return nil
	}
	return g, fuera
}

// usar is address when the mode «nothing external» lets the platform use
// it, and "" when it refuses it (which it logs): the dependency stays off.
func usar(ctx context.Context, g *externos.Guardia, id, address, variable string) string {
	if g.Rechaza(ctx, id, address, variable) {
		return ""
	}
	return address
}

// avisosOSV is where the dependency updates' reports look up security
// advisories (OSV, encargo 143), or nil when the mode «nothing external»
// refuses it: OSV_URL may be a mirror inside, and OSV_URL=off turns it off.
func avisosOSV(ctx context.Context, g *externos.Guardia) agentes.Avisador {
	url := env("OSV_URL", osv.API)
	if url == "off" || usar(ctx, g, "avisos", url, "OSV_URL") == "" {
		return nil
	}
	return &osv.Client{URL: url}
}

// nadaSinSenalesNiVersiones turns off, in the mode «nothing external», the
// signs of life and the look for new versions when they would go outside:
// SENALES_URL (rendimiento.ai by default) and GITHUB_API_URL (GitHub's,
// unless a mirror inside is set). It says whether the signs of life were
// turned off, so the answers to comments are not asked for either.
func nadaSinSenalesNiVersiones(ctx context.Context, g *externos.Guardia, srv *api.Server) (senalesFuera bool) {
	if srv.Senales != nil && g.Rechaza(ctx, "senales", cmp.Or(srv.Senales.URL, senales.URL), "SENALES_URL") {
		srv.Senales.Off, senalesFuera = true, true
	}
	versiones := env("GITHUB_API_URL", gh.APIBase)
	if !g.Rechaza(ctx, "versiones", versiones, "GITHUB_API_URL") {
		srv.Publicadas = &actualizar.Consultor{API: env("GITHUB_API_URL", "")}
	}
	return senalesFuera
}
