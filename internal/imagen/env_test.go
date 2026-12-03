package imagen

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// registro is a registry with one image: an index whose arm64 manifest's
// config sets NODE_OPTIONS. It asks for an anonymous token first.
func registro(t *testing.T, pedidos *atomic.Int32) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			if r.URL.Query().Get("scope") != "repository:shop/ui:pull" {
				t.Errorf("scope = %q", r.URL.Query().Get("scope"))
			}
			_, _ = w.Write([]byte(`{"token":"anon"}`))
			return
		}
		pedidos.Add(1)
		if r.Header.Get("Authorization") != "Bearer anon" {
			w.Header().Set("WWW-Authenticate", `Bearer realm="`+srv.URL+`/token",service="reg",scope="repository:shop/ui:pull"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v2/shop/ui/manifests/v1", "/v2/shop/ui/manifests/sha256:ix":
			w.Header().Set("Content-Type", mtOCIIndex)
			_, _ = w.Write([]byte(`{"manifests":[
				{"digest":"sha256:amd","platform":{"architecture":"amd64","os":"linux"}},
				{"digest":"sha256:arm","platform":{"architecture":"arm64","os":"linux"}},
				{"digest":"sha256:att","platform":{"architecture":"unknown","os":"unknown"}}]}`))
		case "/v2/shop/ui/manifests/sha256:arm":
			w.Header().Set("Content-Type", "application/vnd.oci.image.manifest.v1+json")
			_, _ = w.Write([]byte(`{"config":{"digest":"sha256:cfg"}}`))
		case "/v2/shop/ui/blobs/sha256:cfg":
			_, _ = w.Write([]byte(`{"config":{"Env":["PATH=/usr/bin","NODE_OPTIONS=--max-old-space-size=256","EMPTY="]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestEnv(t *testing.T) {
	var pedidos atomic.Int32
	srv := registro(t, &pedidos)
	host := strings.TrimPrefix(srv.URL, "https://")
	l := &Lector{HTTP: srv.Client(), Arch: "arm64"}
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	l.ahora = func() time.Time { return now }

	env, err := l.Env(context.Background(), host+"/shop/ui:v1")
	if err != nil {
		t.Fatal(err)
	}
	if env["NODE_OPTIONS"] != "--max-old-space-size=256" || env["PATH"] != "/usr/bin" || len(env) != 3 {
		t.Fatalf("env = %v", env)
	}

	// A tag is remembered for a while, then read again.
	n := pedidos.Load()
	if _, err := l.Env(context.Background(), host+"/shop/ui:v1"); err != nil || pedidos.Load() != n {
		t.Fatalf("read again within ten minutes: %d → %d, %v", n, pedidos.Load(), err)
	}
	now = now.Add(11 * time.Minute)
	if _, err := l.Env(context.Background(), host+"/shop/ui:v1"); err != nil || pedidos.Load() == n {
		t.Fatalf("a tag is not read again after ten minutes, %v", err)
	}

	// A digest is remembered for good.
	if _, err := l.Env(context.Background(), host+"/shop/ui@sha256:ix"); err != nil {
		t.Fatal(err)
	}
	n = pedidos.Load()
	now = now.Add(24 * time.Hour)
	if _, err := l.Env(context.Background(), host+"/shop/ui@sha256:ix"); err != nil || pedidos.Load() != n {
		t.Fatalf("a digest was read again, %v", err)
	}

	// Another architecture than the cluster's: the first linux one.
	l2 := &Lector{HTTP: srv.Client(), Arch: "riscv64"}
	if _, err := l2.Env(context.Background(), host+"/shop/ui:v1"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("expected the amd64 manifest (404 here), got %v", err)
	}

	// An image that is not there: an error, remembered for a minute.
	if _, err := l.Env(context.Background(), host+"/shop/ui:nope"); err == nil {
		t.Fatal("a missing image read fine")
	}
}

func TestPartir(t *testing.T) {
	for in, want := range map[string][3]string{
		"registry.example.lan/shop/ui@sha256:1": {"registry.example.lan", "shop/ui", "sha256:1"},
		"registry.example.lan:5000/ui:v2":       {"registry.example.lan:5000", "ui", "v2"},
		"node:22-alpine":                        {"registry-1.docker.io", "library/node", "22-alpine"},
		"bitnami/redis":                         {"registry-1.docker.io", "bitnami/redis", "latest"},
		"docker.io/library/python:3.12":         {"registry-1.docker.io", "library/python", "3.12"},
		"localhost/ui:dev":                      {"localhost", "ui", "dev"},
	} {
		h, r, ref, err := partir(in)
		if err != nil || [3]string{h, r, ref} != want {
			t.Errorf("%s = %s %s %s %v", in, h, r, ref, err)
		}
	}
}
