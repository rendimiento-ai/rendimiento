// Command interfaz is the server the browser tests (web/e2e) drive: the real
// API and the built UI, on an empty Postgres (DATABASE_URL), as on a
// computer without Kubernetes (MODE=local's destination, without
// containers). GitHub is a fake that serves every example of
// internal/spec/ejemplos as a repository, plus one without a
// rendimiento.yaml, so "New app" can be walked with each kind of app. The
// fake App is also installed on vecina's own GitHub account (installation
// 2, one repository): she connects it to her organization and creates an
// app from it. A fake Forgejo (forgejotest) is connected too, with one
// repository without a rendimiento.yaml, so "New app" also walks a
// repository of a Forgejo of one's own.
//
// It signs in the person "prueba" and writes the cookie as Playwright's
// storage state (-estado), then serves until stopped. A second person,
// "vecina", administers an organization of her own; her cookie is written
// beside the first (.estado-vecina.json), for the tests that look at one
// organization from the other.
package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/jackc/pgx/v5"

	"github.com/rendimiento-ai/rendimiento/internal/agentes"
	"github.com/rendimiento-ai/rendimiento/internal/ajustes"
	"github.com/rendimiento-ai/rendimiento/internal/api"
	"github.com/rendimiento-ai/rendimiento/internal/dns"
	"github.com/rendimiento-ai/rendimiento/internal/events"
	"github.com/rendimiento-ai/rendimiento/internal/forgejo"
	"github.com/rendimiento-ai/rendimiento/internal/forgejo/forgejotest"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/generate"
	gh "github.com/rendimiento-ai/rendimiento/internal/github"
	"github.com/rendimiento-ai/rendimiento/internal/ia"
	"github.com/rendimiento-ai/rendimiento/internal/platform"
	"github.com/rendimiento-ai/rendimiento/internal/registrocentral"
	"github.com/rendimiento-ai/rendimiento/internal/restoredrill"
	"github.com/rendimiento-ai/rendimiento/internal/senales"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/spec/ejemplos"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// cuenta is the GitHub account of the fake installation, persona the
// person signed in, and vecina the administrator of another organization.
const (
	cuenta  = "ejemplos"
	persona = "prueba"
	vecina  = "vecina"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8090", "where to listen")
	ui := flag.String("ui", "web/dist", "the built UI")
	estado := flag.String("estado", "web/e2e/.estado.json", "where to write Playwright's storage state (the session cookie)")
	base := flag.String("base", "", "a database of DATABASE_URL's server to make and use, so two of these share one server")
	flag.Parse()
	// Warnings to stderr; the platform's log (the Log page) keeps INFO too.
	plain := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})
	central := registrocentral.NewRecorder("interfaz")
	log := slog.New(central.Handler(plain))
	if err := run(*addr, *ui, *estado, *base, log, central, slog.New(plain)); err != nil {
		fmt.Fprintln(os.Stderr, "interfaz:", err)
		os.Exit(1)
	}
}

// otraBase makes an empty database on dsn's server and returns its address.
func otraBase(ctx context.Context, dsn, nombre string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", errors.New("-base needs DATABASE_URL as an address (postgres://…)")
	}
	c, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return "", err
	}
	defer func() { _ = c.Close(ctx) }()
	if _, err := c.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{nombre}.Sanitize()); err != nil {
		return "", err
	}
	u.Path = "/" + nombre
	return u.String(), nil
}

func run(addr, ui, estado, nueva string, log *slog.Logger, central *registrocentral.Recorder, plain *slog.Logger) error {
	ctx := context.Background()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return fmt.Errorf("DATABASE_URL is not set: an empty Postgres database")
	}
	if nueva != "" {
		var err error
		if dsn, err = otraBase(ctx, dsn, nueva); err != nil {
			return err
		}
	}
	st, err := store.Open(ctx, dsn)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return err
	}
	go central.Run(ctx, st, plain)
	if _, err := st.SeedAdmins(ctx, []string{persona}); err != nil {
		return err
	}
	if orgs, err := st.OrgsOf(ctx, vecina); err != nil {
		return err
	} else if len(orgs) == 0 {
		if _, err := st.CreateOrg(ctx, "vecinas", "Las vecinas", vecina); err != nil {
			return err
		}
	}

	repos, err := repositorios()
	if err != nil {
		return err
	}
	falso := httptest.NewServer(githubFalso(repos, log))
	defer falso.Close()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}
	creds := gh.Credentials{AppID: 1, Slug: "rendimiento-pruebas", ClientID: "pruebas", WebhookSecret: "pruebas",
		PrivateKey: string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})),
		HTMLURL:    falso.URL + "/apps/rendimiento-pruebas"}
	app, err := gh.New(creds)
	if err != nil {
		return err
	}
	app.BaseURL = falso.URL
	holder := &gh.Holder{}
	holder.Set(app)

	base := "http://" + addr
	fj, err := forgejoFalso(ctx, st, base)
	if err != nil {
		return err
	}
	defer fj.cerrar()
	p := &platform.Platform{
		Store: st, Forja: holder, Forjas: map[string]forja.Repos{forgejo.Name: fj.forja}, Generator: generate.Templates{}, Hub: events.NewHub(), Log: log,
		Config: platform.Config{Registry: "localhost:5000", BaseURL: base},
	}
	// Live settings, as every real process has: the pages that read them
	// (the AI page's local model) answer here as they do there.
	settings := &ajustes.Holder{Store: st, Boot: ajustes.FromEnv(func(string) string { return "" }), Log: log}
	if err := settings.Start(); err != nil {
		return err
	}
	go settings.Run(ctx)
	srv := &api.Server{
		Settings: settings,
		Platform: p, Store: st, GitHub: holder, Forgejo: fj.forja, Credentials: &credenciales{c: &creds}, DNS: dns.Noop{}, Log: log,
		BaseURL: base, AllowedUsers: []string{persona}, SetupToken: "pruebas", AppName: creds.Slug, UI: os.DirFS(ui),
		IA: &ia.Gateway{Store: st, LocalModel: ia.DefaultLocalModel, PlatformModel: ia.DefaultAnthropicModel,
			// The platform's total follows what the AI page saves, as in a real process.
			PlatformCap: func() int64 { return ajustes.AIPlatformCapMicros(settings.Effective()) }},
		// Señales: shown and switched, never sent (its loop never starts),
		// and received, so the operators' summary shows too.
		Senales:        &senales.Enviador{Store: st, URL: "http://127.0.0.1:1/nadie", Version: "0.0.0-e2e", Modo: "local", Motor: "docker"},
		SenalesRecibir: true,
	}
	// The lookout, with a fake model (no AI is called) and a week the
	// log remembers: three repeated lines for it to find.
	srv.Vigia = &agentes.Vigia{Store: st, Model: modeloVigia{}, Lang: "en", Log: log}
	if err := semanaDelVigia(ctx, st); err != nil {
		return err
	}
	cookie, err := srv.Session(ctx, persona, 24*time.Hour)
	if err != nil {
		return err
	}
	host, _, _ := net.SplitHostPort(addr)
	if err := guardarEstado(estado, host, cookie); err != nil {
		return err
	}
	if cookie, err = srv.Session(ctx, vecina, 24*time.Hour); err != nil {
		return err
	}
	if err := guardarEstado(filepath.Join(filepath.Dir(estado), ".estado-vecina.json"), host, cookie); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	fmt.Printf("interfaz: listening on %s, signed in as %s (%s)\n", base, persona, estado)
	log.Info("the browser tests' rendimiento is listening", "addr", addr, "login", persona)
	mux := http.NewServeMux()
	mux.Handle("/", srv.Handler())
	// Restore routes are cluster-only. Use the real routes with a fake
	// client for this fixture while the rest of the browser suite stays local.
	cluster := (&api.Server{
		Store: st, Log: log, BaseURL: base, Kube: fake.NewClientBuilder().Build(),
		RestoreDrills: &restoredrill.Runner{Store: st, Targets: []restoredrill.Target{{}}},
	}).Handler()
	mux.Handle("/api/environment/restore-drills", cluster)
	mux.Handle("/api/environment/restore-drills/", cluster)
	mux.HandleFunc("POST /e2e/restore-drills/finish", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		req, err := st.ClaimRestoreDrill(ctx, time.Minute)
		if errors.Is(err, store.ErrNotFound) {
			http.Error(w, "no queued restore drill", http.StatusNotFound)
			return
		}
		if err == nil {
			err = st.FinishRestoreDrill(ctx, req, "e2e-backup", "verified")
		}
		if err != nil {
			log.Error("finish browser test restore drill", "err", err)
			http.Error(w, "could not finish the restore drill", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return http.Serve(ln, lentas(mux))
}

// lentas lets a test make rendimiento slow: POST /e2e/lenta?ruta=/api/apps&ms=11000
// holds every GET of that path until ms from now (a slow answer, not a
// lost one: the page must not say it is offline).
func lentas(h http.Handler) http.Handler {
	var mu sync.Mutex
	hasta := map[string]time.Time{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/e2e/lenta" {
			ms, err := strconv.Atoi(r.URL.Query().Get("ms"))
			ruta := r.URL.Query().Get("ruta")
			if err != nil || ms <= 0 || ms > 60_000 || !strings.HasPrefix(ruta, "/api/") {
				http.Error(w, "ruta=/api/... and ms=1..60000", http.StatusBadRequest)
				return
			}
			mu.Lock()
			hasta[ruta] = time.Now().Add(time.Duration(ms) * time.Millisecond)
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method == http.MethodGet {
			mu.Lock()
			until := hasta[r.URL.Path]
			mu.Unlock()
			if d := time.Until(until); d > 0 {
				select {
				case <-time.After(d):
				case <-r.Context().Done():
					return
				}
			}
		}
		h.ServeHTTP(w, r)
	})
}

// semanaDelVigia writes lines of a past week to the platform's log, so the
// lookout always has something to find.
func semanaDelVigia(ctx context.Context, st *store.Store) error {
	var lines []store.LogLine
	at := time.Now().Add(-time.Hour)
	for i, l := range []struct {
		level, process, msg string
		n                   int
	}{{"WARN", "control", "e2e: the registry did not answer", 12}, {"WARN", "worker", "e2e: a webhook came late", 8}, {"ERROR", "worker", "e2e: a push was refused", 2}} {
		for j := range l.n {
			lines = append(lines, store.LogLine{At: at.Add(-time.Duration(i*24+j) * time.Hour), Level: l.level, Process: l.process, Message: l.msg})
		}
	}
	return st.AddLogLines(ctx, lines)
}

// modeloVigia is the lookout's fake model: a finding for each of the first
// three signals it is given, the third with no work suggested.
type modeloVigia struct{}

func (modeloVigia) Complete(_ context.Context, _ int64, _ string, req ia.Request) (ia.Response, error) {
	var out []map[string]any
	for _, line := range strings.Split(req.Messages[0].Content, "\n") {
		if !strings.HasPrefix(line, "- [") || len(out) == 3 {
			continue
		}
		clave, texto, ok := strings.Cut(strings.TrimPrefix(line, "- ["), "] ")
		if !ok {
			continue
		}
		if r := []rune(texto); len(r) > 90 {
			texto = string(r[:90])
		}
		out = append(out, map[string]any{"clave": clave, "titulo": "Seen: " + texto, "evidencia": "test evidence · " + clave, "accionable": len(out) < 2})
	}
	b, err := json.Marshal(out)
	return ia.Response{Text: string(b), Provider: store.AILocal, Model: "fake"}, err
}

// guardarEstado writes Playwright's storage state: the session cookie.
func guardarEstado(file, host string, c *http.Cookie) error {
	type cookie struct {
		Name     string  `json:"name"`
		Value    string  `json:"value"`
		Domain   string  `json:"domain"`
		Path     string  `json:"path"`
		Expires  float64 `json:"expires"`
		HTTPOnly bool    `json:"httpOnly"`
		Secure   bool    `json:"secure"`
		SameSite string  `json:"sameSite"`
	}
	b, err := json.MarshalIndent(map[string]any{
		"cookies": []cookie{{Name: c.Name, Value: c.Value, Domain: host, Path: "/", Expires: -1, HTTPOnly: true, SameSite: "Lax"}},
		"origins": []any{},
	}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(file, b, 0o600)
}

// credenciales keeps the fake App's credentials in memory.
type credenciales struct{ c *gh.Credentials }

func (m *credenciales) Load(context.Context) (*gh.Credentials, error)   { return m.c, nil }
func (m *credenciales) Save(_ context.Context, c *gh.Credentials) error { m.c = c; return nil }

// repo is a fake repository: its files by path.
type repo struct {
	gh.Repo
	files map[string][]byte
}

// commit names the repository's only commit: the one of its files.
func (r *repo) commit() string {
	names := make([]string, 0, len(r.files))
	for n := range r.files {
		names = append(names, n)
	}
	sort.Strings(names)
	h := sha1.New()
	for _, n := range names {
		h.Write([]byte(n))
		h.Write(r.files[n])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// repositorios are the fake installation's repositories: one per example,
// carrying it as its rendimiento.yaml, and a Node app without one (the
// wizard proposes a rendimiento.yaml for it).
func repositorios() (map[string]*repo, error) {
	todos, err := ejemplos.Todos()
	if err != nil {
		return nil, err
	}
	out := map[string]*repo{}
	add := func(name string, files map[string][]byte) {
		full := cuenta + "/" + name
		out[full] = &repo{Repo: gh.Repo{ID: int64(len(out) + 1), FullName: full, Name: name, DefaultBranch: "main",
			HTMLURL: "https://github.com/" + full, PushedAt: time.Now().Add(-time.Duration(len(out)) * time.Hour).Format(time.RFC3339)},
			files: files}
	}
	for _, e := range todos {
		add(e.Nombre, map[string][]byte{spec.FileName: e.Crudo, "README.md": []byte("# " + e.Nombre + "\n")})
	}
	// Vecina's own repository, on her account: seen only through her
	// installation.
	full := vecina + "/huerto"
	out[full] = &repo{Repo: gh.Repo{ID: int64(len(out) + 1), FullName: full, Name: "huerto", DefaultBranch: "main",
		HTMLURL: "https://github.com/" + full, PushedAt: time.Now().Format(time.RFC3339)},
		files: map[string][]byte{spec.FileName: []byte("# Vecina's garden: one web service.\nservices:\n  - name: web\n    port: 3000\n"), "README.md": []byte("# huerto\n")}}
	add("tienda-node", map[string][]byte{
		"package.json": []byte(`{"name": "tienda", "version": "1.0.0", "scripts": {"start": "node server.js"}, "dependencies": {"express": "^4.21.0"}}`),
		"server.js":    []byte("require('express')().get('/', (_, r) => r.send('hola')).listen(process.env.PORT || 3000);\n"),
	})
	return out, nil
}

// forjaFalsa is the fake Forgejo, connected and authorized as "ana".
type forjaFalsa struct {
	forja  *forgejo.Forja
	cerrar func()
}

// forgejoFalso connects a fake Forgejo (forgejotest) with the repository
// ana/tienda-forgejo, a Node app without a rendimiento.yaml. Its connection
// is stored as one made on the Environment page and already authorized;
// its secret is kept in memory.
func forgejoFalso(ctx context.Context, st *store.Store, base string) (*forjaFalsa, error) {
	srv := forgejotest.New()
	srv.AddRepo("ana/tienda-forgejo", map[string]string{
		"package.json": `{"name": "tienda-forgejo", "version": "1.0.0", "scripts": {"start": "node server.js"}, "dependencies": {"express": "^4.21.0"}}`,
		"server.js":    "require('express')().get('/', (_, r) => r.send('hola')).listen(process.env.PORT || 3000);\n",
	})
	c, err := st.AddForgejoConnection(ctx, srv.URL, srv.ClientID, persona)
	if err != nil {
		srv.Close()
		return nil, err
	}
	if err := st.SetForgejoUsername(ctx, c.ID, srv.User); err != nil {
		srv.Close()
		return nil, err
	}
	keys := &llaveroFalso{m: map[int64]forgejo.Secret{}}
	// The fake's first token (see forgejotest.New), as if just authorized.
	keys.m[c.ID] = forgejo.Secret{ClientSecret: srv.ClientSecret, WebhookSecret: "pruebas-forgejo",
		AccessToken: "acceso-0", RefreshToken: "renueva-0", Expires: time.Now().Add(24 * time.Hour)}
	return &forjaFalsa{forja: &forgejo.Forja{Connections: api.ForgejoStore{Store: st}, Keys: keys, BaseURL: base}, cerrar: srv.Close}, nil
}

// llaveroFalso keeps the fake Forgejo's secret in memory.
type llaveroFalso struct {
	mu sync.Mutex
	m  map[int64]forgejo.Secret
}

func (l *llaveroFalso) Load(_ context.Context, id int64) (*forgejo.Secret, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	s, ok := l.m[id]
	if !ok {
		return nil, nil
	}
	return &s, nil
}

func (l *llaveroFalso) Save(_ context.Context, id int64, s *forgejo.Secret) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.m[id] = *s
	return nil
}

// githubFalso answers the GitHub API calls the wizard makes: the App's
// installations and tokens, the installation's repositories, and their
// trees and files. Anything else is logged and answered 404, so a test
// that needs more says so.
func githubFalso(repos map[string]*repo, log *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	jsonOK := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	permisos := map[string]string{"contents": "write", "pull_requests": "write", "checks": "write", "metadata": "read"}
	instalacion := map[string]any{"id": 1, "account": map[string]string{"login": cuenta}, "permissions": permisos}
	// The App on vecina's own account: its token is "vecina", and it sees
	// only her repositories.
	deVecina := map[string]any{"id": 2, "account": map[string]string{"login": vecina}, "permissions": permisos}
	suya := func(r *http.Request) bool { return r.Header.Get("Authorization") == "token "+vecina }
	mux.HandleFunc("GET /app", func(w http.ResponseWriter, _ *http.Request) {
		jsonOK(w, map[string]any{"id": 1, "slug": "rendimiento-pruebas", "name": "rendimiento-pruebas"})
	})
	mux.HandleFunc("GET /app/installations", func(w http.ResponseWriter, _ *http.Request) { jsonOK(w, []any{instalacion, deVecina}) })
	mux.HandleFunc("GET /app/installations/1", func(w http.ResponseWriter, _ *http.Request) { jsonOK(w, instalacion) })
	mux.HandleFunc("GET /app/installations/2", func(w http.ResponseWriter, _ *http.Request) { jsonOK(w, deVecina) })
	mux.HandleFunc("POST /app/installations/1/access_tokens", func(w http.ResponseWriter, _ *http.Request) {
		jsonOK(w, map[string]any{"token": "pruebas", "expires_at": time.Now().Add(time.Hour).Format(time.RFC3339)})
	})
	mux.HandleFunc("POST /app/installations/2/access_tokens", func(w http.ResponseWriter, _ *http.Request) {
		jsonOK(w, map[string]any{"token": vecina, "expires_at": time.Now().Add(time.Hour).Format(time.RFC3339)})
	})
	mux.HandleFunc("GET /installation/repositories", func(w http.ResponseWriter, r *http.Request) {
		list := []gh.Repo{}
		for _, rp := range repos {
			if strings.HasPrefix(rp.FullName, vecina+"/") == suya(r) {
				list = append(list, rp.Repo)
			}
		}
		sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
		jsonOK(w, map[string]any{"total_count": len(list), "repositories": list})
	})
	mux.HandleFunc("GET /repos/{owner}/{name}", func(w http.ResponseWriter, r *http.Request) {
		if rp := repos[r.PathValue("owner")+"/"+r.PathValue("name")]; rp != nil {
			jsonOK(w, rp.Repo)
			return
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("GET /repos/{owner}/{name}/git/trees/{ref}", func(w http.ResponseWriter, r *http.Request) {
		rp := repos[r.PathValue("owner")+"/"+r.PathValue("name")]
		if rp == nil {
			http.NotFound(w, r)
			return
		}
		tree := []map[string]any{}
		dirs := map[string]bool{}
		for p, b := range rp.files {
			for d := p; strings.Contains(d, "/"); {
				d = d[:strings.LastIndex(d, "/")]
				dirs[d] = true
			}
			tree = append(tree, map[string]any{"path": p, "type": "blob", "sha": blobSHA(b), "size": len(b)})
		}
		for d := range dirs {
			tree = append(tree, map[string]any{"path": d, "type": "tree", "sha": blobSHA([]byte(d))})
		}
		jsonOK(w, map[string]any{"sha": rp.commit(), "tree": tree, "truncated": false})
	})
	mux.HandleFunc("GET /repos/{owner}/{name}/git/blobs/{sha}", func(w http.ResponseWriter, r *http.Request) {
		if rp := repos[r.PathValue("owner")+"/"+r.PathValue("name")]; rp != nil {
			for _, b := range rp.files {
				if blobSHA(b) == r.PathValue("sha") {
					jsonOK(w, map[string]any{"content": base64.StdEncoding.EncodeToString(b), "encoding": "base64"})
					return
				}
			}
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("GET /repos/{owner}/{name}/commits/{ref}", func(w http.ResponseWriter, r *http.Request) {
		if rp := repos[r.PathValue("owner")+"/"+r.PathValue("name")]; rp != nil {
			jsonOK(w, map[string]any{"sha": rp.commit()})
			return
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("GET /repos/{owner}/{name}/contents/{path...}", func(w http.ResponseWriter, r *http.Request) {
		if rp := repos[r.PathValue("owner")+"/"+r.PathValue("name")]; rp != nil {
			if b, ok := rp.files[r.PathValue("path")]; ok {
				jsonOK(w, map[string]any{"content": base64.StdEncoding.EncodeToString(b), "encoding": "base64", "sha": blobSHA(b)})
				return
			}
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("GET /repos/{owner}/{name}/pulls", func(w http.ResponseWriter, _ *http.Request) { jsonOK(w, []any{}) })
	// Only the default branch: nothing is open, so Open branches says so.
	mux.HandleFunc("GET /repos/{owner}/{name}/branches", func(w http.ResponseWriter, r *http.Request) {
		if rp := repos[r.PathValue("owner")+"/"+r.PathValue("name")]; rp != nil {
			jsonOK(w, []any{map[string]any{"name": rp.DefaultBranch, "commit": map[string]any{"sha": rp.commit()}}})
			return
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		log.Warn("fake GitHub has no answer for this call", "method", r.Method, "path", r.URL.Path)
		http.NotFound(w, r)
	})
	return mux
}

// blobSHA names a file's contents, as git does (any stable name will do).
func blobSHA(b []byte) string {
	sum := sha1.Sum(b)
	return hex.EncodeToString(sum[:])
}
