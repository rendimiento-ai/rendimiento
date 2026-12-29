package forja

import (
	"context"
	"errors"
	"regexp"
	"time"
)

// ReservedIntegrationBranch recognizes branches owned by the integration
// worker. Normal branch CI and the ordinary merge path leave them alone.
var integrationBranch = regexp.MustCompile(`^rendimiento-integracion/[0-9]+-[0-9a-f]{16}$`)

func ReservedIntegrationBranch(branch string) bool { return integrationBranch.MatchString(branch) }

// IntegrationMerger is the optional capability to create a Git merge
// candidate from two exact commits on a new temporary branch.
type IntegrationMerger interface {
	CreateIntegrationCandidate(ctx context.Context, installation int64, repo, branch, base, head string) (string, error)
}

// ErrAlreadyIn is a merge with nothing to do: the base has the commit.
var ErrAlreadyIn = errors.New("the base already has this commit")

// ErrMoved is a branch that has a newer commit than the one asked for.
var ErrMoved = errors.New("the branch moved")

// BranchMerger is the optional capability to merge a commit into a branch as
// git would (three-way), and only while the branch is still at head: ErrMoved
// when it is not, ErrConflict when both sides conflict. In both the branch is
// as it was.
type BranchMerger interface {
	MergeInto(ctx context.Context, installation int64, repo, branch, head, other, message string) (string, error)
}

// Counter is the optional capability to say, with where head left base, how
// many commits base has that head does not: how far the default branch moved
// on while a branch waited (Ruta 295).
type Counter interface {
	MergeBaseBehind(ctx context.Context, installation int64, repo, base, head string) (sha string, at time.Time, behind int, err error)
}

// TreeReader is the optional capability to say which tree (the exact files,
// with their modes) a commit has: two commits with the same one hold the
// same files whatever their history. The integration queue needs it to test
// several candidates at once (encargo 184): the commit a merge makes is not
// the candidate that was tested, but has its tree.
type TreeReader interface {
	TreeSHA(ctx context.Context, installation int64, repo, sha string) (string, error)
}
