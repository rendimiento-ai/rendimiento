package forja

import (
	"context"
	"regexp"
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

// TreeReader is the optional capability to say which tree (the exact files,
// with their modes) a commit has: two commits with the same one hold the
// same files whatever their history. The integration queue needs it to test
// several candidates at once (encargo 184): the commit a merge makes is not
// the candidate that was tested, but has its tree.
type TreeReader interface {
	TreeSHA(ctx context.Context, installation int64, repo, sha string) (string, error)
}
