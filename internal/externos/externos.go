// Package externos says what leaves this installation (decision 269): each
// thing the platform talks to, where it goes, and whether that is local,
// external, off or not set up, with the setting that changes it and the
// book's page with the local option. Probar (probar.go) checks from a pod
// what really gets out, not only what is configured.
package externos

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/espejos"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/osv"
)

// Estado is where one dependency goes.
type Estado string

const (
	Local         Estado = "local"          // inside the cluster or the home network
	Externo       Estado = "externo"        // outside: the internet
	Apagado       Estado = "apagado"        // turned off on purpose
	SinConfigurar Estado = "sin_configurar" // not set up (nothing goes out for it)
	// Rechazado: set up to go outside, and refused by the mode «nothing
	// external» (NADA_EXTERNO=1, encargo 111): the platform does not use
	// it. Nothing goes out for it.
	Rechazado Estado = "rechazado"
)

// Dependencia is one row of «What leaves here». Name and Summary are for
// people (the API translates them); Variable is the setting that changes
// it, and Libro the book's page with the local option.
type Dependencia struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Summary  string `json:"summary"`
	Host     string `json:"host,omitempty"`
	Estado   Estado `json:"estado"`
	Variable string `json:"variable,omitempty"`
	Libro    string `json:"libro,omitempty"`
	// Note says more: why it counts as external, or which encargo brings
	// the local option.
	Note string `json:"note,omitempty"`
	// Volcados are the dumps of the mirror of OSV at home (the row
	// "avisos" when it answers, encargo 169): which ecosystems, of which
	// date, and whether one is old.
	Volcados []VolcadoOSV `json:"volcados,omitempty"`
}

// VolcadoOSV is one dump of the mirror of OSV at home, as the list shows it.
type VolcadoOSV struct {
	Ecosistema string `json:"ecosistema"`
	Fecha      string `json:"fecha"` // 2006-01-02
	Viejo      bool   `json:"viejo,omitempty"`
}

// Entrada is what the platform has set up now; main fills it from its
// settings and the live providers (a key changed on the Environment page
// counts at once). A func left nil means that dependency is not set up.
type Entrada struct {
	// ForjaAPI and ForjaWeb are GitHub's API and sign-in addresses
	// (GITHUB_API_URL, GITHUB_URL); GitHubApp is whether its App is set up.
	ForjaAPI, ForjaWeb string
	GitHubApp          func(ctx context.Context) bool
	// Forjas are the GitLabs and Bitbucket workspaces connected: their
	// addresses.
	Forjas func(ctx context.Context) []string
	// Entradas are the OIDC providers and LDAP directories organizations
	// sign in with: their addresses.
	Entradas func(ctx context.Context) []string
	// IA says the local model's address and whether the platform's key is
	// set (Anthropic).
	IA func(ctx context.Context) (local string, llave bool)
	// Correo is whether Resend's key is set.
	Correo bool
	// DNS is the DNS provider in use (cloudflare, manual...).
	DNS func(ctx context.Context) string
	// SenalesURL is where the signs of life go; SenalesOff is SENALES=off.
	SenalesURL string
	SenalesOff bool
	// Versiones is the API that says which version is out
	// (actualizar.Consultor; GitHub's when empty).
	Versiones string
	// Archivo is the log archive's S3 endpoint (host:port), Telemetria the
	// OpenTelemetry collector, Umami the visitor numbers' address.
	Archivo, Telemetria, Umami string
	// Avisos is where dependency updates' reports look up security
	// advisories (OSV_URL; osv.dev when empty, off with "off").
	Avisos string
	// AvisosEnCasa: the mirror of OSV at home answers the advisories
	// (encargo 169), with the dumps EspejoOSV says (nil: none yet); a dump
	// older than DiasOSV days (osv.DiasViejo when 0) is said old.
	AvisosEnCasa bool
	EspejoOSV    func(ctx context.Context) ([]osv.Volcado, error)
	DiasOSV      int
	// Espejos are the cluster's package and image mirrors (ESPEJO_*,
	// encargo 114): builds use them instead of the public registries.
	Espejos espejos.Espejos
	// OpenBao is where the apps' secrets come from (OPENBAO_ADDR, encargo
	// 175); empty: off, and the list has no row for it.
	OpenBao string
	// NadaExterno is the mode «nothing external» (NADA_EXTERNO=1): what
	// would go outside is refused (main does not set it up, Guardia), and
	// the list says so.
	NadaExterno bool
}

// Hosts by default, when a setting leaves them empty.
const (
	githubAPI  = "https://api.github.com"
	githubWeb  = "https://github.com"
	anthropic  = "api.anthropic.com"
	resend     = "api.resend.com"
	cloudflare = "api.cloudflare.com"
	osvAPI     = "https://api.osv.dev"
)

// volcadosOSV is what the mirror at home has, the ready dumps only.
func volcadosOSV(ctx context.Context, e Entrada) []VolcadoOSV {
	if e.EspejoOSV == nil {
		return nil
	}
	vs, err := e.EspejoOSV(ctx)
	if err != nil {
		return nil
	}
	viejos := map[string]bool{}
	for _, v := range osv.Viejos(vs, e.DiasOSV, time.Now()) {
		viejos[v.Ecosistema] = true
	}
	var out []VolcadoOSV
	for _, v := range vs {
		if v.Fecha.IsZero() {
			continue
		}
		out = append(out, VolcadoOSV{Ecosistema: v.Ecosistema, Fecha: v.Fecha.UTC().Format("2006-01-02"), Viejo: viejos[v.Ecosistema]})
	}
	return out
}

// Resolver looks a name up (net.DefaultResolver; tests use their own).
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// Lista is every dependency, in the order of decision 269's table.
func Lista(ctx context.Context, e Entrada, r Resolver) []Dependencia {
	if r == nil {
		r = net.DefaultResolver
	}
	var out []Dependencia
	add := func(d Dependencia) {
		if d.Estado == "" {
			d.Estado = Clasificar(ctx, r, d.Host)
		}
		if e.NadaExterno && d.Estado == Externo {
			d.Estado = Rechazado
		}
		out = append(out, d)
	}

	// The forja: GitHub's App, and the GitLabs, Bitbucket and Forgejos connected.
	app := e.GitHubApp != nil && e.GitHubApp(ctx)
	forja := Dependencia{ID: "forja", Name: M("Code host (forja)"), Summary: M("repositories, webhooks, pull requests"),
		Host: hostDe(or(e.ForjaAPI, githubAPI)), Variable: "GITHUB_API_URL", Libro: "reference/config/",
		Note: M("a forja of your own (GitLab, Forgejo or Gitea) connects on the Environment page")}
	if !app {
		forja.Estado = SinConfigurar
	}
	add(forja)
	if e.Forjas != nil {
		for _, f := range e.Forjas(ctx) {
			add(Dependencia{ID: "forja-" + hostDe(f), Name: M("Code host (forja)"), Summary: M("a GitLab, Bitbucket or Forgejo connected"),
				Host: hostDe(f), Libro: "guide/gitlab/"})
		}
	}
	login := Dependencia{ID: "login", Name: M("Sign in"), Summary: M("people sign in with the forja's account"),
		Host: hostDe(or(e.ForjaWeb, githubWeb)), Variable: "GITHUB_URL", Libro: "guide/members/",
		Note: M("an OIDC provider or an LDAP directory to sign in with connects on the Members page")}
	if !app {
		login.Estado = SinConfigurar
	}
	add(login)
	if e.Entradas != nil {
		for _, a := range e.Entradas(ctx) {
			add(Dependencia{ID: "login-" + hostDe(a), Name: M("Sign in"), Summary: M("an OIDC provider or LDAP directory connected"),
				Host: hostDe(a), Libro: "guide/sso/"})
		}
	}

	// The platform's AI: a local model, Anthropic, or neither.
	local, llave := "", false
	if e.IA != nil {
		local, llave = e.IA(ctx)
	}
	if local != "" {
		add(Dependencia{ID: "ia-local", Name: M("AI: local model"), Summary: M("the platform's agents and summaries"),
			Host: hostDe(local), Variable: "AI_LOCAL_URL", Libro: "guide/ai/"})
	}
	ia := Dependencia{ID: "ia", Name: M("AI: Anthropic"), Summary: M("the platform's key; an organization's own key goes there too"),
		Host: anthropic, Variable: "AI_PLATFORM_KEY", Libro: "guide/ai/", Note: M("a local model keeps the code in the house: AI_LOCAL_URL")}
	if !llave {
		ia.Estado = SinConfigurar
	}
	add(ia)

	correo := Dependencia{ID: "correo", Name: M("Email"), Summary: M("notifications: failed runs, rollbacks, outages"),
		Host: resend, Variable: "RESEND_API_KEY", Libro: "guide/notifications/"}
	if !e.Correo {
		correo.Estado = SinConfigurar
	}
	add(correo)

	dns := Dependencia{ID: "dns", Name: M("DNS and certificates"), Summary: M("the apps' records, and Let's Encrypt through DNS"),
		Host: cloudflare, Variable: "CLOUDFLARE_API_TOKEN", Libro: "environment/deploy/"}
	if e.DNS == nil || e.DNS(ctx) != "cloudflare" {
		dns.Estado, dns.Host = SinConfigurar, ""
	}
	add(dns)

	senales := Dependencia{ID: "senales", Name: M("Signs of life"), Summary: M("a count of apps and runs, once a day, with no names"),
		Host: hostDe(e.SenalesURL), Variable: "SENALES", Libro: "guide/senales/"}
	if e.SenalesOff {
		senales.Estado = Apagado
	}
	add(senales)

	add(Dependencia{ID: "versiones", Name: M("New versions"), Summary: M("which version of rendimiento is out, for Update"),
		Host: hostDe(or(e.Versiones, githubAPI)), Variable: "GITHUB_API_URL", Libro: "environment/sin-nada-externo/",
		Note: M("NADA_EXTERNO=1 turns it off, unless GITHUB_API_URL is a local mirror")})

	avisos := Dependencia{ID: "avisos", Name: M("Security advisories (OSV)"), Summary: M("the advisories of the versions a dependency update changes, for its report"),
		Host: hostDe(or(e.Avisos, osvAPI)), Variable: "OSV_URL", Libro: "guide/renovate/",
		Note: M("NADA_EXTERNO=1 has the mirror at home answer instead, with the dumps uploaded on this page")}
	switch {
	case e.Avisos == "off":
		avisos.Estado, avisos.Host = Apagado, ""
	case e.AvisosEnCasa:
		// The mirror at home: nothing goes out (encargo 169).
		avisos.Estado, avisos.Host, avisos.Libro = Local, "", "environment/espejo-osv/"
		avisos.Volcados = volcadosOSV(ctx, e)
		if len(avisos.Volcados) == 0 {
			avisos.Note = M("the mirror at home answers, with no dump yet: the advisories are not looked at until one is uploaded")
		} else {
			avisos.Note = M("the mirror at home answers, with the dumps uploaded on this page; nothing goes out")
		}
	}
	add(avisos)

	// The web's fonts come from the image since encargo 111: nothing to
	// set up, nothing goes out.
	add(Dependencia{ID: "fuentes", Name: M("The web's fonts"), Summary: M("served by rendimiento itself, from its image"),
		Estado: Local})

	archivo := Dependencia{ID: "archivo", Name: M("Log archive"), Summary: M("old step logs and the backups' copies"),
		Host: hostDe(e.Archivo), Variable: "LOG_ARCHIVE_ENDPOINT", Libro: "reference/config/"}
	if e.Archivo == "" {
		archivo.Estado = SinConfigurar
	}
	add(archivo)

	tel := Dependencia{ID: "telemetria", Name: M("Telemetry"), Summary: M("the apps' traces (observe)"),
		Host: hostDe(e.Telemetria), Variable: "TELEMETRY_ENDPOINT", Libro: "guide/observa/"}
	if e.Telemetria == "" {
		tel.Estado = SinConfigurar
	}
	add(tel)

	umami := Dependencia{ID: "visitas", Name: M("Visitor numbers (Umami)"), Summary: M("each app's visits"),
		Host: hostDe(e.Umami), Variable: "UMAMI_URL", Libro: "guide/visits/"}
	if e.Umami == "" {
		umami.Estado = SinConfigurar
	}
	add(umami)

	// OpenBao only where it is set up: for the rest the list is as it was.
	if e.OpenBao != "" {
		add(Dependencia{ID: "openbao", Name: M("Secrets (OpenBao)"), Summary: M("the apps' secrets, read when they deploy"),
			Host: hostDe(e.OpenBao), Variable: "OPENBAO_ADDR", Libro: "architecture/security/#openbao"})
	}

	// What builds download (encargo 114): each kind of package and the base
	// images, from the cluster's mirror when it has one, else from the
	// public registry.
	paquete := func(id, nombre, resumen, espejo, publico, variable string) {
		d := Dependencia{ID: id, Name: nombre, Summary: resumen, Host: hostDe(or(espejo, publico)), Variable: variable, Libro: "environment/espejos/"}
		if espejo == "" {
			d.Note = M("builds download from the public registry; a mirror at home also makes them faster")
		}
		add(d)
	}
	paquete("paquetes-npm", M("Builds: npm packages"), M("what npm, pnpm and yarn install in tests, tasks and builds"), e.Espejos.NPM, npmPublico, "ESPEJO_NPM")
	paquete("paquetes-go", M("Builds: Go modules"), M("what go downloads in tests, tasks and builds"), e.Espejos.Go, goPublico, "ESPEJO_GO")
	paquete("paquetes-pip", M("Builds: Python packages"), M("what pip and uv install in tests, tasks and builds"), e.Espejos.PIP, pipPublico, "ESPEJO_PIP")
	paquete("paquetes-maven", M("Builds: Maven packages"), M("what Maven downloads in tests, tasks and builds"), e.Espejos.Maven, mavenPublico, "ESPEJO_MAVEN")
	for _, r := range []string{"docker.io", "ghcr.io", "quay.io", "mcr.microsoft.com"} {
		paquete("imagenes-"+r, M("Builds: images from %s", r), M("base images of builds, and the images steps run in"), e.Espejos.Imagenes[r], registroPublico(r), "ESPEJO_IMAGENES")
	}
	return out
}

// The public registries builds use when there is no mirror.
const (
	npmPublico   = "https://registry.npmjs.org"
	goPublico    = "https://proxy.golang.org"
	pipPublico   = "https://pypi.org"
	mavenPublico = "https://repo.maven.apache.org"
)

// registroPublico is the address a registry's images come from.
func registroPublico(r string) string {
	if r == "docker.io" {
		return "registry-1.docker.io"
	}
	return r
}

// Clasificar says whether a host is local: an address in a private,
// loopback or link-local range, a name of the cluster or the home network
// (no dot, .svc, .cluster.local, .local, .lan, .internal, .home.arpa,
// .localhost), or a name every address of which is private. Anything else,
// and a name that does not resolve, is external.
func Clasificar(ctx context.Context, r Resolver, host string) Estado {
	h := strings.TrimSuffix(strings.ToLower(host), ".")
	if h == "" {
		return SinConfigurar
	}
	if a, err := netip.ParseAddr(h); err == nil {
		return deIP(a)
	}
	if !strings.Contains(h, ".") {
		return Local
	}
	for _, s := range sufijosLocales {
		if strings.HasSuffix(h, s) {
			return Local
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ips, err := r.LookupNetIP(ctx, "ip", h)
	if err != nil || len(ips) == 0 {
		return Externo
	}
	for _, a := range ips {
		if deIP(a) == Externo {
			return Externo
		}
	}
	return Local
}

var sufijosLocales = []string{".svc", ".cluster.local", ".local", ".lan", ".internal", ".home.arpa", ".localhost"}

func deIP(a netip.Addr) Estado {
	a = a.Unmap()
	if a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || cgnat.Contains(a) {
		return Local
	}
	return Externo
}

// cgnat is the shared range (100.64.0.0/10) Tailscale and carriers use:
// not the internet's.
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// hostDe is the host of an address: a URL (https://api.github.com/v3), a
// host:port (minio:9000) or a bare name.
func hostDe(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil {
			return u.Hostname()
		}
	}
	s, _, _ = strings.Cut(s, "/")
	if h, _, err := net.SplitHostPort(s); err == nil {
		return h
	}
	return s
}

func or(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// Externos is what the Environment page and the agents read: the list now,
// and the last test (kept in memory: a restart forgets it).
type Externos struct {
	// Lista is the dependencies now (Lista with main's Entrada).
	Lista func(ctx context.Context) []Dependencia
	// Probador runs the test (nil: the platform has no cluster to run it).
	Probador *Probador
	// NadaExterno is whether the mode «nothing external» is on.
	NadaExterno bool

	mu     sync.Mutex
	ultima *Prueba
}

// Vista is the section: each dependency, how many go outside, and the last
// test.
type Vista struct {
	Dependencias []Dependencia `json:"dependencias"`
	Externas     int           `json:"externas"`
	// NadaExterno is whether the mode «nothing external» is on, and
	// Rechazadas how many dependencies it refused.
	NadaExterno bool    `json:"nadaExterno"`
	Rechazadas  int     `json:"rechazadas"`
	PuedeProbar bool    `json:"puedeProbar"`
	Ultima      *Prueba `json:"ultima,omitempty"`
}

// Ver is the section now.
func (x *Externos) Ver(ctx context.Context) Vista {
	v := Vista{Dependencias: x.Lista(ctx), PuedeProbar: x.Probador != nil, NadaExterno: x.NadaExterno}
	for _, d := range v.Dependencias {
		switch d.Estado {
		case Externo:
			v.Externas++
		case Rechazado:
			v.Rechazadas++
		}
	}
	x.mu.Lock()
	v.Ultima = x.ultima
	x.mu.Unlock()
	return v
}

// Probar runs the test on the dependencies now and keeps it.
func (x *Externos) Probar(ctx context.Context) (*Prueba, error) {
	if x.Probador == nil {
		return nil, errors.New("the test needs the cluster: this platform runs without one")
	}
	p, err := x.Probador.Probar(ctx, Destinos(x.Lista(ctx)))
	if err != nil {
		return nil, err
	}
	x.mu.Lock()
	x.ultima = p
	x.mu.Unlock()
	return p, nil
}
