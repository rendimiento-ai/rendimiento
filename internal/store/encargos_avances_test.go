package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

// An agent's avances go to its encargo's history with their branch; only
// the agent that has it tells them. The work shows its last avance, its
// branch's last run, and no news after SinNoticiasTras; a person lets it go.
func TestEncargoAvances(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	k1, err := s.CreateAgentKey(ctx, DefaultOrg, "fuera-uno", "ha1", RoleCollaborator, nil, "p0dxD", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	k2, _ := s.CreateAgentKey(ctx, DefaultOrg, "fuera-dos", "ha2", RoleCollaborator, nil, "p0dxD", time.Now().Add(time.Hour))
	c1, _ := s.TakeCargo(ctx, k1.ID, "avanzar")
	var appID int64
	if err := s.pool.QueryRow(ctx, `INSERT INTO apps (name, repo, installation_id, spec) VALUES ('avanza', 'x/avanza', 1, '{}') RETURNING id`).Scan(&appID); err != nil {
		t.Fatal(err)
	}
	e, err := s.CreateEncargo(ctx, Encargo{Title: "Arreglar la taquilla", App: "avanza", CreatedBy: "p0dxD"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AvanceEncargo(ctx, e.ID, k1.ID, "fuera-uno", "antes de tomarlo", ""); !errors.Is(err, ErrEncargoState) {
		t.Fatalf("an avance of an encargo nobody has: %v", err)
	}
	if e, err = s.TakeEncargo(ctx, e.ID, k1.ID, c1.ID, "fuera-uno"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AvanceEncargo(ctx, e.ID, k2.ID, "fuera-dos", "no es mío", ""); !errors.Is(err, ErrEncargoState) {
		t.Fatalf("another agent's avance: %v", err)
	}
	if e, err = s.AvanceEncargo(ctx, e.ID, k1.ID, "fuera-uno", "Plan: leer colocar.", ""); err != nil {
		t.Fatal(err)
	}
	if e, err = s.AvanceEncargo(ctx, e.ID, k1.ID, "fuera-uno", "Subí la rama.", "arreglo-taquilla"); err != nil {
		t.Fatal(err)
	}
	if av := e.Avances("fuera-uno"); len(av) != 2 || av[1].Rama != "arreglo-taquilla" || av[0].Note != "Plan: leer colocar." {
		t.Fatalf("avances: %+v", av)
	}
	if e.RamaDeTrabajo() != "arreglo-taquilla" {
		t.Fatalf("its branch: %s", e.RamaDeTrabajo())
	}

	// A run of its branch is news; long after, with nothing new, there is none.
	if _, err := s.pool.Exec(ctx, `INSERT INTO runs (app_id, sha, branch, event, deploy, status) VALUES ($1, 'a1', 'arreglo-taquilla', 'push', false, 'succeeded')`, appID); err != nil {
		t.Fatal(err)
	}
	fuera, err := s.TrabajoDeFuera(ctx, DefaultOrg, "agente de código", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var w *EncargoTrabajo
	for i := range fuera {
		if fuera[i].ID == e.ID {
			w = &fuera[i]
		}
	}
	if w == nil || w.Avances != 2 || w.UltimoAvance == nil || w.UltimoAvance.Note != "Subí la rama." || w.Ejecucion == nil || w.Ejecucion.Status != RunSucceeded || w.SinNoticias {
		t.Fatalf("its work: %+v", w)
	}
	if later, _ := s.TrabajoDe(ctx, e, time.Now().Add(2*time.Hour)); !later.SinNoticias {
		t.Fatalf("two hours later: %+v", later)
	}
	if skip, _ := s.TrabajoDeFuera(ctx, DefaultOrg, "fuera-uno", time.Now()); len(skip) != 0 {
		for _, x := range skip {
			if x.ID == e.ID {
				t.Fatal("the skipped agent's work")
			}
		}
	}

	// A person lets it go: pending again, with why.
	if e, err = s.SoltarPorPersona(ctx, e.ID, "p0dxD", "sin noticias"); err != nil || e.Status != EncargoPending || e.KeyID != nil {
		t.Fatalf("let go: %+v %v", e, err)
	}
	if l := e.Log[len(e.Log)-1]; l.What != "released" || l.Who != "p0dxD" || l.Note != "sin noticias" {
		t.Fatalf("its history: %+v", l)
	}
	if _, err := s.SoltarPorPersona(ctx, e.ID, "p0dxD", ""); !errors.Is(err, ErrEncargoState) {
		t.Fatalf("let go twice: %v", err)
	}
}
