package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/platform"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

type cachesFalsas struct{}

func (cachesFalsas) Nodos(context.Context) ([]corev1.Node, error) {
	n := func(name string, ratos string) corev1.Node {
		return corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{pipeline.TaintARatos: ratos}},
			Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}}}
	}
	return []corev1.Node{n("caches-fijo", ""), n("caches-ratos", "true")}, nil
}
func (cachesFalsas) CachesEnUso(context.Context) (map[string]bool, error) {
	return map[string]bool{"cache-usada": true}, nil
}
func (cachesFalsas) VolumenesCache(context.Context) ([]pipeline.VolumenCache, error) {
	return []pipeline.VolumenCache{{Nombre: "cache-tienda-web", App: "tienda", Bytes: 10}}, nil
}

// The CI caches: read by the platform's people, set and cleaned only by its
// administrators, only what they saw, and written in the bitácora; the API
// itself removes nothing, it asks.
func TestCachesCI(t *testing.T) {
	e := newEnv(t, true)
	e.s.Caches = cachesFalsas{}
	ctx := context.Background()
	if err := e.store.SetMember(ctx, store.DefaultOrg, "colabora-caches", store.MemberCollaborator, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	admin, colabora := e.session(t, "p0dxD"), e.session(t, "colabora-caches")
	at := time.Now().Add(-48 * time.Hour).UTC().Truncate(time.Second)
	md := platform.MedidaNodo{MedidaCaches: pipeline.MedidaCaches{Total: 100, Libre: 14, Ajenas: 1},
		Carpetas: []platform.CarpetaCI{{CarpetaCache: pipeline.CarpetaCache{Nombre: "cache-vieja", Bytes: 20, Usada: at}, App: "tienda", Paso: "web:test"}, {CarpetaCache: pipeline.CarpetaCache{Nombre: "cache-usada", Bytes: 5, Usada: at}}}}
	if err := e.store.GuardarMedidaCaches(ctx, "nodo/caches-ratos", "caches-ratos", md, time.Now(), ""); err != nil {
		t.Fatal(err)
	}
	r, body := e.do(t, "GET", "/api/environment/caches", "", colabora, nil)
	var v CachesView
	if r.StatusCode != 200 || json.Unmarshal([]byte(body), &v) != nil || len(v.Nodos) != 2 || v.Ajuste.Encendido || v.Ajuste.MetaPct != 25 || v.PisoPct != 15 {
		t.Fatalf("%d %s", r.StatusCode, body)
	}
	if n := v.Nodos[1]; !n.Guarda || len(n.Caches) != 2 || n.Ocupan != 25 || n.Recuperable != 20 || n.LibrePct == nil || int(*n.LibrePct) != 14 || !n.Caches[0].Sugerida || n.Caches[0].App != "tienda" || !n.Caches[1].EnUso || n.Caches[1].Sugerida {
		t.Fatalf("node: %+v", n)
	}

	const limpiar = "/api/environment/caches/nodos/caches-ratos/limpiar"
	cuerpo := func(nombre string, usada time.Time) string {
		b, _ := json.Marshal(map[string]any{"caches": []map[string]any{{"nombre": nombre, "usada": usada}}})
		return string(b)
	}
	for _, c := range []struct {
		quien, metodo, ruta, cuerpo string
		quiere                      int
	}{
		{"colabora", "PUT", "/api/environment/caches", `{"encendido":true,"metaPct":25,"disparoPct":20}`, 403},
		{"colabora", "POST", limpiar, cuerpo("cache-vieja", at), 403},
		{"admin", "PUT", "/api/environment/caches", `{"encendido":true,"metaPct":25,"disparoPct":10}`, 400},
		{"admin", "PUT", "/api/environment/caches", `{"encendido":true,"metaPct":21,"disparoPct":20}`, 400},
		{"admin", "PUT", "/api/environment/caches", `{"encendido":true,"metaPct":30,"disparoPct":20}`, 200},
		{"admin", "POST", limpiar, `{"caches":[]}`, 400},
		{"admin", "POST", limpiar, cuerpo("../etc", at), 409},
		{"admin", "POST", limpiar, cuerpo("cache-vieja", at.Add(-time.Hour)), 409}, // not as it is now
		{"admin", "POST", "/api/environment/caches/nodos/caches-fijo/limpiar", cuerpo("cache-vieja", at), 404},
		{"admin", "POST", "/api/environment/caches/nodos/no-hay/medir", "", 404},
		{"admin", "POST", limpiar, cuerpo("cache-vieja", at), 200},
		{"admin", "POST", "/api/environment/caches/nodos/caches-ratos/medir", "", 409}, // one at a time
	} {
		s := admin
		if c.quien == "colabora" {
			s = colabora
		}
		if r, body := e.do(t, c.metodo, c.ruta, c.cuerpo, s, nil); r.StatusCode != c.quiere {
			t.Errorf("%s %s %s %s: %d %s, want %d", c.quien, c.metodo, c.ruta, c.cuerpo, r.StatusCode, body, c.quiere)
		}
	}
	tarea, err := e.store.TomarTareaCaches(ctx)
	if err != nil || tarea.Nodo != "caches-ratos" || tarea.Por != "p0dxD" || !strings.Contains(string(tarea.Caches), "cache-vieja") || tarea.MetaBytes != 0 {
		t.Fatalf("asked: %+v (%v)", tarea, err)
	}
	bs, err := e.store.ListarBitacora(ctx, store.DefaultOrg, store.FiltroBitacora{Accion: "caches/nodos/{node}/limpiar"})
	if err != nil || len(bs) == 0 || bs[0].Quien != "p0dxD" || bs[0].Sobre["node"] != "caches-ratos" {
		t.Fatalf("bitácora: %+v (%v)", bs, err)
	}
}
