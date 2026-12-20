package platform

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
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
// has the target free.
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
	}
	// Disco is the share of a node's disk free now, when the metrics say.
	Disco func(nodo string) (float64, bool)
	Log   *slog.Logger
	Now   func() time.Time // time.Now when nil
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
	for _, n := range nodos {
		if !pipeline.NodoListo(n) || pipeline.PresionDisco(n) {
			continue // off, or its kubelet takes no pod: nothing can look there
		}
		m := de[ClaveCachesNodo+n.Name]
		bajo := c.bajo(n.Name, m, aj.DisparoPct)
		if c.toca(m, bajo) {
			if err := c.medir(ctx, n.Name); err != nil {
				errs = append(errs, err)
				continue
			}
			if m, err = c.medidaDe(ctx, n.Name); err != nil {
				errs = append(errs, err)
				continue
			}
			bajo = c.bajo(n.Name, m, aj.DisparoPct)
		}
		if aj.Encendido && bajo {
			errs = append(errs, c.sola(ctx, n.Name, m, aj))
		}
	}
	for _, d := range c.Cluster.DemoniosBuildkit(ctx) {
		if clave := ClaveCachesBuildkit + d.Nombre; c.toca(de[clave], false) {
			uso, err := c.Cluster.MedirBuildkit(ctx, d.Addr)
			errs = append(errs, c.guardar(ctx, clave, d.Nodo, uso, err))
		}
	}
	return errors.Join(errs...)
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

func (c *CachesCI) medidaDe(ctx context.Context, nodo string) (store.MedidaCI, error) {
	all, err := c.Store.MedidasCaches(ctx)
	if err != nil {
		return store.MedidaCI{}, err
	}
	for _, m := range all {
		if m.Clave == ClaveCachesNodo+nodo {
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
// its disk free, the least used first and no more than it takes: not one in
// use, nor one used in the last hour. Short of the target when they are not
// enough.
func PlanCaches(m MedidaNodo, enUso map[string]bool, metaPct int, now time.Time) []CarpetaCI {
	falta := m.Total*int64(metaPct)/100 - m.Libre - m.Restos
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

// sola is the maintenance's own cleaning of a node under the trigger.
func (c *CachesCI) sola(ctx context.Context, nodo string, m store.MedidaCI, aj store.AjusteCaches) error {
	md, ok := LeerMedidaNodo(m)
	if !ok || c.now().Sub(*m.MedidaAt) >= cachesFresca {
		return nil // the last measure failed: nothing is removed on an old one
	}
	ultimas, err := c.Store.TareasCaches(ctx, 100)
	if err != nil {
		return err
	}
	for _, t := range ultimas {
		if t.Nodo == nodo && t.Sola && t.Que == store.CachesLimpiar && c.now().Sub(t.PedidaAt) < cachesDescanso {
			return nil
		}
	}
	uso, err := c.Cluster.CachesEnUso(ctx)
	if err != nil {
		return err
	}
	plan := PlanCaches(md, uso, aj.MetaPct, c.now())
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
		MetaBytes: md.Total * int64(aj.MetaPct) / 100, Estado: store.CachesEnCurso})
	if errors.Is(err, store.ErrTareaCachesAbierta) {
		return nil
	}
	if err != nil {
		return err
	}
	c.limpiar(ctx, t)
	return nil
}

// hacer does what a person asked, when its node is there to do it.
func (c *CachesCI) hacer(ctx context.Context, nodos []corev1.Node, t store.TareaCaches) {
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
	b := store.Bitacora{OrgID: store.DefaultOrg, QuienTipo: store.QuienPersona, Quien: t.Por, Por: "plataforma", Accion: AccionLimpiarCaches,
		Sobre: map[string]string{"nodo": t.Nodo}, Resultado: "ok"}
	if t.Sola {
		b.QuienTipo = store.QuienPlataforma
	}
	borradas, bytes := []string{}, int64(0)
	quedaron := map[string]string{}
	for _, x := range res.Caches {
		if x.Motivo == pipeline.CacheBorrada {
			borradas, bytes = append(borradas, x.Nombre), bytes+x.Bytes
		} else {
			quedaron[x.Nombre] = x.Motivo
		}
	}
	b.Detalle = map[string]any{"tarea": t.ID, "borradas": borradas, "quedaron": quedaron, "bytes": bytes, "libre_antes": res.Antes, "libre_despues": res.Despues}
	if err != nil {
		b.Resultado = err.Error()
	}
	if _, errB := c.Store.AnotarBitacora(context.WithoutCancel(ctx), b); errB != nil {
		c.Log.Error("bitácora", "accion", b.Accion, "err", errB)
	}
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
