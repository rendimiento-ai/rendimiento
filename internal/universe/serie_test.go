package universe

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

// Serie gives a range query's one series in order, skips what is not a
// number, and none when nothing was measured.
func TestSerie(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/query_range" || r.URL.Query().Get("step") != "15" {
			t.Errorf("asked %s", r.URL)
		}
		if r.URL.Query().Get("query") == "nada" {
			_, _ = io.WriteString(w, `{"status":"success","data":{"result":[]}}`)
			return
		}
		_, _ = io.WriteString(w, `{"status":"success","data":{"result":[{"metric":{},"values":[[1,"0.5"],[2,"NaN"],[3,"0.7"]]}]}}`)
	}))
	defer srv.Close()
	m := &Metrics{URL: srv.URL}
	ctx, fin := context.Background(), time.Now()
	if vs, err := m.Serie(ctx, "algo", fin.Add(-time.Minute), fin, 15*time.Second); err != nil || !slices.Equal(vs, []float64{0.5, 0.7}) {
		t.Fatalf("%v %v", vs, err)
	}
	if vs, err := m.Serie(ctx, "nada", fin.Add(-time.Minute), fin, 15*time.Second); err != nil || len(vs) != 0 {
		t.Fatalf("nothing measured: %v %v", vs, err)
	}
}
