package bitbucket

import (
	"context"
	"path"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
)

// bbRestriccion is one of a repository's branch restrictions.
type bbRestriccion struct {
	Kind      string `json:"kind"`
	MatchKind string `json:"branch_match_kind"`
	Pattern   string `json:"pattern"`
	Users     []any  `json:"users"`
	Groups    []any  `json:"groups"`
}

// Proteccion reads the branch restrictions that apply to branch (encargo
// 141): «push» with nobody allowed (a change comes only through a pull
// request), «force», «delete», and «require_passing_builds_to_merge»,
// which counts rendimiento's build status. Bitbucket cannot ask for one
// check by name. A restriction on a branch type of the branching model is
// not read.
func (f *Forja) Proteccion(ctx context.Context, installation int64, repo, branch, check string) (forja.Proteccion, error) {
	var p forja.Proteccion
	list, _, err := listIn[bbRestriccion](ctx, f, installation, repo, "/branch-restrictions?pagelen=100", 3)
	if err != nil {
		return p, err
	}
	for _, r := range list {
		if r.MatchKind != "glob" {
			continue
		}
		if ok, _ := path.Match(r.Pattern, branch); !ok {
			continue
		}
		switch r.Kind {
		case "push":
			if len(r.Users) == 0 && len(r.Groups) == 0 {
				p.Pull = true
			}
		case "force":
			p.NoForzar = true
		case "delete":
			p.NoBorrar = true
		case "require_passing_builds_to_merge":
			p.Check = true
		}
	}
	return p, nil
}
