package platform

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/api/v1alpha1"
	"github.com/rendimiento-ai/rendimiento/internal/gitops"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- Git manda: changes made by hand (encargo 159) ----
//
// In Git manda mode the controller leaves a field someone changed by hand
// as it runs and reports it (status.desvio of the environment's App
// object). The environment's card shows it, with two buttons: Regresar a lo
// de git (the controller takes the field back) and Guardar en git (a pull
// request in the configuration repository with the value that runs, for
// replicas).

// appObject is the App object an environment runs as: the app's own for
// production, <app>-<ambiente> before it.
func appObject(app, ambiente string) string {
	if ambiente == "" || ambiente == spec.Production {
		return app
	}
	return EnvironmentName(app, ambiente)
}

// marcarGit sets spec.git on the app's App objects (production and each
// environment's) to on: in Git manda the controller reports changes made by
// hand instead of putting them back.
func (p *Platform) marcarGit(ctx context.Context, app *store.App, on bool) {
	if p.Kube == nil {
		return
	}
	names := []string{app.Name}
	if amb := p.ambientes(); amb != nil {
		if envs, err := amb.List(ctx, app.Name); err == nil {
			for _, e := range envs {
				names = append(names, EnvironmentName(app.Name, e))
			}
		}
	}
	for _, name := range names {
		var cr v1alpha1.App
		if err := p.Kube.Get(ctx, client.ObjectKey{Name: name}, &cr); err != nil || cr.Spec.Git == on {
			continue
		}
		patch := client.MergeFrom(cr.DeepCopy())
		cr.Spec.Git = on
		if err := p.Kube.Patch(ctx, &cr, patch); err != nil {
			p.Log.Warn("gitmanda: mark an App object", "app", name, "git", on, "err", err)
		}
	}
}

// MarcarGit marks the app's App objects for the mode it is in now (the
// GitOps settings were saved).
func (p *Platform) MarcarGit(ctx context.Context, app *store.App) {
	p.marcarGit(ctx, app, p.gitManda(ctx, app))
}

// Desvios are the fields changed by hand in each of the app's environments
// (production included), by environment. Empty outside Kubernetes.
func (p *Platform) Desvios(ctx context.Context, app *store.App) map[string][]v1alpha1.Desvio {
	out := map[string][]v1alpha1.Desvio{}
	if p.Kube == nil {
		return out
	}
	for _, amb := range app.Spec.EnvironmentNames() {
		var cr v1alpha1.App
		if err := p.Kube.Get(ctx, client.ObjectKey{Name: appObject(app.Name, amb)}, &cr); err == nil && len(cr.Status.Desvio) > 0 {
			out[amb] = cr.Status.Desvio
		}
	}
	return out
}

// ErrSinDesvio: nothing in that environment was changed by hand.
var ErrSinDesvio = errors.New(M("nothing there was changed by hand"))

// Regresar puts back what git says in an environment: the controller takes
// back every field changed by hand there.
func (p *Platform) Regresar(ctx context.Context, app *store.App, ambiente string) error {
	if !p.gitManda(ctx, app) {
		return ErrNotGitManda
	}
	if p.Kube == nil {
		return ErrSinDesvio
	}
	var cr v1alpha1.App
	if err := p.Kube.Get(ctx, client.ObjectKey{Name: appObject(app.Name, ambiente)}, &cr); err != nil {
		if apierrors.IsNotFound(err) {
			return ErrNoEnvironment
		}
		return err
	}
	if len(cr.Status.Desvio) == 0 {
		return ErrSinDesvio
	}
	patch := client.MergeFrom(cr.DeepCopy())
	cr.Spec.Regresar = time.Now().UTC().Format(time.RFC3339Nano)
	if err := p.Kube.Patch(ctx, &cr, patch); err != nil {
		return err
	}
	p.Log.Info("gitmanda: back to git", "app", app.Name, "ambiente", ambiente)
	return nil
}

// ErrNoGuardable: what changed by hand there is not something «Save to git»
// can write (only a service's replicas, for now).
var ErrNoGuardable = errors.New(M("only replicas changed by hand can be saved to git for now; go back to git, or change the file in the repository"))

// GuardarEnGit opens a pull request in the configuration repository that
// keeps what was changed by hand in an environment: each service's replicas
// in production, the environment's replicas before it. It returns the pull
// request's address.
func (p *Platform) GuardarEnGit(ctx context.Context, app *store.App, ambiente, by string) (string, error) {
	g, err := p.Store.AppGitOps(ctx, app.ID)
	if err != nil {
		return "", err
	}
	if !g.Manda() {
		return "", ErrNotGitManda
	}
	if ambiente == "" {
		ambiente = spec.Production
	}
	desv := p.Desvios(ctx, app)[ambiente]
	if len(desv) == 0 {
		return "", ErrSinDesvio
	}
	replicas := map[string]int{}
	for _, d := range desv {
		svc, ok := strings.CutPrefix(d.Objeto, "Deployment/")
		n, err := strconv.Atoi(d.Corre)
		if !ok || d.Campo != ".spec.replicas" || err != nil {
			return "", ErrNoGuardable
		}
		replicas[svc] = n
	}
	cur, err := p.running(ctx, app)
	if err != nil {
		return "", err
	}
	conocidos := app.Spec
	if cur != nil {
		conocidos = cur.Spec
	}
	est, err := gitops.Leer(ctx, p.repos(app), app.InstallationID, *g, app.Name, conocidos)
	if err != nil {
		return "", err
	}
	// The file to change: base/rendimiento.yaml, or in ramas and repos the
	// environment's own place's rendimiento.yaml (encargo 160).
	sitio := gitops.SitioDe(*g, ambiente)
	own := est.SpecDe(ambiente)
	if own == nil {
		return "", errors.New(M("base/rendimiento.yaml cannot be used: fix it in the repository first"))
	}
	base := *own
	var cambios []string
	if ambiente == spec.Production {
		base.Services = append([]spec.Service(nil), base.Services...)
		for i, s := range base.Services {
			if n, ok := replicas[s.Name]; ok {
				cambios = append(cambios, M("%s: %d replicas", s.Name, n))
				base.Services[i].Replicas = n
				delete(replicas, s.Name)
			}
		}
		if len(replicas) > 0 {
			return "", ErrNoGuardable
		}
	} else {
		// An environment runs every service with its own replicas: one
		// number for all of them.
		n := -1
		for _, r := range replicas {
			if n >= 0 && r != n {
				return "", errors.New(M("an environment runs every service with the same replicas, and they were changed by hand to different numbers"))
			}
			n = r
		}
		base.Environments = append([]spec.Environment(nil), base.Environments...)
		found := false
		for i, e := range base.Environments {
			if e.Name == ambiente {
				base.Environments[i].Replicas, found = n, true
			}
		}
		if !found {
			return "", ErrNoEnvironment
		}
		cambios = append(cambios, M("%s: %d replicas", ambiente, n))
	}
	data, err := gitops.BaseGitManda(base)
	if err != nil {
		return "", err
	}
	baseFile := sitio.Base()
	branch := fmt.Sprintf("rendimiento/guardar-%s-%s-%d", app.Name, ambiente, time.Now().Unix())
	title := M("Keep in git what was changed by hand in %s", ambiente)
	body := M("In %s someone changed by hand: %s. Merging this keeps it in git; closing it leaves git as it is, and the change by hand stays reported until someone goes back to git.\n\nOpened from rendimiento by %s.", ambiente, strings.Join(cambios, ", "), by)
	opened, err := p.repos(app).OpenPR(ctx, app.InstallationID, sitio.Repo, sitio.Rama, branch, title, body, map[string]string{baseFile: string(data)})
	if err != nil {
		return "", err
	}
	p.Log.Info("gitmanda: pull request to keep a change by hand", "app", app.Name, "ambiente", ambiente, "pull", opened.Number)
	return opened.HTMLURL, nil
}
