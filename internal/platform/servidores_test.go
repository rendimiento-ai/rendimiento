package platform

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/destino"
	"github.com/rendimiento-ai/rendimiento/internal/motor"
	"github.com/rendimiento-ai/rendimiento/internal/servidor"
	"github.com/rendimiento-ai/rendimiento/internal/servidor/servidorprueba"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

type cajaMem struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (c *cajaMem) Leer(_ context.Context, n string) ([]byte, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[n]
	return v, ok, nil
}

func (c *cajaMem) Guardar(_ context.Context, n string, v []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string][]byte{}
	}
	c.m[n] = v
	return nil
}

func (c *cajaMem) Borrar(_ context.Context, n string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.m, n)
	return nil
}

// ambientesAnotados keeps what was asked of the platform's own place.
type ambientesAnotados struct {
	mu    sync.Mutex
	puts  []string
	borra []string
}

func (a *ambientesAnotados) Put(_ context.Context, app *store.App, _, amb string, _ spec.Spec, _ *store.EnvironmentVersion) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.puts = append(a.puts, app.Name+"/"+amb)
	return nil
}
func (a *ambientesAnotados) List(context.Context, string) ([]string, error) { return nil, nil }
func (a *ambientesAnotados) Delete(_ context.Context, app, amb string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.borra = append(a.borra, app+"/"+amb)
	return nil
}

// An environment whose spec names a server deploys there, over SSH, and
// what ran for it where the platform runs its apps goes; destino.yaml says
// so. One that names none stays where it was.
func TestUnAmbienteConServidorSeDespliegaAhi(t *testing.T) {
	ctx := context.Background()
	srv := servidorprueba.Nuevo(t, func(cmd string, out io.Writer) int {
		if strings.HasPrefix(cmd, "'docker' 'ps'") || strings.HasPrefix(cmd, "'docker' 'network'") {
			return 0
		}
		fmt.Fprintln(out, "no")
		return 1
	})
	caja := &cajaMem{}
	reg := &servidor.Registro{Caja: caja}
	s, err := reg.Crear(ctx, servidor.Servidor{Nombre: "casa", Host: srv.Host, Puerto: srv.Puerto, Usuario: "deploy"})
	if err != nil {
		t.Fatal(err)
	}
	srv.Permitir(t, s.LlavePublica)
	if _, err := reg.ConfirmarHuella(ctx, "casa", srv.Huella, "jose"); err != nil {
		t.Fatal(err)
	}
	base := &ambientesAnotados{}
	loc := &destino.Local{Motor: &motor.Motor{Bin: "docker", Exec: func(context.Context, string, []string, io.Writer) error { return nil }}, Caja: caja}
	p := &Platform{Destino: loc, Ambientes: base, Log: slog.New(slog.DiscardHandler),
		Servidores: &destino.Servidores{Clientes: &servidor.Clientes{Registro: reg}, Caja: caja,
			Secretos: func(context.Context, string, string) (map[string]string, error) { return map[string]string{}, nil }}}

	sp := spec.Spec{Services: []spec.Service{{Name: "web", Port: 3000, Domain: "tienda.example.com"}},
		Environments: []spec.Environment{{Name: "pruebas", Server: "casa"}, {Name: "ensayo"}}}
	sp.Default()
	app := &store.App{ID: 1, Name: "tienda", Spec: sp}

	if d := p.destinoAmbiente(app, sp, "pruebas"); d.Tipo != "servidor" || d.Servidor != "casa" || d.Namespace != "" {
		t.Fatalf("destino.yaml of pruebas = %+v", d)
	}
	if d := p.destinoAmbiente(app, sp, "ensayo"); d.Tipo != "local" || d.Servidor != "" {
		t.Fatalf("destino.yaml of ensayo = %+v", d)
	}
	if d := p.destinoAmbiente(app, sp, spec.Production); d.Tipo != "local" {
		t.Fatalf("destino.yaml of production = %+v", d)
	}

	amb := p.ambientes()
	env, _ := sp.EnvironmentNamed("pruebas")
	v := &store.EnvironmentVersion{AppID: 1, Ambiente: "pruebas", Number: 5, Spec: sp, Images: map[string]string{"web": "registry.example.lan/tienda@sha256:5"}}
	if err := amb.Put(ctx, app, "", "pruebas", spec.EnvironmentOf(sp, env), v); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		corrio := false
		for _, c := range srv.Ejecutados() {
			if strings.HasPrefix(c, "'docker' 'network'") {
				corrio = true
			}
		}
		if corrio {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the server ran nothing for pruebas: %v", srv.Ejecutados())
		}
		time.Sleep(20 * time.Millisecond)
	}
	base.mu.Lock()
	if len(base.puts) != 0 || strings.Join(base.borra, ",") != "tienda/pruebas" {
		t.Fatalf("the platform's own place: puts %v, deletes %v (pruebas moved to the server)", base.puts, base.borra)
	}
	base.mu.Unlock()

	env2, _ := sp.EnvironmentNamed("ensayo")
	v2 := &store.EnvironmentVersion{AppID: 1, Ambiente: "ensayo", Number: 5, Spec: sp, Images: v.Images}
	if err := amb.Put(ctx, app, "", "ensayo", spec.EnvironmentOf(sp, env2), v2); err != nil {
		t.Fatal(err)
	}
	base.mu.Lock()
	defer base.mu.Unlock()
	if strings.Join(base.puts, ",") != "tienda/ensayo" {
		t.Fatalf("ensayo names no server: it runs where the platform runs its apps, puts %v", base.puts)
	}
}

// Without the sealed store there are no servers, and the platform says so.
func TestSinCajaNoHayServidores(t *testing.T) {
	p := &Platform{Log: slog.New(slog.DiscardHandler)}
	if _, err := p.ListarServidores(context.Background()); err != ErrSinServidores {
		t.Fatalf("err = %v", err)
	}
	if _, ok := p.ambientes().(conServidores); ok {
		t.Fatal("without servers the environments run as before")
	}
}
