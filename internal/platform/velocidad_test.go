package platform

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/api/v1alpha1"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
	"github.com/rendimiento-ai/rendimiento/internal/velocidad"
)

const velozYAML = "services:\n  - name: web\n    port: 3000\n    domain: veloz.example.com\n" +
	"  - name: api\n    port: 8000\n    routes: [veloz.example.com/api]\n" +
	"builds:\n  - name: e2e\n    path: e2e\ntests: {build: e2e, url: \"https://veloz.example.com/entrar\"}\npreviews: {max: 2, speed: [/api/precios]}\n"

// After its own tests a pull request's copy is measured, and then the
// default branch in a short copy that goes when it ends; the comment and
// the Caminos tab say both, and nobody is told the branch is slower until
// the default branch was measured enough times.
func TestVelocidadDeUnaCopia(t *testing.T) {
	p, fake, _, kube, _ := setupParado(t) // no sweep: it would make and measure the same copy too
	ctx := context.Background()
	sp, err := spec.Parse([]byte(velozYAML))
	if err != nil {
		t.Fatal(err)
	}
	app := &store.App{Name: "veloz", Repo: "o/veloz", DefaultBranch: "main", Spec: *sp}
	if err := p.Store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	images := map[string]string{"web": "registry.example.lan:5000/veloz-web@sha256:1", "api": "registry.example.lan:5000/veloz-api@sha256:1", "build:e2e": "registry.example.lan:5000/veloz-e2e@sha256:1"}
	mainRun := &store.Run{AppID: app.ID, SHA: strings.Repeat("a", 40), Branch: "main", Event: "push", Deploy: true}
	if err := p.Store.CreateRun(ctx, mainRun, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.Store.FinishRun(ctx, mainRun.ID, store.RunSucceeded, ""); err != nil {
		t.Fatal(err)
	}
	if err := p.Store.CreateRelease(ctx, &store.Release{AppID: app.ID, RunID: &mainRun.ID, SHA: mainRun.SHA, Spec: *sp, Images: images}); err != nil {
		t.Fatal(err)
	}
	var pr forja.Change
	pr.Number, pr.State = 3, "open"
	pr.Head.Ref, pr.Base.Ref = "mas-lenta", "main"
	fake.mu.Lock()
	fake.recent = []forja.Change{pr}
	fake.mu.Unlock()

	short := ShortCopyName("veloz", mainRun.ID)
	var mu sync.Mutex
	var steps []string // what happened, in order
	did := func(s string) {
		mu.Lock()
		defer mu.Unlock()
		if len(steps) == 0 || steps[len(steps)-1] != s {
			steps = append(steps, s)
		}
	}
	p.Verify.Rollout = func(context.Context, string, int64) (RolloutState, string, error) { return RolloutHealthy, "", nil }
	p.Verify.RunTask = func(_ context.Context, a *store.App, _ *store.Release, task spec.Task) store.ReleaseTask {
		// The app gives its tests an address of production's: they get the copy's.
		if u := task.Env["BASE_URL"]; !strings.Contains(u, "veloz-pr-3.example.com") && !strings.Contains(u, "veloz-seco-") {
			t.Errorf("the tests of %s reach %s", a.Name, u)
		}
		did("tests " + a.Name)
		return store.ReleaseTask{Status: store.TaskSucceeded, Log: "@@prueba\texpected\tabre\n"}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		name, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if name != "veloz-pr-3" {
			var cr v1alpha1.App
			if err := kube.Get(ctx, client.ObjectKey{Name: short}, &cr); err != nil {
				t.Errorf("the default branch was measured without its copy: %v", err)
			}
			// It takes no place from a branch's checks en seco.
			all, err := p.copias().List(ctx, app.Name)
			if left := p.sinPrincipal(ctx, app, all); err != nil || len(all) != 2 || len(left) != 1 || left[0].Number != 3 {
				t.Errorf("copies %+v, without the default branch's %+v (%v)", all, left, err)
			}
		}
		did("speed " + name)
	}))
	defer srv.Close()
	p.velocidad.base = func(copySpec spec.Spec, name string) string {
		if len(copySpec.Services) != 1 || copySpec.Services[0].Name != "api" {
			t.Errorf("/api is not measured at its service: %+v", copySpec.Services)
		}
		return srv.URL + "/" + name
	}

	run := &store.Run{AppID: app.ID, SHA: strings.Repeat("c", 40), Branch: "mas-lenta", Event: "push"}
	if err := p.Store.CreateRun(ctx, run, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.Store.FinishRun(ctx, run.ID, store.RunSucceeded, ""); err != nil {
		t.Fatal(err)
	}
	comment := func(want string) {
		t.Helper()
		deadline := time.Now().Add(60 * time.Second)
		for {
			fake.mu.Lock()
			said := fake.said[1]
			fake.mu.Unlock()
			if strings.Contains(said, want) && strings.Contains(said, "**Tests:** 1 of 1 passed") {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("the comment says %q, not %q", said, want)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	p.deployPreview(ctx, app, run, *sp, images, false, false)
	comment("measured 1 of the 5 times needed")
	mu.Lock()
	order := strings.Join(steps, ", ")
	mu.Unlock()
	if want := "tests veloz-pr-3, speed veloz-pr-3, tests " + short + ", speed " + short; order != want {
		t.Errorf("order %q, want %q", order, want)
	}
	deadline := time.Now().Add(10 * time.Second)
	for !gone(ctx, kube, short) {
		if time.Now().After(deadline) {
			t.Fatal("the default branch's copy stayed")
		}
		time.Sleep(50 * time.Millisecond)
	}

	// What was measured is kept. From here the times are made up: a busy
	// machine takes as long on one copy as on the other.
	if got, err := p.Store.VelocidadDe(ctx, app.ID, 3, run.ID); err != nil || len(got) != 1 || got[0].Path != "/api/precios" || got[0].Samples != velocidad.PerPath || got[0].Errors != 0 {
		t.Fatalf("what was measured of the copy: %+v %v", got, err)
	}
	if err := p.Store.SaveVelocidad(ctx, app.ID, 3, run.ID, run.SHA, []velocidad.Medida{{Path: "/api/precios", P50: 60000, P95: 60000, Samples: velocidad.PerPath}}, ""); err != nil {
		t.Fatal(err)
	}

	// Enough measurements: the branch is slower, and nothing else changes.
	for range velocidad.MinMain {
		if err := p.Store.SaveVelocidad(ctx, app.ID, 0, mainRun.ID, mainRun.SHA, []velocidad.Medida{{Path: "/api/precios", P50: 1, P95: 2, Samples: 30}}, ""); err != nil {
			t.Fatal(err)
		}
	}
	v, err := p.CopiasOf(ctx, app)
	if err != nil {
		t.Fatal(err)
	}
	var card *CopiaLive
	for i := range v.Live {
		if v.Live[i].Pull == 3 {
			card = &v.Live[i]
		}
	}
	if card == nil || card.Speed == nil || len(card.Speed.Paths) != 1 || card.Speed.Paths[0].State != velocidad.Lenta || card.Speed.Paths[0].Samples != velocidad.PerPath {
		t.Fatalf("the card %+v, its speed %+v", card, cardSpeed(card))
	}
	if got := speedSection(card.Speed, "main"); !strings.Contains(got, "`/api/precios` is slower") || !strings.Contains(got, "It does not stop merging") {
		t.Errorf("the comment would say %q", got)
	}
	if r, err := p.Store.GetRun(ctx, run.ID); err != nil || r.Status != store.RunSucceeded || r.DryFailed() {
		t.Errorf("the run changed: %+v %v", r, err)
	}
}

// cardSpeed is what a card says of its speed, for a failure's message.
func cardSpeed(c *CopiaLive) any {
	if c == nil || c.Speed == nil {
		return nil
	}
	return *c.Speed
}

// A path goes to the service its ingress sends it to, always inside the
// copy; on a computer nothing is measured.
func TestDestinosDeVelocidad(t *testing.T) {
	sp, err := spec.Parse([]byte(velozYAML))
	if err != nil {
		t.Fatal(err)
	}
	sp.Default()
	p := &Platform{Copias: kubeCopias{}}
	got := p.destinosDe(spec.PreviewOf(*sp, 3), "veloz-pr-3", []string{"/", "/api/precios?pagina=1", "/apis"})
	for i, want := range []string{"http://web.veloz-pr-3.svc.cluster.local", "http://api.veloz-pr-3.svc.cluster.local", "http://web.veloz-pr-3.svc.cluster.local"} {
		if got[i].Base != want || got[i].Host != "veloz-pr-3.example.com" {
			t.Errorf("%s goes to %+v, want %s", got[i].Path, got[i], want)
		}
	}
	p.Copias = &fakeCopias{}
	if got := p.destinosDe(spec.PreviewOf(*sp, 3), "veloz-pr-3", []string{"/"}); got != nil {
		t.Errorf("measured on a computer: %+v", got)
	}
}

// The default branch is not measured again too soon.
func TestPrincipalReciente(t *testing.T) {
	now := time.Now()
	m := func(path string, run int64, ago time.Duration) store.Medicion {
		return store.Medicion{Medida: velocidad.Medida{Path: path, Samples: 30}, RunID: run, At: now.Add(-ago)}
	}
	five := []store.Medicion{m("/", 1, time.Minute), m("/", 1, 2*time.Hour), m("/", 1, 3*time.Hour), m("/", 1, 4*time.Hour), m("/", 1, 5*time.Hour)}
	for name, c := range map[string]struct {
		before []store.Medicion
		paths  []string
		want   bool
	}{
		"never":                    {nil, []string{"/"}, false},
		"enough, and lately":       {five, []string{"/"}, true},
		"enough, long ago":         {five[1:], []string{"/"}, false},
		"too few yet":              {five[:3], []string{"/"}, false},
		"a new path":               {five, []string{"/", "/b"}, false},
		"its copy failed lately":   {[]store.Medicion{m("", 1, time.Minute)}, []string{"/"}, true},
		"there was no room lately": {[]store.Medicion{m("", 0, time.Minute)}, []string{"/"}, false},
	} {
		if got := principalReciente(c.before, c.paths, now); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
