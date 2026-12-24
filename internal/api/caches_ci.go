package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/platform"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// The CI caches on the Infrastructure page (Ruta 358): what each node's
// disk has, why a node takes no steps, what its maintenance may do, and a
// cleaning by hand. The API only reads, and writes down what was asked: the
// process that runs the queue, which knows the caches its steps have,
// measures and removes (platform.CachesCI).

// CachesDelCluster is what the API asks the cluster of the caches.
type CachesDelCluster interface {
	Nodos(ctx context.Context) ([]corev1.Node, error)
	CachesEnUso(ctx context.Context) (map[string]bool, error)
	GuardaCaches(n corev1.Node) bool
	VolumenesCache(ctx context.Context) ([]pipeline.VolumenCache, error)
	BuildkitOcupados(ctx context.Context) (map[string]bool, error)
}

// maxCachesPorLimpieza is how many one cleaning may name.
const maxCachesPorLimpieza = 200

// maxTopeGiB is the largest limit the maintenance takes.
const maxTopeGiB = 100000

// CacheView is a cache in a node's list.
type CacheView struct {
	platform.CarpetaCI
	EnUso bool `json:"enUso,omitempty"`
	// Sugerida: the maintenance would remove it now to get to the target.
	Sugerida bool `json:"sugerida,omitempty"`
}

// CachesNodoView is a node: its disk, its caches and why it takes no steps.
type CachesNodoView struct {
	Nodo string `json:"nodo"`
	// Guarda: it keeps caches on its own disk (a node «a ratos»).
	Guarda  bool     `json:"guarda"`
	Motivos []string `json:"motivos"`
	// LibrePct is its disk's free share, from the metrics (read once a
	// minute) or else from the last measure; absent when neither knows.
	LibrePct    *float64    `json:"librePct,omitempty"`
	DeMetricas  bool        `json:"deMetricas"`
	Total       int64       `json:"total"`
	Libre       int64       `json:"libre"`
	MedidaAt    *time.Time  `json:"medidaAt,omitempty"`
	Error       string      `json:"error,omitempty"`
	Caches      []CacheView `json:"caches"`
	Ocupan      int64       `json:"ocupan"`
	Recuperable int64       `json:"recuperable"`
	Restos      int64       `json:"restos"`
	Ajenas      int         `json:"ajenas"`
	AjenasBytes int64       `json:"ajenasBytes"`
	// Abierta: a measure or a cleaning is asked or going there.
	Abierta string `json:"abierta,omitempty"`
}

// BuildkitView is a daemon's own cache.
type BuildkitView struct {
	Demonio string `json:"demonio"`
	Nodo    string `json:"nodo,omitempty"`
	pipeline.UsoBuildkit
	MedidaAt *time.Time `json:"medidaAt,omitempty"`
	Error    string     `json:"error,omitempty"`
	// Ocupado: it builds now, so nothing of it is cleaned.
	Ocupado bool `json:"ocupado"`
	// Abierta: a measure or a cleaning of it is asked or going.
	Abierta string `json:"abierta,omitempty"`
}

// CachesView is all of it.
type CachesView struct {
	Ajuste    store.AjusteCaches      `json:"ajuste"`
	PisoPct   int                     `json:"pisoPct"`
	Nodos     []CachesNodoView        `json:"nodos"`
	Volumenes []pipeline.VolumenCache `json:"volumenes"`
	Buildkit  []BuildkitView          `json:"buildkit"`
	// BuildkitHoras is how lately used what a cleaning of BuildKit leaves is.
	BuildkitHoras int                 `json:"buildkitHoras"`
	Tareas        []store.TareaCaches `json:"tareas"`
}

const pisoPct = int(pipeline.DiscoMinimo * 100)

// vistaCaches reads all of it. Without a word from the cluster about which
// caches are in use, every one counts as in use.
func (s *Server) vistaCaches(ctx context.Context) (CachesView, error) {
	v := CachesView{PisoPct: pisoPct, BuildkitHoras: int(pipeline.BuildkitReciente.Hours()), Nodos: []CachesNodoView{}, Volumenes: []pipeline.VolumenCache{}, Buildkit: []BuildkitView{}, Tareas: []store.TareaCaches{}}
	var err error
	if v.Ajuste, err = s.Store.GetAjusteCaches(ctx); err != nil {
		return v, err
	}
	if v.Tareas, err = s.Store.TareasCaches(ctx, 20); err != nil {
		return v, err
	}
	medidas, err := s.Store.MedidasCaches(ctx)
	if err != nil {
		return v, err
	}
	de := map[string]store.MedidaCI{}
	for _, m := range medidas {
		de[m.Clave] = m
		if d, ok := strings.CutPrefix(m.Clave, platform.ClaveCachesBuildkit); ok {
			b := BuildkitView{Demonio: d, Nodo: m.Nodo, MedidaAt: m.MedidaAt, Error: m.Error}
			b.UsoBuildkit, _ = platform.LeerMedidaBuildkit(m)
			for _, t := range v.Tareas {
				if t.Demonio == d && (t.Estado == store.CachesPedida || t.Estado == store.CachesEnCurso) {
					b.Abierta = t.Que
				}
			}
			v.Buildkit = append(v.Buildkit, b)
		}
	}
	if s.Caches == nil {
		return v, nil
	}
	nodos, err := s.Caches.Nodos(ctx)
	if err != nil {
		return v, err
	}
	uso, errUso := s.Caches.CachesEnUso(ctx)
	if vs, err := s.Caches.VolumenesCache(ctx); err == nil {
		v.Volumenes = vs
	}
	ocupados, errOcupados := s.Caches.BuildkitOcupados(ctx)
	for i := range v.Buildkit {
		v.Buildkit[i].Ocupado = errOcupados != nil || ocupados[v.Buildkit[i].Demonio]
	}
	motivos := s.motivosDeNodos()
	now := time.Now()
	for _, n := range nodos {
		x := CachesNodoView{Nodo: n.Name, Guarda: s.Caches.GuardaCaches(n), Motivos: motivos.De(n), Caches: []CacheView{}}
		if motivos.Disco != nil {
			if l, ok := motivos.Disco(n.Name); ok {
				pct := l * 100
				x.LibrePct, x.DeMetricas = &pct, true
			}
		}
		m, medido := de[platform.ClaveCachesNodo+n.Name]
		if medido && x.Guarda {
			x.Error = m.Error
			if md, ok := platform.LeerMedidaNodo(m); ok {
				x.deMedida(md, m.MedidaAt, uso, errUso != nil, v.Ajuste, now)
			}
		}
		for _, t := range v.Tareas {
			if t.Nodo == n.Name && (t.Estado == store.CachesPedida || t.Estado == store.CachesEnCurso) {
				x.Abierta = t.Que
			}
		}
		v.Nodos = append(v.Nodos, x)
	}
	return v, nil
}

// deMedida fills the node's view from its last measure.
func (x *CachesNodoView) deMedida(md platform.MedidaNodo, at *time.Time, uso map[string]bool, noSeSabe bool, aj store.AjusteCaches, now time.Time) {
	x.MedidaAt, x.Total, x.Libre = at, md.Total, md.Libre
	x.Restos, x.Ajenas, x.AjenasBytes = md.Restos, md.Ajenas, md.AjenasBytes
	if x.LibrePct == nil {
		pct := float64(md.Libre) * 100 / float64(md.Total)
		x.LibrePct = &pct
	}
	var plan []platform.CarpetaCI
	if !noSeSabe {
		plan = platform.PlanCaches(md, uso, aj.MetaPct, aj.Tope(), now)
	}
	x.Recuperable = md.Restos
	for _, c := range md.Carpetas {
		cv := CacheView{CarpetaCI: c, EnUso: noSeSabe || uso[c.Nombre]}
		cv.Sugerida = slices.ContainsFunc(plan, func(p platform.CarpetaCI) bool { return p.Nombre == c.Nombre })
		x.Ocupan += c.Bytes
		if !cv.EnUso {
			x.Recuperable += c.Bytes
		}
		x.Caches = append(x.Caches, cv)
	}
	slices.SortStableFunc(x.Caches, func(a, b CacheView) int { return a.Usada.Compare(b.Usada) })
}

// motivosDeNodos is what decides where steps go now, as the taquilla has it.
func (s *Server) motivosDeNodos() pipeline.Motivos {
	var m pipeline.Motivos
	if s.Environment != nil {
		m.Fuera = append(m.Fuera, s.Environment.Config.ExcludeNodes...)
	}
	if s.Capacity != nil {
		m.Fuera = append(m.Fuera, s.Capacity.Get().NodesOff...)
		m.Ocupados = s.Capacity.Busy()
		m.Disco = s.Capacity.Disco
		m.SinPruebas = func(n string) bool { return s.Capacity.ARatos(n).SinPruebas }
	}
	return m
}

func (s *Server) escribirCaches(w http.ResponseWriter, r *http.Request) {
	v, err := s.vistaCaches(r.Context())
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, v)
}

func (s *Server) getCachesCI(w http.ResponseWriter, r *http.Request, _ string) {
	s.escribirCaches(w, r)
}

// putCachesCI sets the maintenance: on or off, its target and its trigger.
func (s *Server) putCachesCI(w http.ResponseWriter, r *http.Request, login string) {
	var in store.AjusteCaches
	if !readJSON(w, r, &in) {
		return
	}
	if in.DisparoPct < pisoPct || in.MetaPct < in.DisparoPct+3 || in.MetaPct > 60 {
		httpError(w, http.StatusBadRequest, "the cleaning starts at 15% free or more, and its target is at least 3 points over that and 60% at most")
		return
	}
	if in.TopeGiB != nil && (*in.TopeGiB < 1 || *in.TopeGiB > maxTopeGiB) {
		httpError(w, http.StatusBadRequest, "the limit is from 1 to 100000 GiB, or empty for none")
		return
	}
	if err := s.Store.SaveAjusteCaches(r.Context(), in, login); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	anotarDetalle(r, "encendido", in.Encendido)
	anotarDetalle(r, "meta", in.MetaPct)
	anotarDetalle(r, "disparo", in.DisparoPct)
	if in.TopeGiB != nil {
		anotarDetalle(r, "tope_gib", *in.TopeGiB)
	}
	s.Log.Info("the CI caches' maintenance changed", "on", in.Encendido, "target", in.MetaPct, "trigger", in.DisparoPct, "limitBytes", in.Tope(), "by", login)
	s.escribirCaches(w, r)
}

// nodoConCaches is the path's node when it keeps caches and can be reached
// now; else it answers why not.
func (s *Server) nodoConCaches(w http.ResponseWriter, r *http.Request) string {
	if s.Caches == nil {
		httpError(w, http.StatusServiceUnavailable, "this platform does not see its cluster's caches")
		return ""
	}
	nodos, err := s.Caches.Nodos(r.Context())
	if err != nil {
		httpError(w, http.StatusBadGateway, err.Error())
		return ""
	}
	name := r.PathValue("node")
	i := slices.IndexFunc(nodos, func(n corev1.Node) bool { return n.Name == name && s.Caches.GuardaCaches(n) })
	switch {
	case i < 0:
		httpError(w, http.StatusNotFound, "that node keeps no caches on its disk")
	case !pipeline.NodoListo(nodos[i]):
		httpError(w, http.StatusConflict, "the node is off or does not answer")
	case pipeline.PresionDisco(nodos[i]):
		httpError(w, http.StatusConflict, "the node is under disk pressure and takes no new pod: free space there by hand first")
	default:
		return name
	}
	return ""
}

// medirCachesCI asks for a measure now.
func (s *Server) medirCachesCI(w http.ResponseWriter, r *http.Request, login string) {
	if nodo := s.nodoConCaches(w, r); nodo != "" {
		s.pedirCaches(w, r, store.TareaCaches{Nodo: nodo, Que: store.CachesMedir, Por: login, Estado: store.CachesPedida})
	}
}

// limpiarCachesCI asks to remove the caches a person chose, each as they
// saw it ({"caches": [{"nombre": "cache-tienda-web", "usada": "…"}]}): one
// that is not in the last measure like that is not asked for.
func (s *Server) limpiarCachesCI(w http.ResponseWriter, r *http.Request, login string) {
	nodo := s.nodoConCaches(w, r)
	if nodo == "" {
		return
	}
	var in struct {
		Caches []struct {
			Nombre string    `json:"nombre"`
			Usada  time.Time `json:"usada"`
		} `json:"caches"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if len(in.Caches) == 0 || len(in.Caches) > maxCachesPorLimpieza {
		httpError(w, http.StatusBadRequest, "choose from 1 to 200 caches")
		return
	}
	medidas, err := s.Store.MedidasCaches(r.Context())
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var md platform.MedidaNodo
	for _, m := range medidas {
		if m.Clave == platform.ClaveCachesNodo+nodo {
			md, _ = platform.LeerMedidaNodo(m)
		}
	}
	caches, nombres := []pipeline.CarpetaCache{}, []string{}
	for _, c := range in.Caches {
		i := slices.IndexFunc(md.Carpetas, func(f platform.CarpetaCI) bool {
			return f.Nombre == c.Nombre && f.Usada.Equal(c.Usada) && pipeline.EsCacheCI(f.Nombre)
		})
		if i < 0 {
			httpError(w, http.StatusConflict, "the caches changed since you looked: look at the list again")
			return
		}
		if !slices.Contains(nombres, c.Nombre) {
			caches, nombres = append(caches, md.Carpetas[i].CarpetaCache), append(nombres, c.Nombre)
		}
	}
	raw, err := json.Marshal(caches)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	anotarDetalle(r, "caches", nombres)
	s.pedirCaches(w, r, store.TareaCaches{Nodo: nodo, Que: store.CachesLimpiar, Por: login, Caches: raw, Estado: store.CachesPedida})
}

// demonioMedido is the path's BuildKit daemon as it was last measured; else
// it answers why not.
func (s *Server) demonioMedido(w http.ResponseWriter, r *http.Request) (store.MedidaCI, bool) {
	if s.Caches == nil {
		httpError(w, http.StatusServiceUnavailable, "this platform does not see its cluster's caches")
		return store.MedidaCI{}, false
	}
	medidas, err := s.Store.MedidasCaches(r.Context())
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return store.MedidaCI{}, false
	}
	i := slices.IndexFunc(medidas, func(m store.MedidaCI) bool { return m.Clave == platform.ClaveCachesBuildkit+r.PathValue("daemon") })
	if i < 0 {
		httpError(w, http.StatusNotFound, "there is no BuildKit daemon with that name")
		return store.MedidaCI{}, false
	}
	return medidas[i], true
}

// medirBuildkit asks for a measure of a daemon's cache now.
func (s *Server) medirBuildkit(w http.ResponseWriter, r *http.Request, login string) {
	if m, ok := s.demonioMedido(w, r); ok {
		s.pedirCaches(w, r, store.TareaCaches{Nodo: m.Nodo, Demonio: r.PathValue("daemon"), Que: store.CachesMedir, Por: login, Estado: store.CachesPedida})
	}
}

// limpiarBuildkit asks to prune a daemon's cache, as the person saw it
// ({"medidaAt": "…"}): what was used after that, or in the day before it,
// stays, so no more goes than what the page said.
func (s *Server) limpiarBuildkit(w http.ResponseWriter, r *http.Request, login string) {
	m, ok := s.demonioMedido(w, r)
	if !ok {
		return
	}
	var in struct {
		MedidaAt time.Time `json:"medidaAt"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	uso, medido := platform.LeerMedidaBuildkit(m)
	if !medido || !m.MedidaAt.Equal(in.MedidaAt) {
		httpError(w, http.StatusConflict, "the cache was measured again since you looked: look at it again")
		return
	}
	if uso.Limpiable == 0 {
		httpError(w, http.StatusConflict, "there is nothing to clean in that daemon's cache")
		return
	}
	ocupados, err := s.Caches.BuildkitOcupados(r.Context())
	if err != nil {
		httpError(w, http.StatusBadGateway, err.Error())
		return
	}
	demonio := r.PathValue("daemon")
	if ocupados[demonio] {
		httpError(w, http.StatusConflict, "that BuildKit daemon is building now: ask again when it ends")
		return
	}
	raw, err := json.Marshal(pipeline.PodaBuildkit{Antes: in.MedidaAt.Add(-pipeline.BuildkitReciente)})
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.pedirCaches(w, r, store.TareaCaches{Nodo: m.Nodo, Demonio: demonio, Que: store.CachesLimpiar, Por: login, Caches: raw, Estado: store.CachesPedida})
}

func (s *Server) pedirCaches(w http.ResponseWriter, r *http.Request, t store.TareaCaches) {
	t, err := s.Store.PedirTareaCaches(r.Context(), t)
	if errors.Is(err, store.ErrTareaCachesAbierta) {
		httpError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	anotarDetalle(r, "tarea", t.ID)
	s.escribirCaches(w, r)
}
