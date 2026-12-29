package platform

import (
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/mezcla"
)

// The places of a conflict, with each side's lines and where they start in
// the branch's file; marks a file has of its own are its text.
func TestLugaresDelChoque(t *testing.T) {
	base := "uno\ndos\ntres\ncuatro\ncinco\nseis\n"
	ours := "nuevo\nuno\nDOS rama\ntres\ncuatro\ncinco\nSEIS rama\n"
	theirs := "uno\nDOS principal\ntres\ncuatro\ncinco\nSEIS principal\nsiete\n"
	merged, conflict, ok := mezcla.Merge([]byte(base), []byte(ours), []byte(theirs), marcaRama, marcaMain)
	if !ok || !conflict {
		t.Fatalf("no conflict: %s", merged)
	}
	got := lugares(string(merged))
	if len(got) != 2 {
		t.Fatalf("places %+v in\n%s", got, merged)
	}
	if !strings.Contains(got[0].Branch, "DOS rama") || got[0].Main == "" || strings.Contains(got[0].Main, "rama") {
		t.Fatalf("the first place: %+v", got[0])
	}
	if got[1].Line != 7 || got[1].Branch != "SEIS rama" || got[1].Main != "SEIS principal\nsiete" {
		t.Fatalf("the second place: %+v", got[1])
	}
	if l := lugares("<<<<<<< HEAD\na\n=======\nb\n>>>>>>> otra\n"); l != nil {
		t.Fatalf("a file's own marks were read as a conflict: %+v", l)
	}
	largo := strings.Repeat("x\n", 40)
	l := lugares("<<<<<<< " + marcaRama + "\n" + largo + "=======\ny\n>>>>>>> " + marcaMain + "\n")
	if len(l) != 1 || !l[0].Cut || strings.Count(l[0].Branch, "x") != choqueLineas {
		t.Fatalf("a long side is cut: %+v", l)
	}
}
