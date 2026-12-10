package externos

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/espejos"
)

// resolver answers from a table; a name not in it does not resolve.
type resolver map[string][]string

func (r resolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	ips, ok := r[host]
	if !ok {
		return nil, errors.New("no such host")
	}
	var out []netip.Addr
	for _, s := range ips {
		out = append(out, netip.MustParseAddr(s))
	}
	return out, nil
}

func TestClasificar(t *testing.T) {
	r := resolver{}
	r["s3.example.com"] = []string{"192.168.1.20"}
	r["mixto.example.com"] = []string{"10.0.0.5", "203.0.113.7"}
	r["api.github.com"] = []string{"140.82.112.6"}
	r["tail.example.com"] = []string{"100.101.102.103"}
	// A Service in the same namespace, the cluster's names, the home
	// network's; a name that resolves to the home network; one that does
	// not resolve (outside); Tailscale's range (local).
	for _, c := range []struct {
		host string
		want Estado
	}{
		{"", SinConfigurar},
		{"10.1.2.3", Local},
		{"192.168.1.9", Local},
		{"127.0.0.1", Local},
		{"fd00::1", Local},
		{"8.8.8.8", Externo},
		{"2606:4700::1111", Externo},
		{"garage", Local},
		{"garage.storage.svc", Local},
		{"ollama.ia.svc.cluster.local", Local},
		{"nas.local", Local},
		{"registry.example.lan", Local},
		{"s3.example.com", Local},
		{"mixto.example.com", Externo},
		{"api.github.com", Externo},
		{"nadie.example.com", Externo},
		{"tail.example.com", Local},
	} {
		if got := Clasificar(context.Background(), r, c.host); got != c.want {
			t.Errorf("Clasificar(%q) = %s, want %s", c.host, got, c.want)
		}
	}
}

func TestHostDe(t *testing.T) {
	for _, c := range [][2]string{
		{"https://api.github.com/v3", "api.github.com"},
		{"http://ollama.ia:11434", "ollama.ia"},
		{"garage.storage:3900", "garage.storage"},
		{"otel.example.com", "otel.example.com"},
		{"otel.example.com/v1", "otel.example.com"},
		{"", ""},
	} {
		if got := hostDe(c[0]); got != c[1] {
			t.Errorf("hostDe(%q) = %q, want %q", c[0], got, c[1])
		}
	}
}

// casa is an installation like the one at home: GitHub's App, Resend,
// Cloudflare, the signs of life on, a log archive in the cluster.
func casa() Entrada {
	var e Entrada
	e.GitHubApp = func(context.Context) bool { return true }
	e.IA = func(context.Context) (string, bool) { return "http://ollama.ia:11434", true }
	e.Correo = true
	e.DNS = func(context.Context) string { return "cloudflare" }
	e.SenalesURL = "https://rendimiento.ai/api/senales"
	e.Archivo = "garage.storage:3900"
	return e
}

func porID(deps []Dependencia) map[string]Dependencia {
	m := map[string]Dependencia{}
	for _, d := range deps {
		m[d.ID] = d
	}
	return m
}

func TestListaCasa(t *testing.T) {
	r := resolver{}
	for _, h := range []string{"rendimiento.ai", "api.github.com", "github.com", "api.anthropic.com", "api.resend.com", "api.cloudflare.com", "fonts.googleapis.com"} {
		r[h] = []string{"203.0.113.10"}
	}
	// The cluster's short names (service.namespace) resolve to its
	// addresses through the pod's search domains.
	r["ollama.ia"] = []string{"10.43.12.7"}
	r["garage.storage"] = []string{"10.43.80.2"}
	deps := porID(Lista(context.Background(), casa(), r))
	for _, id := range []string{"forja", "login", "ia", "correo", "dns", "senales", "versiones"} {
		if d := deps[id]; d.Estado != Externo {
			t.Errorf("%s: %s (%s), want external", id, d.Estado, d.Host)
		}
	}
	// The web's fonts come from the image (encargo 111).
	for _, id := range []string{"ia-local", "archivo", "fuentes"} {
		if d := deps[id]; d.Estado != Local {
			t.Errorf("%s: %s (%s), want local", id, d.Estado, d.Host)
		}
	}
	for _, id := range []string{"telemetria", "visitas"} {
		if d := deps[id]; d.Estado != SinConfigurar {
			t.Errorf("%s: %s, want not set up", id, d.Estado)
		}
	}
	if d := deps["forja"]; d.Host != "api.github.com" || d.Variable != "GITHUB_API_URL" || d.Libro == "" {
		t.Errorf("forja: %+v", d)
	}
	if d := deps["senales"]; d.Host != "rendimiento.ai" {
		t.Errorf("senales go to %q", d.Host)
	}
}

func TestListaSenalesApagadas(t *testing.T) {
	e := casa()
	e.SenalesOff = true
	if d := porID(Lista(context.Background(), e, resolver{}))["senales"]; d.Estado != Apagado {
		t.Errorf("SENALES=off: %s", d.Estado)
	}
}

func TestListaSinNada(t *testing.T) {
	deps := porID(Lista(context.Background(), Entrada{}, resolver{}))
	for _, id := range []string{"forja", "login", "ia", "correo", "dns", "archivo", "telemetria", "visitas"} {
		if d := deps[id]; d.Estado != SinConfigurar {
			t.Errorf("%s: %s, want not set up", id, d.Estado)
		}
	}
	if _, ok := deps["ia-local"]; ok {
		t.Error("a local model row with no local model")
	}
}

func TestDestinos(t *testing.T) {
	deps := []Dependencia{
		{ID: "forja", Host: "api.github.com", Estado: Externo},
		{ID: "archivo", Host: "garage.storage", Estado: Local},
		{ID: "correo", Host: "api.resend.com", Estado: SinConfigurar},
		{ID: "senales", Host: "rendimiento.ai", Estado: Apagado},
	}
	got := Destinos(deps)
	if got[0].Host != "api.github.com" || !got[0].Configurado || got[1].Host != "garage.storage" || !got[1].Configurado {
		t.Fatalf("configured first: %+v", got[:2])
	}
	visto := map[string]int{}
	for _, r := range got {
		visto[r.Host]++
	}
	for h, n := range visto {
		if n > 1 {
			t.Errorf("%s %d times", h, n)
		}
	}
	for _, h := range Conocidos {
		if visto[h] != 1 {
			t.Errorf("known %s missing", h)
		}
	}
	for _, r := range got {
		if r.Host == "rendimiento.ai" && r.Configurado {
			t.Error("the signs of life are off: rendimiento.ai is only a known destination")
		}
	}
}

func TestLeer(t *testing.T) {
	destinos := []Resultado{{Host: "api.github.com"}, {Host: "garage.storage"}, {Host: "example.com"}, {Host: "tls.example.com"}, {Host: "nunca.example.com"}}
	msg := strings.Join([]string{
		"api.github.com 0 ",
		"garage.storage 1 wget: download timed out",
		"example.com 1 wget: server returned error: HTTP/1.1 404 Not Found",
		"tls.example.com 1 ssl_client: handshake failed",
	}, "\n")
	got := leer(msg, destinos)
	want := []bool{true, false, true, true, false}
	for i, r := range got {
		if r.Respondio != want[i] {
			t.Errorf("%s: answered %v, want %v (%q)", r.Host, r.Respondio, want[i], r.Detail)
		}
	}
	if got[4].Detail == "" {
		t.Error("a host the pod never got to says so")
	}
}

func TestScriptYPod(t *testing.T) {
	sh := script([]string{"api.github.com", "fd00::1"})
	if !strings.Contains(sh, "'https://api.github.com/'") || !strings.Contains(sh, "'https://[fd00::1]/'") || !strings.Contains(sh, "/dev/termination-log") {
		t.Fatalf("script:\n%s", sh)
	}
	if hostValido.MatchString("x; rm -rf /") || hostValido.MatchString("a'b") || !hostValido.MatchString("api.github.com") {
		t.Error("only names and addresses go in the script")
	}
	p := &Probador{Namespace: "rendimiento-builds", Imagen: "alpine/git:2.47.2", Excluir: []string{"b", "a"}}
	pod := p.pod(sh, 0)
	s := pod.Spec
	if s.AutomountServiceAccountToken == nil || *s.AutomountServiceAccountToken {
		t.Error("the test pod must have no identity")
	}
	if s.SecurityContext == nil || s.SecurityContext.RunAsNonRoot == nil || !*s.SecurityContext.RunAsNonRoot {
		t.Error("the test pod must not run as root")
	}
	c := s.Containers[0].SecurityContext
	if c == nil || c.Capabilities == nil || len(c.Capabilities.Drop) != 1 || *c.AllowPrivilegeEscalation {
		t.Error("the test pod keeps no capabilities")
	}
	if pod.Namespace != "rendimiento-builds" || s.Affinity == nil {
		t.Errorf("where it runs: %s, %+v", pod.Namespace, s.Affinity)
	}
	if v := s.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms[0].MatchExpressions[0].Values; v[0] != "a" || v[1] != "b" {
		t.Errorf("excluded nodes: %v", v)
	}
}

// With the cluster's mirrors, what builds download is local; without, it
// goes to the public registries, and the row says a mirror would help.
func TestListaEspejos(t *testing.T) {
	e := casa()
	e.Espejos = espejos.Espejos{NPM: "http://verdaccio.espejos.svc:4873", Go: "https://athens.example.lan",
		Imagenes: map[string]string{"docker.io": "zot.espejos.svc:5000"}}
	m := porID(Lista(context.Background(), e, fuera()))
	for _, id := range []string{"paquetes-npm", "paquetes-go", "imagenes-docker.io"} {
		if d := m[id]; d.Estado != Local || d.Note != "" || d.Libro != "environment/espejos/" {
			t.Errorf("%s with a mirror: %+v", id, d)
		}
	}
	if d := m["paquetes-npm"]; d.Host != "verdaccio.espejos.svc" || d.Variable != "ESPEJO_NPM" {
		t.Errorf("npm's mirror: %+v", d)
	}
	for _, id := range []string{"paquetes-pip", "paquetes-maven", "imagenes-ghcr.io"} {
		if d := m[id]; d.Estado != Externo || d.Note == "" {
			t.Errorf("%s without a mirror: %+v", id, d)
		}
	}
	if d := m["imagenes-docker.io"]; d.Host != "zot.espejos.svc" {
		t.Errorf("docker.io's mirror: %+v", d)
	}
	if d := porID(Lista(context.Background(), casa(), fuera()))["imagenes-docker.io"]; d.Host != "registry-1.docker.io" {
		t.Errorf("docker.io without a mirror: %+v", d)
	}
}
