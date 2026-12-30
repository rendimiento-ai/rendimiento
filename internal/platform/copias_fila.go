package platform

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- the line for an app's live copies (Ruta 409) ----
//
// An app keeps previews.max copies awake. A pull request that passes when
// they are all taken waits in line instead of taking out the oldest: it
// enters when a place is free, or when one awake has had CopiaDespiertaMin
// to be tried. That one sleeps: its pods stop and its data stays, and a
// person wakes it with «try this one now». A copy that slept does not go
// back in line by itself until its branch passes again, so the line always
// ends, and each branch's copy is made and tested once.

const (
	// CopiaDespiertaMin is how long a copy stays awake, at least, before it
	// gives its place by itself to the next in line.
	CopiaDespiertaMin = 2 * time.Hour
	// copiasDormidasMax is how many copies of an app sleep at once: each
	// keeps its database's disk. Past it, the one asleep longest goes.
	copiasDormidasMax = 5
)

// EnFila is a pull request that waits for a place for its copy.
type EnFila struct {
	Pull   int    `json:"pull"`
	Title  string `json:"title,omitempty"`
	Branch string `json:"branch"`
	Run    int64  `json:"run"`
	// Asleep: it has a copy, of an earlier commit, that sleeps.
	Asleep bool `json:"asleep,omitempty"`
	// Together: several branches tried together, not a pull request.
	Together bool `json:"together,omitempty"`
	// soloLibre: it had its turn, so it only enters a free place.
	soloLibre bool
}

// listarCopias are app's copies ("" for every app's), with those that
// sleep marked. The store says which, wherever copies run.
func (p *Platform) listarCopias(ctx context.Context, app string) ([]copia, error) {
	copies, err := p.copias().List(ctx, app)
	if err != nil || len(copies) == 0 {
		return copies, err
	}
	dormidas, err := p.Store.CopiasDormidas(ctx)
	if err != nil {
		return nil, err
	}
	for i, c := range copies {
		if at, ok := dormidas[c.App][c.Number]; ok && c.Run == 0 {
			copies[i].Dormida = at
		}
	}
	return copies, nil
}

// despiertas are the copies that do not sleep.
func despiertas(copies []copia) []copia {
	var out []copia
	for _, c := range copies {
		if c.Dormida.IsZero() {
			out = append(out, c)
		}
	}
	return out
}

// copiaDespierta says whether pull request number's copy is there, awake
// and running run.
func (p *Platform) copiaDespierta(ctx context.Context, app *store.App, number int, run int64) bool {
	c, err := p.liveCopy(ctx, app, number)
	return err == nil && c.Dormida.IsZero() && (c.Release == 0 || c.Release == run)
}

// copiaOcupada says whether something is being done in copy c: it is being
// tested or measured, its run still goes, or it is being explored. One that
// waits for its certificate is not: it can take hours, and others wait.
func (p *Platform) copiaOcupada(ctx context.Context, app *store.App, c copia) bool {
	if row, err := p.Store.LiveCopia(ctx, app.ID, c.Number, 0); err == nil && row.Paso != "" && row.Paso != PasoCertificado && row.PasoAt != nil && time.Since(*row.PasoAt) < pasoVence {
		return true
	}
	if si, err := p.Store.SeExplora(ctx, app.ID, c.Number); err != nil || si {
		return true
	}
	run, err := p.Store.GetRun(ctx, c.Release)
	return err == nil && (run.Status == store.RunRunning || run.Status == store.RunQueued)
}

// despiertaDesde is since when copy c can be tried: its last push, or when
// a person woke it.
func (p *Platform) despiertaDesde(ctx context.Context, app *store.App, c copia) time.Time {
	if row, err := p.Store.LiveCopia(ctx, app.ID, c.Number, 0); err == nil && row.DespiertaAt != nil && row.DespiertaAt.After(c.PushedAt) {
		return *row.DespiertaAt
	}
	return c.PushedAt
}

// conLugar leaves a place awake for pull request number's copy, under max:
// the copies awake longest sleep when they had at least minimo and nothing
// is being done in them. It says which slept, and false (none slept) when
// there is no place. The caller holds p.lugares.
func (p *Platform) conLugar(ctx context.Context, app *store.App, number, max int, minimo time.Duration) ([]int, bool) {
	copies, err := p.listarCopias(ctx, app.Name)
	if err != nil {
		p.Log.Warn("previews: listing", "app", app.Name, "err", err)
		return nil, false
	}
	type otra struct {
		copia
		desde time.Time
	}
	var otras []otra
	for _, c := range despiertas(copies) {
		// A short copy (en seco) lives minutes and is not a pull request's:
		// no place is made for it, nor does it give one.
		if c.Run != 0 {
			continue
		}
		if c.Number == number {
			return nil, true
		}
		otras = append(otras, otra{c, p.despiertaDesde(ctx, app, c)})
	}
	sobran := len(otras) - max + 1
	if sobran <= 0 {
		return nil, true
	}
	sort.Slice(otras, func(i, j int) bool { return otras[i].desde.Before(otras[j].desde) })
	var salen []copia
	for _, o := range otras {
		if len(salen) < sobran && time.Since(o.desde) >= minimo && !p.copiaOcupada(ctx, app, o.copia) {
			salen = append(salen, o.copia)
		}
	}
	if len(salen) < sobran {
		return nil, false
	}
	var durmieron []int
	for _, c := range salen {
		if err := p.dormirCopia(ctx, app, c, M("to make room for another pull request's copy")); err != nil {
			p.Log.Warn("preview: putting it to sleep", "copy", c.name(), "err", err)
			return durmieron, false
		}
		durmieron = append(durmieron, c.Number)
	}
	return durmieron, true
}

// dormirCopia stops a copy and keeps its data, and says why in its pull
// request's comment. Past copiasDormidasMax, the one asleep longest is
// deleted. The caller holds p.lugares.
func (p *Platform) dormirCopia(ctx context.Context, app *store.App, c copia, why string) error {
	if err := p.copias().Sleep(ctx, c); err != nil {
		return err
	}
	if err := p.Store.CopiaDormida(ctx, app.ID, c.Number, c.Release, p.copyBranch(ctx, app, c)); err != nil {
		return err
	}
	p.Log.Info("preview asleep", "copy", c.name(), "why", why)
	if c.CommentID != 0 && p.Forja != nil {
		body := inForjaWords(app, M("**Preview of #%d:** asleep, %s. Its data is kept: wake it from [Roads](%s/apps/%s/caminos).", c.Number, why, p.Config.BaseURL, app.Name))
		if _, err := p.repos(app).Comment(ctx, app.InstallationID, app.Repo, c.Number, c.CommentID, body); err != nil {
			p.Log.Warn("preview: its comment", "copy", c.name(), "err", err)
		}
	}
	copies, err := p.listarCopias(ctx, app.Name)
	if err != nil {
		return nil //nolint:nilerr // it sleeps; the next one to sleep looks again
	}
	var dormidas []copia
	for _, o := range copies {
		if !o.Dormida.IsZero() {
			dormidas = append(dormidas, o)
		}
	}
	sort.Slice(dormidas, func(i, j int) bool { return dormidas[i].Dormida.Before(dormidas[j].Dormida) })
	for ; len(dormidas) > copiasDormidasMax; dormidas = dormidas[1:] {
		if err := p.deletePreview(ctx, dormidas[0], store.CopiaMax, M("to make room: it was the one asleep longest"), ""); err != nil {
			p.Log.Warn("preview: deleting", "copy", dormidas[0].name(), "err", err)
			break
		}
	}
	return nil
}

// despertarCopia starts a sleeping copy with the data it had, and its pull
// request's comment links to it again. The caller holds p.lugares.
func (p *Platform) despertarCopia(ctx context.Context, app *store.App, c copia) error {
	if err := p.copias().Wake(ctx, app, c); err != nil {
		return err
	}
	if err := p.Store.CopiaDespierta(ctx, app.ID, c.Number); err != nil {
		return err
	}
	p.sayCopy(ctx, app, c, "")
	return nil
}

// fila are the pull requests that wait for a place for their copy, in the
// order they passed; false when the forja did not say which are open.
func (p *Platform) fila(ctx context.Context, a *store.App, copies []copia) ([]EnFila, bool) {
	out := []EnFila{}
	if a.Spec.Previews == nil {
		return out, true
	}
	got, ok := p.recentPulls(ctx, a)
	if !ok {
		return nil, false
	}
	suya := map[int]copia{}
	for _, c := range copies {
		if c.Run == 0 {
			suya[c.Number] = c
		}
	}
	for _, pr := range got.prs {
		if pr.State != "open" || (pr.Head.Repo.FullName != "" && pr.Head.Repo.FullName != a.Repo) || pr.Head.Ref == a.DefaultBranch || depsPull(pr, a) {
			continue
		}
		last, err := p.Store.LastRunOf(ctx, a.ID, pr.Head.Ref)
		if err != nil || last.Status != store.RunSucceeded || last.Deploy {
			continue
		}
		e := EnFila{Pull: pr.Number, Title: pr.Title, Branch: pr.Head.Ref, Run: last.ID}
		c, has := suya[pr.Number]
		switch {
		case has && c.Dormida.IsZero():
			continue
		case has && c.Release >= last.ID:
			continue // it had its turn: a person wakes it
		case has:
			e.Asleep = true
		default:
			switch p.goneOnPurpose(ctx, a, pr.Number, pr.Head.Ref) {
			case store.CopiaPerson, store.CopiaIdle:
				continue
			case store.CopiaMax:
				e.soloLibre = true
			}
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].soloLibre != out[j].soloLibre {
			return !out[i].soloLibre
		}
		return out[i].Run < out[j].Run
	})
	if e, ok := p.juntasEnFila(ctx, a, suya); ok {
		out = append([]EnFila{e}, out...) // a person asked for them
	}
	return out, true
}

// avanzarFila gives a place to those in line, in order, while there is
// one. A lost "opened" event is caught up with here too: its pull request
// is in line like the others.
func (p *Platform) avanzarFila(ctx context.Context, a *store.App) {
	if a.Spec.Previews == nil || p.copias() == nil {
		return
	}
	p.lugares.Lock()
	defer p.lugares.Unlock()
	copies, err := p.listarCopias(ctx, a.Name)
	if err != nil {
		p.Log.Warn("previews: listing", "app", a.Name, "err", err)
		return
	}
	fila, _ := p.fila(ctx, a, copies)
	for _, e := range fila {
		minimo := CopiaDespiertaMin
		if e.soloLibre {
			minimo = siempre
		}
		run, sp, ok := p.runParaCopia(ctx, a, e.Run)
		if !ok {
			continue // no other sleeps for a copy that cannot be made
		}
		if _, ok := p.conLugar(ctx, a, e.Pull, a.Spec.Previews.Copies(), minimo); ok {
			p.deployPreviewOf(ctx, a, run, sp, p.imagesOfRun(ctx, a, run, sp), e.Pull, false)
		}
	}
}

// siempre is a minimum no copy reaches: only a free place will do.
const siempre = 100 * 365 * 24 * time.Hour

// siguiente moves the app's line on, without holding the caller up: a
// place was just freed.
func (p *Platform) siguiente(ctx context.Context, a *store.App) {
	if !p.Dormido() {
		go p.avanzarFila(context.WithoutCancel(ctx), a)
	}
}

// entraCopia says whether the pull request of a run that just passed gets
// its copy now, leaving it a place: when it is awake already, when there is
// one free, or when nobody is ahead and one awake had its time. When its
// checks need the copy (exige) one sleeps for it at once: a branch is never
// left unchecked for waiting in line. The caller holds p.lugares.
func (p *Platform) entraCopia(ctx context.Context, app *store.App, number, max int, exige bool) bool {
	minimo := siempre
	if exige {
		minimo = 0
	} else if copies, err := p.listarCopias(ctx, app.Name); err == nil {
		if fila, ok := p.fila(ctx, app, copies); ok && (len(fila) == 0 || fila[0].Pull == number) {
			minimo = CopiaDespiertaMin
		}
	}
	_, ok := p.conLugar(ctx, app, number, max, minimo)
	return ok
}

// CopyTried is what «try this one now» did.
type CopyTried struct {
	Run int64 `json:"run"`
	// Ready: it was awake already. Woke: it slept, and starts with the data
	// it had; otherwise it is being made.
	Ready bool `json:"ready,omitempty"`
	Woke  bool `json:"woke,omitempty"`
	// Slept are the pull requests whose copies sleep now to leave it a place.
	Slept []int `json:"slept,omitempty"`
}

// TryCopy gives pull request number's copy a place now, ahead of the line
// (a person's «try this one now»): the one awake longest sleeps for it.
func (p *Platform) TryCopy(ctx context.Context, app *store.App, number int, who string) (*CopyTried, error) {
	if app.Spec.Previews == nil || p.copias() == nil {
		return nil, &CopiaNo{M("the app no longer asks for previews")}
	}
	p.lugares.Lock()
	defer p.lugares.Unlock()
	c, err := p.liveCopy(ctx, app, number)
	has := err == nil
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	if has && c.Dormida.IsZero() {
		return &CopyTried{Run: c.Release, Ready: true}, nil
	}
	branch, err := p.ramaDeCopia(ctx, app, number)
	if err != nil {
		return nil, err
	}
	run, err := p.Store.LastPassedRunOf(ctx, app.ID, branch)
	if errors.Is(err, store.ErrNotFound) {
		return nil, &CopiaNo{M("no run of branch %s passed: there is no commit to make the copy with", branch)}
	}
	if err != nil {
		return nil, err
	}
	run, sp, ok := p.runParaCopia(ctx, app, run.ID)
	if !ok {
		return nil, &CopiaNo{M("no copy can be made of the last commit that passed: it asks for none, or part of it is still waiting to be built")}
	}
	durmieron, ok := p.conLugar(ctx, app, number, app.Spec.Previews.Copies(), 0)
	if !ok {
		return nil, &CopiaNo{M("the copies awake are being tested or explored now: try again in a few minutes")}
	}
	out := &CopyTried{Run: run.ID, Slept: durmieron}
	if has && c.Release == run.ID {
		out.Woke = true
		if err := p.despertarCopia(ctx, app, c); err != nil {
			return nil, err
		}
	} else {
		p.deployPreviewOf(ctx, app, run, sp, p.imagesOfRun(ctx, app, run, sp), number, false)
	}
	p.Log.Info("preview tried now by a person", "app", app.Name, "pull", number, "run", run.ID, "slept", durmieron, "by", who)
	return out, nil
}

// SleepCopy puts pull request number's copy to sleep (a person's «put it to
// sleep»): the next in line takes its place.
func (p *Platform) SleepCopy(ctx context.Context, app *store.App, number int, who string) error {
	p.lugares.Lock()
	defer p.lugares.Unlock()
	c, err := p.liveCopy(ctx, app, number)
	if err != nil {
		return err
	}
	if !c.Dormida.IsZero() {
		return nil
	}
	if p.copiaOcupada(ctx, app, c) {
		return &CopiaNo{M("this copy is being tested or explored now: try again in a few minutes")}
	}
	if err := p.dormirCopia(ctx, app, c, M("by %s, from rendimiento", who)); err != nil {
		return err
	}
	p.siguiente(ctx, app)
	return nil
}

// pullAbierta is app's open pull request number, from its own repository.
func (p *Platform) pullAbierta(ctx context.Context, app *store.App, number int) (forja.Change, bool) {
	if got, ok := p.recentPulls(ctx, app); ok {
		for _, pr := range got.prs {
			if pr.Number == number {
				return pr, pr.State == "open" && (pr.Head.Repo.FullName == "" || pr.Head.Repo.FullName == app.Repo)
			}
		}
	}
	return forja.Change{}, false
}
