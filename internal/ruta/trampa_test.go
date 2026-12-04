package ruta

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

type llaveFalsa struct {
	valor  string
	vistas []string
}

func (l *llaveFalsa) Llave(_ context.Context, token, desde string) bool {
	if token == l.valor {
		l.vistas = append(l.vistas, desde)
		return true
	}
	return false
}

// The decoy agent key (a honeytoken seeded where no agent should look) is
// refused like any wrong key, and kept, with where it came from; a real
// key works as before.
func TestLlaveTrampa(t *testing.T) {
	m := &memory{keys: map[string]store.AgentKey{}}
	tok, h, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	m.keys[h] = store.AgentKey{ID: 1, Name: "real", Role: store.RoleReader, ExpiresAt: time.Now().Add(time.Hour)}
	falsa, _, _ := NewToken()
	lf := &llaveFalsa{valor: falsa}
	srv := httptest.NewServer((&Server{Store: m, Trampas: lf}).Handler())
	defer srv.Close()
	if s, err := connect(t, srv.URL, falsa); err == nil {
		s.Close()
		t.Fatal("the decoy key got in")
	}
	if len(lf.vistas) == 0 || lf.vistas[0] == "" {
		t.Fatalf("the decoy key was not kept with where it came from: %v", lf.vistas)
	}
	s, err := connect(t, srv.URL, tok)
	if err != nil {
		t.Fatalf("a real key: %v", err)
	}
	s.Close()
}
