// Command rendimiento runs the whole platform in one process: API and UI,
// CI workers and the App controller.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // the image has no time zones of its own

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/discovery/cached/memory"
	"k8s.io/client-go/kubernetes"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	ctrlmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/rendimiento-ai/rendimiento/api/v1alpha1"
	"github.com/rendimiento-ai/rendimiento/internal/addon"
	"github.com/rendimiento-ai/rendimiento/internal/agentes"
	"github.com/rendimiento-ai/rendimiento/internal/ajustes"
	"github.com/rendimiento-ai/rendimiento/internal/analytics"
	"github.com/rendimiento-ai/rendimiento/internal/ancla"
	"github.com/rendimiento-ai/rendimiento/internal/api"
	"github.com/rendimiento-ai/rendimiento/internal/arreglos"
	"github.com/rendimiento-ai/rendimiento/internal/bandeja"
	"github.com/rendimiento-ai/rendimiento/internal/bitbucket"
	"github.com/rendimiento-ai/rendimiento/internal/catalog"
	"github.com/rendimiento-ai/rendimiento/internal/choques"
	"github.com/rendimiento-ai/rendimiento/internal/controller"
	"github.com/rendimiento-ai/rendimiento/internal/dns"
	"github.com/rendimiento-ai/rendimiento/internal/environment"
	"github.com/rendimiento-ai/rendimiento/internal/espejos"
	"github.com/rendimiento-ai/rendimiento/internal/events"
	"github.com/rendimiento-ai/rendimiento/internal/destino"
	"github.com/rendimiento-ai/rendimiento/internal/externos"
	"github.com/rendimiento-ai/rendimiento/internal/forgejo"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/generate"
	gh "github.com/rendimiento-ai/rendimiento/internal/github"
	"github.com/rendimiento-ai/rendimiento/internal/gitlab"
	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/ia"
	"github.com/rendimiento-ai/rendimiento/internal/imagen"
	"github.com/rendimiento-ai/rendimiento/internal/importar"
	"github.com/rendimiento-ai/rendimiento/internal/infra"
	"github.com/rendimiento-ai/rendimiento/internal/libreta"
	"github.com/rendimiento-ai/rendimiento/internal/logarchive"
	"github.com/rendimiento-ai/rendimiento/internal/medida"
	"github.com/rendimiento-ai/rendimiento/internal/mercado"
	"github.com/rendimiento-ai/rendimiento/internal/mesa"
	"github.com/rendimiento-ai/rendimiento/internal/notify"
	"github.com/rendimiento-ai/rendimiento/internal/openbao"
	"github.com/rendimiento-ai/rendimiento/internal/osv"
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/platform"
	"github.com/rendimiento-ai/rendimiento/internal/probados"
	"github.com/rendimiento-ai/rendimiento/internal/problems"
	"github.com/rendimiento-ai/rendimiento/internal/registro"
	"github.com/rendimiento-ai/rendimiento/internal/registrocentral"
	"github.com/rendimiento-ai/rendimiento/internal/render"
	"github.com/rendimiento-ai/rendimiento/internal/revision"
	"github.com/rendimiento-ai/rendimiento/internal/renovate"
	"github.com/rendimiento-ai/rendimiento/internal/restoredrill"
	"github.com/rendimiento-ai/rendimiento/internal/ruta"
	"github.com/rendimiento-ai/rendimiento/internal/secretos"
	"github.com/rendimiento-ai/rendimiento/internal/servidor"
	"github.com/rendimiento-ai/rendimiento/internal/selfupdate"
	"github.com/rendimiento-ai/rendimiento/internal/senales"
	"github.com/rendimiento-ai/rendimiento/internal/sso"
	"github.com/rendimiento-ai/rendimiento/internal/store"
	"github.com/rendimiento-ai/rendimiento/internal/traces"
	"github.com/rendimiento-ai/rendimiento/internal/trampas"
	"github.com/rendimiento-ai/rendimiento/internal/universe"
	"github.com/rendimiento-ai/rendimiento/internal/uptime"
	"github.com/rendimiento-ai/rendimiento/internal/vueltas"
	"github.com/rendimiento-ai/rendimiento/web"
)

// env is the environment variable key, or def when it is unset or empty.
func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// main runs the platform until it is stopped, logging why if it fails.
func main() {
	// Warnings and errors also go to the Problems page, and every line at
	// INFO and above to the platform's log (the Log page); plain is the
	// same log without either, for the recorders' own messages.
	plain := slog.NewJSONHandler(os.Stdout, nil)
	process := env("ROLE", "all")
	if env("MODE", "cluster") == "local" {
		process = "local"
	}
	central := registrocentral.NewRecorder(process)
	problemLog := problems.NewRecorder()
	log := slog.New(problemLog.Handler(central.Handler(plain)))
	ctrl.SetLogger(toLogr(log))
	if err := run(log, problemLog, central, slog.New(plain)); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

// run reads the configuration from the environment, connects to Kubernetes,
// Postgres and GitHub, wires every part of the platform together and runs
// them: the API and UI, the controllers, and (on the leader) the CI
// workers, schedulers and checks.
func run(log *slog.Logger, problemLog *problems.Recorder, central *registrocentral.Recorder, plain *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	// A stand-in for GitHub, for tests of an installed rendimiento
	// (hack/ci-inicio-rapido.sh).
	gh.APIBase = strings.TrimRight(env("GITHUB_API_URL", gh.APIBase), "/")
	gh.OAuthBase = strings.TrimRight(env("GITHUB_URL", gh.OAuthBase), "/")
	// MODE=local: one computer without Kubernetes (see local.go).
	if env("MODE", "cluster") == "local" {
		return runLocal(ctx, log, problemLog, central, plain)
	}

	// ROLE is the part of the platform this process runs: api (the UI, the
	// API, webhooks, MCP), control (the controllers and the background loops,
	// on the elected leader), worker (the CI queue), traces (keeps requests
	// for the Universe's waterfall), or all of them.
	role := env("ROLE", "all")
	if !slices.Contains([]string{"all", "api", "control", "worker", "traces", "agents"}, role) {
		return fmt.Errorf("ROLE must be all, api, control, worker, traces or agents, got %q", role)
	}
	runs := func(r string) bool { return role == "all" || role == r }
	log = log.With("role", role)
	// NADA_EXTERNO=1 (encargo 111): nothing outside is set up or used.
	nada, fuera := nadaExterno(log)

	// --8<-- [start:startup]
	ns := env("NAMESPACE", "rendimiento-system")
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is required")
	}
	// ALLOWED_USERS names the first administrators; then people are
	// members, managed on the Members page.
	users := strings.FieldsFunc(os.Getenv("ALLOWED_USERS"), func(r rune) bool { return r == ',' || r == ' ' })

	st, err := store.Open(ctx, dsn)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	// The settings tested and changed on the Environment page (Keys and
	// settings) win over the ConfigMap's: they go into the environment
	// before anything reads it. TESTED_SETTINGS=ignore starts with the
	// ConfigMap's alone.
	entorno, probadosEnUso, err := probados.AlArrancar(ctx, st, os.Getenv, os.Setenv)
	if err != nil {
		log.Warn("could not read the tested settings; starting with the ConfigMap's", "err", err)
		for k, v := range entorno {
			_ = os.Setenv(k, v)
		}
	} else if len(probadosEnUso) > 0 {
		log.Info("tested settings changed on the Environment page win over the ConfigMap's", "settings", strings.Join(probadosEnUso, ", "))
	}
	baseURL := strings.TrimRight(env("BASE_URL", "http://localhost:8080"), "/")
	go central.Run(ctx, st, plain)
	// The Problems recorder's own warnings are kept in the log.
	go problemLog.Run(ctx, st, slog.New(central.Handler(plain.Handler())))
	if n, err := st.SeedAdmins(ctx, users); err != nil {
		return fmt.Errorf("members: %w", err)
	} else if n > 0 {
		log.Info("the first administrators come from ALLOWED_USERS; from now on, manage people on the Members page", "admins", n)
	}
	if ms, err := st.Members(ctx, store.DefaultOrg); err != nil {
		return fmt.Errorf("members: %w", err)
	} else if len(ms) == 0 {
		// The setup page makes the first administrator: whoever proves the
		// setup token and authorizes the forja (internal/api/instalar.go).
		if os.Getenv("SETUP_TOKEN") == "" {
			return errors.New("nobody can sign in: set ALLOWED_USERS to the first administrators (ana on GitHub, ana@gitlab.com, ana@bitbucket.org, ana@ and a Forgejo's address), or SETUP_TOKEN to install from the setup page")
		}
		log.Info("no administrators yet: whoever installs from the setup page, with the setup token, becomes the first")
	}

	// --8<-- [end:startup]

	if runs("traces") {
		srv, keeper, err := tracesService(st, log)
		if err != nil {
			return err
		}
		go keeper.Run(ctx)
		go func() {
			<-ctx.Done()
			shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			keeper.Flush(shutdown, time.Now().Add(time.Hour)) // what was waiting
			_ = srv.Shutdown(shutdown)
		}()
		log.Info("receiving traces", "addr", srv.Addr, "sample", keeper.Sample, "slow", keeper.Slow, "days", keeper.Retention)
		if role == "traces" {
			// Only this: the traces service needs no Kubernetes or GitHub.
			if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
				return err
			}
			return nil
		}
		go func() {
			if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
				log.Error("traces receiver stopped", "err", err)
			}
		}()
	}

	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = v1alpha1.AddToScheme(scheme)
	_ = apiextensionsv1.AddToScheme(scheme)
	cfg := ctrl.GetConfigOrDie()
	mgr, err := ctrl.NewManager(cfg, ctrl.Options{
		Scheme:                 scheme,
		Metrics:                metricsserver.Options{BindAddress: env("METRICS_ADDR", ":9090")},
		HealthProbeBindAddress: "0",
		// Only the controllers and the background loops need a leader; the
		// CI worker has the queue's lock in Postgres instead.
		LeaderElection:          runs("control") && env("LEADER_ELECTION", "true") == "true",
		LeaderElectionID:        "rendimiento-controller",
		LeaderElectionNamespace: ns,
		// During an update the old pod hands the lease over as it stops,
		// instead of the new one waiting for it to expire.
		LeaderElectionReleaseOnCancel: true,
		// Pi control planes stall under build load; the 10s default renew
		// deadline made the process exit mid-build.
		LeaseDuration: ptr(60 * time.Second),
		RenewDeadline: ptr(45 * time.Second),
		RetryPeriod:   ptr(10 * time.Second),
	})
	if err != nil {
		return err
	}
	kube, err := client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		return err
	}

	var dnsProvider dns.Provider = dns.Noop{}
	ddns := func() {} // started on the leader only
	// Cloudflare is outside: the mode «nothing external» leaves DNS by hand.
	cfToken := os.Getenv("CLOUDFLARE_API_TOKEN")
	cfRechazado := cfToken != "" && nada.Rechaza(ctx, "dns", "https://api.cloudflare.com", "CLOUDFLARE_API_TOKEN")
	if tok := cfToken; tok != "" && !cfRechazado {
		target := os.Getenv("DNS_TARGET")
		if target == "" {
			return errors.New("DNS_TARGET (public IP, hostname, or \"auto\" for dynamic DNS) is required with CLOUDFLARE_API_TOKEN")
		}
		cf := &dns.Cloudflare{Token: tok, Target: target, Proxied: env("DNS_PROXIED", "false") == "true"}
		dnsProvider = cf
		if strings.EqualFold(target, "auto") {
			every, err := time.ParseDuration(env("DDNS_INTERVAL", "5m"))
			if err != nil || every < time.Minute {
				return fmt.Errorf("DDNS_INTERVAL must be a duration of at least 1m, got %q", os.Getenv("DDNS_INTERVAL"))
			}
			log.Info("dynamic DNS enabled: records follow this network's public IP", "interval", every)
			ddns = func() { go cf.Run(ctx, every, log.Info) }
		}
	} else if !cfRechazado {
		log.Warn("CLOUDFLARE_API_TOKEN not set: DNS records must be created by hand")
	}

	renderOpts := render.DefaultOptions()
	// CLUSTER_ISSUER set and empty: no issuer, apps are published over plain HTTP.
	if v, ok := os.LookupEnv("CLUSTER_ISSUER"); ok {
		renderOpts.ClusterIssuer = v
	}
	pollEvery, err := time.ParseDuration(env("POLL_INTERVAL", "1m"))
	if err != nil || pollEvery < 15*time.Second {
		return fmt.Errorf("POLL_INTERVAL must be a duration of at least 15s, got %q", os.Getenv("POLL_INTERVAL"))
	}
	// rendimiento at a .localhost address is a cluster on the person's own
	// computer: its apps answer at <app>.localhost, on the same port.
	if u, err := url.Parse(baseURL); err == nil && gh.Local(baseURL) {
		renderOpts.Local = true
		if u.Port() != "" {
			renderOpts.LocalPort = ":" + u.Port()
		}
	}
	renderOpts.IngressClass = env("INGRESS_CLASS", renderOpts.IngressClass)
	renderOpts.StorageClass = env("STORAGE_CLASS", renderOpts.StorageClass)
	// ENCABEZADOS_INGRESS=1: ingress-nginx lets the apps' security headers
	// through (its global-allowed-response-headers lists them; encargo 166).
	renderOpts.Encabezados = env("ENCABEZADOS_INGRESS", "") == "1"
	// VOLUME_LABELS is KEY=VALUE pairs added to every app volume claim, e.g.
	// the Longhorn labels that put it in the nightly backup job.
	renderOpts.VolumeLabels = map[string]string{}
	for _, kv := range splitList(env("VOLUME_LABELS", "")) {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || k == "" {
			return fmt.Errorf("VOLUME_LABELS must be KEY=VALUE pairs, got %q", kv)
		}
		renderOpts.VolumeLabels[k] = v
	}
	renderOpts.GPU = render.GPUProfile{
		Resource:     env("GPU_RESOURCE", ""),
		RuntimeClass: env("GPU_RUNTIME_CLASS", ""),
		HostPaths:    splitList(env("GPU_HOST_PATHS", "")),
		SharedMemory: env("GPU_SHARED_MEMORY", ""),
		Env:          map[string]string{},
	}
	// GPU_ENV is KEY=VALUE pairs separated by ";" (values may contain ":" and ",").
	for _, kv := range strings.Split(env("GPU_ENV", ""), ";") {
		if k, v, ok := strings.Cut(strings.TrimSpace(kv), "="); ok && k != "" {
			renderOpts.GPU.Env[k] = v
		}
	}
	// TELEMETRY_ENDPOINT is the OpenTelemetry collector (OTLP/HTTP) that
	// apps with `observe` send traces to; unset, observe does nothing.
	renderOpts.Telemetry = render.Telemetry{
		Endpoint:    usar(ctx, nada, "telemetria", os.Getenv("TELEMETRY_ENDPOINT"), "TELEMETRY_ENDPOINT"),
		SampleRatio: os.Getenv("TELEMETRY_SAMPLE_RATIO"),
		Agents:      render.DefaultAgents(),
	}
	// TELEMETRY_AGENTS overrides agent images: language=image pairs.
	for _, kv := range splitList(env("TELEMETRY_AGENTS", "")) {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || k == "" {
			return fmt.Errorf("TELEMETRY_AGENTS must be language=image pairs, got %q", kv)
		}
		renderOpts.Telemetry.Agents[k] = v
	}
	// The boundary between organizations and its quota: the environment's
	// values, then what is saved on the Environment page, read again every
	// 15 seconds by every process.
	settings, err := liveSettings(st, ns, renderOpts.IngressClass, log)
	if err != nil {
		return err
	}
	renderOpts.OrgNetwork = settings.Network()
	// OPENBAO_ADDR: the apps' secrets come from OpenBao when they deploy
	// (encargo 175); unset, nothing changes. The mode «nothing external»
	// refuses one outside the house.
	baoCfg := openbao.ConfigFromEnv(os.Getenv)
	baoCfg.Addr = usar(ctx, nada, "openbao", baoCfg.Addr, "OPENBAO_ADDR")
	bao, err := openbao.Nueva(baoCfg)
	if err != nil {
		return err
	}
	if runs("control") {
		if err := (&controller.AppReconciler{OpenBao: bao, Client: mgr.GetClient(), Scheme: scheme, Render: renderOpts, OrgNetwork: settings.Network, DNS: dnsProvider, Uncached: mgr.GetAPIReader(),
			ImageEnv: imagen.Nuevo(env("REGISTRY_INSECURE", "true") == "true").Env}).SetupWithManager(mgr); err != nil {
			return err
		}
		// A change of the boundary reaches every app within a minute, not at
		// its next resync.
		settings.OnChange = func(ajustes.Boundary) { go nudgeApps(ctx, mgr.GetClient(), log) }
	}
	go settings.Run(ctx)

	// GITHUB_ACCOUNTS: the only accounts whose installations of the App
	// count (empty: all); a public App can be installed by anyone.
	holder := &gh.Holder{Accounts: splitList(os.Getenv("GITHUB_ACCOUNTS"))}
	// The platform's own secrets (the GitHub App, organizations' AI keys)
	// are Kubernetes Secrets, or, with SECRETS_KEY_FILE, sealed in Postgres
	// by the key in that file (internal/secretos).
	var creds api.CredentialStore = &api.SecretCredentials{Client: kube, Namespace: ns, Name: env("GITHUB_SECRET", "rendimiento-github")}
	// The GitLabs connected on the Environment page keep their secrets
	// beside the GitHub App's.
	var gitlabKeys gitlab.Keys = api.GitLabSecrets{Client: kube, Namespace: ns}
	var bitbucketKeys bitbucket.Keys = api.BitbucketSecrets{Client: kube, Namespace: ns}
	var forgejoKeys forgejo.Keys = api.ForgejoSecrets{Client: kube, Namespace: ns}
	// And so do the OIDC providers and directories people sign in with.
	var ssoKeys sso.Keys = api.SSOSecrets{Client: kube, Namespace: ns}
	var aiKeys interface {
		ia.Keys
		api.IAKeys
	} = ia.SecretKeys{Kube: kube, Namespace: ns}
	// caja is the sealed store of secrets, when there is one: the servers
	// of one's own keep their SSH keys there (encargo 163).
	var caja *secretos.Caja
	if path := os.Getenv("SECRETS_KEY_FILE"); path != "" {
		llave, err := secretos.LeerLlave(path)
		if err != nil {
			return fmt.Errorf("SECRETS_KEY_FILE: %w", err)
		}
		caja, err = secretos.Nueva(st, llave)
		if err != nil {
			return fmt.Errorf("SECRETS_KEY_FILE: %w", err)
		}
		creds, aiKeys = secretos.Credenciales{Caja: caja}, secretos.LlavesIA{Caja: caja}
		gitlabKeys, bitbucketKeys = secretos.GitLab{Caja: caja}, secretos.Bitbucket{Caja: caja}
		forgejoKeys = secretos.Forgejo{Caja: caja}
		ssoKeys = secretos.SSO{Caja: caja}
	}
	gitlabForja := &gitlab.Forja{Connections: api.GitLabStore{Store: st, Fuera: fuera}, Keys: gitlabKeys, BaseURL: baseURL}
	bitbucketForja := &bitbucket.Forja{Connections: api.BitbucketStore{Store: st, Fuera: fuera}, Keys: bitbucketKeys, BaseURL: baseURL}
	forgejoForja := &forgejo.Forja{Connections: api.ForgejoStore{Store: st, Fuera: fuera}, Keys: forgejoKeys, BaseURL: baseURL}
	// The GitHub App talks to GitHub's API and signs people in at GitHub:
	// in the mode «nothing external», only a GitHub inside (Enterprise
	// Server at home) is used.
	githubFuera := func() bool {
		return nada.Rechaza(ctx, "forja", gh.APIBase, "GITHUB_API_URL") || nada.Rechaza(ctx, "login", gh.OAuthBase, "GITHUB_URL")
	}
	if c, err := creds.Load(ctx); err != nil {
		return fmt.Errorf("load GitHub credentials: %w", err)
	} else if c != nil && githubFuera() {
		log.Warn("GitHub App not loaded: NADA_EXTERNO=1 and GitHub is outside", "slug", c.Slug)
	} else if c != nil {
		app, err := gh.New(*c)
		if err != nil {
			return err
		}
		holder.Set(app)
		log.Info("GitHub App loaded", "slug", c.Slug)
	} else {
		// A new install starts here: it is the next step, not a problem to list.
		log.Info("GitHub App not configured yet; open " + baseURL + "/setup")
	}

	// Add-ons act as their own, more privileged service account, so what
	// they change is attributed to it; the platform may only impersonate it.
	addonCfg := rest.CopyConfig(cfg)
	addonCfg.Impersonate = rest.ImpersonationConfig{UserName: env("ADDONS_IDENTITY", "system:serviceaccount:"+ns+":rendimiento-addons")}
	addonTarget, err := client.New(addonCfg, client.Options{Scheme: scheme})
	if err != nil {
		return err
	}
	// Helm renders against this cluster's version and APIs; cache discovery
	// and refresh it periodically so newly installed CRDs show up.
	disco := memory.NewMemCacheClient(discovery.NewDiscoveryClientForConfigOrDie(cfg))
	go func() {
		for range time.Tick(10 * time.Minute) {
			disco.Invalidate()
		}
	}()
	addonSyncer := &addon.Syncer{Kube: kube, GitHub: holder, Repo: env("ADDONS_REPO", ""), Log: log}
	if runs("control") {
		if err := (&controller.AddonReconciler{
			Client: mgr.GetClient(), Target: addonTarget,
			Renderer: &addon.Renderer{Git: addon.GitHubFetcher{GitHub: holder}, Discovery: disco},
		}).SetupWithManager(mgr); err != nil {
			return err
		}
	}

	parallel, _ := strconv.Atoi(env("MAX_PARALLEL_STEPS", "2"))
	stepTimeout, err := time.ParseDuration(env("STEP_TIMEOUT", "45m"))
	if err != nil || stepTimeout < time.Minute {
		return fmt.Errorf("STEP_TIMEOUT must be a duration of at least 1m, got %q", os.Getenv("STEP_TIMEOUT"))
	}
	startWait, err := time.ParseDuration(env("STEP_START_WAIT", "45m"))
	if err != nil || startWait < time.Minute {
		return fmt.Errorf("STEP_START_WAIT must be a duration of at least 1m, got %q", os.Getenv("STEP_START_WAIT"))
	}
	internalGitOrigins, err := platform.ParseInternalGitOrigins(os.Getenv("INTERNAL_GIT_ORIGINS"))
	if err != nil {
		return err
	}
	internalGitRepositories, err := platform.ParseInternalGitRepositories(os.Getenv("INTERNAL_GIT_REPOSITORIES"))
	if err != nil {
		return err
	}
	p := &platform.Platform{
		Store: st, Kube: kube, Forja: holder, Forjas: map[string]forja.Repos{gitlab.Name: gitlabForja, bitbucket.Name: bitbucketForja, forgejo.Name: forgejoForja}, Generator: generate.Templates{}, Hub: events.NewHub(), Log: log,
		Config: platform.Config{InternalGitOrigins: internalGitOrigins, InternalGitRepositories: internalGitRepositories, Registry: env("REGISTRY", "registry.example.lan:5000"), BaseURL: baseURL, Zone: os.Getenv("DNS_ZONE"), Railpack: os.Getenv("RAILPACK_IMAGE") != ""},
	}
	if caja != nil {
		// Environments can run on servers of one's own, over SSH; their
		// containers read the app's secrets from OpenBao when it is on, as
		// an environment in the cluster does, and from the cluster
		// otherwise (pendiente 348).
		p.Servidores = &destino.Servidores{Clientes: &servidor.Clientes{Registro: &servidor.Registro{Caja: caja}}, Caja: caja,
			Secretos: destino.SecretosDeServidor(bao, destino.Kubernetes{Kube: kube})}
	}
	p.LiveQuota = liveQuota(settings)
	// The security review of a branch's running copy (encargo 168) looks
	// at it from outside, and expects the platform's headers where the
	// ingress puts them.
	p.Config.Encabezados = renderOpts.Encabezados
	p.RevisarCopia = revision.RevisarViva
	// The security review of each run asks OSV about the dependencies
	// (encargo 167): with it off, the review says it did not look.
	// In the mode «nothing external» it asks the mirror at home (encargo 169).
	avisos := avisosOSV(ctx, nada, st)
	if c, ok := avisos.(*osv.Client); ok && c != nil {
		p.OSV = c
	}
	// Live events (log lines, step changes, cancels) cross between processes
	// through Postgres: during an update the UI may be served by one version
	// while the other still runs a build.
	go (&events.Bridge{Hub: p.Hub, Wire: st, Log: log}).Run(ctx)
	{
		// The GitHub App is configured through one API process (setup): every
		// other process loads it too, the other API replicas included, or a
		// request they serve answers that GitHub is not configured.
		go func() {
			configured, stop := p.Hub.Subscribe(api.GitHubAppTopic)
			defer stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-configured:
					if c, err := creds.Load(ctx); err != nil || c == nil {
						log.Warn("could not load the GitHub App's credentials", "err", err)
					} else if githubFuera() {
						log.Warn("GitHub App not loaded: NADA_EXTERNO=1 and GitHub is outside", "slug", c.Slug)
					} else if app, err := gh.New(*c); err == nil {
						holder.Set(app)
						log.Info("GitHub App loaded", "slug", c.Slug)
					}
				}
			}
		}()
	}
	clientset, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return err
	}
	executor := &pipeline.KubeExecutor{
		Client:            clientset,
		Namespace:         env("BUILD_NAMESPACE", "rendimiento-builds"),
		BuildkitAddr:      env("BUILDKIT_ADDR", "tcp://buildkitd.devops-tools.svc.cluster.local:1234"),
		BuildkitPool:      os.Getenv("BUILDKIT_POOL"),
		BuildImage:        env("BUILDKIT_IMAGE", "moby/buildkit:v0.18.2"),
		InsecureRegistry:  env("REGISTRY_INSECURE", "true") == "true",
		Token:             p.CloneToken,
		Timeout:           stepTimeout,
		StartWait:         startWait,
		ExcludeNodes:      splitList(os.Getenv("BUILD_EXCLUDE_NODES")),
		RailpackImage:     os.Getenv("RAILPACK_IMAGE"),
		RailpackFrontend:  os.Getenv("RAILPACK_FRONTEND"),
		PostgresImage:     os.Getenv("TEST_POSTGRES_IMAGE"),
		CacheStorageClass: os.Getenv("TEST_CACHE_STORAGE_CLASS"),
		CacheSize:         os.Getenv("TEST_CACHE_SIZE"),
		// Each node keeps the caches of the tests it runs on its own disk;
		// TEST_CACHE_ON_NODES=false goes back to volumes.
		CacheEnNodos: env("TEST_CACHE_ON_NODES", "true") == "true",
		// The images it asks before a test goes to a node «a ratos» (decision 196).
		Registry: p.Config.Registry,
		Log:      log.With("component", "ci"),
	}
	// The taquilla reads nodes and pods from informers, not a LIST of the
	// whole cluster per look (encargo 61; needs watch on nodes).
	executor.Vistas = true

	// The capacity set on the Environment page overrides PARALLEL_RUNS,
	// RUNS_PER_APP and BUILD_EXCLUDE_NODES, read again every 15 seconds; and
	// nodes too full then take no new steps or builds.
	capacity := &platform.CapacityHolder{Store: st, Kube: clientset, Exclude: executor.ExcludeNodes, Encendidos: st, MetricsURL: os.Getenv("METRICS_URL"), BuildNamespace: executor.Namespace}
	go capacity.Run(ctx)
	executor.Limits, executor.Busy, executor.Aparto, p.Capacity = capacity.Limits, capacity.Busy, capacity.Apartado, capacity.Runs
	executor.Disco = capacity.Disco
	executor.ARatos = capacity.ARatos
	executor.Caches = capacity.Caches
	// What each test and task used, read once it ended from the metrics
	// store (encargo 189): without one nothing is measured.
	if u := os.Getenv("METRICS_URL"); u != "" {
		medidor := medida.NuevoMedidor(&universe.Metrics{URL: u}, st, clientset, log.With("component", "medidor"))
		go medidor.Run(ctx)
		executor.Medir = medidor.Anotar
	}
	// The integration queue tests no more candidates at once while steps
	// wait for a node (encargo 184).
	p.EsperanNodo = executor.EsperanNodo
	if bin, err := exec.LookPath("mergiraf"); err == nil {
		p.Sintaxis = platform.ConMergiraf(bin) // the image has it (hack/mergiraf.sh)
	}
	// The CI caches on the nodes' disks (Ruta 358): measured and cleaned by
	// the process that runs the queue, which sets each step's cache aside.
	cachesCI := &platform.CachesCI{Store: st, Cluster: executor, Disco: capacity.Disco, DiscoTotal: capacity.DiscoTotal, Log: log.With("component", "ci-caches")}
	executor.Tibias = cachesCI.Tibias
	p.Runner = pipeline.NewRunner(executor, p, parallel)
	p.Runner.Log = log.With("component", "runner")
	// The cluster's package mirrors (ESPEJO_*, encargo 114): every step gets them.
	mirrors := espejos.DeEntorno(os.Getenv)
	p.Runner.Espejos = mirrors
	p.ImagenBase = imagenBase(nada, executor.InsecureRegistry, mirrors)
	// What the platform builds and releases is signed (encargo 117).
	p.Firmas = firmasDe(ctx, log, kube, ns, executor.InsecureRegistry)
	// A free slot goes first to a deploy's step, then to the step with the
	// most work behind it, from how long the app's steps took before.
	p.Runner.Duraciones = st
	// The apps' declared fixes run in the build namespace too, each in a pod
	// of its own (the coding agent's run_fix, the run page's button, and
	// Renovate's branches by themselves).
	// Each clones the app's repository as a run's steps do: with its
	// installation's token, from its forja's address.
	fixes := &arreglos.Service{Exec: executor, Repos: p.Repos(), Store: st, MaxTimeout: stepTimeout, Clone: p.ForClone}
	p.Fixes = fixes
	// Runs of different apps go side by side (one per app, so an app's
	// releases keep their order); MAX_PARALLEL_STEPS still bounds the load.
	p.Workers, _ = strconv.Atoi(env("PARALLEL_RUNS", "3"))
	p.PerApp, _ = strconv.Atoi(env("RUNS_PER_APP", "2"))
	p.Caches = executor
	renovateRunner := &renovate.Runner{
		Kube: clientset, Namespace: executor.Namespace, ExcludeNodes: executor.ExcludeNodes,
		Store: st, GitHub: holder, Log: log,
		Forjas: map[string]renovate.Connection{gitlab.Name: gitlabForja, bitbucket.Name: bitbucketForja, forgejo.Name: forgejoForja},
	}

	srv := &api.Server{
		BookURL: os.Getenv("BOOK_URL"), BookURLEs: os.Getenv("BOOK_URL_ES"),
		Platform: p, Store: st, Kube: kube, GitHub: holder, GitLab: gitlabForja, Bitbucket: bitbucketForja, Forgejo: forgejoForja, Credentials: creds, DNS: dnsProvider, Log: log,
		SSO:     api.NewSSOSignIn(ssoKeys),
		BaseURL: baseURL, AllowedUsers: users, SetupToken: os.Getenv("SETUP_TOKEN"), Capacity: capacity, Caches: executor, Settings: settings,
		AppName: env("GITHUB_APP_NAME", "rendimiento"), UI: web.Dist(),
		Catalog:  &catalog.Builder{Kube: kube},
		Renovate: renovateRunner,
		Addons:   addonSyncer,
		Environment: &environment.Checker{
			Kube: kube, Discovery: clientset.Discovery(), DNS: dnsProvider, GitHub: holder, DB: st, Forjas: api.ForjasConectadas(st),
			Config: environment.Config{
				IngressClass: renderOpts.IngressClass, ClusterIssuer: renderOpts.ClusterIssuer, StorageClass: renderOpts.StorageClass,
				BuildkitAddr: executor.BuildkitAddr, BuildkitPool: executor.BuildkitPool, Registry: p.Config.Registry, RegistryInsecure: executor.InsecureRegistry,
				BuildNamespace: executor.Namespace, PlatformURL: baseURL, ExcludeNodes: executor.ExcludeNodes,
				// When the cluster's own certificates expire (Ruta 299).
				CertificadoAPI: environment.CertificadoAPI(cfg),
			},
		},
	}
	// METRICS_URL is a Prometheus-compatible store (VictoriaMetrics) holding
	// the collector's service graph: latency on the Universe map.
	if u := os.Getenv("METRICS_URL"); u != "" {
		srv.Metrics = &universe.Metrics{URL: u}
	}
	// The Mercado: pages made from a form, in repositories of PAGES_ORG.
	if org := os.Getenv("PAGES_ORG"); org != "" {
		srv.Mercado = &mercado.Mercado{
			Org: org, GitHub: holder, Platform: p, Store: st, Log: log.With("component", "mercado"),
			Zones: func(ctx context.Context) ([]string, error) {
				zones, err := dnsProvider.Zones(ctx)
				if z := p.Config.Zone; z != "" && !slices.Contains(zones, z) {
					zones = append([]string{z}, zones...)
				}
				return zones, err
			},
		}
	}
	// The AI gateway: the local model (AI_LOCAL_URL), each organization's
	// own key, and the platform's key (AI_PLATFORM_KEY) within the
	// operator's allowances and AI_PLATFORM_CAP dollars a month in all (a
	// live setting: checked at boot with the others, then what the AI page
	// saves).
	srv.IA = &ia.Gateway{Store: st, Keys: aiKeys, Fuera: fuera,
		LocalURL: os.Getenv("AI_LOCAL_URL"), LocalModel: env("AI_LOCAL_MODEL", ia.DefaultLocalModel),
		PlatformKey: os.Getenv("AI_PLATFORM_KEY"), PlatformModel: env("AI_PLATFORM_MODEL", ia.DefaultAnthropicModel),
		PlatformCapMicros: ajustes.AIPlatformCapMicros(settings.Boot),
		// What the platform's key may spend in all can be changed on the AI
		// page too (AI_PLATFORM_CAP), and saving an allowance raises it.
		PlatformCap: func() int64 { return ajustes.AIPlatformCapMicros(settings.Effective()) },
		// The local model can be connected on the AI page: its live settings
		// start from these variables and follow what is saved there.
		Local: func() (string, string) {
			v := settings.Effective()
			return v[ajustes.AILocalURL], v[ajustes.AILocalModel]
		}}
	srv.IAKeys = aiKeys
	// Diagnoses are written in NOTIFY_LANG and translated for readers of the
	// other language, once, by the same gateway.
	srv.Translator, srv.AgentLang = &agentes.Translator{Model: srv.IA}, env("NOTIFY_LANG", "en")
	srv.Summarizer = &agentes.Summarizer{Store: st, Model: srv.IA, Log: log.With("component", "summary")}
	// El Pregonero tells the inbox «Para integrar» (encargo 127).
	srv.Pregonero = &agentes.Pregonero{Model: srv.IA, Log: log.With("component", "pregonero")}
	// The lookout reads the week's log, runs and use and proposes a few
	// findings; a review an administrator asks for runs where it is asked.
	srv.Vigia = &agentes.Vigia{Store: st, Model: srv.IA, Lang: env("NOTIFY_LANG", "en"), Log: log.With("component", "lookout")}
	// The security agent (encargo 170): it crosses the advisories with
	// what each app runs, and follows the fixes it sends.
	srv.Seguridad = &agentes.Seguridad{Store: st, Est: &agentes.Estimator{Store: st, Model: srv.IA, Lang: env("NOTIFY_LANG", "en")},
		BaseURL: env("BASE_URL", "http://localhost:8080"), Lang: env("NOTIFY_LANG", "en"), Log: log.With("component", "security-agent")}
	if p.OSV != nil {
		srv.Seguridad.OSV = p.OSV
	}
	// The infrastructure agent (Ruta 203) reads the nodes, their memory and
	// disks (node-exporter's, in METRICS_URL's store) and the BuildKit pool,
	// every hour on the control service; the page's look and yes run here.
	srv.Infra = &infra.Agente{Store: st, Log: log.With("component", "infra-agent"), Fuentes: infra.Fuentes{
		Kube: clientset, Buildkit: []string{executor.BuildkitAddr, executor.BuildkitPool},
		MetricsURL: os.Getenv("METRICS_URL"), Pasos: st.NodosSemana,
		// It warns of a disk at the percent the CI caches' cleaning starts at.
		AvisoDisco: func(ctx context.Context) (int, error) {
			a, err := st.GetAjusteCaches(ctx)
			return a.DisparoPct, err
		},
	}}
	// La Ruta's MCP server, with the Mercado's tools when it is on (an unset
	// *Mercado must stay a nil interface, or the tools would appear broken).
	rutaSrv := &ruta.Server{Store: st, Log: log.With("component", "ruta"), Lang: env("NOTIFY_LANG", "en")}
	// Lo aprendido: lecciones_leer and leccion_proponer, and the lessons in ruta_inicio.
	rutaSrv.Lecciones = st
	srv.DiasOSV, _ = strconv.Atoi(os.Getenv("OSV_ESPEJO_DIAS"))
	srv.OSVEnCasa = avisosEnCasa(avisos)
	// externos_leer: srv.Externos is set further down, before anyone calls.
	rutaSrv.Externos = func(ctx context.Context) externos.Vista { return srv.Externos.Ver(ctx) }
	rutaSrv.Bitacora = func(ctx context.Context, org int64) (ancla.Estado, error) { return srv.Anclas.Comprobar(ctx, st, org) }
	// The platform's tools for agents: apps, runs, logs, kept requests, CI.
	rutaSrv.Plataforma = plataformaMCP{Store: st, p: p, srv: srv}
	rutaSrv.Seguridad = srv.Seguridad // seguridad_sugerir (encargo 170)
	// Each key's permissions (Ruta 184), and what infra_leer, copias_leer
	// and the effects tools read and do (only the asked app's).
	rutaSrv.Permisos, rutaSrv.Infra = st, platform.AgentInfra{P: p}
	// Encargos: work asked of agents, taken, waited on and handed over.
	rutaSrv.Encargos = st
	rutaSrv.AlEntregar = p.PullsForDelivery // a delivered branch gets its pull request
	// What people say about agents' work, and agents' answers.
	rutaSrv.Comentarios = st
	rutaSrv.Produccion = produccionMCP{Store: st, p: p}
	rutaSrv.Platicas = st // «Mi agente»: conversations about entries a person's own agent answers
	if srv.Mercado != nil {
		rutaSrv.Mercado = srv.Mercado
	}
	// /git/<app>: agents fetch and push with their key, never the default
	// branch, and the platform's credential goes to the forja (encargo 115).
	rutaSrv.Git = p
	srv.MCP = rutaSrv.Handler()
	srv.Git = rutaSrv.GitHandler()
	// Updates from rendimiento's own releases: SELF_APP is the app built
	// from its repository, whose builds: entry SELF_BUILD is this image.
	// It also offers the versions imported from a signed package (encargo
	// 122), with or without SELF_APP; in the mode «nothing external» those
	// are the only ones.
	srv.Update = &selfupdate.Updater{
		Kube: kube, Releases: st, App: os.Getenv("SELF_APP"), Build: env("SELF_BUILD", "platform"),
		Namespace: ns, Deployment: env("SELF_DEPLOYMENT", "rendimiento"), Container: env("SELF_CONTAINER", "rendimiento"),
		Pod: os.Getenv("HOSTNAME"), Changes: holder, Importadas: st, SoloImportadas: nada.Activa(),
	}
	// Updating without internet: the control service reads the packages
	// uploaded from the Environment page or put in IMPORTAR_DIR, and loads
	// their images into the cluster's registry (IMPORTAR_REPO).
	importador := &importar.Importador{
		Store: st, Dir: os.Getenv("IMPORTAR_DIR"), Log: log.With("component", "importar"),
		CargarOSV: func(ctx context.Context, eco, por string, r io.Reader) (int, error) {
			if !osv.EcosistemaValido(eco) {
				return 0, errors.New(i18n.M("the mirror of OSV does not take the ecosystem %s", eco))
			}
			v, err := st.CargarVolcadoOSV(ctx, eco, por, func(fila func(osv.Fila) error) (time.Time, int, error) {
				fecha, n, err := osv.LeerVolcado(r, eco, fila)
				if err != nil {
					return fecha, n, err
				}
				// The rest of the file is read too: its sum is checked at the
				// end, before the dump is kept.
				if _, err := io.Copy(io.Discard, r); err != nil {
					return fecha, n, err
				}
				return fecha, n, nil
			})
			return v.Avisos, err
		},
	}
	if p.Config.Registry != "" {
		importador.Registro = importar.NuevoRegistro(p.Config.Registry, env("IMPORTAR_REPO", "rendimiento"), env("REGISTRY_INSECURE", "true") == "true")
	}
	srv.ImportarCarpeta, srv.ImportarRegistro = importador.Dir != "", p.Config.Registry
	// The image registry's nightly cleanup (REGISTRY_CLEANUP=true), on the
	// leader only: old build images and caches go, what is in use stays.
	var cleaner *registro.Cleaner
	if env("REGISTRY_CLEANUP", "false") == "true" {
		keep, err := strconv.Atoi(env("REGISTRY_KEEP", "10"))
		if err != nil || keep < 1 {
			return fmt.Errorf("REGISTRY_KEEP must be a number of images of at least 1, got %q", os.Getenv("REGISTRY_KEEP"))
		}
		cleaner = &registro.Cleaner{
			Kube: clientset, Rest: cfg, Host: p.Config.Registry, Keep: keep,
			Namespace: env("REGISTRY_NAMESPACE", "docker-registry"), Selector: env("REGISTRY_SELECTOR", "app=registry"),
			Config: env("REGISTRY_CONFIG", "/etc/docker/registry/config.yml"), At: env("REGISTRY_CLEANUP_AT", "03:30"),
			Releases: st, Runs: busyRuns{st}, Log: log.With("component", "registro"),
		}
		if tz, err := time.LoadLocation(os.Getenv("PUBLIC_STATS_TZ")); err == nil {
			cleaner.TZ = tz
		}
	}
	// Uptime checks of every app's services (the Reliability tab), on the
	// leader only, so one replica checks.
	var prober *uptime.Prober
	checker := uptime.NewChecker(10 * time.Second)
	if every, err := time.ParseDuration(env("UPTIME_INTERVAL", "1m")); err != nil || (every != 0 && every < 10*time.Second) {
		return fmt.Errorf("UPTIME_INTERVAL must be 0 (off) or a duration of at least 10s, got %q", os.Getenv("UPTIME_INTERVAL"))
	} else if every > 0 {
		prober = &uptime.Prober{Store: st, Checker: checker, Interval: every, Log: log.With("component", "uptime")}
		uptime.Register(ctrlmetrics.Registry)
	}
	// Email notifications: failed runs, rollbacks, outages, recoveries.
	notifier := &notify.Notifier{To: splitList(os.Getenv("NOTIFY_EMAIL_TO")), Log: log.With("component", "notify"), Lang: i18n.Parse(env("NOTIFY_LANG", "en"))}
	// Like Alertmanager: notices of one kind that arrive together are one
	// email, and an outage is emailed only once it has lasted a while.
	groupWait, err := time.ParseDuration(env("NOTIFY_GROUP_WAIT", "2m"))
	if err != nil || groupWait < 0 {
		return fmt.Errorf("NOTIFY_GROUP_WAIT must be a duration such as 2m (0: no grouping), got %q", os.Getenv("NOTIFY_GROUP_WAIT"))
	}
	notifier.GroupWait = groupWait
	outageAfter, err := time.ParseDuration(env("NOTIFY_OUTAGE_AFTER", "5m"))
	if err != nil || outageAfter < 0 {
		return fmt.Errorf("NOTIFY_OUTAGE_AFTER must be a duration such as 5m (0: at once), got %q", os.Getenv("NOTIFY_OUTAGE_AFTER"))
	}
	if prober != nil {
		prober.NotifyAfter = outageAfter
	}
	// Resend is outside: the mode «nothing external» sends no email.
	if key := os.Getenv("RESEND_API_KEY"); key != "" && !nada.Rechaza(ctx, "correo", "https://api.resend.com", "RESEND_API_KEY") {
		notifier.Sender = &notify.Resend{APIKey: key, From: env("NOTIFY_EMAIL_FROM", "rendimiento <alerts@example.com>")}
	}
	notifier.OnSent = func() {
		// A sent email shows earlier send failures are over.
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := st.ResolveProblems(ctx, store.ProblemMatch{Message: notify.MsgSendFailed}, "an email was sent since"); err != nil {
			plain.Warn("could not resolve problems", "err", err)
		}
	}
	p.Notify = notifier
	srv.Seguridad.Notify = notifier
	if prober != nil {
		prober.Notify, prober.BaseURL = notifier, baseURL
	}
	// Honeytokens (decision 276): every call to a model is checked first,
	// a decoy agent key presented to /mcp is caught, and the platform's are
	// seeded in the sandboxes' namespace (TRAMPAS=off turns them off).
	if env("TRAMPAS", "on") != "off" {
		rev := &trampas.Revisor{Store: st, Log: log.With("component", "trampas")}
		rev.Avisar = func(d store.DisparoTrampa, t store.Trampa) {
			notifier.Notify(notify.Message{Tone: notify.Critical, Key: fmt.Sprintf("trampa:%d", d.ID),
				Subject: i18n.M("An agent came upon a honeytoken"), Title: i18n.M("An agent went outside its scope, and it was stopped"),
				Summary:   i18n.M("Something an agent read holds one of the platform's honeytokens: strings that only lie where no agent should look. Its call to the model was cut and its encargo stopped."),
				Facts:     []notify.Fact{{Label: i18n.M("Who"), Value: d.Fuente}, {Label: i18n.M("Where it lies"), Value: d.Lugar}, {Label: i18n.M("What"), Value: d.Detalle}},
				ActionURL: baseURL + "/environment", ActionLabel: i18n.M("See it on the Environment page")})
		}
		srv.IA.Trampas, srv.Trampas, rutaSrv.Trampas = rev, rev, rev
		srv.Sembrador = &trampas.Sembrador{Store: st, Kube: clientset, Namespace: executor.Namespace, Prefijo: ruta.TokenPrefix,
			Revisor: rev, Log: log.With("component", "trampas")}
	}
	srv.Notify = notifier
	targets, err := restoredrill.ParseTargets(os.Getenv("RESTORE_DRILL_TARGETS"))
	if err != nil {
		return err
	}
	if len(targets) != 0 {
		restoreCfg := rest.CopyConfig(cfg)
		restoreCfg.Impersonate = rest.ImpersonationConfig{UserName: "system:serviceaccount:" + ns + ":rendimiento-restore"}
		restoreKube, err := client.New(restoreCfg, client.Options{Scheme: scheme})
		if err != nil {
			return err
		}
		restoreLog := log.With("component", "restore-drill")
		srv.RestoreDrills = &restoredrill.Runner{
			Store: st, Targets: targets, Log: restoreLog,
			Restore: &restoredrill.Restorer{Kube: restoreKube, Owner: ns, Longhorn: env("RESTORE_DRILL_LONGHORN_NAMESPACE", "longhorn-system"), Log: restoreLog},
			Notify: func(ctx context.Context, req store.RestoreDrillRequest, t restoredrill.Target, result string) {
				key := fmt.Sprintf("restore-drill:%d", req.ID)
				title := i18n.M("A backup restore drill failed")
				if err := st.RecordProblem(ctx, store.Problem{
					Fingerprint: key, Level: "error", Component: "restore-drill", App: t.App,
					Message: title, Detail: result, Attrs: "{}", LastAt: time.Now(),
				}); err != nil {
					restoreLog.Warn("record restore drill alert", "err", err)
				}
				notifier.Notify(notify.Message{Tone: notify.Critical, Key: key, Subject: title, Title: title,
					Facts:     []notify.Fact{{Label: i18n.M("App"), Value: t.App}, {Label: i18n.M("What"), Value: result}},
					ActionURL: baseURL + "/environment", ActionLabel: i18n.M("See it on the Environment page")})
			},
		}
	}

	srv.Senales = enviadorDeSenales(st, "kubernetes", "kubernetes", log)
	srv.Version, srv.Modo = version, "kubernetes"
	senalesFuera := nadaSinSenalesNiVersiones(ctx, nada, srv)
	srv.Fuera = fuera
	srv.SenalesRecibir = env("SENALES_RECIBIR", "") == "1"
	// The coding agent's run tool runs commands in sandbox pods of the build
	// namespace (CODER_SANDBOX=off: never).
	sandboxOn := env("CODER_SANDBOX", "on") != "off"
	srv.CoderSandbox = sandboxOn
	// REDIRECT_HOSTS: old addresses of the platform; people visiting them
	// go to BASE_URL, while webhooks, MCP and the public stats still answer.
	srv.RedirectHosts = splitList(os.Getenv("REDIRECT_HOSTS"))
	srv.PublicStats = env("PUBLIC_STATS", "false") == "true"
	srv.PublicActivity = env("PUBLIC_ACTIVITY", "false") == "true"
	// CONTACT_EMAIL: where people without access write. PRODUCT_SITE: this is the product's own site
	// (rendimiento.ai), with its own welcome page and «What's coming».
	srv.ContactEmail = strings.TrimSpace(os.Getenv("CONTACT_EMAIL"))
	srv.ProductSite = env("PRODUCT_SITE", "false") == "true"
	srv.NoServiceWorker = env("SERVICE_WORKER", "on") == "off"
	srv.PublicOrigins = splitList(os.Getenv("PUBLIC_STATS_ORIGINS"))
	srv.PublicTimeZone = env("PUBLIC_STATS_TZ", "UTC")
	// Visitor numbers from Umami, read with a view-only Umami user.
	if umamiURL := usar(ctx, nada, "visitas", os.Getenv("UMAMI_URL"), "UMAMI_URL"); umamiURL != "" {
		if os.Getenv("UMAMI_USERNAME") == "" || os.Getenv("UMAMI_PASSWORD") == "" {
			log.Warn("UMAMI_URL is set but UMAMI_USERNAME or UMAMI_PASSWORD is not: visitor numbers are off")
		} else {
			srv.Analytics = &analytics.Umami{URL: umamiURL, Username: os.Getenv("UMAMI_USERNAME"), Password: os.Getenv("UMAMI_PASSWORD")}
			srv.AnalyticsURL = strings.TrimRight(os.Getenv("UMAMI_PUBLIC_URL"), "/")
		}
	}
	// rendimiento's own pages, counted in Umami like any app's.
	// The browser loads Umami's script from UMAMI_PUBLIC_URL: none from outside
	// in the mode «nothing external».
	if id := os.Getenv("UMAMI_WEBSITE_ID"); id != "" && !nada.Rechaza(ctx, "visitas-web", os.Getenv("UMAMI_PUBLIC_URL"), "UMAMI_PUBLIC_URL") {
		if srv.Tracker = api.TrackerTag(os.Getenv("UMAMI_PUBLIC_URL"), id); srv.Tracker == "" {
			log.Warn("UMAMI_WEBSITE_ID is set but it is not a website id, or UMAMI_PUBLIC_URL is not an address: rendimiento's own visits are not counted")
		} else {
			srv.TrackerSite = id
		}
	}
	if u, ok := srv.Analytics.(*analytics.Umami); ok {
		srv.Environment.Config.Analytics = func(ctx context.Context) (bool, string) {
			sites, err := u.Websites(ctx)
			if errors.Is(err, analytics.ErrAuth) {
				return false, i18n.M("Umami refused rendimiento's user name or password (UMAMI_USERNAME, UMAMI_PASSWORD)")
			} else if err != nil {
				return false, i18n.M("cannot reach Umami: %s", err.Error())
			}
			return true, i18n.M("rendimiento can read %d Umami websites; each app's Visits tab shows the ones whose domain is the app's", len(sites))
		}
	}
	// With STATS_LISTEN, the stats are served only on that internal port
	// (not routed by the public ingress), never on the public listener.
	statsAddr := os.Getenv("STATS_LISTEN")
	srv.StatsInternalOnly = statsAddr != ""
	srv.Environment.Config.NotifyTo, srv.Environment.Config.NotifyReady = notifier.To, notifier.Enabled()
	log.Info("email notifications", "enabled", notifier.Enabled(), "to", notifier.To)
	srv.Environment.Config.AI = iaDelEntorno(srv.IA)
	// «What leaves here» (encargo 110): each thing the platform talks to, and
	// a test from a pod in the builds' namespace of what really gets out.
	gitImage := executor.GitImage
	if gitImage == "" {
		gitImage = "alpine/git:2.47.2"
	}
	entrada := externos.Entrada{ForjaAPI: gh.APIBase, ForjaWeb: gh.OAuthBase, Forjas: forjasDirecciones(st), Entradas: entradasDirecciones(st)}
	entrada.GitHubApp = func(context.Context) bool { return holder.Ready() == nil }
	entrada.IA = func(context.Context) (string, bool) {
		local, _ := srv.IA.LocalNow()
		return local, srv.IA.PlatformKeyNow() != ""
	}
	// Email and Cloudflare say what was set up, also when the mode «nothing
	// external» refused it (the row then says refused).
	entrada.Correo = notifier.Sender != nil || os.Getenv("RESEND_API_KEY") != ""
	entrada.DNS = func(ctx context.Context) string {
		if cfRechazado {
			return "cloudflare"
		}
		return dnsProvider.Describe(ctx).ID
	}
	entrada.SenalesURL, entrada.SenalesOff = env("SENALES_URL", senales.URL), env("SENALES", "on") == "off"
	entrada.Versiones, entrada.Archivo = env("GITHUB_API_URL", ""), os.Getenv("LOG_ARCHIVE_ENDPOINT")
	entrada.Telemetria, entrada.Umami = os.Getenv("TELEMETRY_ENDPOINT"), os.Getenv("UMAMI_URL")
	entrada.Avisos = env("OSV_URL", "")
	if avisosEnCasa(avisos) {
		entrada.AvisosEnCasa, entrada.EspejoOSV = true, st.VolcadosOSV
		entrada.DiasOSV, _ = strconv.Atoi(os.Getenv("OSV_ESPEJO_DIAS"))
	}
	entrada.OpenBao = strings.TrimSpace(os.Getenv("OPENBAO_ADDR"))
	entrada.NadaExterno = nada.Activa()
	entrada.Espejos = mirrors
	srv.Externos = &externos.Externos{Lista: func(ctx context.Context) []externos.Dependencia { return externos.Lista(ctx, entrada, nil) },
		NadaExterno: nada.Activa()}
	srv.Externos.Probador = &externos.Probador{Kube: kube, Namespace: executor.Namespace, Imagen: gitImage, Excluir: executor.ExcludeNodes}
	// Log archive: finished runs' step logs move to S3-compatible storage (Garage here),
	// which deletes them after LOG_RETENTION_DAYS.
	var logArchive *logarchive.Archive
	var logBucket *logarchive.MinIO
	if endpoint := usar(ctx, nada, "archivo", os.Getenv("LOG_ARCHIVE_ENDPOINT"), "LOG_ARCHIVE_ENDPOINT"); endpoint != "" {
		days, err := strconv.Atoi(env("LOG_RETENTION_DAYS", "365"))
		if err != nil || days < 1 {
			return fmt.Errorf("LOG_RETENTION_DAYS must be a number of days, got %q", os.Getenv("LOG_RETENTION_DAYS"))
		}
		logBucket, err = logarchive.NewMinIO(endpoint, os.Getenv("LOG_ARCHIVE_ACCESS_KEY"), os.Getenv("LOG_ARCHIVE_SECRET_KEY"),
			env("LOG_ARCHIVE_BUCKET", "rendimiento-logs"), env("LOG_ARCHIVE_SECURE", "false") == "true")
		if err != nil {
			return fmt.Errorf("log archive: %w", err)
		}
		logArchive = &logarchive.Archive{Objects: logBucket, Store: st, Log: log.With("component", "logarchive"), RetentionDays: days}
		srv.Logs = logArchive
		// The bitácora's tips, signed with the images' key and kept in the
		// same bucket, outside the database (encargo 119).
		if p.Firmas != nil {
			srv.Anclas = &ancla.Anclador{Store: st, Objects: logBucket, Llave: p.Firmas.Llave, Log: log.With("component", "bitacora")}
		}
		srv.Environment.Config.LogArchive = func(ctx context.Context) (bool, string) {
			if ok, err := logBucket.Client.BucketExists(ctx, logBucket.Bucket); err != nil || !ok {
				if err == nil {
					err = fmt.Errorf("bucket %q does not exist", logBucket.Bucket)
				}
				return false, i18n.M("cannot reach the archive: %s", err.Error())
			}
			n, size, pending, err := st.ArchiveStats(ctx)
			if err != nil {
				return false, err.Error()
			}
			return true, i18n.M("%d step logs archived (%.1f MB of text) in %s/%s, %d waiting; kept %d days", n, float64(size)/1e6, endpoint, logBucket.Bucket, pending, days)
		}
	}

	umami, _ := srv.Analytics.(*analytics.Umami)
	// The keys that change on the Environment page, tested first and with
	// no restart: every process follows a change within 15 seconds.
	llavesCambian, recargador := llavesQueCambian(kube, st, ns, baseURL, renderOpts.ClusterIssuer, dnsProvider, notifier, srv.IA,
		logBucket, umami, log.With("component", "llaves"))
	llavesCambian.Fuera = fuera
	srv.Llaves = llavesCambian
	go recargador.Run(ctx)

	// Release verification: watch each new release, roll back a broken one.
	verifyWindow, err := time.ParseDuration(env("VERIFY_WINDOW", "5m"))
	if err != nil || (verifyWindow != 0 && verifyWindow < time.Minute) {
		return fmt.Errorf("VERIFY_WINDOW must be 0 (off) or a duration of at least 1m, got %q", os.Getenv("VERIFY_WINDOW"))
	}
	p.Verify = platform.VerifySettings{Window: verifyWindow, Check: checker.Check}
	p.Clientset = clientset
	p.OpenBao = bao
	if bao != nil {
		srv.Environment.Config.OpenBao = func(ctx context.Context) (string, string, error) {
			v, err := bao.Revisar(ctx)
			return v, bao.Config().Addr, err
		}
	}
	srv.Environment.Config.Namespace = ns
	srv.Environment.Config.Services = splitList(env("SERVICES", ""))
	srv.Environment.Config.Admision = os.Getenv("ADMISION_IMAGENES")
	srv.Environment.Config.NadaExterno = nada.Activa()
	srv.Environment.Config.Encabezados = renderOpts.Encabezados
	if mirrors.Alguno() {
		cliente := clienteDeEspejos(nada)
		srv.Environment.Config.Espejos = func(ctx context.Context) []espejos.Resultado { return mirrors.Comprobar(ctx, cliente) }
	}
	srv.Environment.Config.Bitacora = func(ctx context.Context) (map[int64]ancla.Estado, error) {
		orgs, err := st.OrgsConBitacora(ctx)
		if err != nil {
			return nil, err
		}
		out := make(map[int64]ancla.Estado, len(orgs))
		for _, org := range orgs {
			if out[org], err = srv.Anclas.Comprobar(ctx, st, org); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	srv.Environment.Config.Avisos = func(ctx context.Context, since time.Time) ([]string, error) {
		avisos, err := st.AvisosAdmision(ctx, since, 50)
		out := make([]string, 0, len(avisos))
		for _, a := range avisos {
			out = append(out, i18n.M("%s, in namespace %s (%s): %s", a.Imagen, a.Namespace, a.Objeto, a.Motivo))
		}
		return out, err
	}
	if srv.Update != nil {
		srv.Update.Also = slices.DeleteFunc(slices.Clone(srv.Environment.Config.Services), func(d string) bool { return d == srv.Update.Deployment })
	}
	// The settings tested before they change (Keys and settings): saved,
	// they win over the ConfigMap's at the next start, which follows.
	srv.Probados = ajustesProbados(kube, st, ns, executor, dnsProvider, settings, entorno, srv.Environment.Config.Services, dsn, log.With("component", "probados"))
	srv.Identidad = probados.LlaveDeIdentidad(dsn)
	// Renovate, the add-on sync, release verification and dynamic DNS run
	// on the control service; the other services ask it through the hub.
	if !runs("control") {
		renovateRunner.Remote, addonSyncer.Remote = p.Hub, p.Hub
		p.VerifyElsewhere = true
		srv.Environment.DDNS = func(ctx context.Context) dns.DDNSStatus {
			ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			var st dns.DDNSStatus
			_ = p.Hub.Ask(ctx, ddnsTopic, nil, &st)
			return st
		}
	}

	// The agents inside the platform (ROLE=agents): the diagnostician explains
	// every failed run, the estimator rates every new encargo, and the coding
	// agent does the encargos it is sent, through the AI gateway, within each
	// organization's caps. One process runs them at a time (a lock in Postgres).
	if runs("agents") {
		diag := &agentes.Diagnostician{Store: st, Model: srv.IA, Logs: srv.StepLogText, Changes: p.Repos(),
			Lang: env("NOTIFY_LANG", "en"), Log: log.With("component", "agents")}
		coder := &agentes.Coder{Store: st, Repos: p.Repos(), Model: srv.IA, Logs: srv.StepLogText, BaseURL: env("BASE_URL", "http://localhost:8080"),
			Lang: env("NOTIFY_LANG", "en"), Log: log.With("component", "agents")}
		coder.AlEntregar = p.PullsForDelivery
		coder.Fixes = fixes
		// The run tool (Ruta 178): a sandbox pod per encargo, hardened and with
		// its own network policy (pipeline.Sandboxes); CODER_SANDBOX_RUNTIME_CLASS
		// puts it under gVisor or Kata once a node has one.
		var sandboxes *pipeline.Sandboxes
		if sandboxOn {
			// CODER_SANDBOX_TIMEOUT: the most one command runs (15m);
			// CODER_SANDBOX_CACHE_SIZE: each app's sandbox cache (10Gi, "off").
			sandboxTimeout, err := time.ParseDuration(env("CODER_SANDBOX_TIMEOUT", "15m"))
			if err != nil || sandboxTimeout < time.Minute || sandboxTimeout > 2*time.Hour {
				return fmt.Errorf("CODER_SANDBOX_TIMEOUT must be a duration from 1m to 2h, got %q", os.Getenv("CODER_SANDBOX_TIMEOUT"))
			}
			sandboxes = &pipeline.Sandboxes{K: executor, Rest: cfg, Image: os.Getenv("CODER_SANDBOX_IMAGE"),
				RuntimeClass: os.Getenv("CODER_SANDBOX_RUNTIME_CLASS"), CPU: os.Getenv("CODER_SANDBOX_CPU"),
				Memory: os.Getenv("CODER_SANDBOX_MEMORY"), Disk: os.Getenv("CODER_SANDBOX_DISK"),
				CacheSize: os.Getenv("CODER_SANDBOX_CACHE_SIZE"), Timeout: sandboxTimeout, Log: log.With("component", "sandbox")}
			coder.Terminal = &agentes.Terminal{Sandbox: sandboxes, Store: st, Clone: p.ForClone, Timeout: sandboxTimeout}
		}
		// What its read-only tools see (its encargo's app only), and how it
		// runs again a run the cluster failed.
		coder.Plataforma, coder.PlatformApp, coder.RetryRun = st, os.Getenv("SELF_APP"), p.RetryRun
		coder.Infra = platform.AgentInfra{P: p} // infra_read, copies, effects (each by its permission)
		est := &agentes.Estimator{Store: st, Model: srv.IA, Lang: env("NOTIFY_LANG", "en"), Log: log.With("component", "agents"), SoloLocal: st.AppsSoloLocal}
		// Each dependency update's report, and the encargo that puts the app up to date (decision 191).
		alDia := &agentes.AlDia{Store: st, Model: srv.IA, Diag: diag, Est: est, OSV: avisos, Lang: env("NOTIFY_LANG", "en"),
			Log: log.With("component", "agents")}
		// The mirror of OSV at home reads the dumps people upload, and warns
		// when one is old (encargo 169).
		diasOSV, _ := strconv.Atoi(os.Getenv("OSV_ESPEJO_DIAS"))
		cargadorOSV := &osv.Cargador{Store: st, Dias: diasOSV, EnUso: avisosEnCasa(avisos), AlDia: cerrarVolcadoViejo(st, log),
			Log: log.With("component", "osv-espejo")}
		// Where comments are received (rendimiento.ai), the platform's AI
		// sorts each one and drafts its answer, for a person to send.
		var clas *agentes.Clasificador
		if srv.SenalesRecibir {
			clas = &agentes.Clasificador{Store: st, Model: srv.IA, BookURL: os.Getenv("BOOK_URL"), Log: log.With("component", "agents")}
		}
		// The explorer uses a pull request's copy when a person asks (Ruta 400).
		explorador := &agentes.Explorador{Store: st, Model: srv.IA, Log: log.With("component", "explorer"),
			Abrir: func(ctx context.Context, app *store.App, pull int, most time.Duration) (*agentes.CopiaAbierta, error) {
				n, err := p.AbrirNavegador(ctx, app, pull, most)
				if err != nil {
					return nil, err
				}
				return &agentes.CopiaAbierta{Browser: n, Run: n.Run, SHA: n.SHA, Cuentas: n.Secrets, Cerrar: n.Cerrar,
					Vigente: func(ctx context.Context) bool { return n.Vigente(ctx, app, pull) }}, nil
			}}
		// The agents run with their lock's context: if the lock is lost (its
		// connection dropped, encargo 70), they stop, and this process waits
		// for it again.
		correrAgentes := func(ctx context.Context) {
			log.Info("starting the agents: the diagnostician, the estimator and the coding agent")
			go est.Run(ctx)
			go coder.Run(ctx)
			go explorador.Run(ctx)
			if srv.Sembrador != nil {
				go srv.Sembrador.Run(ctx) // one process seeds and checks them
			}
			go alDia.Run(ctx)
			go cargadorOSV.Run(ctx)
			go importador.Run(ctx) // the packages of a version (encargo 122)
			// El Pregonero's summary of the day, by email, at the hours chosen
			// on the inbox (encargo 127).
			pregonTZ, err := time.LoadLocation(env("PUBLIC_STATS_TZ", "UTC"))
			if err != nil {
				pregonTZ = time.UTC
			}
			go (&agentes.DelDia{Pregonero: srv.Pregonero, Store: st, Notify: p.Notify, BaseURL: baseURL, TimeZone: pregonTZ,
				Log: log.With("component", "pregonero"),
				Bandeja: func(ctx context.Context) bandeja.Bandeja {
					apps, err := st.ListApps(ctx)
					if err != nil {
						return bandeja.Bandeja{}
					}
					return p.Bandeja(ctx, apps)
				}}).Run(ctx)
			// The cargos nobody handed over close after six hours without a call (Ruta 267).
			go (&ruta.Cerrador{Store: st, Log: log.With("component", "ruta")}).Run(ctx)
			if sandboxes != nil {
				go sandboxes.Janitor(ctx) // what an earlier process left, and the idle ones
			}
			if clas != nil {
				go clas.Run(ctx)
			}
			go srv.Vigia.Run(ctx) // the weekly review
			// The security agent: it reads the advisories and follows the fixes.
			go srv.Seguridad.Run(ctx)
			diag.Run(ctx)
		}
		go conCandado(ctx, log, "agents", st.LockAgents, correrAgentes)
	}

	if runs("api") {
		// What each app's page shows of its visits, read from Umami ahead
		// (nothing without Umami).
		go srv.WarmVisits(ctx)
	}
	handler := srv.Handler()
	if !runs("api") {
		// The control service and the worker serve only their health.
		health := http.NewServeMux()
		health.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok") })
		handler = health
	}
	httpSrv := &http.Server{Addr: env("LISTEN", ":8080"), Handler: handler, ReadHeaderTimeout: 10 * time.Second}

	errc := make(chan error, 4)
	go func() { errc <- mgr.Start(ctx) }()
	go func() {
		// The control service's work waits for the leader lease (immediate
		// without leader election, as in the worker and api roles).
		select {
		case <-mgr.Elected():
		case <-ctx.Done():
			errc <- nil
			return
		}
		if runs("control") {
			log.Info("starting the background loops")
			ddns()
			renovateRunner.Serve(ctx, p.Hub)
			addonSyncer.Serve(ctx, p.Hub)
			if d, ok := dnsProvider.(interface{ DDNSStatus() dns.DDNSStatus }); ok {
				p.Hub.Answer(ctx, ddnsTopic, func(context.Context, json.RawMessage) (any, error) { return d.DDNSStatus(), nil })
			}
			go p.ServeVerifications(ctx)
			if srv.RestoreDrills != nil {
				go srv.RestoreDrills.Run(ctx)
			}
			go srv.Senales.Run(ctx)
			go srv.Infra.Run(ctx)    // the infrastructure agent's hourly look
			go p.ProteccionLoop(ctx) // each app's default branch, once a day (encargo 141)
			// The answers to the comments its people wrote to the team (decision 145),
			// asked of rendimiento.ai: not in the mode «nothing external».
			if !senalesFuera {
				go srv.Senales.RecogerRespuestas(ctx, st)
			}
			if gh.Local(baseURL) {
				// No forja can send webhooks to this computer: ask them for new commits.
				go (&platform.Vigia{P: p, Every: pollEvery, Branches: p.Repos().Branches}).Run(ctx)
			}
			go renovateRunner.Loop(ctx)
			go addonSyncer.Loop(ctx)
			go p.GitMandaLoop(ctx) // apps whose configuration repository decides what runs (encargo 159)
			if prober != nil {
				go prober.Run(ctx)
			}
			if cleaner != nil {
				go cleaner.Run(ctx)
			}
			p.ResumeVerifications(ctx)
			if srv.Anclas != nil {
				go srv.Anclas.Run(ctx)
			}
			if logArchive != nil {
				go func() {
					if err := logBucket.EnsureRetention(ctx, logArchive.RetentionDays); err != nil {
						log.Warn("log archive: could not set the retention rule", "err", err)
					}
					logArchive.Run(ctx)
				}()
			}
		}
		if runs("worker") {
			// CI runs only in the process holding the queue's lock in
			// Postgres: another copy (an overlapping pod, the binary started
			// by hand) waits here instead of putting back in the queue, and
			// deleting the pods of, runs this one is still doing.
			// Its writes carry the lock's fencing token (encargo 70): if the
			// lock is lost, the work stops, and what it still tries to write
			// changes nothing the new owner does.
			conCandado(ctx, log, "run queue", st.LockQueue, func(ctx context.Context) {
				if requeued, failed, err := st.RequeueOrphans(ctx); err != nil {
					log.Error("could not recover interrupted runs", "err", err)
				} else if requeued+failed > 0 {
					log.Warn("recovered runs interrupted by the last restart", "requeued", requeued, "failed", failed)
				}
				if n, err := executor.Cleanup(ctx); err != nil {
					log.Warn("could not clean up old build pods", "err", err)
				} else if n > 0 {
					log.Info("removed build pods left by the previous process", "count", n)
				}
				log.Info("starting CI worker", "maxParallelSteps", parallel)
				go cachesCI.Run(ctx)
				p.Work(ctx)
			})
		}
		<-ctx.Done()
		errc <- nil
	}()
	// The cluster's admission of images (encargo 117): the API replicas
	// answer for the pods of apps' namespaces.
	var admSrv *http.Server
	if runs("api") {
		confiables := splitList(os.Getenv("ADMISION_IMAGENES_CONFIABLES"))
		for _, img := range renderOpts.Telemetry.Agents {
			confiables = append(confiables, img)
		}
		if admSrv = admisionDe(ctx, log, kube, ns, p, st, confiables); admSrv != nil {
			go func() {
				if err := admSrv.ListenAndServeTLS("", ""); !errors.Is(err, http.ErrServerClosed) {
					log.Warn("the admission webhook stopped", "err", err)
				}
			}()
		}
	}
	var statsSrv *http.Server
	if statsAddr != "" && runs("api") {
		statsSrv = &http.Server{Addr: statsAddr, Handler: srv.StatsHandler(), ReadHeaderTimeout: 10 * time.Second}
		go func() {
			log.Info("serving public stats internally", "addr", statsAddr)
			if err := statsSrv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
				errc <- err
			}
		}()
	}
	go func() {
		log.Info("listening", "addr", httpSrv.Addr, "baseURL", baseURL)
		if err := httpSrv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			errc <- err
		}
	}()

	select {
	case <-ctx.Done():
	case err := <-errc:
		if err != nil {
			stop()
			return err
		}
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if statsSrv != nil {
		_ = statsSrv.Shutdown(shutdown)
	}
	if admSrv != nil {
		_ = admSrv.Shutdown(shutdown)
	}
	return httpSrv.Shutdown(shutdown)
}

// tracesService is the traces service's receiver (TRACES_LISTEN) and keeper,
// from TRACE_SAMPLE, TRACE_SLOW and TRACE_RETENTION_DAYS.
func tracesService(st *store.Store, log *slog.Logger) (*http.Server, *traces.Keeper, error) {
	sample, err := strconv.ParseFloat(env("TRACE_SAMPLE", "0.1"), 64)
	if err != nil || sample < 0 || sample > 1 {
		return nil, nil, fmt.Errorf("TRACE_SAMPLE must be a share between 0 and 1, got %q", os.Getenv("TRACE_SAMPLE"))
	}
	slow, err := time.ParseDuration(env("TRACE_SLOW", "1s"))
	if err != nil || slow < 0 {
		return nil, nil, fmt.Errorf("TRACE_SLOW must be a duration such as 1s (0: off), got %q", os.Getenv("TRACE_SLOW"))
	}
	days, err := strconv.Atoi(env("TRACE_RETENTION_DAYS", "7"))
	if err != nil || days < 1 {
		return nil, nil, fmt.Errorf("TRACE_RETENTION_DAYS must be a number of days, got %q", os.Getenv("TRACE_RETENTION_DAYS"))
	}
	k := &traces.Keeper{Store: st, Log: log.With("component", "traces"), Sample: sample, Slow: slow, Retention: days}
	srv := &http.Server{Addr: env("TRACES_LISTEN", ":4318"), Handler: k.Handler(), ReadHeaderTimeout: 10 * time.Second}
	return srv, k, nil
}

// ddnsTopic is where the control service answers for dynamic DNS's status.
const ddnsTopic = "ddns/status"

// version is the release this program was built from (-ldflags "-X
// main.version=…": the tag in a release, the commit in the cluster's own
// build), sent in the señales de vida.
var version = "dev"

// enviadorDeSenales sends this installation's señales de vida: on unless
// SENALES=off; SENALES_EQUIPO=1 marks the team's own installations;
// SENALES_URL changes where they go (tests).
func enviadorDeSenales(st *store.Store, modo, motor string, log *slog.Logger) *senales.Enviador {
	return &senales.Enviador{Store: st, URL: env("SENALES_URL", senales.URL), Version: version, Modo: modo, Motor: motor,
		Equipo: env("SENALES_EQUIPO", "") == "1", Off: env("SENALES", "on") == "off", Log: log.With("component", "senales")}
}

// plataformaMCP is what the agents' platform tools (ruta.Plataforma) read
// and do: the store, plus logs (from the archive too) and the CI queue.
// produccionMCP is what the production tools do: agents ask the platform
// for a rollback, and read how their request stands.
type produccionMCP struct {
	*store.Store
	p *platform.Platform
}

func (m produccionMCP) PedirReversion(ctx context.Context, app *store.App, version int64, motivo string, k store.AgentKey) (store.Aprobacion, error) {
	return m.p.PedirReversion(ctx, app, version, motivo, k)
}

type plataformaMCP struct {
	*store.Store
	p   *platform.Platform
	srv *api.Server
}

// The MCP reads the runs' security reviews from the store (encargo 167).
var _ ruta.Revisor = plataformaMCP{}

func (m plataformaMCP) StepLog(ctx context.Context, runID int64, step string) (string, error) {
	return m.srv.StepLogText(ctx, runID, step)
}

func (m plataformaMCP) QueueRun(ctx context.Context, app *store.App, branch string) (*store.Run, error) {
	return m.p.QueueRun(ctx, app, branch, "", "agent")
}

func (m plataformaMCP) CancelRun(ctx context.Context, id int64) error { return m.p.CancelRun(ctx, id) }

func (m plataformaMCP) Mesa(ctx context.Context, a *store.App) (mesa.Board, error) {
	return m.p.Mesa(ctx, a)
}

func (m plataformaMCP) Libreta(ctx context.Context, a *store.App) (libreta.Libreta, error) {
	return m.p.Libreta(ctx, a)
}

// Choques waits a few seconds for the merges not worked out yet: an agent
// that reads again later gets the rest.
func (m plataformaMCP) Choques(ctx context.Context, a *store.App) (choques.Mapa, error) {
	return m.p.Choques(ctx, a, 10*time.Second)
}

// Atraso is how late an encargo's branch is (ruta.Atrasador).
func (m plataformaMCP) Atraso(ctx context.Context, a *store.App, encargo int64) string {
	t, ok := m.p.Atrasos(ctx, a)[encargo]
	if !ok {
		return ""
	}
	avance := a.DefaultBranch + " avanzó"
	if t.Behind != nil {
		avance = fmt.Sprintf("%s avanzó %d confirmaciones", a.DefaultBranch, *t.Behind)
	}
	return fmt.Sprintf("la rama %s lleva %d días y %s: tráigale %s y vuelva a probarla antes de seguir", t.Rama, t.Dias, avance, a.DefaultBranch)
}

// Vueltas are the numbers of the app's Merging section (ruta.Medidor,
// encargo 183).
func (m plataformaMCP) Vueltas(ctx context.Context, a *store.App) (vueltas.Medida, error) {
	return m.srv.VueltasDe(ctx, a)
}

func (m plataformaMCP) RetryRun(ctx context.Context, id int64) (*store.Run, error) {
	return m.p.RetryRun(ctx, id)
}

// Retenciones, Retener and LevantarRetencion are an app's retentions for
// the agents (ruta.Retenedor, encargo 143).
func (m plataformaMCP) Retenciones(ctx context.Context, appID int64, lifted bool) ([]store.Retencion, error) {
	return m.p.Retenciones(ctx, appID, lifted)
}

func (m plataformaMCP) Retener(ctx context.Context, app *store.App, r store.Retencion) (store.RetencionHecha, error) {
	return m.p.Retener(ctx, app, r)
}

func (m plataformaMCP) LevantarRetencion(ctx context.Context, app *store.App, id int64, who, why string) (store.RetencionHecha, error) {
	return m.p.LevantarRetencion(ctx, app, id, who, why)
}

// plataformaMCP holds what the agents do with retentions.
var _ ruta.Retenedor = plataformaMCP{}

// PedirPaso and ListaRama are the steps on request for the agents
// (ruta.Pedidor, encargo 173): paso_pedir.
func (m plataformaMCP) PedirPaso(ctx context.Context, runID int64, paso, por string) (*store.Run, error) {
	return m.p.PedirPaso(ctx, runID, paso, por)
}

func (m plataformaMCP) ListaRama(ctx context.Context, runID int64, por string) (bool, error) {
	return m.p.ListaRama(ctx, runID, por)
}

var _ ruta.Pedidor = plataformaMCP{}

// AmbientesDe is the app's environments before production, for app_estado
// (encargo 158).
func (m plataformaMCP) AmbientesDe(ctx context.Context, a *store.App) ([]ruta.AmbienteOut, error) {
	envs, err := m.p.Environments(ctx, a)
	if err != nil {
		return nil, err
	}
	out := make([]ruta.AmbienteOut, 0, len(envs))
	for _, e := range envs {
		o := ruta.AmbienteOut{Nombre: e.Ambiente, Estado: e.Estado, Mensaje: e.Mensaje, Siguiente: e.Next, Promovible: e.Promotable, URL: e.URL, Completo: e.Completo}
		for _, ps := range e.Pasos {
			nombre := ps.Clave
			switch {
			case ps.Clave == platform.PasoEjecucion:
				nombre = ps.Nombre
			case ps.Clave == platform.PasoPromover:
				nombre = "promover desde " + ps.Nombre
			}
			o.Pasos = append(o.Pasos, ruta.PasoOut{Paso: nombre, Estado: ps.Estado, Detalle: ps.Detail})
		}
		if v := e.Version; v != nil {
			at := v.CreatedAt
			o.Numero, o.Commit, o.Desde = v.Number, v.SHA, &at
		}
		out = append(out, o)
	}
	return out, nil
}

var _ ruta.Ambientador = plataformaMCP{}

// DesviosDe is what someone changed by hand in each of the app's
// environments, in Git manda mode, for app_estado (encargo 159).
func (m plataformaMCP) DesviosDe(ctx context.Context, a *store.App) map[string][]ruta.DesvioOut {
	out := map[string][]ruta.DesvioOut{}
	for amb, list := range m.p.Desvios(ctx, a) {
		for _, d := range list {
			out[amb] = append(out[amb], ruta.DesvioOut{Objeto: d.Objeto, Campo: d.Campo, Quien: d.Gestor, Git: d.Git, Corre: d.Corre})
		}
	}
	return out
}

var _ ruta.Desviador = plataformaMCP{}

// WaitRun wakes on the run's live events (from whichever process runs it)
// and checks the database every 20 seconds too, in case an event is lost.
func (m plataformaMCP) WaitRun(ctx context.Context, id int64) (*store.Run, error) {
	events, stop := m.p.Hub.Subscribe(platform.RunTopic(id))
	defer stop()
	check := time.NewTicker(20 * time.Second)
	defer check.Stop()
	for {
		r, err := m.GetRun(ctx, id)
		if err != nil {
			return nil, err
		}
		switch r.Status {
		case store.RunSucceeded, store.RunFailed, store.RunCancelled:
			return r, nil
		}
		// Log lines and steps mean the run goes on: wait for a change to the
		// run itself.
		for waiting := true; waiting; {
			select {
			case <-ctx.Done():
				return r, ctx.Err()
			case e := <-events:
				waiting = e.Type != "run"
			case <-check.C:
				waiting = false
			}
		}
	}
}

// ptr returns a pointer to a copy of v.
func ptr[T any](v T) *T { return &v }

// splitList splits a comma- or space-separated setting.
func splitList(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' })
}

// busyRuns counts the builds queued or running, for the registry cleanup.
type busyRuns struct{ st *store.Store }

func (b busyRuns) BusyRuns(ctx context.Context) (int, error) {
	runs, err := b.st.ActiveRuns(ctx, 1)
	return len(runs), err
}

// entradasDirecciones are the addresses of the OIDC providers and
// directories organizations sign in with (internal/api/sso.go).
func entradasDirecciones(st *store.Store) func(context.Context) []string {
	return func(ctx context.Context) []string {
		var out []string
		if list, err := st.SSOConnections(ctx, 0); err == nil {
			for _, c := range list {
				if a := api.SSOAddress(c); a != "" {
					out = append(out, a)
				}
			}
		}
		return out
	}
}

// forjasDirecciones are the addresses of the GitLabs, Bitbucket
// workspaces and Forgejos connected, for «What leaves here».
func forjasDirecciones(st *store.Store) func(context.Context) []string {
	return func(ctx context.Context) []string {
		var out []string
		if list, err := st.GitLabConnections(ctx); err == nil {
			for _, c := range list {
				if c.Username != "" {
					out = append(out, cmp.Or(c.BaseURL, "https://gitlab.com"))
				}
			}
		}
		if list, err := st.ForgejoConnections(ctx); err == nil {
			for _, c := range list {
				if c.Username != "" {
					out = append(out, c.BaseURL)
				}
			}
		}
		if list, err := st.BitbucketConnections(ctx); err == nil {
			for _, c := range list {
				if c.Username != "" {
					out = append(out, "https://api.bitbucket.org")
					break
				}
			}
		}
		return out
	}
}
