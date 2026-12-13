package controller

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/api/v1alpha1"
	"github.com/rendimiento-ai/rendimiento/internal/openbao"
	"github.com/rendimiento-ai/rendimiento/internal/openbao/openbaotest"
	"github.com/rendimiento-ai/rendimiento/internal/render"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// With OpenBao on (encargo 175), an app receives the secrets it declares
// from OpenBao, in its namespace and before its pods; a new version rolls
// its pods; a copy reads the X-preview variant from the app's folder; and
// a secret removed from OpenBao is removed here.
func TestSecretsFromOpenBao(t *testing.T) {
	bao := openbaotest.New(t)
	jwt := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(jwt, []byte(bao.JWT), 0o600); err != nil {
		t.Fatal(err)
	}
	fuente, err := openbao.Nueva(openbao.Config{Addr: bao.URL, Mount: "secret", Prefix: "rendimiento",
		Auth: openbao.AuthKubernetes, Role: bao.Role, AuthPath: "kubernetes", JWTFile: jwt})
	if err != nil {
		t.Fatal(err)
	}
	c, _ := setupReconciler(t, render.DefaultOptions(), func(r *AppReconciler) { r.OpenBao = fuente })
	ctx := context.Background()

	const app = "boveda"
	bao.Put("rendimiento/boveda/pagos", map[string]string{"STRIPE_KEY": "de-produccion-1"})
	bao.Put("rendimiento/boveda/pagos-preview", map[string]string{"STRIPE_KEY": "de-prueba"})
	services := []spec.Service{{Name: "web", Path: ".", Port: 3000, Size: spec.SizeSmall, Replicas: 1, Secrets: []string{"pagos"}}}
	if err := c.Create(ctx, &v1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: app},
		Spec: v1alpha1.AppSpec{Repo: "p0dxD/boveda", Services: services,
			Images: map[string]string{"web": "reg/boveda-web@sha256:1"}, Release: 1}}); err != nil {
		t.Fatal(err)
	}
	get := func(ns, name string) (*corev1.Secret, bool) {
		var s corev1.Secret
		err := c.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &s)
		return &s, err == nil
	}
	eventually(t, "pagos from OpenBao", func() bool {
		s, ok := get(app, "pagos")
		return ok && string(s.Data["STRIPE_KEY"]) == "de-produccion-1"
	})
	if s, _ := get(app, "pagos"); s.Labels[openbao.LabelOpenBao] != "true" || s.Annotations[openbao.AnnotationRuta] != "secret/rendimiento/boveda/pagos" {
		t.Fatalf("pagos: labels %v, annotations %v", s.Labels, s.Annotations)
	}
	var dep appsv1.Deployment
	web := client.ObjectKey{Namespace: app, Name: "web"}
	eventually(t, "web with the secrets' version", func() bool {
		return c.Get(ctx, web, &dep) == nil && dep.Spec.Template.Annotations[render.AnnotationOpenBaoVersion] != ""
	})
	version := dep.Spec.Template.Annotations[render.AnnotationOpenBaoVersion]

	// A new version in OpenBao reaches the app at its next reconcile (here a
	// new release), and rolls its pods.
	bao.Put("rendimiento/boveda/pagos", map[string]string{"STRIPE_KEY": "de-produccion-2"})
	updateApp(t, c, app, func(a *v1alpha1.App) { a.Spec.Release = 2 })
	eventually(t, "the new version", func() bool {
		s, ok := get(app, "pagos")
		return ok && string(s.Data["STRIPE_KEY"]) == "de-produccion-2"
	})
	eventually(t, "web rolled", func() bool {
		_ = c.Get(ctx, web, &dep)
		v := dep.Spec.Template.Annotations[render.AnnotationOpenBaoVersion]
		return v != "" && v != version
	})

	// A copy reads pagos-preview from OpenBao, through the app's namespace.
	if err := c.Create(ctx, &v1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "boveda-pr-2",
			Labels:      map[string]string{render.LabelPreviewOf: app, render.LabelPreview: "2"},
			Annotations: map[string]string{render.AnnotationCopySecrets: "pagos"}},
		Spec: v1alpha1.AppSpec{Repo: "p0dxD/boveda", Services: services,
			Images: map[string]string{"web": "reg/boveda-web@sha256:2"}, Release: 1, Preview: 2}}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the copy's pagos", func() bool {
		s, ok := get("boveda-pr-2", "pagos")
		return ok && string(s.Data["STRIPE_KEY"]) == "de-prueba"
	})

	// Removed from OpenBao, removed here.
	bao.Delete("rendimiento/boveda/pagos")
	updateApp(t, c, app, func(a *v1alpha1.App) { a.Spec.Release = 3 })
	eventually(t, "pagos removed", func() bool { _, ok := get(app, "pagos"); return !ok })
}
