package platform

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/api/v1alpha1"
	"github.com/rendimiento-ai/rendimiento/internal/render"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// With environments before production, a push to the default branch
// deploys only to the first (its own App object and namespace, at its own
// domain); promoting carries that very version, by digest and with the
// same number, to production, once. An environment the app no longer
// declares is removed, and a push without any goes straight to production
// again (encargo 158).
func TestEnvironmentsAndPromotion(t *testing.T) {
	p, fake, _, kube := setup(t)
	ctx := context.Background()
	conPruebas := "services:\n  - name: web\n    domain: escalones.example.com\n    secrets: [pagos]\nenvironments: [pruebas]\n"
	sinAmbientes := "services:\n  - name: web\n    domain: escalones.example.com\n    secrets: [pagos]\n"
	sha := func(c byte) string { return strings.Repeat(string(c), 40) }
	fake.files[sha('a')] = fstest.MapFS{"rendimiento.yaml": {Data: []byte(conPruebas)}}
	fake.files[sha('b')] = fstest.MapFS{"rendimiento.yaml": {Data: []byte(sinAmbientes)}}
	fake.files["main"] = fake.files[sha('a')]
	sp, err := spec.Parse([]byte(conPruebas))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Onboard(ctx, OnboardRequest{Installation: 7, Repo: "p0dxD/escalones", DefaultBranch: "main", Name: "escalones", Spec: *sp}, false); err != nil {
		t.Fatal(err)
	}
	push := func(c byte) *store.Run {
		t.Helper()
		runs, err := p.HandlePush(ctx, PushEvent{Installation: 7, Repo: "p0dxD/escalones", Branch: "main", SHA: sha(c)})
		if err != nil || len(runs) != 1 {
			t.Fatalf("push: %v %v", runs, err)
		}
		return waitRun(t, p, runs[0].ID)
	}

	// 1. The push goes to pruebas, not production.
	if r := push('a'); r.Status != store.RunSucceeded || r.Message != "deployed #1 to pruebas" {
		t.Fatalf("run = %+v", r)
	}
	var env v1alpha1.App
	if err := kube.Get(ctx, client.ObjectKey{Name: "escalones-pruebas"}, &env); err != nil {
		t.Fatal(err)
	}
	if env.Spec.Ambiente != "pruebas" || env.Spec.Release != 1 || env.Spec.Preview != 0 || env.Labels[render.LabelPreviewOf] != "escalones" ||
		env.Spec.Services[0].Domain != "escalones-pruebas.example.com" || env.Annotations[render.AnnotationCopySecrets] != "pagos" {
		t.Fatalf("pruebas' App object: %v %v %+v", env.Labels, env.Annotations, env.Spec)
	}
	image := env.Spec.Images["web"]
	app, _ := p.Store.GetApp(ctx, "escalones")
	if _, err := p.Store.LatestRelease(ctx, app.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("production got a release from the push: %v", err)
	}
	if list, _ := (kubeCopias{kube}).List(ctx, "escalones"); len(list) != 0 {
		t.Fatalf("pruebas counts as a pull request's copy: %+v", list)
	}
	states, err := p.Environments(ctx, app)
	if err != nil || len(states) != 1 || states[0].Version.Number != 1 || states[0].Next != spec.Production || !states[0].Promotable {
		t.Fatalf("environments: %+v %v", states, err)
	}
	// Its card shows its address and the steps that brought #1 there: the
	// run's own, deploying and starting.
	if st := states[0]; st.URL != "https://escalones-pruebas.example.com" || st.Run == 0 || len(st.Pasos) < 3 ||
		st.Pasos[len(st.Pasos)-2].Clave != PasoDesplegar || st.Pasos[len(st.Pasos)-2].Estado != PasoHecho ||
		st.Pasos[len(st.Pasos)-1].Clave != PasoArrancar {
		t.Fatalf("environment card: url %q run %d steps %+v", st.URL, st.Run, st.Pasos)
	}

	// 2. Promoting #1 makes production's #1, with pruebas' very image.
	got, err := p.Promote(ctx, app, "pruebas", 1, "ana")
	if err != nil || got.Release == nil || got.Release.Number != 1 || got.Release.PromovidaDe != "pruebas" || got.Release.Images["web"] != image {
		t.Fatalf("promoted: %+v %v", got, err)
	}
	var prod v1alpha1.App
	if err := kube.Get(ctx, client.ObjectKey{Name: "escalones"}, &prod); err != nil || prod.Spec.Release != 1 ||
		prod.Spec.Images["web"] != image || prod.Spec.Services[0].Domain != "escalones.example.com" {
		t.Fatalf("production's App object: %+v %v", prod.Spec, err)
	}
	if _, err := p.Promote(ctx, app, "pruebas", 1, "ana"); !errors.Is(err, ErrAlreadyPromoted) {
		t.Fatalf("promoting twice: %v", err)
	}
	if states, _ = p.Environments(ctx, app); states[0].Promotable {
		t.Fatal("#1 is still promotable after it went to production")
	}
	if _, err := p.Promote(ctx, app, "ensayo", 1, "ana"); !errors.Is(err, ErrNoEnvironment) {
		t.Fatalf("an environment the app does not declare: %v", err)
	}

	// 3. Without environments the push goes to production, as #2, and
	// pruebas, no longer declared, is removed.
	if r := push('b'); r.Status != store.RunSucceeded || r.Message != "released #2" {
		t.Fatalf("run without environments = %+v", r)
	}
	eventually(t, "pruebas removed once the app no longer declares it", func() bool {
		var cr v1alpha1.App
		err := kube.Get(ctx, client.ObjectKey{Name: "escalones-pruebas"}, &cr)
		return apierrors.IsNotFound(err) || (err == nil && !cr.DeletionTimestamp.IsZero())
	})
}
