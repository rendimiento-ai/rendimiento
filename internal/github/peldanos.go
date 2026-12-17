package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
)

var (
	_ forja.Aprobaciones = (*Holder)(nil)
	_ forja.Permisos     = (*Holder)(nil)
)

// resena is one review of a pull request, as GitHub lists it.
type resena struct {
	State    string `json:"state"`
	CommitID string `json:"commit_id"`
	User     struct {
		Login string `json:"login"`
	} `json:"user"`
}

// Aprobada reports whether the pull request is approved: some reviewer's
// latest review approves it, none asks for changes, and an approval given
// to an older commit counts only when it is for head (a push after the
// approval waits for a new one).
func (h *Holder) Aprobada(ctx context.Context, installation int64, repo string, number int, head string) (bool, error) {
	c, err := h.client(installation)
	if err != nil {
		return false, err
	}
	var rs []resena
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/pulls/%d/reviews?per_page=100", repo, number), nil, &rs); err != nil {
		return false, err
	}
	return aprobada(rs, head), nil
}

// aprobada is Aprobada's rule over the reviews, oldest first.
func aprobada(rs []resena, head string) bool {
	ultima := map[string]resena{}
	for _, r := range rs {
		switch r.State {
		case "APPROVED", "CHANGES_REQUESTED", "DISMISSED":
			ultima[r.User.Login] = r // a comment does not change a reviewer's verdict
		}
	}
	ok := false
	for _, r := range ultima {
		switch {
		case r.State == "CHANGES_REQUESTED":
			return false
		case r.State == "APPROVED" && (head == "" || r.CommitID == head):
			ok = true
		}
	}
	return ok
}

// PuedeIntegrar reports whether login may merge into repo: write access or
// more (maintain and admin read as write and admin here). It needs only
// the metadata permission every installation has.
func (h *Holder) PuedeIntegrar(ctx context.Context, installation int64, repo, login string) (bool, error) {
	c, err := h.client(installation)
	if err != nil {
		return false, err
	}
	var out struct {
		Permission string `json:"permission"`
	}
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/collaborators/%s/permission", repo, url.PathEscape(login)), nil, &out); err != nil {
		var ae *APIError
		if errorsAs(err, &ae) && ae.Status == http.StatusNotFound {
			return false, nil // not a collaborator
		}
		return false, err
	}
	return out.Permission == "admin" || out.Permission == "write", nil
}
