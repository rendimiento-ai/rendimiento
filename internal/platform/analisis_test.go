package platform

import (
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/paquetes"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// A pin is a dependency of the app's own manifests lowered, or turned from
// a range into one exact version, that no live retention holds; a
// lockfile's dependencies of dependencies, a raise and a new range are not.
func TestFijadas(t *testing.T) {
	changes := []paquetes.Cambio{
		{Paquete: "fastapi", Ecosistema: paquetes.PyPI, Antes: ">=0.110", Despues: "==0.115.0", Archivo: "requirements.txt", Directa: true},
		{Paquete: "pyotp", Ecosistema: paquetes.PyPI, Antes: "==2.9.0", Despues: "==2.8.0", Archivo: "requirements.txt", Directa: true},
		{Paquete: "Pandas", Ecosistema: paquetes.PyPI, Antes: ">=2", Despues: "==2.2.3", Archivo: "requirements.txt", Directa: true},
		{Paquete: "react", Ecosistema: paquetes.Npm, Antes: "^18.3.1", Despues: "^19.0.0", Archivo: "package.json", Directa: true},
		{Paquete: "numpy", Ecosistema: paquetes.PyPI, Antes: "2.1.0", Despues: "1.26.4", Archivo: "poetry.lock"},
		{Paquete: "httpx", Ecosistema: paquetes.PyPI, Despues: "==0.27.0", Archivo: "requirements.txt", Directa: true},
	}
	holds := []store.Retencion{{ID: 1, Dependencia: "pandas", Permitidas: "<3"}}
	got := Fijadas(changes, holds)
	if len(got) != 2 || got[0].Paquete != "fastapi" || got[1].Paquete != "pyotp" {
		t.Fatalf("pins %+v", got)
	}
}
