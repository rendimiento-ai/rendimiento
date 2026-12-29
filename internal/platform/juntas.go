package platform

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/events"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- several branches tried together (Ruta 409) ----
//
// With more branches than places for copies, a person may ask for one copy
// with several of them. rendimiento joins them, on top of the default
// branch, in a temporary branch of its own; that branch runs the app's
// steps like any other, and when it passes it gets one copy. One that
// conflicts is left out, and it is said with which. Nothing is merged: the
// branches and the default branch are only read, and the temporary branch
// goes with its copy.

const (
	// juntasMax is how many branches are tried together, at most.
	juntasMax = 8
	// juntasFallidas is how long those that did not pass are kept, to be
	// looked at or retried.
	juntasFallidas = 24 * time.Hour
	// juntarTarda is how long joining them may take.
	juntarTarda = 3 * time.Minute
)

// JuntasView is what Roads shows about trying several together.
type JuntasView struct {
	// Can are the branches that passed and may be joined.
	Can []JuntasPuede `json:"can"`
	Max int           `json:"max"`
	// Now are those joined now (nil: none).
	Now *JuntasAhora `json:"now,omitempty"`
}

// JuntasPuede is a branch that may be joined with others.
type JuntasPuede struct {
	Branch string `json:"branch"`
	Pull   int    `json:"pull,omitempty"`
	Title  string `json:"title,omitempty"`
	Deps   bool   `json:"deps,omitempty"` // a dependency update
}

// JuntasAhora are the branches joined now, and how their run goes.
type JuntasAhora struct {
	Pull     int                `json:"pull"` // their copy's number
	Run      int64              `json:"run"`
	Status   string             `json:"status"`
	Message  string             `json:"message,omitempty"`
	Branches []store.JuntasRama `json:"branches"`
	By       string             `json:"by"`
	At       time.Time          `json:"at"`
	// Moved are those with a newer commit than the one joined.
	Moved []string `json:"moved,omitempty"`
}

// JuntasOf is what Roads shows of app about trying several together.
func (p *Platform) JuntasOf(ctx context.Context, app *store.App) (*JuntasView, error) {
	out := &JuntasView{Can: []JuntasPuede{}, Max: juntasMax}
	j, err := p.Store.JuntasDe(ctx, app.ID)
	if err == nil {
		out.Now = &JuntasAhora{Pull: j.Number(), Run: j.RunID, Branches: j.Ramas, By: j.Por, At: j.Creada}
		if run, err := p.Store.GetRun(ctx, j.RunID); err == nil {
			out.Now.Status, out.Now.Message = run.Status, run.Message
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	if _, ok := p.repos(app).(forja.IntegrationMerger); !ok || app.Spec.Previews == nil || p.copias() == nil {
		return out, nil
	}
	open, err := p.Abiertas(ctx, app)
	if err != nil {
		return nil, err
	}
	now := map[string]string{}
	for _, r := range open.Ramas {
		now[r.Name] = r.SHA
		if r.Fork || r.Draft || r.Run == nil || r.Run.Status != store.RunSucceeded || r.Run.SHA != r.SHA || (r.Conflicts != nil && *r.Conflicts) {
			continue
		}
		out.Can = append(out.Can, JuntasPuede{Branch: r.Name, Pull: r.PR, Title: r.Title, Deps: r.Renovate})
	}
	if out.Now != nil {
		for _, r := range j.Dentro() {
			if sha := now[r.Branch]; sha != "" && sha != r.SHA {
				out.Now.Moved = append(out.Now.Moved, r.Branch)
			}
		}
	}
	return out, nil
}

// JoinBranches joins branches in a temporary one and queues its run, whose
// copy is made when it passes. The ones joined before, if any, go.
func (p *Platform) JoinBranches(ctx context.Context, app *store.App, branches []string, who string) (*JuntasAhora, error) {
	merger, ok := p.repos(app).(forja.IntegrationMerger)
	if !ok {
		return nil, &CopiaNo{M("branches of this repository cannot be joined from here")}
	}
	if len(branches) < 2 || len(branches) > juntasMax {
		return nil, &CopiaNo{M("choose from 2 to %d branches", juntasMax)}
	}
	v, err := p.JuntasOf(ctx, app)
	if err != nil {
		return nil, err
	}
	can := map[string]JuntasPuede{}
	for _, c := range v.Can {
		can[c.Branch] = c
	}
	// Once started it ends, even when the person leaves the page.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), juntarTarda)
	defer cancel()
	p.juntando.Lock()
	defer p.juntando.Unlock()

	repo := p.repos(app)
	main, err := repo.BranchSHA(ctx, app.InstallationID, app.Repo, app.DefaultBranch)
	if err != nil {
		return nil, err
	}
	var ramas []store.JuntasRama
	seen := map[string]bool{}
	for _, b := range branches {
		c, ok := can[b]
		if seen[b] {
			continue
		}
		seen[b] = true
		if !ok {
			return nil, &CopiaNo{M("branch %s cannot be joined now: its last commit has not passed, or it conflicts", b)}
		}
		r := store.JuntasRama{Branch: b, Pull: c.Pull, Title: c.Title}
		r.SHA, err = repo.BranchSHA(ctx, app.InstallationID, app.Repo, b)
		if err != nil && !forja.IsNotFound(err) {
			return nil, err
		}
		// The list may be a minute old: only a commit that passed goes in.
		if last, e := p.Store.LastRunOf(ctx, app.ID, b); err != nil || e != nil || last.SHA != r.SHA || last.Status != store.RunSucceeded {
			r.Out = store.JuntasCambio
		}
		ramas = append(ramas, r)
	}
	rama, sha, err := p.juntar(ctx, app, repo, merger, main, ramas)
	if err != nil {
		return nil, err
	}
	j := store.Juntas{AppID: app.ID, Rama: rama, SHA: sha, Ramas: ramas, Por: who}
	run, err := p.encolarJuntas(ctx, app, &j)
	if err != nil {
		if rama != "" {
			err = errors.Join(err, p.borrarTemporal(app, repo, rama))
		}
		return nil, err
	}
	p.Log.Info("branches joined to be tried together", "app", app.Name, "run", run.ID, "in", len(j.Dentro()), "asked", len(ramas), "by", who)
	return &JuntasAhora{Pull: j.Number(), Run: run.ID, Status: run.Status, Branches: j.Ramas, By: who, At: j.Creada}, nil
}

// juntar merges each branch on top of the ones before it, starting at the
// default branch, and says in ramas which were left out and why. It leaves
// one temporary branch, with all that are in.
func (p *Platform) juntar(ctx context.Context, app *store.App, repo forja.Repos, merger forja.IntegrationMerger, main string, ramas []store.JuntasRama) (rama, sha string, err error) {
	sobre, van := main, 0
	fail := func(err error) (string, string, error) {
		if rama != "" {
			err = errors.Join(err, p.borrarTemporal(app, repo, rama))
		}
		return "", "", err
	}
	for i := range ramas {
		r := &ramas[i]
		if r.Out != "" {
			continue
		}
		nueva, err := temporal()
		if err != nil {
			return fail(err)
		}
		got, err := merger.CreateIntegrationCandidate(ctx, app.InstallationID, app.Repo, nueva, sobre, r.SHA)
		switch {
		case errors.Is(err, forja.ErrAlreadyIn):
			van++ // one before it brought it
			continue
		case errors.Is(err, forja.ErrConflict):
			if r.Out, r.With, err = p.conQuienChoca(ctx, app, repo, merger, main, *r, ramas[:i]); err != nil {
				return fail(err)
			}
			continue
		case err != nil:
			return fail(err)
		}
		if rama != "" {
			if err := p.borrarTemporal(app, repo, rama); err != nil {
				p.Log.Warn("joining branches: a temporary branch stays", "app", app.Name, "branch", rama, "err", err)
			}
		}
		rama, sobre = nueva, got
		van++
	}
	if van < 2 || rama == "" {
		return fail(&CopiaNo{M("fewer than two of these branches go together, so there is nothing to try: %s", porQueFuera(ramas, app.DefaultBranch))})
	}
	return rama, sobre, nil
}

// conQuienChoca says what a branch that did not go in conflicts with: the
// default branch, or one of those that are in.
func (p *Platform) conQuienChoca(ctx context.Context, app *store.App, repo forja.Repos, merger forja.IntegrationMerger, main string, r store.JuntasRama, antes []store.JuntasRama) (out, with string, err error) {
	choca := func(base string) (bool, error) {
		prueba, err := temporal()
		if err != nil {
			return false, err
		}
		_, err = merger.CreateIntegrationCandidate(ctx, app.InstallationID, app.Repo, prueba, base, r.SHA)
		switch {
		case err == nil:
			return false, p.borrarTemporal(app, repo, prueba)
		case errors.Is(err, forja.ErrAlreadyIn):
			return false, nil
		case errors.Is(err, forja.ErrConflict):
			return true, nil
		}
		return false, err
	}
	if si, err := choca(main); err != nil || si {
		return store.JuntasChocaMain, "", err
	}
	for _, a := range antes {
		if a.Out != "" {
			continue
		}
		if si, err := choca(a.SHA); err != nil || si {
			return store.JuntasChocaOtra, a.Branch, err
		}
	}
	return store.JuntasChocaOtra, "", nil // only with several of them at once
}

// porQueFuera says why each branch was left out.
func porQueFuera(ramas []store.JuntasRama, main string) string {
	out := ""
	for _, r := range ramas {
		why := ""
		switch {
		case r.Out == store.JuntasChocaMain:
			why = M("%s conflicts with %s", r.Branch, main)
		case r.Out == store.JuntasChocaOtra && r.With != "":
			why = M("%s conflicts with %s", r.Branch, r.With)
		case r.Out == store.JuntasChocaOtra:
			why = M("%s conflicts with the others together", r.Branch)
		case r.Out == store.JuntasCambio:
			why = M("the last commit of %s has not passed yet", r.Branch)
		default:
			continue
		}
		if out != "" {
			out += "; "
		}
		out += why
	}
	if out == "" {
		return M("the default branch already has them")
	}
	return out
}

func temporal() (string, error) {
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return "", err
	}
	return fmt.Sprintf("rendimiento-integracion/0-%x", suffix), nil
}

// borrarTemporal deletes a temporary branch, never another one.
func (p *Platform) borrarTemporal(app *store.App, repo forja.Repos, rama string) error {
	if rama == app.DefaultBranch || !forja.ReservedIntegrationBranch(rama) {
		return fmt.Errorf("%s is not a temporary branch", rama)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := repo.DeleteBranch(ctx, app.InstallationID, app.Repo, rama); err != nil && !forja.IsNotFound(err) {
		return fmt.Errorf("delete the temporary branch: %w", err)
	}
	return nil
}

// encolarJuntas queues the run of the joined branches, in place of the ones
// joined before.
func (p *Platform) encolarJuntas(ctx context.Context, app *store.App, j *store.Juntas) (*store.Run, error) {
	raw, err := p.repos(app).FileAt(ctx, app.InstallationID, app.Repo, spec.FileName, j.SHA)
	if err != nil {
		return nil, err
	}
	sp, err := spec.Parse(raw)
	if err != nil {
		return nil, &CopiaNo{M("%s of these branches together is not valid: %s", spec.FileName, err)}
	}
	if sp.Previews == nil {
		return nil, &CopiaNo{M("the app no longer asks for previews")}
	}
	if err := p.allowedInOrg(ctx, app.OrgID, app.ID, *sp); err != nil {
		return nil, err
	}
	if old, err := p.Store.JuntasDe(ctx, app.ID); err == nil {
		if err := p.cerrarJuntas(ctx, app, old, store.CopiaPerson, M("other branches are tried together in its place"), j.Por); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	run := &store.Run{AppID: app.ID, SHA: j.SHA, Branch: j.Rama, Event: store.JuntasEvent}
	if err := p.Store.CrearJuntas(ctx, j, run, pipeline.Plan(app.Name, p.Config.Registry, *sp)); err != nil {
		return nil, err
	}
	p.despertar()
	p.Hub.Publish(appTopic(app.Name), events.Event{Type: "run", Data: run})
	return run, nil
}

// LeaveJoined stops trying the app's branches together: their run, their
// copy and their temporary branch go. The branches stay as they are.
func (p *Platform) LeaveJoined(ctx context.Context, app *store.App, who string) error {
	p.juntando.Lock()
	defer p.juntando.Unlock()
	j, err := p.Store.JuntasDe(ctx, app.ID)
	if err != nil {
		return err
	}
	if err := p.cerrarJuntas(ctx, app, j, store.CopiaPerson, M("by %s, from rendimiento", who), who); err != nil {
		return err
	}
	p.Log.Info("branches no longer tried together", "app", app.Name, "run", j.RunID, "by", who)
	p.siguiente(ctx, app)
	return nil
}

// cerrarJuntas ends the run, the copy and the temporary branch of branches
// joined. When something fails they stay open, and it is done again.
func (p *Platform) cerrarJuntas(ctx context.Context, app *store.App, j store.Juntas, kind, why, by string) error {
	if run, err := p.Store.GetRun(ctx, j.RunID); err == nil && (run.Status == store.RunQueued || run.Status == store.RunRunning) {
		if err := p.CancelRun(ctx, j.RunID); err != nil && !errors.Is(err, ErrNotCancellable) {
			return err
		}
	}
	p.lugares.Lock()
	c, err := p.liveCopy(ctx, app, j.Number())
	if err == nil {
		err = p.deletePreview(ctx, c, kind, why, by)
	} else if errors.Is(err, store.ErrNotFound) {
		err = nil
	}
	p.lugares.Unlock()
	if err != nil {
		return err
	}
	if err := p.borrarTemporal(app, p.repos(app), j.Rama); err != nil {
		return err
	}
	return p.Store.CerrarJuntas(ctx, j.ID)
}

// barrerJuntas closes the ones nobody needs any more: their branches were
// merged, their copy went, or they did not pass a day ago.
func (p *Platform) barrerJuntas(ctx context.Context, now time.Time) {
	all, err := p.Store.JuntasAbiertas(ctx)
	if err != nil {
		p.Log.Warn("joined branches: listing", "err", err)
		return
	}
	for _, j := range all {
		app, err := p.Store.GetAppByID(ctx, j.AppID)
		if err != nil {
			continue
		}
		kind, why := p.sobranJuntas(ctx, app, j, now)
		if kind == "" {
			continue
		}
		p.juntando.Lock()
		err = p.cerrarJuntas(ctx, app, j, kind, why, "")
		p.juntando.Unlock()
		if err != nil {
			p.Log.Warn("joined branches: closing", "app", app.Name, "run", j.RunID, "err", err)
		}
	}
}

func (p *Platform) sobranJuntas(ctx context.Context, app *store.App, j store.Juntas, now time.Time) (kind, why string) {
	if merged, err := p.Store.MergedHeads(ctx, app.ID); err == nil {
		todas := true
		for _, r := range j.Dentro() {
			todas = todas && merged[r.Branch+"@"+r.SHA]
		}
		if todas {
			return store.CopiaMerged, M("its branches were merged")
		}
	}
	run, err := p.Store.GetRun(ctx, j.RunID)
	if err != nil {
		return "", ""
	}
	switch run.Status {
	case store.RunFailed, store.RunCancelled:
		if run.FinishedAt != nil && now.Sub(*run.FinishedAt) > juntasFallidas {
			return store.CopiaIdle, M("these branches did not pass together")
		}
	case store.RunSucceeded:
		if row, err := p.Store.LastCopia(ctx, app.ID, j.Number()); err == nil && row.GoneAt != nil {
			return row.GoneWhy, row.GoneNote
		}
	}
	return "", ""
}

// copiaDeRun is the number of the copy a run that passed gives: its branch's
// pull request's, or that of the branches it joined; 0 when none.
func (p *Platform) copiaDeRun(ctx context.Context, app *store.App, run *store.Run) int {
	if run.Event != store.JuntasEvent {
		return p.copiedPull(ctx, app, run.Branch)
	}
	if j, err := p.Store.JuntasDeRun(ctx, run.ID); err == nil && j.Cerrada == nil {
		return j.Number()
	}
	return 0
}

// juntasEnFila are app's joined branches when they passed and have no copy
// yet, because every place was busy.
func (p *Platform) juntasEnFila(ctx context.Context, app *store.App, suya map[int]copia) (EnFila, bool) {
	j, err := p.Store.JuntasDe(ctx, app.ID)
	if err != nil {
		return EnFila{}, false
	}
	if _, has := suya[j.Number()]; has {
		return EnFila{}, false
	}
	if _, err := p.Store.LastCopia(ctx, app.ID, j.Number()); !errors.Is(err, store.ErrNotFound) {
		return EnFila{}, false // it had one, which went
	}
	run, err := p.Store.GetRun(ctx, j.RunID)
	if err != nil || run.Status != store.RunSucceeded {
		return EnFila{}, false
	}
	return EnFila{Pull: j.Number(), Branch: j.Rama, Run: run.ID, Together: true}, true
}

// ramaDeCopia is the branch whose last run that passed makes copy number.
func (p *Platform) ramaDeCopia(ctx context.Context, app *store.App, number int) (string, error) {
	if store.EsJuntas(number) {
		if j, err := p.Store.JuntasDe(ctx, app.ID); err == nil && j.Number() == number {
			return j.Rama, nil
		}
		return "", &CopiaNo{M("these branches are no longer tried together")}
	}
	pr, open := p.pullAbierta(ctx, app, number)
	if !open {
		return "", &CopiaNo{M("pull request #%d is not open", number)}
	}
	return pr.Head.Ref, nil
}
