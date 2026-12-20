package github

import (
	"context"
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
	return c.createIntegrationCandidate(ctx, repo, branch, base, head)
}

// createIntegrationCandidate creates a fresh ref and uses GitHub's native
// three-way merge. It never updates an existing branch.
func (c *Client) createIntegrationCandidate(ctx context.Context, repo, branch, base, head string) (string, error) {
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
		"base": branch, "head": head, "commit_message": "Test the integration candidate",
	}, &candidate)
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
