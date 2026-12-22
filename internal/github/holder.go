package github

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"sync/atomic"
	"time"
)

// ErrNotConfigured is returned until the GitHub App has been created in the setup flow.
var ErrNotConfigured = errors.New("GitHub App is not configured yet; finish setup first")

// Holder holds the current GitHub App, which appears at runtime after the
// one-click setup, and adapts it to the per-installation calls the platform makes.
type Holder struct {
	app atomic.Pointer[App]
	// Accounts limits every App it holds (see App.SetAccounts).
	Accounts []string
}

// Set installs the App (at startup, or after the setup flow).
func (h *Holder) Set(a *App) {
	if len(h.Accounts) > 0 {
		a.SetAccounts(h.Accounts)
	}
	h.app.Store(a)
}

// Get returns the App, or ErrNotConfigured before setup.
func (h *Holder) Get() (*App, error) {
	if a := h.app.Load(); a != nil {
		return a, nil
	}
	return nil, ErrNotConfigured
}

// client is an API client for the installation (ErrNotConfigured before
// setup).
func (h *Holder) client(installation int64) (*Client, error) {
	a, err := h.Get()
	if err != nil {
		return nil, err
	}
	return a.Client(installation), nil
}

// FileAt reads one file of repo at ref.
func (h *Holder) FileAt(ctx context.Context, installation int64, repo, path, ref string) ([]byte, error) {
	c, err := h.client(installation)
	if err != nil {
		return nil, err
	}
	return c.FileAt(ctx, repo, path, ref)
}

// RepoFS returns repo's tree at ref as an fs.FS.
func (h *Holder) RepoFS(ctx context.Context, installation int64, repo, ref string) (fs.FS, error) {
	c, err := h.client(installation)
	if err != nil {
		return nil, err
	}
	return c.FS(ctx, repo, ref)
}

// OpenPR commits files to branch and opens (or finds) a pull request into base.
func (h *Holder) OpenPR(ctx context.Context, installation int64, repo, base, branch, title, body string, files map[string]string) (*PullRequest, error) {
	c, err := h.client(installation)
	if err != nil {
		return nil, err
	}
	return c.OpenPR(ctx, repo, base, branch, title, body, files)
}

// CreateCheck starts a check run on a commit.
func (h *Holder) CreateCheck(ctx context.Context, installation int64, repo string, cr CheckRun) (int64, error) {
	c, err := h.client(installation)
	if err != nil {
		return 0, err
	}
	return c.CreateCheckRun(ctx, repo, cr)
}

// UpdateCheck updates a check run. The run is the id's: the name, commit
// and link a check carries for other forjas (GitLab writes a status by
// them) are not sent again.
func (h *Holder) UpdateCheck(ctx context.Context, installation int64, repo string, id int64, cr CheckRun) error {
	c, err := h.client(installation)
	if err != nil {
		return err
	}
	cr.Name, cr.HeadSHA, cr.DetailsURL = "", "", ""
	return c.UpdateCheckRun(ctx, repo, id, cr)
}

// CloneValidity is how long a clone token must still be valid when a step
// gets it: its pod may wait that long to clone (an image to pull, room on
// a node). A cached token with five minutes left made steps that waited
// longer fail with "could not read Username" (runs 1386 and 1390).
const CloneValidity = 40 * time.Minute

// CloneToken returns an installation token for cloning in build pods.
func (h *Holder) CloneToken(ctx context.Context, installation int64) (string, error) {
	a, err := h.Get()
	if err != nil {
		return "", err
	}
	return a.InstallationTokenFor(ctx, installation, CloneValidity)
}

// ChangedFiles lists files that differ between two commits (for change detection).
func (h *Holder) ChangedFiles(ctx context.Context, installation int64, repo, base, head string) ([]string, bool, error) {
	c, err := h.client(installation)
	if err != nil {
		return nil, false, err
	}
	return c.ChangedFiles(ctx, repo, base, head)
}

// BranchSHA resolves a branch to its head commit.
func (h *Holder) BranchSHA(ctx context.Context, installation int64, repo, branch string) (string, error) {
	c, err := h.client(installation)
	if err != nil {
		return "", err
	}
	return c.BranchSHA(ctx, repo, branch)
}

// Branches lists a repo's branches with their head commits.
func (h *Holder) Branches(ctx context.Context, installation int64, repo string) ([]Branch, error) {
	c, err := h.client(installation)
	if err != nil {
		return nil, err
	}
	return c.Branches(ctx, repo)
}

// RecentPullRequests lists a repo's most recently updated pull requests.
func (h *Holder) RecentPullRequests(ctx context.Context, installation int64, repo string) ([]PullInfo, error) {
	c, err := h.client(installation)
	if err != nil {
		return nil, err
	}
	return c.RecentPullRequests(ctx, repo)
}

// OpenPulls lists a repo's open pull requests.
func (h *Holder) OpenPulls(ctx context.Context, installation int64, repo string) ([]PullInfo, error) {
	c, err := h.client(installation)
	if err != nil {
		return nil, err
	}
	return c.OpenPulls(ctx, repo)
}

// Pull is one pull request, with whether it can be merged.
func (h *Holder) Pull(ctx context.Context, installation int64, repo string, number int) (*PullInfo, error) {
	c, err := h.client(installation)
	if err != nil {
		return nil, err
	}
	return c.Pull(ctx, repo, number)
}

// MergePull merges a pull request while its head is still sha.
func (h *Holder) MergePull(ctx context.Context, installation int64, repo string, number int, sha string) error {
	c, err := h.client(installation)
	if err != nil {
		return err
	}
	return c.MergePull(ctx, repo, number, sha)
}

// CreatePull opens a pull request from a branch into base, or finds the
// one already open, and returns its number.
func (h *Holder) CreatePull(ctx context.Context, installation int64, repo, base, branch, title, body string) (int, error) {
	c, err := h.client(installation)
	if err != nil {
		return 0, err
	}
	return c.CreatePull(ctx, repo, base, branch, title, body)
}

// CommitSubject is the first line of a commit's message.
func (h *Holder) CommitSubject(ctx context.Context, installation int64, repo, sha string) (string, error) {
	c, err := h.client(installation)
	if err != nil {
		return "", err
	}
	return c.CommitSubject(ctx, repo, sha)
}

// Comment writes or edits a comment on a pull request (see Client.Comment).
func (h *Holder) Comment(ctx context.Context, installation int64, repo string, number int, id int64, body string) (int64, error) {
	c, err := h.client(installation)
	if err != nil {
		return 0, err
	}
	return c.Comment(ctx, repo, number, id, body)
}

// ClosePull closes a pull request without merging it.
func (h *Holder) ClosePull(ctx context.Context, installation int64, repo string, number int) error {
	c, err := h.client(installation)
	if err != nil {
		return err
	}
	return c.ClosePull(ctx, repo, number)
}

// DeleteBranch deletes a branch; one already gone is not an error.
func (h *Holder) DeleteBranch(ctx context.Context, installation int64, repo, branch string) error {
	c, err := h.client(installation)
	if err != nil {
		return err
	}
	return c.DeleteBranch(ctx, repo, branch)
}

// MergeBase is the best common ancestor of two commits or branches.
func (h *Holder) MergeBase(ctx context.Context, installation int64, repo, base, head string) (string, time.Time, error) {
	c, err := h.client(installation)
	if err != nil {
		return "", time.Time{}, err
	}
	return c.MergeBase(ctx, repo, base, head)
}

// MergeBaseBehind is MergeBase with how many commits base has that head does
// not (forja.Counter).
func (h *Holder) MergeBaseBehind(ctx context.Context, installation int64, repo, base, head string) (string, time.Time, int, error) {
	c, err := h.client(installation)
	if err != nil {
		return "", time.Time{}, 0, err
	}
	return c.MergeBaseBehind(ctx, repo, base, head)
}

// FirstParent returns a commit's first parent.
func (h *Holder) FirstParent(ctx context.Context, installation int64, repo, sha string) (string, error) {
	c, err := h.client(installation)
	if err != nil {
		return "", err
	}
	return c.FirstParent(ctx, repo, sha)
}

// Files downloads a repository at ref and returns its text files by path.
func (h *Holder) Files(ctx context.Context, installation int64, repo, ref string, maxFile int) (map[string][]byte, error) {
	c, err := h.client(installation)
	if err != nil {
		return nil, err
	}
	return c.Files(ctx, repo, ref, maxFile)
}

// CreateBranch makes branch point at sha (fine if it exists).
func (h *Holder) CreateBranch(ctx context.Context, installation int64, repo, branch, sha string) error {
	c, err := h.client(installation)
	if err != nil {
		return err
	}
	return c.CreateBranch(ctx, repo, branch, sha)
}

// CommitFiles commits files and removals on branch in one commit.
func (h *Holder) CommitFiles(ctx context.Context, installation int64, repo, branch, message string, files map[string][]byte, remove []string) (string, error) {
	c, err := h.client(installation)
	if err != nil {
		return "", err
	}
	return c.CommitFiles(ctx, repo, branch, message, files, remove)
}

// ForOwner returns an API client for the installation on an account
// (user or organization), found by the account's login.
func (h *Holder) ForOwner(ctx context.Context, owner string) (*Client, int64, error) {
	app, err := h.Get()
	if err != nil {
		return nil, 0, err
	}
	insts, err := app.Installations(ctx)
	if err != nil {
		return nil, 0, err
	}
	for _, i := range insts {
		if strings.EqualFold(i.Account.Login, owner) {
			return app.Client(i.ID), i.ID, nil
		}
	}
	return nil, 0, fmt.Errorf("the GitHub App is not installed on %s", owner)
}

// CommitMerge makes a merge commit on branch (see Client.CommitMerge).
func (h *Holder) CommitMerge(ctx context.Context, installation int64, repo, branch, head, other, message string, files map[string][]byte, remove []string) (string, error) {
	c, err := h.client(installation)
	if err != nil {
		return "", err
	}
	return c.CommitMerge(ctx, repo, branch, head, other, message, files, remove)
}
