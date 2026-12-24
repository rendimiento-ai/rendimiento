package pipeline

import (
	"context"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/informers"
	listersv1 "k8s.io/client-go/listers/core/v1"
	"k8s.io/client-go/tools/cache"
)

// ---- la taquilla: a step's pod is made only where it fits ----
//
// Steps used to make their pods as soon as they had one of the Runner's
// slots: the scheduler placed those that fit and left the rest Pending,
// each holding its slot and its start clock, and each chose its node not
// knowing the five made in the same second. Now a step asks the taquilla
// first: it looks at every node the pod may go to (its taints, labels and
// affinity), counts what the pods there ask for plus what the taquilla has
// set aside for steps not placed yet, and pins the pod to the node with
// most room. When none has room the step waits in line, without a pod and
// without its slot, and the next step that fits goes when one ends. A
// step that waited longest protects one suitable node after taquillaTurno.
// Smaller steps can still use the others and any spare capacity there.

// taquillaTurno is how long a step may be passed by later, smaller ones.
var taquillaTurno = 3 * time.Minute

// taquillaTrasMirar runs after a look reads the cluster (tests only).
var taquillaTrasMirar func()

// taquillaMira is how often a waiting step looks again (it also looks when
// a step ends).
var taquillaMira = 10 * time.Second

type taquilla struct {
	// decide makes one step's look, choice and setting aside one act: steps
	// that asked in the same second all saw the same free node before any
	// set its room aside (run 2035: three pinned to a node with room for two).
	decide    sync.Mutex
	mu        sync.Mutex
	apartados map[string]apartado // by pod name
	fila      []*turno
	cambio    chan struct{} // closed and remade when something ends

	// The informers (KubeExecutor.Vistas): started once, read once synced.
	vistasOnce sync.Once
	vistas     atomic.Bool
	nodosL     listersv1.NodeLister
	podsL      listersv1.PodLister
}

type apartado struct {
	nodo     string
	cpu, mem int64
}

type turno struct {
	pod   string
	desde time.Time
	// spec is the pod as it asks: what decides the nodes it could use.
	spec *corev1.Pod
}

func (k *KubeExecutor) taq() *taquilla {
	k.taqOnce.Do(func() { k.taquilla = &taquilla{apartados: map[string]apartado{}, cambio: make(chan struct{})} })
	return k.taquilla
}

// avisar wakes the steps in line.
func (t *taquilla) avisar() {
	t.mu.Lock()
	close(t.cambio)
	t.cambio = make(chan struct{})
	t.mu.Unlock()
}

// Soltador gives a waiting step's Runner slot back, and takes one again:
// the Runner puts one in the step's context.
type Soltador interface {
	Soltar()
	Volver(ctx context.Context) error
}

type soltadorKey struct{}

// ConSoltador is ctx carrying the Runner's slot handle.
func ConSoltador(ctx context.Context, s Soltador) context.Context {
	return context.WithValue(ctx, soltadorKey{}, s)
}

func soltadorDe(ctx context.Context) Soltador {
	s, _ := ctx.Value(soltadorKey{}).(Soltador)
	return s
}

// foto is the cluster as one look of the taquilla sees it.
type foto struct {
	nodos   []corev1.Node
	finCI   map[string][2]int64 // room when current CI reservations end
	motivos map[string]string   // exclusions from the alternate cache placement
	libre   map[string][2]int64 // node → {milli-CPU, bytes} left
}

// listas are the cluster's nodes and pods: from the informers once they
// synced (no request to the API), else one LIST each.
func (k *KubeExecutor) listas(ctx context.Context) ([]corev1.Node, []*corev1.Pod, error) {
	t := k.taq()
	if k.Vistas {
		t.vistasOnce.Do(func() { k.arrancarVistas() })
		if t.vistas.Load() {
			ns, err := t.nodosL.List(labels.Everything())
			if err != nil {
				return nil, nil, err
			}
			ps, err := t.podsL.List(labels.Everything())
			if err != nil {
				return nil, nil, err
			}
			nodos := make([]corev1.Node, len(ns))
			for i, n := range ns {
				nodos[i] = *n
			}
			return nodos, ps, nil
		}
	}
	nodes, err := k.Client.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, nil, err
	}
	pods, err := k.Client.CoreV1().Pods("").List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, nil, err
	}
	ps := make([]*corev1.Pod, len(pods.Items))
	for i := range pods.Items {
		ps[i] = &pods.Items[i]
	}
	return nodes.Items, ps, nil
}

// vistasSync is how long the informers have to sync before the taquilla
// stops waiting for them and lists on each look (a platform without the
// right to watch nodes, until make deploy gives it).
var vistasSync = 2 * time.Minute

// arrancarVistas starts the nodes' and pods' informers for the life of the
// process. They keep only what the taquilla reads of a pod (its node, its
// containers' requests, its phase), and wake the steps in line when a node
// changes or a pod ends.
func (k *KubeExecutor) arrancarVistas() {
	t := k.taq()
	f := informers.NewSharedInformerFactoryWithOptions(k.Client, 0, informers.WithTransform(recortarPod))
	nodos, pods := f.Core().V1().Nodes(), f.Core().V1().Pods()
	t.nodosL, t.podsL = nodos.Lister(), pods.Lister()
	_, _ = nodos.Informer().AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc:    func(any) { t.avisar() },
		UpdateFunc: func(any, any) { t.avisar() },
		DeleteFunc: func(any) { t.avisar() },
	})
	_, _ = pods.Informer().AddEventHandler(cache.ResourceEventHandlerFuncs{
		UpdateFunc: func(viejo, nuevo any) {
			a, okA := viejo.(*corev1.Pod)
			b, okB := nuevo.(*corev1.Pod)
			if okA && okB && !termino(a) && termino(b) {
				t.avisar() // it ended: its room is free
			}
		},
		DeleteFunc: func(any) { t.avisar() },
	})
	stop := make(chan struct{}) // the process's life
	f.Start(stop)
	go func() {
		listo := make(chan struct{})
		go func() {
			if cache.WaitForCacheSync(stop, nodos.Informer().HasSynced, pods.Informer().HasSynced) {
				close(listo)
			}
		}()
		select {
		case <-listo:
			t.vistas.Store(true)
			t.avisar()
		case <-time.After(vistasSync):
			// Not synced (no right to watch?): keep listing; should they
			// sync later, they are used from then on.
			<-listo
			t.vistas.Store(true)
		}
	}()
}

func termino(p *corev1.Pod) bool {
	return p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed
}

// recortarPod keeps of an object what the taquilla reads: a pod's name,
// node, containers' requests (and restart policy, for sidecars), overhead
// and phase; nodes as they are. Every pod of the cluster is kept in memory,
// so the rest stays out.
func recortarPod(o any) (any, error) {
	p, ok := o.(*corev1.Pod)
	if !ok {
		return o, nil
	}
	recorta := func(cs []corev1.Container) []corev1.Container {
		out := make([]corev1.Container, len(cs))
		for i, c := range cs {
			out[i] = corev1.Container{Name: c.Name, Resources: corev1.ResourceRequirements{Requests: c.Resources.Requests}, RestartPolicy: c.RestartPolicy}
		}
		return out
	}
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: p.Name, Namespace: p.Namespace, UID: p.UID, ResourceVersion: p.ResourceVersion},
		Spec: corev1.PodSpec{NodeName: p.Spec.NodeName, Containers: recorta(p.Spec.Containers), InitContainers: recorta(p.Spec.InitContainers),
			Overhead: p.Spec.Overhead},
		Status: corev1.PodStatus{Phase: p.Status.Phase},
	}, nil
}

func (k *KubeExecutor) mirar(ctx context.Context) (*foto, error) {
	nodes, pods, err := k.listas(ctx)
	if err != nil {
		return nil, err
	}
	f := &foto{nodos: nodes, libre: map[string][2]int64{}}
	for _, n := range nodes {
		f.libre[n.Name] = [2]int64{n.Status.Allocatable.Cpu().MilliValue(), n.Status.Allocatable.Memory().Value()}
	}
	puestos := map[string]bool{}
	for _, p := range pods {
		if p.Spec.NodeName == "" || termino(p) {
			continue
		}
		puestos[p.Name] = true
		c, m := Pide(p)
		l := f.libre[p.Spec.NodeName]
		f.libre[p.Spec.NodeName] = [2]int64{l[0] - c, l[1] - m}
	}
	if taquillaTrasMirar != nil {
		taquillaTrasMirar() // tests: the cluster's answer takes a while
	}
	// What is set aside and not placed yet counts on its node too.
	t := k.taq()
	t.mu.Lock()
	f.finCI = make(map[string][2]int64)
	for name, a := range t.apartados {
		v := f.finCI[a.nodo]
		f.finCI[a.nodo] = [2]int64{v[0] + a.cpu, v[1] + a.mem}
		if !puestos[name] {
			l := f.libre[a.nodo]
			f.libre[a.nodo] = [2]int64{l[0] - a.cpu, l[1] - a.mem}
		}
	}
	t.mu.Unlock()
	for n, l := range f.libre {
		v := f.finCI[n]
		f.finCI[n] = [2]int64{l[0] + v[0], l[1] + v[1]}
	}
	return f, nil
}

// donde are the nodes the pod may go to, the ones it prefers first and
// then by room, with whether it fits there now.
func (f *foto) donde(pod *corev1.Pod) (cabe []string, alguno bool) {
	c, m := Pide(pod)
	type op struct {
		nodo  string
		peso  int32
		libre int64
	}
	var ops []op
	for _, n := range f.nodos {
		if !nodoListo(n) || n.Spec.Unschedulable || !tolera(pod, n) || !afin(pod, n) {
			continue
		}
		if n.Status.Allocatable.Cpu().MilliValue() >= c && n.Status.Allocatable.Memory().Value() >= m {
			alguno = true // empty, it would fit: worth waiting for
		}
		l := f.libre[n.Name]
		if l[0] >= c && l[1] >= m {
			ops = append(ops, op{n.Name, prefiere(pod, n), l[0] - c})
		}
	}
	sort.SliceStable(ops, func(i, j int) bool {
		if ops[i].peso != ops[j].peso {
			return ops[i].peso > ops[j].peso
		}
		return ops[i].libre > ops[j].libre
	})
	for _, o := range ops {
		cabe = append(cabe, o.nodo)
	}
	return cabe, alguno
}

// tolera says whether the pod tolerates the node's taints that keep pods
// off (NoSchedule and NoExecute).
func tolera(pod *corev1.Pod, n corev1.Node) bool {
	for _, taint := range n.Spec.Taints {
		if taint.Effect == corev1.TaintEffectPreferNoSchedule {
			continue
		}
		ok := false
		for _, t := range pod.Spec.Tolerations {
			if (t.Effect == "" || t.Effect == taint.Effect) && (t.Key == "" && t.Operator == corev1.TolerationOpExists ||
				t.Key == taint.Key && (t.Operator == corev1.TolerationOpExists || t.Value == taint.Value)) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

// afin says whether the node's labels meet the pod's node selector and its
// required node affinity (any term, all its expressions).
func afin(pod *corev1.Pod, n corev1.Node) bool {
	l := etiquetas(n)
	for k, v := range pod.Spec.NodeSelector {
		if l[k] != v {
			return false
		}
	}
	a := pod.Spec.Affinity
	if a == nil || a.NodeAffinity == nil || a.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution == nil {
		return true
	}
	for _, term := range a.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms {
		if cumple(term, n.Name, l) {
			return true
		}
	}
	return false
}

func etiquetas(n corev1.Node) map[string]string {
	l := map[string]string{"kubernetes.io/hostname": n.Name}
	for k, v := range n.Labels {
		l[k] = v
	}
	return l
}

// cumple says whether a node meets one node selector term, the way the
// scheduler reads it: every expression and field must hold, Gt and Lt
// compare whole numbers (a value that is not one does not match), and a
// term with nothing in it matches no node.
func cumple(term corev1.NodeSelectorTerm, nombre string, l map[string]string) bool {
	if len(term.MatchExpressions) == 0 && len(term.MatchFields) == 0 {
		return false
	}
	for _, e := range term.MatchExpressions {
		v, tiene := l[e.Key]
		if !casa(e.Operator, e.Values, v, tiene) {
			return false
		}
	}
	for _, f := range term.MatchFields {
		if f.Key != "metadata.name" {
			return false // the only field Kubernetes knows here
		}
		if !casa(f.Operator, f.Values, nombre, true) {
			return false
		}
	}
	return true
}

// casa is one requirement: the value v (and whether the node has it at
// all) against the operator and its values.
func casa(op corev1.NodeSelectorOperator, valores []string, v string, tiene bool) bool {
	switch op {
	case corev1.NodeSelectorOpIn:
		return tiene && slicesContains(valores, v)
	case corev1.NodeSelectorOpNotIn:
		return !tiene || !slicesContains(valores, v)
	case corev1.NodeSelectorOpExists:
		return tiene
	case corev1.NodeSelectorOpDoesNotExist:
		return !tiene
	case corev1.NodeSelectorOpGt, corev1.NodeSelectorOpLt:
		if !tiene || len(valores) != 1 {
			return false
		}
		a, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return false
		}
		b, err := strconv.ParseInt(valores[0], 10, 64)
		if err != nil {
			return false
		}
		if op == corev1.NodeSelectorOpGt {
			return a > b
		}
		return a < b
	}
	return false
}

// prefiere is the weight of the pod's preferred node affinity the node meets.
func prefiere(pod *corev1.Pod, n corev1.Node) int32 {
	a := pod.Spec.Affinity
	if a == nil || a.NodeAffinity == nil {
		return 0
	}
	var w int32
	l := etiquetas(n)
	for _, p := range a.NodeAffinity.PreferredDuringSchedulingIgnoredDuringExecution {
		if cumple(p.Preference, n.Name, l) {
			w += p.Weight
		}
	}
	return w
}

// opcion is another way to place a pod: the pod as it would be, and its node
// ("" when it fits on none whose turn it is, by toca); espera says to wait
// in line for one instead of placing the pod as it came.
type opcion func(f *foto, toca func(nodo string) bool) (p *corev1.Pod, nodo string, espera bool)

// colocar waits until the pod fits somewhere, pins it there and sets that
// room aside; libera gives it back when the step ends. A pod that fits
// nowhere even on an empty node is returned as it is, for the scheduler
// to say so. alt, when not nil, is tried first each time (a test's cache
// on a node's own disk).
func (k *KubeExecutor) colocar(ctx context.Context, w io.Writer, name string, pod *corev1.Pod, alt opcion) (*corev1.Pod, string, func(), error) {
	t := k.taq()
	nada := func() {}
	if k.Client == nil {
		return pod, "", nada, nil
	}
	yo := &turno{pod: name, desde: time.Now(), spec: pod}
	t.mu.Lock()
	t.fila = append(t.fila, yo)
	t.mu.Unlock()
	salir := func() {
		t.mu.Lock()
		for i, x := range t.fila {
			if x == yo {
				t.fila = append(t.fila[:i], t.fila[i+1:]...)
				break
			}
		}
		t.mu.Unlock()
	}
	defer salir()
	// A panic (in a look, in alt, writing to the log) must not keep the
	// decision locked or the room set aside: every other step would wait
	// for them, and the run's slot is given back by the Runner.
	decidiendo, aparto := false, false
	defer func() {
		if decidiendo {
			t.decide.Unlock()
		}
		if aparto {
			k.liberar(name)
		}
	}()
	decidir := func() { t.decide.Lock(); decidiendo = true }
	decidido := func() { decidiendo = false; t.decide.Unlock() }
	soltado, dicho := false, false
	ultimo := ""
	sol := soltadorDe(ctx)
	defer func() {
		// A step that goes on without room (no lists, fits nowhere) takes a
		// slot again first. A cancelled one does not, wherever the cancel
		// found it (in line, in a look, waiting for a slot with room found):
		// it ends now, and a slot held by a long step of another run would
		// keep it, its run and that app's next run waiting (pendiente 210).
		if soltado && sol != nil && ctx.Err() == nil {
			_ = sol.Volver(ctx)
		}
	}()
	for {
		decidir()
		f, err := k.mirar(ctx)
		if err != nil {
			decidido()
			return pod, "", nada, nil // without the cluster's lists, as before
		}
		c, m := Pide(pod)
		{
			// The first node with room that no step ahead, waiting longer
			// than taquillaTurno, could use itself.
			listo, nodo, esperaAlt := (*corev1.Pod)(nil), "", false
			if alt != nil {
				listo, nodo, esperaAlt = alt(f, func(n string) bool { return k.miTurno(yo, n, f) })
			}
			if nodo == "" && !esperaAlt {
				cabe, _ := f.donde(pod)
				for _, n := range cabe {
					if k.miTurno(yo, n, f) {
						listo, nodo = pod.DeepCopy(), n
						fijarNodo(listo, nodo)
						break
					}
				}
			}
			if nodo != "" {
				ac, am := Pide(listo)
				t.mu.Lock()
				t.apartados[name] = apartado{nodo, ac, am}
				t.mu.Unlock()
				if k.Aparto != nil {
					k.Aparto(nodo, ac, am)
				}
				aparto = true
				decidido()
				if soltado && sol != nil {
					if err := sol.Volver(ctx); err != nil {
						return pod, "", nada, err // the defer gives the room back
					}
					soltado = false
				}
				if dicho {
					fmt.Fprintf(w, "rendimiento: there is room on %s; the step starts\n", nodo)
				}
				aparto = false // the caller gives it back
				return listo, nodo, func() { k.liberar(name) }, nil
			}
		}
		decidido()
		if _, alguno := f.donde(pod); !alguno {
			return pod, "", nada, nil // it fits on no node: the scheduler will say why
		}
		if !dicho {
			fmt.Fprintf(w, "rendimiento: waiting for room: it asks for %s of CPU and %s of memory; %s\n",
				resource.NewMilliQuantity(c, resource.DecimalSI), resource.NewQuantity(m, resource.BinarySI), f.masLibre(pod))
			dicho = true
		}
		if detalle := k.espera(yo, f); detalle != ultimo {
			fmt.Fprintln(w, "rendimiento: queue", detalle)
			ultimo = detalle
		}
		if !soltado && sol != nil {
			sol.Soltar() // waiting, it holds no slot
			soltado = true
		}
		t.mu.Lock()
		ch := t.cambio
		t.mu.Unlock()
		select {
		case <-ctx.Done():
			// Cancelled while waiting: the step does not run, so it takes no
			// slot back (waiting for one could keep Run from returning while
			// long steps hold them all); the Runner's Soltar finds none to give.
			soltado = false
			return pod, "", nada, ctx.Err()
		case <-ch:
		case <-time.After(taquillaMira):
		}
	}
}

// Protect one node per older request. Prefer a fit now, then a node
// where finishing our own CI steps will suffice (idle CPU on a node
// occupied by permanent services might never be enough). Tie by name:
// informer order can change between looks. Projections never admit pods.
func (f *foto) proteger(p *corev1.Pod) string {
	c, m := Pide(p)
	best, rank, cpu := "", -1, int64(0)
	for _, n := range f.nodos {
		if !podriaEn(p, n) {
			continue
		}
		l := f.libre[n.Name]
		r := 0
		if v := f.finCI[n.Name]; v[0] >= c && v[1] >= m {
			r = 1
		}
		if l[0] >= c && l[1] >= m {
			r = 2
		}
		if r > rank || (r == rank && (l[0] > cpu || (l[0] == cpu && n.Name < best))) {
			best, rank, cpu = n.Name, r, l[0]
		}
	}
	return best
}

func (k *KubeExecutor) miTurno(yo *turno, nodo string, f *foto) bool {
	t := k.taq()
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, x := range t.fila {
		if x == yo {
			return true
		}
		if time.Since(x.desde) <= taquillaTurno {
			continue
		}
		if x.spec == nil {
			return false
		}
		if f.proteger(x.spec) != nodo {
			continue
		}
		c, m := Pide(x.spec)
		dc, dm := Pide(yo.spec)
		l := f.libre[nodo]
		// Do not deepen either deficit. A zero-request build can pass.
		if dc > max(l[0]-c, 0) || dm > max(l[1]-m, 0) {
			return false
		}
	}
	return true
}

func podriaEn(pod *corev1.Pod, n corev1.Node) bool {
	c, m := Pide(pod)
	return nodoListo(n) && !n.Spec.Unschedulable && tolera(pod, n) && afin(pod, n) &&
		n.Status.Allocatable.Cpu().MilliValue() >= c && n.Status.Allocatable.Memory().Value() >= m
}

func (k *KubeExecutor) liberar(name string) {
	t := k.taq()
	t.mu.Lock()
	delete(t.apartados, name)
	t.mu.Unlock()
	t.avisar()
}

// masLibre says where the most CPU is left, among the nodes the pod may go to.
func (f *foto) masLibre(pod *corev1.Pod) string {
	best, cpu := "", int64(-1)
	for _, n := range f.nodos {
		if !nodoListo(n) || n.Spec.Unschedulable || !tolera(pod, n) || !afin(pod, n) {
			continue
		}
		if l := f.libre[n.Name]; l[0] > cpu {
			best, cpu = n.Name, l[0]
		}
	}
	if best == "" {
		return "no node takes it now"
	}
	return fmt.Sprintf("the most free is %s on %s", resource.NewMilliQuantity(max(cpu, 0), resource.DecimalSI), best)
}

// One snapshot per change, including both requested and available resources.
// No other run's name, labels or image references enter this step's log.
func (k *KubeExecutor) espera(yo *turno, f *foto) string {
	c, m := Pide(yo.spec)
	rows := []string{}
	for _, n := range f.nodos {
		l := f.libre[n.Name]
		reason := f.motivos[n.Name]
		switch {
		case reason != "":
		case !nodoListo(n):
			reason = "offline"
		case n.Spec.Unschedulable:
			reason = "cordoned"
		case !afin(yo.spec, n):
			reason = "excluded"
		case !tolera(yo.spec, n):
			reason = "taint"
		default:
			var why []string
			if l[0] < c {
				why = append(why, "cpu")
			}
			if l[1] < m {
				why = append(why, "memory")
			}
			if !k.miTurno(yo, n.Name, f) {
				why = append(why, "priority")
			}
			reason = strings.Join(why, "+")
		}
		if reason != "" {
			rows = append(rows, fmt.Sprintf("%s:%d:%d:%s", n.Name, l[0], l[1], reason))
		}
	}
	sort.Strings(rows)
	return fmt.Sprintf("%d %d %s", c, m, strings.Join(rows, " "))
}

// EsperanNodo is how many steps have waited for a node with room for at
// least that long: the cluster has no room for more work now.
func (k *KubeExecutor) EsperanNodo(desde time.Duration) int {
	t := k.taq()
	t.mu.Lock()
	defer t.mu.Unlock()
	n := 0
	for _, x := range t.fila {
		if time.Since(x.desde) >= desde {
			n++
		}
	}
	return n
}
