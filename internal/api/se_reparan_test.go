package api

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/problems"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// The list of problems that repair themselves: anyone sees it, an
// administrator adds a message (and its quiet problems close at once), takes
// a built-in one out and puts it back.
func TestSeReparan(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	if err := e.store.SetMember(ctx, store.DefaultOrg, "colabora-reparan", store.MemberCollaborator, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	admin, colabora := e.session(t, "p0dxD"), e.session(t, "colabora-reparan")
	hace := time.Now().Add(-time.Hour)
	if err := e.store.RecordProblem(ctx, store.Problem{Fingerprint: "dns-1", Level: "WARN", Message: "dns: lookup failed", LastAt: hace}); err != nil {
		t.Fatal(err)
	}
	lista := func(body string) []SeReparaView {
		t.Helper()
		var l []SeReparaView
		if err := json.Unmarshal([]byte(body), &l); err != nil {
			t.Fatalf("%v: %s", err, body)
		}
		return l
	}
	r, body := e.do(t, "GET", "/api/problems/se-reparan", "", colabora, nil)
	if l := lista(body); r.StatusCode != 200 || len(l) != len(problems.Retried) || !l[0].DeSiempre {
		t.Fatalf("as it comes: %d %s", r.StatusCode, body)
	}
	if r, _ := e.do(t, "PUT", "/api/problems/se-reparan", `{"mensaje":"dns: lookup failed","seRepara":true}`, colabora, nil); r.StatusCode != 403 {
		t.Fatalf("a collaborator changed it: %d", r.StatusCode)
	}
	r, body = e.do(t, "PUT", "/api/problems/se-reparan", `{"mensaje":"dns: lookup failed","seRepara":true}`, admin, nil)
	if l := lista(body); r.StatusCode != 200 || l[0].Mensaje != "dns: lookup failed" || l[0].DeSiempre || l[0].Por != "p0dxD" || l[0].Cerrados != 1 {
		t.Fatalf("added: %d %s", r.StatusCode, body)
	}
	if n, _ := e.store.OpenProblems(ctx); n != 0 {
		t.Fatalf("its quiet problem stays open: %d", n)
	}
	// A built-in one taken out stays listed, to put back.
	_, body = e.do(t, "PUT", "/api/problems/se-reparan", `{"mensaje":"claim run","seRepara":false}`, admin, nil)
	sr, _ := e.store.GetSeReparan(ctx)
	if len(sr.Quitados) != 1 || sr.Quitados[0].Mensaje != "claim run" {
		t.Fatalf("taken out: %+v", sr)
	}
	for _, v := range lista(body) {
		if v.Mensaje == "claim run" && !v.Quitado {
			t.Fatalf("not shown as taken out: %s", body)
		}
	}
	e.do(t, "PUT", "/api/problems/se-reparan", `{"mensaje":"claim run","seRepara":true}`, admin, nil)
	e.do(t, "PUT", "/api/problems/se-reparan", `{"mensaje":"dns: lookup failed","seRepara":false}`, admin, nil)
	if sr, _ := e.store.GetSeReparan(ctx); len(sr.Quitados) != 0 || len(sr.Agregados) != 0 {
		t.Fatalf("back as it comes: %+v", sr)
	}
	if r, _ := e.do(t, "PUT", "/api/problems/se-reparan", `{"mensaje":"  "}`, admin, nil); r.StatusCode != 400 {
		t.Fatalf("an empty message: %d", r.StatusCode)
	}
}
