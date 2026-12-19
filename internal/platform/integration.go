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

// advanceIntegrationQueue checks the first approved request against the forge.
// It prepares CI evidence; it merges the pull request only for an app that
// merges by itself through its queue, once the candidate passed on top of
// the default branch it still is (cola_integra.go, encargo 118).
func (p *Platform) advanceIntegrationQueue(ctx context.Context, app *store.App) error {
	repo := p.repos(app)
	merger, ok := repo.(forja.IntegrationMerger)
	if !ok {
		return nil
	}
	cleanupErr := p.cleanIntegrationBranches(ctx, app, repo)
	return errors.Join(cleanupErr, p.advanceIntegrationRequest(ctx, app, repo, merger))
}

func (p *Platform) advanceIntegrationRequest(ctx context.Context, app *store.App, repo forja.Repos, merger forja.IntegrationMerger) error {
	item, err := p.Store.NextIntegrationCandidate(ctx, app.ID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	pr, err := repo.Pull(ctx, app.InstallationID, app.Repo, item.Pull)
	if err != nil {
		return err
	}
	if pr.State != "open" || pr.Draft || pr.Base.Ref != app.DefaultBranch ||
		pr.Head.Ref != item.Branch || pr.Head.SHA != item.Head || item.Branch == app.DefaultBranch ||
		!strings.EqualFold(pr.Head.Repo.FullName, app.Repo) {
		return p.Store.RetireIntegrationCandidate(ctx, item, "superseded")
	}
	base, err := repo.BranchSHA(ctx, app.InstallationID, app.Repo, app.DefaultBranch)
	if err != nil {
		return err
	}
	if item.RunID == 0 {
		err := p.prepareIntegrationCandidate(ctx, app, repo, merger, item, base)
		if item.Publish && errors.Is(err, forja.ErrConflict) {
			// It no longer merges with the default branch, which moved
			// while it waited: it leaves the queue (encargo 118).
			return p.integracionFallida(ctx, app, item, nil)
		}
		return err
	}
	if item.Base != base {
		return p.Store.RetireIntegrationCandidate(ctx, item, "")
	}
	run, err := p.Store.GetRun(ctx, item.RunID)
	if err != nil {
		return err
	}
	switch run.Status {
	case store.RunFailed, store.RunCancelled:
		return p.integracionFallida(ctx, app, item, run)
	case store.RunSucceeded:
		ready, err := p.Store.IntegrationCandidateReady(ctx, item.ID, base, item.Head)
		if err != nil {
			return err
		}
		if !ready {
			return p.integracionFallida(ctx, app, item, run)
		}
		if item.Publish {
			return p.integrarCandidato(ctx, app, repo, item)
		}
	}
	return nil
}

func (p *Platform) cleanIntegrationBranches(ctx context.Context, app *store.App, repo forja.Repos) error {
	refs, err := p.Store.RetiredIntegrationBranches(ctx, app.ID)
	if err != nil {
		return err
	}
	var failures error
	for _, ref := range refs {
		if ref.Branch == app.DefaultBranch || !forja.ReservedIntegrationBranch(ref.Branch) {
			failures = errors.Join(failures, fmt.Errorf("invalid integration scratch branch for run %d", ref.RunID))
			continue
		}
		sha, err := repo.BranchSHA(ctx, app.InstallationID, app.Repo, ref.Branch)
		switch {
		case err == nil && sha == ref.SHA:
			err = repo.DeleteBranch(ctx, app.InstallationID, app.Repo, ref.Branch)
		case forja.IsNotFound(err):
			err = nil
		case err == nil:
			err = fmt.Errorf("integration scratch branch changed for run %d", ref.RunID)
		}
		if err == nil {
			err = p.Store.ForgetIntegrationBranch(ctx, ref.RunID)
		}
		failures = errors.Join(failures, err)
	}
	return failures
}

func (p *Platform) prepareIntegrationCandidate(ctx context.Context, app *store.App, repo forja.Repos, merger forja.IntegrationMerger, item store.IntegrationRequest, base string) error {
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return err
	}
	branch := fmt.Sprintf("rendimiento-integracion/%d-%x", item.ID, suffix)
	candidate, err := merger.CreateIntegrationCandidate(ctx, app.InstallationID, app.Repo, branch, base, item.Head)
	if err != nil {
		return err
	}
	_, err = p.queuePreparedIntegration(ctx, app, item.ID, branch, base, candidate)
	if err == nil {
		return nil
	}
	clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	cleanupErr := repo.DeleteBranch(clean, app.InstallationID, app.Repo, branch)
	if errors.Is(err, store.ErrIntegrationQueueOpen) {
		return cleanupErr // another worker already attached a candidate
	}
	return errors.Join(err, cleanupErr)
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
