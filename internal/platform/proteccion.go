package platform

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/github"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- the default branch's protection (encargo 141) ----
//
// /git/ refuses agents' pushes to an app's default branch (encargo 115),
// but only the forja's rule stops what does not go through rendimiento.
// rendimiento looks at that rule when the app is made, once a day and when
// a person asks, and says what is missing. It never makes or changes it:
// that needs a permission (GitHub's Administration: write) that could also
// take it away, and a platform that can take the protection away does not
// protect.

// ErrProteccionSinForja is an app whose forja cannot say how a branch is
// protected (or an app with no forja).
var ErrProteccionSinForja = errors.New("this app's forja cannot say how its branch is protected")

// ProteccionCada is how often every app's branch is looked at.
const ProteccionCada = 24 * time.Hour

// CheckName is the name of rendimiento's check for an app.
func CheckName(app *store.App) string { return "rendimiento: " + app.Name }

// RevisarProteccion looks at how the app's default branch is protected and
// keeps it. A look that fails keeps why, and the look before it.
func (p *Platform) RevisarProteccion(ctx context.Context, app *store.App) (*store.Proteccion, error) {
	f, ok := p.repos(app).(forja.Protecciones)
	if !ok || app.InstallationID == 0 {
		return nil, ErrProteccionSinForja
	}
	branch := app.DefaultBranch
	if branch == "" {
		branch = "main"
	}
	got, err := f.Proteccion(ctx, app.InstallationID, app.Repo, branch, CheckName(app))
	if errors.Is(err, forja.ErrSinReglas) {
		if e := p.Store.ProteccionSinReglas(ctx, app.ID); e != nil {
			return nil, e
		}
		return p.Store.Proteccion(ctx, app.ID)
	}
	if err != nil {
		if e := p.Store.ProteccionFallo(ctx, app.ID, forja.Says(err)); e != nil {
			return nil, e
		}
		return p.Store.Proteccion(ctx, app.ID)
	}
	if err := p.Store.GuardarProteccion(ctx, store.Proteccion{AppID: app.ID, Pull: got.Pull, Check: got.Check, NoForzar: got.NoForzar, NoBorrar: got.NoBorrar}); err != nil {
		return nil, err
	}
	return p.Store.Proteccion(ctx, app.ID)
}

// ProteccionLoop looks at every app's branch a minute after it starts and
// then once a day, until ctx ends (the control service runs it).
func (p *Platform) ProteccionLoop(ctx context.Context) {
	t := time.NewTimer(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		p.revisarTodas(ctx)
		t.Reset(ProteccionCada)
	}
}

func (p *Platform) revisarTodas(ctx context.Context) {
	apps, err := p.Store.ListApps(ctx)
	if err != nil {
		p.Log.Warn("protection: listing the apps", "err", err)
		return
	}
	for _, app := range apps {
		if ctx.Err() != nil {
			return
		}
		if _, err := p.RevisarProteccion(ctx, app); err != nil && !errors.Is(err, ErrProteccionSinForja) {
			p.Log.Warn("protection: looking at an app's branch", "app", app.Name, "err", err)
		}
	}
}

// ReglaProteccion is the rule to import in the forja for the app's branch:
// GitHub's ruleset, the only forja that imports one (ok false on the
// others).
func (p *Platform) ReglaProteccion(app *store.App) (string, []byte, bool) {
	if app.ForjaOf() != store.ForjaGitHub {
		return "", nil, false
	}
	g, ok := p.Forja.(interface {
		AppID() int64
	})
	if !ok || g.AppID() == 0 {
		return "", nil, false
	}
	branch := app.DefaultBranch
	if branch == "" {
		branch = "main"
	}
	return app.Name + "-" + strings.ReplaceAll(branch, "/", "-") + ".json", github.ReglaJSON(app.Name, branch, g.AppID()), true
}
