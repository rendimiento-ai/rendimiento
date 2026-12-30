package platform

import (
	"context"
	"sync"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	v1alpha1 "github.com/rendimiento-ai/rendimiento/api/v1alpha1"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

func certDePrueba(ns, name string, ready bool, intentos int64, fallo time.Time) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{}}
	u.SetAPIVersion("cert-manager.io/v1")
	u.SetKind("Certificate")
	u.SetNamespace(ns)
	u.SetName(name)
	conds := []any{map[string]any{"type": "Ready", "status": "True"}}
	if !ready {
		conds = []any{map[string]any{"type": "Issuing", "status": "False", "message": "404 Certificate not found"}, map[string]any{"type": "Ready", "status": "False", "message": "Issuing"}}
	}
	_ = unstructured.SetNestedSlice(u.Object, conds, "status", "conditions")
	if !fallo.IsZero() {
		_ = unstructured.SetNestedField(u.Object, intentos, "status", "failedIssuanceAttempts")
		_ = unstructured.SetNestedField(u.Object, fallo.UTC().Format(time.RFC3339), "status", "lastFailureTime")
	}
	return u
}

// The copy lacks its certificate only when all the rest of it is ready, and
// the time of its next try is cert-manager's.
func TestCopiaSinCertificado(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	_ = v1alpha1.AddToScheme(scheme)
	scheme.AddKnownTypeWithName(certificadosGVK, &unstructured.UnstructuredList{})
	scheme.AddKnownTypeWithName(certificadosGVK.GroupVersion().WithKind("Certificate"), &unstructured.Unstructured{})
	fallo := time.Now().Add(-10 * time.Minute).Truncate(time.Second)
	hacer := func(name string, phase v1alpha1.Phase, ready int32, cert bool) *v1alpha1.App {
		return &v1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: v1alpha1.AppSpec{Release: 7}, Status: v1alpha1.AppStatus{Phase: phase, Release: 7,
			Services: []v1alpha1.ServiceStatus{{Name: "db", Replicas: 1, ReadyReplicas: 1, CertReady: true, DNSReady: true}, {Name: "web", Replicas: 1, ReadyReplicas: ready, CertReady: cert, DNSReady: true}}}}
	}
	k := kubeCopias{kube: fake.NewClientBuilder().WithScheme(scheme).WithObjects(
		hacer("falta", v1alpha1.PhaseProgressing, 1, false), certDePrueba("falta", "web-tls", false, 2, fallo), certDePrueba("falta", "otro", true, 1, fallo),
		hacer("primera", v1alpha1.PhaseProgressing, 1, false), certDePrueba("primera", "web-tls", false, 0, time.Time{}),
		hacer("arranca", v1alpha1.PhaseProgressing, 0, false),
		hacer("sana", v1alpha1.PhaseHealthy, 1, true),
		hacer("dormida", v1alpha1.PhaseSuspended, 1, false),
	).Build()}
	c, ok := k.Certificado(ctx, "falta")
	if !ok || c.FailedAt == nil || !c.FailedAt.Equal(fallo) || !c.RetryAt.Equal(fallo.Add(2*time.Hour)) || c.Why != "404 Certificate not found" {
		t.Errorf("a second failure: %v %+v", ok, c)
	}
	if c, ok := k.Certificado(ctx, "primera"); !ok || c.RetryAt != nil || c.Why != "" {
		t.Errorf("its first try: %v %+v", ok, c)
	}
	for _, name := range []string{"arranca", "sana", "dormida", "no-existe"} {
		if _, ok := k.Certificado(ctx, name); ok {
			t.Errorf("%s: said to lack only its certificate", name)
		}
	}
}

// sinCert is a copy whose certificate arrives after some looks.
type sinCert struct {
	*fakeCopias
	mu     sync.Mutex
	faltan int
	otro   bool // something else is wrong
}

func (s *sinCert) Certificado(context.Context, string) (*CopiaCertificado, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return &CopiaCertificado{}, s.faltan > 0 && !s.otro
}

// Past the rollout's time, a copy that lacks only its certificate is waited
// for, and says so in its row; any other one is not.
func TestEsperaElCertificado(t *testing.T) {
	p, _, _, _ := setup(t)
	ctx := context.Background()
	antes := certPausa
	certPausa = time.Millisecond
	t.Cleanup(func() { certPausa = antes })
	copias := &sinCert{fakeCopias: &fakeCopias{copies: map[string]copia{}, images: map[string]map[string]string{}}}
	p.Copias = copias
	p.Verify.RolloutTimeout = time.Nanosecond
	p.Verify.Rollout = func(context.Context, string, int64) (RolloutState, string, error) {
		copias.mu.Lock()
		defer copias.mu.Unlock()
		if copias.faltan == 0 {
			return RolloutHealthy, "", nil
		}
		if !copias.otro {
			copias.faltan--
		}
		return RolloutPending, "Progressing", nil
	}
	sp, err := spec.Parse([]byte("services:\n  - name: web\n    port: 3000\npreviews: {}\n"))
	if err != nil {
		t.Fatal(err)
	}
	app := &store.App{Name: "concertificado", Repo: "o/concertificado", DefaultBranch: "main", Spec: *sp}
	if err := p.Store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	run := passedRun(t, p, app, sp, "cccccccccccccccccccccccccccccccccccccccc", "rama")
	if err := p.Store.CopiaMade(ctx, app.ID, 5, 0, run.ID, "rama"); err != nil {
		t.Fatal(err)
	}
	copias.faltan = 4
	if ok, why := p.waitCopia(ctx, app, 5, run.ID); !ok {
		t.Fatalf("its certificate arrived: %s", why)
	}
	row, err := p.Store.LiveCopia(ctx, app.ID, 5, 0)
	if err != nil || row.Paso != PasoCertificado {
		t.Errorf("its row says %q %v, want %q", row.Paso, err, PasoCertificado)
	}
	copias.faltan, copias.otro = 4, true
	if ok, why := p.waitCopia(ctx, app, 5, run.ID); ok || why == "" {
		t.Errorf("one that does not start: %v %q", ok, why)
	}
}
