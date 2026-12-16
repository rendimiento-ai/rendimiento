package platform

import (
	"context"
	"sort"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// aprobadas are the pull requests the fake forja calls approved, by number.
var aprobadas = struct {
	sync.Mutex
	n map[int]bool
}{n: map[int]bool{}}

func (f *fakeGitHub) Aprobada(_ context.Context, _ int64, _ string, number int, _ string) (bool, error) {
	aprobadas.Lock()
	defer aprobadas.Unlock()
	return aprobadas.n[number], nil
}

// A branch climbs its rungs (decision 306): a push with no pull request
// runs only the steps of «Cada envío»; opening the pull request runs, on
// the same commit and in the same run, those of «En revisión»; approving it
// those of «Lista para integrar». The default branch does not repeat what
// passed in «Lista», unless its mode is always.
func TestPeldanos(t *testing.T) {
	p, fake, exec, _ := setup(t)
	ctx := context.Background()
	yaml := `services:
  - name: web
    path: web
    test: {image: node:20, command: npm test, from: review}
tasks:
  - name: lint
    image: node:20
    command: npm run lint
    from: push
  - name: e2e
    image: node:20
    command: npm run e2e
    after: [web]
    from: ready
    mode: always
  - name: avisa
    image: alpine:3
    command: echo hola
`
	sha := func(c byte) string { return strings.Repeat(string(c), 40) }
	tree := fstest.MapFS{"rendimiento.yaml": {Data: []byte(yaml)}}
	fake.files[sha('d')] = tree
	fake.files[sha('e')] = tree
	fake.files["main"] = tree
	fake.mu.Lock()
	fake.changed = map[string][]string{sha('d') + "..." + sha('e'): {}, sha('e') + "..." + sha('d'): {}}
	fake.mu.Unlock()
	sp, err := spec.Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	const repo = "p0dxD/peldanos"
	if _, err := p.Onboard(ctx, OnboardRequest{Installation: 7, Repo: repo, DefaultBranch: "main", Name: "peldanos", Spec: *sp}, false); err != nil {
		t.Fatal(err)
	}
	ran := func() string {
		exec.mu.Lock()
		defer exec.mu.Unlock()
		r := append([]string(nil), exec.ran...)
		sort.Strings(r)
		exec.ran = nil
		return strings.Join(r, ",")
	}
	status := func(r *store.Run) map[string]string {
		out := map[string]string{}
		for _, st := range r.Steps {
			out[st.ID] = st.Status
		}
		return out
	}

	// 1. A push with no pull request: «Cada envío».
	runs, err := p.HandlePush(ctx, PushEvent{Installation: 7, Repo: repo, Branch: "sube", SHA: sha('d')})
	if err != nil || len(runs) != 1 {
		t.Fatalf("push: %v %v", runs, err)
	}
	r := waitRun(t, p, runs[0].ID)
	if got := ran(); got != "lint:task,web:build" {
		t.Fatalf("«Cada envío» ran %s", got)
	}
	st := status(r)
	if r.Status != store.RunSucceeded || r.Peldano != spec.RungPush || st["web:test"] != "waiting" || st["e2e:task"] != "waiting" || st["avisa:task"] != "waiting" {
		t.Fatalf("after the push: %s %d %v %q", r.Status, r.Peldano, st, r.Message)
	}
	if !strings.Contains(r.Message, "waiting for «In review»") {
		t.Fatalf("message %q", r.Message)
	}
	fake.mu.Lock()
	var check forja.Check
	for _, c := range fake.checks {
		if c.HeadSHA == sha('d') {
			check = c
		}
	}
	fake.mu.Unlock()
	if check.Conclusion != "action_required" {
		t.Fatalf("a run with steps waiting is not green: %+v", check)
	}

	// 2. The pull request opens: «En revisión», the same run.
	pr := forja.Change{Number: 41, State: "open"}
	pr.Head.Ref, pr.Head.SHA, pr.Base.Ref = "sube", sha('d'), "main"
	fake.mu.Lock()
	fake.recent = []forja.Change{pr}
	fake.mu.Unlock()
	p.SubirRama(ctx, repo, "sube", "")
	r = waitRun(t, p, r.ID)
	if got := ran(); got != "web:test" {
		t.Fatalf("«En revisión» ran %s", got)
	}
	st = status(r)
	if r.Peldano != spec.RungReview || st["lint:task"] != "succeeded" || st["web:build"] != "succeeded" || st["e2e:task"] != "waiting" {
		t.Fatalf("after the pull request: %d %v %q", r.Peldano, st, r.Message)
	}

	// 3. Approved: «Lista para integrar».
	aprobadas.Lock()
	aprobadas.n[41] = true
	aprobadas.Unlock()
	p.SubirRama(ctx, repo, "sube", "")
	r = waitRun(t, p, r.ID)
	if got := ran(); got != "e2e:task" {
		t.Fatalf("«Lista» ran %s", got)
	}
	st = status(r)
	if r.Status != store.RunSucceeded || r.Peldano != spec.RungReady || st["avisa:task"] != "waiting" || strings.Contains(r.Message, "waiting for") {
		t.Fatalf("after the approval: %s %d %v %q", r.Status, r.Peldano, st, r.Message)
	}
	// Climbing again changes nothing: nothing waits below «Principal».
	p.SubirRama(ctx, repo, "sube", "")
	if again, _ := p.Store.GetRun(ctx, r.ID); again.Status != store.RunSucceeded {
		t.Fatalf("a run with nothing left to climb went back: %s", again.Status)
	}

	// 4. Merged with the same files: «Principal» builds, runs what waited
	// for it and e2e (mode: always); the rest passed in «Lista».
	runs, err = p.HandlePush(ctx, PushEvent{Installation: 7, Repo: repo, Branch: "main", SHA: sha('e')})
	if err != nil || len(runs) != 1 {
		t.Fatalf("push to main: %v %v", runs, err)
	}
	r = waitRun(t, p, runs[0].ID)
	if got := ran(); got != "avisa:task,e2e:task,web:build" {
		t.Fatalf("«Principal» ran %s", got)
	}
	if r.Peldano != spec.RungMain || status(r)["web:test"] != "skipped" {
		t.Fatalf("main: %d %v", r.Peldano, status(r))
	}
}

// Only steps that passed in the earlier run are skipped on the default
// branch: one that waited there, or whose mode is always, runs again.
func TestProbadoAntesPorPaso(t *testing.T) {
	steps := []pipeline.Step{
		{ID: "web:test", Kind: pipeline.KindTest},
		{ID: "web:build", Kind: pipeline.KindBuild},
		{ID: "lint:task", Kind: pipeline.KindTask},
		{ID: "e2e:task", Kind: pipeline.KindTask, Modo: spec.ModeAlways},
		{ID: "avisa:task", Kind: pipeline.KindTask},
	}
	before := &store.Run{ID: 9, Branch: "rama", Steps: []store.Step{
		{ID: "web:test", Status: "succeeded"}, {ID: "web:build", Status: "succeeded"},
		{ID: "lint:task", Status: "succeeded"}, {ID: "e2e:task", Status: "succeeded"}, {ID: "avisa:task", Status: "waiting"},
	}}
	skip := probadoAntes(steps, before)
	var ids []string
	for id := range skip {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if got := strings.Join(ids, ","); got != "lint:task,web:test" {
		t.Fatalf("skipped %s", got)
	}
}

// What waits below «Principal» says the lowest rung; «Principal» alone is
// no reason to hold a branch.
func TestEsperanAntesDeMain(t *testing.T) {
	if low, ids := esperanAntesDeMain([]pipeline.Step{{ID: "avisa:task", Desde: spec.RungMain}}); low != 0 || ids != nil {
		t.Fatalf("main alone: %d %v", low, ids)
	}
	low, ids := esperanAntesDeMain([]pipeline.Step{{ID: "e2e:task", Desde: spec.RungReady}, {ID: "web:test", Desde: spec.RungReview}, {ID: "avisa:task", Desde: spec.RungMain}})
	if low != spec.RungReview || strings.Join(ids, ",") != "e2e:task,web:test" {
		t.Fatalf("%d %v", low, ids)
	}
	if !esperaBuild([]pipeline.Step{{ID: "web:build", Kind: pipeline.KindBuild}}) || esperaBuild([]pipeline.Step{{ID: "e2e:task", Kind: pipeline.KindTask}}) {
		t.Fatal("esperaBuild")
	}
}
