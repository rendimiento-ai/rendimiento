package gitlab

import (
	"context"
	"net/http"
	"net/url"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
)

// glProtegida is a protected branch of a project.
type glProtegida struct {
	PushAccessLevels []struct {
		AccessLevel int `json:"access_level"`
	} `json:"push_access_levels"`
	AllowForcePush bool `json:"allow_force_push"`
}

// Proteccion reads how the project protects branch (encargo 141). On
// GitLab a protected branch cannot be deleted; a change comes only
// through a merge request when nobody («No one», level 0) may push; the
// check is the project's «Pipelines must succeed», which counts
// rendimiento's commit status. GitLab cannot ask for one check by name.
func (f *Forja) Proteccion(ctx context.Context, installation int64, repo, branch, check string) (forja.Proteccion, error) {
	var p forja.Proteccion
	var pb glProtegida
	if err := f.in(ctx, installation, repo, http.MethodGet, "/protected_branches/"+url.PathEscape(branch), nil, &pb); err != nil {
		if forja.IsNotFound(err) {
			return p, nil
		}
		return p, err
	}
	p.NoBorrar, p.NoForzar = true, !pb.AllowForcePush
	p.Pull = len(pb.PushAccessLevels) > 0
	for _, l := range pb.PushAccessLevels {
		if l.AccessLevel != 0 {
			p.Pull = false
		}
	}
	var proj struct {
		Pipelines bool `json:"only_allow_merge_if_pipeline_succeeds"`
	}
	if err := f.in(ctx, installation, repo, http.MethodGet, "", nil, &proj); err != nil {
		return p, err
	}
	p.Check = proj.Pipelines
	return p, nil
}
