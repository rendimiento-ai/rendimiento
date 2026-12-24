package platform

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/rendimiento-ai/rendimiento/internal/pgprueba"
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

const gib = int64(1) << 30

func nombresDe(cs []CarpetaCI) []string {
	out := []string{}
	for _, c := range cs {
		out = append(out, c.Nombre)
	}
	return out
}

// The plan goes from the least used, only as far as the target, and over
// what is in use or was used in the last hour.
func TestPlanCaches(t *testing.T) {
	now := time.Now()
	c := func(n string, horas float64, g int64) CarpetaCI {
		return CarpetaCI{CarpetaCache: pipeline.CarpetaCache{Nombre: n, Bytes: g * gib, Usada: now.Add(-time.Duration(horas * float64(time.Hour)))}}
	}
	m := MedidaNodo{MedidaCaches: pipeline.MedidaCaches{Total: 100 * gib, Libre: 14 * gib},
		Carpetas: []CarpetaCI{c("cache-nueva", 2, 9), c("cache-en-uso", 90, 9), c("cache-vieja", 80, 6), c("cache-media", 20, 6), c("cache-recien", 0.5, 30)}}
	uso := map[string]bool{"cache-en-uso": true}
	for _, x := range []struct {
		meta   int
		quiere []string
	}{{14, []string{}}, {20, []string{"cache-vieja"}}, {25, []string{"cache-vieja", "cache-media"}}, {60, []string{"cache-vieja", "cache-media", "cache-nueva"}}} {
		if got := nombresDe(PlanCaches(m, uso, x.meta, 0, now)); !slices.Equal(got, x.quiere) {
			t.Errorf("target %d: %v, want %v", x.meta, got, x.quiere)
		}
	}
	// The limit takes what is over it, with the disk free enough or not.
	if got := nombresDe(PlanCaches(m, uso, 0, 57*gib, now)); !slices.Equal(got, []string{"cache-vieja"}) {
		t.Errorf("limit: %v", got)
	}
	if got := PlanCaches(m, uso, 0, 60*gib, now); len(got) != 0 {
		t.Errorf("under the limit: %v", nombresDe(got))
	}
	m.Restos = 11 * gib // what an earlier cleaning left is enough by itself
	if got := PlanCaches(m, uso, 25, 0, now); len(got) != 0 {
		t.Errorf("with leftovers: %v", nombresDe(got))
	}
}

// nodoFalso is a cluster of one node «a ratos» whose disk is in memory.
type nodoFalso struct {
	nodos    []corev1.Node
	medida   pipeline.MedidaCaches
	uso      map[string]bool
	falla    error
	medidas  int
	borradas []string
	metas    []int64
	usoBK    pipeline.UsoBuildkit // the daemon's
	ocupado  map[string]bool
	podas    []pipeline.PodaBuildkit
}

func (f *nodoFalso) NodosConCaches(context.Context) ([]corev1.Node, error) { return f.nodos, nil }
func (f *nodoFalso) CachesEnUso(context.Context) (map[string]bool, error)  { return f.uso, nil }
func (f *nodoFalso) QuitarMantenedores(context.Context) error              { return nil }
func (f *nodoFalso) DemoniosBuildkit(context.Context) []pipeline.DemonioBuildkit {
	return []pipeline.DemonioBuildkit{{Nombre: "buildkitd-0", Addr: "tcp://buildkitd-0:1234", Nodo: "caches-ratos"}}
}
func (f *nodoFalso) MedirBuildkit(context.Context, string) (pipeline.UsoBuildkit, error) {
	return f.usoBK, nil
}
func (f *nodoFalso) BuildkitOcupados(context.Context) (map[string]bool, error) { return f.ocupado, nil }
func (f *nodoFalso) PodarBuildkit(_ context.Context, _ string, p pipeline.PodaBuildkit) (pipeline.PodaHecha, error) {
	f.podas = append(f.podas, p)
	r := pipeline.PodaHecha{Registros: 3, Bytes: f.usoBK.Limpiable}
	f.usoBK.Total, f.usoBK.Recuperable, f.usoBK.Limpiable = f.usoBK.Total-r.Bytes, f.usoBK.Recuperable-r.Bytes, 0
	return r, nil
}
func (f *nodoFalso) MedirCaches(context.Context, string) (pipeline.MedidaCaches, error) {
	f.medidas++
	return f.medida, f.falla
}
func (f *nodoFalso) LimpiarCaches(_ context.Context, _ string, caches []pipeline.CarpetaCache, meta int64) (pipeline.Limpieza, error) {
	r := pipeline.Limpieza{Total: f.medida.Total, Antes: f.medida.Libre}
	f.metas = append(f.metas, meta)
	for _, c := range caches {
		f.borradas = append(f.borradas, c.Nombre)
		f.medida.Libre += c.Bytes
		f.medida.Carpetas = slices.DeleteFunc(slices.Clone(f.medida.Carpetas), func(x pipeline.CarpetaCache) bool { return x.Nombre == c.Nombre })
		r.Caches = append(r.Caches, pipeline.CacheLimpia{Nombre: c.Nombre, Bytes: c.Bytes, Motivo: pipeline.CacheBorrada})
	}
	r.Despues = f.medida.Libre
	return r, nil
}

func cachesDePrueba(t *testing.T) (*CachesCI, *nodoFalso, *store.Store, *time.Time) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, pgprueba.Base(t, migrarStore))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	now := time.Now().UTC().Truncate(time.Second)
	f := &nodoFalso{
		nodos: []corev1.Node{{ObjectMeta: metav1.ObjectMeta{Name: "caches-ratos", Labels: map[string]string{pipeline.TaintARatos: "true"}}, Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}}}},
		medida: pipeline.MedidaCaches{Total: 100 * gib, Libre: 14 * gib, Carpetas: []pipeline.CarpetaCache{
			{Nombre: "cache-tienda-web", Bytes: 8 * gib, Usada: now.Add(-3 * time.Hour)},
			{Nombre: "cache-ida", Bytes: 5 * gib, Usada: now.Add(-100 * time.Hour)},
			{Nombre: "cache-blog-web", Bytes: 9 * gib, Usada: now.Add(-2 * time.Hour)},
		}},
	}
	c := &CachesCI{Store: st, Cluster: f, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return now }}
	return c, f, st, &now
}

// Off, as it starts, it measures and removes nothing. On, a node under the
// trigger gets back to the target, the least used first, once; it is in the
// bitácora, and a fall right after waits an hour.
func TestMantenimientoCaches(t *testing.T) {
	ctx := context.Background()
	c, f, st, now := cachesDePrueba(t)
	vuelta := func() {
		t.Helper()
		if err := c.Vuelta(ctx); err != nil {
			t.Fatal(err)
		}
	}
	vuelta()
	if f.medidas != 1 || len(f.borradas) != 0 {
		t.Fatalf("off: %d measures, removed %v", f.medidas, f.borradas)
	}
	ms, err := st.MedidasCaches(ctx)
	if err != nil || len(ms) != 2 || ms[0].Clave != "buildkit/buildkitd-0" || ms[0].Nodo != "caches-ratos" {
		t.Fatalf("measures: %+v (%v)", ms, err)
	}
	if md, ok := LeerMedidaNodo(ms[1]); !ok || len(md.Carpetas) != 3 || md.Libre != 14*gib {
		t.Fatalf("kept: %+v", md)
	}
	if err := st.SaveAjusteCaches(ctx, store.AjusteCaches{Encendido: true, MetaPct: 25, DisparoPct: 20}, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	f.uso = map[string]bool{"cache-ida": true} // the least used, but a step has it
	vuelta()
	if !slices.Equal(f.borradas, []string{"cache-tienda-web", "cache-blog-web"}) || f.metas[0] != 25*gib {
		t.Fatalf("removed %v for %v", f.borradas, f.metas)
	}
	ts, err := st.TareasCaches(ctx, 10)
	if err != nil || len(ts) != 1 || !ts[0].Sola || ts[0].Estado != store.CachesHecha || ts[0].TerminadaAt == nil {
		t.Fatalf("tasks: %+v (%v)", ts, err)
	}
	bs, err := st.ListarBitacora(ctx, store.DefaultOrg, store.FiltroBitacora{Accion: AccionLimpiarCaches})
	if err != nil || len(bs) != 1 || bs[0].QuienTipo != store.QuienPlataforma || bs[0].Sobre["nodo"] != "caches-ratos" {
		t.Fatalf("bitácora: %+v (%v)", bs, err)
	}
	// It falls again at once: the hour between two cleanings holds it.
	f.uso, f.medida.Libre = nil, 10*gib
	*now = now.Add(45 * time.Minute)
	c.Disco = func(string) (float64, bool) { return 0.10, true }
	vuelta()
	if len(f.borradas) != 2 {
		t.Fatalf("cleaned again at once: %v", f.borradas)
	}
	*now = now.Add(time.Hour)
	vuelta()
	if !slices.Equal(f.borradas[2:], []string{"cache-ida"}) {
		t.Fatalf("after the hour: %v", f.borradas)
	}
}

// Without metrics the last measure decides; with a measure that fails
// nothing is removed on an old one, and it is tried again later.
func TestMantenimientoCachesSinMedida(t *testing.T) {
	ctx := context.Background()
	c, f, st, now := cachesDePrueba(t)
	if err := st.SaveAjusteCaches(ctx, store.AjusteCaches{Encendido: true, MetaPct: 25, DisparoPct: 20}, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	f.falla = errors.New("the measuring pod did not finish")
	if err := c.Vuelta(ctx); err == nil {
		t.Fatal("a failed measure said nothing")
	}
	if err := c.Vuelta(ctx); err != nil || f.medidas != 1 || len(f.borradas) != 0 {
		t.Fatalf("tried again at once: %d measures, removed %v (%v)", f.medidas, f.borradas, err)
	}
	f.falla, *now = nil, now.Add(31*time.Minute)
	if err := c.Vuelta(ctx); err != nil || len(f.borradas) == 0 {
		t.Fatalf("not recovered: %v (%v)", f.borradas, err)
	}
	// Off, the node is left alone.
	f.nodos[0].Status.Conditions[0].Status = corev1.ConditionFalse
	f.borradas, *now = nil, now.Add(24*time.Hour)
	n := f.medidas
	if err := c.Vuelta(ctx); err != nil || f.medidas != n || len(f.borradas) != 0 {
		t.Fatalf("touched a node that is off (%v)", err)
	}
}

// What a person asked is done with the maintenance off, only those caches;
// one at a time on a node; and what a process left going is marked.
func TestLimpiezaPedida(t *testing.T) {
	ctx := context.Background()
	c, f, st, _ := cachesDePrueba(t)
	raw, _ := json.Marshal(f.medida.Carpetas[:1])
	pide := store.TareaCaches{Nodo: "caches-ratos", Que: store.CachesLimpiar, Por: "prueba", Caches: raw, Estado: store.CachesPedida}
	if _, err := st.PedirTareaCaches(ctx, pide); err != nil {
		t.Fatal(err)
	}
	if _, err := st.PedirTareaCaches(ctx, pide); !errors.Is(err, store.ErrTareaCachesAbierta) {
		t.Fatalf("two at once: %v", err)
	}
	if err := c.Vuelta(ctx); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.borradas, []string{"cache-tienda-web"}) || f.metas[0] != 0 {
		t.Fatalf("removed %v for %v", f.borradas, f.metas)
	}
	bs, err := st.ListarBitacora(ctx, store.DefaultOrg, store.FiltroBitacora{Quien: "prueba"})
	if err != nil || len(bs) != 1 || bs[0].Resultado != "ok" {
		t.Fatalf("bitácora: %+v (%v)", bs, err)
	}
	if _, err := st.PedirTareaCaches(ctx, pide); err != nil {
		t.Fatal(err)
	}
	if _, err := st.TomarTareaCaches(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.InterrumpirTareasCaches(ctx); err != nil {
		t.Fatal(err)
	}
	if ts, err := st.TareasCaches(ctx, 1); err != nil || ts[0].Estado != store.CachesInterrumpida {
		t.Fatalf("%+v (%v)", ts, err)
	}
}

// Whose a cache is comes from the steps that ran, not from its name.
func TestDeQuienSonLasCaches(t *testing.T) {
	segunda := pipeline.CacheNames("tienda", "web:test")[1]
	got := deQuien([]pipeline.CarpetaCache{{Nombre: "cache-tienda-web"}, {Nombre: segunda}, {Nombre: "cache-ida-web"}}, []store.PasoDeApp{{App: "tienda", Paso: "web:test"}})
	if got[0].App != "tienda" || got[0].Paso != "web:test" || got[0].Lugar != 1 || got[1].Lugar != 2 || got[2].App != "" {
		t.Fatalf("%+v", got)
	}
}

// BuildKit's cache: off, nothing goes. Over the limit, or with its node short
// of room once the node's own caches went, it is pruned, never while it
// builds, and once an hour.
func TestMantenimientoBuildkit(t *testing.T) {
	ctx := context.Background()
	c, f, st, now := cachesDePrueba(t)
	f.medida = pipeline.MedidaCaches{Total: 100 * gib, Libre: 60 * gib}
	f.usoBK = pipeline.UsoBuildkit{Total: 30 * gib, Recuperable: 25 * gib, Limpiable: 20 * gib}
	vuelta := func(podas int) {
		t.Helper()
		if err := c.Vuelta(ctx); err != nil {
			t.Fatal(err)
		}
		if len(f.podas) != podas {
			t.Fatalf("%d prunes, want %d", len(f.podas), podas)
		}
	}
	tope := 10
	if err := st.SaveAjusteCaches(ctx, store.AjusteCaches{MetaPct: 25, DisparoPct: 20, TopeGiB: &tope}, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	vuelta(0) // off
	aj, err := st.GetAjusteCaches(ctx)
	if err != nil || aj.Tope() != 10*gib {
		t.Fatalf("%+v %v", aj, err)
	}
	aj.Encendido, aj.TopeGiB = true, nil
	if err := st.SaveAjusteCaches(ctx, aj, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	vuelta(0) // no limit, and the disk has room
	aj.TopeGiB = &tope
	if err := st.SaveAjusteCaches(ctx, aj, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	f.ocupado = map[string]bool{"buildkitd-0": true}
	vuelta(0) // it builds
	f.ocupado = nil
	vuelta(1)
	if p := f.podas[0]; p.TopeBytes != 10*gib || p.LibreBytes != 0 || !p.Antes.Equal(now.Add(-pipeline.BuildkitReciente)) {
		t.Fatalf("prune: %+v", p)
	}
	ts, err := st.TareasCaches(ctx, 10)
	if err != nil || len(ts) != 1 || ts[0].Demonio != "buildkitd-0" || !ts[0].Sola || ts[0].Estado != store.CachesHecha {
		t.Fatalf("tasks: %+v (%v)", ts, err)
	}
	var r pipeline.Limpieza
	if err := json.Unmarshal(ts[0].Resultado, &r); err != nil || r.Caches == nil || r.Buildkit == nil || r.Buildkit.Bytes != 20*gib {
		t.Fatalf("result: %s", ts[0].Resultado)
	}
	bs, err := st.ListarBitacora(ctx, store.DefaultOrg, store.FiltroBitacora{Accion: AccionLimpiarCaches})
	if err != nil || len(bs) != 1 || bs[0].Sobre["demonio"] != "buildkitd-0" || bs[0].QuienTipo != store.QuienPlataforma {
		t.Fatalf("bitácora: %+v (%v)", bs, err)
	}

	// The disk under the trigger, with no caches of the node's to remove.
	aj.TopeGiB = nil
	if err := st.SaveAjusteCaches(ctx, aj, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	f.usoBK, f.medida.Libre = pipeline.UsoBuildkit{Total: 30 * gib, Limpiable: 20 * gib}, 18*gib
	c.Disco = func(string) (float64, bool) { return 0.18, true }
	*now = now.Add(40 * time.Minute)
	vuelta(1) // within the hour
	*now = now.Add(40 * time.Minute)
	vuelta(2)
	if p := f.podas[1]; p.LibreBytes != 25*gib || p.TopeBytes != 0 {
		t.Fatalf("prune: %+v", p)
	}

	// The node's own caches were enough: the daemon's stays.
	*now = now.Add(2 * time.Hour)
	f.usoBK.Limpiable = 20 * gib
	f.medida.Carpetas = []pipeline.CarpetaCache{{Nombre: "cache-ida", Bytes: 9 * gib, Usada: now.Add(-50 * time.Hour)}}
	vuelta(2)
	if !slices.Equal(f.borradas, []string{"cache-ida"}) {
		t.Fatalf("removed %v", f.borradas)
	}
}

// The limit on a node's own caches works with the disk free, and removes
// only what is over it.
func TestTopeDeCaches(t *testing.T) {
	ctx := context.Background()
	c, f, st, _ := cachesDePrueba(t)
	f.medida.Libre = 70 * gib
	tope := 18 // they take 22
	if err := st.SaveAjusteCaches(ctx, store.AjusteCaches{Encendido: true, MetaPct: 25, DisparoPct: 20, TopeGiB: &tope}, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	if err := c.Vuelta(ctx); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.borradas, []string{"cache-ida"}) || f.metas[0] != 0 {
		t.Fatalf("removed %v for %v", f.borradas, f.metas)
	}
}

// Until an administrator saves the setting, the cluster's own nodes are kept
// under a limit; a node «a ratos» waits for them. Once saved, it rules both.
func TestAjusteDe(t *testing.T) {
	propio := corev1.Node{}
	aRatos := corev1.Node{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{pipeline.TaintARatos: "true"}}}
	sin := store.AjusteCaches{MetaPct: 25, DisparoPct: 20}
	if aj := ajusteDe(sin, propio); !aj.Encendido || aj.Tope() != TopeSinElegir<<30 || aj.MetaPct != 25 {
		t.Errorf("one of the cluster's own: %+v", aj)
	}
	if aj := ajusteDe(sin, aRatos); aj.Encendido || aj.Tope() != 0 {
		t.Errorf("a node «a ratos»: %+v", aj)
	}
	sin.Por = "p0dxD"
	if aj := ajusteDe(sin, propio); aj.Encendido || aj.Tope() != 0 {
		t.Errorf("saved off: %+v", aj)
	}
}

// The nodes that had a cache at their last measure, for the queue.
func TestTibias(t *testing.T) {
	ctx := context.Background()
	c, _, st, now := cachesDePrueba(t)
	usada := now.Add(-2 * time.Hour).UTC().Truncate(time.Second)
	md := MedidaNodo{MedidaCaches: pipeline.MedidaCaches{Total: 100, Libre: 50}, Carpetas: []CarpetaCI{{CarpetaCache: pipeline.CarpetaCache{Nombre: "cache-tibia-web", Bytes: 1, Usada: usada}}}}
	if err := st.GuardarMedidaCaches(ctx, ClaveCachesNodo+"nodo-tibio", "nodo-tibio", md, *now, ""); err != nil {
		t.Fatal(err)
	}
	if got := c.Tibias("cache-tibia-web"); len(got) != 1 || !got["nodo-tibio"].Equal(usada) {
		t.Fatalf("%v", got)
	}
	if got := c.Tibias("cache-otra"); len(got) != 0 {
		t.Fatalf("another cache: %v", got)
	}
}

// What a person asked of a daemon is done with the maintenance off; one that
// is not there says so.
func TestPodaPedida(t *testing.T) {
	ctx := context.Background()
	c, f, st, now := cachesDePrueba(t)
	raw, _ := json.Marshal(pipeline.PodaBuildkit{Antes: now.Add(-30 * time.Hour)})
	for _, d := range []string{"buildkitd-0", "buildkitd-9"} {
		if _, err := st.PedirTareaCaches(ctx, store.TareaCaches{Nodo: d, Demonio: d, Que: store.CachesLimpiar, Por: "prueba", Caches: raw, Estado: store.CachesPedida}); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Vuelta(ctx); err != nil {
		t.Fatal(err)
	}
	if len(f.podas) != 1 || !f.podas[0].Antes.Equal(now.Add(-30*time.Hour)) || len(f.borradas) != 0 {
		t.Fatalf("prunes %+v, removed %v", f.podas, f.borradas)
	}
	ts, err := st.TareasCaches(ctx, 10)
	if err != nil || ts[0].Estado != store.CachesFallo || ts[1].Estado != store.CachesHecha {
		t.Fatalf("%+v (%v)", ts, err)
	}
}
