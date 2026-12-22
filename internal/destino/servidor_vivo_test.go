package destino

// A live check of «servers of one's own» against a real machine: real SSH,
// real Docker. It is skipped unless SERVIDOR_VIVO names the machine:
//
//	SERVIDOR_VIVO=127.0.0.1 SERVIDOR_VIVO_USUARIO=deploy \
//	SERVIDOR_VIVO_CARPETA=/an/empty/folder SERVIDOR_VIVO_HUELLAS="SHA256:… SHA256:…" \
//	go test ./internal/destino -run TestServidorVivo -v
//
// It writes the key to add to the server's authorized_keys in
// <folder>/llave.pub and waits for <folder>/listo. It only touches the
// containers, volume and network of an app called «prueba-vivo», and removes
// them when it ends.

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/servidor"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

func TestServidorVivo(t *testing.T) {
	host := os.Getenv("SERVIDOR_VIVO")
	if host == "" {
		t.Skip("SERVIDOR_VIVO is not set: it needs a real server with Docker")
	}
	carpeta := os.Getenv("SERVIDOR_VIVO_CARPETA")
	ctx := context.Background()
	caja := &cajaSegura{}
	reg := &servidor.Registro{Caja: caja}
	s, err := reg.Crear(ctx, servidor.Servidor{Nombre: "vivo", Host: host, Usuario: os.Getenv("SERVIDOR_VIVO_USUARIO")})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(carpeta, "llave.pub"), []byte(s.LlavePublica+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for fin := time.Now().Add(5 * time.Minute); ; time.Sleep(200 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(carpeta, "listo")); err == nil {
			break
		}
		if time.Now().After(fin) {
			t.Fatal("nobody put the key on the server")
		}
	}
	cs := &servidor.Clientes{Registro: reg}
	ss := &Servidores{Clientes: cs, Caja: caja, Secretos: func(context.Context, string, string) (map[string]string, error) { return map[string]string{}, nil }}

	// The first time it only shows the fingerprint; it is one of the machine's.
	p, err := cs.Probar(ctx, "vivo")
	if err != nil || p.Estado != servidor.PruebaSinConfirmar || !strings.Contains(os.Getenv("SERVIDOR_VIVO_HUELLAS"), p.Huella) {
		t.Fatalf("first try: %+v %v", p, err)
	}
	// Another fingerprint than the confirmed one stops everything.
	if _, err := reg.ConfirmarHuella(ctx, "vivo", "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "prueba"); err != nil {
		t.Fatal(err)
	}
	if q, err := cs.Probar(ctx, "vivo"); err != nil || q.Estado != servidor.PruebaCambio {
		t.Fatalf("with another fingerprint: %+v %v", q, err)
	}
	if err := cs.Ejecutar(ctx, "vivo", []string{"docker", "ps"}, &bytes.Buffer{}); err == nil {
		t.Fatal("a command ran on a server with another fingerprint")
	}
	if _, err := reg.ConfirmarHuella(ctx, "vivo", p.Huella, "prueba"); err != nil {
		t.Fatal(err)
	}
	cs.Olvidar("vivo")
	if p, err = cs.Probar(ctx, "vivo"); err != nil || p.Estado != servidor.PruebaOK || p.Docker == "" {
		t.Fatalf("confirmed: %+v %v", p, err)
	}
	t.Logf("connected: Docker %s, systemd %v", p.Docker, p.Systemd)

	const app, amb = "prueba-vivo", "pruebas"
	nombre := NombreAmbiente(app, amb)
	l, err := ss.Local(ctx, "vivo")
	if err != nil {
		t.Fatal(err)
	}
	l.Esperar = 90 * time.Second
	corre := func(args ...string) string {
		t.Helper()
		var b bytes.Buffer
		if err := cs.Ejecutar(ctx, "vivo", append([]string{"docker"}, args...), &b); err != nil {
			t.Fatalf("docker %v: %v\n%s", args, err, b.String())
		}
		return strings.TrimSpace(b.String())
	}
	if n := corre("ps", "-aq", "--filter", "label="+etApp+"="+nombre); n != "" {
		t.Fatalf("there are containers of %s already: %s", nombre, n)
	}
	antes := corre("ps", "--format", "{{.ID}} {{.Names}}")
	t.Cleanup(func() {
		if err := l.QuitarAmbiente(ctx, app, amb); err != nil {
			t.Error(err)
		}
		for _, args := range [][]string{{"ps", "-aq"}, {"volume", "ls", "-q"}, {"network", "ls", "-q"}} {
			if n := corre(append(args, "--filter", "name="+nombre)...); n != "" {
				t.Errorf("left behind by docker %v: %s", args, n)
			}
		}
		if despues := corre("ps", "--format", "{{.ID}} {{.Names}}"); despues != antes {
			t.Errorf("the other containers changed:\n%s\n---\n%s", antes, despues)
		}
	})

	sp := spec.Spec{Services: []spec.Service{{Name: "web", Port: 80, Needs: []spec.Need{{Kind: spec.NeedPostgres}}, Health: &spec.Health{Path: "/health"}}},
		Environments: []spec.Environment{{Name: amb, Server: "vivo"}}}
	sp.Default()
	env, _ := sp.EnvironmentNamed(amb)
	pone := func(n int64, imagen string, puerto int, quiere Estado) string {
		t.Helper()
		e := spec.EnvironmentOf(sp, env)
		e.Services = append([]spec.Service(nil), e.Services...)
		e.Services[0].Port = puerto
		inicio := time.Now()
		if err := l.DesplegarAmbiente(ctx, app, amb, &store.Release{Number: n, Spec: e, Images: map[string]string{"web": imagen}}); err != nil {
			t.Fatal(err)
		}
		for fin := time.Now().Add(5 * time.Minute); time.Now().Before(fin); time.Sleep(300 * time.Millisecond) {
			est, msg, err := l.Estado(ctx, nombre, n)
			if err == nil && est != Pendiente {
				if est != quiere {
					t.Fatalf("version %d is %v (%s), want %v", n, est, msg, quiere)
				}
				t.Logf("version %d: %v in %s %s", n, est, time.Since(inicio).Round(100*time.Millisecond), msg)
				return msg
			}
		}
		t.Fatalf("version %d did not end", n)
		return ""
	}
	// What a person gets through the proxy, and the version that runs.
	responde := func(version string) {
		t.Helper()
		rec := httptest.NewRecorder()
		l.Proxy().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://"+nombre+".localhost/", nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Hostname:") {
			t.Fatalf("proxy: %d %q", rec.Code, rec.Body.String())
		}
		// A version that failed is said first and taken away next.
		for fin := time.Now().Add(15 * time.Second); ; time.Sleep(200 * time.Millisecond) {
			c := corre("ps", "--format", "{{.Names}} {{.Image}}", "--filter", "label="+etApp+"="+nombre, "--filter", "label="+etParte+"=service")
			if strings.HasSuffix(c, ":"+version) && !strings.Contains(c, "\n") {
				return
			}
			if time.Now().After(fin) {
				t.Fatalf("runs %q, want only %s", c, version)
			}
		}
	}
	const v1, v2 = "traefik/whoami:v1.10.4", "traefik/whoami:v1.11.0"
	pone(1, v1, 80, Sana)
	responde("v1.10.4")
	if pub := corre("ps", "--format", "{{.Ports}}", "--filter", "label="+etApp+"="+nombre); strings.Contains(pub, "0.0.0.0") {
		t.Fatalf("published on the network without being asked: %s", pub)
	}
	psql := func(q string) string {
		return corre("exec", nombre+"-postgres", "sh", "-c", `psql -At -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "`+q+`"`)
	}
	// Its Postgres starts beside it: it may take a moment to answer.
	for fin := time.Now().Add(60 * time.Second); ; time.Sleep(500 * time.Millisecond) {
		err := cs.Ejecutar(ctx, "vivo", []string{"docker", "exec", nombre + "-postgres", "pg_isready", "-h", "127.0.0.1"}, &bytes.Buffer{})
		if err == nil {
			break
		}
		if time.Now().After(fin) {
			t.Fatalf("its Postgres does not answer: %v", err)
		}
	}
	psql("create table marca(n int); insert into marca values (348)")
	pone(2, v2, 80, Sana)
	responde("v1.11.0")
	// A version that never answers is taken away; the one before stays.
	l.Esperar = 8 * time.Second
	if msg := pone(3, v2, 81, Fallida); msg == "" {
		t.Error("a failed version does not say why")
	}
	responde("v1.11.0")
	l.Esperar = 90 * time.Second
	pone(4, v1, 80, Sana)
	responde("v1.10.4")
	if got := psql("select n from marca"); got != "348" {
		t.Fatalf("the data after going back: %q", got)
	}
	c, err := ss.Corre(ctx, "vivo", func(a string) bool { return a == app })
	if err != nil {
		t.Fatal(err)
	}
	conVersion := 0
	for _, x := range c.Servicios {
		if x.Version != "" {
			conVersion++
		}
	}
	t.Logf("what runs there: %d of ours, %d of no project, %d services of the system (%d with a version)", c.Nuestros, len(c.Sueltos), len(c.Servicios), conVersion)
}
