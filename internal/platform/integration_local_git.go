package platform

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// publishLocalIntegration is the Git half of publication for a repository
// owned by the platform. repoDir must come from trusted server configuration.
// The caller must separately check the person's approval and exact CI evidence.
func publishLocalIntegration(ctx context.Context, repoDir, defaultBranch, proposalBranch, base, head, candidate, receipt string) error {
	if !filepath.IsAbs(repoDir) || defaultBranch == proposalBranch ||
		!fullSHA.MatchString(base) || !fullSHA.MatchString(head) || !fullSHA.MatchString(candidate) {
		return errors.New("invalid local integration request")
	}
	git := func(input string, args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"--no-replace-objects", "--git-dir=" + repoDir}, args...)...)
		cmd.Stdin = strings.NewReader(input)
		return cmd.CombinedOutput()
	}
	baseRef, headRef := "refs/heads/"+defaultBranch, "refs/heads/"+proposalBranch
	for _, ref := range []string{baseRef, headRef} {
		if _, err := git("", "check-ref-format", ref); err != nil {
			return errors.New("invalid local integration branch")
		}
	}
	parents, err := git("", "rev-list", "--no-walk", "--parents", candidate)
	if err != nil {
		return fmt.Errorf("read local integration candidate: %w", err)
	}
	if strings.TrimSpace(string(parents)) != candidate+" "+base+" "+head {
		return errors.New("local integration candidate has unexpected parents")
	}

	// Git checks both old values while holding the ref locks. The candidate
	// itself becomes the new tip, with its original tree and commit identity.
	if receipt != "" {
		if _, err := git("", "check-ref-format", receipt); err != nil || !strings.HasPrefix(receipt, "refs/rendimiento/publicaciones/") {
			return errors.New("invalid local integration receipt")
		}
		// A previous call may have committed Git before PostgreSQL committed.
		// The receipt and main must still point to that same candidate to resume.
		check := fmt.Sprintf("start\nverify %s %s\nverify %s %s\nprepare\ncommit\n", receipt, candidate, baseRef, candidate)
		if _, err := git(check, "update-ref", "--stdin"); err == nil {
			return nil
		}
	}
	input := fmt.Sprintf("start\nverify %s %s\nupdate %s %s %s\n", headRef, head, baseRef, candidate, base)
	if receipt != "" {
		input += fmt.Sprintf("create %s %s\n", receipt, candidate)
	}
	input += "prepare\ncommit\n"
	if out, err := git(input, "update-ref", "--stdin"); err != nil {
		return fmt.Errorf("publish local integration: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
