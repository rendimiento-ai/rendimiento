package ia

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// With NADA_EXTERNO=1 (encargo 111) the gateway never calls a provider
// outside: an organization's own key and the platform's go to the local
// model, with the reason; a local model outside is no model.
func TestGatewayNadaExterno(t *testing.T) {
	var anthropicCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/chat":
			_, _ = w.Write([]byte(`{"message":{"content":"local"},"prompt_eval_count":1,"eval_count":1}`))
		default:
			anthropicCalls.Add(1)
			http.Error(w, "should not be called", http.StatusTeapot)
		}
	}))
	defer srv.Close()
	st := &memStore{settings: map[int64]store.AISettings{
		2: {OrgID: 2, Provider: store.AIOwn, Kind: "anthropic", CapMicros: 1_000_000},
		3: {OrgID: 3, Provider: store.AIPlatform, CapMicros: 1_000_000, AllowanceMicros: 1_000_000},
		6: {OrgID: 6, Provider: store.AIOwn, Kind: "openai", BaseURL: "https://api.openai.example", Model: "x", CapMicros: 1_000_000},
	}}
	afuera := "https://anthropic.example"
	var refused []string
	g := &Gateway{Store: st, Keys: keys{2: "sk-2", 6: "sk-6"}, LocalURL: srv.URL, AnthropicURL: afuera,
		PlatformKey: "sk-platform", PlatformCapMicros: 1_000_000,
		Fuera: func(_ context.Context, id, address, variable string) error {
			if strings.HasPrefix(address, srv.URL) {
				return nil
			}
			refused = append(refused, id+" "+variable)
			return errors.New("NADA_EXTERNO=1: rendimiento does not use " + address + ", which is outside")
		}}
	for _, org := range []int64{2, 3, 6} {
		res := ask(t, g, org)
		if res.Provider != store.AILocal || !strings.Contains(res.Note, "NADA_EXTERNO=1") {
			t.Errorf("org %d: %+v", org, res)
		}
	}
	if n := anthropicCalls.Load(); n != 0 {
		t.Errorf("%d calls went outside", n)
	}
	if strings.Join(refused, ",") != "ia-org ,ia AI_PLATFORM_KEY,ia-org " {
		t.Errorf("refused: %q", refused)
	}

	// A local model at an address outside is refused too.
	g.LocalURL = "https://ollama.example.com"
	_, err := g.Complete(context.Background(), 1, "prueba", Request{Messages: []Message{{Role: "user", Content: "hola"}}})
	if !errors.Is(err, ErrNoModel) || !strings.Contains(err.Error(), "NADA_EXTERNO=1") {
		t.Errorf("a local model outside: %v", err)
	}
}
