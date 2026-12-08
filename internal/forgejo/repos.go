package forgejo

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"testing/fstest"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
)

// escapePath escapes each segment of a path (a file's, a branch's) and
// keeps its slashes: Forgejo's routes read the rest of the path as one.
func escapePath(p string) string {
	parts := strings.Split(strings.Trim(p, "/"), "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

// repoAPI is the API path of a repository of the connection.
func repoAPI(c *Connection, repo string) string {
	return "/repos/" + escapePath(fullName(c, repo))
}

// in calls the API on a repository, as the connection installation.
func (f *Forja) in(ctx context.Context, installation int64, repo, method, rest string, body, out any) error {
	c, _, err := f.connection(ctx, installation)
	if err != nil {
		return err
	}
	return f.api(ctx, c, method, repoAPI(c, repo)+rest, body, out)
}

// ---- reading the code ----

// FileAt reads one file of repo at ref (a commit or a branch).
func (f *Forja) FileAt(ctx context.Context, installation int64, repo, filePath, ref string) ([]byte, error) {
	var raw []byte
	err := f.in(ctx, installation, repo, http.MethodGet, "/raw/"+escapePath(filePath)+"?ref="+url.QueryEscape(ref), nil, &raw)
	return raw, err
}

// The archive rendimiento reads a tree from: files over maxFile are left
// out (detection reads manifests, not data), and at most maxTree in all.
const (
	maxFile = 1 << 20
	maxTree = 64 << 20
)

// archive is repo's archive at ref (.tar.gz), in one request.
func (f *Forja) archive(ctx context.Context, installation int64, repo, ref string) ([]byte, error) {
	var raw []byte
	err := f.in(ctx, installation, repo, http.MethodGet, "/archive/"+escapePath(ref)+".tar.gz", nil, &raw)
	return raw, err
}

// RepoFS is repo's tree at ref, read from its archive in one request.
func (f *Forja) RepoFS(ctx context.Context, installation int64, repo, ref string) (fs.FS, error) {
	raw, err := f.archive(ctx, installation, repo, ref)
	if err != nil {
		return nil, err
	}
	t, err := untar(raw, maxFile, maxTree)
	if err != nil {
		return nil, err
	}
	return t.fs, nil
}

// tree is an archive read: its files, and what was left out.
type tree struct {
	fs fstest.MapFS
	// links are the symbolic links (path to target), and cut the files
	// left out for their size.
	links map[string]string
	cut   []string
}

// untar reads a repository's archive into a tree, without its first folder
// (repo/): files over most are cut, and at most total bytes in all.
func untar(raw []byte, most, total int) (*tree, error) {
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(zr)
	out := &tree{fs: fstest.MapFS{}, links: map[string]string{}}
	read := 0
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		_, name, ok := strings.Cut(h.Name, "/")
		if !ok || name == "" || strings.Contains(name, "..") {
			continue
		}
		name = path.Clean(strings.TrimSuffix(name, "/"))
		switch h.Typeflag {
		case tar.TypeDir:
			out.fs[name] = &fstest.MapFile{Mode: fs.ModeDir | 0o755}
		case tar.TypeSymlink:
			out.links[name] = h.Linkname
		case tar.TypeReg:
			if h.Size > int64(most) || read+int(h.Size) > total {
				out.cut = append(out.cut, name)
				continue
			}
			data, err := io.ReadAll(io.LimitReader(tr, int64(most)))
			if err != nil {
				return nil, err
			}
			read += len(data)
			out.fs[name] = &fstest.MapFile{Data: data, Mode: fs.FileMode(h.Mode) & 0o777}
		}
	}
	return out, nil
}

// fjCommit is a commit as Forgejo writes it.
type fjCommit struct {
	SHA    string `json:"sha"`
	Commit struct {
		Message   string `json:"message"`
		Committer struct {
			Date time.Time `json:"date"`
		} `json:"committer"`
	} `json:"commit"`
	Parents []struct {
		SHA string `json:"sha"`
	} `json:"parents"`
	Created time.Time `json:"created"`
	Files   []struct {
		Filename string `json:"filename"`
	} `json:"files"`
}

// when is the commit's time.
func (c fjCommit) when() time.Time {
	if !c.Commit.Committer.Date.IsZero() {
		return c.Commit.Committer.Date
	}
	return c.Created
}

// comparison is Forgejo's compare of base...head: the commits head has
// that base lacks, from their merge base.
type comparison struct {
	TotalCommits int        `json:"total_commits"`
	Commits      []fjCommit `json:"commits"`
}

// compare compares base...head; files says whether each commit lists the
// files it touched.
func (f *Forja) compare(ctx context.Context, installation int64, repo, base, head string, files bool) (*comparison, error) {
	q := url.Values{"verification": {"false"}, "files": {fmt.Sprint(files)}}
	var out comparison
	err := f.in(ctx, installation, repo, http.MethodGet, "/compare/"+escapePath(base+"..."+head)+"?"+q.Encode(), nil, &out)
	return &out, err
}

// complete says whether the comparison lists every commit.
func (c *comparison) complete() bool { return len(c.Commits) >= c.TotalCommits }

// ChangedFiles lists the files that differ between base and head (from
// their merge base, as GitHub's compare does): the files each commit of
// head touched. complete is false when Forgejo cut the list of commits.
func (f *Forja) ChangedFiles(ctx context.Context, installation int64, repo, base, head string) ([]string, bool, error) {
	cmp, err := f.compare(ctx, installation, repo, base, head, true)
	if err != nil {
		return nil, false, err
	}
	seen := map[string]bool{}
	var files []string
	for _, c := range cmp.Commits {
		for _, fl := range c.Files {
			if fl.Filename != "" && !seen[fl.Filename] {
				seen[fl.Filename] = true
				files = append(files, fl.Filename)
			}
		}
	}
	return files, cmp.complete(), nil
}

// fjBranch is a branch as Forgejo writes it.
type fjBranch struct {
	Name   string `json:"name"`
	Commit struct {
		ID string `json:"id"`
	} `json:"commit"`
}

// BranchSHA is the commit a branch points at.
func (f *Forja) BranchSHA(ctx context.Context, installation int64, repo, branch string) (string, error) {
	var b fjBranch
	err := f.in(ctx, installation, repo, http.MethodGet, "/branches/"+escapePath(branch), nil, &b)
	return b.Commit.ID, err
}

// Branches lists the repository's branches (the first 100).
func (f *Forja) Branches(ctx context.Context, installation int64, repo string) ([]forja.Branch, error) {
	out := []forja.Branch{}
	for page := 1; page <= 2; page++ {
		var list []fjBranch
		if err := f.in(ctx, installation, repo, http.MethodGet, fmt.Sprintf("/branches?limit=50&page=%d", page), nil, &list); err != nil {
			return nil, err
		}
		for _, b := range list {
			var fb forja.Branch
			fb.Name, fb.Commit.SHA = b.Name, b.Commit.ID
			out = append(out, fb)
		}
		if len(list) < 50 {
			break
		}
	}
	return out, nil
}

// commit is one commit, without its files.
func (f *Forja) commit(ctx context.Context, installation int64, repo, sha string) (*fjCommit, error) {
	var c fjCommit
	err := f.in(ctx, installation, repo, http.MethodGet, "/git/commits/"+url.PathEscape(sha)+"?stat=false&verification=false&files=false", nil, &c)
	return &c, err
}

// CommitSubject is the first line of a commit's message.
func (f *Forja) CommitSubject(ctx context.Context, installation int64, repo, sha string) (string, error) {
	c, err := f.commit(ctx, installation, repo, sha)
	if err != nil {
		return "", err
	}
	subject, _, _ := strings.Cut(c.Commit.Message, "\n")
	return strings.TrimSpace(subject), nil
}

// MergeBase is the best common ancestor of two commits or branches, with
// its commit time. Forgejo's API has no merge base of its own, but its
// compare lists what head has that base lacks: the merge base is where
// those commits start, the newest of their parents outside the list (head
// itself when it has nothing base lacks).
func (f *Forja) MergeBase(ctx context.Context, installation int64, repo, base, head string) (string, time.Time, error) {
	cmp, err := f.compare(ctx, installation, repo, base, head, false)
	if err != nil {
		return "", time.Time{}, err
	}
	if !cmp.complete() {
		return "", time.Time{}, fmt.Errorf("forgejo cut the comparison of %s and %s: their merge base is too far", base, head)
	}
	if len(cmp.Commits) == 0 {
		c, err := f.commit(ctx, installation, repo, head)
		if err != nil {
			return "", time.Time{}, err
		}
		return c.SHA, c.when(), nil
	}
	listed := map[string]bool{}
	for _, c := range cmp.Commits {
		listed[c.SHA] = true
	}
	var best *fjCommit
	seen := map[string]bool{}
	for _, c := range cmp.Commits {
		for _, p := range c.Parents {
			if listed[p.SHA] || seen[p.SHA] {
				continue
			}
			seen[p.SHA] = true
			pc, err := f.commit(ctx, installation, repo, p.SHA)
			if err != nil {
				return "", time.Time{}, err
			}
			if best == nil || pc.when().After(best.when()) {
				best = pc
			}
		}
	}
	if best == nil {
		return "", time.Time{}, fmt.Errorf("%w: %s and %s have no commit in common", forja.ErrNotFound, base, head)
	}
	return best.SHA, best.when(), nil
}

// FirstParent is a commit's first parent ("" for the first commit).
func (f *Forja) FirstParent(ctx context.Context, installation int64, repo, sha string) (string, error) {
	c, err := f.commit(ctx, installation, repo, sha)
	if err != nil {
		return "", err
	}
	if len(c.Parents) == 0 {
		return "", nil
	}
	return c.Parents[0].SHA, nil
}

// ---- cloning ----

// CloneToken is what build pods clone with: Forgejo takes an OAuth2 token
// as the password of any user (the clone script uses a token with a ":" as
// user:password).
func (f *Forja) CloneToken(ctx context.Context, installation int64) (string, error) {
	c, _, err := f.connection(ctx, installation)
	if err != nil {
		return "", err
	}
	tok, err := f.token(ctx, c, false)
	if err != nil {
		return "", err
	}
	return "oauth2:" + tok, nil
}

// ---- saying whether a commit passed: commit statuses ----

// StatusState is the commit status a check is shown as on Forgejo, and its
// description. A person must merge it (action_required) is pending with a
// description that says so: Forgejo has no state of its own for it.
func StatusState(c forja.Check) (state, description string) {
	if c.Output != nil {
		description = c.Output.Title
	}
	switch c.Status {
	case "completed":
		switch c.Conclusion {
		case "success", "neutral", "skipped":
			state = "success"
		case "cancelled":
			state = "warning"
		case "action_required":
			state = "pending"
			if description == "" {
				description = "a person must merge it in rendimiento"
			}
		case "timed_out":
			state = "error"
		default: // failure
			state = "failure"
		}
	default: // queued, in_progress
		state = "pending"
	}
	if r := []rune(description); len(r) > 255 {
		description = string(r[:254]) + "…"
	}
	return state, description
}

// postStatus writes a commit status and returns its id. Forgejo shows the
// newest status of each context (the check's name).
func (f *Forja) postStatus(ctx context.Context, installation int64, repo string, c forja.Check) (int64, error) {
	if c.HeadSHA == "" {
		return 0, errors.New("a Forgejo commit status needs its commit")
	}
	state, desc := StatusState(c)
	body := map[string]any{"state": state, "context": c.Name}
	if desc != "" {
		body["description"] = desc
	}
	if c.DetailsURL != "" {
		body["target_url"] = c.DetailsURL
	}
	var out struct {
		ID int64 `json:"id"`
	}
	err := f.in(ctx, installation, repo, http.MethodPost, "/statuses/"+url.PathEscape(c.HeadSHA), body, &out)
	return out.ID, err
}

// CreateCheck writes the commit's status under the check's name.
func (f *Forja) CreateCheck(ctx context.Context, installation int64, repo string, c forja.Check) (int64, error) {
	return f.postStatus(ctx, installation, repo, c)
}

// UpdateCheck writes the status again: Forgejo shows the newest of each
// commit and name, so the check must say both (the platform does).
func (f *Forja) UpdateCheck(ctx context.Context, installation int64, repo string, _ int64, c forja.Check) error {
	_, err := f.postStatus(ctx, installation, repo, c)
	return err
}

// ---- pull requests ----

// fjPR is a pull request as Forgejo writes it.
type fjPR struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
	State string `json:"state"` // open, closed
	Draft bool   `json:"draft"`
	Head  struct {
		Ref  string `json:"ref"`
		SHA  string `json:"sha"`
		Repo *struct {
			FullName string `json:"full_name"`
		} `json:"repo"`
	} `json:"head"`
	Base struct {
		Ref  string `json:"ref"`
		Repo *struct {
			FullName string `json:"full_name"`
		} `json:"repo"`
	} `json:"base"`
	Merged         bool       `json:"merged"`
	MergedAt       *time.Time `json:"merged_at"`
	MergeCommitSHA string     `json:"merge_commit_sha"`
	Mergeable      bool       `json:"mergeable"`
	CreatedAt      time.Time  `json:"created_at"`
	ClosedAt       *time.Time `json:"closed_at"`
	HTMLURL        string     `json:"html_url"`
	User           struct {
		Login string `json:"login"`
	} `json:"user"`
}

// draft reports whether a pull request is a draft: Forgejo marks one with
// a prefix of its title (WIP:, [WIP]), newer versions also with draft.
func (m fjPR) draft() bool {
	t := strings.ToLower(strings.TrimSpace(m.Title))
	for _, p := range []string{"wip:", "[wip]", "draft:", "[draft]"} {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	return m.Draft
}

// change is a pull request in the forja's words. repo is the target's.
func (m fjPR) change(c *Connection, repo string) forja.Change {
	var out forja.Change
	out.Number, out.Title, out.Body, out.Draft = m.Number, m.Title, m.Body, m.draft()
	out.Labels = append(out.Labels, m.Labels...)
	out.State = "closed"
	if m.State == "open" {
		out.State = "open"
	}
	out.Head.Ref, out.Head.SHA, out.Base.Ref = m.Head.Ref, m.Head.SHA, m.Base.Ref
	out.Head.Repo.FullName = repo
	if h, b := m.Head.Repo, m.Base.Repo; h != nil && b != nil && h.FullName != "" && !strings.EqualFold(h.FullName, b.FullName) {
		out.Head.Repo.FullName = RepoOf(c, h.FullName) // a fork's: never built
	}
	if m.Merged {
		out.MergedAt = m.MergedAt
		if out.MergedAt == nil {
			out.MergedAt = m.ClosedAt
		}
		if out.MergedAt == nil {
			now := time.Now()
			out.MergedAt = &now
		}
		out.MergeCommitSHA = m.MergeCommitSHA
	}
	out.CreatedAt, out.ClosedAt = m.CreatedAt, m.ClosedAt
	out.User.Login = m.User.Login
	if l := strings.ToLower(m.User.Login); strings.HasSuffix(l, "[bot]") || l == "renovate" || l == "renovate-bot" {
		out.User.Type = "Bot"
	}
	if out.State == "open" {
		yes, no := true, false
		if m.Mergeable {
			out.Mergeable, out.MergeableState = &yes, "clean"
		} else {
			out.Mergeable, out.MergeableState = &no, "dirty"
		}
	}
	return out
}

// prs lists pull requests with the query given, up to pages of 50.
func (f *Forja) prs(ctx context.Context, installation int64, repo, query string, pages int) ([]forja.Change, error) {
	c, _, err := f.connection(ctx, installation)
	if err != nil {
		return nil, err
	}
	out := []forja.Change{}
	for page := 1; page <= pages; page++ {
		var list []fjPR
		if err := f.api(ctx, c, http.MethodGet, fmt.Sprintf("%s/pulls?%s&limit=50&page=%d", repoAPI(c, repo), query, page), nil, &list); err != nil {
			return nil, err
		}
		for _, m := range list {
			ch := m.change(c, repo)
			ch.Mergeable, ch.MergeableState = nil, "" // only Pull says it
			out = append(out, ch)
		}
		if len(list) < 50 {
			break
		}
	}
	return out, nil
}

// RecentPullRequests lists the repository's 100 most recently updated pull
// requests, open and closed.
func (f *Forja) RecentPullRequests(ctx context.Context, installation int64, repo string) ([]forja.Change, error) {
	return f.prs(ctx, installation, repo, "state=all&sort=recentupdate", 2)
}

// OpenPulls lists the open pull requests (up to 100), the most recently
// updated first.
func (f *Forja) OpenPulls(ctx context.Context, installation int64, repo string) ([]forja.Change, error) {
	return f.prs(ctx, installation, repo, "state=open&sort=recentupdate", 2)
}

// checkWait is how long Pull waits for Forgejo to finish checking a pull
// request it says cannot be merged (it says so while it still checks).
var checkWait = time.Second

// Pull is one pull request, with whether it can be merged. Forgejo says
// "not mergeable" both for a conflict and while it is still checking: one
// that says so is read again once, a moment later.
func (f *Forja) Pull(ctx context.Context, installation int64, repo string, number int) (*forja.Change, error) {
	c, _, err := f.connection(ctx, installation)
	if err != nil {
		return nil, err
	}
	var m fjPR
	where := fmt.Sprintf("%s/pulls/%d", repoAPI(c, repo), number)
	if err := f.api(ctx, c, http.MethodGet, where, nil, &m); err != nil {
		return nil, err
	}
	if m.State == "open" && !m.Mergeable {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(checkWait):
		}
		if err := f.api(ctx, c, http.MethodGet, where, nil, &m); err != nil {
			return nil, err
		}
	}
	out := m.change(c, repo)
	return &out, nil
}

// MergePull merges a pull request (with a merge commit) while its head is
// still sha: a head that moved is forja.ErrConflict.
func (f *Forja) MergePull(ctx context.Context, installation int64, repo string, number int, sha string) error {
	body := map[string]any{"Do": "merge", "delete_branch_after_merge": false}
	if sha != "" {
		body["head_commit_id"] = sha
	}
	return f.in(ctx, installation, repo, http.MethodPost, fmt.Sprintf("/pulls/%d/merge", number), body, nil)
}

// openFrom lists the open pull requests of a branch.
func (f *Forja) openFrom(ctx context.Context, installation int64, repo, branch string) ([]fjPR, error) {
	c, _, err := f.connection(ctx, installation)
	if err != nil {
		return nil, err
	}
	var out []fjPR
	for page := 1; page <= 4; page++ {
		var list []fjPR
		if err := f.api(ctx, c, http.MethodGet, fmt.Sprintf("%s/pulls?state=open&limit=50&page=%d", repoAPI(c, repo), page), nil, &list); err != nil {
			return nil, err
		}
		for _, m := range list {
			if m.Head.Ref == branch {
				out = append(out, m)
			}
		}
		if len(list) < 50 {
			break
		}
	}
	return out, nil
}

// newPR opens a pull request from a branch into base; when the branch
// already has one open, that one.
func (f *Forja) newPR(ctx context.Context, installation int64, repo, base, branch, title, body string) (*fjPR, error) {
	var m fjPR
	err := f.in(ctx, installation, repo, http.MethodPost, "/pulls", map[string]any{"head": branch, "base": base, "title": title, "body": body}, &m)
	var ae *APIError
	if errors.As(err, &ae) && (ae.Status == http.StatusConflict || ae.Status == http.StatusUnprocessableEntity) {
		open, lerr := f.openFrom(ctx, installation, repo, branch)
		if lerr != nil {
			return nil, lerr
		}
		if len(open) > 0 {
			return &open[0], nil
		}
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// CreatePull opens a pull request from a branch into base and returns its
// number; when the branch already has one open, that one's.
func (f *Forja) CreatePull(ctx context.Context, installation int64, repo, base, branch, title, body string) (int, error) {
	m, err := f.newPR(ctx, installation, repo, base, branch, title, body)
	if err != nil {
		return 0, err
	}
	return m.Number, nil
}

// Comment writes a comment on a pull request and returns its id; with id
// set, it edits that comment instead.
func (f *Forja) Comment(ctx context.Context, installation int64, repo string, number int, id int64, body string) (int64, error) {
	var out struct {
		ID int64 `json:"id"`
	}
	if id != 0 {
		err := f.in(ctx, installation, repo, http.MethodPatch, fmt.Sprintf("/issues/comments/%d", id), map[string]any{"body": body}, &out)
		if !forja.IsNotFound(err) {
			return id, err
		}
	}
	err := f.in(ctx, installation, repo, http.MethodPost, fmt.Sprintf("/issues/%d/comments", number), map[string]any{"body": body}, &out)
	return out.ID, err
}

// ClosePull closes a pull request without merging it.
func (f *Forja) ClosePull(ctx context.Context, installation int64, repo string, number int) error {
	return f.in(ctx, installation, repo, http.MethodPatch, fmt.Sprintf("/pulls/%d", number), map[string]any{"state": "closed"}, nil)
}

// DeleteBranch deletes a branch; one already gone is not an error.
func (f *Forja) DeleteBranch(ctx context.Context, installation int64, repo, branch string) error {
	err := f.in(ctx, installation, repo, http.MethodDelete, "/branches/"+escapePath(branch), nil, nil)
	if forja.IsNotFound(err) {
		return nil
	}
	return err
}

// newBranch makes branch at ref (a branch or a commit).
func (f *Forja) newBranch(ctx context.Context, installation int64, repo, branch, ref string) error {
	return f.in(ctx, installation, repo, http.MethodPost, "/branches", map[string]any{"new_branch_name": branch, "old_ref_name": ref}, nil)
}

// OpenPR commits files on a new branch off base in one commit and opens a
// pull request (or finds the one open). Running it again with the same
// branch makes the branch again.
func (f *Forja) OpenPR(ctx context.Context, installation int64, repo, base, branch, title, body string, files map[string]string) (*forja.Opened, error) {
	if err := f.DeleteBranch(ctx, installation, repo, branch); err != nil {
		return nil, err
	}
	if err := f.newBranch(ctx, installation, repo, branch, base); err != nil {
		return nil, err
	}
	contents := make(map[string][]byte, len(files))
	for p, s := range files {
		contents[p] = []byte(s)
	}
	if _, err := f.CommitFiles(ctx, installation, repo, branch, title, contents, nil); err != nil {
		return nil, err
	}
	m, err := f.newPR(ctx, installation, repo, base, branch, title, body)
	if err != nil {
		return nil, err
	}
	return &forja.Opened{Number: m.Number, HTMLURL: m.HTMLURL}, nil
}

// Files is repo's text files at ref, each up to maxFile bytes (read from
// its archive, as RepoFS).
func (f *Forja) Files(ctx context.Context, installation int64, repo, ref string, maxFile int) (map[string][]byte, error) {
	tree, err := f.RepoFS(ctx, installation, repo, ref)
	if err != nil {
		return nil, err
	}
	return forja.FilesOf(tree, maxFile)
}

// CreateBranch makes branch start at sha. One that already exists and
// holds sha is kept (a second try goes on from the first); one that does
// not is made again at sha (the API moves a branch no other way).
func (f *Forja) CreateBranch(ctx context.Context, installation int64, repo, branch, sha string) error {
	head, err := f.BranchSHA(ctx, installation, repo, branch)
	if forja.IsNotFound(err) {
		return f.newBranch(ctx, installation, repo, branch, sha)
	}
	if err != nil {
		return err
	}
	if head == sha {
		return nil
	}
	if base, _, err := f.MergeBase(ctx, installation, repo, sha, head); err == nil && base == sha {
		return nil
	}
	if err := f.DeleteBranch(ctx, installation, repo, branch); err != nil {
		return err
	}
	return f.newBranch(ctx, installation, repo, branch, sha)
}

// blobSHA is the blob a file is at ref ("" when it is not there): Forgejo
// asks for it to update or delete a file.
func (f *Forja) blobSHA(ctx context.Context, installation int64, repo, filePath, ref string) (string, error) {
	var meta struct {
		SHA  string `json:"sha"`
		Type string `json:"type"`
	}
	err := f.in(ctx, installation, repo, http.MethodGet, "/contents/"+escapePath(filePath)+"?ref="+url.QueryEscape(ref), nil, &meta)
	if forja.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w", filePath, err)
	}
	return meta.SHA, nil
}

// fileOps are the contents API's operations that write files and removals
// on ref: a file ref has is updated (with its blob), one it lacks created.
func (f *Forja) fileOps(ctx context.Context, installation int64, repo, ref string, files map[string][]byte, remove []string) ([]map[string]any, error) {
	names := make([]string, 0, len(files))
	for p := range files {
		names = append(names, p)
	}
	sort.Strings(names)
	ops := []map[string]any{}
	for _, p := range names {
		name := strings.TrimPrefix(p, "/")
		op := map[string]any{"operation": "create", "path": name, "content": base64.StdEncoding.EncodeToString(files[p])}
		sha, err := f.blobSHA(ctx, installation, repo, name, ref)
		if err != nil {
			return nil, err
		}
		if sha != "" {
			op["operation"], op["sha"] = "update", sha
		}
		ops = append(ops, op)
	}
	for _, p := range remove {
		if _, ok := files[p]; ok {
			continue
		}
		name := strings.TrimPrefix(p, "/")
		sha, err := f.blobSHA(ctx, installation, repo, name, ref)
		if err != nil {
			return nil, err
		}
		if sha == "" {
			continue // already gone
		}
		ops = append(ops, map[string]any{"operation": "delete", "path": name, "sha": sha})
	}
	return ops, nil
}

// changeFiles commits operations on branch in one commit and returns its
// SHA.
func (f *Forja) changeFiles(ctx context.Context, installation int64, repo, branch, message string, ops []map[string]any) (string, error) {
	var out struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	if err := f.in(ctx, installation, repo, http.MethodPost, "/contents", map[string]any{"branch": branch, "message": message, "files": ops}, &out); err != nil {
		return "", err
	}
	if out.Commit.SHA == "" {
		return f.BranchSHA(ctx, installation, repo, branch)
	}
	return out.Commit.SHA, nil
}

// CommitFiles commits files (any content) and removals on branch in one
// commit, and returns its SHA. A file it creates is not executable: the
// contents API writes no modes.
func (f *Forja) CommitFiles(ctx context.Context, installation int64, repo, branch, message string, files map[string][]byte, remove []string) (string, error) {
	ops, err := f.fileOps(ctx, installation, repo, branch, files, remove)
	if err != nil {
		return "", err
	}
	if len(ops) == 0 {
		return f.BranchSHA(ctx, installation, repo, branch)
	}
	return f.changeFiles(ctx, installation, repo, branch, message, ops)
}

// ErrNoMergeCommit is a repository where rendimiento cannot write a merge
// commit: one whose settings allow no merge commits.
var ErrNoMergeCommit = errors.New("on Forgejo, rendimiento cannot write a merge commit in this repository")

// mergeWait is how long CommitMerge waits between tries while Forgejo
// still checks whether its pull request can be merged.
var mergeWait = 500 * time.Millisecond

// CommitMerge commits files and removals on branch (whose head must still
// be head) as a merge of other into it: the result has other among its
// ancestors and the tree head has with files and removals.
//
// Forgejo's API writes commits with one parent, and only a pull request's
// merge makes one with two. So rendimiento makes the merge as it does on
// GitLab, in a way that cannot conflict:
//
//  1. ours: the resolved tree committed on branch, on head ([skip ci]: the
//     merge that follows is what gets tested);
//  2. theirs: the same tree committed on a passing branch made at other
//     (rendimiento/mezcla-...), from the difference of their archives;
//  3. a pull request of the passing branch into branch, merged with the
//     message: both sides have the same tree, so the merge is clean and
//     its tree is the resolved one. The passing branch is deleted.
//
// A difference in a file's mode, a link or a file too big to read is
// refused: only git writes those right. When Forgejo refuses the merge
// (branch protection, required approvals), the passing branch and its pull
// request are removed and the error says the resolution stays committed on
// branch without the merge.
func (f *Forja) CommitMerge(ctx context.Context, installation int64, repo, branch, head, other, message string, files map[string][]byte, remove []string) (string, error) {
	now, err := f.BranchSHA(ctx, installation, repo, branch)
	if err != nil {
		return "", err
	}
	if now != head {
		return "", fmt.Errorf("%w: %s moved to %s while it was being merged", forja.ErrConflict, branch, now)
	}
	var settings struct {
		AllowMerge *bool `json:"allow_merge_commits"`
	}
	if err := f.in(ctx, installation, repo, http.MethodGet, "", nil, &settings); err != nil {
		return "", err
	}
	if settings.AllowMerge != nil && !*settings.AllowMerge {
		return "", ErrNoMergeCommit
	}
	short := func(s string) string { return s[:min(len(s), 7)] }

	// 1. Ours.
	ours := head
	ops, err := f.fileOps(ctx, installation, repo, branch, files, remove)
	if err != nil {
		return "", err
	}
	if len(ops) > 0 {
		if ours, err = f.changeFiles(ctx, installation, repo, branch, "Resolve the merge of "+short(other)+" [skip ci]", ops); err != nil {
			return "", err
		}
	}
	committed := func(err error) error {
		if ours == head {
			return err
		}
		return fmt.Errorf("the resolution is committed on %s as %s, but not as a merge of %s: %w", branch, short(ours), short(other), err)
	}

	// 2. Theirs, on a passing branch.
	side := "rendimiento/mezcla-" + short(other) + "-" + short(ours)
	_ = f.DeleteBranch(ctx, installation, repo, side)
	if err := f.newBranch(ctx, installation, repo, side, other); err != nil {
		return "", committed(err)
	}
	number := 0
	defer func() {
		cleanup := context.WithoutCancel(ctx)
		if number != 0 {
			_ = f.ClosePull(cleanup, installation, repo, number)
		}
		_ = f.DeleteBranch(cleanup, installation, repo, side)
	}()
	theirs := other
	ops, err = f.treeOps(ctx, installation, repo, other, ours)
	if err != nil {
		return "", committed(err)
	}
	if len(ops) > 0 {
		if theirs, err = f.changeFiles(ctx, installation, repo, side, "Resolve the merge of "+short(other)+" into "+branch+" [skip ci]", ops); err != nil {
			return "", committed(err)
		}
	}

	// 3. The pull request, merged.
	pr, err := f.newPR(ctx, installation, repo, branch, side, "Merge "+short(other)+" into "+branch,
		"rendimiento's coding agent merges the default branch here; this pull request closes by itself.")
	if err != nil {
		return "", committed(err)
	}
	number = pr.Number
	title, rest, _ := strings.Cut(message, "\n")
	form := map[string]any{"Do": "merge", "MergeTitleField": title, "MergeMessageField": strings.TrimSpace(rest),
		"head_commit_id": theirs, "delete_branch_after_merge": true}
	for i := 0; ; i++ {
		err = f.in(ctx, installation, repo, http.MethodPost, fmt.Sprintf("/pulls/%d/merge", number), form, nil)
		var ae *APIError
		// Forgejo refuses a merge while it still checks the pull request.
		if i < 20 && errors.As(err, &ae) && ae.Status == http.StatusMethodNotAllowed {
			time.Sleep(mergeWait)
			continue
		}
		break
	}
	if err != nil {
		return "", committed(err)
	}
	var merged fjPR
	if err := f.in(ctx, installation, repo, http.MethodGet, fmt.Sprintf("/pulls/%d", number), nil, &merged); err != nil {
		return "", committed(err)
	}
	number = 0 // merged: nothing to close
	if merged.MergeCommitSHA != "" {
		return merged.MergeCommitSHA, nil
	}
	return f.BranchSHA(ctx, installation, repo, branch)
}

// The trees CommitMerge compares: up to 8 MiB a file, 256 MiB in all.
const (
	mergeFile = 8 << 20
	mergeTree = 256 << 20
)

// treeOps are the contents API's operations that make from's tree into
// to's, from the two archives (blob SHAs at from, since the operations run
// on a branch at from). A link, a mode that changes or a file too big to
// read is refused: only git would write those right.
func (f *Forja) treeOps(ctx context.Context, installation int64, repo, from, to string) ([]map[string]any, error) {
	read := func(ref string) (*tree, error) {
		raw, err := f.archive(ctx, installation, repo, ref)
		if err != nil {
			return nil, err
		}
		t, err := untar(raw, mergeFile, mergeTree)
		if err != nil {
			return nil, err
		}
		if len(t.cut) > 0 {
			return nil, fmt.Errorf("%s is too big to merge without git", t.cut[0])
		}
		return t, nil
	}
	a, err := read(from)
	if err != nil {
		return nil, err
	}
	b, err := read(to)
	if err != nil {
		return nil, err
	}
	for p, target := range b.links {
		if a.links[p] != target {
			return nil, fmt.Errorf("%s is a link: only git merges it", p)
		}
	}
	for p := range a.links {
		if _, ok := b.links[p]; !ok {
			return nil, fmt.Errorf("%s is a link: only git merges it", p)
		}
	}
	files := map[string][]byte{}
	var remove []string
	for p, fb := range b.fs {
		if fb.Mode.IsDir() {
			continue
		}
		fa, ok := a.fs[p]
		if ok && fa.Mode != fb.Mode {
			return nil, fmt.Errorf("%s changes its mode: only git merges it", p)
		}
		if !ok && fb.Mode&0o111 != 0 {
			return nil, fmt.Errorf("%s is executable: only git merges it", p)
		}
		if !ok || !bytes.Equal(fa.Data, fb.Data) {
			files[p] = fb.Data
		}
	}
	for p, fa := range a.fs {
		if _, ok := b.fs[p]; !ok && !fa.Mode.IsDir() {
			remove = append(remove, p)
		}
	}
	sort.Strings(remove)
	return f.fileOps(ctx, installation, repo, from, files, remove)
}

// ---- for the wizard ----

// Repository is a repository the connection can make apps of.
type Repository struct {
	ID            int64     `json:"id"`
	FullName      string    `json:"fullName"` // owner/name
	Repo          string    `json:"repo"`     // git.example.lan/owner/name
	DefaultBranch string    `json:"defaultBranch"`
	WebURL        string    `json:"webUrl"`
	Private       bool      `json:"private"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// Repositories lists the repositories the connection administers (where it
// may add a webhook), the most recently updated first, up to 300.
func (f *Forja) Repositories(ctx context.Context, installation int64) ([]Repository, error) {
	c, _, err := f.connection(ctx, installation)
	if err != nil {
		return nil, err
	}
	out := []Repository{}
	for page := 1; page <= 6; page++ {
		var list []struct {
			ID            int64     `json:"id"`
			FullName      string    `json:"full_name"`
			DefaultBranch string    `json:"default_branch"`
			HTMLURL       string    `json:"html_url"`
			Private       bool      `json:"private"`
			Archived      bool      `json:"archived"`
			Empty         bool      `json:"empty"`
			UpdatedAt     time.Time `json:"updated_at"`
			Permissions   struct {
				Admin bool `json:"admin"`
			} `json:"permissions"`
		}
		if err := f.api(ctx, c, http.MethodGet, fmt.Sprintf("/user/repos?limit=50&page=%d", page), nil, &list); err != nil {
			return nil, err
		}
		for _, r := range list {
			if r.Archived || r.Empty || !r.Permissions.Admin {
				continue
			}
			out = append(out, Repository{ID: r.ID, FullName: r.FullName, Repo: RepoOf(c, r.FullName), DefaultBranch: r.DefaultBranch,
				WebURL: r.HTMLURL, Private: r.Private, UpdatedAt: r.UpdatedAt})
		}
		if len(list) < 50 {
			break
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

// HookEvents are what the repository's webhook delivers.
var HookEvents = []string{"push", "delete", "pull_request"}

// EnsureHook adds the repository's webhook to rendimiento (pushes, branches
// deleted and pull requests, signed with the connection's secret), or
// brings the one there up to date: rendimiento does it for the person when
// an app is created.
func (f *Forja) EnsureHook(ctx context.Context, installation int64, repo string) error {
	c, sec, err := f.connection(ctx, installation)
	if err != nil {
		return err
	}
	hookURL := strings.TrimRight(f.BaseURL, "/") + WebhookPath
	var hooks []struct {
		ID     int64 `json:"id"`
		Config struct {
			URL string `json:"url"`
		} `json:"config"`
	}
	if err := f.api(ctx, c, http.MethodGet, repoAPI(c, repo)+"/hooks?limit=50", nil, &hooks); err != nil {
		return err
	}
	config := map[string]string{"url": hookURL, "content_type": "json", "secret": sec.WebhookSecret}
	for _, h := range hooks {
		if h.Config.URL == hookURL {
			return f.api(ctx, c, http.MethodPatch, fmt.Sprintf("%s/hooks/%d", repoAPI(c, repo), h.ID),
				map[string]any{"config": config, "events": HookEvents, "active": true}, nil)
		}
	}
	return f.api(ctx, c, http.MethodPost, repoAPI(c, repo)+"/hooks",
		map[string]any{"type": "gitea", "config": config, "events": HookEvents, "active": true, "branch_filter": "*"}, nil)
}
