package platform

import (
	"slices"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

func TestPasoDeUnaCopia(t *testing.T) {
	now := time.Now()
	hace := func(d time.Duration) *time.Time { at := now.Add(-d); return &at }
	for _, c := range []struct {
		name   string
		row    store.Copia
		health string
		dry    *CopiaDry
		want   string
	}{
		{"just made", store.Copia{}, "Progressing", nil, PasoArranca},
		{"what its row says wins over its health", store.Copia{Paso: PasoPruebas, PasoAt: hace(time.Minute)}, "Healthy", nil, PasoPruebas},
		{"tested en seco", store.Copia{}, "Healthy", &CopiaDry{Running: true}, PasoPruebas},
		{"done", store.Copia{}, "Healthy", &CopiaDry{}, PasoLista},
		{"asleep is done", store.Copia{}, "Suspended", nil, PasoLista},
		{"left halfway", store.Copia{Paso: PasoMide, PasoAt: hace(time.Hour)}, "Healthy", nil, PasoParada},
		{"a certificate can take hours", store.Copia{Paso: PasoCertificado, PasoAt: hace(2 * time.Hour)}, "Progressing", nil, PasoCertificado},
		{"and not forever", store.Copia{Paso: PasoCertificado, PasoAt: hace(5 * time.Hour)}, "Progressing", nil, PasoParada},
		{"broken is not ready", store.Copia{}, "Degraded", nil, ""},
	} {
		if got := pasoDeCopia(c.row, c.health, c.dry, now); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestPasosQueTieneUnaCopia(t *testing.T) {
	if got := pasosDe(spec.Spec{}); got != nil {
		t.Fatalf("an app with no copies: %v", got)
	}
	if got := pasosDe(spec.Spec{Previews: &spec.Previews{}}); !slices.Equal(got, []string{PasoArranca, PasoLista}) {
		t.Fatalf("nothing to load, test or measure: %v", got)
	}
	sp := spec.Spec{Tests: &spec.Tests{}, Tasks: []spec.Task{{Name: "datos", Stage: spec.StagePreview}},
		Previews: &spec.Previews{Data: spec.PreviewSeed, Seed: "datos", Speed: []string{"/"}}}
	if got := pasosDe(sp); !slices.Equal(got, []string{PasoArranca, PasoDatos, PasoPruebas, PasoMide, PasoLista}) {
		t.Fatalf("all of them: %v", got)
	}
}
