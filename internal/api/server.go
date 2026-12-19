// Package api serves the REST + SSE API, GitHub webhooks, login, one-click
// GitHub App setup, and the embedded web UI.
package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/api/v1alpha1"
	"github.com/rendimiento-ai/rendimiento/instalar"
	"github.com/rendimiento-ai/rendimiento/internal/abiertas"
	"github.com/rendimiento-ai/rendimiento/internal/actualizar"
	"github.com/rendimiento-ai/rendimiento/internal/addon"
	"github.com/rendimiento-ai/rendimiento/internal/agentes"
	"github.com/rendimiento-ai/rendimiento/internal/ajustes"
	"github.com/rendimiento-ai/rendimiento/internal/analytics"
	"github.com/rendimiento-ai/rendimiento/internal/ancla"
	"github.com/rendimiento-ai/rendimiento/internal/bitbucket"
	"github.com/rendimiento-ai/rendimiento/internal/catalog"
	"github.com/rendimiento-ai/rendimiento/internal/destino"
	"github.com/rendimiento-ai/rendimiento/internal/dns"
	"github.com/rendimiento-ai/rendimiento/internal/environment"
	"github.com/rendimiento-ai/rendimiento/internal/events"
	"github.com/rendimiento-ai/rendimiento/internal/externos"
	"github.com/rendimiento-ai/rendimiento/internal/forgejo"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/fresco"
	gh "github.com/rendimiento-ai/rendimiento/internal/github"
	"github.com/rendimiento-ai/rendimiento/internal/gitlab"
	"github.com/rendimiento-ai/rendimiento/internal/gitops"
	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/ia"
	"github.com/rendimiento-ai/rendimiento/internal/infra"
	"github.com/rendimiento-ai/rendimiento/internal/llaves"
	"github.com/rendimiento-ai/rendimiento/internal/logarchive"
	"github.com/rendimiento-ai/rendimiento/internal/mercado"
	"github.com/rendimiento-ai/rendimiento/internal/notify"
	"github.com/rendimiento-ai/rendimiento/internal/platform"
	"github.com/rendimiento-ai/rendimiento/internal/probados"
	"github.com/rendimiento-ai/rendimiento/internal/procedencia"
	"github.com/rendimiento-ai/rendimiento/internal/render"
	"github.com/rendimiento-ai/rendimiento/internal/renovate"
	"github.com/rendimiento-ai/rendimiento/internal/restoredrill"
	"github.com/rendimiento-ai/rendimiento/internal/selfupdate"
	"github.com/rendimiento-ai/rendimiento/internal/senales"
	"github.com/rendimiento-ai/rendimiento/internal/sso"
	"github.com/rendimiento-ai/rendimiento/internal/store"
	"github.com/rendimiento-ai/rendimiento/internal/trampas"
	"github.com/rendimiento-ai/rendimiento/internal/universe"
)

// CredentialStore persists the GitHub App credentials (a Kubernetes Secret in production).
type CredentialStore interface {
	Load(ctx context.Context) (*gh.Credentials, error) // nil, nil when absent
	Save(ctx context.Context, c *gh.Credentials) error
}

// Server holds everything the HTTP API needs; Handler returns its routes.
type Server struct {
	// CoderSandbox says the platform has the coding agent's sandbox (its
	// run tool), for the AI page.
	CoderSandbox bool
	// Trampas checks what agents read for honeytokens, and Sembrador seeds
	// them (decision 276); nil: off.
	Trampas   *trampas.Revisor
	Sembrador *trampas.Sembrador
	// Externos says what leaves this installation (encargo 110); nil: off.
	Externos *externos.Externos
	// Fuera, when set, refuses an address outside (the mode «nothing
	// external», NADA_EXTERNO=1, encargo 111): setting up the GitHub App
	// and connecting a GitLab, Bitbucket or Forgejo outside are refused with the
	// reason. nil: nothing is refused.
	Fuera    func(ctx context.Context, id, address, variable string) error
	Platform *platform.Platform
	Store    *store.Store
	// DiasOSV is how many days old a dump of the mirror of OSV at home is
	// said old (OSV_ESPEJO_DIAS; osv.DiasViejo when 0, encargo 169).
	DiasOSV int
	Kube    client.Client
	GitHub  *gh.Holder
	// GitLab is GitLab's forja, for every GitLab connected on the
	// Environment page (nil: GitLab cannot be connected here).
	GitLab *gitlab.Forja
	// Bitbucket is Bitbucket Cloud's forja, for every workspace connected
	// on the Environment page (nil: Bitbucket cannot be connected here).
	Bitbucket *bitbucket.Forja
	// Forgejo is the forja of every Forgejo or Gitea of one's own connected
	// on the Environment page (nil: none can be connected here).
	Forgejo *forgejo.Forja
	// SSO signs people in with an OpenID Connect provider or a directory
	// (LDAP) an organization connected (nil: none can be connected here).
	SSO         *SSOSignIn
	Credentials CredentialStore
	DNS         dns.Provider
	Log         *slog.Logger
	BaseURL     string // https://rendimiento.example.com
	// RedirectHosts are old addresses: people visiting them go to BaseURL.
	RedirectHosts []string
	// Senales sends this installation's señales de vida (nil: not set up),
	// and SenalesRecibir keeps those of other installations (rendimiento.ai).
	Senales        *senales.Enviador
	SenalesRecibir bool
	// Notify sends notification emails (the test email; nil when off).
	Notify *notify.Notifier
	// PublicStats serves GET /api/public/stats without login, for a public
	// page; PublicOrigins may fetch it from browsers; PublicTimeZone counts
	// its days (an IANA name, default UTC).
	PublicStats    bool
	PublicOrigins  []string
	PublicTimeZone string
	// StatsInternalOnly keeps /api/public/stats off the main (public)
	// listener; it is then served only by StatsHandler.
	StatsInternalOnly bool
	// PublicActivity serves GET /api/public/activity without login: the
	// welcome page's "right now" (app names, what is happening, when).
	PublicActivity bool
	// Anclas holds each organization's bitácora against its signed tip in
	// the archive (encargo 119; nil: only the chain is checked).
	Anclas *ancla.Anclador
	// Logs reads step logs archived to object storage (nil when off).
	Logs         *logarchive.Archive
	public       publicCache
	activity     activityCache
	AllowedUsers []string // the first administrators, when there are no members yet
	// IA is the AI gateway (nil: off), and IAKeys where organizations'
	// own keys are kept.
	IA     *ia.Gateway
	IAKeys IAKeys
	// Translator puts diagnoses in the reader's language (nil: shown as
	// written), and AgentLang is the language agents write in.
	Translator *agentes.Translator
	// Summarizer writes the day's summary on the home page (nil: none).
	Summarizer *agentes.Summarizer
	// Pregonero tells the inbox «Para integrar» (nil: the numbers alone).
	Pregonero *agentes.Pregonero
	// Vigia is the lookout, for a review an administrator asks for (nil:
	// this platform does not run it).
	Vigia *agentes.Vigia
	// Infra is the infrastructure agent (Ruta 203), for a look, a yes or a
	// «not now» an administrator gives on the Environment page (nil: no
	// cluster to read).
	Infra *infra.Agente
	// Seguridad is the platform's security agent (encargo 170), for its
	// advisories' page, «Send an agent» and «Deploy to all now» (nil: one
	// is made that crosses only what is kept); Integrar merges a branch
	// that passed (nil: the platform's Integrar; tests put their own).
	Seguridad  *agentes.Seguridad
	Integrar   agentes.Integrar
	AgentLang  string
	routes     []route     // authenticated routes and their roles (see Handler)
	fallas     ritmoFallas // reports of the UI's error pages, per session (fallas.go)
	SetupToken string      // guards the one-time GitHub App setup
	AppName    string      // name for the GitHub App, e.g. "rendimiento-example"
	// SetupTokenCommand says on the setup page how to read SetupToken
	// ("": from its Kubernetes Secret).
	SetupTokenCommand string
	GitHubAPI         string // overridden in tests
	UI                fs.FS  // built web UI; nil serves a placeholder
	Environment       *environment.Checker
	RestoreDrills     *restoredrill.Runner
	// Capacity is the capacity set on the Environment page, as this process follows it.
	Capacity *platform.CapacityHolder
	// Settings are the platform's live settings (the boundary between
	// organizations and its quota), as this process follows them.
	Settings *ajustes.Holder
	// Llaves changes the keys the platform talks to other services with
	// (Cloudflare, email, AI), tested first, with no restart (nil: they do
	// not change here, as on one computer).
	Llaves *llaves.Cambiador
	// Probados changes the settings read at start (registry, DNS zone,
	// issuer, classes, address), tested first, then restarting the
	// platform (nil: they change only with Helm). Identidad is the key the
	// platform proves who it is with, at its address (probados.Firmar).
	Probados  *probados.Probador
	Identidad []byte
	Catalog   *catalog.Builder
	Renovate  *renovate.Runner
	Addons    *addon.Syncer
	// MCP serves /mcp, the agents' door to the Ruta (nil: off).
	MCP http.Handler
	// Git is /git/: agents fetch and push through the platform (encargo 115).
	Git http.Handler
	// Analytics reads visitor numbers from Umami (nil: off); AnalyticsURL
	// is Umami's public address, for links.
	Analytics    Analytics
	AnalyticsURL string
	// NoServiceWorker serves, at /sw.js, a worker that throws away what the
	// browser kept and unregisters itself (SERVICE_WORKER=off): the page then
	// opens only with a connection, as before.
	NoServiceWorker bool
	// Tracker is Umami's script tag for rendimiento's own pages (TrackerTag;
	// empty: its visits are not counted).
	Tracker string
	// TrackerSite is the Umami website that counts them (UMAMI_WEBSITE_ID),
	// for the dashboard's line of the platform's own visits.
	TrackerSite string
	// Mercado opens and keeps pages made from a form (nil: off).
	Mercado *mercado.Mercado
	// Update moves rendimiento to an image it built itself, or to one
	// imported from a signed package (nil: off).
	Update *selfupdate.Updater
	// ImportarCarpeta says the control service imports the packages put in
	// IMPORTAR_DIR; ImportarRegistro is the registry their images go to
	// (encargo 122).
	ImportarCarpeta  bool
	ImportarRegistro string
	// Publicadas says which rendimiento is published (nil: not asked), and
	// Version and Modo which one runs here, and how it was installed
	// ("local": a computer; "kubernetes": a cluster).
	Publicadas    *actualizar.Consultor
	Version, Modo string
	// Programa changes rendimiento's own program on a computer (nil: not
	// here), and UltimoCambio says what its last update did.
	Programa     *actualizar.Programa
	UltimoCambio *actualizar.Marca
	// Sueno puts rendimiento on a computer to sleep and wakes it (nil in a
	// cluster, which stays awake): internal/api/dormir.go.
	Sueno *platform.Sueno
	// Ajustes is where a computer keeps its settings, for the Environment
	// page (zero: none known, as when it was started by hand or in a
	// container, whose settings are the environment it started with).
	Ajustes ArchivoAjustes
	// Metrics reads the traced service graph for the Universe page (nil:
	// the map shows no latency).
	Metrics *universe.Metrics
	// BookURL and BookURLEs link the welcome page to the book, in English
	// and in Spanish (either may be empty).
	BookURL, BookURLEs string
	// ContactEmail is where people without access write (CONTACT_EMAIL):
	// someone who signs in without access is sent to /pronto, which gives
	// it. On the product site the welcome page also says it is by
	// invitation and «What's coming» invites teams to write there.
	ContactEmail string
	// ProductSite marks the product's own site, rendimiento.ai
	// (PRODUCT_SITE): its welcome page tells what rendimiento does and what
	// is new, and /pronto is «What's coming». Off, as on every installation
	// of one's own: the usual welcome page, and /pronto only says whom to
	// write to for access.
	ProductSite bool

	// deliveries keeps the dashboard's delivery report a minute.
	deliveries deliveryCache
	// fueras keeps the apps the boundary leaves out, for the settings page.
	fueras fueraCache
}

// Analytics is where visitor numbers come from (Umami).
type Analytics interface {
	Websites(ctx context.Context) ([]analytics.Website, error)
	Report(ctx context.Context, w analytics.Website, p analytics.Period) (*analytics.Report, error)
	// Summary is a report's totals and series only, for an app's page.
	Summary(ctx context.Context, w analytics.Website, p analytics.Period) (*analytics.Report, error)
	Totals(ctx context.Context, w analytics.Website, from, to time.Time) (cur, prev analytics.Stats, err error)
	Activity(ctx context.Context, w analytics.Website, sessionID string, from, to time.Time) ([]analytics.Step, error)
}

const sessionCookie = "rendimiento_session"

// Handler returns the HTTP handler: public routes (health, webhooks, login, setup),
// session-protected /api routes and the embedded UI.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	// The public half of the key the platform signs images with (encargo
	// 117), for `cosign verify --key`: public, like any public key.
	mux.HandleFunc("GET /api/firma/cosign.pub", func(w http.ResponseWriter, r *http.Request) {
		if s.Platform == nil || s.Platform.Firmas == nil {
			http.Error(w, "this platform signs no images", http.StatusNotFound)
			return
		}
		pub, err := procedencia.PublicaPEM(&s.Platform.Firmas.Llave.PublicKey)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/x-pem-file")
		_, _ = w.Write(pub)
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		// The window of rendimiento for Windows follows the version inside
		// it; only this computer is told, not the internet.
		if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil && net.ParseIP(host).IsLoopback() && s.Version != "" {
			w.Header().Set("X-Rendimiento-Version", s.Version)
		}
		io.WriteString(w, "ok")
	})
	mux.HandleFunc("GET /llms.txt", s.llmsTxt)

	// Public endpoints.
	mux.HandleFunc("POST /api/webhooks/github", s.webhook)
	// Who answers at this address: the test of a new BASE_URL.
	mux.HandleFunc("GET "+probados.RutaIdentidad, s.identidad)
	mux.HandleFunc("POST "+gitlab.WebhookPath, s.gitlabWebhook)
	mux.HandleFunc("GET "+gitlab.CallbackPath, s.gitlabCallback)
	mux.HandleFunc("GET /api/auth/gitlab/{id}", s.gitlabLogin)
	mux.HandleFunc("POST "+bitbucket.WebhookPath, s.bitbucketWebhook)
	mux.HandleFunc("GET "+bitbucket.CallbackPath, s.bitbucketCallback)
	mux.HandleFunc("GET /api/auth/bitbucket/{id}", s.bitbucketLogin)
	mux.HandleFunc("POST "+forgejo.WebhookPath, s.forgejoWebhook)
	mux.HandleFunc("GET "+forgejo.CallbackPath, s.forgejoCallback)
	mux.HandleFunc("GET /api/auth/forgejo/{id}", s.forgejoLogin)
	// Signing in without a forja (internal/api/sso.go).
	mux.HandleFunc("GET "+sso.CallbackPath, s.oidcCallback)
	mux.HandleFunc("GET /api/auth/oidc/{id}", s.oidcLogin)
	mux.HandleFunc("POST /api/auth/ldap/{id}", s.ldapLogin)
	mux.HandleFunc("POST /api/auth/ldap/{id}/factor", s.ldapFactor)
	if !s.StatsInternalOnly {
		mux.HandleFunc("GET /api/public/stats", s.publicStats)
	}
	mux.HandleFunc("GET /api/public/activity", s.publicActivity)
	mux.HandleFunc("GET /api/auth/login", s.login)
	mux.HandleFunc("GET /api/auth/callback", s.callback)
	mux.HandleFunc("POST /api/auth/logout", s.logout)
	mux.HandleFunc("GET /demo/{code}", s.openDemo)
	mux.HandleFunc("GET /instalar", func(w http.ResponseWriter, _ *http.Request) {
		// curl -fsSL https://rendimiento.ai/instalar | sh
		w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
		_, _ = w.Write(instalar.Script)
	})
	mux.HandleFunc("POST /api/senales", s.recibirSenal)
	mux.HandleFunc("POST /api/senales/comentarios", s.recibirOpinion)
	mux.HandleFunc("GET /api/senales/comentarios/{id}/respuesta", s.respuestaOpinion)
	mux.HandleFunc("GET /api/setup/status", s.setupStatus)
	mux.HandleFunc("GET /api/setup/github", s.setupStart)
	mux.HandleFunc("GET /api/setup/github/callback", s.setupCallback)
	// Installing with GitLab or Bitbucket (internal/api/instalar.go).
	mux.HandleFunc("POST /api/setup/token", s.setupToken)
	mux.HandleFunc("POST /api/setup/gitlab", s.setupGitLab)
	mux.HandleFunc("POST /api/setup/bitbucket", s.setupBitbucket)
	mux.HandleFunc("POST /api/setup/forgejo", s.setupForgejo)

	// Everything else requires a session.
	// Everything else requires a session, and each route says the least
	// role it takes in the organization (guest reads; collaborator also
	// acts; admin also deploys and administers). Routes is what the test
	// walks to check no route is open to less than it should be.
	s.routes = nil
	auth := func(role, pattern string, h func(http.ResponseWriter, *http.Request, string)) {
		s.routes = append(s.routes, route{pattern: pattern, role: role})
		mux.Handle(pattern, s.requireRole(false, role, s.anotando(pattern, false, h)))
	}
	// plat is a platform route: the cluster, add-ons, the platform itself.
	// It takes the role in the platform's own (default) organization, so
	// people of other organizations never see the cluster's insides.
	plat := func(role, pattern string, h func(http.ResponseWriter, *http.Request, string)) {
		s.routes = append(s.routes, route{pattern: pattern, role: role, platform: true})
		if s.Kube == nil && clusterOnly(pattern) {
			h = func(w http.ResponseWriter, _ *http.Request, _ string) {
				httpError(w, http.StatusServiceUnavailable, "this computer has no cluster: this page is for rendimiento on Kubernetes")
			}
		}
		mux.Handle(pattern, s.requireRole(true, role, s.anotando(pattern, true, h)))
	}
	// anonima is the one way to keep a change out of the bitácora: a route
	// whose row would say who did something that is kept without a name.
	// porque says why; TestRoutesOutOfTheBitacora lists every such route.
	anonima := func(role, pattern, porque string, h func(http.ResponseWriter, *http.Request, string)) {
		s.routes = append(s.routes, route{pattern: pattern, role: role, sinBitacora: porque})
		mux.Handle(pattern, s.requireRole(false, role, h))
	}
	auth(store.MemberGuest, "GET /api/me", s.me)
	// The person's accounts on other forjas, linked to them (internal/api/forjas.go).
	auth(store.MemberGuest, "GET /api/me/identities", s.myIdentities)
	auth(store.MemberGuest, "POST /api/me/identities/gitlab/{id}", s.linkGitLab)
	auth(store.MemberGuest, "POST /api/me/identities/bitbucket/{id}", s.linkBitbucket)
	auth(store.MemberGuest, "POST /api/me/identities/forgejo/{id}", s.linkForgejo)
	auth(store.MemberGuest, "POST /api/me/identities/oidc/{id}", s.linkOIDC)
	auth(store.MemberGuest, "POST /api/me/identities/ldap/{id}", s.linkLDAP)
	// The organization's sign-in connections (internal/api/sso.go).
	auth(store.MemberAdmin, "GET /api/sso", s.listSSO)
	auth(store.MemberAdmin, "POST /api/sso", s.addSSO)
	auth(store.MemberAdmin, "PUT /api/sso/{id}", s.putSSO)
	auth(store.MemberAdmin, "DELETE /api/sso/{id}", s.deleteSSO)
	auth(store.MemberAdmin, "POST /api/sso/{id}/probar", s.probarSSO)
	auth(store.MemberAdmin, "GET /api/sso/factors", s.orgFactors)
	auth(store.MemberAdmin, "DELETE /api/sso/{id}/factors/{login}", s.removeFactor)
	auth(store.MemberGuest, "GET /api/me/factors", s.myFactors)
	auth(store.MemberGuest, "POST /api/me/factors/{id}/recovery", s.newRecoveryCodes)
	auth(store.MemberGuest, "POST /api/me/factors/{id}/remove", s.removeMyFactor)
	auth(store.MemberGuest, "DELETE /api/me/identities", s.unlinkIdentity)
	// Where the apps' code lives: GitHub and the GitLabs connected here.
	plat(store.MemberGuest, "GET /api/forjas", s.listForjas)
	plat(store.MemberAdmin, "POST /api/forjas/gitlab", s.connectGitLab)
	plat(store.MemberAdmin, "POST /api/forjas/gitlab/{id}/authorize", s.reauthorizeGitLab)
	plat(store.MemberAdmin, "DELETE /api/forjas/gitlab/{id}", s.deleteGitLab)
	plat(store.MemberAdmin, "GET /api/forjas/gitlab/{id}/acceso", s.forjaAcceso(gitlab.Name))
	auth(store.MemberAdmin, "GET /api/forjas/gitlab/{id}/projects", s.gitlabProjects)
	plat(store.MemberAdmin, "POST /api/forjas/bitbucket", s.connectBitbucket)
	plat(store.MemberAdmin, "POST /api/forjas/bitbucket/{id}/authorize", s.reauthorizeBitbucket)
	plat(store.MemberAdmin, "DELETE /api/forjas/bitbucket/{id}", s.deleteBitbucket)
	plat(store.MemberAdmin, "GET /api/forjas/bitbucket/{id}/acceso", s.forjaAcceso(bitbucket.Name))
	auth(store.MemberAdmin, "GET /api/forjas/bitbucket/{id}/repos", s.bitbucketRepos)
	plat(store.MemberAdmin, "POST /api/forjas/forgejo", s.connectForgejo)
	plat(store.MemberAdmin, "POST /api/forjas/forgejo/{id}/authorize", s.reauthorizeForgejo)
	plat(store.MemberAdmin, "DELETE /api/forjas/forgejo/{id}", s.deleteForgejo)
	plat(store.MemberAdmin, "GET /api/forjas/forgejo/{id}/acceso", s.forjaAcceso(forgejo.Name))
	auth(store.MemberAdmin, "GET /api/forjas/forgejo/{id}/repos", s.forgejoRepos)
	// The home page as each person lays it out, and the default (internal/api/inicio.go).
	auth(store.MemberGuest, "GET /api/inicio", s.verInicio)
	auth(store.MemberGuest, "PUT /api/inicio", s.putInicio)
	auth(store.MemberGuest, "DELETE /api/inicio", s.borrarInicio)
	plat(store.MemberAdmin, "PUT /api/inicio/predeterminado", s.putInicioPredeterminado)
	plat(store.MemberAdmin, "DELETE /api/inicio/predeterminado", s.borrarInicioPredeterminado)
	// How the interface is used, as totals (internal/api/uso.go).
	anonima(store.MemberGuest, "POST /api/uso", "the interface's use is kept as totals: a row would tie each batch to who sent it", s.anotarUso)
	plat(store.MemberAdmin, "GET /api/uso", s.verUso)
	plat(store.MemberAdmin, "GET /api/uso/etapas", s.verEtapas)
	plat(store.MemberAdmin, "PUT /api/uso", s.putUso)
	// The UI's error pages, reported to the Problems page.
	anonima(store.MemberGuest, "POST /api/fallas", "who saw a broken page is not kept", s.recibirFalla)
	// Writing to the team from this installation, and its answers (decision 145).
	auth(store.MemberGuest, "GET /api/al-equipo", s.abrirMisComentarios)
	auth(store.MemberGuest, "POST /api/al-equipo", s.enviarMiComentario)
	auth(store.MemberGuest, "GET /api/al-equipo/sin-ver", s.respuestasEquipoSinVer)
	auth(store.MemberGuest, "GET /api/orgs", s.listOrgs)
	plat(store.MemberAdmin, "POST /api/orgs", s.createOrg)
	auth(store.MemberGuest, "POST /api/orgs/{id}/switch", s.switchOrg)
	auth(store.MemberGuest, "GET /api/members", s.listMembers)
	auth(store.MemberGuest, "GET /api/ia", s.iaView)
	auth(store.MemberAdmin, "PUT /api/ia", s.putIA)
	auth(store.MemberAdmin, "PUT /api/ia/agentes", s.putIAAgentes)
	auth(store.MemberCollaborator, "POST /api/ia/test", s.testIA)
	auth(store.MemberGuest, "GET /api/ia/cuentas", s.iaCuentas)
	plat(store.MemberAdmin, "GET /api/ia/orgs", s.iaOrgs)
	plat(store.MemberAdmin, "GET /api/ia/local", s.getLocalModel)
	plat(store.MemberAdmin, "PUT /api/ia/local", s.putLocalModel)
	plat(store.MemberAdmin, "POST /api/ia/local/probe", s.probeLocal)
	plat(store.MemberAdmin, "PUT /api/ia/orgs/{id}/allowance", s.putIAAllowance)
	plat(store.MemberAdmin, "PUT /api/ia/cap", s.putIACap)
	// Platicar una entrada: a conversation about a Ruta entry (platica.go).
	s.platicaRoutes(auth)
	s.ayudanteRoutes(auth)
	s.buscarRoutes(auth)
	auth(store.MemberAdmin, "PUT /api/members/{login}", s.putMember)
	auth(store.MemberAdmin, "DELETE /api/members/{login}", s.deleteMember)
	auth(store.MemberAdmin, "GET /api/demo-links", s.listDemoLinks)
	auth(store.MemberAdmin, "POST /api/demo-links", s.createDemoLink)
	auth(store.MemberAdmin, "DELETE /api/demo-links/{id}", s.deleteDemoLink)
	auth(store.MemberAdmin, "GET /api/installations", s.installations)
	auth(store.MemberAdmin, "GET /api/installations/{id}/repos", s.repos)
	auth(store.MemberAdmin, "POST /api/installations/{id}/connect", s.connectInstallation)
	auth(store.MemberAdmin, "DELETE /api/installations/{id}", s.disconnectInstallation)
	plat(store.MemberAdmin, "GET /api/org-installations", s.orgInstallations)
	plat(store.MemberAdmin, "PUT /api/org-installations/{id}", s.giveInstallation)
	plat(store.MemberAdmin, "DELETE /api/org-installations/{id}", s.takeInstallation)
	auth(store.MemberAdmin, "GET /api/zones", s.zones)
	plat(store.MemberGuest, "GET /api/environment", s.environment)
	plat(store.MemberAdmin, "GET /api/environment/restore-drills", s.restoreDrills)
	plat(store.MemberAdmin, "GET /api/environment/restore-drills/targets", s.restoreDrillTargets)
	plat(store.MemberAdmin, "GET /api/environment/restore-drills/{id}", s.restoreDrillResult)
	plat(store.MemberAdmin, "POST /api/environment/restore-drills", s.queueRestoreDrill)
	plat(store.MemberGuest, "GET /api/environment/capacity", s.getCapacity)
	plat(store.MemberAdmin, "PUT /api/environment/capacity", s.putCapacity)
	// «Sugerir»: what the last two weeks say of the capacity (encargo 128).
	plat(store.MemberAdmin, "GET /api/environment/capacity/sugerir", s.sugerirCapacidad)
	plat(store.MemberAdmin, "GET /api/environment/trampas", s.getTrampas)
	plat(store.MemberAdmin, "POST /api/environment/trampas/probar", s.probarTrampas)
	plat(store.MemberAdmin, "POST /api/environment/trampas/rotar", s.rotarTrampas)
	// «What leaves here» (encargo 110): the list, and the test from a pod.
	// Servers of one's own, over SSH, for environments (internal/api/servidores.go, encargo 163).
	plat(store.MemberAdmin, "GET /api/servidores", s.listarServidores)
	plat(store.MemberAdmin, "POST /api/servidores", s.crearServidor)
	plat(store.MemberAdmin, "PUT /api/servidores/{nombre}", s.cambiarServidor)
	plat(store.MemberAdmin, "DELETE /api/servidores/{nombre}", s.borrarServidor)
	plat(store.MemberAdmin, "POST /api/servidores/{nombre}/probar", s.probarServidor)
	plat(store.MemberAdmin, "POST /api/servidores/{nombre}/huella", s.confirmarHuella)
	plat(store.MemberAdmin, "GET /api/servidores/{nombre}/corre", s.correServidor)
	plat(store.MemberAdmin, "GET /api/environment/externos", s.getExternos)
	plat(store.MemberAdmin, "POST /api/environment/externos/probar", s.probarExternos)
	// The mirror of OSV at home (encargo 169): one computer has it too.
	plat(store.MemberAdmin, "GET /api/osv/volcados", s.getVolcadosOSV)
	plat(store.MemberAdmin, "PUT /api/osv/volcados/{eco}/partes/{n}", s.putParteOSV)
	plat(store.MemberAdmin, "POST /api/osv/volcados/{eco}/cargar", s.cargarVolcadoOSV)
	plat(store.MemberAdmin, "DELETE /api/osv/volcados/{eco}", s.borrarVolcadoOSV)
	// A node's drawer: what it did, and what a node «a ratos» does (nodos.go).
	plat(store.MemberGuest, "GET /api/environment/nodes/{node}/cifras", s.cifrasNodo)
	plat(store.MemberAdmin, "PUT /api/environment/a-ratos/{node}", s.putARatos)
	// The infrastructure agent (agente_infra.go).
	plat(store.MemberGuest, "GET /api/environment/agente", s.getAgenteInfra)
	plat(store.MemberAdmin, "PUT /api/environment/agente", s.putAgenteInfra)
	plat(store.MemberAdmin, "POST /api/environment/agente/mirar", s.mirarAgenteInfra)
	plat(store.MemberAdmin, "POST /api/environment/agente/hallazgos/{id}/hacer", s.hacerAgenteInfra)
	plat(store.MemberAdmin, "POST /api/environment/agente/hallazgos/{id}/no-ahora", s.noAhoraAgenteInfra)
	// The platform's live settings show how the cluster is laid out: its
	// administrators only, to read them too.
	plat(store.MemberAdmin, "GET /api/environment/settings", s.getSettings)
	plat(store.MemberAdmin, "GET /api/environment/settings/boundary-check", s.boundaryCheck)
	plat(store.MemberAdmin, "PUT /api/environment/settings/{key}", s.putSetting)
	plat(store.MemberAdmin, "DELETE /api/environment/settings/{key}", s.deleteSetting)
	// Keys and settings: the keys are tested before they are saved, and
	// never shown (internal/api/llaves.go).
	plat(store.MemberAdmin, "GET /api/llaves", s.getLlaves)
	plat(store.MemberAdmin, "POST /api/llaves/{llave}", s.postLlave)
	plat(store.MemberAdmin, "POST /api/ajustes-probados/{ajuste}/prueba", s.probarAjuste)
	plat(store.MemberAdmin, "POST /api/ajustes-probados/{ajuste}", s.cambiarAjuste)
	plat(store.MemberAdmin, "DELETE /api/ajustes-probados/{ajuste}", s.volverAjuste)
	plat(store.MemberGuest, "GET /api/platform/version", s.platformVersion)
	plat(store.MemberAdmin, "GET /api/platform/published", s.platformPublished)
	plat(store.MemberAdmin, "POST /api/platform/install", s.platformInstall)
	plat(store.MemberAdmin, "POST /api/platform/back", s.platformBack)
	plat(store.MemberAdmin, "PUT /api/platform/auto-update", s.platformAutoUpdate)
	plat(store.MemberAdmin, "POST /api/platform/update", s.updatePlatform)
	// Updating without internet (encargo 122): a signed package, uploaded
	// in pieces or put in IMPORTAR_DIR (importar.go).
	plat(store.MemberAdmin, "GET /api/platform/importar", s.getImportar)
	plat(store.MemberAdmin, "PUT /api/platform/importar/partes/{n}", s.putParteImportar)
	plat(store.MemberAdmin, "POST /api/platform/importar", s.pedirImportar)
	// Dormir and Despertar, on a computer (internal/api/dormir.go).
	plat(store.MemberGuest, "GET /api/dormir", s.getDormir)
	plat(store.MemberAdmin, "POST /api/dormir", s.postDormir)
	plat(store.MemberAdmin, "POST /api/despertar", s.postDespertar)
	plat(store.MemberAdmin, "PUT /api/dormir/opciones", s.putDormirOpciones)
	plat(store.MemberGuest, "GET /api/services", s.services)
	plat(store.MemberGuest, "GET /api/stats/delivery", s.delivery)
	auth(store.MemberGuest, "GET /api/stats/visits", s.visitsSummary)
	plat(store.MemberAdmin, "GET /api/registro", s.listRegistro)
	// The lookout on the Log page (internal/api/vigia.go).
	plat(store.MemberAdmin, "GET /api/vigia", s.getVigia)
	plat(store.MemberAdmin, "GET /api/vigia/nuevos", s.vigiaNuevos)
	plat(store.MemberAdmin, "PUT /api/vigia", s.putVigia)
	plat(store.MemberAdmin, "POST /api/vigia/revisar", s.revisarVigia)
	plat(store.MemberAdmin, "POST /api/vigia/hallazgos/{id}/encargo", s.decidirHallazgo(store.HallazgoEncargo))
	plat(store.MemberAdmin, "POST /api/vigia/hallazgos/{id}/ruta", s.decidirHallazgo(store.HallazgoRuta))
	plat(store.MemberAdmin, "POST /api/vigia/hallazgos/{id}/descartar", s.decidirHallazgo(store.HallazgoDescartado))
	plat(store.MemberGuest, "GET /api/problems", s.listProblems)
	plat(store.MemberGuest, "GET /api/problems/count", s.problemCount)
	plat(store.MemberCollaborator, "POST /api/problems/{id}/dismiss", s.dismissProblem)
	plat(store.MemberGuest, "GET /api/problems/se-reparan", s.seReparan)
	plat(store.MemberAdmin, "PUT /api/problems/se-reparan", s.putSeRepara)
	auth(store.MemberGuest, "GET /api/ruta", s.listRuta)
	auth(store.MemberCollaborator, "POST /api/ruta", s.addRuta)
	auth(store.MemberCollaborator, "PUT /api/ruta/{id}", s.updateRuta)
	auth(store.MemberCollaborator, "POST /api/ruta/{id}/archive", s.archiveRuta)
	auth(store.MemberGuest, "GET /api/ruta/activity", s.rutaActivity)
	// What is known of the open to-dos, and a person's «Sigue abierto» (Ruta 267).
	auth(store.MemberGuest, "GET /api/ruta/estado", s.rutaEstado)
	auth(store.MemberCollaborator, "POST /api/ruta/{id}/sigue-abierto", s.sigueAbierto)
	auth(store.MemberGuest, "GET /api/ruta/portada", s.portada)
	// «Ahora»: which agent works on what, and its last call (Ruta 267).
	auth(store.MemberGuest, "GET /api/ruta/ahora", s.rutaAhora)
	// Lo aprendido: the lessons each part learned, and what people teach it (lecciones.go).
	auth(store.MemberGuest, "GET /api/lecciones", s.listLecciones)
	auth(store.MemberGuest, "GET /api/lecciones/{id}", s.getLeccion)
	auth(store.MemberCollaborator, "POST /api/lecciones", s.ensenarLeccion)
	auth(store.MemberCollaborator, "PUT /api/lecciones/{id}", s.editarLeccion)
	auth(store.MemberCollaborator, "POST /api/lecciones/{id}/estado", s.estadoLeccion)
	// The bitácora: every action, by people and agents (collaborators and
	// administrators: arguments can show more than guests should see).
	// The señales de vida: what this installation sends, for the operators.
	plat(store.MemberAdmin, "GET /api/senales/estado", s.verSenales)
	// The comments people write to the team, where they are received (decision 145).
	plat(store.MemberAdmin, "GET /api/opiniones", s.listarOpiniones)
	plat(store.MemberAdmin, "GET /api/opiniones/cuenta", s.cuentaOpiniones)
	plat(store.MemberAdmin, "GET /api/opiniones/{id}", s.verOpinion)
	plat(store.MemberAdmin, "PUT /api/opiniones/{id}", s.cambiarOpinion)
	plat(store.MemberAdmin, "POST /api/opiniones/{id}/reclasificar", s.reclasificarOpinion)
	plat(store.MemberAdmin, "POST /api/opiniones/{id}/respuesta", s.responderOpinion)
	plat(store.MemberAdmin, "POST /api/opiniones/{id}/ruta", s.pasarOpinionALaRuta)
	plat(store.MemberAdmin, "PUT /api/senales/estado", s.putSenales)
	plat(store.MemberAdmin, "GET /api/senales/instalaciones", s.listarInstalaciones)
	plat(store.MemberAdmin, "PUT /api/senales/instalaciones/{id}/equipo", s.marcarEquipo)
	auth(store.MemberCollaborator, "GET /api/bitacora", s.listBitacora)
	auth(store.MemberCollaborator, "GET /api/bitacora/verificar", s.verifyBitacora)
	// Changes to production agents ask for; an administrator decides.
	auth(store.MemberCollaborator, "GET /api/aprobaciones", s.listAprobaciones)
	auth(store.MemberAdmin, "POST /api/aprobaciones/{id}/decidir", s.decidirAprobacion)
	auth(store.MemberGuest, "GET /api/activity/stream", s.activityStream)
	auth(store.MemberGuest, "GET /api/encargos", s.listEncargos)
	auth(store.MemberCollaborator, "POST /api/encargos", s.createEncargo)
	auth(store.MemberGuest, "GET /api/encargos/{id}", s.getEncargo)
	auth(store.MemberCollaborator, "POST /api/encargos/{id}/review", s.reviewEncargo)
	auth(store.MemberCollaborator, "POST /api/encargos/{id}/cancel", s.cancelEncargo)
	auth(store.MemberCollaborator, "POST /api/encargos/{id}/soltar", s.soltarEncargo)
	auth(store.MemberCollaborator, "POST /api/encargos/{id}/route", s.routeEncargo)
	auth(store.MemberCollaborator, "POST /api/encargos/{id}/estimate", s.reestimateEncargo)
	auth(store.MemberCollaborator, "POST /api/encargos/do", s.doEncargos)
	auth(store.MemberGuest, "GET /api/encargos/cola", s.cola)
	auth(store.MemberCollaborator, "POST /api/encargos/cola/orden", s.reorderCola)
	auth(store.MemberCollaborator, "POST /api/encargos/{id}/app", s.setEncargoApp)
	auth(store.MemberCollaborator, "POST /api/encargos/{id}/stop", s.stopEncargo)
	auth(store.MemberCollaborator, "POST /api/encargos/{id}/actualizar", s.pedirActualizar)
	// What the coding agent asks: a person answers, or passes it to their agent (preguntas.go).
	auth(store.MemberCollaborator, "POST /api/encargos/{id}/answer", s.answerEncargo)
	auth(store.MemberCollaborator, "POST /api/encargos/{id}/pass", s.passEncargo)
	// What each agent may do (permisos.go): seen by members, changed by
	// administrators; an agent's request answered (a no by a collaborator).
	auth(store.MemberGuest, "GET /api/permisos", s.permisosView)
	auth(store.MemberAdmin, "PUT /api/permisos/{sujeto}", s.putPermisos)
	auth(store.MemberAdmin, "DELETE /api/permisos/dados/{id}", s.deletePermisoDado)
	auth(store.MemberCollaborator, "POST /api/permisos/pedidos/{id}", s.answerPermiso)
	// Rules finer than one mode (encargo 125), and «what may this key do?».
	auth(store.MemberAdmin, "POST /api/permisos/reglas", s.postPermisoRegla)
	auth(store.MemberAdmin, "PUT /api/permisos/reglas/{id}", s.putPermisoRegla)
	auth(store.MemberAdmin, "DELETE /api/permisos/reglas/{id}", s.deletePermisoRegla)
	auth(store.MemberGuest, "GET /api/permisos/simular", s.simularPermisos)
	// What people say about agents' work (a cargo, an encargo), and agents'
	// answers, which reach the person who commented in the bell.
	auth(store.MemberGuest, "GET /api/comentarios", s.listComentarios)
	auth(store.MemberCollaborator, "POST /api/comentarios", s.addComentario)
	auth(store.MemberGuest, "GET /api/comentarios/respuestas", s.respuestasSinVer)
	auth(store.MemberGuest, "POST /api/comentarios/vistos", s.verRespuestas)
	auth(store.MemberAdmin, "GET /api/agent-keys", s.listAgentKeys)
	auth(store.MemberAdmin, "POST /api/agent-keys", s.createAgentKey)
	auth(store.MemberAdmin, "DELETE /api/agent-keys/{id}", s.revokeAgentKey)
	auth(store.MemberAdmin, "PUT /api/agent-keys/{id}/modelo", s.putAgentKeyModelo)
	plat(store.MemberGuest, "GET /api/addon-catalog", s.addonCatalog)
	plat(store.MemberGuest, "GET /api/installed", s.listInstalled)
	plat(store.MemberGuest, "GET /api/installed/{name}", s.getInstalled)
	plat(store.MemberAdmin, "PUT /api/installed/{name}", s.putInstalled)
	plat(store.MemberAdmin, "POST /api/installed/{name}/sync", s.syncInstalled)
	plat(store.MemberAdmin, "PATCH /api/installed/{name}", s.patchInstalled)
	plat(store.MemberAdmin, "DELETE /api/installed/{name}", s.deleteInstalled)
	plat(store.MemberGuest, "GET /api/addons", s.listAddons)
	plat(store.MemberGuest, "GET /api/addons/{addon}", s.getAddon)
	plat(store.MemberAdmin, "PUT /api/addons/{addon}", s.putAddon)
	plat(store.MemberGuest, "GET /api/addons/{addon}/runs", s.listAddonRuns)
	plat(store.MemberCollaborator, "POST /api/addons/{addon}/runs", s.startAddonRun)
	plat(store.MemberGuest, "GET /api/addons/{addon}/runs/{id}", s.getAddonRun)
	auth(store.MemberGuest, "GET /api/apps/{app}/addons", s.appAddons)
	auth(store.MemberCollaborator, "PUT /api/apps/{app}/addons/{addon}", s.putAppAddon)
	auth(store.MemberAdmin, "PUT /api/apps/{app}/auto-encargo", s.putAppAutoEncargo)
	auth(store.MemberAdmin, "PUT /api/apps/{app}/auto-merge", s.putAppAutoMerge)
	auth(store.MemberAdmin, "PUT /api/apps/{app}/integration-queue", s.putAppIntegrationQueue)
	// Where the app keeps its configuration in git (GitOps, encargo 157).
	auth(store.MemberGuest, "GET /api/apps/{app}/gitops", s.getGitOps)
	auth(store.MemberAdmin, "PUT /api/apps/{app}/gitops", s.putGitOps)
	auth(store.MemberAdmin, "PUT /api/apps/{app}/gitops/renovate", s.putRenovateGit)
	auth(store.MemberCollaborator, "POST /api/apps/{app}/gitops/export", s.exportGitOps)
	auth(store.MemberGuest, "GET /api/apps/{app}/gitops/vista-previa", s.vistaPreviaGit)
	auth(store.MemberCollaborator, "POST /api/apps/{app}/gitops/sincronizar", s.sincronizarGit)
	auth(store.MemberAdmin, "POST /api/apps/{app}/gitops/desvio/{ambiente}/regresar", s.regresarDesvio)
	auth(store.MemberAdmin, "POST /api/apps/{app}/gitops/desvio/{ambiente}/guardar", s.guardarDesvio)
	// Other forms of the repository (encargo 160).
	auth(store.MemberCollaborator, "POST /api/apps/{app}/gitops/promover/{ambiente}", s.promoverEnGit)
	auth(store.MemberGuest, "GET /api/apps/{app}/gitops/desvio-ramas", s.desvioRamas)
	// What runs there and git does not describe (encargo 162).
	auth(store.MemberGuest, "GET /api/apps/{app}/corre", s.getCorre)
	auth(store.MemberCollaborator, "POST /api/apps/{app}/corre/adoptar", s.adoptarCorre)
	plat(store.MemberAdmin, "POST /api/corre/contenedores/{nombre}/quitar", s.quitarSuelto)
	auth(store.MemberAdmin, "PUT /api/apps/{app}/solo-local", s.putAppSoloLocal)
	// How the app's default branch is protected on its forja (encargo 141).
	auth(store.MemberGuest, "GET /api/apps/{app}/proteccion", s.getProteccion)
	auth(store.MemberCollaborator, "POST /api/apps/{app}/proteccion", s.revisarProteccion)
	auth(store.MemberGuest, "GET /api/apps/{app}/proteccion/regla", s.reglaProteccion)
	// Who enters an app: its list, kept by the organization's administrators.
	auth(store.MemberAdmin, "GET /api/apps/{app}/members", s.getAppMembers)
	auth(store.MemberAdmin, "PUT /api/apps/{app}/members", s.putAppList)
	auth(store.MemberAdmin, "PUT /api/apps/{app}/members/{login}", s.putAppMember)
	auth(store.MemberAdmin, "DELETE /api/apps/{app}/members/{login}", s.deleteAppMember)
	plat(store.MemberAdmin, "POST /api/dns/sync", s.dnsSync)
	plat(store.MemberAdmin, "POST /api/notifications/test", s.testNotification)
	auth(store.MemberAdmin, "POST /api/propose", s.propose)
	plat(store.MemberAdmin, "GET /api/namespaces/{name}/migration", s.migration)
	plat(store.MemberGuest, "GET /api/mercado", s.listMercado)
	plat(store.MemberCollaborator, "POST /api/mercado", s.openPuesto)
	plat(store.MemberCollaborator, "POST /api/mercado/preview", s.previewMercado)
	plat(store.MemberGuest, "GET /api/mercado/{app}", s.getPuesto)
	plat(store.MemberCollaborator, "PUT /api/mercado/{app}", s.savePuesto)
	auth(store.MemberGuest, "GET /api/apps", s.listApps)
	auth(store.MemberAdmin, "POST /api/apps", s.createApp)
	auth(store.MemberGuest, "GET /api/apps/{app}", s.getApp)
	auth(store.MemberAdmin, "DELETE /api/apps/{app}", s.deleteApp)
	auth(store.MemberGuest, "GET /api/apps/{app}/impact", s.deleteImpact)
	auth(store.MemberGuest, "GET /api/apps/{app}/barda", s.appBarda)
	auth(store.MemberAdmin, "POST /api/apps/{app}/disconnect", s.disconnectApp)
	auth(store.MemberGuest, "GET /api/apps/{app}/runs", s.listRuns)
	auth(store.MemberGuest, "GET /api/apps/{app}/nodos", s.appNodos)
	auth(store.MemberGuest, "GET /api/apps/{app}/branch-kinds", s.branchKinds)
	auth(store.MemberGuest, "GET /api/apps/{app}/caminos", s.appCaminos)
	auth(store.MemberGuest, "GET /api/apps/{app}/abiertas", s.appAbiertas)
	auth(store.MemberGuest, "GET /api/apps/{app}/choques", s.appChoques)
	// Its live copies, on the Caminos tab (copias.go).
	s.copiasRoutes(auth)
	// Its dependency updates' reports, and putting it up to date (al_dia.go, decision 191).
	s.alDiaRoutes(auth)
	// The dependencies it holds back, and their Renovate rules (retenciones.go, encargo 143).
	s.retencionesRoutes(auth)
	// The security review of each run, and its passes (seguridad.go, encargo 167).
	s.seguridadRoutes(auth)
	s.seguridadAgenteRoutes(auth)
	// The rungs in its Settings: suggestions, olfato and simulator (peldanos.go, encargo 174).
	s.peldanosRoutes(auth)
	auth(store.MemberGuest, "GET /api/apps/{app}/libreta", s.appLibreta)
	auth(store.MemberCollaborator, "POST /api/apps/{app}/libreta", s.anotarPedido)
	auth(store.MemberCollaborator, "POST /api/apps/{app}/libreta/{id}/discard", s.descartarPedido)
	auth(store.MemberGuest, "GET /api/apps/{app}/mesa", s.appMesa)
	auth(store.MemberCollaborator, "POST /api/apps/{app}/mesa/close", s.closeSpare)
	auth(store.MemberGuest, "GET /api/mesa", s.mesaCounts)
	auth(store.MemberGuest, "GET /api/corriendo", s.corriendo)
	auth(store.MemberCollaborator, "POST /api/apps/{app}/runs", s.triggerRun)
	auth(store.MemberGuest, "GET /api/universe", s.universe)
	auth(store.MemberGuest, "GET /api/summary", s.getSummary)
	auth(store.MemberCollaborator, "POST /api/summary/redo", s.redoSummary)
	auth(store.MemberGuest, "GET /api/universe/spans", s.universeSpans)
	auth(store.MemberGuest, "GET /api/universe/traces", s.universeTraces)
	auth(store.MemberGuest, "GET /api/universe/traces/{id}", s.universeTrace)
	auth(store.MemberGuest, "GET /api/apps/{app}/releases", s.listReleases)
	auth(store.MemberGuest, "GET /api/apps/{app}/reliability", s.reliability)
	auth(store.MemberGuest, "GET /api/apps/{app}/visits", s.visits)
	auth(store.MemberGuest, "GET /api/apps/{app}/visits/{site}/sessions/{session}", s.visitActivity)
	auth(store.MemberGuest, "GET /api/apps/{app}/releases/{number}/tasks/{task}/log", s.releaseTaskLog)
	auth(store.MemberGuest, "GET /api/apps/{app}/releases/{number}/evidence", s.releaseEvidence)
	auth(store.MemberAdmin, "POST /api/apps/{app}/rollback", s.rollback)
	auth(store.MemberGuest, "GET /api/apps/{app}/ambientes", s.getAmbientes)
	auth(store.MemberAdmin, "POST /api/apps/{app}/ambientes/{ambiente}/promover", s.promover)
	auth(store.MemberGuest, "GET /api/apps/{app}/resources", s.resources)
	auth(store.MemberAdmin, "GET /api/apps/{app}/secrets/{secret}", s.getSecret)
	auth(store.MemberAdmin, "PUT /api/apps/{app}/secrets/{secret}", s.putSecret)
	auth(store.MemberGuest, "GET /api/apps/{app}/preview-secrets", s.previewSecrets)
	auth(store.MemberGuest, "GET /api/apps/{app}/events", s.appEvents)
	auth(store.MemberGuest, "GET /api/runs/{id}", s.getRun)
	auth(store.MemberCollaborator, "POST /api/runs/{id}/cancel", s.cancelRun)
	auth(store.MemberCollaborator, "POST /api/runs/{id}/retry", s.retryRun)
	auth(store.MemberCollaborator, "POST /api/runs/{id}/steps/{step}/run", s.correrPaso)
	auth(store.MemberCollaborator, "POST /api/runs/{id}/ready", s.listaRun)
	auth(store.MemberCollaborator, "POST /api/runs/{id}/merge", s.approveMerge)
	auth(store.MemberGuest, "GET /api/runs/{id}/integration", s.integrationStatus)
	auth(store.MemberCollaborator, "POST /api/runs/{id}/integration", s.requestIntegrationTest)
	auth(store.MemberAdmin, "POST /api/runs/{id}/integration/publish", s.approveInternalPublication)
	// The inbox «Para integrar»: what is ready in every app, merged from one place (bandeja.go, Ruta 272).
	auth(store.MemberGuest, "GET /api/bandeja", s.getBandeja)
	auth(store.MemberCollaborator, "POST /api/bandeja/integrar", s.bandejaIntegrar)
	// When El Pregonero's summary of the day goes out (encargo 127).
	auth(store.MemberGuest, "GET /api/bandeja/pregonero", s.getPregonero)
	auth(store.MemberAdmin, "PUT /api/bandeja/pregonero", s.putPregonero)
	auth(store.MemberCollaborator, "POST /api/runs/{id}/pull", s.openPull)
	auth(store.MemberGuest, "GET /api/runs/{id}/fix", s.getRunFix)
	auth(store.MemberCollaborator, "POST /api/runs/{id}/fix", s.runFix)
	auth(store.MemberCollaborator, "POST /api/runs/{id}/fix/add", s.addFix)
	auth(store.MemberGuest, "GET /api/runs/{id}/fixes/{fix}/log", s.fixRunLog)
	auth(store.MemberGuest, "GET /api/runs/{id}/steps/{step}/log", s.stepLog)
	auth(store.MemberGuest, "GET /api/runs/{id}/dry/{task}/log", s.dryTaskLog)
	auth(store.MemberGuest, "GET /api/runs/{id}/events", s.runEvents)
	auth(store.MemberGuest, "GET /api/runs/{id}/diagnosis", s.getDiagnosis)
	auth(store.MemberCollaborator, "POST /api/runs/{id}/diagnosis", s.askDiagnosis)
	auth(store.MemberCollaborator, "POST /api/runs/{id}/diagnosis/feedback", s.diagnosisFeedback)

	mux.Handle("/", s.ui())
	if s.MCP == nil {
		return s.redirectHosts(s.guard(localized(s.registrando(mux))))
	}
	// /mcp has its own auth (agent keys) and speaks JSON-RPC, which the
	// translating middleware must not touch.
	outer := http.NewServeMux()
	outer.Handle("/mcp", s.MCP)
	if s.Git != nil {
		outer.Handle("/git/", s.Git)
	}
	outer.Handle("/", localized(s.registrando(mux)))
	return s.redirectHosts(s.guard(outer))
}

// clusterOnly is a platform route about the cluster itself (its environment,
// services, add-ons, namespaces): without a cluster it answers 503.
func clusterOnly(pattern string) bool {
	for _, p := range []string{"/api/environment", "/api/services", "/api/addon", "/api/installed", "/api/namespaces/", "/api/addons"} {
		if strings.Contains(pattern, p) {
			return true
		}
	}
	return false
}

// machinePaths keep answering on a redirected host: what GitHub, agents
// and websites call there is moved one by one, and machines do not all
// follow redirects.
var machinePaths = []string{"/api/webhooks/", "/mcp", "/api/public/", "/healthz", "/instalar", "/api/senales"}

// redirectHosts sends people who visit one of RedirectHosts (an old
// address) to BaseURL, same path and query (308). Machine paths answer
// there as before.
func (s *Server) redirectHosts(next http.Handler) http.Handler {
	if len(s.RedirectHosts) == 0 {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if fh := r.Header.Get("X-Forwarded-Host"); fh != "" {
			host = fh
		}
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && slices.ContainsFunc(s.RedirectHosts, func(h string) bool { return strings.EqualFold(h, host) }) &&
			!slices.ContainsFunc(machinePaths, func(p string) bool {
				return r.URL.Path == strings.TrimSuffix(p, "/") || strings.HasPrefix(r.URL.Path, p)
			}) {
			http.Redirect(w, r, s.BaseURL+r.URL.RequestURI(), http.StatusPermanentRedirect)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// guard adds security headers and rejects cross-site state changes. The
// session cookie is SameSite=Lax; the Origin check covers older browsers.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		// The same base as every app gets (encargo 166), stricter where the
		// platform can be: nobody frames it.
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
		h.Set("Content-Security-Policy", "frame-ancestors 'none'; object-src 'none'; base-uri 'self'")
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.URL.Path != "/api/webhooks/github" {
			if o := r.Header.Get("Origin"); o != "" && !sameOrigin(o, r) {
				http.Error(w, "cross-origin request refused", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// sameOrigin reports whether a browser's Origin header names the host the
// request came in on (behind the ingress, X-Forwarded-Host). Requests that
// change something must come from rendimiento's own pages.
func sameOrigin(origin string, r *http.Request) bool {
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	host := r.Host
	if fh := r.Header.Get("X-Forwarded-Host"); fh != "" {
		host = fh
	}
	return u.Host == host
}

// ---- sessions ----

// hashToken is what the database keeps of a session token: its SHA-256, so
// a copy of the sessions table cannot be used to sign in.
func hashToken(t string) string {
	sum := sha256.Sum256([]byte(t))
	return hex.EncodeToString(sum[:])
}

// randomToken is 32 random bytes in hex: session tokens and OAuth states.
func randomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// route is an authenticated route, the least role it takes, and whether
// that role counts in the platform's organization rather than the person's
// current one.
type route struct {
	pattern, role string
	platform      bool
	// sinBitacora, when set, is why a change is kept out of the bitácora
	// on purpose (registered with anonima): a row would say who did it.
	sinBitacora string
}

type roleKey struct{}
type orgKey struct{}

// roleOf is the signed-in person's role in their current organization (set
// by requireRole).
func roleOf(r *http.Request) string {
	role, _ := r.Context().Value(roleKey{}).(string)
	return role
}

// orgOf is the organization the signed-in person works in (set by
// requireRole).
func orgOf(r *http.Request) int64 {
	if id, ok := r.Context().Value(orgKey{}).(int64); ok {
		return id
	}
	return store.DefaultOrg
}

// requireRole wraps a handler for signed-in members: it reads the session
// cookie, finds whose it is and their role in the organization, answers 401
// without a session or membership and 403 below the route's role, and
// passes the login on. A route about one app (its {app}, a run's, an
// encargo's) takes the role on that app (store.AppAccess.Role); an app the
// person may not see is judged like one that does not exist (the
// organization's role, then 404 from the handler).
func (s *Server) requireRole(platform bool, min string, h func(http.ResponseWriter, *http.Request, string)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err != nil {
			httpError(w, http.StatusUnauthorized, "sign in with GitHub first")
			return
		}
		ctx, hash := r.Context(), hashToken(c.Value)
		login, org, err := s.Store.SessionInfo(ctx, hash)
		if err != nil {
			httpError(w, http.StatusUnauthorized, "session expired; sign in again")
			return
		}
		role, err := s.Store.MemberRole(ctx, org, login)
		if errors.Is(err, store.ErrNotFound) {
			// Taken out of the organization the session worked in: go on in
			// another one the person still belongs to, if any.
			orgs, oerr := s.Store.OrgsOf(ctx, login)
			if oerr != nil || len(orgs) == 0 {
				httpError(w, http.StatusUnauthorized, "you are no longer a member here; ask an administrator")
				return
			}
			org, role, err = orgs[0].ID, orgs[0].Role, s.Store.SetSessionOrg(ctx, hash, orgs[0].ID)
		}
		if err != nil {
			httpError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if store.IsDemoLogin(login) {
			// A demo link's guest only ever reads its own organization.
			if platform {
				httpError(w, http.StatusForbidden, "this belongs to the platform's operators")
				return
			}
			role = store.MemberGuest
		}
		acc, err := s.Store.AppAccessOf(ctx, org, login, role)
		if err != nil {
			httpError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if store.IsDemoLogin(login) {
			acc = acc.Narrowed(store.MemberGuest)
		}
		need, appRole := role, ""
		if app, ok := s.routeApp(r); ok {
			appRole = acc.Role(app)
		}
		if appRole != "" {
			need = appRole // the role on the app the route is about
		}
		if platform {
			// The platform's own organization decides (not the current
			// one), and no more than the app's role when it is about one.
			plat, err := s.Store.MemberRole(ctx, store.DefaultOrg, login)
			if errors.Is(err, store.ErrNotFound) {
				httpError(w, http.StatusForbidden, "this belongs to the platform's operators")
				return
			} else if err != nil {
				httpError(w, http.StatusInternalServerError, err.Error())
				return
			}
			if appRole == "" || store.RoleRank(plat) < store.RoleRank(need) {
				need = plat
			}
		}
		if store.RoleRank(need) < store.RoleRank(min) {
			httpError(w, http.StatusForbidden, "your role here does not allow this; ask an administrator")
			return
		}
		ctx = context.WithValue(context.WithValue(context.WithValue(ctx, roleKey{}, role), orgKey{}, org), accessKey{}, acc)
		h(w, r.WithContext(ctx), login)
	})
}

// forja is where the apps' code lives: GitHub, through its App (step 2 of
// Ruta 102 picks it per app).
func (s *Server) forja() forja.Forja { return s.GitHub }

// secureCookies: cookies are HTTPS-only when the platform is served on HTTPS.
func (s *Server) secureCookies() bool { return strings.HasPrefix(s.BaseURL, "https://") }

// login starts "Sign in with GitHub": it sets a random state in a cookie and
// sends the browser to GitHub, which comes back to callback with a code.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	f := s.forja()
	if f.Ready() != nil {
		http.Redirect(w, r, "/setup", http.StatusFound)
		return
	}
	// GitHub returns to BaseURL, and the state cookie must be there to meet
	// it: a login started on another of the platform's hosts starts over
	// on BaseURL's.
	if u := s.loginElsewhere(r); u != "" {
		http.Redirect(w, r, u, http.StatusFound)
		return
	}
	state := randomToken()
	http.SetCookie(w, &http.Cookie{Name: "oauth_state", Value: state, Path: "/api/auth", MaxAge: 600, HttpOnly: true, Secure: s.secureCookies(), SameSite: http.SameSiteLaxMode})
	to, err := f.AuthorizeURL(state, s.BaseURL+"/api/auth/callback")
	if err != nil {
		http.Redirect(w, r, "/setup", http.StatusFound)
		return
	}
	http.Redirect(w, r, to, http.StatusFound)
}

// loginElsewhere is BaseURL's login address when r came in on another
// host (an old or extra domain of the platform), or "".
func (s *Server) loginElsewhere(r *http.Request) string {
	base, err := url.Parse(s.BaseURL)
	if err != nil || base.Host == "" {
		return ""
	}
	host := r.Host
	if fh := r.Header.Get("X-Forwarded-Host"); fh != "" {
		host = fh
	}
	if host == "" || strings.EqualFold(host, base.Host) {
		return ""
	}
	return s.BaseURL + "/api/auth/login"
}

// callback finishes the GitHub sign-in: it checks the state against the
// cookie (so nobody can make you sign in as them), trades the code for the
// GitHub login, refuses logins not in ALLOWED_USERS, and opens a session of
// 7 days.
func (s *Server) callback(w http.ResponseWriter, r *http.Request) {
	f := s.forja()
	if err := f.Ready(); err != nil {
		httpError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	st, err := r.Cookie("oauth_state")
	if err != nil || subtle.ConstantTimeCompare([]byte(st.Value), []byte(r.URL.Query().Get("state"))) != 1 {
		httpError(w, http.StatusBadRequest, "login state mismatch; try again")
		return
	}
	// The person said no on GitHub's page (error=access_denied, and no
	// code): nothing failed, and the welcome page is where they were.
	if r.URL.Query().Get("error") != "" {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	login, err := f.SignIn(r.Context(), r.URL.Query().Get("code"))
	if err != nil {
		s.Log.Warn("login failed", "err", err)
		httpError(w, http.StatusBadGateway, "GitHub login failed")
		return
	}
	// Step 3 of the setup page with GitHub: the App exists, and whoever
	// proved the setup token in this browser signs in as the first
	// administrator.
	if _, ok := s.installSession(r); ok && !s.installed(r.Context()) {
		s.claimInstall(w, r, login)
		return
	}
	s.openSession(w, r, login)
}

// openSession signs login in, once a forja said who they are: it refuses
// logins that are no one's member, and opens a session of 7 days.
func (s *Server) openSession(w http.ResponseWriter, r *http.Request, login string) {
	s.openSessionTo(w, r, login, "/")
}

// noAccessCookie carries, for a few minutes, the account of someone who
// signed in without being anyone's member, so «What's coming» can name it.
// The page reads it: it is not HttpOnly, and it opens nothing.
const noAccessCookie = "sin_acceso"

// openSessionTo is openSession, and then the browser goes to "to". Someone
// who is no one's member gets no session: they go to «What's coming»
// (/pronto), which tells them which account they came in with, instead of
// an error page.
func (s *Server) openSessionTo(w http.ResponseWriter, r *http.Request, login, to string) {
	if to, ok := s.startSession(w, r, login, to); ok {
		http.Redirect(w, r, to, http.StatusFound)
	}
}

// startSession is openSessionTo without the redirect, for a sign-in made
// from a page's form (a directory's, internal/api/sso.go): it sets the
// cookies and answers where the browser goes next. false means the answer
// (an error) was already written.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, login, to string) (string, bool) {
	ok, err := s.Store.IsMemberAnywhere(r.Context(), login)
	if err != nil {
		s.Log.Error("login: membership", "login", login, "err", err)
		httpError(w, http.StatusInternalServerError, "could not check membership; try again")
		return "", false
	}
	if !ok {
		s.Log.Warn("login refused", "login", login)
		// The account's name goes in a short cookie, not in the address: a link
		// someone else made cannot put words of its own on that page.
		http.SetCookie(w, &http.Cookie{Name: noAccessCookie, Value: url.QueryEscape(login), Path: "/pronto", MaxAge: 600, Secure: s.secureCookies(), SameSite: http.SameSiteLaxMode})
		return "/pronto?sin-acceso", true
	}
	token := randomToken()
	if err := s.Store.CreateSession(r.Context(), hashToken(token), login, 7*24*time.Hour); err != nil {
		httpError(w, http.StatusInternalServerError, "could not create session")
		return "", false
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/", MaxAge: 7 * 24 * 3600, HttpOnly: true, Secure: s.secureCookies(), SameSite: http.SameSiteLaxMode})
	return to, true
}

// Session signs login in, as GitHub's login does: the cookie of a new
// session. The browser tests' server (hack/interfaz) starts with one.
func (s *Server) Session(ctx context.Context, login string, ttl time.Duration) (*http.Cookie, error) {
	token := randomToken()
	if err := s.Store.CreateSession(ctx, hashToken(token), login, ttl); err != nil {
		return nil, err
	}
	return &http.Cookie{Name: sessionCookie, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode}, nil
}

// logout deletes the session and its cookie.
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		_ = s.Store.DeleteSession(r.Context(), hashToken(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
}

// ---- one-click GitHub App setup (manifest flow) ----

// setupStatus tells the UI, before anyone signs in, whether the platform
// is installed (else the setup page shows, with its state), whether the
// GitHub App exists (and where to install it), which forjas one can sign
// in with, whether the welcome page shows what is happening, where the
// book is, where people without access write, and whether this is the
// product's own site.
func (s *Server) setupStatus(w http.ResponseWriter, r *http.Request) {
	app, err := s.GitHub.Get()
	installed := s.installed(r.Context())
	// github: whether "Sign in with GitHub" leads anywhere (the GitHub App
	// is set up); the welcome page hides the button when GitHub is not
	// connected and the other forjas are.
	out := map[string]any{"configured": installed, "github": s.forja().Ready() == nil, "activity": s.PublicActivity}
	if !installed {
		out["install"] = s.installView(r)
		// How to read the setup token where this platform runs.
		out["tokenCommand"] = s.SetupTokenCommand
		if s.SetupTokenCommand == "" {
			out["tokenCommand"] = "kubectl get secret rendimiento-setup -n rendimiento-system -o jsonpath='{.data.token}' | base64 -d"
		}
	}
	if s.BookURL != "" || s.BookURLEs != "" {
		out["book"] = map[string]string{"en": s.BookURL, "es": s.BookURLEs}
	}
	// Where people without access write, when this installation says so.
	if s.ContactEmail != "" {
		out["contact"] = s.ContactEmail
	}
	// The product site shows its own welcome page and «What's coming».
	if s.ProductSite {
		out["productSite"] = true
	}
	// The GitLabs, Bitbucket workspaces and Forgejos one can sign in with, besides
	// GitHub.
	signIn := []map[string]any{}
	if s.GitLab != nil {
		if list, err := s.Store.GitLabConnections(context.Background()); err == nil {
			for _, c := range list {
				if s.fuera(r.Context(), "forja-"+hostOf(GitLabAddress(c.BaseURL)), GitLabAddress(c.BaseURL), "") != nil {
					continue // the mode «nothing external» refuses it
				}
				signIn = append(signIn, map[string]any{"forja": gitlab.Name, "id": c.ID, "host": gitlab.Host(c.BaseURL)})
			}
		}
	}
	if s.Bitbucket != nil && s.fuera(r.Context(), "forja-api.bitbucket.org", BitbucketAddress, "") == nil {
		if list, err := s.Store.BitbucketConnections(context.Background()); err == nil {
			for _, c := range list {
				signIn = append(signIn, map[string]any{"forja": bitbucket.Name, "id": c.ID, "host": c.Workspace})
			}
		}
	}
	if s.Forgejo != nil {
		if list, err := s.Store.ForgejoConnections(context.Background()); err == nil {
			for _, c := range list {
				if s.fuera(r.Context(), "forja-"+hostOf(c.BaseURL), c.BaseURL, "") != nil {
					continue // the mode «nothing external» refuses it
				}
				signIn = append(signIn, map[string]any{"forja": forgejo.Name, "id": c.ID, "host": forgejo.Host(c.BaseURL)})
			}
		}
	}
	// The providers and directories organizations sign in with
	// (internal/api/sso.go).
	signIn = append(signIn, s.ssoSignInOptions(r.Context())...)
	out["signIn"] = signIn
	if err == nil {
		c := app.Credentials()
		out["appSlug"], out["installURL"] = c.Slug, c.HTMLURL+"/installations/new"
	}
	writeJSON(w, out)
}

// checkSetupToken guards the one-time GitHub App setup: it is refused once
// the App exists. An administrator of the platform connects it from the
// Environment page; before the platform is installed, it needs the token
// from the rendimiento-setup secret (in the URL, compared in constant
// time) or an install session (see instalar.go).
func (s *Server) checkSetupToken(w http.ResponseWriter, r *http.Request) bool {
	if _, err := s.GitHub.Get(); err == nil {
		httpError(w, http.StatusConflict, "GitHub App is already configured")
		return false
	}
	if login, ok := s.sessionLogin(r); ok {
		if role, err := s.Store.MemberRole(r.Context(), store.DefaultOrg, login); err == nil && role == store.MemberAdmin && !store.IsDemoLogin(login) {
			return true
		}
	}
	if s.SetupToken == "" || s.installed(r.Context()) {
		httpError(w, http.StatusNotFound, i18n.M("rendimiento is already set up here"))
		return false
	}
	if _, ok := s.installSession(r); ok {
		return true
	}
	if tok := r.URL.Query().Get("token"); subtle.ConstantTimeCompare([]byte(tok), []byte(s.SetupToken)) != 1 {
		httpError(w, http.StatusForbidden, "invalid setup token (see the rendimiento-setup secret)")
		return false
	}
	return true
}

var setupPage = template.Must(template.New("setup").Parse(`<!doctype html>
<html><head><meta charset="utf-8"><title>Connecting GitHub</title></head>
<body style="font-family:system-ui;padding:2rem">
<p>Sending you to GitHub to create the <b>{{.Name}}</b> app…</p>
<form id="f" method="post" action="https://github.com/settings/apps/new?state={{.State}}">
<input type="hidden" name="manifest" value="{{.Manifest}}">
<button type="submit">Continue to GitHub</button>
</form>
<script>document.getElementById('f').submit()</script>
</body></html>`))

// setupStart is the page that posts the App's manifest (name, permissions,
// webhook URL) to GitHub, which creates the App and sends you back to
// setupCallback.
func (s *Server) setupStart(w http.ResponseWriter, r *http.Request) {
	if !s.checkSetupToken(w, r) || !s.dentro(w, r, "forja", s.githubAPI(), "GITHUB_API_URL") {
		return
	}
	if _, ok := s.installSession(r); !ok && s.SetupToken != "" && !s.installed(r.Context()) {
		s.openInstall(w) // GitHub comes back to setupCallback, and then to sign in (step 3)
	}
	// GitHub sends the state back with the code: only the browser that
	// started may hand rendimiento an App (not someone else's code).
	state := randomToken()[:32]
	http.SetCookie(w, &http.Cookie{Name: setupStateCookie, Value: state, Path: "/api/setup", MaxAge: 1800, HttpOnly: true, Secure: s.secureCookies(), SameSite: http.SameSiteLaxMode})
	manifest, _ := json.Marshal(gh.Manifest(s.AppName, s.BaseURL))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = setupPage.Execute(w, map[string]string{"Name": s.AppName, "Manifest": string(manifest), "State": state})
}

// setupCallback receives the new App from GitHub (its ID, private key and
// secrets, traded for the code), stores it in the rendimiento-github secret,
// starts using it without a restart, and sends you on to install it.
func (s *Server) setupCallback(w http.ResponseWriter, r *http.Request) {
	if !s.checkSetupToken(w, r) || !s.dentro(w, r, "forja", s.githubAPI(), "GITHUB_API_URL") {
		return
	}
	if st, err := r.Cookie(setupStateCookie); err != nil || subtle.ConstantTimeCompare([]byte(st.Value), []byte(r.URL.Query().Get("state"))) != 1 {
		httpError(w, http.StatusBadRequest, "setup state mismatch; start setup again")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: setupStateCookie, Value: "", Path: "/api/setup", MaxAge: -1})
	creds, err := gh.ConvertManifest(r.Context(), s.GitHubAPI, r.URL.Query().Get("code"))
	if err != nil {
		s.Log.Error("manifest conversion", "err", err)
		httpError(w, http.StatusBadGateway, "GitHub did not accept the setup code; start setup again")
		return
	}
	app, err := gh.New(*creds)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.Credentials.Save(r.Context(), creds); err != nil {
		httpError(w, http.StatusInternalServerError, "could not store GitHub credentials: "+err.Error())
		return
	}
	s.GitHub.Set(app)
	s.Platform.Hub.Publish(GitHubAppTopic, events.Event{Type: "configured"}) // the other services load it too
	s.Log.Info("GitHub App configured", "slug", creds.Slug)
	// Next: install the app on the repos to deploy.
	http.Redirect(w, r, creds.HTMLURL+"/installations/new", http.StatusFound)
}

// setupStateCookie keeps the GitHub App manifest's state until GitHub
// comes back with it.
const setupStateCookie = "setup_state"

// GitHubAppTopic tells the platform's other processes that the GitHub App
// was configured, so they load its credentials from the secret.
const GitHubAppTopic = "github/app"

// ---- webhooks ----

// webhook receives GitHub's events. Only signed ones count (the App's
// webhook secret); a push to a branch queues the runs of the app that repo
// belongs to, and every other event, or a push from an account not in
// GITHUB_ACCOUNTS, is acknowledged and ignored.
func (s *Server) webhook(w http.ResponseWriter, r *http.Request) { s.webhookFrom(w, r, s.forja()) }

// gitlabWebhook receives the GitLabs' events: a delivery whose
// X-Gitlab-Token is no connection's is refused.
func (s *Server) gitlabWebhook(w http.ResponseWriter, r *http.Request) {
	if s.GitLab == nil {
		httpError(w, http.StatusServiceUnavailable, gitlab.ErrNotConnected.Error())
		return
	}
	s.webhookFrom(w, r, s.GitLab)
}

// forgejoWebhook receives the Forgejos' events: a delivery no
// connection's secret signed is refused.
func (s *Server) forgejoWebhook(w http.ResponseWriter, r *http.Request) {
	if s.Forgejo == nil {
		httpError(w, http.StatusServiceUnavailable, forgejo.ErrNotConnected.Error())
		return
	}
	s.webhookFrom(w, r, s.Forgejo)
}

// webhookFrom reads a forja's delivery and acts on it.
func (s *Server) webhookFrom(w http.ResponseWriter, r *http.Request, f forja.Forja) {
	if err := f.Ready(); err != nil {
		httpError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 25<<20))
	if err != nil {
		httpError(w, http.StatusBadRequest, "read body")
		return
	}
	ev, err := f.ParseWebhook(r.Header, body)
	switch {
	case errors.Is(err, forja.ErrBadSignature):
		httpError(w, http.StatusUnauthorized, "bad signature")
		return
	case errors.Is(err, forja.ErrBadPayload):
		httpError(w, http.StatusBadRequest, "invalid JSON")
		return
	case err != nil:
		httpError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	// rendimiento sleeps on its computer: the event is kept, already
	// checked, and handled on waking, in the order it came (dormir.go).
	if s.Sueno != nil && s.Platform.Dormido() && (ev.Push != nil || ev.Change != nil) {
		if err := s.Store.GuardarAviso(r.Context(), f.Name(), ev); err != nil {
			s.Log.Error("webhook: could not keep it while asleep", "event", ev.Kind, "err", err)
			httpError(w, http.StatusInternalServerError, "could not keep the event")
			return
		}
		s.Log.Info("webhook kept until rendimiento wakes", "event", ev.Kind)
		w.WriteHeader(http.StatusAccepted)
		return
	}
	queued, acted, err := s.atenderEvento(r.Context(), f, *ev)
	if err != nil {
		httpError(w, http.StatusInternalServerError, "could not queue run")
		return
	}
	if !acted {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeJSON(w, map[string]int{"queued": queued})
}

// atenderEvento acts on a forja's event: a pull request opened or closed,
// and a push, which queues runs. acted is false when it carried no push to
// run (or one from an account rendimiento does not use).
func (s *Server) atenderEvento(ctx context.Context, f forja.Forja, ev forja.Event) (queued int, acted bool, err error) {
	event, push := ev.Kind, ev.Push
	more := ev.More
	// Pull requests need no run of their own: the branch push already ran
	// and its check run shows on the PR. PRs from forks are never built,
	// since their code would run with our clone token. A closed one takes
	// its preview copy with it.
	if c := ev.Change; c != nil && f.Allows(strings.Split(c.Repo, "/")[0]) {
		switch c.Action {
		case "closed":
			s.Platform.ClosePreview(ctx, c.Repo, c.Number, c.Merged)
			// A merge, by a person or by rendimiento: the libreta keeps it.
			if c.Merged && (c.HeadRepo == "" || strings.EqualFold(c.HeadRepo, c.Repo)) {
				at := time.Now()
				if c.MergedAt != nil {
					at = *c.MergedAt
				}
				s.Platform.PullMerged(ctx, c.Repo, c.HeadRef, c.HeadSHA, at)
			}
		case "opened", "reopened":
			// A branch that already passed gets its copy now, not on its next push.
			if c.HeadRef != "" {
				go s.Platform.OpenedPreview(context.WithoutCancel(ctx), c.Repo, c.Number, c.HeadRef, c.HeadRepo)
				go s.Platform.SubirRama(context.WithoutCancel(ctx), c.Repo, c.HeadRef, c.HeadRepo)
			}
		case "ready_for_review", "review_requested", forja.ActionReviewed:
			// The branch may have climbed a rung: what waited for it runs
			// now, on the same commit (peldaños, decision 306).
			if c.HeadRef != "" {
				go s.Platform.SubirRama(context.WithoutCancel(ctx), c.Repo, c.HeadRef, c.HeadRepo)
			}
		}
	}
	// «/rendimiento corre <step>» or «/rendimiento lista» on a pull request
	// (encargo 173): rendimiento acts on it and answers there.
	if c := ev.Comentario; c != nil && s.Platform != nil && f.Allows(strings.Split(c.Repo, "/")[0]) {
		go s.Platform.ComentarioPR(context.WithoutCancel(ctx), *c)
	}
	if push == nil {
		return 0, false, nil
	}
	// An installation on an account rendimiento does not use (a public App
	// can be installed by anyone): acknowledged, never acted on.
	if owner, _, _ := strings.Cut(push.Repo, "/"); !f.Allows(owner) {
		s.Log.Info("webhook from an account not in GITHUB_ACCOUNTS: ignored", "repo", push.Repo)
		return 0, false, nil
	}
	if s.Addons != nil && strings.EqualFold(push.Repo, s.Addons.Repo) {
		s.Addons.Trigger() // add-on definitions (or their manifests) may have changed
	}
	// An app's configuration repository in Git manda mode (encargo 159):
	// what is merged there is what runs, so it is read now.
	if s.Platform != nil {
		if apps, err := s.Store.AppsGitManda(ctx); err == nil {
			for _, g := range apps {
				// In repos each environment has its own repository
				// (encargo 160): a push to any of them is read.
				if gitops.UsaRepo(*g, push.Repo) {
					s.Platform.LeerGitManda(push.Repo)
					break
				}
			}
		}
	}
	// A push of several branches (Bitbucket sends them in one delivery)
	// runs each.
	for _, p := range append([]*forja.Push{push}, more...) {
		runs, err := s.Platform.HandlePush(ctx, *p)
		if err != nil {
			s.Log.Error("webhook", "event", event, "err", err)
			return queued, true, err
		}
		s.Log.Info("webhook", "event", event, "repo", p.Repo, "branch", p.Branch, "runs", len(runs))
		queued += len(runs)
	}
	return queued, true, nil
}

// ---- GitHub browsing for the wizard ----

// installationAllowed answers 403 for an installation the organization may
// not use (see usable), and for a repository not on its account; nil means
// the answer was already written.
func (s *Server) installationAllowed(w http.ResponseWriter, r *http.Request, login string, id int64, repo string) *gh.Installation {
	app, err := s.GitHub.Get()
	if err != nil {
		httpError(w, http.StatusServiceUnavailable, err.Error())
		return nil
	}
	inst, err := s.usable(r, app, login)
	if err != nil {
		httpError(w, http.StatusBadGateway, err.Error())
		return nil
	}
	for i := range inst {
		if inst[i].ID != id {
			continue
		}
		// An installation reaches only its account's repositories: a name
		// of another account would register an app it can never build.
		if owner, _, _ := strings.Cut(repo, "/"); repo != "" && !strings.EqualFold(owner, inst[i].Account.Login) {
			httpError(w, http.StatusForbidden, "that repository is not on the GitHub account of the installation")
			return nil
		}
		return &inst[i]
	}
	// The same answer whether the installation does not exist or another
	// organization uses it.
	httpError(w, http.StatusForbidden, "this organization cannot use that GitHub installation; connect it first")
	return nil
}

// installations lists the accounts this organization may create apps from
// (usable), and the ones its administrator could connect (the App on their
// own GitHub account), for the "New app" wizard's first choice.
func (s *Server) installations(w http.ResponseWriter, r *http.Request, login string) {
	app, err := s.GitHub.Get()
	if err != nil {
		// No GitHub here: the code lives on a GitLab or Bitbucket, and the
		// wizard offers those (github false), with nothing to complain of.
		writeJSON(w, map[string]any{"installations": []any{}, "connectable": []any{}, "installURL": "", "github": false})
		return
	}
	inst, err := s.usable(r, app, login)
	if err != nil {
		httpError(w, http.StatusBadGateway, err.Error())
		return
	}
	connectable, err := s.connectable(r, app, login)
	if err != nil {
		httpError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, map[string]any{"installations": inst, "connectable": connectable, "installURL": app.Credentials().HTMLURL + "/installations/new", "github": true})
}

// repos lists the repositories one installation can see, for the wizard.
func (s *Server) repos(w http.ResponseWriter, r *http.Request, login string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpError(w, http.StatusBadRequest, "bad installation id")
		return
	}
	if s.installationAllowed(w, r, login, id, "") == nil {
		return
	}
	app, err := s.GitHub.Get()
	if err != nil {
		httpError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	repos, err := app.Client(id).Repos(r.Context())
	if err != nil {
		httpError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, repos)
}

// zones lists the DNS zones apps can have addresses in (the DNS provider's,
// plus DNS_ZONE), for the wizard's domain field.
func (s *Server) zones(w http.ResponseWriter, r *http.Request, _ string) {
	zones, err := s.DNS.Zones(r.Context())
	if err != nil {
		httpError(w, http.StatusBadGateway, err.Error())
		return
	}
	if zones == nil {
		zones = []string{}
	}
	if z := s.Platform.Config.Zone; z != "" && !slices.Contains(zones, z) {
		zones = append([]string{z}, zones...)
	}
	writeJSON(w, zones)
}

// propose looks at a repository (detects its languages, ports, Dockerfiles)
// and answers the rendimiento.yaml it would write, without writing anything:
// the wizard's form starts from it.
func (s *Server) propose(w http.ResponseWriter, r *http.Request, login string) {
	var req struct {
		Forja        string `json:"forja"`
		Installation int64  `json:"installation"`
		Repo         string `json:"repo"`
		Branch       string `json:"branch"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if !s.repoAllowed(w, r, login, req.Forja, req.Installation, req.Repo) {
		return
	}
	prop, err := s.Platform.Propose(r.Context(), req.Forja, req.Installation, req.Repo, req.Branch)
	if err != nil {
		httpError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if orgOf(r) != store.DefaultOrg {
		// What already runs in the cluster is the platform's to migrate, and
		// the namespace serving the repo's hosts is not hers to learn.
		if prop.Migration != nil {
			prop.SuggestedName = ""
		}
		prop.Migration = nil
	}
	writeJSON(w, prop)
}

// ---- services catalog ----

// services is the Services page: everything running in the cluster, apps
// and not, with what calls what (cached; ?refresh=1 rebuilds it). While a
// first catalog is still being read it is empty, with pending set: the page
// asks again shortly.
func (s *Server) services(w http.ResponseWriter, r *http.Request, _ string) {
	if s.Catalog == nil {
		httpError(w, http.StatusServiceUnavailable, "the services catalog is not enabled")
		return
	}
	c, err := s.Catalog.Get(r.Context(), r.URL.Query().Get("refresh") == "1")
	type view struct {
		*catalog.Catalog
		Pending bool `json:"pending,omitempty"`
	}
	switch {
	case errors.Is(err, fresco.ErrSlow):
		writeJSON(w, view{Catalog: &catalog.Catalog{Entries: []catalog.Entry{}}, Pending: true})
	case err != nil:
		httpError(w, http.StatusBadGateway, err.Error())
	default:
		writeJSON(w, view{Catalog: c})
	}
}

// universe is the Universe page: every app from above, with its services,
// what they use and call, what the internet reaches, and their health.
// Without the catalog it still shows what each rendimiento.yaml declares.
// With metrics, lines measured from traces carry their calls per minute,
// errors and latency over ?window= (15m, 1h or 24h; 1h by default). The
// map is still served when the metrics store does not answer, and while
// the services catalog is still being read (catalogPending: the page asks
// again shortly).
func (s *Server) universe(w http.ResponseWriter, r *http.Request, _ string) {
	ctx := r.Context()
	all, err := s.Store.ListAppsInOrg(ctx, orgOf(r))
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var apps []*store.App
	for _, a := range all {
		if accessOf(r).Role(a) != "" {
			apps = append(apps, a)
		}
	}
	hidden, err := s.hiddenApps(r)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	in := universe.Input{Apps: apps, Now: time.Now()}
	// The boundary between organizations, drawn as a wall around them. It
	// reads the services catalog too: looked for alongside it, so their
	// waits overlap, unless a new catalog was asked for (then after it).
	refresh := r.URL.Query().Get("refresh") == "1"
	type wall struct {
		b   *Barda
		err error
	}
	walls := make(chan wall, 1)
	org := orgOf(r)
	lookAtTheWall := func() {
		go func() {
			b, err := s.barda(ctx, org, apps)
			walls <- wall{b, err}
		}()
	}
	if !refresh {
		lookAtTheWall()
	}
	catalogPending := false
	if s.Catalog != nil {
		in.Catalog, err = s.Catalog.Get(ctx, refresh)
		switch {
		case errors.Is(err, fresco.ErrSlow):
			in.Catalog, catalogPending = nil, true
		case err != nil:
			httpError(w, http.StatusBadGateway, err.Error())
			return
		}
	}
	if refresh {
		lookAtTheWall()
	}
	if in.Probes, err = s.Store.LatestProbes(ctx, in.Now.Add(-15*time.Minute)); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	window := r.URL.Query().Get("window")
	if _, ok := universe.Windows[window]; !ok {
		window = "1h"
	}
	var metricsErr string
	if s.Metrics != nil {
		if in.Traced, err = s.Metrics.Edges(ctx, universe.Windows[window]); err != nil {
			s.Log.Info("universe: metrics did not answer", "err", err)
			metricsErr = err.Error()
		}
	}
	visibleUniverse(&in, hidden)
	got := <-walls
	b := got.b
	if got.err != nil {
		s.Log.Info("universe: the boundary could not be worked out", "err", got.err)
		b = nil
	}
	if b != nil {
		b.Callers = callersOf(b.Callers, apps)
	}
	writeJSON(w, struct {
		universe.Universe
		Window string `json:"window"`
		// Traces is on when latency can be read; MetricsError says why it
		// could not this time.
		Traces       bool   `json:"traces"`
		MetricsError string `json:"metricsError,omitempty"`
		Barda        *Barda `json:"barda,omitempty"`
		// CatalogPending: what runs in the cluster is still being read.
		CatalogPending bool `json:"catalogPending,omitempty"`
	}{universe.Build(in), window, s.Metrics != nil, metricsErr, b, catalogPending})
}

// universeSpans lists what one observed service does, from its traces:
// the routes it serves, its own moments (the observa libraries' tramos)
// and the calls it makes, each with calls per minute, errors and latency
// over ?window=. ?service= is the service as observe names it
// (app/service). Without metrics the list is empty.
func (s *Server) universeSpans(w http.ResponseWriter, r *http.Request, _ string) {
	service := r.URL.Query().Get("service")
	if org, err := s.orgApps(r); err == nil && service != "" {
		if app, _, _ := strings.Cut(service, "/"); !org[app] {
			service = "" // another organization's service: as if none was asked for
		}
	}
	if service == "" || len(service) > 200 {
		httpError(w, http.StatusBadRequest, "service is required (app/service)")
		return
	}
	window := r.URL.Query().Get("window")
	if _, ok := universe.Windows[window]; !ok {
		window = "1h"
	}
	out := struct {
		Spans        []universe.SpanMetrics `json:"spans"`
		Traces       bool                   `json:"traces"`
		MetricsError string                 `json:"metricsError,omitempty"`
	}{Spans: []universe.SpanMetrics{}, Traces: s.Metrics != nil}
	if s.Metrics != nil {
		spans, err := s.Metrics.Spans(r.Context(), service, universe.Windows[window])
		if err != nil {
			s.Log.Info("universe: metrics did not answer", "err", err)
			out.MetricsError = err.Error()
		} else {
			out.Spans = spans
		}
	}
	writeJSON(w, out)
}

// universeTraces lists the requests the traces service kept, newest first:
// those that went through ?service=app/service (all without it), only the
// failed ones with ?errors=1, older than ?before= (RFC 3339) to page back.
func (s *Server) universeTraces(w http.ResponseWriter, r *http.Request, _ string) {
	q := store.TraceQuery{Service: r.URL.Query().Get("service"), ErrorsOnly: r.URL.Query().Get("errors") == "1", Limit: 50}
	if len(q.Service) > 200 {
		httpError(w, http.StatusBadRequest, "service is too long")
		return
	}
	if b := r.URL.Query().Get("before"); b != "" {
		t, err := time.Parse(time.RFC3339Nano, b)
		if err != nil {
			httpError(w, http.StatusBadRequest, "before must be a time (RFC 3339)")
			return
		}
		q.Before = t
	}
	org, err := s.orgApps(r)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if app, _, _ := strings.Cut(q.Service, "/"); q.Service != "" && !org[app] {
		writeJSON(w, map[string]any{"traces": []store.Trace{}})
		return
	}
	all, err := s.Store.ListTraces(r.Context(), q)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	list := []store.Trace{}
	for _, t := range all {
		if throughOrg(org, t.Services) {
			list = append(list, t)
		}
	}
	writeJSON(w, map[string]any{"traces": list})
}

// orgApps are the names of the apps in the person's organization that
// they may see.
func (s *Server) orgApps(r *http.Request) (map[string]bool, error) {
	apps, err := s.Store.ListAppsInOrg(r.Context(), orgOf(r))
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, a := range apps {
		if accessOf(r).Role(a) != "" {
			out[a.Name] = true
		}
	}
	return out, nil
}

// throughOrg says whether a request went through one of the organization's
// apps (services are app/service).
func throughOrg(org map[string]bool, services []string) bool {
	for _, svc := range services {
		if app, _, _ := strings.Cut(svc, "/"); org[app] {
			return true
		}
	}
	return false
}

// universeTrace is one kept request with its spans: the waterfall.
func (s *Server) universeTrace(w http.ResponseWriter, r *http.Request, _ string) {
	t, spans, err := s.Store.GetTrace(r.Context(), r.PathValue("id"))
	if err == nil {
		org, oerr := s.orgApps(r)
		if oerr != nil {
			err = oerr
		} else if !throughOrg(org, t.Services) {
			err = store.ErrNotFound // another organization's request does not exist here
		}
	}
	if errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusNotFound, "this request was not kept, or its day has expired")
		return
	}
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, map[string]any{"trace": t, "spans": spans})
}

// ---- environment ----

// environment is the Environment page's report: what the cluster has, what
// rendimiento needs from it, and what is wrong (cached; ?refresh=1 checks
// again).
func (s *Server) environment(w http.ResponseWriter, r *http.Request, _ string) {
	if s.Environment == nil {
		httpError(w, http.StatusServiceUnavailable, "environment checks are not enabled")
		return
	}
	writeJSON(w, s.Environment.Report(r.Context(), r.URL.Query().Get("refresh") == "1"))
}

// dnsSync re-detects the public IP now and repoints records that follow it.
func (s *Server) dnsSync(w http.ResponseWriter, r *http.Request, login string) {
	syncer, ok := s.DNS.(interface {
		Sync(context.Context) (*dns.SyncResult, error)
	})
	if !ok {
		httpError(w, http.StatusBadRequest, "the configured DNS provider does not support dynamic DNS")
		return
	}
	res, err := syncer.Sync(r.Context())
	if s.Environment != nil {
		s.Environment.Invalidate()
	}
	if err != nil {
		httpError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.Log.Info("dynamic DNS sync", "ip", res.IP, "changed", res.Changed, "records", res.Updated, "by", login)
	writeJSON(w, res)
}

// migration tells the wizard whether an app name matches a namespace that
// already runs something (so it can be migrated instead of duplicated).
func (s *Server) migration(w http.ResponseWriter, r *http.Request, _ string) {
	name := r.PathValue("name")
	if !dnsLabelRe.MatchString(name) {
		httpError(w, http.StatusBadRequest, "invalid name")
		return
	}
	m, err := s.Platform.InspectNamespace(r.Context(), name)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, map[string]any{"migration": m})
}

var dnsLabelRe = regexp.MustCompile(`^[a-z]([-a-z0-9]{0,61}[a-z0-9])?$`)

// ---- apps ----

type appView struct {
	*store.App
	Status    v1alpha1.AppStatus `json:"status"`
	LastRun   *store.Run         `json:"lastRun,omitempty"`
	Suspended bool               `json:"suspended"`
	// Uptime24h is the share of successful uptime checks in the last 24
	// hours (absent before the first check).
	Uptime24h *float64 `json:"uptime24h,omitempty"`
	// Down lists the checks of this app in an outage right now, like
	// "web (public)"; empty when everything answers.
	Down []string `json:"down,omitempty"`
	// Role is what the person reading may do on this app (its list's role,
	// or the organization's).
	Role string `json:"role,omitempty"`
}

// downChecks maps each app to its checks with an open outage.
func (s *Server) downChecks(ctx context.Context) map[int64][]string {
	open, err := s.Store.OpenIncidents(ctx)
	if err != nil {
		s.Log.Warn("open incidents", "err", err)
		return nil
	}
	out := map[int64][]string{}
	for _, i := range open {
		out[i.AppID] = append(out[i.AppID], i.Service+" ("+i.Kind+")")
	}
	return out
}

// view is an app as the UI shows it: the stored app, its live status from
// its destination, and its last run.
func (s *Server) view(ctx context.Context, a *store.App) appView {
	v := appView{App: a}
	if st, err := s.Platform.Target().Situacion(ctx, a.Name); err == nil {
		v.Status, v.Suspended = st.Status, st.Suspendida
	}
	if runs, err := s.Store.ListRuns(ctx, a.ID, 1); err == nil && len(runs) > 0 {
		v.LastRun = runs[0]
	}
	return v
}

// listApps is the Apps page: every app with its status, last run, uptime of
// the last 24 hours and any checks failing right now.
func (s *Server) listApps(w http.ResponseWriter, r *http.Request, _ string) {
	apps, err := s.Store.ListAppsInOrg(r.Context(), orgOf(r))
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	uptime, err := s.Store.UptimeSummary(r.Context(), time.Now().Add(-24*time.Hour))
	if err != nil {
		s.Log.Warn("uptime summary", "err", err) // the list is still useful without it
	}
	down := s.downChecks(r.Context())
	out := make([]appView, 0, len(apps))
	for _, a := range apps {
		if accessOf(r).Role(a) == "" {
			continue // its list leaves the person out
		}
		v := s.view(r.Context(), a)
		v.Down, v.Role = down[a.ID], accessOf(r).Role(a)
		if u := uptime[a.ID]; u.Total > 0 {
			ratio := float64(u.OK) / float64(u.Total)
			v.Uptime24h = &ratio
		}
		out = append(out, v)
	}
	writeJSON(w, out)
}

// repoAllowed checks the repository of a proposal or a new app on its
// forja; false means the answer was written.
func (s *Server) repoAllowed(w http.ResponseWriter, r *http.Request, login, forjaName string, installation int64, repo string) bool {
	switch forjaName {
	case "", store.ForjaGitHub:
		return s.installationAllowed(w, r, login, installation, repo) != nil
	case gitlab.Name:
		return s.gitlabRepoAllowed(w, r, login, installation, repo)
	case bitbucket.Name:
		return s.bitbucketRepoAllowed(w, r, login, installation, repo)
	case forgejo.Name:
		return s.forgejoRepoAllowed(w, r, login, installation, repo)
	}
	httpError(w, http.StatusBadRequest, i18n.M("rendimiento does not know the forja %s", forjaName))
	return false
}

// createApp onboards a repository from the wizard: it registers the app
// and opens the pull request that adds rendimiento.yaml or, when the
// repository already has one (existing), queues its first build.
func (s *Server) createApp(w http.ResponseWriter, r *http.Request, login string) {
	var req struct {
		platform.OnboardRequest
		Existing bool `json:"existing"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if !s.repoAllowed(w, r, login, req.Forja, req.Installation, req.Repo) {
		return
	}
	req.OnboardRequest.OrgID = orgOf(r)
	// On a localhost address no webhook can arrive (and gitlab.com refuses
	// to add one): rendimiento asks the forja for new commits instead
	// (platform.Vigia), so the app is made without it.
	hook := !gh.Local(s.BaseURL)
	if hook && req.Forja == gitlab.Name {
		// GitLab tells rendimiento of each push through the project's
		// webhook: made before the app, so an app never waits for pushes
		// that cannot come.
		if err := s.GitLab.EnsureHook(r.Context(), req.Installation, req.Repo); err != nil {
			httpError(w, http.StatusBadGateway, i18n.M("GitLab did not add the project's webhook: %s", gitlabSays(err)))
			return
		}
	}
	if hook && req.Forja == bitbucket.Name {
		// The same for Bitbucket: the repository's webhook, signed with
		// the workspace's secret.
		if err := s.Bitbucket.EnsureHook(r.Context(), req.Installation, req.Repo); err != nil {
			httpError(w, http.StatusBadGateway, i18n.M("Bitbucket did not add the repository's webhook: %s", bitbucketSays(err)))
			return
		}
	}
	if hook && req.Forja == forgejo.Name {
		// And for a Forgejo: the repository's webhook, signed with the
		// connection's secret.
		if err := s.Forgejo.EnsureHook(r.Context(), req.Installation, req.Repo); err != nil {
			httpError(w, http.StatusBadGateway, i18n.M("Forgejo did not add the repository's webhook: %s", forgejoSays(err)))
			return
		}
	}
	res, err := s.Platform.Onboard(r.Context(), req.OnboardRequest, req.Existing)
	if err != nil {
		httpError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.Log.Info("app onboarded", "app", res.App.Name, "repo", res.App.Repo, "by", login)
	writeJSONStatus(w, http.StatusCreated, res)
}

// app loads the app named in the URL, answering 404 when there is none; a
// nil result means the answer was already written.
func (s *Server) app(w http.ResponseWriter, r *http.Request) *store.App {
	a, err := s.Store.GetApp(r.Context(), r.PathValue("app"))
	if err == nil && accessOf(r).Role(a) == "" {
		err = store.ErrNotFound // another organization's app, or one whose list leaves the person out, does not exist here
	}
	if errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusNotFound, "no such app")
		return nil
	}
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return nil
	}
	return a
}

// getApp is one app's page.
func (s *Server) getApp(w http.ResponseWriter, r *http.Request, _ string) {
	if a := s.app(w, r); a != nil {
		v := s.view(r.Context(), a)
		v.Down, v.Role = s.downChecks(r.Context())[a.ID], accessOf(r).Role(a)
		writeJSON(w, v)
	}
}

// deleteApp removes an app and everything rendimiento made for it
// (namespace, DNS records). The app's name must be repeated in ?confirm=.
func (s *Server) deleteApp(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	if r.URL.Query().Get("confirm") != a.Name {
		httpError(w, http.StatusBadRequest, "pass ?confirm=<app name> to delete the app, its namespace and its DNS records")
		return
	}
	if err := s.Platform.DeleteApp(r.Context(), a); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("app deleted", "app", a.Name, "by", login)
	w.WriteHeader(http.StatusNoContent)
}

// deleteImpact lists what deleting the app would remove, for the
// confirmation dialog.
func (s *Server) deleteImpact(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	im, err := s.Platform.DeleteImpact(r.Context(), a)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, im)
}

// disconnectApp stops managing the app but leaves it running.
func (s *Server) disconnectApp(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	if r.URL.Query().Get("confirm") != a.Name {
		httpError(w, http.StatusBadRequest, "pass ?confirm=<app name> to disconnect the app")
		return
	}
	if err := s.Platform.DisconnectApp(r.Context(), a); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("app disconnected", "app", a.Name, "by", login)
	w.WriteHeader(http.StatusNoContent)
}

// listRuns is an app's Runs tab: its last 50 runs.
func (s *Server) listRuns(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	runs, err := s.Store.ListRuns(r.Context(), a.ID, 50)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if runs == nil {
		runs = []*store.Run{}
	}
	writeJSON(w, runs)
}

// branchKinds is what kind each branch of the app's last runs is (the
// default branch, a fix, a feature, a release...), for the Runs tab.
func (s *Server) branchKinds(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	runs, err := s.Store.ListRuns(r.Context(), a.ID, 50)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	branches := make([]string, 0, len(runs))
	for _, run := range runs {
		branches = append(branches, run.Branch)
	}
	writeJSON(w, s.Platform.BranchKinds(r.Context(), a, branches))
}

// appCaminos is the Caminos tab: the app's last two weeks of runs, drawn as
// the default branch and the branches that leave and rejoin it.
func (s *Server) appCaminos(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	h, err := s.Platform.Caminos(r.Context(), a)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, h)
}

// appAbiertas is the Abiertas tab: every branch and pull request still
// open in the app's repository, however old.
func (s *Server) appAbiertas(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	out, err := s.Platform.Abiertas(r.Context(), a)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Where each pull request stands in the integration queue (encargo
	// 118), read now: the list itself is kept a couple of minutes.
	cola, err := s.Store.IntegrationQueue(r.Context(), a.ID)
	if err != nil {
		s.Log.Warn("open branches: integration queue", "app", a.Name, "err", err)
	}
	writeJSON(w, struct {
		*abiertas.Abiertas
		Cola []store.IntegrationTurn `json:"cola,omitempty"`
	}{out, cola})
}

// triggerRun queues a run by hand ("Run now"), of the default branch unless
// another is given.
func (s *Server) triggerRun(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	var req struct {
		Branch string `json:"branch"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req)
	if req.Branch == "" {
		req.Branch = a.DefaultBranch
	}
	run, err := s.Platform.QueueRun(r.Context(), a, req.Branch, "", "manual")
	if err != nil {
		httpError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSONStatus(w, http.StatusCreated, run)
}

// listReleases is an app's Releases tab: its last 50 releases, each with
// its deploy tasks.
func (s *Server) listReleases(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	rels, err := s.Store.ListReleases(r.Context(), a.ID, 50)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if rels == nil {
		rels = []*store.Release{}
	}
	ids := make([]int64, len(rels))
	for i, rel := range rels {
		ids[i] = rel.ID
	}
	if tasks, err := s.Store.ReleaseTasks(r.Context(), ids); err == nil {
		for _, rel := range rels {
			rel.Tasks = tasks[rel.ID]
		}
	}
	if tests, err := s.Store.ReleaseTests(r.Context(), ids); err == nil {
		for _, rel := range rels {
			rel.Tests = tests[rel.ID]
		}
	}
	if kept, err := s.Store.ReleasesWithEvidence(r.Context(), ids); err == nil {
		for _, rel := range rels {
			rel.Evidence = kept[rel.ID]
		}
	}
	if pols, err := s.Store.ReleasesPoliticas(r.Context(), ids); err == nil {
		for _, rel := range rels {
			rel.Policies = pols[rel.ID]
		}
	}
	if firmas, err := s.Store.FirmasDeVersiones(r.Context(), ids); err == nil {
		for _, rel := range rels {
			rel.Provenance = firmas[rel.ID]
		}
	}
	writeJSON(w, rels)
}

// rollback makes a new release with the images of an earlier one; the
// controller then deploys it like any other.
func (s *Server) rollback(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	var req struct {
		Release int64 `json:"release"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	rel, err := s.Platform.Rollback(r.Context(), a, req.Release)
	if errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusNotFound, "no such release")
		return
	}
	if err != nil && strings.Contains(err.Error(), "never deployed") {
		httpError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("rollback", "app", a.Name, "to", req.Release, "new", rel.Number, "by", login)
	writeJSON(w, rel)
}

// resources is the app's resource tree, from its destination: each part
// with its health (Healthy, Progressing, Degraded or Missing), rolled up to
// the app.
func (s *Server) resources(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	root, err := s.Platform.Target().Recursos(r.Context(), a)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, root)
}

// secretTarget is the app and the secret named in the URL, when the name
// is declared in rendimiento.yaml, or is the preview variant (X-preview)
// of one declared there, or an environment's variant (X-pruebas for its
// environment pruebas, encargo 158); it writes the error otherwise, and
// returns nil. preview says it is a variant: the app's copies or an
// environment read it, the app does not.
func (s *Server) secretTarget(w http.ResponseWriter, r *http.Request) (a *store.App, name string, preview bool) {
	a = s.app(w, r)
	if a == nil {
		return nil, "", false
	}
	name = r.PathValue("secret")
	names := a.Spec.SecretNames()
	if slices.Contains(names, name) {
		return a, name, false
	}
	if base, ok := render.IsPreviewSecret(name); ok && slices.Contains(names, base) {
		return a, name, true
	}
	for _, e := range a.Spec.Before() {
		if base, ok := strings.CutSuffix(name, "-"+e.Name); ok && slices.Contains(names, base) {
			return a, name, true
		}
	}
	httpError(w, http.StatusBadRequest, fmt.Sprintf("secret %q is not used by any service, job, task or test in rendimiento.yaml (secrets, secretEnv or secretFiles), nor the preview or environment variant of one", name))
	return nil, "", false
}

// secretError answers a destination's error about secrets: 409 when the
// app has no place for them yet, or this installation deploys nowhere.
func secretError(w http.ResponseWriter, err error) {
	if errors.Is(err, destino.ErrSinLugar) || errors.Is(err, destino.ErrNoDespliega) {
		httpError(w, http.StatusConflict, err.Error())
		return
	}
	httpError(w, http.StatusInternalServerError, err.Error())
}

// getSecret lists the keys a secret holds, never their values, so the page
// can show what is already set.
func (s *Server) getSecret(w http.ResponseWriter, r *http.Request, _ string) {
	a, name, _ := s.secretTarget(w, r)
	if a == nil {
		return
	}
	keys, err := s.Platform.Target().LlavesSecreto(r.Context(), a.Name, name)
	if err != nil {
		secretError(w, err)
		return
	}
	writeJSON(w, map[string]any{"keys": keys})
}

// putSecret writes app secret values straight into the app's destination;
// they are never stored in git, in Postgres, or returned by the API. The
// keys sent are added or replaced and the others are kept; a key sent as
// null is removed. A preview variant (X-preview) is written beside the
// app's secrets and does not restart the app: in a cluster its copies take
// it at once (the controller watches it), on a computer at their next
// refresh.
func (s *Server) putSecret(w http.ResponseWriter, r *http.Request, login string) {
	a, name, preview := s.secretTarget(w, r)
	if a == nil {
		return
	}
	var data map[string]*string
	if !readJSON(w, r, &data) {
		return
	}
	if err := s.Platform.Target().GuardarSecreto(r.Context(), a.Name, name, data); err != nil {
		secretError(w, err)
		return
	}
	// Restart the services so the new values are picked up.
	if !preview {
		if err := s.Platform.Target().Reiniciar(r.Context(), a.Name); err != nil {
			s.Log.Warn("restarting after a secret change", "app", a.Name, "err", err)
		}
	}
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	s.Log.Info("secret updated", "app", a.Name, "secret", name, "preview", preview, "keys", keys, "by", login)
	w.WriteHeader(http.StatusNoContent)
}

// PreviewSecret is one secret the app reads and whether its preview
// variant exists (Set): the one its copies get under the secret's name.
type PreviewSecret struct {
	Name    string `json:"name"`    // the secret the app reads (X)
	Preview string `json:"preview"` // its preview variant (X-preview)
	Set     bool   `json:"set"`     // X-preview exists and holds a key
}

// PreviewSecrets answers GET /api/apps/{app}/preview-secrets.
type PreviewSecrets struct {
	Secrets []PreviewSecret `json:"secrets"`
	// Missing are the secrets the app's copies run without: those with no
	// preview variant (names only).
	Missing []string `json:"missing"`
}

// previewSecrets says, for each secret the app reads, whether its copies
// have it: a copy (a pull request's, or a short one en seco) gets X-preview
// as X, never production's X. Names only, never keys or values, so anyone
// who reads the app may see it (the Caminos page's copies say what a copy
// goes without). The app's spec is the main branch's: a branch's copy that
// reads other secrets is judged by these.
func (s *Server) previewSecrets(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	out := PreviewSecrets{Secrets: []PreviewSecret{}, Missing: []string{}}
	for _, name := range a.Spec.SecretNames() {
		ps := PreviewSecret{Name: name, Preview: render.PreviewSecret(name)}
		keys, err := s.Platform.Target().LlavesSecreto(r.Context(), a.Name, ps.Preview)
		switch {
		case errors.Is(err, destino.ErrSinLugar), errors.Is(err, destino.ErrNoDespliega):
			// The app has no place yet (or deploys nowhere): nothing is set.
		case err != nil:
			secretError(w, err)
			return
		default:
			ps.Set = len(keys) > 0
		}
		if !ps.Set {
			out.Missing = append(out.Missing, name)
		}
		out.Secrets = append(out.Secrets, ps)
	}
	writeJSON(w, out)
}

// ---- runs ----

// runID reads the run ID from the URL (400 when it is not a number).
func (s *Server) runID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpError(w, http.StatusBadRequest, "bad run id")
		return 0, false
	}
	// A run of another organization's app, or of an app whose list leaves
	// the person out, does not exist here.
	if run, err := s.Store.GetRun(r.Context(), id); err == nil {
		if a, err := s.Store.GetAppByID(r.Context(), run.AppID); err == nil && accessOf(r).Role(a) == "" {
			httpError(w, http.StatusNotFound, "no such run")
			return 0, false
		}
	}
	return id, true
}

// getRun is one run with its steps, for the run page.
func (s *Server) getRun(w http.ResponseWriter, r *http.Request, _ string) {
	id, ok := s.runID(w, r)
	if !ok {
		return
	}
	run, err := s.Store.GetRun(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusNotFound, "no such run")
		return
	}
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// The steps of this app that stumbled lately (failed, then passed on
	// the same commit), for the run page to call them flaky.
	stumbles, _ := s.Store.Stumbles(r.Context(), run.AppID)
	// What the app's policies decided for its commit, with who said yes
	// (encargo 116): none until they looked at it.
	var pol *store.RunPolitica
	if rp, ok, err := s.Store.PoliticaDeRun(r.Context(), run.ID); err == nil && ok {
		pol = &rp
	}
	writeJSON(w, struct {
		*store.Run
		Stumbles   map[string]int     `json:"stumbles,omitempty"`
		FlakyAfter int                `json:"flakyAfter"`
		MaxRetries int                `json:"maxRetries"`
		Policy     *store.RunPolitica `json:"policy,omitempty"`
	}{run, stumbles, platform.FlakyAfter, platform.MaxRetries, pol})
}

// retryRun runs again what did not pass in a failed run (see
// platform.RetryRun). A run of the default branch deploys when it passes,
// so retrying one is for the app's administrators.
func (s *Server) retryRun(w http.ResponseWriter, r *http.Request, _ string) {
	id, ok := s.runID(w, r)
	if !ok {
		return
	}
	run, err := s.Store.GetRun(r.Context(), id)
	if err != nil {
		httpError(w, http.StatusNotFound, "no such run")
		return
	}
	if run.Deploy {
		app, err := s.Store.GetAppByID(r.Context(), run.AppID)
		if err != nil || accessOf(r).Role(app) != store.MemberAdmin {
			httpError(w, http.StatusForbidden, "only administrators retry a run of the main branch: it deploys")
			return
		}
	}
	run, err = s.Platform.RetryRun(r.Context(), id)
	var no *platform.NotRetryable
	switch {
	case errors.As(err, &no):
		httpError(w, http.StatusConflict, no.Why)
	case err != nil:
		httpError(w, http.StatusInternalServerError, err.Error())
	default:
		anotarDetalle(r, "reintento", run.Retries)
		writeJSON(w, run)
	}
}

// cancelRun stops a run: one going is cancelled in this process (its pods
// are deleted), one still queued is marked cancelled before it starts.
func (s *Server) cancelRun(w http.ResponseWriter, r *http.Request, _ string) {
	id, ok := s.runID(w, r)
	if !ok {
		return
	}
	if err := s.Platform.CancelRun(r.Context(), id); errors.Is(err, platform.ErrNotCancellable) {
		httpError(w, http.StatusConflict, "run is not running or already finished")
		return
	} else if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// approveMerge is a person's yes to merging a run's commit: rendimiento
// opens the branch's pull request when it has none and merges it once the
// run has passed.
func (s *Server) approveMerge(w http.ResponseWriter, r *http.Request, login string) {
	id, ok := s.runID(w, r)
	if !ok {
		return
	}
	run, err := s.Platform.ApproveMerge(r.Context(), id, login)
	var no *platform.NotApprovable
	switch {
	case errors.As(err, &no):
		httpError(w, http.StatusConflict, no.Why)
	case errors.Is(err, store.ErrNotFound):
		httpError(w, http.StatusNotFound, "no such run")
	case err != nil:
		httpError(w, http.StatusInternalServerError, err.Error())
	default:
		writeJSON(w, run)
	}
}

// openPull opens a run's branch's pull request without merging it: the
// person's "Just open the pull request", beside "Merge this branch", and
// taken by the same people. One already open is answered, not opened again.
func (s *Server) openPull(w http.ResponseWriter, r *http.Request, login string) {
	id, ok := s.runID(w, r)
	if !ok {
		return
	}
	opened, err := s.Platform.OpenPull(r.Context(), id, login)
	var no *platform.NotApprovable
	switch {
	case errors.As(err, &no):
		httpError(w, http.StatusConflict, no.Why)
	case errors.Is(err, store.ErrNotFound):
		httpError(w, http.StatusNotFound, "no such run")
	case err != nil:
		httpError(w, http.StatusInternalServerError, err.Error())
	default:
		writeJSON(w, opened)
	}
}

// stepLog is one step's log as plain text, from the database or, once
// archived, from object storage.
func (s *Server) stepLog(w http.ResponseWriter, r *http.Request, _ string) {
	id, ok := s.runID(w, r)
	if !ok {
		return
	}
	log, err := s.StepLogText(r.Context(), id, r.PathValue("step"))
	if errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusNotFound, "no such step")
		return
	}
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	io.WriteString(w, log)
}

// runEvents streams a run's changes (steps starting, log lines, the end) to
// the run page as server-sent events.
func (s *Server) runEvents(w http.ResponseWriter, r *http.Request, _ string) {
	id, ok := s.runID(w, r)
	if !ok {
		return
	}
	s.sse(w, r, platform.RunTopic(id))
}

// appEvents streams an app's changes (new runs, releases, status) to its page.
func (s *Server) appEvents(w http.ResponseWriter, r *http.Request, _ string) {
	if a := s.app(w, r); a != nil {
		s.sse(w, r, platform.AppTopic(a.Name))
	}
}

// sse streams the events of a topic as server-sent events until the browser
// leaves, with a comment every 20 seconds so proxies keep the connection.
func (s *Server) sse(w http.ResponseWriter, r *http.Request, topic string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		httpError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	ch, cancel := s.Platform.Hub.Subscribe(topic)
	defer cancel()
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no") // ingress-nginx: do not buffer
	io.WriteString(w, ": connected\n\n")
	flusher.Flush()
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			io.WriteString(w, ": ping\n\n")
			flusher.Flush()
		case e, ok := <-ch:
			if !ok {
				return
			}
			b, _ := json.Marshal(e.Data)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Type, b)
			flusher.Flush()
		}
	}
}

// ---- UI ----

// ui serves the web UI built into the binary. Paths that are not files get
// index.html, so the browser's router can show them; built assets (whose
// names change with their content) are cached for a year. index.html is
// asked about again on every visit (no-cache), so a new release shows at
// once instead of the page the browser kept, which names the old assets.
func (s *Server) ui() http.Handler {
	if s.UI == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, "rendimiento.ai API is running; the web UI was not built into this binary.")
		})
	}
	files := http.FileServerFS(s.UI)
	// With a tracker, the page is served with its tag in the head.
	index, _ := fs.ReadFile(s.UI, "index.html")
	var tracked []byte
	if s.Tracker != "" && index != nil {
		tracked = withTracker(index, s.Tracker)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			httpError(w, http.StatusNotFound, "no such endpoint")
			return
		}
		// Single-page app: unknown paths get index.html. Not under assets/: a page's code that is gone (an
		// update replaced it) must fail as such, or the browser would read the page as a script.
		p := strings.TrimPrefix(r.URL.Path, "/")
		_, err := fs.Stat(s.UI, p)
		if err != nil && strings.HasPrefix(p, "assets/") {
			w.Header().Set("Cache-Control", "no-store")
			http.NotFound(w, r)
			return
		}
		// The service worker, the manifest and the icons, at the root and asked for again each time, so a new
		// build (or the switch below) is seen at the browser's next check.
		switch p {
		case "sw.js":
			w.Header().Set("Cache-Control", "no-cache")
			if s.NoServiceWorker || err != nil {
				w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
				w.Header().Set("X-Rendimiento-Trabajador", "retirado")
				if r.Method != http.MethodHead {
					io.WriteString(w, workerRetirado)
				}
				return
			}
		case "manifest.webmanifest":
			if err == nil {
				w.Header().Set("Cache-Control", "no-cache")
				w.Header().Set("Content-Type", "application/manifest+json")
			}
		case "icono.svg", "icono-mascara.svg", "icono-180.png", "icono-512.png":
			if err == nil {
				w.Header().Set("Cache-Control", "no-cache")
			}
		}
		if p == "" || p == "index.html" || err != nil {
			r = r.Clone(r.Context())
			r.URL.Path = "/"
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Add("Vary", "Accept-Language, CF-IPCountry")
			page := tracked
			// A browser whose languages are neither Spanish nor English starts in its country's (from
			// Cloudflare's CF-IPCountry): the page carries only that "es" or "en", never the country.
			if l, ok := i18n.CountryDefault(r); ok && index != nil {
				if page == nil {
					page = index
				}
				page = withCountryLang(page, l)
			}
			if page != nil {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				if r.Method != http.MethodHead {
					_, _ = w.Write(page)
				}
				return
			}
		} else if strings.HasPrefix(p, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})
}

// ---- helpers ----

// writeJSON answers 200 with v as JSON.
func writeJSON(w http.ResponseWriter, v any) { writeJSONStatus(w, http.StatusOK, v) }

// writeJSONStatus sets headers before the status line; headers set after
// WriteHeader are silently dropped.
func writeJSONStatus(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// readJSON decodes a request body of up to 1 MB into v, answering 400 when
// it is not valid; false means the answer was already written.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(v); err != nil {
		httpError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

// httpError answers {"error": msg} with a status. Messages are in English
// and translated for Spanish readers on the way out (see i18n.go).
func httpError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
