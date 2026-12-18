package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/events"
	"github.com/rendimiento-ai/rendimiento/internal/gitops"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- Git manda (encargo 159, GitOps 3/7) ----
//
// In Git manda mode an app's configuration repository is where what runs
// is decided: what is merged on its branch is what runs. GitMandaLoop reads
// it on each push and every few minutes, and makes each environment run
// what its folder names:
//
//   - ambientes/<ambiente>/version.yaml with a version the environment
//     before it runs: a promotion (the same images, the same number).
//   - production's with an older version that production ran: a rollback,
//     as a new number.
//   - base/rendimiento.yaml changed: production's settings as a new release
//     of the same images; an environment's own block (environments:) changes
//     that environment's settings.
//
// Anything else (a number never built, other images, a file that does not
// parse) is reported on the app's page and ignored, never applied in part.
// The other way round, whatever is changed from rendimiento (a promotion, a
// rollback, a new version from a push) is written to git before it runs
// (escribirAntes): if git cannot take it, nothing changes.

// Kinds of Cambio.
const (
	CambioPromover = "promover"
	CambioRegresar = "regresar"
	CambioAjustes  = "ajustes"
)

// Cambio is one thing a sync from git does, or cannot do (Error).
type Cambio struct {
	Ambiente string `json:"ambiente"`
	Tipo     string `json:"tipo,omitempty"`
	// Corre is the number that runs there now (0: none), Git the one git
	// names.
	Corre int64 `json:"corre"`
	Git   int64 `json:"git"`
	// De is the environment a promotion comes from.
	De    string `json:"de,omitempty"`
	Error string `json:"error,omitempty"`
	// baseEnGit: git has a usable base/rendimiento.yaml, which a version
	// written first leaves as it is.
	baseEnGit bool
}

// PlanGit is what the configuration repository asks for, at Commit, against
// what runs: the preview of turning Git manda on, and what a sync does.
type PlanGit struct {
	Commit  string   `json:"commit"`
	Cambios []Cambio `json:"cambios"`
	// Invalidos are the files that cannot be used, by their path.
	Invalidos map[string]string `json:"invalidos,omitempty"`
}

// PorActualizar is how many changes the plan would make (the preview's
// «0 por actualizar» means git and what runs are the same).
func (pl *PlanGit) PorActualizar() int {
	n := 0
	for _, c := range pl.Cambios {
		if c.Error == "" {
			n++
		}
	}
	return n
}

// Problemas are the plan's invalid files and the changes it cannot make,
// as the app's page shows them ("" when there are none).
func (pl *PlanGit) Problemas() string {
	var out []string
	files := make([]string, 0, len(pl.Invalidos))
	for f := range pl.Invalidos {
		files = append(files, f)
	}
	sort.Strings(files)
	for _, f := range files {
		out = append(out, f+": "+pl.Invalidos[f])
	}
	for _, c := range pl.Cambios {
		if c.Error != "" {
			out = append(out, c.Ambiente+": "+c.Error)
		}
	}
	return strings.Join(out, "\n")
}

// gitManda says whether the app is in Git manda mode now.
func (p *Platform) gitManda(ctx context.Context, app *store.App) bool {
	if p.Store == nil || app == nil || app.ID == 0 {
		return false
	}
	g, err := p.Store.AppGitOps(ctx, app.ID)
	return err == nil && g.Manda()
}

type gitOpcionalKey struct{}

// gitOpcional marks a deploy that goes on even when git cannot take it: an
// automatic rollback after a failed verification must not wait on git.
func gitOpcional(ctx context.Context) context.Context {
	return context.WithValue(ctx, gitOpcionalKey{}, true)
}

// escribirAntes writes a production release to the configuration
// repository before it runs, for an app in Git manda mode: nothing changes
// in the cluster without passing through git.
func (p *Platform) escribirAntes(ctx context.Context, name string, rel *store.Release) error {
	if p.Store == nil {
		return nil
	}
	app, err := p.Store.GetApp(ctx, name)
	if err != nil || !p.gitManda(ctx, app) {
		return nil
	}
	if _, err := p.MirrorRelease(ctx, app, rel); err != nil {
		if ctx.Value(gitOpcionalKey{}) != nil {
			p.Log.Warn("gitmanda: the version could not be written first; it runs anyway", "app", name, "release", rel.Number, "err", err)
			return nil
		}
		return fmt.Errorf("%s: %w", M("the version could not be written to the configuration repository, so nothing changed"), err)
	}
	return nil
}

// running is production's release as it runs now for Git manda: the
// newest that was deployed. One still in its pre-deploy tasks ("") is not
// yet, and one blocked by them never was.
func (p *Platform) running(ctx context.Context, app *store.App) (*store.Release, error) {
	rels, err := p.Store.ListReleases(ctx, app.ID, 50)
	if err != nil {
		return nil, err
	}
	for _, r := range rels {
		if r.VerifyStatus != "" && r.VerifyStatus != store.VerifyBlocked {
			return r, nil
		}
	}
	return nil, nil
}

// PlanGit reads the app's configuration repository and says what a sync
// would change. It changes nothing.
func (p *Platform) PlanGit(ctx context.Context, app *store.App) (*PlanGit, error) {
	g, err := p.Store.AppGitOps(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	if !g.On() {
		return nil, ErrGitOpsOff
	}
	return p.PlanGitDe(ctx, app, *g)
}

// PlanGitDe is PlanGit for a configuration repository that is not saved
// yet: the preview before choosing Git manda. Only g's repository, branch,
// folder, form and places count.
func (p *Platform) PlanGitDe(ctx context.Context, app *store.App, g store.AppGitOps) (*PlanGit, error) {
	cur, err := p.running(ctx, app)
	if err != nil {
		return nil, err
	}
	conocidos := app.Spec
	if cur != nil {
		conocidos = cur.Spec
	}
	est, err := gitops.Leer(ctx, p.repos(app), app.InstallationID, g, app.Name, conocidos)
	if err != nil {
		return nil, err
	}
	latest, err := p.Store.LatestEnvironmentVersions(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	if cur == nil {
		// Before production's first version the repository has no
		// base/rendimiento.yaml yet, and that is fine.
		if baseFile := gitops.SitioDe(g, spec.Production).Base(); est.Base == nil && est.Invalidos[baseFile] == M("the file is missing") {
			delete(est.Invalidos, baseFile)
		}
	}
	pl := &PlanGit{Commit: est.Commit, Invalidos: est.Invalidos}
	names := conocidos.EnvironmentNames()
	if est.Base != nil {
		names = est.Base.EnvironmentNames()
	}
	for i, amb := range names {
		prev := ""
		if i > 0 {
			prev = names[i-1]
		}
		var c *Cambio
		if amb == spec.Production {
			c = p.planProduccion(ctx, app, est, cur, prev)
		} else {
			c = p.planAmbiente(ctx, app, est, latest[amb], amb, prev)
		}
		if c != nil {
			c.baseEnGit = est.Base != nil
			pl.Cambios = append(pl.Cambios, *c)
		}
	}
	return pl, nil
}

func (p *Platform) planProduccion(ctx context.Context, app *store.App, est *gitops.Estado, cur *store.Release, prev string) *Cambio {
	gv := est.Versiones[spec.Production]
	var corre int64
	if cur != nil {
		corre = cur.Number
	}
	if gv != nil && gv.Numero != corre {
		c := &Cambio{Ambiente: spec.Production, Corre: corre, Git: gv.Numero}
		switch {
		case gv.Numero < corre:
			old, err := p.Store.GetRelease(ctx, app.ID, gv.Numero)
			switch {
			case err != nil:
				c.Error = M("production never ran #%d", gv.Numero)
			case old.VerifyStatus == store.VerifyBlocked:
				c.Error = M("#%d was never deployed (a pre-deploy task failed), so it cannot be rolled back to", gv.Numero)
			case !gitops.MismasImagenes(old.Images, gv.Imagenes):
				c.Error = M("the images of #%d in git are not the ones it ran", gv.Numero)
			default:
				c.Tipo = CambioRegresar
			}
		case prev == "":
			c.Error = M("#%d never ran before production: a new version comes from a push to the app's repository", gv.Numero)
		default:
			p.planPromover(ctx, app, c, prev, gv)
		}
		return c
	}
	if gv != nil && cur != nil && !gitops.MismasImagenes(cur.Images, gv.Imagenes) {
		return &Cambio{Ambiente: spec.Production, Corre: corre, Git: gv.Numero, Error: M("the images of #%d in git are not the ones it runs", gv.Numero)}
	}
	// Its settings: base/rendimiento.yaml with production's terceros.yaml
	// (encargo 161). While that file cannot be used, nothing is applied, so
	// an image it would have changed keeps running.
	if want := est.SpecAmb(spec.Production); want != nil && cur != nil && !est.TercerosInvalidos[spec.Production] && !gitops.MismoSpec(*want, cur.Spec) {
		return &Cambio{Ambiente: spec.Production, Tipo: CambioAjustes, Corre: corre, Git: corre}
	}
	return nil
}

func (p *Platform) planAmbiente(ctx context.Context, app *store.App, est *gitops.Estado, cur *store.EnvironmentVersion, amb, prev string) *Cambio {
	gv := est.Versiones[amb]
	var corre int64
	if cur != nil {
		corre = cur.Number
	}
	if gv != nil && gv.Numero != corre {
		c := &Cambio{Ambiente: amb, Corre: corre, Git: gv.Numero}
		switch {
		case gv.Numero < corre:
			c.Error = M("going back to an older version in an environment before production is not done from git yet; promote a newer one")
		case prev == "":
			c.Error = M("#%d never ran: versions reach the first environment from a push to the app's repository", gv.Numero)
		default:
			p.planPromover(ctx, app, c, prev, gv)
		}
		return c
	}
	if gv != nil && cur != nil && !gitops.MismasImagenes(cur.Images, gv.Imagenes) {
		return &Cambio{Ambiente: amb, Corre: corre, Git: gv.Numero, Error: M("the images of #%d in git are not the ones it runs", gv.Numero)}
	}
	// Its settings: from base/rendimiento.yaml, or in ramas and repos from
	// its own place's rendimiento.yaml (encargo 160).
	if cur == nil || est.TercerosInvalidos[amb] {
		return nil
	}
	if own := est.SpecDe(amb); own != nil {
		want, ok := own.EnvironmentNamed(amb)
		have, _ := cur.Spec.EnvironmentNamed(amb)
		if ok && !mismoAmbiente(want, have) {
			return &Cambio{Ambiente: amb, Tipo: CambioAjustes, Corre: corre, Git: corre}
		}
	}
	// Its third-party images (encargo 161): Renovate's pull request against
	// this environment's terceros.yaml, once merged.
	if t := est.Terceros[amb]; t != nil && !gitops.MismoSpec(t.Aplicar(cur.Spec), cur.Spec) {
		return &Cambio{Ambiente: amb, Tipo: CambioAjustes, Corre: corre, Git: corre}
	}
	return nil
}

// planPromover fills a change to number gv.Numero, which must be the
// version the environment before (prev) has, with the same images.
func (p *Platform) planPromover(ctx context.Context, app *store.App, c *Cambio, prev string, gv *gitops.Version) {
	v, err := p.Store.GetEnvironmentVersion(ctx, app.ID, prev, gv.Numero)
	switch {
	case err != nil:
		c.Error = M("#%d never ran in %s, the environment before it", gv.Numero, prev)
	case !gitops.MismasImagenes(v.Images, gv.Imagenes):
		c.Error = M("the images of #%d in git are not the ones it ran in %s", gv.Numero, prev)
	default:
		c.Tipo, c.De = CambioPromover, prev
	}
}

// mismoAmbiente compares two environments' own settings.
func mismoAmbiente(a, b spec.Environment) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

var gitMandaMu sync.Map // app id -> *sync.Mutex

// gitMandaFallo keeps, per app, the commit whose changes could not be
// applied: the timed read does not try that commit again (each try would
// make one more release), and waits for a new commit or «Sync now».
var gitMandaFallo sync.Map // app id -> commit

// gitMandaAlDia says whether the timed read can skip the app: git is still
// at the commit it last read, and that read either applied everything or
// already failed on this very commit. A read that could not reach the
// repository is tried again.
func gitMandaAlDia(g store.AppGitOps, sha string) bool {
	if sha == "" || sha != g.SyncCommit {
		return false
	}
	if g.SyncError == "" {
		return true
	}
	f, ok := gitMandaFallo.Load(g.AppID)
	return ok && f.(string) == sha
}

// SyncGit makes the app run what its configuration repository says, in Git
// manda mode: environments first, production last. It keeps the commit it
// read and what it could not do, for the app's page.
func (p *Platform) SyncGit(ctx context.Context, app *store.App) (*PlanGit, error) {
	g, err := p.Store.AppGitOps(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	if !g.Manda() {
		return nil, ErrNotGitManda
	}
	m, _ := gitMandaMu.LoadOrStore(app.ID, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()

	p.marcarGit(ctx, app, true)
	pl, err := p.PlanGit(ctx, app)
	if err != nil {
		gitMandaFallo.Delete(app.ID)
		if rerr := p.Store.RecordGitSync(ctx, app.ID, "", err.Error()); rerr != nil {
			p.Log.Warn("gitmanda: keep a sync", "app", app.Name, "err", rerr)
		}
		p.publishGitOps(ctx, app)
		return nil, err
	}
	versiones := p.aplicarPlan(ctx, app, pl)
	// A commit that changes a version and base/rendimiento.yaml too: the
	// version goes first, and its settings right after, in the same sync
	// (the plan shows a version change before a settings one).
	if versiones {
		if again, err := p.PlanGit(ctx, app); err == nil {
			var ajustes []Cambio
			for _, c := range again.Cambios {
				if c.Tipo == CambioAjustes && c.Error == "" {
					ajustes = append(ajustes, c)
				}
			}
			if len(ajustes) > 0 {
				p.aplicarPlan(ctx, app, &PlanGit{Commit: pl.Commit, Cambios: ajustes})
				pl.Cambios = append(pl.Cambios, ajustes...)
			}
		}
	}
	problemas := pl.Problemas()
	if problemas != "" && pl.Commit != "" {
		gitMandaFallo.Store(app.ID, pl.Commit)
	} else {
		gitMandaFallo.Delete(app.ID)
	}
	if err := p.Store.RecordGitSync(ctx, app.ID, pl.Commit, problemas); err != nil {
		p.Log.Warn("gitmanda: keep a sync", "app", app.Name, "err", err)
	}
	p.publishGitOps(ctx, app)
	return pl, nil
}

// aplicarPlan applies each change of the plan that can be made, keeping why
// one failed in it, and says whether a version changed.
func (p *Platform) aplicarPlan(ctx context.Context, app *store.App, pl *PlanGit) bool {
	versiones := false
	for i := range pl.Cambios {
		c := &pl.Cambios[i]
		if c.Error != "" {
			continue
		}
		if err := p.aplicarCambio(ctx, app, c); err != nil {
			c.Error = err.Error()
			p.Log.Warn("gitmanda: a change from git failed", "app", app.Name, "ambiente", c.Ambiente, "tipo", c.Tipo, "err", err)
			continue
		}
		if c.Tipo != CambioAjustes {
			versiones = true
		}
		p.Log.Info("gitmanda: applied from git", "app", app.Name, "ambiente", c.Ambiente, "tipo", c.Tipo, "git", c.Git, "commit", pl.Commit)
	}
	return versiones
}

// ErrNotGitManda: the app is not in Git manda mode.
var ErrNotGitManda = errors.New(M("the app is not in Git manda mode"))

// desdeGitKey marks a change that git asked for: writing it first leaves
// git's base/rendimiento.yaml alone.
type desdeGitKey struct{}

func (p *Platform) aplicarCambio(ctx context.Context, app *store.App, c *Cambio) error {
	const by = "git"
	if c.Tipo != CambioAjustes && c.baseEnGit {
		ctx = context.WithValue(ctx, desdeGitKey{}, true)
	}
	switch {
	case c.Tipo == CambioPromover:
		_, err := p.Promote(ctx, app, c.De, c.Git, by)
		return err
	case c.Tipo == CambioRegresar:
		old, err := p.Store.GetRelease(ctx, app.ID, c.Git)
		if err != nil {
			return err
		}
		p.stopVerification(app.ID)
		_, err = p.rollbackTo(ctx, app, old, M("rolled back from git"))
		return err
	case c.Tipo == CambioAjustes && c.Ambiente == spec.Production:
		return p.ajustesProduccion(ctx, app)
	case c.Tipo == CambioAjustes:
		return p.ajustesAmbiente(ctx, app, c.Ambiente)
	}
	return nil
}

// ajustesProduccion releases production's images again with the settings
// of base/rendimiento.yaml and the images of its terceros.yaml, as a new
// release with its verification.
func (p *Platform) ajustesProduccion(ctx context.Context, app *store.App) error {
	g, err := p.Store.AppGitOps(ctx, app.ID)
	if err != nil {
		return err
	}
	cur, err := p.running(ctx, app)
	if err != nil || cur == nil {
		return ErrNoLiveRelease
	}
	est, err := gitops.Leer(ctx, p.repos(app), app.InstallationID, *g, app.Name, cur.Spec)
	if err != nil {
		return err
	}
	want := est.SpecAmb(spec.Production) // with production's terceros.yaml (encargo 161)
	if want == nil {
		return errors.New(M("base/rendimiento.yaml cannot be used"))
	}
	if est.TercerosInvalidos[spec.Production] {
		return errors.New(M("terceros.yaml of %s cannot be used", spec.Production))
	}
	rel := &store.Release{AppID: app.ID, RunID: cur.RunID, SHA: cur.SHA, Images: gitops.ConListas(cur.Images, *want), Spec: *want}
	if err := p.Store.CreateRelease(ctx, rel); err != nil {
		return err
	}
	p.stopVerification(app.ID)
	if err := p.preDeploy(ctx, app, rel, false); err != nil {
		return err
	}
	if err := p.pointApp(ctx, app.Name, rel); err != nil {
		return err
	}
	if !rel.Spec.Runs() {
		p.setVerification(app, rel, store.VerifySkipped, "nothing of this release runs: it keeps its images")
	} else {
		p.startVerification(context.WithoutCancel(ctx), app, rel)
	}
	return nil
}

// ajustesAmbiente gives the version an environment runs that environment's
// settings from base/rendimiento.yaml, and the third-party images of its
// terceros.yaml, keeping its number and the images rendimiento built.
func (p *Platform) ajustesAmbiente(ctx context.Context, app *store.App, amb string) error {
	g, err := p.Store.AppGitOps(ctx, app.ID)
	if err != nil {
		return err
	}
	latest, err := p.Store.LatestEnvironmentVersions(ctx, app.ID)
	if err != nil {
		return err
	}
	v := latest[amb]
	if v == nil {
		return store.ErrNotFound
	}
	est, err := gitops.Leer(ctx, p.repos(app), app.InstallationID, *g, app.Name, v.Spec)
	if err != nil {
		return err
	}
	if est.TercerosInvalidos[amb] {
		return errors.New(M("terceros.yaml of %s cannot be used", amb))
	}
	own := est.SpecDe(amb) // its own place's in ramas and repos (encargo 160)
	t := est.Terceros[amb]
	if own == nil && t == nil {
		return errors.New(M("base/rendimiento.yaml cannot be used"))
	}
	sp := v.Spec
	if own != nil {
		want, ok := own.EnvironmentNamed(amb)
		if !ok {
			return ErrNoEnvironment
		}
		sp.Environments = append([]spec.Environment(nil), v.Spec.Environments...)
		for i := range sp.Environments {
			if sp.Environments[i].Name == amb {
				sp.Environments[i] = want
			}
		}
	}
	if t != nil {
		sp = t.Aplicar(sp) // its third-party images (encargo 161)
	}
	imgs := gitops.ConListas(v.Images, sp)
	if err := p.Store.SetEnvironmentVersionSpec(ctx, v.ID, imgs, sp); err != nil {
		return err
	}
	v.Spec, v.Images = sp, imgs
	return p.pointEnvironment(ctx, app, v)
}

func (p *Platform) publishGitOps(ctx context.Context, app *store.App) {
	if p.Hub == nil {
		return
	}
	if now, err := p.Store.AppGitOps(ctx, app.ID); err == nil {
		p.Hub.Publish(appTopic(app.Name), events.Event{Type: "gitops", Data: now})
	}
}

// TopicGitManda asks the control service to read Git manda repositories
// now (a push to one of them): Data is the repository, "" for all.
const TopicGitManda = "gitops/manda"

// LeerGitManda asks for a read of the apps in Git manda mode whose
// configuration repository is repo (all of them when repo is "").
func (p *Platform) LeerGitManda(repo string) {
	if p.Hub != nil {
		p.Hub.Publish(TopicGitManda, events.Event{Type: "leer", Data: repo})
	}
}

// GitMandaLoop syncs the apps in Git manda mode every few minutes and on
// LeerGitManda, until ctx ends. An app whose branch did not move since its
// last sync is not read again (SyncGit, the button, always reads).
func (p *Platform) GitMandaLoop(ctx context.Context) {
	if p.Store == nil {
		return
	}
	var ask <-chan events.Event
	if p.Hub != nil {
		ch, stop := p.Hub.Subscribe(TopicGitManda)
		defer stop()
		ask = ch
	}
	t := time.NewTicker(3 * time.Minute)
	defer t.Stop()
	repo := ""
	for {
		p.gitMandaRonda(ctx, repo)
		repo = ""
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case e := <-ask:
			if s, ok := e.Data.(string); ok {
				repo = s
			}
		}
	}
}

func (p *Platform) gitMandaRonda(ctx context.Context, repo string) {
	apps, err := p.Store.AppsGitManda(ctx)
	if err != nil {
		p.Log.Warn("gitmanda: list apps", "err", err)
		return
	}
	for _, g := range apps {
		if ctx.Err() != nil {
			return
		}
		if repo != "" && !gitops.UsaRepo(*g, repo) {
			continue
		}
		app, err := p.Store.GetAppByID(ctx, g.AppID)
		if err != nil {
			continue
		}
		rctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		// In ramas and repos the head is every environment's (encargo 160).
		conocidos := app.Spec
		if cur, err := p.running(rctx, app); err == nil && cur != nil {
			conocidos = cur.Spec
		}
		if sha, err := gitops.Cabeza(rctx, p.repos(app), app.InstallationID, *g, conocidos.EnvironmentNames()); err == nil && gitMandaAlDia(*g, sha) {
			cancel()
			continue
		}
		if _, err := p.SyncGit(rctx, app); err != nil {
			p.Log.Warn("gitmanda: sync", "app", app.Name, "err", err)
		}
		cancel()
	}
}
