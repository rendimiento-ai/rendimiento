package store

import (
	"context"
	"errors"
	"testing"
)

// The limit of deliveries waiting (Ruta 272): at the limit, the coding
// agent takes no more encargos of that app, unless a person sent one now.
func TestTopeDeEntregas(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	antes, err := s.GetCapacity(ctx)
	if err != nil {
		t.Fatal(err)
	}
	org, err := s.CreateOrg(ctx, "tope-org", "Tope", "p0dxD")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = s.SetCodeAgent(context.Background(), org.ID, CodeAgentOff, "p0dxD")
		_ = s.SaveCapacity(context.Background(), antes, "p0dxD")
	})
	_ = s.SetCodeAgent(ctx, org.ID, CodeAgentAuto, "p0dxD")
	key, err := s.SystemKey(ctx, org.ID, "agente de código")
	if err != nil {
		t.Fatal(err)
	}
	cg, _ := s.TakeCargo(ctx, key.ID, "tope")
	listo, _ := s.CreateEncargo(ctx, Encargo{Title: "tope-entregado", App: "tope-app", CreatedBy: "p0dxD", OrgID: org.ID})
	siguiente, _ := s.CreateEncargo(ctx, Encargo{Title: "tope-siguiente", App: "tope-app", CreatedBy: "p0dxD", OrgID: org.ID})
	_ = s.SaveEstimate(ctx, listo.ID, 1, 110_000, "", RoutePlatform, "")
	_ = s.SaveEstimate(ctx, siguiente.ID, 1, 110_000, "", RoutePlatform, "")
	if _, err := s.TakeEncargo(ctx, listo.ID, key.ID, cg.ID, "agente de código"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeliverEncargo(ctx, listo.ID, key.ID, "agente de código", "hecho", nil); err != nil {
		t.Fatal(err)
	}
	next := func() int64 {
		e, err := s.EncargoForCoder(ctx)
		if errors.Is(err, ErrNotFound) {
			return 0
		}
		if err != nil {
			t.Fatal(err)
		}
		if e.OrgID != org.ID {
			return 0 // another test's: not this one's business
		}
		return e.ID
	}

	if esperando, tope, err := s.TopeDeApp(ctx, org.ID, "tope-app"); err != nil || esperando != 1 || tope != DefaultWaitingPerApp {
		t.Fatalf("waiting %d of %d (%v)", esperando, tope, err)
	}
	if got := next(); got != siguiente.ID {
		t.Fatalf("under the limit: got %d, want %d", got, siguiente.ID)
	}
	if err := s.SaveCapacity(ctx, Capacity{WaitingPerApp: 1}, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	if got := next(); got != 0 {
		t.Fatalf("at the limit: got %d", got)
	}
	// A person sends it now: it goes, limit or not.
	if n, err := s.DoEncargos(ctx, org.ID, []int64{siguiente.ID}, "p0dxD"); err != nil || n != 1 {
		t.Fatalf("sent %d (%v)", n, err)
	}
	if got := next(); got != siguiente.ID {
		t.Fatalf("sent now: got %d", got)
	}
	if err := s.SaveCapacity(ctx, Capacity{WaitingPerApp: -1}, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	if _, tope, _ := s.TopeDeApp(ctx, org.ID, "tope-app"); tope != 0 {
		t.Fatalf("no limit: %d", tope)
	}
}
