package platform

import (
	"context"
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

func TestInternalIntegrationSourcePinsCommitWithoutForgeToken(t *testing.T) {
	const origin = "http://git.example.lan/demo.git"
	origins, err := ParseInternalGitOrigins(`{"42":"` + origin + `"}`)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeGitHub{}
	p := &Platform{Forja: f, Config: Config{InternalGitOrigins: origins}}
	app := &store.App{ID: 42, Name: "demo", Repo: "example/demo", InstallationID: 5, DefaultBranch: "main"}
	ctx := withInstallation(context.Background(), app)
	run := &store.Run{Event: store.IntegrationPublicationEvent, Deploy: true, SHA: strings.Repeat("a", 40), Branch: "main"}
	src, cloneCtx, err := p.sourceForRun(ctx, app, run)
	if err != nil || src.CloneURL() != origin || src.Ref() != run.SHA {
		t.Fatalf("internal source = %+v, %v", src, err)
	}
	if token, err := p.CloneToken(cloneCtx, src.Repo); err != nil || token != "" {
		t.Fatal("internal origin inherited forge credentials")
	}
	if _, _, err := p.sourceForRun(ctx, &store.App{ID: 43, DefaultBranch: "main"}, run); err == nil {
		t.Fatal("publication unexpectedly fell back to the forge")
	}
	run.Event = "push"
	src, cloneCtx, err = p.sourceForRun(ctx, app, run)
	if err != nil || src.CloneURL() != "https://github.com/example/demo.git" {
		t.Fatalf("ordinary source = %+v, %v", src, err)
	}
	if token, err := p.CloneToken(cloneCtx, src.Repo); err != nil || token == "" {
		t.Fatal("ordinary clone lost its forge credentials")
	}
}
