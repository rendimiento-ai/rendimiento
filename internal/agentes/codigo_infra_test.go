package agentes

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/ia"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// infraCoderStore is coderStore with an encargo about the infrastructure,
// and its repository (none: nobody chose one).
type infraCoderStore struct {
	coderStore
	repo *store.InfraRepo
}

func (s *infraCoderStore) TakeEncargo(_ context.Context, id, _, _ int64, _ string) (store.Encargo, error) {
	return store.Encargo{ID: id, OrgID: 1, Infra: true, Title: "Saludar en español", Status: store.EncargoTaken}, nil
}
func (s *infraCoderStore) InfraRepoOf(context.Context, int64) (store.InfraRepo, error) {
	if s.repo == nil {
		return store.InfraRepo{}, store.ErrNotFound
	}
	return *s.repo, nil
}
func (s *infraCoderStore) GetApp(context.Context, string) (*store.App, error) {
	return nil, store.ErrNotFound // it has no app to read
}

// infraScript is script, keeping what the model was offered and told.
type infraScript struct {
	script
	tools  []string
	system string
}

func (s *infraScript) CompleteTools(ctx context.Context, org int64, source string, req ia.ToolRequest) (ia.ToolResponse, error) {
	s.tools, s.system = nil, req.System
	for _, t := range req.Tools {
		s.tools = append(s.tools, t.Name)
		if b, _ := json.Marshal(t); strings.Contains(string(b), "commit_and_test") {
			s.t.Errorf("the tool %s names commit_and_test, which it does not have", t.Name)
		}
	}
	return s.script.CompleteTools(ctx, org, source, req)
}

// An encargo about the infrastructure is done in the repository an
// administrator chose, on a branch of its own: it commits without waiting
// for a run, is offered nothing about an app, and its delivery says nothing
// tested it.
func TestCoderDoesTheInfrastructure(t *testing.T) {
	st := &infraCoderStore{repo: &store.InfraRepo{OrgID: 1, Repo: "o/cluster", InstallationID: 7, DefaultBranch: "main"}}
	r := &repos{st: &st.coderStore, files: map[string][]byte{"red/ingress.yaml": []byte("replicas: 1\n"), "NOTAS.md": []byte("usa commit_and_test\n")}}
	m := &infraScript{script: script{t: t, cost: 10_000, turns: [][]ia.ToolCall{
		{call("read_file", map[string]string{"path": "NOTAS.md"})},
		{call("deliver", map[string]string{"summary": "sin cambios"})},
		{call("edit_file", map[string]string{"path": "red/ingress.yaml", "old_text": "1", "new_text": "2"})},
		{call("deliver", map[string]string{"summary": "sin guardar"})},
		{call("commit", map[string]string{"message": "Dos réplicas"})},
		{call("runs", map[string]string{})},
		{call("deliver", map[string]string{"summary": "Dos réplicas del ingress."})},
	}}}
	c := newCoder(&st.coderStore, r, nil)
	c.Store, c.Model = st, m
	if err := c.Do(context.Background(), store.Encargo{ID: 12, OrgID: 1, Infra: true}); err != nil {
		t.Fatal(err)
	}
	if len(m.seen) != 6 {
		t.Fatalf("gave back %q, results %q", st.gaveBack, m.seen)
	}
	for i, want := range []string{"usa commit_and_test", "no commit yet", "edited", "not committed; commit them first", "committed sha0001", "no such tool"} {
		if !strings.Contains(m.seen[i], want) {
			t.Errorf("result %d: %q, want %q", i, m.seen[i], want)
		}
	}
	if len(r.commits) != 1 || string(r.commits[0]["red/ingress.yaml"]) != "replicas: 2\n" || len(st.waited) != 0 {
		t.Fatalf("commits %q, waited %v", r.commits, st.waited)
	}
	if !strings.Contains(st.delivered, "Dos réplicas del ingress.") || !strings.Contains(st.delivered, "Nada probó esta rama") {
		t.Fatalf("delivered %q", st.delivered)
	}
	if len(st.links) != 1 || st.links[0] != "https://github.com/o/cluster/pull/new/feature/encargo-12-saludar-en-espanol" {
		t.Fatalf("links %v", st.links)
	}
	offered := " " + strings.Join(m.tools, " ") + " "
	for _, no := range []string{"runs", "step_log", "infra_read", "restart_service", "run_fix", "commit_and_test"} {
		if strings.Contains(offered, " "+no+" ") {
			t.Errorf("offered %s for the infrastructure", no)
		}
	}
	if !strings.Contains(offered, " commit ") || !strings.Contains(m.system, "nothing you do is applied") {
		t.Errorf("tools %s, system %q", offered, m.system)
	}
}

// Without a repository it is given back saying what is missing, and spends
// nothing.
func TestCoderWithoutAnInfrastructureRepository(t *testing.T) {
	st := &infraCoderStore{}
	m := &script{t: t}
	c := newCoder(&st.coderStore, &repos{st: &st.coderStore}, m)
	c.Store = st
	if err := c.Do(context.Background(), store.Encargo{ID: 12, OrgID: 1, Infra: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(st.gaveBack, "la infraestructura no tiene repositorio") || st.spent != 0 || m.n != 0 {
		t.Fatalf("gave back %q, spent %d in %d turns", st.gaveBack, st.spent, m.n)
	}
}

// An app's encargo has no commit tool: its commits are tested.
func TestCoderHasNoCommitWithoutTests(t *testing.T) {
	st := &coderStore{}
	r := &repos{st: st, files: map[string][]byte{"saludo.go": []byte("Hi")}}
	m := &script{t: t, cost: 10_000, turns: [][]ia.ToolCall{
		{call("write_file", map[string]string{"path": "saludo.go", "content": "Hola"})},
		{call("commit", map[string]string{"message": "Saludo"})},
		{call("give_up", map[string]string{"reason": "hasta aquí"})},
	}}
	if err := newCoder(st, r, m).Do(context.Background(), store.Encargo{ID: 12, OrgID: 1, App: "tienda"}); err != nil {
		t.Fatal(err)
	}
	if len(m.seen) != 2 || !strings.Contains(m.seen[1], "no such tool: commit") {
		t.Fatalf("results %q", m.seen)
	}
}
