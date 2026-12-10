package store

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// A release keeps its images' signatures and their provenance; the
// admission's findings count again for the same image; and a branch's
// encargo is found by its name or its run.
func TestProcedencia(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	sp := spec.Spec{Services: []spec.Service{{Name: "web"}, {Name: "cache", Image: "redis:7-alpine"}}}
	sp.Default()
	app := &App{Name: "procedencia-117", Repo: "o/procedencia-117", DefaultBranch: "main", Spec: sp}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	run := &Run{AppID: app.ID, SHA: "abc1234", Branch: "main", Event: "push"}
	if err := s.CreateRun(ctx, run, nil); err != nil {
		t.Fatal(err)
	}
	rel := &Release{AppID: app.ID, RunID: &run.ID, SHA: "abc1234", Spec: sp,
		Images: map[string]string{"web": "registry.example.lan:5000/procedencia-117-web@sha256:aa", "cache": "redis:7-alpine"}}
	if err := s.CreateRelease(ctx, rel); err != nil {
		t.Fatal(err)
	}
	c, _ := json.Marshal(map[string]any{"app": app.Name, "run": run.ID, "release": rel.Number})
	if err := s.GuardarFirma(ctx, FirmaImagen{AppID: app.ID, RunID: &run.ID, ReleaseID: &rel.ID, Service: "web", Image: rel.Images["web"], Constancia: c}); err != nil {
		t.Fatal(err)
	}
	if err := s.GuardarFirma(ctx, FirmaImagen{AppID: app.ID, RunID: &run.ID, Service: "web", Image: rel.Images["web"], Error: "the registry did not answer"}); err != nil {
		t.Fatal(err)
	}
	firmas, err := s.FirmasDeVersiones(ctx, []int64{rel.ID})
	if err != nil || len(firmas[rel.ID]) != 1 || firmas[rel.ID][0].Service != "web" || len(firmas[rel.ID][0].Constancia) == 0 {
		t.Fatalf("a release's signatures (the build's, with no release, are not among them): %+v %v", firmas, err)
	}

	imgs, specs, err := s.ImagenesLiberadas(ctx, app.Name, 10)
	if err != nil || len(imgs) != 1 || imgs[0]["cache"] != "redis:7-alpine" || len(specs) != 1 || len(specs[0].Services) != 2 {
		t.Fatalf("released images: %+v %v", imgs, err)
	}

	aviso := AvisoAdmision{Namespace: "procedencia-117", Objeto: "replicaset/web-1", Imagen: "nginx:latest", Motivo: "not released"}
	for range 2 {
		if err := s.AnotarAviso(ctx, aviso); err != nil {
			t.Fatal(err)
		}
	}
	avisos, err := s.AvisosAdmision(ctx, time.Now().Add(-time.Hour), 100)
	if err != nil {
		t.Fatal(err)
	}
	var visto bool
	for _, a := range avisos {
		if a.Namespace == "procedencia-117" && a.Imagen == "nginx:latest" {
			visto = a.Veces == 2 && !a.Rechazada
		}
	}
	if !visto {
		t.Errorf("the same image twice is one finding, counted twice: %+v", avisos)
	}

	org, err := s.CreateOrg(ctx, "procedencia-org", "Procedencia", "p0dxD")
	if err != nil {
		t.Fatal(err)
	}
	e, err := s.CreateEncargo(ctx, Encargo{Title: "Firmar imágenes", App: app.Name, CreatedBy: "p0dxD", OrgID: org.ID})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.EncargoDeRama(ctx, app.ID, "feature/encargo-x", e.ID)
	if err != nil || got.ID != e.ID {
		t.Fatalf("by the number in its name: %+v %v", got, err)
	}
	if _, err := s.EncargoDeRama(ctx, app.ID, "feature/otra", 0); err == nil {
		t.Error("a branch with no encargo found one")
	}
}
