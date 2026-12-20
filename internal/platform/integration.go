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

// advanceIntegrationQueue checks the approved requests against the forge:
// the first one, and the ones tested on top of it when the app's queue
// tests several at once (cola_especula.go, encargo 184). It prepares CI
// evidence; it merges a pull request only for an app that merges by itself
// through its queue, once its candidate passed on top of what the default
// branch still is (cola_integra.go, encargo 118).
func (p *Platform) advanceIntegrationQueue(ctx context.Context, app *store.App) error {
	repo := p.repos(app)
	merger, ok := repo.(forja.IntegrationMerger)
	if !ok {
		return nil
	}
	cleanupErr := p.cleanIntegrationBranches(ctx, app, repo)
	return errors.Join(cleanupErr, p.advanceIntegrationRequest(ctx, app, repo, merger))
}

// rehacer is the base no candidate has: what comes after one that was not
// made again has nothing to stand on.
const rehacer = "?"

func (p *Platform) advanceIntegrationRequest(ctx context.Context, app *store.App, repo forja.Repos, merger forja.IntegrationMerger) error {
	items, err := p.Store.OpenIntegrations(ctx, app.ID)
	if err != nil || len(items) == 0 {
		return err
	}
	cupo := p.cupoIntegracion(app)
	main := ""          // the default branch's commit
	primera := true     // no entry ahead is still open
	sobre := ""         // what the next candidate goes on top of
	hay, corren := 0, 0 // the candidates it would have under it, and how many of them are in CI
	caben := func(item store.IntegrationRequest) bool {
		return hay < cupo && sobre != rehacer && p.especula.pudo(item.ID, sobre) && p.cabenMasCandidatos(corren)
	}
	for _, item := range items {
		if !primera && item.RunID == 0 && !caben(item) {
			continue // it waits its turn
		}
		pr, err := repo.Pull(ctx, app.InstallationID, app.Repo, item.Pull)
		if err != nil {
			return err
		}
		if pr.State != "open" || pr.Draft || pr.Base.Ref != app.DefaultBranch ||
			pr.Head.Ref != item.Branch || pr.Head.SHA != item.Head || item.Branch == app.DefaultBranch ||
			!strings.EqualFold(pr.Head.Repo.FullName, app.Repo) {
			if cupo == 1 && primera {
				return p.Store.RetireIntegrationCandidate(ctx, item, "superseded")
			}
			if err := p.soltarCandidato(ctx, app, item, "superseded"); err != nil {
				return err
			}
			continue // the ones behind it no longer have it under them
		}
		if main == "" {
			if main, err = repo.BranchSHA(ctx, app.InstallationID, app.Repo, app.DefaultBranch); err != nil {
				return err
			}
			sobre = main
		}
		if item.RunID != 0 {
			vale := item.Base == sobre
			if !vale && primera && cupo > 1 {
				// What the default branch has now may be the very files it
				// was tested on: the one ahead of it, merged.
				if vale, err = p.mismosArchivos(ctx, app, item.Base, main); err != nil {
					return err
				}
			}
			if !vale {
				if cupo == 1 && primera {
					return p.Store.RetireIntegrationCandidate(ctx, item, "")
				}
				if err := p.soltarCandidato(ctx, app, item, ""); err != nil {
					return err
				}
				item.RunID, item.Base, item.Candidate = 0, "", ""
				if !primera && !caben(item) {
					sobre = rehacer
					continue
				}
			}
		}
		if item.RunID == 0 {
			candidate, err := p.prepareIntegrationCandidate(ctx, app, repo, merger, item, sobre)
			switch {
			case err == nil && candidate != "":
				sobre, primera = candidate, false
				hay++
				corren++
				continue
			case err == nil:
				return nil // another worker has it
			case !primera:
				// It conflicts with one ahead of it, which may not go in: it
				// is decided when it is the first. The ones behind go on.
				p.Log.Info("integration queue: not tested with the ones ahead", "app", app.Name, "pull", item.Pull, "err", err)
				p.especula.noPudo(item.ID, sobre)
				continue
			case item.Publish && errors.Is(err, forja.ErrConflict):
				// It no longer merges with the default branch, which moved
				// while it waited: it leaves the queue (encargo 118).
				if err := p.integracionFallida(ctx, app, item, nil); err != nil || cupo == 1 {
					return err
				}
				continue
			}
			return err
		}
		run, err := p.Store.GetRun(ctx, item.RunID)
		if err != nil {
			return err
		}
		paso := false
		switch run.Status {
		case store.RunSucceeded:
			if paso, err = p.Store.IntegrationCandidateReady(ctx, item.ID, item.Base, item.Head); err != nil {
				return err
			}
		case store.RunFailed, store.RunCancelled:
		default:
			// Still in CI.
			sobre, primera = item.Candidate, false
			hay++
			corren++
			continue
		}
		switch {
		case paso && primera && item.Publish:
			if item.Base != main && pr.Mergeable == nil {
				return nil // GitHub still works out the merge that just went in
			}
			// One merge each time: the next one waits for the forja to show
			// the default branch with this one in.
			return p.integrarCandidato(ctx, app, repo, item, main)
		case paso:
			sobre, primera = item.Candidate, false
			hay++
		case primera:
			if err := p.integracionFallida(ctx, app, item, run); err != nil || cupo == 1 {
				return err
			}
		default:
			// It failed with others under it, and it may be their doing: it
			// stays until they are in or out. The ones behind go on without it.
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

// prepareIntegrationCandidate merges a request's head on top of base in a
// temporary branch and queues its run. It returns the candidate's commit, or
// "" when another worker gave the request one first.
func (p *Platform) prepareIntegrationCandidate(ctx context.Context, app *store.App, repo forja.Repos, merger forja.IntegrationMerger, item store.IntegrationRequest, base string) (string, error) {
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return "", err
	}
	branch := fmt.Sprintf("rendimiento-integracion/%d-%x", item.ID, suffix)
	candidate, err := merger.CreateIntegrationCandidate(ctx, app.InstallationID, app.Repo, branch, base, item.Head)
	if err != nil {
		return "", err
	}
	_, err = p.queuePreparedIntegration(ctx, app, item.ID, branch, base, candidate)
	if err == nil {
		return candidate, nil
	}
	clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	cleanupErr := repo.DeleteBranch(clean, app.InstallationID, app.Repo, branch)
	if errors.Is(err, store.ErrIntegrationQueueOpen) {
		return "", cleanupErr // another worker already attached a candidate
	}
	return "", errors.Join(err, cleanupErr)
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
