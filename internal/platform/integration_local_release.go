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

// CanApproveInternalPublication reports whether the operator configured this
// app for the pilot. The API independently checks the person's app role.
func (p *Platform) CanApproveInternalPublication(app *store.App) bool {
	return !app.AutoMerge && p.Config.InternalGitRepositories[app.ID] != "" && p.Config.InternalGitOrigins[app.ID] != ""
}

// ApproveInternalPublication pins the human action to the candidate displayed
// on the source run page. A replaced candidate requires another approval.
func (p *Platform) ApproveInternalPublication(ctx context.Context, app *store.App, source *store.Run, candidateID int64, person string) (*store.Run, error) {
	if source.AppID != app.ID || source.Deploy || !p.CanApproveInternalPublication(app) {
		return nil, store.ErrIntegrationNotPublishable
	}
	item, err := p.Store.NextIntegrationCandidate(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	if item.RunID != candidateID || item.Branch != source.Branch || item.Head != source.SHA {
		return nil, store.ErrIntegrationNotPublishable
	}
	sha, err := p.Store.IntegrationCandidateSHA(ctx, item.ID, item.Base, item.Head)
	if err != nil {
		return nil, err
	}
	if sha == "" {
		return nil, store.ErrIntegrationNotPublishable
	}
	repo := p.Config.InternalGitRepositories[app.ID]
	bare, err := exec.CommandContext(ctx, "git", "--git-dir="+repo, "rev-parse", "--is-bare-repository").Output()
	if err != nil || strings.TrimSpace(string(bare)) != "true" {
		return nil, errors.New("configured internal Git repository is not accessible as a bare repository")
	}
	return p.publishLocalRelease(ctx, app, repo, localPublicationApproval{
		By: person, RequestID: item.ID, CandidateID: candidateID, Base: item.Base, Head: item.Head, Candidate: sha,
	})
}

// localPublicationApproval is supplied by the trusted caller after a person
// approves publication. Requesting candidate CI is a separate action.
type localPublicationApproval struct {
	By                     string
	RequestID, CandidateID int64
	Base, Head, Candidate  string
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
	if item.ID != approval.RequestID || item.RunID != approval.CandidateID || item.Base != approval.Base || item.Head != approval.Head {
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
	run := &store.Run{AppID: app.ID, SHA: candidate, Branch: app.DefaultBranch, Event: store.IntegrationPublicationEvent, Deploy: true, ApprovedBy: approval.By}
	receipt := fmt.Sprintf("refs/rendimiento/publicaciones/%d", item.ID)
	err = p.Store.PublishIntegration(ctx, item.ID, approval.CandidateID, run, item.Base, item.Branch, item.Head, *sp, pipeline.Plan(app.Name, p.Config.Registry, *sp), func() error {
		return publishLocalIntegration(ctx, repoDir, app.DefaultBranch, item.Branch, item.Base, item.Head, candidate, receipt)
	})
	if err != nil {
		return nil, err
	}
	p.despertar()
	p.Hub.Publish(appTopic(app.Name), events.Event{Type: "run", Data: run})
	return run, nil
}
