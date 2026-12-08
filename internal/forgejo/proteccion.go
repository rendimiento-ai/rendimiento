package forgejo

import (
	"context"
	"net/http"
	"path"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
)

// fjProtegida is one of a repository's branch protection rules.
type fjProtegida struct {
	RuleName          string   `json:"rule_name"`
	BranchName        string   `json:"branch_name"`
	EnablePush        bool     `json:"enable_push"`
	EnableForcePush   bool     `json:"enable_force_push"`
	EnableStatusCheck bool     `json:"enable_status_check"`
	Contexts          []string `json:"status_check_contexts"`
}

// Proteccion reads the protection rule that applies to branch (encargo
// 141). A protected branch cannot be deleted, nor force-pushed unless the
// rule allows it; a change comes only through a pull request when the
// rule allows no push; the check is rendimiento's among the rule's
// status checks (a context may be a pattern).
func (f *Forja) Proteccion(ctx context.Context, installation int64, repo, branch, check string) (forja.Proteccion, error) {
	var p forja.Proteccion
	var list []fjProtegida
	if err := f.in(ctx, installation, repo, http.MethodGet, "/branch_protections", nil, &list); err != nil {
		return p, err
	}
	for _, r := range list {
		name := r.RuleName
		if name == "" {
			name = r.BranchName
		}
		if ok, _ := path.Match(name, branch); !ok {
			continue
		}
		p.NoBorrar, p.NoForzar, p.Pull = true, !r.EnableForcePush, !r.EnablePush
		if r.EnableStatusCheck {
			for _, c := range r.Contexts {
				if ok, _ := path.Match(c, check); ok || c == check {
					p.Check = true
				}
			}
		}
		break
	}
	return p, nil
}
