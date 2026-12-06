package platform

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/events"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// PrepareIntegrationCandidate creates and enqueues a GitHub candidate for
// the front of an app's queue. Moving the published branch is a separate
// operation; a passing candidate alone never starts a deployment.
func (p *Platform) PrepareIntegrationCandidate(ctx context.Context, app *store.App) (*store.Run, error) {
	repo := p.repos(app)
	merger, ok := repo.(forja.IntegrationMerger)
	if !ok {
		return nil, errors.New("this forge cannot prepare an integration candidate")
	}
	item, err := p.Store.NextIntegrationCandidate(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	pr, err := repo.Pull(ctx, app.InstallationID, app.Repo, item.Pull)
	if err != nil {
		return nil, err
	}
	if pr.State != "open" || pr.Draft || pr.Base.Ref != app.DefaultBranch ||
		pr.Head.Ref != item.Branch || pr.Head.SHA != item.Head || item.Branch == app.DefaultBranch ||
		!strings.EqualFold(pr.Head.Repo.FullName, app.Repo) {
		_, err := p.Store.CloseIntegration(ctx, item.ID, "superseded")
		return nil, errors.Join(errors.New("the approved pull request no longer matches the queue entry"), err)
	}
	base, err := repo.BranchSHA(ctx, app.InstallationID, app.Repo, app.DefaultBranch)
	if err != nil {
		return nil, err
	}
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return nil, err
	}
	branch := fmt.Sprintf("rendimiento-integracion/%d-%x", item.ID, suffix)
	candidate, err := merger.CreateIntegrationCandidate(ctx, app.InstallationID, app.Repo, branch, base, item.Head)
	if err != nil {
		return nil, err
	}
	run, err := p.queuePreparedIntegration(ctx, app, item.ID, branch, base, candidate)
	if err != nil {
		clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer cancel()
		return nil, errors.Join(err, repo.DeleteBranch(clean, app.InstallationID, app.Repo, branch))
	}
	return run, nil
}

func (p *Platform) queuePreparedIntegration(ctx context.Context, app *store.App, id int64, branch, base, candidate string) (*store.Run, error) {
	if branch == app.DefaultBranch || !forja.ReservedIntegrationBranch(branch) || !fullSHA.MatchString(candidate) {
		return nil, errors.New("invalid integration candidate branch")
	}
	raw, err := p.repos(app).FileAt(ctx, app.InstallationID, app.Repo, spec.FileName, candidate)
	if err != nil {
		return nil, err
	}
	sp, err := spec.Parse(raw)
	if err != nil {
		return nil, err
	}
	if err := p.allowedInOrg(ctx, app.OrgID, app.ID, *sp); err != nil {
		return nil, err
	}
	run := &store.Run{AppID: app.ID, SHA: candidate, Branch: branch, Event: store.IntegrationCandidateEvent}
	if err := p.Store.QueueIntegrationCandidate(ctx, id, base, run, pipeline.Plan(app.Name, p.Config.Registry, *sp)); err != nil {
		return nil, err
	}
	p.despertar()
	p.Hub.Publish(appTopic(app.Name), events.Event{Type: "run", Data: run})
	return run, nil
}
