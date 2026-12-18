package platform

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	gh "github.com/rendimiento-ai/rendimiento/internal/github"
	"github.com/rendimiento-ai/rendimiento/internal/gitops"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

const ramasRepo = "p0dxD/ramada-config"

// configRamas is the fake forja with a configuration repository of several
// branches: each commit moves its branch's head.
type configRamas struct {
	*fakeGitHub
	mu    sync.Mutex
	ramas map[string]map[string][]byte
	head  int
	pulls [][2]string // base, head
}

func (c *configRamas) BranchSHA(ctx context.Context, inst int64, repo, branch string) (string, error) {
	if repo != ramasRepo {
		return c.fakeGitHub.BranchSHA(ctx, inst, repo, branch)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.ramas[branch]; !ok {
		return "", &gh.APIError{Status: 404}
	}
	return fmt.Sprintf("%s-%038d", branch, c.head)[:40], nil
}

func (c *configRamas) rama(ref string) string {
	if strings.Contains(ref, "-") {
		ref, _, _ = strings.Cut(ref, "-")
	}
	return ref
}

func (c *configRamas) FileAt(ctx context.Context, inst int64, repo, path, ref string) ([]byte, error) {
	if repo != ramasRepo {
		return c.fakeGitHub.FileAt(ctx, inst, repo, path, ref)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	b, ok := c.ramas[c.rama(ref)][path]
	if !ok {
		return nil, &gh.APIError{Status: 404}
	}
	return b, nil
}

func (c *configRamas) Files(ctx context.Context, inst int64, repo, ref string, maxFile int) (map[string][]byte, error) {
	if repo != ramasRepo {
		return c.fakeGitHub.Files(ctx, inst, repo, ref, maxFile)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	files, ok := c.ramas[c.rama(ref)]
	if !ok {
		return nil, &gh.APIError{Status: 404}
	}
	out := map[string][]byte{}
	for p, b := range files {
		out[p] = b
	}
	return out, nil
}

func (c *configRamas) CommitFiles(ctx context.Context, inst int64, repo, branch, msg string, files map[string][]byte, remove []string) (string, error) {
	if repo != ramasRepo {
		return c.fakeGitHub.CommitFiles(ctx, inst, repo, branch, msg, files, remove)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.ramas[branch]; !ok {
		return "", &gh.APIError{Status: 404}
	}
	for p, b := range files {
		c.ramas[branch][p] = b
	}
	c.head++
	return fmt.Sprintf("%040d", c.head), nil
}

func (c *configRamas) CreateBranch(ctx context.Context, inst int64, repo, branch, sha string) error {
	if repo != ramasRepo {
		return c.fakeGitHub.CreateBranch(ctx, inst, repo, branch, sha)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	from := map[string][]byte{}
	for p, b := range c.ramas[c.rama(sha)] {
		from[p] = b
	}
	c.ramas[branch] = from
	return nil
}

func (c *configRamas) CreatePull(ctx context.Context, inst int64, repo, base, branch, title, body string) (int, error) {
	if repo != ramasRepo {
		return c.fakeGitHub.CreatePull(ctx, inst, repo, base, branch, title, body)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pulls = append(c.pulls, [2]string{base, branch})
	return len(c.pulls), nil
}

func (c *configRamas) OpenPR(ctx context.Context, inst int64, repo, base, branch, title, body string, files map[string]string) (*forja.Opened, error) {
	if repo != ramasRepo {
		return c.fakeGitHub.OpenPR(ctx, inst, repo, base, branch, title, body, files)
	}
	return &forja.Opened{Number: 9, HTMLURL: "https://github.com/" + ramasRepo + "/pull/9"}, nil
}

// integrar merges the last pull request from branch to branch.
func (c *configRamas) integrar() {
	c.mu.Lock()
	defer c.mu.Unlock()
	pr := c.pulls[len(c.pulls)-1]
	for p, b := range c.ramas[pr[1]] {
		c.ramas[pr[0]][p] = b
	}
	c.head++
}

// A branch per environment in Git manda (encargo 160): pruebas' version is
// written to its own branch (made from production's), the drift between
// the branches is shown without version.yaml, and the pull request from
// pruebas' branch to production's, merged, promotes the version.
func TestGitMandaRamas(t *testing.T) {
	p, fake, _, _ := setup(t)
	repo := &configRamas{fakeGitHub: fake, ramas: map[string]map[string][]byte{"main": {}}}
	p.Forja = repo
	ctx := context.Background()
	conPruebas := "services:\n  - name: web\n    domain: ramada.example.com\nenvironments: [pruebas]\n"
	sha := strings.Repeat("b", 40)
	fake.files[sha] = fstest.MapFS{"rendimiento.yaml": {Data: []byte(conPruebas)}}
	fake.files["main"] = fake.files[sha]
	sp, err := spec.Parse([]byte(conPruebas))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Onboard(ctx, OnboardRequest{Installation: 7, Repo: "p0dxD/ramada", DefaultBranch: "main", Name: "ramada", Spec: *sp}, false); err != nil {
		t.Fatal(err)
	}
	app, _ := p.Store.GetApp(ctx, "ramada")
	if err := p.Store.SetAppGitOps(ctx, app.ID, store.GitOpsGit, ramasRepo, "main", "", "ana"); err != nil {
		t.Fatal(err)
	}
	if err := p.Store.SetAppGitOpsForma(ctx, app.ID, store.FormaRamas, nil); err != nil {
		t.Fatal(err)
	}

	// 1. A push: pruebas' version goes to the branch pruebas, made from main.
	runs, err := p.HandlePush(ctx, PushEvent{Installation: 7, Repo: "p0dxD/ramada", Branch: "main", SHA: sha})
	if err != nil || len(runs) != 1 {
		t.Fatalf("push: %v %v", runs, err)
	}
	if r := waitRun(t, p, runs[0].ID); r.Status != store.RunSucceeded {
		t.Fatalf("run = %+v", r)
	}
	pv, err := repo.FileAt(ctx, 7, ramasRepo, "version.yaml", "pruebas")
	if err != nil {
		t.Fatalf("pruebas' version.yaml: %v", err)
	}
	if v, err := gitops.LeerVersion(pv, "ramada"); err != nil || v.Numero != 1 {
		t.Fatalf("pruebas' version.yaml: %v %s", err, pv)
	}
	if _, err := repo.FileAt(ctx, 7, ramasRepo, "rendimiento.yaml", "pruebas"); err != nil {
		t.Fatalf("pruebas' rendimiento.yaml: %v", err)
	}
	if pl, err := p.PlanGit(ctx, app); err != nil || pl.PorActualizar() != 0 || len(pl.Invalidos) != 0 {
		t.Fatalf("plan before any change: %+v %v", pl, err)
	}

	// 2. What merging pruebas into main would take along.
	d, err := p.DesvioRamas(ctx, app)
	if err != nil || len(d) != 1 || d[0].RamaDe != "pruebas" || d[0].RamaA != "main" {
		t.Fatalf("drift: %+v %v", d, err)
	}
	for _, a := range d[0].Archivos {
		if a.Archivo == "version.yaml" {
			t.Fatal("version.yaml is not a drift")
		}
	}

	// 3. Promoting is a pull request from branch to branch; merged, it
	// promotes #1 to production.
	sol, err := p.PromoverEnGit(ctx, app, spec.Production, "ana")
	if err != nil || sol.Base != "main" || sol.Rama != "pruebas" || sol.URL == "" {
		t.Fatalf("promote: %+v %v", sol, err)
	}
	repo.integrar()
	if pl, err := p.SyncGit(ctx, app); err != nil || pl.Problemas() != "" || pl.PorActualizar() != 1 {
		t.Fatalf("sync after merging: %+v %v", pl, err)
	}
	rel, err := p.Store.LatestRelease(ctx, app.ID)
	if err != nil || rel.Number != 1 || rel.PromovidaDe != "pruebas" {
		t.Fatalf("production after merging: %+v %v", rel, err)
	}
	if pl, err := p.PlanGit(ctx, app); err != nil || pl.PorActualizar() != 0 {
		t.Fatalf("plan after the sync: %+v %v", pl, err)
	}
	// Now the branches differ in destino.yaml (each its namespace).
	if d, err = p.DesvioRamas(ctx, app); err != nil || len(d) != 1 {
		t.Fatalf("drift after: %+v %v", d, err)
	}
	found := false
	for _, a := range d[0].Archivos {
		found = found || a.Archivo == "destino.yaml"
	}
	if !found {
		t.Fatalf("destino.yaml differs and is not reported: %+v", d[0])
	}
}
