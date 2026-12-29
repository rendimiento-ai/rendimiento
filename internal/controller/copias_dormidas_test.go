package controller

import (
	"context"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/api/v1alpha1"
	"github.com/rendimiento-ai/rendimiento/internal/render"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// A copy that sleeps has no pods, its database's neither, and keeps its
// volume and its address; awake, both run again on the same volume. An app
// that is not a copy never sleeps by that mark.
func TestCopiaDormida(t *testing.T) {
	c, _ := setup(t)
	ctx := context.Background()
	poner := func(name string, preview int) {
		t.Helper()
		labels := map[string]string{}
		if preview > 0 {
			labels = map[string]string{render.LabelPreviewOf: "siesta", render.LabelPreview: "4"}
		}
		if err := c.Create(ctx, &v1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Labels: labels},
			Spec: v1alpha1.AppSpec{Repo: "o/siesta", Images: map[string]string{"web": "reg/siesta-web@sha256:1"}, Release: 1, Preview: preview,
				Services: []spec.Service{{Name: "web", Path: ".", Port: 3000, Size: spec.SizeSmall, Replicas: 1, Domain: name + ".example.com",
					Needs: []spec.Need{{Kind: spec.NeedPostgres}}}}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	replicas := func(ns, name string) int32 {
		var d appsv1.Deployment
		if err := c.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &d); err != nil || d.Spec.Replicas == nil {
			return -1
		}
		return *d.Spec.Replicas
	}
	marcar := func(name, valor string) {
		t.Helper()
		a := &v1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: name}}
		if err := c.Patch(ctx, a, client.RawPatch(types.MergePatchType, []byte(`{"metadata":{"annotations":{"`+render.AnnotationDormida+`":`+valor+`}}}`))); err != nil {
			t.Fatal(err)
		}
	}
	poner("siesta-pr-4", 4)
	poner("siesta-viva", 0)
	for _, n := range []string{"siesta-pr-4", "siesta-viva"} {
		eventually(t, n+" runs", func() bool { return replicas(n, "web") == 1 && replicas(n, "postgres") == 1 })
	}
	var vols corev1.PersistentVolumeClaimList
	if err := c.List(ctx, &vols, client.InNamespace("siesta-pr-4")); err != nil || len(vols.Items) != 1 {
		t.Fatalf("its volumes: %d %v", len(vols.Items), err)
	}
	uid := vols.Items[0].UID

	marcar("siesta-pr-4", `"2026-12-29T01:00:00Z"`)
	marcar("siesta-viva", `"2026-12-29T01:00:00Z"`)
	eventually(t, "the copy sleeps", func() bool {
		var a v1alpha1.App
		return c.Get(ctx, client.ObjectKey{Name: "siesta-pr-4"}, &a) == nil && a.Status.Phase == v1alpha1.PhaseSuspended &&
			replicas("siesta-pr-4", "web") == 0 && replicas("siesta-pr-4", "postgres") == 0
	})
	var ing networkingv1.IngressList
	if err := c.List(ctx, &ing, client.InNamespace("siesta-pr-4")); err != nil || len(ing.Items) == 0 {
		t.Fatalf("its address went: %v", err)
	}

	marcar("siesta-pr-4", "null")
	eventually(t, "the copy wakes", func() bool {
		return replicas("siesta-pr-4", "web") == 1 && replicas("siesta-pr-4", "postgres") == 1
	})
	if err := c.List(ctx, &vols, client.InNamespace("siesta-pr-4")); err != nil || len(vols.Items) != 1 || vols.Items[0].UID != uid {
		t.Fatalf("its data is not the same: %v %v", vols.Items, err)
	}
	if replicas("siesta-viva", "web") != 1 {
		t.Fatal("an app that is not a copy went to sleep")
	}
}
