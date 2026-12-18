package platform

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/renovate"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- Retenciones (encargo 143, Renovate 4) ----
//
// An app holds a dependency update back with a reason: Retener keeps it
// and opens a branch that writes its rule into the app's Renovate
// configuration, so Renovate stops proposing it; LevantarRetencion lifts it
// and opens the branch that takes the rule out. The person merges those
// branches. Each branch writes every live retention of the app, so the
// newest one is enough. A retention of a third-party image of the app's
// configuration repository, when Renovate covers it (encargo 161), is
// written in that repository's renovate.json instead.

// RetencionInvalida is what is wrong with a retention asked for.
type RetencionInvalida string

func (e RetencionInvalida) Error() string { return string(e) }

// ValidarRetencion checks what a retention says before it is kept.
func ValidarRetencion(r store.Retencion, now time.Time) error {
	switch {
	case r.Dependencia == "" || len(r.Dependencia) > 200 || strings.ContainsAny(r.Dependencia, " \t\r\n\"'"):
		return RetencionInvalida(i18n.M("name the dependency as Renovate does (pandas, @types/node, golang.org/x/net)"))
	case r.Permitidas == "" || len(r.Permitidas) > 100 || strings.ContainsAny(r.Permitidas, "\r\n\""):
		return RetencionInvalida(i18n.M("say which versions Renovate may still propose (<3, 2.x)"))
	case r.Decision != store.RetencionEsperar && r.Decision != store.RetencionNoTomar:
		return RetencionInvalida(i18n.M("the decision must be esperar or no_tomar"))
	case r.Razon == "" || len([]rune(r.Razon)) > 2000:
		return RetencionInvalida(i18n.M("say why it is held back (at most 2000 characters)"))
	case len(r.Retenida) > 100 || len([]rune(r.Evidencia)) > 4000:
		return RetencionInvalida(i18n.M("the version held back or the evidence is too long"))
	}
	switch r.Revisar {
	case store.RevisarAviso, "":
	case store.RevisarFecha:
		if r.RevisarFecha == nil || !r.RevisarFecha.After(now) {
			return RetencionInvalida(i18n.M("a retention looked at again on a date needs a date after today"))
		}
	case store.RevisarVersion:
		if r.RevisarVersion = strings.TrimSpace(r.RevisarVersion); r.RevisarVersion == "" || len(r.RevisarVersion) > 100 {
			return RetencionInvalida(i18n.M("a retention looked at again on a version needs that version"))
		}
	default:
		return RetencionInvalida(i18n.M("when it is looked at again must be aviso, fecha or version"))
	}
	return nil
}

// Retenciones are an app's live retentions, and with lifted those lifted
// in the last 30 days too.
func (p *Platform) Retenciones(ctx context.Context, appID int64, lifted bool) ([]store.Retencion, error) {
	return p.Store.RetencionesDe(ctx, appID, lifted)
}

// Retener keeps a retention of the app and opens the branch with its rule.
// The retention is kept even when the branch cannot be opened: Nota says
// why, and what to do by hand.
func (p *Platform) Retener(ctx context.Context, app *store.App, r store.Retencion) (store.RetencionHecha, error) {
	r.Dependencia, r.Permitidas, r.Retenida = strings.TrimSpace(r.Dependencia), strings.TrimSpace(r.Permitidas), strings.TrimSpace(r.Retenida)
	r.Razon, r.Evidencia, r.RevisarVersion = strings.TrimSpace(r.Razon), strings.TrimSpace(r.Evidencia), strings.TrimSpace(r.RevisarVersion)
	if r.Revisar != store.RevisarFecha {
		r.RevisarFecha = nil
	}
	if r.Revisar != store.RevisarVersion {
		r.RevisarVersion = ""
	}
	if err := ValidarRetencion(r, time.Now()); err != nil {
		return store.RetencionHecha{}, err
	}
	r.OrgID, r.AppID = app.OrgID, app.ID
	kept, err := p.Store.CrearRetencion(ctx, r)
	if err != nil {
		return store.RetencionHecha{Retencion: kept}, err
	}
	msg := fmt.Sprintf("Hold back %s: Renovate proposes only %s\n\n%s\n\nRetention #%d (%s), decided by %s.\n",
		kept.Dependencia, kept.Permitidas, kept.Razon, kept.ID, kept.Decision, kept.Quien)
	return p.reglasRetencion(ctx, app, kept, false, msg), nil
}

// LevantarRetencion lifts a live retention of the app and opens the branch
// that takes its rule out.
func (p *Platform) LevantarRetencion(ctx context.Context, app *store.App, id int64, who, why string) (store.RetencionHecha, error) {
	r, err := p.Store.RetencionPorID(ctx, id)
	if err != nil || r.AppID != app.ID {
		return store.RetencionHecha{}, store.ErrNotFound
	}
	why = strings.TrimSpace(why)
	if len([]rune(why)) > 2000 {
		return store.RetencionHecha{}, RetencionInvalida(i18n.M("say why it is lifted in at most 2000 characters"))
	}
	lifted, err := p.Store.LevantarRetencion(ctx, id, who, why)
	if err != nil {
		return store.RetencionHecha{}, err
	}
	msg := fmt.Sprintf("Lift the hold on %s: Renovate proposes every version again\n\nRetention #%d, lifted by %s", lifted.Dependencia, lifted.ID, who)
	if why != "" {
		msg += ": " + why
	}
	return p.reglasRetencion(ctx, app, lifted, true, msg+".\n"), nil
}

var ramaNoValida = regexp.MustCompile(`[^a-z0-9.]+`)

// ramaRetencion is the branch that writes (or takes out) a retention's rule.
func ramaRetencion(r store.Retencion, levantar bool) string {
	name := strings.Trim(ramaNoValida.ReplaceAllString(strings.ToLower(r.Dependencia), "-"), "-.")
	if len(name) > 40 {
		name = strings.Trim(name[:40], "-.")
	}
	if levantar {
		return fmt.Sprintf("retencion/levantar-%d-%s", r.ID, name)
	}
	return fmt.Sprintf("retencion/%d-%s", r.ID, name)
}

// reglasRetencion opens the branch that writes the app's live retentions
// into its Renovate configuration, after r was kept or lifted.
func (p *Platform) reglasRetencion(ctx context.Context, app *store.App, r store.Retencion, levantar bool, msg string) store.RetencionHecha {
	out := store.RetencionHecha{Retencion: r}
	holds, err := p.Store.RetencionesDe(ctx, app.ID, false)
	if err != nil {
		out.Nota = err.Error()
		return out
	}
	branch := ramaRetencion(r, levantar)
	link := forja.NewPullURL(app.ForjaOf(), app.Repo, "", branch)
	var changed bool
	if g, ok := p.retencionEnGit(ctx, app, r); ok {
		// One of the configuration repository's third-party images, with
		// Renovate covering it (encargo 161): its rule goes there.
		changed, link, err = p.escribirReglasGit(ctx, app, g, branch, msg, holds)
	} else {
		changed, err = p.escribirReglas(ctx, app, branch, msg, holds)
	}
	switch {
	case errors.Is(err, renovate.ErrNoJSON) && levantar:
		out.Nota = i18n.M("the Renovate configuration is not plain JSON: take the rule whose description starts with «%s%d» out of its packageRules by hand", renovate.ReglaPrefijo, r.ID)
	case errors.Is(err, renovate.ErrNoJSON):
		out.Nota = i18n.M("the Renovate configuration is not plain JSON: add this rule to its packageRules by hand: %s", reglaTexto(r))
	case err != nil:
		p.Log.Warn("retention: writing its Renovate rule", "app", app.Name, "retention", r.ID, "err", err)
		out.Nota = i18n.M("could not open branch %s: %s", branch, err.Error())
	case !changed && levantar:
		out.Nota = i18n.M("its rule was not in the default branch: close branch %s without merging it", r.Rama)
	case !changed:
		out.Nota = i18n.M("the default branch already holds this rule")
	default:
		if err := p.Store.RamaRetencion(ctx, r.ID, branch, levantar); err != nil {
			p.Log.Warn("retention: keeping its branch", "app", app.Name, "retention", r.ID, "err", err)
		}
		if levantar {
			out.RamaLevantar = branch
		} else {
			out.Rama = branch
		}
		out.Enlace = link
	}
	return out
}

func reglaTexto(r store.Retencion) string {
	b, _ := renovate.ReglaJSON(r)
	return string(b)
}

// escribirReglas commits the app's Renovate configuration with the live
// retentions' rules on a new branch from the default one. false when the
// configuration would not change.
func (p *Platform) escribirReglas(ctx context.Context, app *store.App, branch, msg string, holds []store.Retencion) (bool, error) {
	repos := p.repos(app)
	path, raw := "", []byte(nil)
	for _, f := range renovate.ConfigFiles {
		b, err := repos.FileAt(ctx, app.InstallationID, app.Repo, f, app.DefaultBranch)
		if forja.IsNotFound(err) {
			continue
		}
		if err != nil {
			return false, err
		}
		path, raw = f, b
		break
	}
	if path == "" {
		path = "renovate.json"
	}
	out, err := renovate.ConReglas(path, raw, holds)
	if err != nil {
		return false, err
	}
	if bytes.Equal(bytes.TrimSpace(out), bytes.TrimSpace(raw)) || sameRules(raw, out) {
		return false, nil
	}
	base, err := repos.BranchSHA(ctx, app.InstallationID, app.Repo, app.DefaultBranch)
	if err != nil {
		return false, err
	}
	if err := repos.CreateBranch(ctx, app.InstallationID, app.Repo, branch, base); err != nil {
		return false, err
	}
	_, err = repos.CommitFiles(ctx, app.InstallationID, app.Repo, branch, msg, map[string][]byte{path: out}, nil)
	return err == nil, err
}

// sameRules reports whether two configurations hold the same rendimiento
// rules, when the file already had them all (only its layout would
// change, and that is not worth a branch).
func sameRules(raw, out []byte) bool {
	if len(raw) == 0 {
		return false
	}
	return slices.Equal(renovate.Reglas(raw), renovate.Reglas(out))
}
