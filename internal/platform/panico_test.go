package platform

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// A panic in a run (in a step's executor, or in the platform's own work
// around the steps) fails that run, and the one worker goes on to the next.
func TestPanicoNoTumbaElWorker(t *testing.T) {
	p, fake, exec, _ := setup(t) // one worker: p.Workers is 0
	ctx := context.Background()
	yaml := "tasks:\n  - name: prueba\n    image: node:20\n    command: npm test\n    when: always\n"
	sp, err := spec.Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	fake.files["main"] = fstest.MapFS{"rendimiento.yaml": {Data: []byte(yaml)}}
	fake.mu.Unlock()
	if _, err := p.Onboard(ctx, OnboardRequest{Installation: 7, Repo: "p0dxD/panico", DefaultBranch: "main", Name: "panico", Spec: *sp}, false); err != nil {
		t.Fatal(err)
	}
	push := func(sha string) *store.Run {
		t.Helper()
		runs, err := p.HandlePush(ctx, PushEvent{Installation: 7, Repo: "p0dxD/panico", Branch: "main", SHA: sha})
		if err != nil || len(runs) != 1 {
			t.Fatalf("push %s: %v %v", sha[:4], runs, err)
		}
		return waitRun(t, p, runs[0].ID)
	}

	// The platform's work around the steps panics (the forge's client).
	uno := strings.Repeat("1", 40)
	fake.mu.Lock()
	fake.panico = uno
	fake.mu.Unlock()
	if r := push(uno); r.Status != store.RunFailed || !strings.Contains(r.Message, "the platform failed while running it: the forge client broke") {
		t.Fatalf("the run that panicked: %s %q", r.Status, r.Message)
	}

	// A step's executor panics.
	dos := strings.Repeat("2", 40)
	exec.mu.Lock()
	exec.panico = map[string]bool{"prueba:task": true}
	exec.mu.Unlock()
	r := push(dos)
	if r.Status != store.RunFailed || !strings.Contains(r.Message, "prueba:task failed") {
		t.Fatalf("the run whose step panicked: %s %q", r.Status, r.Message)
	}
	if log, _, _ := p.Store.StepLog(ctx, r.ID, "prueba:task"); !strings.Contains(log, "the step panicked: the executor broke") || !strings.Contains(log, "goroutine") {
		t.Fatalf("the step's log has no stack: %q", log)
	}

	// The worker is still there: the next run passes.
	exec.mu.Lock()
	exec.panico = nil
	exec.mu.Unlock()
	if r := push(strings.Repeat("3", 40)); r.Status != store.RunSucceeded {
		t.Fatalf("the run after the panics: %s %q", r.Status, r.Message)
	}
}
