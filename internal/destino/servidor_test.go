package destino

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/servidor"
	"github.com/rendimiento-ai/rendimiento/internal/servidor/servidorprueba"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

type cajaSegura struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (c *cajaSegura) Leer(_ context.Context, n string) ([]byte, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[n]
	return v, ok, nil
}

func (c *cajaSegura) Guardar(_ context.Context, n string, v []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string][]byte{}
	}
	c.m[n] = v
	return nil
}

func (c *cajaSegura) Borrar(_ context.Context, n string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.m, n)
	return nil
}

// descitar undoes servidor.Citar: the server's shell gets each argument in
// single quotes.
func descitar(cmd string) []string {
	var out []string
	var cur strings.Builder
	dentro, hay := false, false
	for i := 0; i < len(cmd); i++ {
		ch := cmd[i]
		switch {
		case ch == '\'' && !dentro:
			dentro, hay = true, true
		case ch == '\'' && dentro:
			dentro = false
		case ch == '\\' && !dentro && i+1 < len(cmd):
			i++
			cur.WriteByte(cmd[i])
		case ch == ' ' && !dentro:
			if hay {
				out = append(out, cur.String())
				cur.Reset()
				hay = false
			}
		default:
			cur.WriteByte(ch)
		}
	}
	if hay {
		out = append(out, cur.String())
	}
	return out
}

// servidorConDocker is a test SSH server whose docker is the fake engine:
// a service it runs answers HTTP on the port it publishes on the server's
// 127.0.0.1 (this machine's, here).
func servidorConDocker(t *testing.T, e *engine) *servidorprueba.Servidor {
	t.Helper()
	return servidorprueba.Nuevo(t, func(cmd string, out io.Writer) int {
		args := descitar(cmd)
		switch {
		case len(args) > 1 && args[0] == "systemctl":
			fmt.Fprintln(out, "jellyfin.service loaded active running Jellyfin Media Server")
			fmt.Fprintln(out, "ssh.service loaded active running OpenBSD Secure Shell server")
			return 0
		case len(args) > 4 && args[0] == "sh" && args[1] == "-c":
			// The packages of the services named after the script.
			fmt.Fprintf(out, "os\tdebian\t12\t12 (bookworm)\nsvc\t%s\tjellyfin-server\t\t10.10.3+deb12\n", args[4])
			return 0
		case len(args) == 0 || args[0] != "docker":
			return 127
		}
		args = args[1:]
		if args[0] == "run" {
			for i, a := range args {
				if a == "-p" && i+1 < len(args) {
					parts := strings.Split(args[i+1], ":")
					escucharEn(t, parts[0], parts[1])
				}
			}
		}
		if err := e.exec(context.Background(), "docker", args, out); err != nil {
			fmt.Fprintln(out, err)
			return 1
		}
		return 0
	})
}

func escucharEn(t *testing.T, host, port string) {
	if host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(host, port))
	if err != nil {
		return
	}
	srv := &httptest.Server{Listener: ln, Config: &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "hola desde el servidor")
	}), ReadHeaderTimeout: time.Second}}
	srv.Start()
	t.Cleanup(srv.Close)
}

// An environment on a server runs as containers of the server's Docker,
// over SSH: the ports are the server's, the health check and the proxy
// reach them through the SSH connection, and the secrets come from where
// the platform keeps them. Nothing runs before its fingerprint is
// confirmed.
func TestUnAmbienteCorreEnElServidorPorSSH(t *testing.T) {
	ctx := context.Background()
	e := &engine{containers: map[string]*fakeContainer{}}
	srv := servidorConDocker(t, e)
	caja := &cajaSegura{}
	reg := &servidor.Registro{Caja: caja}
	s, err := reg.Crear(ctx, servidor.Servidor{Nombre: "casa", Host: srv.Host, Puerto: srv.Puerto, Usuario: "deploy", Publicar: true})
	if err != nil {
		t.Fatal(err)
	}
	srv.Permitir(t, s.LlavePublica)
	leidos := []string{}
	var mu sync.Mutex
	ss := &Servidores{Clientes: &servidor.Clientes{Registro: reg}, Caja: caja,
		Secretos: func(_ context.Context, app, nombre string) (map[string]string, error) {
			mu.Lock()
			leidos = append(leidos, app+"/"+nombre)
			mu.Unlock()
			if nombre == "llaves-pruebas" {
				return map[string]string{"API_KEY": "de-pruebas"}, nil
			}
			return map[string]string{}, nil
		}}
	l, err := ss.Local(ctx, "casa")
	if err != nil {
		t.Fatal(err)
	}
	l.Esperar = 5 * time.Second

	sp := spec.Spec{Services: []spec.Service{{Name: "web", Port: 3000, Domain: "tienda.example.com", Secrets: []string{"llaves"},
		Health: &spec.Health{Path: "/salud"}}}, Environments: []spec.Environment{{Name: "pruebas"}}}
	sp.Default()
	env, _ := sp.EnvironmentNamed("pruebas")
	rel := &store.Release{Number: 3, Spec: spec.EnvironmentOf(sp, env), Images: map[string]string{"web": "registry.example.lan/tienda-web@sha256:3"}}

	// Before its fingerprint is confirmed nothing runs, and the reason says so.
	if err := l.DesplegarAmbiente(ctx, "tienda", "pruebas", rel); err != nil {
		t.Fatal(err)
	}
	msg := waitEstado(t, l, NombreAmbiente("tienda", "pruebas"), 3, Fallida)
	if !strings.Contains(msg, "fingerprint has not been confirmed") || !strings.Contains(msg, srv.Huella) {
		t.Fatalf("message %q should ask to confirm %s", msg, srv.Huella)
	}
	if got := srv.Ejecutados(); len(got) != 0 {
		t.Fatalf("ran %v before the fingerprint was confirmed", got)
	}

	if _, err := reg.ConfirmarHuella(ctx, "casa", srv.Huella, "jose"); err != nil {
		t.Fatal(err)
	}
	rel.Number = 4
	if err := l.DesplegarAmbiente(ctx, "tienda", "pruebas", rel); err != nil {
		t.Fatal(err)
	}
	if msg := waitEstado(t, l, NombreAmbiente("tienda", "pruebas"), 4, Sana); msg != "" {
		t.Fatalf("message %q", msg)
	}
	web := e.containers["tienda-pruebas-web-r4"]
	if web == nil || web.env["API_KEY"] != "de-pruebas" || web.image != "registry.example.lan/tienda-web@sha256:3" {
		t.Fatalf("the environment's container on the server: %+v", web)
	}
	mu.Lock()
	if strings.Join(leidos, ",") != "tienda/llaves-pruebas" {
		t.Fatalf("secrets read: %v (only the environment's variant)", leidos)
	}
	mu.Unlock()
	corrio := false
	for _, c := range srv.Ejecutados() {
		if strings.HasPrefix(c, "'docker' 'run'") && strings.Contains(c, "'0.0.0.0:") {
			corrio = true
		}
	}
	if !corrio {
		t.Fatalf("the server did not run the service published on its network: %v", srv.Ejecutados())
	}

	// Its address is the server's, and the proxy reaches it over SSH.
	port := web.labels[etPuerto]
	if got := ss.Direccion(ctx, "casa", "tienda", "pruebas"); got != "http://"+net.JoinHostPort(srv.Host, port)+"/" {
		t.Fatalf("address %q", got)
	}
	if _, err := strconv.Atoi(port); err != nil {
		t.Fatalf("port label %q", port)
	}
	req := httptest.NewRequest(http.MethodGet, "http://tienda-pruebas.localhost/", nil)
	rec := httptest.NewRecorder()
	l.Proxy().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "hola desde el servidor" {
		t.Fatalf("proxy: %d %q", rec.Code, rec.Body.String())
	}

	if got, err := l.Ambientes(ctx, "tienda"); err != nil || len(got) != 1 || got[0] != "pruebas" {
		t.Fatalf("environments on the server: %v %v", got, err)
	}
	c, err := ss.Corre(ctx, "casa", func(string) bool { return true })
	if err != nil || len(c.Servicios) != 1 || c.Servicios[0].Nombre != "jellyfin" ||
		c.Servicios[0].Version != "10.10.3+deb12" || c.Servicios[0].Ecosistema != "Debian:12" {
		t.Fatalf("what runs on the server: %+v %v", c, err)
	}
	if err := l.QuitarAmbiente(ctx, "tienda", "pruebas"); err != nil {
		t.Fatal(err)
	}
	if e.containers["tienda-pruebas-web-r4"] != nil {
		t.Fatal("removing the environment leaves its container on the server")
	}
}
