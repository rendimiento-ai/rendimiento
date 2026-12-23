package velocidad

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// Only GET, a few at a time and never more than the fixed number; a redirect
// is not followed, wherever it leads, and an error is counted as one.
func TestMedir(t *testing.T) {
	var fuera, now, most, asked atomic.Int64
	otra := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { fuera.Add(1) }))
	defer otra.Close()
	copia := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		n := now.Add(1)
		defer now.Add(-1)
		for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
		}
		if r.Method != http.MethodGet || r.Host != "tienda-pr-7.example.com" {
			t.Errorf("%s to %s", r.Method, r.Host)
		}
		switch r.URL.Path {
		case "/lenta":
			time.Sleep(20 * time.Millisecond)
		case "/fuera":
			http.Redirect(w, r, otra.URL, http.StatusFound)
		case "/rota":
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer copia.Close()
	var ds []Destino
	for _, p := range []string{"/lenta?pagina=1", "/fuera", "/rota"} {
		ds = append(ds, Destino{Path: p, Base: copia.URL, Host: "tienda-pr-7.example.com"})
	}
	got := Medir(context.Background(), ds)
	if m := got[0]; m.Samples != PerPath || m.Errors != 0 || m.P50 < 20 || m.P95 < m.P50 {
		t.Errorf("the slow one %+v", m)
	}
	if m := got[1]; m.Good() != 0 || m.Error != "HTTP 302" {
		t.Errorf("the redirect %+v", m)
	}
	if m := got[2]; m.Good() != 0 || m.Error != "HTTP 500" {
		t.Errorf("the broken one %+v", m)
	}
	if fuera.Load() != 0 {
		t.Error("a redirect was followed out of the copy")
	}
	if most.Load() > Parallel || asked.Load() != int64((PerPath+warmup)*len(ds)) {
		t.Errorf("%d at once, %d in all", most.Load(), asked.Load())
	}
}

// It ends when it is told to, and what the end cut is not the app's error.
func TestMedirAcaba(t *testing.T) {
	copia := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer copia.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	got := Medir(ctx, []Destino{{Path: "/", Base: copia.URL}})
	if time.Since(start) > 3*time.Second || got[0].Samples != 0 {
		t.Errorf("%v, %+v", time.Since(start), got)
	}
}

func TestComparar(t *testing.T) {
	m := func(p50 float64) Medida { return Medida{P50: p50, Samples: PerPath} }
	varias := []Medida{m(90), m(100), m(120), m(95), m(110)}
	rota := Medida{Samples: PerPath, Errors: PerPath}
	for name, c := range map[string]struct {
		m     Medida
		main  []Medida
		state string
	}{
		"far past it":             {m(180), varias, Lenta},
		"within it":               {m(118), varias, Igual},
		"just past it, by chance": {m(130), varias, Igual},
		"faster":                  {m(20), varias, Igual},
		"measured too few times":  {m(900), varias[:4], NoSabe},
		"never measured":          {m(900), nil, NoSabe},
		"a failed one says less":  {m(900), append([]Medida{rota}, varias[:4]...), NoSabe},
		"new in the branch":       {m(180), []Medida{rota, rota}, Nueva},
		"a steady cluster":        {m(4), []Medida{m(2), m(2), m(2), m(2), m(2)}, Igual},
		"never answered":          {rota, varias, Fallo},
		"answered too few times":  {Medida{P50: 9000, Samples: 9}, varias, Pocas},
	} {
		if got := Comparar(c.m, c.main); got.State != c.state {
			t.Errorf("%s: %s, want %s (%+v)", name, got.State, c.state, got)
		}
	}
	if got := Comparar(m(180), varias); got.From != 90 || got.To != 120 || got.Main != 5 {
		t.Errorf("the default branch's range %+v", got)
	}
}
