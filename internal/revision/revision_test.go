package revision

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/osv"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// fakeOSV answers advisories by "package version".
type fakeOSV struct {
	avisos map[string][]osv.AvisoLote
	asked  []osv.Consulta
	err    error
}

func (f *fakeOSV) Lote(_ context.Context, qs []osv.Consulta) ([][]osv.AvisoLote, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.asked = append(f.asked, qs...)
	out := make([][]osv.AvisoLote, len(qs))
	for i, q := range qs {
		out[i] = f.avisos[q.Paquete+" "+strings.TrimLeft(q.Version, "=v")]
	}
	return out, nil
}

var hoy = time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)

const lockNpm = `{"lockfileVersion": 3, "packages": {"": {"name": "app"},
 "node_modules/lodash": {"version": "4.17.20"}, "node_modules/express": {"version": "4.21.2"}}}`

// A critical advisory on any lockfile's dependency stops the deploy, with
// its category, evidence and the version that fixes it; a high one warns.
func TestDependenciaCriticaDetiene(t *testing.T) {
	f := &fakeOSV{avisos: map[string][]osv.AvisoLote{
		"lodash 4.17.20":  {{Aviso: osv.Aviso{ID: "GHSA-crit", Resumen: "Prototype pollution", Severidad: "critical"}, Arreglos: []string{"4.17.21", "3.0.0"}}},
		"express 4.21.2":  {{Aviso: osv.Aviso{ID: "GHSA-high", Severidad: "high"}}},
		"requests 2.31.0": {{Aviso: osv.Aviso{ID: "PYSEC-1"}}},
	}}
	files := map[string][]byte{
		"web/package-lock.json": []byte(lockNpm),
		"web/package.json":      []byte(`{"dependencies": {"lodash": "^4.17.0"}}`),
		"api/requirements.txt":  []byte("requests==2.31.0\nflask>=3\n"),
	}
	r := Revisar(context.Background(), Entrada{Archivos: files, OSV: f, Hoy: hoy})
	if !r.Detenida {
		t.Fatalf("a critical advisory should stop the deploy: %+v", r)
	}
	d := r.Detienen()
	if len(d) != 1 || d[0].Evidencia.Aviso != "GHSA-crit" || d[0].OWASP != A06 || d[0].Evidencia.Archivo != "web/package-lock.json" {
		t.Fatalf("detienen = %+v", d)
	}
	if !strings.Contains(d[0].Fix, "4.17.21") {
		t.Fatalf("the fix should name the version that fixes it: %q", d[0].Fix)
	}
	// The manifest beside a lockfile is not asked (it has ranges), nor flask's range.
	for _, q := range f.asked {
		if q.Paquete == "flask" || q.Version == "^4.17.0" {
			t.Fatalf("asked a range: %+v", q)
		}
	}
	var sinGravedad bool
	for _, h := range r.Hallazgos {
		if h.Evidencia.Aviso == "PYSEC-1" {
			sinGravedad = h.Gravedad == Media && !h.Detiene
		}
	}
	if !sinGravedad {
		t.Fatalf("an advisory with no severity counts as medium and warns: %+v", r.Hallazgos)
	}
	if r.Hallazgos[0].Evidencia.Aviso != "GHSA-crit" {
		t.Fatalf("what stops goes first: %+v", r.Hallazgos[0])
	}
}

// A person's pass lets the finding through: the review no longer stops.
func TestPaseDejaPasar(t *testing.T) {
	f := &fakeOSV{avisos: map[string][]osv.AvisoLote{"lodash 4.17.20": {{Aviso: osv.Aviso{ID: "GHSA-crit", Severidad: "CRITICAL"}}}}}
	files := map[string][]byte{"package-lock.json": []byte(lockNpm)}
	r := Revisar(context.Background(), Entrada{Archivos: files, OSV: f, Hoy: hoy})
	if !r.Detenida {
		t.Fatal("should stop")
	}
	pase := Pase{ID: 7, Huella: r.Detienen()[0].Huella, Reason: "not reachable: lodash only runs in the build", Por: "p0dxD"}
	r2 := Revisar(context.Background(), Entrada{Archivos: files, OSV: f, Hoy: hoy, Pases: []Pase{pase}})
	if r2.Detenida || len(r2.Detienen()) != 0 || r2.Hallazgos[0].Pase == nil || r2.Hallazgos[0].Pase.Por != "p0dxD" {
		t.Fatalf("a pass should let it through: %+v", r2)
	}
}

// Without OSV the review says the dependencies were not looked at, never
// that they are clean; and an OSV that fails says so too.
func TestSinOSVLoDice(t *testing.T) {
	files := map[string][]byte{"package-lock.json": []byte(lockNpm)}
	r := Revisar(context.Background(), Entrada{Archivos: files, Hoy: hoy})
	if len(r.NoRevisado) != 1 || !strings.Contains(r.NoRevisado[0], "not looked at") || r.Detenida {
		t.Fatalf("no OSV: %+v", r)
	}
	r = Revisar(context.Background(), Entrada{Archivos: files, Hoy: hoy, OSV: &fakeOSV{err: errors.New("osv: 503")}})
	if len(r.NoRevisado) != 1 || !strings.Contains(r.NoRevisado[0], "503") {
		t.Fatalf("OSV failing: %+v", r)
	}
	// Nothing to look up: nothing to say.
	r = Revisar(context.Background(), Entrada{Archivos: map[string][]byte{"main.go": []byte("package main")}, Hoy: hoy})
	if len(r.NoRevisado) != 0 {
		t.Fatalf("no dependencies: %+v", r.NoRevisado)
	}
}

// A test secret in a branch stops; one in a test file with example does
// not; a placeholder never does. The secret is never shown whole.
func TestSecretos(t *testing.T) {
	token := "ghp_" + strings.Repeat("aB3dE5", 6) // 36 characters after the prefix
	files := map[string][]byte{
		"config.py":                []byte("GITHUB_TOKEN = \"" + token + "\"\n"),
		"tests/test_api.py":        []byte("# example\nKEY = \"AKIA" + "ABCDEFGHIJKLMNOP\"  # example key\n"),
		"settings.py":              []byte("SECRET_KEY = os.environ.get(\"SECRET_KEY\", \"changeme-please-now\")\n"),
		"server.js":                []byte("const apiKey = \"q8Z2xL0pR7vT4mN1\";\n"),
		".env.example":             []byte("API_KEY=your-api-key-here\n"),
		"node_modules/x/index.js":  []byte("const t = \"" + token + "\""),
		"deploy/id_rsa":            []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nabc\n"),
		"internal/x/firma_test.go": []byte("const k = `-----BEGIN RSA PRIVATE KEY-----`\n"),
		// Code is not a value: a language that quotes its literals.
		"internal/x/forja.go": []byte("package x\nfunc f() {\n\tf.secrets = map[int64]*Secret{}\n\treq.MaxTokens = min(2*req.MaxTokens, 4096)\n\tsecret := &corev1.Secret{ObjectMeta: m}\n}\n"),
		// A token made up by hand: letters or digits one after the other.
		"internal/x/vigia_test.go": []byte("var m = \"token=ghp_" + "abcdefghijklmnopqrstuvwxyz0123456789AB\"\n"),
		// Unquoted in an .env file is still a value.
		"deploy/.env": []byte("API_TOKEN=q8Z2xL0pR7vT4mN1\n"),
	}
	r := Revisar(context.Background(), Entrada{Archivos: files, Hoy: hoy})
	got := map[string]Hallazgo{}
	for _, h := range r.Hallazgos {
		if h.Clase == Secreto {
			got[h.Evidencia.Archivo] = h
		}
	}
	for _, want := range []string{"config.py", "server.js", "deploy/id_rsa", "deploy/.env"} {
		h, ok := got[want]
		if !ok || !h.Detiene || h.OWASP != A07 || h.Evidencia.Linea != 1 {
			t.Errorf("%s: %+v (found %v)", want, h, ok)
		}
	}
	for _, not := range []string{"tests/test_api.py", "settings.py", ".env.example", "node_modules/x/index.js", "internal/x/firma_test.go", "internal/x/forja.go", "internal/x/vigia_test.go"} {
		if _, ok := got[not]; ok {
			t.Errorf("%s should not be a secret: %+v", not, got[not])
		}
	}
	if m := got["config.py"].Evidencia.Muestra; m != "ghp_… (40)" || strings.Contains(m, "aB3dE5") {
		t.Fatalf("the secret must be masked: %q", m)
	}
	if !r.Detenida {
		t.Fatal("a secret stops the deploy")
	}
	// A known key in a test file without example still stops.
	r = Revisar(context.Background(), Entrada{Archivos: map[string][]byte{"tests/test_s3.py": []byte("KEY = \"AKIA" + "QWERTYUIOPASDFGH\"\n")}, Hoy: hoy})
	if !r.Detenida {
		t.Fatalf("a real-looking key in a test without example stops: %+v", r.Hallazgos)
	}
}

// Insecure settings in the code warn, each with its category and line.
func TestConfiguracion(t *testing.T) {
	files := map[string][]byte{
		"app.py":       []byte("from flask import Flask\napp = Flask(__name__)\napp.config['SESSION_COOKIE_SECURE'] = False\nCORS(app, origins=\"*\", supports_credentials=True)\nif __name__ == '__main__':\n    app.run(debug=True)\n"),
		"client.go":    []byte("package x\nvar c = &tls.Config{InsecureSkipVerify: true}\n"),
		"cookies.js":   []byte("res.cookie('sid', id, { httpOnly: false, sameSite: 'none' });\n"),
		"commented.go": []byte("package x\n// InsecureSkipVerify: true is never used here\n"),
		"secure.js":    []byte("// nothing to do with sessions\nconst o = { secure: false };\n"),
		// A mark with its reason keeps the line quiet; a bare one does not.
		"registry.go": []byte("package x\nvar a = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // the home registry's self-signed certificate\nvar b = &tls.Config{InsecureSkipVerify: true} //nolint:gosec\n"),
		"mirror.py":   []byte("requests.get(u, verify=False)  # nosec B501 -- the internal mirror's own CA\n"),
		// Sentences about cookies are not cookie settings; a header is.
		"words.go":  []byte("package x\nvar t = M(\"A cookie with SameSite=None\")\nvar r = M(\"SameSite=None sends the cookie with requests other sites make.\")\n"),
		"header.go": []byte("package x\n// the session cookie\nvar h = \"sid=1; SameSite=None; Secure\"\n"),
	}
	r := Revisar(context.Background(), Entrada{Archivos: files, Hoy: hoy})
	want := map[string]bool{"app.py:3": false, "app.py:4": false, "app.py:6": false, "client.go:2": false, "cookies.js:1": false, "registry.go:3": false, "header.go:3": false}
	for _, h := range r.Hallazgos {
		if h.Clase != Configuracion {
			continue
		}
		if h.Detiene || h.OWASP == "" || h.Fix == "" {
			t.Errorf("configuration warns, with its category and fix: %+v", h)
		}
		k := h.Evidencia.Archivo + ":" + strconv.Itoa(h.Evidencia.Linea)
		if _, ok := want[k]; !ok {
			t.Errorf("unexpected finding %s: %+v", k, h)
		}
		want[k] = true
	}
	for k, seen := range want {
		if !seen {
			t.Errorf("missing %s", k)
		}
	}
	if r.Detenida {
		t.Fatal("configuration only warns")
	}
}

// rendimiento.yaml: a literal secret stops, debugging and HTTPS off warn.
func TestPlataforma(t *testing.T) {
	sp := spec.Spec{Services: []spec.Service{{
		Name: "web", Domain: "app.example.com",
		Env:     map[string]string{"DEBUG": "true", "DB_PASSWORD": "Zx81kLm0qP3rT7vW", "LOG_LEVEL": "info", "API_TOKEN": "${API_TOKEN}"},
		Ingress: &spec.IngressOptions{Annotations: map[string]string{"nginx.ingress.kubernetes.io/ssl-redirect": "false"}},
	}}}
	r := Revisar(context.Background(), Entrada{Spec: sp, Hoy: hoy})
	var secreto, debug, https bool
	for _, h := range r.Hallazgos {
		switch {
		case h.Clase == Secreto && strings.Contains(h.Title, "DB_PASSWORD"):
			secreto = h.Detiene && !strings.Contains(h.Evidencia.Muestra, "Zx81kLm0qP3rT7vW")
		case strings.Contains(h.Title, "Debugging"):
			debug = !h.Detiene
		case strings.Contains(h.Title, "HTTPS"):
			https = h.OWASP == A02
		case strings.Contains(h.Title, "API_TOKEN"):
			t.Errorf("a variable reference is not a secret: %+v", h)
		}
	}
	if !secreto || !debug || !https {
		t.Fatalf("secreto %v debug %v https %v: %+v", secreto, debug, https, r.Hallazgos)
	}
}

// Images: no version, and runtimes past their end of life, warn.
func TestImagenes(t *testing.T) {
	files := map[string][]byte{
		"Dockerfile":     []byte("FROM golang:1.23 AS build\nRUN go build\nFROM node:latest\nFROM build AS final\nFROM python:3.13-slim\nFROM ${BASE}\n"),
		"api/Dockerfile": []byte("FROM docker.io/library/python:3.8.18-slim@sha256:abc\n"),
		"go.mod":         []byte("module x\n\ngo 1.24\n"),
		".nvmrc":         []byte("22\n"),
	}
	sp := spec.Spec{Services: []spec.Service{{Name: "db", Image: "postgres:12-alpine"}}}
	r := Revisar(context.Background(), Entrada{Archivos: files, Spec: sp, Hoy: hoy})
	var titles []string
	for _, h := range r.Hallazgos {
		if h.Clase == Imagen {
			titles = append(titles, h.Title)
		}
	}
	got := strings.Join(titles, " | ")
	for _, want := range []string{"golang 1.23 is past", "node:latest has no version", "python 3.8 is past", "golang 1.24 is past", "postgres 12 is past"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	for _, not := range []string{"python 3.13", "node 22", "build"} {
		if strings.Contains(got, not) {
			t.Errorf("%q should not be a finding: %s", not, got)
		}
	}
	if r.Detenida {
		t.Fatal("images only warn")
	}
}
