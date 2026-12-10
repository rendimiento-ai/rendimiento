package platform

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// A push to the default branch with the very files a branch's run passed
// does not run its tests again: it builds, runs the tasks of deploys only,
// and says which run passed the rest. Other files run everything.
func TestProbadoUnaVez(t *testing.T) {
	p, fake, exec, _ := setup(t)
	ctx := context.Background()
	yaml := `services:
  - name: ui
    path: ui
    test: {image: node:20, command: npm test}
tasks:
  - name: revisa
    image: node:20
    command: npm run lint
    when: always
  - name: movil
    image: node:20
    path: movil
    command: npm test
    when: always
  - name: avisa
    image: alpine:3
    command: echo hola
    when: deploy
`
	sha := func(c byte) string { return strings.Repeat(string(c), 40) }
	tree := fstest.MapFS{"rendimiento.yaml": {Data: []byte(yaml)}}
	for _, c := range "1234" {
		fake.files[sha(byte(c))] = tree
	}
	fake.files["main"] = tree
	fake.mu.Lock()
	fake.changed = map[string][]string{
		sha('1') + "..." + sha('2'): {}, // the same files, either way
		sha('2') + "..." + sha('1'): {},
		"main..." + sha('4'):        {"docs/uso.md"},
	}
	fake.mu.Unlock()
	sp, _ := spec.Parse([]byte(yaml))
	if _, err := p.Onboard(ctx, OnboardRequest{Installation: 7, Repo: "p0dxD/una-vez", DefaultBranch: "main", Name: "una-vez", Spec: *sp}, false); err != nil {
		t.Fatal(err)
	}
	push := func(branch string, c byte) (*store.Run, []string) {
		t.Helper()
		exec.mu.Lock()
		exec.ran = nil
		exec.mu.Unlock()
		runs, err := p.HandlePush(ctx, PushEvent{Installation: 7, Repo: "p0dxD/una-vez", Branch: branch, SHA: sha(c)})
		if err != nil || len(runs) != 1 {
			t.Fatalf("push to %s: %v %v", branch, runs, err)
		}
		r := waitRun(t, p, runs[0].ID)
		if r.Status != store.RunSucceeded {
			t.Fatalf("run of %s: %s %q", branch, r.Status, r.Message)
		}
		exec.mu.Lock()
		defer exec.mu.Unlock()
		ran := append([]string(nil), exec.ran...)
		sort.Strings(ran)
		return r, ran
	}

	branch, ran := push("lista", '1')
	if got := strings.Join(ran, ","); !strings.Contains(got, "ui:test") || !strings.Contains(got, "revisa:task") || !strings.Contains(got, "movil:task") {
		t.Fatalf("the branch ran %v", ran)
	}
	r, ran := push("main", '2')
	if got := strings.Join(ran, ","); got != "avisa:task,ui:build" {
		t.Fatalf("the default branch with the same files ran %v", got)
	}
	for _, st := range r.Steps {
		if (st.ID == "ui:test" || st.ID == "revisa:task") && (st.Status != "skipped" || !strings.Contains(st.Message, "#"+strconv.FormatInt(branch.ID, 10))) {
			t.Fatalf("%s: %s %q", st.ID, st.Status, st.Message)
		}
	}
	if _, ran = push("main", '3'); strings.Join(ran, ",") != "avisa:task,movil:task,revisa:task,ui:build,ui:test" {
		t.Fatalf("other files ran %v", ran)
	}

	// A branch that does not touch movil/ skips its task; a task of the
	// whole repository (revisa) runs.
	docs, ran := push("solo-docs", '4')
	if got := strings.Join(ran, ","); strings.Contains(got, "movil:task") || !strings.Contains(got, "revisa:task") {
		t.Fatalf("a branch of docs ran %v", got)
	}
	for _, st := range docs.Steps {
		if st.ID == "movil:task" && (st.Status != "skipped" || !strings.Contains(st.Message, "movil")) {
			t.Fatalf("movil on a branch of docs: %s %q", st.Status, st.Message)
		}
	}
}
