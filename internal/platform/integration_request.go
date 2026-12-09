package platform

import (
	"context"
	"errors"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// RequestIntegrationTest records approval to test an exact commit from an
// existing pull request. It does not grant approval to publish it.
func (p *Platform) RequestIntegrationTest(ctx context.Context, runID int64, who string) (store.IntegrationStatus, error) {
	run, err := p.Store.GetRun(ctx, runID)
	if err != nil {
		return store.IntegrationStatus{}, err
	}
	app, err := p.Store.GetAppByID(ctx, run.AppID)
	if err != nil {
		return store.IntegrationStatus{}, err
	}
	repo := p.repos(app)
	if _, ok := repo.(forja.IntegrationMerger); !ok || app.AutoMerge ||
		run.Deploy || run.Status != store.RunSucceeded || run.Branch == app.DefaultBranch ||
		forja.ReservedIntegrationBranch(run.Branch) || !fullSHA.MatchString(run.SHA) {
		return store.IntegrationStatus{}, &NotApprovable{Why: M("integration tests require a passing branch run in an app that merges manually on GitHub")}
	}
	pulls, err := repo.OpenPulls(ctx, app.InstallationID, app.Repo)
	if err != nil {
		return store.IntegrationStatus{}, err
	}
	for _, pr := range pulls {
		if pr.State != "open" || pr.Draft || pr.Base.Ref != app.DefaultBranch || pr.Head.Ref != run.Branch ||
			pr.Head.SHA != run.SHA || !strings.EqualFold(pr.Head.Repo.FullName, app.Repo) {
			continue
		}
		_, err := p.Store.QueueIntegration(ctx, app.ID, int64(pr.Number), run.Branch, run.SHA, who)
		var existing store.IntegrationStatus
		if errors.Is(err, store.ErrIntegrationQueueOpen) {
			existing, err = p.Store.IntegrationStatusForRun(ctx, run.ID)
			if err != nil {
				return existing, err
			}
			if existing.ID == 0 || existing.State == "superseded" || existing.State == "failed" {
				return existing, &NotApprovable{Why: M("this pull request already has an integration request for another commit")}
			}
			return existing, nil
		}
		if err != nil {
			return existing, err
		}
		return p.Store.IntegrationStatusForRun(ctx, run.ID)
	}
	return store.IntegrationStatus{}, &NotApprovable{Why: M("open a ready pull request from this exact commit into the default branch first")}
}
