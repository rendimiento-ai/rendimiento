package platform

// Servers of one's own (encargo 163, GitOps 7/7): an environment before
// production whose spec says `server: <name>` runs on that machine over
// SSH, as containers of its Docker, and its destino.yaml says `tipo:
// servidor` and `servidor: <name>`. The servers are kept on the
// Environment page: their address, the user rendimiento signs in as, the
// public half of the key rendimiento made for each (the private half is
// sealed and never leaves the server side), and the fingerprint a person
// confirmed the first time rendimiento connected (trust on first use: a
// fingerprint that changes later stops everything until a person confirms
// the new one).

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/destino"
	"github.com/rendimiento-ai/rendimiento/internal/gitops"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/servidor"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Errors of the servers.
var (
	// ErrSinServidores: this platform has nowhere to keep servers' keys.
	ErrSinServidores = errors.New(M("servers of one's own need the sealed store of secrets: set SECRETS_KEY_FILE"))
	// ErrHuellaDistinta: the server presents another fingerprint than the
	// one the person confirmed (it changed meanwhile): try it again.
	ErrHuellaDistinta = errors.New(M("the server now presents another fingerprint than the one confirmed: try it again and compare"))
	// ErrServidorEnUso: an app's environment runs on the server.
	ErrServidorEnUso = errors.New(M("an environment runs on this server: move it elsewhere in its rendimiento.yaml first"))
)

// servidorDe is the server environment amb runs on, as sp declares it
// ("" when it runs where the platform runs its apps).
func servidorDe(sp spec.Spec, amb string) string {
	if e, ok := sp.EnvironmentNamed(amb); ok {
		return e.Server
	}
	return ""
}

// destinoAmbiente is destino.yaml of the environment amb: a server when sp
// names one, the platform's own destination otherwise.
func (p *Platform) destinoAmbiente(app *store.App, sp spec.Spec, amb string) gitops.Destino {
	if s := servidorDe(sp, amb); s != "" {
		return gitops.Destino{Tipo: "servidor", Servidor: s}
	}
	d := gitops.Destino{Tipo: p.Target().Nombre()}
	if d.Tipo == "kubernetes" {
		d.Namespace = app.Name
		if amb != spec.Production {
			d.Namespace = EnvironmentName(app.Name, amb)
		}
	}
	return d
}

// servidorLocal is the destination of the server named nombre.
func (p *Platform) servidorLocal(ctx context.Context, nombre string) (*destino.Local, error) {
	if p.Servidores == nil {
		return nil, ErrSinServidores
	}
	return p.Servidores.Local(ctx, nombre)
}

// conServidores runs on its server each environment whose spec names one,
// and the rest where base runs them.
type conServidores struct {
	base Ambientes
	p    *Platform
}

// Put deploys v on the server its spec names, or where base runs environments.
func (c conServidores) Put(ctx context.Context, a *store.App, org, ambiente string, envSpec spec.Spec, v *store.EnvironmentVersion) error {
	nombre := servidorDe(v.Spec, ambiente)
	if nombre == "" {
		if err := c.quitarDeServidores(ctx, a.Name, ambiente, ""); err != nil {
			c.p.Log.Warn("servers: removing an environment that moved off a server", "app", a.Name, "ambiente", ambiente, "err", err)
		}
		if c.base == nil {
			return errors.New(M("this platform has nowhere to run environments before production"))
		}
		return c.base.Put(ctx, a, org, ambiente, envSpec, v)
	}
	l, err := c.p.servidorLocal(ctx, nombre)
	if err != nil {
		return fmt.Errorf("%s: %w", M("server %s", nombre), err)
	}
	// It moved here: what ran elsewhere goes, so two copies do not run.
	if c.base != nil {
		if err := c.base.Delete(ctx, a.Name, ambiente); err != nil {
			c.p.Log.Warn("servers: removing an environment that moved to a server", "app", a.Name, "ambiente", ambiente, "err", err)
		}
	}
	if err := c.quitarDeServidores(ctx, a.Name, ambiente, nombre); err != nil {
		c.p.Log.Warn("servers: removing an environment from its old server", "app", a.Name, "ambiente", ambiente, "err", err)
	}
	return l.DesplegarAmbiente(ctx, a.Name, ambiente, &store.Release{AppID: a.ID, Number: v.Number, SHA: v.SHA, Spec: envSpec, Images: v.Images})
}

// enServidores are the servers where the app's environment ambiente runs
// ("" for any), besides menos. A server that cannot be reached is skipped.
func (c conServidores) enServidores(ctx context.Context, app, ambiente, menos string) map[string][]string {
	out := map[string][]string{}
	if c.p.Servidores == nil {
		return out
	}
	lista, err := c.p.Servidores.Clientes.Registro.Listar(ctx)
	if err != nil {
		return out
	}
	for _, s := range lista {
		if s.Nombre == menos || s.Huella == "" {
			continue
		}
		l, err := c.p.servidorLocal(ctx, s.Nombre)
		if err != nil {
			continue
		}
		// A server that does not answer soon is skipped: it must not hold
		// up a deploy that has nothing to do with it.
		sctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		ambs, err := l.Ambientes(sctx, app)
		cancel()
		if err != nil {
			c.p.Log.Debug("servers: listing environments", "servidor", s.Nombre, "err", err)
			continue
		}
		for _, a := range ambs {
			if ambiente == "" || a == ambiente {
				out[s.Nombre] = append(out[s.Nombre], a)
			}
		}
	}
	return out
}

func (c conServidores) quitarDeServidores(ctx context.Context, app, ambiente, menos string) error {
	var errs []error
	for nombre := range c.enServidores(ctx, app, ambiente, menos) {
		l, err := c.p.servidorLocal(ctx, nombre)
		if err == nil {
			err = l.QuitarAmbiente(ctx, app, ambiente)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// List is the app's environments that run, here and on the servers.
func (c conServidores) List(ctx context.Context, app string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	if c.base != nil {
		ambs, err := c.base.List(ctx, app)
		if err != nil {
			return nil, err
		}
		for _, a := range ambs {
			seen[a] = true
			out = append(out, a)
		}
	}
	for _, ambs := range c.enServidores(ctx, app, "", "") {
		for _, a := range ambs {
			if !seen[a] {
				seen[a] = true
				out = append(out, a)
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// Delete removes the environment wherever it runs.
func (c conServidores) Delete(ctx context.Context, app, ambiente string) error {
	var errs []error
	if c.base != nil {
		errs = append(errs, c.base.Delete(ctx, app, ambiente))
	}
	errs = append(errs, c.quitarDeServidores(ctx, app, ambiente, ""))
	return errors.Join(errs...)
}

// estadoAmbiente is the rollout of version number in the environment amb,
// where it runs: its server, or the platform's destination.
func (p *Platform) estadoAmbiente(ctx context.Context, app string, sp spec.Spec, amb string, number int64) (destino.Estado, string, error) {
	if s := servidorDe(sp, amb); s != "" {
		l, err := p.servidorLocal(ctx, s)
		if err != nil {
			return destino.Pendiente, "", err
		}
		return l.Estado(ctx, EnvironmentName(app, amb), number)
	}
	return p.Target().Estado(ctx, EnvironmentName(app, amb), number)
}

// ServidorVista is a server as the Environment page shows it: its settings,
// and which environments of which apps run on it.
type ServidorVista struct {
	servidor.Servidor
	Ambientes []string `json:"ambientes,omitempty"` // "<app>/<ambiente>"
}

// ListarServidores are the servers, each with the environments that name it.
func (p *Platform) ListarServidores(ctx context.Context) ([]ServidorVista, error) {
	if p.Servidores == nil {
		return nil, ErrSinServidores
	}
	lista, err := p.Servidores.Clientes.Registro.Listar(ctx)
	if err != nil {
		return nil, err
	}
	usos, err := p.usosDeServidores(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ServidorVista, 0, len(lista))
	for _, s := range lista {
		out = append(out, ServidorVista{Servidor: s, Ambientes: usos[s.Nombre]})
	}
	return out, nil
}

// usosDeServidores are, by server, the environments whose app's spec names it.
func (p *Platform) usosDeServidores(ctx context.Context) (map[string][]string, error) {
	apps, err := p.Store.ListApps(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, a := range apps {
		for _, e := range a.Spec.Before() {
			if e.Server != "" {
				out[e.Server] = append(out[e.Server], a.Name+"/"+e.Name)
			}
		}
	}
	return out, nil
}

// CrearServidor adds a server; its key is made here.
func (p *Platform) CrearServidor(ctx context.Context, s servidor.Servidor) (servidor.Servidor, error) {
	if p.Servidores == nil {
		return servidor.Servidor{}, ErrSinServidores
	}
	return p.Servidores.Clientes.Registro.Crear(ctx, s)
}

// CambiarServidor changes a server's address, user or publishing.
func (p *Platform) CambiarServidor(ctx context.Context, nombre string, cambio servidor.Servidor) (servidor.Servidor, error) {
	if p.Servidores == nil {
		return servidor.Servidor{}, ErrSinServidores
	}
	s, err := p.Servidores.Clientes.Registro.Cambiar(ctx, nombre, func(s *servidor.Servidor) {
		s.Host, s.Puerto, s.Usuario, s.Publicar = cambio.Host, cambio.Puerto, cambio.Usuario, cambio.Publicar
	})
	if err == nil {
		p.Servidores.Olvidar(nombre)
	}
	return s, err
}

// BorrarServidor forgets a server and its key; one an environment names
// is refused. What runs on it stays there.
func (p *Platform) BorrarServidor(ctx context.Context, nombre string) error {
	if p.Servidores == nil {
		return ErrSinServidores
	}
	usos, err := p.usosDeServidores(ctx)
	if err != nil {
		return err
	}
	if len(usos[nombre]) > 0 {
		return ErrServidorEnUso
	}
	if err := p.Servidores.Clientes.Registro.Borrar(ctx, nombre); err != nil {
		return err
	}
	p.Servidores.Olvidar(nombre)
	return nil
}

// ProbarServidor connects to the server once: the fingerprint it presents,
// whether it is the confirmed one, and whether Docker and systemd answer.
func (p *Platform) ProbarServidor(ctx context.Context, nombre string) (servidor.Prueba, error) {
	if p.Servidores == nil {
		return servidor.Prueba{}, ErrSinServidores
	}
	return p.Servidores.Clientes.Probar(ctx, nombre)
}

// ConfirmarHuella keeps huella as the server's, after a person compared it
// with the one the server itself shows (ssh-keygen -lf on it). The server
// must present that same fingerprint now. por is who confirmed.
func (p *Platform) ConfirmarHuella(ctx context.Context, nombre, huella, por string) (servidor.Servidor, error) {
	if p.Servidores == nil {
		return servidor.Servidor{}, ErrSinServidores
	}
	pr, err := p.Servidores.Clientes.Probar(ctx, nombre)
	if err != nil {
		return servidor.Servidor{}, err
	}
	if pr.Huella == "" || pr.Huella != huella {
		return servidor.Servidor{}, ErrHuellaDistinta
	}
	s, err := p.Servidores.Clientes.Registro.ConfirmarHuella(ctx, nombre, huella, por)
	if err != nil {
		return servidor.Servidor{}, err
	}
	p.Servidores.Olvidar(nombre)
	p.Log.Info("servers: fingerprint confirmed", "servidor", nombre, "huella", huella, "por", por)
	return s, nil
}

// CorreServidor is what runs on a server besides rendimiento's: its
// containers of no project and its systemd services.
func (p *Platform) CorreServidor(ctx context.Context, nombre string) (destino.CorreServidor, error) {
	if p.Servidores == nil {
		return destino.CorreServidor{}, ErrSinServidores
	}
	existe, err := p.appsQueExisten(ctx)
	if err != nil {
		return destino.CorreServidor{}, err
	}
	return p.Servidores.Corre(ctx, nombre, existe)
}
