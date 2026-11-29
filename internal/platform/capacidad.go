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
	v          atomic.Pointer[store.Capacity]
	busy       atomic.Pointer[[]string]
	disco      atomic.Pointer[map[string]float64]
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
	reserved, memReserved := map[string]int64{}, map[string]int64{}
	for _, p := range pods.Items {
		for _, ct := range p.Spec.Containers {
			reserved[p.Spec.NodeName] += ct.Resources.Requests.Cpu().MilliValue()
			memReserved[p.Spec.NodeName] += ct.Resources.Requests.Memory().Value()
		}
	}
	h.marcar(ctx, nodes.Items)
	if time.Since(h.discoVisto) >= time.Minute {
		h.discoVisto = time.Now()
		h.medirDisco(ctx, nodes.Items)
	}
	used, memUsed := h.nodeUse(ctx)
	var loads []NodeLoad
	for _, n := range nodes.Items {
		if n.Spec.Unschedulable || slices.Contains(c.NodesOff, n.Name) || slices.Contains(h.Exclude, n.Name) || n.Labels[pipeline.LabelConstruye] == pipeline.SinCI ||
			slices.ContainsFunc(n.Spec.Taints, func(t corev1.Taint) bool { return t.Effect == corev1.TaintEffectNoSchedule }) {
			continue
		}
		alloc := n.Status.Allocatable.Cpu().MilliValue()
		if alloc <= 0 {
			continue
		}
		l := NodeLoad{Name: n.Name, Reserved: int(reserved[n.Name] * 100 / alloc), Used: -1, MemUsed: -1}
		if u, ok := used[n.Name]; ok {
			l.Used = int(u * 100 / alloc)
		}
		if mem := n.Status.Allocatable.Memory().Value(); mem > 0 {
			l.MemReserved = int(memReserved[n.Name] * 100 / mem)
			if u, ok := memUsed[n.Name]; ok {
				l.MemUsed = int(u * 100 / mem)
			}
		}
		loads = append(loads, l)
	}
	busy := BusyNodes(loads, c.BusyPercent)
	h.busy.Store(&busy)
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
	out := map[string]float64{}
	for _, n := range nodes {
		for _, a := range n.Status.Addresses {
			if a.Type != corev1.NodeInternalIP {
				continue
			}
			if t, l := tam[a.Address], libre[a.Address]; t > 0 {
				out[n.Name] = l / t
			}
		}
	}
	h.disco.Store(&out)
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
