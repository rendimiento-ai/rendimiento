package revision

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// copiaDePrueba is a running copy: the app's handler behind what the
// platform's ingress puts (its headers), at an HTTPS address, with plain
// HTTP that redirects (or not).
type copiaDePrueba struct {
	tls, plano *httptest.Server
	mu         sync.Mutex
	metodos    map[string]bool
	cuerpos    int
}

func nuevaCopia(t *testing.T, app http.Handler, plataforma map[string]string, redirige bool) *copiaDePrueba {
	t.Helper()
	c := &copiaDePrueba{metodos: map[string]bool{}}
	c.tls = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		c.metodos[r.Method] = true
		if r.ContentLength > 0 {
			c.cuerpos++
		}
		c.mu.Unlock()
		for k, v := range plataforma {
			w.Header().Set(k, v)
		}
		app.ServeHTTP(w, r)
	}))
	t.Cleanup(c.tls.Close)
	c.plano = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if redirige {
			http.Redirect(w, r, c.tls.URL+r.URL.Path, http.StatusPermanentRedirect)
			return
		}
		app.ServeHTTP(w, r)
	}))
	t.Cleanup(c.plano.Close)
	return c
}

func (c *copiaDePrueba) entrada(esperados map[string]string) EntradaViva {
	pool := x509.NewCertPool()
	pool.AddCert(c.tls.Certificate())
	return EntradaViva{Publica: c.tls.URL, PublicaHTTP: c.plano.URL, Encabezados: esperados, HTTP: c.tls.Client(), Raices: pool, Hoy: hoy}
}

// appLimpia answers its page, its health and a 404 for the rest; its
// session cookie has every flag.
func appLimpia() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "sesion", Value: "abc", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><body>hola</body></html>"))
	})
	mux.HandleFunc("/salud", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	return mux
}

func titulos(r Revision) string {
	var ts []string
	for _, h := range r.Hallazgos {
		ts = append(ts, h.Title)
	}
	return strings.Join(ts, " | ")
}

// A clean app, with no headers of its own, shows the platform's and gives
// no finding; the review only made GET and OPTIONS requests, with no body.
func TestVivaLimpiaMuestraLosEncabezadosDeLaPlataforma(t *testing.T) {
	plat := (&spec.Spec{}).SecurityHeaders(true)
	c := nuevaCopia(t, appLimpia(), plat, true)
	r := RevisarViva(context.Background(), c.entrada(plat))
	if len(r.Hallazgos) != 0 || r.Detenida {
		t.Fatalf("a clean app gives no finding: %s", titulos(r))
	}
	got := strings.Join(r.Revisado, "; ")
	for _, h := range []string{"Content-Security-Policy", "X-Frame-Options", "Strict-Transport-Security", "X-Content-Type-Options"} {
		if !strings.Contains(got, h) {
			t.Errorf("revisado should show the platform's %s: %s", h, got)
		}
	}
	if !strings.Contains(got, "TLS 1.3") || !strings.Contains(got, "plain HTTP sent to HTTPS") {
		t.Errorf("revisado should say TLS and the redirect: %s", got)
	}
	if len(r.NoRevisado) != 0 {
		t.Errorf("nothing left unseen: %v", r.NoRevisado)
	}
	for m := range c.metodos {
		if m != http.MethodGet && m != http.MethodOptions {
			t.Errorf("the review made a %s request", m)
		}
	}
	if c.cuerpos != 0 {
		t.Errorf("the review sent %d bodies", c.cuerpos)
	}
}

// An app that exposes its .env and a debugger: the .env stops it, with the
// request and what came back, its variables' names and never their values.
func TestVivaEnvYDepuradorExpuestos(t *testing.T) {
	plat := (&spec.Spec{}).SecurityHeaders(true)
	app := http.NewServeMux()
	app.Handle("/", appLimpia())
	app.HandleFunc("/.env", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("DATABASE_URL=postgres://db.example/app\nSECRET_KEY=changeme-example-value\n"))
	})
	app.HandleFunc("/debug", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html><title>Werkzeug Debugger</title></html>"))
	})
	c := nuevaCopia(t, app, plat, true)
	r := RevisarViva(context.Background(), c.entrada(plat))
	if !r.Detenida {
		t.Fatalf("an open .env stops it: %s", titulos(r))
	}
	var env, dbg *Hallazgo
	for i, h := range r.Hallazgos {
		switch h.Huella {
		case huella("corriendo", "env"):
			env = &r.Hallazgos[i]
		case huella("corriendo", "consola"):
			dbg = &r.Hallazgos[i]
		}
	}
	if env == nil || dbg == nil {
		t.Fatalf("want the .env and the debugger: %s", titulos(r))
	}
	if env.Gravedad != Critica || !env.Detiene || env.OWASP != A05 || env.Clase != Corriendo {
		t.Errorf(".env = %+v", env)
	}
	if !strings.HasPrefix(env.Evidencia.Peticion, "GET https://") || !strings.HasSuffix(env.Evidencia.Peticion, "/.env") {
		t.Errorf("the evidence says the request: %q", env.Evidencia.Peticion)
	}
	if !strings.Contains(env.Evidencia.Respuesta, "DATABASE_URL=…") || strings.Contains(env.Evidencia.Respuesta, "postgres") || strings.Contains(env.Evidencia.Respuesta, "changeme") {
		t.Errorf("the evidence shows the names, never the values: %q", env.Evidencia.Respuesta)
	}
	if env.Evidencia.Donde() != env.Evidencia.Peticion {
		t.Errorf("donde = %q", env.Evidencia.Donde())
	}
	if !dbg.Detiene || !strings.Contains(dbg.Evidencia.Respuesta, "Werkzeug Debugger") {
		t.Errorf("debugger = %+v", dbg)
	}
	// A pass lets them through, as in the code review.
	r = RevisarViva(context.Background(), func() EntradaViva {
		in := c.entrada(plat)
		in.Pases = []Pase{{Huella: env.Huella}, {Huella: dbg.Huella}}
		return in
	}())
	if r.Detenida {
		t.Errorf("passes let it through: %+v", r.Detienen())
	}
}

// A single-page app answers its index to every path: none of it is taken
// for an open endpoint, an admin page or a private route.
func TestVivaAppDeUnaPaginaNoEsRuido(t *testing.T) {
	plat := (&spec.Spec{}).SecurityHeaders(true)
	app := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>App</title></head><body><div id="root"></div><script src="/assets/app.js"></script></body></html>`))
	})
	c := nuevaCopia(t, app, plat, true)
	in := c.entrada(plat)
	in.Privadas = []string{"/cuenta", "/admin/usuarios"}
	r := RevisarViva(context.Background(), in)
	if len(r.Hallazgos) != 0 {
		t.Fatalf("a single-page app gives no finding: %s", titulos(r))
	}
}

// An admin page and a private route that answer with a page of their own
// and no password field are findings; one that asks for a password is not.
func TestVivaAdminYRutaPrivadaSinIngreso(t *testing.T) {
	app := http.NewServeMux()
	app.Handle("/", appLimpia())
	app.HandleFunc("/admin", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html><h1>Panel</h1><table><tr><td>usuarios</td></tr></table></html>"))
	})
	app.HandleFunc("/cuenta", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html><h1>Su cuenta</h1><p>pedidos</p></html>"))
	})
	app.HandleFunc("/perfil", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html><form><input type="password" name="p"></form></html>`))
	})
	app.HandleFunc("/pedidos", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/login", http.StatusFound)
	})
	c := nuevaCopia(t, app, nil, true)
	in := c.entrada(nil)
	in.Privadas = []string{"/cuenta", "/perfil", "/pedidos"}
	r := RevisarViva(context.Background(), in)
	got := titulos(r)
	if !strings.Contains(got, "An admin page answers without signing in: /admin") {
		t.Errorf("want the admin page: %s", got)
	}
	if !strings.Contains(got, "private answers without signing in: /cuenta") {
		t.Errorf("want /cuenta: %s", got)
	}
	if strings.Contains(got, "/perfil") || strings.Contains(got, "/pedidos") {
		t.Errorf("a login form or a redirect asks for a sign-in: %s", got)
	}
	if r.Detenida {
		t.Errorf("these only warn")
	}
}

// CORS that echoes any origin with credentials, cookies without their
// flags, a trace in an error and the server's version: each a finding, and
// a cookie's value never shows.
func TestVivaCorsCookiesYErrores(t *testing.T) {
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" {
			w.Header().Set("Access-Control-Allow-Origin", o)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		}
		w.Header().Set("Server", "Werkzeug/2.0.1 Python/3.9")
		if r.URL.Path != "/" {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("Traceback (most recent call last):\n  File \"/srv/app/main.py\", line 3"))
			return
		}
		w.Header().Add("Set-Cookie", "sesion=valor-que-no-se-muestra; Path=/")
		_, _ = w.Write([]byte("hola"))
	})
	c := nuevaCopia(t, app, nil, true)
	r := RevisarViva(context.Background(), c.entrada(nil))
	por := map[string]Hallazgo{}
	for _, h := range r.Hallazgos {
		por[h.Huella] = h
	}
	if h, ok := por[huella("corriendo", "cors-credenciales")]; !ok || h.Gravedad != Alta {
		t.Errorf("want CORS with credentials: %s", titulos(r))
	}
	ck, ok := por[huella("corriendo", "cookie", "sesion")]
	if !ok || ck.Gravedad != Media || !strings.Contains(ck.Title, "Secure, HttpOnly, SameSite") {
		t.Errorf("want the cookie without its flags: %+v", ck)
	}
	if strings.Contains(ck.Evidencia.Respuesta, "valor") {
		t.Errorf("a cookie's value never shows: %q", ck.Evidencia.Respuesta)
	}
	if _, ok := por[huella("corriendo", "traza")]; !ok {
		t.Errorf("want the trace: %s", titulos(r))
	}
	if v, ok := por[huella("corriendo", "version", "Server")]; !ok || !strings.Contains(v.Evidencia.Respuesta, "Werkzeug/2.0.1") {
		t.Errorf("want the server's version: %s", titulos(r))
	}
	if r.Detenida {
		t.Errorf("none of these stops it")
	}
}

// Plain HTTP that answers instead of redirecting, and missing platform
// headers, are findings.
func TestVivaSinRedireccionNiEncabezados(t *testing.T) {
	plat := (&spec.Spec{}).SecurityHeaders(true)
	c := nuevaCopia(t, appLimpia(), nil, false)
	r := RevisarViva(context.Background(), c.entrada(plat))
	got := titulos(r)
	if !strings.Contains(got, "Plain HTTP is not sent to HTTPS") || !strings.Contains(got, "Security headers missing") {
		t.Fatalf("want the redirect and the headers: %s", got)
	}
}

// A copy that accepts TLS 1.0 or 1.1 is a finding.
func TestVivaTLSViejo(t *testing.T) {
	c := &copiaDePrueba{metodos: map[string]bool{}}
	c.tls = httptest.NewUnstartedServer(appLimpia())
	c.tls.TLS = &tls.Config{MinVersion: tls.VersionTLS10} //nolint:gosec // a test server that accepts the old versions the review looks for
	c.tls.StartTLS()
	t.Cleanup(c.tls.Close)
	c.plano = httptest.NewServer(http.RedirectHandler("https://example.com/", http.StatusMovedPermanently))
	t.Cleanup(c.plano.Close)
	r := RevisarViva(context.Background(), c.entrada(nil))
	if !strings.Contains(titulos(r), "accepts an old TLS version") {
		t.Fatalf("want the old version: %s", titulos(r))
	}
}

// With no address yet, the review reaches the copy inside the cluster:
// what the address adds is said not seen, and /metrics is not asked for
// (it is Prometheus's there).
func TestVivaSoloServicioInterno(t *testing.T) {
	app := http.NewServeMux()
	app.Handle("/", appLimpia())
	app.HandleFunc("/metrics", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("# HELP http_requests_total x\n# TYPE http_requests_total counter\n"))
	})
	srv := httptest.NewServer(app)
	t.Cleanup(srv.Close)
	r := RevisarViva(context.Background(), EntradaViva{Interna: srv.URL, Hoy: hoy})
	if len(r.Hallazgos) != 0 {
		t.Errorf("metrics inside the cluster are not a finding: %s", titulos(r))
	}
	if len(r.NoRevisado) == 0 || !strings.Contains(r.NoRevisado[0], "headers and TLS") {
		t.Errorf("headers and TLS are said not seen: %v", r.NoRevisado)
	}
	// An address that does not answer: the same, saying why.
	r = RevisarViva(context.Background(), EntradaViva{Publica: "https://127.0.0.1:1", Interna: srv.URL, Hoy: hoy})
	if len(r.NoRevisado) == 0 || !strings.Contains(r.NoRevisado[0], "did not answer") {
		t.Errorf("an address that does not answer is said: %v", r.NoRevisado)
	}
	// At the address, the metrics are a finding.
	c := nuevaCopia(t, app, nil, true)
	r = RevisarViva(context.Background(), c.entrada(nil))
	if !strings.Contains(titulos(r), "metrics answer to anyone") {
		t.Errorf("metrics at the address: %s", titulos(r))
	}
}

// The routes the code marks private: read ones with a guard near them,
// never one with parameters, one that changes something or one written to.
func TestRutasPrivadas(t *testing.T) {
	files := map[string][]byte{
		"app.py": []byte(`@app.route("/cuenta")
@login_required
def cuenta(): pass

@app.route("/publica")
def publica(): pass

@app.route("/logout")
@login_required
def salir(): pass

@app.route("/pedido/<int:id>")
@login_required
def pedido(id): pass

@app.route("/enviar", methods=["POST"])
@login_required
def enviar(): pass
`),
		"server.js":         []byte("app.get('/panel', requireAuth, (req, res) => res.send('x'))\napp.post('/panel/guardar', requireAuth, h)\n"),
		"Ctl.java":          []byte("@PreAuthorize(\"hasRole('ADMIN')\")\n@GetMapping(\"/reportes\")\npublic String r() {}\n"),
		"app_test.py":       []byte("@app.route(\"/de-prueba\")\n@login_required\n"),
		"node_modules/x.js": []byte("app.get('/ajena', requireAuth, h)\n"),
	}
	got := strings.Join(RutasPrivadas(files), " ")
	if got != "/cuenta /panel /reportes" {
		t.Fatalf("RutasPrivadas = %q", got)
	}
}
