package platform

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// A secret in the code stops the deploy, and its message says why; a
// person lets it through, saying why, and the same run is deployed. A key
// in a test file that says example does not stop a branch; a real-looking
// one in a branch does (encargo 167).
func TestRevisionDetieneDespliegue(t *testing.T) {
	p, fake, _, _ := setup(t)
	ctx := context.Background()
	yaml := "services:\n  - name: web\n    domain: segura.example.com\n"
	token := "ghp_" + strings.Repeat("aB3dE5", 6)
	sha := func(c byte) string { return strings.Repeat(string(c), 40) }
	main := fstest.MapFS{
		"rendimiento.yaml": {Data: []byte(yaml)},
		"config.py":        {Data: []byte("GITHUB_TOKEN = \"" + token + "\"\n")},
	}
	fake.files["main"] = main
	fake.files[sha('a')] = main
	fake.files[sha('b')] = fstest.MapFS{
		"rendimiento.yaml": {Data: []byte(yaml)},
		"tests/test_s3.py": {Data: []byte("KEY = \"AKIA" + "ABCDEFGHIJKLMNOP\"  # example key\n")},
	}
	fake.files[sha('c')] = fstest.MapFS{
		"rendimiento.yaml": {Data: []byte(yaml)},
		"app/s3.py":        {Data: []byte("KEY = \"AKIA" + "QWERTYUIOPASDFGH\"\n")},
	}
	sp, _ := spec.Parse([]byte(yaml))
	if _, err := p.Onboard(ctx, OnboardRequest{Installation: 7, Repo: "p0dxD/segura", DefaultBranch: "main", Name: "segura", Spec: *sp}, false); err != nil {
		t.Fatal(err)
	}
	app, _ := p.Store.GetApp(ctx, "segura")
	push := func(branch string, c byte) *store.Run {
		t.Helper()
		runs, err := p.HandlePush(ctx, PushEvent{Installation: 7, Repo: "p0dxD/segura", Branch: branch, SHA: sha(c)})
		if err != nil || len(runs) != 1 {
			t.Fatalf("push: %v %v", runs, err)
		}
		return waitRun(t, p, runs[0].ID)
	}

	stopped := push("main", 'a')
	if stopped.Status != store.RunFailed || !strings.Contains(stopped.Message, "not deployed: the security review stops it") || !strings.Contains(stopped.Message, "config.py:1") {
		t.Fatalf("the run with a secret: %s %q", stopped.Status, stopped.Message)
	}
	if strings.Contains(stopped.Message, "aB3dE5") {
		t.Fatalf("the secret is shown: %q", stopped.Message)
	}
	if _, err := p.Store.LatestRelease(ctx, app.ID); err == nil {
		t.Fatal("released with a secret in the code")
	}
	rev, err := p.Store.RevisionDe(ctx, stopped.ID)
	if err != nil || !rev.Detenida || len(rev.Detienen()) != 1 {
		t.Fatalf("its review %+v, %v", rev, err)
	}
	if det, _ := p.Store.AppsDetenidas(ctx, app.OrgID); len(det) != 1 || det[0].App != "segura" {
		t.Fatalf("the bell's %+v", det)
	}

	if _, _, err := p.DejarPasarSeguridad(ctx, app, stopped.ID, nil, " ", "ana"); err == nil {
		t.Fatal("a pass without why")
	}
	pases, again, err := p.DejarPasarSeguridad(ctx, app, stopped.ID, nil, "es un token de una cuenta de pruebas, ya revocado", "ana")
	if err != nil || len(pases) != 1 || pases[0].Por != "ana" || again == nil || again.ID != stopped.ID {
		t.Fatalf("the pass %+v, run %+v, %v", pases, again, err)
	}
	if r := waitRun(t, p, stopped.ID); r.Status != store.RunSucceeded || r.Message != "released #1" {
		t.Fatalf("after the pass: %s %q", r.Status, r.Message)
	}
	if rev, _ := p.Store.RevisionDe(ctx, stopped.ID); rev == nil || rev.Detenida || len(rev.Hallazgos) == 0 || rev.Hallazgos[0].Pase == nil {
		t.Fatalf("the review after the pass %+v", rev)
	}

	if r := push("prueba", 'b'); r.Status != store.RunSucceeded {
		t.Fatalf("an example key in a test file stopped the branch: %q", r.Message)
	}
	if r := push("llave", 'c'); r.Status != store.RunFailed || !strings.Contains(r.Message, "the security review stops it") || strings.Contains(r.Message, "not deployed") {
		t.Fatalf("a key in a branch: %s %q", r.Status, r.Message)
	}
}
