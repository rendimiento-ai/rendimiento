package platform

import (
	"context"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// The sweep deletes the copy of an app that is gone, and keeps one whose app
// it could not ask the database about.
func TestCopiaSinRespuestaDeLaBase(t *testing.T) {
	p, _, _, _, _ := setupParado(t)
	c := copia{App: "nadie-la-conoce", Number: 5, PushedAt: time.Now()}
	if kind, why := p.previewGone(context.Background(), c, time.Now()); kind != store.CopiaApp || why == "" {
		t.Fatalf("an app that is gone: %q %q", kind, why)
	}
	sinBase, cancel := context.WithCancel(context.Background())
	cancel()
	if kind, why := p.previewGone(sinBase, c, time.Now()); kind != "" || why != "" {
		t.Fatalf("the database did not answer, and its copy goes: %q %q", kind, why)
	}
}
