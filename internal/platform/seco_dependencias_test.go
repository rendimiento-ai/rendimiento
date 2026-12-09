package platform

import (
	"context"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	kfake "k8s.io/client-go/kubernetes/fake"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/render"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
	"github.com/rendimiento-ai/rendimiento/internal/uptime"
)

// secaDepsYAML is an app like stockpulse: previews, a smoke test and its own
// tests, none of them with dryRun.
const secaDepsYAML = "services:\n  - name: api\n    path: api\n    domain: secadeps.example.com\n    health: { path: /api/health }\n" +
	"builds:\n  - name: e2e\n    path: e2e\n" +
	"tasks:\n  - name: humo\n    stage: post-deploy\n    image: curlimages/curl:8.17.0\n    command: curl -fsS http://api/api/health\n" +
	"tests:\n  build: e2e\n" +
	"previews: {max: 2}\n"

// Renovate 3: a dependency update is tested running on a short copy of
// itself before it is merged, though the app declares no checks en seco.
// The copy must come up, be ready and pass a release's checks; then its
// checks run, and those without dryRun only warn. One that does not come
// up, or fails its checks, keeps what its pods showed, and its check asks
// a person (action_required), so Renovate's automerge waits.
func TestEnSecoDependencias(t *testing.T) {
	p, fake, _, kube := setup(t)
	ctx := context.Background()
	sp, err := spec.Parse([]byte(secaDepsYAML))
	if err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	fake.files["main"] = fstest.MapFS{"rendimiento.yaml": {Data: []byte(secaDepsYAML)}}
	fake.mu.Unlock()
	if _, err := p.Onboard(ctx, OnboardRequest{Installation: 7, Repo: "p0dxD/secadeps", DefaultBranch: "main", Name: "secadeps", Spec: *sp}, false); err != nil {
		t.Fatal(err)
	}

	clientset := kfake.NewSimpleClientset()
	p.Clientset = clientset
	var mu sync.Mutex
	var ran []string
	noArranca, enferma, humoFalla := false, false, false
	p.Verify.CopyWindow, p.Verify.Every = 50*time.Millisecond, 10*time.Millisecond
	p.Verify.Rollout = func(_ context.Context, name string, _ int64) (RolloutState, string, error) {
		mu.Lock()
		defer mu.Unlock()
		if !noArranca || !strings.Contains(name, "-seco-") {
			return RolloutHealthy, "", nil
		}
		// The copy's pod, in its crash loop, as Kubernetes shows it.
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "api-1", Namespace: name, Labels: map[string]string{render.LabelApp: name, render.LabelService: "api"}},
			Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{Name: "api", RestartCount: 3,
				State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}}}}}
		_ = clientset.Tracker().Add(pod)
		return RolloutFailed, "api: CrashLoopBackOff", nil
	}
	p.Verify.Check = func(_ context.Context, tg uptime.Target) store.Probe {
		mu.Lock()
		defer mu.Unlock()
		if tg.Kind != uptime.KindInternal {
			t.Errorf("the copy's public address was checked: %+v", tg)
		}
		return store.Probe{AppID: tg.AppID, Service: tg.Service, Kind: tg.Kind, OK: !enferma, Error: "connection refused", At: time.Now()}
	}
	p.Verify.RunTask = func(_ context.Context, a *store.App, _ *store.Release, task spec.Task) store.ReleaseTask {
		mu.Lock()
		ran = append(ran, a.Name+"/"+task.Name)
		bad := humoFalla && task.Name == "humo"
		mu.Unlock()
		end := time.Now()
		if task.Name == spec.TestsTaskName {
			return store.ReleaseTask{Status: store.TaskSucceeded, FinishedAt: &end, Log: "@@prueba\texpected\tsitio.spec.ts › abre\n"}
		}
		if bad {
			return store.ReleaseTask{Status: store.TaskFailed, Message: "exit 1", FinishedAt: &end, Log: "FAIL /stocks: only 0 stocks\n"}
		}
		return store.ReleaseTask{Status: store.TaskSucceeded, Log: "ok\n", FinishedAt: &end}
	}

	push := func(branch, sha string) *store.Run {
		t.Helper()
		fake.mu.Lock()
		fake.files[sha] = fstest.MapFS{"rendimiento.yaml": {Data: []byte(secaDepsYAML)}}
		if fake.changed == nil {
			fake.changed = map[string][]string{}
		}
		fake.changed["main..."+sha] = []string{"api/requirements.txt"}
		fake.mu.Unlock()
		runs, err := p.HandlePush(ctx, PushEvent{Installation: 7, Repo: "p0dxD/secadeps", Branch: branch, SHA: sha})
		if err != nil || len(runs) != 1 {
			t.Fatalf("push to %s: %v %v", branch, runs, err)
		}
		r := waitRun(t, p, runs[0].ID)
		if r.Status != store.RunSucceeded {
			t.Fatalf("run of %s: %s %q", branch, r.Status, r.Message)
		}
		return r
	}
	check := func(r *store.Run) forja.Check {
		t.Helper()
		var c forja.Check
		for deadline := time.Now().Add(testWait); ; time.Sleep(50 * time.Millisecond) {
			fake.mu.Lock()
			c = fake.checks[*r.CheckRun]
			fake.mu.Unlock()
			if c.Status == "completed" || time.Now().After(deadline) {
				return c
			}
		}
	}
	sha := func(c string) string { return strings.Repeat(c, 40) }

	// It comes up, passes its checks and its tests: green, and the copy goes.
	buena := push("renovate/fastapi-0.x", sha("a"))
	c := buena.Dry.Copy
	if c == nil || c.Kind != store.DryCopyShort || !c.Deps || c.Started != store.DryOK || c.Health != store.DryOK || !c.Gone || buena.DryFailed() ||
		len(c.Tasks) != 2 || strings.Join(c.Advisory, ",") != "humo,"+spec.TestsTaskName {
		t.Fatalf("an update that comes up: %+v", c)
	}
	mu.Lock()
	got := strings.Join(ran, " ")
	mu.Unlock()
	if name := ShortCopyName("secadeps", buena.ID); !strings.Contains(got, name+"/humo") || !strings.Contains(got, name+"/"+spec.TestsTaskName) {
		t.Fatalf("the checks ran in %s, not the short copy", got)
	}
	if !gone(ctx, kube, ShortCopyName("secadeps", buena.ID)) {
		t.Fatal("the short copy stayed after its checks")
	}
	if cc := check(buena); cc.Conclusion != "success" {
		t.Fatalf("the check of an update that came up: %+v %+v", cc, cc.Output)
	}

	// The smoke test fails on the copy's empty database: it only warns.
	mu.Lock()
	humoFalla = true
	mu.Unlock()
	aviso := push("renovate/httpx-0.x", sha("b"))
	if aviso.DryFailed() || aviso.Dry.Copy.Started != store.DryOK {
		t.Fatalf("a check without dryRun failed and blocked the update: %+v", aviso.Dry.Copy)
	}
	mu.Lock()
	humoFalla = false
	noArranca = true
	mu.Unlock()

	// It does not come up: what its pod showed is kept, and a person decides.
	caida := push("renovate/opentelemetry", sha("c"))
	c = caida.Dry.Copy
	if !caida.DryFailed() || c.Started != store.DryFailed || c.Health != "" || len(c.Tasks) != 0 || !strings.Contains(c.Note, "CrashLoopBackOff") {
		t.Fatalf("an update that does not come up: %+v", c)
	}
	if c.Evidence == nil || len(c.Evidence.Services) != 1 || len(c.Evidence.Services[0].Pods) != 1 {
		t.Fatalf("what the copy showed: %+v", c.Evidence)
	}
	if cc := check(caida); cc.Conclusion != "action_required" || cc.Output == nil || !strings.Contains(cc.Output.Title, "did not come up on a short copy") {
		t.Fatalf("the check of an update that does not come up: %+v %+v", cc, cc.Output)
	}
	if !gone(ctx, kube, ShortCopyName("secadeps", caida.ID)) {
		t.Fatal("the short copy stayed after it failed")
	}

	// It comes up and fails its checks: the same.
	mu.Lock()
	noArranca, enferma = false, true
	mu.Unlock()
	enfermo := push("renovate/uvicorn-0.x", sha("d"))
	c = enfermo.Dry.Copy
	if !enfermo.DryFailed() || c.Started != store.DryOK || c.Health != store.DryFailed || len(c.Tasks) != 0 {
		t.Fatalf("an update whose copy fails its checks: %+v", c)
	}
	if cc := check(enfermo); cc.Conclusion != "action_required" || !strings.Contains(cc.Output.Title, "failed its health checks") {
		t.Fatalf("the check of an update that fails its checks: %+v %+v", cc, cc.Output)
	}
	mu.Lock()
	enferma = false
	mu.Unlock()

	// A person's branch is not an update: with no dry checks, nothing runs.
	if propia := push("arreglo-api", sha("e")); propia.Dry != nil {
		t.Fatalf("a person's branch ran en seco: %+v", propia.Dry)
	}
}
