package gitops

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

const tiendaConPostgres = `services:
  - name: web
    domain: tienda.example.com
    needs: [postgres]
  - name: proxy
    image: nginx:1.27
environments: [pruebas]
`

func tienda(t *testing.T, y string) spec.Spec {
	t.Helper()
	sp, err := spec.Parse([]byte(y))
	if err != nil {
		t.Fatal(err)
	}
	return *sp
}

// TestTerceros: the third-party images of a spec, read back from
// terceros.yaml and applied, change only images, never what runs.
func TestTerceros(t *testing.T) {
	sp := tienda(t, tiendaConPostgres)
	got := TercerosDe(sp)
	if got.Servicios["proxy"] != "nginx:1.27" || got.Necesidades["postgres"] != "postgres:17-alpine" || len(got.Servicios) != 1 {
		t.Fatalf("terceros: %+v", got)
	}
	if deps := got.Dependencias(); strings.Join(deps, ",") != "nginx,postgres" {
		t.Fatalf("dependencies: %v", deps)
	}
	if TercerosDe(spec.Spec{Services: []spec.Service{{Name: "web"}}}).Vacio() != true {
		t.Fatal("an app with only built images has third-party ones")
	}

	nuevo := Terceros{
		Servicios:   map[string]string{"proxy": "nginx:1.28", "web": "nginx:9", "otro": "busybox:1"},
		Necesidades: map[string]string{"postgres": "postgres:18-alpine", "redis": "redis:8-alpine"},
	}
	out := nuevo.Aplicar(sp)
	if out.Postgres == nil || out.Postgres.Version != "18" {
		t.Fatalf("postgres: %+v", out.Postgres)
	}
	if out.Redis != nil {
		t.Fatal("redis was added to an app that does not need it")
	}
	for _, svc := range out.Services {
		switch svc.Name {
		case "proxy":
			if svc.Image != "nginx:1.28" {
				t.Fatalf("proxy: %q", svc.Image)
			}
		case "web":
			if svc.Image != "" {
				t.Fatal("a built service got a third-party image")
			}
		}
	}
	if len(out.Services) != 2 || sp.Services[1].Image != "nginx:1.27" || sp.Postgres != nil {
		t.Fatalf("Aplicar added a service or changed its input: %+v / %+v", out.Services, sp)
	}
	// The same images change nothing.
	if !MismoSpec(TercerosDe(sp).Aplicar(sp), sp) {
		t.Fatal("applying the images an app runs changed it")
	}
}

func TestLeerTerceros(t *testing.T) {
	cases := map[string]string{
		"servicios:\n  proxy: nginx 1.27\n":                        "not a valid image",
		"necesidades:\n  postgres: postgres:17\n":                  "postgres:<version>-alpine",
		"necesidades:\n  postgres: bitnami/postgresql:17-alpine\n": "postgres:<version>-alpine",
		"necesidades:\n  mysql: mysql:8\n":                         "not a need",
		"sobra: 1\n":                                               "sobra",
	}
	for data, want := range cases {
		if _, err := LeerTerceros([]byte(data)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want an error with %q", data, err, want)
		}
	}
	got, err := LeerTerceros([]byte(head + headTerceros + "servicios:\n  proxy: registry.example.lan:5000/proxy:2@sha256:" + strings.Repeat("a", 64) + "\nnecesidades:\n  postgres: postgres:17.2-alpine\n"))
	if err != nil || got.Necesidades["postgres"] != "postgres:17.2-alpine" {
		t.Fatalf("a good terceros.yaml: %+v %v", got, err)
	}
	if ImagenNombre(got.Servicios["proxy"]) != "registry.example.lan:5000/proxy" {
		t.Fatalf("name: %q", ImagenNombre(got.Servicios["proxy"]))
	}
}

// TestFilesTerceros: each environment's files carry its terceros.yaml,
// in every form, and an app without third-party images gets none.
func TestFilesTerceros(t *testing.T) {
	rel := release()
	rel.Spec = tienda(t, tiendaConPostgres)
	files, err := Files("tienda", rel, Destino{Tipo: "kubernetes"}, "tienda")
	if err != nil {
		t.Fatal(err)
	}
	terc := string(files["tienda/ambientes/produccion/terceros.yaml"])
	if !strings.Contains(terc, "postgres: postgres:17-alpine") || !strings.Contains(terc, "proxy: nginx:1.27") || !strings.HasPrefix(terc, head) {
		t.Fatalf("terceros.yaml:\n%s", terc)
	}
	v := &store.EnvironmentVersion{Ambiente: "pruebas", Number: 8, Spec: rel.Spec}
	ef, err := EnvironmentFilesEn("tienda", v, Destino{}, Sitio{Forma: store.FormaRamas, Repo: "equipo/config", Rama: "pruebas", Dir: "tienda"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := ef["tienda/terceros.yaml"]; !ok {
		t.Fatalf("ramas: %v", keys(ef))
	}
	solo := release() // only built images
	files, _ = Files("tienda", solo, Destino{}, "")
	if _, ok := files["ambientes/produccion/terceros.yaml"]; ok {
		t.Fatal("terceros.yaml for an app with no third-party images")
	}
}

// TestLeerConTerceros: Git manda reads each environment's terceros.yaml,
// and SpecAmb is that environment's spec with its images. A file that
// cannot be used is reported, and its environment marked.
func TestLeerConTerceros(t *testing.T) {
	repo := lectorFijo{
		"tienda/base/rendimiento.yaml":              tiendaConPostgres,
		"tienda/ambientes/pruebas/terceros.yaml":    "necesidades:\n  postgres: postgres:18-alpine\nservicios:\n  proxy: nginx:1.28\n",
		"tienda/ambientes/produccion/terceros.yaml": "necesidades:\n  postgres: postgres:17\n",
	}
	e, err := Leer(context.Background(), repo, 1, store.AppGitOps{Repo: "equipo/configuracion", Branch: "main", Folder: "tienda"}, "tienda", spec.Spec{})
	if err != nil {
		t.Fatal(err)
	}
	pr := e.SpecAmb("pruebas")
	if pr == nil || pr.Postgres == nil || pr.Postgres.Version != "18" {
		t.Fatalf("pruebas: %+v", pr)
	}
	if e.Base.Postgres != nil {
		t.Fatal("SpecAmb changed base/rendimiento.yaml as read")
	}
	if !e.TercerosInvalidos[spec.Production] || !strings.Contains(e.Invalidos["tienda/ambientes/produccion/terceros.yaml"], "alpine") {
		t.Fatalf("production's invalid file: %+v %+v", e.TercerosInvalidos, e.Invalidos)
	}
	if p := e.SpecAmb(spec.Production); p == nil || p.Postgres != nil {
		t.Fatalf("production without a usable terceros.yaml: %+v", p)
	}
}

// TestConfigRenovate: the generated renovate.json updates only the first
// environment's terceros.yaml, never merges by itself, and its regex finds
// every image of the file rendimiento writes, and nothing in its header.
func TestConfigRenovate(t *testing.T) {
	g := store.AppGitOps{Repo: "equipo/configuracion", Branch: "main", Folder: "tienda", Forma: store.FormaCarpetas}
	h := HogarDe(g, "pruebas")
	if h.Repo != "equipo/configuracion" || h.Rama != "main" || h.Archivo != "tienda/ambientes/pruebas/terceros.yaml" || h.Base != "main" || h.RenovatePath() != "renovate.json" {
		t.Fatalf("carpetas: %+v", h)
	}
	b, err := ConfigRenovate("tienda", h)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		EnabledManagers    []string `json:"enabledManagers"`
		BaseBranchPatterns []string `json:"baseBranchPatterns"`
		CustomManagers     []struct {
			ManagerFilePatterns []string `json:"managerFilePatterns"`
			MatchStrings        []string `json:"matchStrings"`
			DatasourceTemplate  string   `json:"datasourceTemplate"`
		} `json:"customManagers"`
		PackageRules []map[string]any `json:"packageRules"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, b)
	}
	if strings.Join(cfg.EnabledManagers, ",") != "custom.regex" || len(cfg.CustomManagers) != 1 ||
		strings.Join(cfg.CustomManagers[0].ManagerFilePatterns, ",") != "tienda/ambientes/pruebas/terceros.yaml" || cfg.CustomManagers[0].DatasourceTemplate != "docker" {
		t.Fatalf("config:\n%s", b)
	}
	if cfg.PackageRules[0]["automerge"] != false {
		t.Fatalf("its updates may merge by themselves:\n%s", b)
	}

	// The regex against the file rendimiento writes, in Git manda.
	rel := release()
	rel.Spec = tienda(t, tiendaConPostgres)
	rel.Spec.Services = append(rel.Spec.Services, spec.Service{Name: "cache", Image: "registry.example.lan:5000/cache:2.1@sha256:" + strings.Repeat("b", 64)})
	files, err := Files("tienda", rel, Destino{}, "")
	if err != nil {
		t.Fatal(err)
	}
	terc := GitManda(files)["ambientes/produccion/terceros.yaml"]
	re := regexp.MustCompile(cfg.CustomManagers[0].MatchStrings[0])
	var found []string
	for _, m := range re.FindAllStringSubmatch(string(terc), -1) {
		found = append(found, m[re.SubexpIndex("depName")]+"="+m[re.SubexpIndex("currentValue")])
	}
	if strings.Join(found, " ") != "postgres=17-alpine registry.example.lan:5000/cache=2.1 nginx=1.27" {
		t.Fatalf("found %v in:\n%s", found, terc)
	}

	// ramas: the configuration on production's branch, the pull requests
	// against the first environment's; repos: all in its repository.
	h = HogarDe(store.AppGitOps{Repo: "equipo/configuracion", Branch: "main", Forma: store.FormaRamas}, "pruebas")
	if h.Rama != "main" || h.Base != "pruebas" || h.Archivo != "terceros.yaml" {
		t.Fatalf("ramas: %+v", h)
	}
	h = HogarDe(store.AppGitOps{Repo: "equipo/configuracion", Branch: "main", Forma: store.FormaRepos}, "pruebas")
	if h.Repo != "equipo/configuracion-pruebas" || h.Base != "main" {
		t.Fatalf("repos: %+v", h)
	}
	// Without environments before production, production's.
	if h = HogarDe(g, PrimerAmbiente(spec.Spec{})); h.Archivo != "tienda/ambientes/produccion/terceros.yaml" {
		t.Fatalf("production only: %+v", h)
	}
}

// A ready-made image by its tag is a setting: version.yaml holds only the
// images pinned by digest, and comparing versions ignores the rest; a
// change of settings runs the ready-made image the new spec names.
func TestImagenesListas(t *testing.T) {
	web := "registry.example.lan/shop/web@sha256:" + strings.Repeat("a", 64)
	imgs := map[string]string{"web": web, "proxy": "nginx:1.27"}
	if f := Fijadas(imgs); len(f) != 1 || f["web"] != web {
		t.Fatalf("Fijadas = %v", f)
	}
	if !MismasImagenes(imgs, map[string]string{"web": web}) {
		t.Fatal("a ready-made image by its tag made two versions differ")
	}
	if MismasImagenes(imgs, map[string]string{"web": web + "0"}) {
		t.Fatal("different digests compared the same")
	}
	sp := spec.Spec{Services: []spec.Service{{Name: "web"}, {Name: "proxy", Image: "nginx:1.28"}}}
	if c := ConListas(imgs, sp); c["proxy"] != "nginx:1.28" || c["web"] != web || imgs["proxy"] != "nginx:1.27" {
		t.Fatalf("ConListas = %v (from %v)", c, imgs)
	}
}
