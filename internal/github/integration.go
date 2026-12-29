package github

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
)

var integrationSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

func (h *Holder) CreateIntegrationCandidate(ctx context.Context, installation int64, repo, branch, base, head string) (string, error) {
	c, err := h.client(installation)
	if err != nil {
		return "", err
	}
	return c.createIntegrationCandidate(ctx, repo, branch, base, head, "Test the integration candidate")
}

// MergeInto merges other into a branch that is at head (forja.BranchMerger).
func (h *Holder) MergeInto(ctx context.Context, installation int64, repo, branch, head, other, message string) (string, error) {
	c, err := h.client(installation)
	if err != nil {
		return "", err
	}
	return c.mergeInto(ctx, repo, branch, head, other, message)
}

// mergeInto makes the merge on a temporary branch that starts at head, then
// moves the branch forward to it without force: GitHub refuses when the
// branch has a commit the merge does not.
func (c *Client) mergeInto(ctx context.Context, repo, branch, head, other, message string) (string, error) {
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return "", err
	}
	side := fmt.Sprintf("rendimiento-integracion/0-%x", suffix)
	sha, err := c.createIntegrationCandidate(ctx, repo, side, head, other, message)
	if err != nil {
		return "", err
	}
	err = c.do(ctx, http.MethodPatch, "/repos/"+repo+"/git/refs/heads/"+branch, map[string]any{"sha": sha, "force": false}, nil)
	if err != nil {
		if now, e := c.BranchSHA(ctx, repo, branch); e == nil && now != head {
			err = fmt.Errorf("%w: %s is at %s", forja.ErrMoved, branch, now)
		}
	}
	clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	cleanup := c.DeleteBranch(clean, repo, side)
	if err != nil {
		return "", errors.Join(err, cleanup)
	}
	return sha, nil // a temporary branch left behind changes nothing of the merge
}

// createIntegrationCandidate creates a fresh ref and uses GitHub's native
// three-way merge. It never updates an existing branch.
func (c *Client) createIntegrationCandidate(ctx context.Context, repo, branch, base, head, message string) (string, error) {
	if !forja.ReservedIntegrationBranch(branch) || !integrationSHA.MatchString(base) || !integrationSHA.MatchString(head) || base == head {
		return "", errors.New("invalid integration candidate refs")
	}
	path := "/repos/" + repo
	if err := c.do(ctx, http.MethodPost, path+"/git/refs", map[string]string{"ref": "refs/heads/" + branch, "sha": base}, nil); err != nil {
		return "", err
	}
	var candidate struct {
		SHA     string
		Parents []struct{ SHA string }
	}
	err := c.do(ctx, http.MethodPost, path+"/merges", map[string]string{
		"base": branch, "head": head, "commit_message": message,
	}, &candidate)
	if err == nil && candidate.SHA == "" {
		err = forja.ErrAlreadyIn // GitHub answers 204, with no commit
	}
	if err == nil && (!integrationSHA.MatchString(candidate.SHA) || candidate.SHA == base || candidate.SHA == head ||
		len(candidate.Parents) != 2 || candidate.Parents[0].SHA != base || candidate.Parents[1].SHA != head) {
		err = errors.New("GitHub did not return a merge of the two expected commits")
	}
	if err != nil {
		clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer cancel()
		if cleanupErr := c.DeleteBranch(clean, repo, branch); cleanupErr != nil {
			err = errors.Join(err, fmt.Errorf("delete temporary candidate branch: %w", cleanupErr))
		}
		return "", err
	}
	return candidate.SHA, nil
}

// TreeSHA is the tree of a commit (forja.TreeReader).
func (h *Holder) TreeSHA(ctx context.Context, installation int64, repo, sha string) (string, error) {
	c, err := h.client(installation)
	if err != nil {
		return "", err
	}
	return c.treeSHA(ctx, repo, sha)
}

func (c *Client) treeSHA(ctx context.Context, repo, sha string) (string, error) {
	if !integrationSHA.MatchString(sha) {
		return "", errors.New("invalid commit")
	}
	var commit struct {
		Tree struct{ SHA string }
	}
	if err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/git/commits/"+sha, nil, &commit); err != nil {
		return "", err
	}
	if !integrationSHA.MatchString(commit.Tree.SHA) {
		return "", errors.New("GitHub did not say the tree of the commit")
	}
	return commit.Tree.SHA, nil
}
