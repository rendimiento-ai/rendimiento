package github

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/detect"
)

func newApp(t *testing.T, handler http.Handler) (*App, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pemKey := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	a, err := New(Credentials{AppID: 123, PrivateKey: string(pemKey)})
	if err != nil {
		t.Fatal(err)
	}
	if handler != nil {
		srv := httptest.NewServer(handler)
		t.Cleanup(srv.Close)
		a.BaseURL = srv.URL
	}
	return a, key
}

func TestJWTIsValidRS256(t *testing.T) {
	a, key := newApp(t, nil)
	tok, err := a.JWT(time.Unix(1_700_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		t.Fatalf("jwt = %s", tok)
	}
	sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], sig); err != nil {
		t.Fatalf("signature invalid: %v", err)
	}
	payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var claims map[string]any
	json.Unmarshal(payload, &claims)
	if claims["iss"] != "123" || claims["iat"].(float64) != 1_700_000_000-60 {
		t.Fatalf("claims = %v", claims)
	}
}

func TestInstallationTokenCached(t *testing.T) {
	var calls atomic.Int32
	a, _ := newApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/app/installations/7/access_tokens" || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			http.Error(w, "bad", 400)
			return
		}
		calls.Add(1)
		json.NewEncoder(w).Encode(map[string]any{"token": "ghs_x", "expires_at": time.Now().Add(time.Hour)})
	}))
	for i := 0; i < 3; i++ {
		tok, err := a.InstallationToken(context.Background(), 7)
		if err != nil || tok != "ghs_x" {
			t.Fatalf("token = %q %v", tok, err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("token fetched %d times", calls.Load())
	}
}

// A clone token must last while its pod waits to clone: one with less than
// CloneValidity left is replaced, though other calls may still use it.
func TestCloneTokenLastsTheWait(t *testing.T) {
	var calls atomic.Int32
	a, _ := newApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		json.NewEncoder(w).Encode(map[string]any{"token": fmt.Sprintf("ghs_%d", n), "expires_at": time.Now().Add(20 * time.Minute)})
	}))
	if tok, _ := a.InstallationToken(context.Background(), 7); tok != "ghs_1" {
		t.Fatalf("first token %q", tok)
	}
	if tok, _ := a.InstallationToken(context.Background(), 7); tok != "ghs_1" {
		t.Fatalf("20 minutes left is enough for an API call: %q", tok)
	}
	if tok, _ := a.InstallationTokenFor(context.Background(), 7, CloneValidity); tok != "ghs_2" {
		t.Fatalf("20 minutes left is not enough for a clone: %q", tok)
	}
}

func TestInstallationsOnlyAllowedAccounts(t *testing.T) {
	a, _ := newApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `[{"id":1,"account":{"login":"p0dxD"}},{"id":2,"account":{"login":"Example-Paginas"}},{"id":3,"account":{"login":"stranger"}}]`)
	}))
	ctx := context.Background()
	if all, err := a.Installations(ctx); err != nil || len(all) != 3 {
		t.Fatalf("no accounts set: %v %v", all, err)
	}
	h := &Holder{Accounts: []string{"p0dxd", "example-paginas"}}
	h.Set(a)
	got, err := a.Installations(ctx)
	if err != nil || len(got) != 2 || got[0].ID != 1 || got[1].ID != 2 {
		t.Fatalf("installations = %+v %v", got, err)
	}
	if _, err := a.Installation(ctx, 3); err == nil {
		t.Error("a stranger's installation: want an error")
	}
	if !a.Allows("P0DXD") || a.Allows("stranger") {
		t.Error("Allows ignores case and refuses other accounts")
	}
	if _, _, err := h.ForOwner(ctx, "stranger"); err == nil {
		t.Error("ForOwner found a stranger's installation")
	}
}

// fakeRepo serves a tree and blobs for a small monorepo, and records PR calls.
func fakeRepo(t *testing.T, files map[string]string, prCalls *[]string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		enc := json.NewEncoder(w)
		switch {
		case strings.HasSuffix(r.URL.Path, "/access_tokens"):
			enc.Encode(map[string]any{"token": "ghs_x", "expires_at": time.Now().Add(time.Hour)})
		case strings.Contains(r.URL.Path, "/git/trees/") && r.Method == http.MethodGet:
			var tree []map[string]any
			dirs := map[string]bool{}
			for p, c := range files {
				tree = append(tree, map[string]any{"path": p, "type": "blob", "sha": "blob:" + p, "size": len(c)})
				if i := strings.LastIndex(p, "/"); i > 0 && !dirs[p[:i]] {
					dirs[p[:i]] = true
					tree = append(tree, map[string]any{"path": p[:i], "type": "tree", "sha": "t"})
				}
			}
			enc.Encode(map[string]any{"tree": tree})
		case strings.Contains(r.URL.Path, "/git/blobs/"):
			p := strings.SplitN(r.URL.Path, "/git/blobs/blob:", 2)[1]
			enc.Encode(map[string]string{"content": base64.StdEncoding.EncodeToString([]byte(files[p])), "encoding": "base64"})
		case r.URL.Path == "/repos/o/r/git/ref/heads/main":
			enc.Encode(map[string]any{"object": map[string]string{"sha": "base-sha"}})
		case r.URL.Path == "/repos/o/r/git/commits/base-sha":
			enc.Encode(map[string]any{"tree": map[string]string{"sha": "base-tree"}})
		case r.Method == http.MethodPost:
			b, _ := io.ReadAll(r.Body)
			*prCalls = append(*prCalls, r.URL.Path+" "+string(b))
			switch r.URL.Path {
			case "/repos/o/r/git/refs":
				http.Error(w, `{"message":"Reference already exists"}`, http.StatusUnprocessableEntity)
			case "/repos/o/r/pulls":
				enc.Encode(map[string]any{"number": 5, "html_url": "https://github.com/o/r/pull/5"})
			default:
				enc.Encode(map[string]string{"sha": "new-sha"})
			}
		case r.Method == http.MethodPatch:
			*prCalls = append(*prCalls, "PATCH "+r.URL.Path)
			enc.Encode(map[string]string{})
		default:
			http.NotFound(w, r)
		}
	})
}

func TestRepoFSDrivesDetection(t *testing.T) {
	files := map[string]string{
		"README.md":            "hi",
		"api/requirements.txt": "fastapi\n",
		"api/app/main.py":      "",
		"web/package.json":     `{"scripts":{"build":"next build"},"dependencies":{"next":"15"}}`,
	}
	var calls []string
	a, _ := newApp(t, fakeRepo(t, files, &calls))
	rfs, err := a.Client(7).FS(context.Background(), "o/r", "main")
	if err != nil {
		t.Fatal(err)
	}
	rs, err := detect.Detect(rfs)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 2 || rs[0].Framework != "fastapi" || rs[0].Entrypoint != "app.main:app" || rs[1].Framework != "next" {
		t.Fatalf("detect over RepoFS = %+v", rs)
	}
}

func TestOpenPRSingleCommit(t *testing.T) {
	var calls []string
	a, _ := newApp(t, fakeRepo(t, nil, &calls))
	pr, err := a.Client(7).OpenPR(context.Background(), "o/r", "main", "rendimiento/onboard", "Deploy with rendimiento", "body",
		map[string]string{"rendimiento.yaml": "services: []", "Dockerfile": "FROM x"})
	if err != nil {
		t.Fatal(err)
	}
	if pr.Number != 5 {
		t.Fatalf("pr = %+v", pr)
	}
	joined := strings.Join(calls, "\n")
	for _, want := range []string{`"base_tree":"base-tree"`, `"parents":["base-sha"]`, "PATCH /repos/o/r/git/refs/heads/rendimiento/onboard", `"head":"rendimiento/onboard"`} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %s in calls:\n%s", want, joined)
		}
	}
}

func TestVerifyWebhook(t *testing.T) {
	body := []byte(`{"ref":"refs/heads/main"}`)
	mac := hmac.New(sha256.New, []byte("s3cret"))
	mac.Write(body)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if !VerifyWebhook("s3cret", body, sig) {
		t.Fatal("valid signature rejected")
	}
	for _, bad := range []string{"", "sha256=00", sig[:len(sig)-2] + "00", strings.TrimPrefix(sig, "sha256=")} {
		if VerifyWebhook("s3cret", body, bad) {
			t.Fatalf("accepted %q", bad)
		}
	}
	if VerifyWebhook("", body, sig) {
		t.Fatal("empty secret must reject")
	}
}

// A repository comes down in one archive: its text files by path, without
// the archive's top folder, big files or binary ones.
func TestFilesFromOneArchive(t *testing.T) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	add := func(name string, body []byte) {
		_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
		_, _ = tw.Write(body)
	}
	_ = tw.WriteHeader(&tar.Header{Name: "o-r-abc123/", Typeflag: tar.TypeDir, Mode: 0o755})
	add("o-r-abc123/main.go", []byte("package main\n"))
	add("o-r-abc123/web/app.ts", []byte("export {}\n"))
	add("o-r-abc123/logo.png", []byte{0x89, 'P', 'N', 'G', 0, 1})
	add("o-r-abc123/big.txt", []byte(strings.Repeat("x", 200)))
	_ = tw.Close()
	_ = zw.Close()
	a, _ := newApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/access_tokens"):
			_ = json.NewEncoder(w).Encode(map[string]any{"token": "t", "expires_at": time.Now().Add(time.Hour)})
		case r.URL.Path == "/repos/o/r/tarball/encargo-7":
			_, _ = w.Write(buf.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	files, err := a.Client(7).Files(context.Background(), "o/r", "encargo-7", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || string(files["main.go"]) != "package main\n" || string(files["web/app.ts"]) != "export {}\n" {
		t.Fatalf("files = %v", files)
	}
}

// A branch that exists is kept when it contains the commit to start from,
// and moved to it when it was made from elsewhere.
func TestCreateBranchFromTheRightCommit(t *testing.T) {
	var moved []string
	status := "behind"
	a, _ := newApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/access_tokens"):
			_ = json.NewEncoder(w).Encode(map[string]any{"token": "t", "expires_at": time.Now().Add(time.Hour)})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/o/r/git/refs":
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"message":"Reference already exists"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/repos/o/r/compare/abc...encargo-8":
			_ = json.NewEncoder(w).Encode(map[string]string{"status": status})
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/o/r/git/refs/heads/encargo-8":
			b, _ := io.ReadAll(r.Body)
			moved = append(moved, string(b))
		default:
			http.NotFound(w, r)
		}
	}))
	c := a.Client(7)
	if err := c.CreateBranch(context.Background(), "o/r", "encargo-8", "abc"); err != nil || len(moved) != 1 || !strings.Contains(moved[0], `"force":true`) {
		t.Fatalf("made from elsewhere: moved %v (%v)", moved, err)
	}
	status = "ahead"
	if err := c.CreateBranch(context.Background(), "o/r", "encargo-8", "abc"); err != nil || len(moved) != 1 {
		t.Fatalf("containing it: moved %v (%v)", moved, err)
	}
}

// A 401 from a computer whose clock is off says so: GitHub refuses the
// app's signature as "Bad credentials", which does not say why.
func TestRelojAdelantado(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Date", time.Now().Add(-10*time.Hour).UTC().Format(http.TimeFormat))
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"message":"Bad credentials"}`)
	}))
	defer srv.Close()
	err := (&App{}).do(context.Background(), "", http.MethodGet, srv.URL+"/app/installations", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "clock is 10 h ahead of GitHub's") {
		t.Fatalf("got %v", err)
	}
	now := time.Now()
	for _, tc := range []struct {
		date string
		want time.Duration
	}{
		{now.Add(-30 * time.Second).UTC().Format(http.TimeFormat), 0},
		{now.Add(5 * time.Minute).UTC().Format(http.TimeFormat), -5 * time.Minute},
		{"", 0},
	} {
		if got := desfase(tc.date, now).Round(time.Minute); got != tc.want {
			t.Errorf("%q: %v, want %v", tc.date, got, tc.want)
		}
	}
	if got := duracion(5*time.Hour + 3*time.Minute); got != "5 h 3 min" {
		t.Errorf("duracion: %q", got)
	}
}

// A merge writes each file with the mode it had: a script stays
// executable, a file new to the branch takes main's mode.
func TestCommitMergeKeepsModes(t *testing.T) {
	var trees []string
	a, _ := newApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		enc := json.NewEncoder(w)
		switch {
		case strings.HasSuffix(r.URL.Path, "/access_tokens"):
			enc.Encode(map[string]any{"token": "ghs_x", "expires_at": time.Now().Add(time.Hour)})
		case r.URL.Path == "/repos/o/r/commits/rama":
			enc.Encode(map[string]string{"sha": "head-sha"})
		case r.URL.Path == "/repos/o/r/git/commits/head-sha":
			enc.Encode(map[string]any{"tree": map[string]string{"sha": "head-tree"}})
		case r.URL.Path == "/repos/o/r/git/trees/head-sha":
			enc.Encode(map[string]any{"tree": []map[string]string{
				{"path": "hack", "type": "tree", "mode": "040000"},
				{"path": "hack/ci.sh", "type": "blob", "mode": "100755"},
				{"path": "README.md", "type": "blob", "mode": "100644"},
			}})
		case r.URL.Path == "/repos/o/r/git/trees/main-sha":
			enc.Encode(map[string]any{"tree": []map[string]string{
				{"path": "hack/ci.sh", "type": "blob", "mode": "100755"},
				{"path": "hack/nuevo.sh", "type": "blob", "mode": "100755"},
			}})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/o/r/git/trees":
			b, _ := io.ReadAll(r.Body)
			trees = append(trees, string(b))
			enc.Encode(map[string]string{"sha": "new-tree"})
		case r.Method == http.MethodPost:
			enc.Encode(map[string]string{"sha": "new-sha"})
		case r.Method == http.MethodPatch:
			enc.Encode(map[string]string{})
		default:
			http.NotFound(w, r)
		}
	}))
	files := map[string][]byte{"hack/ci.sh": []byte("#!/bin/sh\n"), "hack/nuevo.sh": []byte("#!/bin/sh\n"), "README.md": []byte("hola"), "otro.txt": []byte("x")}
	if _, err := a.Client(7).CommitMerge(context.Background(), "o/r", "rama", "head-sha", "main-sha", "Merge main", files, nil); err != nil {
		t.Fatal(err)
	}
	if len(trees) != 1 {
		t.Fatalf("trees posted: %v", trees)
	}
	var body struct {
		Tree []struct{ Path, Mode string } `json:"tree"`
	}
	if err := json.Unmarshal([]byte(trees[0]), &body); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"hack/ci.sh": "100755", "hack/nuevo.sh": "100755", "README.md": "100644", "otro.txt": "100644"}
	for _, e := range body.Tree {
		if want[e.Path] != e.Mode {
			t.Errorf("%s: mode %s, want %s", e.Path, e.Mode, want[e.Path])
		}
	}
}

// A file over 1 MB comes from the contents API without its content; it is
// read from its blob.
func TestFileAtLargeFileFromItsBlob(t *testing.T) {
	big := strings.Repeat(`{"name":"web","lockfileVersion":3}`+"\n", 40_000) // ~1.4 MB
	a, _ := newApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/access_tokens"):
			_ = json.NewEncoder(w).Encode(map[string]any{"token": "t", "expires_at": time.Now().Add(time.Hour)})
		case r.URL.Path == "/repos/o/r/contents/package-lock.json" && r.URL.Query().Get("ref") == "renovate/react":
			_ = json.NewEncoder(w).Encode(map[string]any{"type": "file", "encoding": "none", "content": "", "size": len(big), "sha": "b10b"})
		case r.URL.Path == "/repos/o/r/contents/small.txt":
			_ = json.NewEncoder(w).Encode(map[string]any{"type": "file", "encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte("hola")), "size": 4, "sha": "5a11"})
		case r.URL.Path == "/repos/o/r/git/blobs/b10b":
			_ = json.NewEncoder(w).Encode(map[string]any{"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte(big)), "size": len(big)})
		default:
			http.NotFound(w, r)
		}
	}))
	c := a.Client(7)
	got, err := c.FileAt(context.Background(), "o/r", "package-lock.json", "renovate/react")
	if err != nil || string(got) != big {
		t.Fatalf("large file: %d bytes, %v", len(got), err)
	}
	if got, err := c.FileAt(context.Background(), "o/r", "small.txt", "main"); err != nil || string(got) != "hola" {
		t.Fatalf("small file: %q, %v", got, err)
	}
	if _, err := c.FileAt(context.Background(), "o/r", "missing.txt", "main"); !IsNotFound(err) {
		t.Fatalf("missing file: %v", err)
	}
}

// A repository with no commits (a configuration repository created empty)
// takes its first file through the contents API, which makes the branch;
// the rest go on top of it.
func TestCommitFilesInAnEmptyRepository(t *testing.T) {
	var put string
	var trees int
	made := false
	a, _ := newApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		enc := json.NewEncoder(w)
		switch {
		case strings.HasSuffix(r.URL.Path, "/access_tokens"):
			enc.Encode(map[string]any{"token": "ghs_x", "expires_at": time.Now().Add(time.Hour)})
		case r.URL.Path == "/repos/o/config/commits/main" && !made:
			w.WriteHeader(http.StatusConflict)
			enc.Encode(map[string]string{"message": "Git Repository is empty."})
		case r.URL.Path == "/repos/o/config/commits/main":
			enc.Encode(map[string]string{"sha": "first-sha"})
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/repos/o/config/contents/"):
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			put = strings.TrimPrefix(r.URL.Path, "/repos/o/config/contents/") + "@" + body["branch"]
			made = true
			enc.Encode(map[string]any{"commit": map[string]string{"sha": "first-sha"}})
		case r.URL.Path == "/repos/o/config/git/commits/first-sha":
			enc.Encode(map[string]any{"tree": map[string]string{"sha": "first-tree"}})
		case r.URL.Path == "/repos/o/config/git/trees/first-sha":
			enc.Encode(map[string]any{"tree": []map[string]string{}})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/o/config/git/trees":
			trees++
			enc.Encode(map[string]string{"sha": "new-tree"})
		case r.Method == http.MethodPost:
			enc.Encode(map[string]string{"sha": "second-sha"})
		case r.Method == http.MethodPatch:
			enc.Encode(map[string]string{})
		default:
			http.NotFound(w, r)
		}
	}))
	files := map[string][]byte{"README.md": []byte("# shop"), "base/rendimiento.yaml": []byte("a: 1"), "ambientes/produccion/version.yaml": []byte("numero: 1")}
	sha, err := a.Client(7).CommitFiles(context.Background(), "o/config", "main", "shop #1", files, nil)
	if err != nil {
		t.Fatal(err)
	}
	if put != "README.md@main" {
		t.Errorf("first file: %q, want README.md on main", put)
	}
	if trees != 1 || sha != "second-sha" {
		t.Errorf("the rest: %d trees, commit %q", trees, sha)
	}

	// A branch that moved (409 for another reason) is still an error.
	if !emptyRepo(&APIError{Status: 409, Body: `{"message":"Git Repository is empty."}`}) || emptyRepo(&APIError{Status: 409, Body: "conflict"}) || emptyRepo(&APIError{Status: 404}) {
		t.Error("emptyRepo")
	}
}

// Right after the first commit GitHub may still say the repository is
// empty: the rest waits for that commit instead of starting over, so the
// repository gets two commits, not three (hello-rendimiento-espejo, encargo
// 158).
func TestCommitFilesWaitsForTheFirstCommit(t *testing.T) {
	firstCommitWait = time.Millisecond
	t.Cleanup(func() { firstCommitWait = 500 * time.Millisecond })
	var puts, trees int
	lag := 2 // answers of «empty» after the first commit
	made := false
	a, _ := newApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		enc := json.NewEncoder(w)
		switch {
		case strings.HasSuffix(r.URL.Path, "/access_tokens"):
			enc.Encode(map[string]any{"token": "ghs_x", "expires_at": time.Now().Add(time.Hour)})
		case r.URL.Path == "/repos/o/config/commits/main" && (!made || lag > 0):
			if made {
				lag--
			}
			w.WriteHeader(http.StatusConflict)
			enc.Encode(map[string]string{"message": "Git Repository is empty."})
		case r.URL.Path == "/repos/o/config/commits/main":
			enc.Encode(map[string]string{"sha": "first-sha"})
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/repos/o/config/contents/"):
			puts++
			made = true
			enc.Encode(map[string]any{"commit": map[string]string{"sha": "first-sha"}})
		case r.URL.Path == "/repos/o/config/git/commits/first-sha":
			enc.Encode(map[string]any{"tree": map[string]string{"sha": "first-tree"}})
		case r.URL.Path == "/repos/o/config/git/trees/first-sha":
			enc.Encode(map[string]any{"tree": []map[string]string{}})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/o/config/git/trees":
			trees++
			enc.Encode(map[string]string{"sha": "new-tree"})
		case r.Method == http.MethodPost:
			enc.Encode(map[string]string{"sha": "second-sha"})
		case r.Method == http.MethodPatch:
			enc.Encode(map[string]string{})
		default:
			http.NotFound(w, r)
		}
	}))
	files := map[string][]byte{"README.md": []byte("# shop"), "base/rendimiento.yaml": []byte("a: 1"), "ambientes/produccion/destino.yaml": []byte("tipo: local")}
	sha, err := a.Client(7).CommitFiles(context.Background(), "o/config", "main", "shop #1", files, nil)
	if err != nil {
		t.Fatal(err)
	}
	if puts != 1 || trees != 1 || sha != "second-sha" || lag != 0 {
		t.Fatalf("%d first commits, %d trees, commit %q, %d «empty» left", puts, trees, sha, lag)
	}
}
