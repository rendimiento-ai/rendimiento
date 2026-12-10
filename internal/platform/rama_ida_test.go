package platform

import (
	"context"
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// A run asked for on a branch that is no longer in the repository (its pull
// request was merged and the branch deleted) says so, not that the app's
// onboarding is missing; a branch that is there without rendimiento.yaml
// still asks for the onboarding.
func TestQueueRunRamaIda(t *testing.T) {
	p, fake, _, _ := setup(t)
	ctx := context.Background()
	sp, err := spec.Parse([]byte("services:\n  - name: web\n    port: 3000\n"))
	if err != nil {
		t.Fatal(err)
	}
	app := &store.App{Name: "rama-ida", Repo: "o/rama-ida", DefaultBranch: "main", Spec: *sp}
	if err := p.Store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	fake.gone = "renovate/pandas-3.x"
	fake.mu.Unlock()
	_, err = p.QueueRun(ctx, app, "renovate/pandas-3.x", "", "agent")
	if err == nil || !strings.Contains(err.Error(), "was not found in the repository") || !strings.Contains(err.Error(), "No commit found") {
		t.Fatalf("a branch that is gone: %v", err)
	}
	if _, err := p.QueueRun(ctx, app, "sin-archivo", "", "manual"); err == nil || !strings.Contains(err.Error(), "merge the onboarding PR first") {
		t.Fatalf("a branch without rendimiento.yaml: %v", err)
	}
}
