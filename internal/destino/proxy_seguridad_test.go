package destino

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

func TestProxySeguridad(t *testing.T) {
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'") // the app's own
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Write([]byte("hola"))
	}))
	defer app.Close()
	addr := strings.TrimPrefix(app.URL, "http://")
	sp := &spec.Spec{Security: &spec.Security{
		Headers: map[string]spec.HeaderRule{
			"x-frame-options":    {Value: "DENY", Why: "nadie la muestra dentro de otra página"},
			"Permissions-Policy": {Remove: true, Why: "usa la cámara desde otra página suya"},
		},
		RateLimit: &spec.RateLimitRule{RPS: 1, Why: "una prueba"},
	}}
	l := &Local{rutas: map[string]string{"tienda.localhost": addr}, specs: map[string]*spec.Spec{"tienda.localhost": sp}}
	get := func(proto string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "http://tienda.localhost/", nil)
		r.RemoteAddr = "192.0.2.7:4000"
		if proto != "" {
			r.Header.Set("X-Forwarded-Proto", proto)
		}
		w := httptest.NewRecorder()
		l.Proxy().ServeHTTP(w, r)
		return w
	}
	w := get("https")
	h := w.Header()
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	if h.Get("Content-Security-Policy") != "default-src 'self'" {
		t.Errorf("the app's own CSP was replaced: %q", h.Get("Content-Security-Policy"))
	}
	if h.Get("X-Frame-Options") != "DENY" {
		t.Errorf("the value in rendimiento.yaml wins: %q", h.Get("X-Frame-Options"))
	}
	if h.Get("Permissions-Policy") != "" {
		t.Errorf("turned off, still %q", h.Get("Permissions-Policy"))
	}
	if h.Get("X-Content-Type-Options") != "nosniff" || h.Get(spec.HSTS) == "" {
		t.Errorf("defaults missing: %v", h)
	}
	if got := get("").Header().Get(spec.HSTS); got != "" {
		t.Errorf("HSTS over plain HTTP: %q", got)
	}
	// One a second with bursts of five: the burst is spent by now.
	codes := map[int]int{}
	for range 10 {
		codes[get("").Code]++
	}
	if codes[http.StatusTooManyRequests] == 0 {
		t.Errorf("no request was limited: %v", codes)
	}
}

func TestLimitador(t *testing.T) {
	var l limitador
	now := time.Now()
	for i := range 5 {
		if !l.permite("s", "ip", 1, now) {
			t.Fatalf("request %d of the burst refused", i+1)
		}
	}
	if l.permite("s", "ip", 1, now) {
		t.Fatal("sixth request in the same instant let through")
	}
	if !l.permite("s", "otra", 1, now) {
		t.Fatal("another IP has its own bucket")
	}
	if !l.permite("s", "ip", 1, now.Add(1100*time.Millisecond)) {
		t.Fatal("a second later there is room again")
	}
}
