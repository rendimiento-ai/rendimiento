package infra

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// The labels the rules read: any cluster can set them.
const (
	LabelARatos    = "rendimiento.ai/a-ratos"
	LabelConstruye = "rendimiento.ai/construye"
	SinCI          = "no"
)

// Fuentes are what the agent reads from: the cluster, the BuildKit pool's
// Services, the CI's steps in the store, and a metrics store when one is
// connected. What is missing is skipped: on a cluster without
// metrics-server there is no memory finding, without node-exporter no disk.
type Fuentes struct {
	Kube kubernetes.Interface
	// Buildkit are the BuildKit addresses (BUILDKIT_ADDR's host, and
	// BUILDKIT_POOL's headless Service): service.namespace[.svc…].
	Buildkit []string
	// MetricsURL is a Prometheus-compatible store with node-exporter's
	// metrics (METRICS_URL; "" for none).
	MetricsURL string
	HTTP       *http.Client
	Pasos      func(ctx context.Context, now time.Time) ([]store.NodoSemana, error)
	// AvisoDisco is the percent of free disk under which it warns, before
	// DiscoLibreMin (nil: DiscoAvisoPct).
	AvisoDisco func(ctx context.Context) (int, error)
}

// Recoger reads one look's signals. A source that does not answer leaves
// its part out and says so in the error; the rest is still read.
func (f Fuentes) Recoger(ctx context.Context, now time.Time) (Senales, error) {
	s := Senales{Ahora: now, AvisoDiscoPct: DiscoAvisoPct}
	var errs []error
	if f.AvisoDisco != nil {
		if pct, err := f.AvisoDisco(ctx); err != nil {
			errs = append(errs, fmt.Errorf("the disk's warning: %w", err))
		} else {
			s.AvisoDiscoPct = pct
		}
	}
	nodes, err := f.Kube.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return s, fmt.Errorf("nodes: %w", err)
	}
	uso, err := f.memoria(ctx)
	if err != nil {
		uso = nil // no metrics-server: no memory findings
	}
	discos, err := f.discos(ctx)
	if err != nil {
		errs = append(errs, err)
	}
	pasos := map[string]store.NodoSemana{}
	if f.Pasos != nil {
		ps, err := f.Pasos(ctx, now)
		if err != nil {
			errs = append(errs, fmt.Errorf("steps: %w", err))
		}
		for _, p := range ps {
			pasos[p.Nodo] = p
		}
	}
	for _, n := range nodes.Items {
		nodo := Nodo{
			Nombre:   n.Name,
			ARatos:   n.Labels[LabelARatos] == "true",
			SinCI:    n.Labels[LabelConstruye] == SinCI,
			MemTotal: n.Status.Capacity.Memory().Value(),
		}
		for _, c := range n.Status.Conditions {
			switch {
			case c.Type == corev1.NodeReady:
				nodo.Listo = c.Status == corev1.ConditionTrue
			case c.Status == corev1.ConditionTrue && strings.HasSuffix(string(c.Type), "Pressure"):
				nodo.Presion = append(nodo.Presion, string(c.Type))
			}
		}
		if u, ok := uso[n.Name]; ok {
			nodo.MemUsada = &u
		}
		for _, a := range n.Status.Addresses {
			if d, ok := discos[a.Address]; ok && a.Type == corev1.NodeInternalIP {
				nodo.DiscoTotal, nodo.DiscoLibre = &d[0], &d[1]
			}
		}
		if p, ok := pasos[n.Name]; ok && p.Pasos > 0 {
			nodo.Pasos, nodo.MinPorPaso = p.Pasos, p.Minutos/float64(p.Pasos)
		}
		s.Nodos = append(s.Nodos, nodo)
	}
	ds, err := f.demonios(ctx)
	if err != nil {
		errs = append(errs, err)
	}
	s.Demonios = ds
	return s, errors.Join(errs...)
}

// memoria is each node's memory in use, from metrics-server.
func (f Fuentes) memoria(ctx context.Context) (map[string]int64, error) {
	// A fake clientset has no REST client (nil inside the interface).
	if rc, ok := f.Kube.CoreV1().RESTClient().(*rest.RESTClient); !ok || rc == nil {
		return nil, errors.New("no metrics-server client")
	}
	raw, err := f.Kube.CoreV1().RESTClient().Get().AbsPath("/apis/metrics.k8s.io/v1beta1/nodes").DoRaw(ctx)
	if err != nil {
		return nil, err
	}
	var list struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Usage struct {
				Memory string `json:"memory"`
			} `json:"usage"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for _, it := range list.Items {
		if q, err := resource.ParseQuantity(it.Usage.Memory); err == nil {
			out[it.Metadata.Name] = q.Value()
		}
	}
	return out, nil
}

// discos is each node's root filesystem, {size, free} by its IP, from
// node-exporter in the metrics store (none when there is no store).
func (f Fuentes) discos(ctx context.Context) (map[string][2]int64, error) {
	if f.MetricsURL == "" {
		return nil, nil
	}
	tam, err := f.query(ctx, `node_filesystem_size_bytes{mountpoint="/",fstype!~"tmpfs|overlay|squashfs"}`)
	if err != nil {
		return nil, err
	}
	libre, err := f.query(ctx, `node_filesystem_avail_bytes{mountpoint="/",fstype!~"tmpfs|overlay|squashfs"}`)
	if err != nil {
		return nil, err
	}
	out := map[string][2]int64{}
	for ip, t := range tam {
		if l, ok := libre[ip]; ok {
			out[ip] = [2]int64{int64(t), int64(l)}
		}
	}
	return out, nil
}

// query is an instant query's samples by their instance's host.
func (f Fuentes) query(ctx context.Context, q string) (map[string]float64, error) {
	hc := f.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(f.MetricsURL, "/")+"/api/v1/query?query="+url.QueryEscape(q), nil)
	if err != nil {
		return nil, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("metrics: %w", err)
	}
	defer resp.Body.Close()
	var body struct {
		Data struct {
			Result []struct {
				Metric map[string]string `json:"metric"`
				Value  [2]any            `json:"value"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("metrics: HTTP %d: %w", resp.StatusCode, err)
	}
	out := map[string]float64{}
	for _, r := range body.Data.Result {
		host := r.Metric["instance"]
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		v, _ := r.Value[1].(string)
		if x, err := strconv.ParseFloat(v, 64); err == nil && host != "" {
			out[host] = x
		}
	}
	return out, nil
}

// demonios are the pods behind the BuildKit Services, ready or not.
func (f Fuentes) demonios(ctx context.Context) ([]Demonio, error) {
	var out []Demonio
	var errs []error
	vistos := map[string]bool{}
	for _, addr := range f.Buildkit {
		name, ns, ok := servicio(addr)
		if !ok {
			continue
		}
		svc, err := f.Kube.CoreV1().Services(ns).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			errs = append(errs, fmt.Errorf("BuildKit service %s/%s: %w", ns, name, err))
			continue
		}
		if len(svc.Spec.Selector) == 0 {
			continue
		}
		pods, err := f.Kube.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{LabelSelector: labels.SelectorFromSet(svc.Spec.Selector).String()})
		if err != nil {
			errs = append(errs, fmt.Errorf("BuildKit pods in %s: %w", ns, err))
			continue
		}
		for _, p := range pods.Items {
			if vistos[ns+"/"+p.Name] || p.DeletionTimestamp != nil {
				continue
			}
			vistos[ns+"/"+p.Name] = true
			out = append(out, demonioDe(p))
		}
	}
	return out, errors.Join(errs...)
}

func demonioDe(p corev1.Pod) Demonio {
	d := Demonio{Namespace: p.Namespace, Pod: p.Name, Nodo: p.Spec.NodeName, Desde: p.CreationTimestamp.Time}
	for _, c := range p.Status.Conditions {
		if c.Type == corev1.PodReady {
			d.Listo = c.Status == corev1.ConditionTrue
			if !c.LastTransitionTime.IsZero() {
				d.Desde = c.LastTransitionTime.Time
			}
		}
	}
	for _, c := range p.Status.ContainerStatuses {
		d.Reinicios += c.RestartCount
		if w := c.State.Waiting; w != nil && w.Reason != "" && d.Razon == "" {
			d.Razon = w.Reason
		}
	}
	return d
}

// servicio is a Service's name and namespace from an address like
// tcp://buildkitd.devops-tools.svc.cluster.local:1234 or
// buildkitd-pool.devops-tools.svc.cluster.local.
func servicio(addr string) (name, ns string, ok bool) {
	if u, err := url.Parse(addr); err == nil && u.Host != "" {
		addr = u.Hostname()
	}
	parts := strings.Split(addr, ".")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" || net.ParseIP(addr) != nil {
		return "", "", false
	}
	return parts[0], parts[1], true
}
