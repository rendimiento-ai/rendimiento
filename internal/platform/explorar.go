package platform

import (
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
	p       *Platform
	stop    context.CancelFunc
}

// Vigente says whether the copy still runs the same commit.
func (n *NavegadorDeCopia) Vigente(ctx context.Context, app string, pull int) bool {
	c, ok := n.p.copias().Get(ctx, app, pull)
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
		return M("copies are explored only in a cluster, for now")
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
// a pull request's copy.
type CopiaPorExplorar struct {
	Pull  int    `json:"pull"`
	Title string `json:"title,omitempty"`
	URL   string `json:"url,omitempty"`
	// Reason is why it cannot be explored now ("": it can).
	Reason string `json:"reason,omitempty"`
	// Datos: the copy has sample data. Cuenta: its tests bring an account.
	Datos  bool `json:"datos"`
	Cuenta bool `json:"cuenta"`
}

// PorExplorar is that of pull request number's copy of app.
func (p *Platform) PorExplorar(ctx context.Context, app *store.App, number int) (CopiaPorExplorar, error) {
	out := CopiaPorExplorar{Pull: number, Reason: p.PuedeExplorarse(app)}
	if got, ok := p.recentPulls(ctx, app); ok {
		for _, pr := range got.prs {
			if pr.Number == number {
				out.Title = pr.Title
			}
		}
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

// AbrirNavegador opens a browser in pull request number's copy of app, for
// most at the longest.
func (p *Platform) AbrirNavegador(ctx context.Context, app *store.App, number int, most time.Duration) (*NavegadorDeCopia, error) {
	if why := p.PuedeExplorarse(app); why != "" {
		return nil, &CopiaNo{why}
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
	key := make([]byte, 24)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	n := &NavegadorDeCopia{Browser: &explora.Browser{Key: hex.EncodeToString(key)}, Run: run.ID, SHA: run.SHA, p: p}
	secretos := p.secretosDePrueba(ctx, name, copySpec.Tests)
	for k := range secretos {
		n.Secrets = append(n.Secrets, k)
	}
	slices.Sort(n.Secrets)
	task := copySpec.Tests.LookTask(&copySpec, ExploreTask, explora.Script,
		map[string]string{explora.KeyEnv: n.Key, explora.SecretsEnv: strings.Join(n.Secrets, ",")}, int(most.Seconds()))
	task.SecretEnv = secretos

	tctx, stop := context.WithCancel(context.WithoutCancel(ctx))
	n.stop = stop
	ended := make(chan error, 1)
	go func() {
		res, ok := p.enCopia(tctx, app, name, copySpec, &store.Release{Number: run.ID, SHA: run.SHA, Images: p.imagesOfRun(tctx, app, run, sp), Spec: copySpec}, task)
		switch {
		case !ok:
			ended <- &CopiaNo{M("this run has no image of %s", copySpec.Tests.Build)}
		case strings.Contains(res.Log, "@@sin-navegador"):
			ended <- &CopiaNo{M("the tests' image has no Playwright for Node, which opens the pages")}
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
		if u, err := direccion(octx, name, ExploreTask, run.ID, explora.Port); err == nil && u != "" {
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
			return nil, &CopiaNo{M("the copy's browser took too long to start")}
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
