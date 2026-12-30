package main

import (
	"cmp"
	"context"
	"log/slog"
	"net/http"
	"os"

	"github.com/rendimiento-ai/rendimiento/internal/actualizar"
	"github.com/rendimiento-ai/rendimiento/internal/agentes"
	"github.com/rendimiento-ai/rendimiento/internal/api"
	"github.com/rendimiento-ai/rendimiento/internal/espejos"
	"github.com/rendimiento-ai/rendimiento/internal/externos"
	gh "github.com/rendimiento-ai/rendimiento/internal/github"
	"github.com/rendimiento-ai/rendimiento/internal/imagen"
	"github.com/rendimiento-ai/rendimiento/internal/osv"
	"github.com/rendimiento-ai/rendimiento/internal/senales"
	"github.com/rendimiento-ai/rendimiento/internal/store"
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

// avisosOSV is where the dependency updates' reports and the security
// review look up advisories (OSV, encargos 143 and 167), or nil when off
// (OSV_URL=off). In the mode «nothing external», an OSV_URL outside is
// refused and the mirror at home answers instead (encargo 169): the dumps
// people upload, with the same API and no connection outside; an ecosystem
// with no dump is said not looked at, never clean. OSV_URL=espejo asks for
// the mirror at home with the mode off too, and OSV_URL may also be a
// mirror of its own inside.
func avisosOSV(ctx context.Context, g *externos.Guardia, st osv.EspejoStore) agentes.Avisador {
	url := env("OSV_URL", osv.API)
	switch {
	case url == "off":
		return nil
	case url == osv.EspejoURL && st != nil:
		return osv.EnCasa(&osv.Espejo{Store: st})
	}
	if usar(ctx, g, "avisos", url, "OSV_URL") == "" {
		if st == nil {
			return nil
		}
		return osv.EnCasa(&osv.Espejo{Store: st})
	}
	return &osv.Client{URL: url}
}

// imagenBase is how the platform asks whether a base image was published
// for an architecture before it builds from it (Ruta 204): the image's
// mirror when there is one, else its registry. In the mode «nothing
// external» only a mirror or a registry of this installation is asked; an
// image outside is not looked at, and its build starts as it is.
func imagenBase(g *externos.Guardia, insecure bool, e espejos.Espejos) func(ctx context.Context, image, arch string) (bool, error) {
	l := imagen.Nuevo(insecure)
	l.Espejos = e.Imagenes
	if g.Activa() {
		l.Permite = func(ctx context.Context, address string) error {
			if r := g.Revisar(ctx, "imagenes-base", address, "ESPEJO_IMAGENES"); r != nil {
				return r
			}
			return nil
		}
	}
	return l.Tiene
}

// clienteDeEspejos is what the Environment page checks the mirrors with. In
// the mode «nothing external» it asks nothing outside, wherever a mirror's
// answer points.
func clienteDeEspejos(g *externos.Guardia) *http.Client {
	if !g.Activa() {
		return &http.Client{}
	}
	return &http.Client{Transport: soloEnCasa{g}}
}

type soloEnCasa struct{ g *externos.Guardia }

func (s soloEnCasa) RoundTrip(r *http.Request) (*http.Response, error) {
	if no := s.g.Revisar(r.Context(), "espejos", r.URL.String(), "ESPEJO_*"); no != nil {
		return nil, no
	}
	return http.DefaultTransport.RoundTrip(r)
}

// avisosEnCasa says whether the advisories come from the mirror at home.
func avisosEnCasa(a agentes.Avisador) bool {
	c, ok := a.(*osv.Client)
	return ok && c != nil && c.Casa
}

// cerrarVolcadoViejo closes the Problems page's warning of an old dump of
// the mirror once it no longer holds (encargo 207).
func cerrarVolcadoViejo(st *store.Store, log *slog.Logger) func(ctx context.Context, porque string) {
	return func(ctx context.Context, porque string) {
		if _, err := st.ResolveProblems(ctx, store.ProblemMatch{Message: osv.MsgVolcadoViejo}, porque); err != nil {
			log.Warn("osv mirror: closing the warning of an old dump", "err", err)
		}
	}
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
