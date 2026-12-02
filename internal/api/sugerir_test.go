package api

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/store"
	"github.com/rendimiento-ai/rendimiento/internal/sugerir"
)

// «Sugerir» (encargo 128): administrators read what the last two weeks say
// of the capacity; it changes nothing. A collaborator may not.
func TestSugerirCapacidad(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	if err := e.store.SetMember(ctx, store.DefaultOrg, "colabora-sugerir", store.MemberCollaborator, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	admin, colabora := e.session(t, "p0dxD"), e.session(t, "colabora-sugerir")
	before, _ := e.store.GetCapacity(ctx)
	r, body := e.do(t, "GET", "/api/environment/capacity/sugerir", "", admin, nil)
	var got sugerir.Resultado
	if r.StatusCode != 200 || json.Unmarshal([]byte(body), &got) != nil || got.Nodos == nil || got.Sugerencias == nil || got.Desde.IsZero() {
		t.Fatalf("suggest: %d %s", r.StatusCode, body)
	}
	if after, _ := e.store.GetCapacity(ctx); after.ParallelRuns != before.ParallelRuns || after.UpdatedBy != before.UpdatedBy {
		t.Fatalf("suggesting changed the capacity: %+v", after)
	}
	if r, _ := e.do(t, "GET", "/api/environment/capacity/sugerir", "", colabora, nil); r.StatusCode != 403 {
		t.Fatalf("a collaborator: %d", r.StatusCode)
	}
}
