package platform

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rendimiento-ai/rendimiento/internal/gitops"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// imagenDe is the image service name runs in sp.
func imagenDe(sp spec.Spec, name string) string {
	for _, svc := range sp.Services {
		if svc.Name == name {
			return svc.Image
		}
	}
	return ""
}

// Renovate in the configuration repository (encargo 161): only in Git
// manda; switching it on writes a renovate.json that updates the first
// environment's terceros.yaml; Renovate's merged pull request changes
// pruebas and not production; a push keeps it; production gets it when the
// version is promoted; a retention of one of those images is written in the
// configuration repository.
func TestRenovateEnGit(t *testing.T) {
	p, fake, _, _ := setup(t)
	repo := &configRepo{fakeGitHub: fake, files: map[string][]byte{}}
	p.Forja = repo
	ctx := context.Background()
	conProxy := "services:\n  - name: web\n    domain: renovada.example.com\n  - name: proxy\n    image: nginx:1.27\n    port: 80\nenvironments: [pruebas]\n"
	sha := strings.Repeat("c", 40)
	fake.files[sha] = fstest.MapFS{"rendimiento.yaml": {Data: []byte(conProxy)}}
	fake.files["main"] = fake.files[sha]
	sp, err := spec.Parse([]byte(conProxy))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Onboard(ctx, OnboardRequest{Installation: 7, Repo: "p0dxD/renovada", DefaultBranch: "main", Name: "renovada", Spec: *sp}, false); err != nil {
		t.Fatal(err)
	}
	app, _ := p.Store.GetApp(ctx, "renovada")

	// 1. Only in Git manda.
	if err := p.Store.SetAppGitOps(ctx, app.ID, store.GitOpsEspejo, cfgRepo, "main", "", "ana"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.RenovateEnGit(ctx, app, true, "ana"); !errors.Is(err, ErrRenovateSoloGit) {
		t.Fatalf("switched on in Espejo: %v", err)
	}
	if err := p.Store.SetAppGitOps(ctx, app.ID, store.GitOpsGit, cfgRepo, "main", "", "ana"); err != nil {
		t.Fatal(err)
	}

	// 2. A push writes pruebas' terceros.yaml with the third-party image.
	runs, err := p.HandlePush(ctx, PushEvent{Installation: 7, Repo: "p0dxD/renovada", Branch: "main", SHA: sha})
	if err != nil || len(runs) != 1 {
		t.Fatalf("push: %v %v", runs, err)
	}
	if r := waitRun(t, p, runs[0].ID); r.Status != store.RunSucceeded || r.Message != "deployed #1 to pruebas" {
		t.Fatalf("run = %+v", r)
	}
	pruebasTerceros := gitops.SitioDe(store.AppGitOps{Repo: cfgRepo, Branch: "main"}, "pruebas").Terceros("pruebas")
	if b := repo.leer(pruebasTerceros); !strings.Contains(string(b), "proxy: nginx:1.27") {
		t.Fatalf("pruebas' terceros.yaml: %s", b)
	}

	// 3. Switched on: renovate.json updates pruebas' terceros.yaml only.
	if _, err := p.RenovateEnGit(ctx, app, true, "ana"); err != nil {
		t.Fatal(err)
	}
	cfg := string(repo.leer(gitops.RenovateArchivo))
	if !strings.Contains(cfg, `"ambientes/pruebas/terceros.yaml"`) || !strings.Contains(cfg, `"automerge": false`) || strings.Contains(cfg, "produccion") {
		t.Fatalf("renovate.json:\n%s", cfg)
	}
	if g, _ := p.Store.AppGitOps(ctx, app.ID); !g.Renovate {
		t.Fatal("not kept on")
	}

	// 4. Renovate's pull request, merged: pruebas runs nginx:1.28, and
	// production is not touched.
	nuevo := *sp
	nuevo.Services = append([]spec.Service(nil), sp.Services...)
	nuevo.Services[1].Image = "nginx:1.28"
	b, _ := gitops.ArchivoTerceros(nuevo)
	repo.escribir(pruebasTerceros, b)
	pl, err := p.PlanGit(ctx, app)
	if err != nil || pl.PorActualizar() != 1 || pl.Cambios[0].Ambiente != "pruebas" || pl.Cambios[0].Tipo != CambioAjustes {
		t.Fatalf("plan after Renovate's update: %+v %v", pl, err)
	}
	if pl, err = p.SyncGit(ctx, app); err != nil || pl.Problemas() != "" {
		t.Fatalf("sync: %+v %v", pl, err)
	}
	latest, _ := p.Store.LatestEnvironmentVersions(ctx, app.ID)
	if v := latest["pruebas"]; v == nil || imagenDe(v.Spec, "proxy") != "nginx:1.28" {
		t.Fatalf("pruebas after the sync: %+v", v)
	}
	if _, err := p.Store.LatestRelease(ctx, app.ID); err == nil {
		t.Fatal("production got Renovate's update before it was promoted")
	}

	// 5. A new push keeps the update instead of writing nginx:1.27 back.
	sha2 := strings.Repeat("d", 40)
	fake.files[sha2] = fake.files[sha]
	fake.files["main"] = fake.files[sha2]
	runs, err = p.HandlePush(ctx, PushEvent{Installation: 7, Repo: "p0dxD/renovada", Branch: "main", SHA: sha2})
	if err != nil || len(runs) != 1 {
		t.Fatalf("second push: %v %v", runs, err)
	}
	if r := waitRun(t, p, runs[0].ID); r.Status != store.RunSucceeded {
		t.Fatalf("second run = %+v", r)
	}
	latest, _ = p.Store.LatestEnvironmentVersions(ctx, app.ID)
	if v := latest["pruebas"]; v == nil || v.Number != 2 || imagenDe(v.Spec, "proxy") != "nginx:1.28" {
		t.Fatalf("pruebas after a push: %+v", v)
	}
	if b := repo.leer(pruebasTerceros); !strings.Contains(string(b), "nginx:1.28") {
		t.Fatalf("a push wrote the older image back: %s", b)
	}

	// 6. Promoted from git: production gets it, and its terceros.yaml says so.
	_, pruebasFile := gitops.Archivos("", "pruebas")
	_, prodFile := gitops.Archivos("", spec.Production)
	repo.escribir(prodFile, repo.leer(pruebasFile))
	if pl, err = p.SyncGit(ctx, app); err != nil || pl.Problemas() != "" {
		t.Fatalf("promotion: %+v %v", pl, err)
	}
	rel, err := p.Store.LatestRelease(ctx, app.ID)
	if err != nil || rel.Number != 2 || imagenDe(rel.Spec, "proxy") != "nginx:1.28" {
		t.Fatalf("production after the promotion: %+v %v", rel, err)
	}
	prodTerceros := gitops.SitioDe(store.AppGitOps{Repo: cfgRepo, Branch: "main"}, spec.Production).Terceros(spec.Production)
	if b := repo.leer(prodTerceros); !strings.Contains(string(b), "nginx:1.28") {
		t.Fatalf("production's terceros.yaml: %s", b)
	}
	if pl, err = p.PlanGit(ctx, app); err != nil || pl.PorActualizar() != 0 || pl.Problemas() != "" {
		t.Fatalf("after the promotion git and what runs differ: %+v %v", pl, err)
	}

	// 7. A retention of nginx is a rule in the configuration repository.
	done, err := p.Retener(ctx, app, store.Retencion{Dependencia: "nginx", Permitidas: "<1.29", Decision: store.RetencionEsperar,
		Razon: "nginx 1.29 cambia la configuración por defecto", Quien: "Claude"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(done.Enlace, cfgRepo) || done.Rama == "" {
		t.Fatalf("retention: %+v", done)
	}
	if cfg := string(repo.leer(gitops.RenovateArchivo)); !strings.Contains(cfg, "rendimiento: retención #") || !strings.Contains(cfg, `"allowedVersions": "<1.29"`) {
		t.Fatalf("renovate.json with the retention:\n%s", cfg)
	}
}
