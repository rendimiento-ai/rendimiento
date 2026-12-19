package destino

// A server of one's own (encargo 163, GitOps 7/7): an environment whose
// destino.yaml names `servidor: <name>` runs on that machine, over SSH,
// as containers of its Docker. It behaves as the local destination does
// (a new version starts beside the old one, which goes once the new one
// answers; its database and cache are containers of its own), because it
// is the local destination: its engine's commands run on the server, its
// free ports are the server's and its services are reached through the
// SSH connection. Nothing goes outside the network at home.

import (
	"context"
	"io"
	"net"
	"strconv"
	"sync"

	"github.com/rendimiento-ai/rendimiento/internal/motor"
	"github.com/rendimiento-ai/rendimiento/internal/servidor"
)

// Servidores runs environments on the servers of the registry: one Local
// for each, made when first needed.
type Servidores struct {
	Clientes *servidor.Clientes
	// Secretos reads an app's secret where the platform keeps it.
	Secretos func(ctx context.Context, app, nombre string) (map[string]string, error)
	// Caja seals what a server's environments make once (their database
	// passwords); nil: their database credentials are made each time.
	Caja Caja

	mu      sync.Mutex
	locales map[string]*Local
}

// Local is the destination of the server named nombre.
func (s *Servidores) Local(ctx context.Context, nombre string) (*Local, error) {
	s.mu.Lock()
	l := s.locales[nombre]
	s.mu.Unlock()
	if l != nil {
		return l, nil
	}
	srv, err := s.Clientes.Registro.Leer(ctx, nombre)
	if err != nil {
		return nil, err
	}
	l = &Local{
		Motor: &motor.Motor{Bin: "docker", Exec: func(ctx context.Context, bin string, args []string, out io.Writer) error {
			return s.Clientes.Ejecutar(ctx, nombre, append([]string{bin}, args...), out)
		}},
		Caja:     cajaDeServidor{caja: s.Caja, servidor: nombre},
		Secretos: s.Secretos,
		PuertoLibre: func(ctx context.Context) (int, error) {
			return s.Clientes.PuertoLibre(ctx, nombre)
		},
		Dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return s.Clientes.Dial(ctx, nombre, network, addr)
		},
	}
	if srv.Publicar {
		l.Publicar = "0.0.0.0"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locales == nil {
		s.locales = map[string]*Local{}
	}
	if old := s.locales[nombre]; old != nil {
		return old, nil
	}
	s.locales[nombre] = l
	return l, nil
}

// Olvidar drops the server's destination and connection (its settings
// changed, or it was removed): the next use makes them again.
func (s *Servidores) Olvidar(nombre string) {
	s.mu.Lock()
	delete(s.locales, nombre)
	s.mu.Unlock()
	s.Clientes.Olvidar(nombre)
}

// Direccion is where the house reaches the environment's first service on
// the server (http://<host>:<port>/), when the server publishes on its
// network; "" otherwise.
func (s *Servidores) Direccion(ctx context.Context, nombre, app, ambiente string) string {
	srv, err := s.Clientes.Registro.Leer(ctx, nombre)
	if err != nil || !srv.Publicar {
		return ""
	}
	l, err := s.Local(ctx, nombre)
	if err != nil {
		return ""
	}
	for _, info := range l.servicios(ctx, NombreAmbiente(app, ambiente)) {
		if p := info.Etiquetas[etPuerto]; p != "" {
			if _, err := strconv.Atoi(p); err == nil {
				return "http://" + net.JoinHostPort(srv.Host, p) + "/"
			}
		}
	}
	return ""
}

// CorreServidor is what runs on a server besides rendimiento's: its
// containers of no project and its systemd services.
type CorreServidor struct {
	Servidor  string                     `json:"servidor"`
	Nuestros  int                        `json:"nuestros"`
	Sueltos   []Suelto                   `json:"sueltos,omitempty"`
	Servicios []servidor.ServicioSistema `json:"servicios,omitempty"`
	Imagenes  []string                   `json:"imagenes,omitempty"`
}

// Corre reads what runs on the server named nombre. existe tells whether
// an app (or one of its environments) still exists.
func (s *Servidores) Corre(ctx context.Context, nombre string, existe func(app string) bool) (CorreServidor, error) {
	c := CorreServidor{Servidor: nombre}
	l, err := s.Local(ctx, nombre)
	if err != nil {
		return c, err
	}
	sueltos, nuestros, err := l.Sueltos(ctx, existe)
	if err != nil {
		return c, err
	}
	c.Sueltos, c.Nuestros = sueltos, nuestros
	imgs := map[string]bool{}
	for _, x := range sueltos {
		if x.Imagen != "" && !imgs[x.Imagen] {
			imgs[x.Imagen] = true
			c.Imagenes = append(c.Imagenes, x.Imagen)
		}
	}
	if svcs, err := s.Clientes.Servicios(ctx, nombre); err == nil {
		c.Servicios = svcs
	}
	return c, nil
}

// cajaDeServidor keeps what a server's environments make once (their
// database's password) apart from this computer's and from other servers':
// the same app may run on more than one.
type cajaDeServidor struct {
	caja     Caja
	servidor string
}

func (c cajaDeServidor) nombre(n string) string { return "servidor-" + c.servidor + "-" + n }

// Leer opens the server's own value named n.
func (c cajaDeServidor) Leer(ctx context.Context, n string) ([]byte, bool, error) {
	if c.caja == nil {
		return nil, false, nil
	}
	return c.caja.Leer(ctx, c.nombre(n))
}

// Guardar seals the server's own value named n.
func (c cajaDeServidor) Guardar(ctx context.Context, n string, v []byte) error {
	if c.caja == nil {
		return nil
	}
	return c.caja.Guardar(ctx, c.nombre(n), v)
}

// Borrar removes the server's own value named n.
func (c cajaDeServidor) Borrar(ctx context.Context, n string) error {
	if c.caja == nil {
		return nil
	}
	return c.caja.Borrar(ctx, c.nombre(n))
}
