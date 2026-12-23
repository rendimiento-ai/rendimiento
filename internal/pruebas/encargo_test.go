package pruebas

import "testing"

// Each phrase takes the worst of its tests, and another encargo's say
// nothing of this one.
func TestDeEncargo(t *testing.T) {
	got := DeEncargo([]Result{
		{Name: "pagos › " + Marca(212, 1) + " paga con tarjeta", Status: Passed},
		{Name: "[móvil] › pagos › [encargo 212.1] paga con tarjeta", Status: Failed},
		{Name: "[encargo 212.2] [encargo 212.3] llega el recibo", Status: Passed},
		{Name: "[encargo 21.4] otro encargo", Status: Passed},
		{Name: "[encargo 212.4] saltada", Status: "skipped"},
		{Name: "encargo 212.5 sin marca", Status: Passed},
	}, 212)
	want := map[int]string{1: Failed, 2: Passed, 3: Passed, 4: "skipped"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for n, st := range want {
		if got[n].Status != st {
			t.Errorf("phrase %d: %q, want %q", n, got[n].Status, st)
		}
	}
}
