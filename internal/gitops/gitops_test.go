package gitops

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// fakeRepo is a branch in memory.
type fakeRepo struct {
	files   map[string]string
	commits []map[string][]byte
	readErr error
	failErr error
}

func (f *fakeRepo) FileAt(_ context.Context, _ int64, _, path, _ string) ([]byte, error) {
	if f.readErr != nil {
		return nil, f.readErr
	}
	b, ok := f.files[path]
	if !ok {
		return nil, forja.ErrNotFound
	}
	return []byte(b), nil
}

func (f *fakeRepo) CommitFiles(_ context.Context, _ int64, _, _, _ string, files map[string][]byte, _ []string) (string, error) {
	if f.failErr != nil {
		return "", f.failErr
	}
	f.commits = append(f.commits, files)
	for p, b := range files {
		f.files[p] = string(b)
	}
	return "abc1234def", nil
}

func release() *store.Release {
	return &store.Release{
		Number: 77, SHA: "5e2f90b1234567", CreatedAt: time.Date(2026, 12, 9, 14, 0, 0, 0, time.UTC),
		Images:       map[string]string{"web": "registry.example.lan/shop/web@sha256:aaa"},
		Spec:         spec.Spec{Services: []spec.Service{{Name: "web"}}},
		VerifyStatus: store.VerifyPassed,
	}
}

func TestFilesLayout(t *testing.T) {
	files, err := Files("shop", release(), Destino{Tipo: "kubernetes", Namespace: "shop"}, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"README.md", "base/rendimiento.yaml", "ambientes/produccion/version.yaml", "ambientes/produccion/destino.yaml"} {
		if _, ok := files[p]; !ok {
			t.Errorf("missing %s", p)
		}
	}
	v := string(files["ambientes/produccion/version.yaml"])
	for _, want := range []string{"numero: 77", "commit: 5e2f90b1234567", "web: registry.example.lan/shop/web@sha256:aaa", "verificacion: passed"} {
		if !strings.Contains(v, want) {
			t.Errorf("version.yaml lacks %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "regresoA") {
		t.Errorf("a release that is no rollback says regresoA:\n%s", v)
	}
	if !strings.Contains(string(files["ambientes/produccion/destino.yaml"]), "namespace: shop") {
		t.Errorf("destino.yaml: %s", files["ambientes/produccion/destino.yaml"])
	}

	rel := release()
	back := int64(75)
	rel.RollbackOf = &back
	files, _ = Files("shop", rel, Destino{Tipo: "local"}, "apps/shop/")
	if _, ok := files["apps/shop/base/rendimiento.yaml"]; !ok {
		t.Fatalf("folder not applied: %v", keys(files))
	}
	if !strings.Contains(string(files["apps/shop/ambientes/produccion/version.yaml"]), "regresoA: 75") {
		t.Error("a rollback does not say which version it returned to")
	}
}

func keys(m map[string][]byte) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestMirrorWritesOnlyWhatChanged(t *testing.T) {
	ctx := context.Background()
	r := &fakeRepo{files: map[string]string{}}
	files, _ := Files("shop", release(), Destino{Tipo: "kubernetes", Namespace: "shop"}, "")
	sha, err := Mirror(ctx, r, 1, "team/config", "main", Message("shop", release()), files)
	if err != nil || sha == "" {
		t.Fatalf("first write: %q %v", sha, err)
	}
	if len(r.commits[0]) != 4 {
		t.Errorf("first write committed %d files, want 4", len(r.commits[0]))
	}

	// The same version again changes nothing and makes no commit.
	sha, err = Mirror(ctx, r, 1, "team/config", "main", "again", files)
	if err != nil || sha != "" || len(r.commits) != 1 {
		t.Fatalf("same files: sha %q err %v commits %d", sha, err, len(r.commits))
	}

	// A new version changes only version.yaml.
	rel := release()
	rel.Number, rel.SHA = 78, "9c0ffee"
	files, _ = Files("shop", rel, Destino{Tipo: "kubernetes", Namespace: "shop"}, "")
	if _, err := Mirror(ctx, r, 1, "team/config", "main", Message("shop", rel), files); err != nil {
		t.Fatal(err)
	}
	if len(r.commits) != 2 || len(r.commits[1]) != 1 {
		t.Fatalf("new version committed %v", r.commits[len(r.commits)-1])
	}
	if _, ok := r.commits[1]["ambientes/produccion/version.yaml"]; !ok {
		t.Errorf("new version did not write version.yaml")
	}
}

func TestMirrorFails(t *testing.T) {
	ctx := context.Background()
	files, _ := Files("shop", release(), Destino{Tipo: "ninguno"}, "")
	r := &fakeRepo{files: map[string]string{}, failErr: errors.New("403 resource not accessible")}
	if _, err := Mirror(ctx, r, 1, "team/config", "main", "m", files); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("commit failure: %v", err)
	}
	r = &fakeRepo{files: map[string]string{}, readErr: errors.New("timeout")}
	if _, err := Mirror(ctx, r, 1, "team/config", "main", "m", files); err == nil || !strings.Contains(err.Error(), "timeout") {
		t.Fatalf("read failure: %v", err)
	}
}

func TestMessage(t *testing.T) {
	if got := Message("shop", release()); got != "shop #77 en produccion (5e2f90b)" {
		t.Errorf("message %q", got)
	}
}

func TestClean(t *testing.T) {
	mode, repo, branch, folder, err := Clean("team/shop", "espejo", " team/config.git ", "", "/apps/shop/")
	if err != nil || mode != "espejo" || repo != "team/config" || branch != "main" || folder != "apps/shop" {
		t.Fatalf("clean: %q %q %q %q %v", mode, repo, branch, folder, err)
	}
	if mode, _, _, _, err := Clean("team/shop", "git", "team/config", "", ""); err != nil || mode != "git" {
		t.Errorf("git: %q %v", mode, err)
	}
	if _, _, _, _, err := Clean("team/shop", "apagado", "", "", ""); err != nil {
		t.Errorf("apagado without a repository: %v", err)
	}
	for _, c := range []struct {
		mode, repo, branch, folder string
		want                       error
	}{
		{"sincronizar", "team/config", "", "", ErrMode},
		{"git", "", "", "", ErrRepoRequired},
		{"espejo", "", "", "", ErrRepoRequired},
		{"espejo", "config", "", "", ErrRepo},
		{"espejo", "team/../x", "", "", ErrRepo},
		{"espejo", "Team/Shop", "", "", ErrOwnRepo},
		{"espejo", "team/config", "a..b", "", ErrBranch},
		{"espejo", "team/config", "", "apps/../etc", ErrFolder},
		{"espejo", "team/config", "", "a b", ErrFolder},
	} {
		if _, _, _, _, err := Clean("team/shop", c.mode, c.repo, c.branch, c.folder); !errors.Is(err, c.want) {
			t.Errorf("%+v: got %v", c, err)
		}
	}
	// A GitLab or Forgejo repository starts with its address.
	if _, repo, _, _, err := Clean("git.example.com/team/shop", "espejo", "git.example.com/team/config", "", ""); err != nil || repo != "git.example.com/team/config" {
		t.Errorf("forja address: %q %v", repo, err)
	}
}

// A README the repository has is the team's: Espejo keeps it, and writes
// its own only where there is none.
func TestMirrorKeepsTheirReadme(t *testing.T) {
	ctx := context.Background()
	files, _ := Files("shop", release(), Destino{Tipo: "local"}, "apps/shop")
	r := &fakeRepo{files: map[string]string{"apps/shop/README.md": "# Nuestra configuración\n"}}
	if _, err := Mirror(ctx, r, 1, "team/config", "main", "m", files); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.commits[0]["apps/shop/README.md"]; ok || r.files["apps/shop/README.md"] != "# Nuestra configuración\n" {
		t.Errorf("their README was replaced: %q", r.files["apps/shop/README.md"])
	}
	if len(r.commits[0]) != 3 {
		t.Errorf("committed %d files, want the other 3", len(r.commits[0]))
	}

	r = &fakeRepo{files: map[string]string{}}
	if _, err := Mirror(ctx, r, 1, "team/config", "main", "m", files); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.files["apps/shop/README.md"], "modo Espejo") {
		t.Errorf("no README written where there was none: %q", r.files["apps/shop/README.md"])
	}
}

// A version reaching an environment before production writes only that
// environment's two files (base stays production's), and a promoted one
// says where it came from (encargo 158).
func TestEnvironmentFiles(t *testing.T) {
	v := &store.EnvironmentVersion{Ambiente: "pruebas", Number: 78, SHA: "abc1234def", Images: map[string]string{"web": "r/web@sha256:1"},
		CreatedAt: time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)}
	files, err := EnvironmentFiles("tienda", v, Destino{Tipo: "kubernetes", Namespace: "tienda-pruebas"}, "tienda")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || !strings.Contains(string(files["tienda/ambientes/pruebas/version.yaml"]), "numero: 78") ||
		!strings.Contains(string(files["tienda/ambientes/pruebas/destino.yaml"]), "namespace: tienda-pruebas") {
		t.Fatalf("files: %v", files)
	}
	if m := EnvironmentMessage("tienda", v); m != "tienda #78 en pruebas (abc1234)" {
		t.Fatalf("message %q", m)
	}
	rel := &store.Release{Number: 78, SHA: "abc1234def", PromovidaDe: "pruebas", Images: v.Images}
	prod, err := Files("tienda", rel, Destino{Tipo: "kubernetes", Namespace: "tienda"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(prod["ambientes/produccion/version.yaml"]), "promovidaDe: pruebas") {
		t.Fatalf("production's version.yaml: %s", prod["ambientes/produccion/version.yaml"])
	}
	if m := Message("tienda", rel); m != "tienda: #78 promovida de pruebas a produccion (abc1234)" {
		t.Fatalf("message %q", m)
	}
}
