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
		if got := nombresDe(PlanCaches(m, uso, x.meta, now)); !slices.Equal(got, x.quiere) {
			t.Errorf("target %d: %v, want %v", x.meta, got, x.quiere)
		}
	}
	m.Restos = 11 * gib // what an earlier cleaning left is enough by itself
	if got := PlanCaches(m, uso, 25, now); len(got) != 0 {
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
}

func (f *nodoFalso) NodosConCaches(context.Context) ([]corev1.Node, error) { return f.nodos, nil }
func (f *nodoFalso) CachesEnUso(context.Context) (map[string]bool, error)  { return f.uso, nil }
func (f *nodoFalso) QuitarMantenedores(context.Context) error              { return nil }
func (f *nodoFalso) DemoniosBuildkit(context.Context) []pipeline.DemonioBuildkit {
	return []pipeline.DemonioBuildkit{{Nombre: "buildkitd-0", Addr: "tcp://buildkitd-0:1234", Nodo: "caches-ratos"}}
}
func (f *nodoFalso) MedirBuildkit(context.Context, string) (pipeline.UsoBuildkit, error) {
	return pipeline.UsoBuildkit{Total: 17, Recuperable: 15}, nil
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
		nodos: []corev1.Node{{ObjectMeta: metav1.ObjectMeta{Name: "caches-ratos"}, Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}}}},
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
