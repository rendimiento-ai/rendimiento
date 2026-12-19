package servidor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

func joinHostPort(host string, port int) string { return net.JoinHostPort(host, strconv.Itoa(port)) }

// Conexion is one SSH connection to a server.
type Conexion struct {
	client *ssh.Client
}

// verificar checks the server's host key against the confirmed one, and
// keeps the one it saw in visto.
func verificar(confirmada string, visto *string) ssh.HostKeyCallback {
	return func(_ string, _ net.Addr, key ssh.PublicKey) error {
		h := ssh.FingerprintSHA256(key)
		if visto != nil {
			*visto = h
		}
		switch {
		case confirmada == "":
			return &HuellaNueva{Huella: h}
		case h != confirmada:
			return &HuellaCambio{Antes: confirmada, Ahora: h}
		}
		return nil
	}
}

// ErrorHuella finds a fingerprint error (HuellaNueva or HuellaCambio) in err.
func ErrorHuella(err error) (nueva *HuellaNueva, cambio *HuellaCambio) {
	errors.As(err, &nueva)
	errors.As(err, &cambio)
	return nueva, cambio
}

// Conectar opens a connection to s, signing in with firmante. The server's
// key must be the confirmed one: otherwise it fails with HuellaNueva or
// HuellaCambio before anything runs, and visto (when given) holds the
// fingerprint the server presented.
func Conectar(ctx context.Context, s Servidor, firmante ssh.Signer, visto *string) (*Conexion, error) {
	cfg := &ssh.ClientConfig{
		User:            s.Usuario,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(firmante)},
		HostKeyCallback: verificar(s.Huella, visto),
		Timeout:         10 * time.Second,
	}
	d := net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", s.Direccion())
	if err != nil {
		return nil, err
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	} else {
		_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, s.Direccion(), cfg)
	if err != nil {
		conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	return &Conexion{client: ssh.NewClient(c, chans, reqs)}, nil
}

// Cerrar closes the connection.
func (c *Conexion) Cerrar() error { return c.client.Close() }

// Citar quotes args for the server's shell: each one in single quotes.
func Citar(args []string) string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
	}
	return strings.Join(out, " ")
}

// Ejecutar runs args on the server, its output and errors to out, and
// fails when the command does. A cancelled ctx ends it.
func (c *Conexion) Ejecutar(ctx context.Context, args []string, out io.Writer) error {
	sess, err := c.client.NewSession()
	if err != nil {
		return err
	}
	defer sess.Close()
	if out == nil {
		out = io.Discard
	}
	w := &escritor{w: out}
	sess.Stdout, sess.Stderr = w, w
	done := make(chan error, 1)
	go func() { done <- sess.Run(Citar(args)) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		_ = sess.Signal(ssh.SIGTERM)
		_ = sess.Close()
		return ctx.Err()
	}
}

// escritor lets the session's stdout and stderr share one writer.
type escritor struct {
	mu sync.Mutex
	w  io.Writer
}

// Write passes p on, one writer at a time.
func (e *escritor) Write(p []byte) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.w.Write(p)
}

// Salida runs args on the server and returns what they wrote.
func (c *Conexion) Salida(ctx context.Context, args ...string) (string, error) {
	var out bytes.Buffer
	err := c.Ejecutar(ctx, args, &out)
	return out.String(), err
}

// Dial opens a TCP connection from the server to addr (its 127.0.0.1:port,
// say): how rendimiento reaches a service that listens only there.
func (c *Conexion) Dial(ctx context.Context, network, addr string) (net.Conn, error) {
	return c.client.DialContext(ctx, network, addr)
}

// PuertoLibre is a port free on the server's 127.0.0.1, found by asking its
// SSH server to listen on any port and closing it at once.
func (c *Conexion) PuertoLibre() (int, error) {
	ln, err := c.client.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("the server did not open a port (does its sshd allow TCP forwarding?): %w", err)
	}
	defer ln.Close()
	if a, ok := ln.Addr().(*net.TCPAddr); ok && a.Port > 0 {
		return a.Port, nil
	}
	return 0, errors.New("the server did not say which port it opened")
}

// viva says whether the connection still answers, within a few seconds.
func (c *Conexion) viva() bool {
	r := make(chan error, 1)
	go func() {
		_, _, err := c.client.SendRequest("keepalive@rendimiento.ai", true, nil)
		r <- err
	}()
	select {
	case err := <-r:
		return err == nil
	case <-time.After(5 * time.Second):
		_ = c.client.Close()
		return false
	}
}

// Clientes keeps one connection per server, opened when first needed and
// again when it drops.
type Clientes struct {
	Registro *Registro

	mu    sync.Mutex
	conns map[string]*Conexion
}

// Conexion is the server's connection, opened when there is none.
func (cs *Clientes) Conexion(ctx context.Context, nombre string) (*Conexion, error) {
	cs.mu.Lock()
	c := cs.conns[nombre]
	cs.mu.Unlock()
	if c != nil && c.viva() {
		return c, nil
	}
	s, err := cs.Registro.Leer(ctx, nombre)
	if err != nil {
		return nil, err
	}
	f, err := cs.Registro.Firmante(ctx, nombre)
	if err != nil {
		return nil, err
	}
	nc, err := Conectar(ctx, s, f, nil)
	if err != nil {
		return nil, fmt.Errorf("server %s: %w", nombre, err)
	}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if cs.conns == nil {
		cs.conns = map[string]*Conexion{}
	}
	if old := cs.conns[nombre]; old != nil && old != nc {
		_ = old.Cerrar()
	}
	cs.conns[nombre] = nc
	return nc, nil
}

// Olvidar closes the server's connection (its settings or fingerprint
// changed, or it was removed).
func (cs *Clientes) Olvidar(nombre string) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if c := cs.conns[nombre]; c != nil {
		_ = c.Cerrar()
		delete(cs.conns, nombre)
	}
}

// Ejecutar runs args on the server named nombre (a docker command, say).
// A connection that dropped is opened again once.
func (cs *Clientes) Ejecutar(ctx context.Context, nombre string, args []string, out io.Writer) error {
	c, err := cs.Conexion(ctx, nombre)
	if err != nil {
		return err
	}
	err = c.Ejecutar(ctx, args, out)
	var exit *ssh.ExitError
	if err != nil && !errors.As(err, &exit) && ctx.Err() == nil && !c.viva() {
		cs.Olvidar(nombre)
		if c, err = cs.Conexion(ctx, nombre); err != nil {
			return err
		}
		return c.Ejecutar(ctx, args, out)
	}
	return err
}

// Dial reaches addr from the server named nombre.
func (cs *Clientes) Dial(ctx context.Context, nombre, network, addr string) (net.Conn, error) {
	c, err := cs.Conexion(ctx, nombre)
	if err != nil {
		return nil, err
	}
	return c.Dial(ctx, network, addr)
}

// PuertoLibre is a free port on the server named nombre.
func (cs *Clientes) PuertoLibre(ctx context.Context, nombre string) (int, error) {
	c, err := cs.Conexion(ctx, nombre)
	if err != nil {
		return 0, err
	}
	return c.PuertoLibre()
}

// Prueba is what trying a server found.
type Prueba struct {
	// Huella is the fingerprint the server presented.
	Huella string `json:"huella"`
	// Estado: "ok", "sin-confirmar" (the first time: a person confirms
	// Huella), "cambio" (it is not the confirmed one) or "falla".
	Estado string `json:"estado"`
	// Docker is the version of the server's Docker ("" when it has none
	// or the user cannot use it).
	Docker string `json:"docker,omitempty"`
	// Systemd says whether the server has systemd (its services are shown).
	Systemd bool   `json:"systemd"`
	Error   string `json:"error,omitempty"`
}

// Estados of a Prueba.
const (
	PruebaOK           = "ok"
	PruebaSinConfirmar = "sin-confirmar"
	PruebaCambio       = "cambio"
	PruebaFalla        = "falla"
)

// Probar connects to the server once, on a connection of its own: it says
// which fingerprint the server presents and whether it is the confirmed
// one, and, when it is, whether Docker and systemd answer.
func (cs *Clientes) Probar(ctx context.Context, nombre string) (Prueba, error) {
	s, err := cs.Registro.Leer(ctx, nombre)
	if err != nil {
		return Prueba{}, err
	}
	f, err := cs.Registro.Firmante(ctx, nombre)
	if err != nil {
		return Prueba{}, err
	}
	var visto string
	c, err := Conectar(ctx, s, f, &visto)
	p := Prueba{Huella: visto}
	if err != nil {
		nueva, cambio := ErrorHuella(err)
		switch {
		case nueva != nil:
			p.Estado = PruebaSinConfirmar
		case cambio != nil:
			p.Estado = PruebaCambio
		default:
			p.Estado = PruebaFalla
		}
		p.Error = err.Error()
		return p, nil
	}
	defer c.Cerrar()
	p.Estado = PruebaOK
	if out, err := c.Salida(ctx, "docker", "version", "--format", "{{.Server.Version}}"); err == nil {
		p.Docker = strings.TrimSpace(out)
	} else {
		p.Error = "docker does not answer for " + s.Usuario + ": " + strings.TrimSpace(out)
	}
	if _, err := c.Salida(ctx, "systemctl", "--version"); err == nil {
		p.Systemd = true
	}
	return p, nil
}
