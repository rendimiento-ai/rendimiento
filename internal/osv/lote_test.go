package osv

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Lote asks OSV once for many versions, reads each advisory once, and
// answers in the order asked, with the versions that fix it.
func TestLote(t *testing.T) {
	var batches, details int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/querybatch" && r.Method == http.MethodPost:
			batches++
			var q struct {
				Queries []struct {
					Version string `json:"version"`
				} `json:"queries"`
			}
			_ = json.NewDecoder(r.Body).Decode(&q)
			if len(q.Queries) != 3 || q.Queries[2].Version != "v0.30.0" || q.Queries[0].Version != "4.17.20" {
				t.Errorf("queries %+v", q.Queries)
			}
			_, _ = w.Write([]byte(`{"results": [{"vulns": [{"id": "GHSA-1"}, {"id": "GHSA-1"}]}, {}, {"vulns": [{"id": "GHSA-1"}, {"id": "GO-2"}]}]}`))
		case r.URL.Path == "/v1/vulns/GHSA-1":
			details++
			_, _ = w.Write([]byte(`{"id": "GHSA-1", "summary": "Prototype pollution", "aliases": ["CVE-2021-1"], "database_specific": {"severity": "CRITICAL"},
				"affected": [{"package": {"name": "lodash", "ecosystem": "npm"}, "ranges": [{"events": [{"introduced": "0"}, {"fixed": "4.17.21"}]}]}]}`))
		case r.URL.Path == "/v1/vulns/GO-2":
			details++
			http.Error(w, "nope", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := &Client{URL: srv.URL}
	got, err := c.Lote(context.Background(), []Consulta{{"npm", "lodash", "^4.17.20"}, {"PyPI", "flask", "3.0.0"}, {"Go", "golang.org/x/net", "0.30.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if batches != 1 || details != 2 {
		t.Fatalf("batches %d details %d", batches, details)
	}
	if len(got) != 3 || len(got[0]) != 1 || len(got[1]) != 0 || len(got[2]) != 2 {
		t.Fatalf("got %+v", got)
	}
	a := got[0][0]
	if a.Severidad != "critical" || a.Resumen != "Prototype pollution" || len(a.Arreglos) != 1 || a.Arreglos[0] != "4.17.21" || a.Alias[0] != "CVE-2021-1" {
		t.Fatalf("lodash %+v", a)
	}
	// Another package's ranges are not its fixes; an advisory that could not be read keeps its id.
	if len(got[2][0].Arreglos) != 0 || got[2][1].ID != "GO-2" || got[2][1].Severidad != "" {
		t.Fatalf("x/net %+v", got[2])
	}
}
