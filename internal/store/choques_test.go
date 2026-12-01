package store

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/choques"
)

// What merging two commits gave is kept by pair, in either order; a pair
// nobody read in 30 days is forgotten; and an app's delivered encargos are
// the ones waiting for a person, of that app only.
func TestChoques(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	org, err := s.CreateOrg(ctx, "choques-org", "Choques", "p0dxD")
	if err != nil {
		t.Fatal(err)
	}
	app := &App{Name: "choques", Repo: "p0dxD/choques", DefaultBranch: "main", OrgID: org.ID}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	a, b, c := "aaaa", "bbbb", "cccc"
	if err := s.GuardarChoque(ctx, app.ID, b, a, 0, 0, choques.Result{Base: "0000", Files: []string{"x.go"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.GuardarChoque(ctx, app.ID, a, c, 0, 0, choques.Result{Base: "0000"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Choques(ctx, app.ID, [][2]string{{a, b}, {c, a}, {b, c}})
	if err != nil {
		t.Fatal(err)
	}
	if r := got[[2]string{a, b}]; r.Base != "0000" || !slices.Equal(r.Files, []string{"x.go"}) || time.Since(r.At) > time.Minute {
		t.Fatalf("a-b %+v", r)
	}
	if r, ok := got[[2]string{a, c}]; !ok || len(r.Files) != 0 || r.Files == nil {
		t.Fatalf("a-c %+v (%v)", r, ok)
	}
	if _, ok := got[[2]string{b, c}]; ok || len(got) != 2 {
		t.Fatalf("a pair never worked out is known: %+v", got)
	}
	// Worked out again (the forja said something else): the new answer.
	if err := s.GuardarChoque(ctx, app.ID, a, b, 0, 0, choques.Result{Why: choques.WhyTooMany}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Choques(ctx, app.ID, [][2]string{{a, b}}); got[[2]string{a, b}].Why != choques.WhyTooMany || len(got[[2]string{a, b}].Files) != 0 {
		t.Fatalf("again %+v", got)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE choques SET usado = now() - interval '31 days' WHERE app_id = $1 AND b_sha = $2`, app.ID, c); err != nil {
		t.Fatal(err)
	}
	if n, err := s.OlvidarChoques(ctx); err != nil || n != 1 {
		t.Fatalf("forgot %d (%v)", n, err)
	}
	if got, _ := s.Choques(ctx, app.ID, [][2]string{{a, b}, {a, c}}); len(got) != 1 {
		t.Fatalf("after forgetting %+v", got)
	}

	// Delivered encargos: of the app, waiting for review, the oldest first.
	key, _ := s.SystemKey(ctx, org.ID, "agente de código")
	cg, _ := s.TakeCargo(ctx, key.ID, "choques")
	var made []int64
	for _, a := range []string{"choques", "otra", "choques", "choques"} {
		e, _ := s.CreateEncargo(ctx, Encargo{Title: "choques-" + a, App: a, CreatedBy: "p0dxD", OrgID: org.ID})
		made = append(made, e.ID)
	}
	for _, id := range made[:3] {
		if _, err := s.TakeEncargo(ctx, id, key.ID, cg.ID, "agente de código"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.DeliverEncargo(ctx, id, key.ID, "agente de código", "listo", []string{"feature/x"}); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.EncargosEntregados(ctx, org.ID, "choques")
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, e := range list {
		ids = append(ids, e.ID)
	}
	if !slices.Equal(ids, []int64{made[0], made[2]}) || list[0].Links[0] != "feature/x" {
		t.Fatalf("delivered %v, want %v", ids, []int64{made[0], made[2]})
	}

	// Once one is reviewed (merged), the others' kept conflicts with it are
	// what the default branch brought them; one that was clean with it, or
	// with an encargo not reviewed, is not.
	r1, r3, r4 := "d001", "d003", "d004"
	_ = s.GuardarChoque(ctx, app.ID, r3, r1, made[2], made[0], choques.Result{Base: "0000", Files: []string{"AlertService.java"}})
	_ = s.GuardarChoque(ctx, app.ID, r1, r4, made[0], made[3], choques.Result{Base: "0000"})
	_ = s.GuardarChoque(ctx, app.ID, r3, r4, made[2], made[3], choques.Result{Base: "0000", Files: []string{"y.go"}})
	if p, err := s.ChoquesPrevios(ctx, app.ID, []string{r3, r4}); err != nil || len(p) != 0 {
		t.Fatalf("before any review %+v (%v)", p, err)
	}
	if _, err := s.ReviewEncargo(ctx, made[0], "p0dxD", true, ""); err != nil {
		t.Fatal(err)
	}
	p, err := s.ChoquesPrevios(ctx, app.ID, []string{r3, r4})
	if err != nil || len(p) != 1 || p[0].SHA != r3 || p[0].Encargo != made[0] || !slices.Equal(p[0].Files, []string{"AlertService.java"}) {
		t.Fatalf("after the review %+v (%v)", p, err)
	}

	// Asking its agent to update the branch: a comment of the person, and
	// whether it was answered.
	com, err := s.PedirActualizar(ctx, org.ID, made[2], r3, "p0dxD", "Actualice su rama")
	if err != nil || com.EncargoID == nil || *com.EncargoID != made[2] || com.Author != "p0dxD" {
		t.Fatalf("asked %+v (%v)", com, err)
	}
	ped, err := s.PedidosActualizar(ctx, []int64{made[2], made[3]})
	if err != nil || len(ped) != 1 || ped[made[2]].SHA != r3 || ped[made[2]].AnsweredAt != nil {
		t.Fatalf("requests %+v (%v)", ped, err)
	}
	if _, err := s.ResponderComentario(ctx, org.ID, com.ID, key.ID, "agente de código", "La actualizo"); err != nil {
		t.Fatal(err)
	}
	if ped, _ := s.PedidosActualizar(ctx, []int64{made[2]}); ped[made[2]].AnsweredAt == nil {
		t.Fatalf("not answered %+v", ped)
	}
	if _, err := s.PedirActualizar(ctx, org.ID, made[2], "d005", "p0dxD", "Otra vez"); err != nil {
		t.Fatal(err)
	}
	if ped, _ := s.PedidosActualizar(ctx, []int64{made[2]}); ped[made[2]].SHA != "d005" || ped[made[2]].AnsweredAt != nil {
		t.Fatalf("asked again %+v", ped)
	}
}
