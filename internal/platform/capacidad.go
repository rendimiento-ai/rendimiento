package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// CapacityHolder keeps the capacity set on the Environment page, read again
// every 15 seconds, so every process (the workers, the control service)
// follows a change within that time without a restart. With Kube, it also
// measures which nodes are busy then, and keeps steps and builds off them.
type CapacityHolder struct {
	Store interface {
		GetCapacity(ctx context.Context) (store.Capacity, error)
	}
	Kube kubernetes.Interface
	// Exclude are the nodes BUILD_EXCLUDE_NODES keeps off, never candidates.
	Exclude []string
	// Encendidos, when set, keeps when each node «a ratos» was on, for its
	// drawer's hours (only the stretches that change are written).
	Encendidos interface {
		MarcarEncendido(ctx context.Context, nodo string, on bool) error
	}
	// MetricsURL, when set, is a Prometheus-compatible store with
	// node-exporter's numbers: each node's disk is read from it once a
	// minute (Disco).
	MetricsURL string
	HTTP       *http.Client // nil: http.DefaultClient
	// BuildNamespace is where CI's pods run: what they reserve is CI's own,
	// not taken from it (Libres).
	BuildNamespace string
	v              atomic.Pointer[store.Capacity]
	busy           atomic.Pointer[[]string]
	// What the last measure found, to count on it what the taquilla sets
	// aside until the next one (Apartado).
	mu         sync.Mutex
	medida     map[string]carga // node → its last measure
	apartado   map[string][2]int64
	busyPct    int
	disco      atomic.Pointer[map[string]float64]
	discoTotal atomic.Pointer[map[string]int64]
	discoVisto time.Time
	visto      map[string]bool // nodes «a ratos»: on at the last measure
}

// DefaultBusyPercent is how full a node may be before it takes nothing new.
const DefaultBusyPercent = 85

// Run reads the capacity now and every 15 seconds until ctx ends, and
// measures the nodes each time.
func (h *CapacityHolder) Run(ctx context.Context) {
	for {
		if c, err := h.Store.GetCapacity(ctx); err == nil {
			h.Set(c)
		}
		h.measure(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(15 * time.Second):
		}
	}
}

// Set is a capacity just saved, followed at once in this process.
func (h *CapacityHolder) Set(c store.Capacity) { h.v.Store(&c) }

// Get is the capacity now (zero values before it was read).
func (h *CapacityHolder) Get() store.Capacity {
	if c := h.v.Load(); c != nil {
		return *c
	}
	return store.Capacity{}
}

// Busy are the nodes that were too full at the last measure.
func (h *CapacityHolder) Busy() []string {
	if b := h.busy.Load(); b != nil {
		return *b
	}
	return []string{}
}

// Runs is how many runs go at once and per app (zero: the environment's).
func (h *CapacityHolder) Runs() (workers, perApp int) {
	c := h.Get()
	return c.ParallelRuns, c.RunsPerApp
}

// Caches is how many caches each test keeps (zero: the default).
func (h *CapacityHolder) Caches() int { return h.Get().TestCaches }

// ARatos is what a node «a ratos» does while it is on, as its drawer sets
// it.
func (h *CapacityHolder) ARatos(node string) pipeline.AjustesARatos {
	a := h.Get().ARatos[node]
	return pipeline.AjustesARatos{SinOtraMitad: a.SinOtraMitad, SinPruebas: a.SinPruebas, SinReintento: a.SinReintento, Esperar: a.Esperar}
}

// Limits are the nodes turned off on the Environment page, which take
// nothing, and the most CPU a step asks for. The busy ones (Busy) are only
// avoided.
func (h *CapacityHolder) Limits() ([]string, int64) {
	c := h.Get()
	return append([]string{}, c.NodesOff...), c.StepCPUMillis
}

// NodeLoad is how full a node is, in percent: its CPU and its memory, each
// reserved by its pods' requests and in use (-1 when the metrics server does
// not say). Memory counts as much as CPU: a node with idle cores but its
// memory taken (a node serving a language model) makes a step
// crawl as surely as one with every core busy.
type NodeLoad struct {
	Name        string
	Reserved    int
	Used        int
	MemReserved int
	MemUsed     int
}

// BusyNodes are the loads at pct or more, CPU or memory, reserved or used. When every
// node is that full, the least full one is left out, so steps still go
// somewhere.
func BusyNodes(loads []NodeLoad, pct int) []string {
	if pct <= 0 {
		pct = DefaultBusyPercent
	}
	busy := []string{}
	if pct >= 100 || len(loads) == 0 {
		return busy
	}
	full := func(l NodeLoad) int { return max(l.Reserved, l.Used, l.MemReserved, l.MemUsed) }
	for _, l := range loads {
		if full(l) >= pct {
			busy = append(busy, l.Name)
		}
	}
	if len(busy) == len(loads) {
		least := slices.MinFunc(loads, func(a, b NodeLoad) int { return full(a) - full(b) })
		busy = slices.DeleteFunc(busy, func(n string) bool { return n == least.Name })
	}
	sort.Strings(busy)
	return busy
}

// carga is what a node had at the last measure: what its pods ask for and
// what it can give (milli-CPU and bytes), and what it used (-1: unknown).
type carga struct {
	cpu, mem, allocCPU, allocMem int64
	usedCPU, usedMem             int64
	ciCPU                        int64 // of cpu, what CI's own pods reserve
	arch                         string
}

// load is the node's NodeLoad with extra CPU and memory set aside on it.
func (c carga) load(name string, extraCPU, extraMem int64) NodeLoad {
	l := NodeLoad{Name: name, Reserved: int((c.cpu + extraCPU) * 100 / c.allocCPU), Used: -1, MemUsed: -1}
	if c.usedCPU >= 0 {
		l.Used = int(c.usedCPU * 100 / c.allocCPU)
	}
	if c.allocMem > 0 {
		l.MemReserved = int((c.mem + extraMem) * 100 / c.allocMem)
		if c.usedMem >= 0 {
			l.MemUsed = int(c.usedMem * 100 / c.allocMem)
		}
	}
	return l
}

// rebusy works out the busy nodes from the last measure plus what was set
// aside since. Called with h.mu held.
func (h *CapacityHolder) rebusy() {
	loads := make([]NodeLoad, 0, len(h.medida))
	for name, c := range h.medida {
		x := h.apartado[name]
		loads = append(loads, c.load(name, x[0], x[1]))
	}
	sort.Slice(loads, func(i, j int) bool { return loads[i].Name < loads[j].Name })
	busy := BusyNodes(loads, h.busyPct)
	h.busy.Store(&busy)
}

// Apartado is a step this process's taquilla just pinned to node, with what
// it asks for. Until the next measure sees its pod, it counts on that node:
// otherwise every step placed in the same 15 seconds would avoid the same
// busy nodes and pile onto the one that looked free (the herd effect of
// old information; Mitzenmacher, «How Useful Is Old Information?», 2000).
// A node the measure left out (it takes no runs) is ignored.
func (h *CapacityHolder) Apartado(node string, cpu, mem int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.medida[node]; !ok {
		return
	}
	if h.apartado == nil {
		h.apartado = map[string][2]int64{}
	}
	x := h.apartado[node]
	h.apartado[node] = [2]int64{x[0] + cpu, x[1] + mem}
	h.rebusy()
}

// reservado is what the pods ask of each node, counted as the taquilla
// counts it (pipeline.Pide: sidecars and init containers too); a pod the
// taquilla pinned that the scheduler has not bound yet counts on its node
// already. Pods on no node are left out.
func reservado(pods []corev1.Pod) (cpu, mem map[string]int64) {
	cpu, mem = map[string]int64{}, map[string]int64{}
	for i := range pods {
		node := pipeline.NodoFijado(&pods[i])
		if node == "" {
			continue
		}
		c, m := pipeline.Pide(&pods[i])
		cpu[node] += c
		mem[node] += m
	}
	return cpu, mem
}

// measure finds the busy nodes among those that take runs: not tainted
// against pods (the control plane), not cordoned, not turned off.
func (h *CapacityHolder) measure(ctx context.Context) {
	if h.Kube == nil {
		return
	}
	c := h.Get()
	nodes, err := h.Kube.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return
	}
	pods, err := h.Kube.CoreV1().Pods("").List(ctx, metav1.ListOptions{FieldSelector: "status.phase!=Succeeded,status.phase!=Failed"})
	if err != nil {
		return
	}
	reserved, memReserved := reservado(pods.Items)
	var ciPods []corev1.Pod
	for _, p := range pods.Items {
		if h.BuildNamespace != "" && p.Namespace == h.BuildNamespace {
			ciPods = append(ciPods, p)
		}
	}
	ciReserved, _ := reservado(ciPods)
	h.marcar(ctx, nodes.Items)
	if time.Since(h.discoVisto) >= time.Minute {
		h.discoVisto = time.Now()
		h.medirDisco(ctx, nodes.Items)
	}
	used, memUsed := h.nodeUse(ctx)
	medida := map[string]carga{}
	for _, n := range nodes.Items {
		if n.Spec.Unschedulable || slices.Contains(c.NodesOff, n.Name) || slices.Contains(h.Exclude, n.Name) || n.Labels[pipeline.LabelConstruye] == pipeline.SinCI ||
			slices.ContainsFunc(n.Spec.Taints, func(t corev1.Taint) bool { return t.Effect == corev1.TaintEffectNoSchedule }) {
			continue
		}
		alloc := n.Status.Allocatable.Cpu().MilliValue()
		if alloc <= 0 {
			continue
		}
		cg := carga{cpu: reserved[n.Name], mem: memReserved[n.Name], allocCPU: alloc, allocMem: n.Status.Allocatable.Memory().Value(), usedCPU: -1, usedMem: -1, ciCPU: ciReserved[n.Name], arch: n.Labels[corev1.LabelArchStable]}
		if u, ok := used[n.Name]; ok {
			cg.usedCPU = u
		}
		if u, ok := memUsed[n.Name]; ok {
			cg.usedMem = u
		}
		medida[n.Name] = cg
	}
	// This measure sees the pods set aside before it: they start over.
	h.mu.Lock()
	h.medida, h.apartado, h.busyPct = medida, nil, c.BusyPercent
	h.rebusy()
	h.mu.Unlock()
}

// Libres is, for each node that takes runs, the milli-CPU it could give CI
// under the busy limit: its allocatable share up to that percent, less
// what pods other than CI's reserve (encargo 128). Empty before the first
// measure.
func (h *CapacityHolder) Libres() map[string]int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	pct := int64(h.busyPct)
	if pct <= 0 {
		pct = DefaultBusyPercent
	}
	out := map[string]int64{}
	for n, c := range h.medida {
		out[n] = max(c.allocCPU*pct/100-(c.cpu-c.ciCPU), 0)
	}
	return out
}

// Mayor is the most CPU (milli) and memory a node of arch that takes runs
// can give: no step can ask for more (encargo 189). Zero when none is known.
func (h *CapacityHolder) Mayor(arch string) (cpu, mem int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, c := range h.medida {
		if c.arch == arch {
			cpu, mem = max(cpu, c.allocCPU), max(mem, c.allocMem)
		}
	}
	return cpu, mem
}

// Disco is the share of the node's root disk free (0 to 1) at the last
// measure; false when it is not known (no METRICS_URL, or no node-exporter
// on that node).
func (h *CapacityHolder) Disco(node string) (float64, bool) {
	if d := h.disco.Load(); d != nil {
		l, ok := (*d)[node]
		return l, ok
	}
	return 0, false
}

// DiscoTotal is the size of the node's root disk at the last measure; false
// when it is not known.
func (h *CapacityHolder) DiscoTotal(node string) (int64, bool) {
	if d := h.discoTotal.Load(); d != nil {
		t, ok := (*d)[node]
		return t, ok
	}
	return 0, false
}

// medirDisco reads each node's root filesystem from node-exporter's numbers
// in MetricsURL, matched to the node by its internal IP. A failed read
// keeps the last one.
func (h *CapacityHolder) medirDisco(ctx context.Context, nodes []corev1.Node) {
	if h.MetricsURL == "" {
		return
	}
	const fs = `{mountpoint="/",fstype!~"tmpfs|overlay|squashfs"}`
	tam, err := h.instantanea(ctx, "node_filesystem_size_bytes"+fs)
	if err != nil {
		return
	}
	libre, err := h.instantanea(ctx, "node_filesystem_avail_bytes"+fs)
	if err != nil {
		return
	}
	out, totales := map[string]float64{}, map[string]int64{}
	for _, n := range nodes {
		for _, a := range n.Status.Addresses {
			if a.Type != corev1.NodeInternalIP {
				continue
			}
			if t, l := tam[a.Address], libre[a.Address]; t > 0 {
				out[n.Name], totales[n.Name] = l/t, int64(t)
			}
		}
	}
	h.disco.Store(&out)
	h.discoTotal.Store(&totales)
}

// instantanea is an instant query's values by their instance's host.
func (h *CapacityHolder) instantanea(ctx context.Context, q string) (map[string]float64, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(h.MetricsURL, "/")+"/api/v1/query?query="+url.QueryEscape(q), nil)
	if err != nil {
		return nil, err
	}
	c := h.HTTP
	if c == nil {
		c = http.DefaultClient
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("metrics: %s", resp.Status)
	}
	var r struct {
		Data struct {
			Result []struct {
				Metric map[string]string `json:"metric"`
				Value  [2]any            `json:"value"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&r); err != nil {
		return nil, err
	}
	out := map[string]float64{}
	for _, s := range r.Data.Result {
		host := s.Metric["instance"]
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		v, _ := s.Value[1].(string)
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			out[host] = f
		}
	}
	return out, nil
}

// marcar writes when a node «a ratos» comes on or goes off.
func (h *CapacityHolder) marcar(ctx context.Context, nodes []corev1.Node) {
	if h.Encendidos == nil {
		return
	}
	if h.visto == nil {
		h.visto = map[string]bool{}
	}
	for _, n := range nodes {
		if n.Labels[pipeline.TaintARatos] != "true" {
			continue
		}
		on := slices.ContainsFunc(n.Status.Conditions, func(c corev1.NodeCondition) bool {
			return c.Type == corev1.NodeReady && c.Status == corev1.ConditionTrue
		})
		if antes, ok := h.visto[n.Name]; ok && antes == on {
			continue
		}
		if h.Encendidos.MarcarEncendido(ctx, n.Name, on) == nil {
			h.visto[n.Name] = on
		}
	}
}

// nodeUse is each node's CPU in use (thousandths of a core) and memory in
// use (bytes), from the metrics server; empty without it.
func (h *CapacityHolder) nodeUse(ctx context.Context) (map[string]int64, map[string]int64) {
	out, mem := map[string]int64{}, map[string]int64{}
	raw, err := h.Kube.CoreV1().RESTClient().Get().AbsPath("/apis/metrics.k8s.io/v1beta1/nodes").DoRaw(ctx)
	if err != nil {
		return out, mem
	}
	var list struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Usage struct {
				CPU    string `json:"cpu"`
				Memory string `json:"memory"`
			} `json:"usage"`
		} `json:"items"`
	}
	if json.Unmarshal(raw, &list) != nil {
		return out, mem
	}
	for _, it := range list.Items {
		if q, err := resource.ParseQuantity(it.Usage.CPU); err == nil {
			out[it.Metadata.Name] = q.MilliValue()
		}
		if q, err := resource.ParseQuantity(it.Usage.Memory); err == nil {
			mem[it.Metadata.Name] = q.Value()
		}
	}
	return out, mem
}
