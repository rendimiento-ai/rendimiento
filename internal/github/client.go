package github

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
	"sync"
	"time"
	"unicode/utf8"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
)

// Client makes API calls as one installation.
type Client struct {
	app          *App
	installation int64
}

// do calls GitHub's API as the installation, with a token for it.
func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	tok, err := c.app.InstallationToken(ctx, c.installation)
	if err != nil {
		return err
	}
	return c.app.do(ctx, "token "+tok, method, path, body, out)
}

// Repo is a repository the installation can access.
type Repo struct {
	ID            int64  `json:"id"`
	FullName      string `json:"full_name"`
	Name          string `json:"name"`
	DefaultBranch string `json:"default_branch"`
	Private       bool   `json:"private"`
	HTMLURL       string `json:"html_url"`
	PushedAt      string `json:"pushed_at"`
}

// Repos lists every repo the installation can access.
func (c *Client) Repos(ctx context.Context) ([]Repo, error) {
	var all []Repo
	for page := 1; ; page++ {
		var out struct {
			Repositories []Repo `json:"repositories"`
		}
		if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/installation/repositories?per_page=100&page=%d", page), nil, &out); err != nil {
			return nil, err
		}
		all = append(all, out.Repositories...)
		if len(out.Repositories) < 100 {
			break
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].PushedAt > all[j].PushedAt })
	return all, nil
}

// Repo returns one repository (default branch, visibility).
func (c *Client) Repo(ctx context.Context, fullName string) (*Repo, error) {
	var r Repo
	return &r, c.do(ctx, http.MethodGet, "/repos/"+fullName, nil, &r)
}

// ---- repository contents as fs.FS (for detection) ----

// RepoFS exposes a commit's tree as a read-only fs.FS. Paths come from one
// recursive tree call; file contents are fetched lazily and cached, so
// detection only downloads the handful of manifests it actually reads.
type RepoFS struct {
	c     *Client
	repo  string
	files map[string]treeEntry
	dirs  map[string][]string

	mu    sync.Mutex
	cache map[string][]byte
}

type treeEntry struct {
	Path string `json:"path"`
	Type string `json:"type"` // blob | tree
	SHA  string `json:"sha"`
	Size int64  `json:"size"`
}

// maxFetch bounds downloaded file size; detection reads small manifests.
const maxFetch = 1 << 20

// FS returns the repository tree at ref as an fs.FS; files are downloaded when opened.
func (c *Client) FS(ctx context.Context, repo, ref string) (*RepoFS, error) {
	var out struct {
		Tree      []treeEntry `json:"tree"`
		Truncated bool        `json:"truncated"`
	}
	if err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/git/trees/"+url.PathEscape(ref)+"?recursive=1", nil, &out); err != nil {
		return nil, err
	}
	r := &RepoFS{c: c, repo: repo, files: map[string]treeEntry{}, dirs: map[string][]string{".": nil}, cache: map[string][]byte{}}
	for _, e := range out.Tree {
		r.files[e.Path] = e
		dir := path.Dir(e.Path)
		r.dirs[dir] = append(r.dirs[dir], path.Base(e.Path))
		if e.Type == "tree" {
			if _, ok := r.dirs[e.Path]; !ok {
				r.dirs[e.Path] = nil
			}
		}
	}
	return r, nil
}

// Open implements fs.FS.
func (r *RepoFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if children, ok := r.dirs[name]; ok {
		return &dirFile{fs: r, name: name, children: children}, nil
	}
	e, ok := r.files[name]
	if !ok || e.Type != "blob" {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	data, err := r.blob(e)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}
	return &blobFile{info: fileInfo{name: path.Base(name), size: int64(len(data))}, r: bytes.NewReader(data)}, nil
}

// blob is a file's contents, downloaded once and kept.
func (r *RepoFS) blob(e treeEntry) ([]byte, error) {
	r.mu.Lock()
	if b, ok := r.cache[e.SHA]; ok {
		r.mu.Unlock()
		return b, nil
	}
	r.mu.Unlock()
	if e.Size > maxFetch {
		return nil, fmt.Errorf("file too large to inspect (%d bytes)", e.Size)
	}
	var out struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	if err := r.c.do(context.Background(), http.MethodGet, "/repos/"+r.repo+"/git/blobs/"+e.SHA, nil, &out); err != nil {
		return nil, err
	}
	data, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(out.Content, "\n", ""))
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.cache[e.SHA] = data
	r.mu.Unlock()
	return data, nil
}

type fileInfo struct {
	name string
	size int64
	dir  bool
}

// Name implements fs.FileInfo.
func (f fileInfo) Name() string { return f.name }

// Size implements fs.FileInfo.
func (f fileInfo) Size() int64 { return f.size }

// Mode implements fs.FileInfo.
func (f fileInfo) Mode() fs.FileMode {
	if f.dir {
		return fs.ModeDir | 0o555
	}
	return 0o444
}

// ModTime implements fs.FileInfo (unknown, zero).
func (f fileInfo) ModTime() time.Time { return time.Time{} }

// IsDir implements fs.FileInfo.
func (f fileInfo) IsDir() bool { return f.dir }

// Sys implements fs.FileInfo.
func (f fileInfo) Sys() any { return nil }

type blobFile struct {
	info fileInfo
	r    *bytes.Reader
}

// Stat implements fs.File.
func (b *blobFile) Stat() (fs.FileInfo, error) { return b.info, nil }

// Read implements fs.File.
func (b *blobFile) Read(p []byte) (int, error) { return b.r.Read(p) }

// Close implements fs.File.
func (b *blobFile) Close() error { return nil }

type dirFile struct {
	fs       *RepoFS
	name     string
	children []string
	offset   int
}

// Stat implements fs.File.
func (d *dirFile) Stat() (fs.FileInfo, error) {
	return fileInfo{name: path.Base(d.name), dir: true}, nil
}

// Read fails: directories cannot be read, only listed.
func (d *dirFile) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.name, Err: fs.ErrInvalid}
}

// Close implements fs.File.
func (d *dirFile) Close() error { return nil }

// ReadDir implements fs.ReadDirFile.
func (d *dirFile) ReadDir(n int) ([]fs.DirEntry, error) {
	names := append([]string(nil), d.children...)
	sort.Strings(names)
	var out []fs.DirEntry
	for _, name := range names[d.offset:] {
		full := name
		if d.name != "." {
			full = d.name + "/" + name
		}
		e := d.fs.files[full]
		out = append(out, fs.FileInfoToDirEntry(fileInfo{name: name, size: e.Size, dir: e.Type == "tree"}))
		if n > 0 && len(out) == n {
			break
		}
	}
	d.offset += len(out)
	if n > 0 && len(out) == 0 {
		return nil, io.EOF
	}
	return out, nil
}

// ---- onboarding PR: one commit with every generated file ----

// PullRequest is an opened (or existing) pull request.
type PullRequest = forja.Opened

// OpenPR commits files on a new branch off base in a single commit and opens
// a pull request. Re-running with the same branch replaces its commit.
func (c *Client) OpenPR(ctx context.Context, repo, base, branch, title, body string, files map[string]string) (*PullRequest, error) {
	var ref struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	if err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/git/ref/heads/"+base, nil, &ref); err != nil {
		return nil, err
	}
	var baseCommit struct {
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
	}
	if err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/git/commits/"+ref.Object.SHA, nil, &baseCommit); err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	type entry struct {
		Path    string `json:"path"`
		Mode    string `json:"mode"`
		Type    string `json:"type"`
		Content string `json:"content"`
	}
	var entries []entry
	for _, p := range paths {
		entries = append(entries, entry{Path: p, Mode: "100644", Type: "blob", Content: files[p]})
	}
	var tree struct {
		SHA string `json:"sha"`
	}
	if err := c.do(ctx, http.MethodPost, "/repos/"+repo+"/git/trees", map[string]any{"base_tree": baseCommit.Tree.SHA, "tree": entries}, &tree); err != nil {
		return nil, err
	}
	var commit struct {
		SHA string `json:"sha"`
	}
	if err := c.do(ctx, http.MethodPost, "/repos/"+repo+"/git/commits", map[string]any{
		"message": title, "tree": tree.SHA, "parents": []string{ref.Object.SHA},
	}, &commit); err != nil {
		return nil, err
	}
	err := c.do(ctx, http.MethodPost, "/repos/"+repo+"/git/refs", map[string]any{"ref": "refs/heads/" + branch, "sha": commit.SHA}, nil)
	var ae *APIError
	if errorsAs(err, &ae) && ae.Status == http.StatusUnprocessableEntity {
		err = c.do(ctx, http.MethodPatch, "/repos/"+repo+"/git/refs/heads/"+branch, map[string]any{"sha": commit.SHA, "force": true}, nil)
	}
	if err != nil {
		return nil, err
	}
	var pr PullRequest
	err = c.do(ctx, http.MethodPost, "/repos/"+repo+"/pulls", map[string]any{"title": title, "head": branch, "base": base, "body": body}, &pr)
	if errorsAs(err, &ae) && ae.Status == http.StatusUnprocessableEntity {
		// A PR for this branch already exists; return it.
		var prs []PullRequest
		owner := strings.Split(repo, "/")[0]
		if err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/pulls?state=open&head="+url.QueryEscape(owner+":"+branch), nil, &prs); err != nil {
			return nil, err
		}
		if len(prs) > 0 {
			return &prs[0], nil
		}
	}
	return &pr, err
}

// ---- check runs ----

// CheckRun is a GitHub check shown on commits and pull requests.
type CheckRun = forja.Check

// CheckOutput builds a check run's title and summary.
func CheckOutput(title, summary string) *forja.Output { return forja.CheckOutput(title, summary) }

// CreateCheckRun starts a check run and returns its ID.
func (c *Client) CreateCheckRun(ctx context.Context, repo string, cr CheckRun) (int64, error) {
	var out struct {
		ID int64 `json:"id"`
	}
	return out.ID, c.do(ctx, http.MethodPost, "/repos/"+repo+"/check-runs", cr, &out)
}

// UpdateCheckRun changes a check run's status or conclusion.
func (c *Client) UpdateCheckRun(ctx context.Context, repo string, id int64, cr CheckRun) error {
	return c.do(ctx, http.MethodPatch, fmt.Sprintf("/repos/%s/check-runs/%d", repo, id), cr, nil)
}

// FileAt returns a file at a ref, or IsNotFound. GitHub's contents API
// leaves out the content of a file over 1 MB (encoding "none"); such a
// file is read from its blob instead (up to 100 MB).
func (c *Client) FileAt(ctx context.Context, repo, filePath, ref string) ([]byte, error) {
	var out struct {
		Type     string `json:"type"`
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
		Size     int64  `json:"size"`
		SHA      string `json:"sha"`
	}
	if err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/contents/"+filePath+"?ref="+url.QueryEscape(ref), nil, &out); err != nil {
		return nil, err
	}
	if out.Content == "" && out.Size > 0 && out.SHA != "" && (out.Type == "" || out.Type == "file") {
		var blob struct {
			Content  string `json:"content"`
			Encoding string `json:"encoding"`
		}
		if err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/git/blobs/"+out.SHA, nil, &blob); err != nil {
			return nil, err
		}
		if blob.Encoding != "" && blob.Encoding != "base64" {
			return []byte(blob.Content), nil
		}
		out.Content = blob.Content
	}
	return base64.StdEncoding.DecodeString(strings.ReplaceAll(out.Content, "\n", ""))
}

// ChangedFiles lists files that differ between two commits. complete is
// false when GitHub truncated the list (it returns at most 300 files).
func (c *Client) ChangedFiles(ctx context.Context, repo, base, head string) (files []string, complete bool, err error) {
	var out struct {
		Files []struct {
			Filename         string `json:"filename"`
			PreviousFilename string `json:"previous_filename"`
		} `json:"files"`
	}
	if err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/compare/"+url.PathEscape(base)+"..."+url.PathEscape(head)+"?per_page=300", nil, &out); err != nil {
		return nil, false, err
	}
	for _, f := range out.Files {
		files = append(files, f.Filename)
		if f.PreviousFilename != "" {
			files = append(files, f.PreviousFilename) // a move affects both folders
		}
	}
	return files, len(out.Files) < 300, nil
}

// BranchSHA returns the commit a branch points at.
func (c *Client) BranchSHA(ctx context.Context, repo, branch string) (string, error) {
	var out struct {
		SHA string `json:"sha"`
	}
	if err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/commits/"+url.PathEscape(branch), nil, &out); err != nil {
		return "", err
	}
	return out.SHA, nil
}

// Branch is a branch and the commit it points at.
type Branch = forja.Branch

// Branches lists a repo's branches (the first 100).
func (c *Client) Branches(ctx context.Context, repo string) ([]Branch, error) {
	var out []Branch
	err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/branches?per_page=100", nil, &out)
	return out, err
}

// PullInfo is what the Caminos tab needs of a pull request.
type PullInfo = forja.Change

// OpenPulls lists a repo's open pull requests (up to 100), the most
// recently updated first.
func (c *Client) OpenPulls(ctx context.Context, repo string) ([]PullInfo, error) {
	var out []PullInfo
	err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/pulls?state=open&sort=updated&direction=desc&per_page=100", nil, &out)
	return out, err
}

// Pull is one pull request, with whether it can be merged. GitHub works
// that out after each push: it is asked again, a few seconds, while it does.
func (c *Client) Pull(ctx context.Context, repo string, number int) (*PullInfo, error) {
	for try := 0; ; try++ {
		var out PullInfo
		if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/pulls/%d", repo, number), nil, &out); err != nil {
			return nil, err
		}
		if out.Mergeable != nil || out.State != "open" || try == 4 {
			return &out, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// MergePull merges a pull request with a merge commit, only while its head
// is still sha: what was tested is what is merged.
func (c *Client) MergePull(ctx context.Context, repo string, number int, sha string) error {
	return c.do(ctx, http.MethodPut, fmt.Sprintf("/repos/%s/pulls/%d/merge", repo, number), map[string]string{"sha": sha}, nil)
}

// CreatePull opens a pull request from a branch of the repository into
// base and returns its number; when the branch already has one open, that
// one's.
func (c *Client) CreatePull(ctx context.Context, repo, base, branch, title, body string) (int, error) {
	var pr PullInfo
	err := c.do(ctx, http.MethodPost, "/repos/"+repo+"/pulls", map[string]any{"title": title, "head": branch, "base": base, "body": body}, &pr)
	var ae *APIError
	if errorsAs(err, &ae) && ae.Status == http.StatusUnprocessableEntity {
		var prs []PullInfo
		owner := strings.Split(repo, "/")[0]
		if err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/pulls?state=open&head="+url.QueryEscape(owner+":"+branch), nil, &prs); err != nil {
			return 0, err
		}
		if len(prs) > 0 {
			return prs[0].Number, nil
		}
	}
	return pr.Number, err
}

// CommitSubject is the first line of a commit's message.
func (c *Client) CommitSubject(ctx context.Context, repo, sha string) (string, error) {
	var out struct {
		Commit struct {
			Message string `json:"message"`
		} `json:"commit"`
	}
	if err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/commits/"+url.PathEscape(sha), nil, &out); err != nil {
		return "", err
	}
	subject, _, _ := strings.Cut(out.Commit.Message, "\n")
	return strings.TrimSpace(subject), nil
}

// Comment writes a comment on a pull request (or issue) and returns its id;
// with id set, it edits that comment instead, so one comment is kept up to
// date rather than one per push.
func (c *Client) Comment(ctx context.Context, repo string, number int, id int64, body string) (int64, error) {
	var out struct {
		ID int64 `json:"id"`
	}
	if id != 0 {
		err := c.do(ctx, http.MethodPatch, fmt.Sprintf("/repos/%s/issues/comments/%d", repo, id), map[string]any{"body": body}, &out)
		var ae *APIError
		if !errorsAs(err, &ae) || ae.Status != http.StatusNotFound {
			return id, err
		}
		// Someone deleted it: write a new one.
	}
	err := c.do(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/issues/%d/comments", repo, number), map[string]any{"body": body}, &out)
	return out.ID, err
}

// ClosePull closes a pull request without merging it.
func (c *Client) ClosePull(ctx context.Context, repo string, number int) error {
	return c.do(ctx, http.MethodPatch, fmt.Sprintf("/repos/%s/pulls/%d", repo, number), map[string]any{"state": "closed"}, nil)
}

// DeleteBranch deletes a branch. One that is already gone (GitHub deletes
// merged branches itself where the repository says so) is not an error.
func (c *Client) DeleteBranch(ctx context.Context, repo, branch string) error {
	err := c.do(ctx, http.MethodDelete, "/repos/"+repo+"/git/refs/heads/"+branch, nil, nil)
	var ae *APIError
	if errorsAs(err, &ae) && (ae.Status == http.StatusUnprocessableEntity || ae.Status == http.StatusNotFound) {
		return nil
	}
	return err
}

// RecentPullRequests lists a repo's 100 most recently updated pull requests,
// open and closed.
func (c *Client) RecentPullRequests(ctx context.Context, repo string) ([]PullInfo, error) {
	var out []PullInfo
	err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/pulls?state=all&sort=updated&direction=desc&per_page=100", nil, &out)
	return out, err
}

// MergeBase is the best common ancestor of two commits or branches, with
// its commit time.
func (c *Client) MergeBase(ctx context.Context, repo, base, head string) (sha string, at time.Time, err error) {
	sha, at, _, err = c.MergeBaseBehind(ctx, repo, base, head)
	return sha, at, err
}

// MergeBaseBehind is MergeBase with how many commits base has that head does
// not: GitHub says both in one answer.
func (c *Client) MergeBaseBehind(ctx context.Context, repo, base, head string) (sha string, at time.Time, behind int, err error) {
	var out struct {
		Behind    int `json:"behind_by"`
		MergeBase struct {
			SHA    string `json:"sha"`
			Commit struct {
				Committer struct {
					Date time.Time `json:"date"`
				} `json:"committer"`
			} `json:"commit"`
		} `json:"merge_base_commit"`
	}
	// per_page=1: only the merge base is needed, not the files.
	if err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/compare/"+url.PathEscape(base)+"..."+url.PathEscape(head)+"?per_page=1", nil, &out); err != nil {
		return "", time.Time{}, 0, err
	}
	return out.MergeBase.SHA, out.MergeBase.Commit.Committer.Date, out.Behind, nil
}

// FirstParent returns a commit's first parent ("" for a root commit).
func (c *Client) FirstParent(ctx context.Context, repo, sha string) (string, error) {
	var out struct {
		Parents []struct {
			SHA string `json:"sha"`
		} `json:"parents"`
	}
	if err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/commits/"+url.PathEscape(sha), nil, &out); err != nil {
		return "", err
	}
	if len(out.Parents) == 0 {
		return "", nil
	}
	return out.Parents[0].SHA, nil
}

// PutFile creates or updates one file on a branch as a single commit and
// returns the commit's SHA.
func (c *Client) PutFile(ctx context.Context, repo, branch, filePath, content, message string) (string, error) {
	body := map[string]any{"message": message, "content": base64.StdEncoding.EncodeToString([]byte(content)), "branch": branch}
	if sha, err := c.fileSHA(ctx, repo, branch, filePath); err == nil {
		body["sha"] = sha // updating: GitHub needs the current blob
	} else if !IsNotFound(err) {
		return "", err
	}
	var out struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	err := c.do(ctx, http.MethodPut, "/repos/"+repo+"/contents/"+filePath, body, &out)
	return out.Commit.SHA, err
}

// DeleteFile removes one file on a branch as a single commit.
func (c *Client) DeleteFile(ctx context.Context, repo, branch, filePath, message string) (string, error) {
	sha, err := c.fileSHA(ctx, repo, branch, filePath)
	if err != nil {
		return "", err
	}
	var out struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	err = c.do(ctx, http.MethodDelete, "/repos/"+repo+"/contents/"+filePath, map[string]any{"message": message, "sha": sha, "branch": branch}, &out)
	return out.Commit.SHA, err
}

// fileSHA is the blob SHA of a file on a branch, which GitHub asks for to
// replace it.
func (c *Client) fileSHA(ctx context.Context, repo, branch, filePath string) (string, error) {
	var out struct {
		SHA string `json:"sha"`
	}
	err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/contents/"+filePath+"?ref="+url.QueryEscape(branch), nil, &out)
	return out.SHA, err
}

// ---- repositories made by rendimiento (the Mercado's pages) ----

// CreateOrgRepo creates a public repository in an organization, with a
// first commit (a README) so files can be committed on its default branch.
// The App needs the Administration permission on the organization.
func (c *Client) CreateOrgRepo(ctx context.Context, org, name, description string) (*Repo, error) {
	var r Repo
	err := c.do(ctx, http.MethodPost, "/orgs/"+url.PathEscape(org)+"/repos", map[string]any{
		"name": name, "description": description, "auto_init": true,
		"has_issues": false, "has_projects": false, "has_wiki": false,
	}, &r)
	return &r, err
}

// CommitFiles commits files (any content, photos included) and removes
// paths on branch, in a single commit on top of its head, and returns the
// commit's SHA. It fails if the branch moved meanwhile, rather than
// overwrite a commit it has not seen.
func (c *Client) CommitFiles(ctx context.Context, repo, branch, message string, files map[string][]byte, remove []string) (string, error) {
	return c.commitOn(ctx, repo, branch, "", "", message, files, remove)
}

// CommitMerge makes a merge commit on branch: its parents are the branch's
// head, which must still be at head, and other (the default branch's
// head, say); its tree is the branch's with files written and remove
// deleted, the merge already worked out. The branch then points at it.
func (c *Client) CommitMerge(ctx context.Context, repo, branch, head, other, message string, files map[string][]byte, remove []string) (string, error) {
	return c.commitOn(ctx, repo, branch, head, other, message, files, remove)
}

// commitOn commits files and removals on branch's head (which must be
// want, unless want is ""), with other as a second parent when set.
func (c *Client) commitOn(ctx context.Context, repo, branch, want, other, message string, files map[string][]byte, remove []string) (string, error) {
	head, err := c.BranchSHA(ctx, repo, branch)
	if err != nil {
		if want == "" && other == "" && len(files) > 0 && emptyRepo(err) {
			return c.commitFirst(ctx, repo, branch, message, files)
		}
		return "", err
	}
	if want != "" && head != want {
		return "", fmt.Errorf("%w: %s moved to %s while it was being merged", forja.ErrConflict, branch, head)
	}
	var parent struct {
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
	}
	if err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/git/commits/"+head, nil, &parent); err != nil {
		return "", err
	}
	type entry struct {
		Path string  `json:"path"`
		Mode string  `json:"mode"`
		Type string  `json:"type"`
		SHA  *string `json:"sha"` // null deletes the path
	}
	// Each file keeps its mode: a script stays executable (a merge of main
	// into a branch wrote hack/*.sh as 100644, and its steps could not run
	// them). A file new to the branch takes other's mode.
	modes := c.modes(ctx, repo, head)
	var otherModes map[string]string
	if other != "" {
		otherModes = c.modes(ctx, repo, other)
	}
	modeOf := func(p string) string {
		if m := modes[p]; m != "" {
			return m
		}
		if m := otherModes[p]; m != "" {
			return m
		}
		return "100644"
	}
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	entries := make([]entry, 0, len(files)+len(remove))
	for _, p := range paths {
		var blob struct {
			SHA string `json:"sha"`
		}
		if err := c.do(ctx, http.MethodPost, "/repos/"+repo+"/git/blobs", map[string]string{
			"content": base64.StdEncoding.EncodeToString(files[p]), "encoding": "base64",
		}, &blob); err != nil {
			return "", err
		}
		entries = append(entries, entry{Path: p, Mode: modeOf(p), Type: "blob", SHA: &blob.SHA})
	}
	for _, p := range remove {
		if _, ok := files[p]; !ok {
			entries = append(entries, entry{Path: p, Mode: "100644", Type: "blob"})
		}
	}
	var tree struct {
		SHA string `json:"sha"`
	}
	if err := c.do(ctx, http.MethodPost, "/repos/"+repo+"/git/trees", map[string]any{"base_tree": parent.Tree.SHA, "tree": entries}, &tree); err != nil {
		return "", err
	}
	var commit struct {
		SHA string `json:"sha"`
	}
	parents := []string{head}
	if other != "" {
		parents = append(parents, other)
	}
	if err := c.do(ctx, http.MethodPost, "/repos/"+repo+"/git/commits", map[string]any{
		"message": message, "tree": tree.SHA, "parents": parents,
	}, &commit); err != nil {
		return "", err
	}
	if err := c.do(ctx, http.MethodPatch, "/repos/"+repo+"/git/refs/heads/"+branch, map[string]any{"sha": commit.SHA, "force": false}, nil); err != nil {
		return "", err
	}
	return commit.SHA, nil
}

// emptyRepo reports whether err is GitHub saying that the repository has
// no commits yet (409 «Git Repository is empty»): its git data API then
// writes nothing.
func emptyRepo(err error) bool {
	var e *APIError
	return errors.As(err, &e) && e.Status == http.StatusConflict && strings.Contains(strings.ToLower(e.Body), "empty")
}

// commitFirst writes files in a repository with no commits yet (a
// configuration repository created empty, say). Only the contents API
// writes there: its first file makes the first commit and branch; the
// rest go on top of it in a second commit. Right after the first commit
// GitHub may still answer «empty» for a moment: the second waits for it,
// on that very commit, rather than starting over (which made three
// commits, the second with one file alone, on hello-rendimiento-espejo).
func (c *Client) commitFirst(ctx context.Context, repo, branch, message string, files map[string][]byte) (string, error) {
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	first := paths[0]
	for _, p := range paths {
		if p == "README.md" {
			first = p
		}
	}
	var out struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	if err := c.do(ctx, http.MethodPut, "/repos/"+repo+"/contents/"+first, map[string]string{
		"message": message, "content": base64.StdEncoding.EncodeToString(files[first]), "branch": branch,
	}, &out); err != nil {
		return "", err
	}
	rest := make(map[string][]byte, len(files)-1)
	for p, b := range files {
		if p != first {
			rest[p] = b
		}
	}
	if len(rest) == 0 {
		return out.Commit.SHA, nil
	}
	for attempt := 1; ; attempt++ {
		sha, err := c.commitOn(ctx, repo, branch, out.Commit.SHA, "", message, rest, nil)
		if err == nil || !emptyRepo(err) || attempt == firstCommitTries {
			return sha, err
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(firstCommitWait * time.Duration(attempt)):
		}
	}
}

// How long commitFirst waits for GitHub to see its first commit: tries,
// and the wait before the next (longer each time).
var (
	firstCommitTries = 6
	firstCommitWait  = 500 * time.Millisecond
)

// modes are the modes of the files in commit sha's tree, by path
// ("100755" for an executable); empty when GitHub does not say, and
// without the files a truncated (very large) tree leaves out.
func (c *Client) modes(ctx context.Context, repo, sha string) map[string]string {
	var out struct {
		Tree []struct {
			Path string `json:"path"`
			Mode string `json:"mode"`
			Type string `json:"type"`
		} `json:"tree"`
	}
	modes := map[string]string{}
	if err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/git/trees/"+url.PathEscape(sha)+"?recursive=1", nil, &out); err != nil {
		return modes
	}
	for _, e := range out.Tree {
		if e.Type == "blob" && e.Mode != "" {
			modes[e.Path] = e.Mode
		}
	}
	return modes
}

// AddCollaborator invites a GitHub user to a repository with permission
// (pull, triage, push, maintain or admin).
func (c *Client) AddCollaborator(ctx context.Context, repo, login, permission string) error {
	return c.do(ctx, http.MethodPut, "/repos/"+repo+"/collaborators/"+url.PathEscape(login), map[string]string{"permission": permission}, nil)
}

// MaxTarball bounds a repository's downloaded archive.
const MaxTarball = 64 << 20

// Files downloads a repository at ref (one archive, not a call per file)
// and returns its text files by path, leaving out those over maxFile bytes
// and those that are not UTF-8 text.
func (c *Client) Files(ctx context.Context, repo, ref string, maxFile int) (map[string][]byte, error) {
	tok, err := c.app.InstallationToken(ctx, c.installation)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.app.base()+"/repos/"+repo+"/tarball/"+url.PathEscape(ref), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "token "+tok)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := (&http.Client{Timeout: 3 * time.Minute}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, &APIError{Status: resp.StatusCode, Method: http.MethodGet, Path: "/repos/" + repo + "/tarball", Body: string(msg)}
	}
	zr, err := gzip.NewReader(io.LimitReader(resp.Body, MaxTarball))
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return files, nil
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag != tar.TypeReg || h.Size > int64(maxFile) {
			continue
		}
		// The archive puts everything under one folder named after the commit.
		_, name, ok := strings.Cut(h.Name, "/")
		if !ok || name == "" {
			continue
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			return nil, err
		}
		if utf8.Valid(b) && !bytes.ContainsRune(b, 0) {
			files[name] = b
		}
	}
}

// CreateBranch makes branch start at sha. A branch that already exists and
// contains sha is kept (a second try goes on from the first); one that does
// not was made from elsewhere, and is moved to sha.
func (c *Client) CreateBranch(ctx context.Context, repo, branch, sha string) error {
	err := c.do(ctx, http.MethodPost, "/repos/"+repo+"/git/refs", map[string]any{"ref": "refs/heads/" + branch, "sha": sha}, nil)
	var apiErr *APIError
	if !errorsAs(err, &apiErr) || apiErr.Status != http.StatusUnprocessableEntity || !strings.Contains(apiErr.Body, "already exists") {
		return err
	}
	var cmp struct {
		Status string `json:"status"` // ahead or identical: the branch contains sha
	}
	if err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/compare/"+url.PathEscape(sha)+"..."+url.PathEscape(branch)+"?per_page=1", nil, &cmp); err != nil {
		return err
	}
	if cmp.Status == "ahead" || cmp.Status == "identical" {
		return nil
	}
	return c.do(ctx, http.MethodPatch, "/repos/"+repo+"/git/refs/heads/"+branch, map[string]any{"sha": sha, "force": true}, nil)
}
