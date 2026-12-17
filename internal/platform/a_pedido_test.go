package platform

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// integradores are the logins the fake forja says can merge.
var integradores = struct {
	sync.Mutex
	n map[string]bool
}{n: map[string]bool{}}

func (f *fakeGitHub) PuedeIntegrar(_ context.Context, _ int64, _, login string) (bool, error) {
	integradores.Lock()
	defer integradores.Unlock()
	return integradores.n[login], nil
}

var _ forja.Permisos = (*fakeGitHub)(nil)

func TestLeerComandoPR(t *testing.T) {
	cases := []struct {
		body  string
		ok    bool
		verbo string
		pasos string
	}{
		{"buen trabajo", false, "", ""},
		{"/rendimiento corre web:e2e", true, "corre", "web:e2e"},
		{"Gracias.\n/rendimiento corre carga:task web:e2e\nlisto", true, "corre", "carga:task,web:e2e"},
		{"/Rendimiento RUN web:e2e", true, "corre", "web:e2e"},
		{"/rendimiento lista", true, "lista", ""},
		{"/rendimiento ready", true, "lista", ""},
		{"/rendimiento borra todo", true, "borra", ""},
		{"/rendimiento", false, "", ""},
		{"ver /rendimiento corre x", false, "", ""},
	}
	for _, c := range cases {
		cmd, ok := leerComandoPR(c.body)
		if ok != c.ok || cmd.verbo != c.verbo || strings.Join(cmd.pasos, ",") != c.pasos {
			t.Errorf("%q: %v %+v", c.body, ok, cmd)
		}
	}
}

// Steps on request (encargo 173): a step with mode: manual waits on every
// run, and the run is still green; «Run now» (PedirPaso) runs it on the
// same commit and keeps what passed; «/rendimiento corre» on the pull
// request does the same for people of the repository; «/rendimiento lista»
// climbs the branch to «Lista para integrar», only for whoever can merge.
func TestAPedido(t *testing.T) {
	p, fake, exec, _ := setup(t)
	ctx := context.Background()
	yaml := `services:
  - name: web
    path: web
    test: {image: node:20, command: npm test}
tasks:
  - name: carga
    image: node:20
    command: npm run carga
    mode: manual
  - name: e2e
    image: node:20
    command: npm run e2e
    after: [web]
    from: ready
`
	sha := strings.Repeat("a", 40)
	fake.files[sha] = fstest.MapFS{"rendimiento.yaml": {Data: []byte(yaml)}}
	sp, err := spec.Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	const repo = "p0dxD/a-pedido"
	if _, err := p.Onboard(ctx, OnboardRequest{Installation: 7, Repo: repo, DefaultBranch: "main", Name: "a-pedido", Spec: *sp}, false); err != nil {
		t.Fatal(err)
	}
	ran := func() string {
		exec.mu.Lock()
		defer exec.mu.Unlock()
		r := append([]string(nil), exec.ran...)
		sort.Strings(r)
		exec.ran = nil
		return strings.Join(r, ",")
	}
	step := func(r *store.Run, id string) store.Step {
		for _, st := range r.Steps {
			if st.ID == id {
				return st
			}
		}
		t.Fatalf("no step %s in %+v", id, r.Steps)
		return store.Step{}
	}

	// 1. A push with no pull request: carga waits on request, e2e for «Lista».
	runs, err := p.HandlePush(ctx, PushEvent{Installation: 7, Repo: repo, Branch: "pide", SHA: sha})
	if err != nil || len(runs) != 1 {
		t.Fatalf("push: %v %v", runs, err)
	}
	r := waitRun(t, p, runs[0].ID)
	if got := ran(); got != "web:build,web:test" {
		t.Fatalf("the push ran %s", got)
	}
	carga := step(r, "carga:task")
	if r.Status != store.RunSucceeded || carga.Status != "waiting" || !carga.APedido || !strings.HasPrefix(carga.Message, "on request") {
		t.Fatalf("after the push: %s %+v", r.Status, carga)
	}

	// 2. «Run now» on carga: it runs alone, on the same run.
	if _, err := p.PedirPaso(ctx, r.ID, "carga:task", "ana"); err != nil {
		t.Fatal(err)
	}
	r = waitRun(t, p, r.ID)
	if got := ran(); got != "carga:task" {
		t.Fatalf("«Run now» ran %s", got)
	}
	carga = step(r, "carga:task")
	if r.Status != store.RunSucceeded || carga.Status != "succeeded" || carga.PedidoPor != "ana" || step(r, "e2e:task").Status != "waiting" {
		t.Fatalf("after «Run now»: %s %+v %+v", r.Status, carga, step(r, "e2e:task"))
	}
	var no *NoPedible
	if _, err := p.PedirPaso(ctx, r.ID, "carga:task", "ana"); !errors.As(err, &no) {
		t.Fatalf("a step that already ran was asked for again: %v", err)
	}
	if _, err := p.PedirPaso(ctx, r.ID, "web:test", "ana"); !errors.As(err, &no) {
		t.Fatalf("a step that does not wait was asked for: %v", err)
	}

	// 3. The pull request: a stranger cannot ask for steps, nor climb it.
	pr := forja.Change{Number: 52, State: "open"}
	pr.Head.Ref, pr.Head.SHA, pr.Base.Ref = "pide", sha, "main"
	fake.mu.Lock()
	fake.pulls = append(fake.pulls, pr)
	fake.said = nil
	fake.mu.Unlock()
	said := func() string {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		var out []string
		for _, s := range fake.said {
			out = append(out, s)
		}
		fake.said = nil
		return strings.Join(out, "\n")
	}
	p.ComentarioPR(ctx, forja.Comentario{Installation: 7, Repo: repo, Number: 52, Body: "/rendimiento corre e2e:task", Author: "visita", Association: "NONE"})
	if got := said(); !strings.Contains(got, "only people of the repository") {
		t.Fatalf("a stranger's request: %q", got)
	}
	p.ComentarioPR(ctx, forja.Comentario{Installation: 7, Repo: repo, Number: 52, Body: "/rendimiento lista", Author: "colega", Association: "MEMBER"})
	if got := said(); !strings.Contains(got, "only people who can merge") {
		t.Fatalf("«lista» from someone who cannot merge: %q", got)
	}
	if again, _ := p.Store.GetRun(ctx, r.ID); again.Status != store.RunSucceeded || again.ListaPor != "" {
		t.Fatalf("a refused command changed the run: %s %q", again.Status, again.ListaPor)
	}
	p.ComentarioPR(ctx, forja.Comentario{Installation: 7, Repo: repo, Number: 52, Body: "/rendimiento corre e2e:task", Author: "bot", Bot: true, Association: "MEMBER"})
	if got := said(); got != "" {
		t.Fatalf("a bot's comment was answered: %q", got)
	}

	// 4. Someone who can merge says it is ready: e2e runs, on the same run.
	integradores.Lock()
	integradores.n["dueña"] = true
	integradores.Unlock()
	p.ComentarioPR(ctx, forja.Comentario{Installation: 7, Repo: repo, Number: 52, Body: "/rendimiento lista", Author: "dueña", Association: "OWNER"})
	if got := said(); !strings.Contains(got, "climbed the branch to «Ready to integrate»") {
		t.Fatalf("«lista»: %q", got)
	}
	r = waitRun(t, p, r.ID)
	if got := ran(); got != "e2e:task" {
		t.Fatalf("«lista» ran %s", got)
	}
	if r.Status != store.RunSucceeded || r.Peldano != spec.RungReady || r.ListaPor != "dueña" || step(r, "e2e:task").Status != "succeeded" {
		t.Fatalf("after «lista»: %s %d %q %+v", r.Status, r.Peldano, r.ListaPor, step(r, "e2e:task"))
	}
	if _, err := p.ListaRama(ctx, r.ID, "dueña"); !errors.As(err, &no) {
		t.Fatalf("a run on «Lista» climbed again: %v", err)
	}
}
