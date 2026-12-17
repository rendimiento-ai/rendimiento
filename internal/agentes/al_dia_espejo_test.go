package agentes

import (
	"context"
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/osv/osvtest"
	"github.com/rendimiento-ai/rendimiento/internal/paquetes"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Al día in the mode «nothing external» (encargo 169): the mirror of OSV at
// home finds the advisory on the version kept with no connection outside,
// says the date of its dump, and an ecosystem with no dump is said not
// looked at.
func TestAlDiaAvisosDelEspejo(t *testing.T) {
	espejo := osvtest.Espejo(t, map[string]map[string]string{
		"PyPI": {"PYSEC-2024-1.json": `{"id": "PYSEC-2024-1", "modified": "2026-12-02T00:00:00Z", "summary": "Code execution",
			"affected": [{"package": {"name": "pandas", "ecosystem": "PyPI"},
				"ranges": [{"type": "ECOSYSTEM", "events": [{"introduced": "0"}, {"fixed": "3.0.0"}]}]}]}`},
	})
	cambios := []paquetes.Cambio{
		{Paquete: "pandas", Ecosistema: paquetes.PyPI, Antes: "==2.2.3", Despues: "==3.0.0", Archivo: "requirements.txt", Directa: true},
		{Paquete: "lodash", Ecosistema: paquetes.Npm, Antes: "4.17.20", Despues: "4.17.21", Archivo: "package-lock.json"},
	}
	got, nota := (&AlDia{OSV: espejo}).avisos(context.Background(), cambios)
	if len(got) != 1 || got[0].ID != "PYSEC-2024-1" || got[0].De != "actual" || got[0].Espejo != "2026-12-02" {
		t.Fatalf("avisos %+v", got)
	}
	if !strings.Contains(nota, "npm") || !strings.Contains(nota, "not looked at") {
		t.Errorf("note %q", nota)
	}
	texto := analisisTexto(store.AlDia{Avisos: got, AvisosNota: nota}, nil, nil)
	if !strings.Contains(texto, "PYSEC-2024-1") || !strings.Contains(texto, "mirror of OSV at home of 2026-12-02") || !strings.Contains(texto, "not looked at") {
		t.Errorf("what the model reads: %s", texto)
	}
}
