package gitops

import (
	"context"
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// lectorFijo is a configuration repository with fixed files at one commit.
type lectorFijo map[string]string

func (l lectorFijo) BranchSHA(context.Context, int64, string, string) (string, error) {
	return "abc123", nil
}

func (l lectorFijo) FileAt(_ context.Context, _ int64, _, path, ref string) ([]byte, error) {
	if ref != "abc123" {
		return nil, forja.ErrNotFound
	}
	data, ok := l[path]
	if !ok {
		return nil, forja.ErrNotFound
	}
	return []byte(data), nil
}

const baseConPruebas = "services:\n  - name: web\n    domain: tienda.example.com\nenvironments: [pruebas]\n"

// TestLeer: Git manda reads base/rendimiento.yaml and each environment's
// version.yaml; a file that cannot be used is reported with why and left
// out, never read in part.
func TestLeer(t *testing.T) {
	ctx := context.Background()
	repo := lectorFijo{
		"tienda/base/rendimiento.yaml":             "# written by rendimiento\n" + baseConPruebas,
		"tienda/ambientes/pruebas/version.yaml":    "app: tienda\nnumero: 7\ncommit: 5e2f90b\nimagenes:\n  web: registry.example.lan/tienda/web@sha256:aaaa\ndesplegada: \"2026-12-09T14:00:00Z\"\n",
		"tienda/ambientes/produccion/version.yaml": "app: tienda\nnumero: 6\nimagenes:\n  web: registry.example.lan/tienda/web:latest\n",
	}
	e, err := Leer(ctx, repo, 1, store.AppGitOps{Repo: "equipo/configuracion", Branch: "main", Folder: "tienda"}, "tienda", spec.Spec{})
	if err != nil {
		t.Fatal(err)
	}
	if e.Commit != "abc123" || e.Base == nil || len(e.Base.EnvironmentNames()) != 2 {
		t.Fatalf("estado: %+v", e)
	}
	if v := e.Versiones["pruebas"]; v == nil || v.Numero != 7 || v.Imagenes["web"] == "" {
		t.Fatalf("pruebas: %+v", v)
	}
	if _, ok := e.Versiones[spec.Production]; ok {
		t.Fatal("an image not pinned by digest was read")
	}
	if why := e.Invalidos["tienda/ambientes/produccion/version.yaml"]; !strings.Contains(why, "digest") {
		t.Fatalf("why production's file cannot be used: %q", why)
	}

	// Without base/rendimiento.yaml: reported, and the environments come
	// from the spec that runs.
	delete(repo, "tienda/base/rendimiento.yaml")
	corre, err := spec.Parse([]byte(baseConPruebas))
	if err != nil {
		t.Fatal(err)
	}
	e, err = Leer(ctx, repo, 1, store.AppGitOps{Repo: "equipo/configuracion", Branch: "main", Folder: "tienda"}, "tienda", *corre)
	if err != nil {
		t.Fatal(err)
	}
	if e.Base != nil || e.Invalidos["tienda/base/rendimiento.yaml"] == "" || e.Versiones["pruebas"] == nil {
		t.Fatalf("without a base: %+v", e)
	}
}

func TestLeerVersion(t *testing.T) {
	cases := map[string]string{
		"app: otra\nnumero: 1\n":                            "not",
		"app: tienda\n":                                     "numero",
		"app: tienda\nnumero: 2\nsobra: 1\n":                "sobra",
		"app: tienda\nnumero: 2\nimagenes:\n  web: web:1\n": "digest",
	}
	for data, want := range cases {
		if _, err := LeerVersion([]byte(data), "tienda"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want an error with %q", data, err, want)
		}
	}
	v, err := LeerVersion([]byte("app: tienda\nnumero: 3\nimagenes:\n  web: registry.example.lan/tienda/web@sha256:0f\n"), "tienda")
	if err != nil || v.Numero != 3 {
		t.Fatalf("a good version.yaml: %+v %v", v, err)
	}
}
