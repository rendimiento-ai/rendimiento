package platform

import (
	"context"
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/destino"
	"github.com/rendimiento-ai/rendimiento/internal/osv"
	"github.com/rendimiento-ai/rendimiento/internal/servidor"
)

// consultorPaquetes answers OSV's lookups for the test: an advisory on
// nginx 1.22.1-9, and no dump of Ubuntu's.
type consultorPaquetes struct{ vistos []osv.Consulta }

func (c *consultorPaquetes) Lote(ctx context.Context, qs []osv.Consulta) ([][]osv.AvisoLote, error) {
	out, _, err := c.LoteFuente(ctx, qs)
	return out, err
}

func (c *consultorPaquetes) LoteFuente(_ context.Context, qs []osv.Consulta) ([][]osv.AvisoLote, osv.Fuente, error) {
	c.vistos = append(c.vistos, qs...)
	out := make([][]osv.AvisoLote, len(qs))
	for i, q := range qs {
		if q.Ecosistema == "Debian:12" && q.Paquete == "nginx" && q.Version == "1.22.1-9" {
			out[i] = []osv.AvisoLote{{Aviso: osv.Aviso{ID: "DSA-0000-1", Severidad: "high"}}}
		}
	}
	return out, osv.Fuente{Espejo: true, Faltan: []string{"Ubuntu:24.04:LTS"}}, nil
}

// The packages of a server's systemd services are looked up by their
// source package and the server's ecosystem; a server whose system OSV
// does not name, or whose ecosystem the mirror lacks, says it was not
// looked up (pendiente 348).
func TestAvisosPaquetes(t *testing.T) {
	// What an earlier test (or run) left in the cache does not answer here.
	cacheOSV.mu.Lock()
	for k := range cacheOSV.avisos {
		if strings.Contains(k, "/") {
			delete(cacheOSV.avisos, k)
		}
	}
	cacheOSV.mu.Unlock()
	c := &consultorPaquetes{}
	p := &Platform{OSV: c}
	svc := func(nombre, paquete, fuente, version, eco string) servidor.ServicioSistema {
		return servidor.ServicioSistema{Nombre: nombre, Paquete: paquete, Fuente: fuente, Version: version, Ecosistema: eco, Estado: "running"}
	}
	servidores := []CorreEnServidor{
		{CorreServidor: destino.CorreServidor{Servidor: "casa", Servicios: []servidor.ServicioSistema{
			svc("nginx", "nginx-core", "nginx", "1.22.1-9", "Debian:12"),
			svc("jellyfin", "jellyfin-server", "jellyfin-server", "10.10.3", "Debian:12"),
			{Nombre: "a-mano", Estado: "running"},
		}}, Ambientes: []string{"pruebas"}},
		{CorreServidor: destino.CorreServidor{Servidor: "fedora", Servicios: []servidor.ServicioSistema{
			svc("caddy", "caddy", "", "2.8.4-1.fc41", ""),
		}}, Ambientes: []string{"demo"}},
		{CorreServidor: destino.CorreServidor{Servidor: "noble", Servicios: []servidor.ServicioSistema{
			svc("pihole-FTL", "pihole-ftl", "pihole-ftl", "6.0", "Ubuntu:24.04:LTS"),
		}}, Ambientes: []string{"pruebas"}},
	}
	got := p.avisosPaquetes(context.Background(), servidores)
	por := map[string]AvisoCorre{}
	for _, a := range got {
		por[a.Servidor+"/"+a.Servicio] = a
	}
	if len(got) != 4 {
		t.Fatalf("avisos = %+v", got)
	}
	if a := por["casa/nginx"]; a.Tipo != AvisoSeguridad || a.Nivel != "urgente" || a.Paquete != "nginx-core" || len(a.Avisos) != 1 || a.Ambientes[0] != "pruebas" {
		t.Fatalf("nginx = %+v", a)
	}
	if a := por["casa/jellyfin"]; a.Tipo != AvisoSeguridad || a.Nivel != "ok" || len(a.Avisos) != 0 {
		t.Fatalf("jellyfin = %+v", a)
	}
	if a := por["fedora/"]; a.Tipo != AvisoSinRevisar || a.Motivo != MotivoSistema {
		t.Fatalf("a system OSV does not name = %+v", a)
	}
	if a := por["noble/pihole-FTL"]; a.Tipo != AvisoSinRevisar || a.Motivo != MotivoSinVolcado {
		t.Fatalf("an ecosystem the mirror lacks = %+v", a)
	}
	if len(c.vistos) != 3 || c.vistos[0].Paquete != "nginx" {
		t.Fatalf("looked up %+v; want the source packages of the three on known systems", c.vistos)
	}

	// Again: the cache answers what OSV answered; what it did not look
	// at is asked again.
	c.vistos = nil
	_ = p.avisosPaquetes(context.Background(), servidores)
	if len(c.vistos) != 1 || c.vistos[0].Paquete != "pihole-ftl" {
		t.Fatalf("second time looked up %+v", c.vistos)
	}

	// Off: not looked up, and it says so.
	otro := []CorreEnServidor{{CorreServidor: destino.CorreServidor{Servidor: "otro", Servicios: []servidor.ServicioSistema{
		svc("nginx", "nginx-core", "nginx", "1.22.1-10", "Debian:12"),
	}}}}
	off := (&Platform{}).avisosPaquetes(context.Background(), otro)
	if len(off) != 1 {
		t.Fatalf("with OSV off = %+v", off)
	}
	for _, a := range off {
		if a.Tipo != AvisoSinRevisar || a.Motivo != "apagado" {
			t.Fatalf("with OSV off = %+v", a)
		}
	}
}
