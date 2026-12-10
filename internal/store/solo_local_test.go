package store

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// An app whose data does not leave (encargo 120), by its setting or by its
// rendimiento.yaml, is hidden from an external agent key and seen by an
// internal one; and an agent's own provider is kept.
func TestSoloLocal(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	org, err := s.CreateOrg(ctx, "solo-local-120", "Solo local", "ana")
	if err != nil {
		t.Fatal(err)
	}
	nueva := func(name string, sp spec.Spec) *App {
		sp.Default()
		a := &App{Name: name, Repo: "o/" + name, DefaultBranch: "main", Spec: sp, OrgID: org.ID}
		if err := s.CreateApp(ctx, a); err != nil {
			t.Fatal(err)
		}
		return a
	}
	web := spec.Spec{Services: []spec.Service{{Name: "web"}}}
	abierta := nueva("sl120-abierta", web)
	ajuste := nueva("sl120-ajuste", web)
	conYaml := web
	conYaml.AI = &spec.AI{SoloLocal: true}
	yaml := nueva("sl120-yaml", conYaml)
	if err := s.SetAppSoloLocal(ctx, ajuste.ID, true); err != nil {
		t.Fatal(err)
	}
	privadas, err := s.AppsSoloLocal(ctx, org.ID)
	if err != nil || !slices.Equal(privadas, []string{"sl120-ajuste", "sl120-yaml"}) {
		t.Fatalf("local-only apps: %v %v", privadas, err)
	}
	if a, err := s.GetApp(ctx, ajuste.Name); err != nil || !a.SoloLocal || !a.DatosLocales() {
		t.Fatalf("by its setting: %+v %v", a, err)
	}
	if a, err := s.GetApp(ctx, yaml.Name); err != nil || a.SoloLocal || !a.DatosLocales() {
		t.Fatalf("by its rendimiento.yaml: %+v %v", a, err)
	}
	if a, err := s.GetApp(ctx, abierta.Name); err != nil || a.DatosLocales() {
		t.Fatalf("an open app: %+v %v", a, err)
	}

	later := time.Now().Add(time.Hour)
	ext, err := s.CreateAgentKey(ctx, org.ID, "sl120-fuera", "sl120-h1", RoleCollaborator, nil, "ana", later)
	if err != nil || ext.Modelo != ModeloExterno {
		t.Fatalf("a key is external unless said: %+v %v", ext, err)
	}
	k, err := s.AgentKeyByHash(ctx, "sl120-h1")
	if err != nil {
		t.Fatal(err)
	}
	if k.AllowsApp(ajuste.Name) || k.AllowsApp(yaml.Name) || !k.AllowsApp(abierta.Name) || !k.Oculta(yaml.Name) {
		t.Fatalf("an external key sees only the open app: %+v", k)
	}
	if err := s.SetAgentKeyModelo(ctx, org.ID, ext.ID, ModeloInterno); err != nil {
		t.Fatal(err)
	}
	if k, err = s.AgentKey(ctx, ext.ID); err != nil || k.Modelo != ModeloInterno || !k.AllowsApp(yaml.Name) || k.Oculta(ajuste.Name) {
		t.Fatalf("an internal key sees them all: %+v %v", k, err)
	}
	if err := s.SetAgentKeyModelo(ctx, DefaultOrg, ext.ID, ModeloExterno); err != ErrNotFound {
		t.Fatalf("another organization's key: %v", err)
	}
	if err := s.SetAppSoloLocal(ctx, ajuste.ID, false); err != nil {
		t.Fatal(err)
	}
	if privadas, _ = s.AppsSoloLocal(ctx, org.ID); !slices.Equal(privadas, []string{"sl120-yaml"}) {
		t.Fatalf("the setting off, the yaml still says so: %v", privadas)
	}

	if err := s.SetAIAgentes(ctx, org.ID, map[string]string{"agent: diagnostician": AILocal}, "ana"); err != nil {
		t.Fatal(err)
	}
	if set, err := s.AISettingsOf(ctx, org.ID); err != nil || set.Agentes["agent: diagnostician"] != AILocal || len(set.Agentes) != 1 {
		t.Fatalf("an agent's own provider: %+v %v", set, err)
	}
}
