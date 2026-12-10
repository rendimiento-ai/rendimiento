package platform

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/events"
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// localPublicationApproval is supplied by the trusted caller after a person
// approves publication. Requesting candidate CI is a separate action.
type localPublicationApproval struct {
	By                    string
	RequestID             int64
	Base, Head, Candidate string
}

// publishLocalRelease connects the Git transaction to the normal deployment
// queue. Only a server-controlled repository should be passed here.
func (p *Platform) publishLocalRelease(ctx context.Context, app *store.App, repoDir string, approval localPublicationApproval) (*store.Run, error) {
	if strings.TrimSpace(approval.By) == "" || !fullSHA.MatchString(approval.Candidate) {
		return nil, errors.New("local publication needs a named approval for the candidate")
	}
	item, err := p.Store.NextIntegrationCandidate(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	if item.ID != approval.RequestID || item.Base != approval.Base || item.Head != approval.Head {
		return nil, store.ErrIntegrationNotPublishable
	}
	candidate := approval.Candidate
	raw, err := exec.CommandContext(ctx, "git", "--no-replace-objects", "--git-dir="+repoDir, "show", candidate+":"+spec.FileName).Output()
	if err != nil {
		return nil, fmt.Errorf("read candidate spec for local publication: %w", err)
	}
	sp, err := spec.Parse(raw)
	if err != nil {
		return nil, err
	}
	if err := p.allowedInOrg(ctx, app.OrgID, app.ID, *sp); err != nil {
		return nil, err
	}
	run := &store.Run{AppID: app.ID, SHA: candidate, Branch: app.DefaultBranch, Event: store.IntegrationPublicationEvent, Deploy: true}
	receipt := fmt.Sprintf("refs/rendimiento/publicaciones/%d", item.ID)
	err = p.Store.PublishIntegration(ctx, item.ID, run, item.Base, item.Branch, item.Head, *sp, pipeline.Plan(app.Name, p.Config.Registry, *sp), func() error {
		return publishLocalIntegration(ctx, repoDir, app.DefaultBranch, item.Branch, item.Base, item.Head, candidate, receipt)
	})
	if err != nil {
		return nil, err
	}
	p.despertar()
	p.Hub.Publish(appTopic(app.Name), events.Event{Type: "run", Data: run})
	return run, nil
}
