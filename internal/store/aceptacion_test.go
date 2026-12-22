package store

import (
	"context"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/pruebas"
)

// A phrase keeps its number, and its test, while its words stay; one that
// changes gets a number no other had. What the copy said, and what a person
// looked at, show as its state.
func TestFrases(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "frases", Repo: "ejemplo/frases", DefaultBranch: "main"}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	k, err := s.CreateAgentKey(ctx, DefaultOrg, "frases", "hfrases", RoleCollaborator, nil, "ana", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	c, _ := s.TakeCargo(ctx, k.ID, "frases")
	e, err := s.CreateEncargo(ctx, Encargo{Title: "Pagar", App: app.Name, CreatedBy: "ana", Acceptance: Frases([]string{"paga", "recibo", "avisa"})})
	if err != nil {
		t.Fatal(err)
	}
	states := func(want ...string) {
		t.Helper()
		if e, err = s.Encargo(ctx, e.ID); err != nil || len(e.Acceptance) != len(want) {
			t.Fatalf("phrases %+v (%v), want %v", e.Acceptance, err, want)
		}
		for i, f := range e.Acceptance {
			if f.State != want[i] {
				t.Errorf("phrase %d %q: %s, want %s", f.N, f.Text, f.State, want[i])
			}
		}
	}
	states(FraseNada, FraseNada, FraseNada)

	if err := s.SaveFrasesTests(ctx, e.ID, app.ID, 7, 100, map[int]pruebas.Result{1: {Name: "a", Status: pruebas.Passed}, 2: {Name: "b", Status: pruebas.Failed}}); err != nil {
		t.Fatal(err)
	}
	states(FrasePaso, FraseFallo, FraseNada)
	// An older run that ends later changes nothing.
	if err := s.SaveFrasesTests(ctx, e.ID, app.ID, 7, 99, nil); err != nil {
		t.Fatal(err)
	}
	states(FrasePaso, FraseFallo, FraseNada)

	// The second one changes and the order too: the first keeps its result.
	if e, err = s.SetFrases(ctx, e.ID, "ana", []string{"recibo por correo", "paga", "avisa"}); err != nil {
		t.Fatal(err)
	}
	states(FraseNada, FrasePaso, FraseNada)
	if e.Acceptance[0].N != 4 || e.Acceptance[1].N != 1 {
		t.Fatalf("numbers %+v", e.Acceptance)
	}
	// Going back to the old words does not bring its number back.
	if e, err = s.SetFrases(ctx, e.ID, "ana", []string{"recibo", "paga", "avisa"}); err != nil || e.Acceptance[0].N != 5 {
		t.Fatalf("numbers %+v (%v)", e.Acceptance, err)
	}

	// The copy goes on to a newer commit: the result waits for its tests.
	if err := s.CopiaMade(ctx, app.ID, 7, 0, 101, "pagar"); err != nil {
		t.Fatal(err)
	}
	states(FraseNada, FraseOtraVez, FraseNada)

	// Its agent leaves one to the person, who looks at it; handing it over
	// again forgets that, since the work is another.
	if _, err := s.TakeEncargo(ctx, e.ID, k.ID, c.ID, "frases"); err != nil {
		t.Fatal(err)
	}
	if err := s.FrasesAMano(ctx, e.ID, k.ID, map[int]string{3: "llega a su teléfono"}); err != nil {
		t.Fatal(err)
	}
	states(FraseNada, FraseOtraVez, FrasePersona)
	if _, err := s.VerFrase(ctx, e.ID, 3, "ana", true); err != nil {
		t.Fatal(err)
	}
	states(FraseNada, FraseOtraVez, FraseVista)
	if e.FrasesPendientes() != 2 {
		t.Errorf("pending %d, want 2", e.FrasesPendientes())
	}
	if err := s.FrasesAMano(ctx, e.ID, k.ID, nil); err != nil {
		t.Fatal(err)
	}
	states(FraseNada, FraseOtraVez, FraseNada)
	if _, err := s.VerFrase(ctx, e.ID, 2, "ana", true); err != ErrEncargoState {
		t.Errorf("looked at one taken out: %v", err)
	}

	list, err := s.EncargosConFrases(ctx, DefaultOrg, app.Name)
	if err != nil || len(list) != 1 {
		t.Fatalf("with phrases: %v (%v)", list, err)
	}
	if _, err := s.CancelEncargo(ctx, e.ID, "ana", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetFrases(ctx, e.ID, "ana", nil); err != ErrEncargoState {
		t.Errorf("changed once dropped: %v", err)
	}
}

func TestLimpiarFrases(t *testing.T) {
	got, ok := LimpiarFrases([]string{"  a   b ", "", "a b", "c"})
	if !ok || len(got) != 2 || got[0] != "a b" {
		t.Errorf("got %q (%v)", got, ok)
	}
	if _, ok := LimpiarFrases([]string{"1", "2", "3", "4", "5", "6", "7", "8", "9"}); ok {
		t.Error("nine phrases went in")
	}
}
