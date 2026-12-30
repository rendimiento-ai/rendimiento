package espejos

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Every mirror is asked for a package's file, not only whether it answers:
// one that lists a package and does not serve it is broken.
func TestComprobar(t *testing.T) {
	roto := map[string]bool{}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch p := r.URL.Path; {
		case p == "/npm/is-number/7.0.0":
			_, _ = fmt.Fprintf(w, `{"dist":{"tarball":"%s/npm/is-number.tgz"}}`, srv.URL)
		case p == "/npm/is-number.tgz" && !roto["npm"]:
			_, _ = w.Write([]byte{0x1f, 0x8b, 8})
		case p == "/go/rsc.io/quote/@v/v1.5.2.zip" && roto["go"]:
			_, _ = w.Write([]byte("<html>upstream error</html>"))
		case p == "/go/rsc.io/quote/@v/v1.5.2.zip", p == "/files/six-2-py3-none-any.whl":
			_, _ = w.Write([]byte("PK\x03\x04"))
		case p == "/pypi/+simple/six/" && roto["pip"]:
			_, _ = w.Write([]byte("<html></html>"))
		case p == "/pypi/+simple/six/":
			_, _ = w.Write([]byte(`<a href="../../../files/six-1-py3-none-any.whl#sha256=a">1</a> <a href="../../../files/six-2-py3-none-any.whl#sha256=b">2</a>`))
		case p == "/maven/"+paqueteMaven && !roto["maven"]:
			_, _ = w.Write([]byte("PK\x03\x04"))
		case p == "/v2/":
			w.WriteHeader(http.StatusUnauthorized) // it answers, and wants a user
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	zot := strings.TrimPrefix(srv.URL, "http://")
	e := Espejos{NPM: srv.URL + "/npm/", Go: srv.URL + "/go", PIP: srv.URL + "/pypi/+simple/", Maven: srv.URL + "/maven",
		Imagenes: map[string]string{"docker.io": zot, "ghcr.io": zot}}

	got := e.Comprobar(context.Background(), srv.Client())
	if len(got) != 5 || got[4].Espejo != "docker.io, ghcr.io" {
		t.Fatalf("results %+v", got)
	}
	for _, r := range got {
		if r.Err != nil {
			t.Errorf("%s: %v", r.Espejo, r.Err)
		}
	}

	roto = map[string]bool{"npm": true, "go": true, "pip": true, "maven": true}
	want := []string{"HTTP 404", "not the package", "is empty", "HTTP 404", ""}
	for i, r := range e.Comprobar(context.Background(), srv.Client()) {
		if want[i] == "" && r.Err != nil || want[i] != "" && (r.Err == nil || !strings.Contains(r.Err.Error(), want[i])) {
			t.Errorf("%s broken: %v, want %q", r.Espejo, r.Err, want[i])
		}
	}
	if got := (Espejos{}).Comprobar(context.Background(), srv.Client()); len(got) != 0 {
		t.Errorf("none set up: %+v", got)
	}
	srv.Close()
	for _, r := range e.Comprobar(context.Background(), http.DefaultClient) {
		if r.Err == nil || strings.Contains(r.Err.Error(), "http://") {
			t.Errorf("%s off: %v", r.Espejo, r.Err)
		}
	}
}
