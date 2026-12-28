package pipeline

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/kubernetes"
)

// KubeExecutor runs each step as a pod in a dedicated namespace.
type KubeExecutor struct {
	Client    kubernetes.Interface
	Namespace string // e.g. rendimiento-builds
	// BuildkitAddr is the shared BuildKit daemon, e.g. tcp://buildkitd.devops-tools.svc.cluster.local:1234.
	// It is used when there is no pool, or the pool has no ready daemon.
	BuildkitAddr string
	// BuildkitPool is a headless Service whose SRV records
	// (_buildkit._tcp.<pool>) list the ready daemons of a BuildKit pool,
	// e.g. buildkitd-pool.devops-tools.svc.cluster.local. Each build goes to
	// one daemon chosen by its image name: the same image always lands on
	// the same daemon (a warm cache) while different ones spread out.
	BuildkitPool string
	Resolver     interface {
		LookupSRV(ctx context.Context, service, proto, name string) (string, []*net.SRV, error)
	}
	BuildImage string // buildctl client image; match the daemon version
	GitImage   string
	// InsecureRegistry pushes over plain HTTP / self-signed TLS (registry.example.lan:5000 today).
	InsecureRegistry bool
	// Token returns a short-lived clone token for a repo; nil or "" means a public clone.
	Token func(ctx context.Context, repo string) (string, error)
	// Timeout is the longest a step's command may run, counted from when it
	// starts: waiting for a node with room and pulling its images do not
	// count. StartWait bounds that wait apart.
	Timeout   time.Duration
	StartWait time.Duration
	// ExcludeNodes keeps build pods off these nodes, e.g. ones that cannot
	// enforce the build namespace's NetworkPolicy or that are reserved for
	// other work.
	ExcludeNodes []string
	// Limits is what the Environment page sets now (nil: nothing): more
	// nodes that take no runs, and the most CPU a step asks for.
	Limits func() (nodesOff []string, stepCPUMillis int64)
	// Busy are the nodes too full right now (nil: none). A step's pod
	// prefers the others, but may still go to one: a pod's affinity is
	// fixed when it is made, and a node busy then is often free a minute
	// later.
	Busy func() []string
	// Aparto, when set, hears each step the taquilla pins to a node, with
	// what it asks for: until the next measure sees its pod, the busy nodes
	// count it (nil: they don't), so the steps placed in the same 15 seconds
	// do not all go to the node that looked free then (Ruta 223).
	Aparto func(nodo string, cpu, mem int64)
	// ARatos is what a node «a ratos» does while it is on, as its drawer on
	// the Environment page sets it (nil: everything, without waiting).
	ARatos func(node string) AjustesARatos
	// Disco is the share of a node's disk free (0 to 1) at the last
	// measure, false when it is not known (nil: never). A node «a ratos»
	// with less than DiscoMinimo keeps no test's cache.
	Disco func(node string) (libre float64, ok bool)
	// RailpackImage has the railpack CLI; it writes the build plan for
	// services without a Dockerfile. Empty disables Railpack builds.
	RailpackImage string
	// RailpackFrontend is the BuildKit frontend that builds a Railpack plan;
	// keep its version in step with the CLI's.
	RailpackFrontend string
	// PostgresImage is the throwaway database of tests with postgres: true.
	PostgresImage string
	// CacheStorageClass and CacheSize make the volumes of tests with
	// cache: true (empty class: the cluster's default). A node-local class
	// such as local-path is fastest; the tests then run on that node.
	CacheStorageClass string
	// CacheEnNodos keeps the caches of tests and tasks in a folder of the
	// disk of the node each runs on (CacheARatosDir), on every node and not
	// only those «a ratos»; a volume is left for when no node can keep one.
	CacheEnNodos bool
	// Tibias are the nodes that had a cache at the last measure, and when it
	// was last used there. nil: only what this process saw.
	Tibias    func(cache string) map[string]time.Time
	CacheSize string

	// Caches is how many caches each test keeps now, set on the Environment
	// page: that many runs of it go at once, each with one (nil or under 1:
	// DefaultCaches).
	Caches func() int

	// Registry is the platform's registry host (REGISTRY): the images whose
	// architectures it asks before a test goes to a node «a ratos»
	// (arquitecturas.go). Empty: every image is taken to have both.
	Registry string
	// logFuente, in tests, stands for the kubelet's log endpoint.
	logFuente func(ctx context.Context, pod, container string, follow bool) (io.ReadCloser, error)

	archMu       sync.Mutex
	archDe       map[string]etiquetasVistas // node → its labels, and when they were read
	archs        archsCache
	httpRegistro *http.Client     // tests set it
	ahora        func() time.Time // tests set it; nil: time.Now

	taquilla *taquilla // where steps wait for room (taquilla.go)
	taqOnce  sync.Once
	// Vistas makes the taquilla read nodes and pods from informers (a watch
	// each, kept in memory) instead of listing the whole cluster on every
	// look (encargo 61); until they have synced, or without the right to
	// watch nodes, it lists as before.
	Vistas bool

	// cachesTomadas are the tests' cache volumes this process's steps hold
	// now (volume → pod), from when a step picks one until it ends.
	cacheMu       sync.Mutex
	cachesTomadas map[string]string
	// cachesVistas are the nodes where this process's steps left each cache
	// on the disk, and when.
	cachesVistas map[string]map[string]time.Time

	// Medir, when set, is told of each test or task whose command ended, to
	// look up what it used (medir.go). It must return at once.
	Medir func(PasoTerminado)

	// cargaMu guards carga: the builds each pool daemon has now
	// (buildkitFor). In memory is enough: one worker runs the steps.
	cargaMu sync.Mutex
	carga   map[string]int

	// podaMu guards which daemons have builds of this process (by name), and
	// which are having their cache pruned, each closed when its prune ends
	// (poda_buildkit.go).
	podaMu     sync.Mutex
	construyen map[string]int
	podando    map[string]chan struct{}

	// Log, when set, gets a warning for each step run again because the
	// cluster stumbled under it (tropiezos.go): the Problems page shows it.
	Log *slog.Logger
}

// DefaultCaches is how many caches a test keeps unless the Environment page
// says otherwise, and MaxCaches the most it can say.
const (
	DefaultCaches = 2
	MaxCaches     = 6
)

// caches is how many caches each test keeps now.
func (k *KubeExecutor) caches() int {
	n := 0
	if k.Caches != nil {
		n = k.Caches()
	}
	if n < 1 {
		n = DefaultCaches
	}
	return min(n, MaxCaches)
}

// defaults fills the images and timeout left unset.
func (k *KubeExecutor) defaults() {
	if k.BuildImage == "" {
		k.BuildImage = "moby/buildkit:v0.18.2"
	}
	if k.GitImage == "" {
		k.GitImage = "alpine/git:2.47.2"
	}
	if k.Timeout == 0 {
		k.Timeout = 30 * time.Minute
	}
	if k.StartWait == 0 {
		k.StartWait = 45 * time.Minute
	}
	if k.RailpackFrontend == "" {
		k.RailpackFrontend = "ghcr.io/railwayapp/railpack-frontend:v0.40.0"
	}
	if k.PostgresImage == "" {
		k.PostgresImage = "postgres:17-alpine"
	}
	if k.CacheSize == "" {
		k.CacheSize = "10Gi"
	}
}

var nonName = regexp.MustCompile(`[^a-z0-9-]+`)

// podName is a step's pod name: run-<run>-<step>, lowercase, with anything
// Kubernetes does not accept turned into dashes, and short enough to leave
// room for a suffix.
func podName(runID, stepID string) string {
	n := nonName.ReplaceAllString(strings.ToLower("run-"+runID+"-"+stepID), "-")
	if len(n) > 57 {
		n = n[:57]
	}
	return strings.TrimRight(n, "-")
}

// randSuffix is 5 random hex characters, so a retried step gets a new pod
// name.
func randSuffix() string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)[:5]
}

// Cleanup removes pods and clone secrets left by a previous process. Only
// the process that owns the run queue may call it.
func (k *KubeExecutor) Cleanup(ctx context.Context) (int, error) {
	sel := metav1.ListOptions{LabelSelector: "app.kubernetes.io/managed-by=rendimiento,rendimiento.ai/run"}
	pods, err := k.Client.CoreV1().Pods(k.Namespace).List(ctx, sel)
	if err != nil {
		return 0, err
	}
	for _, p := range pods.Items {
		_ = k.Client.CoreV1().Pods(k.Namespace).Delete(ctx, p.Name, metav1.DeleteOptions{})
	}
	secrets, err := k.Client.CoreV1().Secrets(k.Namespace).List(ctx, sel)
	if err != nil {
		return 0, err
	}
	for _, s := range secrets.Items {
		_ = k.Client.CoreV1().Secrets(k.Namespace).Delete(ctx, s.Name, metav1.DeleteOptions{})
	}
	return len(pods.Items), nil
}

// Execute runs one step as a pod: a clone secret with a short-lived token, the pod (clone, plan,
// then the step), its logs streamed to w, and the digest of a build read from the termination
// message. The pod and secret are removed afterwards.
func (k *KubeExecutor) Execute(ctx context.Context, runID string, src Source, step Step, w io.Writer) StepResult {
	res := k.ejecutar(ctx, runID, src, step, w)
	// A node «a ratos» turned off under a test ends it in its grace period:
	// it is run again once, elsewhere (decision 196).
	if res.Status == StatusFailed && res.seApago != "" && ctx.Err() == nil && !k.ajustesDe(res.seApago).SinReintento {
		fmt.Fprintf(w, "rendimiento: moved: %s shut down; running this step again on another node\n", res.seApago)
		step.evitar = append(step.evitar, res.seApago)
		otra := k.ejecutar(ctx, runID, src, step, w)
		otra.Started = res.Started
		return otra
	}
	// Its cache's disk or its node's network failed under it, not its
	// command: once more, elsewhere (tropiezos.go).
	if res.Status == StatusFailed && ctx.Err() == nil && step.seRepite(res.tropiezo) {
		return k.otraVez(ctx, runID, src, step, w, res)
	}
	return res
}

func (k *KubeExecutor) ejecutar(ctx context.Context, runID string, src Source, step Step, w io.Writer) StepResult {
	k.defaults()
	res := StepResult{Started: time.Now()}
	corrida := ctx
	fail := func(format string, a ...any) StepResult {
		// Stopped from outside, whatever it was doing then: "timed out after
		// 45m0s" was read as a step that hung, seconds after it started.
		if errors.Is(corrida.Err(), context.Canceled) {
			format, a = "stopped before it ended: another step of the run failed, or the run was cancelled", nil
		}
		res.Status, res.Message, res.Finished = StatusFailed, fmt.Sprintf(format, a...), time.Now()
		fmt.Fprintln(w, "rendimiento: "+res.Message)
		return res
	}
	timeout := k.Timeout
	if step.Timeout > 0 && step.Timeout < timeout {
		timeout = step.Timeout
	}
	// The step's own clock starts with its command (below); until then it
	// may wait StartWait for a node with room and for its images.
	ctx, cancel := context.WithTimeout(ctx, k.StartWait+timeout+time.Minute)
	defer cancel()
	startCtx, cancelStart := context.WithTimeout(ctx, k.StartWait)
	defer cancelStart()

	// A random suffix keeps a retried run from colliding with pods its
	// interrupted predecessor left behind.
	name := podName(runID, step.ID) + "-" + randSuffix()
	labels := map[string]string{"app.kubernetes.io/managed-by": "rendimiento", "rendimiento.ai/run": nonName.ReplaceAllString(runID, "-")}

	token := ""
	if k.Token != nil {
		t, err := k.Token(ctx, src.Repo)
		if err != nil {
			return fail("could not get a clone token: %v", err)
		}
		token = t
	}
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: k.Namespace, Labels: labels},
		StringData: map[string]string{"token": token},
	}
	// A task's secrets are copied from the app's namespace into this
	// short-lived secret, which is deleted with the pod.
	var taskEnv []corev1.EnvVar
	if step.Kind == KindTask {
		values, env, err := k.taskSecrets(ctx, name, step)
		if err != nil {
			return fail("%v", err)
		}
		for key, v := range values {
			secret.StringData[key] = v
		}
		taskEnv = env
		w = maskSecrets(w, values)
	}
	if err := transientRetry(ctx, func() error {
		_, err := k.Client.CoreV1().Secrets(k.Namespace).Create(ctx, secret, metav1.CreateOptions{})
		if apierrors.IsAlreadyExists(err) {
			return nil
		}
		return err
	}); err != nil {
		return fail("create clone secret: %v", err)
	}
	buildkit := k.BuildkitAddr
	var otroAddr string
	if step.Kind == KindBuild {
		var daemon string
		var soltar func()
		buildkit, daemon, soltar = k.buildkitFor(ctx, step.Target)
		defer soltar()
		salir, err := k.entrarBuildkit(ctx, w, buildkit)
		if err != nil {
			return fail("%v", err)
		}
		defer salir()
		if daemon != "" {
			fmt.Fprintf(w, "rendimiento: building on %s\n", daemon)
		} else if k.BuildkitPool != "" {
			fmt.Fprintf(w, "rendimiento: no %s daemon of the BuildKit pool is ready; building on %s\n", archPrincipal, buildkit)
		}
		// A node «a ratos» that is on builds the other architecture's half.
		if addr, otro := k.esperarOtro(ctx, w, step.Target); addr != "" {
			salir, err := k.entrarBuildkit(ctx, w, addr)
			if err != nil {
				return fail("%v", err)
			}
			defer salir()
			step.otroBuildkit, otroAddr = addr, addr
			fmt.Fprintf(w, "rendimiento: building the %s half on %s, a node «a ratos»\n", archOtra(archPrincipal), otro)
		}
	}
	noCache := false
	if step.Cache {
		// The test takes the first of its caches that no other run's test has.
		slots := k.caches()
		slot, free := k.freeCache(ctx, name, step, slots)
		if !free && !step.quedaCache(slots) {
			fmt.Fprintf(w, "rendimiento: this test keeps no other cache; it runs without one\n")
		} else if !free {
			// Other runs' tests have them all (each a volume one node at a time,
			// like Longhorn's ReadWriteOnce). With a cache, a test takes minutes;
			// without, everything compiles again, many times longer: wait for one
			// a while.
			fmt.Fprintf(w, "rendimiento: other runs are using this test's caches (%d); waiting up to %s for one\n", slots, cacheInUseWait)
			if slot, free = k.waitCacheFree(ctx, name, step, slots, cacheInUseWait); free {
				fmt.Fprintf(w, "rendimiento: a cache is free\n")
			} else {
				fmt.Fprintf(w, "rendimiento: the caches are still in use; this test runs without one\n")
			}
		}
		step.CacheSlot, noCache = slot, !free
		if free {
			// Set aside until the step ends, however it ends.
			defer k.soltarCache(cacheName(step), name)
			if !k.CacheEnNodos { // on the nodes' disks a volume is made only when it has to be
				if err := k.ensureCache(ctx, step); err != nil {
					return fail("cache volume: %v", err)
				}
			}
		}
	}
	pod, err := k.pod(name, labels, src, step, buildkit, taskEnv...)
	if err != nil {
		return fail("%v", err)
	}
	if noCache {
		withoutCache(pod)
	}
	evitarNodos(pod, step.evitar)
	k.lejosDe(ctx, pod, step.mejorNo)
	// A test with no cache volume to keep may go to a node «a ratos», when
	// all its images run there.
	if step.Kind == KindTest && (!step.Cache || noCache) && k.aRatos(ctx, pod) {
		fmt.Fprintf(w, "rendimiento: this test may run on a node «a ratos» (%s), and prefers it\n", archOtra(archPrincipal))
	}
	// A test or task with a cache goes to a node «a ratos» that is on, or
	// with CacheEnNodos to any that has room for it, with its cache in a
	// folder of that node's disk: the taquilla tries that first.
	var alt opcion
	if step.Cache && !noCache && (step.Kind == KindTest || step.Kind == KindTask) {
		alt = func(f *foto, toca func(string) bool) (*corev1.Pod, string, bool) {
			cabe, espera := k.nodosDeCache(ctx, pod, step, f)
			for _, n := range cabe {
				if toca(n) {
					p := pod.DeepCopy()
					k.ponerCache(p, step, n)
					return p, n, false
				}
			}
			return nil, "", espera
		}
	}
	// The taquilla: the pod is made only where it fits, pinned there; the
	// step waits in line meanwhile (taquilla.go).
	respaldo := pod.DeepCopy()
	pod, enNodo, liberar, err := k.colocar(ctx, w, name, pod, alt)
	if err != nil {
		return fail("%v", err)
	}
	defer liberar()
	cacheEnNodo := false
	for _, v := range pod.Spec.Volumes {
		cacheEnNodo = cacheEnNodo || (v.Name == "cache" && v.HostPath != nil)
	}
	if cacheEnNodo {
		if desde, tibia := k.cachesTibias(cacheName(step))[enNodo]; tibia {
			fmt.Fprintf(w, "rendimiento: this step runs on %s, with its cache on that node's disk, last used %s ago\n", enNodo, time.Since(desde).Round(time.Minute))
		} else {
			fmt.Fprintf(w, "rendimiento: this step runs on %s, with its cache on that node's disk; none is known there yet, so this time may be slower\n", enNodo)
		}
	} else if step.Cache && !noCache && k.CacheEnNodos {
		if err := k.ensureCache(ctx, step); err != nil {
			return fail("cache volume: %v", err)
		}
	}
	cleanup := func() {
		bg := context.Background()
		_ = k.Client.CoreV1().Pods(k.Namespace).Delete(bg, name, metav1.DeleteOptions{})
		_ = k.Client.CoreV1().Secrets(k.Namespace).Delete(bg, name, metav1.DeleteOptions{})
	}
	defer cleanup()
	if err := k.createPod(ctx, pod); err != nil {
		return fail("create pod: %v", err)
	}
	if enNodo != "" {
		listo, err := k.programado(ctx, name, cacheARatosWait)
		if err != nil {
			return fail("%v", err)
		}
		if !listo {
			// The room it saw went to a pod the taquilla does not count (not
			// a step's): let the scheduler place it, as before.
			fmt.Fprintf(w, "rendimiento: %s had no room after all; the step goes where the cluster puts it\n", enNodo)
			cacheEnNodo = false
			liberar() // its room there is not taken: let other steps have it
			if err := k.deletePod(ctx, name); err != nil {
				return fail("%v", err)
			}
			pod, enNodo = respaldo, ""
			if step.Cache && !noCache {
				if err := k.ensureCache(ctx, step); err != nil {
					return fail("cache volume: %v", err)
				}
			}
			if err := k.createPod(ctx, pod); err != nil {
				return fail("create pod: %v", err)
			}
		}
	}
	// A node-local cache ties the test to one node. When that node has no
	// room, the cache is only a cache: let it go rather than wait the whole
	// timeout.
	if step.Cache && !cacheEnNodo {
		stuck, err := k.stuckOnCache(ctx, name, cacheWait)
		if err != nil {
			return fail("%v", err)
		}
		if stuck != "" && strings.Contains(stuck, "Insufficient") {
			// Busy, not gone: another run's steps hold the node, and end in
			// minutes. Starting cold costs more than waiting for them.
			fmt.Fprintf(w, "rendimiento: the node that keeps this test's cache is busy; waiting up to %s more for room\n", cacheBusyWait)
			if stuck, err = k.stuckOnCache(ctx, name, cacheBusyWait); err != nil {
				return fail("%v", err)
			}
		}
		if stuck != "" && k.cacheInUse(ctx, name, step) {
			// Another run's test has the cache: deleting it would wait for
			// that run, and take its cache away. This test goes without it.
			fmt.Fprintf(w, "rendimiento: the node that keeps this test's cache has no room, and another run is using the cache; this test runs without it\n")
			if err := k.deletePod(ctx, name); err != nil {
				return fail("%v", err)
			}
			withoutCache(pod)
			if err := k.createPod(ctx, pod); err != nil {
				return fail("create pod: %v", err)
			}
			stuck = ""
		}
		if stuck != "" {
			fmt.Fprintf(w, "rendimiento: the node that keeps this test's cache has no room (%s); starting with an empty cache\n", stuck)
			if err := k.dropCache(ctx, name, step); err != nil {
				return fail("cache volume: %v", err)
			}
			if err := k.ensureCache(ctx, step); err != nil {
				return fail("cache volume: %v", err)
			}
			if err := k.createPod(ctx, pod); err != nil {
				return fail("create pod: %v", err)
			}
		}
	}

	mide := &medicion{k: k, runID: runID, stepID: step.ID, kind: step.Kind, pod: pod, limite: timeout}
	defer func() { mide.avisar(ctx, &res) }()
	var containers []string
	for _, c := range append(pod.Spec.InitContainers, pod.Spec.Containers...) {
		if c.RestartPolicy != nil {
			continue // a sidecar (the tests' database) runs until the step ends
		}
		containers = append(containers, c.Name)
	}
	// The last container is the step's command: its time counts from when
	// it starts. Before it, the clone and the wait share StartWait.
	created := time.Now()
	workCtx := startCtx
	var oyeClone, oyePaso *oido
	for i, container := range containers {
		if err := k.waitStarted(workCtx, name, container); err != nil {
			if workCtx == startCtx && startCtx.Err() != nil {
				return fail("%s: did not start within %s (waiting for a node with room and its images): %v", container, k.StartWait, err)
			}
			return fail("%s: %v", container, err)
		}
		if i == len(containers)-1 {
			mide.empezo = time.Now()
			if waited := time.Since(created); waited >= time.Minute {
				fmt.Fprintf(w, "rendimiento: the step started after waiting %s for a node with room and its images; its %s count from now\n", waited.Round(time.Second), timeout)
			}
			var cancelWork context.CancelFunc
			workCtx, cancelWork = context.WithTimeout(ctx, timeout)
			defer cancelWork()
		}
		fmt.Fprintf(w, "::group::%s\n", container)
		salida := w
		switch {
		case container == "clone":
			oyeClone = &oido{w: w, busca: sinRed}
			salida = oyeClone
		case container == "step" && conCache(pod):
			oyePaso = &oido{w: w, busca: discoCaido}
			salida = oyePaso
		}
		if err := k.streamLogs(workCtx, name, container, salida); err != nil && workCtx.Err() == nil {
			fmt.Fprintf(w, "rendimiento: log stream interrupted: %v\n", err)
		}
		fmt.Fprintln(w, "::endgroup::")
	}

	final, err := k.waitDone(workCtx, name)
	if err != nil {
		if workCtx.Err() != nil {
			switch step.Kind {
			case KindTask:
				return fail("task timed out after %s", timeout)
			case KindTest:
				return fail("tests timed out after %s", timeout)
			}
			return fail("step timed out after %s", timeout)
		}
		return fail("%v", err)
	}
	mide.final = final
	res.Finished = time.Now()
	if step.Kind == KindBuild {
		if n := k.nodoDe(ctx, buildkit); n != "" {
			res.Lugares = append(res.Lugares, Lugar{Nodo: n, Arch: archPrincipal})
		}
	} else if n := final.Spec.NodeName; n != "" {
		res.Lugares = append(res.Lugares, Lugar{Nodo: n, Arch: k.nodeArch(ctx, n)})
		if cacheEnNodo {
			k.vioCache(cacheName(step), n)
		}
	}
	if final.Status.Phase != corev1.PodSucceeded {
		if final.Status.Reason == "DeadlineExceeded" {
			switch step.Kind {
			case KindTask:
				return fail("task timed out after %s", timeout)
			case KindTest:
				return fail("tests timed out after %s", timeout)
			}
		}
		if seApagoBajo(final) && k.esARatos(ctx, final.Spec.NodeName) {
			res.seApago = final.Spec.NodeName
		}
		if t := tropezo(final, oyeClone, oyePaso); t != "" {
			res.tropiezo, res.enNodo, res.ranura = t, final.Spec.NodeName, step.CacheSlot
			if t == tropiezoCache {
				res.volumen = cacheName(step)
			}
		}
		return fail("step failed: %s", terminationSummary(final))
	}
	res.Status = StatusSucceeded
	if step.Kind == KindBuild {
		var half string
		for _, cs := range final.Status.ContainerStatuses {
			if cs.Name == "step" && cs.State.Terminated != nil {
				res.Digest, half, _ = strings.Cut(strings.TrimSpace(cs.State.Terminated.Message), " ")
			}
		}
		if !strings.HasPrefix(res.Digest, "sha256:") {
			return fail("build finished but reported no image digest")
		}
		// An image of another architecture under this one's name would not
		// start on the cluster's nodes: the step fails instead.
		if a := k.archDeImagen(ctx, step.Target, res.Digest); a != "" && a != archPrincipal {
			return fail("the image was built for %s, not %s: its daemon was of the other architecture", a, archPrincipal)
		}
		// Its other architecture's half, built on a node «a ratos»: both become
		// one image. If the index cannot be written, the image keeps one.
		if arch, d, ok := strings.Cut(half, "="); ok && strings.HasPrefix(d, "sha256:") {
			// Both halves the same image: one daemon built both for its own
			// architecture (run 1975's docs, all amd64 under arm64's name).
			// Neither can be trusted for the other.
			if d == res.Digest {
				return fail("both halves of the image are the same (%s): the %s half was not built for %s", d, archPrincipal, archPrincipal)
			}
			if ix, err := k.unirArquitecturas(ctx, step.Target, imageTag(src), map[string]string{archPrincipal: res.Digest, arch: d}); err != nil {
				fmt.Fprintf(w, "rendimiento: the %s half could not join the image (%v): it is for %s only\n", arch, err, archPrincipal)
			} else {
				fmt.Fprintf(w, "rendimiento: one image for %s and %s\n", archPrincipal, arch)
				res.Digest = ix
				if n := k.nodoDe(ctx, otroAddr); n != "" {
					res.Lugares = append(res.Lugares, Lugar{Nodo: n, Arch: arch})
				}
			}
		}
		fmt.Fprintf(w, "rendimiento: pushed %s@%s\n", step.Target, res.Digest)
	}
	return res
}

// --8<-- [start:scripts]

// planScript picks the builder: the Dockerfile when the folder has one (or
// it is required), Railpack otherwise, which then writes its build plan.
// Extra arguments ("--env K=V" pairs) go to railpack prepare.
const planScript = `set -eu
mkdir -p /workspace/plan && cd "$CONTEXT"
if [ "$BUILDER" = dockerfile ] || { [ -z "$BUILDER" ] && [ -f "$DOCKERFILE" ]; }; then
  echo "builder: Dockerfile ($DOCKERFILE)"
  echo dockerfile > /workspace/plan/builder
  exit 0
fi
if [ -z "$BUILDER" ]; then
  echo "builder: Railpack (no $DOCKERFILE in this folder; add one or set build.builder to take control)"
else
  echo "builder: Railpack"
fi
set -- prepare "$CONTEXT" --plan-out /workspace/plan/railpack-plan.json --error-missing-start "$@"
if [ -n "$START" ]; then set -- "$@" --start-cmd "$START"; fi
railpack "$@"
echo railpack > /workspace/plan/builder
`

const cloneScript = `set -eu
mkdir -p /workspace/src && cd /workspace/src
git init -q
git remote add origin "$CLONE_URL"
if [ -n "${GIT_TOKEN:-}" ]; then
  # A GitHub token is the password of x-access-token; another forja's comes
  # with its user (GitLab: oauth2:<token>).
  case "$GIT_TOKEN" in
    *:*) cred=$GIT_TOKEN ;;
    *) cred=x-access-token:$GIT_TOKEN ;;
  esac
  git config http.extraHeader "Authorization: basic $(printf '%s' "$cred" | base64 | tr -d '\n')"
fi
# A network that hiccups gets three tries; any other error is final.
i=1
while :; do
  rc=0
  git fetch -q --depth 1 origin "$REF" 2>/workspace/clone.err || rc=$?
  cat /workspace/clone.err >&2
  [ "$rc" -ne 0 ] || break
  if [ "$i" -ge 3 ] || ! grep -qiE '` + redCaida + `' /workspace/clone.err; then exit "$rc"; fi
  echo "the repository did not answer (try $i of 3); again in $((i * 5))s"
  sleep "$((i * 5))"
  i=$((i + 1))
done
git checkout -q FETCH_HEAD
echo "checked out $(git rev-parse HEAD)"
`

// The digest is written to the termination log so the executor can read it
// from the pod status without parsing logs; it is also the last line of the
// log, which is how the executor without a cluster reads it.
const buildScript = `set -eu
if [ "$(cat /workspace/plan/builder 2>/dev/null || echo dockerfile)" = railpack ]; then
  set -- --frontend gateway.v0 --opt source="$RAILPACK_FRONTEND" \
    --local context="$CONTEXT" --local dockerfile=/workspace/plan
else
  set -- --frontend dockerfile.v0 --local context="$CONTEXT" --local dockerfile="$CONTEXT" \
    --opt filename="$DOCKERFILE" --opt build-arg:GIT_SHA="$GIT_SHA" "$@"
fi
# A daemon that just started, or a network policy that has not yet let this
# new pod in, refuses the first connections: wait for it up to half a minute,
# then build anyway, so a daemon that is really gone says why.
i=0
until buildctl --addr "$BUILDKIT_ADDR" debug workers >/dev/null 2>&1; do
  i=$((i + 1))
  [ "$i" -lt 30 ] || break
  sleep 1
done
# Each branch keeps its cache under its own tag (CACHE_REF) and reads main's
# after it (CACHE_FROM, empty on main): a branch never writes over main's,
# and its first build is as warm as main's (buildCache says why).
CACHE_REF=${CACHE_REF:-buildcache} CACHE_FROM=${CACHE_FROM:-} CACHE_MODE=${CACHE_MODE:-max}
echo "cache: $CACHE_REF${CACHE_FROM:+, then $CACHE_FROM}; export to $CACHE_REF, mode=$CACHE_MODE"
# A node «a ratos» that is on builds the other architecture's half at the
# same time, on its own daemon (OTHER_ADDR); the platform then joins the two
# in one image. If it fails, the image is this architecture's alone.
if [ -n "${OTHER_ADDR:-}" ]; then
  ( buildctl --addr "$OTHER_ADDR" build "$@" --opt platform="linux/$OTHER_ARCH" \
      --output "type=image,name=$IMAGE:$TAG-$OTHER_ARCH,push=true$INSECURE" \
      --import-cache "type=registry,ref=$IMAGE:$CACHE_REF-$OTHER_ARCH$INSECURE" \
      ${CACHE_FROM:+--import-cache "type=registry,ref=$IMAGE:$CACHE_FROM-$OTHER_ARCH$INSECURE"} \
      --export-cache "type=registry,ref=$IMAGE:$CACHE_REF-$OTHER_ARCH,mode=$CACHE_MODE$INSECURE" \
      --metadata-file /tmp/metadata-other.json >/tmp/other.log 2>&1; echo $? >/tmp/other.rc ) &
  other=$!
fi
# The main half names its architecture: a daemon of another one (the only one
# left when the pool's own are down) builds it for this one or fails, never
# an image of its own architecture under this one's name.
buildctl --addr "$BUILDKIT_ADDR" build "$@" --opt platform="linux/$MAIN_ARCH" \
  --output "type=image,name=$IMAGE:$TAG,push=true$INSECURE" \
  --import-cache "type=registry,ref=$IMAGE:$CACHE_REF$INSECURE" \
  ${CACHE_FROM:+--import-cache "type=registry,ref=$IMAGE:$CACHE_FROM$INSECURE"} \
  --export-cache "type=registry,ref=$IMAGE:$CACHE_REF,mode=$CACHE_MODE$INSECURE" \
  --metadata-file /tmp/metadata.json
digest=$(grep -o '"containerimage.digest": *"sha256:[a-f0-9]*"' /tmp/metadata.json | grep -o 'sha256:[a-f0-9]*')
echo "image digest: $digest"
half=""
if [ -n "${OTHER_ADDR:-}" ]; then
  wait "$other" || true
  echo "== the $OTHER_ARCH half, on the node «a ratos»"
  tail -n 40 /tmp/other.log || true
  if [ "$(cat /tmp/other.rc 2>/dev/null)" = 0 ]; then
    half=$(grep -o '"containerimage.digest": *"sha256:[a-f0-9]*"' /tmp/metadata-other.json | grep -o 'sha256:[a-f0-9]*' || true)
  fi
  if [ -n "$half" ]; then echo "$OTHER_ARCH digest: $half"; else echo "rendimiento: the $OTHER_ARCH half did not build: this image is for one architecture"; fi
fi
if [ -n "$half" ]; then
  printf '%s %s=%s' "$digest" "$OTHER_ARCH" "$half" > /dev/termination-log
else
  printf '%s' "$digest" > /dev/termination-log
fi
`

// --8<-- [end:scripts]

// --8<-- [start:buildkitFor]

// buildkitFor picks the pool daemon for key by rendezvous hashing with
// bounded loads (Mirrokni, Thorup and Zadimoghaddam, SODA 2018): the ready
// daemons are ranked by their hash with the key, as each key's stable
// favourite first, and the build goes to the first one with fewer builds
// than its share (cargaTope). Only the keys of a daemon that goes away move
// elsewhere, and two builds at once do not pile on one daemon while another
// is idle. Daemons on nodes that take no runs (BUILD_EXCLUDE_NODES, the
// Environment page's Capacity) are left out while another is there: an
// image then builds elsewhere, with the cache it keeps in the registry. It
// returns the address, the daemon's name and soltar, which the caller
// defers: it gives the daemon's place back when the build ends. Without a
// pool it returns the single BuildkitAddr, "" and a soltar that does
// nothing.
func (k *KubeExecutor) buildkitFor(ctx context.Context, key string) (string, string, func()) {
	nada := func() {}
	if k.BuildkitPool == "" {
		return k.BuildkitAddr, "", nada
	}
	res := k.Resolver
	if res == nil {
		res = net.DefaultResolver
	}
	lctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, srvs, err := res.LookupSRV(lctx, "buildkit", "tcp", k.BuildkitPool)
	if err != nil || len(srvs) == 0 {
		return k.BuildkitAddr, "", nada
	}
	// The daemons on nodes of another architecture (a node «a ratos») build
	// only an image's other half (buildkitOtro).
	var propios []*net.SRV
	for _, s := range srvs {
		if k.deArch(ctx, s.Target, archPrincipal) && !k.sinCI(ctx, s.Target) {
			propios = append(propios, s)
		}
	}
	if len(propios) == 0 {
		return k.BuildkitAddr, "", nada
	}
	srvs = propios
	if off := k.avoided(); len(off) > 0 {
		var on []*net.SRV
		for _, s := range srvs {
			if !slices.Contains(off, k.daemonNode(ctx, s.Target)) {
				on = append(on, s)
			}
		}
		if len(on) > 0 {
			srvs = on
		}
	}
	// One whose cache is being pruned is left out too, while another is there.
	var libres []*net.SRV
	for _, s := range srvs {
		if !k.sePoda(nombreDemonio(s.Target)) {
			libres = append(libres, s)
		}
	}
	if len(libres) > 0 {
		srvs = libres
	}
	hosts := make([]string, len(srvs))
	for i, s := range srvs {
		hosts[i] = strings.TrimSuffix(s.Target, ".")
	}
	k.cargaMu.Lock()
	if k.carga == nil {
		k.carga = map[string]int{}
	}
	i := escogerAcotado(hosts, key, k.carga)
	host := hosts[i]
	k.carga[host]++
	k.cargaMu.Unlock()
	var una sync.Once
	soltar := func() {
		una.Do(func() {
			k.cargaMu.Lock()
			defer k.cargaMu.Unlock()
			if k.carga[host]--; k.carga[host] <= 0 {
				delete(k.carga, host)
			}
		})
	}
	daemon, _, _ := strings.Cut(host, ".")
	return fmt.Sprintf("tcp://%s:%d", host, srvs[i].Port), daemon, soltar
}

// cargaHolgura is c in the bounded loads: a daemon takes a build while it
// has fewer than ⌈c × the average⌉, c = cargaNum/cargaDen = 1.25. Larger
// keeps more images on their favourite (warm cache), smaller spreads them
// more evenly.
const cargaNum, cargaDen = 5, 4

// cargaTope is how many builds a daemon may have before it takes another:
// ⌈c·activos/D⌉ with the builds active now (not counting the new one), and
// at least 1. Counting before the new one is the adjustment for few builds:
// with c = 1.25 and 2 to 5 daemons, each takes one before any takes a
// second (3 builds on 3 daemons included), and a daemon still never has
// more than ⌈c·N/D⌉ of N builds.
func cargaTope(activos, d int) int {
	t := (cargaNum*activos + cargaDen*d - 1) / (cargaDen * d)
	return max(t, 1)
}

// hrw is a daemon's rendezvous score for key (FNV-1a 64 of "daemon|key").
func hrw(host, key string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(host + "|" + key))
	return h.Sum64()
}

// escogerAcotado is the index of the host key goes to: the first, by
// rendezvous score, with fewer builds in carga than cargaTope. Without load
// it is the host of the highest score, key's favourite.
func escogerAcotado(hosts []string, key string, carga map[string]int) int {
	orden := make([]int, len(hosts))
	punto := make([]uint64, len(hosts))
	activos := 0
	for i, h := range hosts {
		orden[i], punto[i] = i, hrw(h, key)
		activos += carga[h]
	}
	sort.SliceStable(orden, func(a, b int) bool { return punto[orden[a]] > punto[orden[b]] })
	tope := cargaTope(activos, len(hosts))
	for _, i := range orden {
		if carga[hosts[i]] < tope {
			return i
		}
	}
	// Not reached: D·tope > activos, so one has room. The favourite, then.
	return orden[0]
}

// --8<-- [end:buildkitFor]

// buildkitOtro is a ready pool daemon on a node of the other architecture
// (a node «a ratos» that is on), for an image's other half: its address and
// name, "" when there is none.
func (k *KubeExecutor) buildkitOtro(ctx context.Context, key string) (string, string) {
	if k.BuildkitPool == "" {
		return "", ""
	}
	res := k.Resolver
	if res == nil {
		res = net.DefaultResolver
	}
	lctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, srvs, err := res.LookupSRV(lctx, "buildkit", "tcp", k.BuildkitPool)
	if err != nil {
		return "", ""
	}
	var best *net.SRV
	var bestScore uint64
	for _, s := range srvs {
		if !k.deArch(ctx, s.Target, archOtra(archPrincipal)) || k.sinCI(ctx, s.Target) || k.ajustesDe(k.daemonNode(ctx, s.Target)).SinOtraMitad {
			continue
		}
		h := fnv.New64a()
		h.Write([]byte(strings.TrimSuffix(s.Target, ".") + "|" + key))
		if score := h.Sum64(); best == nil || score > bestScore {
			best, bestScore = s, score
		}
	}
	if best == nil {
		return "", ""
	}
	host := strings.TrimSuffix(best.Target, ".")
	daemon, _, _ := strings.Cut(host, ".")
	return fmt.Sprintf("tcp://%s:%d", host, best.Port), daemon
}

// nodoDe is the node of the pool daemon at a BuildKit address
// (tcp://<pod>.<service>.<namespace>.svc…:<port>), "" when it cannot tell.
func (k *KubeExecutor) nodoDe(ctx context.Context, addr string) string {
	host := strings.TrimPrefix(addr, "tcp://")
	if i := strings.LastIndex(host, ":"); i > 0 {
		host = host[:i]
	}
	return k.daemonNode(ctx, host)
}

// daemonNode is the node a pool daemon's pod runs on ("" when it cannot
// tell): its SRV target is <pod>.<service>.<namespace>.svc….
func (k *KubeExecutor) daemonNode(ctx context.Context, target string) string {
	parts := strings.Split(strings.TrimSuffix(target, "."), ".")
	if len(parts) < 3 || k.Client == nil {
		return ""
	}
	p, err := k.Client.CoreV1().Pods(parts[2]).Get(ctx, parts[0], metav1.GetOptions{})
	if err != nil {
		return ""
	}
	return p.Spec.NodeName
}

// pod is the pod a step runs in. An init container clones the commit (with
// a short-lived token from a secret of the same name) into a shared
// workspace; then the step's container runs in the service's folder: the
// test command in the test image (with a throwaway Postgres beside it and a
// kept /cache when asked), buildctl driving a BuildKit daemon for a build,
// or the task's command with its environment and secrets for a task.
func (k *KubeExecutor) pod(name string, labels map[string]string, src Source, step Step, buildkit string, taskEnv ...corev1.EnvVar) (*corev1.Pod, error) {
	cloneURL, ref := src.CloneURL(), src.Ref()
	workdir := path.Join("/workspace/src", path.Clean(step.Path))
	if !strings.HasPrefix(workdir, "/workspace/src") {
		return nil, fmt.Errorf("step path %q escapes the workspace", step.Path)
	}
	ws := corev1.VolumeMount{Name: "workspace", MountPath: "/workspace"}
	// Kubernetes counts this from when the node takes the pod, pulls
	// included: the step's own clock (in ejecutar) is the one that ends it.
	deadline := int64(k.Timeout.Seconds())
	if step.Timeout > 0 && step.Timeout < k.Timeout {
		deadline = int64(step.Timeout.Seconds())
	}
	deadline += int64(k.StartWait.Seconds())
	clone := corev1.Container{
		Name:    "clone",
		Image:   k.GitImage,
		Command: []string{"sh", "-c", cloneScript},
		Env: []corev1.EnvVar{
			{Name: "CLONE_URL", Value: cloneURL},
			{Name: "REF", Value: ref},
			{Name: "GIT_TOKEN", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
				LocalObjectReference: corev1.LocalObjectReference{Name: name}, Key: "token"}}},
		},
		VolumeMounts: []corev1.VolumeMount{ws},
	}
	initContainers := []corev1.Container{clone}
	volumes := []corev1.Volume{{Name: "workspace", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}}}
	var cacheMount *corev1.VolumeMount
	var main corev1.Container
	switch step.Kind {
	case KindTest:
		res, err := taskResources(step.Resources)
		if err != nil {
			return nil, err
		}
		k.capCPU(&res)
		env := []corev1.EnvVar{{Name: "CI", Value: "true"}, {Name: "GIT_SHA", Value: src.SHA}}
		env = append(env, k.withDatabaseAndCache(step, &initContainers, &volumes, &cacheMount)...)
		main = corev1.Container{
			Name:       "step",
			Image:      step.Image,
			Command:    []string{"sh", "-c", step.Command},
			WorkingDir: workdir,
			Env:        append(env, sortedEnv(step.Env)...), // the test's own env wins
			Resources:  res,
		}
	case KindBuild:
		insecure := ""
		if k.InsecureRegistry {
			insecure = ",registry.insecure=true"
		}
		tag := imageTag(src)
		cacheRef, cacheFrom, cacheMode := buildCache(src)
		dockerArgs, railpackArgs := dockerArgs(step), railpackArgs(step)
		switch {
		case k.RailpackImage != "":
			initContainers = append(initContainers, corev1.Container{
				Name:    "plan",
				Image:   k.RailpackImage,
				Command: append([]string{"sh", "-c", planScript, "plan"}, railpackArgs...),
				Env: []corev1.EnvVar{
					{Name: "CONTEXT", Value: workdir},
					{Name: "DOCKERFILE", Value: step.Dockerfile},
					{Name: "BUILDER", Value: step.Builder},
					{Name: "START", Value: step.Start},
				},
				VolumeMounts: []corev1.VolumeMount{ws},
			})
		case step.Builder == "railpack":
			return nil, fmt.Errorf("build.builder is railpack but Railpack is not configured on this platform (RAILPACK_IMAGE)")
		}
		main = corev1.Container{
			Name:    "step",
			Image:   k.BuildImage,
			Command: append([]string{"sh", "-c", buildScript, "build"}, dockerArgs...),
			Env: []corev1.EnvVar{
				{Name: "RAILPACK_FRONTEND", Value: k.RailpackFrontend},
				{Name: "BUILDKIT_ADDR", Value: buildkit},
				{Name: "CONTEXT", Value: workdir},
				{Name: "DOCKERFILE", Value: step.Dockerfile},
				{Name: "IMAGE", Value: step.Target},
				{Name: "TAG", Value: tag},
				{Name: "GIT_SHA", Value: src.SHA},
				{Name: "INSECURE", Value: insecure},
				{Name: "OTHER_ADDR", Value: step.otroBuildkit},
				{Name: "OTHER_ARCH", Value: archOtra(archPrincipal)},
				{Name: "MAIN_ARCH", Value: archPrincipal},
				{Name: "CACHE_REF", Value: cacheRef},
				{Name: "CACHE_FROM", Value: cacheFrom},
				{Name: "CACHE_MODE", Value: cacheMode},
			},
		}
	case KindTask:
		env := []corev1.EnvVar{{Name: "CI", Value: "true"}, {Name: "GIT_SHA", Value: src.SHA},
			{Name: "GIT_BRANCH", Value: src.Branch}, {Name: "RENDIMIENTO_APP", Value: step.App}}
		env = append(env, k.withDatabaseAndCache(step, &initContainers, &volumes, &cacheMount)...)
		env = append(env, sortedEnv(step.Env)...)
		res, err := taskResources(step.Resources)
		if err != nil {
			return nil, err
		}
		k.capCPU(&res)
		main = corev1.Container{
			Name:       "step",
			Image:      step.Image,
			Command:    []string{"sh", "-c", step.Command},
			WorkingDir: workdir,
			Env:        append(env, taskEnv...), // secrets last: they win over env
			Resources:  res,
		}
	default:
		return nil, fmt.Errorf("unknown step kind %q", step.Kind)
	}
	main.VolumeMounts = []corev1.VolumeMount{ws}
	if cacheMount != nil {
		main.VolumeMounts = append(main.VolumeMounts, *cacheMount)
	}
	main.TerminationMessagePolicy = corev1.TerminationMessageReadFile
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: k.Namespace, Labels: labels},
		Spec: corev1.PodSpec{
			RestartPolicy:                corev1.RestartPolicyNever,
			Affinity:                     k.affinity(),
			ActiveDeadlineSeconds:        &deadline,
			AutomountServiceAccountToken: ptr(false),
			InitContainers:               initContainers,
			Containers:                   []corev1.Container{main},
			Volumes:                      volumes,
		},
	}, nil
}

// imageTag is the tag a build pushes: the commit, short.
func imageTag(src Source) string {
	tag := src.SHA
	if len(tag) > 12 {
		tag = tag[:12]
	}
	if tag == "" {
		tag = "latest"
	}
	return tag
}

// dockerArgs passes a build step's build args to the Dockerfile frontend.
func dockerArgs(step Step) []string {
	var args []string
	for _, key := range sortedKeys(step.BuildArgs) {
		args = append(args, "--opt", "build-arg:"+key+"="+step.BuildArgs[key])
	}
	return args
}

// railpackArgs passes a build step's build args to railpack prepare.
func railpackArgs(step Step) []string {
	var args []string
	for _, key := range sortedKeys(step.BuildArgs) {
		args = append(args, "--env", key+"="+step.BuildArgs[key])
	}
	return args
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// withDatabaseAndCache adds what a test or task asked for to its pod: the
// throwaway Postgres (an init container) and the kept /cache volume. It
// returns their environment variables.
func (k *KubeExecutor) withDatabaseAndCache(step Step, initContainers *[]corev1.Container, volumes *[]corev1.Volume, cacheMount **corev1.VolumeMount) []corev1.EnvVar {
	var env []corev1.EnvVar
	if step.Postgres {
		env = append(env, corev1.EnvVar{Name: "DATABASE_URL", Value: testDatabaseURL})
		*initContainers = append(*initContainers, k.testPostgres())
	}
	if step.Cache {
		env = append(env, cacheEnv...)
		*cacheMount = &corev1.VolumeMount{Name: "cache", MountPath: "/cache"}
		*volumes = append(*volumes, corev1.Volume{Name: "cache", VolumeSource: corev1.VolumeSource{
			PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: cacheName(step)}}})
	}
	return env
}

// testDatabaseURL is the address of a test's throwaway Postgres.
const testDatabaseURL = "postgres://postgres:test@127.0.0.1:5432/test?sslmode=disable"

// testPostgres is the database of a test with postgres: true: a sidecar
// (an init container that keeps running) that the tests start after, once
// it accepts connections, and that stops when they end. Its data lives in
// the container and is gone with the pod.
func (k *KubeExecutor) testPostgres() corev1.Container {
	return corev1.Container{
		Name:          "postgres",
		Image:         k.PostgresImage,
		RestartPolicy: ptr(corev1.ContainerRestartPolicyAlways),
		Env:           []corev1.EnvVar{{Name: "POSTGRES_PASSWORD", Value: "test"}, {Name: "POSTGRES_DB", Value: "test"}},
		// Over TCP: the image's first-start setup listens only on its socket.
		StartupProbe: &corev1.Probe{
			ProbeHandler:  corev1.ProbeHandler{Exec: &corev1.ExecAction{Command: []string{"pg_isready", "-U", "postgres", "-h", "127.0.0.1"}}},
			PeriodSeconds: 2, FailureThreshold: 90,
		},
		Resources: corev1.ResourceRequirements{
			Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("50m"), corev1.ResourceMemory: resource.MustParse("128Mi")},
			Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("1Gi")},
		},
	}
}

// cacheEnv points the usual tool caches at a test's /cache.
var cacheEnv = []corev1.EnvVar{
	{Name: "XDG_CACHE_HOME", Value: "/cache"},
	{Name: "GOCACHE", Value: "/cache/go-build"},
	{Name: "GOMODCACHE", Value: "/cache/go-mod"},
	{Name: "npm_config_cache", Value: "/cache/npm"},
	{Name: "PIP_CACHE_DIR", Value: "/cache/pip"},
}

// CacheAppLabel marks the cache volumes of an app's tests, so deleting the
// app deletes them.
const CacheAppLabel = "rendimiento.ai/cache-of"

// cacheName is the volume kept between runs of a test step: one per app,
// step and slot. The first slot's is cache-<app>-<step>, as it always was
// (cache-shop-web), when it fits in 63 characters. A name cut to fit, or of
// another slot, ends with the slot's number and 8 characters of a hash of
// the app, the step and the slot (cache-shop-web-2-1f3a9c0e), as Kubernetes
// names what it generates: two long names that begin alike, or the step web
// in its second slot and the step web-2 in its first, no longer share one
// volume.
func cacheName(step Step) string {
	n := nonName.ReplaceAllString(strings.ToLower("cache-"+step.App+"-"+strings.TrimSuffix(step.ID, ":test")), "-")
	if step.CacheSlot == 0 && len(n) <= 63 {
		return strings.TrimRight(n, "-")
	}
	sum := sha256.Sum256([]byte(step.App + "\x00" + step.ID + "\x00" + strconv.Itoa(step.CacheSlot)))
	suffix := "-" + hex.EncodeToString(sum[:])[:8]
	if step.CacheSlot > 0 {
		suffix = fmt.Sprintf("-%d%s", step.CacheSlot+1, suffix)
	}
	if len(n) > 63-len(suffix) {
		n = n[:63-len(suffix)]
	}
	return strings.TrimRight(n, "-") + suffix
}

// ensureCache creates the step's cache volume the first time it runs.
func (k *KubeExecutor) ensureCache(ctx context.Context, step Step) error {
	size, err := resource.ParseQuantity(k.CacheSize)
	if err != nil {
		return fmt.Errorf("cache size: %v", err)
	}
	pvc := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: cacheName(step), Namespace: k.Namespace,
			Labels: map[string]string{"app.kubernetes.io/managed-by": "rendimiento", CacheAppLabel: nonName.ReplaceAllString(step.App, "-")}},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
			Resources:   corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: size}},
		},
	}
	if k.CacheStorageClass != "" {
		pvc.Spec.StorageClassName = &k.CacheStorageClass
	}
	return transientRetry(ctx, func() error {
		_, err := k.Client.CoreV1().PersistentVolumeClaims(k.Namespace).Create(ctx, pvc, metav1.CreateOptions{})
		if apierrors.IsAlreadyExists(err) {
			return nil
		}
		return err
	})
}

// cacheWait is how long a test with a cache waits for room on the node
// that keeps the cache before it starts over with an empty one.
var cacheWait = 3 * time.Minute

// cacheBusyWait is how much longer it waits when that node is only busy
// (its CPU or memory taken by other runs' steps, which end in minutes).
var cacheBusyWait = 10 * time.Minute

// createPod creates the step's pod, retrying brief API errors.
func (k *KubeExecutor) createPod(ctx context.Context, pod *corev1.Pod) error {
	return transientRetry(ctx, func() error {
		_, err := k.Client.CoreV1().Pods(k.Namespace).Create(ctx, pod, metav1.CreateOptions{})
		if apierrors.IsAlreadyExists(err) {
			return nil // an earlier attempt got through after all
		}
		return err
	})
}

// unschedulable is the scheduler's reason when it found no node for the
// pod, or "".
func unschedulable(p *corev1.Pod) string {
	for _, c := range p.Status.Conditions {
		if c.Type == corev1.PodScheduled && c.Status == corev1.ConditionFalse && c.Reason == corev1.PodReasonUnschedulable {
			return c.Message
		}
	}
	return ""
}

// stuckOnCache waits up to wait for the pod to get a node. It returns the
// scheduler's reason when the pod is still waiting because its volume is
// on a node with no room, and "" once it has a node or waits for anything
// else.
func (k *KubeExecutor) stuckOnCache(ctx context.Context, pod string, wait time.Duration) (string, error) {
	deadline := time.Now().Add(wait)
	for {
		p, err := k.Client.CoreV1().Pods(k.Namespace).Get(ctx, pod, metav1.GetOptions{})
		if err != nil {
			return "", err
		}
		if p.Spec.NodeName != "" {
			return "", nil
		}
		if !time.Now().Before(deadline) {
			if why := unschedulable(p); strings.Contains(why, "PersistentVolume's node affinity") {
				return why, nil
			}
			return "", nil
		}
		select {
		case <-ctx.Done():
			return "", nil
		case <-time.After(time.Second):
		}
	}
}

// cacheInUseWait is how long a test waits for another run's test to let
// its cache go, before it runs without one.
var cacheInUseWait = 10 * time.Minute

// freeCache is the first of the step's caches (it keeps slots of them) that
// no other test has, set aside for pod until soltarCache; false when every
// one is taken. Two runs' tests that pick in the same second used to see
// the same cache free, since their pods are made later, when the taquilla
// lets them: with Longhorn the second stuck on Multi-Attach, or both used
// one cache at once. Now this process sets each cache aside as it is
// picked; the cluster's pods still count, for tests from before a restart.
func (k *KubeExecutor) freeCache(ctx context.Context, pod string, step Step, slots int) (int, bool) {
	for i := 0; i < slots; i++ {
		if slices.Contains(step.sinCaches, i) {
			continue
		}
		step.CacheSlot = i
		cache := cacheName(step)
		if !k.apartarCache(cache, pod) {
			continue
		}
		if k.cacheInUse(ctx, pod, step) {
			k.soltarCache(cache, pod)
			continue
		}
		return i, true
	}
	return 0, false
}

// quedaCache says whether the step may use any of its caches: a second try
// stays off the one that failed under the first.
func (s Step) quedaCache(slots int) bool {
	for i := 0; i < slots; i++ {
		if !slices.Contains(s.sinCaches, i) {
			return true
		}
	}
	return false
}

// apartarCache sets a cache volume aside for pod; false when another step
// of this process has it. One worker runs the queue at a time (the queue
// lock), so this process's steps are all the steps there are.
func (k *KubeExecutor) apartarCache(cache, pod string) bool {
	k.cacheMu.Lock()
	defer k.cacheMu.Unlock()
	if quien, ok := k.cachesTomadas[cache]; ok && quien != pod {
		return false
	}
	if k.cachesTomadas == nil {
		k.cachesTomadas = map[string]string{}
	}
	k.cachesTomadas[cache] = pod
	return true
}

// soltarCache gives a cache volume back, when pod has it.
func (k *KubeExecutor) soltarCache(cache, pod string) {
	k.cacheMu.Lock()
	defer k.cacheMu.Unlock()
	if k.cachesTomadas[cache] == pod {
		delete(k.cachesTomadas, cache)
	}
}

// waitCacheFree waits up to wait for one of the step's caches that no
// other test has, and says which; false when they are all still taken.
func (k *KubeExecutor) waitCacheFree(ctx context.Context, pod string, step Step, slots int, wait time.Duration) (int, bool) {
	deadline := time.Now().Add(wait)
	for {
		if slot, free := k.freeCache(ctx, pod, step, slots); free {
			return slot, true
		}
		if !time.Now().Before(deadline) {
			return 0, false
		}
		select {
		case <-ctx.Done():
			return 0, false
		case <-time.After(5 * time.Second):
		}
	}
}

// withoutCache gives a test's pod an empty folder at /cache instead of the
// cache volume.
func withoutCache(pod *corev1.Pod) {
	for i, v := range pod.Spec.Volumes {
		if v.Name == "cache" {
			pod.Spec.Volumes[i].VolumeSource = corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}
		}
	}
}

// cacheInUse says whether a pod other than pod (another run's test) has
// the step's cache volume (the one of its slot) mounted on a node. When the
// pods cannot be listed it is taken as in use: a test without its cache is
// slow, two on one cache are wrong.
func (k *KubeExecutor) cacheInUse(ctx context.Context, pod string, step Step) bool {
	l, err := k.Client.CoreV1().Pods(k.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return true
	}
	for _, p := range l.Items {
		if p.Name == pod || p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed {
			continue
		}
		if slices.Contains(limpiando(&p), cacheName(step)) {
			return true // a cleaning (of an earlier process too) is removing it, or will
		}
		if p.Spec.NodeName == "" {
			continue
		}
		for _, v := range p.Spec.Volumes {
			if usaCache(v, step) {
				return true
			}
		}
	}
	return false
}

// deletePod deletes a pod and waits until it is gone.
func (k *KubeExecutor) deletePod(ctx context.Context, pod string) error {
	pods := k.Client.CoreV1().Pods(k.Namespace)
	if err := pods.Delete(ctx, pod, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	for {
		if _, err := pods.Get(ctx, pod, metav1.GetOptions{}); apierrors.IsNotFound(err) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// dropCache deletes the waiting pod and the step's cache volume, and waits
// until both are gone, so the next pod gets a new volume on whichever node
// has room.
func (k *KubeExecutor) dropCache(ctx context.Context, pod string, step Step) error {
	pods := k.Client.CoreV1().Pods(k.Namespace)
	pvcs := k.Client.CoreV1().PersistentVolumeClaims(k.Namespace)
	if err := pods.Delete(ctx, pod, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	if err := pvcs.Delete(ctx, cacheName(step), metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	for {
		_, errPod := pods.Get(ctx, pod, metav1.GetOptions{})
		_, errPVC := pvcs.Get(ctx, cacheName(step), metav1.GetOptions{})
		if apierrors.IsNotFound(errPod) && apierrors.IsNotFound(errPVC) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the old cache was not removed in time")
		case <-time.After(time.Second):
		}
	}
}

// DeleteCaches removes the cache volumes of an app's tests, and its
// coding agent's sandbox cache.
func (k *KubeExecutor) DeleteCaches(ctx context.Context, app string) error {
	pvcs := k.Client.CoreV1().PersistentVolumeClaims(k.Namespace)
	for _, label := range []string{CacheAppLabel, SandboxCacheLabel} {
		l, err := pvcs.List(ctx, metav1.ListOptions{LabelSelector: label + "=" + nonName.ReplaceAllString(app, "-")})
		if err != nil {
			return err
		}
		for _, c := range l.Items {
			if err := pvcs.Delete(ctx, c.Name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
				return err
			}
		}
	}
	return nil
}

// sortedEnv turns a map into environment variables in a fixed order, so the
// same step always makes the same pod.
func sortedEnv(m map[string]string) []corev1.EnvVar {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	env := make([]corev1.EnvVar, 0, len(keys))
	for _, key := range keys {
		env = append(env, corev1.EnvVar{Name: key, Value: m[key]})
	}
	return env
}

// cacheGrace is how long a kubelet may keep saying it could not sync its
// cache of the pod's secrets before the step fails: it retries by itself, and
// the error passes once its watch on the API server is back (seen on main's
// run 1953, twice, with every node fine minutes later).
var cacheGrace = 2 * time.Minute

// pullGrace is how long an image may keep failing to download for the
// network before the step fails: the kubelet tries again by itself, after 10,
// 20, 40 and 80 seconds, and a name that did not resolve once does the next
// time (seen on run 3271 of an app: failed at once, downloaded 14 seconds
// later).
var pullGrace = 3 * time.Minute

// waitStarted blocks until the container is running or has terminated. An
// image that cannot be downloaded fails at once (it does not exist, or its
// registry wants a password), unless it was the network: then the kubelet
// has pullGrace to get it.
func (k *KubeExecutor) waitStarted(ctx context.Context, pod, container string) error {
	var cacheSince, pullSince time.Time
	var pullError string // what the network said, which the back-off may not repeat
	for {
		p, err := k.Client.CoreV1().Pods(k.Namespace).Get(ctx, pod, metav1.GetOptions{})
		if err != nil {
			return err
		}
		statuses := append(append([]corev1.ContainerStatus{}, p.Status.InitContainerStatuses...), p.Status.ContainerStatuses...)
		for _, cs := range statuses {
			if cs.Name != container {
				continue
			}
			if cs.State.Running != nil || cs.State.Terminated != nil {
				return nil
			}
			w := cs.State.Waiting
			if w != nil && w.Reason == "CreateContainerConfigError" && strings.Contains(w.Message, "failed to sync") {
				if cacheSince.IsZero() {
					cacheSince = time.Now()
				}
				if time.Since(cacheSince) < cacheGrace {
					continue
				}
			}
			if w != nil && (w.Reason == "ErrImagePull" || w.Reason == "ImagePullBackOff") {
				if imagenSinRed(w.Message) {
					pullError = w.Message
					if pullSince.IsZero() {
						pullSince = time.Now()
					}
				}
				// Kubelets before 1.32 say only «Back-off pulling image "x"» between tries.
				if pullError != "" && (imagenSinRed(w.Message) || soloEspera(w.Message)) {
					if time.Since(pullSince) < pullGrace {
						continue
					}
					return fmt.Errorf("%s: the network failed for %s: %s", w.Reason, pullGrace, pullError)
				}
			}
			if w != nil && (w.Reason == "ErrImagePull" || w.Reason == "ImagePullBackOff" || w.Reason == "InvalidImageName" || w.Reason == "CreateContainerConfigError") {
				return fmt.Errorf("%s: %s", w.Reason, w.Message)
			}
		}
		if p.Status.Phase == corev1.PodFailed || p.Status.Phase == corev1.PodSucceeded {
			return nil
		}
		select {
		case <-ctx.Done():
			if why := unschedulable(p); why != "" {
				return fmt.Errorf("timed out waiting for container to start: no node could take it: %s", why)
			}
			return fmt.Errorf("timed out waiting for container to start")
		case <-time.After(time.Second):
		}
	}
}

// streamLogs copies a container's log to w as it is written, until the
// container ends. Two kubelet habits are handled:
//   - Some keep the stream open after the container ended (seen on some nodes,
//     for minutes): once the container is done, the stream gets streamGrace to
//     finish, and then it is closed.
//   - Some let a stream go mute after a long silence of the step (seen on
//     a GPU node, run 1955: 29 minutes compiling, and the log stopped at line 12
//     while the step went on). After streamStall without a byte, the whole log
//     is read once: if it grew, what was missed is written and the stream is
//     opened again from there. When the container ends, the same read fills
//     in whatever the stream did not bring.
func (k *KubeExecutor) streamLogs(ctx context.Context, pod, container string, w io.Writer) error {
	c := &contado{w: w, ultimo: time.Now()}
	for {
		reabrir, err := k.seguirLog(ctx, pod, container, c)
		if !reabrir {
			return err
		}
	}
}

// seguirLog follows one stream of the log from c's offset. It says whether
// the stream went mute while the log grew, so it must be opened again.
func (k *KubeExecutor) seguirLog(ctx context.Context, pod, container string, c *contado) (bool, error) {
	sctx, cancel := context.WithCancel(ctx)
	defer cancel()
	rc, err := k.leerLog(sctx, pod, container, true)
	if err != nil {
		return false, err
	}
	defer rc.Close()
	saltar := c.n()
	done := make(chan error, 1)
	go func() {
		if _, err := io.CopyN(io.Discard, rc, saltar); err != nil {
			done <- err
			return
		}
		_, err := io.Copy(c, rc)
		done <- err
	}()
	cerrar := func() {
		cancel()
		_ = rc.Close()
		<-done
	}
	tick := time.NewTicker(streamPoll)
	defer tick.Stop()
	// A stream that ended while the container still runs was closed under
	// it (seen on a GPU node, run 1961: every UI-test log ended after its
	// first quiet minutes, with the tests going on): it is opened again from
	// where it was, after a poll so a stream that keeps ending does not spin.
	fin := func(err error) (bool, error) {
		if err != nil {
			return false, err
		}
		if !k.containerEnded(ctx, pod, container) {
			select {
			case <-ctx.Done():
				return false, ctx.Err()
			case <-time.After(streamPoll):
			}
			return true, nil
		}
		k.completarLog(ctx, pod, container, c)
		return false, nil
	}
	for {
		select {
		case err := <-done:
			return fin(err)
		case <-tick.C:
			if k.containerEnded(ctx, pod, container) {
				select {
				case err := <-done:
					return fin(err)
				case <-time.After(streamGrace):
					cerrar()
					if !k.completarLog(ctx, pod, container, c) {
						fmt.Fprintf(c, "rendimiento: the log stream stayed open after the container ended; went on\n")
					}
					return false, nil
				}
			}
			if c.callado() < streamStall {
				continue
			}
			c.toque()
			if creció, err := k.creceLog(ctx, pod, container, c); err == nil && creció {
				cerrar()
				k.completarLog(ctx, pod, container, c)
				return true, nil
			}
		}
	}
}

// creceLog says whether the container's whole log is longer than what came.
func (k *KubeExecutor) creceLog(ctx context.Context, pod, container string, c *contado) (bool, error) {
	rc, err := k.leerLog(ctx, pod, container, false)
	if err != nil {
		return false, err
	}
	defer rc.Close()
	n, err := io.Copy(io.Discard, rc)
	return n > c.n(), err
}

// completarLog reads the whole log once and writes what c has not got yet. It
// says whether it could.
func (k *KubeExecutor) completarLog(ctx context.Context, pod, container string, c *contado) bool {
	rc, err := k.leerLog(ctx, pod, container, false)
	if err != nil {
		return false
	}
	defer rc.Close()
	if _, err := io.CopyN(io.Discard, rc, c.n()); err != nil {
		return err == io.EOF
	}
	_, err = io.Copy(c, rc)
	return err == nil
}

// leerLog opens a container's log, following it or whole as it is now.
func (k *KubeExecutor) leerLog(ctx context.Context, pod, container string, follow bool) (io.ReadCloser, error) {
	if k.logFuente != nil {
		return k.logFuente(ctx, pod, container, follow)
	}
	return k.Client.CoreV1().Pods(k.Namespace).GetLogs(pod, &corev1.PodLogOptions{Container: container, Follow: follow}).Stream(ctx)
}

// contado counts what was written to w, and when the last byte came.
type contado struct {
	mu      sync.Mutex
	w       io.Writer
	escrito int64
	ultimo  time.Time
}

func (c *contado) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n, err := c.w.Write(p)
	c.escrito += int64(n)
	if n > 0 {
		c.ultimo = time.Now()
	}
	return n, err
}

func (c *contado) n() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.escrito
}

func (c *contado) callado() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Since(c.ultimo)
}

// toque restarts the silence, so a quiet step's whole log is read once every
// streamStall, not on every poll.
func (c *contado) toque() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ultimo = time.Now()
}

// How often a log stream checks that its container still runs, how long it
// waits for the rest of the log once it ended, and how long a silent stream
// goes before the whole log is read to see whether it went mute.
var (
	streamPoll  = 5 * time.Second
	streamGrace = 10 * time.Second
	streamStall = 2 * time.Minute
)

// containerEnded says whether a pod's container (or init container) has
// terminated.
func (k *KubeExecutor) containerEnded(ctx context.Context, pod, container string) bool {
	p, err := k.Client.CoreV1().Pods(k.Namespace).Get(ctx, pod, metav1.GetOptions{})
	if err != nil {
		return apierrors.IsNotFound(err)
	}
	if p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed {
		return true
	}
	for _, cs := range append(append([]corev1.ContainerStatus{}, p.Status.InitContainerStatuses...), p.Status.ContainerStatuses...) {
		if cs.Name == container {
			return cs.State.Terminated != nil
		}
	}
	return false
}

// waitDone polls the pod every second until it succeeds or fails, or the
// step's time runs out.
func (k *KubeExecutor) waitDone(ctx context.Context, name string) (*corev1.Pod, error) {
	for {
		p, err := k.Client.CoreV1().Pods(k.Namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return nil, err
		}
		if p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed {
			return p, nil
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("step timed out after %s", k.Timeout)
		case <-time.After(time.Second):
		}
	}
}

// terminationSummary says why a pod failed: Kubernetes' reason (e.g.
// evicted), or the first container that exited with an error.
func terminationSummary(p *corev1.Pod) string {
	if p.Status.Reason != "" {
		return p.Status.Reason + ": " + p.Status.Message
	}
	statuses := append(append([]corev1.ContainerStatus{}, p.Status.InitContainerStatuses...), p.Status.ContainerStatuses...)
	for _, cs := range statuses {
		if t := cs.State.Terminated; t != nil && t.ExitCode != 0 {
			return fmt.Sprintf("%s exited with code %d", cs.Name, t.ExitCode)
		}
	}
	return string(p.Status.Phase)
}

// capCPU lowers a step's CPU request to the most the Environment page
// allows; its limit, if any, is left alone, so it still uses free cores.
func (k *KubeExecutor) capCPU(res *corev1.ResourceRequirements) {
	if k.Limits == nil {
		return
	}
	_, most := k.Limits()
	if q, ok := res.Requests[corev1.ResourceCPU]; ok && most > 0 && q.MilliValue() > most {
		res.Requests[corev1.ResourceCPU] = *resource.NewMilliQuantity(most, resource.DecimalSI)
	}
}

// nodesOff are the nodes step pods stay off: BUILD_EXCLUDE_NODES and those
// the Environment page turned off.
func (k *KubeExecutor) nodesOff() []string {
	out := append([]string{}, k.ExcludeNodes...)
	if k.Limits != nil {
		more, _ := k.Limits()
		for _, n := range more {
			if !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	return out
}

// avoided are the nodes that take no runs and those busy now: the ones a
// BuildKit daemon is not picked from while another is ready.
func (k *KubeExecutor) avoided() []string {
	out := k.nodesOff()
	if k.Busy != nil {
		for _, n := range k.Busy() {
			if !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	return out
}

// affinity keeps step pods off the nodes that take no runs, and away from
// the busy ones when another node has room. Busy is only a preference: as
// a rule, a pod made while most nodes were busy waited forever for the one
// left, though the others eased a minute later.
func (k *KubeExecutor) affinity() *corev1.Affinity {
	off := k.nodesOff()
	var busy []string
	if k.Busy != nil {
		for _, n := range k.Busy() {
			if !slices.Contains(off, n) {
				busy = append(busy, n)
			}
		}
	}
	// A node labelled rendimiento.ai/construye=no takes no CI: a machine kept
	// for other work (one that serves a language model, say). Without the
	// label a node takes CI as before.
	req := []corev1.NodeSelectorRequirement{{Key: LabelConstruye, Operator: corev1.NodeSelectorOpNotIn, Values: []string{SinCI}}}
	if len(off) > 0 {
		req = append(req, corev1.NodeSelectorRequirement{Key: "kubernetes.io/hostname", Operator: corev1.NodeSelectorOpNotIn, Values: off})
	}
	na := &corev1.NodeAffinity{RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
		NodeSelectorTerms: []corev1.NodeSelectorTerm{{MatchExpressions: req}},
	}}
	if len(busy) > 0 {
		na.PreferredDuringSchedulingIgnoredDuringExecution = []corev1.PreferredSchedulingTerm{{
			Weight: 100,
			Preference: corev1.NodeSelectorTerm{MatchExpressions: []corev1.NodeSelectorRequirement{{
				Key: "kubernetes.io/hostname", Operator: corev1.NodeSelectorOpNotIn, Values: busy,
			}}},
		}}
	}
	return &corev1.Affinity{NodeAffinity: na}
}

// transientRetry retries API calls that failed for reasons that pass on
// their own: an overloaded API server (k3s's SQLite datastore answers
// "database is locked" under heavy I/O), timeouts, throttling.
func transientRetry(ctx context.Context, fn func() error) error {
	backoff := wait.Backoff{Steps: 6, Duration: 500 * time.Millisecond, Factor: 2, Jitter: 0.2}
	var last error
	err := wait.ExponentialBackoffWithContext(ctx, backoff, func(context.Context) (bool, error) {
		last = fn()
		switch {
		case last == nil:
			return true, nil
		case isTransient(last):
			return false, nil // try again
		}
		return false, last
	})
	if wait.Interrupted(err) {
		return last
	}
	return err
}

// isTransient reports errors from the API server worth trying again: it is
// busy, timed out or briefly unavailable (k3s's SQLite says "database is
// locked").
func isTransient(err error) bool {
	return apierrors.IsInternalError(err) || apierrors.IsServerTimeout(err) || apierrors.IsTimeout(err) ||
		apierrors.IsTooManyRequests(err) || apierrors.IsServiceUnavailable(err) ||
		strings.Contains(err.Error(), "database is locked")
}

// ptr returns a pointer to a copy of v.
func ptr[T any](v T) *T { return &v }
