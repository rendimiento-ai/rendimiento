package store

import (
	"context"
	"errors"
	"testing"
)

// An encargo about the infrastructure is of no app: it goes to the coding
// agent only once an administrator chose the repository and a person sent
// it, never by itself, and its app chosen later takes it out of there.
func TestInfrastructureEncargos(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	org, err := s.CreateOrg(ctx, "infra-org", "Infra", "p0dxD")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetCodeAgent(ctx, org.ID, CodeAgentAuto, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.SetCodeAgent(context.Background(), org.ID, CodeAgentOff, "p0dxD") })
	e, err := s.CreateEncargo(ctx, Encargo{Title: "Actualizar los nodos", CreatedBy: "p0dxD", OrgID: org.ID})
	if err != nil {
		t.Fatal(err)
	}
	if e.Infra {
		t.Fatal("about the infrastructure without anyone saying so")
	}
	if e, err = s.SetEncargoInfra(ctx, e.ID, "p0dxD"); err != nil || !e.Infra || e.App != "" || e.Log[len(e.Log)-1].What != "infra" {
		t.Fatalf("said to be about the infrastructure: %+v (%v)", e, err)
	}
	inQueue := func() bool {
		t.Helper()
		l, err := s.CoderQueue(ctx, org.ID)
		if err != nil {
			t.Fatal(err)
		}
		cands, err := s.CoderCandidates(ctx, 500)
		if err != nil {
			t.Fatal(err)
		}
		cand := false
		for _, c := range cands {
			cand = cand || c.ID == e.ID
		}
		if (len(l) == 1) != cand {
			t.Fatalf("queue %+v, a candidate: %v", l, cand)
		}
		return cand
	}
	send := func() int {
		t.Helper()
		n, err := s.DoEncargos(ctx, org.ID, []int64{e.ID}, "p0dxD")
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	// No repository: it cannot be sent.
	if _, err := s.InfraRepoOf(ctx, org.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a repository nobody chose: %v", err)
	}
	if n := send(); n != 0 || inQueue() {
		t.Fatalf("sent %d without a repository", n)
	}
	if err := s.SetInfraRepo(ctx, InfraRepo{OrgID: org.ID, Repo: "o/cluster", InstallationID: 7, DefaultBranch: "main", UpdatedBy: "p0dxD"}); err != nil {
		t.Fatal(err)
	}
	r, err := s.InfraRepoOf(ctx, org.ID)
	if err != nil || r.Repo != "o/cluster" || r.Forja != ForjaGitHub {
		t.Fatalf("repository %+v (%v)", r, err)
	}
	if a := r.App(); a.ID != 0 || a.Repo != "o/cluster" || a.InstallationID != 7 || a.OrgID != org.ID {
		t.Fatalf("as an app %+v", a)
	}

	// Cheap, for the platform's AI and with the agent doing every cheap one:
	// it still waits for a person to send it.
	if err := s.SaveEstimate(ctx, e.ID, 1, 10_000, "fácil", RoutePlatform, ""); err != nil {
		t.Fatal(err)
	}
	if inQueue() {
		t.Fatal("in the queue by itself")
	}
	if n := send(); n != 1 || !inQueue() {
		t.Fatalf("sent %d, in the queue: %v", n, inQueue())
	}

	// The choice of repository taken back, it waits again.
	if err := s.SetInfraRepo(ctx, InfraRepo{OrgID: org.ID}); err != nil {
		t.Fatal(err)
	}
	if inQueue() {
		t.Fatal("in the queue with no repository")
	}

	// It was an app's after all.
	if e, err = s.SetEncargoApp(ctx, e.ID, "p0dxD", "blog"); err != nil || e.Infra || e.App != "blog" {
		t.Fatalf("its app chosen: %+v (%v)", e, err)
	}
}

// A key limited to some apps neither sees nor takes the infrastructure's.
func TestAllowsEncargo(t *testing.T) {
	all, one := AgentKey{}, AgentKey{Apps: []string{"tienda"}}
	for _, c := range []struct {
		name string
		k    AgentKey
		e    Encargo
		want bool
	}{
		{"every app, the infrastructure", all, Encargo{Infra: true}, true},
		{"one app, the infrastructure", one, Encargo{Infra: true}, false},
		{"one app, its own", one, Encargo{App: "tienda"}, true},
		{"one app, another", one, Encargo{App: "blog"}, false},
		{"one app, one that says neither", one, Encargo{}, true},
	} {
		if got := c.k.AllowsEncargo(c.e); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
		if got := c.k.AllowsComentario(Comentario{App: c.e.App, infra: c.e.Infra}); got != c.want {
			t.Errorf("a comment, %s: %v, want %v", c.name, got, c.want)
		}
	}
}
