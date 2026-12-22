package ruta

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Git is what /git/ needs from the platform: where an app's repository
// lives and the platform's own credential for it (the GitHub App's token,
// or the connection's), so an agent pushes through rendimiento and never
// holds a credential of the forja (encargo 115).
type Git interface {
	// GitRemoto is the repository's HTTPS address (ending in .git) and
	// the "user:password" for Basic auth.
	GitRemoto(ctx context.Context, app *store.App) (url, credencial string, err error)
}

// GitHandler serves git's smart HTTP protocol at /git/<app> for agents,
// with their agent key as the password (any user name):
//
//	git remote set-url origin https://<platform>/git/<app>
//
// Fetching needs a key that may see the app. Pushing needs a key that
// writes, and an open cargo; it may create, move or delete any branch but
// the app's default one. Tags and every other ref are refused too, with
// git's own report, so the agent reads why. What passes goes to the forja
// with the platform's credential; every push, passed or refused, goes to
// the bitácora with the key, its cargo, its encargo and the commits.
func (s *Server) GitHandler() http.Handler {
	return http.HandlerFunc(s.serveGit)
}

// gitRuta splits /git/<app>[.git]/<rest>: the app and what git asked for.
var gitRuta = regexp.MustCompile(`^/git/([a-z0-9][a-z0-9-]*)(?:\.git)?(/info/refs|/git-upload-pack|/git-receive-pack)$`)

func (s *Server) serveGit(w http.ResponseWriter, r *http.Request) {
	m := gitRuta.FindStringSubmatch(r.URL.Path)
	if m == nil {
		http.Error(w, "rendimiento: not a git address; use https://<platform>/git/<app>", http.StatusNotFound)
		return
	}
	name, que := m[1], m[2]
	servicio := ""
	switch {
	case que == "/info/refs" && r.Method == http.MethodGet:
		servicio = r.URL.Query().Get("service")
	case que == "/git-upload-pack" && r.Method == http.MethodPost:
		servicio = "git-upload-pack"
	case que == "/git-receive-pack" && r.Method == http.MethodPost:
		servicio = "git-receive-pack"
	}
	if servicio != "git-upload-pack" && servicio != "git-receive-pack" {
		http.Error(w, "rendimiento: only git's smart HTTP protocol is served here", http.StatusBadRequest)
		return
	}
	k, ok := s.gitLlave(r)
	if !ok {
		w.Header().Set("WWW-Authenticate", `Basic realm="rendimiento (agent key as the password)"`)
		http.Error(w, "rendimiento: an agent key is the password (Ruta → Journal → Access keys)", http.StatusUnauthorized)
		return
	}
	if s.Git == nil || s.Plataforma == nil {
		http.Error(w, "rendimiento: git for agents is off on this platform", http.StatusServiceUnavailable)
		return
	}
	app, err := s.Plataforma.GetApp(r.Context(), name)
	if err == nil && app.OrgID == k.OrgID && k.Oculta(app.Name) {
		http.Error(w, "rendimiento: "+app.Name+" is only seen by agents with a local model, and this key is of a model outside (encargo 120)", http.StatusForbidden)
		return
	}
	if err != nil || app.OrgID != k.OrgID || !k.AllowsApp(app.Name) {
		http.Error(w, "rendimiento: this key has no app "+name, http.StatusNotFound)
		return
	}
	push := servicio == "git-receive-pack"
	var cargo *store.Cargo
	if push {
		if !k.Writes() {
			http.Error(w, "rendimiento: this key only reads: pushing needs a collaborator's key", http.StatusForbidden)
			return
		}
		c, err := s.Store.OpenCargo(r.Context(), k.ID)
		if err != nil {
			http.Error(w, "rendimiento: take a cargo first (cargo_tomar), so the push has a purpose", http.StatusForbidden)
			return
		}
		cargo = &c
	}
	remoto, cred, err := s.Git.GitRemoto(r.Context(), app)
	if err != nil {
		http.Error(w, "rendimiento: cannot reach the app's repository: "+err.Error(), http.StatusBadGateway)
		return
	}

	body := io.Reader(r.Body)
	var cmds []refCmd
	var caps string
	if push && que == "/git-receive-pack" {
		if strings.EqualFold(r.Header.Get("Content-Encoding"), "gzip") {
			gz, err := gzip.NewReader(r.Body)
			if err != nil {
				http.Error(w, "rendimiento: "+err.Error(), http.StatusBadRequest)
				return
			}
			defer gz.Close()
			body = gz
			r.Header.Del("Content-Encoding")
		}
		var leido []byte
		cmds, caps, leido, err = leerComandos(body)
		if err != nil {
			http.Error(w, "rendimiento: "+err.Error(), http.StatusBadRequest)
			return
		}
		body = io.MultiReader(bytes.NewReader(leido), body)
		if motivo := protegida(app, cmds); motivo != "" {
			_, _ = io.Copy(io.Discard, io.LimitReader(body, maxDescartar))
			s.anotarPush(r.Context(), k, cargo, app, cmds, motivo)
			rechazar(w, cmds, caps, motivo)
			return
		}
	}

	destino := strings.TrimSuffix(remoto, "/") + que
	if que == "/info/refs" {
		destino += "?service=" + servicio
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, destino, body)
	if err != nil {
		http.Error(w, "rendimiento: "+err.Error(), http.StatusBadGateway)
		return
	}
	for _, h := range []string{"Content-Type", "Content-Encoding", "Accept", "Accept-Encoding", "Git-Protocol", "User-Agent"} {
		if v := r.Header.Get(h); v != "" {
			req.Header.Set(h, v)
		}
	}
	if cred != "" {
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(cred)))
	}
	res, err := s.gitHTTP().Do(req)
	if err != nil {
		if push && que == "/git-receive-pack" {
			s.anotarPush(r.Context(), k, cargo, app, cmds, "the forja did not answer: "+err.Error())
		}
		http.Error(w, "rendimiento: the forja did not answer: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		// The forja refused the platform's credential: never ask the agent
		// for one of the forja's.
		if push && que == "/git-receive-pack" {
			s.anotarPush(r.Context(), k, cargo, app, cmds, fmt.Sprintf("the forja refused the platform's credential (%d)", res.StatusCode))
		}
		http.Error(w, "rendimiento: the forja refused the platform's credential for "+app.Repo, http.StatusBadGateway)
		return
	}
	for _, h := range []string{"Content-Type", "Content-Encoding", "Cache-Control", "Expires", "Pragma"} {
		if v := res.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	w.WriteHeader(res.StatusCode)
	fl, _ := w.(http.Flusher)
	buf := make([]byte, 32<<10)
	for {
		n, rerr := res.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				break
			}
			if fl != nil {
				fl.Flush()
			}
		}
		if rerr != nil {
			break
		}
	}
	if push && que == "/git-receive-pack" {
		resultado := "ok"
		if res.StatusCode != http.StatusOK {
			resultado = fmt.Sprintf("the forja answered %d", res.StatusCode)
		}
		s.anotarPush(r.Context(), k, cargo, app, cmds, resultado)
	}
}

// maxDescartar bounds what a refused push may still send: its pack is read
// and thrown away so the client gets the report instead of a broken pipe.
const maxDescartar = 512 << 20

func (s *Server) gitHTTP() *http.Client {
	if s.GitHTTP != nil {
		return s.GitHTTP
	}
	return &http.Client{Timeout: 30 * time.Minute}
}

// gitLlave is the agent key the request carries: as the Basic password
// (git's way) or as a bearer token.
func (s *Server) gitLlave(r *http.Request) (store.AgentKey, bool) {
	token := ""
	if _, pass, ok := r.BasicAuth(); ok {
		token = pass
	} else if b, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		token = b
	}
	if token == "" {
		return store.AgentKey{}, false
	}
	info, err := s.verify(r.Context(), token, r)
	if err != nil || info == nil {
		return store.AgentKey{}, false
	}
	ki, ok := info.Extra["key"].(keyInfo)
	return ki.key, ok
}

// refCmd is one ref update a push asks for.
type refCmd struct{ Viejo, Nuevo, Ref string }

const ceros = "0000000000000000000000000000000000000000"

// leerComandos reads a receive-pack request's commands, up to its flush
// packet: each "old new ref", the first with the client's capabilities
// after a NUL. It returns the bytes it read, to send them on as they came.
func leerComandos(body io.Reader) (cmds []refCmd, caps string, leido []byte, err error) {
	br := bufio.NewReader(body)
	var buf bytes.Buffer
	for {
		var hdr [4]byte
		if _, err := io.ReadFull(br, hdr[:]); err != nil {
			return nil, "", nil, fmt.Errorf("a push that ends before its commands: %w", err)
		}
		buf.Write(hdr[:])
		n, err := strconv.ParseUint(string(hdr[:]), 16, 16)
		if err != nil {
			return nil, "", nil, errors.New("a push that is not git's protocol")
		}
		if n == 0 {
			break
		}
		if n < 4 {
			return nil, "", nil, errors.New("a push that is not git's protocol")
		}
		linea := make([]byte, n-4)
		if _, err := io.ReadFull(br, linea); err != nil {
			return nil, "", nil, fmt.Errorf("a push cut short: %w", err)
		}
		buf.Write(linea)
		l := strings.TrimSuffix(string(linea), "\n")
		if strings.HasPrefix(l, "shallow ") {
			continue
		}
		if strings.HasPrefix(l, "push-cert") {
			return nil, "", nil, errors.New("signed pushes are not taken here")
		}
		if i := strings.IndexByte(l, 0); i >= 0 {
			if caps == "" {
				caps = l[i+1:]
			}
			l = l[:i]
		}
		f := strings.Fields(l)
		if len(f) != 3 {
			return nil, "", nil, fmt.Errorf("a push command git would not send: %q", l)
		}
		cmds = append(cmds, refCmd{f[0], f[1], f[2]})
	}
	// What the reader buffered past the flush is part of the pack.
	resto, _ := br.Peek(br.Buffered())
	buf.Write(resto)
	return cmds, caps, buf.Bytes(), nil
}

// protegida says why a push is refused ("" when it may go): a branch may
// be created, moved or deleted, but never the app's default one; tags and
// every other ref are the platform's and the people's.
func protegida(app *store.App, cmds []refCmd) string {
	if len(cmds) == 0 {
		return ""
	}
	principal := "refs/heads/" + app.DefaultBranch
	for _, c := range cmds {
		switch {
		case app.DefaultBranch != "" && c.Ref == principal:
			return fmt.Sprintf("%s is the default branch: a person merges into it, agents push a branch of their own", app.DefaultBranch)
		case strings.HasPrefix(c.Ref, "refs/tags/"):
			return "tags are made by the platform's releases, not by agents"
		case !strings.HasPrefix(c.Ref, "refs/heads/"):
			return "agents push branches only (refs/heads/...)"
		}
	}
	return ""
}

// rechazar answers a refused push the way git's server does, so the client
// prints "! [remote rejected] ref (why)": the report-status, inside
// side-band when the client asked for it, with the reason as a remote line.
func rechazar(w http.ResponseWriter, cmds []refCmd, caps, motivo string) {
	capacidades := " " + caps + " "
	if !strings.Contains(capacidades, " report-status ") && !strings.Contains(capacidades, " report-status-v2 ") {
		http.Error(w, "rendimiento: push refused: "+motivo, http.StatusForbidden)
		return
	}
	var informe bytes.Buffer
	informe.WriteString(pkt("unpack ok\n"))
	for _, c := range cmds {
		informe.WriteString(pkt("ng " + c.Ref + " " + motivo + "\n"))
	}
	informe.WriteString("0000")
	w.Header().Set("Content-Type", "application/x-git-receive-pack-result")
	w.Header().Set("Cache-Control", "no-cache")
	var out bytes.Buffer
	if strings.Contains(capacidades, " side-band-64k ") || strings.Contains(capacidades, " side-band ") {
		out.WriteString(pkt("\x02rendimiento: push refused: " + motivo + "\n"))
		for b := informe.Bytes(); len(b) > 0; {
			n := min(len(b), 900)
			out.WriteString(pkt("\x01" + string(b[:n])))
			b = b[n:]
		}
		out.WriteString("0000")
	} else {
		out.Write(informe.Bytes())
	}
	_, _ = w.Write(out.Bytes())
}

// pkt is one pkt-line: its length in four hex digits, then the data.
func pkt(s string) string { return fmt.Sprintf("%04x%s", len(s)+4, s) }

// encargoDeRama is the encargo a branch answers (feature/encargo-115-...).
var encargoDeRama = regexp.MustCompile(`^refs/heads/(?:feature|fix)/encargo-(\d+)(?:-|$)`)

// anotarPush writes a push to the bitácora: the key, its cargo, the
// encargo each branch answers, and the commits each ref went between.
func (s *Server) anotarPush(ctx context.Context, k store.AgentKey, cargo *store.Cargo, app *store.App, cmds []refCmd, resultado string) {
	refs := make([]string, 0, len(cmds))
	cambios := make([]map[string]string, 0, len(cmds))
	var encargos []int64
	for _, c := range cmds {
		refs = append(refs, strings.TrimPrefix(c.Ref, "refs/heads/"))
		cambio := map[string]string{"ref": c.Ref, "de": corto(c.Viejo), "a": corto(c.Nuevo)}
		if c.Nuevo == ceros {
			cambio["a"] = "deleted"
		}
		cambios = append(cambios, cambio)
		if m := encargoDeRama.FindStringSubmatch(c.Ref); m != nil {
			if id, err := strconv.ParseInt(m[1], 10, 64); err == nil {
				encargos = append(encargos, id)
			}
		}
	}
	b := store.Bitacora{OrgID: k.OrgID, QuienTipo: store.QuienAgente, Quien: k.Name, Por: "git", Accion: "git_push",
		Sobre: map[string]string{"app": app.Name, "ramas": strings.Join(refs, ", ")}, Resultado: resultado,
		Detalle: map[string]any{"cambios": cambios}}
	if cargo != nil {
		b.Detalle["cargo"] = cargo.ID
	}
	if len(encargos) > 0 {
		b.Detalle["encargos"] = encargos
	}
	if _, err := s.Store.AnotarBitacora(context.WithoutCancel(ctx), b); err != nil && s.Log != nil {
		s.Log.Warn("bitácora", "action", "git_push", "err", err)
	}
}

func corto(sha string) string {
	if sha == ceros {
		return "new"
	}
	return short(sha)
}
