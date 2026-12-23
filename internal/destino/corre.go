package destino

// What runs where an app deploys and git does not describe (encargo 162,
// GitOps 6/7): in the cluster, the objects in an environment's namespace
// that rendimiento did not make (a CronJob made by hand); on a computer,
// the containers of no project. Read-only, like Mirar: never a Secret,
// never an env value. Acting on what it finds (adopting, removing) is a
// person's, one object at a time.

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/rendimiento-ai/rendimiento/internal/render"
)

// Kinds of objects this looks at in a namespace. Secrets are never read;
// ServiceAccounts, Roles and the like are left out: they say who may do
// what, not what runs.
const (
	TipoDeployment  = "Deployment"
	TipoStatefulSet = "StatefulSet"
	TipoDaemonSet   = "DaemonSet"
	TipoCronJob     = "CronJob"
	TipoJob         = "Job"
	TipoPod         = "Pod"
	TipoService     = "Service"
	TipoIngress     = "Ingress"
	TipoConfigMap   = "ConfigMap"
	TipoVolumen     = "PersistentVolumeClaim"
	TipoContenedor  = "Container"
)

// Ajeno is an object that runs where an app deploys and that rendimiento
// does not describe: no file of the app's says it should be there.
type Ajeno struct {
	Tipo     string    `json:"tipo"`
	Nombre   string    `json:"nombre"`
	Imagenes []string  `json:"imagenes,omitempty"`
	Creado   time.Time `json:"creado,omitempty"`
	// Detalle is a short fact about it: a schedule, replicas, a host.
	Detalle string `json:"detalle,omitempty"`
}

// Corre is what runs in one place: how many objects rendimiento made, the
// ones it did not (Ajenos), the images of all of them, and the kinds that
// could not be read.
type Corre struct {
	Donde    string   `json:"donde"` // "cluster" or "computer"
	Espacio  string   `json:"espacio,omitempty"`
	Nuestros int      `json:"nuestros"`
	Ajenos   []Ajeno  `json:"ajenos,omitempty"`
	Imagenes []string `json:"imagenes,omitempty"`
	// SinLeer are the kinds that could not be listed: the rest still shows.
	SinLeer []SinLeer `json:"sinLeer,omitempty"`
}

// SinLeer is a kind of object that could not be listed, and why: Permiso
// when the cluster refuses it (the platform's role was applied before it
// asked for this kind), or the error.
type SinLeer struct {
	Tipo    string `json:"tipo"`
	Permiso bool   `json:"permiso,omitempty"`
	Error   string `json:"error,omitempty"`
}

// ErrNoAdoptable: the object is of a kind rendimiento.yaml cannot describe
// yet, or it is no longer there.
var ErrNoAdoptable = errors.New("rendimiento.yaml cannot describe this kind of object")

// deRendimiento reports whether rendimiento made the object, or another
// object owns it (a Deployment's ReplicaSets and pods, a CronJob's Jobs,
// the database operator's pods): those come and go with their owner.
func deRendimiento(m metav1.ObjectMeta) bool {
	return m.Labels[render.LabelManagedBy] == render.ManagedBy || len(m.OwnerReferences) > 0
}

// sistema reports whether Kubernetes itself puts the object in every
// namespace.
func sistema(tipo, nombre string) bool {
	return tipo == TipoConfigMap && (nombre == "kube-root-ca.crt" || strings.HasPrefix(nombre, "istio-ca-root-cert"))
}

func imagenesDe(spec corev1.PodSpec) []string {
	var out []string
	for _, c := range append(append([]corev1.Container{}, spec.InitContainers...), spec.Containers...) {
		if c.Image != "" {
			out = append(out, c.Image)
		}
	}
	return out
}

// Corre lists what runs in the namespace ns of the app's environment. An
// object rendimiento made is counted; any other is an Ajeno. A namespace
// shared with things another tool deploys (sharedNamespace) shows those
// too: they are not in rendimiento's git either.
func (k Kubernetes) Corre(ctx context.Context, ns string) (Corre, error) {
	if k.Clientset == nil {
		return Corre{}, ErrSinMirar
	}
	c := Corre{Donde: "cluster", Espacio: ns}
	imgs := map[string]bool{}
	ver := func(tipo string, m metav1.ObjectMeta, pod *corev1.PodSpec, detalle string) {
		if pod != nil {
			for _, i := range imagenesDe(*pod) {
				imgs[i] = true
			}
		}
		if sistema(tipo, m.Name) {
			return
		}
		if deRendimiento(m) {
			c.Nuestros++
			return
		}
		a := Ajeno{Tipo: tipo, Nombre: m.Name, Creado: m.CreationTimestamp.Time, Detalle: detalle}
		if pod != nil {
			a.Imagenes = imagenesDe(*pod)
		}
		c.Ajenos = append(c.Ajenos, a)
	}
	sinLeer := func(tipo string, err error) {
		s := SinLeer{Tipo: tipo, Permiso: apierrors.IsForbidden(err)}
		if !s.Permiso {
			s.Error = err.Error()
		}
		c.SinLeer = append(c.SinLeer, s)
	}
	opts := metav1.ListOptions{}
	cs := k.Clientset
	if l, err := cs.AppsV1().Deployments(ns).List(ctx, opts); err != nil {
		sinLeer(TipoDeployment, err)
	} else {
		for _, d := range l.Items {
			ver(TipoDeployment, d.ObjectMeta, &d.Spec.Template.Spec, replicas(d.Spec.Replicas))
		}
	}
	if l, err := cs.AppsV1().StatefulSets(ns).List(ctx, opts); err != nil {
		sinLeer(TipoStatefulSet, err)
	} else {
		for _, s := range l.Items {
			ver(TipoStatefulSet, s.ObjectMeta, &s.Spec.Template.Spec, replicas(s.Spec.Replicas))
		}
	}
	if l, err := cs.AppsV1().DaemonSets(ns).List(ctx, opts); err != nil {
		sinLeer(TipoDaemonSet, err)
	} else {
		for _, d := range l.Items {
			ver(TipoDaemonSet, d.ObjectMeta, &d.Spec.Template.Spec, "")
		}
	}
	if l, err := cs.BatchV1().CronJobs(ns).List(ctx, opts); err != nil {
		sinLeer(TipoCronJob, err)
	} else {
		for _, j := range l.Items {
			ver(TipoCronJob, j.ObjectMeta, &j.Spec.JobTemplate.Spec.Template.Spec, j.Spec.Schedule)
		}
	}
	if l, err := cs.BatchV1().Jobs(ns).List(ctx, opts); err != nil {
		sinLeer(TipoJob, err)
	} else {
		for _, j := range l.Items {
			ver(TipoJob, j.ObjectMeta, &j.Spec.Template.Spec, "")
		}
	}
	if l, err := cs.CoreV1().Pods(ns).List(ctx, opts); err != nil {
		sinLeer(TipoPod, err)
	} else {
		for _, p := range l.Items {
			ver(TipoPod, p.ObjectMeta, &p.Spec, string(p.Status.Phase))
		}
	}
	if l, err := cs.CoreV1().Services(ns).List(ctx, opts); err != nil {
		sinLeer(TipoService, err)
	} else {
		for _, s := range l.Items {
			ver(TipoService, s.ObjectMeta, nil, string(s.Spec.Type))
		}
	}
	if l, err := cs.NetworkingV1().Ingresses(ns).List(ctx, opts); err != nil {
		sinLeer(TipoIngress, err)
	} else {
		for _, i := range l.Items {
			var hosts []string
			for _, r := range i.Spec.Rules {
				if r.Host != "" {
					hosts = append(hosts, r.Host)
				}
			}
			ver(TipoIngress, i.ObjectMeta, nil, strings.Join(hosts, ", "))
		}
	}
	if l, err := cs.CoreV1().ConfigMaps(ns).List(ctx, opts); err != nil {
		sinLeer(TipoConfigMap, err)
	} else {
		for _, m := range l.Items { // its name and date: never what it holds
			ver(TipoConfigMap, m.ObjectMeta, nil, "")
		}
	}
	if l, err := cs.CoreV1().PersistentVolumeClaims(ns).List(ctx, opts); err != nil {
		sinLeer(TipoVolumen, err)
	} else {
		for _, v := range l.Items {
			d := ""
			if q, ok := v.Spec.Resources.Requests[corev1.ResourceStorage]; ok {
				d = q.String()
			}
			ver(TipoVolumen, v.ObjectMeta, nil, d)
		}
	}
	sort.Slice(c.Ajenos, func(i, j int) bool {
		if c.Ajenos[i].Tipo != c.Ajenos[j].Tipo {
			return c.Ajenos[i].Tipo < c.Ajenos[j].Tipo
		}
		return c.Ajenos[i].Nombre < c.Ajenos[j].Nombre
	})
	c.Imagenes = ordenadas(imgs)
	return c, nil
}

func replicas(n *int32) string {
	if n == nil {
		return ""
	}
	return fmt.Sprintf("%d", *n)
}

func ordenadas(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// CronJobDe reads one CronJob of the namespace, to adopt it.
func (k Kubernetes) CronJobDe(ctx context.Context, ns, nombre string) (*batchv1.CronJob, error) {
	if k.Clientset == nil {
		return nil, ErrSinMirar
	}
	return k.Clientset.BatchV1().CronJobs(ns).Get(ctx, nombre, metav1.GetOptions{})
}

// DeploymentDe reads one Deployment of the namespace, to adopt it.
func (k Kubernetes) DeploymentDe(ctx context.Context, ns, nombre string) (*appsv1.Deployment, error) {
	if k.Clientset == nil {
		return nil, ErrSinMirar
	}
	return k.Clientset.AppsV1().Deployments(ns).Get(ctx, nombre, metav1.GetOptions{})
}

// Adoptable reports whether rendimiento.yaml can describe an object of
// this kind: a CronJob is a job, a Deployment a service, a container a
// service with its image. The rest is only shown.
func Adoptable(tipo string) bool {
	switch tipo {
	case TipoCronJob, TipoDeployment, TipoContenedor:
		return true
	}
	return false
}

// Uso is what an environment's pods ask the cluster for (their requests,
// as the scheduler counts them) beside what the cluster's nodes offer.
type Uso struct {
	CPU        string `json:"cpu"`
	Memoria    string `json:"memoria"`
	PctCPU     int    `json:"pctCpu"`
	PctMemoria int    `json:"pctMemoria"`
	Pods       int    `json:"pods"`
}

// Uso reads what the running pods of the namespace ask for, and the
// share of the nodes' allocatable it is.
func (k Kubernetes) Uso(ctx context.Context, ns string) (*Uso, error) {
	if k.Clientset == nil {
		return nil, ErrSinMirar
	}
	pods, err := k.Clientset.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	cpu, mem := resource.Quantity{Format: resource.DecimalSI}, resource.Quantity{Format: resource.BinarySI}
	u := &Uso{}
	for _, p := range pods.Items {
		if p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed {
			continue
		}
		u.Pods++
		for _, c := range p.Spec.Containers {
			if q, ok := c.Resources.Requests[corev1.ResourceCPU]; ok {
				cpu.Add(q)
			}
			if q, ok := c.Resources.Requests[corev1.ResourceMemory]; ok {
				mem.Add(q)
			}
		}
	}
	u.CPU, u.Memoria = cpu.String(), mem.String()
	nodes, err := k.Clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return u, nil // the share needs the nodes; what it asks for is still said
	}
	var allocCPU, allocMem int64
	for _, n := range nodes.Items {
		allocCPU += n.Status.Allocatable.Cpu().MilliValue()
		allocMem += n.Status.Allocatable.Memory().Value()
	}
	if allocCPU > 0 {
		u.PctCPU = int(cpu.MilliValue() * 100 / allocCPU)
	}
	if allocMem > 0 {
		u.PctMemoria = int(mem.Value() * 100 / allocMem)
	}
	return u, nil
}

// EsK3s reports whether the cluster's nodes run k3s, whose certificates
// last a year and are renewed by restarting it (Ruta 299).
func (k Kubernetes) EsK3s(ctx context.Context) bool {
	if k.Clientset == nil {
		return false
	}
	nodes, err := k.Clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{Limit: 1})
	return err == nil && len(nodes.Items) > 0 && strings.Contains(nodes.Items[0].Status.NodeInfo.KubeletVersion, "+k3s")
}
