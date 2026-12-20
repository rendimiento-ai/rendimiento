package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// How many candidates an app's integration queue tests at once is an
// administrator's setting, from 1 to 5; one that does not say it keeps it
// (encargo 184).
func TestColaIntegraCuantasALaVez(t *testing.T) {
	e := newEnv(t, false)
	ctx := context.Background()
	app := &store.App{Name: "cola-ajuste", Repo: "o/cola-ajuste", DefaultBranch: "main"}
	if err := e.store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := e.store.SetMember(ctx, store.DefaultOrg, "colabora-cola", store.MemberCollaborator, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	admin, colabora := e.session(t, "p0dxD"), e.session(t, "colabora-cola")
	const path = "/api/apps/cola-ajuste/integration-queue"
	size := func() int {
		a, err := e.store.GetAppByID(ctx, app.ID)
		if err != nil {
			t.Fatal(err)
		}
		return a.IntegrationQueueSize
	}
	if size() != 3 {
		t.Fatalf("%d at once by default", size())
	}
	if r, body := e.do(t, "PUT", path, `{"on":false,"size":2}`, admin, nil); r.StatusCode != http.StatusNoContent || size() != 2 {
		t.Fatalf("set 2: %d %s, kept %d", r.StatusCode, body, size())
	}
	if r, body := e.do(t, "PUT", path, `{"on":false,"size":6}`, admin, nil); r.StatusCode != http.StatusBadRequest || !strings.Contains(body, "from 1 to 5") {
		t.Fatalf("set 6: %d %s", r.StatusCode, body)
	}
	if r, _ := e.do(t, "PUT", path, `{"on":false}`, admin, nil); r.StatusCode != http.StatusNoContent || size() != 2 {
		t.Fatalf("without a size: %d, kept %d", r.StatusCode, size())
	}
	if r, _ := e.do(t, "PUT", path, `{"on":false,"size":4}`, colabora, nil); r.StatusCode != http.StatusForbidden || size() != 2 {
		t.Fatalf("a collaborator set it: %d, %d", r.StatusCode, size())
	}
}
