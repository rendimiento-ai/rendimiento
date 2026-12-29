package platform

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/explora"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
)

// ---- the browser an agent explores a copy with (Ruta 294 and 400) ----
//
// It is a task of the copy, like its tests: the tests' image, in the copy's
// own namespace, with the tests' secrets the copy has. The agents' process
// asks it for one action at a time, at the task's address inside the
// cluster and with a key made for that exploration, so nothing new is
// exposed and the platform needs no new permission.
//
// The published site is explored too (Ruta 409), as pull request number
// SitioVivo: the same browser as a task of the app, which only looks. It
// gets no Secret, and nothing but reads leaves it (internal/explora).

// SitioVivo stands for the published site where a pull request's number
// goes.
const SitioVivo = 0

// ExploreTask is the name of that task.
const ExploreTask = "exploracion"

// abrirNavegador bounds how long the browser may take to be there (the
// tests' image may have to come first).
const abrirNavegador = 8 * time.Minute

// NavegadorDeCopia is a browser open in a copy.
type NavegadorDeCopia struct {
	*explora.Browser
	Run     int64
	SHA     string
	Secrets []string // the names it can type
	release int64    // the published site's release (0: it is a copy)
	p       *Platform
	stop    context.CancelFunc
}

// Vigente says whether the copy, or the site, still runs the same commit.
func (n *NavegadorDeCopia) Vigente(ctx context.Context, app *store.App, pull int) bool {
	if pull == SitioVivo {
		rel, err := n.p.Store.PublishedRelease(ctx, app.ID)
		return err != nil || rel.Number == n.release // a database that blinks ends nothing
	}
	c, ok := n.p.copias().Get(ctx, app.Name, pull)
	return ok && c.Release == n.Run
}

// Cerrar ends the browser.
func (n *NavegadorDeCopia) Cerrar() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	n.Close(ctx)
	n.stop()
}

// alcanzable is a destination that can say where one of its tasks answers.
type alcanzable interface {
	DireccionDeTarea(ctx context.Context, app, task string, release int64, port int) (string, error)
}

// PuedeExplorarse is why an app's copies cannot be explored ("": they can).
func (p *Platform) PuedeExplorarse(app *store.App) string {
	if _, ok := p.Target().(alcanzable); !ok && p.Direccion == nil {
		return M("exploring works only in a cluster, for now")
	}
	if app.Spec.Tests == nil {
		return M("the app has no tests of its own (tests:), whose image brings the browser")
	}
	if app.DatosLocales() {
		return M("this app is only seen by agents with a local model, and exploring needs a model outside")
	}
	return ""
}

// CopiaPorExplorar is what a person needs to know before asking to explore
// a pull request's copy, or the published site (pull SitioVivo).
type CopiaPorExplorar struct {
	Pull  int    `json:"pull"`
	Title string `json:"title,omitempty"`
	URL   string `json:"url,omitempty"`
	// Reason is why it cannot be explored now ("": it can).
	Reason string `json:"reason,omitempty"`
	// Datos: the copy has sample data. Cuenta: its tests bring an account.
	Datos  bool `json:"datos"`
	Cuenta bool `json:"cuenta"`
	// Version is the published site's release.
	Version int64 `json:"version,omitempty"`
}

// PorExplorar is that of pull request number's copy of app.
func (p *Platform) PorExplorar(ctx context.Context, app *store.App, number int) (CopiaPorExplorar, error) {
	out := CopiaPorExplorar{Pull: number, Reason: p.PuedeExplorarse(app)}
	if number == SitioVivo {
		rel, url, err := p.sitioVivo(ctx, app)
		var no *CopiaNo
		switch {
		case errors.As(err, &no):
			out.Reason = cmp.Or(out.Reason, no.Error())
		case err != nil:
			return out, err
		default:
			out.URL, out.Version = url, rel.Number
		}
		return out, nil
	}
	if got, ok := p.recentPulls(ctx, app); ok {
		for _, pr := range got.prs {
			if pr.Number == number {
				out.Title = pr.Title
			}
		}
	}
	if store.EsJuntas(number) {
		out.Title = M("Several branches together")
	}
	if pv := app.Spec.Previews; pv != nil {
		out.Datos = pv.Data == spec.PreviewSeed
	}
	c, err := p.liveCopy(ctx, app, number)
	if errors.Is(err, store.ErrNotFound) {
		out.Reason = M("this pull request has no live copy")
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if !c.Dormida.IsZero() {
		out.Reason = M("its copy is asleep: wake it in Roads first")
		return out, nil
	}
	out.URL = p.copias().URL(spec.PreviewOf(app.Spec, number), c)
	if app.Spec.Tests != nil && out.Reason == "" {
		out.Cuenta = len(p.secretosDePrueba(ctx, c.name(), app.Spec.Tests)) > 0
	}
	return out, nil
}

// sitioVivo is the app's published release and the address its tests go to,
// or why there is none to explore (*CopiaNo).
func (p *Platform) sitioVivo(ctx context.Context, app *store.App) (*store.Release, string, error) {
	rel, err := p.Store.PublishedRelease(ctx, app.ID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, "", &CopiaNo{M("the app is not published yet")}
	}
	if err != nil {
		return nil, "", err
	}
	if rel.Spec.Tests == nil {
		return nil, "", &CopiaNo{M("the published version has no tests of its own (tests:), whose image brings the browser")}
	}
	url := rel.Spec.Tests.Task(&rel.Spec).Env["BASE_URL"]
	if url == "" {
		return nil, "", &CopiaNo{M("the app has no public address")}
	}
	return rel, url, nil
}

// navegarSitio opens a browser that only looks, in the published site.
func (p *Platform) navegarSitio(ctx context.Context, app *store.App, most time.Duration) (*NavegadorDeCopia, error) {
	rel, _, err := p.sitioVivo(ctx, app)
	if err != nil {
		return nil, err
	}
	n := &NavegadorDeCopia{Browser: &explora.Browser{Key: llaveDeNavegador()}, SHA: rel.SHA, release: rel.Number, p: p}
	if rel.RunID != nil {
		n.Run = *rel.RunID
	}
	task := rel.Spec.Tests.LookTask(&rel.Spec, ExploreTask, explora.Script,
		map[string]string{explora.KeyEnv: n.Key, explora.LookOnlyEnv: "1"}, int(most.Seconds()))
	return p.arrancarNavegador(ctx, n, app.Name, rel.Number, rel.Spec.Tests.Build, func(ctx context.Context) (store.ReleaseTask, bool) {
		img, ok := buildImage(rel, task.Image)
		if !ok {
			return store.ReleaseTask{}, false
		}
		task.Image = img
		runTask := p.Verify.RunTask
		if runTask == nil {
			runTask = p.Target().Tarea
		}
		return runTask(ctx, app, rel, task), true
	})
}

// llaveDeNavegador is a key only the platform and one browser know.
func llaveDeNavegador() string {
	key := make([]byte, 24)
	_, _ = rand.Read(key) // it never fails
	return hex.EncodeToString(key)
}

// AbrirNavegador opens a browser in pull request number's copy of app, or in
// its published site (SitioVivo), for most at the longest.
func (p *Platform) AbrirNavegador(ctx context.Context, app *store.App, number int, most time.Duration) (*NavegadorDeCopia, error) {
	if why := p.PuedeExplorarse(app); why != "" {
		return nil, &CopiaNo{why}
	}
	if number == SitioVivo {
		return p.navegarSitio(ctx, app, most)
	}
	c, err := p.liveCopy(ctx, app, number)
	if errors.Is(err, store.ErrNotFound) {
		return nil, &CopiaNo{M("this pull request has no live copy")}
	}
	if err != nil {
		return nil, err
	}
	if !c.Dormida.IsZero() {
		return nil, &CopiaNo{M("its copy is asleep: wake it in Roads first")}
	}
	run, err := p.Store.GetRun(ctx, c.Release)
	if err != nil {
		return nil, err
	}
	sp := p.specDe(ctx, app, run)
	if sp.Tests == nil {
		return nil, &CopiaNo{M("the app has no tests of its own (tests:), whose image brings the browser")}
	}
	copySpec := spec.PreviewOf(sp, number)
	name := c.name()
	if ok, why := p.waitRollout(ctx, name, run.ID); !ok {
		return nil, &CopiaNo{M("the copy did not become healthy: %s", why)}
	}
	n := &NavegadorDeCopia{Browser: &explora.Browser{Key: llaveDeNavegador()}, Run: run.ID, SHA: run.SHA, p: p}
	secretos := p.secretosDePrueba(ctx, name, copySpec.Tests)
	for k := range secretos {
		n.Secrets = append(n.Secrets, k)
	}
	slices.Sort(n.Secrets)
	task := copySpec.Tests.LookTask(&copySpec, ExploreTask, explora.Script,
		map[string]string{explora.KeyEnv: n.Key, explora.SecretsEnv: strings.Join(n.Secrets, ",")}, int(most.Seconds()))
	task.SecretEnv = secretos
	return p.arrancarNavegador(ctx, n, name, run.ID, copySpec.Tests.Build, func(ctx context.Context) (store.ReleaseTask, bool) {
		return p.enCopia(ctx, app, name, copySpec, &store.Release{Number: run.ID, SHA: run.SHA, Images: p.imagesOfRun(ctx, app, run, sp), Spec: copySpec}, task)
	})
}

// arrancarNavegador runs the browser's task, as release of the app or copy
// name, and waits until it answers. correr runs it to its end (false: there
// is no image of build).
func (p *Platform) arrancarNavegador(ctx context.Context, n *NavegadorDeCopia, name string, release int64, build string,
	correr func(ctx context.Context) (store.ReleaseTask, bool)) (*NavegadorDeCopia, error) {
	tctx, stop := context.WithCancel(context.WithoutCancel(ctx))
	n.stop = stop
	ended := make(chan error, 1)
	go func() {
		res, ok := correr(tctx)
		switch {
		case !ok:
			ended <- &CopiaNo{M("this run has no image of %s", build)}
		case strings.Contains(res.Log, "@@sin-navegador"):
			ended <- &CopiaNo{M("the tests' image has no Playwright for Node, which opens the pages")}
		case strings.Contains(res.Log, "too old to only look"):
			ended <- &CopiaNo{M("the tests' image has a Playwright too old to only look: it needs 1.48 or later")}
		default:
			ended <- &CopiaNo{M("the browser did not open the pages (%s)", res.Message)}
		}
	}()
	direccion := p.Direccion
	if direccion == nil {
		direccion = p.Target().(alcanzable).DireccionDeTarea
	}
	octx, cancel := context.WithTimeout(ctx, abrirNavegador)
	defer cancel()
	for {
		if u, err := direccion(octx, name, ExploreTask, release, explora.Port); err == nil && u != "" {
			n.URL = u
			if _, err := n.Do(octx, explora.Action{Action: "look"}); err == nil {
				return n, nil
			}
		}
		select {
		case err := <-ended:
			stop()
			return nil, err
		case <-octx.Done():
			stop()
			return nil, &CopiaNo{M("the browser took too long to start")}
		case <-time.After(2 * time.Second):
		}
	}
}

// secretosDePrueba are the tests' secrets the copy name has: one it lacks
// would keep the browser from starting, and only means no test account.
func (p *Platform) secretosDePrueba(ctx context.Context, name string, t *spec.Tests) map[string]string {
	out, llaves := map[string]string{}, map[string][]string{}
	for env, ref := range t.SecretEnv {
		secret, key, _ := strings.Cut(ref, "/")
		if _, ok := llaves[secret]; !ok {
			got, err := p.Target().LlavesSecreto(ctx, name, secret)
			if err != nil {
				p.Log.Info("exploring: a test secret", "copy", name, "secret", secret, "err", err)
			}
			llaves[secret] = got
		}
		if slices.Contains(llaves[secret], key) {
			out[env] = ref
		}
	}
	return out
}
