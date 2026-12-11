package platform

import "testing"

// A branch named the platform's way carries its encargo's number.
func TestEncargoEnRama(t *testing.T) {
	for rama, want := range map[string]string{
		"feature/encargo-119-bitacora-encadenada": "119",
		"encargo-7":           "7",
		"feature/encargos-12": "",
		"fix/encargo-x":       "",
	} {
		got := ""
		if m := encargoEnRama.FindStringSubmatch(rama); m != nil {
			got = m[1]
		}
		if got != want {
			t.Errorf("encargoEnRama(%q) = %q, want %q", rama, got, want)
		}
	}
}
