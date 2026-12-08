package forgejo_test

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forgejo"
	"github.com/rendimiento-ai/rendimiento/internal/forgejo/forgejotest"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
)

// conexiones is a store with the connections given.
type conexiones []*forgejo.Connection

func (c conexiones) ForgejoConnection(_ context.Context, id int64) (*forgejo.Connection, error) {
	for _, x := range c {
		if x.ID == id {
			return x, nil
		}
	}
	return nil, forgejo.ErrNotConnected
}

func (c conexiones) ForgejoConnections(context.Context) ([]*forgejo.Connection, error) { return c, nil }

// llavero keeps secrets in memory.
type llavero struct {
	mu sync.Mutex
	m  map[int64]forgejo.Secret
}

func (l *llavero) Load(_ context.Context, id int64) (*forgejo.Secret, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	s, ok := l.m[id]
	if !ok {
		return nil, nil
	}
	return &s, nil
}

func (l *llavero) Save(_ context.Context, id int64, s *forgejo.Secret) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.m[id] = *s
	return nil
}

// nueva is a forja on a fake Forgejo (connection 1) with the repository
// ana/tienda, plus a second connection elsewhere (2).
func nueva(t *testing.T) (*forgejo.Forja, *forgejotest.Server, *llavero, string) {
	t.Helper()
	fj := forgejotest.New()
	t.Cleanup(fj.Close)
	fj.AddRepo("ana/tienda", map[string]string{"go.mod": "module tienda\n", "main.go": "package main\n", "web/index.html": "<p>hola</p>"})
	keys := &llavero{m: map[int64]forgejo.Secret{
		1: {ClientSecret: "secreto", WebhookSecret: "firma-1", AccessToken: "acceso-0", RefreshToken: "renueva-0", Expires: time.Now().Add(time.Hour)},
		2: {ClientSecret: "otro", WebhookSecret: "firma-2"},
	}}
	f := &forgejo.Forja{
		Connections: conexiones{
			{ID: 1, BaseURL: fj.URL, ClientID: "cliente", Username: "ana"},
			{ID: 2, BaseURL: "https://git.example.lan", ClientID: "otro"},
		},
		Keys: keys, BaseURL: "https://rendimiento.example.com",
	}
	return f, fj, keys, forgejo.Host(fj.URL) + "/ana/tienda"
}

func ptr(s string) *string { return &s }

func TestNormalizeURL(t *testing.T) {
	for in, want := range map[string]string{
		"git.example.lan":           "https://git.example.lan",
		"https://Git.Example.com/":  "https://git.example.com",
		"http://forgejo:3000":       "http://forgejo:3000",
		"http://192.168.1.20:3000/": "http://192.168.1.20:3000",
		"https://example.com/git/":  "https://example.com/git",
	} {
		if got, err := forgejo.NormalizeURL(in); err != nil || got != want {
			t.Errorf("%q: %q %v, want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "http://git.example.com", "ftp://git.example.lan", "https://a:b@git.example.lan", "https://git.example.lan/?x=1"} {
		if _, err := forgejo.NormalizeURL(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

func TestHoldsAndNames(t *testing.T) {
	f, fj, _, repo := nueva(t)
	ctx := context.Background()
	if !f.Holds(ctx, repo) || !f.Holds(ctx, "git.example.lan/x/y") || f.Holds(ctx, "gitlab.com/x/y") || f.Holds(ctx, "github.com/x") {
		t.Fatal("Holds")
	}
	c := &forgejo.Connection{BaseURL: fj.URL}
	if got := forgejo.Login(c, "ana"); got != "ana@"+forgejo.Host(fj.URL) {
		t.Fatalf("login %q", got)
	}
	u, err := f.CloneURL(ctx, 1, repo)
	if err != nil || u != fj.URL+"/ana/tienda.git" {
		t.Fatalf("clone %q %v", u, err)
	}
	if tok, err := f.CloneToken(ctx, 1); err != nil || tok != "oauth2:acceso-0" {
		t.Fatalf("clone token %q %v", tok, err)
	}
	if err := f.Ready(); err != nil {
		t.Fatal(err)
	}
	if err := (&forgejo.Forja{Connections: conexiones{}}).Ready(); !errors.Is(err, forgejo.ErrNotConnected) {
		t.Fatalf("ready without connections: %v", err)
	}
}

func TestReading(t *testing.T) {
	f, fj, _, repo := nueva(t)
	ctx := context.Background()
	raw, err := f.FileAt(ctx, 1, repo, "web/index.html", "main")
	if err != nil || string(raw) != "<p>hola</p>" {
		t.Fatalf("file %q %v", raw, err)
	}
	if _, err := f.FileAt(ctx, 1, repo, "nada.txt", "main"); !forja.IsNotFound(err) {
		t.Fatalf("missing file: %v", err)
	}
	tree, err := f.RepoFS(ctx, 1, repo, "main")
	if err != nil {
		t.Fatal(err)
	}
	if b, err := fs.ReadFile(tree, "go.mod"); err != nil || string(b) != "module tienda\n" {
		t.Fatalf("tree go.mod %q %v", b, err)
	}
	files, err := f.Files(ctx, 1, repo, "main", 1<<20)
	if err != nil || len(files) != 3 {
		t.Fatalf("files %v %v", files, err)
	}

	first := fj.Head("ana/tienda", "main").SHA
	sha, err := f.BranchSHA(ctx, 1, repo, "main")
	if err != nil || sha != first {
		t.Fatalf("branch sha %q %v", sha, err)
	}
	// A branch with two commits, main with one more.
	fj.Repo("ana/tienda").Branches["rama"] = first
	fj.Commit("ana/tienda", "rama", "Una página\n\nCon cuerpo", map[string]*string{"web/otra.html": ptr("<p>otra</p>")})
	tip := fj.Commit("ana/tienda", "rama", "Sin main.go", map[string]*string{"main.go": nil})
	fj.Commit("ana/tienda", "main", "README", map[string]*string{"README.md": ptr("# tienda")})

	changed, complete, err := f.ChangedFiles(ctx, 1, repo, "main", "rama")
	slices.Sort(changed)
	if err != nil || !complete || !slices.Equal(changed, []string{"main.go", "web/otra.html"}) {
		t.Fatalf("changed %v %v %v", changed, complete, err)
	}
	base, when, err := f.MergeBase(ctx, 1, repo, "main", "rama")
	if err != nil || base != first || when.IsZero() {
		t.Fatalf("merge base %q %v %v", base, when, err)
	}
	if base, _, err := f.MergeBase(ctx, 1, repo, "rama", first); err != nil || base != first {
		t.Fatalf("merge base of an ancestor %q %v", base, err)
	}
	if s, err := f.CommitSubject(ctx, 1, repo, fj.Get("ana/tienda", tip).Parents[0]); err != nil || s != "Una página" {
		t.Fatalf("subject %q %v", s, err)
	}
	if p, err := f.FirstParent(ctx, 1, repo, first); err != nil || p != "" {
		t.Fatalf("first parent of the first %q %v", p, err)
	}
	branches, err := f.Branches(ctx, 1, repo)
	if err != nil || len(branches) != 2 || branches[0].Name != "main" || branches[1].Commit.SHA != tip {
		t.Fatalf("branches %+v %v", branches, err)
	}
}

func TestTokenRefresh(t *testing.T) {
	f, fj, keys, repo := nueva(t)
	ctx := context.Background()
	fj.Expire() // acceso-0 no longer works: the forja refreshes and retries
	if _, err := f.BranchSHA(ctx, 1, repo, "main"); err != nil {
		t.Fatal(err)
	}
	k, _ := keys.Load(ctx, 1)
	if fj.Refreshes != 1 || k.AccessToken != "acceso-1" || k.RefreshToken != "renueva-1" {
		t.Fatalf("refreshes %d, kept %+v", fj.Refreshes, k)
	}
	if _, err := f.BranchSHA(ctx, 1, repo, "main"); err != nil || fj.Refreshes != 1 {
		t.Fatalf("second call refreshed again: %v %d", err, fj.Refreshes)
	}
	// Renovate gets a token that lasts what it asks: refreshed first.
	r, err := f.Renovate(ctx, 1, []string{repo}, 2*time.Hour)
	if err != nil || r.Platform != "gitea" || r.Endpoint != fj.URL+"/api/v1/" || r.Token != "acceso-2" || r.Repos["ana/tienda"] != repo {
		t.Fatalf("renovate %+v %v", r, err)
	}
}

func TestSignIn(t *testing.T) {
	f, fj, _, _ := nueva(t)
	u, err := f.AuthorizeURL("estado", "https://rendimiento.example.com"+forgejo.CallbackPath)
	if err != nil || !strings.HasPrefix(u, fj.URL+"/login/oauth/authorize?") || !strings.Contains(u, "scope=read%3Auser") || !strings.Contains(u, "client_id=cliente") {
		t.Fatalf("authorize %q %v", u, err)
	}
	login, err := f.SignIn(context.Background(), "codigo")
	if err != nil || login != "ana@"+forgejo.Host(fj.URL) {
		t.Fatalf("sign in %q %v", login, err)
	}
	if _, err := f.SignIn(context.Background(), "otro"); err == nil {
		t.Fatal("a wrong code signed in")
	}
}

func TestWebhook(t *testing.T) {
	f, fj, _, repo := nueva(t)
	host := forgejo.Host(fj.URL)
	push := []byte(`{"ref":"refs/heads/main","after":"aaa","repository":{"full_name":"ana/tienda"},
		"commits":[{"id":"bbb","message":"uno"},{"id":"aaa","message":"dos [skip ci]"}],"head_commit":{"id":"aaa","message":"dos [skip ci]"}}`)
	for _, tc := range []struct {
		header, secret string
		want           error
	}{
		{"X-Forgejo-Signature", "firma-1", nil},
		{"X-Gitea-Signature", "firma-1", nil},
		{"X-Forgejo-Signature", "otra", forja.ErrBadSignature},
		{"X-Forgejo-Signature", "", forja.ErrBadSignature},
	} {
		h := http.Header{"X-Forgejo-Event": {"push"}}
		if tc.secret != "" {
			h.Set(tc.header, forgejo.Sign(tc.secret, push))
		}
		ev, err := f.ParseWebhook(h, push)
		if !errors.Is(err, tc.want) {
			t.Fatalf("%s %q: %v, want %v", tc.header, tc.secret, err, tc.want)
		}
		if tc.want != nil {
			continue
		}
		p := ev.Push
		if p == nil || p.Installation != 1 || p.Repo != repo || p.Branch != "main" || p.SHA != "aaa" || !p.SkipCI || len(p.Messages) != 2 || p.Deleted {
			t.Fatalf("push %+v", p)
		}
	}
	sign := func(body string, event string) *forja.Event {
		h := http.Header{"X-Gitea-Event": {event}, "X-Gitea-Signature": {forgejo.Sign("firma-1", []byte(body))}}
		ev, err := f.ParseWebhook(h, []byte(body))
		if err != nil {
			t.Fatal(err)
		}
		return ev
	}
	if ev := sign(`{"ref":"vieja","ref_type":"branch","repository":{"full_name":"ana/tienda"}}`, "delete"); ev.Push == nil || !ev.Push.Deleted || ev.Push.Branch != "vieja" {
		t.Fatalf("delete %+v", ev.Push)
	}
	pr := func(action string, merged bool) *forja.ChangeEvent {
		m := "false"
		if merged {
			m = "true"
		}
		return sign(`{"action":"`+action+`","number":4,"repository":{"full_name":"ana/tienda"},"pull_request":{"number":4,"merged":`+m+`,
			"merged_at":"2026-11-19T10:00:00Z","head":{"ref":"rama","sha":"ccc","repo":{"full_name":"beto/tienda"}},"base":{"ref":"main","repo":{"full_name":"ana/tienda"}}}}`, "pull_request").Change
	}
	if ch := pr("opened", false); ch == nil || ch.Action != "opened" || ch.Number != 4 || ch.HeadRef != "rama" || ch.HeadSHA != "ccc" || ch.Repo != repo || ch.HeadRepo != host+"/beto/tienda" {
		t.Fatalf("opened %+v", ch)
	}
	if ch := pr("closed", true); ch == nil || !ch.Merged || ch.MergedAt == nil || ch.MergedAt.Hour() != 10 {
		t.Fatalf("merged %+v", ch)
	}
	if ch := pr("closed", false); ch == nil || ch.Merged {
		t.Fatalf("closed %+v", ch)
	}
}

func TestPullRequests(t *testing.T) {
	f, fj, _, repo := nueva(t)
	ctx := context.Background()
	opened, err := f.OpenPR(ctx, 1, repo, "main", "rendimiento/config", "Agregar rendimiento.yaml", "Cuerpo",
		map[string]string{"rendimiento.yaml": "name: tienda\n", "main.go": "package main // cambiado\n"})
	if err != nil || opened.Number != 1 || !strings.HasSuffix(opened.HTMLURL, "/pulls/1") {
		t.Fatalf("open pr %+v %v", opened, err)
	}
	if b, _ := f.FileAt(ctx, 1, repo, "rendimiento.yaml", "rendimiento/config"); string(b) != "name: tienda\n" {
		t.Fatalf("committed %q", b)
	}
	// Again: the branch is made again and the pull request found.
	again, err := f.OpenPR(ctx, 1, repo, "main", "rendimiento/config", "Agregar rendimiento.yaml", "Cuerpo", map[string]string{"rendimiento.yaml": "name: otra\n"})
	if err != nil || again.Number != 1 {
		t.Fatalf("open again %+v %v", again, err)
	}
	if n, err := f.CreatePull(ctx, 1, repo, "main", "rendimiento/config", "x", ""); err != nil || n != 1 {
		t.Fatalf("create the same %d %v", n, err)
	}
	pull, err := f.Pull(ctx, 1, repo, 1)
	if err != nil || pull.State != "open" || pull.Mergeable == nil || !*pull.Mergeable || pull.MergeableState != "clean" || pull.Head.Ref != "rendimiento/config" || pull.Head.Repo.FullName != repo {
		t.Fatalf("pull %+v %v", pull, err)
	}
	open, err := f.OpenPulls(ctx, 1, repo)
	if err != nil || len(open) != 1 {
		t.Fatalf("open pulls %+v %v", open, err)
	}

	id, err := f.Comment(ctx, 1, repo, 1, 0, "Vista previa: lista")
	if err != nil || id == 0 {
		t.Fatalf("comment %d %v", id, err)
	}
	if again, err := f.Comment(ctx, 1, repo, 1, id, "Vista previa: otra"); err != nil || again != id || fj.Repo("ana/tienda").Comments[id].Body != "Vista previa: otra" {
		t.Fatalf("edit comment %d %v", again, err)
	}

	head := fj.Head("ana/tienda", "rendimiento/config").SHA
	check := forja.Check{Name: "rendimiento", HeadSHA: head, Status: "completed", Conclusion: "success", DetailsURL: "https://rendimiento.example.com/apps/tienda",
		Output: &forja.Output{Title: "La vista previa salió"}}
	if _, err := f.CreateCheck(ctx, 1, repo, check); err != nil {
		t.Fatal(err)
	}
	st := fj.Repo("ana/tienda").Statuses
	if len(st) != 1 || st[0].State != "success" || st[0].Context != "rendimiento" || st[0].SHA != head || st[0].Description != "La vista previa salió" {
		t.Fatalf("statuses %+v", st)
	}

	if err := f.MergePull(ctx, 1, repo, 1, "0000000"); err == nil {
		t.Fatal("merged a head that moved")
	}
	if err := f.MergePull(ctx, 1, repo, 1, head); err != nil {
		t.Fatal(err)
	}
	merged, err := f.Pull(ctx, 1, repo, 1)
	if err != nil || merged.State != "closed" || merged.MergedAt == nil || merged.MergeCommitSHA == "" {
		t.Fatalf("merged %+v %v", merged, err)
	}
	if c := fj.Head("ana/tienda", "main"); len(c.Parents) != 2 || string(c.Tree["rendimiento.yaml"]) != "name: otra\n" {
		t.Fatalf("main after the merge %+v", c)
	}
	if err := f.DeleteBranch(ctx, 1, repo, "rendimiento/config"); err != nil {
		t.Fatal(err)
	}
	if err := f.DeleteBranch(ctx, 1, repo, "rendimiento/config"); err != nil {
		t.Fatalf("deleting a branch gone: %v", err)
	}
	recent, err := f.RecentPullRequests(ctx, 1, repo)
	if err != nil || len(recent) != 1 || recent[0].MergedAt == nil {
		t.Fatalf("recent %+v %v", recent, err)
	}
}

func TestStatusState(t *testing.T) {
	for _, tc := range []struct {
		status, conclusion, want string
	}{
		{"queued", "", "pending"}, {"in_progress", "", "pending"},
		{"completed", "success", "success"}, {"completed", "skipped", "success"},
		{"completed", "failure", "failure"}, {"completed", "timed_out", "error"},
		{"completed", "cancelled", "warning"}, {"completed", "action_required", "pending"},
	} {
		if got, _ := forgejo.StatusState(forja.Check{Status: tc.status, Conclusion: tc.conclusion}); got != tc.want {
			t.Errorf("%s/%s: %s, want %s", tc.status, tc.conclusion, got, tc.want)
		}
	}
	if _, d := forgejo.StatusState(forja.Check{Status: "completed", Conclusion: "action_required"}); d == "" {
		t.Error("action_required says nothing")
	}
}

func TestCreateBranchAndCommitFiles(t *testing.T) {
	f, fj, _, repo := nueva(t)
	ctx := context.Background()
	first := fj.Head("ana/tienda", "main").SHA
	if err := f.CreateBranch(ctx, 1, repo, "agente", first); err != nil {
		t.Fatal(err)
	}
	sha, err := f.CommitFiles(ctx, 1, repo, "agente", "Cambio del agente", map[string][]byte{"main.go": []byte("package main\n// nuevo\n"), "docs/a.md": []byte("a")}, []string{"web/index.html", "no-existe"})
	if err != nil {
		t.Fatal(err)
	}
	c := fj.Get("ana/tienda", sha)
	if c == nil || c.Parents[0] != first || string(c.Tree["docs/a.md"]) != "a" || c.Tree["web/index.html"] != nil || len(c.Tree) != 3 {
		t.Fatalf("commit %+v", c)
	}
	// A branch that holds the commit is kept; one that does not, made again.
	if err := f.CreateBranch(ctx, 1, repo, "agente", first); err != nil || fj.Head("ana/tienda", "agente").SHA != sha {
		t.Fatalf("kept: %v", err)
	}
	other := fj.Commit("ana/tienda", "main", "Otro", map[string]*string{"x": ptr("x")})
	if err := f.CreateBranch(ctx, 1, repo, "agente", other); err != nil || fj.Head("ana/tienda", "agente").SHA != other {
		t.Fatalf("made again: %v", err)
	}
}

func TestCommitMerge(t *testing.T) {
	f, fj, _, repo := nueva(t)
	ctx := context.Background()
	first := fj.Head("ana/tienda", "main").SHA
	fj.Repo("ana/tienda").Branches["agente"] = first
	ours := fj.Commit("ana/tienda", "agente", "Del agente", map[string]*string{"main.go": ptr("package main // agente\n")})
	theirs := fj.Commit("ana/tienda", "main", "De main", map[string]*string{"main.go": ptr("package main // main\n"), "README.md": ptr("# hola")})

	// The resolution: both sides' changes, the conflict decided.
	files := map[string][]byte{"main.go": []byte("package main // los dos\n"), "README.md": []byte("# hola")}
	sha, err := f.CommitMerge(ctx, 1, repo, "agente", ours, theirs, "Merge main into agente\n\nResolved by the agent", files, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := fj.Repo("ana/tienda")
	merge := fj.Get("ana/tienda", sha)
	if merge == nil || len(merge.Parents) != 2 || fj.Head("ana/tienda", "agente").SHA != sha {
		t.Fatalf("merge %+v", merge)
	}
	if string(merge.Tree["main.go"]) != "package main // los dos\n" || string(merge.Tree["README.md"]) != "# hola" || len(merge.Tree) != 4 {
		t.Fatalf("merged tree %v", merge.Tree)
	}
	if !strings.HasPrefix(merge.Message, "Merge main into agente") {
		t.Fatalf("message %q", merge.Message)
	}
	// theirs is an ancestor; the passing branch is gone.
	base, _, err := f.MergeBase(ctx, 1, repo, theirs, sha)
	if err != nil || base != theirs {
		t.Fatalf("theirs is not merged: %q %v", base, err)
	}
	for b := range r.Branches {
		if strings.HasPrefix(b, "rendimiento/mezcla-") {
			t.Fatalf("passing branch left: %s", b)
		}
	}
	// A head that moved is a conflict.
	if _, err := f.CommitMerge(ctx, 1, repo, "agente", ours, theirs, "x", files, nil); !errors.Is(err, forja.ErrConflict) {
		t.Fatalf("moved head: %v", err)
	}
	// A repository without merge commits says so.
	r.AllowMerge = false
	head := fj.Head("ana/tienda", "agente").SHA
	if _, err := f.CommitMerge(ctx, 1, repo, "agente", head, theirs, "x", nil, nil); !errors.Is(err, forgejo.ErrNoMergeCommit) {
		t.Fatalf("no merge commits: %v", err)
	}
}

func TestRepositoriesAndHook(t *testing.T) {
	f, fj, _, repo := nueva(t)
	ctx := context.Background()
	fj.AddRepo("ana/ajena", nil).Admin = false
	list, err := f.Repositories(ctx, 1)
	if err != nil || len(list) != 1 || list[0].FullName != "ana/tienda" || list[0].Repo != repo || list[0].DefaultBranch != "main" {
		t.Fatalf("repositories %+v %v", list, err)
	}
	for i := 0; i < 2; i++ { // the second time updates the one there
		if err := f.EnsureHook(ctx, 1, repo); err != nil {
			t.Fatal(err)
		}
	}
	hooks := fj.Repo("ana/tienda").Hooks
	if len(hooks) != 1 || hooks[0].URL != "https://rendimiento.example.com"+forgejo.WebhookPath || hooks[0].Secret != "firma-1" || !hooks[0].Active || hooks[0].Type != "gitea" ||
		!slices.Equal(hooks[0].Events, forgejo.HookEvents) {
		t.Fatalf("hooks %+v", hooks)
	}
}
