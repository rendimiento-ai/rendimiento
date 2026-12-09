package osv

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// OSV is asked for the version without its specifier (Go's keep their v),
// and answers with each advisory once.
func TestAvisos(t *testing.T) {
	var asked []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/query" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		var q map[string]any
		_ = json.NewDecoder(r.Body).Decode(&q)
		asked = append(asked, q)
		_, _ = w.Write([]byte(`{"vulns": [{"id": "GHSA-1", "summary": "ReDoS", "database_specific": {"severity": "HIGH"}}, {"id": "GHSA-1"}, {"id": "PYSEC-2"}]}`))
	}))
	defer srv.Close()
	c := &Client{URL: srv.URL}
	got, err := c.Avisos(context.Background(), "PyPI", "pandas", "==2.2.3")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != (Aviso{ID: "GHSA-1", Resumen: "ReDoS", Severidad: "high"}) || got[1].ID != "PYSEC-2" {
		t.Fatalf("avisos = %+v", got)
	}
	if asked[0]["version"] != "2.2.3" {
		t.Fatalf("asked %v", asked[0])
	}
	if _, err := c.Avisos(context.Background(), "Go", "golang.org/x/net", "0.30.0"); err != nil || asked[1]["version"] != "v0.30.0" {
		t.Fatalf("go: %v %v", asked[1], err)
	}
}
