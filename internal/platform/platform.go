// Package platform is the orchestration core: it turns GitHub events into
// CI runs, successful default-branch runs into releases, and releases into
// App objects that the controller deploys.
package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/internal/arreglos"
	"github.com/rendimiento-ai/rendimiento/internal/destino"
	"github.com/rendimiento-ai/rendimiento/internal/detect"
	"github.com/rendimiento-ai/rendimiento/internal/events"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/generate"
	"k8s.io/client-go/kubernetes"

	"github.com/rendimiento-ai/rendimiento/internal/notify"
	"github.com/rendimiento-ai/rendimiento/internal/openbao"
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/procedencia"
	"github.com/rendimiento-ai/rendimiento/internal/render"
	"github.com/rendimiento-ai/rendimiento/internal/revision"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
)

// Config is the platform's cluster-level settings.
type Config struct {
	// InternalGitOrigins maps app IDs to read-only clone URLs for internal publications.
	InternalGitOrigins map[int64]string
	// InternalGitRepositories maps pilot app IDs to server-owned bare repositories.
	InternalGitRepositories map[int64]string
	Registry                string // registry.example.lan:5000
	BaseURL                 string // public URL of the UI, for check-run links
	Zone                    string // default DNS zone for generated domains
	// Railpack means build pods can build services that have no Dockerfile.
	Railpack bool
	// OrgQuota is the most an organization other than the platform's may
	// ask the cluster for (ORG_QUOTA_CPU, ORG_QUOTA_MEMORY; zero: no limit).
	OrgQuota OrgQuota
	// Encabezados says the platform puts its security headers on apps'
	// addresses (ENCABEZADOS_INGRESS): the review of a running copy then
	// expects them there.
	Encabezados bool
}

// Platform connects GitHub, the store, CI and the cluster: webhooks become runs, runs become
// releases, releases become App objects.
type Platform struct {
	Store *store.Store
	Kube  client.Client
	// Forja is GitHub's, where most apps' code lives; Forjas has the other
	// forjas by name ("gitlab"). repos picks an app's.
	Forja     forja.Repos
	Forjas    map[string]forja.Repos
	Runner    *pipeline.Runner
	Generator generate.Generator
	Hub       *events.Hub
	Config    Config
	Log       *slog.Logger
	// Firmas signs what the platform builds and releases (encargo 117);
	// nil signs nothing.
	Firmas *procedencia.Firmante

	// RevisarCopia reviews a branch's running copy from outside
	// (revision.RevisarViva); nil reviews none.
	RevisarCopia func(context.Context, revision.EntradaViva) revision.Revision

	caminos  caminosCache
	abiertas abiertasCache
	// branchPullsCache keeps what GitHub said of each app's pull requests,
	// for the kinds of branch on the Runs tab.
	branchPullsCache branchPullsCache
	// abriendo lets one pull request at a time get its first copy
	// (OpenedPreview): opening it here also brings the forja's event.
	abriendo sync.Mutex
	// lugares lets one at a time decide which copies are awake
	// (copias_fila.go).
	lugares sync.Mutex
	// juntando lets one at a time join branches to be tried together
	// (juntas.go).
	juntando sync.Mutex
	// historiales keeps each app's steps' history (olfato.go, Peldaños 3).
	historiales historiales
	// mesaInMain keeps whether each branch commit the work board asked
	// about is in its app's default branch.
	mesaInMain inMainCache
	// mesaCounts keeps how many lines of each app's board wait for a
	// person, for the home page (MesaWaiting).
	mesaCounts mesaCountCache
	// choques keeps the heads of the branches of each app's ready encargos
	// and works out which of them conflict (choques_listos.go).
	choques choquesState
	// especula keeps the candidates of the integration queue that could not
	// be made on top of the ones ahead (cola_especula.go).
	especula especulaState
	// bandeja keeps what the inbox «Para integrar» read of each commit
	// (bandeja.go).
	bandeja bandejaCache
	// velocidad keeps the measurements of copies from disturbing each other
	// (velocidad.go).
	velocidad velocidadState
	datos     datosCopias
	// Verify configures release verification and automatic rollback.
	Verify VerifySettings
	// VerifyElsewhere, in a process that does not watch releases (the CI
	// worker and the API in their own services), hands verifications to the
	// control service through the hub (see ServeVerifications).
	VerifyElsewhere bool
	// Notify emails failed runs and rolled-back releases (nil: no email).
	Notify *notify.Notifier
	// Destino is where releases run (nil: the cluster, through Kube).
	Destino destino.Destino
	// Direccion replaces where a task answers inside the cluster (tests;
	// nil: the destination says it).
	Direccion func(ctx context.Context, app, task string, release int64, port int) (string, error)
	// OpenBao is where the apps' secrets come from in the cluster, when the
	// installation keeps them there (OPENBAO_ADDR, encargo 175; nil: off).
	OpenBao *openbao.Fuente
	// Copias is where pull requests' copies run (nil: the cluster, through
	// Kube; none without it).
	Copias Copias
	// Ambientes is where the environments before production run (nil:
	// beside the copies, or in the cluster through Kube; encargo 158).
	Ambientes Ambientes
	// Servidores runs the environments whose spec names a server of one's
	// own, over SSH (encargo 163; nil: there are no servers, which needs
	// the sealed store of secrets).
	Servidores *destino.Servidores
	// PreviewEvery is how often copies are swept and caught up (0: every
	// 10 minutes).
	PreviewEvery time.Duration
	// Clientset runs deploy tasks in the cluster (Jobs in app namespaces) and
	// reads their logs.
	Clientset kubernetes.Interface
	// Caches deletes the cache volumes of an app's tests (nil: none).
	Caches interface {
		DeleteCaches(ctx context.Context, app string) error
	}
	// Workers is how many runs go at once (default 1); the Runner's limit on
	// steps still holds across all of them. PerApp is how many of them may be
	// of one app (default 1): an app's deploying runs still go one at a time,
	// in order, and so do the runs of one branch, but its other branches
	// need not wait.
	Workers int
	PerApp  int
	// Capacity is what the Environment page sets now, overriding Workers
	// and PerApp (nil, or a zero: keep them). Up to MaxWorkers run at once.
	Capacity func() (workers, perApp int)
	// EsperanNodo is how many steps have waited for a node for at least that
	// long (nil: none known). While any does, the integration queue prepares
	// no more candidates than the first (cola_especula.go).
	EsperanNodo func(desde time.Duration) int

	// Sintaxis merges a file by its syntax, for the conflicts of the
	// integration queue (sintaxis.go; nil: that method is skipped).
	Sintaxis MezclaSintaxis
	// LiveQuota is the organizations' quota now, as the Environment page
	// may set it (nil: Config.OrgQuota).
	LiveQuota func() OrgQuota
	// Fixes runs the apps' declared fixes: a Renovate branch whose run
	// failed on a stale lockfile gets its recipe by itself (nil: never).
	Fixes *arreglos.Service
	// ImagenBase says whether a base image was published for an
	// architecture (imagen.Lector.Tiene; imagen_base.go): a build whose base
	// lacks the cluster's waits for it instead of failing half way. nil: it
	// is not asked, and builds start as they are.
	ImagenBase func(ctx context.Context, image, arch string) (bool, error)
	// BaseEvery is how often the images runs wait for are asked about again
	// (0: every 30 minutes).
	BaseEvery time.Duration
	// OSV answers the security review's questions about dependencies
	// (encargo 167; nil: «nothing external», and the review says it did
	// not look at them).
	OSV revision.Consultor

	claimMu sync.Mutex
	going   map[int64]*appGoing // apps with runs going

	mu        sync.Mutex
	cancels   map[int64]context.CancelFunc      // running run → cancel
	vivas     map[int64]*store.Run              // running run → the run
	cortes    map[int64]bool                    // runs sleep cut: repeated on waking, never failed
	verifying map[int64]context.CancelCauseFunc // app → its running verification

	// dormido: rendimiento sleeps on a computer (Sueno), and no run is
	// claimed until it wakes.
	dormido atomic.Bool

	// timbre wakes the idle workers when a run is queued or ends (see
	// despertar.go); reclamar replaces the queue's claim in tests.
	timbre     chan struct{}
	timbreOnce sync.Once
	reclamar   func(context.Context, store.Busy) (*store.Run, error)
}

// ---- onboarding ----

// Proposal is what the wizard shows before anything is written anywhere.
type Proposal struct {
	Repo          string            `json:"repo"`
	DefaultBranch string            `json:"defaultBranch"`
	Detected      []detect.Result   `json:"detected"`
	Spec          spec.Spec         `json:"spec"`
	Files         map[string]string `json:"files"`
	// Existing is true when the repo already has rendimiento.yaml (its content is used).
	Existing bool `json:"existing"`
	// Migration is set when the app's namespace already exists: the app is
	// running some other way (ArgoCD, kubectl) and can be adopted.
	Migration *Migration `json:"migration,omitempty"`
	// SuggestedName is the namespace already serving the spec's hosts when it
	// differs from the repo name (e.g. repo wellbeingportal.app → "wellness").
	SuggestedName string `json:"suggestedName,omitempty"`
	// Railpack is true when services without a Dockerfile can be built
	// straight from source; the generated Dockerfiles are then optional.
	Railpack bool `json:"railpack"`
}

// Migration describes what is running in a namespace rendimiento would adopt.
type Migration struct {
	Namespace   string   `json:"namespace"`
	Managed     bool     `json:"managed"`               // already a rendimiento app
	ArgoCD      string   `json:"argocd,omitempty"`      // Argo Application tracking it, if any
	Deployments []string `json:"deployments,omitempty"` // name (image)
	Hosts       []string `json:"hosts,omitempty"`
	Secrets     []string `json:"secrets,omitempty"`
}

// namespaceServing returns the namespace of an ingress not managed by
// rendimiento that serves one of the spec's hosts, or "".
func (p *Platform) namespaceServing(ctx context.Context, sp spec.Spec) (string, error) {
	hosts := map[string]bool{}
	for _, svc := range sp.Services {
		for _, h := range svc.Hosts() {
			hosts[h] = true
		}
	}
	if len(hosts) == 0 || p.Kube == nil { // without a cluster, nothing runs to adopt
		return "", nil
	}
	var ings networkingv1.IngressList
	if err := p.Kube.List(ctx, &ings); err != nil {
		return "", err
	}
	for _, ing := range ings.Items {
		if ing.Labels[render.LabelManagedBy] == render.ManagedBy {
			continue
		}
		for _, r := range ing.Spec.Rules {
			if hosts[r.Host] {
				return ing.Namespace, nil
			}
		}
	}
	return "", nil
}

// argoApp returns the ArgoCD Application tracking an object: the
// tracking-id annotation (Argo CD 2.x annotation mode and 3.x default) or
// the legacy instance label.
func argoApp(m metav1.ObjectMeta) string {
	if id := m.Annotations["argocd.argoproj.io/tracking-id"]; id != "" {
		app, _, _ := strings.Cut(id, ":")
		return app
	}
	return m.Labels["app.kubernetes.io/instance"]
}

// InspectNamespace reports what already runs in ns (nil if it does not
// exist), so the wizard can offer a migration for any app name.
func (p *Platform) InspectNamespace(ctx context.Context, ns string) (*Migration, error) {
	return p.inspectNamespace(ctx, ns)
}

// inspectNamespace reports what already runs in ns, or nil if it does not exist.
func (p *Platform) inspectNamespace(ctx context.Context, ns string) (*Migration, error) {
	if p.Kube == nil {
		return nil, nil
	}
	var n corev1.Namespace
	if err := p.Kube.Get(ctx, client.ObjectKey{Name: ns}, &n); apierrors.IsNotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	m := &Migration{Namespace: ns, Managed: n.Labels[render.LabelManagedBy] == render.ManagedBy}
	var deps appsv1.DeploymentList
	if err := p.Kube.List(ctx, &deps, client.InNamespace(ns)); err != nil {
		return nil, err
	}
	for _, d := range deps.Items {
		img := ""
		if cs := d.Spec.Template.Spec.Containers; len(cs) > 0 {
			img = cs[0].Image
		}
		m.Deployments = append(m.Deployments, fmt.Sprintf("%s (%s)", d.Name, img))
		if m.ArgoCD == "" {
			m.ArgoCD = argoApp(d.ObjectMeta)
		}
	}
	var ings networkingv1.IngressList
	if err := p.Kube.List(ctx, &ings, client.InNamespace(ns)); err != nil {
		return nil, err
	}
	for _, ing := range ings.Items {
		for _, r := range ing.Spec.Rules {
			m.Hosts = append(m.Hosts, r.Host)
		}
		if m.ArgoCD == "" {
			m.ArgoCD = argoApp(ing.ObjectMeta)
		}
	}
	var secs corev1.SecretList
	if err := p.Kube.List(ctx, &secs, client.InNamespace(ns)); err != nil {
		return nil, err
	}
	for _, s := range secs.Items {
		if s.Type == corev1.SecretTypeOpaque {
			m.Secrets = append(m.Secrets, s.Name)
		}
	}
	return m, nil
}

// Propose inspects a repo and proposes how to deploy it: its rendimiento.yaml if it has one,
// otherwise a generated one, plus what is already running in the namespace it would use.
func (p *Platform) Propose(ctx context.Context, forjaName string, installation int64, repo, branch string) (*Proposal, error) {
	fsys, err := p.repos(&store.App{Forja: forjaName}).RepoFS(ctx, installation, repo, branch)
	if err != nil {
		return nil, err
	}
	results, err := detect.Detect(fsys)
	if err != nil {
		return nil, err
	}
	if results == nil {
		// A repo with no code, only rendimiento.yaml and ready-made images:
		// an empty list, not null, for the wizard.
		results = []detect.Result{}
	}
	prop := &Proposal{Repo: repo, DefaultBranch: branch, Detected: results, Files: map[string]string{}, Railpack: p.Config.Railpack}
	if raw, err := fs.ReadFile(fsys, spec.FileName); err == nil {
		s, err := spec.Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("the repo's %s is invalid: %w", spec.FileName, err)
		}
		prop.Spec, prop.Existing = *s, true
	}
	name := repo[strings.LastIndex(repo, "/")+1:]
	if prop.Migration, err = p.inspectNamespace(ctx, generate.Slug(name)); err != nil {
		return nil, err
	}
	if prop.Migration == nil && prop.Existing {
		// The repo's hosts may already be served from a namespace named
		// differently from the repo: suggest migrating that one.
		if ns, err := p.namespaceServing(ctx, prop.Spec); err == nil && ns != "" {
			if prop.Migration, err = p.inspectNamespace(ctx, ns); err != nil {
				return nil, err
			}
			prop.SuggestedName = ns
		}
	}
	if prop.Existing {
		return prop, nil
	}
	plan, err := p.Generator.Generate(ctx, generate.Input{RepoName: name, Zone: p.Config.Zone, FS: fsys, Results: results})
	if err != nil {
		return nil, err
	}
	prop.Spec, prop.Files = plan.Spec, plan.Files
	return prop, nil
}

// OnboardRequest is what the New app wizard submits.
type OnboardRequest struct {
	// Forja is where the repository is: "github" (or empty), "gitlab" or "bitbucket".
	Forja         string            `json:"forja,omitempty"`
	Installation  int64             `json:"installation"`
	Repo          string            `json:"repo"`
	DefaultBranch string            `json:"defaultBranch"`
	Name          string            `json:"name"`
	Spec          spec.Spec         `json:"spec"`
	Files         map[string]string `json:"files"` // generated files the user kept
	// Adopt migrates an app already running in the namespace (see Migration).
	Adopt bool `json:"adopt"`
	// OrgID is the organization the app belongs to (set by the API from the
	// person's current organization, never by the request).
	OrgID int64 `json:"-"`
}

// OnboardResult is the created app and either the onboarding PR or the first run.
type OnboardResult struct {
	App *store.App    `json:"app"`
	PR  *forja.Opened `json:"pr,omitempty"`
	Run *store.Run    `json:"run,omitempty"`
}

// Onboard registers the app, creates its App object (waiting for a build)
// and either opens the onboarding PR or, if the repo already carries a
// rendimiento.yaml, queues the first build right away.
func (p *Platform) Onboard(ctx context.Context, req OnboardRequest, existing bool) (*OnboardResult, error) {
	app, err := p.Register(ctx, req)
	if err != nil {
		return nil, err
	}
	req.Spec = app.Spec
	res := &OnboardResult{App: app}
	if existing {
		run, err := p.QueueRun(ctx, app, req.DefaultBranch, "", "manual")
		if err != nil {
			return nil, err
		}
		res.Run = run
		return res, nil
	}
	raw, err := req.Spec.Marshal()
	if err != nil {
		return nil, err
	}
	files := map[string]string{spec.FileName: "# Generated by rendimiento.ai — edit freely; changes deploy on merge.\n" + string(raw)}
	for path, content := range req.Files {
		files[path] = content
	}
	body := fmt.Sprintf("This PR connects **%s** to rendimiento.ai.\n\nMerging it builds the app and deploys it to:\n", req.Repo)
	for _, s := range req.Spec.Services {
		if s.Domain != "" {
			body += fmt.Sprintf("- `%s` → https://%s\n", s.Name, s.Domain)
		}
	}
	body += "\nThe build runs on this PR first, so you can see it pass before merging."
	pr, err := p.repos(app).OpenPR(ctx, req.Installation, req.Repo, req.DefaultBranch, "rendimiento/onboard", "Deploy with rendimiento.ai", body, files)
	if err != nil {
		return nil, fmt.Errorf("app registered, but opening the PR failed: %w", err)
	}
	res.PR = pr
	return res, nil
}

// Register records the app and creates its App object, which waits for a
// first build; the next push with a rendimiento.yaml builds it.
func (p *Platform) Register(ctx context.Context, req OnboardRequest) (*store.App, error) {
	req.Spec.Default()
	if err := req.Spec.Validate(); err != nil {
		return nil, err
	}
	if req.Adopt && req.OrgID != 0 && req.OrgID != store.DefaultOrg {
		// Its name carries the organization's address, so the namespace it
		// would take over is never the one that was found running.
		return nil, errors.New("migrating an app that already runs in the cluster is for the platform's organization")
	}
	name, err := p.nameInOrg(ctx, req.OrgID, req.Name)
	if err != nil {
		return nil, err
	}
	req.Name = name
	if err := p.allowedInOrg(ctx, req.OrgID, 0, req.Spec); err != nil {
		return nil, err
	}
	app := &store.App{Name: req.Name, Repo: req.Repo, InstallationID: req.Installation, DefaultBranch: req.DefaultBranch, Spec: req.Spec, OrgID: req.OrgID, Forja: req.Forja}
	if err := p.Store.CreateApp(ctx, app); err != nil {
		if store.IsUniqueViolation(err) {
			return nil, fmt.Errorf("an app named %q already exists", req.Name)
		}
		return nil, err
	}
	if err := p.Target().Crear(ctx, app, req.Adopt); err != nil {
		_ = p.Store.DeleteApp(ctx, app.ID)
		return nil, err
	}
	// How its branch is protected, so the app's page says what is missing
	// from the start (encargo 141).
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		_, _ = p.RevisarProteccion(ctx, app)
	}()
	return app, nil
}

// maxAppName is the longest an app's name can be: it is its namespace.
const maxAppName = 63

// nameInOrg is the name an app gets in its organization. The name is also
// the app's namespace and its address in rendimiento, so it is one across
// the installation: an app of the platform's organization keeps the name as
// given, and any other organization's app carries the organization's
// address in front ("tienda" in "otra" is "otra-tienda"). Two organizations
// can then both have a "tienda", and neither learns what the other has. The
// platform's organization may not use another's prefix.
func (p *Platform) nameInOrg(ctx context.Context, orgID int64, name string) (string, error) {
	name = generate.Slug(name)
	if orgID == 0 || orgID == store.DefaultOrg {
		orgs, err := p.Store.AllOrgs(ctx)
		if err != nil {
			return "", err
		}
		for _, o := range orgs {
			if o.ID != store.DefaultOrg && strings.HasPrefix(name, o.Slug+"-") {
				return "", fmt.Errorf("names starting with %q are for the apps of the organization %s; pick another name", o.Slug+"-", o.Name)
			}
		}
		return name, nil
	}
	org, err := p.Store.GetOrg(ctx, orgID)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(name, org.Slug+"-") {
		name = org.Slug + "-" + name
	}
	if len(name) > maxAppName {
		return "", fmt.Errorf("the name %q is too long: with the organization's address in front it has %d characters, and %d is the most", name, len(name), maxAppName)
	}
	return name, nil
}

// DeleteApp removes the app from its destination (in Kubernetes, the
// namespace and DNS go with the App object) and the app's records.
func (p *Platform) DeleteApp(ctx context.Context, app *store.App) error {
	if err := p.deleteEnvironments(ctx, app); err != nil {
		return err
	}
	if err := p.Target().Quitar(ctx, app.Name); err != nil {
		return err
	}
	if p.Caches != nil {
		if err := p.Caches.DeleteCaches(ctx, app.Name); err != nil {
			p.Log.Warn("could not delete the app's test caches", "app", app.Name, "err", err)
		}
	}
	return p.Store.DeleteApp(ctx, app.ID)
}

// Impact describes what deleting an app would destroy.
type Impact = destino.Impacto

// DeleteImpact lists what deleting an app would remove (namespace, volumes, secrets), shown before
// deleting.
func (p *Platform) DeleteImpact(ctx context.Context, app *store.App) (*Impact, error) {
	return p.Target().Impacto(ctx, app.Name)
}

// DisconnectApp stops managing an app but leaves everything running where
// it is (in Kubernetes, its objects lose rendimiento's ownership and labels,
// and DNS records stay), and removes the app and its history. It is the
// reverse of a migration: the app can be migrated back later, or managed
// some other way.
func (p *Platform) DisconnectApp(ctx context.Context, app *store.App) error {
	if err := p.Target().Desconectar(ctx, app.Name); err != nil {
		return err
	}
	p.Log.Info("app disconnected; its workloads keep running unmanaged", "app", app.Name)
	return p.Store.DeleteApp(ctx, app.ID)
}

// ---- webhooks ----

// PushEvent is a push to a branch, as the forja told it.
type PushEvent = forja.Push

// SaysSkipCI reports whether a commit message asks for no run, the way
// GitHub Actions reads it: [skip ci], [ci skip] or [no ci], in any case.
func SaysSkipCI(message string) bool { return forja.SaysSkipCI(message) }

// HandlePush queues a run for every app deployed from the repo. Pushes to
// the app's default branch deploy; other branches only build, and not
// when there is nothing new to learn: a commit the default branch already
// ran (a branch just made from it), or one whose message says [skip ci].
func (p *Platform) HandlePush(ctx context.Context, e PushEvent) ([]*store.Run, error) {
	if e.Deleted || e.SHA == "" || strings.Trim(e.SHA, "0") == "" {
		return nil, nil
	}
	apps, err := p.Store.AppsForRepo(ctx, e.Repo)
	if err != nil {
		return nil, err
	}
	var runs []*store.Run
	for _, app := range apps {
		if e.Branch != app.DefaultBranch && forja.ReservedIntegrationBranch(e.Branch) {
			continue
		}
		p.linkRutaTrailers(ctx, app, e) // even when the push is not run
		p.choquesPushed(ctx, app, e.Branch)
		event := "push"
		if e.Branch != app.DefaultBranch {
			event = "branch"
			if e.SkipCI {
				p.Log.Info("push not run: its commit says [skip ci]", "app", app.Name, "branch", e.Branch, "sha", shortSHA(e.SHA))
				continue
			}
			if tried, err := p.Store.TriedOn(ctx, app.ID, app.DefaultBranch, e.SHA); err == nil && tried {
				p.Log.Info("push not run: the default branch already ran this commit", "app", app.Name, "branch", e.Branch, "sha", shortSHA(e.SHA))
				continue
			}
			// rendimiento queued it itself (a merge it resolved), or GitHub
			// sent the push twice.
			if tried, err := p.Store.TriedOn(ctx, app.ID, e.Branch, e.SHA); err == nil && tried {
				continue
			}
		}
		run, err := p.QueueRun(ctx, app, e.Branch, e.SHA, event)
		if err != nil {
			p.Log.Warn("could not queue run", "app", app.Name, "err", err)
			continue
		}
		if run != nil {
			runs = append(runs, run)
		}
	}
	return runs, nil
}

// QueueRun reads rendimiento.yaml at the commit, plans the steps and queues
// the run. An empty sha means "the branch head" (manual runs).
func (p *Platform) QueueRun(ctx context.Context, app *store.App, branch, sha, event string) (*store.Run, error) {
	if forja.ReservedIntegrationBranch(branch) || event == store.IntegrationCandidateEvent || event == store.JuntasEvent {
		return nil, fmt.Errorf("reserved integration candidate branch")
	}
	var headErr error // why the branch head could not be read, for a manual run's answer
	if sha == "" {
		// Manual runs build the branch head: pin it to a commit so the image,
		// the GitHub check and change detection all refer to a real SHA.
		head, err := p.repos(app).BranchSHA(ctx, app.InstallationID, app.Repo, branch)
		if err == nil {
			sha = head
		}
		headErr = err
	}
	ref := sha
	if ref == "" {
		ref = branch
	}
	raw, err := p.repos(app).FileAt(ctx, app.InstallationID, app.Repo, spec.FileName, ref)
	if forja.IsNotFound(err) {
		if event == "manual" || event == "agent" {
			// A branch that is gone (merged and deleted, say) has no file
			// either: say so, not that the onboarding is missing.
			if headErr != nil {
				return nil, fmt.Errorf("the branch %s was not found in the repository (merged and deleted, or never pushed): %s", branch, forja.Says(headErr))
			}
			return nil, fmt.Errorf("%s is not on %s yet; merge the onboarding PR first", spec.FileName, branch)
		}
		return nil, nil // repo not onboarded on this branch; ignore
	}
	if err != nil {
		return nil, err
	}
	sp, err := spec.Parse(raw)
	if err == nil {
		err = p.allowedInOrg(ctx, app.OrgID, app.ID, *sp) // what the organization's apps may not be
	}
	if err != nil {
		err = fmt.Errorf("%s at %s: %w", spec.FileName, shortSHA(ref), err)
		if sha == "" {
			return nil, err // no commit to record the failure against
		}
		return p.rejectRun(ctx, app, branch, sha, event, err)
	}
	if sha == "" {
		sha = branch
	} else {
		// A good rendimiento.yaml on this branch fixes any earlier rejection.
		if _, err := p.Store.ResolveProblems(ctx, store.ProblemMatch{Message: msgSpecRejected, App: app.Name, Attr: "branch=" + branch},
			"fixed by "+shortSHA(sha)); err != nil {
			p.Log.Warn("could not resolve problems", "app", app.Name, "err", err)
		}
	}
	if err := p.Store.CancelQueued(ctx, app.ID, branch); err != nil {
		return nil, err
	}
	deploy := branch == app.DefaultBranch
	if deploy {
		if err := p.Store.UpdateAppSpec(ctx, app.ID, *sp); err != nil {
			return nil, err
		}
		app.Spec = *sp
	}
	run := &store.Run{AppID: app.ID, SHA: sha, Branch: branch, Event: event, Deploy: deploy}
	if err := p.Store.CreateRun(ctx, run, pipeline.Plan(app.Name, p.Config.Registry, *sp)); err != nil {
		return nil, err
	}
	p.despertar()
	p.Hub.Publish(appTopic(app.Name), events.Event{Type: "run", Data: run})
	return run, nil
}

// msgSpecRejected is the problem a rejected rendimiento.yaml records; the
// next push accepted on the same branch resolves it.
const msgSpecRejected = "rendimiento.yaml rejected; the push was not built"

// rejectRun records a push whose rendimiento.yaml is invalid as a failed
// run, so it shows where pushes are looked for: on the app page, as a red
// check on the commit in GitHub and, for the default branch, in an email.
// Nothing was built or released.
func (p *Platform) rejectRun(ctx context.Context, app *store.App, branch, sha, event string, cause error) (*store.Run, error) {
	run := &store.Run{AppID: app.ID, SHA: sha, Branch: branch, Event: event, Deploy: branch == app.DefaultBranch}
	if err := p.Store.CreateRejectedRun(ctx, run, cause.Error()); err != nil {
		return nil, err
	}
	p.Log.Warn(msgSpecRejected, "app", app.Name, "run", run.ID, "branch", branch, "err", cause)
	p.Hub.Publish(appTopic(app.Name), events.Event{Type: "run", Data: run})
	p.finishCheck(ctx, app, run, p.startCheck(ctx, app, run), store.RunFailed, cause.Error())
	if run.Deploy {
		p.Notify.Notify(notify.Message{
			Tone: notify.Critical, Key: fmt.Sprintf("spec:%s:%s", app.Name, sha), Group: notify.GroupBuild,
			Subject: M("✗ %s: rendimiento.yaml has an error", app.Name),
			Title:   M("The push was not deployed"),
			Summary: M("rendimiento.yaml on %s has an error, so nothing was built or released; the app keeps running its current release. Fix the file and push again.", branch),
			Facts: []notify.Fact{
				{Label: M("App"), Value: app.Name},
				{Label: M("Commit"), Value: M("%s on %s", shortSHA(sha), branch)},
				{Label: M("Run"), Value: fmt.Sprintf("#%d", run.ID)},
			},
			Details:   cause.Error(),
			ActionURL: fmt.Sprintf("%s/apps/%s/runs/%d", p.Config.BaseURL, app.Name, run.ID), ActionLabel: M("Open the run"),
		})
	}
	return run, nil
}

// ---- worker ----

// Work claims queued runs until ctx ends. Several workers may run; the
// pipeline Runner enforces the global step concurrency limit.
func (p *Platform) Work(ctx context.Context) {
	// A cancel can come from any process (the API's, during an update the
	// other version's): it reaches here through the hub.
	cancels, stop := p.Hub.Subscribe(CancelTopic)
	defer stop()
	// So does a run queued by another process: it rings the workers here.
	defer p.escucharTimbre()()
	go func() {
		for e := range cancels {
			if id, ok := runIDOf(e.Data); ok {
				p.Cancel(id)
			}
		}
	}()
	go p.mergeLoop(ctx)
	go p.PreviewLoop(ctx)
	go p.imagenBaseLoop(ctx)
	n := max(p.Workers, 1)
	if p.Capacity != nil {
		n = MaxWorkers // the Environment page may raise it; limits() holds the rest back
	}
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p.work(ctx)
		}()
	}
	wg.Wait()
}

// appGoing is what one app has going: its runs, whether one deploys, and
// their branches.
type appGoing struct {
	runs      int
	deploying bool
	branches  map[string]bool
}

// MaxWorkers is the most runs that can go at once, whatever the
// Environment page says.
const MaxWorkers = 8

type limits struct{ workers, perApp int }

// limits are how many runs go at once, and per app, right now.
func (p *Platform) limits() limits {
	l := limits{workers: max(p.Workers, 1), perApp: max(p.PerApp, 1)}
	if p.Capacity != nil {
		w, a := p.Capacity()
		if w > 0 {
			l.workers = min(w, MaxWorkers)
		}
		if a > 0 {
			l.perApp = a
		}
	}
	return l
}

// busy is what the runs going rule out for the next one (claimMu held).
func (p *Platform) busy() store.Busy {
	var b store.Busy
	for id, g := range p.going {
		if g.runs >= p.limits().perApp {
			b.Full = append(b.Full, id)
		}
		if g.deploying {
			b.Deploying = append(b.Deploying, id)
		}
		for br := range g.branches {
			b.Branches = append(b.Branches, fmt.Sprintf("%d:%s", id, br))
		}
	}
	return b
}

// registrarViva counts run among the runs going here (p.vivas).
func (p *Platform) registrarViva(run *store.Run) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.vivas == nil {
		p.vivas = map[int64]*store.Run{}
	}
	p.vivas[run.ID] = run
}

// work takes the oldest queued run that the runs going allow (an app's
// deploys, and each branch's runs, keep their order) until ctx ends.
func (p *Platform) work(ctx context.Context) {
	for ctx.Err() == nil {
		if p.dormido.Load() {
			// Asleep: the queue waits for the wake (Sueno rings).
			p.esperarTimbre(ctx)
			continue
		}
		p.claimMu.Lock()
		if p.dormido.Load() {
			// Fell asleep since the look above: Dormir takes claimMu to say
			// so, and nothing is claimed after it.
			p.claimMu.Unlock()
			continue
		}
		going := 0
		for _, g := range p.going {
			going += g.runs
		}
		if going >= p.limits().workers {
			// As many runs as the Environment page allows: wait for one to end
			// (it rings).
			p.claimMu.Unlock()
			p.esperarTimbre(ctx)
			continue
		}
		run, err := p.claimRun(ctx, p.busy())
		if err == nil {
			if p.going == nil {
				p.going = map[int64]*appGoing{}
			}
			g := p.going[run.AppID]
			if g == nil {
				g = &appGoing{branches: map[string]bool{}}
				p.going[run.AppID] = g
			}
			g.runs++
			g.deploying = g.deploying || run.Deploy
			g.branches[run.Branch] = true
			// Going from its claim, not from when execute gets to it: a run
			// marked running that sleep and its publishes do not see could
			// go on past the cut, or be missed as a publish (dormir.go;
			// TestDormirWaitsForThePublish, run 2777).
			p.registrarViva(run)
			p.tocar() // there may be another: the next idle worker looks
		}
		p.claimMu.Unlock()
		if errors.Is(err, store.ErrNotFound) {
			p.esperarTimbre(ctx)
			continue
		}
		if err != nil {
			p.Log.Error("claim run", "err", err)
			time.Sleep(5 * time.Second)
			continue
		}
		p.executeSinCaer(ctx, run)
		p.claimMu.Lock()
		if g := p.going[run.AppID]; g != nil {
			g.runs--
			delete(g.branches, run.Branch)
			if run.Deploy {
				g.deploying = false
			}
			if g.runs == 0 {
				delete(p.going, run.AppID)
			}
		}
		p.claimMu.Unlock()
		p.tocar() // a run waiting on this one's app, branch or place may go now
	}
}

// executeSinCaer runs execute, and a panic in it fails that run, with its
// stack in the process's log, rather than the process with every run it
// has going: the worker goes on taking from the queue.
func (p *Platform) executeSinCaer(ctx context.Context, run *store.Run) {
	defer func() {
		v := recover()
		if v == nil {
			return
		}
		p.Log.Error("run panicked", "run", run.ID, "panic", fmt.Sprint(v), "stack", string(debug.Stack()))
		if err := p.Store.FinishRun(context.WithoutCancel(ctx), run.ID, store.RunFailed, M("the platform failed while running it: %v", v)); err != nil {
			p.Log.Error("finish a run that panicked", "run", run.ID, "err", err)
		}
	}()
	p.execute(ctx, run)
}

// CancelTopic carries requests to stop a run (its id) to the process that
// runs it.
const CancelTopic = "cancel"

// ErrNotCancellable is CancelRun's answer for a run that already finished.
var ErrNotCancellable = errors.New("run is not running or already finished")

// CancelRun stops a run wherever it is: here, in the process running it
// (through the hub), or in the queue before it starts.
func (p *Platform) CancelRun(ctx context.Context, id int64) error {
	if p.Cancel(id) {
		return nil
	}
	run, err := p.Store.GetRun(ctx, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return ErrNotCancellable
	case err != nil:
		return err
	case run.Status == store.RunQueued:
		return p.Store.FinishRun(ctx, id, store.RunCancelled, "cancelled before it started")
	case run.Status == store.RunRunning:
		// Running in another process (the CI worker's): ask it to stop.
		p.RequestCancel(id)
		return nil
	}
	return ErrNotCancellable
}

// RequestCancel asks whichever process runs a run to stop it.
func (p *Platform) RequestCancel(runID int64) {
	p.Hub.Publish(CancelTopic, events.Event{Type: "cancel", Data: runID})
}

// runIDOf reads a run id from an event's data: an int64 in this process,
// JSON when it came from another.
func runIDOf(d any) (int64, bool) {
	switch v := d.(type) {
	case int64:
		return v, true
	case json.RawMessage:
		var id int64
		return id, json.Unmarshal(v, &id) == nil
	}
	return 0, false
}

// Cancel stops a run in progress in this process; it reports whether one was found.
func (p *Platform) Cancel(runID int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if c, ok := p.cancels[runID]; ok {
		c()
		return true
	}
	return false
}

// execute does one run from start to end: it reads the app's spec (a
// branch's own, from its commit), plans the steps, leaves out what has not
// changed since the last release (its images are reused) and the tasks that
// do not apply, runs the rest, and records the result. A successful run of
// the default branch becomes a release; GitHub shows the run as a check on
// the commit, and a failure on the default branch sends an email.
func (p *Platform) execute(ctx context.Context, run *store.Run) {
	log := p.Log.With("run", run.ID)
	p.registrarViva(run) // work did at the claim; a run executed otherwise is going too
	defer func() {
		p.mu.Lock()
		delete(p.cancels, run.ID)
		delete(p.vivas, run.ID)
		delete(p.cortes, run.ID)
		p.mu.Unlock()
	}()
	app, err := p.Store.GetAppByID(ctx, run.AppID)
	if err != nil {
		_ = p.Store.FinishRun(ctx, run.ID, store.RunFailed, M("app no longer exists"))
		return
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	p.mu.Lock()
	if p.cancels == nil {
		p.cancels = map[int64]context.CancelFunc{}
	}
	p.cancels[run.ID] = cancel
	cortada := p.cortes[run.ID]
	p.mu.Unlock()
	if cortada {
		cancel() // sleep cut it between its claim and here: it stops at once
	}

	internal := run.Event == store.IntegrationPublicationEvent
	src, cloneCtx, err := p.sourceForRun(runCtx, app, run)
	if err != nil {
		log.Error("resolve publication source", "error", err)
		_ = p.Store.FinishRun(ctx, run.ID, store.RunFailed, M("the internal Git source is unavailable"))
		p.publishRun(app, run.ID)
		return
	}
	var checkID int64
	if !internal {
		checkID = p.startCheck(ctx, app, run)
	}
	p.publishRun(app, run.ID)

	candidate := run.Event == store.IntegrationCandidateEvent
	juntas := run.Event == store.JuntasEvent // several branches tried together (juntas.go)
	sp := app.Spec
	if internal {
		sp, err = p.Store.IntegrationPublicationSpec(ctx, run.ID)
		if err != nil {
			log.Error("read internal publication spec", "error", err)
			_ = p.Store.FinishRun(ctx, run.ID, store.RunFailed, M("the internal Git publication spec is unavailable"))
			p.publishRun(app, run.ID)
			return
		}
	} else if !run.Deploy {
		// Branch/PR runs build the spec at their own commit.
		raw, err := p.repos(app).FileAt(ctx, app.InstallationID, app.Repo, spec.FileName, run.SHA)
		if err == nil {
			var parsed *spec.Spec
			parsed, err = spec.Parse(raw)
			if err == nil {
				sp = *parsed
			}
		}
		if candidate && err != nil {
			msg := M("the integration candidate spec could not be read")
			if err := p.Store.FinishRun(ctx, run.ID, store.RunFailed, msg); err != nil {
				log.Error("record integration candidate failure", "error", err)
			}
			p.finishCheck(ctx, app, run, checkID, store.RunFailed, msg)
			p.publishRun(app, run.ID)
			return
		}
	}
	// The rungs set in the app's Settings win over rendimiento.yaml's
	// (Peldaños 3, olfato.go).
	sp, ajustes := p.conAjustes(ctx, app, sp)
	steps := pipeline.Plan(app.Name, p.Config.Registry, sp)
	// The olfato: a step that broke before when branches changed the
	// folders this one changes runs from «Every push» (olfato.go).
	steps, olfateados := p.olfatear(runCtx, app, run, steps, ajustes.Olfato)
	// The rung the branch stands on (peldanos.go): steps from a higher one
	// wait, and run when it climbs.
	climbed := run.Peldano > 0 // back in the queue after the branch climbed, or a step was asked for
	alto := 0
	for _, st := range steps {
		if st.Desde < spec.RungMain && st.Desde > alto {
			alto = st.Desde
		}
	}
	run.Peldano = p.peldanoDe(runCtx, app, run, alto)
	if err := p.Store.MarcarPeldano(ctx, run.ID, run.Peldano, steps); err != nil {
		log.Warn("record the run's rung", "err", err)
	}
	p.anotarBase(ctx, app, run)
	files, prev := p.changes(ctx, app, run)
	reuse, reuseNote := reusable(sp, files, prev)
	skip := skippedTasks(sp, run.Deploy, files, prev)
	for id, why := range probadoAntes(steps, p.yaProbado(ctx, app, run)) {
		skip[id] = why // tested once (ya_probado.go)
	}
	for id, why := range p.tareasSinTocar(ctx, app, run, sp, steps) {
		skip[id] = why // a branch's tasks it does not touch (ya_probado.go)
	}
	for id := range olfateados {
		delete(skip, id) // the olfato brought it down: it runs
	}
	// A retried run keeps what already passed: its steps are not run
	// again, and their results (a build's digest) go on to the release.
	// So does a run that climbed a rung: only what waited runs now.
	// A step someone asked for (pasos a pedido, a_pedido.go) runs although
	// it is on request or its rung was not reached, and is neither reused
	// nor skipped: they asked for it to run.
	kept, tried, pedidos := map[string]pipeline.StepResult{}, map[string]int{}, map[string]bool{}
	var keptSteps, waiting, aPedido []pipeline.Step
	if run.Retries > 0 || climbed {
		if before, err := p.Store.GetRun(ctx, run.ID); err == nil {
			for _, st := range before.Steps {
				tried[st.ID] = st.Tries
				if st.Status == string(pipeline.StatusSucceeded) {
					kept[st.ID] = pipeline.StepResult{Status: pipeline.StatusSucceeded, Digest: st.Digest}
				}
				if st.PedidoPor != "" {
					pedidos[st.ID] = true
				}
			}
		}
	}
	var toRun []pipeline.Step
	for _, st := range steps {
		if _, ok := kept[st.ID]; ok {
			keptSteps = append(keptSteps, st)
			continue
		}
		pedido := pedidos[st.ID]
		switch {
		case pedido:
			toRun = append(toRun, st)
			continue
		case st.APedido:
			// On request: never by itself, and it does not hold the
			// branch back (the check stays green).
			aPedido = append(aPedido, st)
			p.StepUpdate(strconv.FormatInt(run.ID, 10), st.ID, pipeline.StepResult{
				Status: pipeline.StatusWaiting, Message: aPedidoMensaje(run.Deploy)})
			continue
		case st.Desde > run.Peldano:
			waiting = append(waiting, st)
			p.StepUpdate(strconv.FormatInt(run.ID, 10), st.ID, pipeline.StepResult{
				Status: pipeline.StatusWaiting, Message: esperaMensaje(st.Desde)})
			continue
		}
		if img, ok := reuse[st.Service]; ok && img != "" && (st.Kind != pipeline.KindTest || st.Modo != spec.ModeAlways) {
			p.StepUpdate(strconv.FormatInt(run.ID, 10), st.ID, pipeline.StepResult{
				Status: pipeline.StatusReused, Message: reuseNote, Started: time.Now(), Finished: time.Now()})
			continue
		}
		if why, ok := skip[st.ID]; ok {
			p.StepUpdate(strconv.FormatInt(run.ID, 10), st.ID, pipeline.StepResult{
				Status: pipeline.StatusSkipped, Message: why, Started: time.Now(), Finished: time.Now()})
			continue
		}
		toRun = append(toRun, st)
	}
	// A step whose dependency did not run this time (its image was reused,
	// or a task was skipped) does not wait for it.
	planned := map[string]bool{}
	for _, st := range toRun {
		planned[st.ID] = true
	}
	for i := range toRun {
		var deps []string
		for _, d := range toRun[i].DependsOn {
			if planned[d] {
				deps = append(deps, d)
			}
		}
		toRun[i].DependsOn = deps
	}
	// A build whose base image has no version for this architecture would
	// stop half way: the run waits for the image instead (imagen_base.go).
	var results map[string]pipeline.StepResult
	bases := p.basesQueFaltan(runCtx, app, run, toRun)
	if len(bases) > 0 {
		results = p.esperarBases(run, toRun, bases)
	} else {
		results, err = p.Runner.Run(cloneCtx, strconv.FormatInt(run.ID, 10), src, toRun)
	}
	for id, r := range kept {
		if results == nil {
			results = map[string]pipeline.StepResult{}
		}
		results[id] = r
	}
	if p.cortada(run.ID) && ctx.Err() == nil {
		// Sleep cut it: it goes back to the queue, from its first step, and
		// runs again on waking; it did not fail (dormir.go).
		p.repetirAlDespertar(ctx, app, run, checkID)
		return
	}
	p.noteStumbles(ctx, app, run, toRun, results, tried)

	status, msg := store.RunSucceeded, ""
	switch {
	case err != nil:
		status, msg = store.RunFailed, err.Error()
	case runCtx.Err() != nil && ctx.Err() == nil:
		status, msg = store.RunCancelled, M("cancelled")
	default:
		// Name the step that failed, rather than one its failure stopped.
		var first, failed string
		for _, s := range toRun {
			r := results[s.ID]
			if r.Status == pipeline.StatusSucceeded || s.Optional {
				continue
			}
			if first == "" {
				first = M("%s %s", s.ID, r.Status)
			}
			if failed == "" && r.Status == pipeline.StatusFailed {
				failed = M("%s %s", s.ID, r.Status)
			}
		}
		if failed != "" {
			first = failed
		}
		if first != "" {
			status, msg = store.RunFailed, first
		}
		if len(bases) > 0 {
			// A candidate of the integration queue and an internal
			// publication are not retried: they only say why.
			sola := !candidate && !internal && p.guardarEspera(ctx, run, bases)
			msg = baseMensaje(bases, sola)
		}
	}
	if status == store.RunSucceeded {
		p.firmarConstruidas(ctx, app, run, toRun, results) // what it built, signed (encargo 117)
		if low, ids := esperanAntesDeMain(waiting); low > 0 {
			run.Espera = low
			msg = esperaResumen(run.Peldano, low, ids)
		} else if len(aPedido) > 0 && !run.Deploy {
			msg = aPedidoResumen(aPedido)
		}
	}
	if status == store.RunSucceeded && !internal && !candidate {
		// The security review of its code (encargo 167): a critical
		// advisory or a secret with no pass stops it, and a deploy is not
		// made.
		if rev := p.revisarSeguridad(ctx, app, run, sp); rev != nil && rev.Detenida {
			status, msg = store.RunFailed, mensajeDetenida(*rev, run.Deploy)
		}
	}
	if status == store.RunSucceeded && run.Deploy {
		// Renovate in the configuration repository (encargo 161): a push
		// keeps the third-party images git has for where it deploys.
		sp = p.tercerosDeGit(ctx, app, sp)
	}
	if status == store.RunSucceeded && run.Deploy && len(sp.Services) == 0 && len(sp.Builds) == 0 {
		msg = M("tested; there is nothing to deploy") // a library: its tasks are its checks
	} else if status == store.RunSucceeded && run.Deploy && sp.FirstEnvironment() != "" {
		// Environments before production (encargo 158): the push goes to
		// the first; production gets it when a person promotes it.
		v, err := p.deployToEnvironment(ctx, app, run, sp, runImages(sp, append(toRun, keptSteps...), results, reuse))
		if err != nil {
			status, msg = store.RunFailed, M("deploy to %s failed: %s", sp.FirstEnvironment(), err.Error())
		} else {
			msg = M("deployed #%d to %s", v.Number, v.Ambiente)
		}
	} else if status == store.RunSucceeded && run.Deploy {
		rel, err := p.release(ctx, app, run, sp, append(toRun, keptSteps...), results, reuse)
		var blocked errPreDeploy
		switch {
		case errors.As(err, &blocked):
			status, msg = store.RunFailed, M("release #%d not deployed: %s", rel.Number, blocked.reason)
		case err != nil:
			status, msg = store.RunFailed, M("release failed: %s", err.Error())
		case !rel.Spec.Runs():
			msg = M("released #%d", rel.Number)
			p.setVerification(app, rel, store.VerifySkipped, "nothing of this release runs: it keeps its images")
		default:
			msg = M("released #%d", rel.Number)
			p.startVerification(ctx, app, rel)
		}
		if err == nil {
			p.pruneEnvironments(ctx, app, sp) // environments it no longer declares (encargo 158)
		}
	}
	var branchChanged []string
	var complete, known bool
	if status == store.RunSucceeded && !run.Deploy {
		branchChanged, complete, known = p.branchFiles(ctx, app, run)
	}
	if status == store.RunSucceeded && !run.Deploy && !candidate && !juntas && !esperaBuild(waiting) {
		p.openPassedPull(ctx, app, run) // before its copy, which is its pull request's
	}
	testsEnSeco, exige := false, juntas // a person asked for it: it does not wait in line
	if status == store.RunSucceeded && !run.Deploy && !candidate && sp.Previews != nil && !esperaBuild(waiting) {
		if known && complete && !juntas {
			testsEnSeco, exige = p.testsOnCopy(ctx, app, sp, branchChanged)
		}
		p.deployPreview(ctx, app, run, sp, runImages(sp, append(toRun, keptSteps...), results, reuse), testsEnSeco, exige)
	}
	if status == store.RunSucceeded && !run.Deploy {
		// A branch that changes its checks or the app runs them en seco,
		// against the published release or a copy of the branch: a
		// failure only warns. A dependency update is tested running on a
		// short copy of itself, whatever it changed. An integration
		// candidate runs nothing en seco.
		if deps := !candidate && p.depsUpdate(ctx, app, run.Branch); !esperaBuild(waiting) && (deps || (known && complete && !candidate && !juntas)) {
			p.dryRun(runCtx, app, run, sp, branchChanged, runImages(sp, append(toRun, keptSteps...), results, reuse), deps)
		}
		if testsEnSeco {
			p.medirTrasEnSeco(ctx, app, run, sp, runImages(sp, append(toRun, keptSteps...), results, reuse))
		}
		// What of the change no step looked at: the run is not merged by
		// itself, and its check asks a person.
		if run.Untested = p.untested(app, run, sp, branchChanged, complete, known); len(run.Untested) > 0 {
			if err := p.Store.SetRunUntested(ctx, run.ID, run.Untested); err != nil {
				log.Error("record untested paths", "err", err)
				if candidate {
					status, msg = store.RunFailed, M("the integration candidate diff could not be verified")
				}
			}
		}
	}
	if candidate && status == store.RunSucceeded && (!known || !complete) {
		status, msg = store.RunFailed, M("the integration candidate diff could not be verified")
	}
	if status == store.RunSucceeded || status == store.RunFailed {
		p.anotarAhorro(ctx, app, run.ID) // what it took against running all of it (olfato.go)
	}
	if err := p.Store.FinishRun(ctx, run.ID, status, msg); err != nil {
		log.Error("finish run", "err", err)
	}
	if status == store.RunFailed && run.Deploy {
		p.notifyRunFailed(app, run, msg, toRun, results)
	}
	if len(run.Untested) > 0 || run.DryFailed() {
		if fresh, err := p.Store.GetRun(ctx, run.ID); err == nil {
			run.ApprovedBy = fresh.ApprovedBy // a yes given while it ran
		}
	}
	p.finishCheck(ctx, app, run, checkID, status, msg)
	p.publishRun(app, run.ID)
	if status == store.RunSucceeded && run.Espera > 0 && !run.Deploy {
		// The branch may have climbed while the run went: a pull request
		// opened or approved meanwhile. It is asked again, once.
		run.Status = status
		p.subir(ctx, app, run)
	}
	if status == store.RunSucceeded && !run.Deploy && !candidate && !juntas && conPoliticas(app) && run.Branch != app.DefaultBranch {
		p.politicaDe(ctx, app, run, nil) // what its policies say, for the run's page (encargo 116)
	}
	if status == store.RunSucceeded && !run.Deploy && !candidate && run.Espera == 0 && mergesItself(app) {
		p.MergeReady(ctx, app) // after the check: GitHub may ask for it before merging
	}
	if !internal && !candidate && !juntas && (status == store.RunSucceeded || status == store.RunFailed) {
		if len(bases) == 0 { // one that waits for its base image gets it when it runs, or when the wait ends
			go p.pedirAlDia(context.WithoutCancel(ctx), app, run, status == store.RunFailed) // a dependency update's report (decision 191)
		}
		go p.marcarFijadas(context.WithoutCancel(ctx), app, run) // pins without a retention (encargo 143)
	}
	if status == store.RunFailed && !run.Deploy && !candidate && !juntas && len(bases) == 0 && p.Fixes != nil {
		// Minutes in a pod of its own: the worker goes on to the next run.
		go p.fixRenovate(context.WithoutCancel(ctx), app, run, toRun, results)
	}
	log.Info("run finished", "app", app.Name, "status", status, "message", msg)
}

// release records a release from a successful run: the images it built (by
// digest), the ones it reused, and ready-made images as given. It then runs
// the pre-deploy tasks and points the app's App object at the release, which
// the controller deploys.
func (p *Platform) release(ctx context.Context, app *store.App, run *store.Run, sp spec.Spec, steps []pipeline.Step, results map[string]pipeline.StepResult, reuse map[string]string) (*store.Release, error) {
	images := runImages(sp, steps, results, reuse)
	if err := p.checkOrgQuota(ctx, app, sp); err != nil {
		return nil, err
	}
	_, prevErr := p.Store.LatestRelease(ctx, app.ID)
	first := errors.Is(prevErr, store.ErrNotFound)
	rel := &store.Release{AppID: app.ID, RunID: &run.ID, SHA: run.SHA, Images: images, Spec: sp}
	if err := p.Store.CreateRelease(ctx, rel); err != nil {
		return nil, err
	}
	pols := p.politicasDeVersion(ctx, app, run, sp, rel) // what let it out (encargo 116)
	p.firmarVersion(ctx, app, run, rel, pols)            // and its signed provenance (encargo 117)
	if err := p.preDeploy(ctx, app, rel, first); err != nil {
		return rel, err
	}
	return rel, p.pointApp(ctx, app.Name, rel)
}

// runImages are the images a run passed: the ones it built (by digest), the
// ones it reused, and ready-made images as given.
func runImages(sp spec.Spec, steps []pipeline.Step, results map[string]pipeline.StepResult, reuse map[string]string) map[string]string {
	images := map[string]string{}
	for key, img := range reuse {
		images[key] = img // unchanged since the last release
	}
	for _, s := range steps {
		if s.Kind == pipeline.KindBuild {
			images[s.Service] = s.Target + "@" + results[s.ID].Digest
		}
	}
	for _, svc := range sp.Services {
		if svc.Image != "" {
			images[svc.Name] = svc.Image // ready-made image, released as given
		}
	}
	return images
}

// errPreDeploy means a release was recorded but not deployed: a required
// pre-deploy task failed.
type errPreDeploy struct{ reason string }

// Error is why the release was not deployed.
func (e errPreDeploy) Error() string { return e.reason }

// preDeploy runs the release's pre-deploy tasks before it is rolled out. A
// failed required task stops the release (recorded as blocked); the app
// keeps running its current release. On an app's first release there is no
// environment yet (namespace, secrets, databases), so they are skipped.
func (p *Platform) preDeploy(ctx context.Context, app *store.App, rel *store.Release, first bool) error {
	tasks := stageTasks(rel, spec.StagePreDeploy)
	if len(tasks) == 0 {
		return nil
	}
	if first {
		for _, t := range tasks {
			p.saveTask(store.ReleaseTask{ReleaseID: rel.ID, Name: t.Name, Stage: spec.StagePreDeploy, Optional: t.Optional, Status: store.TaskSkipped,
				Message: "the app's first release: its environment does not exist yet; pre-deploy tasks run from the next release"})
		}
		return nil
	}
	results := p.runStage(ctx, app, rel, spec.StagePreDeploy)
	failures, _ := judgeTasks(results)
	if len(failures) == 0 {
		return nil
	}
	reason := strings.Join(failures, "; ")
	p.setVerification(app, rel, store.VerifyBlocked, M("not deployed: %s", reason))
	return errPreDeploy{reason: reason}
}

var fullSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

// changes lists the files changed since the latest release, for a push to
// the default branch. A nil release means "unknown": run everything. That
// covers manual and branch runs, no earlier release, a failed or truncated
// diff, and a change to rendimiento.yaml.
func (p *Platform) changes(ctx context.Context, app *store.App, run *store.Run) ([]string, *store.Release) {
	if !run.Deploy || run.Event != "push" || !fullSHA.MatchString(run.SHA) {
		return nil, nil
	}
	prev, err := p.Store.LatestRelease(ctx, app.ID)
	if err != nil || !fullSHA.MatchString(prev.SHA) || prev.SHA == run.SHA {
		return nil, nil
	}
	files, complete, err := p.repos(app).ChangedFiles(ctx, app.InstallationID, app.Repo, prev.SHA, run.SHA)
	if err != nil {
		p.Log.Warn("change detection failed; building everything", "app", app.Name, "err", err)
		return nil, nil
	}
	if !complete {
		return nil, nil
	}
	for _, f := range files {
		if f == spec.FileName {
			return nil, nil
		}
	}
	return files, prev
}

// touched reports whether any of files is under dir or a watched path.
func touched(files []string, dir string, watch []string) bool {
	for _, f := range files {
		if spec.Touches(f, dir, watch) {
			return true
		}
	}
	return false
}

// reusable decides which built services, jobs and builds can keep the image from
// the latest release because nothing they are built from changed since.
// It returns image key → image, and a note for the skipped steps.
func reusable(sp spec.Spec, files []string, prev *store.Release) (map[string]string, string) {
	if prev == nil {
		return nil, ""
	}
	reuse := map[string]string{}
	for _, svc := range sp.Services {
		if svc.Image == "" && prev.Images[svc.Name] != "" && !touched(files, svc.Path, svc.Watch) {
			reuse[svc.Name] = prev.Images[svc.Name]
		}
	}
	for _, j := range sp.Jobs {
		if j.Path != "" && prev.Images[j.ImageKey()] != "" && !touched(files, j.Path, j.Watch) {
			reuse[j.ImageKey()] = prev.Images[j.ImageKey()]
		}
	}
	for _, b := range sp.Builds {
		if prev.Images[b.ImageKey()] != "" && !touched(files, b.Path, b.Watch) {
			reuse[b.ImageKey()] = prev.Images[b.ImageKey()]
		}
	}
	return reuse, M("unchanged since release #%d; its image is reused", prev.Number)
}

// skippedTasks returns the task steps that do not run this time, with why:
// deploy-only tasks on branch and pull request runs (they may read
// secrets), and tasks whose path and watch paths are unchanged since the
// latest release.
func skippedTasks(sp spec.Spec, deploy bool, files []string, prev *store.Release) map[string]string {
	skip := map[string]string{}
	for _, t := range sp.Tasks {
		switch {
		case t.Deploys():
			continue // not a CI step
		case t.When == spec.TaskOnDeploy && !deploy:
			skip[pipeline.TaskStepID(t.Name)] = "runs only for pushes to the default branch (when: deploy)"
		case prev != nil && t.Mode != spec.ModeAlways && !touched(files, t.Path, t.Watch):
			skip[pipeline.TaskStepID(t.Name)] = M("nothing under %s changed since release #%d", strings.Join(append([]string{t.Path}, t.Watch...), ", "), prev.Number)
		}
	}
	return skip
}

// Rollback creates a new release that restores an earlier one's images and
// spec (the Rollback button). It ends any verification of the app.
func (p *Platform) Rollback(ctx context.Context, app *store.App, number int64) (*store.Release, error) {
	old, err := p.Store.GetRelease(ctx, app.ID, number)
	if err != nil {
		return nil, err
	}
	if old.VerifyStatus == store.VerifyBlocked {
		return nil, fmt.Errorf("release #%d was never deployed (a pre-deploy task failed), so it cannot be rolled back to", number)
	}
	p.stopVerification(app.ID)
	return p.rollbackTo(ctx, app, old, "rolled back by hand")
}

// rollbackTo releases an earlier release's images and spec again, as a new
// release whose verification is recorded as skipped with note.
func (p *Platform) rollbackTo(ctx context.Context, app *store.App, old *store.Release, note string) (*store.Release, error) {
	rel := &store.Release{AppID: app.ID, SHA: old.SHA, Images: old.Images, Spec: old.Spec, RollbackOf: &old.Number}
	if err := p.Store.CreateRelease(ctx, rel); err != nil {
		return nil, err
	}
	if err := p.pointApp(ctx, app.Name, rel); err != nil {
		return nil, err
	}
	p.setVerification(app, rel, store.VerifySkipped, note)
	return rel, nil
}

// pointApp makes the release the one its destination runs; a release with
// nothing to run (only builds) is only recorded.
func (p *Platform) pointApp(ctx context.Context, name string, rel *store.Release) error {
	if err := p.escribirAntes(ctx, name, rel); err != nil {
		return err
	}
	var err error
	if rel.Spec.Runs() {
		err = p.Target().Aplicar(ctx, name, rel)
	}
	if err == nil {
		p.Hub.Publish(appTopic(name), events.Event{Type: "release", Data: rel})
	}
	return err
}

// Target is where the platform's apps run: Destino, or the cluster.
func (p *Platform) Target() destino.Destino {
	if p.Destino != nil {
		return p.Destino
	}
	if p.Kube == nil {
		return destino.Ninguno{}
	}
	k := destino.Kubernetes{Kube: p.Kube, Clientset: p.Clientset, OpenBao: p.OpenBao}
	if p.Store != nil {
		k.Org = p.orgSlug
	}
	return k
}

// orgSlug is the address of the organization an app belongs to, which its
// App object carries to the cluster.
func (p *Platform) orgSlug(ctx context.Context, appID int64) (string, error) {
	app, err := p.Store.GetAppByID(ctx, appID)
	if err != nil {
		return "", err
	}
	id := app.OrgID
	if id == 0 {
		id = store.DefaultOrg
	}
	o, err := p.Store.GetOrg(ctx, id)
	if err != nil {
		return "", err
	}
	return o.Slug, nil
}

// ---- GitHub check runs ----

// startCheck shows the run on its commit in GitHub, as an "in progress"
// check that links to the run page (0: no check, e.g. a manual run of a
// branch name).
func (p *Platform) startCheck(ctx context.Context, app *store.App, run *store.Run) int64 {
	if len(run.SHA) != 40 {
		return 0 // manual runs on a branch name have no commit to attach to
	}
	id, err := p.repos(app).CreateCheck(ctx, app.InstallationID, app.Repo, forja.Check{
		Name: "rendimiento: " + app.Name, HeadSHA: run.SHA, Status: "in_progress",
		DetailsURL: fmt.Sprintf("%s/apps/%s/runs/%d", p.Config.BaseURL, app.Name, run.ID),
	})
	if err != nil {
		p.Log.Warn("create check run", "err", err)
		return 0
	}
	_ = p.Store.SetCheckRun(ctx, run.ID, id)
	return id
}

// finishCheck completes the run's GitHub check: success, failure or
// cancelled, with the run's message; action_required for a run that passed
// with paths no step tests (run.Untested), or with a check that failed en
// seco (run.Dry), that nobody approved.
func (p *Platform) finishCheck(ctx context.Context, app *store.App, run *store.Run, id int64, status, msg string) {
	if id == 0 {
		return
	}
	conclusion := map[string]string{store.RunSucceeded: "success", store.RunFailed: "failure", store.RunCancelled: "cancelled"}[status]
	title := "Build " + status
	if msg != "" {
		title += ": " + msg
	}
	summary := fmt.Sprintf("[View run](%s/apps/%s/runs/%d)", p.Config.BaseURL, app.Name, run.ID)
	switch {
	case status == store.RunSucceeded && len(run.Untested) > 0:
		if run.ApprovedBy == "" {
			// Not a failure, and not green: whoever waits for green checks
			// (Renovate's automerge, a required check) waits for a person.
			conclusion, title, summary = "action_required", untestedTitle(run.Untested), untestedSummary(p, app, run)
		} else {
			title = approvedUntestedTitle(run.ApprovedBy, run.Untested)
		}
	case status == store.RunSucceeded && run.DryFailed():
		// The same for a check that failed en seco (enseco.go).
		if run.ApprovedBy == "" {
			conclusion, title, summary = "action_required", dryFailedTitle(run), dryFailedSummary(p, app, run)
		} else {
			title = approvedDryTitle(run.ApprovedBy, run)
		}
	}
	if status == store.RunSucceeded && run.Espera > 0 {
		// Steps wait for a rung the branch has not reached (peldanos.go):
		// not green, so nothing merges it before they pass.
		conclusion, title = "action_required", "Build succeeded: "+msg
	}
	// Name and commit again: GitLab writes a status by them (GitHub's check
	// run is the id's).
	if err := p.repos(app).UpdateCheck(ctx, app.InstallationID, app.Repo, id, forja.Check{
		Name: "rendimiento: " + app.Name, HeadSHA: run.SHA, DetailsURL: fmt.Sprintf("%s/apps/%s/runs/%d", p.Config.BaseURL, app.Name, run.ID),
		Status: "completed", Conclusion: conclusion, Output: forja.CheckOutput(title, summary),
	}); err != nil {
		p.Log.Warn("update check run", "err", err)
	}
}

// ---- events & recorder ----

// appTopic is the events topic for an app's live updates.
func appTopic(app string) string { return "app/" + app }

// RunTopic is the events topic for a run's live updates.
func RunTopic(runID int64) string { return "run/" + strconv.FormatInt(runID, 10) }

// AppTopic is the events topic for an app's live updates.
func AppTopic(app string) string { return appTopic(app) }

// publishRun sends the run as it is now to whoever watches it or its app.
func (p *Platform) publishRun(app *store.App, runID int64) {
	if r, err := p.Store.GetRun(context.Background(), runID); err == nil {
		p.Hub.Publish(RunTopic(runID), events.Event{Type: "run", Data: r})
		p.Hub.Publish(appTopic(app.Name), events.Event{Type: "run", Data: r})
	}
}

type installationKey struct{}

// installation is the app's connection to its forja.
type installation struct {
	forja string
	id    int64
}

// withInstallation carries the app's installation (GitHub's, or its
// GitLab connection) into the steps, so each can get a token to clone the
// repository (see CloneToken).
func withInstallation(ctx context.Context, app *store.App) context.Context {
	return context.WithValue(ctx, installationKey{}, installation{app.ForjaOf(), app.InstallationID})
}

// CloneToken is plugged into the executor: it mints a token for the
// installation carried in the run's context.
func (p *Platform) CloneToken(ctx context.Context, _ string) (string, error) {
	in, ok := ctx.Value(installationKey{}).(installation)
	if !ok || in.id == 0 {
		return "", nil
	}
	return p.repos(&store.App{Forja: in.forja}).CloneToken(ctx, in.id)
}

// repos is the forja the app's code lives on. One that is not connected
// here answers every call with notConnected.
func (p *Platform) repos(app *store.App) forja.Repos {
	name := app.ForjaOf()
	if name == store.ForjaGitHub {
		return p.Forja
	}
	if f, ok := p.Forjas[name]; ok && f != nil {
		return f
	}
	return notConnected{name}
}

// cloneURL is where build pods clone the app's repository from: GitHub
// takes owner/name, another forja says its address.
func (p *Platform) cloneURL(ctx context.Context, app *store.App) string {
	if c, ok := p.repos(app).(interface {
		CloneURL(ctx context.Context, installation int64, repo string) (string, error)
	}); ok {
		if u, err := c.CloneURL(ctx, app.InstallationID, app.Repo); err == nil {
			return u
		}
	}
	return app.Repo
}

// CloneURL is the app's repository's address for build pods (see cloneURL).
func (p *Platform) CloneURL(ctx context.Context, app *store.App) string { return p.cloneURL(ctx, app) }

// ForClone is what a pod outside a run needs to clone the app's repository
// (a declared fix, the coding agent's sandbox): the context carrying the
// app's installation, so the executor's CloneToken mints its token, and
// the address to clone from, for pipeline.Source's Repo. Without it a
// private repository is cloned anonymously, and that fails.
func (p *Platform) ForClone(ctx context.Context, app *store.App) (context.Context, string) {
	return withInstallation(ctx, app), p.cloneURL(ctx, app)
}
