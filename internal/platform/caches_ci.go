package platform

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- the CI caches' maintenance (Ruta 358) ----
//
// A node «a ratos» with less than 15 % of its disk free takes no test with
// a cache. What fills it is, as a rule, the caches themselves, and they were
// only let go after seven days unused, when another test started there: with
// the node out, none started, and nothing freed it. This runs by itself,
// whether or not there are tests: it measures each node's caches and each
// BuildKit daemon's, does what a person asks on the page, and, once turned
// on, removes the least used caches of a node under the trigger until it
// has the target free. A daemon's own cache goes the same way, through the
// daemon (Ruta 367): with its node short of room once the node's caches went,
// or over the limit in GiB, and never while it builds.
//
// It runs in the process that holds the run queue's lock, the one whose
// steps set caches aside: so a cache is never removed under a step.

// How often the maintenance looks, and how long a measure is good for.
const (
	cachesMira      = 15 * time.Second
	cachesMedida    = 6 * time.Hour
	cachesFresca    = 30 * time.Minute // under the trigger, and before it cleans
	cachesReintento = 30 * time.Minute // after a measure that failed
	cachesDescanso  = time.Hour        // between two cleanings of its own on a node
	// CachesReciente: a cache used this lately is not one it picks.
	CachesReciente = time.Hour
	cachesPasos    = 60 * 24 * time.Hour
)

// The keys of the measures (store.MedidaCI.Clave).
const (
	ClaveCachesNodo     = "nodo/"
	ClaveCachesBuildkit = "buildkit/"
)

// AccionLimpiarCaches is what the bitácora says of a cleaning that ended.
const AccionLimpiarCaches = "caches_limpiar"

// CarpetaCI is a cache of a node with whose it is: App and Paso are empty
// when no step that ran lately has it (an app or a step no longer there).
type CarpetaCI struct {
	pipeline.CarpetaCache
	App   string `json:"app,omitempty"`
	Paso  string `json:"paso,omitempty"`
	Lugar int    `json:"lugar,omitempty"` // which of the step's caches, from 1
}

// MedidaNodo is a node's measure as it is kept.
type MedidaNodo struct {
	pipeline.MedidaCaches
	Carpetas []CarpetaCI `json:"carpetas"`
}

// CachesCI is the maintenance.
type CachesCI struct {
	Store interface {
		GetAjusteCaches(ctx context.Context) (store.AjusteCaches, error)
		MedidasCaches(ctx context.Context) ([]store.MedidaCI, error)
		GuardarMedidaCaches(ctx context.Context, clave, nodo string, datos any, at time.Time, problema string) error
		PedirTareaCaches(ctx context.Context, t store.TareaCaches) (store.TareaCaches, error)
		TomarTareaCaches(ctx context.Context) (store.TareaCaches, error)
		TerminarTareaCaches(ctx context.Context, id int64, estado string, resultado any, problema string) error
		InterrumpirTareasCaches(ctx context.Context) error
		TareasCaches(ctx context.Context, n int) ([]store.TareaCaches, error)
		PasosConCache(ctx context.Context, desde time.Time) ([]store.PasoDeApp, error)
		AnotarBitacora(ctx context.Context, b store.Bitacora) (store.Bitacora, error)
	}
	Cluster interface {
		NodosConCaches(ctx context.Context) ([]corev1.Node, error)
		CachesEnUso(ctx context.Context) (map[string]bool, error)
		MedirCaches(ctx context.Context, nodo string) (pipeline.MedidaCaches, error)
		LimpiarCaches(ctx context.Context, nodo string, caches []pipeline.CarpetaCache, meta int64) (pipeline.Limpieza, error)
		QuitarMantenedores(ctx context.Context) error
		DemoniosBuildkit(ctx context.Context) []pipeline.DemonioBuildkit
		MedirBuildkit(ctx context.Context, addr string) (pipeline.UsoBuildkit, error)
		BuildkitOcupados(ctx context.Context) (map[string]bool, error)
		PodarBuildkit(ctx context.Context, addr string, p pipeline.PodaBuildkit) (pipeline.PodaHecha, error)
	}
	// Disco is the share of a node's disk free now, and DiscoTotal its size,
	// when the metrics say.
	Disco      func(nodo string) (float64, bool)
	DiscoTotal func(nodo string) (int64, bool)
	Log        *slog.Logger
	Now        func() time.Time // time.Now when nil

	tibiasMu sync.Mutex
	tibiasAt time.Time
	tibias   map[string]map[string]time.Time // cache → node → last used
}

func (c *CachesCI) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Run looks until ctx ends. What an earlier process left going is ended
// first: its pods are removed, and its cleanings marked as cut short (the
// next one finishes what they set aside).
func (c *CachesCI) Run(ctx context.Context) {
	if err := errors.Join(c.Cluster.QuitarMantenedores(ctx), c.Store.InterrumpirTareasCaches(ctx)); err != nil {
		c.Log.Warn("CI caches: could not end what an earlier process left", "err", err)
	}
	for {
		if err := c.Vuelta(ctx); err != nil && ctx.Err() == nil {
			c.Log.Warn("CI caches: the maintenance could not do everything", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(cachesMira):
		}
	}
}

// Vuelta is one look: what people asked, the measures that are due, and the
// cleaning of the nodes under the trigger when it is on.
func (c *CachesCI) Vuelta(ctx context.Context) error {
	nodos, err := c.Cluster.NodosConCaches(ctx)
	if err != nil {
		return err
	}
	for {
		t, err := c.Store.TomarTareaCaches(ctx)
		if errors.Is(err, store.ErrNotFound) {
			break
		}
		if err != nil {
			return err
		}
		c.hacer(ctx, nodos, t)
	}
	aj, err := c.Store.GetAjusteCaches(ctx)
	if err != nil {
		return err
	}
	medidas, err := c.Store.MedidasCaches(ctx)
	if err != nil {
		return err
	}
	de := map[string]store.MedidaCI{}
	for _, m := range medidas {
		de[m.Clave] = m
	}
	var errs []error
	repuestos := map[string]bool{} // got to the target with their own caches
	for _, n := range nodos {
		if !pipeline.NodoListo(n) || pipeline.PresionDisco(n) {
			continue // off, or its kubelet takes no pod: nothing can look there
		}
		m := de[ClaveCachesNodo+n.Name]
		aj := ajusteDe(aj, n)
		bajo := c.bajo(n.Name, m, aj.DisparoPct)
		if c.toca(m, bajo || (aj.Encendido && pasado(m, aj.Tope()))) {
			if err := c.medir(ctx, n.Name); err != nil {
				errs = append(errs, err)
				continue
			}
			if m, err = c.medidaDe(ctx, ClaveCachesNodo+n.Name); err != nil {
				errs = append(errs, err)
				continue
			}
			bajo = c.bajo(n.Name, m, aj.DisparoPct)
		}
		if aj.Encendido && (bajo || pasado(m, aj.Tope())) {
			errs = append(errs, c.sola(ctx, n.Name, m, aj, bajo))
			if m, err = c.medidaDe(ctx, ClaveCachesNodo+n.Name); err != nil {
				errs = append(errs, err)
				continue
			}
			if md, ok := LeerMedidaNodo(m); ok && c.now().Sub(*m.MedidaAt) < cachesFresca && md.Libre*100 >= md.Total*int64(aj.MetaPct) {
				repuestos[n.Name] = true
			}
		}
		de[m.Clave] = m
	}
	for _, d := range c.Cluster.DemoniosBuildkit(ctx) {
		errs = append(errs, c.demonio(ctx, d, de, aj, repuestos[d.Nodo]))
	}
	return errors.Join(errs...)
}

// TopeSinElegir is the most, in GiB, the CI caches of one of the cluster's
// own nodes may take until an administrator saves the maintenance's setting.
const TopeSinElegir = 40

// ajusteDe is the setting as it is for a node. The cluster's own nodes also
// run the apps: until somebody chooses, their caches are kept under
// TopeSinElegir rather than left to grow. A node «a ratos» waits for a
// person to turn it on, as always.
func ajusteDe(aj store.AjusteCaches, n corev1.Node) store.AjusteCaches {
	if aj.Por == "" && n.Labels[pipeline.TaintARatos] != "true" {
		tope := TopeSinElegir
		aj.Encendido, aj.TopeGiB = true, &tope
	}
	return aj
}

// Tibias are the nodes that had a cache at their last measure, and when a
// step last used it there (pipeline.KubeExecutor.Tibias). Read again at most
// once a minute.
func (c *CachesCI) Tibias(cache string) map[string]time.Time {
	c.tibiasMu.Lock()
	defer c.tibiasMu.Unlock()
	if c.now().Sub(c.tibiasAt) >= time.Minute {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		all, err := c.Store.MedidasCaches(ctx)
		c.tibiasAt = c.now()
		if err == nil {
			c.tibias = map[string]map[string]time.Time{}
			for _, m := range all {
				nodo, ok := strings.CutPrefix(m.Clave, ClaveCachesNodo)
				md, medido := LeerMedidaNodo(m)
				if !ok || !medido {
					continue
				}
				for _, f := range md.Carpetas {
					if c.tibias[f.Nombre] == nil {
						c.tibias[f.Nombre] = map[string]time.Time{}
					}
					c.tibias[f.Nombre][nodo] = f.Usada
				}
			}
		}
	}
	return c.tibias[cache]
}

// demonio measures a BuildKit daemon's cache when it is due, and with the
// maintenance on prunes it when it is over the limit or its node's disk is
// under the trigger.
func (c *CachesCI) demonio(ctx context.Context, d pipeline.DemonioBuildkit, de map[string]store.MedidaCI, aj store.AjusteCaches, repuesto bool) error {
	m := de[ClaveCachesBuildkit+d.Nombre]
	var libre int64
	if n := de[ClaveCachesNodo+d.Nodo]; aj.Encendido && d.Nodo != "" && !repuesto && c.bajo(d.Nodo, n, aj.DisparoPct) {
		libre = c.discoTotal(d.Nodo, n) * int64(aj.MetaPct) / 100
	}
	falta := func() bool {
		uso, ok := LeerMedidaBuildkit(m)
		return aj.Encendido && ok && (libre > 0 || (aj.Tope() > 0 && uso.Total > aj.Tope()))
	}
	_, ok := LeerMedidaBuildkit(m)
	if c.toca(m, falta()) || (!ok && m.Error == "") {
		if err := c.medirDemonio(ctx, d); err != nil {
			return err
		}
		var err error
		if m, err = c.medidaDe(ctx, ClaveCachesBuildkit+d.Nombre); err != nil {
			return err
		}
	}
	if !falta() {
		return nil
	}
	return c.podarSola(ctx, d, m, pipeline.PodaBuildkit{Antes: c.now().Add(-pipeline.BuildkitReciente), TopeBytes: aj.Tope(), LibreBytes: libre})
}

// discoTotal is the size of a node's disk, by the metrics or its last
// measure; 0 when neither knows.
func (c *CachesCI) discoTotal(nodo string, m store.MedidaCI) int64 {
	if c.DiscoTotal != nil {
		if t, ok := c.DiscoTotal(nodo); ok {
			return t
		}
	}
	md, _ := LeerMedidaNodo(m)
	return md.Total
}

// pasado says whether a node's CI caches took more than tope at its last
// measure (0: no limit).
func pasado(m store.MedidaCI, tope int64) bool {
	md, ok := LeerMedidaNodo(m)
	return ok && tope > 0 && md.ocupan() > tope
}

// ocupan is what the node's CI caches take.
func (m MedidaNodo) ocupan() int64 {
	var n int64
	for _, f := range m.Carpetas {
		n += f.Bytes
	}
	return n
}

// LeerMedidaBuildkit is a daemon's kept measure, false when it has none, or
// one of a version that did not say what a prune would remove.
func LeerMedidaBuildkit(m store.MedidaCI) (pipeline.UsoBuildkit, bool) {
	var u struct {
		pipeline.UsoBuildkit
		Limpiable *int64 `json:"limpiable"`
	}
	if m.MedidaAt == nil || json.Unmarshal(m.Datos, &u) != nil || u.Limpiable == nil {
		return pipeline.UsoBuildkit{}, false
	}
	u.UsoBuildkit.Limpiable = *u.Limpiable
	return u.UsoBuildkit, true
}

// toca says whether a measure is due: never made, old, or not so new with
// the node under the trigger. One that failed waits before it is tried again.
func (c *CachesCI) toca(m store.MedidaCI, bajo bool) bool {
	now := c.now()
	if m.Error != "" && now.Sub(m.IntentoAt) < cachesReintento {
		return false
	}
	if m.MedidaAt == nil {
		return true
	}
	vale := cachesMedida
	if bajo {
		vale = cachesFresca
	}
	return now.Sub(*m.MedidaAt) >= vale
}

// bajo says whether the node has less than pct of its disk free, by the
// metrics or, without them, by its last measure.
func (c *CachesCI) bajo(nodo string, m store.MedidaCI, pct int) bool {
	if c.Disco != nil {
		if l, ok := c.Disco(nodo); ok {
			return l*100 < float64(pct)
		}
	}
	md, ok := LeerMedidaNodo(m)
	return ok && md.Libre*100 < md.Total*int64(pct)
}

// LeerMedidaNodo is a node's kept measure, false when it has none.
func LeerMedidaNodo(m store.MedidaCI) (MedidaNodo, bool) {
	var md MedidaNodo
	if m.MedidaAt == nil || json.Unmarshal(m.Datos, &md) != nil || md.Total <= 0 {
		return MedidaNodo{}, false
	}
	return md, true
}

func (c *CachesCI) medidaDe(ctx context.Context, clave string) (store.MedidaCI, error) {
	all, err := c.Store.MedidasCaches(ctx)
	if err != nil {
		return store.MedidaCI{}, err
	}
	for _, m := range all {
		if m.Clave == clave {
			return m, nil
		}
	}
	return store.MedidaCI{}, store.ErrNotFound
}

// guardar keeps a measure, or that it failed.
func (c *CachesCI) guardar(ctx context.Context, clave, nodo string, datos any, errMedir error) error {
	if ctx.Err() != nil {
		return ctx.Err() // cut short, not failed
	}
	problema := ""
	if errMedir != nil {
		problema = errMedir.Error()
	}
	return errors.Join(errMedir, c.Store.GuardarMedidaCaches(ctx, clave, nodo, datos, c.now(), problema))
}

// medir measures a node and keeps it, each cache with whose it is.
func (c *CachesCI) medir(ctx context.Context, nodo string) error {
	m, err := c.Cluster.MedirCaches(ctx, nodo)
	var md MedidaNodo
	if err == nil {
		pasos, errPasos := c.Store.PasosConCache(ctx, c.now().Add(-cachesPasos))
		if errPasos != nil {
			return errPasos
		}
		md = MedidaNodo{MedidaCaches: m, Carpetas: deQuien(m.Carpetas, pasos)}
		md.MedidaCaches.Carpetas = nil
	}
	return c.guardar(ctx, ClaveCachesNodo+nodo, nodo, md, err)
}

// medirDemonio measures a daemon's cache and keeps it.
func (c *CachesCI) medirDemonio(ctx context.Context, d pipeline.DemonioBuildkit) error {
	uso, err := c.Cluster.MedirBuildkit(ctx, d.Addr)
	return c.guardar(ctx, ClaveCachesBuildkit+d.Nombre, d.Nodo, uso, err)
}

// deQuien puts each cache's app and step beside it: the names the steps
// that ran lately make, never read backwards from the folder's.
func deQuien(carpetas []pipeline.CarpetaCache, pasos []store.PasoDeApp) []CarpetaCI {
	por := map[string]CarpetaCI{}
	for _, p := range pasos {
		for i, n := range pipeline.CacheNames(p.App, p.Paso) {
			if _, ya := por[n]; !ya {
				por[n] = CarpetaCI{App: p.App, Paso: p.Paso, Lugar: i + 1}
			}
		}
	}
	out := []CarpetaCI{}
	for _, f := range carpetas {
		x := por[f.Nombre]
		x.CarpetaCache = f
		out = append(out, x)
	}
	return out
}

// PlanCaches are the caches to remove for a node to get back to metaPct of
// its disk free, and its caches to tope bytes (0: no limit), the least used
// first and no more than it takes: not one in use, nor one used in the last
// hour. Short of the target when they are not enough.
func PlanCaches(m MedidaNodo, enUso map[string]bool, metaPct int, tope int64, now time.Time) []CarpetaCI {
	falta := m.Total*int64(metaPct)/100 - m.Libre - m.Restos
	if tope > 0 {
		falta = max(falta, m.ocupan()-tope)
	}
	orden := slices.Clone(m.Carpetas)
	slices.SortStableFunc(orden, func(a, b CarpetaCI) int { return a.Usada.Compare(b.Usada) })
	out := []CarpetaCI{}
	for _, f := range orden {
		if falta <= 0 {
			break
		}
		if enUso[f.Nombre] || now.Sub(f.Usada) < CachesReciente || f.Bytes <= 0 {
			continue
		}
		out = append(out, f)
		falta -= f.Bytes
	}
	return out
}

// descansa says whether the maintenance cleaned there less than
// cachesDescanso ago: a node's caches (demonio ""), or a daemon's.
func (c *CachesCI) descansa(ctx context.Context, nodo, demonio string) (bool, error) {
	ultimas, err := c.Store.TareasCaches(ctx, 100)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(ultimas, func(t store.TareaCaches) bool {
		return t.Sola && t.Que == store.CachesLimpiar && t.Demonio == demonio && (demonio != "" || t.Nodo == nodo) && c.now().Sub(t.PedidaAt) < cachesDescanso
	}), nil
}

// sola is the maintenance's own cleaning of a node under the trigger (bajo),
// or whose caches are over the limit.
func (c *CachesCI) sola(ctx context.Context, nodo string, m store.MedidaCI, aj store.AjusteCaches, bajo bool) error {
	md, ok := LeerMedidaNodo(m)
	if !ok || c.now().Sub(*m.MedidaAt) >= cachesFresca {
		return nil // the last measure failed: nothing is removed on an old one
	}
	if ya, err := c.descansa(ctx, nodo, ""); err != nil || ya {
		return err
	}
	uso, err := c.Cluster.CachesEnUso(ctx)
	if err != nil {
		return err
	}
	metaPct := aj.MetaPct
	if !bajo {
		metaPct = 0 // only the limit
	}
	// The pod stops once the disk has this free; with the limit to reach
	// too, all of the plan goes.
	meta := md.Total * int64(metaPct) / 100
	if pasado(m, aj.Tope()) {
		meta = 0
	}
	plan := PlanCaches(md, uso, metaPct, aj.Tope(), c.now())
	if len(plan) == 0 && md.Restos == 0 {
		return nil // nothing of CI's to let go: the page says so
	}
	caches := []pipeline.CarpetaCache{}
	for _, f := range plan {
		caches = append(caches, f.CarpetaCache)
	}
	raw, err := json.Marshal(caches)
	if err != nil {
		return err
	}
	t, err := c.Store.PedirTareaCaches(ctx, store.TareaCaches{Nodo: nodo, Que: store.CachesLimpiar, Sola: true, Por: "rendimiento", Caches: raw,
		MetaBytes: meta, Estado: store.CachesEnCurso})
	if errors.Is(err, store.ErrTareaCachesAbierta) {
		return nil
	}
	if err != nil {
		return err
	}
	c.limpiar(ctx, t)
	return nil
}

// podarSola is the maintenance's own prune of a daemon: on a fresh measure,
// with something to remove, once an hour, and not while it builds (it looks
// again on the next round).
func (c *CachesCI) podarSola(ctx context.Context, d pipeline.DemonioBuildkit, m store.MedidaCI, p pipeline.PodaBuildkit) error {
	uso, ok := LeerMedidaBuildkit(m)
	if !ok || uso.Limpiable == 0 || c.now().Sub(*m.MedidaAt) >= cachesFresca {
		return nil
	}
	if ya, err := c.descansa(ctx, d.Nodo, d.Nombre); err != nil || ya {
		return err
	}
	ocupados, err := c.Cluster.BuildkitOcupados(ctx)
	if err != nil || ocupados[d.Nombre] {
		return err
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	t, err := c.Store.PedirTareaCaches(ctx, store.TareaCaches{Nodo: d.Nodo, Demonio: d.Nombre, Que: store.CachesLimpiar, Sola: true, Por: "rendimiento", Caches: raw, Estado: store.CachesEnCurso})
	if errors.Is(err, store.ErrTareaCachesAbierta) {
		return nil
	}
	if err != nil {
		return err
	}
	c.podar(ctx, d, t)
	return nil
}

// podar prunes a daemon's cache as a task says, writes how it went in the
// bitácora and measures it again.
func (c *CachesCI) podar(ctx context.Context, d pipeline.DemonioBuildkit, t store.TareaCaches) {
	var p pipeline.PodaBuildkit
	if err := json.Unmarshal(t.Caches, &p); err != nil {
		c.terminar(ctx, t, nil, err)
		return
	}
	hecha, err := c.Cluster.PodarBuildkit(ctx, d.Addr, p)
	c.terminar(ctx, t, pipeline.Limpieza{Caches: []pipeline.CacheLimpia{}, Buildkit: &hecha}, err)
	c.anotar(ctx, t, map[string]any{"tarea": t.ID, "registros": hecha.Registros, "bytes": hecha.Bytes, "ocupado": hecha.Ocupado}, err)
	c.Log.Info("BuildKit's cache pruned", "daemon", d.Nombre, "node", d.Nodo, "by", t.Por, "records", hecha.Registros, "bytes", hecha.Bytes, "building", hecha.Ocupado, "err", err)
	if ctx.Err() == nil && !hecha.Ocupado {
		if err := c.medirDemonio(ctx, d); err != nil {
			c.Log.Warn("CI caches: could not measure BuildKit after pruning", "daemon", d.Nombre, "err", err)
		}
	}
}

// anotar writes in the bitácora how a cleaning went.
func (c *CachesCI) anotar(ctx context.Context, t store.TareaCaches, detalle map[string]any, err error) {
	b := store.Bitacora{OrgID: store.DefaultOrg, QuienTipo: store.QuienPersona, Quien: t.Por, Por: "plataforma", Accion: AccionLimpiarCaches,
		Sobre: map[string]string{"nodo": t.Nodo}, Resultado: "ok", Detalle: detalle}
	if t.Demonio != "" {
		b.Sobre["demonio"] = t.Demonio
	}
	if t.Sola {
		b.QuienTipo = store.QuienPlataforma
	}
	if err != nil {
		b.Resultado = err.Error()
	}
	if _, errB := c.Store.AnotarBitacora(context.WithoutCancel(ctx), b); errB != nil {
		c.Log.Error("bitácora", "accion", b.Accion, "err", errB)
	}
}

// hacerDemonio does what a person asked of a daemon's cache.
func (c *CachesCI) hacerDemonio(ctx context.Context, t store.TareaCaches) {
	ds := c.Cluster.DemoniosBuildkit(ctx)
	i := slices.IndexFunc(ds, func(d pipeline.DemonioBuildkit) bool { return d.Nombre == t.Demonio })
	switch {
	case i < 0:
		c.terminar(ctx, t, nil, errors.New("that BuildKit daemon does not answer now"))
	case t.Que == store.CachesLimpiar:
		c.podar(ctx, ds[i], t)
	default:
		c.terminar(ctx, t, nil, c.medirDemonio(ctx, ds[i]))
	}
}

// hacer does what a person asked, when its node is there to do it.
func (c *CachesCI) hacer(ctx context.Context, nodos []corev1.Node, t store.TareaCaches) {
	if t.Demonio != "" {
		c.hacerDemonio(ctx, t)
		return
	}
	i := slices.IndexFunc(nodos, func(n corev1.Node) bool { return n.Name == t.Nodo })
	switch {
	case i < 0:
		c.terminar(ctx, t, nil, errors.New("that node keeps no caches on its disk"))
	case !pipeline.NodoListo(nodos[i]):
		c.terminar(ctx, t, nil, errors.New("the node is off or does not answer"))
	case pipeline.PresionDisco(nodos[i]):
		c.terminar(ctx, t, nil, errors.New("the node is under disk pressure and takes no new pod: free space there by hand first"))
	case t.Que == store.CachesLimpiar:
		c.limpiar(ctx, t)
	default:
		c.terminar(ctx, t, nil, c.medir(ctx, t.Nodo))
	}
}

// limpiar removes a task's caches, writes how it went in the bitácora and
// measures the node again.
func (c *CachesCI) limpiar(ctx context.Context, t store.TareaCaches) {
	var caches []pipeline.CarpetaCache
	if err := json.Unmarshal(t.Caches, &caches); err != nil {
		c.terminar(ctx, t, nil, err)
		return
	}
	res, err := c.Cluster.LimpiarCaches(ctx, t.Nodo, caches, t.MetaBytes)
	c.terminar(ctx, t, res, err)
	borradas, bytes := []string{}, int64(0)
	quedaron := map[string]string{}
	for _, x := range res.Caches {
		if x.Motivo == pipeline.CacheBorrada {
			borradas, bytes = append(borradas, x.Nombre), bytes+x.Bytes
		} else {
			quedaron[x.Nombre] = x.Motivo
		}
	}
	c.anotar(ctx, t, map[string]any{"tarea": t.ID, "borradas": borradas, "quedaron": quedaron, "bytes": bytes, "libre_antes": res.Antes, "libre_despues": res.Despues}, err)
	c.Log.Info("CI caches cleaned", "node", t.Nodo, "by", t.Por, "removed", len(borradas), "bytes", bytes, "freeBefore", res.Antes, "freeAfter", res.Despues, "err", err)
	if ctx.Err() == nil {
		if err := c.medir(ctx, t.Nodo); err != nil {
			c.Log.Warn("CI caches: could not measure after cleaning", "node", t.Nodo, "err", err)
		}
	}
}

// terminar keeps how a task ended, even when the process is stopping.
func (c *CachesCI) terminar(ctx context.Context, t store.TareaCaches, resultado any, err error) {
	estado, problema := store.CachesHecha, ""
	if err != nil {
		estado, problema = store.CachesFallo, err.Error()
		if ctx.Err() != nil {
			estado = store.CachesInterrumpida
		}
	}
	if err := c.Store.TerminarTareaCaches(context.WithoutCancel(ctx), t.ID, estado, resultado, problema); err != nil {
		c.Log.Error("CI caches: could not keep how it went", "task", t.ID, "err", err)
	}
}
