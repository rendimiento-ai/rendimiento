package platform

import (
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

func estados(ps []Paso) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.Clave + ":" + p.Nombre + ":" + p.Estado
	}
	return out
}

func igual(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestPasosDeEjecucion(t *testing.T) {
	r := &store.Run{Status: store.RunRunning, Steps: []store.Step{
		{ID: "web:build", Status: "succeeded"}, {ID: "web:test", Status: "running"}, {ID: "web:push", Status: "pending"},
	}}
	igual(t, estados(pasosDeEjecucion(r)), []string{"paso:web:build:hecho", "paso:web:test:en_curso", "paso:web:push:pendiente"})

	r.Status = store.RunFailed
	r.Steps[1].Status, r.Steps[1].Message = "failed", "exit 1"
	ps := pasosDeEjecucion(r)
	igual(t, estados(ps), []string{"paso:web:build:hecho", "paso:web:test:fallo", "paso:web:push:saltado"})
	if ps[1].Detail != "exit 1" {
		t.Fatalf("detail = %q", ps[1].Detail)
	}
}

func TestPasosVersion(t *testing.T) {
	st := &EnvironmentState{Version: &store.EnvironmentVersion{Number: 12, PromovidaDe: "pruebas"}, Estado: "pendiente", Mensaje: "0 of 1 ready"}
	pasosVersion(st)
	igual(t, estados(st.Pasos), []string{"promover:pruebas:hecho", "desplegar::hecho", "arrancar::en_curso"})
	if st.Completo || st.Pasos[2].Detail != "0 of 1 ready" || st.Numero != 12 {
		t.Fatalf("state = %+v", st)
	}

	st = &EnvironmentState{Version: &store.EnvironmentVersion{Number: 12}, Estado: "sana"}
	pasosVersion(st)
	if !st.Completo {
		t.Fatal("a healthy version is complete")
	}
}

func TestPasosProduccion(t *testing.T) {
	for _, c := range []struct {
		status   string
		want     []string
		completo bool
	}{
		{"", []string{"desplegar::en_curso", "verificar::pendiente"}, false},
		{store.VerifyRunning, []string{"desplegar::hecho", "verificar::en_curso"}, false},
		{store.VerifyPassed, []string{"desplegar::hecho", "verificar::hecho"}, true},
		{store.VerifyBlocked, []string{"desplegar::fallo", "verificar::saltado"}, false},
		{store.VerifyFailedKept, []string{"desplegar::hecho", "verificar::fallo"}, false},
	} {
		ps, completo := PasosProduccion(&store.Release{VerifyStatus: c.status})
		igual(t, estados(ps), c.want)
		if completo != c.completo {
			t.Fatalf("%q: completo = %v", c.status, completo)
		}
	}
}

func TestSiteURL(t *testing.T) {
	sp := spec.Spec{Services: []spec.Service{{Name: "worker"}, {Name: "web", Domain: "abi-pruebas.example.com"}}}
	if got := SiteURL(sp); got != "https://abi-pruebas.example.com" {
		t.Fatalf("SiteURL = %q", got)
	}
	if SiteURL(spec.Spec{}) != "" {
		t.Fatal("no domain, no address")
	}
}
