package platform

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Pasos a pedido (Peldaños 2, encargo 173, decision 306). A step with
// mode: manual never runs by itself; it waits on every run. A step that
// waits, for a rung or on request, runs now when someone asks for it:
// «Run now» on the run's page, «/rendimiento corre <step>» on the pull
// request, or an agent's paso_pedir. The run goes back to the queue on the
// same commit and runs only that step (and the waiting steps it needs);
// what passed stays. Climbing the branch to «Lista para integrar» without
// an approval is more: it runs everything that waited for it, and the
// branch may then merge. «/rendimiento lista» is only for people who can
// merge the repository, and an agent needs a person's permission.

// NoPedible is why a step cannot be asked for, in words for people.
type NoPedible struct{ Why string }

func (e *NoPedible) Error() string { return e.Why }

// aPedidoMensaje is what a step on request says while it waits.
func aPedidoMensaje(deploy bool) string {
	if deploy {
		return M("on request: it does not run on the default branch; ask for it on a branch's run")
	}
	return M("on request: it runs when someone asks for it (Run now, or /rendimiento corre on the pull request)")
}

// aPedidoResumen is the run's message when it passed and only steps on
// request wait.
func aPedidoResumen(steps []pipeline.Step) string {
	ids := make([]string, len(steps))
	for i, st := range steps {
		ids[i] = st.ID
	}
	return M("passed; on request: %s", strings.Join(ids, ", "))
}

// PedirPaso runs a waiting step of a branch's run now, on por's word: the
// run goes back to the queue with the step, and the waiting steps it waits
// for, marked as asked for. Only on a run that passed (one that failed is
// retried; one still going is asked again when it ends), never on the
// default branch (its runs deploy).
func (p *Platform) PedirPaso(ctx context.Context, runID int64, paso, por string) (*store.Run, error) {
	run, err := p.Store.GetRun(ctx, runID)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]store.Step, len(run.Steps))
	for _, st := range run.Steps {
		byID[st.ID] = st
	}
	st, ok := byID[paso]
	switch {
	case run.Deploy:
		return nil, &NoPedible{Why: M("run #%d is of the default branch, and it deploys: ask for a step on a branch's run", runID)}
	case !ok:
		return nil, &NoPedible{Why: M("run #%d has no step %s", runID, paso)}
	case st.Status != "waiting":
		return nil, &NoPedible{Why: M("%s is not waiting: it is %s", paso, st.Status)}
	}
	// The step and every waiting step it needs, those first.
	var ids []string
	seen := map[string]bool{}
	var add func(id string)
	add = func(id string) {
		s, ok := byID[id]
		if !ok || seen[id] || s.Status != "waiting" {
			return
		}
		seen[id] = true
		for _, d := range s.DependsOn {
			add(d)
		}
		ids = append(ids, id)
	}
	add(paso)
	err = p.Store.PedirPasos(ctx, runID, ids, por, M("%s asked to run now: %s", por, strings.Join(ids, ", ")))
	switch {
	case errors.Is(err, store.ErrPedidoCorriendo):
		return nil, &NoPedible{Why: M("run #%d is still going: ask again when it ends", runID)}
	case errors.Is(err, store.ErrPedidoNoPaso):
		return nil, &NoPedible{Why: M("run #%d did not pass: retry it, or fix it, before asking for more steps", runID)}
	case errors.Is(err, store.ErrPedidoPrincipal):
		return nil, &NoPedible{Why: M("run #%d is of the default branch, and it deploys: ask for a step on a branch's run", runID)}
	case errors.Is(err, store.ErrPasoNoEspera):
		return nil, &NoPedible{Why: M("%s is no longer waiting: read the run again", paso)}
	case err != nil:
		return nil, err
	}
	p.Log.Info("rungs: a step was asked for", "run", runID, "steps", ids, "by", por)
	if app, err := p.Store.GetAppByID(ctx, run.AppID); err == nil {
		p.publishRun(app, runID)
	}
	p.despertar()
	return p.Store.GetRun(ctx, runID)
}

// ListaRama climbs a branch's run to «Lista para integrar» on por's word,
// without an approval: everything that waited for it runs now, on the same
// commit. The caller checks that por may (a person who can merge, or an
// agent a person allowed). It reports whether the run went back to the
// queue; a run still going climbs when it ends.
func (p *Platform) ListaRama(ctx context.Context, runID int64, por string) (bool, error) {
	run, err := p.Store.GetRun(ctx, runID)
	if err != nil {
		return false, err
	}
	if run.Deploy {
		return false, &NoPedible{Why: M("run #%d is of the default branch: it is already past «Ready to integrate»", runID)}
	}
	if run.Peldano >= spec.RungReady {
		return false, &NoPedible{Why: M("run #%d already stands on «Ready to integrate»", runID)}
	}
	if _, err := p.Store.ListaRun(ctx, runID, por); err != nil {
		return false, err
	}
	app, err := p.Store.GetAppByID(ctx, run.AppID)
	if err != nil {
		return false, err
	}
	p.Log.Info("rungs: climbed to «Lista» by hand", "app", app.Name, "run", runID, "by", por)
	run.ListaPor = por
	before := run.Status
	p.subir(ctx, app, run)
	after, err := p.Store.GetRun(ctx, runID)
	if err != nil {
		return false, err
	}
	p.publishRun(app, runID)
	return before == store.RunSucceeded && after.Status == store.RunQueued, nil
}

// Comandos en la solicitud (encargo 173): a comment on a pull request that
// starts a line with «/rendimiento». «corre <step>…» (or «run») runs waiting
// steps of the branch's latest run, for people of the repository (owner,
// member or collaborator); «lista» (or «ready») climbs it to «Lista para
// integrar», only for those who can merge. rendimiento answers in the pull
// request what it did, or why not.

// comandoPR is a «/rendimiento …» line: its verb and arguments.
type comandoPR struct {
	verbo string // "corre" or "lista"
	pasos []string
}

// leerComandoPR finds the first «/rendimiento» line of a comment.
func leerComandoPR(body string) (comandoPR, bool) {
	for _, line := range strings.Split(body, "\n") {
		f := strings.Fields(strings.TrimSpace(line))
		if len(f) < 2 || !strings.EqualFold(f[0], "/rendimiento") {
			continue
		}
		switch strings.ToLower(f[1]) {
		case "corre", "run":
			return comandoPR{verbo: "corre", pasos: f[2:]}, true
		case "lista", "ready":
			return comandoPR{verbo: "lista"}, true
		default:
			return comandoPR{verbo: strings.ToLower(f[1])}, true
		}
	}
	return comandoPR{}, false
}

// asociados are the authors GitHub calls part of the repository.
var asociados = []string{"OWNER", "MEMBER", "COLLABORATOR"}

// ComentarioPR acts on a «/rendimiento» comment on a pull request.
func (p *Platform) ComentarioPR(ctx context.Context, c forja.Comentario) {
	cmd, ok := leerComandoPR(c.Body)
	if !ok || c.Bot || p.Store == nil {
		return
	}
	apps, err := p.Store.AppsForRepo(ctx, c.Repo)
	if err != nil || len(apps) == 0 {
		return
	}
	for _, app := range apps {
		answer := p.comandoPR(ctx, app, c, cmd)
		if answer == "" {
			continue
		}
		if len(apps) > 1 {
			answer = "**" + app.Name + "** · " + answer
		}
		if _, err := p.repos(app).Comment(ctx, app.InstallationID, c.Repo, c.Number, 0, answer); err != nil {
			p.Log.Warn("rungs: could not answer the comment", "app", app.Name, "pull", c.Number, "err", err)
		}
	}
}

// comandoPR does one app's part of a command and says what happened.
func (p *Platform) comandoPR(ctx context.Context, app *store.App, c forja.Comentario, cmd comandoPR) string {
	pr, err := p.repos(app).Pull(ctx, app.InstallationID, c.Repo, c.Number)
	if err != nil {
		p.Log.Warn("rungs: could not read the pull request", "app", app.Name, "pull", c.Number, "err", err)
		return M("I could not read this pull request: try again in a moment.")
	}
	if pr.Head.Repo.FullName != "" && !strings.EqualFold(pr.Head.Repo.FullName, c.Repo) {
		return M("This branch is in another repository: rendimiento never runs it.")
	}
	branch := pr.Head.Ref
	if branch == "" || branch == app.DefaultBranch {
		return ""
	}
	switch cmd.verbo {
	case "corre":
		if !slices.Contains(asociados, strings.ToUpper(c.Association)) {
			return M("@%s: only people of the repository (owner, members and collaborators) can ask for steps.", c.Author)
		}
		if len(cmd.pasos) == 0 {
			return M("Say which step: `/rendimiento corre <step>`, for example `/rendimiento corre web:test`.")
		}
	case "lista":
		pe, ok := p.repos(app).(forja.Permisos)
		if !ok {
			return M("This forja cannot say who may merge, so `/rendimiento lista` does not work here.")
		}
		yes, err := pe.PuedeIntegrar(ctx, app.InstallationID, c.Repo, c.Author)
		if err != nil {
			p.Log.Warn("rungs: could not read who may merge", "app", app.Name, "login", c.Author, "err", err)
			return M("I could not check whether @%s can merge: try again in a moment.", c.Author)
		}
		if !yes {
			return M("@%s: only people who can merge this repository can climb the branch to «Ready to integrate».", c.Author)
		}
	default:
		return M("I know `/rendimiento corre <step>` and `/rendimiento lista`.")
	}
	run, err := p.Store.LastRunOf(ctx, app.ID, branch)
	if err != nil {
		return M("The branch %s has no run yet.", branch)
	}
	if pr.Head.SHA != "" && run.SHA != pr.Head.SHA {
		return M("The branch's latest run (#%d) is of another commit: wait for the run of %s.", run.ID, short(pr.Head.SHA))
	}
	if cmd.verbo == "lista" {
		subio, err := p.ListaRama(ctx, run.ID, c.Author)
		var no *NoPedible
		switch {
		case errors.As(err, &no):
			return no.Why
		case err != nil:
			return M("I could not climb run #%d: %s", run.ID, err.Error())
		case subio:
			return M("@%s climbed the branch to «Ready to integrate»: run #%d runs what waited for it.", c.Author, run.ID)
		case run.Status == store.RunQueued || run.Status == store.RunRunning:
			return M("@%s climbed the branch to «Ready to integrate»: run #%d runs what waited for it when it ends.", c.Author, run.ID)
		default:
			return M("@%s climbed the branch to «Ready to integrate»; nothing in run #%d waited for it.", c.Author, run.ID)
		}
	}
	var ok, no []string
	for _, paso := range cmd.pasos {
		if _, err := p.PedirPaso(ctx, run.ID, paso, c.Author); err != nil {
			no = append(no, err.Error())
			continue
		}
		ok = append(ok, paso)
	}
	var out []string
	if len(ok) > 0 {
		out = append(out, M("Run #%d runs now, on @%s's word: %s.", run.ID, c.Author, strings.Join(ok, ", ")))
	}
	for _, why := range no {
		out = append(out, M("Not run: %s.", why))
	}
	return strings.Join(out, "\n")
}
