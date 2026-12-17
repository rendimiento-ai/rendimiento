package revision

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
)

// ---- With the app running: its copy, as an attacker sees it ----
//
// Encargo 168, decision 303's «Seguridad 3». Once a branch's copy (its pull
// request's, or the short one made for its checks) runs the commit, the
// review looks at it from outside, as anyone could: the security headers
// on its answers (the platform's, from «Seguridad 1», and the app's own),
// its TLS (version, certificate, HTTP sent to HTTPS), what answers without
// signing in and should not (.env, .git, debuggers, actuators, metrics,
// directory listings, open API documentation, admin pages, the routes the
// code marks private), the cookies it really sets, errors that show traces
// or versions, and CORS on its real answers.
//
// It only reads: GET and OPTIONS requests to the copy, never production,
// never a body sent, nothing that writes or deletes. A page that answers
// the same to every path (a single-page app's index) is not taken for an
// open endpoint: each finding needs what the endpoint itself shows (an
// .env's lines, a debugger's console), so the review adds no noise.
//
// Its findings are the same as the code review's: OWASP category,
// severity, evidence (the request and what came back, never a secret's
// value), and a critical one stops the branch from being merged by itself.

// Corriendo is a finding on the running copy.
const Corriendo Clase = "corriendo"

// A01 is OWASP's Broken Access Control.
const A01 = "A01:2021"

// EntradaViva is what a review of a running copy reads.
type EntradaViva struct {
	// Publica is the copy's address (https://host), "" when it has none.
	Publica string
	// PublicaHTTP is the same address over plain HTTP; "" derives it from
	// Publica.
	PublicaHTTP string
	// Interna is the copy's service inside the cluster (http://svc.ns...),
	// used when the address does not answer yet.
	Interna string
	// Encabezados are the security headers the platform puts on the
	// copy's answers (spec.SecurityHeaders), by name.
	Encabezados map[string]string
	// Privadas are paths the code marks as needing a sign-in
	// (RutasPrivadas).
	Privadas []string
	// HTTP makes the requests (nil: its own, with a timeout). Redirects are
	// never followed.
	HTTP *http.Client
	// Raices are the CAs the copy's certificate is checked against (nil:
	// the system's).
	Raices *x509.CertPool
	// Pases are the app's live passes.
	Pases []Pase
	// Hoy is the review's date (for a certificate about to expire).
	Hoy time.Time
}

// maxCuerpo is how much of an answer the review reads.
const maxCuerpo = 64 << 10

// origenAjeno is the Origin the CORS checks send: no site has it.
const origenAjeno = "https://revision.rendimiento.invalid"

// respuesta is one answer the review got.
type respuesta struct {
	metodo string
	url    string
	status int
	header http.Header
	cuerpo []byte
	err    error
}

// peticion is the request, for the evidence.
func (r respuesta) peticion() string { return r.metodo + " " + r.url }

// tipo is the answer's content type, without its parameters.
func (r respuesta) tipo() string {
	t, _, _ := strings.Cut(r.header.Get("Content-Type"), ";")
	return strings.TrimSpace(strings.ToLower(t))
}

// resumen is the answer, for the evidence: status, type and size, never
// its body.
func (r respuesta) resumen() string {
	s := fmt.Sprintf("%d", r.status)
	if t := r.tipo(); t != "" {
		s += " " + t
	}
	return fmt.Sprintf("%s, %d bytes", s, len(r.cuerpo))
}

// sonda makes requests to the copy.
type sonda struct {
	cli *http.Client
}

func (s sonda) pedir(ctx context.Context, metodo, u string, h map[string]string) respuesta {
	r := respuesta{metodo: metodo, url: u}
	req, err := http.NewRequestWithContext(ctx, metodo, u, nil)
	if err != nil {
		r.err = err
		return r
	}
	req.Header.Set("User-Agent", "rendimiento-revision/1")
	for k, v := range h {
		req.Header.Set(k, v)
	}
	resp, err := s.cli.Do(req)
	if err != nil {
		r.err = err
		return r
	}
	defer resp.Body.Close()
	r.status, r.header = resp.StatusCode, resp.Header
	r.cuerpo, _ = io.ReadAll(io.LimitReader(resp.Body, maxCuerpo))
	return r
}

// cliente is the review's HTTP client: in's, or its own; it never follows
// a redirect (a redirect to a login page is an answer).
func cliente(in EntradaViva) *http.Client {
	if in.HTTP != nil {
		c := *in.HTTP
		c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		if c.Timeout == 0 {
			c.Timeout = 10 * time.Second
		}
		return &c
	}
	return &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true,
			TLSClientConfig: &tls.Config{RootCAs: in.Raices, MinVersion: tls.VersionTLS12}},
	}
}

// RevisarViva reviews a running copy from outside. Nothing it does writes.
func RevisarViva(ctx context.Context, in EntradaViva) Revision {
	if in.Hoy.IsZero() {
		in.Hoy = time.Now()
	}
	r := Revision{Cuando: in.Hoy, Revisado: []string{}}
	s := sonda{cli: cliente(in)}
	var out []Hallazgo

	// Where the review looks: the copy's address, as a visitor reaches it,
	// or its service inside the cluster while the address does not answer
	// (then what the address adds, headers and TLS, is not seen).
	base, publica := "", false
	var raiz respuesta
	if in.Publica != "" {
		raiz = s.pedir(ctx, http.MethodGet, strings.TrimRight(in.Publica, "/")+"/", nil)
		if raiz.err == nil {
			base, publica = strings.TrimRight(in.Publica, "/"), true
		}
	}
	if !publica {
		switch {
		case in.Publica != "":
			r.NoRevisado = append(r.NoRevisado, M("the copy's address, its security headers and TLS: %s did not answer (%s)", in.Publica, errCorto(raiz.err)))
		case in.Interna != "":
			r.NoRevisado = append(r.NoRevisado, M("the security headers and TLS: the copy has no address of its own, and they are put at the address"))
		}
		if in.Interna == "" {
			if in.Publica == "" {
				r.NoRevisado = append(r.NoRevisado, M("the running copy: it has no address and no service to reach"))
			}
			return cerrar(r, out, in.Pases)
		}
		base = strings.TrimRight(in.Interna, "/")
		raiz = s.pedir(ctx, http.MethodGet, base+"/", nil)
		if raiz.err != nil {
			r.NoRevisado = append(r.NoRevisado, M("the running copy: it did not answer at %s (%s)", base, errCorto(raiz.err)))
			return cerrar(r, out, in.Pases)
		}
	}

	respuestas := []respuesta{raiz}
	if publica {
		h, vistos := encabezados(raiz, in.Encabezados)
		out = append(out, h...)
		if len(vistos) > 0 {
			r.Revisado = append(r.Revisado, M("the security headers on the copy's answers (%s)", strings.Join(vistos, ", ")))
		} else {
			r.Revisado = append(r.Revisado, M("the security headers on the copy's answers (none came back)"))
		}
		t, revisado, no := revisarTLS(ctx, s, in, base)
		out = append(out, t...)
		r.Revisado = append(r.Revisado, revisado...)
		r.NoRevisado = append(r.NoRevisado, no...)
	}

	// What answers without signing in and should not.
	testigo := s.pedir(ctx, http.MethodGet, base+"/rendimiento-revision-"+azar(), nil)
	respuestas = append(respuestas, testigo)
	abiertos, vistas := expuestos(ctx, s, base, publica, testigo, in.Privadas)
	out = append(out, abiertos...)
	respuestas = append(respuestas, vistas...)
	r.Revisado = append(r.Revisado, M("what answers without signing in (%d paths)", len(vistas)))

	// CORS on its real answers.
	cors := []respuesta{
		s.pedir(ctx, http.MethodGet, base+"/", map[string]string{"Origin": origenAjeno}),
		s.pedir(ctx, http.MethodOptions, base+"/", map[string]string{"Origin": origenAjeno, "Access-Control-Request-Method": "GET"}),
	}
	out = append(out, corsAbierto(cors)...)
	respuestas = append(respuestas, cors...)
	r.Revisado = append(r.Revisado, M("CORS on the copy's answers"))

	out = append(out, cookies(respuestas, strings.HasPrefix(base, "https://"))...)
	r.Revisado = append(r.Revisado, M("the cookies the copy sets"))
	out = append(out, filtraciones(respuestas)...)
	r.Revisado = append(r.Revisado, M("errors that show traces or versions"))
	return cerrar(r, out, in.Pases)
}

// cerrar marks the passes, says whether the review stops, and orders the
// findings, the ones that stop first.
func cerrar(r Revision, out []Hallazgo, pases []Pase) Revision {
	vivos := map[string]Pase{}
	for _, p := range pases {
		vivos[p.Huella] = p
	}
	seen := map[string]bool{}
	for i := range out {
		h := &out[i]
		if seen[h.Huella] {
			continue
		}
		seen[h.Huella] = true
		if p, ok := vivos[h.Huella]; ok {
			h.Pase = &p
		} else if h.Detiene {
			r.Detenida = true
		}
		r.Hallazgos = append(r.Hallazgos, *h)
	}
	if r.Hallazgos == nil {
		r.Hallazgos = []Hallazgo{}
	}
	slices.SortStableFunc(r.Hallazgos, func(a, b Hallazgo) int {
		if a.Detiene != b.Detiene {
			if a.Detiene {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Gravedad.rango(), b.Gravedad.rango())
	})
	return r
}

// azar is a path no app has.
func azar() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// errCorto is an error in a few words.
func errCorto(err error) string {
	if err == nil {
		return ""
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	s := err.Error()
	if len(s) > 120 {
		s = s[:120] + "…"
	}
	return s
}

// ---- Headers ----

// encabezados are the platform's headers missing from the copy's answer
// at its address, and the security headers that came back.
func encabezados(raiz respuesta, esperados map[string]string) ([]Hallazgo, []string) {
	conocidos := []string{"Strict-Transport-Security", "Content-Security-Policy", "X-Frame-Options", "X-Content-Type-Options",
		"Referrer-Policy", "Permissions-Policy", "Cross-Origin-Opener-Policy", "Cross-Origin-Resource-Policy"}
	for k := range esperados {
		if !slices.Contains(conocidos, http.CanonicalHeaderKey(k)) {
			conocidos = append(conocidos, http.CanonicalHeaderKey(k))
		}
	}
	var vistos, faltan []string
	for _, k := range conocidos {
		if raiz.header.Get(k) != "" {
			vistos = append(vistos, k)
		}
	}
	for k := range esperados {
		if raiz.header.Get(k) == "" {
			faltan = append(faltan, http.CanonicalHeaderKey(k))
		}
	}
	if len(faltan) == 0 {
		return nil, vistos
	}
	slices.Sort(faltan)
	return []Hallazgo{{
		Huella: huella("corriendo", "encabezados"), Clase: Corriendo, OWASP: A05, Gravedad: Media,
		Title:     M("Security headers missing from the copy's answers: %s", strings.Join(faltan, ", ")),
		Reason:    M("The platform puts them on every answer at the app's address; missing ones mean the browser does not get those protections (framing, sniffing, downgrading to HTTP)."),
		Fix:       M("Check that the app or its ingress annotations do not remove them; if the app turned one off in rendimiento.yaml (security.headers), say why there."),
		Evidencia: Evidencia{Peticion: raiz.peticion(), Respuesta: raiz.resumen()},
	}}, vistos
}

// ---- TLS ----

// revisarTLS looks at the copy's address over TLS: the certificate (valid,
// not about to expire), an old version accepted, and plain HTTP sent to
// HTTPS. A certificate not issued yet (a new copy's) is said, not found.
func revisarTLS(ctx context.Context, s sonda, in EntradaViva, base string) ([]Hallazgo, []string, []string) {
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" {
		return nil, nil, []string{M("TLS: the copy's address is not HTTPS (%s)", base)}
	}
	host := u.Hostname()
	addr := u.Host
	if u.Port() == "" {
		addr = net.JoinHostPort(host, "443")
	}
	var out []Hallazgo
	var revisado, no []string
	d := &net.Dialer{Timeout: 10 * time.Second}

	conn, err := tls.DialWithDialer(d, "tcp", addr, &tls.Config{ServerName: host, RootCAs: in.Raices, MinVersion: tls.VersionTLS12})
	if err != nil {
		no = append(no, M("the copy's certificate: it is not valid yet, as with a copy whose certificate is still being issued (%s)", errCorto(err)))
	} else {
		st := conn.ConnectionState()
		conn.Close()
		revisado = append(revisado, M("TLS (%s)", tls.VersionName(st.Version)))
		if len(st.PeerCertificates) > 0 {
			hasta := st.PeerCertificates[0].NotAfter
			if hasta.Sub(in.Hoy) < 7*24*time.Hour {
				out = append(out, Hallazgo{
					Huella: huella("corriendo", "certificado"), Clase: Corriendo, OWASP: A02, Gravedad: Media,
					Title:     M("The certificate expires in less than a week (%s)", hasta.UTC().Format("2006-01-02")),
					Reason:    M("When it expires, browsers stop opening the app and clients refuse to connect."),
					Fix:       M("Check that cert-manager renews it: its Certificate and the issuer's events say why it does not."),
					Evidencia: Evidencia{Peticion: "TLS " + addr, Respuesta: M("certificate valid until %s", hasta.UTC().Format(time.RFC3339))},
				})
			}
		}
	}

	// An old version: the handshake gets as far as the certificate, so a
	// version the server accepts shows even if the certificate is not
	// valid yet.
	viejo, err := tls.DialWithDialer(d, "tcp", addr, &tls.Config{ServerName: host, RootCAs: in.Raices,
		MinVersion: tls.VersionTLS10, MaxVersion: tls.VersionTLS11}) //nolint:gosec // the review asks whether the copy accepts TLS 1.0/1.1; it sends nothing over it
	var cert *tls.CertificateVerificationError
	switch {
	case err == nil:
		v := tls.VersionName(viejo.ConnectionState().Version)
		viejo.Close()
		out = append(out, tlsViejo(addr, v))
	case errors.As(err, &cert):
		out = append(out, tlsViejo(addr, "TLS 1.0/1.1"))
	}

	// Plain HTTP is sent to HTTPS.
	plano := in.PublicaHTTP
	if plano == "" {
		plano = "http://" + host
	}
	if r := s.pedir(ctx, http.MethodGet, strings.TrimRight(plano, "/")+"/", nil); r.err == nil {
		loc := r.header.Get("Location")
		if r.status < 300 || r.status > 399 || !strings.HasPrefix(strings.ToLower(loc), "https://") {
			out = append(out, Hallazgo{
				Huella: huella("corriendo", "http"), Clase: Corriendo, OWASP: A02, Gravedad: Media,
				Title:     M("Plain HTTP is not sent to HTTPS"),
				Reason:    M("A visitor who types the address without https stays on plain HTTP, where their requests and cookies can be read."),
				Fix:       M("Leave ssl-redirect on (do not set nginx.ingress.kubernetes.io/ssl-redirect: \"false\"), or redirect in the app."),
				Evidencia: Evidencia{Peticion: r.peticion(), Respuesta: r.resumen()},
			})
		}
		revisado = append(revisado, M("plain HTTP sent to HTTPS"))
	}
	return out, revisado, no
}

func tlsViejo(addr, version string) Hallazgo {
	return Hallazgo{
		Huella: huella("corriendo", "tls-viejo"), Clase: Corriendo, OWASP: A02, Gravedad: Alta,
		Title:     M("The copy's address accepts an old TLS version (%s)", version),
		Reason:    M("TLS 1.0 and 1.1 have known weaknesses and browsers no longer use them; accepting them lets a connection be downgraded."),
		Fix:       M("Accept TLS 1.2 or newer only: ingress-nginx's ssl-protocols, or the app's own TLS settings."),
		Evidencia: Evidencia{Peticion: "TLS " + addr, Respuesta: M("handshake accepted with %s", version)},
	}
}

// ---- What answers without signing in ----

// abierto is one path that must not answer to anyone, and how to tell it
// does: what its answer shows (a page that answers every path the same
// never counts).
type abierto struct {
	rutas []string
	// clave groups paths that are one finding (.git/HEAD and .git/config).
	clave string
	// muestra says whether the answer is the thing itself, and what to show
	// of it (never a value).
	muestra  func(r respuesta) (string, bool)
	owasp    string
	gravedad Gravedad
	detiene  bool
	title    string
	reason   string
	fix      string
	// soloPublica: only at the address (a service may serve it inside the
	// cluster on purpose, as /metrics for Prometheus).
	soloPublica bool
}

var (
	lineaEnv        = regexp.MustCompile(`(?m)^\s*(?:export\s+)?([A-Z][A-Z0-9_]{1,63})\s*=`)
	listadoDir      = regexp.MustCompile(`(?i)<title>\s*(?:Index of /|Directory listing for /)`)
	campoPassword   = regexp.MustCompile(`(?i)type\s*=\s*["']?password`)
	consolaDebug    = regexp.MustCompile(`(?i)(?:Werkzeug Debugger|__debugger__|Interactive Console|django\.views\.debug|You're seeing this error because you have <code>DEBUG = True</code>)`)
	pprofIndice     = regexp.MustCompile(`(?:Types of profiles available|/debug/pprof/goroutine)`)
	prometheusTexto = regexp.MustCompile(`(?m)^# (?:HELP|TYPE) \w+`)
)

// contiene is a muestra that needs a pattern in the answer, and shows it.
func contiene(re *regexp.Regexp) func(respuesta) (string, bool) {
	return func(r respuesta) (string, bool) {
		if m := re.Find(r.cuerpo); m != nil {
			return M("it shows «%s»", recorta(string(m), 60)), true
		}
		return "", false
	}
}

func recorta(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

var abiertos = []abierto{
	{rutas: []string{"/.env"}, clave: "env", owasp: A05, gravedad: Critica, detiene: true,
		muestra: func(r respuesta) (string, bool) {
			ms := lineaEnv.FindAllSubmatch(r.cuerpo, -1)
			if len(ms) < 2 || bytes.Contains(bytes.ToLower(r.cuerpo[:min(len(r.cuerpo), 512)]), []byte("<html")) {
				return "", false
			}
			var nombres []string
			for _, m := range ms {
				if len(nombres) == 5 {
					break
				}
				nombres = append(nombres, string(m[1])+"=…")
			}
			return M("%d variables: %s", len(ms), strings.Join(nombres, ", ")), true
		},
		title:  M("The .env file answers to anyone"),
		reason: M("Whoever asks for /.env gets the app's variables: passwords, keys and addresses of its database and services."),
		fix:    M("Do not copy .env into the image (add it to .dockerignore) and do not serve the app's folder as static files; then revoke what it had."),
	},
	{rutas: []string{"/.git/HEAD", "/.git/config"}, clave: "git", owasp: A05, gravedad: Alta,
		muestra: func(r respuesta) (string, bool) {
			switch {
			case bytes.HasPrefix(bytes.TrimSpace(r.cuerpo), []byte("ref: refs/")):
				return M("it shows «%s»", recorta(string(r.cuerpo), 40)), true
			case bytes.Contains(r.cuerpo, []byte("[core]")):
				return M("it shows «[core]»"), true
			}
			return "", false
		},
		title:  M("The .git folder answers to anyone"),
		reason: M("With .git, anyone can download the code and its history, secrets taken out later included."),
		fix:    M("Add .git to .dockerignore and do not serve the app's folder as static files."),
	},
	{rutas: []string{"/console", "/debug", "/__debug__/"}, clave: "consola", owasp: A05, gravedad: Critica, detiene: true,
		muestra: contiene(consolaDebug),
		title:   M("A debugger answers to anyone"),
		reason:  M("A debugger's page shows the code and its variables, and some (Werkzeug's) run any code someone types in."),
		fix:     M("Turn debugging off in production (DEBUG, FLASK_DEBUG and the like), from a variable that defaults to off."),
	},
	{rutas: []string{"/debug/pprof/"}, clave: "pprof", owasp: A05, gravedad: Alta,
		muestra: contiene(pprofIndice),
		title:   M("Go's profiler (pprof) answers to anyone"),
		reason:  M("pprof shows the program's goroutines, and its heap profile can hold what is in memory, secrets included; it also lets anyone load the CPU."),
		fix:     M("Serve net/http/pprof on a separate port that is not exposed, or behind a sign-in; do not import it on the public mux."),
	},
	{rutas: []string{"/debug/vars"}, clave: "expvar", owasp: A05, gravedad: Media,
		muestra: contiene(regexp.MustCompile(`"(?:memstats|cmdline)"\s*:`)),
		title:   M("Go's expvar answers to anyone"),
		reason:  M("/debug/vars shows the command line the program started with (flags, sometimes secrets) and its memory."),
		fix:     M("Do not register expvar on the public mux; serve it on a port that is not exposed."),
	},
	{rutas: []string{"/actuator/env"}, clave: "actuator-env", owasp: A05, gravedad: Alta,
		muestra: contiene(regexp.MustCompile(`"propertySources"\s*:`)),
		title:   M("Spring's actuator shows the app's configuration to anyone"),
		reason:  M("/actuator/env lists the app's properties and variables; whatever Spring does not mask is there."),
		fix:     M("Expose only health (management.endpoints.web.exposure.include=health), or put the actuator behind a sign-in or on its own port."),
	},
	{rutas: []string{"/actuator"}, clave: "actuator", owasp: A05, gravedad: Media,
		muestra: contiene(regexp.MustCompile(`"_links"\s*:`)),
		title:   M("Spring's actuator answers to anyone"),
		reason:  M("The actuator lists the app's management endpoints; some show its configuration, logs or a heap dump."),
		fix:     M("Expose only health (management.endpoints.web.exposure.include=health), or put the actuator behind a sign-in or on its own port."),
	},
	{rutas: []string{"/metrics"}, clave: "metrics", owasp: A05, gravedad: Baja, soloPublica: true,
		muestra: contiene(prometheusTexto),
		title:   M("The app's metrics answer to anyone at its address"),
		reason:  M("Metrics show the app's routes, versions and load; inside the cluster they are for Prometheus, at the address for anyone."),
		fix:     M("Serve /metrics on a port the ingress does not route, or keep it out of the ingress's paths."),
	},
	{rutas: []string{"/server-status"}, clave: "server-status", owasp: A05, gravedad: Media,
		muestra: contiene(regexp.MustCompile(`Apache Server Status`)),
		title:   M("Apache's server status answers to anyone"),
		reason:  M("It shows the requests being served, with their addresses and paths."),
		fix:     M("Allow /server-status only from inside (Require local), or turn mod_status off."),
	},
	{rutas: []string{"/phpinfo.php", "/info.php"}, clave: "phpinfo", owasp: A05, gravedad: Media,
		muestra: contiene(regexp.MustCompile(`phpinfo\(\)|<title>PHP \d`)),
		title:   M("A phpinfo() page answers to anyone"),
		reason:  M("It shows PHP's version, modules, paths and the server's variables."),
		fix:     M("Delete the file from the image."),
	},
	{rutas: []string{"/", "/static/", "/uploads/", "/files/", "/assets/"}, clave: "listado", owasp: A05, gravedad: Media,
		muestra: contiene(listadoDir),
		title:   M("A folder's listing answers to anyone"),
		reason:  M("A directory listing shows every file in the folder, backups and files not meant to be found included."),
		fix:     M("Turn listings off (autoindex off in nginx, Options -Indexes in Apache, no directory handler in the app)."),
	},
	{rutas: []string{"/openapi.json", "/swagger.json", "/v3/api-docs", "/swagger-ui/", "/swagger-ui.html", "/api-docs", "/docs"}, clave: "api-docs", owasp: A05, gravedad: Baja,
		muestra: contiene(regexp.MustCompile(`"(?:openapi|swagger)"\s*:\s*"\d|swagger-ui|<redoc`)),
		title:   M("The API's documentation answers to anyone"),
		reason:  M("It lists every endpoint and its parameters: a map for whoever looks for one left open. Fine for a public API."),
		fix:     M("If the API is not public, turn the documentation off in production or put it behind a sign-in."),
	},
}

// administracion are admin pages that, answering with a page of their own
// and no password field, answer without a sign-in.
var administracion = []string{"/admin", "/admin/", "/administrator/", "/wp-admin/"}

// expuestos asks for each path that must not answer to anyone, and the
// routes the code marks private: the findings, and the answers.
func expuestos(ctx context.Context, s sonda, base string, publica bool, testigo respuesta, privadas []string) ([]Hallazgo, []respuesta) {
	var out []Hallazgo
	var vistas []respuesta
	pedidas := map[string]respuesta{}
	pedir := func(p string) respuesta {
		if r, ok := pedidas[p]; ok {
			return r
		}
		r := s.pedir(ctx, http.MethodGet, base+p, nil)
		pedidas[p] = r
		vistas = append(vistas, r)
		return r
	}
	for _, a := range abiertos {
		if a.soloPublica && !publica {
			continue
		}
		for _, p := range a.rutas {
			r := pedir(p)
			if r.err != nil || r.status != http.StatusOK || (p != "/" && igualQue(r, testigo)) {
				continue
			}
			m, ok := a.muestra(r)
			if !ok {
				continue
			}
			out = append(out, Hallazgo{
				Huella: huella("corriendo", a.clave), Clase: Corriendo, OWASP: a.owasp, Gravedad: a.gravedad, Detiene: a.detiene,
				Title: a.title, Reason: a.reason, Fix: a.fix,
				Evidencia: Evidencia{Peticion: r.peticion(), Respuesta: r.resumen() + "; " + m},
			})
			break
		}
	}
	for _, p := range administracion {
		r := pedir(p)
		if sinIngreso(r, testigo) {
			out = append(out, Hallazgo{
				Huella: huella("corriendo", "admin"), Clase: Corriendo, OWASP: A01, Gravedad: Media,
				Title:     M("An admin page answers without signing in: %s", p),
				Reason:    M("It answers with a page of its own and asks for no password: whoever finds it may use it."),
				Fix:       M("Put the admin pages behind a sign-in (or take them out of production), and check it on the copy."),
				Evidencia: Evidencia{Peticion: r.peticion(), Respuesta: r.resumen() + "; " + M("no password field")},
			})
			break
		}
	}
	for _, p := range privadas {
		r := pedir(p)
		if sinIngreso(r, testigo) {
			out = append(out, Hallazgo{
				Huella: huella("corriendo", "privada", p), Clase: Corriendo, OWASP: A01, Gravedad: Media,
				Title:     M("A route the code marks private answers without signing in: %s", p),
				Reason:    M("The code puts this route behind a sign-in, yet a request with no session got a page of its own."),
				Fix:       M("Check that the route's guard runs (its order among the middlewares, a path that skips it) and that it answers 401, 403 or a redirect to sign in."),
				Evidencia: Evidencia{Peticion: r.peticion(), Respuesta: r.resumen() + "; " + M("no password field")},
			})
		}
	}
	return out, vistas
}

// sinIngreso says whether an answer is a page of its own, given to whoever
// asks: 200, not the page every path gets, not a login form.
func sinIngreso(r, testigo respuesta) bool {
	return r.err == nil && r.status == http.StatusOK && len(bytes.TrimSpace(r.cuerpo)) > 0 &&
		!igualQue(r, testigo) && !campoPassword.Match(r.cuerpo)
}

// igualQue says whether an answer is the one a path no app has got (a
// single-page app answers its index to every path): the same body, or one
// of nearly the same size and type.
func igualQue(r, testigo respuesta) bool {
	if testigo.err != nil || testigo.status != r.status {
		return false
	}
	if sha256.Sum256(r.cuerpo) == sha256.Sum256(testigo.cuerpo) {
		return true
	}
	a, b := len(r.cuerpo), len(testigo.cuerpo)
	if r.tipo() != testigo.tipo() || a == 0 || b == 0 {
		return false
	}
	diff := a - b
	if diff < 0 {
		diff = -diff
	}
	return diff*50 <= max(a, b) // within 2%
}

// ---- CORS ----

// corsAbierto reads the copy's answers to a request from a site no one
// has: an origin reflected, or every origin, with credentials.
func corsAbierto(rs []respuesta) []Hallazgo {
	for _, r := range rs {
		if r.err != nil {
			continue
		}
		origen := strings.TrimSpace(r.header.Get("Access-Control-Allow-Origin"))
		cred := strings.EqualFold(strings.TrimSpace(r.header.Get("Access-Control-Allow-Credentials")), "true")
		ev := Evidencia{Peticion: r.peticion() + " (Origin: " + origenAjeno + ")",
			Respuesta: fmt.Sprintf("%d; Access-Control-Allow-Origin: %s; Access-Control-Allow-Credentials: %t", r.status, origen, cred)}
		switch {
		case (origen == origenAjeno || origen == "null") && cred:
			return []Hallazgo{{
				Huella: huella("corriendo", "cors-credenciales"), Clase: Corriendo, OWASP: A05, Gravedad: Alta,
				Title:     M("CORS lets any site call the app with the visitor's credentials"),
				Reason:    M("The copy gives back whatever origin asks, with credentials: any site a visitor opens can call the app as them and read the answer."),
				Fix:       M("List the origins that may call the app instead of echoing the request's Origin, or do not send credentials."),
				Evidencia: ev,
			}}
		case origen == "*" && cred:
			return []Hallazgo{{
				Huella: huella("corriendo", "cors-todos"), Clase: Corriendo, OWASP: A05, Gravedad: Media,
				Title:     M("CORS open to every origin, with credentials"),
				Reason:    M("Browsers refuse that pair, so it is broken as it is, and it shows the app meant to let any site send credentials."),
				Fix:       M("List the origins that may call the app instead of *, or do not send credentials."),
				Evidencia: ev,
			}}
		case origen == origenAjeno:
			return []Hallazgo{{
				Huella: huella("corriendo", "cors-refleja"), Clase: Corriendo, OWASP: A05, Gravedad: Baja,
				Title:     M("CORS gives back any origin"),
				Reason:    M("The copy echoes whatever Origin asks: any site may read its answers. Without credentials that is only public data, as with *."),
				Fix:       M("If the answers are not public, list the origins that may call the app."),
				Evidencia: ev,
			}}
		}
	}
	return nil
}

// ---- Cookies ----

// cookies reads the cookies the copy set on the review's requests: each
// one without Secure (over HTTPS), HttpOnly or SameSite. Never a value.
func cookies(rs []respuesta, https bool) []Hallazgo {
	var out []Hallazgo
	seen := map[string]bool{}
	for _, r := range rs {
		if r.err != nil {
			continue
		}
		for _, c := range (&http.Response{Header: r.header}).Cookies() {
			if seen[c.Name] {
				continue
			}
			seen[c.Name] = true
			var falta []string
			g := Baja
			if https && !c.Secure {
				falta, g = append(falta, "Secure"), Media
			}
			if !c.HttpOnly {
				falta = append(falta, "HttpOnly")
			}
			switch c.SameSite {
			case 0:
				falta = append(falta, "SameSite")
			case http.SameSiteNoneMode:
				if !c.Secure {
					g = Media
				}
			}
			if len(falta) == 0 {
				continue
			}
			attrs := []string{c.Name + "=…"}
			if c.Secure {
				attrs = append(attrs, "Secure")
			}
			if c.HttpOnly {
				attrs = append(attrs, "HttpOnly")
			}
			if c.SameSite != 0 {
				attrs = append(attrs, "SameSite")
			}
			out = append(out, Hallazgo{
				Huella: huella("corriendo", "cookie", c.Name), Clase: Corriendo, OWASP: A05, Gravedad: g,
				Title:  M("The cookie %s is set without %s", c.Name, strings.Join(falta, ", ")),
				Reason: M("Without Secure it also travels over plain HTTP; without HttpOnly the page's scripts (and a script injected into it) read it; without SameSite other sites' requests carry it."),
				Fix:    M("Set Secure, HttpOnly (unless the page's scripts must read it) and SameSite=Lax on the cookie where the app makes it."),
				Evidencia: Evidencia{Peticion: r.peticion(),
					Respuesta: M("Set-Cookie: %s", strings.Join(attrs, "; "))},
			})
		}
	}
	return out
}

// ---- Errors that show too much ----

var (
	trazas = []*regexp.Regexp{
		regexp.MustCompile(`Traceback \(most recent call last\)`),
		regexp.MustCompile(`goroutine \d+ \[running\]`),
		regexp.MustCompile(`\bat [A-Za-z_$][\w$.]*\([\w$]+\.java:\d+\)`),
		regexp.MustCompile(`Exception in thread "`),
		regexp.MustCompile(`\bat .{1,80} \((?:/|[A-Z]:\\)[^)]{1,200}\.[cm]?[jt]s:\d+:\d+\)`),
		regexp.MustCompile(`<b>(?:Fatal error|Parse error|Warning)</b>:.{1,200} in <b>/`),
		regexp.MustCompile(`System\.[A-Za-z.]*Exception:.{0,200}\n\s+at `),
	}
	conVersion = regexp.MustCompile(`\d+\.\d+`)
)

// filtraciones reads the copy's answers for traces and versions: a stack
// trace in a page, a header with the server's or framework's version.
func filtraciones(rs []respuesta) []Hallazgo {
	var out []Hallazgo
	traza := false
	version := false
	for _, r := range rs {
		if r.err != nil {
			continue
		}
		if !traza {
			for _, re := range trazas {
				if m := re.Find(r.cuerpo); m != nil {
					traza = true
					out = append(out, Hallazgo{
						Huella: huella("corriendo", "traza"), Clase: Corriendo, OWASP: A05, Gravedad: Media,
						Title:     M("An error shows a stack trace"),
						Reason:    M("A trace shows the code's files, internal paths and versions: a map for an attacker, and sometimes data."),
						Fix:       M("Answer errors with a page of your own in production and keep the trace in the logs (debugging off)."),
						Evidencia: Evidencia{Peticion: r.peticion(), Respuesta: r.resumen() + "; " + M("it shows «%s»", recorta(string(m), 80))},
					})
					break
				}
			}
		}
		if !version {
			for _, k := range []string{"Server", "X-Powered-By", "X-AspNet-Version", "X-AspNetMvc-Version"} {
				if v := r.header.Get(k); v != "" && conVersion.MatchString(v) {
					version = true
					out = append(out, Hallazgo{
						Huella: huella("corriendo", "version", k), Clase: Corriendo, OWASP: A05, Gravedad: Baja,
						Title:     M("The answers say the server's version (%s)", k),
						Reason:    M("A version tells whoever looks which known vulnerabilities to try."),
						Fix:       M("Turn the header off (server_tokens off, app.disable('x-powered-by'), expose_php = Off)."),
						Evidencia: Evidencia{Peticion: r.peticion(), Respuesta: k + ": " + recorta(v, 60)},
					})
					break
				}
			}
		}
	}
	return out
}
