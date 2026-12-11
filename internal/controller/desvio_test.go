package controller

import (
	"context"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/api/v1alpha1"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// TestGitMandaDesvio: in Git manda mode (spec.git) replicas changed by hand
// are left as they are and reported as drift, a new image still rolls out,
// and spec.regresar puts back what git says (encargo 159).
func TestGitMandaDesvio(t *testing.T) {
	c, _ := setup(t)
	ctx := context.Background()
	app := &v1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "mandada"},
		Spec: v1alpha1.AppSpec{
			Repo: "p0dxD/mandada", Git: true, Release: 1,
			Services: []spec.Service{{Name: "web", Path: ".", Port: 8080, Size: spec.SizeSmall, Replicas: 2, Build: spec.Build{Dockerfile: "Dockerfile"}}},
			Images:   map[string]string{"web": "registry.example.lan/mandada-web@sha256:1"},
		},
	}
	if err := c.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	get := func() *v1alpha1.App {
		var a v1alpha1.App
		_ = c.Get(ctx, client.ObjectKey{Name: "mandada"}, &a)
		return &a
	}
	webKey := client.ObjectKey{Namespace: "mandada", Name: "web"}
	var dep appsv1.Deployment
	eventually(t, "web deployment with 2 replicas", func() bool {
		return c.Get(ctx, webKey, &dep) == nil && dep.Spec.Replicas != nil && *dep.Spec.Replicas == 2
	})

	// Someone scales by hand, as kubectl would.
	zero := int32(0)
	dep.Spec.Replicas = &zero
	if err := c.Update(ctx, &dep, client.FieldOwner("kubectl")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the change by hand reported as drift", func() bool {
		for _, d := range get().Status.Desvio {
			if d.Objeto == "Deployment/web" && d.Campo == ".spec.replicas" && d.Git == "2" && d.Corre == "0" && d.Gestor == "kubectl" {
				return true
			}
		}
		return false
	})
	// It is not put back silently.
	time.Sleep(2 * time.Second)
	if _ = c.Get(ctx, webKey, &dep); *dep.Spec.Replicas != 0 {
		t.Fatalf("replicas put back to %d in Git manda", *dep.Spec.Replicas)
	}

	// A new version still rolls out, and the replicas stay as they run.
	updateApp(t, c, "mandada", func(a *v1alpha1.App) {
		a.Spec.Images["web"] = "registry.example.lan/mandada-web@sha256:2"
		a.Spec.Release = 2
	})
	eventually(t, "image repointed while drifted", func() bool {
		_ = c.Get(ctx, webKey, &dep)
		return dep.Spec.Template.Spec.Containers[0].Image == "registry.example.lan/mandada-web@sha256:2" && *dep.Spec.Replicas == 0
	})

	// «Regresar a lo de git»: replicas back to 2, drift gone.
	updateApp(t, c, "mandada", func(a *v1alpha1.App) { a.Spec.Regresar = "1" })
	eventually(t, "back to what git says", func() bool {
		_ = c.Get(ctx, webKey, &dep)
		s := get().Status
		return *dep.Spec.Replicas == 2 && s.Regresado == "1" && len(s.Desvio) == 0
	})

	// Outside Git manda the controller puts a change by hand back, as ever.
	updateApp(t, c, "mandada", func(a *v1alpha1.App) { a.Spec.Git = false })
	_ = c.Get(ctx, webKey, &dep)
	dep.Spec.Replicas = &zero
	if err := c.Update(ctx, &dep, client.FieldOwner("kubectl")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "self-heal outside Git manda", func() bool {
		_ = c.Get(ctx, webKey, &dep)
		return *dep.Spec.Replicas == 2
	})
}
