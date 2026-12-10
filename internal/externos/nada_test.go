package externos

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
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
