// Package environment inspects the cluster and integrations rendimiento
// depends on and reports what is installed, what is missing and how to fix
// it, plus node and workload health. Providers (cluster, DNS, source,
// registry) are described through interfaces so they can be swapped.
package environment

import (
	"context"
	"sort"
	"sync"
	"time"

	"k8s.io/client-go/discovery"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/internal/ancla"
	"github.com/rendimiento-ai/rendimiento/internal/dns"
	"github.com/rendimiento-ai/rendimiento/internal/espejos"
	"github.com/rendimiento-ai/rendimiento/internal/externos"
	"github.com/rendimiento-ai/rendimiento/internal/fresco"
	gh "github.com/rendimiento-ai/rendimiento/internal/github"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
)

// Status is the state of one check or provider.
type Status string

const (
	OK      Status = "ok"
	Warning Status = "warning" // works, but something needs attention
	Missing Status = "missing" // not installed / not configured
	Error   Status = "error"   // installed but broken
)

// rank orders statuses from best to worst for roll-ups.
func (s Status) rank() int {
	switch s {
	case OK:
		return 0
	case Warning:
		return 1
	case Missing:
		return 2
	}
	return 3
}

// worst is the more serious of two statuses.
func worst(a, b Status) Status {
	if b.rank() > a.rank() {
		return b
	}
	return a
}

// Category groups checks on the Environment page.
type Category string

const (
	CatCluster      Category = "Cluster"
	CatNetworking   Category = "Networking"
	CatTLS          Category = "TLS"
	CatBuild        Category = "Build"
	CatIntegrations Category = "Integrations"
)

// Check is one requirement and its state.
type Check struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Category Category `json:"category"`
	// Required checks block deploys when not OK; optional ones only warn.
	Required bool     `json:"required"`
	Status   Status   `json:"status"`
	Summary  string   `json:"summary"`
	Details  []string `json:"details,omitempty"`
	Version  string   `json:"version,omitempty"`
	// Fix explains how to resolve a non-OK status (install command, setting).
	Fix string `json:"fix,omitempty"`
	// Off is an optional integration that is not set up (and need not be).
	Off bool `json:"off,omitempty"`
	// Guide is the book's page on it, from the book's root
	// ("environment/deploy/#cluster-certificates"): the page links it in the
	// reader's language.
	Guide string `json:"guide,omitempty"`
}

// Option is one choice for a provider slot; unavailable ones are on the roadmap.
type Option struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Available bool   `json:"available"`
}

// Provider is one swappable slot: where apps run, who serves DNS, etc.
type Provider struct {
	Slot    string   `json:"slot"` // cluster | dns | source | registry
	Title   string   `json:"title"`
	Active  string   `json:"active"` // option id in use
	Name    string   `json:"name"`   // display name of what is in use
	Status  Status   `json:"status"`
	Detail  string   `json:"detail"`
	Options []Option `json:"options"`
	// Zones is how many DNS zones the provider manages (dns only), and
	// ExpiresAt when its token stops working, when it says.
	Zones     int        `json:"zones,omitempty"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
}

// Node is one cluster node with its capacity, usage and health.
type Node struct {
	Name     string   `json:"name"`
	Roles    []string `json:"roles"`
	Ready    bool     `json:"ready"`
	Arch     string   `json:"arch"`
	OS       string   `json:"os"`
	Kubelet  string   `json:"kubelet"`
	Pressure []string `json:"pressure,omitempty"` // MemoryPressure, DiskPressure, PIDPressure
	Pods     int      `json:"pods"`
	CPUCores float64  `json:"cpuCores"`
	CPUUsed  *float64 `json:"cpuUsed,omitempty"` // cores; nil without metrics-server
	MemBytes int64    `json:"memBytes"`
	MemUsed  *int64   `json:"memUsed,omitempty"`
	// CPUReserved (cores) and MemReserved are what its pods ask for: the
	// scheduler places a pod only where that leaves room, however little
	// the node really uses.
	CPUReserved   float64 `json:"cpuReserved"`
	MemReserved   int64   `json:"memReserved"`
	Unschedulable bool    `json:"unschedulable,omitempty"`
	GPUs          int64   `json:"gpus,omitempty"` // nvidia.com/gpu capacity
	// ARatos: a node on only sometimes (the label rendimiento.ai/a-ratos, a
	// desktop that helps CI while it is on, decision 196). Off is its normal
	// state: it does not count as down.
	ARatos bool `json:"aRatos,omitempty"`
}

// Problem is an unhealthy workload or certificate somewhere in the cluster.
type Problem struct {
	Kind      string    `json:"kind"`
	Namespace string    `json:"namespace"`
	Name      string    `json:"name"`
	Reason    string    `json:"reason"`
	Since     time.Time `json:"since,omitempty"`
}

// ClusterInfo summarizes the cluster (version, node and pod counts).
type ClusterInfo struct {
	Distribution string `json:"distribution"` // k3s, eks, gke, ...
	Name         string `json:"name"`         // display name
	Version      string `json:"version"`
	Nodes        int    `json:"nodes"`
	NodesReady   int    `json:"nodesReady"`
	Pods         int    `json:"pods"`
	Namespaces   int    `json:"namespaces"`
	// Certificates is how many cert-manager certificates the cluster has,
	// and CertificatesBad how many of them need attention.
	Certificates    int `json:"certificates"`
	CertificatesBad int `json:"certificatesBad"`
}

// Report is everything the Environment page shows.
type Report struct {
	GeneratedAt time.Time   `json:"generatedAt"`
	Overall     Status      `json:"overall"`
	Summary     string      `json:"summary"`
	Cluster     ClusterInfo `json:"cluster"`
	Providers   []Provider  `json:"providers"`
	Checks      []Check     `json:"checks"`
	Nodes       []Node      `json:"nodes"`
	Problems    []Problem   `json:"problems"`
	// DDNS is set when the DNS provider follows the public IP.
	DDNS *dns.DDNSStatus `json:"ddns,omitempty"`
}

// ddnsReporter is implemented by DNS providers that support dynamic DNS.
type ddnsReporter interface{ DDNSStatus() dns.DDNSStatus }

// Invalidate drops the cached report, e.g. after a DNS sync: the next
// look waits for a new one.
func (c *Checker) Invalidate() { c.reports.Forget() }

// Config is what the platform expects from the environment.
type Config struct {
	IngressClass     string
	ClusterIssuer    string
	StorageClass     string
	BuildkitAddr     string // tcp://host:port
	BuildkitPool     string // headless Service listing the pool's daemons
	Registry         string // host:port
	RegistryInsecure bool
	BuildNamespace   string
	PlatformURL      string
	ExcludeNodes     []string // nodes build pods avoid
	// NotifyTo are the notification email recipients; NotifyReady is true
	// when they and an email provider are configured.
	NotifyTo    []string
	NotifyReady bool
	// LogArchive describes the step log archive (nil: not configured).
	LogArchive func(ctx context.Context) (ok bool, summary string)
	// Analytics checks that Umami answers (nil: visitor numbers are off).
	Analytics func(ctx context.Context) (ok bool, summary string)
	// AI says whether the platform's AI (its key, or a local model) is set
	// up, and how (nil: the check says it is off).
	AI func(ctx context.Context) (on bool, summary string)
	// Namespace and Services are where the platform's own Deployments run
	// (one per role: api, control, worker); a missing one is skipped (one
	// Deployment with ROLE=all).
	Namespace string
	Services  []string
	// Admision is the mode of the cluster's admission of images
	// (ADMISION_IMAGENES, encargo 117: "", avisar or rechazar), and Avisos
	// what it found neither signed nor released since a time (nil: the
	// check does not read them).
	Admision string
	Avisos   func(ctx context.Context, since time.Time) ([]string, error)
	// Bitacora checks each organization's bitácora: its chain, and against
	// its tip signed outside the database (encargo 119; nil: no check).
	Bitacora func(ctx context.Context) (map[int64]ancla.Estado, error)
	// NadaExterno is the mode «nothing external» (NADA_EXTERNO): then a
	// backup destination outside the house is an error (encargo 123), and
	// Resolver looks its host up (net.DefaultResolver when nil).
	NadaExterno bool
	Resolver    externos.Resolver
	// OpenBao signs in to OpenBao and says whether it answers and is
	// unsealed, and where it is (encargo 175). nil: OpenBao is off, and the
	// page has no check for it.
	OpenBao func(ctx context.Context) (version, where string, err error)
	// Encabezados: the apps' ingresses carry their security headers
	// (ENCABEZADOS_INGRESS=1, encargo 166).
	Encabezados bool
	// CertificadoAPI says when the API server's certificate expires
	// (CertificadoAPI(cfg), Ruta 299). nil: the page has no check for the
	// cluster's certificates.
	CertificadoAPI func(ctx context.Context) (time.Time, error)
	// Espejos asks each mirror set up (ESPEJO_*) for a package (nil: none
	// is, and the page has no check for them).
	Espejos func(ctx context.Context) []espejos.Resultado
}

// Forja is a GitLab or a Bitbucket workspace connected: its kind ("gitlab",
// "bitbucket") and how it is named (GitLab gitlab.com).
type Forja struct{ ID, Name string }

// Pinger is satisfied by the store.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Checker builds environment reports and caches them for TTL.
type Checker struct {
	Kube      client.Client
	Discovery discovery.DiscoveryInterface
	DNS       dns.Provider
	GitHub    *gh.Holder
	DB        Pinger
	Config    Config
	// TTL is how long a report is new (15 seconds when 0); checks hit
	// several APIs and the network. An older report, up to reportStale, is
	// still the answer while a new one is made behind it.
	TTL time.Duration
	// DDNS, when set, reads the dynamic DNS status from where it runs (the
	// control service) instead of from DNS.
	DDNS func(ctx context.Context) dns.DDNSStatus
	// Forjas, when set, lists the GitLabs and Bitbucket workspaces
	// connected: the code can live there instead of on GitHub.
	Forjas func(ctx context.Context) []Forja

	once    sync.Once
	reports fresco.Cache[struct{}, *Report]

	espejosOnce sync.Once
	espejos     fresco.Cache[struct{}, []espejos.Resultado]
}

// reportStale is how old a report may be and still be shown while a new
// one is made; reportBuild bounds the making of one (each check has 5
// seconds, the cluster's lists the rest).
const (
	reportStale = 10 * time.Minute
	reportBuild = 30 * time.Second
)

// Report returns the environment report: a new one, or an older one at
// once while a new one is made behind it (refresh waits for a new one).
// The first look waits for it.
func (c *Checker) Report(ctx context.Context, refresh bool) *Report {
	c.once.Do(func() {
		ttl := c.TTL
		if ttl == 0 {
			ttl = 15 * time.Second
		}
		c.reports.TTL, c.reports.Stale, c.reports.Build, c.reports.Parallel = ttl, reportStale, reportBuild, 1
	})
	get := c.reports.Get
	if refresh {
		get = c.reports.Refresh
	}
	r, err := get(context.WithoutCancel(ctx), struct{}{}, func(ctx context.Context) (*Report, error) { return c.build(ctx), nil })
	if err != nil || r == nil { // only if the making was cut short: build itself never fails
		return &Report{GeneratedAt: time.Now(), Overall: Warning, Summary: M("The environment check did not finish; try again in a moment"),
			Providers: []Provider{}, Checks: []Check{}, Nodes: []Node{}, Problems: []Problem{}}
	}
	return r
}

// build makes the report: a snapshot of the cluster, every check run in
// parallel, and an overall status and summary.
func (c *Checker) build(ctx context.Context) *Report {
	r := &Report{GeneratedAt: time.Now()}
	snap := c.snapshot(ctx)
	r.Cluster = snap.cluster
	r.Cluster.Certificates, r.Cluster.CertificatesBad = snap.certTotal, len(snap.certProblems)
	r.Nodes = snap.nodes
	r.Problems = snap.problems

	// Checks are independent and several touch the network: run them concurrently,
	// each with its own deadline so one hung dependency cannot stall the page.
	checks := c.checks(snap)
	results := make([]Check, len(checks))
	var wg sync.WaitGroup
	for i, fn := range checks {
		wg.Add(1)
		go func(i int, fn func(context.Context) Check) {
			defer wg.Done()
			cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			results[i] = fn(cctx)
		}(i, fn)
	}
	wg.Wait()
	r.Checks = results
	r.Problems = append(r.Problems, snap.certProblems...)
	sort.SliceStable(r.Problems, func(i, j int) bool {
		if r.Problems[i].Namespace != r.Problems[j].Namespace {
			return r.Problems[i].Namespace < r.Problems[j].Namespace
		}
		return r.Problems[i].Name < r.Problems[j].Name
	})
	r.Providers = c.providers(ctx, snap, results)
	if c.DDNS != nil {
		if st := c.DDNS(ctx); st.Enabled {
			r.DDNS = &st
		}
	} else if d, ok := c.DNS.(ddnsReporter); ok {
		if st := d.DDNSStatus(); st.Enabled {
			r.DDNS = &st
		}
	}

	r.Overall = OK
	blocking, warnings := 0, 0
	for _, ch := range results {
		switch {
		case ch.Status == OK:
		case ch.Required:
			blocking++
			r.Overall = worst(r.Overall, ch.Status)
		default:
			warnings++
			r.Overall = worst(r.Overall, Warning)
		}
	}
	switch {
	case blocking == 1:
		r.Summary = M("1 required component needs attention before apps can deploy reliably")
	case blocking > 1:
		r.Summary = M("%d required components need attention before apps can deploy reliably", blocking)
	case warnings > 0 || len(r.Problems) > 0:
		r.Overall = worst(r.Overall, Warning)
		items := M("%d optional items", warnings)
		if warnings == 1 {
			items = M("1 optional item")
		}
		unhealthy := M("%d unhealthy workloads or certificates", len(r.Problems))
		if len(r.Problems) == 1 {
			unhealthy = M("1 unhealthy workload or certificate")
		}
		switch {
		case warnings > 0 && len(r.Problems) > 0:
			r.Summary = M("Ready to deploy; %s to review; %s in the cluster", items, unhealthy)
		case warnings > 0:
			r.Summary = M("Ready to deploy; %s to review", items)
		default:
			r.Summary = M("Ready to deploy; %s in the cluster", unhealthy)
		}
	default:
		r.Summary = M("Everything rendimiento needs is installed and healthy")
	}
	return r
}
