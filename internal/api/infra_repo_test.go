package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// «Infraestructura» for an encargo of no app: an administrator says so,
// chooses the repository it is done in, and sends it; until there is one it
// answers what is missing. A collaborator reads it and changes nothing.
func TestInfrastructureEncargo(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	gh, err := e.s.GitHub.Get()
	if err != nil {
		t.Fatal(err)
	}
	gh.BaseURL = githubDeCuentas(t).URL
	if err := e.store.SetMember(ctx, store.DefaultOrg, "ana", store.MemberCollaborator, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	if err := e.store.SetCodeAgent(ctx, store.DefaultOrg, store.CodeAgentAsked, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	me, ana := e.session(t, "p0dxD"), e.session(t, "ana")
	enc, err := e.store.CreateEncargo(ctx, store.Encargo{Title: "Actualizar los nodos", CreatedBy: "p0dxD", OrgID: store.DefaultOrg})
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/encargos/%d", enc.ID)
	send := fmt.Sprintf(`{"ids":[%d]}`, enc.ID)
	const repo = `{"forja":"github","installation":1,"repo":"p0dxD/huerta","defaultBranch":"main"}`

	if r, body := e.do(t, "POST", path+"/app", `{"infra":true,"app":"tienda"}`, me, nil); r.StatusCode != 400 {
		t.Fatalf("an app and the infrastructure: %d %s", r.StatusCode, body)
	}
	if r, _ := e.do(t, "POST", path+"/app", `{"infra":true}`, ana, nil); r.StatusCode != 403 {
		t.Fatalf("a collaborator said so: %d", r.StatusCode)
	}
	if r, body := e.do(t, "POST", path+"/app", `{"infra":true}`, me, nil); r.StatusCode != 200 || !strings.Contains(body, `"infra":true`) {
		t.Fatalf("said to be about the infrastructure: %d %s", r.StatusCode, body)
	}

	// No repository yet.
	if r, body := e.do(t, "POST", "/api/encargos/do", send, me, nil); r.StatusCode != 409 || !strings.Contains(body, "no repository yet") {
		t.Fatalf("sent with no repository: %d %s", r.StatusCode, body)
	}
	if r, _ := e.do(t, "PUT", "/api/ia/repo-infra", repo, ana, nil); r.StatusCode != 403 {
		t.Fatalf("a collaborator chose it: %d", r.StatusCode)
	}
	for name, c := range map[string]struct {
		body string
		want int
	}{
		"another account's": {`{"installation":1,"repo":"bea/huerta","defaultBranch":"main"}`, 403},
		"no branch":         {`{"installation":1,"repo":"p0dxD/huerta"}`, 400},
	} {
		if r, body := e.do(t, "PUT", "/api/ia/repo-infra", c.body, me, nil); r.StatusCode != c.want {
			t.Fatalf("%s: %d %s", name, r.StatusCode, body)
		}
	}
	if r, body := e.do(t, "PUT", "/api/ia/repo-infra", repo, me, nil); r.StatusCode != 200 || !strings.Contains(body, `"repo":"p0dxD/huerta"`) {
		t.Fatalf("chosen: %d %s", r.StatusCode, body)
	}
	_, body := e.do(t, "GET", "/api/encargos/cola", "", me, nil)
	var cola Cola
	if err := json.Unmarshal([]byte(body), &cola); err != nil || cola.InfraRepo != "p0dxD/huerta" {
		t.Fatalf("the queue says %q (%v)", cola.InfraRepo, err)
	}

	// A collaborator reads it and does nothing to it.
	if r, _ := e.do(t, "GET", path, "", ana, nil); r.StatusCode != 200 {
		t.Fatalf("a collaborator reads it: %d", r.StatusCode)
	}
	for what, c := range map[string][2]string{
		"sent":    {"/api/encargos/do", send},
		"dropped": {path + "/cancel", `{}`},
		"routed":  {path + "/route", `{"route":"platform"}`},
		"asked":   {"/api/encargos", `{"title":"Otro","infra":true}`},
	} {
		if r, body := e.do(t, "POST", c[0], c[1], ana, nil); r.StatusCode != 403 {
			t.Fatalf("%s by a collaborator: %d %s", what, r.StatusCode, body)
		}
	}
	if r, body := e.do(t, "POST", "/api/encargos/do", send, me, nil); r.StatusCode != 200 || !strings.Contains(body, `"sent":1`) {
		t.Fatalf("sent: %d %s", r.StatusCode, body)
	}
	if r, body := e.do(t, "POST", "/api/encargos", `{"title":"Rotar los certificados","infra":true}`, me, nil); r.StatusCode != 201 || !strings.Contains(body, `"infra":true`) {
		t.Fatalf("asked for one: %d %s", r.StatusCode, body)
	}

	// An app's repository is that app's.
	sp := spec.Spec{Services: []spec.Service{{Name: "web", Port: 8080}}}
	sp.Default()
	if err := e.store.CreateApp(ctx, &store.App{Name: "huerta-infra", Repo: "p0dxD/huerta", DefaultBranch: "main", Spec: sp}); err != nil {
		t.Fatal(err)
	}
	if r, body := e.do(t, "PUT", "/api/ia/repo-infra", repo, me, nil); r.StatusCode != 409 || !strings.Contains(body, "app") {
		t.Fatalf("an app's repository: %d %s", r.StatusCode, body)
	}
	if r, body := e.do(t, "PUT", "/api/ia/repo-infra", `{"repo":""}`, me, nil); r.StatusCode != 200 || !strings.Contains(body, `"repo":""`) {
		t.Fatalf("taken back: %d %s", r.StatusCode, body)
	}
}
