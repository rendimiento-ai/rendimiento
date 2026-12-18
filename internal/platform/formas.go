package platform

// Other forms of the configuration repository (encargo 160, GitOps 4/7):
// promoting by a pull request in any form, what merging one branch into
// another takes along in the form ramas, and the pull requests that write
// the files in a new form when the app changes to it.

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/gitops"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Errors of promoting by a pull request and of the drift between branches.
var (
	ErrSoloGitManda   = errors.New(M("promoting by a pull request is for an app in Git manda: in Espejo rendimiento promotes it"))
	ErrPrimerAmbiente = errors.New(M("the first environment has none before it to promote from"))
	ErrNoRamas        = errors.New(M("the drift between branches is for an app with a branch per environment"))
)

// destinoDe is where the environment amb of app runs, as destino.yaml says.
func (p *Platform) destinoDe(app *store.App, amb string) gitops.Destino {
	d := gitops.Destino{Tipo: p.Target().Nombre()}
	if d.Tipo == "kubernetes" {
		d.Namespace = app.Name
		if amb != spec.Production {
			d.Namespace = EnvironmentName(app.Name, amb)
		}
	}
	return d
}

// ambientesDe are the app's environments, production last, as the spec
// that runs declares them.
func (p *Platform) ambientesDe(ctx context.Context, app *store.App) []string {
	sp := app.Spec
	if cur, err := p.running(ctx, app); err == nil && cur != nil {
		sp = cur.Spec
	}
	return sp.EnvironmentNames()
}

// PromoverEnGit opens the pull request that promotes to the environment a
// the version of the one before it, in the app's form (encargo 160).
// Merging it is what promotes: Git manda reads it.
func (p *Platform) PromoverEnGit(ctx context.Context, app *store.App, a, by string) (*gitops.Solicitud, error) {
	g, err := p.Store.AppGitOps(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	if !g.Manda() {
		return nil, ErrSoloGitManda
	}
	names := p.ambientesDe(ctx, app)
	de := ""
	for i, n := range names {
		if n == a {
			if i == 0 {
				return nil, ErrPrimerAmbiente
			}
			de = names[i-1]
		}
	}
	if de == "" {
		return nil, ErrNoEnvironment
	}
	title := M("Promote %s from %s to %s", app.Name, de, a)
	body := M("Merging this promotes to %s the version %s has in git: Git manda reads it and deploys it. Closing it changes nothing.\n\nOpened from rendimiento by %s.", a, de, by)
	if gitops.FormaDe(*g) == store.FormaRamas {
		body = M("Merging this brings to %s everything %s's branch has: its version, and also every other line the branches differ in. Check the lines rendimiento shows on the app's page before you merge.\n\nOpened from rendimiento by %s.", a, de, by)
	}
	s, err := gitops.Promover(ctx, p.repos(app), app.InstallationID, *g, app.ForjaOf(), app.Name, de, a, title, body, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	p.Log.Info("gitops: pull request to promote", "app", app.Name, "de", de, "a", a, "repo", s.Repo, "pull", s.Numero, "by", by)
	return s, nil
}

// DesvioRamas is, for an app with a branch per environment, what merging
// each environment's branch into the next one's would take along besides
// version.yaml (encargo 160). A pair whose branch does not exist yet is
// left out.
func (p *Platform) DesvioRamas(ctx context.Context, app *store.App) ([]*gitops.DesvioRama, error) {
	g, err := p.Store.AppGitOps(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	if !g.On() || gitops.FormaDe(*g) != store.FormaRamas {
		return nil, ErrNoRamas
	}
	names := p.ambientesDe(ctx, app)
	out := []*gitops.DesvioRama{}
	for i := 1; i < len(names); i++ {
		d, err := gitops.DesvioRamas(ctx, p.repos(app), app.InstallationID, *g, names[i-1], names[i])
		if forja.IsNotFound(err) || errors.Is(err, forja.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// CambiarForma opens, when an app writing to git changes its form or where
// its environments live, one pull request per place with the files of the
// version each environment runs, in the new form (encargo 160). Nothing is
// removed from the old places: the team deletes them when it is ready. A
// branch an environment needs in the form ramas is made from production's;
// a repository that does not exist is reported, never made.
func (p *Platform) CambiarForma(ctx context.Context, app *store.App, antes, ahora store.AppGitOps, by string) []gitops.Solicitud {
	if !ahora.On() {
		return nil
	}
	if gitops.FormaDe(antes) == gitops.FormaDe(ahora) && mismosLugares(antes, ahora) {
		return nil
	}
	type lugar struct {
		sitio gitops.Sitio
		amb   string
		files map[string][]byte
	}
	var lugares []*lugar
	add := func(amb string, s gitops.Sitio, files map[string][]byte) {
		if ahora.Manda() {
			files = gitops.GitManda(files)
		}
		for _, l := range lugares {
			if l.sitio.Mismo(s) {
				for p, b := range files {
					l.files[p] = b
				}
				return
			}
		}
		lugares = append(lugares, &lugar{sitio: s, amb: amb, files: files})
	}
	if rel, err := p.LiveRelease(ctx, app); err == nil {
		s := gitops.SitioDe(ahora, spec.Production)
		if files, err := gitops.FilesEn(app.Name, rel, p.destinoDe(app, spec.Production), s); err == nil {
			add(spec.Production, s, files)
		}
	}
	if latest, err := p.Store.LatestEnvironmentVersions(ctx, app.ID); err == nil {
		names := make([]string, 0, len(latest))
		for amb := range latest {
			names = append(names, amb)
		}
		sort.Strings(names)
		for _, amb := range names {
			s := gitops.SitioDe(ahora, amb)
			if files, err := gitops.EnvironmentFilesEn(app.Name, latest[amb], p.destinoDe(app, amb), s); err == nil {
				add(amb, s, files)
			}
		}
	}
	repos := p.repos(app)
	stamp := time.Now().Unix()
	var out []gitops.Solicitud
	for _, l := range lugares {
		sol := gitops.Solicitud{Repo: l.sitio.Repo, Base: l.sitio.Rama}
		if err := p.asegurarRama(ctx, app, ahora, l.sitio); err != nil {
			sol.Error = fmt.Sprintf("%s: %v", M("the branch %s could not be made", l.sitio.Rama), err)
			out = append(out, sol)
			continue
		}
		if _, err := repos.BranchSHA(ctx, app.InstallationID, l.sitio.Repo, l.sitio.Rama); forja.IsNotFound(err) {
			sol.Error = M("%s has no branch %s, or the repository does not exist: create it, then save again", l.sitio.Repo, l.sitio.Rama)
			out = append(out, sol)
			continue
		} else if err != nil {
			sol.Error = err.Error()
			out = append(out, sol)
			continue
		}
		changed := map[string]string{}
		for path, b := range l.files {
			have, err := repos.FileAt(ctx, app.InstallationID, l.sitio.Repo, path, l.sitio.Rama)
			if err == nil && (string(have) == string(b) || isReadme(path)) {
				continue
			}
			changed[path] = string(b)
		}
		if len(changed) == 0 {
			continue
		}
		sol.Rama = fmt.Sprintf("rendimiento/forma-%s-%s-%d", gitops.FormaDe(ahora), l.amb, stamp)
		title := M("Write %s's configuration in the form %s", app.Name, gitops.FormaDe(ahora))
		body := M("%s now keeps its configuration in the form %s. This writes the files of the version that runs where that form keeps them. Nothing was removed from where they were before: delete those files when you are ready.\n\nOpened from rendimiento by %s.", app.Name, gitops.FormaDe(ahora), by)
		opened, err := repos.OpenPR(ctx, app.InstallationID, l.sitio.Repo, l.sitio.Rama, sol.Rama, title, body, changed)
		if err != nil {
			sol.Error = err.Error()
		} else {
			sol.Numero, sol.URL = opened.Number, opened.HTMLURL
		}
		out = append(out, sol)
	}
	p.Log.Info("gitops: form changed", "app", app.Name, "forma", gitops.FormaDe(ahora), "pulls", len(out), "by", by)
	return out
}

// asegurarRama makes, in the form ramas, an environment's branch that does
// not exist yet, from production's: a write there would fail otherwise. A
// branch on another repository, or one already there, is left alone.
func (p *Platform) asegurarRama(ctx context.Context, app *store.App, g store.AppGitOps, s gitops.Sitio) error {
	prod := gitops.SitioDe(g, spec.Production)
	if s.Forma != store.FormaRamas || s.Mismo(prod) || !strings.EqualFold(s.Repo, prod.Repo) {
		return nil
	}
	repos := p.repos(app)
	if _, err := repos.BranchSHA(ctx, app.InstallationID, s.Repo, s.Rama); !forja.IsNotFound(err) {
		return nil
	}
	sha, err := repos.BranchSHA(ctx, app.InstallationID, prod.Repo, prod.Rama)
	if forja.IsNotFound(err) {
		return nil // an empty repository: the write makes its first commit
	}
	if err != nil {
		return err
	}
	if err := repos.CreateBranch(ctx, app.InstallationID, s.Repo, s.Rama, sha); err != nil {
		return err
	}
	p.Log.Info("gitops: environment's branch made", "app", app.Name, "repo", s.Repo, "rama", s.Rama)
	return nil
}

func isReadme(p string) bool {
	return p == gitops.Readme || len(p) > len(gitops.Readme) && p[len(p)-len(gitops.Readme)-1:] == "/"+gitops.Readme
}

func mismosLugares(a, b store.AppGitOps) bool {
	if len(a.Lugares) != len(b.Lugares) {
		return false
	}
	for k, v := range a.Lugares {
		if b.Lugares[k] != v {
			return false
		}
	}
	return true
}
