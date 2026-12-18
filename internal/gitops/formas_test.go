package gitops

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// forjaFalsa is a forja in memory: repositories, their branches and files,
// and the pull requests opened in them.
type forjaFalsa struct {
	repos map[string]map[string]map[string]string // repo → branch → path → content
	n     int
	prs   []prFalsa
}

type prFalsa struct {
	repo, base, branch string
	files              map[string]string // nil: from branch to branch
}

func nuevaForja() *forjaFalsa {
	return &forjaFalsa{repos: map[string]map[string]map[string]string{}}
}

func (f *forjaFalsa) rama(repo, branch string) map[string]string {
	if f.repos[repo] == nil {
		f.repos[repo] = map[string]map[string]string{}
	}
	if f.repos[repo][branch] == nil {
		f.repos[repo][branch] = map[string]string{}
	}
	return f.repos[repo][branch]
}

// cabezaDe is a branch's "commit": its content, so it changes when any file
// does.
func cabezaDe(files map[string]string) string {
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	h := 0
	for _, p := range paths {
		for _, c := range p + files[p] {
			h = h*31 + int(c)
		}
	}
	return fmt.Sprintf("%x", uint32(h))
}

func (f *forjaFalsa) BranchSHA(_ context.Context, _ int64, repo, branch string) (string, error) {
	files, ok := f.repos[repo][branch]
	if !ok {
		return "", forja.ErrNotFound
	}
	return branch + "@" + cabezaDe(files), nil
}

func (f *forjaFalsa) FileAt(_ context.Context, _ int64, repo, path, ref string) ([]byte, error) {
	branch, _, _ := strings.Cut(ref, "@")
	b, ok := f.repos[repo][branch][path]
	if !ok {
		return nil, forja.ErrNotFound
	}
	return []byte(b), nil
}

func (f *forjaFalsa) CommitFiles(_ context.Context, _ int64, repo, branch, _ string, files map[string][]byte, _ []string) (string, error) {
	r := f.rama(repo, branch)
	for p, b := range files {
		r[p] = string(b)
	}
	return "c0ffee", nil
}

func (f *forjaFalsa) Files(_ context.Context, _ int64, repo, ref string, _ int) (map[string][]byte, error) {
	files, ok := f.repos[repo][ref]
	if !ok {
		return nil, forja.ErrNotFound
	}
	out := map[string][]byte{}
	for p, b := range files {
		out[p] = []byte(b)
	}
	return out, nil
}

func (f *forjaFalsa) OpenPR(_ context.Context, _ int64, repo, base, branch, _, _ string, files map[string]string) (*forja.Opened, error) {
	if _, ok := f.repos[repo][base]; !ok {
		return nil, forja.ErrNotFound
	}
	f.n++
	f.prs = append(f.prs, prFalsa{repo: repo, base: base, branch: branch, files: files})
	return &forja.Opened{Number: f.n, HTMLURL: fmt.Sprintf("https://git.example.com/%s/pull/%d", repo, f.n)}, nil
}

func (f *forjaFalsa) CreatePull(_ context.Context, _ int64, repo, base, branch, _, _ string) (int, error) {
	if _, ok := f.repos[repo][branch]; !ok {
		return 0, forja.ErrNotFound
	}
	f.n++
	f.prs = append(f.prs, prFalsa{repo: repo, base: base, branch: branch})
	return f.n, nil
}

// integrar merges the last pull request: its files, or every file of its
// branch.
func (f *forjaFalsa) integrar(t *testing.T) {
	t.Helper()
	if len(f.prs) == 0 {
		t.Fatal("no pull request to merge")
	}
	pr := f.prs[len(f.prs)-1]
	base := f.rama(pr.repo, pr.base)
	if pr.files != nil {
		for p, b := range pr.files {
			base[p] = b
		}
		return
	}
	for p, b := range f.repos[pr.repo][pr.branch] {
		base[p] = b
	}
}

func versionEn(amb string, numero int64) *store.EnvironmentVersion {
	return &store.EnvironmentVersion{
		Ambiente: amb, Number: numero, SHA: "9a1b2c3d4e5f",
		Images:    map[string]string{"web": fmt.Sprintf("registry.example.lan/shop/web@sha256:%04d", numero)},
		CreatedAt: time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC),
		Spec:      specConPruebas(1),
	}
}

func specConPruebas(replicas int) spec.Spec {
	return spec.Spec{
		Services:     []spec.Service{{Name: "web", Port: 8080}},
		Environments: []spec.Environment{{Name: "pruebas", Replicas: replicas}},
	}
}

// escribir writes production's release and pruebas' version where g keeps
// them, as rendimiento does on each deploy.
func escribir(t *testing.T, f *forjaFalsa, g store.AppGitOps, rel *store.Release, v *store.EnvironmentVersion) {
	t.Helper()
	ctx := context.Background()
	prod := SitioDe(g, Ambiente)
	files, err := FilesEn("shop", rel, Destino{Tipo: "kubernetes", Namespace: "shop"}, prod)
	if err != nil {
		t.Fatal(err)
	}
	f.rama(prod.Repo, prod.Rama)
	if _, err := Mirror(ctx, f, 1, prod.Repo, prod.Rama, Message("shop", rel), GitManda(files)); err != nil {
		t.Fatal(err)
	}
	s := SitioDe(g, v.Ambiente)
	files, err = EnvironmentFilesEn("shop", v, Destino{Tipo: "kubernetes", Namespace: "shop-pruebas"}, s)
	if err != nil {
		t.Fatal(err)
	}
	f.rama(s.Repo, s.Rama)
	if _, err := Mirror(ctx, f, 1, s.Repo, s.Rama, EnvironmentMessage("shop", v), GitManda(files)); err != nil {
		t.Fatal(err)
	}
}

// The three forms of the repository (encargo 160): each writes a version
// where the form keeps it, reads it back, promotes it by a pull request,
// and in ramas shows what merging takes along besides version.yaml.
func TestFormas(t *testing.T) {
	ctx := context.Background()
	casos := []struct {
		forma   string
		lugares map[string]store.LugarGitOps
		// where each environment's version.yaml is: repo, branch, path
		prod, pruebas [3]string
	}{
		{store.FormaCarpetas, nil,
			[3]string{"equipo/shop-config", "main", "shop/ambientes/produccion/version.yaml"},
			[3]string{"equipo/shop-config", "main", "shop/ambientes/pruebas/version.yaml"}},
		{store.FormaRamas, nil,
			[3]string{"equipo/shop-config", "main", "shop/version.yaml"},
			[3]string{"equipo/shop-config", "pruebas", "shop/version.yaml"}},
		{store.FormaRepos, nil,
			[3]string{"equipo/shop-config", "main", "shop/version.yaml"},
			[3]string{"equipo/shop-config-pruebas", "main", "shop/version.yaml"}},
		{store.FormaRepos, map[string]store.LugarGitOps{"pruebas": {Repo: "qa/shop", Rama: "estable"}},
			[3]string{"equipo/shop-config", "main", "shop/version.yaml"},
			[3]string{"qa/shop", "estable", "shop/version.yaml"}},
	}
	for _, c := range casos {
		t.Run(c.forma, func(t *testing.T) {
			f := nuevaForja()
			g := store.AppGitOps{Mode: store.GitOpsGit, Repo: "equipo/shop-config", Branch: "main", Folder: "shop", Forma: c.forma, Lugares: c.lugares}
			rel := release()
			rel.Spec = specConPruebas(1)
			escribir(t, f, g, rel, versionEn("pruebas", 78))

			// Written where the form keeps it.
			for amb, w := range map[string][3]string{Ambiente: c.prod, "pruebas": c.pruebas} {
				if _, ok := f.repos[w[0]][w[1]][w[2]]; !ok {
					t.Fatalf("%s: no %s on %s of %s: %v", amb, w[2], w[1], w[0], f.repos)
				}
			}
			if c.forma != store.FormaCarpetas {
				if _, ok := f.repos[c.pruebas[0]][c.pruebas[1]]["shop/rendimiento.yaml"]; !ok {
					t.Fatal("pruebas' place has no rendimiento.yaml of its own")
				}
			}

			// Read back.
			e, err := Leer(ctx, f, 1, g, "shop", spec.Spec{})
			if err != nil {
				t.Fatal(err)
			}
			if len(e.Invalidos) > 0 || e.Base == nil || e.Versiones[Ambiente].Numero != 77 || e.Versiones["pruebas"].Numero != 78 {
				t.Fatalf("read back: %+v", e)
			}
			if sp := e.SpecDe("pruebas"); sp == nil || len(sp.Environments) != 1 {
				t.Fatalf("pruebas' spec: %+v", sp)
			}
			cabeza, err := Cabeza(ctx, f, 1, g, e.Base.EnvironmentNames())
			if err != nil || cabeza != e.Commit {
				t.Fatalf("head %q, read %q (%v)", cabeza, e.Commit, err)
			}

			// Promote pruebas to production with a pull request; merged,
			// production names pruebas' version.
			sol, err := Promover(ctx, f, 1, g, forja.Forgejo, "shop", "pruebas", Ambiente, "t", "b", 1)
			if err != nil {
				t.Fatal(err)
			}
			if sol.Numero == 0 || sol.URL == "" || !strings.EqualFold(sol.Repo, c.prod[0]) || sol.Base != c.prod[1] {
				t.Fatalf("pull request: %+v", sol)
			}
			f.integrar(t)
			e, err = Leer(ctx, f, 1, g, "shop", spec.Spec{})
			if err != nil {
				t.Fatal(err)
			}
			if v := e.Versiones[Ambiente]; v == nil || v.Numero != 78 {
				t.Fatalf("production after merging: %+v %v", v, e.Invalidos)
			}
			if c.forma != store.FormaRamas {
				if v := e.Versiones[Ambiente]; v.PromovidaDe != "pruebas" {
					t.Fatalf("promovidaDe: %+v", v)
				}
				if _, err := Promover(ctx, f, 1, g, forja.Forgejo, "shop", "pruebas", Ambiente, "t", "b", 2); !errors.Is(err, ErrYaPromovida) {
					t.Fatalf("promoting again: %v", err)
				}
			}
		})
	}
}

// Ramas (encargo 160): merging pruebas into production takes along every
// line the branches differ in; DesvioRamas lists them, never version.yaml.
func TestDesvioRamas(t *testing.T) {
	ctx := context.Background()
	f := nuevaForja()
	g := store.AppGitOps{Mode: store.GitOpsGit, Repo: "equipo/shop-config", Branch: "main", Folder: "shop", Forma: store.FormaRamas}
	rel := release()
	rel.Spec = specConPruebas(1)
	v := versionEn("pruebas", 78)
	v.Spec = specConPruebas(3) // pruebas' branch says 3 replicas
	escribir(t, f, g, rel, v)
	f.rama("equipo/shop-config", "pruebas")["shop/notas.md"] = "solo en pruebas\n"

	d, err := DesvioRamas(ctx, f, 1, g, "pruebas", Ambiente)
	if err != nil {
		t.Fatal(err)
	}
	if d.RamaDe != "pruebas" || d.RamaA != "main" || d.Lineas == 0 {
		t.Fatalf("desvío: %+v", d)
	}
	got := map[string]ArchivoDesvio{}
	for _, a := range d.Archivos {
		got[a.Archivo] = a
	}
	if _, ok := got["shop/version.yaml"]; ok {
		t.Fatal("version.yaml is what promoting means to change: not a drift")
	}
	rend, ok := got["shop/rendimiento.yaml"]
	var lineas []string
	for _, l := range rend.Lineas {
		lineas = append(lineas, l.Tipo+strings.TrimSpace(l.Texto))
	}
	if !ok || strings.Join(lineas, ",") != "-replicas: 1,+replicas: 3" {
		t.Fatalf("rendimiento.yaml: %+v", rend)
	}
	if n := got["shop/notas.md"]; n.Solo != "de" || n.Total != 1 {
		t.Fatalf("a file only in pruebas: %+v", n)
	}
	if _, ok := got["shop/destino.yaml"]; !ok {
		t.Fatal("destino.yaml differs (each branch's namespace) and merging takes it along")
	}
	// The same branches: nothing to report.
	f.repos["equipo/shop-config"]["main"] = f.repos["equipo/shop-config"]["pruebas"]
	if d, err = DesvioRamas(ctx, f, 1, g, "pruebas", Ambiente); err != nil || len(d.Archivos) != 0 || d.Lineas != 0 {
		t.Fatalf("identical branches: %+v %v", d, err)
	}
}

// An environment whose branch does not exist yet is left out, like one
// never written; the head says so, so creating it is a change.
func TestLeerRamaQueFalta(t *testing.T) {
	ctx := context.Background()
	f := nuevaForja()
	g := store.AppGitOps{Mode: store.GitOpsGit, Repo: "equipo/shop-config", Branch: "main", Forma: store.FormaRamas}
	rel := release()
	rel.Spec = specConPruebas(1)
	prod := SitioDe(g, Ambiente)
	files, _ := FilesEn("shop", rel, Destino{Tipo: "kubernetes"}, prod)
	f.rama(prod.Repo, prod.Rama)
	if _, err := Mirror(ctx, f, 1, prod.Repo, prod.Rama, "m", files); err != nil {
		t.Fatal(err)
	}
	e, err := Leer(ctx, f, 1, g, "shop", spec.Spec{})
	if err != nil || len(e.Invalidos) > 0 || e.Versiones["pruebas"] != nil || !strings.HasSuffix(e.Commit, " pruebas:-") {
		t.Fatalf("missing branch: %+v %v", e, err)
	}
	if _, err := Promover(ctx, f, 1, g, forja.Forgejo, "shop", "pruebas", Ambiente, "t", "b", 1); err == nil {
		t.Fatal("a pull request from a branch that does not exist")
	}
}

func TestSitioYForma(t *testing.T) {
	g := store.AppGitOps{Repo: "equipo/cfg", Branch: "main", Folder: "shop", Forma: store.FormaRepos}
	if s := SitioDe(g, "pruebas"); s.Repo != "equipo/cfg-pruebas" || s.Rama != "main" || s.Version("pruebas") != "shop/version.yaml" {
		t.Fatalf("repos: %+v", s)
	}
	if !UsaRepo(g, "Equipo/cfg-pruebas") || !UsaRepo(g, "equipo/cfg") || UsaRepo(g, "equipo/cfgx") || UsaRepo(g, "otro/cfg-pruebas") {
		t.Fatal("UsaRepo for repos")
	}
	g.Forma = store.FormaRamas
	if UsaRepo(g, "equipo/cfg-pruebas") {
		t.Fatal("ramas has one repository")
	}
	if s := SitioDe(g, Ambiente); s.Rama != "main" || s.Base() != "shop/rendimiento.yaml" {
		t.Fatalf("ramas production: %+v", s)
	}
	g.Forma = ""
	if s := SitioDe(g, "pruebas"); s.Rama != "main" || s.Version("pruebas") != "shop/ambientes/pruebas/version.yaml" {
		t.Fatalf("carpetas: %+v", s)
	}

	forma, lugares, err := CleanForma("equipo/shop", "equipo/cfg", "main", " ramas ", map[string]Lugar{
		"pruebas": {Repo: "x/y", Rama: " qa "}, "staging": {}, "produccion": {Rama: "otra"},
	})
	if err != nil || forma != store.FormaRamas || len(lugares) != 1 || lugares["pruebas"] != (Lugar{Rama: "qa"}) {
		t.Fatalf("clean ramas: %q %+v %v", forma, lugares, err)
	}
	if _, l, err := CleanForma("equipo/shop", "equipo/cfg", "main", "carpetas", map[string]Lugar{"pruebas": {Rama: "qa"}}); err != nil || len(l) != 0 {
		t.Fatalf("carpetas keeps no places: %+v %v", l, err)
	}
	for name, c := range map[string]struct {
		forma   string
		lugares map[string]Lugar
		want    error
	}{
		"unknown form":      {"monorepo", nil, ErrForma},
		"bad environment":   {store.FormaRamas, map[string]Lugar{"Pruebas!": {Rama: "x"}}, ErrLugar},
		"the app's repo":    {store.FormaRepos, map[string]Lugar{"pruebas": {Repo: "equipo/shop"}}, ErrLugarRepo},
		"bad branch":        {store.FormaRamas, map[string]Lugar{"pruebas": {Rama: "a..b"}}, ErrBranch},
		"production's":      {store.FormaRamas, map[string]Lugar{"pruebas": {Rama: "main"}}, ErrRamaRepetida},
		"two on one branch": {store.FormaRamas, map[string]Lugar{"pruebas": {Rama: "qa"}, "staging": {Rama: "qa"}}, ErrRamaRepetida},
	} {
		if _, _, err := CleanForma("equipo/shop", "equipo/cfg", "main", c.forma, c.lugares); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}
