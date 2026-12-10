package platform

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// reglaRepos keeps what each branch committed.
type reglaRepos struct {
	*fakeGitHub
	branches []string
	files    map[string]map[string][]byte // branch → path → content
}

func (r *reglaRepos) CreateBranch(_ context.Context, _ int64, _, branch, _ string) error {
	r.branches = append(r.branches, branch)
	return nil
}

func (r *reglaRepos) CommitFiles(_ context.Context, _ int64, _, branch, _ string, files map[string][]byte, _ []string) (string, error) {
	r.files[branch] = files
	return strings.Repeat("e", 40), nil
}

// Holding a dependency back opens a branch whose renovate.json has its
// rule beside the app's own; a second hold on it is refused, a bad one
// is not kept, and lifting it opens the branch that takes the rule out
// (none when the rule never reached the default branch).
func TestRetener(t *testing.T) {
	p, fake, _, _ := setup(t)
	ctx := context.Background()
	app := &store.App{Name: "retiene-pandas", Repo: "p0dxD/retiene-pandas", DefaultBranch: "main"}
	if err := p.Store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	fake.files["main"] = fstest.MapFS{"renovate.json": {Data: []byte(`{"extends": ["config:recommended"], "packageRules": [{"matchPackageNames": ["react"], "allowedVersions": "<19"}]}`)}}
	fake.mu.Unlock()
	rec := &reglaRepos{fakeGitHub: fake, files: map[string]map[string][]byte{}}
	p.Forja = rec

	bad := store.Retencion{Dependencia: "pandas", Permitidas: "<3", Decision: "quizá", Razon: "x", Quien: "Claude"}
	if _, err := p.Retener(ctx, app, bad); !errors.As(err, new(RetencionInvalida)) {
		t.Fatalf("a bad decision: %v", err)
	}
	past := time.Now().AddDate(0, 0, -1)
	bad.Decision, bad.Revisar, bad.RevisarFecha = store.RetencionEsperar, store.RevisarFecha, &past
	if _, err := p.Retener(ctx, app, bad); !errors.As(err, new(RetencionInvalida)) {
		t.Fatalf("a date in the past: %v", err)
	}

	done, err := p.Retener(ctx, app, store.Retencion{Dependencia: " pandas ", Permitidas: "<3", Retenida: "3.0.0", Decision: store.RetencionEsperar,
		Razon: "pandas 3 quita DataFrame.append, que usa la app", Quien: "Claude"})
	if err != nil {
		t.Fatal(err)
	}
	branch := "retencion/" + retID(done.ID) + "-pandas"
	if done.Rama != branch || !strings.Contains(done.Enlace, branch) || done.Nota != "" {
		t.Fatalf("held %+v", done)
	}
	rule := string(rec.files[branch]["renovate.json"])
	if !strings.Contains(rule, `"allowedVersions": "<3"`) || !strings.Contains(rule, `"<19"`) || !strings.Contains(rule, "rendimiento: retención #"+retID(done.ID)) {
		t.Fatalf("renovate.json on %s:\n%s", branch, rule)
	}
	if kept, _ := p.Store.RetencionPorID(ctx, done.ID); kept.Rama != branch || kept.Dependencia != "pandas" {
		t.Fatalf("kept %+v", kept)
	}
	if _, err := p.Retener(ctx, app, store.Retencion{Dependencia: "pandas", Permitidas: "<4", Decision: store.RetencionNoTomar, Razon: "x", Quien: "y"}); !errors.Is(err, store.ErrRetencionViva) {
		t.Fatalf("a second hold: %v", err)
	}

	// The rule never reached main: lifting it opens no branch, and says to
	// close the one that would have added it.
	lifted, err := p.LevantarRetencion(ctx, app, done.ID, "p0dxD", "pandas 3.0.1 regresa append")
	if err != nil || lifted.Viva() || lifted.RamaLevantar != "" || !strings.Contains(lifted.Nota, branch) {
		t.Fatalf("lifted before merging %+v, %v", lifted, err)
	}

	// Merged, then lifted: the branch takes it out and leaves the app's rule.
	again, err := p.Retener(ctx, app, store.Retencion{Dependencia: "pandas", Permitidas: "<3.1", Decision: store.RetencionEsperar, Razon: "otra", Quien: "y"})
	if err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	fake.files["main"] = fstest.MapFS{"renovate.json": {Data: rec.files[again.Rama]["renovate.json"]}}
	fake.mu.Unlock()
	lifted, err = p.LevantarRetencion(ctx, app, again.ID, "p0dxD", "ya no aplica")
	if err != nil || lifted.RamaLevantar != "retencion/levantar-"+retID(again.ID)+"-pandas" {
		t.Fatalf("lifted %+v, %v", lifted, err)
	}
	out := string(rec.files[lifted.RamaLevantar]["renovate.json"])
	if strings.Contains(out, "pandas") || !strings.Contains(out, `"<19"`) {
		t.Fatalf("renovate.json after lifting:\n%s", out)
	}
	if _, err := p.LevantarRetencion(ctx, app, again.ID, "p0dxD", "otra vez"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("lifting twice: %v", err)
	}
}

func retID(n int64) string { return strconv.FormatInt(n, 10) }

func TestRamaRetencion(t *testing.T) {
	for dep, want := range map[string]string{"pandas": "retencion/9-pandas", "@types/node": "retencion/9-types-node",
		"golang.org/x/net": "retencion/9-golang.org-x-net", "org.springframework.boot:spring-boot-starter-parent": "retencion/9-org.springframework.boot-spring-boot-sta"} {
		if got := ramaRetencion(store.Retencion{ID: 9, Dependencia: dep}, false); got != want {
			t.Errorf("%s: %s, want %s", dep, got, want)
		}
	}
}
