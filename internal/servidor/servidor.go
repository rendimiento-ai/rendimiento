// Package servidor reaches a server of one's own over SSH (encargo 163,
// GitOps 7/7): a machine at home with Docker, where an environment's
// releases run as containers, as they do on this computer.
//
// The SSH key is made here and its private half is sealed in the Caja: it
// never goes to git, to the Ruta or to the page; the page shows the public
// half, to add to the server's ~/.ssh/authorized_keys.
//
// The server's identity is checked by trust on first use (Jose decided it,
// Ruta): the first time rendimiento connects it shows the server's
// fingerprint and does nothing more until a person confirms it; from then
// on a server that answers with another fingerprint is refused, with a
// warning, until a person confirms the new one. A changed fingerprint is
// what a reinstalled server looks like, and also what someone in between
// looks like: only a person can tell which.
package servidor

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// Caja keeps sealed values by name (*secretos.Caja).
type Caja interface {
	Leer(ctx context.Context, nombre string) ([]byte, bool, error)
	Guardar(ctx context.Context, nombre string, valor []byte) error
	Borrar(ctx context.Context, nombre string) error
}

// Servidor is a server of one's own that environments can run on.
type Servidor struct {
	// Nombre is how environments name it (destino.yaml's servidor, the
	// environment's server in rendimiento.yaml): a lowercase DNS label.
	Nombre string `json:"nombre"`
	// Host is its address on the network at home (a name or an IP).
	Host string `json:"host"`
	// Puerto is its SSH port (0: 22).
	Puerto int `json:"puerto,omitempty"`
	// Usuario is who rendimiento signs in as; it must be able to run
	// docker (in the docker group, or root).
	Usuario string `json:"usuario"`
	// LlavePublica is the line to add to the server's authorized_keys.
	LlavePublica string `json:"llavePublica"`
	// Huella is the server's confirmed fingerprint (SHA256:…); "" until a
	// person confirms the first one.
	Huella string `json:"huella,omitempty"`
	// ConfirmadaPor and ConfirmadaEl say who confirmed it, and when.
	ConfirmadaPor string     `json:"confirmadaPor,omitempty"`
	ConfirmadaEl  *time.Time `json:"confirmadaEl,omitempty"`
	// Publicar puts each environment's services on the server's own
	// network address (http://<host>:<port>), so the house reaches them;
	// otherwise they listen on the server's 127.0.0.1 only.
	Publicar bool      `json:"publicar,omitempty"`
	Creado   time.Time `json:"creado"`
}

// Direccion is host:port of its SSH server.
func (s Servidor) Direccion() string {
	p := s.Puerto
	if p == 0 {
		p = 22
	}
	return joinHostPort(s.Host, p)
}

// Errors of the registry.
var (
	// ErrNoExiste: no server by that name.
	ErrNoExiste = errors.New("there is no server by that name")
	// ErrYaExiste: a server by that name is there already.
	ErrYaExiste = errors.New("a server by that name already exists")
	// ErrSinCaja: there is nowhere to seal the SSH key (SECRETS_KEY_FILE).
	ErrSinCaja = errors.New("servers need the sealed store of secrets: set SECRETS_KEY_FILE")
)

// HuellaNueva: the server has not been confirmed yet. Nothing ran on it.
type HuellaNueva struct{ Huella string }

// Error says which fingerprint waits for a person.
func (e *HuellaNueva) Error() string {
	return "the server's fingerprint has not been confirmed yet: it presented " + e.Huella + "; a person must confirm it is the server's before rendimiento uses it"
}

// HuellaCambio: the server answered with another fingerprint than the
// confirmed one. Nothing ran on it.
type HuellaCambio struct{ Antes, Ahora string }

// Error says both fingerprints and what a change may mean.
func (e *HuellaCambio) Error() string {
	return "the server's fingerprint changed: it was " + e.Antes + " and now it is " + e.Ahora +
		"; if the server was not reinstalled, someone may be in between. Nothing ran on it until a person confirms the new one"
}

var nombreValido = regexp.MustCompile(`^[a-z]([-a-z0-9]*[a-z0-9])?$`)

// usuarioValido is a POSIX user name.
var usuarioValido = regexp.MustCompile(`^[a-z_][a-z0-9_.-]{0,31}$`)

// hostValido is a DNS name, an IPv4 or an IPv6 address.
var hostValido = regexp.MustCompile(`^([a-zA-Z0-9]([-a-zA-Z0-9]*[a-zA-Z0-9])?\.)*[a-zA-Z0-9]([-a-zA-Z0-9]*[a-zA-Z0-9])?$|^[0-9a-fA-F:.]+$`)

// Validar checks the server's settings.
func (s Servidor) Validar() error {
	var errs []string
	if !nombreValido.MatchString(s.Nombre) || len(s.Nombre) > 40 {
		errs = append(errs, "the name must be a lowercase DNS label of up to 40 characters")
	}
	if s.Host == "" || len(s.Host) > 253 || !hostValido.MatchString(s.Host) {
		errs = append(errs, "the host must be a name or an IP address")
	}
	if s.Puerto < 0 || s.Puerto > 65535 {
		errs = append(errs, "the SSH port must be 1 to 65535")
	}
	if !usuarioValido.MatchString(s.Usuario) {
		errs = append(errs, "the user must be a user name of the server")
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// Registro keeps the servers, sealed in the Caja: their settings in one
// value, and each one's private key in a value of its own.
type Registro struct {
	Caja Caja

	mu sync.Mutex
}

const nombreLista = "servidores"

func nombreLlave(servidor string) string { return "servidor-" + servidor + "-llave-ssh" }

func (r *Registro) leer(ctx context.Context) (map[string]Servidor, error) {
	if r == nil || r.Caja == nil {
		return nil, ErrSinCaja
	}
	raw, ok, err := r.Caja.Leer(ctx, nombreLista)
	if err != nil {
		return nil, err
	}
	out := map[string]Servidor{}
	if !ok {
		return out, nil
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("the list of servers does not read: %w", err)
	}
	return out, nil
}

func (r *Registro) guardar(ctx context.Context, m map[string]Servidor) error {
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return r.Caja.Guardar(ctx, nombreLista, raw)
}

// Listar are the servers, by name.
func (r *Registro) Listar(ctx context.Context) ([]Servidor, error) {
	m, err := r.leer(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Servidor, 0, len(m))
	for _, s := range m {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Nombre < out[j].Nombre })
	return out, nil
}

// Leer is the server named nombre.
func (r *Registro) Leer(ctx context.Context, nombre string) (Servidor, error) {
	m, err := r.leer(ctx)
	if err != nil {
		return Servidor{}, err
	}
	s, ok := m[nombre]
	if !ok {
		return Servidor{}, ErrNoExiste
	}
	return s, nil
}

// Crear adds a server: it makes its SSH key (ed25519), seals the private
// half and returns the server with the public half to put on it. Its
// fingerprint is confirmed later, on the first connection.
func (r *Registro) Crear(ctx context.Context, s Servidor) (Servidor, error) {
	s.Huella, s.ConfirmadaPor, s.ConfirmadaEl = "", "", nil
	if err := s.Validar(); err != nil {
		return Servidor{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	m, err := r.leer(ctx)
	if err != nil {
		return Servidor{}, err
	}
	if _, ok := m[s.Nombre]; ok {
		return Servidor{}, ErrYaExiste
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return Servidor{}, err
	}
	block, err := ssh.MarshalPrivateKey(priv, "rendimiento "+s.Nombre)
	if err != nil {
		return Servidor{}, err
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		return Servidor{}, err
	}
	if err := r.Caja.Guardar(ctx, nombreLlave(s.Nombre), pem.EncodeToMemory(block)); err != nil {
		return Servidor{}, err
	}
	s.LlavePublica = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub))) + " rendimiento@" + s.Nombre
	s.Creado = time.Now().UTC()
	m[s.Nombre] = s
	if err := r.guardar(ctx, m); err != nil {
		_ = r.Caja.Borrar(ctx, nombreLlave(s.Nombre))
		return Servidor{}, err
	}
	return s, nil
}

// Cambiar changes a server's host, port, user or publishing. A new host or
// port forgets its confirmed fingerprint: it may be another machine.
func (r *Registro) Cambiar(ctx context.Context, nombre string, cambio func(*Servidor)) (Servidor, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m, err := r.leer(ctx)
	if err != nil {
		return Servidor{}, err
	}
	s, ok := m[nombre]
	if !ok {
		return Servidor{}, ErrNoExiste
	}
	antes := s
	cambio(&s)
	s.Nombre, s.LlavePublica, s.Creado = antes.Nombre, antes.LlavePublica, antes.Creado
	s.Huella, s.ConfirmadaPor, s.ConfirmadaEl = antes.Huella, antes.ConfirmadaPor, antes.ConfirmadaEl
	if s.Direccion() != antes.Direccion() {
		s.Huella, s.ConfirmadaPor, s.ConfirmadaEl = "", "", nil
	}
	if err := s.Validar(); err != nil {
		return Servidor{}, err
	}
	m[nombre] = s
	return s, r.guardar(ctx, m)
}

// ConfirmarHuella keeps huella as the server's: the one a person saw on
// the first connection, or the new one after a change. por is who.
func (r *Registro) ConfirmarHuella(ctx context.Context, nombre, huella, por string) (Servidor, error) {
	if !strings.HasPrefix(huella, "SHA256:") {
		return Servidor{}, errors.New("a fingerprint looks like SHA256:… (as ssh-keyscan | ssh-keygen -lf - prints it)")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	m, err := r.leer(ctx)
	if err != nil {
		return Servidor{}, err
	}
	s, ok := m[nombre]
	if !ok {
		return Servidor{}, ErrNoExiste
	}
	now := time.Now().UTC()
	s.Huella, s.ConfirmadaPor, s.ConfirmadaEl = huella, por, &now
	m[nombre] = s
	return s, r.guardar(ctx, m)
}

// Borrar forgets a server and its key. What runs on it stays there.
func (r *Registro) Borrar(ctx context.Context, nombre string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	m, err := r.leer(ctx)
	if err != nil {
		return err
	}
	if _, ok := m[nombre]; !ok {
		return ErrNoExiste
	}
	delete(m, nombre)
	if err := r.guardar(ctx, m); err != nil {
		return err
	}
	return r.Caja.Borrar(ctx, nombreLlave(nombre))
}

// Firmante is the server's private key, to sign in with.
func (r *Registro) Firmante(ctx context.Context, nombre string) (ssh.Signer, error) {
	if r == nil || r.Caja == nil {
		return nil, ErrSinCaja
	}
	raw, ok, err := r.Caja.Leer(ctx, nombreLlave(nombre))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNoExiste
	}
	return ssh.ParsePrivateKey(raw)
}
