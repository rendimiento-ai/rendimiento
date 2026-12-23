package platform

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/rendimiento-ai/rendimiento/internal/destino"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/osv"
	"github.com/rendimiento-ai/rendimiento/internal/pgprueba"
	"github.com/rendimiento-ai/rendimiento/internal/render"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// osvFalso answers that redis 7.0.1 has a high advisory.
type osvFalso struct{ preguntas int }

func (o *osvFalso) Lote(_ context.Context, qs []osv.Consulta) ([][]osv.AvisoLote, error) {
	o.preguntas++
	out := make([][]osv.AvisoLote, len(qs))
	for i, q := range qs {
		if q.Ecosistema == "Bitnami" && q.Paquete == "redis" && q.Version == "7.0.1" {
			out[i] = []osv.AvisoLote{{Aviso: osv.Aviso{ID: "GHSA-0000-0000-0000", Resumen: "a flaw", Severidad: "high"}}}
		}
	}
	return out, nil
}

// In a fake cluster: a CronJob made by hand in production's namespace is
// outside git, with the image of a redis that has an advisory and a
// certificate that expires in 20 days. Adopting the CronJob opens a pull
// request that adds it to rendimiento.yaml, a second click is refused,
// and once the object is rendimiento's the adoption is forgotten.
func TestLoQueCorre(t *testing.T) {
	dsn := pgprueba.Base(t, migrarStore)
	ctx := context.Background()
	st, err := store.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	yaml := "# La tienda.\nservices:\n  - name: web\n    port: 8080\nenvironments: [pruebas]\n"
	sp, err := spec.Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	app := &store.App{Name: "corre-tienda", Repo: "p0dxD/corre-tienda", DefaultBranch: "main", InstallationID: 7, Spec: *sp}
	if err := st.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	ours := map[string]string{render.LabelManagedBy: render.ManagedBy, render.LabelApp: app.Name}
	cron := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: "limpieza", Namespace: "corre-tienda"},
		Spec: batchv1.CronJobSpec{Schedule: "0 3 * * *"}}
	cron.Spec.JobTemplate.Spec.Template.Spec.Containers = []corev1.Container{{Name: "c", Image: "busybox:1.36", Env: []corev1.EnvVar{{Name: "DB_PASSWORD", Value: "hunter2"}}}}
	cache := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "cache", Namespace: "corre-tienda", Labels: ours}}
	cache.Spec.Template.Spec.Containers = []corev1.Container{{Name: "c", Image: "redis:7.0.1-alpine"}}
	cs := fake.NewSimpleClientset(cron, cache,
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "a-mano", Namespace: "corre-tienda-pruebas"}})
	gh := &fakeGitHub{checks: map[int64]forja.Check{}, files: map[string]fstest.MapFS{"main": {"rendimiento.yaml": {Data: []byte(yaml)}}}}
	o := &osvFalso{}
	p := &Platform{Store: st, Forja: gh, Destino: destino.Kubernetes{Clientset: cs}, OSV: o,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	viejo := certLeer
	certLeer = func(context.Context) (time.Time, error) { return time.Now().Add(20 * 24 * time.Hour), nil }
	certVisto = time.Time{}
	t.Cleanup(func() { certLeer, certVisto = viejo, time.Time{} })

	v, err := p.LoQueCorre(ctx, app)
	if err != nil {
		t.Fatal(err)
	}
	if v.Donde != "cluster" || len(v.Ambientes) != 2 || v.Ambientes[0].Ambiente != "pruebas" || v.Ambientes[1].Ambiente != spec.Production {
		t.Fatalf("environments %+v", v.Ambientes)
	}
	prod := v.Ambientes[1]
	if prod.Espacio != "corre-tienda" || len(prod.Ajenos) != 1 || prod.Ajenos[0].Nombre != "limpieza" || prod.Nuestros != 1 {
		t.Fatalf("production %+v", prod.Corre)
	}
	if a := v.Ambientes[0].Ajenos; len(a) != 1 || a[0].Tipo != destino.TipoConfigMap {
		t.Fatalf("pruebas %+v", a)
	}
	var seg, cert, propias bool
	for _, a := range v.Avisos {
		switch {
		case a.Tipo == AvisoSeguridad && a.Paquete == "redis" && a.Version == "7.0.1" && a.Nivel == "urgente" && len(a.Avisos) == 1:
			seg = true
		case a.Tipo == AvisoCertificado && a.Nivel == "urgente" && a.Dias >= 19:
			cert = true
		case a.Tipo == AvisoSinRevisar && a.Motivo == "propias" && a.Propias == 1:
			propias = true
		}
	}
	if !seg || !cert || !propias {
		t.Fatalf("attention %+v", v.Avisos)
	}

	// Adopting: the ConfigMap is shown, not adopted; the CronJob opens a
	// pull request without its password.
	if _, err := p.AdoptarCorre(ctx, app, "pruebas", destino.TipoConfigMap, "a-mano", "ana"); !errors.Is(err, ErrNoAdoptable) {
		t.Fatalf("adopted a ConfigMap: %v", err)
	}
	a, err := p.AdoptarCorre(ctx, app, spec.Production, destino.TipoCronJob, "limpieza", "ana")
	if err != nil {
		t.Fatal(err)
	}
	if a.Numero != 1 || a.Entrada != "limpieza" || a.Por != "ana" {
		t.Fatalf("adoption %+v", a)
	}
	got := gh.prs[len(gh.prs)-1]["rendimiento.yaml"]
	if !strings.Contains(got, "name: limpieza") || !strings.Contains(got, "# La tienda.") || strings.Contains(got, "hunter2") {
		t.Fatalf("rendimiento.yaml in the pull request:\n%s", got)
	}
	if _, err := p.AdoptarCorre(ctx, app, spec.Production, destino.TipoCronJob, "limpieza", "ana"); !errors.Is(err, ErrAdoptando) {
		t.Fatalf("adopted twice: %v", err)
	}
	if v, _ := p.LoQueCorre(ctx, app); len(v.Adopciones) != 1 {
		t.Fatalf("open adoptions %+v", v.Adopciones)
	}

	// The release after the merge takes it over: it is rendimiento's, and
	// the adoption is forgotten.
	cron.Labels = ours
	if _, err := cs.BatchV1().CronJobs("corre-tienda").Update(ctx, cron, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	v, err = p.LoQueCorre(ctx, app)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Adopciones) != 0 || len(v.Ambientes[1].Ajenos) != 0 {
		t.Fatalf("after the take-over: %+v %+v", v.Adopciones, v.Ambientes[1].Ajenos)
	}
	if _, err := p.AdoptarCorre(ctx, app, spec.Production, destino.TipoCronJob, "limpieza", "ana"); !errors.Is(err, ErrYaEsNuestro) {
		t.Fatalf("adopted rendimiento's own: %v", err)
	}
	if o.preguntas != 1 {
		t.Errorf("asked OSV %d times, want once (it is kept for hours)", o.preguntas)
	}
}

// The cluster's certificate asks for attention when Environment says so: on
// k3s from 120 days before (Ruta 369), elsewhere from 90.
func TestAvisoCertificadoComoEntorno(t *testing.T) {
	viejo := certLeer
	t.Cleanup(func() { certLeer, certVisto = viejo, time.Time{} })
	nodo := func(version string) destino.Kubernetes {
		return destino.Kubernetes{Clientset: fake.NewSimpleClientset(&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "nodo-a"},
			Status: corev1.NodeStatus{NodeInfo: corev1.NodeSystemInfo{KubeletVersion: version}}})}
	}
	for _, c := range []struct {
		version string
		dias    int
		nivel   string
	}{
		{"v1.36.1+k3s1", 121, "ok"}, {"v1.36.1+k3s1", 100, "atencion"}, {"v1.36.1+k3s1", 20, "urgente"},
		{"v1.36.1", 100, "ok"}, {"v1.36.1", 80, "atencion"},
	} {
		certLeer = func(context.Context) (time.Time, error) {
			return time.Now().Add(time.Duration(c.dias)*24*time.Hour + time.Hour), nil
		}
		certVisto = time.Time{}
		a := (&Platform{}).avisoCertificado(context.Background(), nodo(c.version))
		if a == nil || a.Nivel != c.nivel || a.Dias != c.dias {
			t.Errorf("%s at %d days: %+v, want %s", c.version, c.dias, a, c.nivel)
		}
	}
}

// A kind the cluster refuses to list is said in words, not as an error nor
// as «nothing outside git», and an adoption of that kind is not forgotten
// for not being seen.
func TestCorreSinPermiso(t *testing.T) {
	amb := CorreAmbiente{Ambiente: "pruebas", Corre: destino.Corre{Espacio: "corre-permiso", SinLeer: []destino.SinLeer{{Tipo: destino.TipoCronJob, Permiso: true}}}}
	v := &CorreVista{Donde: "cluster", Ambientes: []CorreAmbiente{amb}}
	if txt := v.Texto("corre-permiso"); !strings.Contains(txt, "not known: CronJob") || !strings.Contains(txt, "make deploy") || strings.Contains(txt, "nothing outside git") {
		t.Errorf("text for a model:\n%s", txt)
	}
	as := []store.Adopcion{{Ambiente: "pruebas", Tipo: destino.TipoCronJob, Nombre: "limpieza"}}
	if got := (&Platform{}).adopcionesVivas(context.Background(), &store.App{Name: "corre-permiso"}, v, as); len(got) != 1 {
		t.Errorf("forgot the adoption of a CronJob it could not look at: %+v", got)
	}
}

func TestPaqueteDe(t *testing.T) {
	for _, c := range []struct {
		img, pq, ver string
		sin          bool
	}{
		{"redis:7.2.4-alpine", "redis", "7.2.4", false},
		{"docker.io/library/postgres:16", "postgresql", "16", false},
		{"registry.example.com:5000/bitnami/redis:v6.2", "redis", "6.2", false},
		{"redis", "redis", "", true},
		{"redis:latest", "redis", "", true},
		{"redis@sha256:abc", "redis", "", true},
		{"registry.example.com/tienda/web:7", "", "", false},
	} {
		pq, ver, sin := paqueteDe(c.img)
		if pq != c.pq || ver != c.ver || sin != c.sin {
			t.Errorf("%s: %q %q %v", c.img, pq, ver, sin)
		}
	}
}
