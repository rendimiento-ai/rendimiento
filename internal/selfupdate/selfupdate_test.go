package selfupdate

import (
	"context"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/rendimiento-ai/rendimiento/internal/importar"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

const (
	old = "registry.example.lan:5000/rendimiento-platform@sha256:aaaa"
	neu = "registry.example.lan:5000/rendimiento-platform@sha256:bbbb"
)

type releases []*store.Release

func (r releases) GetApp(_ context.Context, name string) (*store.App, error) {
	if name != "rendimiento" {
		return nil, store.ErrNotFound
	}
	return &store.App{ID: 1, Name: name}, nil
}

func (r releases) ListReleases(context.Context, int64, int) ([]*store.Release, error) { return r, nil }

func updater(t *testing.T, running string) *Updater {
	t.Helper()
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Namespace: "rendimiento-system", Name: "rendimiento"},
		Spec: appsv1.DeploymentSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{
			{Name: "rendimiento", Image: "registry.example.lan:5000/rendimiento:latest"},
		}}}},
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: "rendimiento-system", Name: "rendimiento-abc"},
		Status:     corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Name: "rendimiento", ImageID: running}}},
	}
	now := time.Now()
	return &Updater{
		Kube: fake.NewClientBuilder().WithScheme(scheme).WithObjects(dep, pod).Build(),
		Releases: releases{
			{Number: 3, SHA: "c3", Images: map[string]string{"docs": "x@sha256:dddd"}, CreatedAt: now}, // no platform image
			{Number: 2, SHA: "c2", Images: map[string]string{"build:platform": neu}, CreatedAt: now},
			{Number: 1, SHA: "c1", Images: map[string]string{"build:platform": old}, CreatedAt: now},
		},
		App: "rendimiento", Build: "platform",
		Namespace: "rendimiento-system", Deployment: "rendimiento", Container: "rendimiento", Pod: "rendimiento-abc",
	}
}

func TestStatus(t *testing.T) {
	ctx := context.Background()
	st, err := updater(t, "registry.example.lan:5000/rendimiento-platform@sha256:aaaa").Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Running != "sha256:aaaa" || st.Current == nil || st.Current.Release != 1 {
		t.Errorf("running %q from %+v, want sha256:aaaa from release 1", st.Running, st.Current)
	}
	if !st.Available || st.Latest == nil || st.Latest.Release != 2 {
		t.Errorf("latest %+v available %v, want release 2 available", st.Latest, st.Available)
	}

	st, _ = updater(t, "registry.example.lan:5000/rendimiento-platform@sha256:bbbb").Status(ctx)
	if st.Available || st.Current == nil || st.Current.Release != 2 {
		t.Errorf("on the latest: available %v current %+v", st.Available, st.Current)
	}

	// Built by hand (make image): no release, so the latest is new.
	st, _ = updater(t, "registry.example.lan:5000/rendimiento@sha256:ffff").Status(ctx)
	if !st.Available || st.Current != nil {
		t.Errorf("hand-built: available %v current %+v", st.Available, st.Current)
	}

	u := updater(t, "")
	u.App = "other"
	if _, err := u.Status(ctx); err == nil {
		t.Error("an app that is not here: want an error")
	}
}

func TestUpdate(t *testing.T) {
	ctx := context.Background()
	u := updater(t, "registry.example.lan:5000/rendimiento-platform@sha256:aaaa")
	if _, err := u.Update(ctx, 3, "ana"); err == nil {
		t.Error("release 3 has no platform image: want an error")
	}
	v, err := u.Update(ctx, 2, "ana")
	if err != nil {
		t.Fatal(err)
	}
	if v.Image != neu {
		t.Errorf("updated to %s, want %s", v.Image, neu)
	}
	var d appsv1.Deployment
	if err := u.Kube.Get(ctx, client.ObjectKey{Namespace: "rendimiento-system", Name: "rendimiento"}, &d); err != nil {
		t.Fatal(err)
	}
	if got := d.Spec.Template.Spec.Containers[0].Image; got != neu {
		t.Errorf("deployment image %s, want %s", got, neu)
	}
	if a := d.Spec.Template.Annotations; a["rendimiento.ai/release"] != "2" || a["rendimiento.ai/updated-by"] != "ana" {
		t.Errorf("annotations %v", a)
	}
}

// The platform's other services move to the same image; one that is not
// deployed (everything in one Deployment) is skipped.
func TestUpdateEveryService(t *testing.T) {
	ctx := context.Background()
	u := updater(t, old)
	worker := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Namespace: "rendimiento-system", Name: "rendimiento-worker"},
		Spec: appsv1.DeploymentSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{
			{Name: "rendimiento", Image: old},
		}}}},
	}
	if err := u.Kube.Create(ctx, worker); err != nil {
		t.Fatal(err)
	}
	u.Also = []string{"rendimiento-control", "rendimiento-worker"}
	if _, err := u.Update(ctx, 2, "ana"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"rendimiento", "rendimiento-worker"} {
		var d appsv1.Deployment
		if err := u.Kube.Get(ctx, client.ObjectKey{Namespace: "rendimiento-system", Name: name}, &d); err != nil {
			t.Fatal(err)
		}
		if got := d.Spec.Template.Spec.Containers[0].Image; got != neu {
			t.Errorf("%s runs %s, want %s", name, got, neu)
		}
	}
}

// compare is a fake GitHub compare: the files changed between two commits.
type compare struct {
	files map[[2]string][]string
	calls int
}

func (c *compare) ChangedFiles(_ context.Context, _ int64, _, base, head string) ([]string, bool, error) {
	c.calls++
	return c.files[[2]string{base, head}], true, nil
}

func TestManifests(t *testing.T) {
	ctx := context.Background()
	u := updater(t, "registry.example.lan:5000/rendimiento-platform@sha256:aaaa")
	gh := &compare{files: map[[2]string][]string{
		{"c1", "c2"}: {"internal/x.go", "deploy/crds/rendimiento.ai_apps.yaml", "deploy/railpack/Dockerfile", "deploy/rbac.yaml"},
		{"c0", "c2"}: {"web/src/x.tsx"},
	}}
	u.Changes = gh
	applied := func(sha string) {
		t.Helper()
		var d appsv1.Deployment
		if err := u.Kube.Get(ctx, client.ObjectKey{Namespace: "rendimiento-system", Name: "rendimiento"}, &d); err != nil {
			t.Fatal(err)
		}
		d.Annotations = map[string]string{ManifestsAnnotation: sha}
		if err := u.Kube.Update(ctx, &d); err != nil {
			t.Fatal(err)
		}
	}

	// make deploy has not recorded a commit yet.
	st, _ := u.status(ctx)
	if m := st.Manifests; m == nil || m.Applied != "" || len(m.Changed) != 0 {
		t.Errorf("no record: %+v", m)
	}

	// The newest release changes the CRD and the permissions since then.
	applied("c1")
	for range 2 { // the second asks GitHub no more
		st, _ = u.status(ctx)
		if m := st.Manifests; m == nil || m.Applied != "c1" || strings.Join(m.Changed, " ") != "deploy/crds/rendimiento.ai_apps.yaml deploy/rbac.yaml" {
			t.Errorf("changed: %+v", m)
		}
	}
	if gh.calls != 1 {
		t.Errorf("asked GitHub %d times, want once", gh.calls)
	}

	// Only code changed: nothing to apply.
	applied("c0")
	if st, _ = u.status(ctx); st.Manifests == nil || len(st.Manifests.Changed) != 0 {
		t.Errorf("code only: %+v", st.Manifests)
	}

	// make deploy applied the newest release's commit.
	applied("c2")
	if st, _ = u.status(ctx); st.Manifests == nil || len(st.Manifests.Changed) != 0 {
		t.Errorf("up to date: %+v", st.Manifests)
	}
}

// Status is kept a while (the page does not wait for the cluster and
// GitHub on each look), and an update forgets it.
func TestStatusIsKept(t *testing.T) {
	ctx := context.Background()
	u := updater(t, old)
	if st, err := u.Status(ctx); err != nil || !st.Available {
		t.Fatalf("first: %+v, %v", st, err)
	}
	var pod corev1.Pod
	if err := u.Kube.Get(ctx, client.ObjectKey{Namespace: "rendimiento-system", Name: "rendimiento-abc"}, &pod); err != nil {
		t.Fatal(err)
	}
	pod.Status.ContainerStatuses[0].ImageID = neu
	if err := u.Kube.Status().Update(ctx, &pod); err != nil {
		t.Fatal(err)
	}
	if st, _ := u.Status(ctx); !st.Available {
		t.Error("a new answer was read within statusTTL")
	}
	if _, err := u.Update(ctx, 2, "ana"); err != nil {
		t.Fatal(err)
	}
	if st, _ := u.Status(ctx); st.Available {
		t.Errorf("after an update, Status still says %+v", st)
	}
}

// A release that comes out while an answer is kept is offered at once, and
// not the one before it.
func TestStatusOffersARecentRelease(t *testing.T) {
	ctx := context.Background()
	u := updater(t, old)
	if st, err := u.Status(ctx); err != nil || st.Latest.Release != 2 {
		t.Fatalf("first: %+v, %v", st, err)
	}
	image := "registry.example.lan:5000/rendimiento-platform@sha256:cccc"
	u.Releases = append(releases{{Number: 4, SHA: "c4", Images: map[string]string{"build:platform": image}, CreatedAt: time.Now()}}, u.Releases.(releases)...)
	if st, err := u.Status(ctx); err != nil || st.Latest.Release != 4 || !st.Available {
		t.Errorf("after release 4: %+v, %v", st.Latest, err)
	}
}

// importadas is a fake store of imported packages.
type importadas []importar.Importacion

func (i importadas) VersionesImportadas(context.Context) ([]importar.Importacion, error) {
	return i, nil
}

const imp = "registry.example.lan:5000/rendimiento@sha256:cccc"

// An imported package is offered like a release; in the mode «nothing
// external» it is the only way to update (encargo 122).
func TestImportadas(t *testing.T) {
	ctx := context.Background()
	u := updater(t, old)
	u.Importadas = importadas{{
		ID: 7, Estado: importar.Lista, Imagen: imp, Hecha: time.Now(),
		Resumen: &importar.Resumen{Version: importar.Version{Version: "0.3.0", SHA: "c9", Fecha: time.Now().Add(time.Hour)}},
	}}
	st, err := u.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Latest == nil || st.Latest.Importada != 7 || st.Latest.Version != "0.3.0" || !st.Available || st.Manifests != nil {
		t.Errorf("latest %+v available %v manifests %+v, want import 7 available", st.Latest, st.Available, st.Manifests)
	}
	if _, err := u.UpdateImportada(ctx, 8, "ana"); err == nil {
		t.Error("import 8 is not ready: want an error")
	}
	v, err := u.UpdateImportada(ctx, 7, "ana")
	if err != nil {
		t.Fatal(err)
	}
	var d appsv1.Deployment
	if err := u.Kube.Get(ctx, client.ObjectKey{Namespace: "rendimiento-system", Name: "rendimiento"}, &d); err != nil {
		t.Fatal(err)
	}
	if got := d.Spec.Template.Spec.Containers[0].Image; got != imp || v.Image != imp {
		t.Errorf("deployment image %s, want %s", got, imp)
	}
	if a := d.Spec.Template.Annotations; a["rendimiento.ai/release"] != "importada-0.3.0" {
		t.Errorf("annotations %v", a)
	}

	// Nothing external: no build releases, and no app needed.
	u = updater(t, old)
	u.App, u.SoloImportadas = "", true
	u.Importadas = importadas{{ID: 7, Estado: importar.Lista, Imagen: imp, Hecha: time.Now()}}
	if _, err := u.Update(ctx, 2, "ana"); err == nil {
		t.Error("a build release in the mode «nothing external»: want an error")
	}
	st, err = u.status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Latest == nil || st.Latest.Importada != 7 || st.Current != nil {
		t.Errorf("nothing external: latest %+v current %+v", st.Latest, st.Current)
	}
}
