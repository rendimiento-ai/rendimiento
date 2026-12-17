package platform

import (
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/revision"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// The review of a copy reaches its service inside the cluster: the one
// with a domain first, never one with no replicas or no port.
func TestServicioInternoDeLaCopia(t *testing.T) {
	sp := spec.Spec{Services: []spec.Service{
		{Name: "worker", Replicas: 1},
		{Name: "api", Port: 8080, Replicas: 1},
		{Name: "web", Port: 3000, Replicas: 1, Domain: "app.example.com"},
		{Name: "apagado", Port: 80, Domain: "otra.example.com"},
	}}
	if got := servicioInterno(sp, "app-rama-1"); got != "http://web.app-rama-1.svc.cluster.local" {
		t.Fatalf("internal service = %q", got)
	}
	if got := servicioInterno(spec.Spec{Services: []spec.Service{{Name: "worker", Replicas: 1}}}, "x"); got != "" {
		t.Fatalf("a copy with no port has no internal service, got %q", got)
	}
}

// What stops the copy is said on the run's check and in the Ruta, with
// where it was seen; a finding someone let through stops nothing.
func TestNotaDeLaRevisionDeLaCopia(t *testing.T) {
	run := &store.Run{Dry: &store.DryRun{Copy: &store.DryCopy{Failed: true, PorSeguridad: true, Seguridad: &revision.Revision{Detenida: true, Hallazgos: []revision.Hallazgo{
		{Huella: "a", Title: "The .env file answers to anyone", Detiene: true, Evidencia: revision.Evidencia{Peticion: "GET /.env"}},
		{Huella: "b", Title: "A debugger answers to anyone", Detiene: true},
		{Huella: "c", Title: "The cookie s is set without Secure"},
	}}}}}
	note := copyReviewNote(run)
	for _, want := range []string{"security review of the running copy", ".env", "GET /.env", "1 more"} {
		if !strings.Contains(note, want) {
			t.Errorf("note %q lacks %q", note, want)
		}
	}
	if got := dryFailedNames(run); !strings.Contains(got, "security review of the running copy") {
		t.Errorf("failed names = %q", got)
	}
	run.Dry.Copy.Seguridad.Hallazgos[0].Pase = &revision.Pase{Huella: "a"}
	run.Dry.Copy.Seguridad.Hallazgos[1].Pase = &revision.Pase{Huella: "b"}
	if note := copyReviewNote(run); note != "" {
		t.Errorf("passed findings still stop it: %q", note)
	}
}
