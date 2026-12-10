package platform

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/notify"
	"github.com/rendimiento-ai/rendimiento/internal/paquetes"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- policies (encargo 116) ----
//
// An app's policies (rendimiento.yaml's policies, read from the default
// branch: app.Spec, never the branch being merged) decide, for each
// branch's run that passed, whether rendimiento merges it by itself or
// after how many people said yes. They are decided once per run and kept;
// the release that carries the merge says which policy let it out and who
// approved. A release of an app with policies that no merge of
// rendimiento's explains came out another way: it is released, and said.

// conPoliticas says whether an app has policies: rendimiento then merges
// what they let out, whatever its Settings say of merging by itself.
func conPoliticas(app *store.App) bool { return len(app.Spec.Policies) > 0 }

// mergesItself says whether rendimiento merges an app's pull requests:
// its Settings ask for it, or its policies do.
func mergesItself(app *store.App) bool { return app.AutoMerge || conPoliticas(app) }

// politicaDe is what the app's policies say of a run's commit: the
// decision kept for it, or a new one. ok is false when the app has none.
func (p *Platform) politicaDe(ctx context.Context, app *store.App, run *store.Run, pr *forja.Change) (store.RunPolitica, bool) {
	if !conPoliticas(app) {
		return store.RunPolitica{}, false
	}
	if rp, ok, err := p.Store.PoliticaDeRun(ctx, run.ID); err == nil && ok {
		return rp, true
	}
	files, complete, ok := p.branchFiles(ctx, app, run)
	c := spec.PolicyChange{Author: autorDe(app, run, pr), Files: files, FilesKnown: ok && complete, CopyVerified: copiaVerificada(run)}
	if c.Author == spec.AuthorRenovate {
		c.Update = paquetes.SaltoDe(p.cambiosPaquetes(ctx, app, run))
	}
	d, _ := app.Spec.Decide(c)
	if err := p.Store.GuardarPoliticaRun(ctx, run.ID, app.ID, d); err != nil {
		p.Log.Warn("policies: keep the decision", "app", app.Name, "run", run.ID, "err", err)
	}
	rp := store.RunPolitica{PolicyDecision: d}
	rp.ApprovedBy, _ = p.Store.AprobacionesDe(ctx, run.ID)
	return rp, true
}

// autorDe is who made a branch's change, for the policies: renovate for a
// dependency update, agent for a branch of an encargo, a person otherwise.
func autorDe(app *store.App, run *store.Run, pr *forja.Change) string {
	switch {
	case pr != nil && depsPull(*pr, app), pr == nil && kindOf(run.Branch, app.DefaultBranch, nil) == KindDeps:
		return spec.AuthorRenovate
	case store.EncargoOfBranch(run.Branch) != 0:
		return spec.AuthorAgent
	}
	return spec.AuthorPerson
}

// copiaVerificada says whether the run's short copy came up and passed
// its checks.
func copiaVerificada(run *store.Run) bool {
	if run.Dry == nil || run.Dry.Copy == nil {
		return false
	}
	c := run.Dry.Copy
	return !c.Failed && c.Started == store.DryOK && c.Health != store.DryFailed
}

// dejaSalir says whether the policies let a run's commit be merged now:
// by itself (and its run tested all of the change and passed en seco, or a
// person said yes anyway), or with as many people's yes as they ask, none
// of them its author.
func (p *Platform) dejaSalir(ctx context.Context, app *store.App, run *store.Run, pr *forja.Change, rp store.RunPolitica) bool {
	if rp.Auto {
		return (len(run.Untested) == 0 && !run.DryFailed()) || run.ApprovedBy != ""
	}
	return len(p.aprobacionesValidas(ctx, app, rp.ApprovedBy, pr)) >= max(rp.People, 1)
}

// aprobacionesValidas are the people whose yes counts: each once, and not
// the author of the pull request (a person whose linked account opened
// it).
func (p *Platform) aprobacionesValidas(ctx context.Context, app *store.App, approvedBy []string, pr *forja.Change) []string {
	var out []string
	seen := map[string]bool{}
	for _, who := range approvedBy {
		if who == "" || seen[strings.ToLower(who)] {
			continue
		}
		seen[strings.ToLower(who)] = true
		if pr != nil && p.esAutor(ctx, app, who, pr.User.Login) {
			continue
		}
		out = append(out, who)
	}
	return out
}

// esAutor says whether a person is the one who opened a pull request:
// one of their linked accounts on the app's forja has that username.
func (p *Platform) esAutor(ctx context.Context, app *store.App, who, opener string) bool {
	if opener == "" {
		return false
	}
	if strings.EqualFold(who, opener) {
		return true
	}
	ids, err := p.Store.Identities(ctx, who)
	if err != nil {
		return false
	}
	f := app.Forja
	if f == "" {
		f = store.ForjaGitHub
	}
	for _, id := range ids {
		if (id.Forja == f || (id.Forja == "" && f == store.ForjaGitHub)) && strings.EqualFold(id.Username, opener) {
			return true
		}
	}
	return false
}

// politicasDeVersion writes down, on a new release, the merges it carries
// and what let each out. A release of an app with policies that carries
// none came out another way: it is released, and a note in the app's
// libreta says so.
func (p *Platform) politicasDeVersion(ctx context.Context, app *store.App, run *store.Run, sp spec.Spec, rel *store.Release) []store.ReleasePolitica {
	conPol := len(sp.Policies) > 0 || conPoliticas(app)
	out, err := p.Store.PoliticasDeVersion(ctx, app.ID, rel.ID, rel.Number, run.CreatedAt, conPol)
	if err != nil {
		p.Log.Warn("policies: note what let the release out", "app", app.Name, "release", rel.Number, "err", err)
		return nil
	}
	if len(out) != 1 || !out[0].Outside {
		return out
	}
	body := fmt.Sprintf("La versión #%d de %s (commit %s) salió sin pasar por sus políticas: su commit llegó a %s por otro camino (se integró en la forja o se envió directo), así que ninguna regla de `policies` lo decidió. Se desplegó de todos modos, como se acordó en el encargo 116; quien lo integró es quien respondió por él.\n\nLas versiones: %s/apps/%s/releases",
		rel.Number, app.Name, shortSHA(rel.SHA), app.DefaultBranch, p.Config.BaseURL, app.Name)
	if _, err := p.Store.AddRuta(ctx, store.RutaEntry{Kind: store.KindNota, Title: fmt.Sprintf("%s: la versión #%d salió fuera de sus políticas", app.Name, rel.Number),
		Body: body, Tags: []string{"politicas", "fuera-de-politica", strings.ToLower(app.Name)}, Author: "rendimiento", OrgID: app.OrgID, App: app.Name}); err != nil {
		p.Log.Warn("policies: note a release outside them", "app", app.Name, "release", rel.Number, "err", err)
	}
	if p.Notify != nil {
		p.Notify.Notify(notify.Message{
			Tone: notify.Warning, Key: fmt.Sprintf("fuera-de-politica:%s:%d", app.Name, rel.Number), Group: notify.GroupRelease,
			Subject: M("⚠ %s: release #%d came out outside its policies", app.Name, rel.Number),
			Title:   M("A release did not go through the app's policies"),
			Summary: M("Its commit reached %s another way (merged on the forja, or pushed), so no policy decided it. It was released; whoever merged it answered for it.", app.DefaultBranch),
			Facts: []notify.Fact{
				{Label: M("App"), Value: app.Name},
				{Label: M("Commit"), Value: M("%s on %s", shortSHA(rel.SHA), app.DefaultBranch)},
			},
			ActionURL: fmt.Sprintf("%s/apps/%s/releases", p.Config.BaseURL, app.Name), ActionLabel: M("See releases"),
		})
	}
	return out
}

// integradaConPolitica writes down that rendimiento merged the run's
// commit under its policies' decision, for the release that carries it.
func (p *Platform) integradaConPolitica(ctx context.Context, app *store.App, run *store.Run, at time.Time) {
	if !conPoliticas(app) {
		return
	}
	if err := p.Store.PoliticaIntegrada(ctx, run.ID, at); err != nil {
		p.Log.Warn("policies: note the merge", "app", app.Name, "run", run.ID, "err", err)
	}
}
