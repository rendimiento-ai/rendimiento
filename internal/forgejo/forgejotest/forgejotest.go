// Package forgejotest is a Forgejo in memory: the part of its API (v1) and
// of its OAuth2 provider that rendimiento uses, enough to test the forja
// and the pages that connect one without a real Forgejo. It is the sibling
// of hack/interfaz's fake GitHub.
//
// A repository is a set of commits, each with its whole tree; branches,
// pull requests, statuses, comments and webhooks are kept as Forgejo would
// answer them. A pull request's merge writes a commit with two parents,
// whose tree is its target's with what the branch changed since their
// merge base (the branch's when the two touched the same file: this fake
// knows no conflicts).
package forgejotest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Server is the fake Forgejo. Make one with New.
type Server struct {
	*httptest.Server

	// The OAuth2 application, the account it acts as, and the code a
	// person's authorization gives (Code).
	ClientID, ClientSecret, User, Code string

	mu      sync.Mutex
	access  map[string]bool // valid access tokens
	refresh map[string]bool // valid refresh tokens
	issued  int
	repos   map[string]*Repo
	next    int64
	// Refreshes counts the refresh_token grants served.
	Refreshes int
	// Calls are the requests served, "GET /api/v1/user".
	Calls []string
}

// Repo is a repository of the fake.
type Repo struct {
	ID       int64
	FullName string
	Default  string
	Private  bool
	Admin    bool // whether the account administers it
	// AllowMerge says whether merge commits are allowed (true by default).
	AllowMerge bool
	commits    map[string]*Commit
	Branches   map[string]string
	Pulls      []*Pull
	Comments   map[int64]*Comment
	Statuses   []Status
	Hooks      []*Hook
	// Protections are its branch protection rules, as Forgejo's API
	// gives them (branch_protections).
	Protections []map[string]any
}

// Commit is one commit, with its whole tree.
type Commit struct {
	SHA     string
	Message string
	Parents []string
	Tree    map[string][]byte
	When    time.Time
}

// Pull is a pull request.
type Pull struct {
	Number         int
	Title, Body    string
	Head, Base     string
	State          string // open, closed
	Merged         bool
	MergedAt       *time.Time
	MergeCommitSHA string
	MergeMessage   string
	Created        time.Time
	Closed         *time.Time
	Author         string
	headSHA        string
}

// Comment is a comment on a pull request.
type Comment struct {
	ID     int64
	Number int
	Body   string
}

// Status is a commit status.
type Status struct {
	ID          int64
	SHA         string
	State       string
	Context     string
	Description string
	TargetURL   string
}

// Hook is a repository's webhook.
type Hook struct {
	ID     int64
	Type   string
	URL    string
	Secret string
	Events []string
	Active bool
}

// New starts a fake Forgejo with its OAuth2 application, the account
// "ana" and one valid token, "acceso-0", whose refresh token is
// "renueva-0".
func New() *Server {
	s := &Server{ClientID: "cliente", ClientSecret: "secreto", User: "ana", Code: "codigo",
		access: map[string]bool{"acceso-0": true}, refresh: map[string]bool{"renueva-0": true}, repos: map[string]*Repo{}, next: 1}
	s.Server = httptest.NewServer(s)
	return s
}

// id is the next id of anything.
func (s *Server) id() int64 {
	s.next++
	return s.next
}

// AddRepo makes a repository owner/name with one commit on its default
// branch (main) holding files.
func (s *Server) AddRepo(fullName string, files map[string]string) *Repo {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := &Repo{ID: s.id(), FullName: fullName, Default: "main", Admin: true, AllowMerge: true,
		commits: map[string]*Commit{}, Branches: map[string]string{}, Comments: map[int64]*Comment{}}
	tree := map[string][]byte{}
	for p, c := range files {
		tree[p] = []byte(c)
	}
	c := r.commit("First commit", nil, tree)
	r.Branches["main"] = c.SHA
	s.repos[strings.ToLower(fullName)] = r
	return r
}

// Repo is a repository, nil when there is none.
func (s *Server) Repo(fullName string) *Repo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.repos[strings.ToLower(fullName)]
}

// Commit writes files (nil content: removed) on a branch of a repository
// in one commit, as a push would, and returns its SHA.
func (s *Server) Commit(fullName, branch, message string, files map[string]*string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.repos[strings.ToLower(fullName)]
	parent := r.commits[r.Branches[branch]]
	tree := copyTree(parent.Tree)
	for p, c := range files {
		if c == nil {
			delete(tree, p)
		} else {
			tree[p] = []byte(*c)
		}
	}
	c := r.commit(message, []string{parent.SHA}, tree)
	r.Branches[branch] = c.SHA
	return c.SHA
}

// Head is the commit a branch points at.
func (s *Server) Head(fullName, branch string) *Commit {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.repos[strings.ToLower(fullName)]
	return r.commits[r.Branches[branch]]
}

// Get is a commit by its SHA.
func (s *Server) Get(fullName, sha string) *Commit {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.repos[strings.ToLower(fullName)].commits[sha]
}

// Expire makes every access token invalid, as when they run out.
func (s *Server) Expire() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.access = map[string]bool{}
}

func copyTree(t map[string][]byte) map[string][]byte {
	out := make(map[string][]byte, len(t))
	for p, c := range t {
		out[p] = c
	}
	return out
}

var clock = time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

// commit adds a commit to the repository.
func (r *Repo) commit(message string, parents []string, tree map[string][]byte) *Commit {
	clock = clock.Add(time.Minute)
	h := sha1.New()
	fmt.Fprintf(h, "%s\n%s\n%d\n", message, strings.Join(parents, ","), clock.UnixNano())
	c := &Commit{SHA: hex.EncodeToString(h.Sum(nil)), Message: message, Parents: parents, Tree: tree, When: clock}
	r.commits[c.SHA] = c
	return c
}

// resolve is the commit a ref names: a branch or a SHA.
func (r *Repo) resolve(ref string) *Commit {
	if sha, ok := r.Branches[ref]; ok {
		return r.commits[sha]
	}
	return r.commits[ref]
}

// ancestors are a commit and every commit before it.
func (r *Repo) ancestors(sha string) map[string]bool {
	out := map[string]bool{}
	todo := []string{sha}
	for len(todo) > 0 {
		x := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if out[x] || r.commits[x] == nil {
			continue
		}
		out[x] = true
		todo = append(todo, r.commits[x].Parents...)
	}
	return out
}

// mergeBase is the newest commit both have.
func (r *Repo) mergeBase(a, b string) *Commit {
	aa, bb := r.ancestors(a), r.ancestors(b)
	var best *Commit
	for x := range aa {
		if bb[x] && (best == nil || r.commits[x].When.After(best.When)) {
			best = r.commits[x]
		}
	}
	return best
}

// changed are the files that differ between two trees.
func changed(a, b map[string][]byte) []string {
	var out []string
	for p, c := range b {
		if o, ok := a[p]; !ok || !bytes.Equal(o, c) {
			out = append(out, p)
		}
	}
	for p := range a {
		if _, ok := b[p]; !ok {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

func blob(c []byte) string {
	h := sha1.Sum(append([]byte(fmt.Sprintf("blob %d\x00", len(c))), c...))
	return hex.EncodeToString(h[:])
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	write(w, status, map[string]string{"message": msg})
}

// ServeHTTP answers as Forgejo would.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Calls = append(s.Calls, r.Method+" "+r.URL.Path)
	if r.URL.Path == "/login/oauth/access_token" {
		s.oauth(w, r)
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/api/v1/") {
		fail(w, http.StatusNotFound, "not found")
		return
	}
	if !s.access[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")] {
		fail(w, http.StatusUnauthorized, "token is required")
		return
	}
	rest := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v1")
	switch {
	case rest == "/user":
		write(w, http.StatusOK, map[string]any{"id": 1, "login": s.User, "full_name": "Ana"})
	case rest == "/user/repos":
		s.userRepos(w, r)
	case strings.HasPrefix(rest, "/repos/"):
		parts := strings.SplitN(strings.TrimPrefix(rest, "/repos/"), "/", 3)
		if len(parts) < 2 {
			fail(w, http.StatusNotFound, "not found")
			return
		}
		owner, _ := url.PathUnescape(parts[0])
		name, _ := url.PathUnescape(parts[1])
		repo := s.repos[strings.ToLower(owner+"/"+name)]
		if repo == nil {
			fail(w, http.StatusNotFound, "repository not found")
			return
		}
		tail := ""
		if len(parts) == 3 {
			tail = parts[2]
		}
		s.repo(w, r, repo, tail)
	default:
		fail(w, http.StatusNotFound, "not found")
	}
}

func (s *Server) oauth(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	if r.PostForm.Get("client_id") != s.ClientID || r.PostForm.Get("client_secret") != s.ClientSecret {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid_client", "error_description": "client is invalid"})
		return
	}
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		if r.PostForm.Get("code") != s.Code {
			write(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant", "error_description": "code is invalid"})
			return
		}
	case "refresh_token":
		t := r.PostForm.Get("refresh_token")
		if !s.refresh[t] {
			write(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant", "error_description": "refresh token is invalid"})
			return
		}
		delete(s.refresh, t) // Forgejo replaces it on each use
		s.Refreshes++
	default:
		write(w, http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"})
		return
	}
	s.issued++
	a, f := fmt.Sprintf("acceso-%d", s.issued), fmt.Sprintf("renueva-%d", s.issued)
	s.access[a], s.refresh[f] = true, true
	write(w, http.StatusOK, map[string]any{"access_token": a, "refresh_token": f, "token_type": "bearer", "expires_in": 3600})
}

func (s *Server) userRepos(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page > 1 {
		write(w, http.StatusOK, []any{})
		return
	}
	out := []any{}
	for _, x := range s.repos {
		out = append(out, map[string]any{"id": x.ID, "full_name": x.FullName, "default_branch": x.Default,
			"html_url": s.URL + "/" + x.FullName, "private": x.Private, "updated_at": time.Now().Add(-time.Duration(x.ID) * time.Hour),
			"permissions": map[string]bool{"admin": x.Admin}})
	}
	write(w, http.StatusOK, out)
}

// commitJSON is a commit as Forgejo writes it; base, when given, lists its
// files.
func (s *Server) commitJSON(repo *Repo, c *Commit, files bool) map[string]any {
	parents := []map[string]string{}
	for _, p := range c.Parents {
		parents = append(parents, map[string]string{"sha": p})
	}
	out := map[string]any{"sha": c.SHA, "created": c.When, "parents": parents,
		"commit": map[string]any{"message": c.Message, "committer": map[string]any{"date": c.When}}}
	if files {
		var before map[string][]byte
		if len(c.Parents) > 0 {
			before = repo.commits[c.Parents[0]].Tree
		}
		list := []map[string]string{}
		for _, p := range changed(before, c.Tree) {
			list = append(list, map[string]string{"filename": p})
		}
		out["files"] = list
	}
	return out
}

func (s *Server) pullJSON(repo *Repo, p *Pull) map[string]any {
	head := repo.Branches[p.Head]
	if p.State != "open" && p.headSHA != "" {
		head = p.headSHA
	}
	mergeable := false
	if p.State == "open" {
		mergeable = repo.Branches[p.Head] != "" && repo.Branches[p.Base] != ""
	}
	r := map[string]string{"full_name": repo.FullName}
	return map[string]any{"number": p.Number, "title": p.Title, "body": p.Body, "state": p.State, "labels": []any{},
		"head": map[string]any{"ref": p.Head, "sha": head, "repo": r}, "base": map[string]any{"ref": p.Base, "repo": r},
		"merged": p.Merged, "merged_at": p.MergedAt, "merge_commit_sha": p.MergeCommitSHA, "mergeable": mergeable,
		"created_at": p.Created, "closed_at": p.Closed, "html_url": s.URL + "/" + repo.FullName + "/pulls/" + strconv.Itoa(p.Number),
		"user": map[string]string{"login": p.Author}}
}

// pull is a pull request by number.
func (repo *Repo) pull(n string) *Pull {
	for _, p := range repo.Pulls {
		if strconv.Itoa(p.Number) == n {
			return p
		}
	}
	return nil
}

func (s *Server) repo(w http.ResponseWriter, r *http.Request, repo *Repo, tail string) {
	unesc := func(x string) string { y, _ := url.PathUnescape(x); return y }
	q := r.URL.Query()
	var body map[string]any
	if r.Body != nil && (r.Method == http.MethodPost || r.Method == http.MethodPatch) {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	str := func(k string) string { v, _ := body[k].(string); return v }
	seg := strings.Split(tail, "/")
	switch {
	case tail == "" && r.Method == http.MethodGet:
		write(w, http.StatusOK, map[string]any{"id": repo.ID, "full_name": repo.FullName, "default_branch": repo.Default, "allow_merge_commits": repo.AllowMerge})

	case seg[0] == "raw" && r.Method == http.MethodGet:
		c := repo.resolve(q.Get("ref"))
		if c == nil {
			fail(w, http.StatusNotFound, "ref not found")
			return
		}
		data, ok := c.Tree[unesc(strings.TrimPrefix(tail, "raw/"))]
		if !ok {
			fail(w, http.StatusNotFound, "file not found")
			return
		}
		_, _ = w.Write(data)

	case seg[0] == "archive" && r.Method == http.MethodGet:
		c := repo.resolve(unesc(strings.TrimSuffix(strings.TrimPrefix(tail, "archive/"), ".tar.gz")))
		if c == nil {
			fail(w, http.StatusNotFound, "ref not found")
			return
		}
		_, _ = w.Write(archive(repo, c))

	case seg[0] == "compare" && r.Method == http.MethodGet:
		base, head, _ := strings.Cut(unesc(strings.TrimPrefix(tail, "compare/")), "...")
		b, h := repo.resolve(base), repo.resolve(head)
		if b == nil || h == nil {
			fail(w, http.StatusNotFound, "ref not found")
			return
		}
		have := repo.ancestors(b.SHA)
		var list []*Commit
		for x := range repo.ancestors(h.SHA) {
			if !have[x] {
				list = append(list, repo.commits[x])
			}
		}
		sort.Slice(list, func(i, j int) bool { return list[i].When.Before(list[j].When) })
		out := []any{}
		for _, c := range list {
			out = append(out, s.commitJSON(repo, c, q.Get("files") == "true"))
		}
		write(w, http.StatusOK, map[string]any{"total_commits": len(list), "commits": out})

	case tail == "branch_protections" && r.Method == http.MethodGet:
		out := []any{}
		for _, p := range repo.Protections {
			out = append(out, p)
		}
		write(w, http.StatusOK, out)

	case tail == "branches" && r.Method == http.MethodGet:
		page, _ := strconv.Atoi(q.Get("page"))
		out := []any{}
		if page <= 1 {
			names := make([]string, 0, len(repo.Branches))
			for b := range repo.Branches {
				names = append(names, b)
			}
			sort.Strings(names)
			for _, b := range names {
				out = append(out, map[string]any{"name": b, "commit": map[string]string{"id": repo.Branches[b]}})
			}
		}
		write(w, http.StatusOK, out)

	case tail == "branches" && r.Method == http.MethodPost:
		name, from := str("new_branch_name"), repo.resolve(str("old_ref_name"))
		if _, ok := repo.Branches[name]; ok {
			fail(w, http.StatusConflict, "branch already exists")
			return
		}
		if from == nil {
			fail(w, http.StatusNotFound, "old ref not found")
			return
		}
		repo.Branches[name] = from.SHA
		write(w, http.StatusCreated, map[string]any{"name": name, "commit": map[string]string{"id": from.SHA}})

	case seg[0] == "branches":
		name := unesc(strings.TrimPrefix(tail, "branches/"))
		sha, ok := repo.Branches[name]
		if !ok {
			fail(w, http.StatusNotFound, "branch not found")
			return
		}
		if r.Method == http.MethodDelete {
			delete(repo.Branches, name)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		write(w, http.StatusOK, map[string]any{"name": name, "commit": map[string]string{"id": sha}})

	case len(seg) == 3 && seg[0] == "git" && seg[1] == "commits":
		c := repo.commits[seg[2]]
		if c == nil {
			fail(w, http.StatusNotFound, "commit not found")
			return
		}
		write(w, http.StatusOK, s.commitJSON(repo, c, false))

	case seg[0] == "statuses" && r.Method == http.MethodPost:
		st := Status{ID: s.id(), SHA: seg[1], State: str("state"), Context: str("context"), Description: str("description"), TargetURL: str("target_url")}
		repo.Statuses = append(repo.Statuses, st)
		write(w, http.StatusCreated, map[string]any{"id": st.ID})

	case seg[0] == "contents" && r.Method == http.MethodGet:
		c := repo.resolve(q.Get("ref"))
		if c == nil {
			fail(w, http.StatusNotFound, "ref not found")
			return
		}
		data, ok := c.Tree[unesc(strings.TrimPrefix(tail, "contents/"))]
		if !ok {
			fail(w, http.StatusNotFound, "file not found")
			return
		}
		write(w, http.StatusOK, map[string]any{"type": "file", "sha": blob(data)})

	case tail == "contents" && r.Method == http.MethodPost:
		branch := str("branch")
		head := repo.resolve(branch)
		if head == nil {
			fail(w, http.StatusNotFound, "branch not found")
			return
		}
		tree := copyTree(head.Tree)
		ops, _ := body["files"].([]any)
		for _, o := range ops {
			op := o.(map[string]any)
			p, _ := op["path"].(string)
			sha, _ := op["sha"].(string)
			cur, exists := tree[p]
			switch op["operation"] {
			case "create":
				if exists {
					fail(w, http.StatusUnprocessableEntity, "file already exists: "+p)
					return
				}
			case "update", "delete":
				if !exists || blob(cur) != sha {
					fail(w, http.StatusConflict, "sha does not match: "+p)
					return
				}
			}
			if op["operation"] == "delete" {
				delete(tree, p)
				continue
			}
			data, err := base64.StdEncoding.DecodeString(op["content"].(string))
			if err != nil {
				fail(w, http.StatusBadRequest, "bad content")
				return
			}
			tree[p] = data
		}
		c := repo.commit(str("message"), []string{head.SHA}, tree)
		repo.Branches[branch] = c.SHA
		write(w, http.StatusCreated, map[string]any{"commit": map[string]string{"sha": c.SHA}})

	case tail == "pulls" && r.Method == http.MethodGet:
		page, _ := strconv.Atoi(q.Get("page"))
		out := []any{}
		if page <= 1 {
			for i := len(repo.Pulls) - 1; i >= 0; i-- {
				p := repo.Pulls[i]
				if st := q.Get("state"); st == "" || st == "all" || st == p.State {
					out = append(out, s.pullJSON(repo, p))
				}
			}
		}
		write(w, http.StatusOK, out)

	case tail == "pulls" && r.Method == http.MethodPost:
		head, base := str("head"), str("base")
		if repo.Branches[head] == "" || repo.Branches[base] == "" {
			fail(w, http.StatusNotFound, "branch not found")
			return
		}
		for _, p := range repo.Pulls {
			if p.State == "open" && p.Head == head && p.Base == base {
				fail(w, http.StatusConflict, "pull request already exists for these targets")
				return
			}
		}
		p := &Pull{Number: len(repo.Pulls) + 1, Title: str("title"), Body: str("body"), Head: head, Base: base, State: "open", Created: time.Now(), Author: s.User}
		repo.Pulls = append(repo.Pulls, p)
		write(w, http.StatusCreated, s.pullJSON(repo, p))

	case seg[0] == "pulls" && len(seg) == 2:
		p := repo.pull(seg[1])
		if p == nil {
			fail(w, http.StatusNotFound, "pull request not found")
			return
		}
		if r.Method == http.MethodPatch && str("state") == "closed" && p.State == "open" {
			now := time.Now()
			p.State, p.Closed, p.headSHA = "closed", &now, repo.Branches[p.Head]
		}
		write(w, http.StatusOK, s.pullJSON(repo, p))

	case seg[0] == "pulls" && len(seg) == 3 && seg[2] == "merge" && r.Method == http.MethodPost:
		p := repo.pull(seg[1])
		if p == nil || p.State != "open" {
			fail(w, http.StatusNotFound, "pull request not found")
			return
		}
		if !repo.AllowMerge {
			fail(w, http.StatusMethodNotAllowed, "merge style is not allowed")
			return
		}
		headSHA, baseSHA := repo.Branches[p.Head], repo.Branches[p.Base]
		if want := str("head_commit_id"); want != "" && want != headSHA {
			fail(w, http.StatusConflict, "head out of date")
			return
		}
		mb := repo.mergeBase(headSHA, baseSHA)
		tree := copyTree(repo.commits[baseSHA].Tree)
		hTree := repo.commits[headSHA].Tree
		for _, f := range changed(mb.Tree, hTree) {
			if c, ok := hTree[f]; ok {
				tree[f] = c
			} else {
				delete(tree, f)
			}
		}
		msg := str("MergeTitleField")
		if msg == "" {
			msg = fmt.Sprintf("Merge pull request '%s' (#%d)", p.Title, p.Number)
		}
		if m := str("MergeMessageField"); m != "" {
			msg += "\n\n" + m
		}
		c := repo.commit(msg, []string{baseSHA, headSHA}, tree)
		repo.Branches[p.Base] = c.SHA
		now := time.Now()
		p.State, p.Merged, p.MergedAt, p.Closed, p.MergeCommitSHA, p.MergeMessage, p.headSHA = "closed", true, &now, &now, c.SHA, msg, headSHA
		if del, _ := body["delete_branch_after_merge"].(bool); del {
			delete(repo.Branches, p.Head)
		}
		w.WriteHeader(http.StatusOK)

	case len(seg) == 3 && seg[0] == "issues" && seg[2] == "comments" && r.Method == http.MethodPost:
		n, _ := strconv.Atoi(seg[1])
		c := &Comment{ID: s.id(), Number: n, Body: str("body")}
		repo.Comments[c.ID] = c
		write(w, http.StatusCreated, map[string]any{"id": c.ID, "body": c.Body})

	case len(seg) == 3 && seg[0] == "issues" && seg[1] == "comments" && r.Method == http.MethodPatch:
		id, _ := strconv.ParseInt(seg[2], 10, 64)
		c := repo.Comments[id]
		if c == nil {
			fail(w, http.StatusNotFound, "comment not found")
			return
		}
		c.Body = str("body")
		write(w, http.StatusOK, map[string]any{"id": c.ID, "body": c.Body})

	case tail == "hooks" && r.Method == http.MethodGet:
		out := []any{}
		for _, h := range repo.Hooks {
			out = append(out, map[string]any{"id": h.ID, "type": h.Type, "config": map[string]string{"url": h.URL, "content_type": "json"}, "events": h.Events, "active": h.Active})
		}
		write(w, http.StatusOK, out)

	case tail == "hooks" && r.Method == http.MethodPost:
		h := &Hook{ID: s.id(), Type: str("type")}
		h.set(body)
		repo.Hooks = append(repo.Hooks, h)
		write(w, http.StatusCreated, map[string]any{"id": h.ID})

	case len(seg) == 2 && seg[0] == "hooks" && r.Method == http.MethodPatch:
		for _, h := range repo.Hooks {
			if strconv.FormatInt(h.ID, 10) == seg[1] {
				h.set(body)
				write(w, http.StatusOK, map[string]any{"id": h.ID})
				return
			}
		}
		fail(w, http.StatusNotFound, "hook not found")

	default:
		fail(w, http.StatusNotFound, "no route in the fake Forgejo: "+r.Method+" "+tail)
	}
}

func (h *Hook) set(body map[string]any) {
	if cfg, ok := body["config"].(map[string]any); ok {
		h.URL, _ = cfg["url"].(string)
		h.Secret, _ = cfg["secret"].(string)
	}
	h.Events = nil
	if ev, ok := body["events"].([]any); ok {
		for _, e := range ev {
			s, _ := e.(string)
			h.Events = append(h.Events, s)
		}
	}
	h.Active, _ = body["active"].(bool)
}

// archive is a commit's tree as Forgejo's .tar.gz, under a folder named
// for the repository.
func archive(repo *Repo, c *Commit) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	top := repo.FullName[strings.LastIndex(repo.FullName, "/")+1:] + "/"
	_ = tw.WriteHeader(&tar.Header{Name: top, Typeflag: tar.TypeDir, Mode: 0o755})
	names := make([]string, 0, len(c.Tree))
	for p := range c.Tree {
		names = append(names, p)
	}
	sort.Strings(names)
	for _, p := range names {
		data := c.Tree[p]
		_ = tw.WriteHeader(&tar.Header{Name: top + p, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(data))})
		_, _ = tw.Write(data)
	}
	_ = tw.Close()
	_ = zw.Close()
	return buf.Bytes()
}
