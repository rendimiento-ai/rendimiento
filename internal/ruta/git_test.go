package ruta

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// forjaFalsa is a repository on a forja: it keeps what reached it.
type forjaFalsa struct {
	mu    sync.Mutex
	peds  []pedidoForja
	srv   *httptest.Server
	token string
}

type pedidoForja struct {
	metodo, ruta, auth string
	cuerpo             []byte
}

func (f *forjaFalsa) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.peds = append(f.peds, pedidoForja{r.Method, r.URL.RequestURI(), r.Header.Get("Authorization"), b})
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = io.WriteString(w, "0000")
}

func (f *forjaFalsa) pedidos() []pedidoForja {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]pedidoForja(nil), f.peds...)
}

// GitRemoto answers the fake forja's address and the platform's token.
func (f *forjaFalsa) GitRemoto(_ context.Context, app *store.App) (string, string, error) {
	return f.srv.URL + "/" + app.Repo + ".git", "x-access-token:" + f.token, nil
}

type gitPrueba struct {
	srv             *httptest.Server
	forja           *forjaFalsa
	mem             *memory
	lector, escribe string
}

func nuevaGitPrueba(t *testing.T) *gitPrueba {
	t.Helper()
	m := &memory{keys: map[string]store.AgentKey{}}
	lector, hl, _ := NewToken()
	escribe, he, _ := NewToken()
	vence := time.Now().Add(time.Hour)
	m.keys[hl] = store.AgentKey{ID: 1, OrgID: 1, Name: "lector", Role: store.RoleReader, ExpiresAt: vence}
	m.keys[he] = store.AgentKey{ID: 2, OrgID: 1, Name: "codigo", Role: store.RoleCollaborator, ExpiresAt: vence}
	fp := &fakePlataforma{apps: []*store.App{
		{ID: 1, OrgID: 1, Name: "tienda", Repo: "o/tienda", DefaultBranch: "main"},
		{ID: 2, OrgID: 2, Name: "ajena", Repo: "otra/ajena", DefaultBranch: "main"},
	}, runs: map[int64]*store.Run{}}
	f := &forjaFalsa{token: "ghs_de_la_plataforma"}
	f.srv = httptest.NewServer(f)
	t.Cleanup(f.srv.Close)
	s := &Server{Store: m, Plataforma: fp, Git: f}
	srv := httptest.NewServer(s.GitHandler())
	t.Cleanup(srv.Close)
	return &gitPrueba{srv: srv, forja: f, mem: m, lector: lector, escribe: escribe}
}

func (g *gitPrueba) pedir(t *testing.T, metodo, ruta, llave string, cuerpo []byte, gz bool) *http.Response {
	t.Helper()
	var body io.Reader
	if cuerpo != nil {
		body = bytes.NewReader(cuerpo)
	}
	req, _ := http.NewRequest(metodo, g.srv.URL+ruta, body)
	if llave != "" {
		req.SetBasicAuth("x", llave)
	}
	if gz {
		req.Header.Set("Content-Encoding", "gzip")
	}
	req.Header.Set("Content-Type", "application/x-git-receive-pack-request")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

const (
	shaViejo = "1111111111111111111111111111111111111111"
	shaNuevo = "2222222222222222222222222222222222222222"
)

// push is a receive-pack request: its commands, a flush, then a pack.
func push(refs ...string) []byte {
	var b bytes.Buffer
	for i, ref := range refs {
		l := shaViejo + " " + shaNuevo + " " + ref
		if i == 0 {
			l += "\x00report-status side-band-64k agent=git/2.47"
		}
		b.WriteString(pkt(l + "\n"))
	}
	b.WriteString("0000")
	b.WriteString("PACK\x00\x00\x00\x02 the pack's bytes")
	return b.Bytes()
}

func cuerpo(t *testing.T, res *http.Response) string {
	t.Helper()
	b, _ := io.ReadAll(res.Body)
	return string(b)
}

func TestGitSinLlave(t *testing.T) {
	g := nuevaGitPrueba(t)
	res := g.pedir(t, "GET", "/git/tienda/info/refs?service=git-upload-pack", "", nil, false)
	if res.StatusCode != http.StatusUnauthorized || !strings.Contains(res.Header.Get("WWW-Authenticate"), "Basic") {
		t.Fatalf("no key: %d %q", res.StatusCode, res.Header.Get("WWW-Authenticate"))
	}
	res = g.pedir(t, "GET", "/git/tienda/info/refs?service=git-upload-pack", "rdm_no-es-una-llave", nil, false)
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a wrong key: %d", res.StatusCode)
	}
	if len(g.forja.pedidos()) != 0 {
		t.Fatal("the forja was reached without a key")
	}
}

// A key that reads clones with the platform's credential: the forja never
// sees the agent's key, and the agent never sees the forja's token.
func TestGitClonarConLaCredencialDeLaPlataforma(t *testing.T) {
	g := nuevaGitPrueba(t)
	res := g.pedir(t, "GET", "/git/tienda.git/info/refs?service=git-upload-pack", g.lector, nil, false)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("fetch: %d %s", res.StatusCode, cuerpo(t, res))
	}
	p := g.forja.pedidos()
	if len(p) != 1 || p[0].ruta != "/o/tienda.git/info/refs?service=git-upload-pack" {
		t.Fatalf("the forja got %+v", p)
	}
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:ghs_de_la_plataforma"))
	if p[0].auth != want {
		t.Fatalf("the forja's auth: %q", p[0].auth)
	}
	if strings.Contains(cuerpo(t, res), "ghs_de_la_plataforma") {
		t.Fatal("the platform's token reached the agent")
	}
	// Another organization's app does not exist for the key.
	if res := g.pedir(t, "GET", "/git/ajena/info/refs?service=git-upload-pack", g.lector, nil, false); res.StatusCode != http.StatusNotFound {
		t.Fatalf("another organization's app: %d", res.StatusCode)
	}
}

func TestGitPushNecesitaLlaveQueEscribeYCargo(t *testing.T) {
	g := nuevaGitPrueba(t)
	res := g.pedir(t, "POST", "/git/tienda/git-receive-pack", g.lector, push("refs/heads/arreglo"), false)
	if res.StatusCode != http.StatusForbidden || !strings.Contains(cuerpo(t, res), "only reads") {
		t.Fatalf("a reader's push: %d", res.StatusCode)
	}
	res = g.pedir(t, "POST", "/git/tienda/git-receive-pack", g.escribe, push("refs/heads/arreglo"), false)
	if res.StatusCode != http.StatusForbidden || !strings.Contains(cuerpo(t, res), "cargo") {
		t.Fatalf("a push with no cargo: %d", res.StatusCode)
	}
	if len(g.forja.pedidos()) != 0 {
		t.Fatal("a refused push reached the forja")
	}
}

// A branch goes to the forja as it came, and the bitácora has the key, its
// cargo, the encargo the branch answers and the commits.
func TestGitPushRama(t *testing.T) {
	g := nuevaGitPrueba(t)
	g.mem.cargos = append(g.mem.cargos, store.Cargo{ID: 9, KeyID: 2, Purpose: "encargo 7"})
	enviado := push("refs/heads/feature/encargo-7-carrito")
	res := g.pedir(t, "POST", "/git/tienda/git-receive-pack", g.escribe, enviado, false)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("push: %d %s", res.StatusCode, cuerpo(t, res))
	}
	// The push is written to the bitácora once its answer is sent: read it
	// all, then wait for the row (run 2543 looked too soon).
	cuerpo(t, res)
	p := g.forja.pedidos()
	if len(p) != 1 || p[0].ruta != "/o/tienda.git/git-receive-pack" || !bytes.Equal(p[0].cuerpo, enviado) {
		t.Fatalf("the forja got %+v", p)
	}
	b := g.bitacora(t, 1)
	if len(b) != 1 || b[0].Accion != "git_push" || b[0].Resultado != "ok" || b[0].Quien != "codigo" || b[0].Por != "git" {
		t.Fatalf("bitácora: %+v", b)
	}
	if b[0].Detalle["cargo"] != int64(9) || b[0].Sobre["app"] != "tienda" {
		t.Fatalf("bitácora: %+v", b[0])
	}
	if e, _ := b[0].Detalle["encargos"].([]int64); len(e) != 1 || e[0] != 7 {
		t.Fatalf("the encargo: %+v", b[0].Detalle)
	}
}

// The default branch, a tag, any ref that is not a branch: refused with
// git's own report (the client prints "! [remote rejected] main (why)"),
// never sent to the forja, and kept in the bitácora. A gzip body too.
func TestGitPushPrincipalRechazado(t *testing.T) {
	g := nuevaGitPrueba(t)
	g.mem.cargos = append(g.mem.cargos, store.Cargo{ID: 9, KeyID: 2})
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, _ = zw.Write(push("refs/heads/main"))
	_ = zw.Close()
	for _, c := range []struct {
		cuerpo []byte
		gz     bool
		ref    string
	}{
		{push("refs/heads/main"), false, "refs/heads/main"},
		{push("refs/heads/arreglo", "refs/heads/main"), false, "refs/heads/main"},
		{push("refs/tags/v1.0.0"), false, "refs/tags/v1.0.0"},
		{push("refs/notes/commits"), false, "refs/notes/commits"},
		{gz.Bytes(), true, "refs/heads/main"},
	} {
		res := g.pedir(t, "POST", "/git/tienda/git-receive-pack", g.escribe, c.cuerpo, c.gz)
		out := cuerpo(t, res)
		if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "application/x-git-receive-pack-result" {
			t.Fatalf("%s: %d %q", c.ref, res.StatusCode, res.Header.Get("Content-Type"))
		}
		if !strings.Contains(out, "\x02rendimiento: push refused") || !strings.Contains(out, "ng "+c.ref+" ") || !strings.Contains(out, "unpack ok") {
			t.Fatalf("%s: the report: %q", c.ref, out)
		}
	}
	if len(g.forja.pedidos()) != 0 {
		t.Fatal("a refused push reached the forja")
	}
	if len(g.mem.bitacora) != 5 {
		t.Fatalf("the bitácora has %d rows", len(g.mem.bitacora))
	}
	for _, b := range g.mem.bitacora {
		if b.Resultado == "ok" || b.Detalle["cargo"] != int64(9) {
			t.Fatalf("a refused push: %+v", b)
		}
	}
	if !strings.Contains(g.mem.bitacora[0].Resultado, "default branch") {
		t.Fatalf("why: %q", g.mem.bitacora[0].Resultado)
	}
}

func TestLeerComandos(t *testing.T) {
	enviado := append([]byte(pkt("shallow "+shaViejo+"\n")), push("refs/heads/a", "refs/heads/b")...)
	cmds, caps, leido, err := leerComandos(bytes.NewReader(enviado))
	if err != nil {
		t.Fatal(err)
	}
	if len(cmds) != 2 || cmds[0].Ref != "refs/heads/a" || cmds[1].Viejo != shaViejo || cmds[1].Nuevo != shaNuevo {
		t.Fatalf("commands: %+v", cmds)
	}
	if !strings.Contains(caps, "report-status") {
		t.Fatalf("caps: %q", caps)
	}
	if !bytes.HasPrefix(enviado, leido) {
		t.Fatal("what was read is not the start of the request")
	}
	if _, _, _, err := leerComandos(strings.NewReader("zzzz")); err == nil {
		t.Fatal("not git's protocol")
	}
}

// bitacora waits up to two seconds for n rows in the bitácora and returns
// what it has then.
func (g *gitPrueba) bitacora(t *testing.T, n int) []store.Bitacora {
	t.Helper()
	for fin := time.Now().Add(2 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		g.mem.mu.Lock()
		b := append([]store.Bitacora(nil), g.mem.bitacora...)
		g.mem.mu.Unlock()
		if len(b) >= n || time.Now().After(fin) {
			return b
		}
	}
}
