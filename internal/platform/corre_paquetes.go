package platform

import (
	"context"
	"errors"
	"slices"
	"sort"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/osv"
	"github.com/rendimiento-ai/rendimiento/internal/revision"
)

// ---- the systemd services' packages on servers of one's own (pendiente 348) ----
//
// «What runs there» shows each server's systemd services with the system
// package they run from and its version. On a system OSV knows (Debian,
// Ubuntu) each package is looked up by its source package, as OSV names
// them, and its advisories ask for attention as an image's do. On another
// system the page says the packages were not looked up, so a server that
// shows no advisory never reads as checked when it was not.

// Motivos a package was not looked up, besides an image's.
const (
	// MotivoSinVolcado: the mirror at home has no dump of the system's
	// ecosystem (it takes the lockfiles' ecosystems only).
	MotivoSinVolcado = "sin-volcado"
	// MotivoSistema: OSV does not name the server's system's packages.
	MotivoSistema = "sistema"
)

// avisosPaquetes are the advisories on the packages of the systemd
// services on the servers the app's environments run on.
func (p *Platform) avisosPaquetes(ctx context.Context, servidores []CorreEnServidor) []AvisoCorre {
	var out, pend []AvisoCorre
	var qs []osv.Consulta
	var claves []string
	for _, s := range servidores {
		sinRevisar := false
		for _, svc := range s.Servicios {
			if svc.Paquete == "" || svc.Version == "" {
				continue
			}
			if svc.Ecosistema == "" || svc.Fuente == "" {
				sinRevisar = true
				continue
			}
			a := AvisoCorre{Paquete: svc.Paquete, Version: svc.Version, Servidor: s.Servidor, Servicio: svc.Nombre, Ambientes: s.Ambientes}
			clave := svc.Ecosistema + "/" + svc.Fuente + "@" + svc.Version
			cacheOSV.mu.Lock()
			c, ok := cacheOSV.avisos[clave]
			cacheOSV.mu.Unlock()
			if ok && time.Since(c.cuando) < osvDura {
				out = append(out, conAvisos(a, c.avisos))
				continue
			}
			qs = append(qs, osv.Consulta{Ecosistema: svc.Ecosistema, Paquete: svc.Fuente, Version: svc.Version})
			claves = append(claves, clave)
			pend = append(pend, a)
		}
		if sinRevisar {
			out = append(out, AvisoCorre{Tipo: AvisoSinRevisar, Nivel: "ok", Servidor: s.Servidor, Ambientes: s.Ambientes, Motivo: MotivoSistema})
		}
	}
	if len(qs) > 0 {
		var res [][]osv.AvisoLote
		var fuente osv.Fuente
		err := errors.New("off")
		if cf, ok := p.OSV.(revision.ConsultorFuente); ok {
			res, fuente, err = cf.LoteFuente(ctx, qs)
		} else if p.OSV != nil {
			res, err = p.OSV.Lote(ctx, qs)
		}
		for i, a := range pend {
			switch {
			case err != nil || i >= len(res):
				a.Tipo, a.Nivel, a.Motivo = AvisoSinRevisar, "atencion", "consulta"
				if p.OSV == nil {
					a.Motivo = "apagado"
				}
				out = append(out, a)
				continue
			case slices.Contains(fuente.Faltan, qs[i].Ecosistema):
				// Not looked at: no advisories here does not mean none.
				a.Tipo, a.Nivel, a.Motivo = AvisoSinRevisar, "atencion", MotivoSinVolcado
				out = append(out, a)
				continue
			}
			var avisos []osv.Aviso
			for _, l := range res[i] {
				avisos = append(avisos, l.Aviso)
			}
			cacheOSV.mu.Lock()
			cacheOSV.avisos[claves[i]] = osvVisto{avisos: avisos, cuando: time.Now()}
			cacheOSV.mu.Unlock()
			out = append(out, conAvisos(a, avisos))
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Tipo != out[j].Tipo {
			return out[i].Tipo < out[j].Tipo
		}
		if out[i].Servidor != out[j].Servidor {
			return out[i].Servidor < out[j].Servidor
		}
		return out[i].Servicio < out[j].Servicio
	})
	return out
}
