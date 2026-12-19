package api

import (
	"cmp"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// carpetaRutas has the list of every route the API registers, a file per
// topic (the same topics as rutas_<topic>.go), so that branches that add
// routes of different topics do not touch the same file.
//
// A line is a route: method, path, who it is for (public: no session; org:
// the person's organization; platform: the platform's own) and, unless it
// is public, the least role it takes. Then its exceptions, if any:
//
//	cluster      answers 503 on a computer without a cluster
//	no-bitacora  a change kept out of the bitácora (anonima)
//	not-with-X   not registered when X is set
//	only-with-X  registered only when X is set
//
// The lines go in order of path, then method; # starts a comment.
const carpetaRutas = "testdata/rutas"

// rutasRegistradas are the lines of every route a server registers, with
// their topic.
func rutasRegistradas(s *Server) map[string]string {
	s.Handler()
	out := map[string]string{}
	for _, rt := range s.publicas {
		out[rt.pattern+" public"] = rt.tema
	}
	for _, rt := range s.routes {
		l := rt.pattern + " org " + rt.role
		if rt.platform {
			l = rt.pattern + " platform " + rt.role
			if clusterOnly(rt.pattern) {
				l += " cluster"
			}
		}
		if rt.sinBitacora != "" {
			l += " no-bitacora"
		}
		out[l] = rt.tema
	}
	return out
}

// rutaDe is a line's route (method and path), or its path alone when it
// answers every method.
func rutaDe(line string) string {
	f := strings.Fields(line)
	if strings.HasPrefix(f[0], "/") || len(f) < 2 {
		return f[0]
	}
	return f[0] + " " + f[1]
}

func porRuta(a, b string) int {
	path := func(l string) string { r := rutaDe(l); return r[strings.Index(r, "/")+1:] }
	return cmp.Or(strings.Compare(path(a), path(b)), strings.Compare(a, b))
}

// Every route is in its topic's list, and the list has no other: adding,
// removing or opening a route to more people shows in the change.
func TestRutas(t *testing.T) {
	nada := http.NotFoundHandler()
	registradas := rutasRegistradas(&Server{MCP: nada, Git: nada})
	// The routes that depend on how the platform runs say so.
	notas := map[string]string{}
	for _, v := range []struct {
		nota string
		s    *Server
	}{
		{" not-with-StatsInternalOnly", &Server{MCP: nada, Git: nada, StatsInternalOnly: true}},
		{" only-with-Git", &Server{MCP: nada}},
		{" only-with-MCP", &Server{}},
	} {
		con := rutasRegistradas(v.s)
		for l := range con {
			if _, ok := registradas[l]; !ok {
				t.Errorf("%s: registered with other options only; TestRutas must know them", l)
			}
		}
		for l := range registradas {
			if _, ok := con[l]; !ok && notas[l] == "" {
				notas[l] = v.nota
			}
		}
	}
	todas := map[string]string{}
	for l, tema := range registradas {
		todas[l+notas[l]] = tema
	}

	files, err := filepath.Glob(filepath.Join(carpetaRutas, "*.txt"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no lists in %s: %v", carpetaRutas, err)
	}
	escritas, donde := map[string]string{}, map[string]string{}
	repetida := false
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		tema := strings.TrimSuffix(filepath.Base(f), ".txt")
		var lines []string
		for _, l := range strings.Split(string(b), "\n") {
			l = strings.Join(strings.Fields(l), " ")
			if l == "" || strings.HasPrefix(l, "#") {
				continue
			}
			if antes, ok := donde[rutaDe(l)]; ok {
				t.Errorf("%s is twice: in %s.txt and in %s.txt; leave it in one", rutaDe(l), antes, tema)
				repetida = true
				continue
			}
			donde[rutaDe(l)], escritas[l] = tema, tema
			lines = append(lines, l)
		}
		for i := 1; i < len(lines); i++ {
			if porRuta(lines[i-1], lines[i]) > 0 {
				t.Errorf("%s: %q goes before %q (by path, then method)", f, lines[i], lines[i-1])
			}
		}
	}

	if repetida {
		return // what is missing cannot be told yet
	}

	var faltan, sobran []string
	for l, tema := range todas {
		if escritas[l] != tema {
			faltan = append(faltan, filepath.Join("internal/api", carpetaRutas, tema+".txt")+": "+l)
		}
	}
	for l, tema := range escritas {
		if todas[l] != tema {
			sobran = append(sobran, filepath.Join("internal/api", carpetaRutas, tema+".txt")+": "+l)
		}
	}
	slices.Sort(faltan)
	slices.Sort(sobran)
	for _, l := range faltan {
		t.Errorf("add this line, in order of path: %s", l)
	}
	for _, l := range sobran {
		t.Errorf("remove this line, no route is registered like that: %s", l)
	}
	if len(todas) < 350 {
		t.Fatalf("only %d routes: are they registered?", len(todas))
	}
}
