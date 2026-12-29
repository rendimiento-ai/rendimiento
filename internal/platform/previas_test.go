package platform

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/api/v1alpha1"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/render"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// A branch's run that passed gives its open pull request a copy, at
// pr-<n>.<domain>, with a check linking to it; the next one waits in line
// when the app has its most; closing the pull request deletes the copy.
func TestPreviewCopies(t *testing.T) {
	p, fake, _, kube := setup(t)
	ctx := context.Background()
	yaml := "services:\n  - name: web\n    port: 3000\n    domain: copias.example.com\npreviews: {max: 1}\n"
	sp, err := spec.Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	app := &store.App{Name: "copias", Repo: "o/copias", DefaultBranch: "main", Spec: *sp}
	if err := p.Store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	pull := func(n int, branch, state string) forja.Change {
		var pr forja.Change
		pr.Number, pr.State = n, state
		pr.Head.Ref, pr.Base.Ref = branch, "main"
		return pr
	}
	fake.recent = []forja.Change{pull(8, "otra", "open"), pull(7, "propina", "open"), pull(6, "sin-copia", "closed")}
	images := map[string]string{"web": "registry.example.lan:5000/copias-web@sha256:1"}
	sha := strings.Repeat("a", 40)

	p.deployPreview(ctx, app, &store.Run{ID: 41, SHA: sha, Branch: "propina"}, *sp, images, false, false)
	var cr v1alpha1.App
	if err := kube.Get(ctx, client.ObjectKey{Name: "copias-pr-7"}, &cr); err != nil {
		t.Fatal(err)
	}
	if cr.Spec.Preview != 7 || cr.Labels[render.LabelPreview] != "7" || cr.Spec.Services[0].Domain != "copias-pr-7.example.com" || cr.Spec.Images["web"] != images["web"] {
		t.Fatalf("copy %+v %v", cr.Spec, cr.Labels)
	}
	var check forja.Check
	for _, c := range fake.checks {
		if c.Name == "preview: copias" {
			check = c
		}
	}
	if check.DetailsURL != "https://copias-pr-7.example.com" || check.Conclusion != "success" {
		t.Fatalf("check %+v", check)
	}
	// One comment, kept in the App object and edited on the next push.
	if len(fake.said) != 1 || !strings.Contains(fake.said[1], "#7 **Preview of #7:** https://copias-pr-7.example.com") || cr.Annotations[annotationComment] != "1" {
		t.Fatalf("comments %v, annotation %q", fake.said, cr.Annotations[annotationComment])
	}
	p.deployPreview(ctx, app, &store.Run{ID: 45, SHA: sha, Branch: "propina"}, *sp, images, false, false)
	if len(fake.said) != 1 || !strings.Contains(fake.said[1], "run [#45]") {
		t.Fatalf("after a second push: %v", fake.said)
	}

	// A branch with no open pull request gets no copy.
	p.deployPreview(ctx, app, &store.Run{ID: 42, SHA: sha, Branch: "sin-copia"}, *sp, images, false, false)
	if err := kube.Get(ctx, client.ObjectKey{Name: "copias-pr-6"}, &cr); !apierrors.IsNotFound(err) {
		t.Fatalf("a closed pull request got a copy: %v", err)
	}

	// max 1: the next pull request waits in line; once a person tries it
	// now, the first one's copy sleeps, with its data.
	fake.files[sha] = fstest.MapFS{spec.FileName: {Data: []byte(yaml)}}
	p.deployPreview(ctx, app, &store.Run{ID: 43, SHA: sha, Branch: "otra"}, *sp, images, false, false)
	if gone(ctx, kube, "copias-pr-7") || !gone(ctx, kube, "copias-pr-8") {
		t.Fatal("past max the newest did not wait in line")
	}
	p.deployPreview(ctx, app, &store.Run{ID: 43, SHA: sha, Branch: "otra"}, *sp, images, false, true)
	if err := kube.Get(ctx, client.ObjectKey{Name: "copias-pr-7"}, &cr); err != nil || cr.Annotations[render.AnnotationDormida] == "" {
		t.Fatalf("the first copy does not sleep: %v %v", err, cr.Annotations)
	}
	if !strings.Contains(fake.said[1], "asleep, to make room") {
		t.Fatalf("the sleeping copy's comment: %q", fake.said[1])
	}
	p.ClosePreview(ctx, "o/copias", 8, false)
	if !gone(ctx, kube, "copias-pr-8") {
		t.Fatal("closing the pull request left its copy")
	}
	if !strings.Contains(fake.said[2], "#8 **Preview of #8:** deleted, the pull request was closed") {
		t.Fatalf("the closed copy's comment: %q", fake.said[2])
	}

	// The sweep deletes a copy whose pull request closed meanwhile.
	p.deployPreview(ctx, app, &store.Run{ID: 44, SHA: sha, Branch: "propina"}, *sp, images, false, false)
	fake.recent[1].State = "closed"
	p.branchPullsCache.mu.Lock()
	delete(p.branchPullsCache.byApp, app.ID)
	p.branchPullsCache.mu.Unlock()
	p.sweepPreviews(ctx, time.Now())
	if !gone(ctx, kube, "copias-pr-7") {
		t.Fatal("the sweep left the copy of a closed pull request")
	}
}

// A dependency update (Renovate's branch, or a pull request labeled
// dependencies) gets no copy, neither when its branch passes nor when it is
// opened; a copy made before goes at the sweep.
func TestPreviewNotForDeps(t *testing.T) {
	p, fake, _, kube := setup(t)
	ctx := context.Background()
	yaml := "services:\n  - name: web\n    port: 3000\n    domain: dependencias.example.com\npreviews: {}\n"
	sp, err := spec.Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	app := &store.App{Name: "dependencias", Repo: "o/dependencias", DefaultBranch: "main", Spec: *sp}
	if err := p.Store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	pull := func(n int, branch string, labels ...string) forja.Change {
		var pr forja.Change
		pr.Number, pr.State = n, "open"
		pr.Head.Ref, pr.Base.Ref = branch, "main"
		for _, l := range labels {
			pr.Labels = append(pr.Labels, struct {
				Name string `json:"name"`
			}{l})
		}
		return pr
	}
	fake.recent = []forja.Change{pull(21, "renovate/maven-3.x"), pull(22, "actualiza-react", "dependencies"), pull(23, "propina")}
	images := map[string]string{"web": "registry.example.lan:5000/dependencias-web@sha256:1"}
	sha := strings.Repeat("d", 40)

	p.deployPreview(ctx, app, &store.Run{ID: 61, SHA: sha, Branch: "renovate/maven-3.x"}, *sp, images, false, false)
	p.deployPreview(ctx, app, &store.Run{ID: 62, SHA: sha, Branch: "actualiza-react"}, *sp, images, false, false)
	p.deployPreview(ctx, app, &store.Run{ID: 63, SHA: sha, Branch: "propina"}, *sp, images, false, false)
	for _, name := range []string{"dependencias-pr-21", "dependencias-pr-22"} {
		if !gone(ctx, kube, name) {
			t.Fatalf("a dependency update got a copy: %s", name)
		}
	}
	var cr v1alpha1.App
	if err := kube.Get(ctx, client.ObjectKey{Name: "dependencias-pr-23"}, &cr); err != nil {
		t.Fatalf("a person's pull request got no copy: %v", err)
	}

	// Opened on a branch that already passed: still no copy. Its run made
	// only its short copy, to test it running (Renovate 3), which comes up
	// here at once and is gone when it ends.
	fake.files[sha] = fstest.MapFS{spec.FileName: {Data: []byte(yaml)}}
	p.Verify.Rollout = func(context.Context, string, int64) (RolloutState, string, error) { return RolloutHealthy, "", nil }
	passedRun(t, p, app, sp, sha, "renovate/maven-3.x")
	p.OpenedPreview(ctx, "o/dependencias", 21, "renovate/maven-3.x", "o/dependencias")
	if !gone(ctx, kube, "dependencias-pr-21") {
		t.Fatal("a dependency update got a copy when opened")
	}

	// One made before the rule goes at the sweep, with its reason.
	p.deployPreviewOf(ctx, app, &store.Run{ID: 64, SHA: sha, Branch: "actualiza-react"}, *sp, images, 22, false)
	if gone(ctx, kube, "dependencias-pr-22") {
		t.Fatal("the old copy was not made")
	}
	p.sweepPreviews(ctx, time.Now())
	if !gone(ctx, kube, "dependencias-pr-22") || gone(ctx, kube, "dependencias-pr-23") {
		t.Fatal("the sweep kept a dependency update's copy, or took a person's")
	}
}

// gone: the App object is deleted, or being deleted (the controller's
// finalizer still has it).
func gone(ctx context.Context, kube client.Client, name string) bool {
	var cr v1alpha1.App
	err := kube.Get(ctx, client.ObjectKey{Name: name}, &cr)
	return apierrors.IsNotFound(err) || (err == nil && !cr.DeletionTimestamp.IsZero())
}

// A pull request opened after its branch already passed gets its copy at
// once, from that run's images; a fork's never does.
func TestPreviewWhenOpened(t *testing.T) {
	p, fake, _, kube := setup(t)
	ctx := context.Background()
	yaml := "services:\n  - name: web\n    port: 3000\n    domain: abiertas.example.com\npreviews: {}\n"
	sp, err := spec.Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	app := &store.App{Name: "abiertas", Repo: "o/abiertas", DefaultBranch: "main", Spec: *sp}
	if err := p.Store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	sha := strings.Repeat("b", 40)
	fake.files[sha] = fstest.MapFS{spec.FileName: {Data: []byte(yaml)}}
	run := passedRun(t, p, app, sp, sha, "lista")

	p.OpenedPreview(ctx, "o/abiertas", 9, "lista", "otra/abiertas")
	if !gone(ctx, kube, "abiertas-pr-9") {
		t.Fatal("a fork's pull request got a copy")
	}
	p.OpenedPreview(ctx, "o/abiertas", 9, "lista", "o/abiertas")
	var cr v1alpha1.App
	if err := kube.Get(ctx, client.ObjectKey{Name: "abiertas-pr-9"}, &cr); err != nil {
		t.Fatal(err)
	}
	if cr.Spec.Preview != 9 || cr.Spec.Release != run.ID || !strings.HasSuffix(cr.Spec.Images["web"], "@sha256:"+sha[:8]) {
		t.Fatalf("copy %+v", cr.Spec)
	}
}

// Once a copy is healthy, the app's own tests run against its address and
// the pull request's comment says how they went.
func TestPreviewRunsTheAppsTests(t *testing.T) {
	p, fake, _, _ := setup(t)
	ctx := context.Background()
	sp, err := spec.Parse([]byte("services:\n  - name: web\n    port: 3000\n    domain: probadas.example.com\nbuilds:\n  - name: e2e\n    path: e2e\ntests: {build: e2e}\npreviews: {}\n"))
	if err != nil {
		t.Fatal(err)
	}
	app := &store.App{Name: "probadas", Repo: "o/probadas", DefaultBranch: "main", Spec: *sp}
	if err := p.Store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	// The encargo whose work is on the branch, and another one of the app
	// that says nothing of it (Ruta 294).
	pide := func(link string) store.Encargo {
		t.Helper()
		e, err := p.Store.CreateEncargo(ctx, store.Encargo{Title: "Repartir", App: app.Name, CreatedBy: "ana", Acceptance: store.Frases([]string{"abre", "paga"})})
		if err != nil {
			t.Fatal(err)
		}
		k, err := p.Store.CreateAgentKey(ctx, store.DefaultOrg, link, "h-"+link, store.RoleCollaborator, nil, "ana", time.Now().Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		c, err := p.Store.TakeCargo(ctx, k.ID, "repartir")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Store.TakeEncargo(ctx, e.ID, k.ID, c.ID, link); err != nil {
			t.Fatal(err)
		}
		if e, err = p.Store.DeliverEncargo(ctx, e.ID, k.ID, link, "listo", []string{"https://github.com/o/probadas/tree/" + link}); err != nil {
			t.Fatal(err)
		}
		return e
	}
	suyo, otro := pide("con-pruebas"), pide("otra-rama")
	var pr forja.Change
	pr.Number, pr.State = 3, "open"
	pr.Head.Ref, pr.Base.Ref = "con-pruebas", "main"
	fake.recent = []forja.Change{pr}
	// setup's sweep may have asked for the pull requests before this one was there.
	p.branchPullsCache.mu.Lock()
	delete(p.branchPullsCache.byApp, app.ID)
	p.branchPullsCache.mu.Unlock()
	p.Verify.Rollout = func(context.Context, string, int64) (RolloutState, string, error) { return RolloutHealthy, "", nil }
	var ran spec.Task
	var where string
	done := make(chan struct{})
	p.Verify.RunTask = func(_ context.Context, a *store.App, _ *store.Release, task spec.Task) store.ReleaseTask {
		ran, where = task, a.Name
		defer close(done)
		return store.ReleaseTask{Status: store.TaskSucceeded,
			Log: fmt.Sprintf("@@prueba\texpected\trepartir.spec.js › abre\n@@prueba\tunexpected\trepartir.spec.js › paga\n"+
				"@@prueba\texpected\t[encargo %d.1] abre\n@@prueba\texpected\t[encargo %d.1] abre\n", suyo.ID, otro.ID)}
	}
	images := map[string]string{"web": "registry.example.lan:5000/probadas-web@sha256:1", "build:e2e": "registry.example.lan:5000/probadas-e2e@sha256:2"}
	p.deployPreview(ctx, app, &store.Run{ID: 51, SHA: strings.Repeat("c", 40), Branch: "con-pruebas"}, *sp, images, false, false)
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("the copy's tests did not run")
	}
	if where != "probadas-pr-3" || ran.Image != images["build:e2e"] || ran.Env["BASE_URL"] != "https://probadas-pr-3.example.com" {
		t.Fatalf("ran %s in %s against %s", ran.Image, where, ran.Env["BASE_URL"])
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		fake.mu.Lock()
		said := fake.said[1]
		fake.mu.Unlock()
		if strings.Contains(said, "**Tests:** 3 of 4 passed against this copy.") && strings.Contains(said, "- failed: repartir.spec.js › paga") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the comment says %q", said)
		}
		time.Sleep(100 * time.Millisecond)
	}
	for {
		e, err := p.Store.Encargo(ctx, suyo.ID)
		if err != nil {
			t.Fatal(err)
		}
		if e.Acceptance[0].State == store.FrasePaso && e.Acceptance[0].RunID == 51 && e.Acceptance[1].State == store.FraseNada {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("its phrases %+v", e.Acceptance)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if e, err := p.Store.Encargo(ctx, otro.ID); err != nil || e.Acceptance[0].State != store.FraseNada {
		t.Fatalf("another branch's copy spoke for it: %+v (%v)", e.Acceptance, err)
	}
}

// fakeCopias keeps copies in memory, as a computer's containers would.
type fakeCopias struct {
	mu     sync.Mutex
	copies map[string]copia
	images map[string]map[string]string
}

func (f *fakeCopias) List(_ context.Context, app string) ([]copia, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []copia
	for _, c := range f.copies {
		if app == "" || c.App == app {
			out = append(out, c)
		}
	}
	return out, nil
}

func (f *fakeCopias) Get(_ context.Context, app string, number int) (copia, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.copies[PreviewName(app, number)]
	return c, ok
}

func (f *fakeCopias) PutShort(_ context.Context, a *store.App, _ string, _ spec.Spec, images map[string]string, run *store.Run) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := copia{App: a.Name, Run: run.ID, PushedAt: time.Now()}
	f.copies[c.name()] = c
	f.images[c.name()] = images
	return nil
}

func (f *fakeCopias) Put(_ context.Context, a *store.App, _ string, _ spec.Spec, images map[string]string, run *store.Run, number int, commentID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.copies[PreviewName(a.Name, number)] = copia{App: a.Name, Number: number, PushedAt: time.Now(), CommentID: commentID, Release: run.ID}
	f.images[PreviewName(a.Name, number)] = images
	return nil
}

func (f *fakeCopias) Delete(_ context.Context, c copia) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.copies, c.name())
	return nil
}

func (f *fakeCopias) Sleep(context.Context, copia) error { return nil }

func (f *fakeCopias) Wake(context.Context, *store.App, copia) error { return nil }

func (f *fakeCopias) URL(_ spec.Spec, c copia) string {
	return "http://" + c.name() + ".localhost:8000/"
}

func (f *fakeCopias) TestURL(spec.Spec) string { return "http://web:3000" }

// Where GitHub sends no events (a computer), the sweep makes the copy of a
// pull request opened on a branch that already passed, at the copy's own
// address, and removes it once the pull request closes.
func TestPreviewCatchUp(t *testing.T) {
	p, fake, _, _ := setup(t)
	ctx := context.Background()
	copias := &fakeCopias{copies: map[string]copia{}, images: map[string]map[string]string{}}
	p.Copias = copias
	yaml := "services:\n  - name: web\n    port: 3000\npreviews: {}\n"
	sp, err := spec.Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	app := &store.App{Name: "alcanzadas", Repo: "o/alcanzadas", DefaultBranch: "main", Spec: *sp}
	if err := p.Store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	sha := strings.Repeat("d", 40)
	fake.files[sha] = fstest.MapFS{spec.FileName: {Data: []byte(yaml)}}
	passedRun(t, p, app, sp, sha, "al-dia")
	var pr forja.Change
	pr.Number, pr.State = 4, "open"
	pr.Head.Ref, pr.Base.Ref = "al-dia", "main"
	fake.recent = []forja.Change{pr}
	// setup's Work already sweeps in the background: what it asked GitHub
	// before the pull request existed is kept for branchPullsTTL.
	p.branchPullsCache.mu.Lock()
	delete(p.branchPullsCache.byApp, app.ID)
	p.branchPullsCache.mu.Unlock()

	p.catchUpPreviews(ctx)
	if _, ok := copias.Get(ctx, "alcanzadas", 4); !ok || !strings.HasSuffix(copias.images["alcanzadas-pr-4"]["web"], "@sha256:"+sha[:8]) {
		t.Fatalf("copies after catching up: %+v %v", copias.copies, copias.images)
	}
	for _, c := range fake.checks {
		if c.Name == "preview: alcanzadas" && c.DetailsURL != "http://alcanzadas-pr-4.localhost:8000/" {
			t.Fatalf("the check links to %s", c.DetailsURL)
		}
	}

	fake.recent[0].State = "closed"
	p.branchPullsCache.mu.Lock()
	delete(p.branchPullsCache.byApp, app.ID)
	p.branchPullsCache.mu.Unlock()
	p.sweepPreviews(ctx, time.Now())
	if _, ok := copias.Get(ctx, "alcanzadas", 4); ok {
		t.Fatal("the sweep left the copy of a closed pull request")
	}
}

// With more open pull requests than previews.max, catching up made the
// copy taken out to make room again, which took out another, every sweep
// (goconcalma, Dec 2026). Now one taken out comes back only into a free
// place.
func TestPreviewCatchUpNoCircle(t *testing.T) {
	p, fake, _, _ := setup(t)
	ctx := context.Background()
	copias := &fakeCopias{copies: map[string]copia{}, images: map[string]map[string]string{}}
	p.Copias = copias
	yaml := "services:\n  - name: web\n    port: 3000\npreviews:\n  max: 1\n"
	sp, err := spec.Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	app := &store.App{Name: "vaiven", Repo: "o/vaiven", DefaultBranch: "main", Spec: *sp}
	if err := p.Store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	var prs []forja.Change
	for i, branch := range []string{"una", "otra"} {
		sha := strings.Repeat(string(rune('5'+i)), 40)
		fake.files[sha] = fstest.MapFS{spec.FileName: {Data: []byte(yaml)}}
		passedRun(t, p, app, sp, sha, branch)
		var pr forja.Change
		pr.Number, pr.State = 7+i, "open"
		pr.Head.Ref, pr.Base.Ref = branch, "main"
		prs = append(prs, pr)
	}
	fake.recent = prs
	forget := func() {
		p.branchPullsCache.mu.Lock()
		delete(p.branchPullsCache.byApp, app.ID)
		p.branchPullsCache.mu.Unlock()
	}
	have := func() (bool, bool) {
		_, siete := copias.Get(ctx, "vaiven", 7)
		_, ocho := copias.Get(ctx, "vaiven", 8)
		return siete, ocho
	}

	// The first in line gets the place; the other waits for it.
	forget()
	p.catchUpPreviews(ctx)
	siete, ocho := have()
	if siete == ocho {
		t.Fatalf("one copy under max 1: #7 %v, #8 %v", siete, ocho)
	}
	for i := 0; i < 3; i++ {
		forget()
		p.catchUpPreviews(ctx)
		if s, o := have(); s != siete || o != ocho {
			t.Fatalf("sweep %d moved the copies: #7 %v→%v, #8 %v→%v", i+1, siete, s, ocho, o)
		}
	}

	// The one kept closes: the other comes back into its place.
	kept, back := 7, 8
	if ocho {
		kept, back = 8, 7
	}
	fake.recent[kept-7].State = "closed"
	forget()
	p.sweepPreviews(ctx, time.Now())
	p.catchUpPreviews(ctx)
	if _, ok := copias.Get(ctx, "vaiven", back); !ok {
		t.Fatalf("#%d did not come back into the free place: %+v", back, copias.copies)
	}
}

// passedRun is a push of sha on branch that setup's worker ran and passed;
// its fake build's digest is sha256:<sha[:8]>. Marking a queued run passed
// by hand raced with that worker: when it took the run first, it built the
// step again with its own digest, and the copy had that one (run 1395).
func passedRun(t *testing.T, p *Platform, app *store.App, sp *spec.Spec, sha, branch string) *store.Run {
	t.Helper()
	run := &store.Run{AppID: app.ID, SHA: sha, Branch: branch, Event: "push"}
	if err := p.Store.CreateRun(context.Background(), run, pipeline.Plan(app.Name, p.Config.Registry, *sp)); err != nil {
		t.Fatal(err)
	}
	p.despertar() // queued by hand: ring, as QueueRun does
	if got := waitRun(t, p, run.ID); got.Status != store.RunSucceeded {
		t.Fatalf("run %d: %s %s", run.ID, got.Status, got.Message)
	}
	return run
}
