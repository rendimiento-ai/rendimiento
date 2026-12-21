package servidor_test

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/rendimiento-ai/rendimiento/internal/servidor"
	"github.com/rendimiento-ai/rendimiento/internal/servidor/servidorprueba"
)

type caja struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (c *caja) Leer(_ context.Context, n string) ([]byte, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[n]
	return v, ok, nil
}

func (c *caja) Guardar(_ context.Context, n string, v []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string][]byte{}
	}
	c.m[n] = append([]byte(nil), v...)
	return nil
}

func (c *caja) Borrar(_ context.Context, n string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.m, n)
	return nil
}

func eco(cmd string, out io.Writer) int {
	switch {
	case strings.HasPrefix(cmd, "'docker' 'version'"):
		fmt.Fprintln(out, "27.3.1")
		return 0
	case strings.HasPrefix(cmd, "'systemctl' '--version'"):
		fmt.Fprintln(out, "systemd 255")
		return 0
	case strings.HasPrefix(cmd, "'false'"):
		fmt.Fprintln(out, "no")
		return 1
	}
	fmt.Fprintln(out, cmd)
	return 0
}

func preparar(t *testing.T, srv *servidorprueba.Servidor) (*servidor.Registro, *servidor.Clientes, *caja) {
	t.Helper()
	c := &caja{}
	reg := &servidor.Registro{Caja: c}
	s, err := reg.Crear(context.Background(), servidor.Servidor{Nombre: "casa", Host: srv.Host, Puerto: srv.Puerto, Usuario: "deploy"})
	if err != nil {
		t.Fatal(err)
	}
	srv.Permitir(t, s.LlavePublica)
	return reg, &servidor.Clientes{Registro: reg}, c
}

func TestLaLlavePrivadaSoloVaSelladaYLaPublicaEsUnaLineaDeAuthorizedKeys(t *testing.T) {
	srv := servidorprueba.Nuevo(t, eco)
	reg, _, c := preparar(t, srv)
	s, err := reg.Leer(context.Background(), "casa")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(s.LlavePublica, "ssh-ed25519 ") || !strings.HasSuffix(s.LlavePublica, " rendimiento@casa") {
		t.Fatalf("public key = %q", s.LlavePublica)
	}
	lista, _, _ := c.Leer(context.Background(), "servidores")
	if strings.Contains(string(lista), "PRIVATE KEY") {
		t.Fatal("the private key must not be in the list of servers")
	}
	llave, ok, _ := c.Leer(context.Background(), "servidor-casa-llave-ssh")
	if !ok || !strings.Contains(string(llave), "OPENSSH PRIVATE KEY") {
		t.Fatal("the private key must be sealed under its own name")
	}
	if s.Huella != "" {
		t.Fatal("a new server has no confirmed fingerprint")
	}
}

func TestLaHuellaSeConfirmaLaPrimeraVezYNadaCorreAntes(t *testing.T) {
	ctx := context.Background()
	srv := servidorprueba.Nuevo(t, eco)
	reg, cs, _ := preparar(t, srv)

	p, err := cs.Probar(ctx, "casa")
	if err != nil {
		t.Fatal(err)
	}
	if p.Estado != servidor.PruebaSinConfirmar || p.Huella != srv.Huella {
		t.Fatalf("first try = %+v, want sin-confirmar with %s", p, srv.Huella)
	}
	err = cs.Ejecutar(ctx, "casa", []string{"docker", "ps"}, io.Discard)
	if nueva, _ := servidor.ErrorHuella(err); nueva == nil || nueva.Huella != srv.Huella {
		t.Fatalf("running before confirming: err = %v, want HuellaNueva", err)
	}
	if got := srv.Ejecutados(); len(got) != 0 {
		t.Fatalf("nothing may run before the fingerprint is confirmed, ran %v", got)
	}

	if _, err := reg.ConfirmarHuella(ctx, "casa", p.Huella, "jose"); err != nil {
		t.Fatal(err)
	}
	p, err = cs.Probar(ctx, "casa")
	if err != nil || p.Estado != servidor.PruebaOK || p.Docker != "27.3.1" || !p.Systemd {
		t.Fatalf("after confirming: %+v, %v", p, err)
	}
	s, _ := reg.Leer(ctx, "casa")
	if s.ConfirmadaPor != "jose" || s.ConfirmadaEl == nil {
		t.Fatalf("who confirmed is kept: %+v", s)
	}
}

func TestUnaHuellaQueCambiaSeRechazaHastaQueUnaPersonaLaConfirme(t *testing.T) {
	ctx := context.Background()
	srv := servidorprueba.Nuevo(t, eco)
	reg, cs, _ := preparar(t, srv)
	if _, err := reg.ConfirmarHuella(ctx, "casa", srv.Huella, "jose"); err != nil {
		t.Fatal(err)
	}
	if err := cs.Ejecutar(ctx, "casa", []string{"true"}, io.Discard); err != nil {
		t.Fatal(err)
	}

	// The same address answers now with another key (reinstalled, or
	// someone in between).
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	otra, _ := ssh.NewSignerFromKey(priv)
	srv2 := servidorprueba.NuevoCon(t, otra, eco)
	s, _ := reg.Leer(ctx, "casa")
	srv2.Permitir(t, s.LlavePublica)
	if _, err := reg.Cambiar(ctx, "casa", func(s *servidor.Servidor) { s.Publicar = true }); err != nil {
		t.Fatal(err)
	}
	// Point the confirmed server at the new one without forgetting its
	// fingerprint, as a changed key at the same address would look.
	forzarDireccion(t, reg, srv2)
	cs.Olvidar("casa")

	err := cs.Ejecutar(ctx, "casa", []string{"docker", "ps"}, io.Discard)
	_, cambio := servidor.ErrorHuella(err)
	if cambio == nil || cambio.Antes != srv.Huella || cambio.Ahora != srv2.Huella {
		t.Fatalf("err = %v, want HuellaCambio from %s to %s", err, srv.Huella, srv2.Huella)
	}
	if !strings.Contains(err.Error(), "someone may be in between") {
		t.Fatalf("the warning says what it may mean: %v", err)
	}
	if got := srv2.Ejecutados(); len(got) != 0 {
		t.Fatalf("nothing may run on a server whose fingerprint changed, ran %v", got)
	}
	p, _ := cs.Probar(ctx, "casa")
	if p.Estado != servidor.PruebaCambio || p.Huella != srv2.Huella {
		t.Fatalf("try = %+v", p)
	}
	if _, err := reg.ConfirmarHuella(ctx, "casa", p.Huella, "jose"); err != nil {
		t.Fatal(err)
	}
	if err := cs.Ejecutar(ctx, "casa", []string{"true"}, io.Discard); err != nil {
		t.Fatalf("after confirming the new one: %v", err)
	}
}

// forzarDireccion moves the server to srv's address keeping its confirmed
// fingerprint, as when the machine at that address changed its key.
func forzarDireccion(t *testing.T, reg *servidor.Registro, srv *servidorprueba.Servidor) {
	t.Helper()
	ctx := context.Background()
	s, _ := reg.Leer(ctx, "casa")
	huella, por := s.Huella, s.ConfirmadaPor
	if _, err := reg.Cambiar(ctx, "casa", func(s *servidor.Servidor) { s.Puerto = srv.Puerto }); err != nil {
		t.Fatal(err)
	}
	if s2, _ := reg.Leer(ctx, "casa"); s2.Huella != "" {
		t.Fatal("a new address forgets the confirmed fingerprint")
	}
	if _, err := reg.ConfirmarHuella(ctx, "casa", huella, por); err != nil {
		t.Fatal(err)
	}
}

func TestLosArgumentosLleganCitadosYUnaFallaSeDice(t *testing.T) {
	ctx := context.Background()
	srv := servidorprueba.Nuevo(t, eco)
	reg, cs, _ := preparar(t, srv)
	_, _ = reg.ConfirmarHuella(ctx, "casa", srv.Huella, "jose")
	var out strings.Builder
	if err := cs.Ejecutar(ctx, "casa", []string{"docker", "run", "-e", "A=it's $HOME; rm -rf /"}, &out); err != nil {
		t.Fatal(err)
	}
	if want := `'docker' 'run' '-e' 'A=it'\''s $HOME; rm -rf /'`; strings.TrimSpace(out.String()) != want {
		t.Fatalf("command = %q, want %q", out.String(), want)
	}
	err := cs.Ejecutar(ctx, "casa", []string{"false"}, io.Discard)
	var exit *ssh.ExitError
	if !errors.As(err, &exit) || exit.ExitStatus() != 1 {
		t.Fatalf("err = %v, want exit status 1", err)
	}
}

func TestLlegaAUnServicioQueSoloEscuchaEnElServidorYEncuentraUnPuertoLibre(t *testing.T) {
	ctx := context.Background()
	srv := servidorprueba.Nuevo(t, eco)
	reg, cs, _ := preparar(t, srv)
	_, _ = reg.ConfirmarHuella(ctx, "casa", srv.Huella, "jose")
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "hola desde el servidor") }))
	defer web.Close()
	conn, err := cs.Dial(ctx, "casa", "tcp", strings.TrimPrefix(web.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "GET / HTTP/1.0\r\nHost: x\r\n\r\n")
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	if string(body) != "hola desde el servidor" {
		t.Fatalf("body = %q", body)
	}
	port, err := cs.PuertoLibre(ctx, "casa")
	if err != nil || port <= 0 {
		t.Fatalf("free port = %d, %v", port, err)
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatalf("the port given must be free: %v", err)
	}
	ln.Close()
}

func TestValidarYCambiar(t *testing.T) {
	ctx := context.Background()
	reg := &servidor.Registro{Caja: &caja{}}
	for _, s := range []servidor.Servidor{
		{Nombre: "Casa", Host: "nas.lan", Usuario: "deploy"},
		{Nombre: "casa", Host: "nas lan", Usuario: "deploy"},
		{Nombre: "casa", Host: "nas.lan", Usuario: "Deploy; rm"},
		{Nombre: "casa", Host: "nas.lan", Usuario: "deploy", Puerto: 70000},
	} {
		if _, err := reg.Crear(ctx, s); err == nil {
			t.Errorf("%+v should not be valid", s)
		}
	}
	if _, err := reg.Crear(ctx, servidor.Servidor{Nombre: "casa", Host: "192.168.1.20", Usuario: "deploy"}); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Crear(ctx, servidor.Servidor{Nombre: "casa", Host: "192.168.1.21", Usuario: "deploy"}); !errors.Is(err, servidor.ErrYaExiste) {
		t.Fatalf("err = %v, want ErrYaExiste", err)
	}
	_, _ = reg.ConfirmarHuella(ctx, "casa", "SHA256:abc", "jose")
	s, _ := reg.Cambiar(ctx, "casa", func(s *servidor.Servidor) { s.Usuario = "otro"; s.Huella = "SHA256:trampa" })
	if s.Huella != "SHA256:abc" || s.Usuario != "otro" {
		t.Fatalf("changing the user keeps the fingerprint, and the fingerprint is not changed this way: %+v", s)
	}
	s, _ = reg.Cambiar(ctx, "casa", func(s *servidor.Servidor) { s.Host = "192.168.1.30" })
	if s.Huella != "" {
		t.Fatal("another host forgets the confirmed fingerprint: it may be another machine")
	}
	if _, err := reg.ConfirmarHuella(ctx, "casa", "abc", "jose"); err == nil {
		t.Fatal("a fingerprint looks like SHA256:…")
	}
	if err := reg.Borrar(ctx, "casa"); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Firmante(ctx, "casa"); !errors.Is(err, servidor.ErrNoExiste) {
		t.Fatal("removing a server removes its key")
	}
	if _, err := (&servidor.Registro{}).Listar(ctx); !errors.Is(err, servidor.ErrSinCaja) {
		t.Fatal("without the sealed store there are no servers")
	}
}

func TestLeerServicios(t *testing.T) {
	salida := `cron.service                loaded active running Regular background program processing daemon
docker.service              loaded active running Docker Application Container Engine
● jellyfin.service          loaded active running Jellyfin Media Server
pihole-FTL.service          loaded active running Pi-hole FTL
ssh.service                 loaded active running OpenBSD Secure Shell server
user@1000.service           loaded active running User Manager for UID 1000
`
	got := servidor.LeerServicios(salida)
	if len(got) != 2 || got[0].Nombre != "jellyfin" || got[0].Descripcion != "Jellyfin Media Server" || got[1].Nombre != "pihole-FTL" || got[1].Estado != "running" {
		t.Fatalf("services = %+v", got)
	}
}

func TestLeerPaquetes(t *testing.T) {
	svcs := []servidor.ServicioSistema{{Nombre: "jellyfin"}, {Nombre: "nginx"}, {Nombre: "a-mano"}}
	salida := "os\tdebian\t12\t12 (bookworm)\n" +
		"svc\tnginx\tnginx-core\tnginx\t1.22.1-9+deb12u2\n" +
		"svc\tjellyfin\tjellyfin-server\t\t10.10.3+deb12\n" +
		"svc\tdesconocido\tx\tx\t1\n" +
		"svc\ta-mano\t\t\t\n"
	servidor.LeerPaquetes(salida, svcs)
	if j := svcs[0]; j.Paquete != "jellyfin-server" || j.Fuente != "jellyfin-server" || j.Version != "10.10.3+deb12" || j.Ecosistema != "Debian:12" {
		t.Fatalf("jellyfin = %+v", j)
	}
	if n := svcs[1]; n.Paquete != "nginx-core" || n.Fuente != "nginx" || n.Version != "1.22.1-9+deb12u2" {
		t.Fatalf("nginx = %+v", n)
	}
	if svcs[2].Paquete != "" {
		t.Fatalf("a-mano = %+v", svcs[2])
	}

	// rpm: a version, and no ecosystem OSV names this way.
	fedora := []servidor.ServicioSistema{{Nombre: "caddy"}}
	servidor.LeerPaquetes("os\tfedora\t41\t41 (Server Edition)\nsvc\tcaddy\tcaddy\t\t2.8.4-1.fc41\n", fedora)
	if c := fedora[0]; c.Paquete != "caddy" || c.Version != "2.8.4-1.fc41" || c.Ecosistema != "" || c.Fuente != "" {
		t.Fatalf("caddy = %+v", c)
	}
}

func TestEcosistema(t *testing.T) {
	for _, c := range []struct{ id, vid, ver, want string }{
		{"debian", "12", "12 (bookworm)", "Debian:12"},
		{"debian", "11.5", "", "Debian:11"},
		{"ubuntu", "24.04", "24.04.1 LTS (Noble Numbat)", "Ubuntu:24.04:LTS"},
		{"ubuntu", "24.10", "24.10 (Oracular Oriole)", "Ubuntu:24.10"},
		{"debian", "", "", ""},
		{"fedora", "41", "41", ""},
		{"raspbian", "11", "11 (bullseye)", ""},
	} {
		if got := servidor.Ecosistema(c.id, c.vid, c.ver); got != c.want {
			t.Errorf("Ecosistema(%q, %q, %q) = %q, want %q", c.id, c.vid, c.ver, got, c.want)
		}
	}
}
