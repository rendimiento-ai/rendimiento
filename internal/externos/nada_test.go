package externos

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/osv"
)

func TestNadaExternoValores(t *testing.T) {
	for v, want := range map[string]bool{"1": true, "true": true, "ON": true, " yes ": true, "sí": true, "": false, "0": false, "off": false, "no": false} {
		if got := NadaExterno(v); got != want {
			t.Errorf("NadaExterno(%q) = %v, want %v", v, got, want)
		}
	}
}

// fuera answers every public name with a public address, and the home's
// with private ones.
func fuera() resolver {
	r := resolver{}
	for _, h := range []string{"rendimiento.ai", "api.github.com", "github.com", "api.anthropic.com", "api.resend.com",
		"api.cloudflare.com", "gitlab.com", "api.bitbucket.org", "s3.example.com", "otel.example.com", "umami.example.com", "ollama.example.com"} {
		r[h] = []string{"203.0.113.10"}
	}
	r["ollama.ia"] = []string{"10.43.12.7"}
	r["garage.storage"] = []string{"10.43.80.2"}
	r["git.example.lan"] = []string{"192.168.1.30"}
	return r
}

// Each dependency that points outside is refused with its own message,
// which names the setting to change; what is local passes.
func TestGuardiaRechazaCadaDependencia(t *testing.T) {
	var log bytes.Buffer
	g := &Guardia{On: true, Resolver: fuera(), Log: slog.New(slog.NewTextHandler(&log, nil))}
	ctx := context.Background()
	for _, c := range []struct{ id, address, variable, host string }{
		{"forja", "https://api.github.com", "GITHUB_API_URL", "api.github.com"},
		{"login", "https://github.com", "GITHUB_URL", "github.com"},
		{"forja-gitlab.com", "https://gitlab.com", "", "gitlab.com"},
		{"forja-api.bitbucket.org", "https://api.bitbucket.org", "", "api.bitbucket.org"},
		{"ia", "api.anthropic.com", "AI_PLATFORM_KEY", "api.anthropic.com"},
		{"ia-local", "http://ollama.example.com:11434", "AI_LOCAL_URL", "ollama.example.com"},
		{"correo", "api.resend.com", "RESEND_API_KEY", "api.resend.com"},
		{"dns", "api.cloudflare.com", "CLOUDFLARE_API_TOKEN", "api.cloudflare.com"},
		{"senales", "https://rendimiento.ai/api/senales", "SENALES", "rendimiento.ai"},
		{"versiones", "https://api.github.com", "GITHUB_API_URL", "api.github.com"},
		{"archivo", "s3.example.com:443", "LOG_ARCHIVE_ENDPOINT", "s3.example.com"},
		{"telemetria", "https://otel.example.com/v1/traces", "TELEMETRY_ENDPOINT", "otel.example.com"},
		{"visitas", "https://umami.example.com", "UMAMI_URL", "umami.example.com"},
	} {
		r := g.Revisar(ctx, c.id, c.address, c.variable)
		if r == nil {
			t.Errorf("%s (%s) was not refused", c.id, c.address)
			continue
		}
		if r.Host != c.host || r.ID != c.id {
			t.Errorf("%s: refusal %+v", c.id, r)
		}
		msg := r.Error()
		if !strings.HasPrefix(msg, "NADA_EXTERNO=1: rendimiento does not use "+c.host+", which is outside") {
			t.Errorf("%s: message %q", c.id, msg)
		}
		if c.variable != "" && !strings.Contains(msg, "point "+c.variable+" to a local address") {
			t.Errorf("%s: the message does not name %s: %q", c.id, c.variable, msg)
		}
		if !strings.Contains(log.String(), "dependency="+c.id) {
			t.Errorf("%s: not in the log", c.id)
		}
	}
	if n := len(g.Rechazos()); n != 13 {
		t.Errorf("%d refusals kept, want 13", n)
	}
	// Asking again (each use of a GitLab connected, each call to a model)
	// still refuses, but the log says it once.
	antes := strings.Count(log.String(), "dependency=forja ")
	if !g.Rechaza(ctx, "forja", "https://api.github.com", "GITHUB_API_URL") {
		t.Error("refused once, then allowed")
	}
	if strings.Count(log.String(), "dependency=forja ") != antes || len(g.Rechazos()) != 13 {
		t.Error("a refusal is written once")
	}
}

func TestGuardiaDejaLoLocal(t *testing.T) {
	g := &Guardia{On: true, Resolver: fuera()}
	ctx := context.Background()
	for _, a := range []string{"http://ollama.ia:11434", "https://git.example.lan", "garage.storage:3900", "10.0.0.4:9000", "nas.local", ""} {
		if r := g.Revisar(ctx, "x", a, "X"); r != nil {
			t.Errorf("%q refused: %v", a, r)
		}
	}
	if len(g.Rechazos()) != 0 {
		t.Error("nothing local is kept as refused")
	}
}

func TestGuardiaApagada(t *testing.T) {
	ctx := context.Background()
	var nada *Guardia
	if nada.Rechaza(ctx, "forja", "https://api.github.com", "GITHUB_API_URL") || nada.Activa() || nada.Rechazos() != nil {
		t.Error("a nil Guardia refuses nothing")
	}
	off := &Guardia{Resolver: fuera()}
	if off.Rechaza(ctx, "forja", "https://api.github.com", "GITHUB_API_URL") || off.Activa() {
		t.Error("a Guardia not On refuses nothing")
	}
}

// With NADA_EXTERNO=1 «What leaves here» says refused, not external: the
// section is green when nothing goes out, and each row keeps its setting.
func TestListaNadaExterno(t *testing.T) {
	e := casa()
	e.NadaExterno = true
	e.Telemetria = "https://otel.example.com"
	deps := Lista(context.Background(), e, fuera())
	for _, d := range deps {
		if d.Estado == Externo {
			t.Errorf("%s still goes outside (%s)", d.ID, d.Host)
		}
	}
	m := porID(deps)
	for _, id := range []string{"forja", "login", "ia", "correo", "dns", "senales", "versiones", "telemetria", "avisos"} {
		if d := m[id]; d.Estado != Rechazado {
			t.Errorf("%s: %s, want refused", id, d.Estado)
		}
	}
	if d := m["forja"]; d.Variable != "GITHUB_API_URL" {
		t.Errorf("forja's setting: %q", d.Variable)
	}
	for _, id := range []string{"ia-local", "archivo", "fuentes"} {
		if d := m[id]; d.Estado != Local {
			t.Errorf("%s: %s, want local", id, d.Estado)
		}
	}
	x := &Externos{Lista: func(ctx context.Context) []Dependencia { return Lista(ctx, e, fuera()) }, NadaExterno: true}
	v := x.Ver(context.Background())
	// 9, and the builds' 8 (4 kinds of package, 4 registries of images)
	// with no mirror.
	if v.Externas != 0 || v.Rechazadas != 17 || !v.NadaExterno {
		t.Errorf("view: %d external, %d refused, mode %v", v.Externas, v.Rechazadas, v.NadaExterno)
	}
	// A refused host is still tried by the test: it shows it does not get out.
	visto := false
	for _, r := range Destinos(deps) {
		if r.Host == "api.github.com" && r.Configurado {
			visto = true
		}
	}
	if !visto {
		t.Error("a refused dependency is still tried by the test")
	}
}

// With NADA_EXTERNO=1 the mirror of OSV at home answers the advisories
// (encargo 169): its row is local, goes nowhere, and says the date of each
// dump and which is old; osv.dev is still tried by the test, as something
// that must not get out, not as configured.
func TestListaEspejoOSV(t *testing.T) {
	ctx := context.Background()
	e := casa()
	e.NadaExterno, e.AvisosEnCasa, e.DiasOSV = true, true, 7
	hoy := time.Now().UTC()
	e.EspejoOSV = func(context.Context) ([]osv.Volcado, error) {
		return []osv.Volcado{
			{Ecosistema: "npm", Fecha: hoy.AddDate(0, 0, -2), Avisos: 900, Estado: "listo"},
			{Ecosistema: "PyPI", Fecha: hoy.AddDate(0, 0, -30), Avisos: 400, Estado: "listo"},
			{Ecosistema: "Go", Estado: "pendiente"},
		}, nil
	}
	deps := Lista(ctx, e, fuera())
	d := porID(deps)["avisos"]
	if d.Estado != Local || d.Host != "" || d.Libro != "environment/espejo-osv/" {
		t.Fatalf("avisos with the mirror at home: %+v", d)
	}
	if len(d.Volcados) != 2 || d.Volcados[0].Ecosistema != "npm" || d.Volcados[0].Viejo ||
		d.Volcados[1].Ecosistema != "PyPI" || !d.Volcados[1].Viejo || d.Volcados[0].Fecha != hoy.AddDate(0, 0, -2).Format("2006-01-02") {
		t.Errorf("dumps %+v", d.Volcados)
	}
	probado := false
	for _, r := range Destinos(deps) {
		if r.Host == "api.osv.dev" {
			probado = true
			if r.Configurado {
				t.Error("osv.dev counted as configured with the mirror at home")
			}
		}
	}
	if !probado {
		t.Error("the test does not try osv.dev: it would not show that nothing goes there")
	}
	// With no dump yet, still local, and it says the advisories are not looked at.
	e.EspejoOSV = nil
	d = porID(Lista(ctx, e, fuera()))["avisos"]
	if d.Estado != Local || len(d.Volcados) != 0 || !strings.Contains(d.Note, "not looked at") {
		t.Errorf("empty mirror: %+v", d)
	}
}
