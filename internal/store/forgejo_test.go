package store

import (
	"context"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// A Forgejo is kept once per address (connecting it again keeps its id),
// and its apps say so.
func TestForgejoConnections(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	c, err := s.AddForgejoConnection(ctx, "https://git.example.lan", "cliente-1", "p0dxD")
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.AddForgejoConnection(ctx, "https://Git.Example.lan", "cliente-2", "ana")
	if err != nil || again.ID != c.ID || again.ClientID != "cliente-2" {
		t.Fatalf("connecting the same Forgejo again: %+v %v", again, err)
	}
	if err := s.SetForgejoUsername(ctx, c.ID, "rendimiento"); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.ForgejoConnections(ctx); len(list) != 1 || list[0].Username != "rendimiento" || list[0].BaseURL != "https://git.example.lan" {
		t.Fatalf("connections: %+v", list)
	}
	if st, err := s.EstadoInstalacion(ctx); err != nil || !st.ForjaAutorizada {
		t.Fatalf("an authorized Forgejo is a forja: %+v %v", st, err)
	}
	sp := spec.Spec{Services: []spec.Service{{Name: "web", Port: 8080}}}
	app := &App{Name: "de-forgejo", Repo: "git.example.lan/ana/tienda", InstallationID: c.ID, DefaultBranch: "main", Spec: sp, Forja: "forgejo"}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	if apps, _ := s.AppsForRepo(ctx, "git.example.lan/ana/tienda"); len(apps) != 1 || apps[0].Forja != "forgejo" {
		t.Fatalf("the Forgejo app: %+v", apps)
	}
	if err := s.DeleteForgejoConnection(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ForgejoConnection(ctx, c.ID); err != ErrNotFound {
		t.Fatalf("deleted: %v", err)
	}
}
