// Package openbaotest is an OpenBao for tests: an HTTP server with a KV
// version 2 engine and the Kubernetes and token auth the platform uses,
// enough to read secrets as rendimiento does.
package openbaotest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Server is a fake OpenBao. Token is the token it hands out on a
// Kubernetes sign-in (and accepts); JWT and Role are what that sign-in must
// carry.
type Server struct {
	*httptest.Server
	Mount, JWT, Role, Token string

	mu      sync.Mutex
	kv      map[string]entry // by path under the mount, e.g. rendimiento/shop/pagos
	Sealed  bool
	Logins  int
	Reads   int
	expired bool // the next read answers 403, as with a token that ran out
}

type entry struct {
	data    map[string]string
	version int
	deleted bool
}

// New starts a fake OpenBao with a KV engine at mount "secret", closed when
// the test ends.
func New(t *testing.T) *Server {
	s := &Server{Mount: "secret", JWT: "jwt-de-prueba", Role: "rendimiento", Token: "token-de-prueba", kv: map[string]entry{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

// Put writes a new version of the secret at path (under the mount).
func (s *Server) Put(path string, data map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.kv[path]
	s.kv[path] = entry{data: data, version: e.version + 1}
}

// Delete marks the current version of path deleted (kv delete).
func (s *Server) Delete(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.kv[path]
	e.deleted = true
	s.kv[path] = e
}

// Expire makes the next read refused, as when the token ran out.
func (s *Server) Expire() {
	s.mu.Lock()
	s.expired = true
	s.mu.Unlock()
}

func write(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case r.URL.Path == "/v1/sys/health":
		status := http.StatusOK
		if s.Sealed {
			status = http.StatusServiceUnavailable
		}
		write(w, status, map[string]any{"initialized": true, "sealed": s.Sealed, "version": "2.3.1"})
	case r.URL.Path == "/v1/auth/kubernetes/login" && r.Method == http.MethodPost:
		var in struct{ Role, JWT string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.Role != s.Role || in.JWT != s.JWT {
			write(w, http.StatusForbidden, map[string]any{"errors": []string{"permission denied"}})
			return
		}
		s.Logins++
		write(w, http.StatusOK, map[string]any{"auth": map[string]any{"client_token": s.Token, "lease_duration": 3600}})
	case strings.HasPrefix(r.URL.Path, "/v1/"+s.Mount+"/data/") && r.Method == http.MethodGet:
		if r.Header.Get("X-Vault-Token") != s.Token || s.expired {
			s.expired = false
			write(w, http.StatusForbidden, map[string]any{"errors": []string{"permission denied"}})
			return
		}
		if s.Sealed {
			write(w, http.StatusServiceUnavailable, map[string]any{"errors": []string{"Vault is sealed"}})
			return
		}
		s.Reads++
		path := strings.TrimPrefix(r.URL.Path, "/v1/"+s.Mount+"/data/")
		e, ok := s.kv[path]
		if !ok {
			write(w, http.StatusNotFound, map[string]any{"errors": []string{}})
			return
		}
		md := map[string]any{"version": e.version, "deletion_time": "", "destroyed": false}
		if e.deleted { // OpenBao answers 404 with the metadata, and no data
			md["deletion_time"] = "2026-12-13T00:00:00Z"
			write(w, http.StatusNotFound, map[string]any{"data": map[string]any{"data": nil, "metadata": md}})
			return
		}
		write(w, http.StatusOK, map[string]any{"data": map[string]any{"data": e.data, "metadata": md}})
	default:
		write(w, http.StatusNotFound, map[string]any{"errors": []string{}})
	}
}
