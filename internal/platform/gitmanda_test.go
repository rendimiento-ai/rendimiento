package platform

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	appsv1 "k8s.io/api/apps/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/api/v1alpha1"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	gh "github.com/rendimiento-ai/rendimiento/internal/github"
	"github.com/rendimiento-ai/rendimiento/internal/gitops"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

const cfgRepo = "p0dxD/mandada-config"

// configRepo is the fake forja with a configuration repository that keeps
// what is written to it: each commit moves its head.
type configRepo struct {
	*fakeGitHub
	mu     sync.Mutex
	files  map[string][]byte
	head   int
	falla  error // CommitFiles fails with it, when set
	abrios []map[string]string
}

func (c *configRepo) BranchSHA(ctx context.Context, inst int64, repo, branch string) (string, error) {
	if repo != cfgRepo {
		return c.fakeGitHub.BranchSHA(ctx, inst, repo, branch)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return fmt.Sprintf("%040d", c.head), nil
}

func (c *configRepo) FileAt(ctx context.Context, inst int64, repo, path, ref string) ([]byte, error) {
	if repo != cfgRepo {
		return c.fakeGitHub.FileAt(ctx, inst, repo, path, ref)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	b, ok := c.files[path]
	if !ok {
		return nil, &gh.APIError{Status: 404}
	}
	return b, nil
}

func (c *configRepo) CommitFiles(ctx context.Context, inst int64, repo, branch, msg string, files map[string][]byte, remove []string) (string, error) {
	if repo != cfgRepo {
		return c.fakeGitHub.CommitFiles(ctx, inst, repo, branch, msg, files, remove)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.falla != nil {
		return "", c.falla
	}
	for p, b := range files {
		c.files[p] = b
	}
	c.head++
	return fmt.Sprintf("%040d", c.head), nil
}

func (c *configRepo) OpenPR(ctx context.Context, inst int64, repo, base, branch, title, body string, files map[string]string) (*forja.Opened, error) {
	if repo != cfgRepo {
		return c.fakeGitHub.OpenPR(ctx, inst, repo, base, branch, title, body, files)
	}
	c.mu.Lock()
	c.abrios = append(c.abrios, files)
	c.mu.Unlock()
	return &forja.Opened{Number: 5, HTMLURL: "https://github.com/" + cfgRepo + "/pull/5"}, nil
}

// escribir is a person's commit in the configuration repository.
func (c *configRepo) escribir(path string, b []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.files[path] = b
	c.head++
}

func (c *configRepo) leer(path string) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.files[path]
}

// In Git manda mode the configuration repository decides what runs: what
// rendimiento changes is written there first (and nothing changes when it
// cannot be), a version copied to production's folder is promoted, an
// older one is rolled back to, a change of settings in
// base/rendimiento.yaml is released, an invalid file is reported and
// ignored, and replicas changed by hand are reported, saved to git or put
// back (encargo 159).
func TestGitManda(t *testing.T) {
	p, fake, _, kube := setup(t)
	repo := &configRepo{fakeGitHub: fake, files: map[string][]byte{}}
	p.Forja = repo
	ctx := context.Background()
	conPruebas := "services:\n  - name: web\n    domain: mandada.example.com\nenvironments: [pruebas]\n"
	sha := strings.Repeat("a", 40)
	fake.files[sha] = fstest.MapFS{"rendimiento.yaml": {Data: []byte(conPruebas)}}
	fake.files["main"] = fake.files[sha]
	sp, err := spec.Parse([]byte(conPruebas))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Onboard(ctx, OnboardRequest{Installation: 7, Repo: "p0dxD/mandada", DefaultBranch: "main", Name: "mandada", Spec: *sp}, false); err != nil {
		t.Fatal(err)
	}
	app, _ := p.Store.GetApp(ctx, "mandada")
	if err := p.Store.SetAppGitOps(ctx, app.ID, store.GitOpsGit, cfgRepo, "main", "", "ana"); err != nil {
		t.Fatal(err)
	}

	// 1. A push in Git manda: the version is written to git before it runs.
	runs, err := p.HandlePush(ctx, PushEvent{Installation: 7, Repo: "p0dxD/mandada", Branch: "main", SHA: sha})
	if err != nil || len(runs) != 1 {
		t.Fatalf("push: %v %v", runs, err)
	}
	if r := waitRun(t, p, runs[0].ID); r.Status != store.RunSucceeded || r.Message != "deployed #1 to pruebas" {
		t.Fatalf("run = %+v", r)
	}
	_, pruebasFile := gitops.Archivos("", "pruebas")
	baseFile, prodFile := gitops.Archivos("", spec.Production)
	pv := repo.leer(pruebasFile)
	if v, err := gitops.LeerVersion(pv, "mandada"); err != nil || v.Numero != 1 {
		t.Fatalf("pruebas' version.yaml: %v %s", err, pv)
	}
	if !strings.Contains(string(pv), "Git manda") {
		t.Fatalf("pruebas' version.yaml does not say it is Git manda's: %s", pv)
	}
	var env v1alpha1.App
	eventually(t, "pruebas' App object marked for Git manda", func() bool {
		return kube.Get(ctx, client.ObjectKey{Name: "mandada-pruebas"}, &env) == nil && env.Spec.Git
	})

	// 2. Copying pruebas' version.yaml to production's folder promotes #1.
	pl, err := p.PlanGit(ctx, app)
	if err != nil || pl.PorActualizar() != 0 {
		t.Fatalf("plan before any change: %+v %v", pl, err)
	}
	repo.escribir(prodFile, pv)
	pl, err = p.PlanGit(ctx, app)
	if err != nil || pl.PorActualizar() != 1 || pl.Cambios[0].Tipo != CambioPromover || pl.Cambios[0].De != "pruebas" {
		t.Fatalf("preview of a promotion: %+v %v", pl, err)
	}
	if pl, err = p.SyncGit(ctx, app); err != nil || pl.Problemas() != "" {
		t.Fatalf("sync: %+v %v", pl, err)
	}
	rel, err := p.Store.LatestRelease(ctx, app.ID)
	if err != nil || rel.Number != 1 || rel.PromovidaDe != "pruebas" {
		t.Fatalf("production after the promotion from git: %+v %v", rel, err)
	}
	if b := repo.leer(baseFile); !strings.Contains(string(b), "mandada.example.com") {
		t.Fatalf("base/rendimiento.yaml not written: %s", b)
	}
	g, _ := p.Store.AppGitOps(ctx, app.ID)
	head, _ := repo.BranchSHA(ctx, 7, cfgRepo, "main")
	if g.SyncCommit == "" || g.SyncError != "" {
		t.Fatalf("sync not kept: %+v (head %s)", g, head)
	}
	// Once applied, git and what runs are the same.
	if pl, err = p.PlanGit(ctx, app); err != nil || pl.PorActualizar() != 0 {
		t.Fatalf("plan after the sync: %+v %v", pl, err)
	}

	// 3. Settings changed in base/rendimiento.yaml: a new release of the
	// same images with them.
	base, err := spec.Parse(stripHead(repo.leer(baseFile)))
	if err != nil {
		t.Fatal(err)
	}
	base.Services[0].Replicas = 3
	data, _ := gitops.BaseGitManda(*base)
	repo.escribir(baseFile, data)
	if pl, err = p.SyncGit(ctx, app); err != nil || pl.Problemas() != "" || pl.PorActualizar() != 1 || pl.Cambios[0].Tipo != CambioAjustes {
		t.Fatalf("sync of settings: %+v %v", pl, err)
	}
	rel2, _ := p.Store.LatestRelease(ctx, app.ID)
	if rel2.Number != 2 || rel2.Spec.Services[0].Replicas != 3 || rel2.Images["web"] != rel.Images["web"] {
		t.Fatalf("release of the settings: %+v", rel2)
	}
	var prod v1alpha1.App
	eventually(t, "production's App object with 3 replicas, marked for Git manda", func() bool {
		return kube.Get(ctx, client.ObjectKey{Name: "mandada"}, &prod) == nil && prod.Spec.Release == 2 && prod.Spec.Services[0].Replicas == 3 && prod.Spec.Git
	})

	// 4. An invalid file is reported and ignored.
	repo.escribir(pruebasFile, []byte("app: otra\nnumero: 1\n"))
	if pl, err = p.SyncGit(ctx, app); err != nil || !strings.Contains(pl.Problemas(), pruebasFile) {
		t.Fatalf("an invalid file: %+v %v", pl, err)
	}
	if g, _ = p.Store.AppGitOps(ctx, app.ID); !strings.Contains(g.SyncError, pruebasFile) {
		t.Fatalf("the invalid file is not on the app's page: %q", g.SyncError)
	}
	// The timed read does not try the same commit again; a new commit does.
	if !gitMandaAlDia(*g, pl.Commit) {
		t.Fatalf("the timed read would try commit %s again: %+v", pl.Commit, g)
	}
	if gitMandaAlDia(*g, pl.Commit+"0") {
		t.Fatal("the timed read would skip a new commit")
	}
	repo.escribir(pruebasFile, pv)

	// 5. Production's folder back to #1: a rollback, as #3, with #1's
	// images; and in the same sync the settings of base/rendimiento.yaml
	// (3 replicas, which #1 did not have), as #4.
	repo.escribir(prodFile, pv)
	if pl, err = p.SyncGit(ctx, app); err != nil || pl.Problemas() != "" || len(pl.Cambios) != 2 || pl.Cambios[0].Tipo != CambioRegresar || pl.Cambios[1].Tipo != CambioAjustes {
		t.Fatalf("rollback from git: %+v %v", pl, err)
	}
	if rel3, _ := p.Store.GetRelease(ctx, app.ID, 3); rel3 == nil || rel3.RollbackOf == nil || *rel3.RollbackOf != 1 {
		t.Fatalf("release of the rollback: %+v", rel3)
	}
	rel4, _ := p.Store.LatestRelease(ctx, app.ID)
	if rel4.Number != 4 || rel4.Spec.Services[0].Replicas != 3 || rel4.Images["web"] != rel.Images["web"] {
		t.Fatalf("release of the settings after the rollback: %+v", rel4)
	}
	if v, err := gitops.LeerVersion(repo.leer(prodFile), "mandada"); err != nil || v.Numero != 4 {
		t.Fatalf("production's version.yaml after the rollback: %+v %v", v, err)
	}
	if pl, err = p.PlanGit(ctx, app); err != nil || pl.PorActualizar() != 0 || pl.Problemas() != "" {
		t.Fatalf("after the rollback git and what runs differ: %+v %v", pl, err)
	}

	// 6. When git cannot take a change, nothing changes.
	repo.mu.Lock()
	repo.falla = errors.New("the forja is down")
	repo.mu.Unlock()
	if _, err := p.Rollback(ctx, app, 2); err == nil || !strings.Contains(err.Error(), "nothing changed") {
		t.Fatalf("a rollback git cannot take: %v", err)
	}
	if _ = kube.Get(ctx, client.ObjectKey{Name: "mandada"}, &prod); prod.Spec.Release != 4 {
		t.Fatalf("production runs #%d though git could not take the rollback", prod.Spec.Release)
	}
	repo.mu.Lock()
	repo.falla = nil
	repo.mu.Unlock()

	// 7. Replicas changed by hand: reported, saved to git as a pull request,
	// or put back.
	var dep appsv1.Deployment
	webKey := client.ObjectKey{Namespace: "mandada", Name: "web"}
	eventually(t, "production's web deployment with release #4", func() bool {
		return kube.Get(ctx, webKey, &dep) == nil && dep.Spec.Replicas != nil && *dep.Spec.Replicas == 3
	})
	five := int32(5)
	dep.Spec.Replicas = &five
	if err := kube.Update(ctx, &dep, client.FieldOwner("kubectl")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the change by hand reported", func() bool {
		d := p.Desvios(ctx, app)[spec.Production]
		return len(d) == 1 && d[0].Corre == "5" && d[0].Git == "3"
	})
	url, err := p.GuardarEnGit(ctx, app, spec.Production, "ana")
	if err != nil || !strings.Contains(url, "/pull/5") || len(repo.abrios) != 1 {
		t.Fatalf("save to git: %q %v", url, err)
	}
	saved, err := spec.Parse(stripHead([]byte(repo.abrios[0][baseFile])))
	if err != nil || saved.Services[0].Replicas != 5 {
		t.Fatalf("the pull request's base/rendimiento.yaml: %+v %v", saved, err)
	}
	if err := p.Regresar(ctx, app, spec.Production); err != nil {
		t.Fatal(err)
	}
	eventually(t, "back to what git says", func() bool {
		_ = kube.Get(ctx, webKey, &dep)
		return *dep.Spec.Replicas == 3 && len(p.Desvios(ctx, app)[spec.Production]) == 0
	})
}

// stripHead drops a file's comment lines at the top.
func stripHead(b []byte) []byte {
	lines := strings.Split(string(b), "\n")
	for len(lines) > 0 && strings.HasPrefix(lines[0], "#") {
		lines = lines[1:]
	}
	return []byte(strings.Join(lines, "\n"))
}

// TestGitMandaAlDia: the timed read skips a commit it already applied, or
// whose changes already failed, and reads again a new commit and a
// repository it could not reach.
func TestGitMandaAlDia(t *testing.T) {
	const id = int64(987654)
	defer gitMandaFallo.Delete(id)
	g := store.AppGitOps{AppID: id, SyncCommit: "abc"}
	if !gitMandaAlDia(g, "abc") {
		t.Fatal("a commit applied without problems is read again")
	}
	if gitMandaAlDia(g, "def") || gitMandaAlDia(g, "") {
		t.Fatal("a new commit is skipped")
	}
	g.SyncError = "produccion: pre-deploy task db-ready failed"
	if gitMandaAlDia(g, "abc") {
		t.Fatal("a failed read that left no mark is skipped")
	}
	gitMandaFallo.Store(id, "abc")
	if !gitMandaAlDia(g, "abc") {
		t.Fatal("the commit that failed is tried again on every timed read")
	}
	if gitMandaAlDia(g, "def") {
		t.Fatal("a new commit after a failure is skipped")
	}
}
