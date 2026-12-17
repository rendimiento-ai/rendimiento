package revision

import (
	"context"
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/osv/osvtest"
)

// In the mode «nothing external» the mirror of OSV at home answers
// (encargo 169): a dependency with a known advisory is found with no
// connection outside, the finding says which dump it was checked against,
// and an ecosystem with no dump is said not looked at, never clean.
func TestDependenciasContraElEspejo(t *testing.T) {
	espejo := osvtest.Espejo(t, map[string]map[string]string{
		"npm": {"GHSA-crit.json": `{"id": "GHSA-crit", "modified": "2026-12-01T08:00:00Z", "summary": "Prototype pollution",
			"database_specific": {"severity": "CRITICAL"},
			"affected": [{"package": {"name": "lodash", "ecosystem": "npm"},
				"ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}, {"fixed": "4.17.21"}]}]}]}`},
	})
	files := map[string][]byte{
		"web/package-lock.json": []byte(lockNpm),
		"api/requirements.txt":  []byte("requests==2.31.0\n"),
	}
	r := Revisar(context.Background(), Entrada{Archivos: files, OSV: espejo, Hoy: hoy})
	d := r.Detienen()
	if len(d) != 1 || d[0].Evidencia.Aviso != "GHSA-crit" || d[0].Evidencia.Espejo != "2026-12-01" || !strings.Contains(d[0].Fix, "4.17.21") {
		t.Fatalf("lodash against the mirror: %+v", r)
	}
	if !strings.Contains(d[0].Reason, "Checked against the mirror of 2026-12-01.") {
		t.Errorf("reason %q", d[0].Reason)
	}
	revisado := strings.Join(r.Revisado, "; ")
	if !strings.Contains(revisado, "mirror of OSV at home (2 versions; npm of 2026-12-01)") {
		t.Errorf("looked at: %s", revisado)
	}
	if len(r.NoRevisado) != 1 || !strings.Contains(r.NoRevisado[0], "PyPI") || !strings.Contains(r.NoRevisado[0], "not looked at") {
		t.Errorf("not looked at: %+v", r.NoRevisado)
	}
}
