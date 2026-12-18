package platform

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/gitops"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/renovate"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- Renovate en el repo de configuración (encargo 161, GitOps 5/7) ----
//
// With the app's switch on, Renovate also covers its configuration
// repository: rendimiento writes there a renovate.json that has Renovate
// update the third-party images of the first environment's terceros.yaml
// (postgres:17-alpine, a service's nginx). Renovate's pull request changes
// that environment first; once merged, Git manda applies it there, and
// production gets it when the version is promoted. The images rendimiento
// builds are never Renovate's here: they move by promotion. A retention of
// one of those third-party images is written as a rule in this repository.

// ErrRenovateSoloGit: Renovate covers the configuration repository only in
// mode Git manda.
var ErrRenovateSoloGit = errors.New(M("Renovate covers the configuration repository only in mode Git manda: in Espejo a merged change there would not apply"))

// HogarRenovate is where renovate.json lives for the app, and the file and
// branch Renovate's pull requests change.
func HogarRenovate(app *store.App, g store.AppGitOps) gitops.HogarRenovate {
	return gitops.HogarDe(g, gitops.PrimerAmbiente(app.Spec))
}

// RenovateEnGit switches Renovate in the app's configuration repository on
// or off. On, it writes renovate.json (with the rules of the retentions
// that belong there) and the first environment's terceros.yaml, and
// returns the commit ("" when nothing changed). Off leaves renovate.json
// where it is: Renovate stops reading the repository, and a person removes
// the file if they want.
func (p *Platform) RenovateEnGit(ctx context.Context, app *store.App, on bool, by string) (string, error) {
	g, err := p.Store.AppGitOps(ctx, app.ID)
	if err != nil {
		return "", err
	}
	if on && !g.Manda() {
		return "", ErrRenovateSoloGit
	}
	if err := p.Store.SetAppGitOpsRenovate(ctx, app.ID, on, by); err != nil {
		return "", err
	}
	if !on {
		return "", nil
	}
	g.Renovate = true
	return p.escribirRenovateGit(ctx, app, *g)
}

// escribirRenovateGit writes the first environment's terceros.yaml and
// renovate.json in the configuration repository.
func (p *Platform) escribirRenovateGit(ctx context.Context, app *store.App, g store.AppGitOps) (string, error) {
	h := HogarRenovate(app, g)
	repos := p.repos(app)
	sha := ""
	// The first environment's terceros.yaml, as it runs: Renovate's pull
	// requests change it.
	if sp := p.specQueCorre(ctx, app, h.Ambiente); sp != nil {
		if b, err := gitops.ArchivoTerceros(*sp); err != nil {
			return "", err
		} else if b != nil {
			sitio := gitops.SitioDe(g, h.Ambiente)
			if err := p.asegurarRama(ctx, app, g, sitio); err != nil {
				return "", err
			}
			s, err := gitops.Mirror(ctx, repos, app.InstallationID, sitio.Repo, sitio.Rama,
				fmt.Sprintf("%s: imágenes de terceros de %s", app.Name, h.Ambiente), map[string][]byte{sitio.Terceros(h.Ambiente): b})
			if err != nil {
				return "", err
			}
			sha = s
		}
	}
	cfg, err := p.configRenovateGit(ctx, app, g, h)
	if err != nil {
		return sha, err
	}
	s, err := gitops.Mirror(ctx, repos, app.InstallationID, h.Repo, h.Rama,
		fmt.Sprintf("%s: Renovate actualiza las imágenes de terceros de %s", app.Name, h.Ambiente), map[string][]byte{h.RenovatePath(): cfg})
	if err != nil {
		return sha, err
	}
	if s != "" {
		sha = s
	}
	p.Log.Info("gitops: renovate.json written", "app", app.Name, "repo", h.Repo, "rama", h.Rama, "ambiente", h.Ambiente, "commit", sha)
	return sha, nil
}

// configRenovateGit is renovate.json for h with the live retentions of the
// configuration repository's dependencies.
func (p *Platform) configRenovateGit(ctx context.Context, app *store.App, g store.AppGitOps, h gitops.HogarRenovate) ([]byte, error) {
	cfg, err := gitops.ConfigRenovate(app.Name, h)
	if err != nil {
		return nil, err
	}
	holds, err := p.Store.RetencionesDe(ctx, app.ID, false)
	if err != nil {
		return nil, err
	}
	deps := p.dependenciasGit(ctx, app, g)
	var suyas []store.Retencion
	for _, r := range holds {
		if slices.Contains(deps, r.Dependencia) {
			suyas = append(suyas, r)
		}
	}
	return renovate.ConReglas(h.RenovatePath(), cfg, suyas)
}

// dependenciasGit are the third-party images the configuration repository
// holds for Renovate: those of the app's spec and of what its first
// environment runs.
func (p *Platform) dependenciasGit(ctx context.Context, app *store.App, g store.AppGitOps) []string {
	deps := gitops.TercerosDe(app.Spec).Dependencias()
	if sp := p.specQueCorre(ctx, app, HogarRenovate(app, g).Ambiente); sp != nil {
		for _, d := range gitops.TercerosDe(*sp).Dependencias() {
			if !slices.Contains(deps, d) {
				deps = append(deps, d)
			}
		}
	}
	return deps
}

// specQueCorre is the spec the environment amb runs now (production's live
// release, or the environment's newest version); nil before the first.
func (p *Platform) specQueCorre(ctx context.Context, app *store.App, amb string) *spec.Spec {
	if amb == spec.Production {
		rel, err := p.LiveRelease(ctx, app)
		if err != nil {
			return nil
		}
		return &rel.Spec
	}
	latest, err := p.Store.LatestEnvironmentVersions(ctx, app.ID)
	if err != nil || latest[amb] == nil {
		return nil
	}
	return &latest[amb].Spec
}

// tercerosDeGit is sp with the third-party images git has for the
// environment a push deploys to, when Renovate covers the app's
// configuration repository: a push from the app's repository keeps the
// update Renovate's merged pull request made there, instead of writing the
// older image back. It never fails a deploy: a file that cannot be read is
// logged and sp deploys as it is.
func (p *Platform) tercerosDeGit(ctx context.Context, app *store.App, sp spec.Spec) spec.Spec {
	if p.Store == nil {
		return sp
	}
	g, err := p.Store.AppGitOps(ctx, app.ID)
	if err != nil || !g.Manda() || !g.Renovate {
		return sp
	}
	amb := gitops.PrimerAmbiente(sp)
	s := gitops.SitioDe(*g, amb)
	data, err := p.repos(app).FileAt(ctx, app.InstallationID, s.Repo, s.Terceros(amb), s.Rama)
	if forja.IsNotFound(err) {
		return sp
	}
	if err != nil {
		p.Log.Warn("gitops: reading terceros.yaml for a push", "app", app.Name, "ambiente", amb, "err", err)
		return sp
	}
	t, err := gitops.LeerTerceros(data)
	if err != nil {
		p.Log.Warn("gitops: terceros.yaml cannot be used for a push", "app", app.Name, "ambiente", amb, "err", err)
		return sp
	}
	return t.Aplicar(sp)
}

// retencionEnGit says whether a retention of app belongs to its
// configuration repository: Renovate covers it, and the dependency is one
// of its third-party images.
func (p *Platform) retencionEnGit(ctx context.Context, app *store.App, r store.Retencion) (store.AppGitOps, bool) {
	g, err := p.Store.AppGitOps(ctx, app.ID)
	if err != nil || !g.Manda() || !g.Renovate {
		return store.AppGitOps{}, false
	}
	return *g, slices.Contains(p.dependenciasGit(ctx, app, *g), r.Dependencia)
}

// escribirReglasGit opens branch in the configuration repository with its
// renovate.json holding the live retentions of its dependencies. false when
// it would not change.
func (p *Platform) escribirReglasGit(ctx context.Context, app *store.App, g store.AppGitOps, branch, msg string, holds []store.Retencion) (bool, string, error) {
	h := HogarRenovate(app, g)
	repos := p.repos(app)
	deps := p.dependenciasGit(ctx, app, g)
	var suyas []store.Retencion
	for _, r := range holds {
		if slices.Contains(deps, r.Dependencia) {
			suyas = append(suyas, r)
		}
	}
	raw, err := repos.FileAt(ctx, app.InstallationID, h.Repo, h.RenovatePath(), h.Rama)
	switch {
	case forja.IsNotFound(err):
		if raw, err = gitops.ConfigRenovate(app.Name, h); err != nil {
			return false, "", err
		}
	case err != nil:
		return false, "", err
	}
	out, err := renovate.ConReglas(h.RenovatePath(), raw, suyas)
	if err != nil {
		return false, "", err
	}
	link := forja.NewPullURL(app.ForjaOf(), h.Repo, h.Rama, branch)
	if bytes.Equal(bytes.TrimSpace(out), bytes.TrimSpace(raw)) || sameRules(raw, out) {
		return false, link, nil
	}
	base, err := repos.BranchSHA(ctx, app.InstallationID, h.Repo, h.Rama)
	if err != nil {
		return false, "", err
	}
	if err := repos.CreateBranch(ctx, app.InstallationID, h.Repo, branch, base); err != nil {
		return false, "", err
	}
	_, err = repos.CommitFiles(ctx, app.InstallationID, h.Repo, branch, msg, map[string][]byte{h.RenovatePath(): out}, nil)
	return err == nil, link, err
}
