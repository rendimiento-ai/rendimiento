package spec

import (
	"strings"
	"testing"
)

func TestMatchFile(t *testing.T) {
	for _, c := range []struct {
		pat, file string
		want      bool
	}{
		{"**/migrations/**", "internal/store/migrations/0096_x.sql", true},
		{"**/migrations/**", "migrations/0001.sql", true},
		{"**/migrations/**", "internal/store/migrations.go", false},
		{"deploy/", "deploy/rbac.yaml", true},
		{"deploy/", "deploy/crds/app.yaml", true},
		{"deploy/", "docs/deploy/x.md", false},
		{"*.sql", "a/b/c.sql", true},
		{"*.sql", "c.sql", true},
		{"web/src/*.ts", "web/src/api.ts", true},
		{"web/src/*.ts", "web/src/pages/x.ts", false},
		{"**/auth/**", "internal/auth/login.go", true},
		{"rendimiento.yaml", "rendimiento.yaml", true},
	} {
		if got := MatchFile(c.pat, c.file); got != c.want {
			t.Errorf("MatchFile(%q, %q) = %v, want %v", c.pat, c.file, got, c.want)
		}
	}
}

// The first policy that matches decides; with none, one person does; a
// release auto never goes out by itself when the change touches
// rendimiento.yaml or its files are not all known.
func TestDecide(t *testing.T) {
	s := &Spec{Policies: []Policy{
		{Name: "parches", When: &PolicyWhen{Author: AuthorRenovate, Update: UpdatePatch, Copy: CopyVerified}, Release: PolicyAuto},
		{Name: "menores", When: &PolicyWhen{Author: AuthorRenovate, Update: UpdateMinor, MaxFiles: 3}, People: 1},
		{Name: "delicado", When: &PolicyWhen{Author: AuthorAgent, Files: []string{"**/migrations/**", "deploy/"}}, People: 2},
		{Name: "pequeno", When: &PolicyWhen{Author: AuthorPerson, MaxFiles: 2, Files: []string{"docs/"}}, Release: PolicyAuto},
	}}
	files := func(f ...string) []string { return f }
	for _, c := range []struct {
		name   string
		change PolicyChange
		want   PolicyDecision
	}{
		{"a verified Renovate patch goes out by itself",
			PolicyChange{Author: AuthorRenovate, Update: UpdatePatch, CopyVerified: true, Files: files("go.mod", "go.sum"), FilesKnown: true},
			PolicyDecision{Policy: "parches", Auto: true}},
		{"a patch whose copy was not verified falls to the next",
			PolicyChange{Author: AuthorRenovate, Update: UpdatePatch, Files: files("go.mod", "go.sum"), FilesKnown: true},
			PolicyDecision{Policy: "menores", People: 1}},
		{"a major jump matches neither",
			PolicyChange{Author: AuthorRenovate, Update: UpdateMajor, CopyVerified: true, Files: files("go.mod"), FilesKnown: true},
			PolicyDecision{People: 1}},
		{"an unknown jump is no patch",
			PolicyChange{Author: AuthorRenovate, CopyVerified: true, Files: files("go.mod"), FilesKnown: true},
			PolicyDecision{People: 1}},
		{"too many files for menores",
			PolicyChange{Author: AuthorRenovate, Update: UpdateMinor, Files: files("a", "b", "c", "d"), FilesKnown: true},
			PolicyDecision{People: 1}},
		{"an agent's migration waits for two people",
			PolicyChange{Author: AuthorAgent, Files: files("internal/store/migrations/0096_x.sql", "internal/store/x.go"), FilesKnown: true},
			PolicyDecision{Policy: "delicado", People: 2}},
		{"an agent's change with files unknown is taken as delicate",
			PolicyChange{Author: AuthorAgent},
			PolicyDecision{Policy: "delicado", People: 2}},
		{"an agent's ordinary change asks one person",
			PolicyChange{Author: AuthorAgent, Files: files("web/src/api.ts"), FilesKnown: true},
			PolicyDecision{People: 1}},
		{"a person's small docs change goes out by itself",
			PolicyChange{Author: AuthorPerson, Files: files("docs/content/a.md"), FilesKnown: true},
			PolicyDecision{Policy: "pequeno", Auto: true}},
		{"a person's docs change with files unknown is no auto",
			PolicyChange{Author: AuthorPerson},
			PolicyDecision{People: 1}},
		{"a docs change with a file outside docs/ is not pequeno's",
			PolicyChange{Author: AuthorPerson, Files: files("docs/a.md", "api/main.go"), FilesKnown: true},
			PolicyDecision{People: 1}},
		{"an agent's change touching deploy/ is delicate",
			PolicyChange{Author: AuthorAgent, Files: files("README.md", "deploy/app.yaml"), FilesKnown: true},
			PolicyDecision{Policy: "delicado", People: 2}},
	} {
		got, ok := s.Decide(c.change)
		if !ok || got.Policy != c.want.Policy || got.Auto != c.want.Auto || got.People != c.want.People {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
	// rendimiento.yaml under an auto policy that matches: held, and says why.
	auto := &Spec{Policies: []Policy{{Name: "todo-solo", Release: PolicyAuto}}}
	if d, _ := auto.Decide(PolicyChange{Author: AuthorPerson, Files: []string{"rendimiento.yaml"}, FilesKnown: true}); d.Auto || d.People != 1 || d.Held != "spec" || d.Policy != "todo-solo" {
		t.Errorf("a change to the policies themselves: %+v", d)
	}
	if d, ok := (&Spec{}).Decide(PolicyChange{Author: AuthorAgent}); ok || d.People != 1 {
		t.Errorf("no policies: %+v %v", d, ok)
	}
}

func TestValidatePolicies(t *testing.T) {
	base := func(p ...Policy) *Spec {
		s := &Spec{Services: []Service{{Name: "web", Port: 8080}}, Policies: p}
		s.Default() // as Parse does: a size, replicas
		return s
	}
	for _, c := range []struct {
		spec *Spec
		want string
	}{
		{base(Policy{Name: "a", Release: "manual"}), `release "manual" must be auto`},
		{base(Policy{Name: "a", Release: PolicyAuto, People: 2}), "release auto asks no people"},
		{base(Policy{Name: "a", People: 4}), "people from 1 to 3"},
		{base(Policy{Name: "a", People: 1}, Policy{Name: "a", People: 1}), `"a" is repeated`},
		{base(Policy{Name: "a", When: &PolicyWhen{Update: "huge"}, People: 1}), `update "huge"`},
		{base(Policy{Name: "a", When: &PolicyWhen{Copy: "maybe"}, People: 1}), `copy "maybe" must be verified`},
		{base(Policy{Name: "a", When: &PolicyWhen{Files: []string{"../x"}}, People: 1}), "relative to the repo root"},
		{base(Policy{Name: "a", When: &PolicyWhen{Files: []string{"[x"}}, People: 1}), "relative to the repo root"},
		{base(Policy{Name: "a", When: &PolicyWhen{MaxFiles: -1}, People: 1}), "must not be negative"},
		{base(Policy{Name: "Mal", People: 1}), "lowercase DNS label"},
	} {
		err := c.spec.Validate()
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: got %v, want %q", c.spec.Policies, err, c.want)
		}
	}
	if err := base(Policy{Name: "a", When: &PolicyWhen{Author: AuthorAgent, Files: []string{"deploy/", "**/*.sql"}}, People: 2}, Policy{Name: "b", People: 1}).Validate(); err != nil {
		t.Errorf("a good one: %v", err)
	}
}
