package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
)

// regla is one of the rules GitHub applies to a branch (its rulesets').
type regla struct {
	Type       string `json:"type"`
	Parameters struct {
		RequiredStatusChecks []struct {
			Context       string `json:"context"`
			IntegrationID int64  `json:"integration_id"`
		} `json:"required_status_checks"`
	} `json:"parameters"`
}

// Proteccion reads the rules of repo's branch that are in force (its
// rulesets'), which the App may read with the permissions it has. A
// branch protected the classic way (Settings › Branches) is not among
// them: that one needs Administration to be read.
func (h *Holder) Proteccion(ctx context.Context, installation int64, repo, branch, check string) (forja.Proteccion, error) {
	a, err := h.Get()
	if err != nil {
		return forja.Proteccion{}, err
	}
	var reglas []regla
	if err := a.Client(installation).do(ctx, http.MethodGet, "/repos/"+repo+"/rules/branches/"+url.PathEscape(branch)+"?per_page=100", nil, &reglas); err != nil {
		if sinReglas(err) {
			return forja.Proteccion{}, forja.ErrSinReglas
		}
		return forja.Proteccion{}, err
	}
	return proteccionDe(reglas, check, a.creds.AppID), nil
}

// sinReglas is GitHub refusing rules for the repository's plan: a private
// repository on the free plan answers 403 «Upgrade to GitHub Pro or make
// this repository public to enable this feature».
func sinReglas(err error) bool {
	var e *APIError
	return errors.As(err, &e) && e.Status == http.StatusForbidden && strings.Contains(e.Body, "Upgrade to GitHub Pro")
}

// proteccionDe is what rules give: the check counts only when it is tied
// to rendimiento's App (appID), so that nothing else can report it.
func proteccionDe(reglas []regla, check string, appID int64) forja.Proteccion {
	var p forja.Proteccion
	for _, r := range reglas {
		switch r.Type {
		case "pull_request":
			p.Pull = true
		case "non_fast_forward":
			p.NoForzar = true
		case "deletion":
			p.NoBorrar = true
		case "required_status_checks":
			for _, c := range r.Parameters.RequiredStatusChecks {
				if c.Context == check && c.IntegrationID == appID {
					p.Check = true
				}
			}
		}
	}
	return p
}

// ReglaJSON is a ruleset for an app's default branch in the form GitHub's
// Settings › Rules › Rulesets › Import takes: a pull request with no
// approvals asked for (merge, squash and rebase allowed), rendimiento's
// check from its App, force-push and deletion blocked, and nobody who may
// skip it. Nothing more: no linear history, no «up to date» requirement.
func ReglaJSON(app, branch string, appID int64) []byte {
	q := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	return []byte(fmt.Sprintf(reglaJSON, q("rendimiento: "+app), q("refs/heads/"+branch), q("rendimiento: "+app), appID))
}

// reglaJSON is ReglaJSON's text: the rule's name, the branch's ref, the
// check's name and the App's id go in it.
const reglaJSON = `{
  "name": %s,
  "target": "branch",
  "enforcement": "active",
  "conditions": {
    "ref_name": {
      "include": [%s],
      "exclude": []
    }
  },
  "bypass_actors": [],
  "rules": [
    {"type": "deletion"},
    {"type": "non_fast_forward"},
    {
      "type": "pull_request",
      "parameters": {
        "required_approving_review_count": 0,
        "dismiss_stale_reviews_on_push": false,
        "require_code_owner_review": false,
        "require_last_push_approval": false,
        "required_review_thread_resolution": false,
        "allowed_merge_methods": ["merge", "squash", "rebase"]
      }
    },
    {
      "type": "required_status_checks",
      "parameters": {
        "strict_required_status_checks_policy": false,
        "do_not_enforce_on_create": false,
        "required_status_checks": [{"context": %s, "integration_id": %d}]
      }
    }
  ]
}
`

// AppID is the GitHub App's id: the integration_id of the checks it
// reports (0 before it is connected).
func (h *Holder) AppID() int64 {
	a, err := h.Get()
	if err != nil {
		return 0
	}
	return a.creds.AppID
}
