package platform

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/events"
	"github.com/rendimiento-ai/rendimiento/internal/gitops"
	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// gitopsMu keeps an app's writes to its configuration repository one at a
// time; MirrorRelease skips a version older than the one already written.
var gitopsMu sync.Map // app id -> *sync.Mutex

func gitopsLock(appID int64) *sync.Mutex {
	m, _ := gitopsMu.LoadOrStore(appID, &sync.Mutex{})
	return m.(*sync.Mutex)
}

// ErrNoLiveRelease: the app has no version running to write.
var ErrNoLiveRelease = errors.New(i18n.M("the app has no version running yet"))

// live reports whether a release with this verification is the one running:
// it passed, it was not checked (a rollback is one), or it failed and was
// kept because there was nothing to go back to.
func live(status string) bool {
	return status == store.VerifyPassed || status == store.VerifySkipped || status == store.VerifyFailedKept
}

// mirrorRelease writes a version that is now running to the app's
// configuration repository, when the app keeps one in Espejo mode
// (encargo 157). It runs on its own: a deploy never waits for git nor
// fails because of it, and a failed write is kept for the app's page.
func (p *Platform) mirrorRelease(app *store.App, rel *store.Release) {
	if p.Store == nil || !live(rel.VerifyStatus) {
		return
	}
	a, r := *app, *rel
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if p.gitManda(ctx, &a) {
			return // Git manda wrote it before it ran (escribirAntes)
		}
		if _, err := p.MirrorRelease(ctx, &a, &r); err != nil && !errors.Is(err, errGitOpsOff) {
			p.Log.Warn("gitops: write a version", "app", a.Name, "release", r.Number, "err", err)
		}
	}()
}

var errGitOpsOff = errors.New(i18n.M("the app keeps no configuration repository: choose Espejo and a repository first"))

// MirrorRelease writes rel to the app's configuration repository and keeps
// how it went. It returns the commit ("" when the files were already the
// same).
func (p *Platform) MirrorRelease(ctx context.Context, app *store.App, rel *store.Release) (string, error) {
	g, err := p.Store.AppGitOps(ctx, app.ID)
	if err != nil {
		return "", err
	}
	if !g.On() {
		return "", errGitOpsOff
	}
	mu := gitopsLock(app.ID)
	mu.Lock()
	defer mu.Unlock()
	// The lock does not keep order: a newer version may have been written
	// while this one waited. Then the repository already has the right one.
	if now, err := p.Store.AppGitOps(ctx, app.ID); err == nil {
		g = now
		if !g.On() {
			return "", errGitOpsOff
		}
		if g.LastRelease != nil && *g.LastRelease > rel.Number {
			return "", nil
		}
	}

	sha, werr := p.writeGitOps(ctx, app, rel, g)
	msg := ""
	if werr != nil {
		msg = werr.Error()
	}
	if err := p.Store.RecordGitOpsWrite(ctx, app.ID, rel.Number, sha, msg); err != nil {
		p.Log.Warn("gitops: keep a write", "app", app.Name, "err", err)
	}
	if werr == nil {
		p.Log.Info("gitops: version written", "app", app.Name, "release", rel.Number, "repo", g.Repo, "commit", sha)
	}
	if p.Hub != nil {
		if now, err := p.Store.AppGitOps(ctx, app.ID); err == nil {
			p.Hub.Publish(appTopic(app.Name), events.Event{Type: "gitops", Data: now})
		}
	}
	return sha, werr
}

func (p *Platform) writeGitOps(ctx context.Context, app *store.App, rel *store.Release, g *store.AppGitOps) (string, error) {
	d := gitops.Destino{Tipo: p.Target().Nombre()}
	if d.Tipo == "kubernetes" {
		d.Namespace = app.Name
	}
	// Production's place: the folder in carpetas, its own branch or
	// repository in the other forms (encargo 160).
	sitio := gitops.SitioDe(*g, spec.Production)
	files, err := gitops.FilesEn(app.Name, rel, d, sitio)
	if err != nil {
		return "", err
	}
	if g.Manda() {
		files = gitops.GitManda(files)
		if ctx.Value(desdeGitKey{}) != nil {
			// A version git asked for: git's base/rendimiento.yaml stays as
			// the person wrote it, and its settings follow as their own change.
			delete(files, sitio.Base())
			delete(files, "base/rendimiento.yaml")
		}
	}
	return gitops.Mirror(ctx, p.repos(app), app.InstallationID, sitio.Repo, sitio.Rama, gitops.Message(app.Name, rel), files)
}

// LiveRelease is the version the app runs: its newest release that passed
// its verification, was not checked, or was kept though it failed.
func (p *Platform) LiveRelease(ctx context.Context, app *store.App) (*store.Release, error) {
	rels, err := p.Store.ListReleases(ctx, app.ID, 50)
	if err != nil {
		return nil, err
	}
	for _, r := range rels {
		if live(r.VerifyStatus) {
			return r, nil
		}
	}
	return nil, ErrNoLiveRelease
}

// ExportGitOps writes the version the app runs now («Write to git now»):
// the first write after turning Espejo on, or again after a failed one.
func (p *Platform) ExportGitOps(ctx context.Context, app *store.App) (string, error) {
	rel, err := p.LiveRelease(ctx, app)
	if err != nil {
		return "", err
	}
	sha, err := p.MirrorRelease(ctx, app, rel)
	if errors.Is(err, errGitOpsOff) {
		return "", ErrGitOpsOff
	}
	return sha, err
}

// ErrGitOpsOff: the app keeps no configuration repository (mode Apagado,
// or no repository).
var ErrGitOpsOff = errGitOpsOff
